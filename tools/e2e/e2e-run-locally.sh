#!/usr/bin/env bash

# Local e2e runner for aws, gcp or azure.
#
# Usage: tools/e2e/e2e-run-locally.sh <aws|gcp|azure>
#
# Runs in tmux: kind cluster (acts as KCP) -> sim -> cloud-manager -> shared SKR -> godog tests -> teardown.
#
# Prerequisites:
#   - tmp/e2e-config.yaml with a valid gardenKubeconfig and a subscription for the provider
#   - kind, tmux, yq, go on PATH; terraform only for @peering
#
# Optional env:
#   E2E_FEATURE_CONFIG=edge|ga  feature config (default edge)
#   GODOG_TAGS                  override the tag expression
#   REUSE=1                     keep kind cluster + shared SKR across runs
#   TEARDOWN=1                  with REUSE=1: skip tests, delete shared SKR and kind cluster
#   KIND_NODE_IMAGE             kind node image (K8s >= 1.31)
#
# Run specific features with GODOG_TAGS (tags are in e2e/features/*.feature).
# godog has no || or parentheses: "," is OR between && groups.
# Keep ~@peering in the expression unless terraform is installed.
#
#   GODOG_TAGS='@aws && @redis && ~@skip && ~@peering' tools/e2e/e2e-run-locally.sh aws
#   GODOG_TAGS='@aws && @redis && ~@skip && ~@peering,@aws && @rediscluster && ~@skip && ~@peering' \
#     tools/e2e/e2e-run-locally.sh aws
#
# edge then ga on one SKR:
#   REUSE=1 GODOG_TAGS='...' tools/e2e/e2e-run-locally.sh gcp
#   REUSE=1 E2E_FEATURE_CONFIG=ga GODOG_TAGS='...' tools/e2e/e2e-run-locally.sh gcp
#   REUSE=1 TEARDOWN=1 tools/e2e/e2e-run-locally.sh gcp

set -euo pipefail
set -a

PROVIDER="${1:-}"
case "$PROVIDER" in
  aws|gcp|azure) ;;
  *) echo "usage: $0 <aws|gcp|azure>" >&2; exit 1 ;;
esac

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
PROJECTROOT=$(realpath "$SCRIPT_DIR/../../")
CONFIG_DIR="$PROJECTROOT/tmp"
GHERKIN_REPORT="$CONFIG_DIR/e2e-$PROVIDER-report.gherkin"

E2E_CONFIG_PATH="$CONFIG_DIR/e2e-config.yaml"
KUBECONFIG=""
TMUX_SESSION="e2e-$PROVIDER"
KIND_CLUSTER_NAME="e2e-$PROVIDER"
KIND_NODE_IMAGE="${KIND_NODE_IMAGE:-}"
ALIAS="shared-$PROVIDER"
GODOG_TAGS="${GODOG_TAGS:-@$PROVIDER && ~@skip && ~@wip && ~@peering}"
REUSE="${REUSE:-}"
TEARDOWN="${TEARDOWN:-}"
RUN_E2E_TESTS=1

E2E_FEATURE_CONFIG="${E2E_FEATURE_CONFIG:-edge}"
case "$E2E_FEATURE_CONFIG" in
  edge|ga) ;;
  *) echo "E2E_FEATURE_CONFIG must be edge or ga, got: $E2E_FEATURE_CONFIG" >&2; exit 1 ;;
esac

e2e_config_check() {
  echo "Config check..."
  if [ ! -f "$E2E_CONFIG_PATH" ]; then
    echo "Config file $E2E_CONFIG_PATH does not exist"
    exit 1
  fi

  local gardenKubeconfig
  gardenKubeconfig=$(yq '.gardenKubeconfig' "$E2E_CONFIG_PATH")
  if [ -z "$gardenKubeconfig" ] || [ "$gardenKubeconfig" = "null" ] || [ ! -f "$gardenKubeconfig" ]; then
    echo "gardenKubeconfig is not set in $E2E_CONFIG_PATH or the file does not exist"
    exit 1
  fi

  local apiResources
  apiResources=$(KUBECONFIG="$gardenKubeconfig" kubectl api-resources 2>&1 || true)
  if ! grep -q "shoots.*core\.gardener\.cloud/v1beta1" <<<"$apiResources"; then
    echo "Shoots kind in core.gardener.cloud/v1beta1 group not found in garden cluster"
    exit 1
  fi

  local count
  count=$(yq "[.subscriptions[] | select(.provider == \"$PROVIDER\")] | length" "$E2E_CONFIG_PATH")
  if [ "$count" -lt 1 ]; then
    echo "No subscription with provider: $PROVIDER found in $E2E_CONFIG_PATH"
    exit 1
  fi

  if [[ "$GODOG_TAGS" != *"~@peering"* ]] && ! command -v terraform >/dev/null; then
    echo "terraform not found; it is required for @peering scenarios"
    exit 1
  fi
}

create_dot_env() {
  cp /dev/null "$CONFIG_DIR/.env"
  {
    echo "export CONFIG_DIR=$CONFIG_DIR"
    if [ "$E2E_FEATURE_CONFIG" = "edge" ]; then
      echo "export FEATURE_CONFIG_DIR=$PROJECTROOT/pkg/feature/edge"
    else
      echo "export FEATURE_CONFIG_DIR="
    fi
    echo "export GCP_SA_JSON_KEY_PATH=$CONFIG_DIR/gcp-default.json"
    echo "export GCP_VPC_PEERING_KEY_PATH=$CONFIG_DIR/gcp-peering.json"
    echo "export AWS_ROLE_NAME=CloudManagerRole"
    echo "export AWS_PEERING_ROLE_NAME=CloudManagerPeeringRole"
    echo "export SKR_RUNTIME_CONCURRENCY=3"
    echo "export LANDSCAPE=dev"
    echo "export PEERING_NETWORK_TAG=e2e"
  } >> "$CONFIG_DIR/.env"
}

create_kind_cluster() {
  KUBECONFIG="$CONFIG_DIR/$KIND_CLUSTER_NAME-kubeconfig"
  if kind get clusters | grep -q "^$KIND_CLUSTER_NAME$"; then
    if [ -n "$REUSE" ]; then
      echo "Reusing existing kind cluster $KIND_CLUSTER_NAME ..."
      kind export kubeconfig --name "$KIND_CLUSTER_NAME" --kubeconfig "$KUBECONFIG"
      return
    fi
    echo "Error: kind cluster $KIND_CLUSTER_NAME already exists"
    exit 1
  fi
  echo "Creating kind cluster $KIND_CLUSTER_NAME ..."
  local image_args=()
  if [ -n "$KIND_NODE_IMAGE" ]; then
    image_args=(--image "$KIND_NODE_IMAGE")
  fi
  kind create cluster --name "$KIND_CLUSTER_NAME" ${image_args[@]+"${image_args[@]}"} --kubeconfig "$KUBECONFIG"
}

destroy_kind_cluster() {
  echo "Destroying kind cluster $KIND_CLUSTER_NAME ..."
  kind delete cluster --name "$KIND_CLUSTER_NAME"
}

# tmux_run_window <window_name> <command>
tmux_run_window() {
  local window_name="$1"
  shift
  if tmux list-windows -t "$TMUX_SESSION" 2>&1 | grep -q "$window_name"; then
    echo "Error: tmux window $window_name already exists"
    exit 1
  fi

  tmux new-session -d -s "$TMUX_SESSION" -x 120 -y 40 -e "KUBECONFIG=$KUBECONFIG" -e "CONFIG_DIR=$CONFIG_DIR" 2>/dev/null || true
  tmux new-window -t "$TMUX_SESSION" -n "$window_name"
  tmux set-window-option -t "$TMUX_SESSION:$window_name" remain-on-exit on
  tmux send-keys -t "$TMUX_SESSION:$window_name" "source $CONFIG_DIR/.env" Enter
  tmux send-keys -t "$TMUX_SESSION:$window_name" "$*; exit \$?" Enter
}

tmux_teardown() {
  echo "Killing tmux session..."
  tmux kill-session -t "$TMUX_SESSION" 2>/dev/null || true
}

credentials_download() {
  echo "Downloading credentials ..."
  if ! go run ./e2e/cmd credentials download; then
    echo "credentials download has failed"
    exit 1
  fi
}

start_sim() {
  echo "Starting SIM..."
  tmux_run_window "sim" "go run ./e2e/cmd sim run > $CONFIG_DIR/e2e-$PROVIDER-sim.log 2>&1"
}

start_cm() {
  echo "Waiting for KCP CRDs installed by sim..."
  local i
  for i in $(seq 1 60); do
    KUBECONFIG="$KUBECONFIG" kubectl get crd scopes.cloud-control.kyma-project.io >/dev/null 2>&1 && break
    sleep 2
  done
  echo "Starting CloudManager..."
  tmux_run_window "cm" "go run ./cmd > $CONFIG_DIR/e2e-$PROVIDER-cm.log 2>&1"
}

create_shared_instance() {
  echo "Creating shared instance..."
  go run ./e2e/cmd instance create -a "$ALIAS" -p "$PROVIDER" -t 30m -w -v
  go run ./e2e/cmd instance show -a "$ALIAS"
  echo "Adding CloudManager module"
  go run ./e2e/cmd instance modules add -m cloud-manager -a "$ALIAS" --wait --verbose --timeout 5m
}

ensure_shared_instance() {
  if [ -n "$REUSE" ] && go run ./e2e/cmd instance show -a "$ALIAS" >/dev/null 2>&1; then
    echo "Reusing shared instance $ALIAS, waiting for cloud-manager module to be Ready ..."
    go run ./e2e/cmd instance modules add -m cloud-manager -a "$ALIAS" --wait --verbose --timeout 10m
    return
  fi
  create_shared_instance
}

run_tests() {
  echo "Running tests with tags: $GODOG_TAGS"
  go test ./e2e/tests -timeout 0 -v -race -godog.tags "$GODOG_TAGS" -godog.format "pretty,pretty:$GHERKIN_REPORT"
}

delete_shared_instance() {
  echo "Cleaning shared instance..."
  go run ./e2e/cmd instance clean --alias "$ALIAS" --verbose --wait --force --timeout 30m
  echo "Removing CloudManager Module..."
  go run ./e2e/cmd instance module remove --alias "$ALIAS" --module cloud-manager
  sleep 10
  echo "Deleting shared instance..."
  go run ./e2e/cmd instance delete -a "$ALIAS" -t 60m -w -v
  sleep 10
  echo "Force-deleting any leftovers..."
  go run ./e2e/cmd instance clean --alias "$ALIAS" --verbose --wait --all --force --timeout 1s || true
}

cleanup() {
  echo
  echo "Cleanup..."
  tmux_teardown
  if [ -n "$REUSE" ] && [ -z "$TEARDOWN" ]; then
    echo "REUSE set, keeping kind cluster $KIND_CLUSTER_NAME and shared instance $ALIAS."
    return
  fi
  destroy_kind_cluster
}

trap cleanup EXIT

e2e_config_check
create_dot_env
credentials_download
create_kind_cluster
start_sim
start_cm

echo "Idling..."
sleep 10

ensure_shared_instance

test_rc=0
if [ -z "$TEARDOWN" ]; then
  run_tests || test_rc=$?
fi

if [ -z "$REUSE" ] || [ -n "$TEARDOWN" ]; then
  delete_shared_instance
fi

echo "Done, tests exit code $test_rc"
exit "$test_rc"
