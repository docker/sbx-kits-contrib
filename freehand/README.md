> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# freehand

A workload kit for [Freehand](https://github.com/microsoft/FreeHand), Microsoft's
agent harness that gives a frontier model one `bash` tool, a short prompt and
control over its own context. Freehand has no sandbox of its own; this kit
gives it one. It runs `freehand` when you attach, and the real credentials
stay on the host.

The [`freehand-mixin`](../freehand-mixin) variant layers Freehand onto a shell
workload instead.

## Usage

```console
sbx run docker.io/sbx/freehand:latest
```

Or from a git URL targeting this repo:

```console
sbx run "git+https://github.com/docker/sbx-kits-contrib.git#dir=freehand"
```

Or with a local clone:

```console
sbx run ./freehand/
```

The first time, sbx asks you to approve the kit's two credentials, `freehand`
and `anthropic`. Approve them, or Freehand's requests go out without
credentials.

Pass Freehand's own flags after `--`, for example to run one task headlessly:

```console
sbx run docker.io/sbx/freehand:latest -- -p "fix the failing test"
```

## Sign in

Pick one of these:

| Account | Where | Command |
|---|---|---|
| ChatGPT plan (Plus or Pro) | inside the sandbox | `freehand login` |
| OpenAI API key | on the host | `sbx secret set freehand` |
| Anthropic API key | on the host | `sbx secret set anthropic`, then run `freehand --provider anthropic` |

**ChatGPT.** Run `freehand login` in the sandbox. Your browser opens on the
host; after you approve, sbx returns the browser's redirect to the sandbox,
and Freehand completes the sign-in through the sandbox proxy. The proxy keeps
the real tokens on the host and gives Freehand placeholders, so
`~/.freehand/auth.json` holds no usable token; `freehand login` says so when
it finishes. Freehand refreshes the tokens through the proxy as usual.

If the browser does not open, open the printed address yourself. The browser
then stops at a `http://127.0.0.1:1455/auth/callback?...` address it cannot
reach; paste that address into the terminal where `freehand login` is
waiting.

Do not publish port 1455 for the sign-in: sbx needs that host port free to
catch the redirect.

**API keys.** Store them on the host. Freehand sees placeholders in
`OPENAI_API_KEY` and `ANTHROPIC_API_KEY`, and the proxy sends the real key.
`freehand login openai` and `freehand login anthropic` would store the key in
the sandbox instead, where anything you run there can read it.

**Switching from an OpenAI API key to ChatGPT.** Run `sbx secret rm freehand`
on the host first. A stored key takes precedence over the sign-in.

The sign-in is kept on the host, so every Freehand sandbox you approve the
`freehand` credential for uses it, and `freehand logout` does not end it.

Freehand supports more providers than these three. The kit allows only the
OpenAI and Anthropic APIs; others are blocked by the network policy.

## Web interface

`freehand web` serves the browser interface on port 8123 in the sandbox.
Publish the same port number from the host, once per sandbox, then open the
address it prints:

```console
sbx port publish <sandbox> 8123:8123
```

Freehand refuses a different host port, because it checks that requests carry
its own address. `freehand web --port <n>` uses another port; publish `<n>:<n>`.

## What else it sets up

- **Instructions.** Sandbox guidance in `~/.freehand/AGENTS.md`, which Freehand
  reads for every session. Your project's own `AGENTS.md` is loaded once you
  trust the folder at the first prompt.
- **Skills.** Your host's skills, read-only, in `~/.freehand/skills`.
- **MCP.** When the sandbox MCP gateway is enabled, it is registered as the
  `mcp-gateway` server (`freehand mcp tools mcp-gateway`).
- **Sessions.** `sbx` can run prompts headlessly, continue the last session,
  resume one by ID and list them.

Not included:

- `freehand acp`, which is not in any Freehand release yet.
- `freehand update` and `freehand models --sync`, which need hosts the policy
  does not allow. Update by recreating the sandbox from a newer kit.

## How it works

- **Image.** [freehand.dockerfile](./freehand.dockerfile) installs the pinned
  `freehand-ai` release from PyPI with Python 3.12, as Freehand's own installer
  does. Nothing is installed when a sandbox is created.
- **The `freehand` command** is a small wrapper,
  [files/freehand](./files/freehand). It passes everything to Freehand,
  except that `login` accepts a pasted callback and checks that only
  placeholders reached `auth.json`, and `web` relays the sandbox's address to
  the loopback address Freehand listens on.
- **One credential for `api.openai.com`.** The proxy applies one credential per
  host, so the OpenAI API key and the ChatGPT sign-in share the `freehand`
  service.

## Cleanup

```console
sbx secret rm freehand      # the OpenAI API key
sbx secret rm anthropic
sbx rm <sandbox>
```

`sbx secret rm freehand` does not remove a ChatGPT sign-in, and
`freehand logout` clears only the sandbox's placeholders. To end the sign-in,
disconnect Freehand in ChatGPT under **Settings → Security and login → Sign in
with ChatGPT**.
