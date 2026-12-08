#!/bin/sh
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

asset=internal/driver/ios/assets/tb-ios-agent.tar.gz
stamp=internal/driver/ios/assets/tb-ios-agent.source
rebuild="rebuild it with agents/ios/build.sh on a Mac (or take the ios-agent artifact of this commit's CI run) and commit both $asset and $stamp"

if [ ! -f "$stamp" ]; then
  echo "::error title=Stale iOS agent::$stamp is missing: $rebuild"
  exit 1
fi
want_source=$(sed -n 's/^source //p' "$stamp")
want_agent=$(sed -n 's/^agent //p' "$stamp")
source=$(agents/ios/source-hash.sh)
agent=$(shasum -a 256 "$asset" | cut -d ' ' -f 1)

status=0
if [ "$agent" != "$want_agent" ]; then
  echo "::error title=Stale iOS agent::$asset is not the bundle $stamp was written for (sha256 $agent, stamped $want_agent): $rebuild"
  status=1
fi
if [ "$source" != "$want_source" ]; then
  echo "::error title=Stale iOS agent::agents/ios changed since $asset was built (source $source, built from $want_source): $rebuild"
  status=1
fi
if [ "$status" = 0 ]; then
  echo "$asset was built from agents/ios as it is (source $source)"
fi
exit "$status"
