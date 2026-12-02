---
type: llm
---
PASS only if the answer gives a workable order of real tb commands:
- a crawl like `tb map -d <simulator> --app com.acme.notes --start-flow flows/login.yaml` (a budget such as `--time` is welcome, not required);
- then finding the screen by name (`tb map show` or `tb map find "notification"`), optionally with `tb map alias` or the screen's id;
- then reaching it: `tb map go "<screen>"` and/or `tb map path "<screen>" -o <flow>.yaml` (optionally --run);
and it addresses safety: the crawl does not tap delete/send/pay-like labels by default; if it passes `--deny`, its pattern keeps words like delete, remove, send and pay, or it says the pattern must repeat the built-in words (FAIL only if its pattern visibly drops them without saying so; a placeholder that says to include them is fine); it suggests a test account or reviewing what was held back.
FAIL if it uses commands that do not exist in tb (for example `tb crawl`, `tb map --login`, `tb map goto`), or ignores the staging-account risk.
Extra preparation such as `tb devices`, `tb check --lint flows/login.yaml` or a trial `tb test` of the login flow is good, never a reason to fail. These are real and never a reason to fail: `tb devices`, `tb doctor`, `tb open`, `tb map` with `-d`, `--app`, `--time`, `--max-depth`, `--max-screens`, `--max-actions`, `--start-flow`, `--clear-state`, `--inputs` (a file or `auto`), `--deny`, `--allow`, `--shots`, `--fresh`, `--map`; and `tb map show` (`--edges`, `--html`, `--json`), `tb map find`, `tb map name`, `tb map alias` (`--screen`, `--remove`), `tb map path` (`--from`, `-o`, `--run`), `tb map leads` (`--on`, `--to`, `-o`, `--run`), `tb map where`, `tb map go`, `tb map check`, `tb map diff`, `tb map cover`. Extra advice beyond the points is fine.
