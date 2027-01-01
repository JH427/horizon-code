package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JH427/horizon-code/internal/tools"
)

func TestProvingGroundIII(t *testing.T) { runBenchmark(t, allProblems(), false, true) }

const recoveryGuide = `Use only integer + - * / % and parentheses. Preserve evaluation order: division truncates before any multiplication outside it. Resolve each stage over its entire input range independently. Silently test boundary values. Follow the next action, exactly ONE tool call and no text per reply.`

// Only listed paths, successful writes and the public check_rules error
// are visible to the planner. Do not consult a hidden target or the meter.
type recoveryPlan struct {
	dir     string
	paths   []string
	touched map[string]bool
	repair  string
	domain  bool
	preview func(string) error
}

func newRecovery(dir string, paths []string) *recoveryPlan {
	return &recoveryPlan{dir: dir, paths: paths, touched: make(map[string]bool)}
}

func (p *recoveryPlan) guide(t *testing.T) string {
	t.Helper()
	switch os.Getenv("HORIZON_PROVING_RECOVERY") {
	case "current":
		return recoveryGuide
	case "", "domain":
		p.domain = true
	default:
		t.Fatal("unknown recovery guidance")
	}
	return "Use integer arithmetic only: + - * / % and parentheses. Division truncates before scaling. Each stage is checked separately at EVERY value 0..1000, even those a previous stage cannot produce. Keep each result in the requested range. No explanations."
}

func (p *recoveryPlan) next() string {
	for i, path := range p.paths {
		if p.repair != "" && path != p.repair || p.repair == "" && p.touched[path] {
			continue
		}
		input := "y"
		if i == 0 {
			input = "x"
		}
		data, err := os.ReadFile(filepath.Join(p.dir, path))
		if err != nil {
			return "State unavailable. Do not guess."
		}
		if p.domain {
			state, _ := json.Marshal(struct {
				Path    string `json:"path"`
				OldText string `json:"old_text"`
			}{path, string(data)})
			return fmt.Sprintf("Next action: edit_file using exactly %s and supply new_text. Only variable: %s, independent 0..1000. Use the entire range, NOT just reachable values. Change the expression. ONE call only, then wait.", state, input)
		}
		record, _ := json.Marshal(struct {
			Path    string
			OldText string `json:"Old_text"`
			Input   string
		}{path, string(data), input})
		return fmt.Sprintf("%s\nNext action: edit_file on %s only. Copy current old_text exactly. Use only %s (0..1000) as the variable. Do not repeat an unchanged edit. Stop after this one call.", record, path, input)
	}
	return "Next action: check_rules with {} only. Stop and wait. Reply DONE only after PASS."
}

type trackedTool struct {
	tools.Tool
	plan         *recoveryPlan
	verification bool
}

func (t trackedTool) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	result, err := t.Tool.Run(ctx, raw)
	if ctx.Err() != nil {
		return result, err
	}
	p := t.plan
	if t.verification {
		if err == nil {
			return result, nil
		}
		for _, path := range p.paths {
			if strings.HasPrefix(err.Error(), path+":") {
				p.repair = path
				break
			}
		}
	} else if err == nil && result.Changed {
		var a struct {
			Path string `json:"path"`
		}
		if e := json.Unmarshal(raw, &a); e != nil {
			return result, fmt.Errorf("track edit: %w", e)
		}
		p.touched[a.Path] = true
		if p.repair == a.Path {
			p.repair = ""
		}
		if p.preview != nil {
			if failure := p.preview(a.Path); failure != nil {
				p.repair = a.Path
				result.Content += "\nSTAGE CHECK FAILED: " + failure.Error() + "\nFix the saved expression now. Silently test your replacement on the counterexample. The full check_rules call is still required."
			}
		}
	}
	result.Content += "\n" + p.next()
	return result, err
}

// A failed verifier can redirect the plan only via its ordinary error text.
// Editing must never mark the problem as checked, even for a correct write.
func TestRecoveryAfterFailedCheck(t *testing.T) {
	g, _ := prepareProblem(t, problems[0])
	g.start = time.Now()
	p := newRecovery(g.dir, []string{"cartons.rule", "fee.rule"})
	edit := trackedTool{ruleEditor{tools.NewEditFile(g.dir, 128), g}, p, false}
	check := trackedTool{g, p, true}
	replace := func(file, old, new string) (tools.Result, error) {
		args, _ := json.Marshal(map[string]string{"path": file, "old_text": old, "new_text": new})
		return edit.Run(t.Context(), args)
	}
	before := p.next()
	if _, err := replace("../other.rule", "0", "42"); err == nil || p.next() != before {
		t.Fatal("advanced on unauthorized path")
	}
	for _, path := range p.paths {
		r, err := replace(path, "0", "42")
		if err != nil || r.Verified || g.passed || g.failures != 0 || p.repair != "" || strings.Contains(r.Content, "want ") {
			t.Fatal("hidden feedback before check")
		}
	}
	r, err := check.Run(t.Context(), []byte(`{}`))
	if err == nil || p.repair != "cartons.rule" || !strings.Contains(r.Content, "42") || g.passed {
		t.Fatal("missing first repair")
	}
	r, err = replace("cartons.rule", "0", "10")
	if err == nil || r.Changed || !strings.Contains(r.Content, "42") || p.repair != "cartons.rule" {
		t.Fatal("lost current state on mismatch")
	}
	if _, err := replace("cartons.rule", "42", "(x+11)/12"); err != nil || p.repair != "" || g.passed {
		t.Fatal("repair skipped recheck")
	}
	if _, err := check.Run(t.Context(), []byte(`{}`)); err == nil || p.repair != "fee.rule" {
		t.Fatal("missing second repair")
	}
	if _, err := replace("fee.rule", "42", "7*y+4*((y+4)/5)"); err != nil || g.passed {
		t.Fatal("editor approved a solution")
	}
	if r, err := check.Run(t.Context(), []byte(`{}`)); err != nil || !r.Verified || !g.passed || r.Content != "PASS" {
		t.Fatal("verified result not preserved")
	}
}
