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

## Read-only kubeconfig for the Konstruct agent

Flux creates the ServiceAccount `kube-system/konstruct-reader` on both clusters (`gitops/infra/konstruct-reader`: the `view` role plus read on the platform's API groups, Flux included, no Secrets). Build its kubeconfig with your admin kubeconfig, after every cluster create and before the one-year token expires:

```bash
scripts/konstruct-reader-kubeconfig.sh
```

It writes `~/.kube/konstruct-reader.yaml` (mode 600) with the same context names as the admin contexts, and refuses to write it if the reader can list Secrets.

## Slack threads

The `hub-watcher` (hub) posts one thread per Promise request in `platform-requests`; the `workload-watcher` (workload) replies `live` in the same thread and sets the check mark. The thread id travels hub to workload as the annotation `notify.platform.teknologi.io/slack-ts` on the XR. The channel ids are in `gitops/infra/hub-watcher/base/configs/config.yaml` and `gitops/infra/workload-watcher/base/configs/config.yaml`; the bot token is the Key Vault secret `platform-slack-bot-token`.
