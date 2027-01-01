# Getting started: your first request

A walk through one Promise request, from the request to a live namespace on the workload cluster. It assumes the platform runs ([INSTALLATION.md](./INSTALLATION.md)) and `scripts/status.sh` shows everything Ready.

## 1. See what you can request

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster get promises
```

Six Promises: `namespace`, `resource-group`, `keyvault`, `storage-account`, `storage-account-terraform` and `team-onboarding`. What each makes: [ARCHITECTURE.md](./ARCHITECTURE.md#promises).

## 2. Request a namespace

Requests live in the namespace `kratix-workloads` on the hub. Write a small request:

```bash
cat > "$TMPDIR/first-request.yaml" <<'EOF'
apiVersion: marketplace.kratix.io/v1alpha1
kind: NamespaceRequest
metadata:
  name: first-dev-ns
  namespace: kratix-workloads
spec:
  namespaceName: first-dev
  environment: dev
  networkVisibility: public
EOF
kubectl --context k3d-k3d-teknologi-hub-cluster apply -f "$TMPDIR/first-request.yaml"
```

The same request can come from Backstage (the *Namespace request* template) or from the REST API ([OPERATIONS.md](./OPERATIONS.md#rest-api-callers)).

## 3. Follow it on the hub

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster -n kratix-workloads get namespacerequest first-dev-ns
kubectl --context k3d-k3d-teknologi-hub-cluster -n kratix-workloads get pods -l kratix.io/promise-name=namespace
```

The pipeline pod runs three steps: the XR is written, the ownership gate reserves the name for this request, and the Slack thread id is stamped on the XR. The `hub-watcher` opens a thread in `platform-requests`.

In Headlamp, the Kratix console shows the request and its pipeline.

## 4. Follow it to the workload cluster

Kratix pushes the XR to TEKNOLOGI-KONSTRUKT-STATE (`workload/resources/`). Flux on the workload cluster applies it, and Crossplane makes the namespace:

```bash
flux --context k3d-k3d-teknologi-workload-cluster get kustomizations kratix-resources
kubectl --context k3d-k3d-teknologi-workload-cluster get xnamespaces
kubectl --context k3d-k3d-teknologi-workload-cluster get namespace first-dev
```

When the XR is Ready, the `workload-watcher` replies `live` in the Slack thread.

## 5. Clean up

```bash
kubectl --context k3d-k3d-teknologi-hub-cluster delete -f "$TMPDIR/first-request.yaml"
```

Kratix removes the XR from the state repository and Flux prunes it; Crossplane deletes the namespace.

## Next

- A team: the *Onboarding wizard* template in Backstage opens an approval pull request; once merged, the team's namespace, resource group and vault follow.
- Azure resources: a `ResourceGroupRequest`, `KeyVaultRequest` or `StorageAccountRequest` works the same way; Crossplane makes them in Azure.
