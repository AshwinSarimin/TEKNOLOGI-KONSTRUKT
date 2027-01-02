# Installation

How to install the Konstrukt platform: a self-service platform built on Kratix and Crossplane, with Headlamp and Backstage as the UI. It runs on 2 k3d clusters on one MacBook: the hub cluster runs Kratix, the workload cluster runs the workloads that the Promises create. Flux keeps everything in sync with this repository, and the secrets live in an Azure Key Vault.

Run every command from the root of this repository.

## Configure components

These components are necessary before deploying the platform.

### MacBook

Both clusters run inside one Colima VM. The platform needs about 8 GiB memory for that VM.

The MacBook needs [Homebrew](https://brew.sh) and `git` (`git --version` prints a version; if macOS asks, install the Command Line Tools with `xcode-select --install`).

Install the tools:

```bash
brew install colima docker k3d kubectl helm fluxcd/tap/flux azure-cli gh jq
```

Check: `flux version --client` prints a version.

Host names. The apps resolve to the k3d load balancers on `127.0.0.1`:

```bash
for h in backstage headlamp rest-api; do
  echo "127.0.0.1 $h.konstrukt.teknologik8s.nl" | sudo tee -a /etc/hosts
done
```

The certificates come from Let's Encrypt staging: the browser warns once, `curl` needs `-k`.

Check: `grep konstrukt /etc/hosts` prints 3 lines, one for each host name.

Access you need before you start:
- **GitHub:** owner of `TEKNOLOGI-KONSTRUKT`, `TEKNOLOGI-KONSTRUKT-STATE` and the platform GitHub App.
- **Azure:** a sign-in to the tenant that can read the Key Vault secrets and the app registrations, and add a federated credential to the CI managed identity.
- **Slack:** a member of the workspace with the platform channels, to see the request threads.

Sign in:

```bash
az login
gh auth login
```

### Entra

Three app registrations are needed:

| App registration | Used for | Where it goes |
|---|---|---|
| `teknologi-konstruct-authentication` | Entra sign-in for Headlamp, Backstage and the hub's API server | `ENTRA_CLIENT_ID` in `platform.env` |
| `teknologi-konstruct-cloud` | External Secrets reads the Key Vault; Crossplane and Terraform create the Azure resources | `CLOUD_CLIENT_ID` in `platform.env`; its secret is read from the Key Vault by `scripts/bootstrap.sh` |
| `teknologi-konstruct-acr` | The clusters pull images from the registry | Key Vault only, as `platform-acr-username` and `platform-acr-password`; not in `platform.env` |

The Entra groups `konstruct-platform`, `konstruct-product` and `konstruct-research` are used for authentication for the Kratix Promises through the UIs (Headlamp and Backstage).

### Azure

- **Managed identity:** used by GitHub Actions to store images in the Azure ACR.
- **ACR:** stores the images.
- **Azure DNS:** the zone `teknologik8s.nl` (cert-manager's DNS-01 challenge).
- **Key Vault:** stores the secrets (see Secrets).

### GitHub

The GitHub App of the platform (used by Kratix, Backstage and CI) must be installed on:

- `TEKNOLOGI-KONSTRUKT`
  - CI commits image tags to it
  - Team onboarding opens pull requests in it
  - Backstage reads its templates and catalog
- `TEKNOLOGI-KONSTRUKT-STATE`
  - Kratix writes the workload manifests to it

GitHub > Settings > Developer settings > GitHub Apps > the platform app > Install App > the account > Repository access: add both repositories.

Check: GitHub > Settings > Applications > Installed GitHub Apps > the platform app lists both repositories.

Generate a private key and a client secret, and note the App ID and the Installation ID. All four go in the Key Vault later.

**CI: pushing images to the ACR**

The build workflows sign in to Azure with OIDC workload identity federation. A federated credential is bound to one repository, so this repository needs its own, on the managed identity that is used for pushing the images.

```bash
# Variables
IDENTITY_NAME="teknologi-eur1-prd-github-mi"            # fill in: the managed identity
RESOURCE_GROUP_NAME="teknologi-eur1-prd-management-rg"  # fill in: its resource group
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

**GitHub Actions secrets and variables**

In repository `TEKNOLOGI-KONSTRUKT` > Settings > Environments > New environment `prd`:

- secrets `CLIENT_ID`, `TENANT_ID`, `SUBSCRIPTION_ID`
- variable `ACTION_GITHUB_APP_ID` and secret `ACTION_GITHUB_PRIVATE_KEY`: the platform GitHub App, used to commit image tags
- Settings > Rules: if `main` gets a ruleset, add the platform GitHub App to its bypass list (mode Always), or the image tag commits are refused.

The following commands set the secrets and the variable:

```bash
# Fill in: the platform GitHub App (the same app and .pem as for the Key Vault)
GITHUB_APP_ID=""
GITHUB_APP_PRIVATE_KEY_FILE=""   # path to the downloaded .pem file

REPO="$GH_OWNER/$GH_REPO"

# The environment
gh api --method PUT "repos/$REPO/environments/$GH_ENV" --silent

# Azure sign-in for CI: the managed identity with the federated credential from above
CLIENT_ID=$(az identity show --name "$IDENTITY_NAME" --resource-group "$RESOURCE_GROUP_NAME" --query clientId -o tsv)
TENANT_ID=$(az account show --query tenantId -o tsv)
SUBSCRIPTION_ID=$(az account show --query id -o tsv)

gh secret set CLIENT_ID --repo "$REPO" --env "$GH_ENV" --body "$CLIENT_ID"
gh secret set TENANT_ID --repo "$REPO" --env "$GH_ENV" --body "$TENANT_ID"
gh secret set SUBSCRIPTION_ID --repo "$REPO" --env "$GH_ENV" --body "$SUBSCRIPTION_ID"

# GitHub App for the image tag commits
gh variable set ACTION_GITHUB_APP_ID --repo "$REPO" --env "$GH_ENV" --body "$GITHUB_APP_ID"
gh secret set ACTION_GITHUB_PRIVATE_KEY --repo "$REPO" --env "$GH_ENV" < "$GITHUB_APP_PRIVATE_KEY_FILE"

# Check: three secrets and one variable
gh secret list --repo "$REPO" --env "$GH_ENV"
gh variable list --repo "$REPO" --env "$GH_ENV"
```

Check: after the first push that changes a Promise pipeline, the workflow **Build and push Kratix Promises to ACR** is green and commits `chore: image tag` to the branch.

### Slack

The platform reports every request in Slack: a watcher on the hub cluster posts one thread per request, and a watcher on the workload cluster replies in the same thread when the resource is live.

You need a Slack app with a bot token and two channels:
- `platform-requests`: one thread per Promise request
- `platform-approvals`: the approvals

Invite the app to both channels. The bot token goes in the Key Vault (see Secrets).

### Secrets

External Secrets copies these secrets from the Key Vault into the clusters. No secret is stored in Git.

| Secret | What it is for | Where the value comes from |
|---|---|---|
| `platform-github-app-private-key` | Kratix writes to `TEKNOLOGI-KONSTRUKT-STATE`; Backstage reads the repos and opens pull requests | GitHub App settings > Private keys > Generate a private key (a `.pem` file) |
| `platform-github-app-client-secret` | Backstage's GitHub sign-in | GitHub App settings > Client secrets > Generate a new client secret |
| `platform-github-app-id` | Kratix: which GitHub App to act as | GitHub App settings > About > App ID |
| `platform-github-app-installation-id` | Kratix: the app's installation on your account | GitHub > Settings > Applications > the app > Configure: the number at the end of the URL |
| `platform-acr-username` | Pulling images from the registry: Kratix pipelines, Headlamp, Backstage, REST API, watchers | Client ID of `teknologi-konstruct-acr` |
| `platform-acr-password` | Same as above | A client secret of `teknologi-konstruct-acr` |
| `platform-cloud-client-secret` | External Secrets, Crossplane, Terraform and cert-manager's DNS-01 challenge | A client secret of `teknologi-konstruct-cloud` |
| `platform-authentication-client-id` | Entra sign-in for Headlamp and Backstage | Client ID of `teknologi-konstruct-authentication` |
| `platform-authentication-client-secret` | Same as above | A client secret of `teknologi-konstruct-authentication` |
| `platform-slack-bot-token` | The hub and workload watchers post the request threads | Slack app > OAuth & Permissions > Bot User OAuth Token (`xoxb-…`) |
| `platform-rest-api-keys` | One bearer token per REST API caller | Generated in the block below: JSON `{"<caller>": "<token>"}` |

```bash
KV_NAME="teknologi-eur1-kv"

# GitHub App: fill in from the GitHub App settings page
GITHUB_APP_ID=""
GITHUB_APP_INSTALLATION_ID=""
GITHUB_APP_PRIVATE_KEY_FILE=""   # path to the downloaded .pem file
read -rs -p "GitHub App client secret: " GITHUB_APP_CLIENT_SECRET; echo
read -rs -p "Slack bot token: " SLACK_BOT_TOKEN; echo

# App registrations: client IDs and a new client secret each (--append keeps the existing secrets)
ACR_CLIENT_ID=$(az ad app list --display-name teknologi-konstruct-acr --query "[0].appId" -o tsv)
CLOUD_CLIENT_ID=$(az ad app list --display-name teknologi-konstruct-cloud --query "[0].appId" -o tsv)
AUTH_CLIENT_ID=$(az ad app list --display-name teknologi-konstruct-authentication --query "[0].appId" -o tsv)
ACR_SECRET=$(az ad app credential reset --id "$ACR_CLIENT_ID" --append --display-name konstrukt --query password -o tsv)
CLOUD_SECRET=$(az ad app credential reset --id "$CLOUD_CLIENT_ID" --append --display-name konstrukt --query password -o tsv)
AUTH_SECRET=$(az ad app credential reset --id "$AUTH_CLIENT_ID" --append --display-name konstrukt --query password -o tsv)

# GitHub App
az keyvault secret set --vault-name "$KV_NAME" --name platform-github-app-private-key --file "$GITHUB_APP_PRIVATE_KEY_FILE" --output none
az keyvault secret set --vault-name "$KV_NAME" --name platform-github-app-client-secret --value "$GITHUB_APP_CLIENT_SECRET" --output none
az keyvault secret set --vault-name "$KV_NAME" --name platform-github-app-id --value "$GITHUB_APP_ID" --output none
az keyvault secret set --vault-name "$KV_NAME" --name platform-github-app-installation-id --value "$GITHUB_APP_INSTALLATION_ID" --output none

# Registry pull (teknologi-konstruct-acr)
az keyvault secret set --vault-name "$KV_NAME" --name platform-acr-username --value "$ACR_CLIENT_ID" --output none
az keyvault secret set --vault-name "$KV_NAME" --name platform-acr-password --value "$ACR_SECRET" --output none

# Azure resources and DNS (teknologi-konstruct-cloud)
az keyvault secret set --vault-name "$KV_NAME" --name platform-cloud-client-secret --value "$CLOUD_SECRET" --output none

# Entra sign-in (teknologi-konstruct-authentication)
az keyvault secret set --vault-name "$KV_NAME" --name platform-authentication-client-id --value "$AUTH_CLIENT_ID" --output none
az keyvault secret set --vault-name "$KV_NAME" --name platform-authentication-client-secret --value "$AUTH_SECRET" --output none

# Slack
az keyvault secret set --vault-name "$KV_NAME" --name platform-slack-bot-token --value "$SLACK_BOT_TOKEN" --output none

# REST API: one token per caller; keep the caller IDs stable when you rotate
REST_API_KEYS_FILE="$(mktemp)"
jq -n --arg token "$(openssl rand -hex 32)" '{"platform-automation": $token}' > "$REST_API_KEYS_FILE"
az keyvault secret set --vault-name "$KV_NAME" --name platform-rest-api-keys --file "$REST_API_KEYS_FILE" --output none
rm "$REST_API_KEYS_FILE"

unset GITHUB_APP_CLIENT_SECRET SLACK_BOT_TOKEN ACR_SECRET CLOUD_SECRET AUTH_SECRET

# Check: every name is listed
az keyvault secret list --vault-name "$KV_NAME" --query "[?starts_with(name, 'platform-')].name" -o tsv
```

## Installation

### The local ID file

The Azure and Entra IDs are not in this public repository. Put them in a local file on your MacBook. It holds no secrets, only IDs. The scripts read it, and `scripts/bootstrap.sh` copies the IDs into the clusters (ConfigMap `flux-system/platform-ids`).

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

| Key | Where to find it |
|---|---|
| `AZURE_TENANT_ID` | `az account show --query tenantId -o tsv` |
| `AZURE_SUBSCRIPTION_ID` | `az account show --query id -o tsv` (the subscription with the Key Vault and the platform resource groups) |
| `CLOUD_CLIENT_ID` | `az ad app list --display-name teknologi-konstruct-cloud --query "[0].appId" -o tsv` |
| `ENTRA_CLIENT_ID` | `az ad app list --display-name teknologi-konstruct-authentication --query "[0].appId" -o tsv` |
| `ACME_EMAIL` | the e-mail address Let's Encrypt sends expiry notices to |

Check: `grep -c '=.' ~/.config/konstrukt/platform.env` prints `5`.

### Colima

Colima runs Docker on the MacBook, and k3d creates the clusters as containers in it. The override file keeps every port reachable from this Mac only (`127.0.0.1`):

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
colima start --cpu <CPUS> --memory 8 --disk 60 --kubernetes=false
docker context use colima
```

If Colima already runs for another project, reuse it with at least 8 GiB memory.

Check: `docker context show` prints `colima`.

### Create the clusters

```bash
scripts/k3d-up.sh
```

Creates `k3d-konstrukt-hub` (API 6550, HTTP 8080, HTTPS 443) and `k3d-konstrukt-workload` (API 6551, HTTP 9080, HTTPS 9443). The hub's API server accepts Entra ID tokens of the authentication app, so Headlamp users act as themselves.

Check: `kubectl --context k3d-konstrukt-hub get nodes` and the same for `k3d-konstrukt-workload` show one node `Ready`.

### Configure Flux

```bash
scripts/bootstrap.sh
```

Per cluster the script installs the Flux Operator, creates `flux-system/platform-ids` and `external-secrets/azure-kv-credentials`, and applies the FluxInstance. The client secret of the cloud app is read from the Key Vault with your `az login` session and is not printed. It is the one secret that is created by hand: External Secrets needs it to read the Key Vault. From then on Flux does the rest.

Check, after a minute:

```bash
kubectl --context k3d-konstrukt-hub -n flux-system get fluxinstance flux        # READY True
kubectl --context k3d-konstrukt-workload -n flux-system get fluxinstance flux   # READY True
```

### Wait for the platform

```bash
scripts/status.sh
```

Every Kustomization and HelmRelease turns `True` in about 15 minutes, in the order of the stages. On the workload cluster, `kratix-dependencies` and `kratix-resources` stay not ready until Kratix has written its first files to `TEKNOLOGI-KONSTRUKT-STATE` (after the Promises are installed on the hub).

Check: no line with `False` in the Flux section of `scripts/status.sh`; `https://headlamp.konstrukt.teknologik8s.nl` shows the Entra sign-in.

## Test

1. Open `https://backstage.konstrukt.teknologik8s.nl` and `https://headlamp.konstrukt.teknologik8s.nl` and sign in to both. This tests the ingress, the certificates and the Entra redirect URIs.
2. Submit a namespace request in Backstage and check that the namespace appears on the workload cluster: `kubectl --context k3d-konstrukt-workload get ns`. This tests the whole path: Backstage, Kratix, the state repository and Flux. The request also shows up as a thread in `platform-requests`.
3. Request a storage account or a key vault to test the Azure credentials of Crossplane. This creates a real Azure resource, so remove it afterwards.
