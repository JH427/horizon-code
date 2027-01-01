package agent_test

import (
	"fmt"
	"testing"
	"time"
)

func TestProvingGroundV(t *testing.T) { runMeasured(t, allProblems(), false, true, true, stagePreview) }
func TestProvingGroundVPrevious(t *testing.T) {
	runMeasured(t, transferSuite, false, true, true, stagePreview)
}
func TestProvingGroundVRecent(t *testing.T) {
	runMeasured(t, reserveTransfer, false, true, true, stagePreview)
}

type previewStats struct {
	Checks, Inputs, Failures, Skipped int
	Nanos                             int64
}

// Only the trusted checker sees the fixture. The worklist receives at most
// the ordinary first error, never the oracle, solution or a verification bit.
func stagePreview(g *provingGround, m *meter, stats *previewStats) func(string) error {
	return func(path string) error {
		// Step six has room for a full check and DONE, but not another edit.
		if len(m.Prompt) >= 6 {
			stats.Skipped++
			return nil
		}
		for i, r := range g.rules {
			if path != r.file {
				continue
			}
			input := "y"
			if i == 0 {
				input = "x"
			}
			start := time.Now()
			err := checkRuleCounted(g.dir, r, input, &stats.Inputs)
			stats.Nanos += time.Since(start).Nanoseconds()
			stats.Checks++
			if err != nil {
				stats.Failures++
			}
			return err
		}
		return fmt.Errorf("unlisted stage")
	}
}
