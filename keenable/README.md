> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# Keenable (live web search and fetch)

A `kind: mixin` kit that gives any Docker Sandboxes agent live web access through
[Keenable](https://keenable.ai): search the web and read any page as clean markdown. It installs the
[`keenable`](https://pypi.org/project/keenable/) Python SDK as the agent user. An API key is optional;
when you store one, it is wired through the sbx proxy so the key never enters the sandbox.

## Usage

No setup is needed to try it. Layer the kit onto any agent. From the image published by this repo:

```console
sbx run --kit "docker.io/sbx/keenable:latest" claude
```

From this repo over git:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=keenable" claude
```

From a local clone:

```console
sbx run --kit ./keenable/ claude
```

Without a key the SDK uses Keenable's public tier, which has a lower hourly rate limit. To lift it, store a key
once (create one at <https://keenable.ai>):

```console
sbx secret set -g keenable
```

On the next run sbx asks you to approve sending the `keenable` credential to `api.keenable.ai`. The agent can then
call the SDK directly:

```python
from keenable import Keenable
keenable = Keenable()                                   # key (if any) handled by the proxy
results = keenable.search("docker sandboxes mixin kit", max_results=5)
print(results.to_context())                             # numbered, citable block for a prompt
pages = keenable.fetch([r.url for r in results.results[:2]])   # pages as clean markdown
```

## How the kit works

- **Install**: `pip install --user keenable==<pinned>` as user `1000`, followed by an import check, so a broken
  install fails sandbox creation instead of surfacing as a missing module mid-task. The pin lives once, in the
  `version` arg of `keenable.yaml`; the descriptor's `version:` (the published tag), its `provides` entry and
  the install hook all resolve from it. The default is the current PyPI release.
- **Credential**: one `apiKey` credential, `optional: true`, `proxyManaged`, injected as the `X-API-Key` header on
  `api.keenable.ai` only. It is optional because the SDK is keyless by default and a key only lifts the hourly
  rate limit. When a key is stored, in-container `KEENABLE_API_KEY` is the `proxy-managed` sentinel; when not,
  it is unset and the SDK stays on the public tier.
- **Network**: `pypi.org` and `files.pythonhosted.org` during the install phase, `api.keenable.ai` at runtime.
  Nothing else is reachable, which the agent context explains to the agent (URLs found in a result must be read
  through `keenable.fetch`, not `curl`).
- **Why the install stays a create-time hook**: same reasoning as the [`firecrawl`](../firecrawl) kit. A
  `pip install --user` lands under the interpreter's `site-packages`, and the kit is a mixin whose base is chosen
  later, so installing at create time resolves against the Python that is actually present.

## Data handling

Keenable logs search and fetch requests under its default data policy, with or without a key; zero data
retention is an Enterprise option. See <https://docs.keenable.ai/data-privacy>.

## Cleanup

The kit writes nothing to the host. Remove a stored key with `sbx secret rm keenable` if you no longer need it.
