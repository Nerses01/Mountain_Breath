# Releases the code in this working tree to the local cluster (PLAN_KUBERNETES
# K4), from the repository root:
#
#   powershell -ExecutionPolicy Bypass -File deploy/k8s/release.ps1
#
# Since K9, master reaches the cluster through Flux (deploy/k8s/flux), and
# this script is for trying what is NOT on master yet. Flux must be paused
# first, or it would put master back within 5 minutes:
#
#   flux --context k3d-mountain-breath suspend kustomization shop
#   powershell -ExecutionPolicy Bypass -File deploy/k8s/release.ps1
#   flux --context k3d-mountain-breath resume kustomization shop    # back to master
#
# 1. Build both images, tagged with the commit they were built from.
# 2. Copy them into every node of the cluster.
# 3. Write that tag into overlays/local/release/ (git-ignored), and apply,
#    with the Secrets decrypted on this PC (overlays/local/flux-only).
# 4. Wait until every new Pod is ready, and check that the door is open (K8).
# 5. Wait for the monitoring (K7).
#
# If the new version never gets ready, the old one keeps serving, and the tag
# file goes back to the old version too.
#
# kube-state-metrics is Flux's to install (flux-only/kube-state-metrics.yaml).
# On a cluster without Flux, the shop and its monitoring run without it.
#
# Keep this file plain ASCII: Windows PowerShell 5.1 reads it in the system
# code page.

$ErrorActionPreference = 'Stop'
$context = 'k3d-mountain-breath'
Set-Location (Join-Path $PSScriptRoot '..\..')

# PowerShell does not stop when a program fails, so every call is checked.
function Assert-Success($what) {
    if ($LASTEXITCODE -ne 0) { throw "$what failed (exit $LASTEXITCODE)" }
}

# Who owns the cluster? With Flux in charge, an apply from here would last
# until its next pass. Through cmd, because PowerShell 5.1 turns a program's
# stderr into errors, and a cluster without Flux answers with one.
$suspended = cmd /c "kubectl --context $context -n flux-system get kustomizations.kustomize.toolkit.fluxcd.io shop -o jsonpath={.spec.suspend} 2>nul"
if ($LASTEXITCODE -eq 0 -and $suspended -ne 'true') {
    throw "Flux runs this cluster and would undo this release. First: flux --context $context suspend kustomization shop"
}

# The Secrets, decrypted here with the age key, as Flux does inside the
# cluster (decision #128). Checked before building, which takes a minute.
if (-not (Get-Command sops -ErrorAction SilentlyContinue)) {
    throw 'sops not found: winget install SecretsOPerationS.SOPS, then open a new terminal'
}
$secrets = Get-ChildItem deploy\k8s\overlays\local\flux-only\*.sops.yaml

$tag = git rev-parse --short=12 HEAD
Assert-Success 'git rev-parse'
# Uncommitted code gets a tag of its own every time. Two different builds under
# one name would look like the same version: Kubernetes would do nothing.
if (git status --porcelain -- backend frontend) {
    $tag += '-dirty-' + (Get-Date -Format 'yyyyMMdd-HHmmss')
}
Write-Host "Releasing $tag"

$images = "mountain-breath-api:$tag", "mountain-breath-web:$tag"
docker build --quiet --tag $images[0] backend
Assert-Success 'Building the api image'
docker build --quiet --tag $images[1] frontend
Assert-Success 'Building the web image'

# Each node is one container, labelled by k3d with its cluster and role.
# Docker joins two label filters with AND, hence two calls.
$nodes = @(docker ps --format '{{.Names}}' --filter 'label=k3d.cluster=mountain-breath' --filter 'label=k3d.role=server') +
         @(docker ps --format '{{.Names}}' --filter 'label=k3d.cluster=mountain-breath' --filter 'label=k3d.role=agent')
if ($nodes.Count -eq 0) { throw 'No running node: create the cluster first (k3d.yaml)' }

# k3d exits 0 even when the import failed, so ask every node what it has: a
# Pod can only start on a node that holds its image.
# Through cmd, because PowerShell 5.1 turns a program's stderr into errors.
$log = cmd /c "k3d image import $images --cluster mountain-breath 2>&1"
foreach ($node in $nodes) {
    foreach ($image in $images) {
        $found = docker exec $node crictl images --quiet "docker.io/library/$image"
        if (-not $found) { $log | Write-Host; throw "$image did not reach $node" }
    }
}
# The nodes have their own copies now. Building again takes seconds, from the cache.
docker rmi $images | Out-Null

$file = 'deploy\k8s\overlays\local\release\kustomization.yaml'
$previous = if (Test-Path $file) { Get-Content -Raw $file }
New-Item -ItemType Directory -Force (Split-Path $file) | Out-Null
@"
# Written by deploy/k8s/release.ps1. Which version the local cluster runs.
apiVersion: kustomize.config.k8s.io/v1alpha1
kind: Component
images:
  - name: mountain-breath-api
    newTag: $tag
  - name: mountain-breath-web
    newTag: $tag
"@ | Set-Content -Encoding ascii $file

# On a cluster made a minute ago, k3s may still be installing the Gateway
# API's kinds (K8), and an apply would fail for the Gateway and its route:
# "no matches for kind". Wait until they exist and are served. Instant on
# any older cluster.
foreach ($crd in 'gateways', 'httproutes') {
    kubectl --context $context wait --for=create "crd/$crd.gateway.networking.k8s.io" --timeout=180s | Out-Null
    Assert-Success "Waiting for the kind $crd"
    kubectl --context $context wait --for=condition=Established "crd/$crd.gateway.networking.k8s.io" --timeout=60s | Out-Null
    Assert-Success "Waiting for the kind $crd"
}

kubectl --context $context apply -k deploy/k8s/overlays/local
Assert-Success 'kubectl apply'
# After the overlay, which makes the namespace on a new cluster; Pods that
# need a Secret wait for it. Decrypted into the pipe, never into a file.
foreach ($secret in $secrets) {
    cmd /c "sops decrypt `"$($secret.FullName)`" | kubectl --context $context apply -f -"
    Assert-Success "Applying $($secret.Name)"
}

$ready = $true
foreach ($deployment in 'api', 'web') {
    kubectl --context $context -n mountain-breath rollout status "deployment/$deployment" --timeout=300s
    if ($LASTEXITCODE -ne 0) { $ready = $false }
}
if (-not $ready) {
    if ($previous) { $previous | Set-Content -NoNewline -Encoding ascii $file }
    Write-Host @"

$tag never got ready. If a version was running before, it still serves.
  why:     kubectl --context $context -n mountain-breath describe pods
  give up: kubectl --context $context -n mountain-breath rollout undo deployment/api   (and web)
"@
    exit 1
}
Write-Host "Running $tag"

# The door (K8): Traefik marks the Gateway Programmed once it serves it. Right
# after `k3d cluster create`, k3s is still installing Traefik, so this waits.
# A warning, not a failure: the new version is fine, and the door does not
# depend on it.
kubectl --context $context -n mountain-breath wait gateway/front-door --for=condition=Programmed --timeout=180s
if ($LASTEXITCODE -ne 0) {
    Write-Warning "The Gateway is not open: kubectl --context $context -n mountain-breath describe gateway front-door"
}

# 5. Monitoring. Its images are pinned in the files, not tagged here. A
# problem with it never holds back or undoes a release of the shop: only a
# warning, once the shop runs.
foreach ($deployment in 'prometheus', 'grafana', 'alertmanager') {
    kubectl --context $context -n mountain-breath rollout status "deployment/$deployment" --timeout=180s
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "$deployment is not ready: kubectl --context $context -n mountain-breath describe pods -l app.kubernetes.io/name=$deployment"
    }
}
