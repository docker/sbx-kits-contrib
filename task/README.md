> **This v2 kit is discontinued. Use [`docker.io/sbx/task`](https://hub.docker.com/r/sbx/task) instead**, the Sandbox Kit v3 version ([source](https://github.com/docker/sbx-kits-contrib/tree/main/task)).
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=task` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# Task

A mixin that installs the [Task](https://taskfile.dev/) CLI in a sandbox so
agents can run `Taskfile.yml` tasks from the workspace.

## Usage

Run it with any agent kit or built-in agent, from its published OCI artifact on Docker Hub:

```console
sbx run --kit "docker.io/sbx/task-kit:latest" claude
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=task" claude
```

For local development, point `--kit` at this directory:

```console
sbx run --kit ./task/ claude
```

After the sandbox starts, `task` is available on `PATH`:

```console
task --version
task --list
```

## Versioning

This kit installs Task v3.50.0 from the upstream GitHub release and verifies
the release tarball checksum before installing. To update Task, change
`TASK_VERSION` and the per-architecture SHA256 values in `spec.yaml`.

The initial install supports Linux `amd64` and `arm64`, which cover the normal
Docker Desktop sandbox architectures.
