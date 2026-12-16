> **This v2 kit is discontinued. Use [`docker.io/sbx/github-ssh`](https://hub.docker.com/r/sbx/github-ssh) instead**, the Sandbox Kit v3 version, maintained as a Docker Hardened Image.
>
> This copy is the older Sandbox Kit v2 build, frozen on the `v2` branch: no fixes, no builds, no releases. sbx does not mix v2 kits with v3 kits or the built-in agents, so `#ref=v2&dir=github-ssh` is only an option when every kit in the sandbox, the agent included, is v2.
>
> Details: [docker/sbx-kits-contrib#550](https://github.com/docker/sbx-kits-contrib/issues/550).

# github-ssh

A mixin that pre-populates `~/.ssh/known_hosts` with GitHub's host keys so
SSH operations to GitHub work without interactive host verification prompts.

Without this kit, SSH connections from a sandbox to GitHub fail because there
is no TTY available to interactively accept a new host key.

## Prerequisites

Your SSH key must be loaded in the agent on the host and registered with your
GitHub account. Start the sandbox with this kit attached, from its published OCI artifact on Docker Hub:

```console
sbx run --kit "docker.io/sbx/github-ssh-kit:latest" claude
```

Or from a git URL targeting this repo:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=github-ssh" claude
```

## Usage

Once the kit is installed, SSH operations to GitHub work without any
additional configuration:

```console
git clone git@github.com:org/repo.git
git push origin my-branch
```

## Composing with git-ssh-sign

If you also want SSH commit signing, combine this kit with
[git-ssh-sign](../git-ssh-sign/):

```console
sbx run \
  --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=github-ssh" \
  --kit "git+https://github.com/docker/sbx-kits-contrib.git#ref=v2&dir=git-ssh-sign" \
  claude
```

## How it works

At install time, the kit fetches GitHub's current SSH host keys from
[`https://api.github.com/meta`](https://api.github.com/meta) (the canonical
source GitHub publishes) and appends them to
`/home/agent/.ssh/known_hosts`. Using the HTTPS metadata endpoint works
through HTTPS-only proxies where `ssh-keyscan` cannot reach port 22, and
avoids hardcoding keys that GitHub may rotate.
