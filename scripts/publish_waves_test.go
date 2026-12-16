package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The publish workflows spell out one job per wave too, like tck.yml (see
// TestKitWaves_TckWorkflowReadsEveryWave, which also holds kit-waves.sh to
// waveCount). A wave the slicer fills and no job reads would leave its kits
// unpublished, or their Hub pages unsynced, with every job green. A wave that
// does not need the one before it would run side by side with it.
func TestKitWaves_PublishWorkflowsReadEveryWave(t *testing.T) {
	// How a wave job takes its kits: as the `kits` input of a reusable
	// workflow that holds the matrix, or as its own matrix.
	const (
		asInput  = `      kits: \$\{\{ needs\.%s\.outputs\.%s-%d \}\}\n`
		asMatrix = `        kit: \$\{\{ fromJson\(needs\.%s\.outputs\.%s-%d\) \}\}\n`
	)
	lanes := []struct {
		workflow string // file in .github/workflows
		slicer   string // job that runs kit-waves.sh
		step     string // id of the step that runs it
		output   string // the job publishes <output>-<n>
		lane     string // the wave jobs are <lane>-<n>
		reads    string // asInput or asMatrix
	}{
		{"build-and-publish-kits.yml", "detect-changes", "waves", "wave", "kit", asMatrix},
		{"build-and-publish-kits.yml", "detect-changes", "waves-on-shell", "on-shell-wave", "kit-on-shell", asMatrix},
		{"hub-overview.yml", "resolve", "waves", "wave", "overview", asInput},
	}
	for _, l := range lanes {
		t.Run(l.workflow+" "+l.lane, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("..", ".github", "workflows", l.workflow))
			if err != nil {
				t.Fatal(err)
			}
			workflow := string(body)
			for i := 1; i <= waveCount; i++ {
				output := fmt.Sprintf("      %s-%d: ${{ steps.%s.outputs.wave-%d }}\n", l.output, i, l.step, i)
				if !strings.Contains(workflow, output) {
					t.Errorf("%s does not publish %q", l.slicer, strings.TrimSpace(output))
				}
				job := regexp.MustCompile(fmt.Sprintf(`(?m)^  %s-%d:\n(?:    .*\n)*?`+l.reads,
					regexp.QuoteMeta(l.lane), i, regexp.QuoteMeta(l.slicer), regexp.QuoteMeta(l.output), i))
				if !job.MatchString(workflow) {
					t.Errorf("no job %s-%d that passes on %s-%d", l.lane, i, l.output, i)
				}
				if i == 1 {
					continue
				}
				chained := regexp.MustCompile(fmt.Sprintf(`(?m)^  %s-%d:\n    needs: \[.*\b%s-%d\]\n`,
					regexp.QuoteMeta(l.lane), i, regexp.QuoteMeta(l.lane), i-1))
				if !chained.MatchString(workflow) {
					t.Errorf("job %s-%d does not need %s-%d", l.lane, i, l.lane, i-1)
				}
			}
			if extra := fmt.Sprintf("wave-%d", waveCount+1); strings.Contains(workflow, extra) {
				t.Errorf("%s reads %s, which kit-waves.sh never prints", l.workflow, extra)
			}
		})
	}
}
