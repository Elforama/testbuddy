# Evals for the tb skill

Each folder is one case for `claude plugin eval`: `prompt.md` is the task, `graders/` say what
a good answer does. None of them use a device, so they are safe to run anywhere.

| Case | Checks that the skill leads to |
|---|---|
| `write-login-flow` | a flow with id selectors, `${VAR}` inputs, a final assertion and no sleeps |
| `fix-fragile-flow` | a flaky flow rewritten without index or point taps, retries or blind waits, asserting each step |
| `diagnose-cover-failure` | reading "is under BottomSheet" as an open sheet to close in the flow, not a wait |
| `plan-app-map` | real `tb map` commands in order, signing in with `--start-flow`, and the deny list on a shared account |
| `run-maestro-suite` | `tb test .maestro -p ... -e APP_ID=... --json` per platform, and the exit codes |
| `unrelated-task` | the skill staying out of a task with no UI testing |
| `record-session-flow` | exploring with `tb open`/`look`/`do`, `tb save --preview` then `save`, and a replay |
| `save-path-go` | `tb save --path` on the current screen and `tb go` to come back |
| `map-work-by-name` | `tb map show`, `map path -o`, `map leads --run` on a mapped app, and aliases for names that don't match |
| `multi-device-flow` | one flow with iOS and Android roles, handing a code over with `signal` / `waitForSignal` |
| `web-flow` | a `url:` flow and `-p web --headless` |
| `cross-platform-flow` | one flow for iOS and Android: `${APP_ID}`, platform `when` blocks, `-e APP_ID` per platform |
| `ci-shard-machines` | a GitHub Actions matrix with `--shard I/4` and a JUnit report per runner |
| `device-in-use` | a device held by an open session: `tb close`, not restarting anything |
| `record-pr-video` | `--record --annotate` for a video a reviewer can follow |
| `a11y-check` | `tb a11y` (and `--changed`) on new app code, with no device |
| `setup-no-devices` | booted simulators only (no physical iPhones), a running emulator, `tb doctor` |

## Run them

From the repository root:

```bash
claude plugin eval plugin --runs 3 -j 6 --model sonnet --judge-model sonnet --trust-plugin --no-publish --allow-tools Write Edit
```

- Each case also runs without the plugin, so the report shows how much the skill adds (`delta`).
- Use `--judge-model sonnet`: the default judge (Haiku) fails correct flows at random.
- One case: `--case plan-app-map`. Results and `report.html` go to `plugin/evals/results/` (ignored by git).
- A full run of 3 runs per case costs about $6.60 and takes about 4.5 minutes.

## Why no case runs `tb`

A case that allows Bash runs in Claude Code's sandbox, which refuses to start on a Mac where
`~/.docker` holds symbolic links (Docker Desktop installs some). The cases use file tools only,
and the graders check what was written.
