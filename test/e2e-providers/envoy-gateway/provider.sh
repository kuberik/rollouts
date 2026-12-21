# Envoy Gateway + Gateway API v1 HTTPRoute (parentRef: Gateway)
NS=eg
ROUTE=httproute/echo
ENVOY_GATEWAY_VERSION="${ENVOY_GATEWAY_VERSION:-v1.10.1}"
URL=""

install_provider() {
  helm upgrade --install eg "oci://docker.io/envoyproxy/gateway-helm" --version "$ENVOY_GATEWAY_VERSION" \
    -n envoy-gateway-system --create-namespace --wait --timeout 6m
  kubectl get crd httproutes.gateway.networking.k8s.io -o jsonpath='{.spec.versions[*].name}{" "}{.metadata.annotations}{"\n"}'
}

route_ready() {
  [ "$(kubectl -n "$NS" get httproute echo -o jsonpath='{.status.parents[0].conditions[?(@.type=="Accepted")].status}')" = "True" ] &&
    kubectl -n envoy-gateway-system get svc -l gateway.envoyproxy.io/owning-gateway-name=gw,gateway.envoyproxy.io/owning-gateway-namespace=eg -o name | grep -q . &&
    kubectl -n envoy-gateway-system wait --for=condition=Available deploy -l gateway.envoyproxy.io/owning-gateway-name=gw --timeout=5s
}

resolve_url() {
  local svc
  svc=$(kubectl -n envoy-gateway-system get svc -l gateway.envoyproxy.io/owning-gateway-name=gw,gateway.envoyproxy.io/owning-gateway-namespace=eg -o jsonpath='{.items[0].metadata.name}')
  URL="http://${svc}.envoy-gateway-system/"
}
