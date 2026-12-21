#!/usr/bin/env bash
# Usage: test/e2e-providers/run.sh <envoy-gateway|istio-ambient>
# Needs a kind cluster with the kruise-rollout manager already deployed (scripts/deploy_kind.sh).
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ -d "$HERE/${1:?provider}" ] || { echo "unknown provider $1" >&2; exit 2; }
source "$HERE/lib.sh"
run_suite "$1"
