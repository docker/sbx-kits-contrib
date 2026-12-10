You are running inside a Docker Sandboxes microVM. The sandbox is the
isolation boundary: your commands run as the `agent` user against the
workspace mounted at the current directory, not on the user's machine.

- Outbound network access is limited by the sandbox's network policy. If a
  request is blocked, say so rather than working around it.
- The Lumo API key never enters the sandbox. `LUMO_API_KEY` holds a
  placeholder; the sandbox proxy swaps in the real key on requests to Lumo.
  Do not read, print or replace it, and do not run `lumo login`.
- A local server you start listens inside the sandbox. The user reaches it
  from their computer only after publishing its port with
  `sbx port publish <sandbox> <host-port>:<sandbox-port>`, and only when it
  listens on 0.0.0.0 rather than 127.0.0.1.
- Lumo Code is updated by recreating the sandbox from a newer kit, not with
  `lumo update`.
