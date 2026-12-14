#!/usr/bin/env bash
# Checks that the feature docs match the code:
#  - adding-a-feature.md lists every literal guard: reason, every looper gate defect reason,
#    and a "guard: <code>:" row for every looper gate defect code
#  - the operator key table equals the edge features_enabled.yaml
#  - the "On by default" column equals the embedded features_enabled.yaml
# Paths can be overridden for tests: REPO_ROOT, ADDING_DOC, OPERATOR_DOC, EDGE_FILE, GA_FILE.
set -euo pipefail
export LC_ALL=C

REPO_ROOT="${REPO_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
ADDING_DOC="${ADDING_DOC:-$REPO_ROOT/docs/contributor/adding-a-feature.md}"
OPERATOR_DOC="${OPERATOR_DOC:-$REPO_ROOT/docs/operator/feature-configuration.md}"
EDGE_FILE="${EDGE_FILE:-$REPO_ROOT/pkg/feature/edge/features_enabled.yaml}"
GA_FILE="${GA_FILE:-$REPO_ROOT/pkg/feature/features_enabled.yaml}"

failures=0
fail() {
  echo "FAIL: $*" >&2
  failures=$((failures + 1))
}

for f in "$ADDING_DOC" "$OPERATOR_DOC" "$EDGE_FILE" "$GA_FILE"; do
  [ -f "$f" ] || { echo "FAIL: file not found: $f" >&2; exit 1; }
done

non_test_sources() {
  local f
  for f in "$@"; do
    [ -f "$f" ] || continue
    case "$f" in *_test.go) continue ;; esac
    printf '%s\n' "$f"
  done
}

guard_reasons=""
looper_reasons=""
while IFS= read -r f; do
  guard_reasons+=$(sed -n -E 's/.*"(guard: [^"]*)".*/\1/p' "$f")$'\n'
done < <(non_test_sources "$REPO_ROOT"/pkg/feature/*.go "$REPO_ROOT"/pkg/testinfra/*.go)
while IFS= read -r f; do
  looper_reasons+=$(sed -n -E 's/^[[:space:]]*featureGateDefect[A-Za-z]*[[:space:]]*=[[:space:]]*"([^"]*)".*/\1/p' "$f")$'\n'
done < <(non_test_sources "$REPO_ROOT"/pkg/skr/runtime/looper/*.go)
guard_reasons=$(printf '%s' "$guard_reasons" | grep -vxE 'guard:[[:space:]]*' | sort -u || true)
looper_reasons=$(printf '%s' "$looper_reasons" | sort -u)

[ -n "$guard_reasons" ] || fail "no guard: reasons found in pkg/feature or pkg/testinfra"
[ -n "$looper_reasons" ] || fail "no gate defect reasons found in pkg/skr/runtime/looper"

check_reasons_in_doc() { # label, reasons
  local label="$1" reason
  while IFS= read -r reason; do
    [ -n "$reason" ] || continue
    grep -qF -- "$reason" "$ADDING_DOC" || fail "$label missing from $ADDING_DOC: $reason"
  done <<<"$2"
}

check_reasons_in_doc "guard reason" "$guard_reasons"
check_reasons_in_doc "looper gate defect reason" "$looper_reasons"
check_reasons_in_doc "guard row for gate defect code" "$(printf '%s\n' "$looper_reasons" | awk 'NF { print "guard: " $0 ":" }')"

# Output lines: "K<TAB>key" and "P<TAB>key<TAB>provider".
yaml_entries() {
  awk '
    /^[[:space:]]*(#|$)/ { next }
    {
      line = $0
      sub(/#.*/, "", line)
      i = index(line, ":")
      if (i == 0) next
      key = substr(line, 1, i - 1)
      gsub(/[[:space:]]/, "", key)
      rest = substr(line, i + 1)
      gsub(/[[:space:]]|\[|\]/, "", rest)
      print "K\t" key
      n = split(rest, providers, ",")
      for (j = 1; j <= n; j++) if (providers[j] != "") print "P\t" key "\t" providers[j]
    }' "$1" | sort -u
}

# Output lines: "K<TAB>key", "P<TAB>key<TAB>provider" (Providers column), "D<TAB>key<TAB>provider" (On by default column).
doc_entries() {
  awk '
    function squeeze(s,   t) {
      t = s
      gsub(/[[:space:]]/, "", t)
      return t
    }
    /^## / { in_table = ($0 ~ /^## Feature Keys and Providers[[:space:]]*$/); next }
    in_table && /^\|/ {
      split($0, cells, "|")
      if (!match(cells[2], /`[^`]+`/)) next
      key = substr(cells[2], RSTART + 1, RLENGTH - 2)
      print "K\t" key
      rest = cells[3]
      while (match(rest, /`[^`]+`/)) {
        print "P\t" key "\t" substr(rest, RSTART + 1, RLENGTH - 2)
        rest = substr(rest, RSTART + RLENGTH)
      }
      defaults = squeeze(cells[4])
      if (defaults == "none") next
      n = split(defaults, on, ",")
      for (j = 1; j <= n; j++) if (on[j] != "") print "D\t" key "\t" on[j]
    }' "$1" | sort -u
}

only_kind() { # kind, entries; keeps lines of one kind
  printf '%s\n' "$2" | awk -F'\t' -v kind="$1" '$1 == kind'
}

with_keys() { # P-style lines on stdin; adds a K line for each key
  local lines
  lines=$(cat)
  { printf '%s\n' "$lines"; printf '%s\n' "$lines" | awk -F'\t' 'NF >= 2 { print "K\t" $2 }'; } | awk 'NF' | sort -u
}

has_key() { grep -qxF "$(printf 'K\t%s' "$2")" <<<"$1"; }

# Reports what is only in A and what is only in B. A provider line is reported
# only when the other side has the key; a missing key is reported once.
compare_entries() { # entries_a, entries_b, in_a, absent_a, in_b, absent_b
  local a="$1" b="$2" in_a="$3" absent_a="$4" in_b="$5" absent_b="$6" kind key provider
  while IFS=$'\t' read -r kind key provider; do
    if [ "$kind" = K ]; then
      fail "key $key is $in_a but $absent_b"
    elif has_key "$b" "$key"; then
      fail "$key: $provider is $in_a but $absent_b"
    fi
  done < <(comm -23 <(printf '%s\n' "$a") <(printf '%s\n' "$b"))

  while IFS=$'\t' read -r kind key provider; do
    if [ "$kind" = K ]; then
      fail "key $key is $in_b but $absent_a"
    elif has_key "$a" "$key"; then
      fail "$key: $provider is $in_b but $absent_a"
    fi
  done < <(comm -13 <(printf '%s\n' "$a") <(printf '%s\n' "$b"))
}

edge_entries=$(yaml_entries "$EDGE_FILE")
ga_entries=$(yaml_entries "$GA_FILE" | awk -F'\t' '$1 == "P" { sub(/^P/, "D"); print }' | with_keys)
doc_all=$(doc_entries "$OPERATOR_DOC")
doc_keys=$(only_kind K "$doc_all")
doc_providers=$( { printf '%s\n' "$doc_keys"; only_kind P "$doc_all"; } | awk 'NF' | sort -u)
doc_defaults=$(only_kind D "$doc_all" | with_keys)

[ -n "$edge_entries" ] || fail "no keys found in $EDGE_FILE"
[ -n "$doc_keys" ] || fail "no key table rows found under '## Feature Keys and Providers' in $OPERATOR_DOC"
[ -n "$ga_entries" ] || fail "no providers found in $GA_FILE"

if [ -n "$edge_entries" ] && [ -n "$doc_keys" ]; then
  compare_entries "$edge_entries" "$doc_providers" \
    "in edge" "not in edge" "listed on the operator page" "missing on the operator page"
fi

if [ -n "$ga_entries" ]; then
  compare_entries "$ga_entries" "$doc_defaults" \
    "in the release defaults" "not in the release defaults" \
    "in the On by default column" "missing from the On by default column"
fi

if [ "$failures" -gt 0 ]; then
  echo "feature docs check failed: $failures problem(s)" >&2
  exit 1
fi
echo "feature docs check passed"
