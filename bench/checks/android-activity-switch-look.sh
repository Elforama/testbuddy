#!/bin/bash
set -u
cd "$(dirname "$0")/../.."
TB=${TB:-bin/tb}
DEV=${1:?usage: bench/checks/android-activity-switch-look.sh <android serial>}
failed=0
pass() { echo "ok    $*"; }
fail() { echo "FAIL  $*"; failed=1; }
finish() { "$TB" close -d "$DEV" >/dev/null 2>&1; exit $failed; }

"$TB" open -d "$DEV" --app dev.testbuddy.bench >/dev/null || { fail "tb open"; finish; }
"$TB" do -d "$DEV" 'launchApp: {clearState: true}' >/dev/null || { fail "launching the bench app"; finish; }

for scenario in controls permissions overlays navigation lists controls permissions overlays; do
  "$TB" do -d "$DEV" "scrollUntilVisible: {element: {id: scenario_$scenario}}" >/dev/null ||
    { fail "$scenario: scrolling to scenario_$scenario"; continue; }
  did=$("$TB" do -d "$DEV" "tapOn: {id: scenario_$scenario}")
  look=$("$TB" look -d "$DEV")
  if grep -qF 'Button "Back" #back' <<<"$did" && ! grep -q ' 0 elements$' <<<"$did"; then
    pass "$scenario: tb do reports the new screen"
  else
    fail "$scenario: tb do reported no new screen after the tap: $(grep -m1 -E '^android |^- ' <<<"$did")"
  fi
  first=$(head -n 1 <<<"$look")
  if grep -q 'dev.testbuddy.bench' <<<"$first" && grep -qF 'Button "Back" #back' <<<"$look"; then
    pass "$scenario: tb look straight after lists the new screen"
  else
    fail "$scenario: tb look straight after: $first"
  fi
  "$TB" do -d "$DEV" 'launchApp: {clearState: true}' >/dev/null || { fail "relaunching the bench app"; finish; }
done

finish
