# Operations

All commands run from the repository root. The kube contexts are `k3d-k3d-teknologi-hub-cluster` and `k3d-k3d-teknologi-workload-cluster`.

## Health

```bash
scripts/status.sh
flux --context k3d-k3d-teknologi-hub-cluster get kustomizations
flux --context k3d-k3d-teknologi-hub-cluster get helmreleases -A
```

## Make Flux apply a change now

Flux polls the repository every minute and each tenant every 30 minutes. To apply at once:

```bash
flux --context k3d-k3d-teknologi-hub-cluster reconcile source git flux-system
flux --context k3d-k3d-teknologi-hub-cluster reconcile kustomization <tenant>-<stage>
```

## Add a tenant to a cluster

1. Create `gitops/infra/<tenant>/base/<stage>/` and `gitops/infra/<tenant>/overlays/<cluster>/<stage>/` for each stage.
2. Add the tenant to `gitops/fleet/clusters/<cluster>/cluster-infra-rsp.yaml`, with every key (`name`, `stages`, `dependsOn`, `substitute`).
3. `scripts/check-render.sh` must print `OK`.

## After a reboot

```bash
colima start
scripts/k3d-up.sh
scripts/status.sh
```

To stop without deleting: `k3d cluster stop k3d-teknologi-hub-cluster k3d-teknologi-workload-cluster`.

## Offline checks before a commit

```bash
scripts/check-render.sh
```
