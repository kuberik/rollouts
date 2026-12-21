# Istio ambient mode, waypoint, HTTPRoute with a Service parentRef (Gateway API GAMMA / mesh)
NS=amb
ROUTE=httproute/echo
ISTIO_VERSION="${ISTIO_VERSION:-1.32.2}"
URL="http://echo.amb/"

install_provider() {
  local bin="${ISTIOCTL:-}"
  if [ -z "$bin" ]; then
    local dir; dir="$(mktemp -d)"
    curl -fsSL "https://github.com/istio/istio/releases/download/${ISTIO_VERSION}/istioctl-${ISTIO_VERSION}-linux-amd64.tar.gz" | tar -xz -C "$dir"
    bin="$dir/istioctl"
  fi
  # Gateway API CRDs (standard channel) are not shipped by istio or kind.
  kubectl apply -f "https://github.com/kubernetes-sigs/gateway-api/releases/download/${GATEWAY_API_VERSION:-v1.4.1}/standard-install.yaml"
  "$bin" install --set profile=ambient --set hub=docker.io/istio --set values.global.hub=docker.io/istio -y --readiness-timeout 8m0s
}

route_ready() {
  [ "$(kubectl -n "$NS" get httproute echo -o jsonpath='{.status.parents[0].conditions[?(@.type=="Accepted")].status}')" = "True" ] &&
    [ "$(kubectl -n "$NS" get gateway wp -o jsonpath='{.status.conditions[?(@.type=="Programmed")].status}')" = "True" ]
}

resolve_url() { :; }
