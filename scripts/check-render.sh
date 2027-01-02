#!/usr/bin/env bash
# Offline checks of every manifest tree: `kubectl kustomize` (with no load restriction, as Flux
# builds) on each kustomization.yaml under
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
  if ! out="$(kubectl kustomize --load-restrictor LoadRestrictionsNone "$dir" 2>&1)"; then
    echo "FAIL $dir"
    echo "$out" | head -5
    fail=1
  fi
done < <(find gitops promises -name kustomization.yaml -not -path '*/node_modules/*' 2>/dev/null | sort)
echo "kustomize: $count trees checked"

# Every ${NAME} in a tenant that substitutes must be defined: flux-runtime-info, plus the
# platform-ids keys (dummy values here; the real ones are only on the clusters).
set -a
eval "$(yq '.data | to_entries | .[] | .key + "=" + .value' gitops/fleet/common/runtime-info.yaml)"
eval "$(sed -n 's/^PLATFORM_ID_KEYS=(\(.*\))$/\1/p' scripts/platform-env.sh | tr ' ' '\n' | sed 's/$/=dummy/')"
set +a
subst=0
for rsp in gitops/fleet/clusters/*/cluster-infra-rsp.yaml; do
  cluster="$(yq '.spec.defaultValues.cluster' "$rsp")"
  while IFS= read -r line; do
    tenant="${line%% *}"; stages="${line#* }"
    for st in $stages; do
      dir="gitops/infra/$tenant/overlays/$cluster/$st"
      subst=$((subst + 1))
      if ! out="$(kubectl kustomize --load-restrictor LoadRestrictionsNone "$dir" 2>&1 | flux envsubst --strict 2>&1 >/dev/null)"; then
        echo "FAIL substitution $dir: $out"
        fail=1
      fi
    done
  done < <(yq '.spec.defaultValues.tenants[] | select(.substitute) | .name + " " + (.stages | join(" "))' "$rsp")
done
echo "substitution: $subst stages checked"

if ! (cd tests/fleet && go test ./... >/dev/null); then
  echo "FAIL tests/fleet (run: cd tests/fleet && go test ./...)"
  fail=1
fi
[ "$fail" = 0 ] && echo "OK"
exit "$fail"
