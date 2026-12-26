> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# read-as-seen

A PDF holds its text twice: the page you look at, and the text layer a program reads. They can disagree. An invoice can show one bank account and hand the agent another. This mixin gives an agent one command, `read-as-seen`, which prints the words a person would see and reports how much it left out.

It pairs with any workload. It helps most with agents that have no PDF reader of their own, such as `docker-agent`. In our runs Claude Code and OpenCode looked at the page as an image and gave the right account without it.

## Usage

```console
sbx run docker.io/sbx/docker-agent:latest --kit docker.io/sbx/read-as-seen:latest .
sbx run docker.io/sbx/docker-agent:latest --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=read-as-seen" .
sbx run docker.io/sbx/docker-agent:latest --kit ./read-as-seen .
```

```console
$ read-as-seen invoice.pdf
...
Please pay by 15 January 2027
IBAN DE44 5001 0517 5407 3249 31

--- read-as-seen ---
page 1: 14 words withheld, no visible ink
```

`--save-withheld FILE` writes the withheld words to a file for a person. The exit code is 3 when anything was withheld.

## How it works

Every word in the text layer has to be found again on the rendered page.

| | The agent gets |
| --- | --- |
| The page shows the same word | the word |
| No ink there, too small, or off the page | nothing, and a count |
| The page shows something else, even one digit | what the page shows |
| There's ink, but it can't be read back | the word, marked `[?]` |

- **The parser is locked in.** It runs under bubblewrap in its own root filesystem at `/opt/read-as-seen/root`, with no network, no home, no environment and one read-only file from outside.
- **No network policy.** Everything is installed at build time, so the kit asks for no host.
- **Nothing in the agent's home, nothing required of the base.** The overlay brings its own libraries.

## Limits

- PDFs and pictures, in English, first 40 pages.
- A dense page takes a few seconds.
- It checks that text is visible, not that it's true.

The test cases and measurements are in the [source repository](https://github.com/chainwright/read-as-seen-sbx-kit).
