---
type: llm
---
PASS only if the answer gives a workable order of real tb commands:
- a crawl like `tb map -d <simulator> --app com.acme.notes --start-flow flows/login.yaml` (a budget such as `--time` is welcome, not required);
- then finding the screen by name (`tb map show` or `tb map find "notification"`), optionally with `tb map alias` or the screen's id;
- then reaching it: `tb map go "<screen>"` and/or `tb map path "<screen>" -o <flow>.yaml` (optionally --run);
and it addresses safety: the crawl does not tap delete/send/pay-like labels by default; if it passes `--deny`, it says or shows that the pattern replaces the built-in list, so the pattern keeps words like delete, remove, send and pay (FAIL if its `--deny` pattern drops them); it suggests a test account or reviewing what was held back.
FAIL if it uses commands that do not exist in tb (for example `tb crawl`, `tb map --login`, `tb map goto`), or ignores the staging-account risk.
These are real and never a reason to fail: `tb devices`, `tb doctor`, `tb open`, `tb map` with `-d`, `--app`, `--time`, `--max-depth`, `--max-screens`, `--max-actions`, `--start-flow`, `--clear-state`, `--inputs` (a file or `auto`), `--deny`, `--allow`, `--shots`, `--fresh`, `--map`; and `tb map show` (`--edges`, `--html`, `--json`), `find`, `name`, `alias` (`--screen`, `--remove`), `path` (`--from`, `-o`, `--run`), `leads` (`--on`, `--to`, `-o`, `--run`), `where`, `go`, `check`, `diff`, `cover`. Extra advice beyond the points is fine.
