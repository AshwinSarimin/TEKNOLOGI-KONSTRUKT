#!/usr/bin/env bash
# Read-only health overview of both Konstrukt clusters. Prints no secrets.
# Usage: scripts/status.sh
set -uo pipefail

for ctx in k3d-k3d-teknologi-hub-cluster k3d-k3d-teknologi-workload-cluster; do
  echo "################ $ctx"
  echo "== Flux"
  kubectl --context "$ctx" -n flux-system get fluxinstance,resourcesets 2>/dev/null
  kubectl --context "$ctx" get kustomizations.kustomize.toolkit.fluxcd.io,helmreleases -A \
    -o custom-columns='KIND:.kind,NS:.metadata.namespace,NAME:.metadata.name,READY:.status.conditions[?(@.type=="Ready")].status,MESSAGE:.status.conditions[?(@.type=="Ready")].message' 2>/dev/null
  echo "== ExternalSecrets"
  kubectl --context "$ctx" get externalsecrets -A \
    -o custom-columns='NS:.metadata.namespace,NAME:.metadata.name,READY:.status.conditions[0].status,REASON:.status.conditions[0].reason' 2>/dev/null
  echo "== Certificates"
  kubectl --context "$ctx" get certificates -A 2>/dev/null
  echo "== Pods not Running/Completed"
  kubectl --context "$ctx" get pods -A --no-headers | awk '$4 != "Running" && $4 != "Completed"'
  echo "== Node memory"
  kubectl --context "$ctx" top nodes 2>/dev/null || echo "(metrics not ready yet)"
done
