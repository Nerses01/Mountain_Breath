# Releases the code in this working tree to the local cluster (PLAN_KUBERNETES
# K4), from the repository root:
#
#   powershell -ExecutionPolicy Bypass -File deploy/k8s/release.ps1
#
# 1. Build both images, tagged with the commit they were built from.
# 2. Copy them into every node of the cluster.
# 3. Write that tag into overlays/local/release/ (git-ignored), and apply.
# 4. Wait until every new Pod is ready, and check that the door is open (K8).
# 5. Monitoring (K7): the Telegram Secret, kube-state-metrics with Helm.
#
# If the new version never gets ready, the old one keeps serving, and the tag
# file goes back to the old version too. Step 5 comes after, so a problem with
# the monitoring never holds back or undoes a release of the shop.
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

kubectl --context $context apply -k deploy/k8s/overlays/local
Assert-Success 'kubectl apply'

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

# 5. Monitoring. Its images are pinned in the files, not tagged here.
#
# The Telegram Secret, from a git-ignored file. Without the file there is no
# Secret, and Alertmanager waits for one while everything else runs (P8).
$telegram = 'deploy\k8s\overlays\local\.env.telegram'
$haveTelegram = Test-Path $telegram
if ($haveTelegram) {
    # `create --dry-run` only prints the Secret; `apply` creates it or brings
    # it up to date. Through cmd, so the text passes between the two unchanged.
    cmd /c "kubectl --context $context -n mountain-breath create secret generic telegram --from-env-file=$telegram --dry-run=client -o yaml | kubectl --context $context apply -f -"
    Assert-Success 'Writing the telegram Secret'
} else {
    Write-Warning "No $telegram (copy .env.telegram.example next to it): Alertmanager waits for its Secret."
}

# kube-state-metrics, with Helm: the cluster's facts as metrics (restarts, Job
# results). `upgrade --install` installs it the first time and afterwards makes
# it match the values file; with nothing changed, nothing changes. The chart's
# version is pinned, like every image here.
if (-not (Get-Command helm -ErrorAction SilentlyContinue)) {
    throw 'helm not found: winget install Helm.Helm, then open a new terminal'
}
$log = cmd /c "helm upgrade --install kube-state-metrics oci://ghcr.io/prometheus-community/charts/kube-state-metrics --version 9.2.0 --kube-context $context --namespace mountain-breath --values deploy/k8s/kube-state-metrics.values.yaml --wait --timeout 3m 2>&1"
if ($LASTEXITCODE -ne 0) { $log | Write-Host; throw 'helm upgrade failed' }

$watching = @('prometheus', 'grafana')
if ($haveTelegram) { $watching += 'alertmanager' }
foreach ($deployment in $watching) {
    kubectl --context $context -n mountain-breath rollout status "deployment/$deployment" --timeout=180s
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "$deployment is not ready: kubectl --context $context -n mountain-breath describe pods -l app.kubernetes.io/name=$deployment"
    }
}
