---
type: llm
---
PASS only if the answer says to save the way there as a path from the current session, with `tb save --path <name> -d rec` (any name such as checkout-step3), and to reach it later with `tb go <name>`.
It should mention at least one of: the path is an ordinary flow under `paths/<app>/<name>.yaml` ending with an `assertVisible` of the screen (edit it if a better landmark exists); `tb go` restarts the app, so unsaved work on the current screen is lost; `tb go` alone lists the paths; a path typed with `--secret` needs `-e NAME=...`; when the app changes, fix the failing step in the file rather than re-saving from a partial session.
FAIL if it proposes commands tb does not have (for example `tb bookmark`, `tb goto`, `tb path save`), or only suggests writing the flow by hand without mentioning `tb save --path` / `tb go`.
`tb map go`, `tb map path` and `tb map alias` are real tb commands too; mentioning them as an alternative is fine.
