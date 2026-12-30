#!/usr/bin/env bash
# Diffs the current build against a reference sbx-rex on your real sandboxes.
#
#   ORACLE_BIN=/path/to/old-sbx-rex tools/difftest.sh
#
# Fixtures come from the environment, or from tools/difftest.local when that
# file exists (it is gitignored, so your checkouts stay out of the repo):
#
#   ENG=/path/to/a/checkout/with/a/sandbox     required
#   MONO=/path/to/a/second/bound/checkout      optional
#   FOREIGN=a/sandbox/name/to/test/--sandbox   optional
#
# Every case compares stdout, stderr, and the exit code, byte for byte, except
# the ls table's USED column, which moves a second between two runs.
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
[ -f "$ROOT/tools/difftest.local" ] && . "$ROOT/tools/difftest.local"

if [ -z "${ORACLE_BIN:-}" ]; then
  echo "set ORACLE_BIN to a reference sbx-rex binary (a build from before your change)" >&2
  exit 2
fi
if [ -z "${ENG:-}" ]; then
  echo "set ENG to a checkout that already has a sandbox (see the header)" >&2
  exit 2
fi

ORACLE=("$ORACLE_BIN")
GO=("${CANDIDATE_BIN:-$ROOT/sbx-rex}")
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
FAILS=0
SKIPS=0
CASES=0

CONTAINER="$(dirname "$ENG")"
UNBOUND="$TMP/unbound"
mkdir -p "$UNBOUND"
git -C "$UNBOUND" init -q .

mask() {
  if [ "$1" = "ls-table" ]; then
    awk '{ if (NR>1 && NF>1) { $NF=""; print } else print }' | sed 's/[[:space:]]*$//'
  else
    cat
  fi
}

check() {
  local name="$1" dir="$2" kind="$3"
  shift 3
  if [ "$kind" = "needs-fixture" ]; then
    SKIPS=$((SKIPS + 1))
    echo "skip  $name"
    return
  fi
  CASES=$((CASES + 1))

  ( cd "$dir" 2>/dev/null && "${ORACLE[@]}" "$@" ) >"$TMP/oracle.out" 2>"$TMP/oracle.err"
  local oracle_code=$?
  ( cd "$dir" 2>/dev/null && "${GO[@]}" "$@" ) >"$TMP/go.out" 2>"$TMP/go.err"
  local go_code=$?

  mask "$kind" <"$TMP/oracle.out" >"$TMP/oracle.masked"
  mask "$kind" <"$TMP/go.out" >"$TMP/go.masked"

  local bad=0
  if [ "$kind" != "code" ] && ! cmp -s "$TMP/oracle.masked" "$TMP/go.masked"; then bad=1; fi
  if [ "$kind" != "code" ] && ! cmp -s "$TMP/oracle.err" "$TMP/go.err"; then bad=1; fi
  if [ "$oracle_code" != "$go_code" ]; then bad=1; fi

  if [ "$bad" = 1 ]; then
    FAILS=$((FAILS + 1))
    echo "FAIL  $name   (oracle exit $oracle_code, candidate exit $go_code)"
    diff -u "$TMP/oracle.masked" "$TMP/go.masked" | sed 's/^/      stdout /'
    diff -u "$TMP/oracle.err" "$TMP/go.err" | sed 's/^/      stderr /'
  else
    echo "ok    $name"
  fi
}

need() { if [ -n "${1:-}" ]; then echo plain; else echo needs-fixture; fi; }

check "ls"                       "$ENG"     ls-table ls
check "ls json"                  "$ENG"     plain ls --json
check "which"                    "$ENG"     plain which
check "which json"               "$ENG"     plain which --json
check "up dry-run"               "$ENG"     plain up --dry-run
check "up dry-run json"          "$ENG"     plain up --dry-run --json
check "up attach none"           "$ENG"     plain up --dry-run --attach none
check "up attach here"           "$ENG"     plain up --dry-run --attach here
check "exec echo"                "$ENG"     plain exec -- echo hello
check "exec exit code"           "$ENG"     plain exec -- sh -c "exit 42"
check "exec no command"          "$ENG"     plain exec
check "unknown flag"             "$ENG"     code up --bogus

check "ls second checkout"       "${MONO:-$TMP}" "$(need "${MONO:-}")" ls
check "which second checkout"    "${MONO:-$TMP}" "$(need "${MONO:-}")" which

check "ls unbound checkout"      "$UNBOUND" ls-table ls
check "which unbound"            "$UNBOUND" plain which
check "up would create"          "$UNBOUND" plain up --dry-run --json
check "exec unbound"             "$UNBOUND" plain exec -- echo nope

check "container refusal"        "$CONTAINER" plain up --dry-run

check "which --sandbox foreign"  "$ENG" "$(need "${FOREIGN:-}")" which --sandbox "${FOREIGN:-}"
check "up --sandbox foreign"     "$ENG" "$(need "${FOREIGN:-}")" up --sandbox "${FOREIGN:-}" --dry-run

echo
echo "$CASES cases, $FAILS failed, $SKIPS skipped"
[ "$FAILS" = 0 ]
