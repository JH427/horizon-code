package model

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSINRequiresMatchingServer(t *testing.T) {
	for _, metadata := range []string{`"owned_by":"other","meta":{"n_ctx":4096}`, `"owned_by":"sin","meta":{"n_ctx":8192}`, `"owned_by":"sin"`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"data":[{"id":"tiny",%s}]}`, metadata) }))
		client := NewClient(Config{BaseURL: server.URL, Model: "tiny", SINContext: 4096}, server.Client())
		err := client.Verify(t.Context())
		server.Close()
		if err == nil || !strings.Contains(err.Error(), "expected SIN") {
			t.Errorf("metadata %s: %v", metadata, err)
		}
	}
}

func TestSINCompletionBoundAndStreamingError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"error\":{\"message\":\"context exceeded\"}}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := NewClient(Config{BaseURL: server.URL, Model: "tiny", SINContext: 4096, MaxTokens: 512}, server.Client())
	for _, n := range []int{128, 8192} {
		req := Request{InferenceOptions: InferenceOptions{MaxTokens: &n}}
		if got := *client.chatBody(req).MaxTokens; got != min(n, 512) {
			t.Fatalf("override %d got %d", n, got)
		}
	}
	if _, err := client.Stream(t.Context(), Request{}, nil); err == nil || !strings.Contains(err.Error(), "context exceeded") {
		t.Fatalf("stream: %v", err)
	}
}

func TestSINForgeLinkReceipt(t *testing.T) {
	if NewClient(Config{SINForgeLink: true}, nil).chatBody(Request{}).SINPrefix != "" {
		t.Fatal("sent SIN extension to standard provider")
	}
	for _, details := range []string{"", `,"prompt_tokens_details":{}`, `,"prompt_tokens_details":{"cached_tokens":-1}`, `,"prompt_tokens_details":{"cached_tokens":80}`, `,"prompt_tokens_details":{"cached_tokens":48}`} {
		t.Run(details, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body chatRequest
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SINPrefix != "layered" || !body.StreamOptions.IncludeUsage {
					t.Error("expected layered cache request with usage")
				}
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":80,\"total_tokens\":81,\"completion_tokens\":1%s}}\n\ndata: [DONE]\n\n", details)
			}))
			defer server.Close()
			client := NewClient(Config{BaseURL: server.URL, SINForgeLink: true, SINContext: 4096, MaxTokens: 512}, server.Client())
			out, err := client.Stream(t.Context(), Request{}, nil)
			if strings.Contains(details, "48") {
				if err != nil || *out.Usage.PromptDetails.CachedTokens != 48 {
					t.Fatalf("receipt %v", err)
				}
			} else if err == nil {
				t.Error("accepted bad receipt")
			}
		})
	}
}

func TestSINSourceExplicitOnly(t *testing.T) {
	req := Request{Messages: []Message{{Role: "user", Content: "FORGELINK_SOURCE_V1 sha256="}}}
	cfg := Config{SINContext: 16384, SINForgeLink: true, MaxTokens: 2048}
	if NewClient(cfg, nil).chatBody(req).SINPrefix != "layered" {
		t.Fatal("prompt selected source mode")
	}
	cfg.SINSource = true
	body := NewClient(cfg, nil).chatBody(Request{})
	if body.SINPrefix != "source" || *body.MaxTokens != 2048 {
		t.Fatal("expected explicit 16K source mode")
	}
}

func TestSINSourceAdjacentUsers(t *testing.T) {
	msgs := []Message{{Role: "system", Content: "policy"}, {Role: "user", Content: "source and task"}, {Role: "user", Content: "summary"}, {Role: "assistant", Content: "ok"}, {Role: "user", Content: "next"}}
	c := NewClient(Config{SINContext: 16384, SINForgeLink: true, SINSource: true}, nil)
	got := c.chatBody(Request{Messages: msgs}).Messages
	if len(got) != 4 || got[0].Content != "policy" || got[1].Content != "source and task\n\nsummary" || got[3].Content != "next" || msgs[1].Content != "source and task" {
		t.Fatal("summary must remain user data and not modify history")
	}
}
