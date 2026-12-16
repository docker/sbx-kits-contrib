package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runHubPullLogin runs scripts/hub-pull-login.sh with a fake docker first on
// PATH. The fake logs each call with the password it read on stdin, and fails
// its first $DOCKER_FAILS calls. It returns the logged calls, the script's
// output, and its error.
func runHubPullLogin(t *testing.T, fails string, env ...string) ([]string, string, error) {
	t.Helper()
	script, err := filepath.Abs("hub-pull-login.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fake := `#!/bin/sh
printf '%s stdin=%s\n' "$*" "$(cat)" >> "$DOCKER_LOG"
n=$(wc -l < "$DOCKER_LOG")
[ "$n" -gt "$DOCKER_FAILS" ]
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "log")
	cmd := exec.Command(script)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "DOCKER_LOG="+log, "DOCKER_FAILS="+fails,
		"HUB_USERNAME=", "HUB_TOKEN=", "HUB_LOGIN_BACKOFF=0")
	cmd.Env = append(cmd.Env, env...)
	out, runErr := cmd.CombinedOutput()
	calls := []string{}
	if body, err := os.ReadFile(log); err == nil {
		calls = strings.Split(strings.TrimSpace(string(body)), "\n")
	}
	return calls, string(out), runErr
}

func TestHubPullLogin_SignsInWithTheTokenOnStdin(t *testing.T) {
	calls, out, err := runHubPullLogin(t, "0", "HUB_USERNAME= bot\n", "HUB_TOKEN=s3cret \n")
	if err != nil {
		t.Fatalf("want success, got %v\n%s", err, out)
	}
	want := "login --username bot --password-stdin stdin=s3cret"
	if len(calls) != 1 || calls[0] != want {
		t.Fatalf("calls = %q, want one %q", calls, want)
	}
	if strings.Contains(out, "s3cret") {
		t.Fatalf("the token is in the output:\n%s", out)
	}
}

func TestHubPullLogin_DoesNothingWithoutCredentials(t *testing.T) {
	for _, env := range [][]string{nil, {"HUB_USERNAME=bot"}, {"HUB_TOKEN=s3cret"}} {
		calls, out, err := runHubPullLogin(t, "0", env...)
		if err != nil || len(calls) != 0 {
			t.Fatalf("env %q: want no call and success, got %q, %v\n%s", env, calls, err, out)
		}
		if !strings.Contains(out, "::notice::") {
			t.Fatalf("env %q: want a notice, got:\n%s", env, out)
		}
	}
}

func TestHubPullLogin_RetriesAFailedLogin(t *testing.T) {
	calls, out, err := runHubPullLogin(t, "2", "HUB_USERNAME=bot", "HUB_TOKEN=s3cret")
	if err != nil || len(calls) != 3 {
		t.Fatalf("want success on the third call, got %d calls, %v\n%s", len(calls), err, out)
	}
}

func TestHubPullLogin_FailsAfterTheLastAttempt(t *testing.T) {
	calls, out, err := runHubPullLogin(t, "99", "HUB_USERNAME=bot", "HUB_TOKEN=s3cret", "HUB_LOGIN_ATTEMPTS=3")
	if err == nil || len(calls) != 3 {
		t.Fatalf("want failure after 3 calls, got %d calls, %v\n%s", len(calls), err, out)
	}
	if !strings.Contains(out, "::error::") {
		t.Fatalf("want an error annotation, got:\n%s", out)
	}
}
