> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# lumo-mixin

The mixin form of the [`lumo`](../lumo) kit:
[Lumo Code](https://developer.proton.me/lumo-code) in an overlay for a shell
workload, with the same credential, network policy, instructions, skills and
MCP registration.

## Usage

Store a Lumo API key on the host first, as described in the
[`lumo` README](../lumo/README.md#prerequisites):

```console
sbx secret set lumo
```

Then:

```console
sbx run --kit docker.io/sbx/lumo-mixin:latest shell
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=lumo-mixin" shell
```

Or with a local clone:

```console
sbx run --kit ./lumo-mixin/ shell
```

Then run `lumo --mode yolo` in the sandbox's shell. Cleanup works as described
in the [`lumo` README](../lumo/README.md#cleanup).

## Kit arguments

The same `model` and `privacy` arguments as the
[`lumo` kit](../lumo/README.md#kit-arguments), targeted at this kit with
`lumo-mixin.`:

```console
sbx run --kit docker.io/sbx/lumo-mixin:latest \
  --kit-arg lumo-mixin.model=lumo-max --kit-arg lumo-mixin.privacy=on shell
```

There is no `reasoning` argument here. Lumo Code takes reasoning only as a
flag, and a mixin has no launch command to add it to: run
`lumo --mode yolo --reasoning` instead.

## How it differs from the workload

- **No launch command.** The base workload's stays; `lumo` is something you
  run from its shell, and it starts in Lumo Code's default `ask` mode unless
  you pass `--mode yolo`.
- **No headless session commands for `sbx`.** Those describe a workload's own
  agent, so only the [`lumo`](../lumo) kit declares them.
- **The overlay is one binary.** Lumo Code is a static musl build, so
  [lumo-mixin.dockerfile](./lumo-mixin.dockerfile) ships it at
  `/usr/local/bin/lumo` plus an agent-owned `~/.lumo` holding the same
  `permissions.json` as the workload (allow rules, `"gate": false`) (see the [`lumo` README](../lumo/README.md#what-else-it-sets-up)).
  The build then runs the overlaid `lumo` on a fresh base, as the agent,
  without network.

`lumo` and `lumo-mixin` both provide `lumo`, so they are alternatives: sbx
refuses to compose the two together.
