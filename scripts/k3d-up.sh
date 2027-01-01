#!/usr/bin/env bash
# Create (or start) the Konstrukt hub and workload k3d clusters on this Mac.
# Safe to run again: an existing cluster is started, not recreated.
# Usage: scripts/k3d-up.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
. "$ROOT/scripts/platform-env.sh"

HUB="k3d-teknologi-hub-cluster"
WORKLOAD="k3d-teknologi-workload-cluster"
PROXY_ARG='--kube-proxy-arg=proxy-mode=ipvs@server:*'

# Go runtime limits for the k3s server process (API server, controllers, scheduler, kubelet
# and kine in one binary): collect at 50% heap growth, soft cap above the live heap.
K3S_GOGC="50"
HUB_GOMEMLIMIT="768MiB"
WORKLOAD_GOMEMLIMIT="1024MiB"

for tool in colima docker k3d kubectl; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool"; exit 1; }
done

docker info >/dev/null 2>&1 || { echo "Docker is not reachable. Start Colima first."; exit 1; }
CONTEXT="$(docker context show)"
case "$CONTEXT" in
  colima*) echo "Docker context: $CONTEXT" ;;
  *) echo "Docker context is '$CONTEXT', not Colima. Run: docker context use colima"; exit 1 ;;
esac

OIDC_ISSUER="https://login.microsoftonline.com/$AZURE_TENANT_ID/v2.0"

# Hub only: the API server trusts Entra ID tokens of the platform app, so people (Headlamp,
# kubectl) act as themselves. Users become oidc:<email>, groups oidc:<group object ID>.
HUB_ARGS=(
  --env "GOGC=$K3S_GOGC@server:*"
  --env "GOMEMLIMIT=$HUB_GOMEMLIMIT@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-issuer-url=$OIDC_ISSUER@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-client-id=$ENTRA_CLIENT_ID@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-username-claim=email@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-username-prefix=oidc:@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-groups-claim=groups@server:*"
  --k3s-arg "--kube-apiserver-arg=oidc-groups-prefix=oidc:@server:*"
)

WORKLOAD_ARGS=(
  --env "GOGC=$K3S_GOGC@server:*"
  --env "GOMEMLIMIT=$WORKLOAD_GOMEMLIMIT@server:*"
)

up() {
  local name="$1" api="$2" http="$3" https="$4"
  shift 4
  if k3d cluster get "$name" >/dev/null 2>&1; then
    echo "Cluster $name exists, starting it (API server flags and k3s env apply only at create)"
    k3d cluster start "$name"
  else
    k3d cluster create "$name" --api-port "$api" --servers 1 \
      -p "$http:80@loadbalancer" -p "$https:443@loadbalancer" \
      --k3s-arg "$PROXY_ARG" "$@"
  fi
}

up "$HUB" 6550 8080 443 "${HUB_ARGS[@]}"
up "$WORKLOAD" 6551 9080 9443 "${WORKLOAD_ARGS[@]}"

kubectl config get-contexts "k3d-$HUB" "k3d-$WORKLOAD"
