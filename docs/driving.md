# Driving a device (agents and people)

```sh
tb open -p android --name alice --app com.example.app  # launches the app, prints its screen
tb look                                       # what is on screen now
tb do 'tapOn: @7' 'inputText: "user@example.com"' 'tapOn: "Next"'
tb wait "Welcome"                             # waits on device events, not a loop
tb locate '{id: next}' --json                 # find matches and the runner's pick without tapping
tb read "Total" --equals "€24.99"             # the value shown for a label, without a look
tb collect --rows 50                          # scroll the list and print each row once
tb watch --until "Done"                       # streams changes as they happen
tb look --shot                                # adds a small screenshot
tb save --preview -d alice --json              # inspect the export and its warnings
tb save flows/sign-in.yaml                    # the commands that passed, as a flow
tb save --path inbox                          # or as a path to this screen: paths/<app>/inbox.yaml
tb go inbox                                   # any later session: back on that screen in one call
tb close -d alice                             # release the device (tb test takes it from your own idle session by itself)
tb replay flows/sign-in.yaml -d DEVICE --json  # verify once on a specific device
```

```
android 1080x2400 com.android.settings, 11 elements
@1 Button "Search Settings" #search_action_bar
@3 Button "Network & internet, Mobile, Wi‑Fi, hotspot"
@16 Switch #switchWidget unchecked
...
```

`tb open --app` launches the app (web: loads the URL) as a `launchApp` step does and prints
its screen; that launch is the first recorded step. Leave `--app` out to attach to the device
as it is: nothing is launched, and the reply says what is in front. To reset app data, run
`tb do 'launchApp: {clearState: true}'`: that records a second launch, and `tb clear` before
it keeps the saved flow to one. Opening another app later in the session records that launch
with its app (`- launchApp: {appId: ...}`); the saved flow keeps the first app as its `appId:`.

`tb do` prints a line per command (`ok` / `FAILED`, with timing), then what changed:
`+` new elements, `~` changed, `-` gone, or the whole new screen when most of it is new.
A background daemon keeps devices connected, so these calls take milliseconds. With several
devices, add `-d alice`. Exit status: 0 ok, 1 failed, 2 bad input.

When a step fails on Android or an iOS simulator, `tb do` also prints a `crashed:` line if the
app crashed during the command and the app's last error log lines (`log:`); `tb applog` prints
them on demand.

`tb do --json` and MCP `run` with `json: true` return the executed steps with their status
and duration in milliseconds, the final screen when available, and similar elements on a
lookup failure. MCP clients can read the object from `structuredContent`.

Use `tb locate` or the MCP `locate` tool to check a locator on the current screen. Both accept
text, an `@ref`, or a flow selector. The report includes each match and identifies the one
the runner would choose on that snapshot.

`tb save --preview` shows the recorded YAML without writing it. With `--json`, it returns
`yaml`, `steps`, and `warnings`. Pass the intended file path to preview relative file
references from the export directory. Warnings include coordinate gestures, selectors that
depend on a match index, text read as an unintended regex, optional assertions, a missing
initial launch, and a missing assertion.

Recorded flows avoid coordinates and match indexes. `@refs`, typed points and indexed
selectors are saved as a selector that finds the same element, such as
`{text: "Edit", childOf: {containsChild: "Eggs"}}`, `{text: "Edit", below: "Eggs"}` or
`{childOf: {id: "toolbar"}}`, when the last listed screen is still current. Otherwise the
command is kept as typed. The first of several matches is treated like the others: a bare
`"Edit"` that finds it only by coming first is saved that way only when nothing stable
tells it apart.

`tb replay` parses one single-device flow and runs it once on an explicit device. The first
executed step must be a required `launchApp` that restarts the app. `tb open --app` records
that `launchApp`, which relaunches with existing app data; run `tb clear`, then
`tb do 'launchApp: {clearState: true}'` to record a launch that resets app data instead
(without `tb clear` the flow holds both launches). For a headless web flow, use `-d web --headless`. Replay uses the ordinary test
runner and writes its usual failure artifacts. See [architecture](architecture.md)
for the recording and replay lifecycle, host components, and platform agents.

For any shell-capable coding agent, `tb agent-guide` prints a portable quick reference.
See [agent setup](../README.md#use-with-ai-coding-agents) for automatic skill discovery.
For MCP clients: `tb mcp` (tools: `devices`, `open`, `look`, `locate`, `read`, `collect`, `run`, `wait`, `save_flow`, `go`, `app_log`, `map`, `close`).

For web, call `open` with `platform: "web"`, `headless: true`, and an HTTP(S) URL in `app`.
`open` loads the page and returns its screen. `save_flow` records the session as a web flow.
The shell equivalent is `tb open -p web --headless --app URL`.
