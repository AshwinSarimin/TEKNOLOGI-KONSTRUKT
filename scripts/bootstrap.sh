#!/usr/bin/env bash
# Bootstrap Flux on the two k3d clusters made by scripts/k3d-up.sh. Per cluster:
#   1. the Flux Operator (Helm)
#   2. the ConfigMap flux-system/platform-ids: the Azure and Entra IDs from the local file
#      (scripts/platform-env.sh), which the tenants substitute into their manifests
#   3. the one credential made by hand: external-secrets/azure-kv-credentials, with which the
#      External Secrets Operator reads every other secret from the Key Vault
#   4. the FluxInstance, which then syncs gitops/fleet/clusters/<cluster> from this repository
#
# The client secret is read from the Key Vault with your `az login` session and never printed.
# Safe to run again: every step creates or updates.
#
# Usage: scripts/bootstrap.sh [hub|workload]   (default: both)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
. "$ROOT/scripts/platform-env.sh"

KV_NAME="$(awk '$1 == "KEY_VAULT_NAME:" { print $2 }' gitops/fleet/common/runtime-info.yaml)"
[ -n "$KV_NAME" ] || { echo "Could not read KEY_VAULT_NAME from gitops/fleet/common/runtime-info.yaml"; exit 1; }

for tool in az helm kubectl; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool"; exit 1; }
done

CLUSTERS=("${@:-hub workload}")
# shellcheck disable=SC2206
CLUSTERS=(${CLUSTERS[*]})

for c in "${CLUSTERS[@]}"; do
  kubectl --context "k3d-k3d-teknologi-$c-cluster" get nodes >/dev/null \
    || { echo "Cluster $c is not reachable. Run scripts/k3d-up.sh first."; exit 1; }
done

az account show >/dev/null 2>&1 || { echo "Not logged in to Azure. Run: az login --tenant \$AZURE_TENANT_ID"; exit 1; }

echo "== Preflight: expiry of the cloud service principal's credentials"
az ad app credential list --id "$CLOUD_CLIENT_ID" --query "[].endDateTime" -o tsv

CLOUD_CLIENT_SECRET="$(az keyvault secret show --subscription "$AZURE_SUBSCRIPTION_ID" \
  --vault-name "$KV_NAME" --name platform-cloud-client-secret --query value -o tsv)"
[ -n "$CLOUD_CLIENT_SECRET" ] || { echo "Key Vault secret platform-cloud-client-secret is empty or unreadable"; exit 1; }

for c in "${CLUSTERS[@]}"; do
  ctx="k3d-k3d-teknologi-$c-cluster"

  echo "== $c: Flux Operator"
  helm upgrade --install flux-operator oci://ghcr.io/controlplaneio-fluxcd/charts/flux-operator \
    --namespace flux-system --create-namespace --kube-context "$ctx" >/dev/null
  kubectl --context "$ctx" -n flux-system rollout status deploy/flux-operator --timeout=300s

  echo "== $c: platform-ids"
  args=()
  for k in "${PLATFORM_ID_KEYS[@]}"; do args+=(--from-literal="$k=${!k}"); done
  kubectl --context "$ctx" -n flux-system create configmap platform-ids "${args[@]}" \
    --dry-run=client -o yaml | kubectl --context "$ctx" apply -f - >/dev/null

  echo "== $c: External Secrets Key Vault credential"
  kubectl --context "$ctx" create namespace external-secrets \
    --dry-run=client -o yaml | kubectl --context "$ctx" apply -f - >/dev/null
  printf '%s' "$CLOUD_CLIENT_SECRET" | kubectl --context "$ctx" -n external-secrets \
    create secret generic azure-kv-credentials \
    --from-literal=clientId="$CLOUD_CLIENT_ID" \
    --from-file=clientSecret=/dev/stdin \
    --from-literal=tenantId="$AZURE_TENANT_ID" \
    --dry-run=client -o yaml | kubectl --context "$ctx" apply -f - >/dev/null

  echo "== $c: FluxInstance"
  kubectl --context "$ctx" apply -f "gitops/fleet/clusters/$c/flux-system/flux-instance.yaml"
done
unset CLOUD_CLIENT_SECRET

echo "== Done. Flux now syncs everything else; follow it with: scripts/status.sh"
