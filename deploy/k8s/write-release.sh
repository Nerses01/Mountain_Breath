#!/bin/sh
# Writes overlays/local/release/, the git-ignored Component that says which
# version of our two images the overlay runs (PLAN_KUBERNETES K4, K9).
# release.ps1 writes the same on this PC; CI uses this, on Linux:
#
#   sh deploy/k8s/write-release.sh ci                          # images imported into a k3d cluster
#   sh deploy/k8s/write-release.sh "$GITHUB_SHA" ghcr.io/nerses01/   # the images CI published
#
# The second form goes into the artifact Flux applies: the manifests of a
# commit name the images built from the same commit, so the two can never
# drift apart.
set -eu

tag=$1
registry=${2:-} # empty: the bare names that `k3d image import` uses

dir="$(dirname "$0")/overlays/local/release"
mkdir -p "$dir"
cat > "$dir/kustomization.yaml" <<EOF
# Written by deploy/k8s/write-release.sh. Which version the overlay runs.
apiVersion: kustomize.config.k8s.io/v1alpha1
kind: Component
images:
  - name: mountain-breath-api
    newName: ${registry}mountain-breath-api
    newTag: "$tag"
  - name: mountain-breath-web
    newName: ${registry}mountain-breath-web
    newTag: "$tag"
EOF
echo "overlays/local runs ${registry}mountain-breath-{api,web}:$tag"
