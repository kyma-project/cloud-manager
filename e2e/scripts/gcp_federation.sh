#!/usr/bin/env bash

set -e

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
source $SCRIPT_DIR/.env
source $SCRIPT_DIR/_common.sh
source $SCRIPT_DIR/_common-gcp.sh

gcpInit

# Functions

usage() {
  echo "Usage: ${BASH_SOURCE[0]} [create|describe]"
  echo "  create   - idempotently create the WIF pool, OIDC provider, and secret IAM binding"
  echo "  describe - print the values to copy into repository variables"
  local exit_code
  exit_code=${1:-0}
  exit $exit_code
}

GCP_WIF_GITHUB_ORG=${GCP_WIF_GITHUB_ORG:-kyma-project}
GCP_WIF_GITHUB_REPO=${GCP_WIF_GITHUB_REPO:-kyma-project/cloud-manager}
GCP_WIF_POOL=${GCP_WIF_POOL:-github}
GCP_WIF_PROVIDER=${GCP_WIF_PROVIDER:-cloud-manager}

if [ -z "$GCP_GARDEN_KUBECONFIG_SECRET" ]; then
  echo "Error: GCP_GARDEN_KUBECONFIG_SECRET is required but not set"
  exit 1
fi

checkRequiredCommands 'gcloud jq'

log "GCP project:   $GCP_PROJECT"
log "WIF org:       $GCP_WIF_GITHUB_ORG"
log "WIF repo:      $GCP_WIF_GITHUB_REPO"
log "WIF pool:      $GCP_WIF_POOL"
log "WIF provider:  $GCP_WIF_PROVIDER"

PROJECT_NUMBER=$(gcloud projects describe "$GCP_PROJECT" --format="value(projectNumber)")

create() {
  # Pool
  if ! gcloud iam workload-identity-pools describe "$GCP_WIF_POOL" \
      --project "$GCP_PROJECT" --location=global > /dev/null 2>&1; then
    log "Creating workload identity pool '$GCP_WIF_POOL'..."
    gcloud iam workload-identity-pools create "$GCP_WIF_POOL" \
      --project "$GCP_PROJECT" \
      --location=global \
      --display-name="GitHub Actions" > /dev/null
    log "Pool '$GCP_WIF_POOL' created"
  else
    log "Pool '$GCP_WIF_POOL' already exists"
  fi

  # Provider
  if ! gcloud iam workload-identity-pools providers describe "$GCP_WIF_PROVIDER" \
      --workload-identity-pool="$GCP_WIF_POOL" \
      --project "$GCP_PROJECT" --location=global > /dev/null 2>&1; then
    log "Creating OIDC provider '$GCP_WIF_PROVIDER'..."
    gcloud iam workload-identity-pools providers create-oidc "$GCP_WIF_PROVIDER" \
      --workload-identity-pool="$GCP_WIF_POOL" \
      --project "$GCP_PROJECT" \
      --location=global \
      --issuer-uri="https://token.actions.githubusercontent.com" \
      --attribute-mapping="google.subject=assertion.sub,attribute.actor=assertion.actor,attribute.repository=assertion.repository,attribute.repository_owner=assertion.repository_owner" \
      --attribute-condition="assertion.repository == '${GCP_WIF_GITHUB_REPO}'" > /dev/null
    log "Provider '$GCP_WIF_PROVIDER' created"
  else
    log "Provider '$GCP_WIF_PROVIDER' already exists"
  fi

  # Secret IAM binding
  log "Granting secretAccessor on secret to repository principal set..."
  gcloud secrets add-iam-policy-binding "$GCP_GARDEN_KUBECONFIG_SECRET" \
    --project "$GCP_PROJECT" \
    --role="roles/secretmanager.secretAccessor" \
    --member="principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${GCP_WIF_POOL}/attribute.repository/${GCP_WIF_GITHUB_REPO}" > /dev/null
  log "IAM binding for secret applied"

  return 0
}

describe() {
  local provider_resource
  provider_resource="projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${GCP_WIF_POOL}/providers/${GCP_WIF_PROVIDER}"

  echo ""
  echo "Copy these values into repository variables (Settings > Secrets and variables > Actions > Variables):"
  echo ""
  echo "NOTE! This action doesn't check if the WIF actually is created, it just prints its details it will/is created with!"
  echo ""
  echo "  GCP_WIF_PROVIDER             = $provider_resource"
  echo "  GCP_PROJECT_ID               = $GCP_PROJECT"
  echo "  GCP_GARDEN_KUBECONFIG_SECRET = $GCP_GARDEN_KUBECONFIG_SECRET"
  echo ""

  return 0
}

CMD=$1

case "$CMD" in
create)
  create
  ;;
describe)
  describe
  ;;
*)
  echo "Unknown command '${CMD}'"
  usage 1
esac
