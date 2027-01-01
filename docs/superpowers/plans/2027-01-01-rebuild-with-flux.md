# Rebuild the platform with Flux: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax. Everything lands on the one branch `plan/rebuild-with-flux`, one commit (or a few) per block, in the order below. Ashwin squash-merges the single PR when block 11 passes.

**Goal:** The Kratix platform of TEKNOLOGI-KONSTRUCT runs from this repository on a fresh hub and workload k3d cluster on the secondary MacBook, with Flux instead of ArgoCD, and docs in the Diataxis structure.

**Architecture:** Flux Operator and one FluxInstance per cluster, tenants through ResourceSets, laid out as in TEKNOLOGI-AGENTS `gitops/`. Each cluster pulls its own state; the workload cluster also pulls its Kratix Destination path from TEKNOLOGI-KONSTRUKT-STATE (`dependencies`, then `resources`).

**Tech stack:** Flux Operator (Helm chart from `oci://ghcr.io/controlplaneio-fluxcd/charts/flux-operator`), Flux 2.x, Kustomize, Helm, k3d in Colima, Kratix, Crossplane, External Secrets Operator, cert-manager, Go (Promise pipelines, watchers, REST API), Headlamp with the Kratix plugin (TypeScript) and the Headlamp Flux plugin, Backstage (`yarn`), Ruby and Python tests, GitHub Actions.

**Spec:** [docs/superpowers/specs/2027-01-01-rebuild-with-flux-design.md](../specs/2027-01-01-rebuild-with-flux-design.md)

**Source:** TEKNOLOGI-KONSTRUCT `origin/main` (read it with `git -C ~/GIT/TEKNOLOGI-KONSTRUCT show origin/main:<path>`).

## Global constraints

- **One branch, one PR.** No other PRs for this move. The PR stays draft until block 11.
- **Public repo.** Every block is checked for employer or customer names, private host names, IP addresses, tenant and subscription IDs, and secrets before its commit: `grep -rniE "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|192\.168\." --exclude-dir=node_modules --exclude-dir=.git .` plus a grep for the private names kept in a list outside the repo return nothing that is not a public value (for example a public Entra client ID that the UIs need; each one is listed in the PR body).
- **No ArgoCD.** `grep -rni "argo" --exclude-dir=node_modules --exclude-dir=.git . | grep -v docs/superpowers` is empty at the end of every block.
- **No new dependency** besides the ones in the spec: Flux Operator and the Headlamp Flux plugin. Chart versions are the ones TEKNOLOGI-KONSTRUCT runs today, pinned in `flux-runtime-info`.
- **Tests move with their code**, unchanged unless the ArgoCD removal requires it; the PR body lists each changed test.
- **Docs** go into `docs/` in the Diataxis structure (block 1) in the same commit as the code they describe. `README.md` says how to deploy and operate.
- **Live checks** are Ashwin's, on the secondary MacBook, one command at a time. Each block lists them.

## Review focus

1. **Cluster folders `hub` and `workload`**, not per MacBook (spec, Decisions).
2. **No pull secret** for Flux, because all repos are public (spec, Repository access).
3. **`storage-account-terraform` is not moved** (spec, Decisions).
4. **Ashwin's changes before blocks 4 to 6:** a federated credential for this repo on the ACR identity (Entra), and the Kratix GitHub App's access to TEKNOLOGI-KONSTRUKT-STATE and this repo.
5. **Flux syncs the branch** until block 11 switches it to `main`.
6. **Tasks without `Done when:` and `If not done:`:** none.

---

## Block 0: Spec and plan

- [x] This spec and plan as the first commit; draft PR opened.

Done when: the draft PR exists and shows only `docs/superpowers/**`.
If not done: fix the PR body; no code before Ashwin says "start".
Checked by Ashwin: the decisions in Review focus.

## Block 1: Skeleton, docs structure and Flux bootstrap

**Files:**
- `README.md` (deploy from scratch on a MacBook, operate), `docs/{README,INSTALLATION,OPERATIONS,ARCHITECTURE,DECISIONS}.md` (the Diataxis split as TEKNOLOGI-AGENTS uses it: one page per kind).
- `scripts/k3d-up.sh`, `scripts/bootstrap.sh`, `scripts/platform-env.sh`, `scripts/status.sh` (from the old `scripts/`, same cluster names and ports; ArgoCD replaced by the Flux Operator; the Azure and Entra IDs from a local file).
- `gitops/fleet/clusters/{hub,workload}/{kustomization.yaml,flux-system/flux-instance.yaml,tenants.yaml,cluster-infra-rsp.yaml}` (empty tenant list), `gitops/fleet/common/runtime-info.yaml`, `gitops/fleet/tenants/infra.yaml`.
- `tests/fleet/` (Go): renders the tenant ResourceSet per cluster and checks paths and `dependsOn`.
- `scripts/check-render.sh`: runs `kubectl kustomize` on every `kustomization.yaml` under `gitops/`, `promises/`, and the fleet test.
- `.github/workflows/test-render.yaml`: runs `scripts/check-render.sh`.

- [x] **Step 1:** Copy the TEKNOLOGI-AGENTS fleet files, change the repo URL, the paths, `CLUSTER_NAME`, drop `pullSecret` and the image automation controllers, and set `ref` to `refs/heads/plan/rebuild-with-flux`.
- [x] **Step 2:** Write the README install steps: Colima, k3d clusters, `helm install flux-operator`, `kubectl apply -f gitops/fleet/clusters/<cluster>/flux-system/`.
- [x] **Step 3:** Set up the Diataxis docs skeleton; every later block adds its pages.

Done when: `scripts/check-render.sh` exits 0.
If not done: compare with the TEKNOLOGI-AGENTS files; stop and ask if the Flux Operator needs something that TEKNOLOGI-AGENTS does not have.
Checked by Ashwin: on the secondary MacBook, both clusters are created from the README and `flux get kustomizations -A` shows `tenants` Ready on both.

## Block 2: external-secrets and cert-manager

**Files:** `gitops/infra/external-secrets/**`, `gitops/infra/cert-manager/**` (from `tenants/platform/{external-secrets,cert-manager}`: Helm values, ClusterSecretStore, Issuers), tenant lists of both clusters, `tests/cluster_secret_store_test.rb`, docs pages.

- [x] **Step 1:** Convert the ApplicationSet Helm entries to `HelmRepository` + `HelmRelease` in `controllers`, CRs in `configs`.
- [x] **Step 2:** Document the one manual secret (the Key Vault access for ESO) as a how-to, without values.

Done when: `scripts/check-render.sh` exits 0 and `ruby tests/cluster_secret_store_test.rb` shows 0 failures.
If not done: revert the block's commit; stop and ask if the secret bootstrap needs a new secret.
Checked by Ashwin: `flux get helmreleases -A` Ready; the ClusterSecretStore is Valid; a staging certificate is issued.

## Block 3: Crossplane

**Files:** `gitops/infra/crossplane/**` (providers, XRDs, compositions from `tenants/platform/crossplane`), workload tenant list, docs.

- [x] **Step 1:** Three stages: `controllers` (the Helm release), `packages` (providers, function, runtime config, the Azure credential), `providerconfigs` (they need the provider CRDs). The XRDs and compositions come with the Promises (block 5), not here.

Done when: `scripts/check-render.sh` exits 0.
If not done: split the ordering into a third Kustomization with `dependsOn`; stop and ask before adding a provider.
Checked by Ashwin: providers Healthy, XRDs Established on the workload cluster.

## Block 4: Kratix and the state repo

**Files:** `gitops/infra/kratix/**` (from `tenants/platform/kratix`: GitStateStore, Destination, platform-config, platform-people, policies, RBAC, network policies), `gitops/fleet/clusters/workload/kratix-state.yaml` (`GitRepository` over TEKNOLOGI-KONSTRUKT-STATE; Kustomizations `kratix-dependencies` and `kratix-resources` with `dependsOn`), `platform-model/**`, `scripts/render-model.rb`, `tests/{platform_model_test.rb,ownership_wiring_test.rb,request_thread_rbac_test.rb,konstruct_reader_test.rb}`, `tests/policy/**`, docs.

- [x] **Step 1:** GitStateStore and Destination point at TEKNOLOGI-KONSTRUKT-STATE; Destination path `workload`.
- [x] **Step 2:** Remove `argocdUrl` from `platform-config` (no code read it, so no Headlamp URL is needed).

Done when: `scripts/check-render.sh` exits 0, `ruby scripts/render-model.rb --check` exits 0 and `for f in tests/*.rb; do ruby $f; done` shows 0 failures.
If not done: revert the commit; stop and ask if the GitHub App has no access to the new state repo.
Checked by Ashwin: Kratix Ready on the hub; the Destination is Ready; `kratix-dependencies` and `kratix-resources` Ready on the workload cluster.

## Block 5: First Promises and image builds

**Files:** `promises/{namespace,resource-group,shared}/**`, the `promises` tenant, `.github/workflows/build-kratix-promises.yml`, `.github/scripts/commit-image-tag.sh`, `tests/set_image_tag_test.py`, docs.

- [x] **Step 1:** Remove the `argocd.argoproj.io/sync-wave` annotations from the pipelines; the XRD lands in `dependencies` and the XR in `resources`. Update the Go tests that asserted the annotation.
- [x] **Step 2:** The build workflow runs on pushes to the branch and commits the tag to the branch.

Done when: `go test ./...` passes in each changed Go module, `python3 tests/set_image_tag_test.py` passes, `scripts/check-render.sh` exits 0.
If not done: stop and ask if the build cannot log in to the ACR (federated credential missing).
Checked by Ashwin: a test `namespace` request gives an Active namespace on the workload cluster and the Slack thread.

## Block 6: Remaining Promises

> Built together with blocks 4 and 5 in one commit: the Kratix tests read every Promise. `storage-account-terraform` was carried over after all (see `docs/DECISIONS.md`).

**Files:** `promises/{keyvault,storage-account,team-onboarding}/**`, docs.

Done when: `go test ./...` passes in each module and `scripts/check-render.sh` exits 0.
If not done: revert the Promise's commit and go on with the others; report which one.
Checked by Ashwin: a test team with a Key Vault via team onboarding, then deleted; Azure clean.

## Block 7: Watchers and reader

**Files:** `gitops/infra/{hub-watcher,workload-watcher,konstruct-reader}/**`, their Go code, `tests/{hub_watcher_rbac_test.rb,workload_watcher_test.rb,thread_size_test.rb,gitops_revision_test.rb}`, docs.

- [x] **Step 1:** `gitops_revision_test.rb` now checks that both FluxInstances and team onboarding follow one branch (main or the rebuild branch); `workload_watcher_test.rb` checks the tenant lists instead of the ApplicationSet and skips `kustomization.yaml` and the Namespace.

Done when: `go test ./...` in each module and `for f in tests/*.rb; do ruby $f; done` show 0 failures.
If not done: stop and ask if a watcher read ArgoCD state that Flux does not give.
Checked by Ashwin: the Slack thread of the block 5 test shows `live`.

## Block 8: REST API

**Files:** `services/rest-api/**`, `gitops/infra/rest-api/**`, `.github/workflows/build-rest-api.yaml`, docs.

Done when: `go test ./...` in `services/rest-api` passes and `scripts/check-render.sh` exits 0.
If not done: revert the commit; it does not block the UIs.
Checked by Ashwin: one request through the API with a caller token.

## Block 9: Headlamp with the Kratix and Flux plugins

**Files:** `headlamp/plugins/**`, `gitops/infra/headlamp/**` (with the Flux plugin), `.github/workflows/build-headlamp-plugin.yaml`, docs.

Done when: the plugin's `npm ci --ignore-scripts` and its tests pass, and `scripts/check-render.sh` exits 0.
If not done: stop and ask if the Flux plugin needs a Headlamp version other than the pinned one.
Checked by Ashwin: Entra sign-in; the Kratix pages; the Flux pages show the hub's Kustomizations (Headlamp runs on the hub and sees only the hub).

## Block 10: Backstage

**Files:** `backstage/**`, `gitops/infra/backstage/**`, `.github/workflows/build-backstage.yaml`, `tests/backstage_*_test.rb`, docs.

- [x] **Step 1:** Remove ArgoCD links and plugins, if any (there were none). The catalog branch is the setting `CATALOG_REF` (Backstage cannot read a branch with a slash).

Done when: `CI=true yarn test` and `yarn tsc` pass in `backstage/`, and the Backstage Ruby tests show 0 failures.
If not done: stop and ask; Backstage is the last block and can be reverted without touching the rest.
Checked by Ashwin: sign-in, the catalog, one Team Onboarding request.

## Block 11: End to end and merge

- [ ] **Step 1:** Ashwin runs the full check on the secondary MacBook from the README, from scratch.
- [ ] **Step 2:** Last commit: FluxInstance and tenant refs to `refs/heads/main`; delete `docs/superpowers/`.
- [ ] **Step 3:** PR out of draft; body says `Closes #1` and `Closes #4`.

Done when: `grep -rn "plan/rebuild-with-flux" gitops` is empty and `ls docs/superpowers` fails.
If not done: fix forward on the branch.
Checked by Ashwin: the end-to-end list passes; he squash-merges.

After the merge: propose the `Architecture.md` update (GitOps is Flux, the new layout) and `Experiments.md` learnings in the session, one yes each.
