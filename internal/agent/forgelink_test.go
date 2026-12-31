package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JH427/horizon-code/internal/agent"
	"github.com/JH427/horizon-code/internal/model"
	"github.com/JH427/horizon-code/internal/tools"
)

// A real tool gated to the fixture: never execute arbitrary model-provided
// commands, and never allow the model to modify the verifier or Go sources.
type fixtureTool struct{ tools.Tool }

func (t fixtureTool) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	var args struct {
		Path, Program string
		Args          []string
		Dir           string `json:"working_dir"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return tools.Result{}, fmt.Errorf("fixture arguments: %w", err)
	}
	switch t.Definition().Name {
	case "edit_file":
		if args.Path != "settings.ini" {
			return tools.Result{}, fmt.Errorf("fixture allows settings.ini only")
		}
	case "run_command":
		if args.Program != "go" || args.Dir != "" || len(args.Args) != 1 || args.Args[0] != "test" {
			return tools.Result{}, fmt.Errorf("fixture allows go test only")
		}
		raw = []byte(`{"program":"go","args":["test"]}`)
	default:
		return tools.Result{}, fmt.Errorf("unsupported fixture operation")
	}
	return t.Tool.Run(ctx, raw)
}

type meter struct {
	client                 *model.Client
	Cached, Prompt, Output []int
}

func (m *meter) Stream(ctx context.Context, r model.Request, emit func(model.Event)) (model.Response, error) {
	out, err := m.client.Stream(ctx, r, emit)
	if err != nil {
		return out, err
	}
	if out.Usage.PromptDetails == nil || out.Usage.PromptDetails.CachedTokens == nil {
		return out, fmt.Errorf("missing SIN cache receipt")
	}
	m.Cached = append(m.Cached, *out.Usage.PromptDetails.CachedTokens)
	m.Prompt = append(m.Prompt, out.Usage.PromptTokens)
	m.Output = append(m.Output, out.Usage.CompletionTokens)
	return out, nil
}

// Controls request counters with either automatic or system-only placement.
type controlTransport struct {
	base   http.RoundTripper
	policy string
}

func (tr controlTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == "POST" {
		var body map[string]json.RawMessage
		err := json.NewDecoder(req.Body).Decode(&body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		body["sin_prefix"] = json.RawMessage(strconv.Quote(tr.policy))
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		req = req.Clone(req.Context())
		req.Body = io.NopCloser(bytes.NewReader(encoded))
		req.ContentLength = int64(len(encoded))
	}
	return tr.base.RoundTrip(req)
}

// Opt-in fixture. Never enable on hosted CI or point at an untrusted service.
func TestForgeLinkPilot(t *testing.T) {
	port := os.Getenv("HORIZON_PILOT_PORT")
	if port == "" {
		t.Skip("requires dedicated SIN loopback fixture")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	arm := os.Getenv("HORIZON_PILOT_ARM")
	if arm != "base" && arm != "quad" && arm != "pinned" && arm != "layered" {
		t.Fatal("bad pilot arm")
	}
	client := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if arm != "layered" {
		policy := "auto"
		if arm == "pinned" {
			policy = "system"
		}
		client.Transport = controlTransport{client.Transport, policy}
	}
	c := model.NewClient(model.Config{BaseURL: fmt.Sprintf("http://127.0.0.1:%d/v1", n), Model: os.Getenv("HORIZON_PILOT_MODEL"), SINContext: 4096, SINForgeLink: arm == "layered", MaxTokens: 512}, client)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	if err := c.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOTOOLCHAIN", "local")
	recovery := os.Getenv("HORIZON_PILOT_RECOVERY") == "1"
	sessions := 3
	if os.Getenv("HORIZON_PILOT_SHORT") == "1" {
		sessions = 2
	}
	for session := 0; session < sessions; session++ {
		count := 3
		if recovery || sessions == 2 {
			count = 2
		}
		if session == 0 {
			count = 1
		}
		for j := 0; j < count; j++ {
			dir := t.TempDir()
			key := []string{"workers", "retries", "capacity"}[j]
			want := fmt.Sprintf("%s = %d", key, 17+session*5+j)
			old := key + " = 4"
			check := fmt.Sprintf(`package fixture
import ("os";"testing")
func TestValue(t *testing.T){b,e:=os.ReadFile("settings.ini");if e!=nil||string(b)!=%q{t.Fatal("settings mismatch: expected %s")}}
`, want+"\n", want)
			for k, v := range map[string]string{"go.mod": "module fixture\n\ngo 1.23\n", "check_test.go": check, "settings.ini": old + "\n"} {
				if err := os.WriteFile(filepath.Join(dir, k), []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			m := &meter{client: c}
			engine := agent.NewEngine(m, []agent.Tool{fixtureTool{tools.NewEditFile(dir, 4096)}, fixtureTool{tools.NewRunCommandForWorkspace(dir, 4096, 45*time.Second, false)}}, 5)
			revision := session*2 + j/2
			engine.SetWorkspaceInstructions(fmt.Sprintf("Revision %d. Project settings are in settings.ini. The user supplies the exact existing text. First call edit_file for one literal replacement. Do not inspect or run tests before editing. For each tool call, emit only the call itself, no narration, preamble or explanation. Then call run_command with program go and args [\"test\"]. After a successful test, answer DONE. Never change the tests.", revision))
			prompt := fmt.Sprintf("First call edit_file immediately, without any prose. Replace exactly `%s` with `%s` in settings.ini using edit_file. Run go test via run_command, then reply DONE.", old, want)
			expected := "edit_file,run_command"
			calls := 3
			if recovery {
				prompt = fmt.Sprintf("First call edit_file immediately without prose. Replace exactly `%s` with `%s = 9` in settings.ini. Run go test. When the test fails, use its expected value to fix settings.ini with edit_file, then run go test again. Reply DONE only after it passes.", old, key)
				expected = "edit_file,failed:run_command,edit_file,run_command"
				calls = 5
			}
			names := []string{}
			var firstEdit int64
			start := time.Now()
			text, err := engine.Run(ctx, prompt, func(e agent.Event) {
				if e.Kind == agent.EventToolFailed {
					names = append(names, "failed:"+e.ToolName)
				}
				if e.Kind == agent.EventToolCompleted {
					if firstEdit == 0 && e.ToolName == "edit_file" {
						firstEdit = time.Since(start).Milliseconds()
					}
					names = append(names, e.ToolName)
				}
			})
			elapsed := time.Since(start).Milliseconds()
			if err != nil {
				t.Fatalf("pilot %d/%d: %v", session, j, err)
			}
			content, err := os.ReadFile(filepath.Join(dir, "settings.ini"))
			if err != nil || string(content) != want+"\n" || strings.Join(names, ",") != expected || strings.TrimSpace(text) != "DONE" {
				t.Fatalf("unexpected outcome: tools=%v, target=%t, done=%t", names, string(content) == want+"\n", strings.TrimSpace(text) == "DONE")
			}
			if len(m.Cached) != calls || (arm == "layered" && ((m.Cached[0] > 0) != (j == 1) || m.Cached[1] <= m.Cached[0] || m.Cached[2] <= m.Cached[1])) {
				t.Fatalf("unexpected cache sequence %v", m.Cached)
			}
			record, err := json.Marshal(struct {
				Arm                    string
				Session, Task          int
				Millis, FirstEditMS    int64
				Recovery               bool
				Cached, Prompt, Output []int
			}{arm, session, j, elapsed, firstEdit, recovery, m.Cached, m.Prompt, m.Output})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("PILOT %s\n", record)
		}
	}
}
