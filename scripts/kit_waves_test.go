package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The shape kit-waves.sh promises. The numbers are written here a second
// time on purpose: a test that read them from the script would agree with any
// value somebody typed there.
const (
	waveSize = 10
	// GitHub allows one matrix 256 jobs, and a wave is one of them.
	maxWaves = 256
)

// runKitWaves runs scripts/kit-waves.sh with KITS set to kits and returns
// stdout, stderr and the exit code. A nil error from Run is exit 0.
func runKitWaves(t *testing.T, kits string, env ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs("kit-waves.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(), "GITHUB_OUTPUT=", "KITS="+kits)
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run %s: %v", script, err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// parseWaves reads the two lines kit-waves.sh prints, `waves=<JSON array>` and
// `wave-count=<n>`, and returns the kits of each wave in order. It fails unless
// `waves` is what a workflow reads it as: an array of {wave, kits} entries
// numbered from 1, where `kits` is a string that holds a JSON array of one to
// waveSize names, and `wave-count` is the number of entries.
func parseWaves(t *testing.T, out string) [][]string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "waves=") || !strings.HasPrefix(lines[1], "wave-count=") {
		t.Fatalf("want a `waves=` line and then a `wave-count=` line, got:\n%s", out)
	}
	var entries []struct {
		Wave int    `json:"wave"`
		Kits string `json:"kits"`
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimPrefix(lines[0], "waves=")))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		t.Fatalf("waves is not a JSON array of {wave, kits}: %q: %v", lines[0], err)
	}
	if entries == nil {
		t.Fatalf("waves is %q, want an array", lines[0])
	}
	if want := fmt.Sprintf("wave-count=%d", len(entries)); lines[1] != want {
		t.Fatalf("got %q for %d waves, want %q", lines[1], len(entries), want)
	}
	waves := make([][]string, 0, len(entries))
	for i, entry := range entries {
		if entry.Wave != i+1 {
			t.Fatalf("entry %d is wave %d, want %d", i, entry.Wave, i+1)
		}
		var wave []string
		if err := json.Unmarshal([]byte(entry.Kits), &wave); err != nil {
			t.Fatalf("kits of wave %d is not a JSON array of names: %q: %v", entry.Wave, entry.Kits, err)
		}
		if len(wave) == 0 || len(wave) > waveSize {
			t.Fatalf("wave %d holds %d kits, want 1 to %d", entry.Wave, len(wave), waveSize)
		}
		waves = append(waves, wave)
	}
	return waves
}

// kitNames returns n names in reverse order, followed by the first few again,
// so the input is both unsorted and holds duplicates.
func kitNames(n int) []string {
	names := make([]string, 0, n+3)
	for i := n; i >= 1; i-- {
		names = append(names, fmt.Sprintf("kit-%04d", i))
	}
	for i := 1; i <= n && i <= 3; i++ {
		names = append(names, fmt.Sprintf("kit-%04d", i))
	}
	return names
}

func sortedUnique(names []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func TestKitWaves(t *testing.T) {
	for _, n := range []int{0, 1, 10, 11, 85, 101, waveSize * maxWaves} {
		names := kitNames(n)
		asJSON, err := json.Marshal(names)
		if err != nil {
			t.Fatal(err)
		}
		inputs := map[string]string{
			"JSON":  string(asJSON),
			"plain": strings.Join(names, " \n\t"),
			// A blank before the first name is not a kit: counted as one, it
			// would take a place in wave 1.
			"plain after blanks": "\n \t" + strings.Join(names, "\n"),
		}
		for form, input := range inputs {
			t.Run(fmt.Sprintf("%d kits, %s", n, form), func(t *testing.T) {
				stdout, stderr, code := runKitWaves(t, input)
				if code != 0 {
					t.Fatalf("exit %d, stderr: %s", code, stderr)
				}
				waves := parseWaves(t, stdout)
				want := sortedUnique(names)
				// No wave without a kit, and none past the last kit.
				if wantWaves := (len(want) + waveSize - 1) / waveSize; len(waves) != wantWaves {
					t.Errorf("%d waves, want %d", len(waves), wantWaves)
				}
				got := []string{}
				for i, wave := range waves {
					// A wave is full before the next one holds anything.
					wantLen := len(want) - len(got)
					if wantLen > waveSize {
						wantLen = waveSize
					}
					if len(wave) != wantLen {
						t.Errorf("wave %d holds %d kits, want %d", i+1, len(wave), wantLen)
					}
					got = append(got, wave...)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("waves joined = %v, want %v", got, want)
				}
			})
		}
	}
}

// One wave more than a matrix holds is an error, never a silently dropped kit.
func TestKitWaves_TooManyWaves(t *testing.T) {
	names := kitNames(waveSize*maxWaves + 1)
	asJSON, err := json.Marshal(names)
	if err != nil {
		t.Fatal(err)
	}
	for form, input := range map[string]string{"JSON": string(asJSON), "plain": strings.Join(names, "\n")} {
		t.Run(form, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output")
			stdout, stderr, code := runKitWaves(t, input, "GITHUB_OUTPUT="+output)
			if code != 1 {
				t.Fatalf("exit %d, want 1; stderr: %s", code, stderr)
			}
			if want := "2561 kits make 257 waves of 10, and one matrix holds 256 at most"; !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, want)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
			if body, err := os.ReadFile(output); err == nil && len(body) != 0 {
				t.Errorf("GITHUB_OUTPUT = %q, want nothing", body)
			}
		})
	}
}

// The order is byte order whatever locale the caller runs under, so a wave
// holds the same kits on a runner and on a laptop.
//
// The caller's locale may not be installed on the machine that runs this test,
// and sort then falls back to byte order by itself. So the test does not rely
// on the order alone: a `sort` put first on PATH records the LC_ALL it is
// started with, and that has to be C.
func TestKitWaves_SortIgnoresTheLocale(t *testing.T) {
	realSort, err := exec.LookPath("sort")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	seen := filepath.Join(dir, "lc_all")
	wrapper := "#!/bin/sh\nprintf '%s\\n' \"${LC_ALL-unset}\" >> \"$SORT_LC_ALL\"\nexec \"$REAL_SORT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "sort"), []byte(wrapper), 0755); err != nil {
		t.Fatal(err)
	}
	names := []string{"b", "B", "a_b", "a-b", "a.b", "a", "Z", "a1"}
	stdout, stderr, code := runKitWaves(t, strings.Join(names, " "), "LC_ALL=en_US.UTF-8", "LANG=en_US.UTF-8",
		"PATH="+dir+":"+os.Getenv("PATH"), "REAL_SORT="+realSort, "SORT_LC_ALL="+seen)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	want := sortedUnique(names)
	if got := parseWaves(t, stdout)[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("wave 1 = %v, want %v", got, want)
	}
	body, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("the script did not run sort: %v", err)
	}
	if got := strings.TrimSpace(string(body)); got != "C" {
		t.Errorf("sort ran with LC_ALL=%q, want C", got)
	}
}

// The exact two lines, so a workflow can read `waves` as a matrix and pass the
// `kits` of an entry on as-is. They are added to what $GITHUB_OUTPUT already
// holds.
func TestKitWaves_GitHubOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "output")
	const earlier = "earlier=1\n"
	if err := os.WriteFile(output, []byte(earlier), 0644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runKitWaves(t, `["goose","claude"]`, "GITHUB_OUTPUT="+output)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	if want := `waves=[{"wave":1,"kits":"[\"claude\",\"goose\"]"}]` + "\nwave-count=1\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	body, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != earlier+stdout {
		t.Errorf("GITHUB_OUTPUT = %q, want what it held and then stdout: %q", body, earlier+stdout)
	}
}

// No kit is no wave: an empty array, which a workflow must not turn into a
// matrix, and the count it checks first.
func TestKitWaves_NoKit(t *testing.T) {
	for _, input := range []string{"", " \n\t", "[]"} {
		t.Run(fmt.Sprintf("%q", input), func(t *testing.T) {
			stdout, stderr, code := runKitWaves(t, input)
			if code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr)
			}
			if want := "waves=[]\nwave-count=0\n"; stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
		})
	}
}

func TestKitWaves_RejectsJSONThatIsNotAListOfNames(t *testing.T) {
	for _, input := range []string{`[1]`, `["a b"]`, `[""]`, `[["a"]]`, `[`, `["a"] ["b"]`} {
		t.Run(input, func(t *testing.T) {
			stdout, stderr, code := runKitWaves(t, input)
			if code != 2 {
				t.Fatalf("exit %d, want 2; stderr: %s", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
		})
	}
}

// A jq that fails while the waves are built fails the script. It must not
// print `waves=` with no value next to a `wave-count` that says there are
// waves: the lane's job would then fail on a matrix it cannot read.
func TestKitWaves_FailsWhenJqFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "jq"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "output")
	// A plain list, so the first jq the script runs is the one that builds the waves.
	stdout, stderr, code := runKitWaves(t, "goose claude", "GITHUB_OUTPUT="+output, "PATH="+dir+":"+os.Getenv("PATH"))
	if code == 0 {
		t.Fatalf("exit 0 although jq failed; stdout: %s stderr: %s", stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
	if body, err := os.ReadFile(output); err == nil && len(body) != 0 {
		t.Errorf("GITHUB_OUTPUT = %q, want nothing", body)
	}
}

// Every lane is one job: a matrix over the waves that calls the reusable
// workflow holding the per-kit jobs. `max-parallel: 1` is what makes the waves
// run one at a time, and `fail-fast: false` what lets the waves after a failed
// kit run. A lane that lost either would still be green. So would a nightly
// lane that no longer needed both gating lanes: it would run next to them, and
// the run would be four lanes wide instead of two.
func TestKitWaves_EveryLaneRunsOneWaveAtATime(t *testing.T) {
	lanes := []struct {
		workflow string // file in .github/workflows
		job      string // the lane's job
		name     string // its legs are <name>-<wave>
		outputs  string // where the slicer's `waves` and `wave-count` are read from
		needs    string // the jobs it waits for
	}{
		{"tck.yml", "conformance-waves", "conformance", "needs.detect-changes.outputs.", "detect-changes"},
		{"tck.yml", "e2e-rc", "e2e-rc", "needs.detect-changes.outputs.", "detect-changes, prepare-sbx-rc"},
		{"tck.yml", "e2e-nightly-classic", "e2e-nightly-classic", "needs.detect-changes.outputs.", "detect-changes, conformance-waves, e2e-rc, prepare-sbx-nightly"},
		{"tck.yml", "e2e-nightly-runtime", "e2e-nightly-runtime", "needs.detect-changes.outputs.", "detect-changes, conformance-waves, e2e-rc, prepare-sbx-nightly"},
		{"build-and-publish-kits.yml", "kit-on-shell", "kit-on-shell", "needs.detect-changes.outputs.on-shell-", "detect-changes, verify-versions, shell"},
		{"build-and-publish-kits.yml", "kit", "kit", "needs.detect-changes.outputs.", "detect-changes, verify-versions"},
		{"hub-overview.yml", "overview", "overview", "needs.resolve.outputs.", "resolve"},
	}
	dir := filepath.Join("..", ".github", "workflows")
	listed := map[string][]string{}
	for _, l := range lanes {
		listed[l.workflow] = append(listed[l.workflow], l.job)
		t.Run(l.workflow+" "+l.job, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join(dir, l.workflow))
			if err != nil {
				t.Fatal(err)
			}
			// The job, from its key to the next line that is not part of it.
			block := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(l.job) + `:\n(?:    .*\n|\n)*`).FindString(string(body))
			if block == "" {
				t.Fatalf("no job %s", l.job)
			}
			for _, want := range []string{
				"    needs: [" + l.needs + "]\n",
				"    strategy:\n      fail-fast: false\n      max-parallel: 1\n      matrix:\n        include: ${{ fromJson(" + l.outputs + "waves) }}\n",
				// A matrix over no wave is an error, so the job is skipped then.
				l.outputs + "wave-count != '0'",
				"    name: " + l.name + "-${{ matrix.wave }}\n",
				"      kits: ${{ matrix.kits }}\n",
			} {
				if !strings.Contains(block, want) {
					t.Errorf("job %s has no %q", l.job, strings.TrimSpace(want))
				}
			}
		})
	}

	// A job that turns a list of waves into a matrix, however it spells it,
	// and is not listed above is a lane nobody checked.
	reader := regexp.MustCompile(`(?m)^  ([A-Za-z0-9_-]+):\n(?:    .*\n|\n)*?    .*(?i:fromjson)\([^)]*waves\).*\n`)
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no workflow in %s", dir)
	}
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var jobs []string
		for _, m := range reader.FindAllStringSubmatch(string(body), -1) {
			jobs = append(jobs, m[1])
		}
		want := listed[filepath.Base(file)]
		sort.Strings(jobs)
		sort.Strings(want)
		if !reflect.DeepEqual(jobs, want) {
			t.Errorf("%s: the jobs with a matrix over waves are %v, and this test lists %v", filepath.Base(file), jobs, want)
		}
	}
}
