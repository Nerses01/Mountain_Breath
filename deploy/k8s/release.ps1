# Releases the code in this working tree to the local cluster (PLAN_KUBERNETES
# K4), from the repository root:
#
#   powershell -ExecutionPolicy Bypass -File deploy/k8s/release.ps1
#
# 1. Build both images, tagged with the commit they were built from.
# 2. Copy them into the cluster's node.
# 3. Write that tag into overlays/local/release/ (git-ignored), and apply.
# 4. Wait until every new Pod is ready.
#
# If the new version never gets ready, the old one keeps serving, and the tag
# file goes back to the old version too.
#
# Keep this file plain ASCII: Windows PowerShell 5.1 reads it in the system
# code page.

$ErrorActionPreference = 'Stop'
$context = 'k3d-mountain-breath'
$node = 'k3d-mountain-breath-server-0'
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

# k3d exits 0 even when the import failed, so ask the node what it has.
# Through cmd, because PowerShell 5.1 turns a program's stderr into errors.
$log = cmd /c "k3d image import $images --cluster mountain-breath 2>&1"
foreach ($image in $images) {
    $found = docker exec $node crictl images --quiet "docker.io/library/$image"
    if (-not $found) { $log | Write-Host; throw "$image did not reach the node" }
}
# The node has its own copy now. Building again takes seconds, from the cache.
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
