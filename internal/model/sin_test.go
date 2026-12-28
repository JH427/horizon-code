package model

import (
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
