# Hands a new lab cluster to Flux (PLAN_KUBERNETES K9), from the repository
# root, once per cluster:
#
#   k3d cluster create --config deploy/k8s/k3d.yaml
#   powershell -ExecutionPolicy Bypass -File deploy/k8s/flux/install.ps1
#
# 1. Install Flux's controllers, the version of this PC's flux CLI.
# 2. Copy the age private key into the cluster, for decrypting the Secrets.
# 3. Apply source.yaml and shop.yaml, and wait for the first release.
#
# After this, the cluster runs what master runs, and follows it.
#
# Needs: flux, the private key in %APPDATA%\sops\age\keys.txt (decision
# #128), and the GHCR packages readable without a login (decision #127).
# Running it again is harmless: every step makes the cluster match, and
# changes nothing that already does.
#
# Keep this file plain ASCII: Windows PowerShell 5.1 reads it in the system
# code page.

$ErrorActionPreference = 'Stop'
$context = 'k3d-mountain-breath'
$fluxVersion = 'v2.10.2' # PLAN_KUBERNETES section 5; CI's flux action uses the same
Set-Location (Join-Path $PSScriptRoot '..\..\..')

function Assert-Success($what) {
    if ($LASTEXITCODE -ne 0) { throw "$what failed (exit $LASTEXITCODE)" }
}

if (-not (Get-Command flux -ErrorAction SilentlyContinue)) {
    throw 'flux not found: winget install FluxCD.Flux, then open a new terminal'
}
# `flux install` installs the controllers of the CLI's own version, so the
# CLI is the pin. A newer one would upgrade the cluster's Flux unasked.
$cli = (flux version --client) -replace '^flux:\s*', ''
if ($cli -ne $fluxVersion) {
    throw "flux CLI is $cli, this cluster is pinned to ${fluxVersion}: winget install FluxCD.Flux --version $($fluxVersion.TrimStart('v'))"
}

# 1. The controllers, into the namespace flux-system. Three of the four: no
#    notification-controller, nothing here sends Flux's events anywhere yet.
flux install --context $context --components=source-controller,kustomize-controller,helm-controller
Assert-Success 'flux install'

# 2. The key. Read from the file straight into the Secret: never printed,
#    never in a variable. `create --dry-run` only prints the Secret; `apply`
#    creates it or brings it up to date. Through cmd, so the text passes
#    between the two unchanged. The key's name must end in .agekey: that is
#    how Flux tells an age key from the other kinds it accepts.
$key = Join-Path $env:APPDATA 'sops\age\keys.txt'
if (-not (Test-Path $key)) {
    throw "No age key at $key. Restore it from where you keep its copy; without it, nothing encrypted in Git can be read (decision #128)."
}
cmd /c "kubectl --context $context -n flux-system create secret generic sops-age --from-file=age.agekey=`"$key`" --dry-run=client -o yaml | kubectl --context $context apply -f -"
Assert-Success 'Writing the sops-age Secret'

# 3. Where to look, and what to do with it.
kubectl --context $context apply -k deploy/k8s/flux
Assert-Success 'kubectl apply'

# The first release pulls every image, Postgres's the slowest: minutes, not
# seconds. Ready means the health checks in shop.yaml passed.
Write-Host 'Waiting for the first release (up to 10 minutes)...'
kubectl --context $context -n flux-system wait kustomization/shop --for=condition=Ready --timeout=600s
if ($LASTEXITCODE -ne 0) {
    flux --context $context get all
    Write-Host @"

Not ready yet. Flux keeps trying on its own; to see why:
  flux --context $context get sources oci
  flux --context $context get kustomizations
  flux --context $context logs --level=error
"@
    exit 1
}
flux --context $context get kustomizations
