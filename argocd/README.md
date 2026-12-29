> [!NOTE]
> <strong>Experimental: Sandbox Kit v3</strong>
>
> This kit uses the experimental [Sandbox Kit specification](https://github.com/docker/sandbox-kit-spec), specifically [v3](https://github.com/docker/sandbox-kit-spec/blob/main/docs/spec/SPEC-v3.md). The format and runtime behavior may change before v3 is stable.

# argocd: Argo CD CLI

A mixin kit that installs the [Argo CD](https://argo-cd.readthedocs.io/) CLI (`argocd`) and authenticates it against your Argo CD server through the sandbox proxy. An agent can check why an application is out of sync, read its history, show a diff and, if the token allows it, sync. The API token stays on the host. Pairs with any base agent.

## Usage

Store an Argo CD API token once on the host:

```console
sbx secret set argocd
```

Then run any agent with the kit, naming your server:

```console
sbx run --kit "docker.io/sbx/argocd:latest" --kit-arg argocd.host=argocd.example.com claude
```

Or from this repo over git, or a local clone:

```console
sbx run --kit "git+https://github.com/docker/sbx-kits-contrib.git#dir=argocd" --kit-arg argocd.host=argocd.example.com claude
sbx run --kit ./argocd/ --kit-arg argocd.host=argocd.example.com claude
```

Verify inside the sandbox:

```console
argocd account get-user-info
argocd app list
```

There is no `argocd login` step.

## Give the agent a small token

The proxy keeps the token from leaking. It does not limit what the agent can do with it: a token that can sync production lets the agent sync production. Argo CD's RBAC is the control that matters, so do not use an admin token.

A read-only local account is a good start. Add the account in `argocd-cm`:

```yaml
data:
  accounts.agent: apiKey
```

Give it the built-in read-only role in `argocd-rbac-cm`:

```yaml
data:
  policy.csv: |
    g, agent, role:readonly
```

Then create a token that expires:

```console
argocd account generate-token --account agent --expires-in 24h
```

With this role `argocd app sync` fails with `PermissionDenied`. To allow syncs for one project, add a narrow rule such as `p, agent, applications, sync, my-project/*, allow`.

## Arguments

| Argument | Default | Purpose |
|---|---|---|
| `host` | required | Argo CD server hostname, with an optional port. Sets the network rule, the injection domain and `ARGOCD_SERVER`. |
| `version` | `3.6.7` | CLI release built into the kit. Resolves at build, and the pinned checksums make any other value fail the build. |

## How auth works

`ARGOCD_AUTH_TOKEN` holds a sentinel inside the sandbox. On each request to `host` the proxy replaces the `token` header with the real token.

The header name matters. The CLI sends its token as gRPC metadata called `token`, which over gRPC-Web is an HTTP header of the same name. The server [reads that header first](https://github.com/argoproj/argo-cd/blob/v3.6.7/server/server.go#L1696-L1712) and only then looks at `Authorization`. Injecting the usual `Authorization: Bearer` leaves the sentinel in `token`, and every call fails with `invalid session: token is malformed`.

The kit sets `ARGOCD_OPTS=--grpc-web`. Without it the CLI tries native gRPC first, which does not go through `HTTPS_PROXY`, and prints a warning each time it falls back.

## Limits

- **The REST API is not authenticated.** It accepts `Authorization` but not `token`, and one credential injects one header. Use `argocd ... -o json` for machine-readable output.
- **One server per sandbox.** Use a second sandbox for a second Argo CD.
- **The server needs to be reachable over HTTPS from the host,** with a certificate the host trusts.
- **No kubeconfig.** `argocd --core` and the `argocd admin` commands that read a cluster will not work.

## Network policy

The only allowed host is your Argo CD server, at runtime. The CLI is downloaded when the kit is built, so there is no install phase. Argo CD's repo-server fetches your Git and Helm sources, not the sandbox, so those hosts are not listed either.

## Updating the CLI

Change the `version` default in `argocd.yaml` and both checksums in `argocd.dockerfile`, using `cli_checksums.txt` from the [Argo CD release](https://github.com/argoproj/argo-cd/releases). The build runs the binary and fails if its version disagrees.

## Cleanup

```console
sbx secret rm argocd
```

Revoke the token in Argo CD as well if you no longer need it.
