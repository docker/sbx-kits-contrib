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
	"strconv"
	"strings"
	"testing"
)

// The shape kit-waves.sh promises. The numbers are written here a second
// time on purpose: a test that read them from the script would agree with any
// value somebody typed there.
const (
	waveSize  = 10
	waveCount = 10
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

// parseWaves reads the `wave-<n>=<JSON array>` lines and returns the waves in
// order. It fails unless the lines are exactly wave-1 .. wave-<waveCount>.
func parseWaves(t *testing.T, out string) [][]string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != waveCount {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), waveCount, out)
	}
	waves := make([][]string, 0, waveCount)
	for i, line := range lines {
		prefix := fmt.Sprintf("wave-%d=", i+1)
		if !strings.HasPrefix(line, prefix) {
			t.Fatalf("line %d = %q, want it to start with %q", i+1, line, prefix)
		}
		wave := []string{}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &wave); err != nil {
			t.Fatalf("line %d is not a JSON array: %q: %v", i+1, line, err)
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
		names = append(names, fmt.Sprintf("kit-%03d", i))
	}
	for i := 1; i <= n && i <= 3; i++ {
		names = append(names, fmt.Sprintf("kit-%03d", i))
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
	for _, n := range []int{0, 1, 10, 11, 85, 100} {
		names := kitNames(n)
		asJSON, err := json.Marshal(names)
		if err != nil {
			t.Fatal(err)
		}
		inputs := map[string]string{
			"JSON":  string(asJSON),
			"plain": strings.Join(names, " \n\t"),
			// A blank before the first name is not a kit: counted as one, it
			// would take a place in wave 1 and push the last kit out.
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

// One kit more than the waves hold is an error, never a silently dropped kit.
func TestKitWaves_TooManyKits(t *testing.T) {
	names := kitNames(waveSize*waveCount + 1)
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
			if want := "101 kits do not fit in 10 waves of 10 (100 at most)"; !strings.Contains(stderr, want) {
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

// Compact arrays, one line per wave, so a workflow can pass a wave on as-is.
// They are added to what $GITHUB_OUTPUT already holds.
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
	want := "wave-1=[\"claude\",\"goose\"]\nwave-2=[]\n"
	if !strings.HasPrefix(stdout, want) {
		t.Errorf("stdout = %q, want it to start with %q", stdout, want)
	}
	body, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != earlier+stdout {
		t.Errorf("GITHUB_OUTPUT = %q, want what it held and then stdout: %q", body, earlier+stdout)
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
// print `wave-N=` with no value: a workflow reads that as a wave that holds
// kits, and the wave's job then fails on it instead of being skipped.
func TestKitWaves_FailsWhenJqFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "jq"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "output")
	// A plain list, so the first jq the script runs is the one that builds a wave.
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

// YAML cannot loop, so tck.yml spells out one job per wave and lane. A wave
// the slicer fills and no job reads would leave its kits untested with every
// check green, so the two counts have to agree. A wave that does not need the
// one before it would run side by side with it, so the chain is checked too:
// each wave needs the wave before it in its lane, the first wave of a nightly
// lane needs the last wave of both gating lanes, and every e2e wave needs the
// one job that prepares sbx for its lane.
func TestKitWaves_TckWorkflowReadsEveryWave(t *testing.T) {
	script, err := os.ReadFile("kit-waves.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^WAVE_COUNT=(\d+)$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("kit-waves.sh sets no WAVE_COUNT")
	}
	count, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if count != waveCount {
		t.Fatalf("kit-waves.sh has WAVE_COUNT=%d and this test expects %d; change both", count, waveCount)
	}
	body, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "tck.yml"))
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(body)
	lanes := []string{"conformance", "e2e-rc", "e2e-nightly-classic", "e2e-nightly-runtime"}
	afterGating := fmt.Sprintf("conformance-%d, e2e-rc-%d", count, count)
	for i := 1; i <= count; i++ {
		output := fmt.Sprintf("wave-%d: ${{ steps.waves.outputs.wave-%d }}\n", i, i)
		if !strings.Contains(workflow, output) {
			t.Errorf("detect-changes does not publish %q", strings.TrimSpace(output))
		}
		for _, lane := range lanes {
			job := regexp.MustCompile(fmt.Sprintf(`(?m)^  %s-%d:\n(?:    .*\n)*?      kits: \$\{\{ needs\.detect-changes\.outputs\.wave-%d \}\}\n`, regexp.QuoteMeta(lane), i, i))
			if !job.MatchString(workflow) {
				t.Errorf("no job %s-%d that passes on wave-%d", lane, i, i)
			}
			needs := "detect-changes"
			switch {
			case i > 1:
				needs += fmt.Sprintf(", %s-%d", lane, i-1)
			case strings.HasPrefix(lane, "e2e-nightly-"):
				needs += ", " + afterGating
			}
			// Every e2e wave also needs the job that prepares sbx for its
			// lane once.
			switch {
			case lane == "e2e-rc":
				needs += ", prepare-sbx-rc"
			case strings.HasPrefix(lane, "e2e-nightly-"):
				needs += ", prepare-sbx-nightly"
			}
			if want := fmt.Sprintf("  %s-%d:\n    needs: [%s]\n", lane, i, needs); !strings.Contains(workflow, want) {
				t.Errorf("job %s-%d does not have `needs: [%s]`", lane, i, needs)
			}
		}
	}
	if extra := fmt.Sprintf("wave-%d", count+1); strings.Contains(workflow, extra) {
		t.Errorf("tck.yml reads %s, which kit-waves.sh never prints", extra)
	}
}

// GitHub refuses a workflow file whose tree of reusable-workflow calls is over
// its limit, and then no job of that file runs on any event. Its documentation
// puts the limit at 50 "unique" reusable workflows, but the total a refusal
// reports ("too many workflows are referenced, total: N, limit: M") has been
// the number of calls where one file was called more than once. Counted that
// way a file called from ten wave jobs counts ten times, and so does every
// call it makes itself. Each wave is one call per lane, so this is what stops
// WAVE_COUNT, or one more lane, or one more level of nesting.
func TestKitWaves_WorkflowsStayUnderTheReusableWorkflowLimit(t *testing.T) {
	const limit = 50
	dir := filepath.Join("..", ".github", "workflows")
	// A job that calls a reusable workflow: `uses:` at the indentation of a
	// job's keys. A step's `uses:` sits deeper and names an action.
	call := regexp.MustCompile(`(?m)^    uses: \./\.github/workflows/(\S+)$`)
	var calls func(file string, depth int) int
	calls = func(file string, depth int) int {
		if depth > 10 {
			t.Fatalf("%s is nested more than 10 levels deep", file)
		}
		body, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range call.FindAllStringSubmatch(string(body), -1) {
			n += 1 + calls(m[1], depth+1)
		}
		return n
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no workflow in %s", dir)
	}
	for _, file := range files {
		name := filepath.Base(file)
		n := calls(name, 0)
		t.Logf("%s: %d calls of reusable workflows", name, n)
		if n > limit {
			t.Errorf("%s makes %d calls of reusable workflows, nested ones included; GitHub refuses a file over %d", name, n, limit)
		}
	}
}
