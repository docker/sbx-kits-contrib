<!--
Thanks for contributing to sbx-kits-contrib!

PRs from forks have CI's `test-kit-e2e` job SKIPPED because GitHub does not
expose `DOCKERPUBLICBOT_USERNAME` / `DOCKERPUBLICBOT_WRITE_PAT` to fork-triggered workflows.
The e2e assertions will not run on your PR — your laptop is the only place
they run before merge. See the checklist below.

A fork's conformance job also degrades to descriptor validation only: `kit-tck`
comes from a private repository, and a fork's token cannot read it. Your kit is
still built — the frontend validates the descriptor during the build, which is
the check that catches most mistakes — but the built artifact is not judged.
-->

## Summary

<!-- What changed and why. -->

## Spec choices worth flagging for review

<!-- Decisions a reviewer should sanity-check: unusual image, deliberately narrow
`network-policy@1` allow-list, workaround for a known bug, etc. -->

## Origin

<!-- Where did the kit come from? One sentence is enough. -->

## Test plan

CI builds the kit, which validates its descriptor, and runs the TCK on every
PR. CI does **not** run e2e on fork PRs (Docker Hub secrets aren't exposed there), so the e2e step below is
required from your side before requesting review.

- [ ] `cd <kit> && docker buildx build . -f <kit>.yaml --output type=cacheonly`
      passes. The build is what validates a v3 descriptor; `sbx kit validate`
      does not accept a v3 source kit.
- [ ] `./scripts/test-kit.sh <kit>` passes (the TCK)
- [ ] `./scripts/test-kit-e2e.sh <kit>` passes. The script applies the same
      `deny-all` baseline CI uses and scopes everything to its own daemon
      (`--app-name sbx-kits-contrib-tck`), so my main sbx state is untouched.
      Every host I added to the `network-policy@1` allow-lists came from
      `sbx --app-name sbx-kits-contrib-tck policy log <tck-e2e-…>`, not a guess.
- [ ] `DRY_RUN=true ./scripts/hub-logo.sh <kit>` resolves the descriptor's
      `iconUrl` to a PNG or SVG, or the kit deliberately declares none.
- [ ] Manual smoke: `sbx run --kit ./<kit>/ <agent>` and verified the kit's
      binary / files / env are inside the running container.

One-time setup if you haven't run e2e on this machine before:
`sbx --app-name sbx-kits-contrib-tck login`.

See [CONTRIBUTING.md → Verifying locally](../CONTRIBUTING.md#verifying-locally)
and [README → Declare every domain your kit needs](../README.md#declare-every-domain-your-kit-needs)
for the cross-arch domain gotchas (`archive.ubuntu.com`,
`security.ubuntu.com`, `ports.ubuntu.com`) and the package-manager refresh trap.
