> **This v2 kit is discontinued. Use [`docker.io/sbx/vale`](https://hub.docker.com/r/sbx/vale) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/vale)).
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=vale` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# vale

A mixin kit (`kind: mixin`) that installs the latest [Vale](https://vale.sh/) prose linter from GitHub releases.

## Usage

```console
sbx run --kit "docker.io/sbx/vale-kit:latest" claude
agent@...$ vale --version
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=vale" claude
```

Or with a local clone:

```console
sbx run --kit ./vale/ claude
```

Vale is on `PATH` after install. To lint a directory:

```console
agent@...$ vale sync        # download styles referenced by .vale.ini
agent@...$ vale ./docs/
```
