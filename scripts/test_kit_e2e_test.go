package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runE2E runs the real test-kit-e2e.sh on a mixin declaring requires, with a
// fake sbx at its CLI boundary so no credentials, images, or sandbox daemon
// are needed. The fake reports blocked, when set, as the one blocked host in
// the sandbox's policy log. It returns the arguments the script passed to
// `sbx run`, the script's output, and its error.
func runE2E(t *testing.T, requires, override, blocked string) ([]string, string, error) {
	t.Helper()
	root := t.TempDir()
	write := func(name, content string, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, script := range []string{"test-kit-e2e.sh", "discover-kits.sh", "check-kit-name.sh"} {
		body, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		write("scripts/"+script, string(body), 0755)
	}
	write("mixin/mixin.yaml", "schemaVersion: '3'\nkind: mixin\n"+requires+"\n", 0644)
	write("agent/agent.yaml", "schemaVersion: '3'\nkind: workload\nprovides: [agent]\n", 0644)
	// Migrated agent directories remain as README-only redirects. Their
	// presence must not make discovery select a workload that cannot run.
	write("claude/README.md", "This workload moved to DHI.\n", 0644)
	write("bin/sbx", `#!/bin/sh
case "$3 $4" in
run\ *) printf '%s\n' "$@" > "$SBX_RUN_ARGS" ;;
"policy log")
  if [ -n "$SBX_BLOCKED" ]; then
    printf 'BLOCKED REQUESTS\nSANDBOX TYPE HOST PROXY RULE REASON\n%s network %s network policy blocked\n\nALLOWED REQUESTS\n' "$5" "$SBX_BLOCKED"
  fi ;;
esac
`, 0755)
	argsFile := filepath.Join(root, "run-args")
	cmd := exec.Command("bash", filepath.Join(root, "scripts/test-kit-e2e.sh"), "mixin")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"), "SBX_RUN_ARGS="+argsFile, "SBX_BLOCKED="+blocked, "E2E_HOST="+override, "KIT_ARGS=", "KEEP_SANDBOX=", "ALLOW_BLOCKED=", "POLICY=deny-all")
	out, runErr := cmd.CombinedOutput()
	body, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("sbx run was not called: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimSpace(string(body)), "\n"), string(out), runErr
}

func TestE2EMixinWorkload(t *testing.T) {
	// A package requirement needs the neutral DHI fallback; a named workload
	// or an explicit override must still take precedence over that fallback.
	for _, tt := range []struct {
		name, requires, override, want string
	}{
		{"package requirements", `requires: ["deb/curl", "deb/docker-ce"]`, "", "docker.io/sbx/shell:latest"},
		{"named workload", `requires: ["agent"]`, "", "./agent"},
		{"explicit override", `requires: ["deb/docker-ce"]`, "dhi.io/custom:latest", "dhi.io/custom:latest"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			args, out, err := runE2E(t, tt.requires, tt.override, "")
			if err != nil {
				t.Fatalf("e2e script: %v\n%s", err, out)
			}
			if got := args[len(args)-2]; got != tt.want {
				t.Fatalf("workload passed to sbx run = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestE2EEgressCheck(t *testing.T) {
	// A blocked SRV lookup of the sandbox's own proxy is not the kit's
	// egress; any other blocked host the kit doesn't declare fails the run.
	for _, tt := range []struct {
		name, blocked string
		pass          bool
	}{
		{"proxy SRV lookup", "_http._tcp.gateway.docker.internal", true},
		{"proxy SRV lookup over TLS", "_https._tcp.gateway.docker.internal", true},
		{"undeclared host", "example.com:443", false},
		{"SRV lookup of another host", "_http._tcp.example.com", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, out, err := runE2E(t, `requires: ["deb/curl"]`, "", tt.blocked)
			if tt.pass && err != nil {
				t.Fatalf("e2e script failed: %v\n%s", err, out)
			}
			if !tt.pass {
				if err == nil {
					t.Fatalf("e2e script passed with %s blocked\n%s", tt.blocked, out)
				}
				if !strings.Contains(out, "reached hosts it does not declare") {
					t.Fatalf("e2e script failed for another reason\n%s", out)
				}
			}
		})
	}
}
