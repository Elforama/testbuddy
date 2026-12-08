#!/bin/sh
set -eu
cd "$(dirname "$0")"
git ls-files --cached --others --exclude-standard -- . ':!CoreTests' ':!TBFixture' ':!Package.swift' ':!source-hash.sh' ':!.gitignore' |
  LC_ALL=C sort -u |
  while IFS= read -r f; do
    if [ -f "$f" ]; then shasum -a 256 "$f"; fi
  done |
  shasum -a 256 | cut -d ' ' -f 1
