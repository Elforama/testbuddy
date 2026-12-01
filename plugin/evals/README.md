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

## Run them

From the repository root:

```bash
claude plugin eval plugin --runs 3 -j 6 --model sonnet --judge-model sonnet --trust-plugin --no-publish --allow-tools Write Edit
```

- Each case also runs without the plugin, so the report shows how much the skill adds (`delta`).
- Use `--judge-model sonnet`: the default judge (Haiku) fails correct flows at random.
- One case: `--case plan-app-map`. Results and `report.html` go to `plugin/evals/results/` (ignored by git).
- A full run of 3 runs per case costs about $2.30 and takes under 2 minutes.

## Why no case runs `tb`

A case that allows Bash runs in Claude Code's sandbox, which refuses to start on a Mac where
`~/.docker` holds symbolic links (Docker Desktop installs some). The cases use file tools only,
and the graders check what was written.
