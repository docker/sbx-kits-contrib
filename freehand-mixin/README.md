> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# freehand-mixin

The mixin form of the [`freehand`](../freehand) kit:
[Freehand](https://github.com/microsoft/FreeHand) in an overlay for a shell
workload, with the same credentials, network policy, instructions, skills and
MCP registration.

## Usage

```console
sbx run --kit docker.io/sbx/freehand-mixin:latest shell
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=freehand-mixin" shell
```

Or with a local clone:

```console
sbx run --kit ./freehand-mixin/ shell
```

Then run `freehand` in the sandbox's shell. Signing in, the web interface and
cleanup work as described in the [`freehand` README](../freehand/README.md#sign-in).

## How it differs from the workload

- **No launch command.** The base workload's stays; `freehand` is something you
  run from its shell.
- **No headless session commands for `sbx`.** Those describe a workload's own
  agent, so only the [`freehand`](../freehand) kit declares them.
- **The install is staged.** `uv tool install` cannot be relocated, so
  [freehand-mixin.dockerfile](./freehand-mixin.dockerfile) installs on the shell
  base and ships `/home/agent/.local` as a filesystem overlay. The build then
  runs the staged `freehand` on a fresh base without network.

`freehand` and `freehand-mixin` both provide `freehand`, so they are
alternatives: sbx refuses to compose the two together.
