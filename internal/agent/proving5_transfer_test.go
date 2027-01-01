package agent_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JH427/horizon-code/internal/tools"
)

var previewTransfer = []problem{
	{"mileage", "Fix both odometer readouts. Convert x tenths of a mile to whole miles y, discarding fractions. Report only the tens digit of the whole miles, ignoring higher digits.", []rule{
		{"miles.rule", "(x+5)/10", func(x int) int { return x / 10 }},
		{"digit.rule", "y/10", func(y int) int { return (y % 100) / 10 }},
	}},
	{"orchard", "A picker collects x apples. Remove one seventh of the apples for samples, rounding the number removed down. Let y be the count left. Count the full baskets of nine and the number of loose apples separately.", []rule{
		{"remaining.rule", "0", func(x int) int { return x - x/7 }},
		{"baskets.rule", "0", func(y int) int { return y / 9 }},
		{"loose.rule", "0", func(y int) int { return y - 9*(y/9) }},
	}},
}

func TestProvingGroundVTransfer(t *testing.T) {
	runMeasured(t, previewTransfer, false, true, true, stagePreview)
}

func TestPreviewContracts(t *testing.T) {
	witnesses := [][]string{{"x/10", "(y/10)%10"}, {"x-x/7", "y/9", "y%9"}}
	for i, p := range previewTransfer {
		g, _ := prepareProblem(t, p)
		for j, r := range p.rules {
			if g.check(j) == nil {
				t.Fatal(r.file, "already correct")
			}
			if err := os.WriteFile(filepath.Join(g.dir, r.file), []byte(witnesses[i][j]), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := g.verify(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreviewBoundaries(t *testing.T) {
	g, _ := prepareProblem(t, problems[0])
	g.start = time.Now()
	p := newRecovery(g.dir, []string{"cartons.rule", "fee.rule"})
	p.domain = true
	m := &meter{}
	stats := &previewStats{}
	p.preview = stagePreview(g, m, stats)
	edit := trackedTool{ruleEditor{tools.NewEditFile(g.dir, 128), g}, p, false}
	run := func(args string) tools.Result {
		m.Prompt = append(m.Prompt, 1)
		r, err := edit.Run(t.Context(), []byte(args))
		if err != nil || !r.Changed || r.Verified || g.passed || g.failures != 0 {
			t.Fatalf("unexpected verification or write failure: %v", err)
		}
		return r
	}
	if _, err := edit.Run(t.Context(), []byte(`{"path":"../other","old_text":"0","new_text":"1"}`)); err == nil || stats.Checks != 0 {
		t.Fatal("preview on invalid path")
	}
	r := run(`{"path":"cartons.rule","old_text":"0","new_text":"x/12"}`)
	if stats.Checks != 1 || stats.Inputs != 2 || stats.Failures != 1 || p.repair != "cartons.rule" || !strings.Contains(r.Content, g.check(0).Error()) || strings.Contains(r.Content, "fee.rule") {
		t.Fatal("expected only the public first failure", r.Content)
	}
	r = run(`{"path":"cartons.rule","old_text":"x/12","new_text":"(x+11)/12"}`)
	if p.repair != "" || stats.Inputs != 1003 || !strings.Contains(r.Content, "fee.rule") || strings.Contains(r.Content, "STAGE CHECK FAILED") {
		t.Fatal("did not advance after repair")
	}
	run(`{"path":"fee.rule","old_text":"0","new_text":"("}`)
	if stats.Inputs != 1003 || stats.Failures != 2 {
		t.Fatal("parse error counted arithmetic")
	}
	m.Prompt = make([]int, 5)
	run(`{"path":"fee.rule","old_text":"(","new_text":"7*y+4*((y+4)/5)"}`)
	if stats.Checks != 3 || stats.Skipped != 1 {
		t.Fatal("preview during reserved window")
	}
	if r, err := g.Run(t.Context(), []byte(`{}`)); err != nil || !r.Verified || !g.passed {
		t.Fatal("explicit full check lost")
	}
}
