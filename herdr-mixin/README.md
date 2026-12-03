> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# herdr-mixin

[herdr](https://herdr.dev), a terminal multiplexer for coding agents, as a
**mixin**: the same herdr as the [`herdr`](../herdr) workload kit, with its
config and its agent skill, in an overlay you layer onto another workload.
That workload keeps its own launch command, so `sbx run` opens its shell or
its agent, and you start herdr from there.

## Usage

```console
sbx run --kit docker.io/sbx/herdr-mixin:latest shell
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=herdr-mixin" shell
```

Or from a local clone:

```console
sbx run --kit ./herdr-mixin shell
```

Then start herdr in the sandbox's shell:

```console
herdr
```

On a workload that opens an agent rather than a shell, such as `claude`,
open herdr beside the agent from another terminal:

```console
sbx run --kit docker.io/sbx/herdr-mixin:latest claude
sbx exec -it <sandbox> herdr
```

To have `sbx run` open herdr itself, use the [`herdr`](../herdr) workload
instead. Both provide `herdr`, so the two cannot be composed together.

## Sessions

herdr's server holds the workspaces, tabs and panes, and whatever runs in
them, after you detach, for as long as the sandbox runs:

| To | Run |
| --- | --- |
| Detach | `ctrl+b q` |
| Attach again | `herdr` in the sandbox, or `sbx exec -it <sandbox> herdr` |
| Drive it from a script | `sbx exec <sandbox> -- herdr agent list` |

This mixin, compare to the [`workload`](../herdr/), does not declare `long-running@1` which means
that after closing the sandbox any opened herdr session is stoped as well.

After a stop, `sbx exec -it <sandbox> herdr` starts the sandbox again with a
new herdr server. It restores the last saved layout, the same workspaces,
tabs, panes and directories, with fresh shells, and resumes closed AI
conversations given the right integrations have been installed. See
[session state and restore](https://herdr.dev/docs/session-state/).

The scripting commands are herdr's own CLI, run inside the sandbox. Run them
through `sbx exec`: in a pane of a herdr on your host, a bare `herdr` talks to
that host session instead. How panes get their environment, and how to run
herdr inside tmux, work as in the workload; see its [Panes](../herdr/README.md#panes)
and [Inside tmux](../herdr/README.md#inside-tmux) sections.

## Configuration

The overlay ships the herdr workload's config at
`~/.config/herdr/config.toml`, owned by the agent user, with the same keys:

```toml
onboarding = false

[terminal]
default_shell = "/bin/bash"
shell_mode = "login"

[update]
version_check = false
manifest_check = false

[ui.sound]
enabled = false
```

No first-run screen, every pane a bash login shell, no background requests
to herdr.dev, and no sounds. The workload's
[Configuration](../herdr/README.md#configuration) section explains each key
and how to edit and reload the file. The pristine copy is at
`/opt/herdr-kit/config.toml`:

```console
cp /opt/herdr-kit/config.toml ~/.config/herdr/config.toml
```

A `~/.config/herdr/config.toml` the workload already ships is replaced by
this one.

## Agent guidance

herdr's skill, the guide `herdr --skill` prints, is generated at build time
from the pinned binary. The runtime exposes it as `herdr` in every skills
directory a composed agent kit declares: `~/.claude/skills/herdr` with
`claude` or `claude-mixin`. A skill already named `herdr` there is kept, and
the bundled one is skipped. A workload with no skills directory, such as
`shell` alone, has nowhere to put it, so it is skipped too.

This kit adds no context body to the agent's profile: the skill already
carries herdr's guidance to every agent that reads skills.

herdr detects the agents it supports without any setup. For precise agent
state and session resume, install an agent's integration from the herdr menu
or from a shell:

```console
herdr integration install claude
```

Note that if there is no python on the base images, integration installation will
silently fail.

## Network

None. herdr's only automatic network use is checking herdr.dev for a newer
version and for updated agent-detection rules, and both checks are off in the
config above. herdr.dev is deliberately not allowed, so a check switched back
on fails closed under deny-all. The workload's hosts, its apt sources
included, come from the workload.

## What it declares

- **`agent-skill@1`, optional.** herdr's skill, exposed in the skills
  directories composed kits declare. See [Agent guidance](#agent-guidance).
- **`herdr@<version>`.** The provide another kit can `require`, at the pinned
  release.

No `long-running@1` (see [Sessions](#sessions)), no credentials, no network
policy, no `requires` and no lifecycle hooks. The image config sets no
`ENTRYPOINT`, `ENV` or `LABEL`: the launch command, the environment and the
flavor label are the workload's.

## Content and building

The overlay carries four files:

| Path | Owner | What |
| --- | --- | --- |
| `/usr/local/bin/herdr` | root | herdr's static release binary |
| `/opt/herdr-kit/skills/herdr/SKILL.md` | root | the skill, from `herdr --skill` |
| `/opt/herdr-kit/config.toml` | root | the pristine config |
| `~/.config/herdr/config.toml` | agent | the config herdr reads and writes |

The kit's files sit under `/opt/herdr-kit`, not the workload's
`/usr/local/share/herdr-kit`. An overlay's directories replace the base's,
owner included, and the `shell` workload gives `/usr/local/share` to the
agent, so shipping it would take it back.

[`herdr-mixin.dockerfile`](./herdr-mixin.dockerfile) downloads the herdr
release binary for the target architecture, checks it against a SHA-256 digest
pinned in the recipe, writes the skill file and the config, and stages them
under `/out`. A second stage copies that tree onto a fresh `shell` image and,
as the agent user with no network, fails the build unless `herdr --version`
reports the pinned version and `herdr config check` accepts the config. The
shipped overlay is copied out of that stage.

```console
cd herdr-mixin
docker buildx build . -f herdr-mixin.yaml --output type=cacheonly   # validates
cd .. && sbx kit inspect ./herdr-mixin                              # what it resolved to
```

### Upgrading herdr

This kit carries the same four values as the herdr workload, and a bump moves
them in both kits together:

1. The `version` arg's default in [`herdr-mixin.yaml`](./herdr-mixin.yaml).
2. `HERDR_VERSION`, `HERDR_SHA256_AMD64` and `HERDR_SHA256_ARM64` in
   [`herdr-mixin.dockerfile`](./herdr-mixin.dockerfile).

The workload's [Upgrading herdr](../herdr/README.md#upgrading-herdr) section
shows where the digests come from. The build re-reads `herdr --version` and
fails on a mismatch.

## Debugging

```console
sbx exec <sandbox> -- herdr status
sbx exec <sandbox> -- herdr config check
sbx exec <sandbox> -- tail -n 50 /home/agent/.config/herdr/herdr-server.log
sbx policy log <sandbox>
```

herdr keeps its socket, logs and session state beside its config, in
`~/.config/herdr/`. A blocked `herdr.dev` in `sbx policy log` means herdr
tried to reach it: a check switched back on, a config that is missing or
failed to parse, or a manual `herdr update`.

`/usr/share/sandbox/kit/herdr-mixin/` holds this kit's published descriptor
(`kit.yaml`) and recipe (`kit.dockerfile`), inside any sandbox that composes
it.
