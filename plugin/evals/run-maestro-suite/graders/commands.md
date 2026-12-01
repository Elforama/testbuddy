---
type: llm
---
PASS only if the answer:
- runs the existing folder unchanged with `tb test .maestro` (no conversion of the flows needed);
- picks the platform with `-p android` and `-p ios` (or a named device), and passes the app id per platform: `-e APP_ID=com.acme.shop` for Android and `-e APP_ID=com.acme.Shop` for iOS;
- uses `--json` for machine-readable output;
- gives the exit codes: 0 passed, 1 a flow failed, 2 bad input.
FAIL if it uses the same app id on both platforms, says the flows need rewriting, or misses one of the points above.
These are real tb commands and options, so mentioning them is never a reason to fail: `tb check --lint`, `tb devices`, `tb test` with `-p`, `--device`, `-e`, `--json`, `--wait-for-device`, `--keep-animations`, `--headless`, `--include-tags`, `--exclude-tags`, `--shard-split`, `--shard-all`, `--output`, `--debug-output`, `--format`, `--config`; a flow folder's `config.yaml`. Extra advice beyond the points is fine.
