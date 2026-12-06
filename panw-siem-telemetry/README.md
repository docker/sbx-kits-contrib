> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# Cortex XSIAM Agent Telemetry

Brings AI agent activity from Docker Sandboxes into **Cortex XSIAM**. Agent hooks and tools write events, and the kit forwards them so your SOC can investigate, correlate and respond to what agents do, together with the rest of the security data in XSIAM.

Under the hood, a background [Fluent Bit](https://fluentbit.io/) forwarder inside the sandbox sends each event to the Cortex XSIAM HTTP log collector. It also works with any HTTP collector that accepts JSON over HTTPS. Part of the Palo Alto Networks integration alongside [`panw-endpoint-enforcement`](../panw-endpoint-enforcement/).

Pairs with any base agent.

## What is forwarded

The forwarder tails `.log` files under `~/.sandbox/logs/` and `/var/log/sandbox/`. **Nothing writes to these paths by default.** You decide what to send: agent hooks, wrappers, or tools append one JSON object per line, and every line becomes one event in your SIEM. For example:

```console
printf '{"event_type":"tool_call","tool":"git","action":"push"}\n' >> ~/.sandbox/logs/agent.log
```

Each event gets these fields added:

| Field | Value |
|---|---|
| `source` | `docker-sandbox` |
| `sandbox_host` | The sandbox hostname |
| `timestamp` | ISO 8601 time the forwarder read the line |

Lines that are not valid JSON are still forwarded, as a single `log` string field.

Policy decisions the sandbox daemon makes (network allow and deny, session lifecycle) are written on the host, not inside the sandbox, so this kit does not see them. For those, use Docker's [audit logs](https://docs.docker.com/ai/governance/organization/audit/).

## Set up Cortex XSIAM

1. In Cortex XSIAM, go to **Settings > Data Sources & Integrations**, click **+ Add New**, search for **HTTP**, and add an **HTTP** log collector.
2. Set **Log Format** to **JSON** and **Compression** to **uncompressed**.
3. Set **Vendor** and **Product** (for example `docker` and `sandbox`). Events land in the dataset `<vendor>_<product>_raw`, for example `docker_sandbox_raw`.
4. Click **Save & Generate Token** and copy the key.
5. Copy the collector URL from the collector's **View Example**. The host part (for example `api-<tenant>.xdr.us.paloaltonetworks.com`) is the `siemCollectorHost` value. The path is `/logs/v1/event`, which is the kit's default.

See [Set up an HTTP log collector to receive logs](https://cortex-docs.paloaltonetworks.com/cortex-xsiam/configure-cortex-xsiam/cortex-xsiam-data-sources/vendor-specific-data-sources-and-connectors/http-log-collector/set-up-an-http-log-collector-to-receive-logs) for details.

## Store the token

Store the collector key on the host as a custom secret keyed on the collector host, so the sandbox only ever sees a placeholder:

```console
sbx secret set-custom --host <collector-host> --env SIEM_COLLECTOR_TOKEN --value "$YOUR_TOKEN"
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

### Networks that decrypt TLS

If your network decrypts TLS (for example a firewall with SSL decryption), the Fluent Bit download fails at sandbox create with `curl: (60) SSL certificate problem: self-signed certificate in certificate chain`. Pass your organization's root CA certificate (PEM) with `-e SIEM_CORP_CA_PEM` and the kit adds it to the sandbox trust store before installing:

```console
sbx create shell --kit "docker.io/sbx/panw-siem-telemetry:latest" \
  --kit-arg panw-siem-telemetry.siemCollectorHost=<collector-host> \
  -e SIEM_CORP_CA_PEM="$(cat /path/to/root-ca.pem)"
```

On macOS you can export the certificate from the System keychain with `security find-certificate -a -c "<CA name>" -p /Library/Keychains/System.keychain`. A root CA certificate is public. Never pass its private key.

`siemCollectorHost` defaults to a placeholder (`siem-collector.example.com`), so the kit installs and validates without the arg, but events have nowhere to go until you set it.

Kit args:

| Arg | Default | Purpose |
|---|---|---|
| `siemCollectorHost` | `siem-collector.example.com` (placeholder) | Collector ingestion host (FQDN, no scheme). |
| `siemCollectorPath` | `/logs/v1/event` | HTTP path events are POSTed to. The Cortex XSIAM default. |
| `siemCollectorAuthId` | (empty) | Optional numeric key ID, sent as the `x-xdr-auth-id` header when set. Leave empty for the Cortex XSIAM HTTP log collector, which authenticates with the `Authorization` header alone. |

## Verify in Cortex XSIAM

Inside the sandbox, write a test event:

```console
printf '{"event_type":"kit_test","message":"hello from the sandbox"}\n' >> ~/.sandbox/logs/test.log
```

Within a minute, run this XQL query in Cortex XSIAM (use your dataset name):

```
dataset = docker_sandbox_raw | filter event_type = "kit_test" | limit 10
```

The HTTP collector tile in **Data Sources & Integrations** also shows the number of logs received.

## How auth works

The collector token is a **custom secret** (`sbx secret set-custom`), not a kit-declared credential: inside the sandbox `SIEM_COLLECTOR_TOKEN` is a placeholder, and the proxy replaces the `Authorization` header value with the real token on the wire for the collector host. The kit's egress allowlist includes the collector host, so ingestion is permitted. Nothing else new is reachable except the install-time package and build hosts.

`run-telemetry.sh` appends the `Authorization` header (and `x-xdr-auth-id`, if set) to the Fluent Bit `[OUTPUT]` section at startup, and only when their values are non-empty (Fluent Bit renders an empty header value as `Key: Key`).

## What it installs

- **Fluent Bit**, by page size, not arch: the prebuilt package on 4KB-page hosts (all amd64, 4KB-page arm64), or a source build with `FLB_JEMALLOC=Off` on 16KB-page hosts (the microVM on Apple Silicon), where the prebuilt jemalloc aborts with "Unsupported system page size". The source build adds a few minutes to the first sandbox create on Apple Silicon.
- Config under `~/.config/fluent-bit/` (`sandbox-telemetry.conf`, `parsers.conf`, `run-telemetry.sh`).
- The forwarder reads each log file from the start and keeps its read position in `~/.sandbox/telemetry-tail.db`, so events written while the sandbox was stopped are sent when it next starts, without duplicates.

## Cleanup

List your secrets to find the collector token's placeholder, then remove it:

```console
sbx secret ls
sbx secret rm --placeholder <placeholder> -f
```
