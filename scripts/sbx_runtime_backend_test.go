package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRuntimeBackend runs scripts/sbx-runtime-backend.sh with a fake sbx first
// on PATH. The fake appends its arguments to a log, one call per line. Its
// `diagnose` prints diagnosis on stdout, and $SBX_DIAGNOSIS_STDERR on stderr
// when a test sets it; a call whose subcommand is failOn exits 1. It returns
// the logged calls, the script's output, and its error.
func runRuntimeBackend(t *testing.T, diagnosis, failOn string, env ...string) ([]string, string, error) {
	t.Helper()
	script, err := filepath.Abs("sbx-runtime-backend.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fake := `#!/bin/sh
printf '%s\n' "$*" >> "$SBX_LOG"
[ "$3" = diagnose ] && printf '%s\n' "$SBX_DIAGNOSIS"
[ "$3" = diagnose ] && [ -n "${SBX_DIAGNOSIS_STDERR-}" ] && printf '%s\n' "$SBX_DIAGNOSIS_STDERR" >&2
[ "$3" != "$SBX_FAIL_ON" ]
`
	if err := os.WriteFile(filepath.Join(dir, "sbx"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "log")
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "APP_NAME=", "SBX_LOG="+log, "SBX_DIAGNOSIS="+diagnosis, "SBX_FAIL_ON="+failOn)
	cmd.Env = append(cmd.Env, env...)
	out, runErr := cmd.CombinedOutput()
	calls := []string{}
	if body, err := os.ReadFile(log); err == nil {
		calls = strings.Split(strings.TrimSpace(string(body)), "\n")
	}
	return calls, string(out), runErr
}

func TestRuntimeBackend(t *testing.T) {
	for _, tt := range []struct {
		name, diagnosis string
		pass            bool
	}{
		{"JSON key and value", `{"version":"v1","backend": "runtime"}`, true},
		{"JSON, no space, other letter case", `{"Backend":"Runtime"}`, true},
		{"JSON over several lines", "{\n  \"daemon\": {\n    \"backend\": \"runtime\"\n  }\n}", true},
		{"plain text inside a JSON value", `{"checks":[{"detail":"Backend: RUNTIME"}]}`, true},
		{"plain text, not JSON", "daemon: running\nbackend: runtime", true},
		{"the classic backend", `{"backend": "classic"}`, false},
		{"the setting read back is not the backend in use", `{"feature.runtime-backend": true}`, false},
		{"runtime named, but not as the backend", `{"runtime": "containerd", "backend": "classic"}`, false},
		{"the backend asked for is not the backend in use", `{"requested_backend":"runtime","active_backend":"classic"}`, false},
		{"a value that only starts with runtime", `{"backend":"runtime-fallback-classic"}`, false},
		{"a value that goes on after runtime", `{"container":{"backend":"runtime v2 (runc)"},"sandbox":{"backend":"classic"}}`, false},
		{"another backend, with a remark that names Runtime", `{"checks":[{"detail":"backend: classic (runtime was requested)"}]}`, false},
		{"no output", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls, out, err := runRuntimeBackend(t, tt.diagnosis, "")
			want := []string{
				"--app-name sbx-kits-contrib-tck settings set feature.runtime-backend true",
				"--app-name sbx-kits-contrib-tck daemon restart",
				"--app-name sbx-kits-contrib-tck diagnose --format json",
			}
			if strings.Join(calls, "\n") != strings.Join(want, "\n") {
				t.Fatalf("sbx calls = %q, want %q", calls, want)
			}
			if tt.pass {
				if err != nil {
					t.Fatalf("script failed: %v\n%s", err, out)
				}
				return
			}
			if err == nil {
				t.Fatalf("script passed on %q\n%s", tt.diagnosis, out)
			}
			if !strings.Contains(out, "backend not proven") {
				t.Errorf("output does not say \"backend not proven\":\n%s", out)
			}
			if tt.diagnosis != "" && !strings.Contains(out, tt.diagnosis) {
				t.Errorf("output does not show what the diagnosis said:\n%s", out)
			}
		})
	}
}

// A diagnosis that exits non-zero for another reason still names the backend.
func TestRuntimeBackend_DiagnosisIsJudgedOnItsOutput(t *testing.T) {
	if _, out, err := runRuntimeBackend(t, `{"backend": "runtime"}`, "diagnose"); err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	_, out, err := runRuntimeBackend(t, `{"backend": "classic"}`, "diagnose")
	if err == nil || !strings.Contains(out, "backend not proven") {
		t.Fatalf("want a \"backend not proven\" failure, got err %v\n%s", err, out)
	}
}

// Only stdout is the diagnosis. A diagnosis that fails and names the backend
// in an error message or a hint on stderr has proven nothing.
func TestRuntimeBackend_StderrIsNotTheDiagnosis(t *testing.T) {
	const hint = "error: unknown flag --format; hint: in the settings, set backend: runtime"
	_, out, err := runRuntimeBackend(t, "", "diagnose", "SBX_DIAGNOSIS_STDERR="+hint)
	if err == nil || !strings.Contains(out, "backend not proven") {
		t.Fatalf("want a \"backend not proven\" failure, got err %v\n%s", err, out)
	}
	if !strings.Contains(out, hint) {
		t.Errorf("what sbx wrote on stderr is not in the output:\n%s", out)
	}
}

// A build that refuses the setting, or a daemon that does not come back,
// fails there: nothing after it runs.
func TestRuntimeBackend_StopsAtTheFirstFailingCommand(t *testing.T) {
	for failOn, wantCalls := range map[string]int{"settings": 1, "daemon": 2} {
		t.Run(failOn, func(t *testing.T) {
			calls, out, err := runRuntimeBackend(t, `{"backend": "runtime"}`, failOn)
			if err == nil {
				t.Fatalf("script passed although `sbx %s` failed\n%s", failOn, out)
			}
			if len(calls) != wantCalls {
				t.Errorf("sbx was called %d times, want %d: %q", len(calls), wantCalls, calls)
			}
		})
	}
}

func TestRuntimeBackend_AppName(t *testing.T) {
	calls, out, err := runRuntimeBackend(t, `{"backend": "runtime"}`, "", "APP_NAME=other")
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	for _, call := range calls {
		if !strings.HasPrefix(call, "--app-name other ") {
			t.Errorf("call %q is not scoped to APP_NAME", call)
		}
	}
}
