## shipvet pre-ship security scanner

The `shipvet` CLI is installed and available on `PATH` (zero runtime
dependencies, runs offline under `deny-all` network policies).

Common commands:

- `shipvet --version` — confirm installation (`1.4.0`).
- `shipvet scan --no-registry .` — offline scan for hardcoded secrets, AI code footguns, hidden Unicode prompt injection (`SKILL.md`, `CLAUDE.md`, `.cursorrules`), IaC misconfigurations, and insecure MCP configs.
- `shipvet budget .` — measure AI context file token overhead.
- `shipvet sbom .` — audit dependency manifests and lockfiles for copyleft licenses.
- `shipvet mcp` — run the local stdio MCP server (10 read-only tools).
