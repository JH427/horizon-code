package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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

// Stage one maps x to y; each downstream rule must work independently for
// every y in the contract, not just those produced by the current first stage.
type rule struct {
	file, initial string
	want          func(int) int
}

type problem struct {
	name, spec string
	rules      []rule
}

var problems = []problem{
	{"implement", "Ship x items. Compute y cartons (capacity 12; empty orders need none). Fee is 7 cents per carton plus 4 cents per started group of five cartons.", []rule{
		{"cartons.rule", "0", func(x int) int { return (x + 11) / 12 }},
		{"fee.rule", "0", func(y int) int { return 7*y + 4*((y+4)/5) }},
	}},
	{"debug", "Fix both timer display bugs. Convert x quarter-seconds to y whole elapsed seconds, discarding fractions. Display the seconds component within the minute, wrapping at 60.", []rule{
		{"elapsed.rule", "(x+3)/4", func(x int) int { return x / 4 }},
		{"display.rule", "y%59", func(y int) int { return y - 60*(y/60) }},
	}},
	{"refactor", "Extract the duplicated rounded half into shared.rule as y. Preserve both legacy outputs and migrate both consumers to accept only y.", []rule{
		{"shared.rule", "0", func(x int) int { return x/2 + x%2 }},
		{"standard.rule", "3*((x+1)/2)+2", func(y int) int { return 3*y + 2 }},
		{"premium.rule", "5*((x+1)/2)+9", func(y int) int { return 5*y + 9 }},
	}},
}

// Parse data only. Bound operands before arithmetic so even products fit int64.
func evalRule(expr ast.Expr, variable string, value int64) (int64, bool) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return evalRule(e.X, variable, value)
	case *ast.Ident:
		return value, e.Name == variable
	case *ast.BasicLit:
		n, err := strconv.ParseInt(e.Value, 10, 32)
		return n, err == nil && e.Kind == token.INT && strconv.FormatInt(n, 10) == e.Value && n <= 1000000
	case *ast.BinaryExpr:
		a, ok := evalRule(e.X, variable, value)
		b, valid := evalRule(e.Y, variable, value)
		if !ok || !valid {
			return 0, false
		}
		var n int64
		switch e.Op {
		case token.ADD:
			n = a + b
		case token.SUB:
			n = a - b
		case token.MUL:
			n = a * b
		case token.QUO:
			if b == 0 {
				return 0, false
			}
			n = a / b
		case token.REM:
			if b == 0 {
				return 0, false
			}
			n = a % b
		default:
			return 0, false
		}
		return n, n >= -1000000 && n <= 1000000
	}
	return 0, false
}

func checkRule(dir string, r rule, variable string) error {
	return checkRuleCounted(dir, r, variable, nil)
}

func checkRuleCounted(dir string, r rule, variable string, inputs *int) error {
	data, err := os.ReadFile(filepath.Join(dir, r.file))
	if err != nil {
		return fmt.Errorf("read %s: %w", r.file, err)
	}
	src := strings.TrimSpace(string(data))
	expr, err := parser.ParseExpr(src)
	if err != nil || strings.ContainsAny(src, "\r\n;") || strings.Contains(src, "//") || strings.Contains(src, "/*") {
		return fmt.Errorf("%s: expected one integer expression", r.file)
	}
	for i := 0; i <= 1000; i++ {
		if inputs != nil {
			(*inputs)++
		}
		got, ok := evalRule(expr, variable, int64(i))
		if !ok {
			return fmt.Errorf("%s: invalid arithmetic or variable at %s=%d", r.file, variable, i)
		}
		if got != int64(r.want(i)) {
			return fmt.Errorf("%s: %s=%d got %d want %d", r.file, variable, i, got, r.want(i))
		}
	}
	return nil
}

type provingGround struct {
	dir string
	problem
	start    time.Time
	first    *int64
	passed   bool
	failures int
}

func (g *provingGround) check(i int) error {
	variable := "y"
	if i == 0 {
		variable = "x"
	}
	return checkRule(g.dir, g.rules[i], variable)
}

func (g *provingGround) verify() error {
	for i := range g.rules {
		if err := g.check(i); err != nil {
			return err
		}
	}
	return nil
}

func (g *provingGround) Definition() model.Tool {
	return model.Tool{Name: "check_rules", Description: "Verify all rule files. No arguments.", Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}
}

func (g *provingGround) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil || args == nil || len(args) != 0 {
		return tools.Result{}, fmt.Errorf("check_rules expects {}")
	}
	if err := g.verify(); err != nil {
		g.failures++
		return tools.Result{}, err
	}
	g.passed = true
	return tools.Result{Content: "PASS", Verified: true}, nil
}

type ruleEditor struct {
	tools.Tool
	g *provingGround
}

func (e ruleEditor) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return tools.Result{}, fmt.Errorf("edit arguments: %w", err)
	}
	for i, r := range e.g.rules {
		if args.Path != r.file {
			continue
		}
		result, err := e.Tool.Run(ctx, raw)
		if err == nil && result.Changed {
			e.g.passed = false
			if e.g.first == nil && e.g.check(i) == nil {
				ms := time.Since(e.g.start).Milliseconds()
				e.g.first = &ms
			}
		}
		return result, err
	}
	return tools.Result{}, fmt.Errorf("only the listed rule files are editable")
}

func prepareProblem(t *testing.T, p problem) (*provingGround, string) {
	t.Helper()
	g := &provingGround{dir: t.TempDir(), problem: p}
	prompt := p.spec + "\nCurrent files (path: entire content):\n"
	for _, r := range p.rules {
		if err := os.WriteFile(filepath.Join(g.dir, r.file), []byte(r.initial), 0600); err != nil {
			t.Fatal(err)
		}
		prompt += r.file + ": " + r.initial + "\n"
	}
	return g, prompt + "Edit each file with edit_file, then call check_rules with {}. Fix failures. Reply DONE after PASS."
}

func TestProvingVerifier(t *testing.T) {
	solutions := map[string][]string{
		"implement":   {"(x+11)/12", "7*y+4*((y+4)/5)"},
		"debug":       {"x/4", "y%60"},
		"refactor":    {"(x+1)/2", "3*y+2", "5*y+9"},
		"pixels":      {"x%256", "(y/32)%8", "(y/4)%8", "y%4"},
		"rotation":    {"(x+3)%16", "(y/4)%4", "y%4+1"},
		"calibration": {"(3*x+2)/5", "y*8+1", "y%7"},
	}
	for _, p := range allProblems() {
		if len(solutions[p.name]) != len(p.rules) {
			t.Fatal("missing solutions for", p.name)
		}
		g, _ := prepareProblem(t, p)
		g.start = time.Now()
		edit := ruleEditor{tools.NewEditFile(g.dir, 128), g}
		replace := func(path, old, new string) error {
			raw, _ := json.Marshal(map[string]string{"path": path, "old_text": old, "new_text": new})
			_, err := edit.Run(t.Context(), raw)
			return err
		}
		if replace("./"+p.rules[0].file, p.rules[0].initial, "1") == nil {
			t.Fatal("accepted noncanonical path")
		}
		for i, r := range p.rules {
			if g.check(i) == nil {
				t.Fatal("already solved", r.file)
			}
			old := r.initial
			if i == 0 {
				if err := replace(r.file, old, "42"); err != nil || g.first != nil {
					t.Fatalf("wrong edit: %v, first=%v", err, g.first)
				}
				old = "42"
			}
			if err := replace(r.file, old, solutions[p.name][i]); err != nil {
				t.Fatal(err)
			}
			if g.first == nil {
				t.Fatal("missed useful edit", r.file)
			}
		}
		if _, err := g.Run(t.Context(), []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
		old := solutions[p.name][0]
		for _, bad := range []string{"f(x)", "x/0", "x*1000000", "y", "0"} {
			if err := replace(p.rules[0].file, old, bad); err != nil {
				t.Fatal(err)
			}
			if g.passed || g.verify() == nil {
				t.Fatal("accepted", bad)
			}
			old = bad
		}
	}
}

const ruleInstructions = `Emit only the tool call itself, no preamble or narration, until PASS. Each file is one integer expression, using decimal integers, parentheses and binary + - * / % (division truncates toward zero). First file takes only x and returns y; all other files take only y. Each input ranges independently over 0..1000. No assignments or comments. Replace entire contents (128 bytes max, absolute values at most 1000000). check_rules is the only verification tool.`

func provingJSON(t *testing.T, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("PROVING %s\n", b)
}

func TestProvingGround(t *testing.T) {
	runProvingGround(t, problems, false)
}

func runProvingGround(t *testing.T, suite []problem, planned bool) {
	runBenchmark(t, suite, planned, false)
}

func runBenchmark(t *testing.T, suite []problem, planned, recovery bool) {
	runSuite(t, suite, planned, recovery, false)
}

func runSuite(t *testing.T, suite []problem, planned, recovery, reserve bool) {
	runMeasured(t, suite, planned, recovery, reserve, nil)
}

type previewFactory func(*provingGround, *meter, *previewStats) func(string) error

func runMeasured(t *testing.T, suite []problem, planned, recovery, reserve bool, preview previewFactory) {
	port := os.Getenv("HORIZON_PROVING_PORT")
	if port == "" {
		t.Skip("requires dedicated loopback SIN")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	size := 4096
	switch os.Getenv("HORIZON_PROVING_CTX") {
	case "", "4096":
	case "16384":
		size = 16384
	default:
		t.Fatal("expected 4096 or 16384")
	}
	id := os.Getenv("HORIZON_PROVING_MODEL")
	if id == "" {
		t.Fatal("set HORIZON_PROVING_MODEL")
	}
	httpClient := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer httpClient.CloseIdleConnections()
	client := model.NewClient(model.Config{BaseURL: fmt.Sprintf("http://127.0.0.1:%d/v1", n), Model: id, SINContext: size, SINForgeLink: true, MaxTokens: 512}, httpClient)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	err = client.Verify(ctx)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	type total struct {
		Phase                      string
		Attempts, Verified         int
		Seconds, VerifiedPerSecond float64
	}
	sums := []total{{Phase: "cold"}, {Phase: "repeat"}, {Phase: "all"}}
	for _, p := range suite {
		for phase := 0; phase < 2; phase++ {
			g, prompt := prepareProblem(t, p)
			m := &meter{client: client}
			var editor agent.Tool = ruleEditor{tools.NewEditFile(g.dir, 128), g}
			var checker agent.Tool = g
			var extra *previewStats
			if recovery {
				paths := make([]string, len(p.rules))
				for i, r := range p.rules {
					paths[i] = r.file
				}
				plan := newRecovery(g.dir, paths)
				if preview != nil {
					extra = &previewStats{}
					plan.preview = preview(g, m, extra)
				}
				editor, checker = trackedTool{editor, plan, false}, trackedTool{checker, plan, true}
				if reserve {
					plan.domain = true
					r := newReserve(plan, func() int { return len(m.Prompt) })
					editor, checker = reservedTool{editor, r, false}, reservedTool{checker, r, true}
					prompt += "\n" + reserveGuide + "\n" + plan.next()
				} else {
					prompt += "\n" + plan.guide(t) + "\n" + plan.next()
				}
			} else if planned {
				paths := make([]string, len(p.rules))
				initial := make([]string, len(p.rules))
				for i, r := range p.rules {
					paths[i] = r.file
					initial[i] = r.initial
				}
				plan := newEditPlan(editor, paths)
				editor = plan
				guide := plan.guidance(t, initial)
				prompt += "\n" + guide + "\n" + plan.next()
			}
			engine := agent.NewEngineWithBudget(m, []agent.Tool{editor, checker}, agent.Budget{MaxSteps: 8, MaxToolCalls: 10, MaxContextTokens: size - 512})
			engine.SetSingleCallProtocol(recovery || planned || os.Getenv("HORIZON_PROVING_LEGACY") != "1")
			engine.SetWorkspaceInstructions("Revision " + p.name + ". " + ruleInstructions)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			toolErrors := 0
			g.start = time.Now()
			text, runErr := engine.Run(ctx, prompt, func(e agent.Event) {
				if e.Kind == agent.EventToolFailed {
					toolErrors++
				}
			})
			correct := g.verify() == nil
			elapsed := time.Since(g.start)
			outcome := "verified"
			switch {
			case ctx.Err() != nil:
				outcome = "timeout"
			case runErr != nil:
				outcome = "engine_error"
			case !correct:
				outcome = "incorrect"
			case !g.passed:
				outcome = "unchecked"
			case strings.TrimSpace(text) != "DONE":
				outcome = "unfinished"
			}
			cancel()
			for _, i := range []int{phase, 2} {
				s := &sums[i]
				s.Attempts++
				s.Seconds += elapsed.Seconds()
				if outcome == "verified" {
					s.Verified++
				}
				s.VerifiedPerSecond = float64(s.Verified) / s.Seconds
			}
			provingJSON(t, struct {
				Task, Phase, Outcome     string
				UnparsedCalls            int
				Context                  int
				Millis                   int64
				FirstUsefulMS            *int64
				Correct, Checked         bool
				FailedChecks, ToolErrors int
				Cached, Prompt, Output   []int
				Preview                  *previewStats `json:",omitempty"`
			}{p.name, sums[phase].Phase, outcome, strings.Count(text, "<tool_call>"), size, elapsed.Milliseconds(), g.first, correct, g.passed, g.failures, toolErrors, m.Cached, m.Prompt, m.Output, extra})
		}
	}
	for _, s := range sums {
		provingJSON(t, s)
	}
	if s := sums[2]; s.Verified != s.Attempts {
		t.Errorf("verified %d/%d attempts", s.Verified, s.Attempts)
	}
}
