# Anchor Browser

Anchor Browser gives you real Chromium browsers in the cloud. Use it when a task needs a browser, a signed-in site, or a page that blocks plain HTTP clients.

- **Auth is already wired.** `ANCHORBROWSER_API_KEY` holds a placeholder. The sandbox proxy adds the real key as the `anchor-api-key` header on every request to `api.anchorbrowser.io`. Do not ask for a key, and never print a `cdp_url`.
- **MCP tools.** Claude Code and Codex get three hosted servers: `anchor` (web tasks, sessions, logins), `anchor-browser` (step-by-step control of a live browser) and `anchor-actions` (ready-made site recipes). To pick the right tool, read `/usr/share/anchorbrowser/skills/anchorbrowser-mcp/SKILL.md`.
- **REST.** `curl https://api.anchorbrowser.io/v1/sessions/all/status` works as is. Create a session with `POST /v1/sessions` and an empty JSON body. End it with `DELETE /v1/sessions/{id}`.
- **Python SDK.** `pip install --user anchorbrowser`, then `Anchorbrowser().sessions.create_session()` and `.sessions.delete_session(id)`. The session's `data.cdp_url` accepts any CDP client.
- **TypeScript SDK.** Needs Node. Check `command -v node` first, because Docker's stock `claude`, `codex` and `shell` images ship without it. Guide: `/usr/share/anchorbrowser/skills/anchorbrowser/SKILL.md`.
- **Playwright from Python** needs the `libatomic1` system library for its driver. If the driver fails to start, use the `anchor-browser` MCP tools instead.
- **End every session you create**, in a `finally` block. A session left open bills until its idle timeout.
- Run `anchorbrowser-smoke` to check the API, the key, the CDP endpoint and the MCP endpoint from inside this sandbox.
