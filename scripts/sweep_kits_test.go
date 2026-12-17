package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runSweepKits runs scripts/sweep-kits.sh over the kit-dependents fixture
// root, which holds real kit directories and one stray directory that is not
// a kit. It returns stdout, stderr and the exit code.
func runSweepKits(t *testing.T, kits string, env ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs("sweep-kits.sh")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join("testdata", "kit-dependents", "root"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(), "KIT_ROOT="+root, "GITHUB_OUTPUT=", "KITS="+kits)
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

func TestSweepKits(t *testing.T) {
	const all = `kits=["bare","both","cred","dockerbuild","dockio","dq","foons","ghcr","idx","inline","inlinecred","lead","lower","nofile","plainarg","plat","qcred","qdock","qshell","recipedf","scripts","shell","shell-docker","sq"]` + "\n"
	cases := []struct {
		name string
		kits string
		want string
	}{
		{name: "no list is every kit, and never the stray directory", kits: "", want: all},
		{name: "a list of blanks is no list", kits: " \n, ", want: all},
		{name: "one kit", kits: "shell", want: `kits=["shell"]` + "\n"},
		{
			name: "spaces, commas and new lines separate; the result is sorted and unique",
			kits: "shell-docker, bare\nshell,bare",
			want: `kits=["bare","shell","shell-docker"]` + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output")
			stdout, stderr, code := runSweepKits(t, tc.kits, "GITHUB_OUTPUT="+output)
			if code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
			body, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != tc.want {
				t.Errorf("GITHUB_OUTPUT = %q, want %q", body, tc.want)
			}
		})
	}
}

// A name typed by hand that is not a kit stops the sweep. `stray` is a
// directory in the fixture root without a descriptor, `shel` is the start of a
// real kit's name and `shellx` starts with one (a name has to match as a
// whole), and `*` must stay a name, not become every file in the directory.
func TestSweepKits_RejectsWhatIsNotAKit(t *testing.T) {
	for _, kits := range []string{"nope", "shell nope", "stray", "shel", "shellx", "*"} {
		t.Run(kits, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output")
			stdout, stderr, code := runSweepKits(t, kits, "GITHUB_OUTPUT="+output)
			if code != 1 {
				t.Fatalf("exit %d, want 1; stdout: %s", code, stdout)
			}
			fields := strings.Fields(kits)
			bad := fields[len(fields)-1]
			if want := "not a kit in this repository: " + bad; !strings.Contains(stderr, want) {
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

// sweepRoot makes a kit root that holds one directory per name, each with a
// descriptor named after it.
func sweepRoot(t *testing.T, names ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range names {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, name+".yaml"), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A kit's name is matched letter for letter. `a.b` is a kit here, and read as
// a pattern its dot would stand for any character and let `axb` through.
func TestSweepKits_AKitNameIsNotAPattern(t *testing.T) {
	root := sweepRoot(t, "a.b")
	if stdout, stderr, code := runSweepKits(t, "a.b", "KIT_ROOT="+root); code != 0 || stdout != `kits=["a.b"]`+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want the kit a.b", code, stdout, stderr)
	}
	stdout, stderr, code := runSweepKits(t, "axb", "KIT_ROOT="+root)
	if code != 1 || stdout != "" {
		t.Fatalf("exit %d, stdout %q; want exit 1 and nothing", code, stdout)
	}
	if want := "not a kit in this repository: axb"; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

// When discovery refuses the root (here a kit with a reserved name), there is
// no list to sweep: the script fails and prints no `kits=` line, with or
// without names typed by hand.
func TestSweepKits_FailsWhenDiscoveryFails(t *testing.T) {
	root := sweepRoot(t, "good", "bad-kit")
	for _, kits := range []string{"", "good"} {
		t.Run("KITS="+kits, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output")
			stdout, stderr, code := runSweepKits(t, kits, "KIT_ROOT="+root, "GITHUB_OUTPUT="+output)
			if code != 1 {
				t.Fatalf("exit %d, want 1; stdout: %s stderr: %s", code, stdout, stderr)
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
