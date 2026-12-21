#!/usr/bin/env bash
# Shared helpers for the script-driven traffic provider e2e suites.
# Every provider directory defines NS, URL, ROUTE and install_provider() in provider.sh
# plus app.yaml, rollout-weighted.yaml and rollout-header.yaml.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CURL_POD="${CURL_POD:-curl}"
REQUESTS="${REQUESTS:-100}"

log() { echo "[$(date +%H:%M:%S)] $*"; }
fail() { echo "FAIL: $*" >&2; exit 1; }

# wait_for DESC TIMEOUT_SECONDS COMMAND...  (polls every 3s)
wait_for() {
  local desc=$1 timeout=$2; shift 2
  local deadline=$((SECONDS + timeout))
  until "$@" >/dev/null 2>&1; do
    if [ "$SECONDS" -ge "$deadline" ]; then fail "timed out after ${timeout}s waiting for: ${desc}"; fi
    sleep 3
  done
}

rollout_field() { kubectl -n "$NS" get rollout echo -o "jsonpath=$1"; }

step_paused() { # index
  [ "$(rollout_field '{.status.canaryStatus.currentStepIndex}')" = "$1" ] &&
    [ "$(rollout_field '{.status.canaryStatus.currentStepState}')" = "StepPaused" ]
}
rollout_completed() {
  [ "$(rollout_field '{.status.phase}')" = "Healthy" ] &&
    [ "$(rollout_field '{.status.canaryStatus.currentStepState}')" = "Completed" ]
}
serves_v1() { kubectl -n "$NS" exec "$CURL_POD" -- curl -sf -m 5 $URL | grep -q v1; }
canary_gone() { ! kubectl -n "$NS" get svc echo-canary >/dev/null 2>&1; }
route_clean() { ! kubectl -n "$NS" get "$ROUTE" -o yaml | grep -q 'echo-canary'; }

wait_step() { wait_for "rollout step $1 paused" 240 step_paused "$1"; }
wait_completed() { wait_for "rollout completed" 360 rollout_completed; }
# A cancelled rollout ends Healthy with Progressing=False/Completed. Without openkruise/rollouts#340
# canaryStatus keeps the step state it had when the rollback started, so don't look at it here.
rollout_cancelled() {
  [ "$(rollout_field '{.status.phase}')" = "Healthy" ] &&
    [ "$(rollout_field '{.status.conditions[?(@.type=="Progressing")].reason}')" = "Completed" ]
}
wait_cancelled() { wait_for "rollout cancelled" 360 rollout_cancelled; }
wait_cleanup() { wait_for "canary service removed" 120 canary_gone; wait_for "route free of canary refs" 60 route_clean; }

approve() {
  kubectl -n "$NS" patch rollout echo --subresource=status --type=merge \
    -p '{"status":{"canaryStatus":{"currentStepState":"StepReady"}}}' >/dev/null
}

set_version() { # v1|v2|v3 ; the http-echo -text arg is the "version"
  kubectl -n "$NS" patch deploy echo --type=json \
    -p "[{\"op\":\"replace\",\"path\":\"/spec/template/spec/containers/0/args/0\",\"value\":\"-text=$1\"}]" >/dev/null
}

# tally [HEADER] -> prints "v1=N v2=N ..." for REQUESTS requests from the in-cluster curl pod
tally() {
  local hdr=${1:-}
  kubectl -n "$NS" exec "$CURL_POD" -- sh -c \
    "for i in \$(seq 1 $REQUESTS); do curl -s -m 5 ${hdr:+-H '$hdr'} ${CURL_EXTRA:-} $URL; echo; done" |
    grep -v '^$' | sort | uniq -c | awk '{printf "%s=%s ", $2, $1} END {print ""}'
}
count_of() { # "v1=3 v2=7" v2
  local n; n=$(echo "$1" | tr ' ' '\n' | awk -F= -v v="$2" '$1==v {print $2}'); echo "${n:-0}"
}
assert_between() { # DESC VALUE LO HI
  if [ "$2" -lt "$3" ] || [ "$2" -gt "$4" ]; then fail "$1: got $2, want [$3,$4]"; fi
  log "ok: $1 = $2 (want [$3,$4])"
}

dump_state() {
  echo "---- diagnostics"
  kubectl -n "$NS" get rollout,deploy,pods,svc -o wide || true
  kubectl -n "$NS" get "$ROUTE" -o yaml || true
  kubectl -n "$NS" get rollout echo -o yaml || true
  kubectl -n kruise-rollout get pods -o wide || true
  kubectl -n kruise-rollout get pods -o jsonpath='{range .items[*]}{.metadata.name}{" lastState="}{.status.containerStatuses[0].lastState}{"\n"}{end}' || true
  echo "---- previous manager container (if it restarted)"
  kubectl -n kruise-rollout logs deploy/kruise-rollout-controller-manager --previous --tail=120 | cut -c1-400 || true
  echo "---- current manager container"
  kubectl -n kruise-rollout logs deploy/kruise-rollout-controller-manager --tail=200 | cut -c1-300 || true
}

run_suite() {
  source "$HERE/$1/provider.sh"
  trap 'rc=$?; if [ $rc -ne 0 ]; then dump_state; fi' EXIT
  local dir="$HERE/$1"
  log "installing provider"; install_provider
  log "deploying app"; kubectl apply -f "$dir/app.yaml"
  wait_for "app pods ready" 300 kubectl -n "$NS" wait --for=condition=Ready pod --all --timeout=5s
  wait_for "route accepted" 240 route_ready
  resolve_url; log "URL=$URL"
  local out
  wait_for "data path serves v1" 180 serves_v1

  out=$(tally); log "baseline: $out"
  assert_between "baseline v1" "$(count_of "$out" v1)" "$REQUESTS" "$REQUESTS"

  log "== weighted canary 20% -> 50% -> 100%"
  kubectl apply -f "$dir/rollout-weighted.yaml"
  wait_for "rollout healthy" 60 rollout_completed
  set_version v2
  wait_step 1
  out=$(tally); log "step 20%: $out"
  assert_between "20% step canary share" "$(count_of "$out" v2)" $((REQUESTS * 8 / 100)) $((REQUESTS * 35 / 100))
  approve; wait_step 2
  out=$(tally); log "step 50%: $out"
  assert_between "50% step canary share" "$(count_of "$out" v2)" $((REQUESTS * 30 / 100)) $((REQUESTS * 70 / 100))
  approve; wait_completed; wait_cleanup
  out=$(tally); log "after finalize: $out"
  assert_between "finalized v2" "$(count_of "$out" v2)" "$REQUESTS" "$REQUESTS"

  log "== header match canary (x-canary: true) and rollback"
  kubectl apply -f "$dir/rollout-header.yaml"
  set_version v3
  wait_step 1
  out=$(tally); log "header step, no header: $out"
  assert_between "no header stays stable" "$(count_of "$out" v2)" "$REQUESTS" "$REQUESTS"
  out=$(tally 'x-canary: true'); log "header step, x-canary true: $out"
  assert_between "header true goes canary" "$(count_of "$out" v3)" "$REQUESTS" "$REQUESTS"
  out=$(tally 'x-canary: false'); log "header step, x-canary false: $out"
  assert_between "header false stays stable" "$(count_of "$out" v2)" "$REQUESTS" "$REQUESTS"
  log "rollback to stable"
  set_version v2
  wait_cancelled; wait_cleanup
  out=$(tally 'x-canary: true'); log "after rollback, x-canary true: $out"
  assert_between "rollback restores stable routing" "$(count_of "$out" v2)" "$REQUESTS" "$REQUESTS"
  log "PASS $1"
}
