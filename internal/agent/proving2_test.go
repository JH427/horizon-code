package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/JH427/horizon-code/internal/tools"
)

// Different domains, same interpreter, independent downstream contracts.
var extraProblems = []problem{
	{"pixels", "Decode an unsigned RGB332 pixel. Reduce x to its low byte y. Return the unsigned red (top three bits), green (middle three bits), and blue (bottom two bits) channel values in separate files. Ignore any bits above the low byte in every stage.", []rule{
		{"pixel.rule", "0", func(x int) int { return x & 255 }},
		{"red.rule", "0", func(y int) int { return (y >> 5) & 7 }},
		{"green.rule", "0", func(y int) int { return (y >> 2) & 7 }},
		{"blue.rule", "0", func(y int) int { return y & 3 }},
	}},
	{"rotation", "Fix the music sequencer. Advance the zero-based beat x by three beats, wrapping around a 16-beat loop to produce y. Report the zero-based bar within that loop (four beats per bar) and the one-based beat within its bar. Both displays must wrap even for y beyond one loop.", []rule{
		{"advance.rule", "(x+2)%16", func(x int) int { return (x + 3) & 15 }},
		{"bar.rule", "y/4", func(y int) int { return (y >> 2) & 3 }},
		{"beat.rule", "y%4", func(y int) int { return (y & 3) + 1 }},
	}},
	{"calibration", "Consolidate the duplicated sensor calibration in calibrated.rule. Preserve both readouts but migrate them to consume only the calibrated value y. Preserve integer truncation at the same stage.", []rule{
		{"calibrated.rule", "0", func(x int) int { return (3*x + 2) / 5 }},
		{"gauge.rule", "((3*x+2)/5)*8+1", func(y int) int { return 8*y + 1 }},
		{"alarm.rule", "((3*x+2)/5)%7", func(y int) int { return y % 7 }},
	}},
}

// An advisory worklist. It knows only the public paths and successful writes,
// not stage correctness, reference expressions or even the problem domain.
type editPlan struct {
	tools.Tool
	paths    []string
	changed  map[string]bool
	ordered  bool
	existing map[string]bool
}

func newEditPlan(editor tools.Tool, paths []string) *editPlan {
	return &editPlan{Tool: editor, paths: paths, changed: make(map[string]bool)}
}

func (p *editPlan) next() string {
	for i, path := range p.paths {
		if !p.changed[path] {
			hint := ""
			if p.ordered && !p.existing[path] {
				hint = "Use only x as the input. "
				if i > 0 {
					hint = "Use only y as the input, independently over 0..1000. Do NOT repeat the first stage. "
				}
				hint += "Match old_text exactly. Parenthesize a whole integer quotient before scaling: a*(b/c) differs from a*b/c. "
			}
			return hint + fmt.Sprintf("Next action: edit_file on %s only. Send a single call and stop. Wait for its result before continuing.", path)
		}
	}
	return "Next action: call check_rules with {} only. Wait for its result. Repair any failure one file at a time, then check again. Reply DONE only after PASS."
}

func (p *editPlan) Run(ctx context.Context, raw []byte) (tools.Result, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return tools.Result{}, fmt.Errorf("read planned path: %w", err)
	}
	result, err := p.Tool.Run(ctx, raw)
	if err == nil && result.Changed {
		p.changed[a.Path] = true
		result.Content += "\n" + p.next()
	}
	return result, err
}

func allProblems() []problem {
	return append(append([]problem(nil), problems...), extraProblems...)
}

func TestProvingGroundII(t *testing.T) {
	runProvingGround(t, allProblems(), true)
}

func TestProvingPlanTracksWritesNotAnswers(t *testing.T) {
	g, _ := prepareProblem(t, problems[0])
	plan := newEditPlan(ruleEditor{tools.NewEditFile(g.dir, 128), g}, []string{"cartons.rule", "fee.rule"})
	edit := func(file, old, replacement string) (tools.Result, error) {
		raw, err := json.Marshal(map[string]string{"path": file, "old_text": old, "new_text": replacement})
		if err != nil {
			t.Fatal(err)
		}
		return plan.Run(t.Context(), raw)
	}
	start := plan.next()
	if !strings.Contains(start, "cartons.rule") {
		t.Fatal(start)
	}
	for _, path := range []string{"../escape.rule", "cartons.rule"} {
		if _, err := edit(path, "missing", "42"); err == nil || plan.next() != start {
			t.Fatal("advanced on rejected edit", path)
		}
	}
	// A changed but incorrect file advances the checklist, never verification.
	r, err := edit("cartons.rule", "0", "42")
	if err != nil || !strings.Contains(r.Content, "fee.rule") || g.first != nil {
		t.Fatalf("first change: %v %v", r, err)
	}
	r, err = edit("fee.rule", "0", "43")
	if err != nil || !strings.Contains(r.Content, "check_rules") || r.Verified {
		t.Fatalf("second change: %v %v", r, err)
	}
	if _, err := g.Run(t.Context(), []byte(`{}`)); err == nil || g.passed {
		t.Fatal("bad files passed")
	}
	if _, err := edit("cartons.rule", "42", "41"); err != nil {
		t.Fatal("cannot revisit changed file:", err)
	}
}

// New expressions can benefit from operand-order reminders. For an existing
// expression, do not bias a repair toward inserting a new quotient.
func (p *editPlan) guidance(t *testing.T, initial []string) string {
	t.Helper()
	const base = "Use integer arithmetic only. Do not use calls, conditionals, bitwise operators, or floating point. Respect integer division order."
	switch os.Getenv("HORIZON_PROVING_GUIDE") {
	case "queue":
		return base
	case "", "adaptive":
		p.existing = make(map[string]bool)
		for i, path := range p.paths {
			p.existing[path] = initial[i] != "0"
		}
	case "order":
	default:
		t.Fatal("unknown HORIZON_PROVING_GUIDE")
	}
	p.ordered = true
	if p.existing[p.paths[0]] {
		return base
	}
	return base + " Silently check boundary cases before your single edit."
}

func TestProvingHints(t *testing.T) {
	for _, mode := range []string{"queue", "order", ""} {
		t.Setenv("HORIZON_PROVING_GUIDE", mode)
		p := newEditPlan(nil, []string{"first.rule", "second.rule"})
		p.guidance(t, []string{"0", "0"})
		if strings.Contains(p.next(), "only x") != (mode != "queue") {
			t.Fatal("wrong first input hint", mode)
		}
		p.changed["first.rule"] = true
		if strings.Contains(p.next(), "only y") != (mode != "queue") {
			t.Fatal("wrong downstream hint", mode)
		}
	}
}

func TestProvingAdaptiveHints(t *testing.T) {
	t.Setenv("HORIZON_PROVING_GUIDE", "adaptive")
	p := newEditPlan(nil, []string{"head.rule", "tail.rule"})
	p.guidance(t, []string{"x+1", "0"})
	if strings.Contains(p.next(), "quotient") {
		t.Fatal("biased repair")
	}
	p.changed["head.rule"] = true
	if !strings.Contains(p.next(), "only y") {
		t.Fatal("missing independent-stage hint")
	}
}
