---
type: llm
---
PASS only if the answer uses `tb a11y`, which reads the app's source without a device: `tb a11y Sources/Settings` and/or `tb a11y --changed` (only lines added on the branch, against `--base`, default main).
It should say what to do with the findings: give each flagged element a stable selector (in SwiftUI an `.accessibilityIdentifier(...)`), then run the check again; `tb a11y --fix`, `tb-a11y-ignore` comments and exit codes are welcome, not required.
FAIL if it says this needs a running app or device as the way to check, or invents commands such as `tb lint-ui`, `tb audit` or `tb a11y --device`.
`--format text|json|github`, `--rules` and `--fail-on warning` are real options.
