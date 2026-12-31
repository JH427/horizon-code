package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSINOptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, "local Q4.1.gguf")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias.gguf")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	c, err := parseConfig([]string{"-sin-model", alias})
	if err != nil {
		t.Fatal(err)
	}
	if c.model != "local Q4.1" || c.serverCommand != filepath.Join(home, "projects", "sin", "sin") || c.healthURL != "http://127.0.0.1:8090/health" || c.baseURL != "http://127.0.0.1:8090/v1" || !slices.Equal(c.serverArgs, []string{"qwen", path, "--serve", "8090", "--ctx", "4096", "--branch-mib", "64"}) {
		t.Fatalf("unexpected SIN config: %+v", c)
	}
	for _, bad := range []string{"-base-url=https://example.invalid", "-health-url=http://localhost", "-server-command=other", "-model=other", "-sin-port=0", "-sin-ctx=2048", "-sin-ctx=16385", "-sin-branch-mib=-1", "-sin-branch-mib=4097"} {
		if _, err := parseConfig([]string{"-sin-model", alias, bad}); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := parseConfig([]string{"-sin-port=8888"}); err == nil {
		t.Error("SIN option without a model fell back to default launcher")
	}
}

func TestSINPipeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hybrid model.gguf")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-sin-model", path, "-sin-pipeline", "-sin-port=8765", "-sin-command=custom-sin"}
	want := []string{"pipeline", path, "--serve", "8765", "--ctx", "4096", "--tools", "--mtp", "--tile", "16", "--width", "3", "--draft-vocab", "65536", "--prefix-cache"}
	for _, extra := range [][]string{nil, {"-sin-ctx=4096", "-sin-branch-mib=0"}} {
		c, err := parseConfig(slices.Concat(args, extra))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(c.serverArgs, want) || c.serverCommand != "custom-sin" || c.model != "hybrid model" || c.sin.context != 4096 || c.sin.branchMiB != 0 || c.sin.completionLimit() != 512 {
			t.Fatalf("unexpected pipeline config: %+v", c)
		}
	}
	for _, bad := range []string{"-sin-ctx=8192", "-sin-branch-mib=64", "-sin-branch-mib=1", "-seed=1", "-model=other"} {
		if _, err := parseConfig(append(args, bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := parseConfig([]string{"-sin-pipeline"}); err == nil {
		t.Error("accepted pipeline without model")
	}
}

// The child is the test executable, never SIN or a real model.
func TestSINOwnedServer(t *testing.T) {
	if os.Getenv("HORIZON_TEST_SIN_CHILD") == "1" {
		serveFakeSIN(t)
		return
	}
	for _, pipeline := range []bool{false, true} {
		t.Run(fmt.Sprintf("pipeline=%t", pipeline), func(t *testing.T) { testSINOwnedServer(t, pipeline) })
	}
}

func testSINOwnedServer(t *testing.T, pipeline bool) {
	dir := t.TempDir()
	launcher := filepath.Join(dir, "sin")
	path := filepath.Join(dir, "tiny.gguf")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HORIZON_TEST_SIN_CHILD", "1")
	t.Setenv("HORIZON_TEST_BINARY", exe)
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nexec \"$HORIZON_TEST_BINARY\" -test.run '^TestSINOwnedServer$' -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_, port, _ := net.SplitHostPort(addr)
	l.Close()
	c, err := parseConfig([]string{fmt.Sprintf("-sin-pipeline=%t", pipeline), "-sin-model", path, "-sin-command", launcher, "-sin-port", port, "-workspace", dir, "-session-dir", t.TempDir(), "-startup-timeout", "5s", "-prompt", "List files"})
	if err != nil {
		t.Fatal(err)
	}
	var out, logs bytes.Buffer
	if err := run(c, &out, &logs); err != nil || !strings.Contains(out.String(), "found tiny") {
		t.Fatalf("run: %v, output %s, logs %s", err, &out, &logs)
	}
	l, err = net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("server not stopped: %v", err)
	}
	l.Close()
}

func serveFakeSIN(t *testing.T) {
	args := os.Args[slices.Index(os.Args, "--")+1:]
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"status":"ok"}`) })
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"tiny","owned_by":"sin","meta":{"n_ctx":4096}}]}`)
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model     string
			Stream    bool
			MaxTokens int `json:"max_tokens"`
			Messages  []struct{ Role, Content string }
			Tools     []json.RawMessage
			Template  json.RawMessage `json:"chat_template_kwargs"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "tiny" || !req.Stream || req.MaxTokens != 512 || len(req.Tools) == 0 || req.Template != nil || len(req.Messages) == 0 {
			http.Error(w, "unexpected SIN request", 400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		last := req.Messages[len(req.Messages)-1]
		switch {
		case last.Role == "user":
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"list_files","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
		case last.Role == "tool" && strings.Contains(last.Content, "tiny.gguf"):
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"found tiny"},"finish_reason":"stop"}]}`)
		default:
			http.Error(w, "missing tool result", 400)
			return
		}
		fmt.Fprint(w, "\n"+`data: {"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010}}`+"\n\ndata: [DONE]\n\n")
	})
	t.Fatal(http.ListenAndServe("127.0.0.1:"+args[3], mux))
}

func TestSINForgeLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.gguf")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-sin-model", path, "-sin-forgelink"}
	if _, err := parseConfig(args); err == nil {
		t.Fatal("accepted conventional backend")
	}
	c, err := parseConfig(append(args, "-sin-pipeline"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pipeline", path, "--serve", "8090", "--ctx", "4096", "--tools", "--mtp", "--tile", "128", "--width", "3", "--draft-vocab", "65536", "--prefix-cache", "--quad", "--forgelink"}
	if !c.sin.forgeLink || !slices.Equal(c.serverArgs, want) {
		t.Fatalf("wrong launcher: %v", c.serverArgs)
	}
}
