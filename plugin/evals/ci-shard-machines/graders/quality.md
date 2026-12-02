---
type: llm
focus: {source: file, path: .github/workflows/e2e.yml}
---
PASS only if the workflow splits one tb suite over 4 GitHub Actions runners correctly:
- a matrix of 4 jobs (for example `shard: [1, 2, 3, 4]`), each starting its own emulator and installing the app;
- every job runs the same `tb test flows/ -p android` (same flows, same tags) with `--shard <its index>/4`;
- each job writes a JUnit report under a name of its own (`--format junit --output report-<index>.xml` or similar) and uploads it as an artifact with a per-job name;
- jobs are not cancelled when one fails (`fail-fast: false`) or the answer otherwise keeps all reports.
FAIL if it splits the flows by hand into fixed lists or folders per job, uses `--shard-split` as the way to spread over machines (it spreads over devices on one machine), or invents options like `--shard-index`, `--total-shards` or `--split`.
`-e APP_ID=...`, `--retries`, `--json`, `--debug-output` and `--shard-split` within a job are real and fine.
