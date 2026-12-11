#!/bin/bash
set -u
cd "$(dirname "$0")/../.."
TB=${TB:-bin/tb}
DEV=${1:?usage: bench/checks/android-look-keyboard-up.sh <android serial>}
failed=0
pass() { echo "ok    $*"; }
fail() { echo "FAIL  $*"; failed=1; }
finish() { "$TB" close -d "$DEV" >/dev/null 2>&1; exit $failed; }

"$TB" open -d "$DEV" --app dev.testbuddy.bench >/dev/null || { fail "tb open"; finish; }
"$TB" do -d "$DEV" \
  'launchApp: {clearState: true}' \
  'scrollUntilVisible: {element: {id: scenario_controls}}' \
  'tapOn: {id: scenario_controls}' \
  'scrollUntilVisible: {element: {id: field_name}, centerElement: true}' \
  'tapOn: {id: field_name}' >/dev/null ||
  { fail "focusing field_name on the Controls scenario"; finish; }

look=""
for _ in 1 2 3 4 5 6 7 8 9 10; do
  look=$("$TB" look -d "$DEV")
  tail -n 1 <<<"$look" | grep -qx 'Keyboard' && break
  "$TB" do -d "$DEV" 'waitForAnimationToEnd: {timeout: 500}' >/dev/null 2>&1
done

if tail -n 1 <<<"$look" | grep -qx 'Keyboard'; then
  pass "tb look: keyboard is up"
else
  fail "tb look: no keyboard line, got: $(tail -n 1 <<<"$look")"
fi
for want in 'Button "Back" #back' 'Text "Controls"' 'Field #field_name'; do
  if grep -qF "$want" <<<"$look"; then
    pass "tb look: $want listed with the keyboard up"
  else
    fail "tb look: $want missing with the keyboard up, got: $(head -n 1 <<<"$look")"
  fi
done

finish
