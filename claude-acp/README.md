> **This v2 kit is discontinued. Use [`docker.io/sbx/claude-acp`](https://hub.docker.com/r/sbx/claude-acp) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=claude-acp` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# claude-acp

Run the Claude ACP adapter inside a Docker Sandbox.

This is a v2 mixin for the built-in `claude` sandbox agent. It adds
`/home/agent/.local/bin/claude-acp`, a small launcher that runs
`@agentclientprotocol/claude-agent-acp` with `CLAUDE_CODE_EXECUTABLE=claude`.

## Authentication

`claude-acp` inherits Anthropic authentication from the built-in `claude`
sandbox agent.

For non-interactive API-key auth, seed the Anthropic credential with `sbx`
before creating the sandbox:

```console
echo "$ANTHROPIC_API_KEY" | sbx secret set -g anthropic
```

You can also import a detected host environment variable:

```console
sbx secret import anthropic
```

For Claude subscription or console login, the Claude ACP adapter advertises
terminal auth methods to ACP clients that support `_meta["terminal-auth"]`.
Those clients should run the advertised auth command in the same sandbox
context, separate from the adapter's JSON-RPC stdio stream. Normal ACP adapter
sessions still run without a TTY; only the advertised auth handoff is
terminal-oriented.

If an Anthropic API key is configured through `sbx`, terminal auth is not
needed. If you add an API key after a sandbox has already been created, recreate
the sandbox so the built-in `claude` kit can refresh its Claude settings.

## Usage

Create a sandbox from its published OCI artifact on Docker Hub:

```console
sbx create --kit "docker.io/sbx/claude-acp-kit:latest" --name my-task claude /path/to/task
```

Or from a git URL targeting this repo:

```console
sbx create --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=claude-acp" --name my-task claude /path/to/task
```

Run the adapter over stdio:

```console
sbx exec -i my-task /home/agent/.local/bin/claude-acp
```

Do not allocate a TTY for ACP sessions; the adapter expects newline-delimited
JSON-RPC on stdin/stdout.

## References

- [Kit spec](spec.yaml)
- [Credential bindings](../skills/kit-author/topics/bindings.md)
