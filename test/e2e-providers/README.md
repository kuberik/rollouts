# Traffic provider e2e (script driven)

Real requests from an in-cluster curl pod are counted per version while a Deployment
canary walks weighted (20% -> 50% -> 100%) and header-match (`x-canary: true`) steps,
rolls back to stable, and finalizes. Assertions cover the request split, that the stable
route is restored, and that the canary Service and route rules are removed.

| Suite | Provider |
|-------|----------|
| `envoy-gateway` | Envoy Gateway, Gateway API `v1` HTTPRoute, parentRef Gateway |
| `istio-ambient` | Istio ambient + waypoint, HTTPRoute with a Service parentRef (GAMMA) |

Run against a kind cluster that already has the manager deployed
(`IMG=... ./scripts/deploy_kind.sh`):

    ./test/e2e-providers/run.sh envoy-gateway
    ./test/e2e-providers/run.sh istio-ambient

Versions are pinned in each `provider.sh` (`ENVOY_GATEWAY_VERSION`, `ISTIO_VERSION`,
`GATEWAY_API_VERSION`) and can be overridden through the environment. `ISTIOCTL` may point
to an existing istioctl binary.
