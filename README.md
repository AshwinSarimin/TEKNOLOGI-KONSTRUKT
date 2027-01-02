# TEKNOLOGI-KONSTRUKT

A self-service platform on Kratix, Crossplane, Flux, Headlamp and Backstage, on two k3d clusters (hub and workload) on a MacBook.

**Repositories**

- [TEKNOLOGI-KONSTRUKT](https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT): the platform (this repository)
- [TEKNOLOGI-KONSTRUKT-STATE](https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT-STATE): the workload manifests Kratix writes

**URLs**

| App | URL |
|---|---|
| Headlamp (Kratix and Flux views) | https://headlamp.konstrukt.teknologik8s.nl |
| Backstage | https://backstage.konstrukt.teknologik8s.nl |
| REST API | https://rest-api.konstrukt.teknologik8s.nl |

## Deploy

Install the platform on a MacBook: [docs/INSTALLATION.md](./docs/INSTALLATION.md). Make a first request: [docs/GETTING-STARTED.md](./docs/GETTING-STARTED.md).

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
