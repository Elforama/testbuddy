---
name: tb
description: Run, write, and debug TestBuddy YAML UI tests on Android, iOS simulators, and Chrome. Use when a task calls for inspecting or driving an app, reproducing a UI failure, or previewing, saving, and replaying an interactive session as a test, or when a tb command printed an error (a device in use, no devices, a failed step).
---

# TestBuddy

Use the `tb` CLI from the shell. Run `tb help` and `tb replay --help` to confirm the
installed binary supports this workflow. In a TestBuddy checkout, use the built
`bin/tb` if it is newer than the copy on PATH. See `tb agent-guide` for a portable
command overview.

## References

- [CLI reference](references/cli.md): commands, flags, JSON output, how to read `tb look`.
- [YAML flow format](references/flows.md): headers, selectors, commands, conditions,
  expressions, workspaces. Read it before writing or changing a flow.
- [Gotchas](references/gotchas.md): waits, taps, covers, typing, scrolling, per platform.
- [Debugging](references/debugging.md): the debug folder, reading `log.txt`, common errors.
- [Multi-device flows](references/multi-device.md): roles, parallel commands, signals.

## First steps

Use `tb devices` to discover a running Android device or emulator, booted iOS simulator,
or Chrome, and which are free or in use (by whom). Choose the intended device explicitly when
several are available. Nothing listed, or not the device you expect: `tb doctor` checks the
Android, iOS and web setup and prints the fix for each problem. iOS means a booted simulator;
physical iPhones are not supported.

## Write a good flow

<!-- shared: write-a-good-flow (keep identical in both SKILL.md copies) -->
- **Assert each action's outcome**, scoped by id when you can:
  `assertVisible: {id: status, text: "Saved"}`. An assertion is the cheapest wait. It is safe
  right after a tap (the tap waited for the UI to start changing); assert something only the
  new state shows, not a title the old screen has too.
- **Before acting on a new screen, assert something on it.** A tap that opens a screen
  returns once the change starts; on a slow slide-in, an assertion on the new screen keeps
  the next tap from racing it.
- **Waits, in this order:**
  1. a plain lookup (`tapOn`, `assertVisible`, ...) already waits up to 17 s on device
     events (7 s when `optional`); slow content in the UI needs nothing more;
  2. `extendedWaitUntil: {visible: "Report ready", timeout: 60000}` (or `notVisible`) only
     when the end state can take longer than 17 s (a backend job, an email);
  3. `waitForAnimationToEnd: {timeout: 5000}` only for a long one-shot animation you must
     wait out (default 15 s; it never fails, and ignores small endless loops after 3 s);
  4. never a sleep, a `retry` or a `waitForAnimationToEnd` "just in case".
- **Selectors:** `id` > `id` + `text` > exact text > relative (`below`, `childOf`) > `index`
  (`-1` is the last). Text matches the label exactly as written, or as a regular expression
  over the whole label. A pattern with `.*` for a dynamic part must escape the rest's
  `? ( ) [ ] + * $ . |`: `'Total: \$.*'`, `"Order #.* placed"`. `rightOf`/`below` match
  anything further right/lower, in any row. Then `tb check --lint`.
- **Speed:** clear state only in flows that need a fresh start; keep every flow runnable on
  its own. An optional tap that is usually absent gets `timeout: 1000` (tb-only; omit it in
  flows Maestro must also run). No scrolling to what is already on screen; no `hideKeyboard`
  before a tap (a tap whose target is not found with the keyboard up hides it and looks
  again; if it is still absent, the field gets its focus and keyboard back, so typing can go
  on). `pressKey: Enter` moves along a Next chain of fields.
- **Platforms:** `appId: ${APP_ID || 'com.example.app'}`; platform-only steps go in
  `runFlow: {when: {platform: iOS}, commands: [...]}`. iOS has no back key: `tapOn: {id: BackButton}`.
<!-- /shared -->
- `tb test` turns Android animations off; a `tb do` session leaves them on.
- `tb a11y [paths]` checks app source (no device) for elements tb cannot find or tap; `--changed`
  checks only new lines, `--fix` adds missing ids where it can.
- **A suite on CI machines:** every job starts its own emulator or simulator, installs the app
  on it, then runs `tb test flows/ -p android --shard I/N --format junit --output report-I.xml`:
  the same flows, tags and N in every job, I its own number. Turn fail-fast off so one failing
  job keeps the others' reports, and upload each report under its own name. Example workflow:
  [cli.md](references/cli.md#on-ci). On one machine, `--shard-split N` spreads flows over N devices.
- **A video for a pull request:** `tb test flows/x.yaml -d DEVICE --record --annotate` (`tb replay`
  takes the same two). `--annotate` is refused without `--record`, and needs `ffmpeg` for the tap
  rings and step captions. The video is `recording.mp4` in the flow's debug folder (`videos` in
  `--json`); pass `--debug-output DIR` to know where.
- In a TestBuddy checkout, `bench/flows/scenarios` holds working flows to model on.

## Map an app, then work by screen name

For more than a quick check, map the app once: `tb map -d DEVICE --app APP_ID --time 10m`
(it does not tap labels like delete, pay, send, sign out and the like; its summary at the
end lists each action it held back, by screen, in text output only, not in `--json`). `--deny RE` replaces that built-in list, so repeat its
words to keep them; `--allow RE` lets matches through; the map keeps both for later runs.
`--start-flow login.yaml` signs in after each launch (on a saved map, only with `--fresh`), `--inputs auto` fills fields with a sample of
each field's type, and `--shots DIR` saves a screenshot of each new screen. It gets back to
screens by closing dialogs and sheets, Back, tab bars and known routes, and relaunches only
when those fail, saying why. Start
every task on a mapped app with `tb map show`: one line per screen, its id, name and aliases.
Name screens the way that list does, or by id (`s12`). When the screen you mean goes by
another name in your task, add that name with `tb map alias "basket, shopping cart" --screen s7`
so the next lookup finds it. Then `tb map path "Settings" -o flows/settings.yaml` writes a
flow that reaches one, `tb map leads "Save" --on "Edit form" --to "Home" --run` checks that
a button leads where it should, and `tb map go "Settings"` puts the device there to explore
from. A name that fits several screens, or none, lists candidates with their buttons: pick one by id,
never guess, then `tb map alias` your word onto it. After the app changes, `tb map check -d DEVICE` walks every mapped link again and
lists what moved (exit 1); `tb map show --html` writes the whole map as a page; `tb map` with `--fresh` remaps it and keeps your names and aliases. See the
[CLI reference](references/cli.md#map-an-app).

## Run and diagnose a flow

1. `tb check --lint flows/example.yaml` after editing YAML. Run the flow with
   `tb test flows/example.yaml -d DEVICE --json`. Add `--headless` for Chrome.
2. On failure, read the first failing step and its debug artifacts (`debugDir`) before
   retrying. `log.txt` says what tb did at each step; map its lines to fixes with
   [debugging.md](references/debugging.md). Fix the cause, never with sleeps or retries.
3. Flows that change real accounts (sign-in, sharing, deleting) act on real backends:
   confirm with the user before running them on signed-in devices.

## Record a flow

```sh
tb open -d DEVICE --name explorer --app APP_ID
tb do -d explorer 'tapOn: @5' 'assertVisible: {id: status, text: "Saved"}'
tb locate -d explorer --json '{text: "Edit"}'
tb save --preview flows/example.yaml -d explorer --json
tb save flows/example.yaml -d explorer
tb close -d explorer
tb replay flows/example.yaml -d DEVICE --json
```

1. Open the target with `--app` (web: `tb open -p web --headless --name explorer --app URL`).
   That launches the app (web: loads the URL), prints its screen and records `launchApp` as
   the first step: no `tb look` or `launchApp` is needed. App data is kept; run
   `tb do 'launchApp: {clearState: true}'` only when the test calls for clearing data on the
   selected target: it records a second launch, so run `tb clear` before it to keep the saved
   flow to one. Leave `--app` out to attach to the device as it is: nothing is launched,
   and the reply says what is in front.
2. Look, then `tb do` each action with the assertion that proves it. Refs come from the
   latest listing and are saved as stable selectors. `tb locate` shows every match of a
   selector and which one tb picks. Type a password or code with
   `tb do --secret PW 'inputText: ${PW}'` (PW from the environment, 6+ characters): tb shows `•••` for it
   and saves `${PW}`, to replay with `-e PW=...`.
3. Preview, fix its `warnings`, then save. Preview leaves the filesystem alone.
4. Close the session (it releases the device lock; `tb close` waits for a running command:
   Ctrl-C it), then replay once on the serial, UDID or unique name from `tb devices`
   (`-d web --headless` for Chrome). Replay runs once with zero retries. Report the device,
   starting state, and whether the replay passed.
   A failed replay names the step ("Replay failed at step 3 of 7") and how to finish: do
   that step yourself (`tb do -d DEVICE '...'`), then `tb replay flows/example.yaml -d DEVICE
   --from 4` runs the steps that are left on the app as it is, in your open session when you
   hold the device in one (it stays open). On the web, replay in a session to be able to
   finish: `tb replay flows/example.yaml -d explorer --from 1`.

For a short flow, writing the YAML by hand after exploring with `tb do` is just as good:
then `tb check --lint` and `tb test`.

### Paths: get back to a screen in one call

When you reach a screen you will need again (checkout, settings, the third step of a form),
save the way there: `tb save --path checkout -d explorer`. It writes the recorded steps as
an ordinary flow, `paths/<app>/checkout.yaml` under the directory tb runs in (`<app>` is the
app id, or the URL's host for the web), ending with an `assertVisible` of the screen's
heading: edit that line if another text tells the screen apart better. In any later session
`tb go checkout` runs it and prints `arrived at "..."` and the screen; `tb go` alone lists
the app's paths, and `tb open` names them.

- The recording starts with the `launchApp` of `tb open --app`, so the path works from
  anywhere. `tb go` then restarts the app: anything unsaved on the screen you were on is gone.
- `tb go` runs the path in the session's app, whatever the file's `appId:` or `url:` says.
- A path saved after `tb go other` runs `other` first: the save reply says `depends on: other`,
  and deleting or breaking `other.yaml` breaks it too.
- When the app changed and `tb go` fails, go on by hand from the screen shown, then edit the
  failing step in the path's file. Do not save over it from that session: the recording holds
  only your last steps, and tb refuses (exit 2) a recording that does not start with
  `launchApp` or another path.
- Typed with `--secret`? The file holds `${NAME}`: run it with `tb go checkout -e NAME=...`.
