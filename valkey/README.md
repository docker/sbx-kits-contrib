> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# valkey

A mixin kit that runs a local [Valkey](https://valkey.io/) server inside the sandbox. Valkey is an open source in-memory data store that works with Redis clients. Agents can use it to build and test apps that need a cache, a queue or pub/sub. It needs no account, no Docker and no network access.

## Usage

```console
sbx run --kit "docker.io/sbx/valkey:latest" claude
```

Or from this repo over git, or a local clone:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=valkey" claude
sbx run --kit ./valkey/ claude
```

The server is already running when the agent starts. Inside the sandbox:

```console
valkey-cli ping
```

Apps connect with `redis://127.0.0.1:6379` and no password.

## Arguments

| Argument | Default | Purpose |
|---|---|---|
| `port` | `6379` | Port the server listens on, from 1024 to 65535. The kit also sets it as `VALKEY_PORT`. |
| `version` | `9.2.2` | Valkey release built into the kit. Resolves at build, and the pinned digest makes any other value fail the build. |

With another port, pass it to the CLI too: `valkey-cli -p "$VALKEY_PORT" ping`.

## How it works

- **The server comes from the official `valkey/valkey` image,** pinned by digest, and ships in the kit's layers. Nothing is downloaded when a sandbox is created.
- **Not from the release tarballs,** because their arm64 build does not run on Apple silicon sandboxes. Those use 16 KB memory pages, and the server aborts with `Unsupported system page size`.
- **It runs as the agent user** and listens on loopback only. It has no password, so the kit does not publish the port.
- **Changes are written to disk every second** in `~/.local/share/valkey`. Data survives a sandbox restart, and is deleted with the sandbox.
- **A start that fails stops the sandbox from starting,** and the error shows the end of the server's log. The usual cause is another kit using the same port; set `port` to fix it.

## Limits

- **`redis-cli` and `redis-server` are not installed.** Use `valkey-cli`.
- **Containers in the sandbox's own Docker cannot reach it,** because it listens on the sandbox's loopback only. Run them with `--network host`.
- **It is for development and tests.** There is no password, replication or backup.

## Network policy

None. The server makes no requests, so the kit grants no hosts.

## Updating Valkey

Change the `version` default in `valkey.yaml`, and the image digest and license checksum in `valkey.dockerfile`. Get the digest with `docker buildx imagetools inspect valkey/valkey:<version>`; it must be the index digest, which covers both architectures. The build runs the server and fails if its version disagrees. Run the result on Apple silicon as well, because the page size problem above does not show up in a build.
