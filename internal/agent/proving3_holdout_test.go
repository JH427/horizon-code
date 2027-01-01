package agent_test

import (
	"os"
	"path/filepath"
	"testing"
)

// Fixed before evaluating the selected development mode. Only the task
// descriptions, paths and initial file contents appear in the live prompts.
var transferSuite = []problem{
	{"deposit", "Calculate the refundable deposit in cents y for x returned glass bottles worth 9 cents each. The receipt shows whole euros and the remaining cents in separate files.", []rule{
		{"deposit.rule", "0", func(x int) int { return 9 * x }},
		{"euros.rule", "0", func(y int) int { return y / 100 }},
		{"cents.rule", "0", func(y int) int { return y - 100*(y/100) }},
	}},
	{"nesting", "Count all small boxes in x cases, each containing six large boxes with four small boxes apiece. Set y to that count. The packing line puts the small boxes into trays of ten. How many trays are needed, including any partially filled tray?", []rule{
		{"small.rule", "0", func(x int) int { return 24 * x }},
		{"trays.rule", "0", func(y int) int { return (y + 9) / 10 }},
	}},
	{"badges", "Correct the badge printer. The counter x starts at zero. Badge number y should start at one and increase by one. Assign a color slot by taking the remainder of the badge number divided by six, counting slots from zero.", []rule{
		{"number.rule", "x+2", func(x int) int { return x + 1 }},
		{"color.rule", "(y+1)%6", func(y int) int { return y - 6*(y/6) }},
	}},
	{"warehouse", "Fix the warehouse allocation. Deduct a 10 percent reserve from x units, rounding the reserve down, leaving y units. Allocate whole bundles of eight units and count the unpacked leftovers.", []rule{
		{"available.rule", "x*9/10", func(x int) int { return x - x/10 }},
		{"bundles.rule", "(y+7)/8", func(y int) int { return y / 8 }},
		{"unpacked.rule", "y%7", func(y int) int { return y - 8*(y/8) }},
	}},
	{"coordinates", "Move the shared squaring operation into square.rule. Keep both previous geometric calculations equivalent, using the shared result y in each consumer.", []rule{
		{"square.rule", "0", func(x int) int { return x * x }},
		{"area.rule", "x*x/2", func(y int) int { return y / 2 }},
		{"surface.rule", "6*x*x", func(y int) int { return 6 * y }},
	}},
	{"batching", "Move the repeated batch-count computation into shared.rule as y. Migrate all three consumers to the new input, preserving their previous results.", []rule{
		{"shared.rule", "0", func(x int) int { return (x + 2) / 3 }},
		{"weight.rule", "7*((x+2)/3)", func(y int) int { return y * 7 }},
		{"labels.rule", "((x+2)/3)+4", func(y int) int { return y + 4 }},
		{"cycle.rule", "((x+2)/3)%2", func(y int) int { return y & 1 }},
	}},
}

func TestProvingGroundIIITransfer(t *testing.T) { runBenchmark(t, transferSuite, false, true) }

// Offline positive and negative controls only. The live planner must never
// see these witnesses; each downstream function has its own 0..1000 domain.
func TestTransferContracts(t *testing.T) {
	solutions := [][]string{
		{"9*x", "y/100", "y%100"},
		{"x*6*4", "(y+9)/10"},
		{"x+1", "y%6"},
		{"x-x/10", "y/8", "y%8"},
		{"x*x", "y/2", "6*y"},
		{"(x+2)/3", "7*y", "y+4", "y%2"},
	}
	if len(solutions) != len(transferSuite) {
		t.Fatal("missing fixture")
	}
	for i, p := range transferSuite {
		if len(solutions[i]) != len(p.rules) {
			t.Fatal(p.name, "missing witness")
		}
		g, _ := prepareProblem(t, p)
		for j, r := range p.rules {
			if g.check(j) == nil {
				t.Fatal(p.name, r.file, "already passed")
			}
			if err := os.WriteFile(filepath.Join(g.dir, r.file), []byte(solutions[i][j]), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := g.verify(); err != nil {
			t.Fatal(p.name, err)
		}
	}
}
