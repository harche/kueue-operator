#!/bin/bash
set -euo pipefail

REPO="${REPO:-quay.io/openshift/kueue-lightspeed-skills}"
TAG="${TAG:-latest}"

echo "Building lightspeed skills image: ${REPO}:${TAG}"

podman build \
  -f lightspeed/Containerfile.skills \
  -t "${REPO}:${TAG}" \
  lightspeed/

echo "Built ${REPO}:${TAG}"

if [[ "${PUSH:-false}" == "true" ]]; then
  echo "Pushing ${REPO}:${TAG}"
  podman push "${REPO}:${TAG}"
fi
