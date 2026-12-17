> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# Cortex XSIAM Agent Telemetry

Brings AI agent activity from Docker Sandboxes into **Cortex XSIAM**. Your agent hooks and tools write events as JSON lines, and the kit forwards them to Cortex XSIAM. Your SOC can then investigate these events and build correlation rules and playbooks on them, together with the rest of the security data in XSIAM.

Under the hood, a background [Fluent Bit](https://fluentbit.io/) forwarder inside the sandbox sends each event to the Cortex XSIAM HTTP log collector. It also works with any HTTP collector that accepts JSON lines over HTTPS on port 443. Part of the Palo Alto Networks integration alongside [`panw-endpoint-enforcement`](../panw-endpoint-enforcement/).

Pairs with any base agent.

## What is forwarded

The forwarder tails `.log` files under `~/.sandbox/logs/` and `/var/log/sandbox/`. **Nothing writes to these paths by default.** You decide what to send: agent hooks, wrappers, or tools append one JSON object per line, and every line becomes one event in Cortex XSIAM. Hooks running as the agent user write to `~/.sandbox/logs/`. `/var/log/sandbox/` is writable by root only. For example:

```console
printf '{"event_type":"tool_call","tool":"git","action":"push"}\n' >> ~/.sandbox/logs/agent.log
```

Each event gets these fields added:

| Field | Value |
|---|---|
| `source` | `docker-sandbox` |
| `sandbox_host` | The sandbox hostname |
| `timestamp` | ISO 8601 time the forwarder read the line |

Lines that are not valid JSON are still forwarded, as a single `log` string field. Very long lines are skipped.

Policy decisions the sandbox daemon makes (network allow and deny, session lifecycle) are written on the host, not inside the sandbox, so this kit does not see them. For those, use Docker's [audit logs](https://docs.docker.com/ai/governance/organization/audit/).

## Set up Cortex XSIAM

1. In Cortex XSIAM, go to **Settings > Data Sources & Integrations**, click **+ Add New**, search for **HTTP**, and add an **HTTP** log collector.
2. Set **Log Format** to **JSON** and **Compression** to **uncompressed**.
3. Set **Vendor** and **Product** (for example `docker` and `sandbox`). Events land in the dataset `<vendor>_<product>_raw`, for example `docker_sandbox_raw`.
4. Click **Save & Generate Token** and copy the key.
5. Copy the collector URL from the collector's **View Example**. The host part (for example `api-<tenant>.xdr.<region>.paloaltonetworks.com`) is the `siemCollectorHost` value. The path is `/logs/v1/event`, which is the kit's default.

See [Set up an HTTP log collector to receive logs](https://cortex-docs.paloaltonetworks.com/cortex-xsiam/configure-cortex-xsiam/cortex-xsiam-data-sources/vendor-specific-data-sources-and-connectors/http-log-collector/set-up-an-http-log-collector-to-receive-logs) for details.

## Store the token

Store the collector key on the host as a custom secret keyed on the collector host, so the sandbox only ever sees a placeholder. Use the same host you pass as `siemCollectorHost`. Reading the key from stdin keeps it out of your shell history:

```console
printf '%s' "$YOUR_TOKEN" | sbx secret set-custom --host <collector-host> --env SIEM_COLLECTOR_TOKEN --value-stdin
```

The proxy swaps the placeholder for the real key on outbound requests to the collector, and nowhere else. For an unauthenticated collector, skip this: the forwarder then sends no `Authorization` header.

## Usage

```console
sbx run claude --kit "docker.io/sbx/panw-siem-telemetry:latest" --kit-arg panw-siem-telemetry.siemCollectorHost=<collector-host>
```

Or target this repo directly over git, or a local clone:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=panw-siem-telemetry" --kit-arg panw-siem-telemetry.siemCollectorHost=<collector-host> claude
sbx run --kit ./panw-siem-telemetry/ --kit-arg panw-siem-telemetry.siemCollectorHost=<collector-host> claude
```

`siemCollectorHost` defaults to a placeholder (`siem-collector.example.com`), so the kit installs and validates without the arg, but events have nowhere to go until you set it.

### Kit args

| Arg | Default | Purpose |
|---|---|---|
| `siemCollectorHost` | `siem-collector.example.com` (placeholder) | Cortex XSIAM HTTP log collector host, without scheme. |
| `siemCollectorPath` | `/logs/v1/event` | HTTP path events are posted to. The Cortex XSIAM default. |
| `siemCollectorAuthId` | (empty) | Optional numeric key ID, sent as the `x-xdr-auth-id` header when set. Leave empty for the Cortex XSIAM HTTP log collector, which authenticates with the `Authorization` header alone. |

### Networks that decrypt TLS

If your network decrypts TLS (for example a firewall with SSL decryption), the Fluent Bit download fails at sandbox create with `curl: (60) SSL certificate problem: self-signed certificate in certificate chain`. Pass your organization's root CA certificate (PEM) with `-e SIEM_CORP_CA_PEM` and the kit adds it to the sandbox trust store before installing:

```console
sbx run claude --kit "docker.io/sbx/panw-siem-telemetry:latest" \
  --kit-arg panw-siem-telemetry.siemCollectorHost=<collector-host> \
  -e SIEM_CORP_CA_PEM="$(cat /path/to/root-ca.pem)"
```

The certificate is installed when the sandbox is created. Recreate an existing sandbox to apply it.

On macOS you can export the certificate from the System keychain with `security find-certificate -a -c "<CA name>" -p /Library/Keychains/System.keychain`. A root CA certificate is public. Never pass its private key.

## Verify in Cortex XSIAM

Inside the sandbox, write a test event:

```console
printf '{"event_type":"kit_test","message":"hello from the sandbox"}\n' >> ~/.sandbox/logs/test.log
```

Within a minute, run this XQL query in Cortex XSIAM. Replace `docker_sandbox_raw` with the `<vendor>_<product>_raw` dataset from step 3 of the setup:

```text
dataset = docker_sandbox_raw | filter event_type = "kit_test" | limit 10
```

The HTTP collector tile in **Data Sources & Integrations** also shows the number of logs received.

## How auth works

The collector token is a **custom secret** (`sbx secret set-custom`), not a kit-declared credential: inside the sandbox `SIEM_COLLECTOR_TOKEN` is a placeholder, and the proxy replaces the `Authorization` header value with the real token on the wire for the collector host. The kit's egress allowlist includes the collector host, so ingestion is permitted. Nothing else new is reachable except the install-time package and build hosts.

`run-telemetry.sh` appends the `Authorization` header (and `x-xdr-auth-id`, if set) to the Fluent Bit `[OUTPUT]` section at startup, and only when their values are non-empty (Fluent Bit renders an empty header value as `Key: Key`).

## What it installs

- **Fluent Bit**, by page size, not arch: the prebuilt package on 4KB-page hosts (all amd64, 4KB-page arm64), or a source build with `FLB_JEMALLOC=Off` on 16KB-page hosts (the microVM on Apple Silicon), where the prebuilt jemalloc aborts with "Unsupported system page size". The source build adds a few minutes to the first sandbox create on Apple Silicon.
- Config under `~/.config/fluent-bit/` (`sandbox-telemetry.conf`, `parsers.conf`, `run-telemetry.sh`).
- The forwarder reads each log file from the start, including lines written before it started, and saves its read position in `~/.sandbox/telemetry-tail.db`, so a restart does not re-read lines it already sent.
- The forwarder runs as the agent user. It is a way to get events into Cortex XSIAM, not a tamper-proof audit trail.

## Cleanup

List your secrets to find the collector token's placeholder, then remove it:

```console
sbx secret ls
sbx secret rm --placeholder <placeholder> -f
```
