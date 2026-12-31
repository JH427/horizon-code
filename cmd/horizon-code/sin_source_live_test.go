package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JH427/horizon-code/internal/model"
)

// Opt-in, trusted dedicated SIN server only. No model tool calls are executed.
func TestSINSourceLive(t *testing.T) {
	port := os.Getenv("HORIZON_SOURCE_PORT")
	if port == "" {
		t.Skip("requires dedicated FORGELINK server")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	client := model.NewClient(model.Config{BaseURL: fmt.Sprintf("http://127.0.0.1:%d/v1", n), Model: os.Getenv("HORIZON_SOURCE_MODEL"), SINContext: 16384, SINForgeLink: true, SINSource: true, MaxTokens: 24}, &http.Client{Transport: &http.Transport{}, CheckRedirect: rejectSINRedirect})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	if err := client.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("table.txt", []byte(strings.Repeat("3+2;", 1100)), 0600); err != nil {
		t.Fatal(err)
	}
	paths := sourcePaths{"table.txt", "config.txt"}
	for i, code := range []string{"ORANGE", "ORANGE", "PURPLE", "PURPLE"} {
		if err := root.WriteFile("config.txt", []byte("color="+code), 0600); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		snapshot, err := paths.snapshot(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		task := []string{"Read the color value in config.txt. Reply with the uppercase word alone, no punctuation.", "Which color does config.txt specify? Return just the uppercase value without punctuation."}[i%2]
		out, err := client.Stream(ctx, model.Request{Messages: []model.Message{{Role: "system", Content: "Answer only the requested value from the supplied project files."}, {Role: "user", Content: snapshot + task}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		restored := *out.Usage.PromptDetails.CachedTokens
		ok := strings.TrimSpace(out.Text) == code && len(out.ToolCalls) == 0
		t.Logf("turn=%d prompt=%d restored=%d ms=%d correct=%t", i, out.Usage.PromptTokens, restored, time.Since(start).Milliseconds(), ok)
		if !ok || out.Usage.PromptTokens <= 4096 || (i%2 == 0 && restored != 0) || (i%2 == 1 && restored <= 4096) {
			t.Error("source continuation or boundary mismatch")
		}
	}
}
