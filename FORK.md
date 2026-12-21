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

No data migration is needed: the API group, kinds, versions and fields are the same, and pod-template
hashes match upstream v0.6.x (see the hash patch below), so in-flight canaries are not restarted by the
switch. Swap the controller image back to `openkruise/kruise-rollout:<version>` and apply upstream's
CRDs and RBAC (or its chart). Existing `Rollout`, `BatchRelease` and the other objects keep working.

The CRD schemas are not byte-identical: the fork is generated with a newer controller-gen and
gateway-api v1.7 types, so `Rollout` and `TrafficRouting` carry the extra validations those types
declare (at most 50 canary steps, at most 16 header/query matches per step, HTTP path validation).
Objects within those limits are accepted by both. Descriptions are regenerated.

## Upgrading from upstream

Apply the fork's CRDs and RBAC, not just the new image. The fork's ClusterRole also covers
`apps/daemonsets` (native DaemonSet support); with v0.6.x RBAC the manager fails to sync its caches and
restarts.

## Patch list

| Topic | Fork PR | Upstream PR |
|-------|---------|-------------|
| Fork CI, multi-arch image, Dependabot | [#1](https://github.com/kuberik/rollouts/pull/1) | fork only |
| Go 1.27, Kubernetes 0.37, controller-runtime 0.25, gateway-api v1 (GA HTTPRoute, v1beta1 fallback) | [#2](https://github.com/kuberik/rollouts/pull/2) | [#336](https://github.com/openkruise/rollouts/pull/336) (k8s 0.32 part) |
| Stable pod-template hash across k8s.io/api upgrades | [#3](https://github.com/kuberik/rollouts/pull/3) | [#363](https://github.com/openkruise/rollouts/pull/363) |
| Keep canary traffic until stable is ready | [#4](https://github.com/kuberik/rollouts/pull/4) | [#359](https://github.com/openkruise/rollouts/pull/359) |
| Rollback to a scaled-down ReplicaSet | [#5](https://github.com/kuberik/rollouts/pull/5) | [#358](https://github.com/openkruise/rollouts/pull/358) |
| Gateway backendRef matching / canary header | [#6](https://github.com/kuberik/rollouts/pull/6) | [#342](https://github.com/openkruise/rollouts/pull/342) |
| Istio stable destination port | [#7](https://github.com/kuberik/rollouts/pull/7) | [#356](https://github.com/openkruise/rollouts/pull/356) |
| Keep DisableGenerateCanaryService in conversion | [#8](https://github.com/kuberik/rollouts/pull/8) | [#357](https://github.com/openkruise/rollouts/pull/357) |
| Reject v1alpha1 canary Rollout without workloadRef | [#9](https://github.com/kuberik/rollouts/pull/9) | [#353](https://github.com/openkruise/rollouts/pull/353) |
| BatchRelease nil status for unsupported workloads | [#10](https://github.com/kuberik/rollouts/pull/10) | [#354](https://github.com/openkruise/rollouts/pull/354) |
| mse.lua nil annotations | [#11](https://github.com/kuberik/rollouts/pull/11) | [#334](https://github.com/openkruise/rollouts/pull/334) |
| Clear canaryStatus when rollback cancellation completes | [#12](https://github.com/kuberik/rollouts/pull/12) | [#340](https://github.com/openkruise/rollouts/pull/340) |
| Deployment left paused when a new release lands while finalising | [#13](https://github.com/kuberik/rollouts/pull/13) | [#362](https://github.com/openkruise/rollouts/pull/362) |
| e2e: schema-2 DaemonSet image, wait for HTTPRoute CRD | [#1](https://github.com/kuberik/rollouts/pull/1) | [#361](https://github.com/openkruise/rollouts/pull/361) |
| e2e for Envoy Gateway HTTPRoute v1 and Istio ambient (GAMMA) | [#14](https://github.com/kuberik/rollouts/pull/14) | fork only |

Rows for open fork PRs land when those PRs merge.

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
