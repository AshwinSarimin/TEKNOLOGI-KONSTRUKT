# Decisions

| Date | Decision | Reason | Risk |
|---|---|---|---|
| 2027-01-01 | Flux, with the Flux Operator and a FluxInstance per cluster, set up like TEKNOLOGI-AGENTS, replaces ArgoCD | One GitOps tool across the projects; each cluster pulls its own state, so the hub needs no credential for the workload cluster | The ArgoCD UI goes; the Headlamp Flux plugin replaces it |
| 2027-01-01 | Tenants as one Flux Kustomization per tenant and stage (`controllers`, then `configs`, ...), from a ResourceSet and a per-cluster input list | A stage that needs CRDs of the previous one waits for it (`dependsOn`, `wait`), instead of ArgoCD sync waves | A wrong stage split shows as a dry-run error on the later stage |
| 2027-01-01 | `multitenant: false` on the FluxInstance | Every tenant is platform software owned by one team; no per-tenant service account | Any tenant manifest can create cluster-wide objects |
| 2027-01-01 | No Flux pull secret | All Konstrukt repositories are public | A repository that turns private needs a secret first |
| 2027-01-01 | Azure tenant, subscription and client IDs, and the Let's Encrypt e-mail, only in a local file and the `platform-ids` ConfigMap | The repository is public | A new Mac needs that file before `scripts/k3d-up.sh` |
| 2027-01-01 | Kratix writes to the workload cluster's `dependencies` and `resources` folders; Flux applies `resources` after `dependencies` | Replaces the ArgoCD sync waves between a Promise's definitions and its requests | Until the first Promise is installed the two Kustomizations show "path not found" |
| 2027-01-01 | The `storage-account-terraform` Promise is not carried over | The `storage-account` Promise (Crossplane) covers it | A Terraform example for talks is gone; it stays in TEKNOLOGI-KONSTRUCT |
