# Architecture

## Clusters and GitOps

Two k3d clusters in one Colima VM:

| Cluster | Runs |
|---|---|
| hub (`k3d-teknologi-hub-cluster`) | Kratix and the Promises, the hub-watcher, the REST API, Headlamp, Backstage, External Secrets, cert-manager |
| workload (`k3d-teknologi-workload-cluster`) | Crossplane (Azure and Kubernetes providers), the workload-watcher, External Secrets, cert-manager, and everything Kratix schedules to it |

Each cluster runs its own Flux, installed by the Flux Operator and described by a `FluxInstance` in `gitops/fleet/clusters/<cluster>/flux-system/`. Flux syncs that folder from this repository. From there:

- `tenants.yaml` applies the ResourceSet `gitops/fleet/tenants/infra.yaml`, which renders one Flux Kustomization per tenant and stage from the cluster's list in `cluster-infra-rsp.yaml`. A stage (`controllers`, `configs`, ...) waits for the previous one, so objects that need CRDs come after the Helm release that brings them.
- `flux-runtime-info` (chart versions, domain, registry) and `platform-ids` (the Azure and Entra IDs, made by `scripts/bootstrap.sh` from a local file) are substituted into tenant manifests (`${NAME}`) where the tenant sets `substitute: true`.

Kratix on the hub writes the manifests for the workload cluster to TEKNOLOGI-KONSTRUKT-STATE (GitStateStore, Destination path `workload`). The workload cluster's Flux reads that repository with two Kustomizations: `kratix-dependencies` (Promise definitions: XRDs, Compositions) first, then `kratix-resources` (the XRs of the requests). The hub has no credential for the workload cluster.

## Secrets

Every secret lives in the Azure Key Vault. External Secrets turns it into Kubernetes Secrets through the ClusterSecretStore on each cluster. The only credential made by hand is the store's own, `external-secrets/azure-kv-credentials`, created by `scripts/bootstrap.sh`.
