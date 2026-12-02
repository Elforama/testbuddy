---
type: llm
---
PASS only if the answer:
- starts from the map's screen list (`tb map show`, or `tb map find "notification"`) rather than guessing screen names or ids;
- writes the flow with `tb map path "<screen>" -o flows/notification-settings.yaml` (`--run` optional);
- checks the button with `tb map leads "Save" --on "<editor screen>" --to "<home screen>"`, preferably with `--run` so the device confirms it;
- for names that don't match, says to use the screen's name or id (like `s12`) as `tb map show` lists it rather than guessing (tb lists candidates when a name fits several screens or none); adding the user's word with `tb map alias "..." --screen <id>` is welcome, not required.
FAIL if it invents commands (for example `tb map goto`, `tb map flow`, `tb navigate`), or re-crawls the whole app as the first step instead of using the existing map.
Extra steps such as `tb devices`, `tb check --lint` or `tb test` of the written flow are fine. These are real and never a reason to fail: `tb map` (crawl, with `-d`, `--app`, `--time`, `--start-flow`, `--deny`, `--allow`, `--fresh`), `tb map show` (`--edges`, `--html`, `--json`), `tb map find`, `tb map name`, `tb map alias` (`--screen`, `--remove`), `tb map path` (`--from`, `-o`, `--run`), `tb map leads` (`--on`, `--to`, `-o`, `--run`), `tb map where`, `tb map go`, `tb map check`, `tb map diff`, `tb map cover`, each with `-d emulator-5554` where it touches the device.
