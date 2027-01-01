# Rebuild the platform in TEKNOLOGI-KONSTRUKT with Flux: Design

## Goal

Rebuild the Kratix platform of TEKNOLOGI-KONSTRUCT in this repository, one building block at a time, with Flux instead of ArgoCD. The whole move is one branch and one pull request, merged only when everything works on the MacBook, as the first real commit on `main`. The result runs on a fresh pair of k3d clusters (hub and workload) on any MacBook. It is built and tested on the secondary MacBook; the PR is merged as soon as the platform works there. The primary MacBook (issue #2) is later and not part of this work.

## Design

### GitOps: Flux Operator, set up like TEKNOLOGI-AGENTS

Each cluster runs its own Flux (pull model). The layout matches TEKNOLOGI-AGENTS `gitops/`:

```
gitops/
  fleet/
    clusters/
      hub/
        flux-system/flux-instance.yaml   # FluxInstance: syncs gitops/fleet/clusters/hub
        flux-system/runtime-info.yaml    # ConfigMap flux-runtime-info: CLUSTER_NAME, chart versions
        tenants.yaml                     # Kustomization over gitops/fleet/tenants
        cluster-infra-rsp.yaml           # ResourceSetInputProvider: the infra tenants of this cluster
      workload/
        (same files)
        kratix-state.yaml                # GitRepository + Kustomizations over TEKNOLOGI-KONSTRUKT-STATE
    tenants/
      infra.yaml                         # ResourceSet: per tenant a namespace, service account, controllers and configs Kustomizations
  infra/
    <tenant>/base/{controllers,configs}
    <tenant>/overlays/<cluster>/{controllers,configs}
```

- **Install:** `helm install flux-operator` from the ControlPlane OCI chart, then `kubectl apply` of the cluster's `flux-instance.yaml` once. From then on Flux manages itself, the same steps as in TEKNOLOGI-AGENTS `docs/cluster/INSTALLATION.md`.
- **Tenants:** every platform component (external-secrets, cert-manager, crossplane, kratix, the watchers, rest-api, headlamp, backstage) is an infra tenant. It has a `controllers` Kustomization (the Helm release or the Deployment) and a `configs` Kustomization that depends on it (CRs such as a ClusterSecretStore or an Issuer). This replaces the old `appsets/` ApplicationSets and the `platform.*` cluster labels. Which tenants run on which cluster is the list in each cluster's `cluster-infra-rsp.yaml`.
- **Promises:** a `promises` tenant on the hub applies `promises/<name>/`.
- **Kratix output:** the workload cluster's Flux reads its Destination path in TEKNOLOGI-KONSTRUKT-STATE with two Kustomizations, `dependencies` first and `resources` with `dependsOn` it. That is the setup Kratix documents for Flux, and it replaces the ArgoCD sync waves. The Promise pipelines stop writing `argocd.argoproj.io/sync-wave` annotations.
- **No cross-cluster credential:** the hub no longer holds a cluster secret for the workload cluster, because each cluster pulls its own state.
- **Cluster names:** `hub` and `workload` in `gitops/fleet/clusters/`, the same on every MacBook. TEKNOLOGI-AGENTS names clusters per MacBook because its MacBooks run different things. Here both MacBooks run the same platform.

### Repository access

All four Konstrukt repositories are public, so Flux reads them without a pull secret. The FluxInstance has no `pullSecret`. Kratix writes to TEKNOLOGI-KONSTRUKT-STATE with its own GitHub App credential, the same as today. That credential needs access to the new state repo (see Risks).

### UI

- **Headlamp** carries the Kratix plugin (`headlamp/plugins/`) and the official **Headlamp Flux plugin**. Together they replace the ArgoCD UI.
- The ArgoCD hostnames and the ArgoCD Entra sign-in go away. Headlamp and Backstage keep their hostnames under `teknologik8s.nl`, so their Entra redirect URIs stay valid.

### One branch, one pull request

- All work happens on the branch `plan/rebuild-with-flux`, in one draft pull request. This spec and the plan are its first commit, for review before any code.
- Each building block is one or more commits on that branch, in the plan's order, so the branch reads as a story while it is built.
- While testing on the MacBook, each FluxInstance and tenant `GitRepository` syncs the branch, not `main`. The last commit before the merge points them at `main`.
- Before the merge, the last commit removes `docs/superpowers/` (this spec and the plan).
- Ashwin squash-merges the PR when the end-to-end check passes, so `main` gets the whole platform as one commit. The PR closes issue #1 and the rebuild issue (number added when the issue exists).

### What moves, and in what state

Each block is copied from TEKNOLOGI-KONSTRUCT `main`, cleaned and converted in its own commit. Cleaning means:

- ArgoCD objects, sync waves and `ARGOCD_URL` go (Slack messages and the UIs link to Headlamp instead).
- No employer or customer names, private host names, IP addresses, or tenant or subscription IDs, because the repo is public. Values that differ per environment come from `flux-runtime-info` or the Key Vault.
- Tests move with the code they test (`tests/*.rb`, `tests/*.py`, `go test`, the Backstage `yarn` checks).
- Docs go into the Diataxis structure from issue #1 from the first block on, so the PR closes #1.

### Build and images

The GitHub Actions workflows (`build-kratix-promises`, `build-rest-api`, `build-headlamp-plugin`, `build-backstage`, `test-*`) move with their components. They push to the same ACR through OIDC workload identity federation. CI commits the SHA image tag to the branch it built from (the rebuild branch while testing, `main` after the merge), as the old repo did for `main`.

## Decisions and alternatives

| Decision | Chosen | Alternative | Why |
|---|---|---|---|
| GitOps | Flux Operator + FluxInstance | `flux bootstrap`; keep ArgoCD | Ashwin's choice (2027-01-01): Flux, set up like TEKNOLOGI-AGENTS and TEKNOLOGI-BOOKTRADER. |
| Migration | One branch and one PR, one commit per block, squash-merged when it all works | A PR per block; one cleaned snapshot | Ashwin's choice (2027-01-01): `main` gets one clean first commit, including the new docs structure. |
| Backstage | In this plan | Later or dropped | Ashwin's choice. |
| Flux UI | Headlamp Flux plugin | CLI only | Ashwin's choice: one UI next to the Kratix plugin. |
| Cluster folders | `hub`, `workload` | Per MacBook, as in TEKNOLOGI-AGENTS | The same platform runs on both MacBooks. See Review focus. |
| Pull secret | None (public repos) | GitHub App as in TEKNOLOGI-AGENTS | Nothing to read that is private. See Review focus. |
| `storage-account-terraform` Promise | Not moved | Move it | It is the legacy path: the `storage-account` Promise (Crossplane) covers it, and it no longer posts to Slack. See Review focus. |

## Risks

- **Entra (Ashwin's change):** the ACR federated credential is bound to the old repository's subject. The new repo needs its own federated credential before the first image build (block 5).
- **GitHub App (Ashwin's change):** Kratix's GitHub App must be granted access to TEKNOLOGI-KONSTRUKT-STATE, and the team onboarding pipeline needs access to this repo, before blocks 4 and 6.
- **DNS and Entra:** the ArgoCD hostnames and redirect URIs can be removed after issue #2. Nothing new is needed as long as Headlamp and Backstage keep their hostnames.
- **Images from a branch:** on the branch, the build workflows run on push to the branch and commit the tag to the branch; the merge keeps them.
- **A long-lived branch:** the PR is large. Each block is its own commit with its own checks, so it can be reviewed commit by commit.
- **Drift from the old repo:** the old clusters are already removed, so TEKNOLOGI-KONSTRUCT gets no more changes during the rebuild and nothing needs porting.
- **Flux ordering:** `dependsOn` and `wait` replace the sync waves. A block that depended on a wave (a CRD before its CR) must be split into `controllers` and `configs`. This is checked in each block.

## Out of scope

- AKS; Sveltos; the Runtime Conditions Promise (issue #3).
- Replacing the clusters on the primary MacBook (issue #2).
- Deleting the old repositories.
