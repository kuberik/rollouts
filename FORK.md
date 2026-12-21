# kuberik/rollouts: a soft fork of openkruise/rollouts

## Why this fork exists

Kuberik depends on Kruise Rollouts. Upstream has been slow to merge changes: the last release is
v0.6.3 (2026-09-11), about 39 pull requests are open, and the dependencies were Go 1.20, Kubernetes
0.28, controller-runtime 0.16 and gateway-api 0.8.1. We need current dependencies and a few bug
fixes now, so we carry them here and keep proposing every one of them upstream.

## What differs from upstream

- Same API group, kinds and fields: `rollouts.kruise.io` `Rollout`, `BatchRelease`, `RolloutHistory`,
  `TrafficRouting`, v1alpha1 and v1beta1, same conversion. New fields, if any, are additive and optional.
- Current dependencies (Go, Kubernetes, controller-runtime, gateway-api).
- Bug fixes listed in the patch table below.
- Multi-arch image published to `ghcr.io/kuberik/kruise-rollout` (linux/amd64, linux/arm64).
- CI: one e2e matrix over current Kubernetes versions, Dependabot for dependencies.

## Switching back to upstream

The CRDs are identical, so no migration is needed. Swap the controller image back to
`openkruise/kruise-rollout:<version>` and, if you install with the chart, the chart back to
upstream's. Existing `Rollout`, `BatchRelease` and the other objects keep working as they are.

## Patch list

| Topic | Fork PR | Upstream PR |
|-------|---------|-------------|
| _TBD_ | _TBD_   | _TBD_       |

A patch is dropped from this table (and from the fork) once upstream has it.

## Sync policy

- `master` is a pure mirror of `openkruise/rollouts` master. It is never pushed to by hand.
- `main` is the fork's default branch. Merge upstream `master` into `main` monthly, and on each
  upstream release.
- Every fork patch is also proposed upstream, as its own branch and PR, rebasable on upstream master.
- When upstream has a patch, drop ours during the next sync.

## Versioning

Tags are `vX.Y.Z-kuberik.N`, where `vX.Y.Z` is the upstream version the fork tracks and `N` counts
fork releases on top of it, for example `v0.7.0-kuberik.1`. A tag push builds the image
(tags `vX.Y.Z-kuberik.N` and `latest`) and creates a GitHub release with `crds.yaml` and
`install.yaml` attached. Pushes to `main` publish `main` and `sha-<short>`.
