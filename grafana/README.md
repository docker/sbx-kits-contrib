> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# grafana: Grafana MCP server

A mixin kit that installs the official [Grafana MCP server](https://github.com/grafana/mcp-grafana) (`mcp-grafana`) plus the `grafana-client` Python library, wired to one Grafana: search dashboards, list datasources, and run Prometheus/Loki queries. It uses a **local Grafana** on the host by default, with no account and no token. Arguments point it at a self-hosted Grafana or Grafana Cloud, and the token stays on the host.

For the built-in `claude` agent the MCP server is registered automatically at startup; other agents can import the portable `~/.grafana/mcp.json` the kit writes. Pairs with any base agent.

## Usage

### Local Grafana

Needs a Grafana at port 3000 on the host that allows anonymous access. If you do not have one:

```console
docker run -d --name grafana -p 127.0.0.1:3000:3000 \
  -e GF_AUTH_ANONYMOUS_ENABLED=true -e GF_AUTH_ANONYMOUS_ORG_ROLE=Admin \
  grafana/grafana
```

```console
sbx run --kit "docker.io/sbx/grafana:latest" claude
```

### Self-hosted Grafana

Store a [service account token](#give-the-agent-a-small-token) once on the host, then name your server:

```console
sbx secret set grafana
sbx run --kit "docker.io/sbx/grafana:latest" \
  --kit-arg grafana.host=grafana.example.com \
  --kit-arg grafana.scheme=https \
  claude
```

Add `--kit-arg grafana.path=/grafana` if yours is served under a subpath.

### Grafana Cloud

The same, with your stack's hostname:

```console
sbx secret set grafana
sbx run --kit "docker.io/sbx/grafana:latest" \
  --kit-arg grafana.host=mystack.grafana.net \
  --kit-arg grafana.scheme=https \
  claude
```

### From source

Target this repo directly over git, or a local clone:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=grafana" claude
sbx run --kit ./grafana/ claude
```

### Verify

Inside the sandbox:

```console
python3 ~/runbooks/grafana_report.py
```

## Arguments

| Argument | Default | Purpose |
|---|---|---|
| `host` | `host.docker.internal:3000` | Grafana host, with an optional port. Also sets the network rule and the only host the token is sent to. |
| `scheme` | `http` | `http` or `https`. |
| `path` | empty | Subpath, such as `/grafana`. |
| `version` | `1.0.0` | `mcp-grafana` release built into the kit. Resolves at build, and the pinned checksums make any other value fail the build. |

## Give the agent a small token

The proxy keeps the token from leaking. It does not limit what the agent can do with it: with an Admin token the agent can edit production dashboards and alert rules. Create a [service account](https://grafana.com/docs/grafana/latest/administration/service-accounts/) with the **Viewer** role, and give its token an expiry date. Raise the role only for work that needs it.

## How auth works

The token never enters the sandbox, not even as a placeholder variable. `mcp-grafana` and `grafana-client` send requests without credentials, and the proxy adds `Authorization: Bearer <token>` to requests to `host`.

Storing the token is not enough: you also approve the host it may be sent to. `sbx run` asks the first time you use a new `host`, and records the answer in `~/.config/sbx/credentials.yaml`. A detached run (`-d`) cannot ask, so it prints `no binding authorizes grafana` and Grafana answers 401. Run the kit once interactively, or add the host yourself:

```yaml
bindings:
  grafana:
    apiKey:
      domains:
        - mystack.grafana.net
```

The token is optional. Without a stored `grafana` secret the kit still starts, and a Grafana that needs a token answers 401.

## Limits

- **The proxy does not add a token for a local Grafana.** The kit appends `host.docker.internal` to `NO_PROXY` at shell start so that host traffic bypasses the sandbox proxy. Use anonymous access locally.
- **A token needs `scheme=https`.** By default sbx does not add credentials to plain HTTP requests, so the token is not sent.
- **A local Grafana must be on port 3000.** The sandbox checks `host.docker.internal:3000` as `localhost:3000`, so the kit allows that port by name. Another local port is blocked unless you allow it yourself.
- **Port 3000 on the host is always allowed,** even when `host` points at another Grafana, because a network rule cannot depend on an argument.
- **One Grafana per sandbox.** Use a second sandbox for a second instance.
- **OnCall tools do not work on Grafana Cloud.** They call a separate OnCall API host, which is not in the allow list. The other tools go through `host`.

## What it installs

1. **`mcp-grafana`** (pinned, checksum-verified binary for the container arch) into `~/.local/bin`.
2. **`grafana-client==5.1.0`** (Python) for scripting and shell verification.
3. **`~/.grafana/mcp.json`** - a portable MCP server definition for any agent that reads an `mcpServers` block.

The startup step registers `mcp-grafana` with the `claude` agent when present (best-effort, guarded, a no-op on other agents).

## Runbooks

`~/runbooks/` ships runnable demos using `grafana-client`:

```console
python3 ~/runbooks/grafana_report.py     # summarize dashboards / datasources
python3 ~/runbooks/seed_demo.py          # seed demo data (writes a dashboard; local only)
```

`seed_demo.py` also queries Prometheus on port 9090 of the host, which the kit does not allow. Allow it for that sandbox, from the host:

```console
sbx policy allow network localhost:9090 --sandbox <sandbox-name>
```

## Updating mcp-grafana

Change the `version` default in `grafana.yaml` and both checksums in `grafana.dockerfile`, using the `linux.x64` and `linux.arm64` lines of `mcp-grafana_<version>_checksums.txt` from the [release](https://github.com/grafana/mcp-grafana/releases). The binary's reported version is checked too.

## Cleanup

```console
sbx secret rm grafana
```

Then remove the `grafana` entry from `~/.config/sbx/credentials.yaml`.

Revoke the token in Grafana as well if you no longer need it.
