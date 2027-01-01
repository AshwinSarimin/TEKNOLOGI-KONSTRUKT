# TEKNOLOGI-KONSTRUKT

A self-service platform on Kratix, Crossplane, Flux, Headlamp and Backstage, on two k3d clusters (hub and workload) on a MacBook.

**Repositories**

- [TEKNOLOGI-KONSTRUKT](https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT): the platform (this repository)
- [TEKNOLOGI-KONSTRUKT-STATE](https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT-STATE): the workload manifests Kratix writes

**URLs**

| App | URL |
|---|---|
| Headlamp (Kratix and Flux views) | https://headlamp.konstruct.teknologik8s.nl |
| Backstage | https://backstage.konstruct.teknologik8s.nl |
| REST API | https://rest-api.konstruct.teknologik8s.nl |

## Deploy from scratch on a MacBook

Full steps with checks: [docs/INSTALLATION.md](./docs/INSTALLATION.md). In short:

1. Once for the platform: the GitHub App on both repositories, the CI federated credential, the Key Vault secrets (INSTALLATION Part A).
2. `brew install colima docker k3d kubectl helm fluxcd/tap/flux azure-cli gh jq`
3. The local ID file `~/.config/konstrukt/platform.env` (IDs and the Let's Encrypt e-mail, no secrets).
4. The host names in `/etc/hosts`.
5. `colima start --cpu 6 --memory 8 --disk 60 --kubernetes=false`
6. `scripts/k3d-up.sh`
7. `az login`, then `scripts/bootstrap.sh`
8. `scripts/status.sh` until everything is Ready.
9. Optional, for the Konstruct agent: `scripts/konstruct-reader-kubeconfig.sh` (a read-only kubeconfig).

First request: [docs/GETTING-STARTED.md](./docs/GETTING-STARTED.md).

## Operate

- Health of both clusters: `scripts/status.sh`
- After a reboot: `colima start`, `scripts/k3d-up.sh`, `scripts/status.sh`
- More: [docs/OPERATIONS.md](./docs/OPERATIONS.md)

## Layout

| Folder | What |
|---|---|
| `gitops/fleet/` | Flux per cluster (`clusters/hub`, `clusters/workload`) and the tenant template |
| `gitops/infra/` | the platform components, `base/` and `overlays/<cluster>/`, per stage |
| `promises/` | the Kratix Promises and their pipelines |
| `platform-model/` | who may request what; people, groups and teams |
| `services/` | the REST API |
| `headlamp/plugins/` | the Kratix console plugin (the Flux plugin comes from Artifact Hub) |
| `backstage/` | the Backstage app and templates |
| `scripts/` | cluster create, bootstrap, status, render checks, model render |
| `tests/` | offline tests |
