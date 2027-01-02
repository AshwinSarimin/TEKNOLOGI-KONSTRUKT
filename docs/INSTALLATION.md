# Installation

From nothing to a running platform on one Apple Silicon MacBook: two k3d clusters (hub and workload) in one Colima VM, managed by Flux from this repository.

Start with **Before you start** on the MacBook you work from. Part A is done **once for the platform** (GitHub, Azure, Entra, Slack, Key Vault). Every MacBook shares it. Part B is done **on every MacBook**.

> While the rebuild branch is open, Flux syncs the branch `plan/rebuild-with-flux`, not `main` (`gitops/fleet/clusters/*/flux-system/flux-instance.yaml`).

## Before you start

### The MacBook

- Apple Silicon, at least 16 GB memory (the Colima VM takes 6 CPUs and 8 GiB) and 60 GB free disk.
- [Homebrew](https://brew.sh).
- `git`: `git --version` prints a version (if macOS asks, install the Command Line Tools with `xcode-select --install`).

### Access

- **GitHub:** owner of `TEKNOLOGI-KONSTRUKT` and `TEKNOLOGI-KONSTRUKT-STATE`, and of the platform GitHub App.
- **Azure:** a sign-in to the platform tenant that can read the Key Vault secrets and the app registrations. For A2 also the right to add a federated credential to the CI managed identity.
- **Slack:** a member of the workspace with the platform channels (to see the request threads).

### Tools

```bash
brew install colima docker k3d kubectl helm fluxcd/tap/flux azure-cli gh jq
```

Check: `flux version --client` prints a version.

### Sign in

```bash
az login
gh auth login
```

Pick the platform tenant and subscription when `az login` asks.

Check: `az account show --query name -o tsv` prints the platform subscription; `gh auth status` shows you logged in.

### The repository

```bash
git clone https://github.com/AshwinSarimin/TEKNOLOGI-KONSTRUKT.git ~/GIT/TEKNOLOGI-KONSTRUKT
cd ~/GIT/TEKNOLOGI-KONSTRUKT
git switch plan/rebuild-with-flux
```

Run every command below from this folder. Skip `git switch` once the branch is merged.

## Part A. Once for the platform

Each step says how to check whether it is already done. Most of it exists from the previous repository (TEKNOLOGI-KONSTRUCT); only A1 and A2 are new for this repository.

### A1. GitHub App: access to the new repositories

The GitHub App of the platform (the one Kratix, Backstage and CI use) must be installed on:

- `TEKNOLOGI-KONSTRUKT`: CI commits image tags to it, team onboarding opens pull requests in it, Backstage reads its templates and catalog.
- `TEKNOLOGI-KONSTRUKT-STATE`: Kratix writes the workload manifests to it.

GitHub > Settings > Developer settings > GitHub Apps > the platform app > Install App > the account > Repository access: add both repositories.

Check: GitHub > Settings > Applications > Installed GitHub Apps > the platform app lists both repositories.

### A2. CI: pushing images to the ACR

The build workflows sign in to Azure with OIDC workload identity federation. A federated credential is bound to one repository, so this repository needs its own, on the same managed identity the previous repository uses.

```bash
# Variables
IDENTITY_NAME=""        # fill in: the managed identity the previous repository's CI uses
RESOURCE_GROUP_NAME=""  # fill in: its resource group
GH_OWNER="AshwinSarimin"
GH_REPO="TEKNOLOGI-KONSTRUKT"
GH_ENV="prd"

OWNER_ID=$(gh api "users/$GH_OWNER" --jq .id)
REPO_ID=$(gh api "repos/$GH_OWNER/$GH_REPO" --jq .id)

# Repositories created after GitHub's switch to immutable subjects present this form.
az identity federated-credential create \
  --resource-group "$RESOURCE_GROUP_NAME" \
  --identity-name "$IDENTITY_NAME" \
  --name "$GH_REPO" \
  --issuer "https://token.actions.githubusercontent.com" \
  --subject "repo:${GH_OWNER}@${OWNER_ID}/${GH_REPO}@${REPO_ID}:environment:${GH_ENV}" \
  --audiences "api://AzureADTokenExchange"
```

Then in GitHub, repository `TEKNOLOGI-KONSTRUKT` > Settings > Environments > New environment `prd`:

- secrets `CLIENT_ID`, `TENANT_ID`, `SUBSCRIPTION_ID`: the same values as in the previous repository's `prd` environment;
- variable `ACTION_GITHUB_APP_ID` and secret `ACTION_GITHUB_PRIVATE_KEY`: the platform GitHub App, used to commit image tags;
- Settings > Rules: if `main` gets a ruleset, add the platform GitHub App to its bypass list (mode Always), or the tag commits are refused.

Check: after the first push that changes a Promise pipeline, the workflow **Build and push Kratix Promises to ACR** is green and commits `chore: image tag` to the branch.

### A3. What exists already (check only)

From the previous repository, nothing changes:

- **Entra app registrations:** the authentication app (sign-in for Backstage and Headlamp, redirect URIs on `backstage.konstruct.teknologik8s.nl` and `headlamp.konstruct.teknologik8s.nl`) and the cloud service principal (External Secrets, Crossplane). The ArgoCD redirect URIs are no longer used and can be removed later.
- **Entra groups:** `konstruct-platform`, `konstruct-product`, `konstruct-research` (their object IDs are in `platform-model/model.yaml`).
- **Key Vault secrets** (names only): `platform-github-app-private-key`, `platform-github-app-client-secret`, `platform-github-app-id`, `platform-github-app-installation-id`, `platform-acr-username`, `platform-acr-password`, `platform-cloud-client-secret`, `platform-authentication-client-id`, `platform-authentication-client-secret`, `platform-slack-bot-token`, `platform-rest-api-keys`, plus the Azure DNS credential cert-manager uses.
- **Slack:** the app with the bot token, channels `platform-requests` and `platform-approvals`, the app invited to both.
- **DNS:** the zone `teknologik8s.nl` in Azure (cert-manager's DNS-01 challenge).

Check: `az keyvault secret list --vault-name teknologi-eur1-kv --query "[].name" -o tsv` lists every name above.

## Part B. On every MacBook

### B1. The local ID file

The Azure and Entra IDs are not in this public repository. Put them in a local file; the scripts read it and `scripts/bootstrap.sh` copies them into the clusters (ConfigMap `flux-system/platform-ids`).

```bash
mkdir -p ~/.config/konstrukt && chmod 700 ~/.config/konstrukt
cat > ~/.config/konstrukt/platform.env <<'ENV'
AZURE_TENANT_ID=
AZURE_SUBSCRIPTION_ID=
CLOUD_CLIENT_ID=
ENTRA_CLIENT_ID=
ACME_EMAIL=
ENV
```

Fill in:

| Key | Where to find it |
|---|---|
| `AZURE_TENANT_ID` | `az account show --query tenantId -o tsv` |
| `AZURE_SUBSCRIPTION_ID` | `az account show --query id -o tsv` (the subscription with the Key Vault and the platform resource groups) |
| `CLOUD_CLIENT_ID` | `az ad app list --display-name teknologi-konstruct-cloud --query "[0].appId" -o tsv` |
| `ENTRA_CLIENT_ID` | `az ad app list --display-name teknologi-konstruct-authentication --query "[0].appId" -o tsv` |
| `ACME_EMAIL` | the e-mail address Let's Encrypt sends expiry notices to |

Check: `grep -c '=.' ~/.config/konstrukt/platform.env` prints `5`.

### B2. Host names

The apps resolve to the k3d load balancers on `127.0.0.1`:

```bash
for h in backstage headlamp rest-api; do
  echo "127.0.0.1 $h.konstruct.teknologik8s.nl" | sudo tee -a /etc/hosts
done
```

The certificates come from Let's Encrypt staging: the browser warns once, `curl` needs `-k`.

Check: `ping -c1 headlamp.konstruct.teknologik8s.nl` resolves to `127.0.0.1`.

### B3. Colima

Keep every port on this Mac only (skip if the file exists already, for example because another project in the same VM made it):

```bash
mkdir -p ~/.colima/_lima/_config
[ -f ~/.colima/_lima/_config/override.yaml ] || cat > ~/.colima/_lima/_config/override.yaml <<'YAML'
portForwards:
  - guestIP: 0.0.0.0
    guestIPMustBeZero: true
    guestPortRange: [1, 65535]
    hostIP: 127.0.0.1
    proto: any
YAML
colima start --cpu 6 --memory 8 --disk 60 --kubernetes=false
docker context use colima
```

If Colima already runs for another project, reuse it with at least 6 CPUs and 8 GiB.

Check: `docker context show` prints `colima`.

### B4. The clusters

```bash
scripts/k3d-up.sh
```

Creates `k3d-teknologi-hub-cluster` (API 6550, HTTP 8080, HTTPS 443) and `k3d-teknologi-workload-cluster` (API 6551, HTTP 9080, HTTPS 9443). The hub's API server accepts Entra ID tokens of the authentication app, so Headlamp users act as themselves.

Check: `kubectl --context k3d-k3d-teknologi-hub-cluster get nodes` and the same for `k3d-k3d-teknologi-workload-cluster` show one node `Ready`.

### B5. Flux and the one hand-made credential

```bash
scripts/bootstrap.sh
```

It needs your `az login` session (Before you start). Per cluster it installs the Flux Operator, creates `flux-system/platform-ids` and `external-secrets/azure-kv-credentials` (the client secret comes from the Key Vault and is not printed), and applies the FluxInstance.

Check, after a minute:

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster -n flux-system get fluxinstance flux        # READY True
kubectl --context k3d-k3d-teknologi-workload-cluster -n flux-system get fluxinstance flux   # READY True
```

### B6. Wait for the platform

```bash
scripts/status.sh
```

Every Kustomization and HelmRelease turns `True` in about 15 minutes, in the order of the stages. On the workload cluster, `kratix-dependencies` and `kratix-resources` stay not ready until Kratix has written its first files to TEKNOLOGI-KONSTRUKT-STATE (after the Promises are installed on the hub).

Check: no line with `False` in the Flux section of `scripts/status.sh`; `https://headlamp.konstruct.teknologik8s.nl` shows the Entra sign-in.
