# tb command reference

Exit status for every command: **0** ok, **1** a command or flow failed, **2** bad input.
`-d` takes a session name (from `tb open --name`), a serial/UDID or a device name, and defaults
to `TB_DEVICE`; for the session commands (`look`, `do`, ...) it is optional with one device
connected, and with several tb asks which. A flag's
value is checked before anything runs: a number flag takes a number, an on/off flag given a
value takes `true` or `false` (`--json=false`), and anything else is bad input.
`tb test` and `tb open` need the platform, `-p android|ios|web`, unless a device is named (`-d`,
`--device`, `TB_DEVICE`) or the flows name it (`url:` for the web, `devices:` roles; for `tb open`,
an `--app` URL); tb does not pick one for you. A `TB_DEVICE` that names neither a connected device
nor an open session does not count.

## Run tests

`tb test <flow files or folders> [options]`

With no phone running and a flow that needs one, `tb test` starts one of the platform asked
for: with `-p android` the first Android emulator (AVD) it finds, with `-p ios` (on a Mac) a
shut-down iPhone simulator of the newest iOS, without its window. It says which on stderr, waits for the boot, and leaves the device running.
Not with `--device`, shards, a multi-device flow, or on CI (`CI` / `TB_CI` set).

| Option | Meaning |
|---|---|
| `-e, --env KEY=VALUE` | Set a variable (repeatable). A flow's own `env:` is applied after it, so write overridable defaults there as `KEY: ${KEY \|\| 'default'}`. |
| `-p, --platform android\|ios\|web` | The platform to run on: required unless a device is named (`--device`, a connected `TB_DEVICE` or a session's name) or every flow names its platform (`url:`, `devices:` roles). |
| `--device a,b` (alias `--udid`) | Devices to use (serial, UDID or name). |
| `--device role=DEVICE` | Pin a multi-device flow's role (repeatable): `--device alice="iPhone 17"`. |
| `--config FILE` | Workspace config (default: `config.yaml` in the folder). |
| `--include-tags a,b` / `--exclude-tags a,b` | Filter flows by `tags:`. |
| `--shard-split N` | Spread flows over N devices (a work queue). |
| `--shard-all N` | Run every flow on each of N devices. |
| `--shard I/N` | CI: run only this machine's share of the flows, the Ith of N (e.g. `--shard 2/4` on the second of four machines). The split is fixed before the run, not a shared queue: machines do not talk to each other, and a slow share is not rebalanced. Every machine must be given the same flow arguments, tags and N, or shares overlap or miss flows. Tags filter first; flows are dealt in file order to the share with the fewest so far; `executionOrder` flows stay together on share 1 (so a long ordered group makes share 1 longer), and `continueOnFailure: false` stops only that share. A share with no flows (fewer flows than N) prints a note, writes an empty `--format` report and exits 0. Combine with `--shard-split` to use several devices on each machine; give each machine its own `--output`. |
| `--format junit\|html\|html-detailed\|noop` | Report format. |
| `--output FILE` | Report path (default `report.xml` / `report.html`). |
| `--test-suite-name NAME` | JUnit suite name. |
| `--debug-output DIR` | Where each flow's `log.txt` (what tb did, step by step) and its failure files (screenshot, screen listing, hierarchy, steps) go: a folder per flow, named after it (flows of a run that share a name add their directory, like `smoke-login`). |
| `--flatten-debug-output` | Write debug files straight into `--debug-output`. |
| `--retries N` | Re-run a failed flow up to N times (on another device if one is free). |
| `--from N` | One flow, on a phone (not the web): start at its Nth step, on the screen the device is on now; `onFlowStart` and the steps before N do not run (the console and reports show them as skipped, so step numbers match the file). A failed run says the step to pass (`failed at step 12: to run this flow from there, pass --from 12`). |
| `--wait-for-device TIME` | A device another tb holds (another run, an open session): wait up to TIME (`5m`, `90s`) for it instead of failing at once. |
| `--keep-animations` | Do not turn Android animations off during the run. |
| `--keep-agents` | Leave tb's agent running on each device after the run: the next run's setup drops from about 0.8 s to 0.35 s on Android and from about 5.6 s to 0.2 s on iOS, but other test tools cannot use the device until `tb release`. |
| `--headless` | Web: Chrome without a window. |
| `--screen-size WxH` | Web: browser window size (default 1280x800), each side from 200 to 10000 pixels. Chrome on macOS makes a window at least 500 wide; the flow's `log.txt` says so when the page came out wider than asked. |
| `--json` | Print a JSON summary: `passed`, `failed`, `skipped` and `flows`, each with `name`, `file`, `device`, `status` (`SUCCESS`, `ERROR`, `SKIPPED`), `seconds`, `error` (the message; for a skipped flow, why it did not run), `debugDir` (a failed flow's artifacts, `screen.txt` among them), `timeline` and `videos` (with `--timeline` / `--record`). The failure's screen listing goes to stderr and `screen.txt`, not the JSON. |
| `--record` | Record each flow's screen from start to finish: `recording.mp4` in its debug folder, in the JSON summary (`videos`), the HTML report (a player), JUnit (`video` property, `[[ATTACHMENT\|path]]` in system-out) and the timeline ("▶ Video" per step). Web needs `ffmpeg`. A device that cannot record does not fail the flow. |
| `--annotate[=TIME]` | With `--record`, for a video a person will watch (one to attach to a PR). A step that taps or swipes is held until two seconds have passed since its touch, so its result shows under its own caption; another step that acts on the app (input, launch, ...) and took less than two seconds is held until it has lasted two seconds, and a longer one is not lengthened. `--annotate=TIME` (or `--annotate TIME`) sets that time (default `2s`; `0.5s`, `3s`, seconds: `1`; up to a minute; `0` for no holds). The video then gets a ring where each tap, double tap and long press landed, moving along each swipe over a line with an arrow from where the swipe, scroll or drag began to where it ended, and a band added below the recording that names the step that ran (also written beside it as `recording.srt`), so the text never covers the app. tb draws them and `ffmpeg` (on PATH, or `TB_FFMPEG`) places them, at a steady 30 frames a second, on every platform; without ffmpeg the video is kept as recorded and the log says why. tb times them from when the device says its video began, then checks them against the video: when the touches line up with the picture's changes only shifted (over 150 ms), it moves them and logs the shift. Not for ordinary test runs. `tb replay --annotate` too. |
| `--events-port N` | With `--annotate`: while the run lasts, tb takes events for the videos at `POST http://127.0.0.1:N/event` (default 7357; `0` for none). Each event sent while a flow records shows in the video's event log, a band below the step's text: one row per event with its time, the newest highlighted, each up for 2 s. A burst gets a row per event, as many as the run's busiest moment needs (up to 6); a bigger burst holds the video's frame ("paused for events") until each event has been up a second, so none goes by unread (the video then runs longer; the rows keep the real times). Events near the end hold the last frame ("paused for events") until each has been up its 2 s. tb stamps each event as it arrives, by the clock it times the captions by, so the sender needs no clock. An event sent after its flow began but before the video started (an app logging on launch), or between two flows on a device (up to 30 s), shows at the video's first frame with its time before 0; when the run ends, tb says how many events are in no video. Send from a script with `tb mark TEXT` (or `tb mark -`, a line an event), or from the app's debug build: a text body (a line an event) or JSON (`"text"`; a list of events; or a tracking call as it is, `{"event": "purchase", "properties": {...}}`). `"device"` (or `?device=`) names the device it is for (serial, name or role); one that names none is for every device recording. An Android device reaches it on its own `localhost` (tb sets up `adb reverse`), a simulator and a web page (CORS allowed) on the computer's; the URL is also in `$TB_EVENTS_URL` and in the flows' `${TB_EVENTS_URL}` (to hand to the app in `launchApp` arguments). Text in scripts the built-in font lacks (CJK, Arabic, Hebrew, symbols) is drawn with a font of the computer's that has it, or as `[U+8D2D]` if none does (emoji usually: colour emoji fonts have no outlines); control characters and colour codes are left out. The events are written beside the video as `recording.events.json`; a held video has no sound. An Android debug build must allow cleartext HTTP to `127.0.0.1`; a physical iPhone cannot reach it; `curl` needs `--data-binary` for a text body of several lines. `-e TB_EVENTS_URL=...` gives the flows another URL. A port another run holds: the run goes on without events. Without `--annotate`, `--events-port` is refused. |
| `--timeline` | Also write `timeline.html` in each flow's debug folder: every step with the screen before and after it, taps and swipes drawn where they went, errors and trace lines. Slower (a screenshot per step). The JSON summary gives its path as `timeline`. |
| `--quiet` | Print only failures and the summary. |

`tb check <flows or folders...>` parses flows (and the sub-flows they run) without a device; a
folder is searched the same way as `tb test` (the `flows` globs of its `config.yaml`, top level
by default; hidden folders and YAML files that are not flows skipped). No arguments, a missing
path or a folder with no flows exits 2. `--lint` also lists
fragile steps under each flow (`  ! :7 coordinate_tap: …`): `coordinate_tap`,
`coordinate_swipe`, `indexed_selector`, `regex_text` (text such as `"Sign in?"` read as a
regex that matches more than written; escape it `'Sign in\?'`), `optional_assertion`,
`missing_assertion`, `unknown_header_key` (a header key neither tb nor Maestro reads, such as
`tgas:`, with the known key it is closest to), `duplicate_key` (a key written twice in one
map; YAML keeps the last). Warnings fail only with `--fail-on warning`; `--json` gives
`{files: [{file, ok, error, notes, warnings}], errors, warnings}`.

`tb a11y [paths...]` reads app source (no device) and lists elements tb cannot detect or tap,
grouped by file, one per line: `:line Kind "label" #id ✗ check-name`. Each check that failed
is explained once at the end (`✗ check-name: problem. Fix: …`). With nothing wrong it prints
`ok: N files checked, …`. `✗` fails (exit 1), `!` is a likely problem (fails only with `--fail-on warning`).
Options: `--changed` (only lines added since `--base`, default the merge base with main),
`--format text|json|github`, `--rules`. Silence a line with a `tb-a11y-ignore[: rule-id]`
comment on it or the line before. `--fix` adds the missing selector in place (`android:id`,
React Native `testID`, web `data-testid`, Compose `testTag` once `testTagsAsResourceId` is
set), named after what the element does and unique in its file; `--dry-run` shows the edits
without writing. Flutter labels, warnings and elements a loop repeats (`.map()`, `v-for`,
`{#each}`, Compose `items { }`/`forEach`/`for`: they need a per-item id) are left for a
person (`left FILE:LINE …: why`).

A folder run uses the folder's `config.yaml` (flows globs, include/exclude tags,
execution order); see [flows.md](flows.md#workspaces).

### A video for a pull request

```bash
tb test flows/checkout.yaml -d emulator-5554 --record --annotate --debug-output pr-video
```

The video is `pr-video/<run timestamp>/<flow name>/recording.mp4` (also under `videos` in `--json`). Use both
options together: `--annotate` without `--record` is refused (exit 2). `--annotate` holds each
tap's result on screen about a second, draws a ring where each touch landed and names each step
in a band below the app; it needs `ffmpeg` on PATH (without it the plain recording is kept and
the log says why). `tb replay FLOW -d DEVICE --record --annotate` does the same for one flow.
Not for ordinary runs: the holds make the flow slower.

### On CI

Split a suite over machines with a job per share. Each job needs its own device: start the
emulator (or boot the simulator) first, install the app on it, then run its share. A GitHub
Actions example for Android:

```yaml
jobs:
  e2e:
    runs-on: ubuntu-latest
    strategy:
      fail-fast: false
      matrix:
        shard: [1, 2, 3, 4]
    steps:
      - uses: actions/checkout@v4
      - name: Install tb
        run: |
          curl -fsSL https://github.com/Elforama/testbuddy/releases/latest/download/tb_linux_amd64.tar.gz | tar -xz
          sudo mv tb_linux_amd64/tb /usr/local/bin/
      - name: Enable KVM
        run: |
          echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm4all.rules
          sudo udevadm control --reload-rules && sudo udevadm trigger --name-match=kvm
      - name: Build the app
        run: ./gradlew assembleDebug
      - name: Run this job's share on an emulator
        uses: reactivecircus/android-emulator-runner@v2
        with:
          api-level: 34
          arch: x86_64
          script: |
            adb install -r app/build/outputs/apk/debug/app-debug.apk
            tb test flows/ -p android --shard ${{ matrix.shard }}/4 --format junit --output report-${{ matrix.shard }}.xml --debug-output debug-${{ matrix.shard }}
      - uses: actions/upload-artifact@v4
        if: ${{ !cancelled() }}
        with:
          name: e2e-${{ matrix.shard }}
          path: |
            report-${{ matrix.shard }}.xml
            debug-${{ matrix.shard }}
```

- Every job runs the same flows with the same tags and the same N; only I differs.
- The emulator starts before anything is installed: the install and the run go in the step
  that has the device (here the emulator runner's `script`).
- `fail-fast: false` keeps the other jobs running when one fails, and `!cancelled()` uploads
  a failed job's report and debug files too.
- A job whose share is empty passes and still writes its (empty) report.
- `--shard-split N` inside a job spreads its share over N devices on that machine.

## Drive a device

| Command | What it does |
|---|---|
| `tb devices` | List Android devices, iOS simulators and Chrome, and who has each phone or simulator: `session: NAME` or `connected` (this daemon's), `closing` (this daemon's, its connection dropped), `in use: tb test flows/ (pid …)` (another tb process: a run, another `TB_HOME`'s session), or `free`. `--json` has `session`, `closing`, `in_use` (the holder) and `free` (left out where tb cannot tell: browsers, `TB_NO_DEVICE_LOCK=1`). |
| `tb open -p PLATFORM \| -d DEVICE [--name alice] --app ID` | Connect, optionally name the device, and launch the app (web: load the URL) as a `launchApp` step does: a running app is stopped and started again, its data kept. The reply is `connected ...`, then what `tb do launchApp` prints: `ok Launch app ...` and the screen. The launch is the first recorded step. Every `tb open --app` launches, also on a session that is already open. When the launch fails the session stays open, the reply says why, and the exit status is 1. To reset app data: `tb do 'launchApp: {clearState: true}'`, which records a second launch (`tb clear` before it keeps the saved flow to one). `--app` with another app on a session that has recorded steps records that launch with its app (`- launchApp: {appId: B}`, for the web `{url: ...}`), and the saved flow keeps the first app in its header. A launch that fails leaves the session's app as it was. |
| `tb open -p PLATFORM \| -d DEVICE [--name alice]` | Without `--app`: attach to the device as it is. Nothing is launched or recorded, and the reply says what is in front (`in front: <app id or page URL>`). |
| `tb look [-d alice] [--shot] [--all] [--json] [--scale 0.5]` | The screen, one line per element, laid out (see below). `--shot` adds a screenshot path; `--all` appends every raw node; `--json` the same listing as JSON. |
| `tb do [-d alice] [-e K=V] [--json] '<command>' ...` | Run flow steps (refs allowed); prints `ok`/`FAILED` with timing per step, then what changed. `--json`: `exit`, `steps` (`description`, `status`, `duration_ms`, `error`, and on the failed step a `reason`), and on failure the `screen`, the `query` that matched nothing (the selector's text, or its id when it has no text) the `similar` elements, `crash` (when the app crashed) and `log` (the app's last error lines). |
| `tb do - < steps.yaml` | Steps from stdin. |
| `tb do --secret NAME[=value] 'inputText: ${NAME}'` | Type a password or one-time code without tb showing or keeping it (repeatable). `--secret NAME` reads the value from the environment, which keeps it out of shell history; `--secret NAME=value` gives it inline. NAME is a plain variable name; the value needs at least 6 characters (a shorter one is refused: hiding it would blank unrelated text). Use it as `${NAME}`, like an `-e` variable; it stays defined, and hidden, until the session closes. Every value given in the session prints as `•••` wherever that session would show it (also where a listing cut it short: `•••…`): step errors and hints, `--json`, the screen diff, `tb look`, `tb locate`, `tb watch`. `tb log` and `tb save` write `${NAME}`, and `tb save` (and `--preview`, as the `secret_variables` warning) names the variables to pass on replay: `tb replay f.yaml -d DEVICE -e NAME=...`. Screenshots and `tb hierarchy` (which reads the device outside the session) are not masked. In `tb test` and `tb replay` a secret is an ordinary `-e` variable. |
| `tb wait [-d alice] <text> [--gone] [--timeout ms]` | Wait (on device events) until text appears, or with `--gone` disappears. |
| `tb locate [-d alice] [--json] <text, @ref or {selector}>` | Every element a selector matches on the current screen and the one a tap would pick (`chosen`): check a selector is unambiguous before saving it. |
| `tb read [-d alice] <label> [--equals VALUE] [--json]` | The value the screen shows for a label, touching nothing: `ok "Dark theme" = "off"`. It answers only when it is sure. In this order, for an element whose label is the query: on/off for a switch or checkbox; the text in a field with that label or hint; a slider's or progress bar's reading; a control inside the label; on the label's row, the control right of it, or the one other text when the row holds just the two (inside the row's container when the screen has one); a field, slider or unlabelled switch directly under it. Then, for a text that starts with the query and a separator (`:`, `=`, `-`, `,`), the rest of it (`Total: €24.99` gives `€24.99`). A value taken from beside the label says so: `ok "Total" = "€24.99" (text to its right)`. Never a value: plain text under the label, a button, link, heading or another label's switch, a column header's neighbour, the rest of a sentence that merely contains the query. `'#id'` reads the element with that id (a web field that has text no longer shows its placeholder). With no value at first, it waits for the screen to settle and reads once more. Exit 1 when the label is not on screen (with the `similar:` elements a failed `tb do` lists), when it is there `but tb cannot tell its value: use tb look`, or when the value differs from `--equals` (`"Total" shows "€24.99", not "€20.00"`). When several elements match the query the line says how many. `--json`: `exit`, `query`, `label`, `value`, `from` (`switch`, `field`, `value`, `inside`, `right`, `below`, `label`, `id`), `of` (the kind of the element beside the label), `matches`, `error`, `similar`. Not recorded for `tb save`. |
| `tb collect [-d alice] [--direction down\|up] [--rows N] [--max-scrolls N] [--json]` | Scroll the screen's main scroll area (the largest vertical one) a page at a time and print every row it passed, once, in list order, without `@refs` (a row that scrolled away has none to tap), then the screen as it is now, with refs. A row is a line of the listing: elements side by side are one row. The first line names the area (`#id`, or `the scrollable column`, and `the largest of 2 scroll areas` when there are several) and says why it stopped: `collected 22 rows of #feed in 5 scrolls: the page stopped changing` (two drags in a row changed no row: the end of the list as far as tb can tell, and the two count as scrolls), `reached --rows` (default 100) or `stopped at --max-scrolls` (default 30, at most 200). On a screen with no scroll area it drags nothing: `in 0 scrolls: no scroll area on this screen`. Pages are lined up by the text of their rows: a row cut at a page edge is taken once and whole, rows with the same text stay separate rows, a pinned section header is not repeated, and a loading row at the end of a page is dropped when the next page no longer has it. A run of identical rows longer than what two pages share is counted short, and when a page cannot be lined up with the one before, the first line says `rows may be missing or repeated`. `--json`: `rows`, `scrolls`, `stopped` (`end`, `rows`, `max-scrolls`, `no-scroll-area`), `area`, `gaps`, `screen`. It taps nothing, but it leaves the list scrolled where it stopped, a list that loads more as it scrolls loads more, and `--direction up` at the top of a list can pull to refresh. Not recorded for `tb save`: scroll in a `tb do` step for a flow. |
| `tb watch [-d alice] [--until text] [--timeout ms]` | Stream screen changes as they happen, each diff headed `+<time since start>`. It also re-reads after 1.5 s (then every 3 s) of silence, so `--until` sees content the device does not report (an embedded Safari view, an OAuth sheet). |
| `tb shot [-d alice] [path] [--scale 0.5]` | Save a screenshot. `--scale` (also on `tb look`) is from 0 to 1; 0 and 1 mean full size. |
| `tb save <file.yaml> [-d alice]` | Write the steps that passed as a flow. |
| `tb save --preview [file.yaml] [-d alice] [--json]` | Inspect the recorded YAML and warnings without writing a file. |
| `tb save --path <name> [-d alice]` | Write the steps that passed as a path to the screen the session is on: the flow `paths/<app>/<name>.yaml` under the directory tb runs in (`<app>`: the app id; for the web, the URL's host and port), plus a last `assertVisible` of the screen's first heading, else its first text, with its id when it has one. Prints that landmark (edit the line if another text is better), the preview's warnings, `depends on: other` when the recording got here through `tb go other` (the path runs `other.yaml` first), and the `-e NAME=...` to pass when it holds a `--secret` (a landmark that shows a secret is written as `${NAME}`, or left out). Over an existing path it is refused (exit 2, file untouched) unless the recording starts with `launchApp` or another path, and always when the path would run itself. Delete the file to remove a path. |
| `tb go <name> [-d alice] [-e K=V] [--json]` | Run that path in the open session, as `tb do 'runFlow: paths/<app>/<name>.yaml'` does: `arrived at "<landmark>"` (only when the last step is a required `assertVisible`), the step, then the screen. A path that begins with `launchApp` restarts the app, and it runs in the session's app whatever the file's header says. Recorded as one `runFlow` step, which a flow saved later points at the path file. On failure the steps before it ran: go on from the screen shown, and edit the failing step in the file. |
| `tb go [-d alice]` | List the paths saved for the session's app, each with its landmark. `tb open` ends with their names when there are any. |
| `tb replay <file.yaml> -d DEVICE [--json]` | Verify one saved flow once on a specific test device. A failure names the step ("step 3 of 7"). |
| `tb replay <file.yaml> -d DEVICE --from N` | Run the flow from its Nth step on the app as it is now: the steps that are left after you did a failed one yourself. |
| `tb log` / `tb clear [-d alice]` | Show / reset the recorded steps. `tb log` answers during a running `tb do`; `tb clear` waits for it. |
| `tb applog [-d alice] [--since SECONDS]` | The error log of the session's app, Android and iOS simulator: a `crashed:` line and the stack if it crashed, then its error lines from the last 60 s (or `--since`). |
| `tb close [-d alice \| all] [-p ios] [--force]` | Disconnect a device (or all; with `-p`, all on that platform), stopping tb's agent on it. `all` closes the caller's sessions (`TB_SESSION_OWNER`) only; with `--force`, every agent's (and `-d` one of another agent's). A device named without `-d` (`tb close emulator-5554`) is that device. Waits for a command running on the device; to stop a stuck one, Ctrl-C it or run `tb daemon stop`. |
| `tb release [-d DEVICE \| all] [-p ios] [--force]` | Free devices for other test tools (other agents' sessions, by `TB_SESSION_OWNER`, only with `--force`): stop any tb agent left on them (not on a device another tb is using). With `-p`, only that platform's devices and sessions. A device named without `-d` (`tb release emulator-5554`) is that device; with no device named, all of them. |
| `tb hierarchy [-d DEVICE] [--json]` | The screen outline, as `tb look` prints it, without a session. `--json`: every raw node. |
| `tb mark [-d DEVICE] <text>...` | Send events to a running `tb test --record --annotate` (see `--events-port`): each shows in the videos' event log at the time tb got it; several texts are one burst. `tb mark -` reads a line an event. `--url` names the endpoint (default `$TB_EVENTS_URL`, else the running run's). |
| `tb agent-guide` | A portable CLI usage guide for coding agents. |
| `tb mcp` | The same as MCP tools over stdio (`devices`, `open`, `look`, `run`, `wait`, `locate`, `read`, `collect`, `save_flow`, `go`, `app_log`, `close`; `run` takes `secrets: ["NAME=value"]` like `--secret`). The CLI is enough; use MCP only if a client needs it. |
| `tb daemon stop` | Stop the background process. |

### Set up

| Command | What it does |
|---|---|
| `tb doctor [--json]` | Check the setup, one line per check: `ok <what>`, or `problem <what>: <the fix>`, then `ready: android, ios, web` (with `; fix: <what is broken>` when something is) or `not ready: <why>`. Checks adb and each Android device's state (`device`, `unauthorized`, `offline`), Xcode and the booted simulators (off a Mac: `ok ios needs a Mac`; with only the command line tools: `problem xcode not installed`), the Chrome tb would drive, and the daemon (running or not, and whether it is this tb's build; another build's is an `ok` line, since the next tb command replaces it). It boots, stops and changes no device, browser or daemon; it runs `adb devices`, which starts adb's own server when none is running. Exit 0 when at least one platform is usable and nothing is broken; a platform that is not set up is a problem line but not broken; an unusable device and a failing `adb devices` are. `--json`: `ok`, `usable`, and `checks` (`name`, `ok`, `detail`, `fix`, `broken`). |
| `tb init [--dry-run]` | Register tb's MCP server with the coding agents on PATH, each through its own command: `claude mcp add --scope user tb -- <tb> mcp`, `codex mcp add tb -- <tb> mcp`, `gemini mcp add --scope user tb <tb> mcp` (`<tb>`: the `tb` on PATH when that is the one that ran, else its full path; a temporary `go run` build is refused, exit 2). One line per client: `added`, `skipped` (not installed, or it already has an MCP server `tb`; Claude Code also when the test-buddy plugin is installed) or `failed`. Then writes tb's agent skill as `tb skill install` does. Ends with the `tb doctor` checks. `--dry-run` prints the commands and folders and changes nothing. Exit 1 only when a client's command failed or a skill folder could not be written. |
| `tb skill install [--project] [--dry-run]` | Write this tb's agent skill (`SKILL.md` and `references/`) to `~/.agents/skills/tb`, read by Codex, Gemini CLI, GitHub Copilot (CLI, VS Code, Visual Studio) and Cursor, and to `~/.claude/skills/tb` when Claude Code is installed without its test-buddy plugin (with the plugin, an earlier copy there is removed). Run it again after updating tb: it replaces the folder. It replaces only a folder it wrote (it leaves a `.tb-skill` file there): a `tb` folder of your own, or tb's source folder in a TestBuddy checkout, is left as it is (exit 1), and a link is kept. `--project` writes `.agents/skills/tb` and `.claude/skills/tb` under the current folder instead, to commit with the project. |

### Preview and replay

Preview JSON contains `yaml`, `steps`, and `warnings`. Each warning has a `code` and
`message`, plus a one-based `step` when it refers to a command. The text form puts
warnings above the YAML as comments. Pass the intended output file to resolve relative
references from the directory where the flow will be saved. Preview flags syntax issues,
coordinate gestures, selectors that depend on match order, text read as an unintended
regex, optional assertions, a missing fresh launch, and a missing assertion. Use
`tb locate --json` to check live selector ambiguity.

Recording keeps selectors stable: `@refs`, typed points and indexed selectors are saved as a
selector that finds the same element without coordinates or an index (`{text: "Edit",
childOf: {containsChild: "Eggs"}}`, `{text: "Edit", below: "Eggs"}`, `{childOf: {id:
"toolbar"}}`) when the last listed screen is still current; otherwise as typed. The first of
several matches gets the same treatment: a bare `"Edit"` that finds it only by coming first
is kept only when nothing stable tells it apart.

In `tb do`, an id can be written the way `tb look` prints it: `tapOn: #login` is
`tapOn: {id: login}`. It works as the whole value of a command or key that takes an
element (`tapOn`, `doubleTapOn`, `longPressOn`, `assertVisible`, `assertNotVisible`,
`copyTextFrom`, `visible`, `notVisible`, `element`); anywhere else a `#` still starts a YAML
comment. It is saved as the id selector.

Replay requires a single-device flow whose first executed command is a required
`launchApp` with app restart enabled. `launchApp: {clearState: true}` resets app data at
launch. Close an open interactive session on the target after saving, then pass a serial,
UDID, or unique device name to `-d`. The interactive session alias belongs to the daemon.

Replay accepts `-e KEY=VALUE` for variables, `--headless` for Chrome, `--debug-output DIR`
for traces and failure artifacts, and `--json` for the test summary. On a failing replay,
read the error and open the artifacts in `flows[].debugDir` before deciding whether to
change the flow or the starting state. Replay uses zero retries.

A failed replay ends with the step that failed, counted over the flow's top-level steps
("Replay failed at step 3 of 7: ..."), and how to finish; with `--json` the flow has
`failedStep` and `steps` (how many steps the flow has). To finish, do that step yourself in
a session (`tb do -d DEVICE '...'`), then `tb replay <file.yaml> -d DEVICE --from 4` runs
steps 4 to 7 on the app as it is: the steps before N do not run (no `launchApp`, no
`clearState`), and the flow's `appId`, `url` and `env` still apply. `--from` takes a step
from 1 to the flow's last.

- On a device you hold in an open session (`-d` its serial, name or session name), the steps
  run in that session: it stays open and nothing is closed or restarted. The flow's text is
  taken as written (no `@ref`), its `env` and `-e` apply to this run only, as in a replay, and
  the steps are not added to the session's recorded commands. `--record`, `--annotate`,
  `--events-port`, `--timeline`, `--debug-output` and `--headless` are refused there (exit 2),
  and `onFlowStart` / `onFlowComplete` do not run.
- On a phone with no session of yours, the test runner runs them, with the usual artifacts.
- A browser replay opens its own browser, which is gone when it ends, so `--from` on the web
  needs your session: `tb open -p web --name NAME`, `tb replay <file.yaml> -d NAME --from 1`
  (the whole flow, in the session, which stays where a step failed), `tb do -d NAME '...'`,
  then `--from` with the next step.

### Reading `tb look`

```
ios 390x844 com.example.app, 18 elements
@1 Button "Back" #BackButton
@4 Field "Search items" hint="Search items" focused
column scrollable (24 more below):
  @12 Button "Apples" #item_checkbox_42 unchecked
  *@13 Button "Pears" #item_checkbox_43 checked
@15 Switch "Notifications" #notify_switch checked
row:
  @19 Button "Cancel" #cancel
  @20 Button "Save" #save disabled
```

`@N` ref, kind, label (text or accessibility label), `#id`, then state: `hint=`, `value=` (an
iOS element's accessibility value, such as a stepper's count, when it has a label), `type=`
(a field's input type, such as `type=email`, where Android or the web says it), `focused`,
`checked`/`unchecked`, `selected`, `disabled`, `scrollable`. Refs are valid until the screen
changes; use them in `tb do` (`tapOn: @12`), never in saved flows. While the keyboard is up,
its keys and the bar of suggestions above it are left out; a `Keyboard` line says it is up
(`"keyboard": true` in `--json`).

Indentation shows layout, only where it adds something. Unindented lines stack top to
bottom. A header groups what is under it: `row:` (side by side), `grid 3 cols:`, `column:`
(a stack inside a row), `... scrollable:` (scroll it to see more), `#id` when the container
has one, and `dialog:` / `app:` when a system dialog is over the app. Lines indented under
an element are inside it (the texts in a tappable card). Containers that hold one thing are
left out, and siblings laid out flat are grouped into rows by where they sit.

Scroll areas say what they hold out of view, after the header or the element line:
`(24 more below)`, `(3 more above, 24 more below)`, `(more to the right)`. A number counts
elements (on Android: list rows). "more" without a number: it can scroll that way, count
unknown. On Android the counts come from the list's size and "can scroll" state; lists that
report neither show nothing. A last line `(N more below)` with no indent is off-screen
content outside any scroll area, such as the rest of a web page.

`*` before a ref marks an element that was not on the screen at your last `tb look` or
`tb do`. `tb do`'s own diff uses `+` for these; `*` shows up in `tb look`, in `tb watch`, and
when `tb do` prints the whole new screen. Nothing is marked on a first look, in another app,
or when everything is new.

### `tb look --json`

The same listing as data:

```json
{"platform": "android", "width": 1080, "height": 2400, "app": "com.example.app",
 "elements": [{"ref": 13, "kind": "Button", "label": "Pears", "id": "item_checkbox_43",
               "states": ["checked"], "new": true, "bounds": [0, 640, 1080, 760]}, ...],
 "blocks": [{"layout": "column", "scrollable": true, "more": {"below": 24},
             "children": [{"ref": 12}, {"ref": 13}]},
            {"layout": "row", "children": [{"ref": 19}, {"ref": 20}]}],
 "more": {"below": 3}, "keyboard": false}
```

`blocks` is the outline: a block is an element (`ref`, look it up in `elements`) or a group
(`layout`: `row`, `grid` with `cols`, `column`; optional `id`, `scrollable`, `more`), with
`children` under it. With a system dialog over the app, the top blocks are windows
(`"window": "dialog"` / `"app"`). In `more`, -1 means more out of view with the count unknown.
A field's element has `inputType` (`email`, `phone`, `number`, `url`, `date`, `time`, `password`,
`search`, `name`, `text`) when the platform says it.

`tb hierarchy` prints the same outline without a session (fresh refs, no `*`);
`tb hierarchy --json` dumps every raw node instead.

### Reading `tb do`

Each step prints `ok` or `FAILED` and its time, then the change: `+` new elements, `~`
changed ones, `-` gone ones, or the whole new screen when most of it changed. A failed step
prints the error, then a `similar:` line: up to 5 elements on the screen now whose text or id
shares a word of 4+ letters with the selector that matched nothing (its text, or its id when
it has no text), or has a word one typo away from one of its words of 5+ letters; for a tap
as for a failed `assertVisible` or `extendedWaitUntil: {visible: ...}`. Each is a
`tb look` line, so retry with its `@ref`, text or `#id`; `partly off-screen` and
`covered by ...` on it say why it could not be used as it is.

With `--json`, the failed step carries a `reason`:

| `reason` | Means | Try |
|---|---|---|
| `not_found` | The selector matched nothing on the screen. | A `similar` element; else `tb look`. |
| `screen_changed` | The element of your last look was replaced, the app left the foreground, or the screen changed while tb scrolled back to it. | `tb look`, then act on the new screen. |
| `assertion_failed` | An assertion or `extendedWaitUntil` condition was false. | A `similar` element if it was a visibility check; else the app is in another state. |
| `other` | Anything else (script error, device error, bad value, a screen tb could not read): read `error`. | |

A failed `tb do` or `tb wait` also reads the app's own log for the time the command took
(Android: logcat; iOS simulator: the unified log), so an app bug can be told from a test bug:

```
FAILED Assert visible "Saved"  17.0s
  Element not found: "Saved"
crashed: com.shop: java.lang.IllegalStateException: cart is empty at com.shop.CartActivity.onCreate(CartActivity.kt:41)
log: 09:10:01.100 E Net: request failed: timeout
```

On Android `crashed:` names the exception and the frame that threw it (the root cause's). On
iOS it gives only the signal the app exited on (`exited on signal SIGABRT`): what the app
logged before it is in the `log:` lines. `log:` shows up to 10 error lines, the latest last;
on iOS, lines of Apple's own frameworks (subsystem `com.apple.*`) are left out, and two apps
with the same executable name share their lines. An app that stopped responding (ANR) is not
reported as a crash. A passing `tb do` reads no log. `tb applog` prints the whole stack and
every error line; `tb test` writes the same to `app.log` in a failed flow's debug directory.
Web sessions have no app log.

## Map an app

`tb map` crawls an app once and saves a graph of its screens and the taps that lead from one
to the next (`.tb/map/<app>-<platform>.json`; `--map FILE` for another place). After that,
screens are found, reached and asserted by name, without exploring again.

| Command | What it does |
|---|---|
| `tb map [-d alice] [--app ID] [--time 10m]` | Crawl: launch, tap every action on every screen, scroll to find the rest, and come back (see **Getting back** below; a relaunch only when nothing else works). Breadth first, so a short run covers the top of the app. Stop it or let the budget end it (`--time`, `--max-depth` default 6, `--max-screens`, `--max-actions`); the next run continues, and tries failed taps and screens it could not get back to again. `--fresh` starts over, keeping the names and aliases given to screens it finds again. After each launch, a screen with nothing to tap (a splash or loading screen) is read again for up to 5 s until something can be tapped. It needs `--app`, or a session opened with one. A name or alias added while it runs is kept. `--start-flow F.yaml` runs a flow after every launch and relaunch (sign in); `--clear-state` clears app data on every launch and relaunch. Both belong to the map's start: on a saved map they are ignored, with a note, unless `--fresh` is given. The run ends with a summary: screens, overlays with dialogs, bottom sheets, menus and pop-ups counted apart, states, edges, actions, seconds, returns by relaunch, and each action the deny list kept it from tapping, by screen (text output only; `--json` gives the counts). |
| `tb map show [SCREEN] [--edges] [--html [FILE]] [--json]` | The screens, one line each (`--edges`: with where each action leads); one screen with its names, anchor, path, actions (rows of a list folded into one line), the screens that lead to it, and its listing; or, with `--html`, the whole map as a page, next to the map file or in a FILE ending in `.html`. |
| `tb map find <words>` | Screens by any of their names, or by an element they hold ("add to cart"), best first. |
| `tb map name <NAME> --screen SCREEN` | Give a screen a name of your own. It becomes the display name and is kept across crawls. |
| `tb map alias <NAME>[, NAME...] --screen SCREEN [--remove]` | Add other names for a screen, comma-separated, without changing its display name; `--remove` takes them off. `tb map show` lists them after the name (`aka ...`), they are kept across crawls, and a name another screen already has is refused (exit 2). |
| `tb map path <SCREEN> [--from SCREEN] [-o flow.yaml] [--run]` | A flow from launch to the screen: each step, then `assertVisible` on the anchor of the screen it reaches. |
| `tb map leads <ACTION> --to SCREEN [--on SCREEN] [-o flow.yaml] [--run]` | "Does this button lead there?" Prints yes or no from the map (exit 0 or 1) and writes the flow that proves it: the path to the screen, the tap, the target's anchor. `--run` runs that flow on the device, and its result is the answer. |
| `tb map where [-d alice] [--json]` | The mapped screen the device is on, with how sure it is, or "unknown screen" and the closest. |
| `tb map go <SCREEN> [-d alice]` | Take the device to a screen, from the screen it is on when that one is mapped, else by a relaunch and its path, and check it arrived. If it lands elsewhere, it names where. Not recorded for `tb save`: `tb go` runs a saved path and is. |
| `tb map check [-d alice] [--json]` | Walk every mapped link again. Lists links that now lead elsewhere, actions that are gone and screens it could not reach; exit 1 if any. A check stopped early (Ctrl-C, or `--time` ran out) says where it stopped and does not pass. |
| `tb map diff <old.json> <new.json>` | Screens, actions and links added, removed or moved between two maps; exit 1 when they differ. |
| `tb map cover <flows...>` | Which mapped screens and links the flows reach, read from the flow files (no device). |

`where`, `go` and `check` use the session's app, else the app of the map (`--map`, or the only map in `.tb/map`). `--no-wait` fails at once when the device is busy with another command, as for `tb do`.

**Screens and names.** A screen is known by the ids on it and the labels of its controls, not
by its text, so two products shown by one layout are one screen and a scrolled list is still
the same screen. A dialog, bottom sheet, menu or pop-up is an `overlay` of its screen, and
the map says which (`[bottom sheet]`; the headline counts each form), and a change that
keeps most of the screen (a revealed section, content that loaded late) is a `state`; both
are named after their screen: `Overlays / Sheet`. Every screen keeps several names: its
title or headings, the label that was tapped to open it, its route (the web), names given
with `tb map name` and aliases added with `tb map alias`. SCREEN accepts any of them, or the id (`s12`). A name that fits several
screens, or none, prints the candidates (id, name, aliases, three of its buttons), closest first, and exits 2;
nothing is guessed. Use the id, then `tb map alias` the name onto that screen so it finds it next time.
An alias that looks like an id (`s12`) is refused. `--fresh` carries names and aliases over to the screens it finds again.

**Anchors.** Each screen's anchor is an element found on it and on no other mapped screen,
by id where there is one. The flows `path` and `leads` write assert it after each step, so a
flow that lands on the wrong screen fails there.

**Getting back.** After each tap the crawl returns to the screen it was mapping without
relaunching the app when it can: a dialog, sheet, menu or pop-up is closed (its Close or
Cancel, a swipe down on a sheet's grabber, Back, a tap outside it); a screen is left by its
own Back, Close or Exit, the back key on Android, or a swipe from the left edge on iOS; a tab
of a bottom bar is left by tapping a tab from which the wanted screen can be reached; and from any screen it knows, it
follows mapped taps (up to 4) to the one it wants, scrolling to the top first when a step
must scroll to its button. A step that lands on another known screen goes on from there. When it does
relaunch, the line says why (`relaunching the app to get back to it from ...`, and which way
back failed). A tap that only changes its own row (a checkbox, a play or pause button) stays
on the same screen.

**Feeds and the keyboard.** Rows of a list, and cards whose ids share a stem (`card_<uuid>`),
are sampled, not all opened. The crawl scrolls down at most 6 times per screen, and only while new rows appear, and up
only while there is more above, so an endless feed does not hold it. Before it reads a screen it
hides the keyboard once, and the keyboard's keys and suggestions are never tapped.

**What the crawl does not tap.** A label that starts with delete, remove, pay, buy, send,
sign out, reset and the like, or a label of four words or fewer with such a word anywhere
("Yes, delete"), even while it is disabled; an icon with no words is judged by its id, read as
words (`btn_delete`); `--deny RE` replaces the list, `--allow RE` lets them through; the map keeps both, so later runs for the app use them unless given again, and say so; `default` goes back to the built-in list (`--deny default`) or none (`--allow default`). Also
disabled controls, and elements only a screen point can reach. Each blocked action is listed in the summary at the end of the run with its screen (`not tapped, on the deny list`; text output only). A `--deny` pattern of your own also drops the "short label with the word anywhere" rule. Rows of a list are tapped
until three in a row lead to the same screen; the rest are marked `sampled`. A link that
leaves the app is recorded and not followed. Map a debug build or a test account: the crawl
taps nearly everything else.

**Forms and sign-in.** Fields are not typed into unless `--inputs` is given: a YAML map of
field pattern (matched against the id, hint or label) to value, or `auto` for a sample of
the field's type with a random part (`tester+k3f9@example.com`, a phone number, a date, a
password): the type comes from the field where the platform tells it (Android, web, iOS
secure fields), else from its id, hint or label. With it, actions that did nothing or were disabled are tried again after filling the
screen's fields. Values are stored in the map file, so write a password or code as
`${NAME}` (`password: ${TEST_PW}`): tb reads it from the environment when it types, the map
keeps only `${NAME}`, and `tb map go`, `path --run` and `leads --run` read it again. `--start-flow
login.yaml` runs a flow after each launch, to map what is behind a sign-in.

**Screenshots.** `--shots DIR` saves a screenshot of each new screen as it is found, named
by its id (`s12.png`), and records the file in the map.

## Environment variables

| Variable | Effect |
|---|---|
| `TB_DEBUG=1` | Print the step log (as in `log.txt`) and agent calls to stderr as the run goes. |
| `TB_NO_DEVICE_LOCK=1` | Do not lock devices against other tb runs. |
| `TB_HOME` | State directory (default `~/.testbuddy`). |
| `TB_CHROME` | Path to Chrome/Chromium for web flows. |
| `TB_WEB_HEADLESS=1` / `TB_WEB_SIZE=WxH` | Same as `--headless` / `--screen-size`; a bad `TB_WEB_SIZE` fails opening the browser. |
| `TB_IOS_FAST_ANIMATIONS=0` | Keep normal UIKit animation speed on iOS. |
| `TB_IOS_PROBE=0` | Do not inject tb's change probe into iOS apps it launches (an app that breaks with it); waits are slower. |
| `TB_SILENT_MS` | How long a wait hears nothing from the device before it re-reads the screen anyway (default 1500); `0` turns the re-reads off. |
| `NO_COLOR` | Plain output. |

`-d` defaults to `TB_DEVICE` for the session commands (`look`, `do`, `open`, `close`, ...), so
an agent can be pinned to its device once: a serial or device name, or the name of a session
already open. A command with `-p` does not use it. With no device named and several phones or
simulators connected, a session command is refused and lists them, rather than taking one;
the exception is one session open, which `look`, `do` and the rest use (`tb open` does not).
In a `tb test` run of one device at a time (no `--device`, `-p`, sharding or multi-device flow),
`TB_DEVICE` names the device tried first and, with no `-p`, the platform (a serial or device
name of a connected device, or a session's name for the device it has open; anything else gets
the run refused):
your own idle session on it gives it back, and when it cannot run a flow or is in use (another
agent's session, or yours running a command) the flow goes to another of the same platform. It is not used when every flow names its platform
(`url:`, `devices:` roles). When the run had
a choice of phones or simulators, it says which one it took and why not the others before its
first flow there.

Commands on one session run one at a time. A command sent while another runs there waits for
it, and after a second says so on stderr ("waiting for the command running on a1: tb do ...
(started 5s ago)"), then again when it starts; with `--no-wait` it fails at once with that
message instead.

`TB_SESSION_OWNER` makes the sessions a caller opens its own: set it once per agent (any name).
Another agent (another owner, or a caller with none) is refused on them ("emulator-5750 is
session "alice" of another agent: use another device"), a command with no `-d` does not use
them, `tb close all` leaves them (unless `--force`), `tb test` does not take their device back,
and `tb devices` marks them "(another agent's)". Sessions opened with no owner are anyone's, as
before.

Variables passed to every flow: `TB_FILENAME` (the flow file's name), `TB_DEVICE_UDID`,
`TB_SHARD_ID` (1-based) and `TB_SHARD_INDEX` (0-based), and `TB_ROLE` in multi-device
flows. Maestro's names for these (`MAESTRO_FILENAME`, ...) are set too, and `MAESTRO_*`
variables in the environment reach flows, as under Maestro.
