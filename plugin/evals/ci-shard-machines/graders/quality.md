---
type: llm
focus: {source: file, path: .github/workflows/e2e.yml}
---
PASS only if the workflow splits one tb suite over 4 GitHub Actions runners correctly:
- a matrix of 4 jobs (for example `shard: [1, 2, 3, 4]`), the app built (in each job, or once in a job the matrix needs and shared as an artifact), each job starting its own emulator with a real step (for example `reactivecircus/android-emulator-runner`) and installing the APK on it only once it is running (an `adb install` inside the emulator runner's `script`, or after a step that waits for boot), before `tb test`;
- tb is installed on the runner (a release download or `go install`);
- every job runs the same `tb test flows/ -p android` (same flows, same tags) with `--shard <its index>/4`;
- each job writes a JUnit report under a name of its own (`--format junit --output report-<index>.xml` or similar) and uploads it as an artifact with a per-job name;
- jobs are not cancelled when one fails (`fail-fast: false`) or the answer otherwise keeps all reports.
FAIL if it splits the flows by hand into fixed lists or folders per job, uses `--shard-split` as the way to spread over machines (it spreads over devices on one machine), or invents options like `--shard-index`, `--total-shards` or `--split`.
`-e APP_ID=...`, `--retries`, `--json`, `--debug-output` and `--shard-split` within a job are real and fine.
