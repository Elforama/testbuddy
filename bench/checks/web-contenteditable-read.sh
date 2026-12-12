#!/bin/bash
set -u
cd "$(dirname "$0")/../.."
TB=${TB:-bin/tb}
BASE=${1:?usage: bench/checks/web-contenteditable-read.sh <bench web URL>}
DEV=web
failed=0
pass() { echo "ok    $*"; }
fail() { echo "FAIL  $*"; failed=1; }
finish() { "$TB" close -d "$DEV" >/dev/null 2>&1; exit $failed; }

"$TB" open -d "$DEV" --headless --app "${BASE%/}/editable.html" >/dev/null || { fail "tb open"; finish; }
"$TB" do -d "$DEV" 'assertVisible: {id: editable_title}' >/dev/null || { fail "opening editable.html"; finish; }

check() {
  local query=$1 want=$2 shown=$3 out
  out=$("$TB" read -d "$DEV" "$query" 2>&1)
  if [ "$out" = "ok \"$query\" = $shown" ]; then
    pass "tb read $query: $out"
  else
    fail "tb read $query: want ok \"$query\" = $shown, got: $out"
  fi
  if out=$("$TB" read -d "$DEV" "$query" --equals "$want" 2>&1); then
    pass "tb read $query --equals"
  else
    fail "tb read $query --equals: $out"
  fi
}

check '#editable_note' 'Buy milk' '"Buy milk"'
check '#editable_list' $'First line\nSecond line' '"First line\nSecond line"'
check '#editable_mention' 'Thanks @Sam for this' '"Thanks @Sam for this"'
check '#editable_letter' $'Dear Sam\n\nThanks' '"Dear Sam\n\nThanks"'

finish
