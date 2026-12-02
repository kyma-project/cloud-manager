#!/usr/bin/env bash

set -e

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
source $SCRIPT_DIR/.env
source $SCRIPT_DIR/_common.sh
source $SCRIPT_DIR/_common-gcp.sh

gcpInit

# Functions

usage() {
  echo "Usage: ${BASH_SOURCE[0]} [default|peering|dns|all] [create|delete|list]"
  echo "  list - list SA keys"
  echo "  create - create new key"
  echo "  delete - delete oldest key"
  local exit_code
  exit_code=${1:-0}
  exit $exit_code
}

listKeys() {
  KEYS_FILE=$(mktemp)
  trap "rm -f \"$KEYS_FILE\"" EXIT
  gcloud iam service-accounts keys list --iam-account="$SA" --project "$GCP_PROJECT" --format=json --filter='keyType: USER_MANAGED' \
    | jq -r "sort_by(.validAfterTime)" > $KEYS_FILE

  return 0
}

create() {
  log "Creating new key for SA $SA"
  local fn
  fn=$(mktemp)
  trap "rm -f \"$fn\"" EXIT
  gcloud iam service-accounts keys create "$fn" --iam-account="$SA" --project $GCP_PROJECT

  echo ""
  cat $fn

  local val
  val=$(cat "$fn")
  putCredentialKeyVal "serviceaccount.json" "$val"
  if [[ "$SA_TYPE" = "default" ]]; then
    saveCredentialsToGarden "$GCP_GARDEN_DEFAULT_SECRET"
  elif [[ "$SA_TYPE" = "dns" ]]; then
    saveCredentialsToGarden "$GCP_GARDEN_DNS_SECRET"
  else
    saveCredentialsToGarden "$GCP_GARDEN_PEERING_SECRET"
  fi

  rm -r "$fn"

  return 0
}


delete() {
  log "Deleting oldest key of SA $SA"
  listKeys
  local id
  id=$(cat $KEYS_FILE | jq -r "sort_by(.validAfterTime) | .[0] | .name")
  id=$(basename "$id")
  log "Oldest key id is $id"
  gcloud iam service-accounts keys delete $id --iam-account="$SA" --project "$GCP_PROJECT"
  log "The key with id $id is deleted"

  return 0
}

list() {
  log "Listing keys of SA $SA"
  listKeys
  cat $KEYS_FILE
  return 0
}

saEmail() {
  local type="$1"
  case "$type" in
    default) echo "${SA_NAME_DEFAULT}@${GCP_PROJECT}.iam.gserviceaccount.com" ;;
    peering) echo "${SA_NAME_PEERING}@${GCP_PROJECT}.iam.gserviceaccount.com" ;;
    dns)     echo "${SA_NAME_DNS}@${GCP_PROJECT}.iam.gserviceaccount.com" ;;
  esac
}

SA_TYPE=$1
CMD=$2
SA_ARR=()

case "$SA_TYPE" in
default|peering|dns)
  SA_ARR=("$(saEmail "$SA_TYPE")")
  ;;
all)
  SA_ARR=("$(saEmail default)" "$(saEmail peering)" "$(saEmail dns)")
  ;;
*)
  echo "Unknown SA type '$SA_TYPE'"
  usage 1
  ;;
esac

for SA in "${SA_ARR[@]}"; do
  # Re-derive SA_TYPE from the SA email so create() can select the correct Garden secret
  # (create() branches on SA_TYPE to call saveCredentialsToGarden with the right secret name;
  # when SA_TYPE is "all" that branch falls through to peering for every iteration)
  case "$SA" in
    "${SA_NAME_DEFAULT}@"*) SA_TYPE="default" ;;
    "${SA_NAME_PEERING}@"*) SA_TYPE="peering" ;;
    "${SA_NAME_DNS}@"*)     SA_TYPE="dns" ;;
  esac

  case "$CMD" in
  create)
    create
    ;;
  delete)
    delete
    ;;
  list)
    list
    ;;
  *)
    echo "Unknown command '$CMD'"
    usage 1
    ;;
  esac
done
