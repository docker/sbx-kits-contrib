# Tavily

Add the [Tavily CLI](https://github.com/tavily-ai/cli) to Claude Code, Codex or a
shell in Docker Sandboxes. Use `tvly` to search the web, extract page content,
map and crawl websites, or run research tasks.

## Set up Docker and Tavily

[Install Docker Sandboxes](https://docs.docker.com/sandboxes-cli/install/),
then sign in to Docker from a terminal on your computer.

```sh
sbx login
```

If you haven't set a network policy yet, enable access to common development
services with Docker's balanced policy.

```sh
sbx policy init balanced
```

Get a [Tavily API key](https://app.tavily.com/). Run the command below and paste
the key at Docker's prompt. Docker saves it for the `tavily-demo` sandbox only.

```sh
sbx secret set tavily --sandbox tavily-demo
```

## Start a sandbox

Run **one** launch command from the folder you want to share. Docker mounts
that folder in `tavily-demo` and starts your chosen agent or shell with
`tvly` installed. To build the kit yourself, [run from source](#run-from-source).

If prompted, approve sending the Tavily key to `api.tavily.com` and sign in
to your chosen agent.

Start **Claude Code** with Tavily.

```sh
sbx run --name tavily-demo --kit docker.io/sbx/tavily:latest claude
```

Start **Codex** with Tavily.

```sh
sbx run --name tavily-demo --kit docker.io/sbx/tavily:latest codex
```

Open a **shell** to run `tvly` directly.

```sh
sbx run --name tavily-demo --kit docker.io/sbx/tavily:latest shell
```

## Try a research task

Paste this prompt into Claude Code or Codex.

> Use `tvly search` to find Docker's official installation guide for Docker
> Sandboxes. Read it with `tvly extract --extract-depth advanced`. Compare the
> prerequisites for macOS and Ubuntu in a table and cite the guide.

## Use the CLI in a shell

Inside the sandbox, start the interactive prompt. Type `help` to list commands
and `exit` to return to the shell.

```sh
tvly
```

You can also run these commands directly in the sandbox shell.

```sh
# Find up to three installation guides on Docker's documentation site.
tvly search "Docker Sandboxes installation site:docs.docker.com" --max-results 3 --json

# Read the installation guide using advanced extraction.
tvly extract https://docs.docker.com/sandboxes-cli/install/ --extract-depth advanced --json

# List up to five URLs from Tavily's documentation site.
tvly map https://docs.tavily.com --limit 5 --json
```

Tavily requests use credits. These commands show the available options
without starting a job.

```sh
tvly crawl --help
tvly research --help
```

## Run from source

After saving your key, choose one of these commands to create `tavily-demo`
from source. The name must be unused.

Fetch the kit from **GitHub**, build it and start Claude Code.

```sh
sbx run --name tavily-demo --kit 'git+https://github.com/docker/sbx-kits-contrib.git#dir=tavily' claude
```

From the root of a **local checkout** of `sbx-kits-contrib`, build the kit
from your files and start Claude Code.

```sh
sbx run --name tavily-demo --kit ./tavily claude
```

## How authentication works

Docker's proxy adds your key only to HTTPS requests to `api.tavily.com`.
The agent sees a placeholder and can use your Tavily credits. You can skip
`tvly login` and `tvly init`. Tavily fetches pages remotely, so send only
public queries and URLs.

## Stop, resume or remove the sandbox

Run the command you need on your computer.

| Command | What it does |
| --- | --- |
| `sbx stop tavily-demo` | Stops the sandbox and keeps its state. |
| `sbx run --name tavily-demo` | Reopens the sandbox with its original agent or shell. |
| `sbx rm tavily-demo` | Deletes the sandbox and its scoped key. Save your work first. |

To reuse the name with a different launch option, remove the old sandbox,
[save the key again](#set-up-docker-and-tavily) and run the new launch command.
