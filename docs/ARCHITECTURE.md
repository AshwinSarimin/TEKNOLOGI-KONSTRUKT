# Architecture

## Clusters and GitOps

Two k3d clusters in one Colima VM:

| Cluster | Runs |
|---|---|
| hub (`konstrukt-hub`) | Kratix and the Promises, the hub-watcher, the REST API, Headlamp, Backstage, External Secrets, cert-manager |
| workload (`konstrukt-workload`) | Crossplane (Azure and Kubernetes providers), the workload-watcher, External Secrets, cert-manager, and everything Kratix schedules to it |

Each cluster runs its own Flux, installed by the Flux Operator and described by a `FluxInstance` in `gitops/fleet/clusters/<cluster>/flux-system/`. Flux syncs that folder from this repository. From there:

- `tenants.yaml` applies the ResourceSet `gitops/fleet/tenants/infra.yaml`, which renders one Flux Kustomization per tenant and stage from the cluster's list in `cluster-infra-rsp.yaml`. A stage (`controllers`, `configs`, ...) waits for the previous one, so objects that need CRDs come after the Helm release that brings them.
- `flux-runtime-info` (chart versions, domain, registry) and `platform-ids` (the Azure and Entra IDs, made by `scripts/bootstrap.sh` from a local file) are substituted into tenant manifests (`${NAME}`) where the tenant sets `substitute: true`.

Kratix on the hub writes the manifests for the workload cluster to TEKNOLOGI-KONSTRUKT-STATE (GitStateStore, Destination path `workload`). The workload cluster's Flux reads that repository with two Kustomizations: `kratix-dependencies` (Promise definitions: XRDs, Compositions) first, then `kratix-resources` (the XRs of the requests). The hub has no credential for the workload cluster.

## Secrets

Every secret lives in the Azure Key Vault. External Secrets turns it into Kubernetes Secrets through the ClusterSecretStore on each cluster. The only credential made by hand is the store's own, `external-secrets/azure-kv-credentials`, created by `scripts/bootstrap.sh`.

## Promises

| Promise | Request kind | What it makes (on the workload cluster, through Crossplane) |
|---|---|---|
| `namespace` | `NamespaceRequest` | a namespace, and for `networkVisibility: private` a NetworkPolicy that allows only traffic from inside it |
| `resource-group` | `ResourceGroupRequest` | an Azure resource group `teknologi-eur1-{environment}-{name}-rg` |
| `keyvault` | `KeyVaultRequest` | an Azure Key Vault, optionally its resource group |
| `storage-account` | `StorageAccountRequest` | an Azure Storage Account, optionally its resource group |
| `storage-account-terraform` | `StorageAccountTerraformRequest` | the same with Terraform (legacy) |
| `team-onboarding` | `TeamOnboardingRequest` | an approval pull request in this repository (`platform-model/organization/teams/`); once merged, the child requests above |

Each Promise pipeline: `configure` (writes the XR to the output), the ownership gate (reserves the XR name and its Kubernetes or Azure target for the request's UID, so two requests never claim the same target), and `notify` (copies the Slack thread id onto the XR). A Promise's definitions (XRD, Composition) go to the workload cluster as Promise dependencies. Who may request which Promise comes from `platform-model/model.yaml`; `scripts/render-model.rb` renders the RBAC from it.

The namespace pipeline wraps its NetworkPolicy in a provider-kubernetes `Object`: the namespace is made by Crossplane, so a plain NetworkPolicy in the same Flux batch would be refused until the namespace exists, and it would block the whole batch.

The pipeline images are in the ACR, tagged with the commit that built them; CI writes the new tag into `promises/*/promise.yaml` on the branch it built.

## Headlamp

Headlamp runs on the hub at `https://headlamp.konstrukt.teknologik8s.nl`. Users sign in with Entra ID; Headlamp calls the hub API server with the user's own token (its ServiceAccount has no rights), and the API server maps the token's groups to `oidc:<group object ID>`. Read rights come from `gitops/infra/headlamp/base/configs/rbac.yaml`, rendered from `platform-model/model.yaml`.

Two plugins:

- **kratix-console** (`headlamp/plugins/kratix-console`): Promise requests, their pipelines and Slack threads. An init container copies it from its image in the ACR.
- **Flux** (`headlamp_flux` from Artifact Hub, pinned in `gitops/infra/headlamp/base/controllers/helm-values.yaml`): Flux sources, Kustomizations and HelmReleases. The init container `flux-plugin` installs it before Headlamp starts, then the init container `kratix-console-plugin` copies the Kratix console in. It shows the hub's Flux only; the workload cluster's Flux is seen with `flux` on its context.

## Backstage

Backstage runs on the hub at `https://backstage.konstrukt.teknologik8s.nl`: the catalog (business units, people, teams, platform components), the Software Templates that create Promise requests on the hub, and sign-in with Entra ID or GitHub (each resolved to a catalog User; no guest). Who may use which template comes from `platform-model/model.yaml` (`accessLevels.generated.ts`, rendered by `scripts/render-model.rb`).

Backstage reads the catalog and the templates from GitHub at the branch `CATALOG_REF` (`gitops/fleet/common/runtime-info.yaml`, default `main`). It cannot read a branch whose name has a slash. Its data (SQLite) is on the PersistentVolumeClaim `backstage-data`.
