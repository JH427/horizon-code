package agent_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JH427/horizon-code/internal/tools"
)

var reserveTransfer = []problem{
	{"shelves", "Shelf positions repeat every 35 books. Convert the zero-based book index x to its zero-based position y within the shelf. Report the one-based row (five books per row) and zero-based column within the row. Both coordinates must wrap for later shelves.", []rule{
		{"position.rule", "0", func(x int) int { return x - 35*(x/35) }},
		{"row.rule", "0", func(y int) int { return (y%35)/5 + 1 }},
		{"column.rule", "0", func(y int) int { return y % 5 }},
	}},
	{"rebate", "Fix both billing bugs. Apply a rebate of one sixth of x cents rounded down, keeping the remaining balance y. Split the balance equally among four customers and report the amount due from each customer rounded up to a whole cent.", []rule{
		{"balance.rule", "x*5/6", func(x int) int { return x - x/6 }},
		{"share.rule", "y/4", func(y int) int { return (y + 3) / 4 }},
	}},
	{"dispatch", "Extract the repeated dispatch calculation into dispatch.rule as y and migrate both readouts to consume only y. Preserve both outputs including all rounding.", []rule{
		{"dispatch.rule", "0", func(x int) int { return (x + 8) / 9 }},
		{"staff.rule", "2*((x+8)/9)+1", func(y int) int { return 2*y + 1 }},
		{"cost.rule", "((x+8)/9)*11", func(y int) int { return 11 * y }},
	}},
}

func TestProvingGroundIVTransfer(t *testing.T) { runSuite(t, reserveTransfer, false, true, true) }

func TestReserveContracts(t *testing.T) {
	witnesses := [][]string{{"x%35", "(y/5)%7+1", "y%5"}, {"x-x/6", "(y+3)/4"}, {"(x+8)/9", "2*y+1", "11*y"}}
	for i, p := range reserveTransfer {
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

func TestReserveRetries(t *testing.T) {
	g, _ := prepareProblem(t, problems[0])
	g.start = time.Now()
	used := 1
	state := newRecovery(g.dir, []string{"cartons.rule", "fee.rule"})
	state.domain = true
	plan := newReserve(state, func() int { return used })
	edit := reservedTool{trackedTool{ruleEditor{tools.NewEditFile(g.dir, 128), g}, state, false}, plan, false}
	check := reservedTool{trackedTool{g, state, true}, plan, true}
	for _, step := range []int{1, 3} {
		used = step
		r, err := check.Run(t.Context(), []byte(`{}`))
		if err == nil || r.Verified || strings.Contains(r.Content, "Repeated failure") != (step == 3) {
			t.Fatalf("unexpected guidance after step %d", step)
		}
		used++
		if used == 2 {
			if _, err := edit.Run(t.Context(), []byte(`{"path":"cartons.rule","old_text":"0","new_text":"42"}`)); err != nil {
				t.Fatal(err)
			}
		}
	}
	used = 5
	if _, err := edit.Run(t.Context(), []byte(`{"path":"cartons.rule","old_text":"42","new_text":"(x+11)/12"}`)); err != nil {
		t.Fatal(err)
	}
	used = 6
	r, err := edit.Run(t.Context(), []byte(`{"path":"fee.rule","old_text":"0","new_text":"7*y+4*((y+4)/5)"}`))
	if err != nil || !strings.Contains(r.Content, "check_rules") || g.passed {
		t.Fatal("missing reserved check")
	}
	used = 7
	bad := []byte(`{"path":"fee.rule","old_text":"7*y+4*((y+4)/5)","new_text":"0"}`)
	if r, err := edit.Run(t.Context(), bad); err == nil || r.Changed {
		t.Fatal("late mutation")
	}
	if r, err := check.Run(t.Context(), []byte(`{}`)); err != nil || !r.Verified || r.Content != "PASS" {
		t.Fatal("reserved verification lost")
	}
	used = 8
	if r, err := edit.Run(t.Context(), bad); err == nil || r.Changed || !g.passed {
		t.Fatal("final mutation")
	}
}
