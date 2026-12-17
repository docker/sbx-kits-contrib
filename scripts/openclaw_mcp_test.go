package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Execute the descriptor's actual hook, not a copy of its jq expression.
func TestOpenClawMCPStartup(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is required to execute the OpenClaw startup hook")
	}
	for _, kit := range []string{"openclaw", "openclaw-mixin"} {
		t.Run(kit, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", kit, kit+".yaml"))
			noError(t, err)
			commands := regexp.MustCompile("(?ms)^        - command: \\|\n(.*?)^          user:").FindAllSubmatch(content, -1)
			var hook string
			for _, command := range commands {
				if strings.Contains(string(command[1]), "openclaw mcp set") {
					for _, line := range strings.Split(string(command[1]), "\n") {
						hook += strings.TrimPrefix(line, "            ") + "\n"
					}
				}
			}
			if hook == "" {
				t.Fatal("MCP startup hook not found")
			}
			for _, tc := range []struct {
				name     string
				url      string
				existing string
				fail     bool
			}{
				{name: "no gateway"},
				{name: "new server", url: "https://gateway.example.test/mcp"},
				{name: "existing server and JSON escaping", url: `https://gateway.example.test/mcp?q="quoted"`, existing: `{"requestTimeoutMs":1500,"transport":"streamable-http","headers":{"X-Custom":"keep"},"enabled":true}`},
				{name: "registration fails", url: "https://gateway.example.test/mcp", fail: true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					fake := `#!/bin/sh
set -eu
case "$*" in
  'config get mcp.servers.mcp-gateway --json')
    cat "$HOME/server.json" 2>/dev/null || exit 1 ;;
  'config get tools.sandbox.tools.alsoAllow --json')
    cat "$HOME/allow.json" ;;
  'mcp set mcp-gateway '*)
    [ "$FAIL_SET" != 1 ] || exit 17
    printf '%s' "$4" > "$HOME/server.json" ;;
  'config set tools.sandbox.tools.alsoAllow '*)
    printf '%s' "$4" > "$HOME/allow.json" ;;
  *) echo "unexpected invocation" >&2; exit 99 ;;
esac
`
					noError(t, os.WriteFile(filepath.Join(dir, "openclaw"), []byte(fake), 0o700))
					noError(t, os.WriteFile(filepath.Join(dir, "allow.json"), []byte(`["existing-tool"]`), 0o600))
					if tc.existing != "" {
						noError(t, os.WriteFile(filepath.Join(dir, "server.json"), []byte(tc.existing), 0o600))
					}
					fail := "0"
					if tc.fail {
						fail = "1"
					}
					for range 2 {
						cmd := exec.CommandContext(t.Context(), "sh", "-c", hook)
						cmd.Env = append(os.Environ(), "HOME="+dir, "PATH="+dir+":"+os.Getenv("PATH"), "MCP_GATEWAY_URL="+tc.url, `MCP_SENTINEL_TOKEN_NAME=sentinel-"quoted"`, "FAIL_SET="+fail)
						out, err := cmd.CombinedOutput()
						if tc.fail {
							if err == nil {
								t.Fatalf("registration unexpectedly succeeded: %s", out)
							}
							continue
						}
						noError(t, err, string(out))
					}
					data, err := os.ReadFile(filepath.Join(dir, "server.json"))
					if tc.url == "" || tc.fail {
						if !errors.Is(err, os.ErrNotExist) {
							t.Fatalf("unexpected server file error: %v", err)
						}
						return
					}
					noError(t, err)
					var server map[string]any
					noError(t, json.Unmarshal(data, &server))
					equal(t, float64(30000), server["requestTimeoutMs"])
					equal(t, tc.url, server["url"])
					equal(t, "streamable-http", server["transport"])
					headers := server["headers"].(map[string]any)
					equal(t, `Bearer sentinel-"quoted"`, headers["Authorization"])
					if tc.existing != "" {
						equal(t, "keep", headers["X-Custom"])
						equal(t, true, server["enabled"])
					}
					allow, err := os.ReadFile(filepath.Join(dir, "allow.json"))
					noError(t, err)
					var tools []string
					noError(t, json.Unmarshal(allow, &tools))
					equal(t, []string{"existing-tool", "mcp-gateway__*"}, tools)
				})
			}
		})
	}
}

func noError(t *testing.T, err error, detail ...string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%v: %v", err, detail)
	}
}
func equal(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("want %#v, got %#v", want, got)
	}
}
