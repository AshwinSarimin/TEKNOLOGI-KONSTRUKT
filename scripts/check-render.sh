#!/usr/bin/env bash
# Offline checks of every manifest tree: `kubectl kustomize` on each kustomization.yaml under
# gitops/ and promises/, and the fleet test (tests/fleet). Exit 1 on the first failure list.
# Usage: scripts/check-render.sh
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
fail=0
count=0
while IFS= read -r k; do
  dir="$(dirname "$k")"
  count=$((count + 1))
  if ! out="$(kubectl kustomize "$dir" 2>&1)"; then
    echo "FAIL $dir"
    echo "$out" | head -5
    fail=1
  fi
done < <(find gitops promises -name kustomization.yaml -not -path '*/node_modules/*' 2>/dev/null | sort)
echo "kustomize: $count trees checked"

if ! (cd tests/fleet && go test ./... >/dev/null); then
  echo "FAIL tests/fleet (run: cd tests/fleet && go test ./...)"
  fail=1
fi
[ "$fail" = 0 ] && echo "OK"
exit "$fail"
