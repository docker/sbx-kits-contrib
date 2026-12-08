> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# shipvet

A mixin kit (`kind: mixin`) that installs a pinned, SHA-256-verified [shipvet](https://github.com/bradley0710/shipvet) CLI and local stdio MCP server into any Docker Sandbox with Node.js on `PATH`.

## Usage

```console
sbx run --kit "docker.io/sbx/shipvet:latest" claude
agent@...$ shipvet --version
agent@...$ shipvet scan --no-registry .
```

Or with a local clone:

```console
sbx run --kit ./shipvet/ claude
```

## How the install works

`shipvet` is downloaded once at kit build time from the pinned npm release tarball (`shipvet@1.4.0`), verified against its SHA-256 digest, checked against `shipvet --version`, and placed in `/usr/local/lib/shipvet` with a POSIX wrapper at `/usr/local/bin/shipvet`.

No network egress is declared or required at sandbox runtime for offline scanning (`--no-registry`), context budget checks, license audits, or local stdio MCP usage.

## License

Core CLI scanner, 10 read-only MCP tools, JSON/Markdown reporting, and CI exit-code gating are MIT-licensed; extended enterprise outputs (SARIF 2.1.0, HTML reports, CycloneDX 1.5 SBOM export, baseline creation, `shipvet pin`, and auto-remediation diffs) are optional commercial Pro features documented in the upstream repository.
