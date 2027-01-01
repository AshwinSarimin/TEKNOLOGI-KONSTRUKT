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

## REST API callers

The REST API (`https://rest-api.konstruct.teknologik8s.nl`) gives each caller its own bearer token. The Key Vault secret `platform-rest-api-keys` is a JSON object of caller ID to token. Caller IDs are lowercase letters, digits or hyphens (at most 63); tokens are distinct, 32 to 256 non-space ASCII characters (`openssl rand -hex 32`). Writing the secret replaces the whole map.

Add or rotate a caller, then load it:

```bash
KV_NAME="teknologi-eur1-kv"
REST_API_KEYS_FILE="$(mktemp)"
az keyvault secret show --vault-name "$KV_NAME" --name platform-rest-api-keys --query value -o tsv \
  | jq --arg token "$(openssl rand -hex 32)" '. + {"team-a-ci": $token}' > "$REST_API_KEYS_FILE"
az keyvault secret set --vault-name "$KV_NAME" --name platform-rest-api-keys --file "$REST_API_KEYS_FILE" --output none
rm "$REST_API_KEYS_FILE"

kubectl --context k3d-k3d-teknologi-hub-cluster -n rest-api annotate externalsecret rest-api-key force-sync="$(date +%s)" --overwrite
kubectl --context k3d-k3d-teknologi-hub-cluster -n rest-api rollout restart deployment/rest-api
```

Submit a request:

```bash
REST_API_TOKEN="$(az keyvault secret show --vault-name teknologi-eur1-kv \
  --name platform-rest-api-keys --query value -o tsv | jq -r '.["platform-automation"]')"
curl -k --fail-with-body https://rest-api.konstruct.teknologik8s.nl/apply \
  -H "Authorization: Bearer $REST_API_TOKEN" -H 'Content-Type: application/json' \
  --data '{"kind":"NamespaceRequest","name":"example-dev-ns","spec":{"namespaceName":"example-dev","environment":"dev","networkVisibility":"public"}}'
unset REST_API_TOKEN
```

`201` for a new request, `200` for the same owner's retry, `403` for another owner's request, `409` for a concurrent change (retry). The API accepts every request kind; it does not check a business unit.

The image is `rest-api:latest`; after CI built a new one, restart the Deployment as above.

## Headlamp plugins

- A new kratix-console image: CI builds it on every change to `headlamp/plugins/kratix-console` and commits its tag to `helm-values.yaml`; Flux upgrades the release.
- The Flux plugin: raise `version` under `pluginsManager` in `gitops/infra/headlamp/base/controllers/helm-values.yaml`. If the Flux pages are missing, read the sidecar log:

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster -n headlamp logs deploy/headlamp -c headlamp-plugin
```

## Backstage

- A new image: CI pushes `backstage:latest` on every change to `backstage/app`. Restart to pick it up:

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster -n backstage rollout restart deployment/backstage
```

- The catalog and templates come from the branch in `CATALOG_REF` (`gitops/fleet/common/runtime-info.yaml`). A new team appears after its onboarding pull request is merged into that branch and the catalog refreshes (a few minutes).
