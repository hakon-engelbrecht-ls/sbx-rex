#!/usr/bin/env bash
# Diffs the current build against a reference sbx-rex on the real host.
# ORACLE_BIN points at the reference; CANDIDATE_BIN overrides the build under test.
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if [ -z "${ORACLE_BIN:-}" ]; then
  echo "set ORACLE_BIN to a reference sbx-rex binary (a build from before your change)" >&2
  exit 2
fi
ORACLE=("$ORACLE_BIN")
GO=("${CANDIDATE_BIN:-$ROOT/sbx-rex}")
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
FAILS=0
CASES=0

# The USED column is the only thing allowed to move between two runs a second
# apart. Everything else, including JSON, compares byte for byte.
mask() {
  case "$1" in
    ls-table) awk '{ if (NR>1 && NF>1) { $NF=""; print } else print }' | sed 's/[[:space:]]*$//' ;;
    *)        cat ;;
  esac
}

check() {
  local name="$1" dir="$2" kind="$3"
  shift 3
  CASES=$((CASES + 1))

  ( cd "$dir" 2>/dev/null && "${ORACLE[@]}" "$@" ) >"$TMP/py.out" 2>"$TMP/py.err"
  local py_code=$?

  ( cd "$dir" 2>/dev/null && "${GO[@]}" "$@" ) >"$TMP/go.out" 2>"$TMP/go.err"
  local go_code=$?

  mask "$kind" <"$TMP/py.out" >"$TMP/py.masked"
  mask "$kind" <"$TMP/go.out" >"$TMP/go.masked"

  local bad=0
  if [ "$kind" != "code" ] && ! cmp -s "$TMP/py.masked" "$TMP/go.masked"; then bad=1; fi
  if [ "$kind" != "code" ] && ! cmp -s "$TMP/py.err" "$TMP/go.err"; then bad=1; fi
  if [ "$py_code" != "$go_code" ]; then bad=1; fi

  if [ "$bad" = 1 ]; then
    FAILS=$((FAILS + 1))
    echo "FAIL  $name   (py exit $py_code, go exit $go_code)"
    diff -u "$TMP/py.masked" "$TMP/go.masked" | sed 's/^/      stdout /'
    diff -u "$TMP/py.err" "$TMP/go.err" | sed 's/^/      stderr /'
  else
    echo "ok    $name"
  fi
}

ABV=/Users/hakon/Workspace/abv
ENG=$ABV/abv-erechnung-eingang
MONO=$ABV/abv-monorepo
OPA=$ABV/abv-op-ausgleich
KLAUS=/Users/hakon/Workspace/tools/klaus-in-a-box

check "ls"                        "$ENG"  ls-table ls
check "ls monorepo"               "$MONO" ls-table ls
check "ls unbound checkout"       "$OPA"  ls-table ls
check "ls container dir"          "$ABV"  ls-table ls
check "ls json"                   "$ENG"  plain ls --json
check "which bound"               "$ENG"  plain which
check "which unbound"             "$OPA"  plain which
check "which json"                "$ENG"  plain which --json
check "which sandbox"             "$ENG"  plain which --sandbox erechnung-eingang
check "which sandbox foreign"     "$ENG"  plain which --sandbox abv-sandbox
check "up dry-run"                "$ENG"  plain up --dry-run
check "up dry-run json"           "$ENG"  plain up --dry-run --json
check "up dry-run would create"   "$OPA"  plain up --dry-run --json
check "up dry-run klaus"          "$KLAUS" plain up --dry-run --json
check "up dry-run container"      "$ABV"  plain up --dry-run
check "up dry-run attach none"    "$ENG"  plain up --dry-run --attach none
check "up dry-run attach here"    "$ENG"  plain up --dry-run --attach here
check "exec echo"                 "$ENG"  plain exec -- echo hello
check "exec exit code"            "$ENG"  plain exec -- sh -c "exit 42"
check "exec unbound"              "$OPA"  plain exec -- echo nope
check "exec no command"           "$ENG"  plain exec
check "up sandbox foreign"        "$ENG"  plain up --sandbox abv-sandbox --dry-run
check "unknown flag"              "$ENG"  code up --bogus

echo
echo "$CASES cases, $FAILS failed"
[ "$FAILS" = 0 ]
