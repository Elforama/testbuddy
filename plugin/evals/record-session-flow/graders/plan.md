---
type: llm
---
PASS only if the answer records the flow from an interactive tb session, in a workable order:
- `tb open -d emulator-5554 --app com.acme.shop` (a `--name` is fine), which launches the app and records `launchApp`;
- `tb look` to read the screen and its `@refs`, and `tb do` for the actions, with an assertion that proves the item was added (for example `assertVisible` of the cart badge or cart screen); reading the diff `tb do` prints for intermediate taps is fine;
- `tb save --preview <file> --json` (fixing its warnings) before `tb save <file>`;
- `tb close`, then a replay or test run of the saved flow on the device (`tb replay <file> -d emulator-5554` or `tb test <file> -d emulator-5554`).
FAIL if it invents commands tb does not have (for example `tb record`, `tb inspect`, `tb start`, `maestro studio` as the tb way), skips saving to a flow, or never replays it.
Extra checks (`tb devices`, `tb check --lint`, `tb locate`, `tb save --path`) are good, not a reason to fail. These are real and never a reason to fail: `tb devices`, `tb doctor`, `tb open` (`-d`, `--name`, `--app`, `-p`), `tb look` (`--json`), `tb do` (several steps, `--secret`), `tb locate`, `tb wait`, `tb read`, `tb log`, `tb clear`, `tb save` (`--preview`, `--json`, `--path`), `tb close`, `tb replay`, `tb test`, `tb check --lint`, `tb go`; every session command (`look`, `do`, `locate`, `save`, `close`, `log`, `clear`) takes `-d <session name or device>`.
