package agent_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/JH427/horizon-code/internal/tools"
)

func TestProvingGroundIV(t *testing.T)         { runSuite(t, allProblems(), false, true, true) }
func TestProvingGroundIVPrevious(t *testing.T) { runSuite(t, transferSuite, false, true, true) }

const reserveGuide = `Use integer arithmetic only: + - * / % and parentheses. Preserve the order of operations: round each specified quantity before combining it. Each stage is checked separately at EVERY value 0..1000. For a bounded cyclic component, divide away lower places then use remainder by the component's range to discard higher places. Silently test both endpoints. Reserve two of eight replies for check_rules and DONE. No explanations.`

// The meter counts model replies, not successful tool calls. No more writes
// once the only possible successful suffix is check_rules followed by DONE.
type reservePlan struct {
	state    *recoveryPlan
	used     func() int
	failures map[string]int
}

func newReserve(state *recoveryPlan, used func() int) *reservePlan {
	return &reservePlan{state, used, make(map[string]int)}
}

type reservedTool struct {
	tools.Tool
	plan  *reservePlan
	check bool
}

func (t reservedTool) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	p := t.plan
	remaining := 8 - p.used()
	if !t.check && remaining < 2 {
		return tools.Result{}, fmt.Errorf("edit withheld: reserve check_rules and DONE; do not claim success without PASS")
	}
	r, err := t.Tool.Run(ctx, raw)
	if ctx.Err() != nil || r.Verified {
		return r, err
	}
	if remaining < 3 {
		if p.state.repair != "" {
			r.Content = "No repair and recheck fit. Report failure, not DONE."
		} else {
			r.Content = "No edits left. Call check_rules with {} now, then DONE only on PASS."
		}
		return r, err
	}
	if t.check && err != nil && p.state.repair != "" {
		path := p.state.repair
		p.failures[path]++
		if p.failures[path] > 1 {
			r.Content += "\nRepeated failure on this file. Discard the previous approach. Reconstruct from the original contract, not a correction constant."
		}
		r.Content += fmt.Sprintf("\n%d replies left including check_rules and DONE. Silently substitute the failing input into your replacement. Check rounding order and output range. Send only the single edit.", remaining)
	}
	return r, err
}
