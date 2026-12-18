# TestBuddy architecture

TestBuddy runs YAML UI tests and interactive device sessions. The Go host owns flow
semantics, selection, recovery, and reporting. Platform code exposes screens, inputs,
and readiness signals. The Android and iOS agents run alongside the app under test.
The web driver controls Chrome directly and installs a helper in its pages.

```text
tb open / look / do / watch / save
    └─ local socket → tb daemon → session.Service → engine.Runner
tb test / replay
    └─ flow parser → scheduler + device pool → engine.Runner
                                                   │
                                               driver.Driver
                         ┌─────────────────────────┼──────────────────────┐
                  Android driver                iOS driver              Web driver
                  ADB port forward             localhost TCP          CDP WebSocket
                         │                         │                      │
                 shell agent + optional       XCUITest agent       Chrome tab + page.js
                 accessibility helper        + optional TBProbe
```

## Host components

| Component | Responsibility |
|---|---|
| [CLI](../cmd/tb) | Parses flags and dispatches to the local daemon or the in-process test runner. Owns text and JSON output, test reports, and failure artifact collection. |
| [Flow parser](../internal/flow) and [workspace](../internal/workspace) | Decode YAML into typed commands, resolve relative subflow and script paths, and validate command options. Workspace planning expands paths, orders flows, and applies tag filters for `tb test`. |
| [Session service](../internal/session) and [daemon](../internal/daemon) | Maintain open interactive sessions, one runner per session device, the most recent listing, and a recording. The daemon carries these requests over a local socket. |
| [Orchestrator](../internal/orchestrate) | Chooses eligible devices, acquires device locks, manages driver lifetimes, and schedules queued flows, shards, or multi-device roles. |
| [Runner](../internal/engine), [matcher](../internal/match), and [JS evaluation](../internal/js) | Evaluate variables and command options at runtime, resolve selectors against the current screen, sequence actions and assertions, and perform bounded recovery. |
| [Driver interface](../internal/driver), [screen model](../internal/ui), and [listings](../internal/look) | Give the runner a common screen and input model. The listing layer presents that model as compact text or JSON and derives selectors for interactive refs. |
| [Mobile transport](../internal/wire) | Multiplexes requests, replies, and pushed events on one mobile connection. The separate web transport uses Chrome DevTools Protocol. |

### A test from the CLI to the screen

1. The CLI parses the YAML header and commands. The header carries the application or web URL,
   environment, hooks, and any named device roles. A subflow is resolved relative to its
   declaring file. The runner evaluates expressions when their values are needed.
2. The scheduler matches the flow against connected devices and opens or reuses the
   appropriate driver. A single-device flow runs on one runner. A multi-device flow uses
   one runner per role and coordinates shared signals on the host.
3. The runner asks the driver for a screen as needed. Each driver converts its platform's
   hierarchy into windows, nodes, bounds, attributes, and a screen change sequence.
   The matcher applies shared selector rules. When several elements match, it ranks them by
   what a tap on each would reach, with the runner's own rule for covers
   ([occlusion](../internal/occlusion)); see "Picks the match a person can reach" below.
   CSS lookup and browser hit testing delegate to the web driver because the live DOM owns
   those answers. The web driver runs the hit test with each screen read and hands the
   matcher its answers as data on the nodes (`ui.Node.Covers`), so the matcher never calls
   the driver.
4. The driver injects input or starts the app, then reports what it observed. The runner
   applies settling, action-specific recovery, and assertion checks. An event that wakes
   a check is a reason to read again. The assertion succeeds when the requested condition
   holds on the resulting screen.
5. The CLI collects step and flow outcomes. A failure can produce the step log,
   screenshot, compact screen listing, raw hierarchy, and command results. Inspect the
   trace and hierarchy together when the accessibility tree and rendered screen disagree.

For role selection and synchronization, see [multi-device flows](multi-device.md).

### Interactive sessions and flow verification

`tb open` connects a named session. With `--app` it then runs a `launchApp` step through
the same path as `tb do`, under the session's lock: the app is launched as a saved flow
would launch it, the reply carries the step's result and the screen, and the step is the
first one recorded. A launch that fails leaves the session open, with the app it had, and
exits 1. The recording belongs to the app of its first step (the saved flow's header): a
later `--app` with another app is recorded with that app spelled out, as is a bare
`launchApp` run while it is the session's app, until `tb clear` starts a new recording. Without
`--app` nothing is launched or recorded, and the reply names the app or page in front.
`tb look` creates a compact listing with `@refs`.
`tb do` expands refs into flow selectors against the latest listed screen, then uses the
same runner as a file-based test. It reports each command and the resulting screen diff.
`tb locate` exposes the current matches and the runner's preferred candidate without
acting. `tb read` answers one question from a fresh listing, the value shown for a label
(`look.Listing.Read`), and `tb collect` pages through the main scroll area with the driver's
drag and its settle, joining the pages' rows by their text (`look.Listing.Rows`,
`look.JoinRows`); neither is recorded. `read` answers only when the listing leaves one
candidate: a wrong value is worse than none, since an agent acts on it. `JoinRows` first
wants the end of the rows so far to be the start of the new page, then allows up to three
leading rows of the new page that stayed put (a pinned header and the rows it covers) and up
to two last rows of the page before that are gone (a loading row). `tb watch` streams screen changes; it waits between reads the way a lookup does
(`internal/changes`, with the silence safety net below).

The session keeps replayable YAML snippets for recorded steps, with refs already resolved.
Commands on a session take its device lock one at a time; the recorded steps also have a
lock of their own, so `tb log` answers at once with the steps recorded so far, even
while a long `tb do` runs. `tb clear` and `tb save` take the device lock and wait for it.
Closing a session takes the device lock too, whether `tb close` (one device or all), a
dropped agent connection or the daemon stopping closes it: it waits for the command running
on the device, then closes the driver and frees the device, so neither happens under a
command. A command that was waiting for the device when its session closed fails; to stop
a long `tb do` instead of waiting for it, cancel it (Ctrl-C; from an MCP client, cancel the
tool call, which closes its daemon connection and gets no response) or stop the daemon. A `tb
close` cancelled while it waits leaves the session open, and `tb close all` closes the
devices side by side, so a busy one does not hold up the rest. A `tb close` that comes after
a dropped connection already closed the session still stops tb's agent, unless another tb
process has taken the device since; it does so without connecting to the device again, and so
does `tb close all`. `tb close all -p ios` closes only that platform's sessions, open and
dropped, and `tb release -p ios` sends it so. A dropped session is found by its session
name, its serial, or a device name that the device list resolves to its serial (or, with no
`-d`, as the only one; several are named, and `-d` asked for). A `tb close` for a device with no session answers so, without
connecting to it. A command with `-p` and no `-d` uses the one session open on that platform;
with several open there it asks for `-d` instead of taking the first device the platform
lists. With no session open and no `-d` (nor `TB_DEVICE`), a session command takes the
one phone or simulator connected (Chrome only when there is none); with several, it lists
them and asks for `-d` (device.PickOne, issue #396). The daemon's own lock, over its list of devices and their session names, is held only
briefly and never while waiting for a device lock.
`tb save --preview [path] --json` builds the same YAML as `tb save` and returns it with a
step count and warnings. The optional path establishes the base directory for relative
references. Preview creates no directories or files. Plain-text preview puts warnings
in YAML comments. Its checks cover syntax and top-level risks such as coordinate gestures,
match indexes, a missing launch, and a missing assertion. Live locator ambiguity can be
inspected separately with `tb locate`.

A `tb do` with a failed step (never a passing one) reads the app's own log for the time it took,
through the optional `driver.AppLogReader`, and prints a `crashed:` line and the last error
lines; `tb applog` and a failed `tb test` flow's `app.log` hold the same. Android reads
`logcat --uid` over adb, the iOS simulator `log show` for the app's executable plus
SpringBoard's exit line; neither uses the on-device agent, and web has no app log.

A named path is a flow file and nothing more: `tb save --path <name>` writes the recording to
`paths/<app>/<name>.yaml` under the caller's directory (the app id; for the web, the URL's
host and port, with other characters as `_`) and adds an `assertVisible` of a landmark read
from the current screen: the first heading, else the first text that is not a control, never
a field's contents. `tb go <name>` is the daemon's `do` with a `runFlow` of that file, so it
runs, reports and records as that step does; it adds the `arrived at` line from the file's
last step when that is a required `assertVisible`. The path runs in the session's app
whatever its header says, and restarts the app when it begins with `launchApp`. There is no
index: `tb go` and `tb open` list the directory. Saving refuses (exit 2, nothing written) a
path that would run itself, directly or through another path, and a recording that would
replace an existing path without starting at `launchApp` or another path; the landmark goes
through the secrets replacer, and is left out when it still shows a hidden value. A recorded
`runFlow: paths/...` step is written relative to the file being saved, since a flow resolves
`runFlow` from its own directory and `tb do` from the caller's (`internal/session/paths.go`).

`tb do --secret NAME[=value]` (MCP `run`: `secrets`) defines `${NAME}` like `-e`, and the
session keeps the value in memory only, until it closes. Two replacements keep its text out
of what tb shows and stores (`internal/session/secrets.go`): the steps a `tb do` records get
`${NAME}` where the value stands (a typed literal, or a selector built from a ref whose label
is the value), so `tb log` and `tb save` never hold it; and every session command's reply
passes through one wrapper (`Service.hiding`) that prints `•••` for every value given as a
secret in the session the command resolved (never another session's: a reply must not tell
one agent what another typed), in text and inside the JSON's strings: step errors, hints,
the screen diff, `tb look`, `tb locate`, `tb watch`. A name given a new value keeps its old
values hidden. The match is on the text as written, with its whitespace collapsed as the
listing does, regex-escaped and quoted; and since the listing cuts long labels, the start of
a value (4 characters or more) standing right before a `…` is hidden too. A value needs at
least 6 characters: a shorter one would blank refs, sizes and timings. A value an app shows
reformatted, or one character per box, is not hidden, and
screenshots and `tb hierarchy` (its own read of the device) are not masked. A session's runner writes no trace or timeline, and the daemon
log holds no command text.

After saving, close the interactive session on the replay target so the test runner can
take its lock. `tb replay flow.yaml -d DEVICE` parses that one file and runs it once with
the ordinary test runner. It requires a single-device flow whose first executed step is a
required `launchApp` that restarts the app. The YAML chooses the starting state. A plain
launch keeps mobile app data, and `clearState: true` requests a reset at launch. On web the
driver starts its own browser profile, and the flow launches by navigating to its URL.
Replay reports the test result and uses the same failure artifacts as `tb test`.

### App maps

`tb map` builds a graph of an app's screens over an interactive session, and the other
`tb map` commands read it. The code is `internal/appmap` (the graph and everything that
needs no device) and `internal/session/appmap.go` (the daemon call that lends the crawler
the session's device).

| Part | File | What it holds |
|---|---|---|
| Map, screens, edges | `model.go` | The JSON saved in `.tb/map/<app>-<platform>.json`. A screen has a kind (`screen`, `overlay`, `state`, `external`), names, features, an anchor, its path from launch, its elements and its actions with what became of each. |
| Recognising a screen | `features.go` | A listing becomes a set of features: the ids on it, the labels of tappable elements without one, and the web route. Text and state are left out, digits are folded, and rows of one shape count once. A feature weighs more the fewer screens have it. A listing is scored against a screen by precision (how much of what is seen belongs to the screen) scaled by recall of the screen's first view, so a scrolled view still matches. Titles decide only where features cannot. |
| Names | `names.go` | The title (a heading, or the topmost text that is not a field's label or a selected tab), the label tapped to open it, the route, and names given by hand. `Find` and `Resolve` search all of them; an unclear name is an error that lists the candidates. |
| Crawl | `crawl.go` | Breadth first over an interface with two calls, `Read` and `Run`. After each tap it reads until two reads agree, then classifies the result: a known screen, an overlay or state of the screen it came from, a new screen, or a place outside the app. It returns by a known one-step edge, the Android back key or the screen's own Back, and otherwise by relaunching and replaying the path. |
| Paths and anchors | `graph.go` | Shortest path over edges; the flow text for `path` and `leads`; the anchor of each screen (an element no other screen has). |
| Check, diff, coverage | `check.go`, `diff.go`, `cover.go` | Walk every edge again; compare two maps; follow flow files over the map. |

The crawler never sleeps for a fixed time to let a screen load: it reads again after 250 ms
until the features stop changing (eight reads at most), and waits longer only when it expects
a particular screen and has not arrived.

## Platform components

| Platform | Screen source | Input and lifecycle | Events |
|---|---|---|---|
| Android | `UiAutomation` accessibility windows and nodes. A flow can opt into DOM reads for a debuggable WebView. | The shell agent injects input. The host coordinates package manager and activity manager operations. | Accessibility window, content, scroll, text, and click events, with frame observation for some silent motion. |
| iOS simulator | XCTest accessibility snapshots. On iOS 26, a full-screen embedded browser may supply its tree from a system service. | The XCTest runner synthesizes input. The host uses `simctl` and agent app operations for lifecycle. | XCTest and accessibility notifications. The simulator probe adds in-app rendering and motion signals where available. |
| Web | DOM data collected by `page.js` and queried over CDP | CDP input dispatch, DOM scrolling, and browser navigation. | DOM mutations and interactions from the page helper, plus CDP navigation and network events. |

### Android agent lifecycle and code map

With `androidWebViewHierarchy: devtools` in a flow header, the Android driver can
add DOM nodes for a single visible WebView in the flow's app. The app must enable
WebView debugging. The driver uses a temporary loopback ADB forward to the app's
DevTools socket and retains the accessibility tree for native controls and fallback.

The Go driver discovers the device through ADB, pushes its embedded APK, and starts
`Main.kt` through `app_process` as the shell user. The agent serves a local abstract
socket and the host reaches it through an ADB port forward. The host checks the agent
build when connecting. The separately installed accessibility helper lives in the
same APK and is enabled for features that require an accessibility service.

- `Main.kt` wires the agent and establishes the `UiAutomation` connection.
- `Server.kt` handles clients. `Ops.kt` maps protocol requests to agent operations.
- `Tree.kt` acquires and serializes the accessibility hierarchy. `ReadProfile.kt` measures
  tree acquisition when requested.
- `Input.kt` implements input over platform abstractions. `Events.kt` maintains change
  and settle state and coordinates event-based waits.
- `Platform.kt` defines the interfaces used by the agent core. `AndroidPlatform.kt`
  binds those interfaces to Android. `NoopService.kt` and the editor files handle
  accessibility-service and input-connection capabilities.
- On the host, `android.go` owns connection setup and reconnection. `screen.go` decodes
  hierarchies, `input.go` builds action requests, `editor.go` handles the guarded editor
  connection, and `apps.go` handles app lifecycle and permissions.

See the [Android agent](../agents/android/app/src/main/java/dev/testbuddy/agent) and
[host driver](../internal/driver/android).

Android app lifecycle (`apps.go`). An app's screens live in its **task**, and another app's
activity can be in that task too: one the app started without NEW_TASK, such as a runtime
permission dialog, a Google Play services dialog (Location Accuracy, sign-in), the share
chooser or a document picker. `am force-stop` ends the app's processes and its own
activities, not those, so they keep the task, on screen (issue #281). The invariants:
**stopApp leaves no task of the app behind** (Android 10 and later), and **a launch after a
stop starts the app in a clean task**.

- `stopApp` is `am force-stop`, which marks the package stopped until one of its components
  runs again. From Android 10, tb then lists the tasks (`cmd activity stack list`) and
  removes each root task that holds only the current user's tasks of the app (`cmd activity
  stack remove`; there a fullscreen app's task is a root task of its own), and waits for it
  to go, as for clearState below: the removal ends when the other app's activity is
  destroyed, and kills the app's processes, which are stopped already. Before Android 10 a
  stack holds other apps' tasks too and removing it would remove theirs, so the other app's
  activity stays on screen until the next launch clears it.
- `killApp` is `am kill` (the system killing it in the background): the task keeps the app's
  saved state, and the package is not stopped (issue #6).
- `clearState` is `pm clear`. Android removes the app's tasks with its data, and the removal
  kills the app's processes as it ends. With another app's activity in the task, it ends only
  once that activity is destroyed, after `pm clear` returned, and it killed a start sent
  meanwhile. So the clear also waits (up to 5 s, normally not at all) until no task of the
  app for the current user is listed (`cmd activity stack list`). A wait that runs out says
  so in the trace, and the clean start clears the task.
- `launchApp` with `stopApp` (the default) or `clearState` starts with NEW_TASK|CLEAR_TASK
  (`-f 0x10008000`): nothing of the app's own is left in its task, so the start empties it of
  what other apps left and starts the app alone in it. With `stopApp: false` it starts with
  NEW_TASK|RESET_TASK_IF_NEEDED (`-f 0x10200000`), which brings the task back as it is (a
  killed app's saved state), unless the package is stopped (a `stopApp` step before; read
  from `dumpsys package` on the device, once per script, with the grants): then it clears
  the task too. The CI-mode second start (issue #274) keeps the task: the first start made it.
- When the app does not come to the front, the error names the activity on top of the
  app's task: "in front: com.google.android.gms (in com.example's task)" (Android 10 and
  later; before, the task list gives a stack's top, and the error names the package in front).

### iOS agent lifecycle and code map

The host unpacks the embedded XCTest runner and starts it for the selected simulator
through `xcodebuild test-without-building`. A simulator shares host loopback, so the
driver can connect by TCP without forwarding a port. A compatible runner can be adopted
on a later connection. The app probe is a separate library that can be loaded into apps
launched on the simulator. It reports in-process UI changes to the XCTest agent.

- `Agent.swift` is the XCTest entry point. `Server.swift`, `Ops.swift`, and `Replies.swift`
  implement the service and its operations.
- `Tree.swift` builds accessibility snapshots. `Input.swift` and `Gestures.swift`
  synthesize input, every device event through the gate in `InputGate.swift` (issue #286), no
  input to a probed app still coming to the foreground (`InputReady.swift`, issue #290, below), and
  `Issues.swift` fails an op over a fatal XCTest issue raised inside it. In CI mode, a swipe or drag is played once SpringBoard answers promptly that its
  main run loop is idle (at most 3 s; `SystemWait`, issue #137, seen on a CI runner only;
  outside CI mode it is played at once): SpringBoard rules on every
  touch, and until it has, the app's gesture recognizers are held, so a swipe played while it
  is behind can lift before a pager or list has moved at all. Each wait is in the agent's log
  ("SpringBoard wait before the gesture") and trace. A "touches completed" confirms a gesture
  early only if it comes after the gesture's lift: SpringBoard's for the previous gesture can
  come seconds late. `Typing.swift` decides how `type` and `erase` give a field the focus and
  bounds every wait they make on the app by the op's deadline. `Events.swift` combines observations and supplies readiness signals.
- `Apps.swift` deals with app identity and readiness. `TBProbe` covers app-side UIKit,
  Core Animation, and optional Flutter observations.
- On the host, `runner.go` handles startup and teardown, `connection.go` handles requests
  and events, and `apps.go`, `simctl.go`, and `permissions.go` handle launch and simulator
  state. `screen.go` converts snapshots and `input.go` forwards actions.

See the [XCTest agent](../agents/ios/TBAgentUITests), [probe](../agents/ios/TBProbe),
and [host driver](../internal/driver/ios).

### Web driver lifecycle and code map

The Go driver starts Chrome or Chromium with a temporary profile and attaches to the tab
through a DevTools WebSocket. It registers an embedded JavaScript helper early in page
startup. It attaches to supported out-of-process frames and joins their snapshots to the
parent screen. Closing the driver ends the managed browser session. Chrome runs in a process
group of its own, so when it has to be killed (it did not exit after `Browser.close`, or a
stopping daemon ran out of time) its helper processes go with it; helpers left after a clean
exit are ended too. The terminal's signals then reach only tb: `tb test` and `tb hierarchy`
close their devices on Ctrl-C, SIGTERM and SIGHUP (except a signal tb was started with
ignored, as under `nohup`, which stays ignored), and the daemon runs in a session of its own
and closes them when it stops.

On macOS and Linux, tb does not start Chrome itself. It starts its own executable again as a
small watchdog, which starts Chrome and reads a pipe that only tb holds. When tb ends, the pipe
closes, even after a SIGKILL that leaves tb no chance to clean up (a cancelled or timed-out CI
job). The watchdog then kills Chrome's process group and removes the profile. The watchdog is
Chrome's parent and kills the group before it reaps Chrome, so the group it kills is always
Chrome's. It runs only when started with its own argument and variable, and it answers once
Chrome has started. If tb's executable is gone (an upgrade removed it) or answers nothing
(another version), tb starts Chrome directly. On Windows, tb still starts Chrome directly.
A Chrome that exits before it opens DevTools fails `Open` at once, with what it printed.

Screen recorders get the same kind of watchdog (`internal/tether`, issue #52): iOS's
`xcrun simctl io recordVideo` and Android's `adb shell screenrecord` run under it, in a process
group of their own. When tb is gone, it runs the recorder's stop commands (Android: the stop
file and SIGINT to tb's own `screenrecord`, through adb) and gives the recorder 10 s to end on
its own, then interrupts it so it writes its file out, and kills it after 10 s more. The
recorder writes into a pipe of the watchdog's, which relays it to tb: once tb is gone, a line
the recorder prints cannot kill it with SIGPIPE. `Close` stops a recording still running, and an Android
start first ends what a tb that left no watchdog left recording, matched by tb's file names
only. A start the recorder never confirms goes on and says so in the run's trace.

- `web.go` starts and closes Chrome. `cdp.go` handles DevTools transport and request IDs.
- `page.js` records DOM changes and collects visible element data. `events.go` combines
  page callbacks with navigation and network events.
- `screen.go` assembles the hierarchy and implements CSS lookup and hit testing. The
  snapshot carries what covers each element on screen, from the page's own hit test in the
  same evaluation (`page.js` `hitPass`, issue #300): for each element whose visible part shows,
  `elementFromPoint` at the points [occlusion](../internal/occlusion) samples (the middle, then
  the quarters' middles while 3 of 4 can still be covered), down through open shadow roots
  and same-origin frames. A point that reaches something other than the element, inside it
  or around it, is covered: by the outermost element of the branch over it that takes clicks
  there (not a see-through wrapper with `pointer-events: none`, nor a host whose box does
  not hold the point), with the elements of that branch that may make it modal (shown modal:
  a `<dialog>` opened with `showModal` or `aria-modal="true"`; or a fixed or sticky one that
  takes clicks). Elements are named by their index in the snapshot, or by box and tag when
  not listed; `spliceFrames` keeps the indices right across cross-origin frames, whose own
  snapshot tests their elements in the frame. The page draws over those frames too:
  `pageOverFrames` asks it, in one more evaluation (`page.js` `frameHits`, issue #315), what a
  click at each sample point of a frame's element reaches instead of the frame element, and
  the page's cover replaces the frame's own at that point. `screen.go` turns them into
  `ui.Hit`s. On a
  page of 15,400 elements (some 600 on screen), the hit test adds about 9 ms to a 45 ms
  snapshot.
  `input.go` dispatches keyboard, pointer, and scroll actions. `navigation.go` handles
  URLs, site state, and browser permissions. `dialogs.go` answers JavaScript dialogs.
- Every navigation the driver makes (`launchApp`, `openLink` and deep links, `stopApp` and
  `killApp`'s `about:blank`) goes through `navigate`, and `navFailure` is the one place that
  reads Chrome's `Page.navigate` error (issue #283). Only `ERR_CONNECTION_REFUSED` from a
  loopback host (`localhost`, `*.localhost`, `127.0.0.0/8`, `::1`) is retried: it means a dev
  server that is not listening yet, and a refused connection never reached a server, so the
  retry (a GET, with backoff from 100 ms to 500 ms) cannot repeat a request. After 3 s it
  fails saying nothing is listening on that host:port. A reset or empty response may have
  reached the server, and other errors (DNS, certificates) do not change, so they and every
  remote host fail at once with Chrome's error. `0.0.0.0` (the "every interface" address a
  dev server often prints) is not loopback and gets no retry; flows should use `localhost`.
  A step cancelled during the retry returns an error wrapping `ctx.Err()`, without the hint,
  so callers still see a cancellation. `back` steps through history
  (`Page.navigateToHistoryEntry`), which can resubmit a form, so it is never retried.
- `tabs.go` follows tabs: the tab is driven through its session on a browser-level
  connection, and the browser attaches each new tab (`target=_blank`, `window.open`) paused,
  so it is set up (events, `page.js`, network mocks) before it runs and then driven. When the
  driven tab closes, the driver goes back to the tab that opened it.

See the [web driver](../internal/driver/web).

### Flutter surfaces

A Flutter package can contain native screens. Build inspection can detect the Flutter
engine and assets, while runtime routing depends on the current surface.

- **Android** uses the regular accessibility and input paths. An optional test-build
  hook emits an accessibility change once an attached, visible Flutter view displays.
- **iOS simulator** can use the app probe to observe Flutter semantics notifications.
  For automatic scrolling, the adapter uses a live hit test to identify Flutter content
  and selects a drag suited to it. Native views, ambiguous hits, or unavailable probes
  keep the normal gesture path. The adapter can also restore Flutter row ancestry from
  bounds in an existing XCTest snapshot.

See [Flutter adapter setup and tests](../adapters/flutter/README.md).

### Mobile transport and reconnects

A mobile connection begins with `hello`. The host sends JSON-line requests with IDs
and matches replies to those IDs. The agent can publish unsolicited `changed` and
`settled` messages alongside them. Drivers translate platform-local change counters
into a host sequence and fan out events to subscribers.

Mobile drivers stamp selected state-changing operations with a request token. If the
connection drops and the driver resends a stamped operation to a surviving agent, that
agent can answer from the original request instead of dispatching input again. A
restarted agent cannot retain the previous process's request cache. See
[agent protocol](protocol.md) for message fields and supported operations.

## How waiting works

| Wait | How |
|---|---|
| After an action | The agent injects the input, then waits on its own event stream: the UI changed and then went quiet, or nothing changed within the no-change window (1 s for taps, 300 ms for typing). One request, answered once. |
| After a tap | Only until the UI starts changing (`react`), so the next command never acts on the screen the tap left. The rest of the wait goes to the next command that needs a still screen: every command except `assertVisible`, `assertNotVisible`, `extendedWaitUntil` and taps first waits for the UI to settle, and a tap waits for a still screen before it taps anyway. Assertions can so pass while a new screen is still coming in; everything that acts, types, scrolls, evaluates a condition or takes a screenshot still sees a settled screen. |
| Element lookup (`tapOn`, `assertVisible`, `when: visible`, ...) | Read the screen once. If the element is not there, sleep until the agent pushes `settled` with a newer `seq`, then read again. A screen with no change since the last read is never read twice. |
| A tap's element with `timeout` (`tapOn`, `doubleTapOn`, `longPressOn`; a tb extension, not in Maestro's syntax; issue #278) | The lookup's rule, for the step's own budget in ms instead of the lookup budget (17 s, or 7 s with `optional: true`, as in Maestro). It bounds only the lookup of the target: it counts from after the wait for the last action's change to settle (not from the start of the step, and it does not shrink with the time since the last action), and `0` reads the screen once. What the tap does once it found the target keeps the lookup budget: waiting out a loading overlay or a modal cover, the hit test, finding it again after a withheld tap, and replaying a swallowed tap. With the keyboard up and the target not found, the keyboard is still hidden and the target looked for once more, for the same timeout (so an absent target costs up to twice the timeout there), even below the 1.5 s keyboard grace. For a fallback you know is usually absent: `tapOn: {text: "Not now", optional: true, timeout: 1000}` costs at most 1 s when it is absent, not 7 s, and still taps one that appears within that second. Without `timeout` an optional tap waits the whole 7 s, even on a still screen, so a dialog that comes late (after a slow network reply) is still tapped: keep the default for those. A `timeout` that is not a number of ms, 0 or more, fails the step (a number at parse time, a `${...}` value when it runs), optional or not. |
| A tap's target in motion (`engine/find.go`, `atRest`) | Read again every 40 ms until two reads agree, up to 2 s. A target that pulses in place (its size turns back twice around a centre that stays within 1/1600 of the screen's long side) is tapped on that centre at once, about one pulse period in (issue #357); a centre that strays, a size that only grows, and a wobble with no change of size are waited for as before. See "Waits for the target to rest" below. |
| `assertNotVisible` / `notVisible` | Absent on a screen with no change pending. After a change of size (a turn, a fold, split screen), on a screen still loading (no read at the new size has shown content yet: a bare window, a list with no rows, an indeterminate spinner), it waits for the content first, up to 3 s once per change (issue #284). Dialogs, new Activities and web navigations do not count. See "Checking a state after a restore" below. |
| A scroll's first swipe (`scrollUntilVisible` either way, `scrollUntilVisibleIn`, a tap's scroll that brings its target back) | Every command that answers "not found" by moving the screen goes through `scrollTo`, and its first swipe goes only after a read that shows what it would scroll (issue #291, `engine/scroll_ready.go`). A read with no app window, or none with nodes in it, or whose list under the swipe has no rows (an empty, childless container) is "not ready", not "not found": the scroll waits by the lookup's rule (`changes.Watch`: news that settles, or 400 ms of changes; the silence net) and decides on a fresh read. It goes on with the screen as it is once the device has said nothing for the net's gap (an empty list is just empty) or after 3 s. A ready read with news after it is read again once (at most 400 ms) before the swipe. A settled screen whose list has rows swipes at once, with no wait and no extra read. On Android, right after `launchApp`, the first read could show no app window yet (the launch can return before the accessibility tree has the app's window: seen on the bench, the window came 50 to 150 ms later); the swipe then went out as the list drew, and carried a row near the top off the screen. The cost: a screen whose list is empty on purpose (an empty state) pays one wait, up to the net's gap (1.5 s), per scroll command, not per swipe. That is most often on iOS, whose agent marks every table, collection and scroll view scrollable even with no cells; web marks only an element that overflows, and an empty Android RecyclerView is rarely scrollable. A screen with no window of type "app" (iOS SpringBoard) pays the same once. |
| App launch | The agent waits for a window of the app (window events). The accessibility tree may not show that window yet when the launch returns (above). |
| `waitForAnimationToEnd` | On Android and iOS, the explicit command first waits on the agent and then samples small screenshots within the same timeout. This catches motion that repaints pixels without changing accessibility. A part that keeps moving for 3 s (a spinner, a marquee, a pulsing button) is a loop and is set aside while all loops together cover at most a tenth of the screen, or at any size once it is proven to move in a period (issue #83: a shimmer over a loading feed, a looping animated image). Each part of the screen that changed (grid cells side by side, those proven to loop apart from the others) is looked for in the frames of the last 3.5 s from before the still span: it is proven once it matched one of them as a whole (at most 5 % of its pixels changed) twice in a row, at least 300 ms apart, and it then goes on with its loop across rests of up to 2 s (400 ms for any other part). A scroll, a fade, a cross-fade, a video or a new screen sliding in never comes back to an earlier frame, so it is waited out, and a part of a proven loop that matches none of them (the content that replaces it) is a new motion at once. A motion right next to a loop that is not yet proven delays its proof. A part that covers at most a tenth of the screen and matches none of those frames is also looked for in the frames from 3.5 s to 8 s back, moved by up to 3 pixels of the small screenshot in either direction across or up and down (a screenshot rarely lands on the exact phase of a slow loop a period later; issue #485: a ticker on a 6 s loop). Such a slow loop is proven only once it has kept matching the frames the same time back (within 200 ms) for half that time, so a scroll of rows that look alike, which matches some frame now and another later, is waited out; a ticker on a 6 s loop is set aside after about 9-11 s. Slow loops are set aside only while they and the unproven loops together cover at most a tenth of the screen. Two limits: a list of identical or nearly identical rows scrolling for 3 s or more comes back to an earlier frame every row height, so it can be taken for a loop and set aside, as a marquee is (rare); and a small change inside a proven loop's part, under about 5 % of it (a badge fading in, about 0.5-2 %), is not waited for (masking a loop already hid it under the tenth-of-the-screen rule, and a screenshot-stability wait is looser still). The frames kept cost about 17.5 MB on a 1080x2400 phone (100 screenshots at 0.15 scale), and the matching about 0.3-2 ms a sample (a part that matches a recent frame stops there, and a match against an older frame first checks every 32nd pixel); the rest must be still for 250 ms, counted between screenshot requests (a screenshot shows the screen when asked for, so a reply that comes late does not stretch it; issue #136). In CI mode the still span is at least 3 times the longest gap between those screenshots. The trace says once, 1 s in, what keeps the wait going (the part of the screen that keeps changing, or that the app's own changes took that long to settle), and how the wait ended (issue #83): still (and where a loop was set aside), or, at the timeout, which part of the screen kept changing, as a box and a share of the screen, in the units of the driver's screen size (Android pixels, iOS points). Chrome uses its page animation events. |
| `waitForSignal` (multi-device) | A channel close. |
| The work queue | A device takes the next flow when its last one finishes (a channel receive). |

### Android: where the events come from

`UiAutomation.setOnAccessibilityEventListener` delivers window, content, scroll and text
events. Each event bumps `seq` and re-arms a quiet timer (120 ms: Android sends repeated
content-change events at most every 100 ms). When the timer fires with no newer event, the
agent pushes `settled`. Threads that wait for the UI block on a monitor the listener
notifies; nothing spins.

A view's click event counts as a change: a tap whose effect merges into a never-still
subtree (below) still registers at once. The keyboard's own window (its suggestion bar
redraws after every key) does not hold the UI unsettled.

Jetpack Compose sends accessibility events only while an accessibility service is enabled,
and a UiAutomation client does not count. The agent APK therefore includes `NoopService`, a
service enabled by the host while the agent runs and removed on exit. When the host installs
the agent again (a new APK, or one signed with another key, which it uninstalls first), Android
can handle the uninstall after the host enabled the service, and then drops the service from
`enabled_accessibility_services` (issue #600). After such an install the host reads the setting
again, puts the service back if it is gone, and waits up to 10 s until the service's process
runs on two reads in a row. It asks for every event
type (issue #311): Chromium's WebView sends an app's accessibility events only of the types
the enabled services ask for, and a UiAutomation client is not counted, so with window-state
events only a tap that changed a WebView's page sent nothing and waited out the 1 s
no-change window (4 such taps in the native scenario: 4.6 s, now 1.4 s). On API 33+ it also
provides a guarded input connection for Backspace: the host reaches it through an ADB forward,
the service checks the focused node and active input session, then delivers one DEL DOWN/UP
pair through the app's InputConnection. Input-session callbacks wake a pending request;
there is no polling or keyboard replacement. Older APIs and unavailable editor capabilities
retain native key injection. Uncertain delivery is never followed by another deletion. Verified on a Compose app: without it a tap
waited for the full no-change window and waits on Compose screens never woke; with it, taps
settle on real events (~0.4 s).

### iOS

See [research/ios-events.md](research/ios-events.md). testmanagerd forwards accessibility
notifications and the app's run-loop and animation idle callbacks, but UIKit posts nothing
for in-place changes. A small probe library, injected into apps that `tb` launches, posts a
notification for each Core Animation commit that changed the layer tree.

Motion that makes no commit is reported too, so a tap waits for it:

- **SwiftUI animations** (iOS 26+: a transition, a spring, `withAnimation`) run frame by frame
  through Core Animation presentation modifiers, from SwiftUI's own thread and with no commit.
  The probe counts each modifier update as a change (at most one notification per 30 ms).
  Before this, a 1.5 s custom push made one commit at its start, the screen "settled" 100 ms
  later, and a tap on Back landed on the screen still underneath.
- **Core Animation animations** (`UIView.animate` and the like) run in the render server once
  added. The probe sees each finite one added (`addAnimation:forKey:`) and tells the agent how
  long the app stays busy; settles wait for that end. Animations that repeat forever, or run
  longer than 3 s, do not count. For a probed app this replaces XCTest's "animations idle",
  which counts endless animations too and so never answered on a screen with a spinner.
- **Scroll views** that are dragged, decelerating or bouncing back always hold the screen: a
  tap on a list still bouncing at its end only stops it.

An app's window takes input only once the app is active (issue #290), the iOS counterpart of
Android's input-window wait (`awaitInputWindow`). An app brought back from the background
(`launchApp` without `stopApp`) is listed in front, tree and all, as soon as SpringBoard starts
the animation that opens it, and its frames in the tree are its own layout. Until the animation
ends UIKit keeps the app inactive (deactivation reasons SystemAnimation and
SuspendedEventsOnly) while SpringBoard draws its window scaled, and a touch lands at the point
under the scaled window: seen on a simulator, a tap at (146, 128) reached the app at (146, 94),
10 ms before it became active, and took the Back button above the counter it aimed at. The
probe follows UIApplication's lifecycle notifications and publishes the app's phase (entering
from a process's start or "will enter foreground" until "did become active"; the rule is
`tbNextPhase` in `TBTouchGuard.h`), and posts on each change. Before every input to a probed
app, and before `launchApp` answers, the agent waits on those posts for the app in front to
leave entering (or background: it is listed in front before UIKit tells it it is coming back),
while it is still the app in front, up to 3 s and the op's deadline; then the launch's first
tree, and the next command's read, are of the app taking input. The launch's wait reads the
phase from the probe's notify state, which the probe sets as it loads: a cold launch is held
too, although the agent may not have heard the probe's hello when the app's window appears.
An app made inactive (Control Center) is not waited on. UIKit posts no "will resign active" to
an app that never became active, so one launched under a system alert stays entering: what ends
that wait is SpringBoard listing itself in front for its alert. Rotation needs no such wait:
the rotate op already waits for UIKit's orientation change, posted once the rotation's
animation is over, then for the screen to settle. A wait that ends with the app still entering
and in front (under an overlay SpringBoard does not list) says so (`appActive: false`), is
logged by the agent and written to the run's trace; it is also the iOS input for the
cross-platform swallowed-tap rule of issue #280, which the runner does not act on yet.

### Web

Before a tap, the engine normally reads its target again at 40 ms intervals until two reads
agree on where it is. On the web the page can vouch for that itself, and the engine then
skips those reads (`restVoucher` in `engine/find.go`, `AtRest` in `driver/web/screen.go`,
`tb.unrest` in `page.js`). The engine asks only about a target found in its latest read,
never one that went while the screen settled. The page vouches only when all of this holds:

- the page is settled, no finite animation is running, and no solid change was reported in
  the last 20 ms (a frame whose events may not have arrived yet);
- the target is in the top document, within 1 px of the bounds the engine read;
- neither it nor an ancestor (through slots and open shadow roots) has a running animation
  that changes more than colour or opacity, or has been marked restless; no ancestor is a
  registered custom element without an open shadow root, an `svg` or a `marquee`, whose
  motion the page cannot see;
- no layout-shift report of the last 150 ms names a rectangle that overlaps the target, and
  none was too large to attribute (five or more sources);
- no running animation on an in-flow element elsewhere in the document changes layout
  (anything but transforms, colour and opacity), since Chrome reports no shift under 3 px a
  frame; an absolutely or fixed positioned element pushes nothing, so its animations pass;
- no restless in-flow element changed its style in the last 150 ms.

Anything else (an element in a frame, a pulsing button, a list still moving) falls back to
the reads. Android and iOS have no voucher and always read.

An in-page script (installed before the page's own scripts, in every frame) reports DOM
mutations, input, scrolling and the start and end of finite CSS animations through a CDP
binding. Navigation and the page's own XHR/fetch requests come from CDP events. "Settled"
means: no change for 40 ms (two frames; 120 ms after typing, see below), no navigation, no
first-party request in flight (a request counts for at most 2 s; third-party ones only when
the last action started them, see below), no finite animation running (for at most 4 s past
the last change, `animGrace`), and no short timer pending. Cross-origin iframes are
attached through their own CDP sessions and get the same script.

Short timers and requests (issue #312): the script wraps `setTimeout` and `setInterval` and
reports how many callbacks due within 1 s are pending, per JavaScript context (a note that
is not a change; the page and a same-process iframe share a CDP session, so the host keys
counts by execution context and drops a context's when it is destroyed or its frame
detaches). One pending holds the page, and the page settles only 40 ms after the last one
ran, so an update in two phases (a click, then a timer that renders the rest; a debounced
search; a toast shown 100 ms later; a one-shot `setInterval`) is settled after its second
phase. So does every XHR/fetch the action started, third-party ones included (an API on its
own domain), until it is answered. This is what lets the quiet window be two frames instead
of 120 ms, the margin that used to cover such gaps (anything over 120 ms was missed anyway).

What keeps this from holding a page for good:
- Not counted: an interval's later ticks, long timers, a chain that keeps re-arming once it
  is 1 s old (a timer set from a counted timer's callback, or from the microtasks it ran, as
  an await-sleep loop does), and a recurring call site: one set again after its last
  callback ran with no input from the test in between, for 1 s (a countdown re-armed from a
  MessageChannel, an effect, a `requestAnimationFrame`, a fetch's `then` or an interval; a
  debounce, re-armed by each key, is never taken for one). A site found recurring stays so.
  The site is the stack from `setTimeout`'s caller up to its first frame that is not shared
  code (seen called from two different frames: a page's own timer wrapper, Sentry's or
  Zone.js's, or a sleep helper), so app timers that all pass through one wrapper line are
  told apart by where the app set them. A stack cut off with every frame shared cannot be
  told apart: its timer is always counted. A recurring site's timer set within 100 ms of the
  test's input and due within 120 ms still counts (the same component code can rotate a
  banner in the background and mount a tap's result: one site); a fast poller so costs a
  tap at most about 220 ms. `clearTimeout` and `clearInterval` both clear either kind of id,
  as in the browser.
- The cost: every short `setTimeout` takes the stack (capped at 12 frames by
  `Error.stackTraceLimit`, as V8 call-site objects through a `prepareStackTrace` set for the
  capture: no frame is formatted, and the page's own `prepareStackTrace` does not run), and
  the count goes to the host once per microtask checkpoint, only when it changed. Measured in
  headless Chrome, a `setTimeout` plus `clearTimeout` costs about 2 µs at stack depth 1,
  3.2 µs at depth 10 and 4.4 µs at depth 30, against 0.4 µs for a long timer, which takes no
  stack (and about 0.5 µs on main). That is about 0.3% of a CPU at 1,000 short timers a
  second. (Before batching and the structured capture it was about 8 µs at depth 10.)
- The cap: timers and the action's requests hold a settle at most 1.5 s (`softCap`) after
  the action (or the main frame's load) began, however often the page changes meanwhile.
  Before this cap was counted from the page's last change, and a countdown that changed the
  page every second held a tap for good. One exception: a short timer set within 150 ms of
  the end of a request the action started and the settle held for (a fetch that took 1.6 s,
  then `setTimeout(render, 60)`) still holds it, up to 5 s after the action (`lateCap`).
- `requestIdleCallback` is not counted: headless Chrome can leave one unrun for good.

Taps whose only effect is focus (issue #311): focus moving to the tapped element is a change
(`focusin`), but a tap on the element that already has the focus (a field tapped again, one
the page or the browser's validation focused) changes nothing the script reports, nor does
focus moving within one shadow root (`focusin` does not leave it then). Such a tap waited out
the whole 500 ms no-change window. After a tap the page reported no change for, the host asks
once whether the focused element (down through shadow roots) is the element at the tap's
point, or holds it with no control between them (`focusKeptJS`): that counts as the tap's
reaction, a change that holds the page like a request does, so what the tap started (a list
opened by a short timer) is still waited for before the next step reads the page. Never over
a frame, nor when the body has the focus, nor when the focus is in a closed shadow root (its
host shows it, with nothing to tell a button from a field). A tap that changes nothing, focus included, still
waits out the window. Such a tap settles no sooner than 150 ms after it (`focusQuietFloor`):
that covers what its click handler changes through something not tracked (a
`requestAnimationFrame` loop, a worker's reply, a `MessageChannel` chain) up to about 150 ms
later, which the no-change window covered before.

Microtask renders need nothing: they land before the next task, inside the quiet window. The
wrappers look native to the page (`name`, `length`, and `Function.prototype.toString`).

Typing is the exception: after `inputText` and `eraseText` the page settles on the old
120 ms window (`typingQuietWindow`), until the next action. A field's mask or formatter can
come through something not tracked (a `MessageChannel` chain, a `requestIdleCallback`) 60 ms
after the keys, and a read that does not wait, such as `copyTextFrom` right after, must see
it, as it did before (`typing_formats_test.go`). For every other action, the limit: a change
that comes more than 40 ms after the last one through something not tracked is not waited
for by the settle. A lookup that waits (`assertVisible`, `tapOn`) still sees it: it reads
again when that change settles.

A load that never ends (an image, ad pixel or analytics call that never answers holds the
load event back for good) stops counting as navigation once the page's DOM is ready
(`DOMContentLoaded`) and has not changed for 2 s: the page settles, and `launchApp` or
`openLink` returns, instead of waiting out the 30 s load timeout (issue #79). The trace says
the page is still loading. Before `DOMContentLoaded` a load counts however long it takes,
and so it does while a request that can still change the page is pending (up to the 30 s
load timeout): the site's own scripts and frames (an app's bundle builds the page), and
stylesheets and fonts from anywhere (a font moves text when it lands). What is given up on:
images, media, beacons and pings, and third-party scripts and frames (ads and analytics, the
requests usually left hanging); XHR and fetch have their own 2 s. "Not changed" counts the
page's own changes only, so a page polling its server is still given up on. A same-document
navigation on such a page (a history step back to a fragment starts a load of its own, with
no `DOMContentLoaded`) is given up on again the same way.

A JavaScript dialog (`alert`, `confirm`, `prompt`, a `beforeunload` "Leave site?") stops the
page's script until it is answered, so the driver answers each one as it opens, as a person
clicking through would: OK (`confirm()` returns true, `prompt()` its default text), and leave
the page. Each answer is a line in the run's trace (the dialog's type, its message and what
tb answered). A flow does not tap the dialog's buttons; it sees the page after the answer.

### Screens that never stop moving

A ticker, a stopwatch or a progress counter changes the UI forever, so "no change for
120 ms" never comes. Every change carries its source (the Android accessibility event's
source node, the web mutation's target element). A source that has changed continuously
(gaps under 400 ms) for 500 ms is **restless**: its changes still bump `seq`, so a lookup
waiting for new content re-reads, but they no longer hold the screen unsettled. A real
change (a new screen, a list loading) still has to go quiet before an action settles.
Endless CSS animations and Android indeterminate spinners send no change events at all. On
the web a CSS transition holds the page unsettled while it runs (up to 1 s), unless it only
changes a color (a hover, a completed item's text going gray): that moves and hides nothing.

A source found restless stays restless, so a ticker that paused while its screen was hidden
costs nothing when the screen comes back (web: the element; iOS: the layer, tagged with an
associated object so a new layer at a reused address does not inherit it; scroll views are
never kept). On Android only a view whose own text keeps changing is kept: when several views
change at once the platform reports their common parent, and a parent kept as restless could
hide a new screen coming into it.

Changes that follow the test's own input do not count towards a source's restless time (web:
within 400 ms of a key, click or drag): a list that grows with every Enter of a quick test is
not a ticker, and taking it for one would stop tb waiting for its next change.

On iOS a turn of the main run loop that delivered the end of a touch to the app (the phase
ended or cancelled; not a touch moving, and not one the probe withheld) is a change,
although every source in it is restless, when one of its sources had been still before it:
for over 150 ms, and over three times its own rhythm (the average of its gaps between
changes). Its band must have been still too (issue #309, `tbSrcEndTurn` in `TBTouchGuard.h`).
Seen on the bench, a counter's text layer changed in four turns as the device turned back to
portrait (63, 148 and 352 ms apart). That run counts as restless, so the tap's new count, 381
to 441 ms later and the only change of its turn, was tagged and went out restless. The tap
waited out its 1 s no-change window although it had worked.

A source's rhythm comes from the turns it changes in, with three exceptions:

- **A touch end's turn:** its change is the touch's. If it counted, the first tap's gap would
  hold the next taps on the same counter to over 1 s of stillness.
- **A crowded turn of 16 layers or more (a re-layout):** a rotation or a push lays the whole
  screen out again, so the gaps are the screen's. The counter's four changes were each in
  such a turn, so it had no rhythm of its own and only the 150 ms bound applied.
- **Except a crowded turn of layers known as restless before it:** that one does count. A
  layer is known as restless if it is tagged, or if its band was already restless at the
  band's previous change. That covers a layer SwiftUI replaces in a restless band, which is
  never tagged. Twenty price rows that update together, with a sparkline whose layer is
  replaced on every tick, are a crowded turn on every tick, yet learn their rhythm once the
  rows are tagged. A rotation's last turn, whose layers become restless only as it comes,
  teaches none.

So the end of a touch is not a change:

- when it comes with the tick of a source whose rhythm is known and the gap is within 3 times
  that rhythm. A 1 s clock tagged in an earlier burst needs a few ticks to learn its slower
  rhythm, and until then a tick that comes with a touch end counts.
- when it comes with a key the probe never saw. In a turn of restless sources, that is a new
  layer in a restless band: SwiftUI replaces a `TimelineView`'s layers every few frames.

A frame of an animation after a main thread stall of under 150 ms is not a change either. A
stall over 150 ms just before a touch end can make that turn count as a change: an accepted
trade-off.

The rule is cautious because a false change sends the next step on before the app's real
reaction. A layer whose address is reused can inherit its entry; at worst a change is missed.
A reaction that lands in a later turn than the touch's end (a `DispatchQueue.main.async`, a
network reply) on a source wrongly tagged still waits out the no-change window: not handled.

Faster detection was tried and dropped: taking per-frame changes as restless after 150 ms
would also take a scripted 300 ms slide-in for one, and let a tap land on a moving screen.

On iOS, a source that changes every frame (an animation, not a ticker) is restless only after
1 s, and a SwiftUI animation (presentation modifiers, followed per layer and key path, since
SwiftUI replaces the modifiers of a `repeatForever` animation every few seconds) only after
2.5 s, so a finite animation is waited out and only an endless one (a pulse, a rotating logo)
stops holding the screen. With tb's 10x faster animations (`-UIAnimationDragCoefficient 0.1`,
which SwiftUI follows too) these scale down, to no less than 500 ms and 1 s. A screen with an
endless SwiftUI animation so costs its first settle about 1 s; later ones do not wait for it.
SwiftUI also replaces some layers every few frames (a `TimelineView`'s progress bar), so a
source is also a band: the layers of one class at the same height in the same superlayer.

Android also watches the window's frames, for animations that send no events (a sheet
sliding in): a window that drew within the quiet window holds "settled" for up to 600 ms past
the last change. With animations off (`tb test` turns them off), apps' own animations end at
once, so frames drawn while a restless view is changing are that view's: then they do not
hold the screen. With animations on, they still do.

### Checking a state after a restore

A screen recreated by a configuration change (a turn, a fold, split screen, a window resized)
often shows a frame with no content first: the list empty, a spinner, a bare window. Its content comes a moment later, reloaded as it was, or
from the top of the list, its state lost. That frame is quiet: the device settles on it. A
check for absence judged on it passed (issue #284): a feed's composer, at the top of the
list, was "not visible" in the loading frame, and came back with the reload. The check was
right for that instant, and the flow went on believing the feed kept its place.

A wait for absence (`assertNotVisible`, a `notVisible` condition) so does not judge on such
a frame (`engine/reload.go`). It waits on two pieces of evidence together:

- **A new size.** The display's size, or the bounds of the app's bottom-most window, changed
  (a turn, a fold, split screen, a resized window), and no read since has shown content.
  Only a change of size counts: a dialog, a popup or a bottom sheet layered over the screen,
  a new Activity, a web page's new URL or title are judged at once, as before, whatever they
  show. So is the first screen a run reads, and a list emptied in place (its last item
  deleted). One more thing counts after a change of size only: Android can show the old
  window's content at the new size, settled, before its replacement is readable. A read that
  lists an app window without a root yet (the driver's `Screen.Unread`) is still loading, and
  the first replacement of the bottom-most app window after the change (the recreated
  Activity) is looked at afresh. Later replacements at that size are not.
- **No content,** in the bottom-most app window (a dialog's spinner is not the screen's): the
  window bare, a list with no rows (a RecyclerView, ListView or GridView with no children, or
  any scrollable or collection node without them), or an indeterminate spinner: Android's
  `ProgressBar` (Compose's progress indicators report as one) and iOS's `ActivityIndicator`
  or `ProgressIndicator`, with no progress value. A determinate bar says how far it is
  (Android's state description "40%" or "40 percent", iOS's value "40%"): it is an upload or
  a step indicator, not a load, and does not count.

It then waits by the device's events, like a lookup, and judges on the first read that shows
content. Once content has shown at a size, nothing more is waited for at it. The wait is
bounded: after 3 s with no content the screen is judged as it is, once per size change. That
is the cost of an empty state after a turn (an empty inbox, an endless spinner): it looks
like a reload, and costs up to 3 s once per turn. On iOS a turn swaps the size too, and
tables are always scrollable, so an empty table after a turn waits so once. The wait is
bounded by the check's own timeout too: a condition with no time to wait judges at once.
`assertVisible` needed nothing new: it already waits for its element.

What the runner cannot tell from the screen:

- **A load in two steps.** A screen that shows the restored content, then replaces it with a
  new load (an app that opens a new feed fragment over the one restored), shows content
  first: the rule above has ended by then, and a check between the two is right for that
  instant only.
- **A reload with no change of size.** A tab switch that comes back to a feed reset in
  `onResume`, a screen restored after its process died, a new Activity or page that loads:
  none changes the size, so none is waited for.
- **Any change still to come** from the network, or from the app's own timers.

tb does not add a blanket delay for these, and does not repair an app that loses its state.
The flow checks what the app says about itself:

1. **Wait for the app's own sign that its load is done**, for the window it is in now: a
   view that says so, ideally one that changes with each load (a load counter or a
   generation, `feed_load_generation` "Loaded 2"), with `extendedWaitUntil: {visible: ...}`.
   `waitForAnimationToEnd` and a still frame say nothing about a request in flight.
2. **Check identity by something unique.** A post's own id (`post_4711`), not an author's
   name that other posts share.
3. **Check the place after coming back to the same size.** Turn back before comparing an
   offset: the rows' heights differ between sizes.
4. **Check absence after presence.** `assertNotVisible` of the top of a list proves nothing
   before an `assertVisible` of what should be there.

The bench screen "Restored feed" (`tk_restore` on Android's Native screen,
[device/android/restored-feed.yaml](../bench/flows/device/android/restored-feed.yaml)) shows
a list empty with a spinner for 1 s after each turn, then reloads it from its top (its place
lost) or at the row that was at its top (kept). The flow checks both: the absence of the top
of the feed holds when the place was kept, and does not when it was lost.

## One tb per device

Two runners on one device replace each other's on-device agent and drive the same screen, so
both fail in confusing ways. `internal/devlock` gives a phone or simulator to one tb process at
a time: an flock(2) on a file per device in `~/.testbuddy/locks` (machine-wide, whatever
`TB_HOME` is; `TB_LOCK_DIR` overrides), holding who took it (command, pid, folder, start
time). The system drops the lock when its process exits, however it exits. The pool
(`tb test`) takes a device's lock the first time it hands the device to a flow and keeps it
for the run; a device another process holds is passed over for a free one, and a flow only
held devices could run fails at once naming the holder, or polls the lock every 0.5 s up to
`--wait-for-device` (another process's lock sends no event). The daemon takes the lock when a
session connects to a device and frees it on `tb close`, a dropped connection or exit; it also
refuses to open a device under a second session name. Browsers are not locked: each run
starts its own. When the daemon stops (`tb daemon stop`, its idle exit, SIGINT or SIGTERM) it
cancels the commands still running, then closes every session (10 s at most): a browser
session's Chrome and profile go, a phone's agent is kept for the next run. Sessions whose
connection dropped and that are still closing are among them. `tb daemon stop`, and a client
replacing a daemon from another build, return only once the daemon has finished: it closes the
stop command's connection last, so the next tb finds the devices free.

## Making sure an action lands

Taps are where a fast runner gets flaky: a runner that clicks the moment an element is
displayed clicks during transitions, and lands on the wrong thing now and then without
noticing (the bench's click instrument, `bench/clicks.py`, measures it). Before acting, tb:

- **Waits for a still screen**, then finds the element again (`findStable`), so the tap goes
  where the element ends up. Restless elements do not count against "still". A tap at a
  point has no element to find, but waits the same way for the last action's change to settle
  (issue #170: a tap on a popover still being presented is dropped).
- **Remembers recently visible targets**: the runner keeps up to 16 owned accessibility-tree
  snapshots for 30 seconds, gathered from normal reads (no extra screenshots or background
  polling). Trees larger than 8192 nodes are not retained. A missing, uniquely ID-selected
  clickable target can be recovered from a prior snapshot when its scroll container still
  exists and is the only scroll container on screen. After the initial lookup grace, tb uses
  the old position to choose a bounded scroll direction, then verifies the live element's
  ID, class, label, window and container before tapping its current position. Old coordinates
  are never tapped. Recovery attempts are explained in the debug trace.
  History is cleared on explicit navigation/app lifecycle commands and changes in windows,
  viewport, keyboard or app labels outside scroll containers. System-bar text changes do not
  reset app history. Identical-looking routes are not
  distinguishable without app-provided identity. CSS, indexed and relational selectors, unseen
  elements and multiple scroll containers do not use this recovery. A removed target still
  fails after the bounded search; history does not rewind app state.
- **Waits for the tap to take**: the UI must start changing within 1 s (both platforms), or
  the tap counts as having done nothing; the next command never reads the screen it left.
- **Picks the match a person can reach** (issue #282): when a selector matches several
  elements, one under a modal layer (below) ranks after all the others, then clickable ones
  first (as before), then, among equals, one under a bar after one that shows clear, then tree
  order. An overlay that repeats a label from the screen beneath it (a drawer's "Images" over
  a filter chip "Images", a dialog's "OK" over a page's) is usually later in the tree, so tree
  order alone picks the hidden one. "Under" is the cover rule below, in one place
  ([occlusion](../internal/occlusion)) for the matcher and the runner: something takes
  touches at the element's middle, or at three of its four quarters' middles. `index:` keeps
  its positional meaning. Every pick goes through the matcher: taps, assertions, input
  targets, `scrollUntilVisible`, `copyTextFrom`, and the parent of a `childOf:`. A change
  from before #282: of two equal matches (both clickable), one whose middle is under a bar (a
  sticky header, a toolbar) now loses to one that shows clear, where tb used to pick the first
  in the tree and drag it clear. On the web the same rules read the browser's hit test
  (issue #300, below): a drawer's item over a list row under its backdrop, a modal
  `<dialog>`'s "OK" over the page's, the one a person can reach is picked.
- **Steers clear of covers**: something drawn over the element where the tap would land takes
  the tap. The keyboard window; another app window above the element's (a dialog, a popup,
  picture-in-picture) where it draws; on Android a view after the element in the tree that
  takes touches (a sticky footer, a floating button) or a sticky section header; on iOS the
  navigation, tab and tool bars (drawn over content whatever their place in the tree), later
  controls, and a list's section header pinned over its rows (a plain SwiftUI List's: listed
  before the rows it covers, as on Android; one holding the whole row is a container, such as
  a collection's content view, and none, whatever its size). A window's scrim (a BottomSheetDialog's `touch_outside`, or a clickable node
  with no label and nothing in it filling a window that takes every touch) is no cover: a tap there
  dismisses the window, which a flow that taps through it means to do. Such a node that takes
  no clicks is a veil (a loading dialog, or one still mounting): a cover, waited for. A cover
  is a **bar** or a **modal layer**, and the rule is structural, not a share of the screen:
  - another app window is a modal layer when it takes every touch in its bounds: the window
    with input focus (a dialog, a sheet shown as a window). One without focus
    (picture-in-picture, an autocomplete popup) takes only what it draws, as a bar;
  - in the element's own window, the layer is the branch holding the cover below the nearest
    container of both. It is a modal layer when it holds all of what shows of the element,
    draws over most of it (5 of 9 points), and neither it nor its only child is a strip across
    the viewport (as wide as the element's list, at most a quarter of its height: a toolbar, a
    tab bar, a footer, a mini-player). So a drawer at any screen width, an in-window sheet
    (its full-width rows are its content, not strips), a portal's backdrop and dialog are
    modal layers; a see-through frame holding a floating button (it draws little over the
    element) or a mini-player (a strip, its only child) is not. On iOS the agent moves every
    Keyboard element into a keyboard window of its own, so keyboard views left in the app's
    window are untyped. The keyboard's own window stays in the app's tree, its host (the
    prediction bar, the keys' place, the emoji and dictation buttons) holding the listed
    keyboard window's frame, across the screen, from just above it: that host is the
    keyboard, a bar (tb hides it). With the keyboard up and no keyboard window listed, a layer
    across the bottom of the screen and at most two thirds of its height is taken for it. A
    layer holding the focused field the keyboard types into (a sheet with a search field) is
    never the keyboard;
  - on the web, a page's element order is not its drawing order, so the tree says nothing:
    the browser's hit test, read with the screen (`ui.Node.Covers`, issue #300), says what
    covers the element at each sampled point. The cover's branch is a modal layer when one of
    it is shown modal (a `<dialog>` opened with `showModal`, `aria-modal="true"`), or is fixed
    or sticky, holds all of what shows of the element and is no strip across the viewport (a
    drawer, a backdrop, a full-page cover); else it is a bar (a sticky header, a cookie bar, a
    toast over part of a card, a floating button). A modal layer with nothing in it to tap (a
    loading overlay) is a veil. A fixed or sticky layer not shown modal (a toast holding the
    element) ranks as modal but may go by itself: the tap waits for it up to the whole lookup
    timeout, as for a veil; only one shown modal gets the 2 s cap. The page itself, which the
    tree does not list as a scrolling element, is the list a bar is dragged clear of, and only
    for a cover whose branch is fixed or sticky: one in the page's flow (a stretched link over
    a card) scrolls with the element, so no drag. A cross-origin frame's elements are
    hit-tested twice (issue #315): in their own frame (its `hitPass`), and in the page
    (`frameHits`), where what the page or a same-origin frame around it draws over the frame
    shows. The tap's own check (awaitHitClear) asks the page too, against the frame element,
    and both ignore a point outside the frame element's box. The frame element is listed as
    scrolling, so what of the frame lies outside its view is clipped (`ClipRect`) as a row
    out of its list: not on screen until the frame is scrolled to it.
    Known gap: a frame scaled or rotated by a transform is spliced as if only moved.

  Under a bar, an element in a list is dragged just clear (up to 2 drags, no fling), else
  tapped on the largest part that shows. Under a modal layer nothing is dragged (that would
  scroll the content under it, or close it through its scrim): tb waits on change events for
  the layer to go (up to 2 s, within the lookup timeout; a drawer closing; a veil gets the
  whole lookup timeout, as a loading overlay does). Still under it,
  the step fails, `<selector> is under <cover>` (an optional step is skipped): a tap would land
  on the layer, on whatever is there. A plain label over it takes no touches and is no cover.
  On the web the browser's hit test is asked again at the tap point just before the tap
  (`elementFromPoint`, shadow roots and same-origin frames followed): while what it reaches
  there is not the element, inside it or around it, tb waits on change events for the cover to
  go.
- **Waits for the target to rest**: motion that sends no events (a view sliding or springing
  in: Android reports no change for a new position, and iOS animations play in the render
  server) can leave a "settled" screen with the target still moving. Before acting tb reads it
  again 40 ms later and, while it keeps moving, again, until two reads agree (up to 2 s); a
  lookup whose own two reads already agreed skips this. One exception, a target that pulses
  in place without end, which no two reads ever agree on (issue #357): when its size turns
  back twice (grows, shrinks, grows), each turn by more than rounding, while every read keeps
  its centre within 1/1600 of the screen's long side of the first read (0.5 pt on an iPhone,
  the iOS probe's own slack for "moved"; 1.5 px on a 2400 px Android phone), and it stays at
  least half its largest size, tb taps that centre at once, about one pulse period in. A
  centre that strays (sliding in, scrolling, a pulse that travels) starts the count over, and
  a size that only grows (a scale-in) never turns, so both are waited for as before. Its
  limits: a wobble in place (the centre swings, the size does not) still waits up to 2 s, and
  a spring that rings in place (overshoot, undershoot, overshoot) is tapped mid-ring, on its
  centre. On iOS the probe's guard still checks the centre at the touch (issue #103). A read that picks another match (a
  drawer slid in, with few or no events, and its row now covers the first pick) starts over
  with that one as the target: it too must come to rest (issue #282). "Another" is told by
  place in the tree (type and id up to the root, and position among its siblings from the
  nearest list up: a row's place in its list changes as rows recycle or a banner comes in),
  not bounds, which move.
- **Waits out a loading overlay**: apps lay a see-through layer with a spinner over a
  screen while it loads; the element shows through and stays in the tree, but the layer takes
  the touches. A node at the element's center, outside it and not one of its containers, that
  is a spinner (`ProgressBar`, which Compose's indicators report too) or holds one is such a
  layer on Android. On iOS a veil can expose an activity indicator with the bounds of the
  whole overlay, or a compact indicator inside a separate container. The runner waits
  within the lookup budget when that indicator or its dedicated container covers the
  target, then finds the element again.
- **Waits out a cover that left the tree but is still drawn** (Android, iOS): a screen, sheet
  or list closing over another can leave the accessibility tree at once and stay drawn, still,
  and taking touches for a while (a React Native screen closing while its JavaScript thread is
  busy). What was under it is listed at once, and no event says the cover is still there; only
  the pixels do. A tap on an element in a container drawn over other listed elements (Android
  reports the drawing order; on iOS two such elements are needed) takes a quarter-size
  screenshot first. When the next tap's target was under that cover and the cover is no longer
  listed, the screen where the tap would land is compared with that screenshot: unchanged, the
  cover is still drawn there, and tb waits on change events and 150 ms looks until it changes
  (up to 3 s, then taps anyway). A cover really gone shows what is under it at once: no wait.
  Other taps take no screenshot.
- **Gives a disabled target up to 3 s to turn on** (a button waiting for its form to validate),
  unless the selector asks about `enabled` itself; then taps it anyway.
- **Holds iOS taps per control**: 10 ms (React Native cancels a press when a nearby scroll view
  moves during a longer touch), 20 ms for switches and other tracking controls, alert and
  sheet buttons and taps at a point (a UISwitch needs ~17 ms).
- **Sends an iOS double tap as one gesture** with two 100 ms contacts starting 200 ms apart.
  The longer contacts give press handlers in scrollable rows time to recognize both taps.
- **Keeps two iOS taps on one spot apart**: a tap or double tap within 60 pt of the last one
  is sent only 450 ms after the last one was confirmed (the agent's settle wait after it
  counts). UIKit takes a touch within 350 ms of the last one, near it, as that tap's second:
  two `tapOn` steps on a WKWebView's button were its double-tap zoom, and lost a click (issue
  #212). Only a tap inside a web view or map waits (issue #264): the screen read since the
  last tap (the step's own) has a web view (a Safari view's window too) or map under the
  point, or no read came since. Measured, the page zoomed on pairs up to 45 pt apart and never
  at 50 pt; native buttons tapped 0-51 pt apart (the navigation scenario) do not wait. Other
  native double-tap recognizers (zoomable scroll views, PDFKit, `.onTapGesture(count: 2)`)
  are not covered, as before #227. A tap elsewhere does not wait, nor does a `repeat`
  tap after the first (the flow's `delay` times those); a long press or swipe ends the
  sequence.
- **Sends an Android double tap on the agent's clock**: two 100 ms contacts, the second DOWN
  80 ms after the first UP, in one request. Those times are in the events' stamps: each
  contact's DOWN and UP go in together, stamped in the past, and in real time one 120 ms pause
  separates the taps. That is past the 40 ms timer Flutter's onDoubleTap starts on the first
  DOWN, and leaves room in a 300 ms click window for a late-waking agent thread (issue #144).
  Only the last UP waits for the app to handle it, so a slow app cannot stretch the taps
  either (issue #89). A double tap within 160 ms of another gesture first waits up to that
  long, so its back-dated first DOWN comes after the last event.
- **Checks Android typing at the field**, one-character text included: with no field focused
  yet it waits in CI mode (on events, up to 1 s) for one, and elsewhere leaves the text to the
  host's own guard at once; its first key must change the focused field
  within 1 s, or it is typed once more (after an Enter that moves focus, the keyboard can still
  be connecting to the next field and drops it), but only on proof that it was lost: the field's app sent an
  accessibility event of its own UI after the key, and the field still did not show it a
  per-key wait after that event (frames are no proof: a spinner draws while the UI thread is
  stalled, and Flutter's SurfaceView frames are not counted). A stalled app sends nothing and
  may show the key later, so a native field with no such proof
  fails ("the field did not show the first key") rather than get the key twice (issue #299).
  If it still shows no change, the rest is
  typed as before; a native text field that shows no change at all after the whole text fails
  the step ("no field took the text") instead of passing with nothing typed. A field that
  rejects only some characters (a filter, a digits-only field) still passes (issue #97).
  A native text field must end up holding the text, case and the app's rejected keys aside
  (issue #279): a field that rewrites what is typed (upper-casing, a mask) restarts its input
  on each key, and a key sent before that is through overwrites the one ahead of it. A field
  that does not show the first key as typed gets the rest one key at a time, each once the
  field shows the one before (no fixed sleeps; a field that shows its first key as typed keeps
  the chunks, which get no verdict: a field only behind, such as a Flutter field, looks the
  same as one that lost keys, issue #297). A first key with no case is followed one key at a
  time until a letter shows as typed, a key is rewritten, or a filter drops a key; in a phone,
  number or date field (a formatter's) letter-less keys are followed too, until a rewrite
  (issue #299). Keys typed one at a time and still lost, once the
  text has stayed the same for the whole wait, are typed again once, from the first one
  missing, each key checked to add only itself, and a field
  still missing them fails the step: `the field holds "QUIK BROWN FOX", expected "quick brown
  fox"` (`docs/protocol.md`, "Android checked typing").
  `eraseText` has a postcondition of the same kind (issue #289): the field holds its old text
  less the erased end. The agent always puts the caret at the end first and waits until the
  field shows it there (a Compose field moves it a frame after it takes the selection action,
  and DELs sent before that deleted at the caret a tap left mid-text), sends the DELs, reads
  the field back, puts it right once when what is left is what failed DELs leave (empty by a
  text set for a full erase; a leftover end deleted one repair DEL at a time; masks and
  formatters get no verdict), and fails the step with
  `erasing: the field holds "X", expected "Y"` when it is still wrong. On the web, the caret
  goes to the end too (`setSelectionRange`, else the End key). On iOS (issue #301), XCTest has
  no selection action and reports no caret: the agent sends the down arrow, which takes the
  caret a line down and from the last line to the end, once for every line the text can take
  (each its own event record; ⌘ shortcuts and Control-E did not reach the end), then the DELs,
  and reads back and repairs by the same rules, a repair being DELs from the end (XCTest cannot
  set a field's text).
- **Answers system dialogs** a lookup finds: Android's "isn't responding" / "keeps stopping"
  (Wait the first time, Close app if it comes back; the button ids are the same in every
  language), and iOS's notifications alert as launchApp's permissions say (`unset` leaves it).
- **Types on iOS once the field shows the first character** (not on just any change: a ticker
  is no sign the keyboard is ready), and types at the slow rate when no field reports focus.
- **Sends no iOS device event while an earlier one is unconfirmed** (issue #286): testmanagerd
  synthesizes one event at a time and confirms a tap ~215 ms after it starts, while the agent
  answers the tap once the app reports its touches completed (~20 ms). A Home press sent in
  between was refused ("only one gesture can be performed at a time"). Every XCTest call that
  makes testmanagerd act goes through one gate in the agent (`InputGate.swift`): played records,
  the Home, Lock and volume buttons, the orientation, an app's launch, activation and
  termination, and typing's `XCUIElement.tap()`. It waits only while an event is unconfirmed,
  bounded by the op's deadline; one that did not start is a transient error (nothing was sent).
  An event is the gate's from before it is sent until it is confirmed, so a call the op gave up
  on that still runs on the main thread holds the next one too.
  XCTest reports such failures only as an XCTIssue, which the agent never records (that would
  end its test): an op never answers ok over a fatal one raised during it (`Issues.swift`, an
  allowlist of failed device events and app lifecycle calls; QoS warnings and the reads the
  agent handles itself are only logged). Each op has a generation and each gated call runs
  under its op's: an issue raised late by an earlier op's abandoned call is only logged, and an
  issue is transient only when raised inside the op's own call, so the host's CI retry never
  presses twice. After `pressKey: home` the host also checks that
  SpringBoard came to the front (3 s at most), and a `pressKey` failure fails the step: only a
  key iOS lacks (back, an Android-only key) does nothing there (`driver.ErrNoSuchKey`). So
  `pressKey: lock` on a runtime without XCUIDevice's `pressLockButton` now fails the step.
- **Does not pass a tap that did not happen** (iOS, probed apps): a touch withheld because its
  target moved after the agent read it (issue #103), or one the app received and cancelled
  before it ended (issue #131), fails the step and says so. In CI mode tb taps again instead:
  once on the target found again at rest after a withheld touch, up to twice after cancelled
  ones. A touch withheld because its point was off the target is re-aimed once in either mode.
- **Sends again a tap that provably changed nothing** (issue #280; every platform, CI mode or
  not; `engine/tap_swallowed.go`). A touch can be lost before it reaches what it aimed at,
  and the app then shows nothing of it: Android's permission dialogs, and apps' dialogs guarded
  against taps meant for the screen under them, take no touch while they come in. The shared
  predicate, checked again just before each replay: the settle was "nothing changed" and no
  view reported a click; the agent's click count (Android) has not moved since the tap, since
  a view's click can come after the reply; what the screen lists is exactly as the tap found
  it (only the status bar's own tickers may change: a node of an Android system window whose
  text and description are only a time, and SystemUI's cell signal, Wi-Fi and battery; a
  notification's icon in the bar counts); and the target is
  found again at the same bounds. Those checks alone would also pass a press that acts late
  and draws nothing (a request sent; a Compose `clickable` reports no click to count), which a
  second tap would send twice, so a platform signal must say why the touch could have been
  lost:
  - Android: the touch was the first input (touch, swipe or key) a window ever got, that
    window came in over the app (`windowOver`), and it is under 1.5 s old (a dialog's guard
    lasts about a second). Over the app means: no Activity opened the window (the class of
    its window-state event is not an Activity its package declares, asked of the package
    manager): a Dialog, a bottom sheet (whose window covers the display), a popup; and it came
    while a window of its own package, or of the package the last input went to, was listed.
    Neither size nor the windows listed under it can tell: split screen, freeform windows and
    landscape with 3-button navigation make an Activity smaller than the display, and a modal
    dialog takes its Activity's window off the list while it is up. One Activity qualifies:
    one of another package than the last input's, whose window came while a window of that
    package was listed, lies inset on every side within that window's bounds, and whose
    coming took that window off the list (a touch-modal Activity floating on the app):
    Android's runtime permission dialog, the permission controller's
    GrantPermissionsActivity (issue #317; seen on an emulator, the app's window drops off the
    list under it, so the agent keeps each window's last listed bounds), and likewise account
    pickers, "Open with" and billing dialogs. A replay there still needs the full proof; the
    risk left is a button there that acts late, draws nothing and reports no click. No other
    Activity does: the app's own, whatever its style (a new screen), another app launched
    (covering the app's window), beside it (split screen) or cascaded inside it in freeform
    or desktop windowing (the app's window stays listed); nor does a window whose opening the
    agent did not see. It fails closed: any window-state event of the window (for the floating Activity above,
    any but its own, sent again) naming an Activity, a class that cannot be checked, a view's class (a drawer's or pane's
    event), or a first event more than 1 s from the window's coming makes it a screen. An
    Activity's known way of losing a touch (NO_INPUT_CHANNEL)
    is reported as `notInjected` (issue #204). The agent remembers
    every window id that took input; the app's own window, back after a modal closed, is
    never new again, even when a full-screen dialog dropped it from the window list meanwhile
    (seen on an emulator: listed again, with its id, when the dialog closed). "The window
    changed since the last touch" would retry that one. Window ids only grow, so after an
    agent restart a window that was there but hidden is not taken for a new one;
  - iOS: the touch went to an app still on its way to the foreground (`appActive: false`,
    issue #290). A guarded tap qualifies only when its receipt saw no touch (`touch:
    "none"`): one that ended reached the app. An unguarded tap has no receipt: only the
    predicate guards it (a touch that landed elsewhere and acted there changes the screen).

  Either is tapped again at the first tap's point 300 ms later, at most twice more.
  - iOS: a button shows every touch it gets (UIKit highlights it, SwiftUI dims it). One that
    showed nothing was not reached: something tb cannot see took the touch (a loading veil
    hidden from accessibility). Tapped again each time the screen changes, until a tap gets a
    reaction or the lookup timeout runs out (unguarded taps on enabled buttons). A button that
    is a whole list row (it fills its cell, within 2 pt, and nothing else in the cell takes
    touches: a SwiftUI List's Button row, whose cell UIKit highlights on every touch) is also
    tapped again at most twice once the screen has stayed still for 1 s (a touch lost to a
    passing state, which no change follows), and its step fails ("no tap reached …") when no
    tap got through. Other buttons get neither, and their step passes as before: a button
    inside a row (SwiftUI's borderless one) does not highlight its cell, nor does every cell,
    and Flutter's, React Native's and custom-drawn buttons may show tb nothing of a touch.
    Since issue #280 it is tapped at the first tap's point, and not at all once the target
    moved (before, at the center of the button found again).

  `retryTapIfNoChange: false` turns all of them off; `true` still sends one more tap at once
  first (Maestro's option). Known limits: a press in a dialog, sheet or popup, its window's
  first input within 1.5 s of it opening, that acts late and draws nothing gets the second tap;
  a guarded dialog-styled Activity (Android's own permission dialog) gets none.
- **Sends again an iOS tap the app never got** (issue #334; CI mode only, a CI allowance as
  #103's and #131's). testmanagerd, and the agent before this, took any process's "touches
  completed" as the tap's: SpringBoard's too (pid 1716 in the CI log, the process that rules
  on every touch). UIKit drops the touches an app gets while it presents a screen (seen in CI:
  a tap during a full-screen cover's presentation; SpringBoard reported it completed, the app
  never did), and the presentation still moving made the settle "the screen changed", so
  #280's replay never applied. The agent now judges a tap's or double tap's touches
  (`Delivery` in `Gestures.swift`). The app's own report (testmanagerd's user-testing
  notification) from the last lift on is delivery, and so is one from any process but
  SpringBoard (told by its pid): a process whose view is in the app's window (the photo picker,
  an in-app Safari view, the share sheet) took the touch. Only SpringBoard's report, with none
  from any other process, can lead to "not delivered", and only on proof the app ran on past
  the touch: the agent asks the app to say when its run loop is idle (XCTest's
  `notifyWhenRunLoopIdle`), 250 ms after SpringBoard's report and again 500 ms after the first
  answer, and both answers come within 100 ms of their asks, with no report from the app all
  along. Those answers come back over the automation session, not testmanagerd's relay that
  carries the app's report, so their order is not the report's: a late answer (the app was
  busy, maybe stalled with the touch queued) makes the verdict unknown at once, and after a
  prompt first answer the report, posted before it, has the 500 ms to arrive. The app's other
  posts (a view appearing; the probe's commits, over notifyd) are no proof: a commit can come
  just before a stall. A stalled app is never judged: unknown, and unknown is never sent again.
  The agent works the verdict out from the touch on, off the op's thread, while the host waits
  for the tap's settle; the tap's reply carries a token (each agent's tokens start at a random
  base, so one kept across an agent restart names nothing), and in CI mode the host asks for
  the verdict (op `delivery`) after the settle, only for a tap nothing says reached the app (no
  probe receipt, no control's action) on an element of the app's own window (not a point, a
  keyboard key or a system window's element: the app in front never gets those touches, as it
  should). Outside CI mode the host never asks, and says so on each touch (`ci`), so the agent
  tracks nothing. A verdict other than "delivered" is written to the trace with what it rests
  on (SpringBoard's report, the idle answers' lags; "no verdict in time" when the host's wait
  ran out first, with what the agent had seen by then), and the agent logs an app's report that
  comes after a "not delivered": a false one can be told from CI's artifacts. The ask adds at
  most 1.5 s to a step (its bound); the agent decides by 1.2 s after SpringBoard's report at the latest (unknown), about
  0.8 s for "not delivered", at once when the app reported. Such a tap is found again once the
  screen settles, with #131's checks (the same element at the same place in the tree, not a
  twin with the same text on a screen presented since; `findUnderKeyboard`, `bringBack`), and
  sent again the same way, at most twice; a replay withheld or cancelled is handled as the
  first touch (`engine/tap.go`, `engine/tap_undelivered.go`). #280's replay does not follow
  one. Swipes in general are not sent again: a second swipe can turn two pages (issue #337).
  scrollUntilVisible's drags and flings are (issue #111, CI mode only): one that left its list
  unmoved (a drag 500 ms after it returned, a fling whose settle saw no change) is asked about,
  and sent again at once, the same swipe, only on "not delivered", only when a read taken
  right before still shows the list where it was when the swipe began, and at most twice in a
  row; it then counts neither toward the 2 s wait for a change nor toward flinging. "Unknown"
  and "delivered" count as delivered. A swipe no process reported (the agent's `unconfirmed`:
  testmanagerd confirmed it once its own 5 s wait ran out) is always unknown: that late
  confirmation does not show the system routed the touches, which may still land after a
  second swipe. Only SpringBoard's report, as for taps, can lead to "not delivered".
- **Looks again at an iOS button no control confirmed** (CI mode only: seen as a CI flake;
  elsewhere the tap stands at once, as before; SwiftUI's buttons report no action): SwiftUI
  sends a touch to a new layout at once, but the frames tb and the probe read show the old one
  for up to ~280 ms, so a touch just after a layout shift is reported on the target while it
  lands on what replaced it (issue #149). Only when the agent saw the UI make a solid change
  (not a ticker's) between the read the tap aimed from and the touch (`changedSinceRead`): on a
  still screen, a button that moves on its own tap (an "Add row" below its rows) is never
  looked at again. Then, 500 ms after the touch, tb reads the target again: still under the
  point, or gone (removed, out of view, on another screen), the tap stands; it is never
  scrolled after. Moved off the point, with no sign the tap took, the step fails, saying so
  (`tap at (x, y): the target moved from under the tap (now at …); the app may not have taken
  it`). It is never tapped a second time: on a screen that never stops making solid changes
  (bench Animations) the look always runs, and there "the tap took and its button moved"
  cannot be told for sure from "the button moved just before the touch", so a second tap could
  act twice. Signs the tap took: the next assertion already holds, the result beside it
  changed, its own label, value, state or focus changed, or new content lies where it was,
  compared with the read the tap aimed from (any node, a plain text included: a row the tap
  added above an "Add row" button; content that was already there and only moved does not
  count). A banner that came just before the touch and whose own frame lies where the target
  was looks just like such a row: the tap stands then too, as on main, rather than failing a
  tap that took. A next assertion already true ends the look at once. Known limit: a tap that
  took just before its button moved, whose only effect is far from it (a status line) and
  with no plain `assertVisible`/`assertNotVisible` right after it (an optional one does not
  count), fails the step although it took. The common case: a newest-first list, whose "Add"
  inserts its row at the top and pushes the button down. What then slides into the button's
  old frame is an older row, already listed (same kind, id and label), so it is not new
  content, and the tap that took fails the step. Only in CI mode, on a screen that changed
  between the read and the touch, and with no plain assertion right after the tap.

## What CI mode changes

`internal/ci` says whether tb runs in CI (`TB_CI=1` or `0` decides; unset, `CI=true`). CI
runners are slower than a developer's machine, and some fixes for flakes seen there give the
device more time or a second try. Each applies only in CI mode, with a comment at its gate
saying so; elsewhere tb behaves and times as before the fix:

| Allowance | Where | Outside CI |
|---|---|---|
| iOS first screen read after a launch: 70 s (XCTest waits up to 60 s for a new app) | `driver/ios/apps.go`, `screen.go` | 30 s |
| iOS launch: wait on, and ask up to three times about, an app whose accessibility has not answered yet (issues #85, #126) | `driver/ios/apps.go`, iOS agent `LaunchWait.swift` | One ask (a late answer is asked once more, as before); the agent's error fails the launch |
| Listing booted simulators: 60 s | `device/discover.go` | 10 s |
| iOS swipe from an element rests 200 ms before it moves and creeps the last 8 pt over 1.5 s before it lifts (issues #127, #182); so does a mostly sideways swipe between two points that starts on a slider's thumb (issue #139) | `engine/swipe.go` | No rest |
| iOS swipe that drags a slider's thumb sideways: a slider left short of where the drag ended (by more than 18 % of its track) is dragged again from its thumb, up to twice, when the drag moved it toward the end or not at all; not again once a drag again leaves it where it was, and never a disabled slider, one under a window that came up, or from a thumb within 20 pt of the screen's edge (issue #139) | `engine/swipe_slider.go` | No check |
| A lookup that reaches its deadline while the device is silent reads the screen once more (issue #92), and so does a wait for an element to go (`assertNotVisible`, `notVisible` conditions; issue #96) | `engine/find.go` | Judged on the screen in hand |
| An iOS lookup or wait for an element to go that finds SpringBoard alone in front of the flow's app (the home screen or the app switcher) gives the app 10 s to come back before it fails, naming what is in front; a failed query of the app in front reads the last app seen in front, or asks again twice, instead of SpringBoard (issue #142) | `engine/away.go`, `driver/ios/screen.go`, iOS agent `Front.swift`, `Tree.swift` | 5 s; a failed query reads SpringBoard |
| A tap whose target went out of sight and is scrolled back stops scrolling once the screen it was on is gone (its list gone, the app's windows changed, or all its labels outside lists replaced; confirmed on a fresh read), and the tap passes: the screen the tap opened came (issue #141) | `engine/tap_target.go` (`screenLeftGuard`), `engine/scroll.go` | The scroll back goes on for its time, and the tap fails as not brought back |
| `takeScreenshot` with `cropOn`: up to 3 shots when the element moves as it is taken (issue #43) | `engine/screenshots.go` | One shot; an element that moved fails the command, saying so |
| iOS tap withheld because the target moved: found again and tapped again (issue #103) | `engine/tap.go` | The step fails: the target was moving |
| iOS tap cancelled before it ended: tapped again, up to twice (issue #131) | `engine/tap.go` | The step fails: the touch was cancelled |
| iOS tap on a button no control confirmed (SwiftUI), when the UI changed between the read the tap aimed from and the touch: the target is read again 500 ms after the touch, and the step fails, saying so, when it moved off the point with no sign the tap took (new content where it was counts as one); never a second tap (issue #149) | `engine/tap.go`, `engine/tap_recovery.go` (`tapShiftedButton`) | The tap stands at once |
| iOS swipe or drag: played once SpringBoard answers promptly that its main run loop is idle (at most 3 s), since a SpringBoard that is behind holds the app's gesture recognizers and a swipe can lift before a pager moved (issue #137). So do the agent's own hideKeyboard swipes (`"ci"` on `hideKeyboard`) | iOS agent `Gestures.swift` (`waitsForSystem`), `Input.swift`; `driver/ios/input.go` | Played at once |
| iOS tap on a switch (an enabled `Switch`, `Toggle` or `CheckBox`; not with `retryTapIfNoChange`, nor when its control confirmed the tap): read again on change events until 1 s after the touch or 500 ms after the tap's reply, whichever is later (once, 500 ms past a read that took over 1 s); still in place with its old value, and nothing else on screen changed, it is tapped once more at the same point, that touch held 200 ms so a stall still going on cannot batch it too. A UISwitch (a SwiftUI Toggle's) ignores a touch whose down and up the app gets in one batch, as when its main thread is busy for 40 ms or more across the 20 ms touch; the press still redraws, so "the screen changed" alone passed the lost tap (issue #250). Its value moved, it moved or went, or anything else changed, and the tap stands: a tap that took is never sent again. Known limit: a switch whose value the app sets asynchronously after that wait (a network call) gets the second tap and turns back | `engine/tap.go`, `engine/tap_switch.go` (`confirmSwitchTap`) | The tap stands at once |
| Android tap into a window just added: held until the window is 400 ms old, so its input channel is up (issue #204) | Android agent `Ops.kt` (`awaitInputWindow`), `driver/android/input.go` | Sent at once |
| Android tap whose DOWN the platform refused (nothing else sent: no app saw it): sent again once (issue #204) | `engine/tap.go` | The step fails, saying the platform refused the touch |
| Android `launchApp` whose app is not in front 5 s after the start: the `am start` line is sent once more, within the same 20 s, as a start that keeps the task the first start made (issues #274, #281) | `driver/android/apps.go` (`startApp`) | One start and one 20 s wait; the error says what `am start` answered and what was in front |
| A tap with no click whose row is then gone from a list that otherwise did not change: taken to be opening its screen (settled up to 500 ms, read again), not scrolled back for (issue #141) | `engine/tap_recovery.go` (`wentInPlace`) | Scrolled back for, as a row pushed out of view |
| iOS type/erase: the field is refocused by a touch (no XCTest idle wait), and a request that gave up before any key is asked once more (issue #46) | iOS agent `Typing.swift`, `driver/ios/input.go` | `XCUIElement.tap()`, bounded by the op's deadline; no second ask |
| iOS screen read, key and hideKeyboard that the agent gave up on because the app did not answer accessibility (nothing read or sent) are asked once more (issue #130) | `driver/ios/screen.go`, `driver/ios/input.go` | The agent's error, which says what it waited for, fails the step |
| A find, scroll (`scrollUntilVisible`, `scrollUntilVisibleIn`) or assert wait (`assertVisible`, `assertNotVisible`, `extendedWaitUntil`, conditions) that reaches its deadline after the device stalled for 10 s or more during that wait (`driver.StallReporter`, issue #237; a stall before the wait began, earlier in its step, does not count) is given the stalled time from then on, capped at the wait's own timeout, once per step: the step runs at most min(stall, timeout) longer, plus the overrun of the read in flight at the deadline. A step inside `runFlow`, `repeat` or `retry` counts on its own, and the container gets none. The trace says "giving the step 20.0 s more, once (CI mode)", and a step that still fails says it had that time (issue #243). `bench/checks/ios-no-stall-grace.sh` checks that a healthy run never gets it, and the iOS e2e job warns for each step that got it | `engine/stall.go` (`stallGrace`), `engine/find.go`, `engine/scroll.go` | The step fails at its deadline, naming the stall |
| Android checked typing waits up to 1 s for a field to take the focus (issue #97) | Android agent `Input.kt` | The host's guard at once |
| Android checked typing, one key at a time into a field that rewrites what is typed (and the repair of keys lost): each key and DEL waits up to 1 s for the field to show it, and the text at the end is waited for as long; the host allows for it in the reply's time (issue #279) | Android agent `Input.kt` (`"ci"` on `type`), `driver/android/input.go` (`checkedTypingBudget`) | 300 ms |
| Android erasing: the field is read back until right or still for 1 s (up to 3 s), and each DEL of its one repair waits up to 1 s; the host allows for it in the reply's time (issue #289) | Android agent `Input.kt` (`"ci"` on `erase`), `driver/android/input.go` (`eraseBudget`) | 300 ms |
| iOS erasing, the same (issue #301) | iOS agent `Typing.swift` (`"ci"` on `erase`), `driver/ios/input.go` (`eraseBudget`) | 300 ms |
| `waitForAnimationToEnd` on Android and iOS: the screen must be still for at least 3 times the longest gap between its screenshots, so an app that stops drawing on a starved emulator (about as long as a screenshot takes) is not taken for still (issue #136) | `engine/animation.go` | 250 ms |
| Web: a page whose DOM is ready but whose load never ends is waited on until its DOM has been still for 5 s, since a slow runner's page scripts arrive later (issue #79) | `driver/web/events.go` | 2 s |
| Android `hideKeyboard` with no keyboard up yet, and none seen since the last tap, waits for one still coming up until 2.5 s after the last action or the screen's last change (at most 5 s), and closes it (issue #175) | `driver/android/input.go`, Android agent `Ops.kt` | 1 s (at most 2 s) |
| An agent that says hello and then lets 3 s pass without answering `info` is asked again, on a new connection, with 12 s, so a slow device is not taken for a stuck one; an emulator that misses both (Android itself stuck) is restarted once per run when a flow opens it, and the agent started again; the reboot ends `screenrecord` and drops other sessions' forwards on that serial (issue #217). A reopen of a lost emulator mid-run (see "When the connection drops") allows 3 min more for that restart (issue #101) | `driver/android/android.go`, `orchestrate/pool.go` (`reopenWithin`) | One ask: the start fails, and the error says to restart it; a reopen gets 3 min |
| iOS reconnect after a dropped runner connection, a runner restart included: 2 min, as a runner can take a minute to start on a slow CI Mac (issue #53) | `driver/ios/connection.go` (`reconnectBudget`) | 60 s (`reconnectFor`) |
| Android reconnect after a dropped agent connection: 90 s, as a CI emulator can go offline for about a minute under load; a drop it gave up on is still tried once more by a later request (issue #101) | `driver/android/android.go` (`reconnectWindow`) | 45 s (`reconnectFor`) |

CI mode also turns on the iOS gesture trace (issue #337; "iOS gesture trace", below), a
diagnostic that changes no input and no wait.

The agents cannot read the host's environment: the host sends `"ci": true` on the requests
concerned (`docs/protocol.md`, "CI mode"). What stays on everywhere: detecting and reporting
what did not happen (a withheld, cancelled or refused touch, a field that took no text, an element that
moved under a crop), the iOS deadlines that make a hung `type`, screen read, `key` or
`hideKeyboard` fail with what it waited for instead of hanging (issues #46, #130),
the Android double tap's spacing on the agent's clock (issue #89), which adds no time, the
iOS spacing of two taps on one spot (issue #212), which adds time only to a tap that follows
another within 60 pt and 450 ms inside a web view or map (issue #264; UIKit's double-tap
window applies on any machine: a local simulator's WebView zoomed in 2 of 10 runs, and lost a
tap in a loop of pairs), and
the iOS rule that a "touches completed" confirms a gesture early only after its lift (issue
#139), which keeps one gesture's late completion from ending the next one's wait.

A starved iOS simulator is named, not hidden (issue #237): an iOS screen read that takes 10 s
or more (slow), or that the agent gave up on with its full time (stopped answering; a read cut
short by the run's deadline does not count), is kept by the driver as a stall
(`driver/ios/stall.go`, `driver.StallReporter`) and noted in the trace. A step that then fails
to find or assert something, with stalls of 10 s or more taking at least a quarter of its time,
says so before its own message: "the simulator stopped answering for 44.4 s of this step's
55.1 s (an accessibility timeout), so the step may have run out of time; the step's own
failure: No visible element found: ..." (`engine/stall.go`). It is decided once, at the step
that failed: a `runFlow`, `repeat` or `retry` around it never adds it. A step whose device
answered as usual keeps its plain message. Outside CI mode no extra waiting is added for a
stall; in CI mode a find, scroll or assert wait gets the stalled time back once per step (see
the table above, issue #243). A slow read whose reply says it waited a second or more for the
app's main thread (`mainWaitMs`, issue #255) adds "app main thread held for 12.7 s" to the
signs, summed over the stalls counted, with the whole time of a read the agent gave up on while
waiting for the main thread. This is a diagnostic only, in and out of CI mode. With no
`mainWaitMs` (an older agent) the signs are as before: a read given up on there says only "app
main thread held".

SpringBoard in front of the flow's app is named, not waited out (issue #142, `engine/away.go`),
in and out of CI mode: an app that crashes or is sent home locally would otherwise pass a wait
for absence falsely. Once a read has shown the flow's app in front (each flow and each session batch starts
afresh), a lookup or a wait for an element to go that reads SpringBoard alone in front (no
alert or sheet of its own, and not after the flow left the app itself: `pressKey: home`,
`stopApp`, `killApp`, `clearState`, `openLink`) traces it. The home screen and the app
switcher with bare cards fail the step after a grace (5 s; 10 s in CI, above) over two quick
reads, named first in its message: "the app switcher (com.apple.springboard) is in front, not
dev.testbuddy.bench: ...". Other SpringBoard trees (system UI it hosts over the app, such as the
contacts access picker inside the app's switcher card) and reads of 2 s or more (a starved
simulator) never fail it early: the step waits its full time. Either way, a wait for an element
to go never passes on SpringBoard: `assertNotVisible`, `assertTrue` and `extendedWaitUntil`
fail saying they could not check, and a `when`/`while` condition is not met. The app is not
brought back. In #142 itself SpringBoard was a misread: the iOS agent took a failed query of
the active apps (an accessibility timeout) for SpringBoard alone; in CI mode (`"ci"` on the
`tree` request) it now reads the last app in front (`Front.swift`), and elsewhere SpringBoard,
as before.

## Timers that remain, and why

"No polling" means no loop that repeatedly asks the device whether something changed. These
timers remain:

| Timer | Where | Why |
|---|---|---|
| Quiet window (120 ms) | Android agent | "Settled" means "no event for a while". The timer is re-armed by events; it is a debounce, not a poll. |
| Restless read (400 ms) | Host | A screen that changes forever (a ticker) never settles; a waiting lookup, or `tb watch`, reads after 400 ms of continuous change (`internal/changes`). Only runs while events arrive. |
| Silence safety net (1.5 s, then 3 s) | Host | If a device reports no change during a wait, the screen is read again, in case the app changes without reporting it (iOS's embedded Safari view: its page is drawn by another process). Only news holds it off: an event for a change after the read being waited on, which also wakes the wait. An event that says nothing new (the "settled" iOS sends for the change just read, an event buffered from before the read, a repeated one) neither switches the net off nor puts it off, and does not wake the wait (issue #285: any event switched it off, and a Safari view's page went unread until the deadline). Every wait that re-reads the screen until it shows something shares this one implementation, `internal/changes` (`Watch`, `News`): lookups and waits for an element to go (`engine/find.go`, and `tb wait` through them) and `tb watch` (`session/watch.go`; issue #288: it re-read only on "settled", with no net, so `--until` never saw a page another process drew). A lookup's gap doubles once and stays at 3 s while the device reports nothing, so content that appears late in a long wait is read within 3 s (issue #96; uncapped, it went 6, 12, 24 s). A wait for an element to go re-reads every 1.5 s. A device that reports its changes wakes the wait first, so there it never fires; when a re-read finds a change, `tb` warns. In CI mode, a lookup, or a wait for an element to go, that reaches its deadline more than 400 ms after its last read reads once more before it judges (issues #92, #96). These re-reads, and that last read, are fresh on Android (`tree` with `fresh`: the agent drops UiAutomation's node cache first, `Runner.reread`): a view that changes its text with no accessibility event (React Native's new-architecture text, a drawn label) stays as it was in that cache, so a cached re-read saw the old text until the deadline (issue #322). So is the first read of each check whose verdict that read alone can settle (`Runner.verdictRead`): `assertVisible`, `assertNotVisible`, `extendedWaitUntil`, `copyTextFrom`, every `visible`/`notVisible` condition (`when:`, and a `repeat`'s `while:` at each re-check), and `scrollUntilVisible`'s first look. A change made with no event before the check began would otherwise give a verdict at once on the old text (issue #331). A fresh read in hand serves such a check while nothing was reported and no step ended since (a `when:` and the first step inside it). Steps that act (taps, typing, swipes) keep a cached first read: their later reads follow events, and the re-reads above are fresh. Reads woken by events keep the cache. `TB_SILENT_MS` sets the first gap; `0` turns the re-reads off. |
| Not-ready bound (3 s) | Host | A scroll whose screen is not ready for its first swipe (no app window, an empty list: see "How waiting works") waits for news, but a screen that keeps changing without ever showing the list's rows (a spinner over an empty list) is scrolled as it is after 3 s (`engine/scroll_ready.go`, issue #291). Only runs on a screen that is not ready. |
| Gesture timing | Agents | A swipe's moves, a long press's hold, a double tap's gap: the gesture itself. A `drag` (iOS: issue #330; Android: issue #358) holds the finger still for its `hold` (default 800 ms, past UIKit's 0.5 s long press and Android's 400-500 ms long-press timeout, which lift a row for drag and drop or a reorder) before it moves in steps of at most 20 pt (20 dp on Android, where it also moves a step a frame and never two steps in one frame, which the app would get batched as one jump), and rests 300 ms where it drops before it lifts. On Android it is one gesture stream (DOWN, MOVEs, UP, one down time) played in real time, with a MOVE each frame of the rest (ItemTouchHelper swaps rows only on a move), its first frames a settle 6 dp past the drop point and back: a stock ItemTouchHelper swaps a row only once the dragged row's edge is strictly past the other's, so a drop right on a row's centre was a tie that about a pixel of input resampling decided; a drag is never sent twice (the request token answers a request sent again after a dropped connection from its first run). On web it fails rather than swiping, since that agent cannot hold first yet. `optional` on either of its selectors makes the whole step optional, as with `swipe`. The iOS gesture trace stops at `TB_TRACE_MAX_NS` (10 s), so a drag whose hold and duration add up to more is cut short there: a diagnostic only, the gesture plays in full. In CI mode, an iOS swipe from an element rests 200 ms before it moves and creeps the last 8 pt over 1.5 s before it lifts, so an app that is behind on a slow runner still sees the finger where it went down, and still gets moves of its own after a stall of up to about a second, before the lift (issues #127, #182). A swipe between two points rests and creeps too when it starts on a slider's thumb, and a slider left short by a longer stall is dragged again from its thumb, which timing alone cannot cover (issue #139). |
| Double-tap spacing (450 ms) | Host (iOS) | A tap within 60 pt of the last one, inside a web view or map, waits out UIKit's double-tap interval, so two taps are not one double tap (issues #212, #264). Not between a `repeat`'s taps. |
| `travel`, tap `repeat` `delay` | Engine | Asked for by the flow. A `repeat`'s taps go `delay` apart, with no double-tap spacing between them; its first tap is spaced from the step before. |
| Idle exit (60 s check) | Agents, daemon | Housekeeping; never on a test's path. |
| Connect retries (50 ms) | Host | Agent start-up only. |

## When the connection drops

On Android an ADB server restart or USB interruption can drop the connection. The driver
can recreate the port forward and reconnect to the surviving agent. On iOS the driver can
redial the runner and restart it when needed. Driver-level sequence numbers account for a
new agent's counter, so pending waits can compare new observations with earlier ones. A
driver that cannot reconnect emits a disconnection event or returns the error to the caller.
A reconnect that mends the connection is noted in the flow's log (the clock time of the drop,
how long the reconnect took, and on iOS whether the same runner or a new one answered), so a
step that fails after it, on an app the restart took down, is not put down to a slow device;
a drop between flows is noted in the next flow's log. On Android a reconnect keeps trying for
45 s (`reconnectFor`; 90 s in CI mode, see "What CI mode changes"); once it has given up on a
drop (the device gone: its emulator killed), a later request that finds the same drop tries
once more, not for the whole window again, so a lost device fails its step in about one
window, not a multiple of it (issue #101).

On Android, an agent start that fails says what tb found: adb's state for the device and
whether the agent's process runs (its pid). In CI mode, an agent that says hello and then does
not answer `info` within 3 s, nor when asked again with a 12 s deadline, while adb sees the
device and its process runs, means Android itself is stuck (its window and accessibility calls
never return), and the error says so (issue #217). Outside CI mode `info` is asked once, and a
slow device is not a stuck one: the error says the agent did not answer `info` within 3 s
(slow or stuck), and to restart the device if it stays so. In CI mode an emulator in that state is
restarted, once per run, and the agent started again on it (see "What CI mode changes"). A
phone is never restarted, and a reconnect mid-flow never restarts the device.

In `tb test`, a driver whose connection is gone for good (`driver.LostChecker`) is not handed
to another flow: the pool (`orchestrate/pool.go`, `driverForJob`) closes it and opens the
device again for the next flow, and the run's output and that flow's log say so (issue #54).
The reopen is bounded per platform (`reopenWithin`, issue #101): 3 min; 5 min for an iOS
simulator, whose runner `xcodebuild` may start cold (the iOS driver allows it 4 min); and, in
CI mode only, 3 min more for an Android emulator, which opening may restart (issue #217). A
device that cannot be opened again is lost for the run: the flows left go to other devices,
or fail naming it. The flow whose reopen failed ran no step there: it goes back to the queue
for another device that fits it (a new browser, where the cap allows), without using one of
its retries, and the run's output and its log say so; it fails, naming the lost device, only
when no device that fits is left or the run was stopped (a flow that moved and then ran
nowhere keeps the devices it moved off in its error and its log). A lost device serves nothing for the
rest of the run, so a flow tries each device at most once (issue #268).

A device opened again runs a new agent, and may be a device that restarted: the run's
once-per-device setup (`Hooks.Prepare`, which turns animations off) runs again on it before
its next flow. The Android driver keeps the animation scales the device had before the run,
so the restore at the end puts those back, not the zeros the second setup read; the CLI keeps
one restore per device, the latest driver's (issue #101).

A failed flow's screen files (screenshot, screen listing, hierarchy) are read before the
flow's devices are released (`Hooks.Failure`), so no other flow runs there meanwhile, on the
attempt's own goroutine. A device whose connection was lost is opened again for them, within
1 min (`driverForFailure`; an emulator is not restarted for this), and the flow's log says
the screen was read after tb opened the device again; a reopen that fails there leaves the
device to the next flow's full reopen and the log says why the screen could not be read. A
device the flow never opened is not opened for its failure, and a cancelled run reads none
(issue #101). A lost browser does not count toward the cap of 8 browsers a run opens at once.

## Speed techniques

- Android agent as the shell user through `app_process` (no instrumentation start-up), input
  straight to `InputManagerGlobal.injectInputEvent` (~1 ms per tap instead of ~60 ms through
  UiAutomation).
- A compatible mobile agent can be reused across connections while it remains running.
  Explicit release or idle exit means the next connection starts a new agent.
- Settle decided on the device, in one round trip per action.
- Screen reads reused while the device reports no change.
- `launchApp` on Android is one on-device shell script (stop, clear, grant only missing
  permissions, start), then a window event.
- Shell commands run inside the agent (no `adb` process per command).
- Android animations off during `tb test`.
- `scrollUntilVisible` drags without flinging, so the content stops when the finger lifts:
  the screen is read right after each drag, dragged again at once while the element is not
  there, and checked for rest only once it shows (two reads in a row agree on where it is).
  A drag that moved nothing (a list still loading, or at its end) waits up to 2 s for the
  screen to change before the next. On iOS drags start 70% into the list, so each moves the
  content ~1.4x as far. (A classic scroll flings, looks the element up for 500 ms between
  swipes and settles after each one; a fling also coasts a varying distance.) Measured on the bench:
  scrolling to row 30 went from 7.7 s to 1.8 s on iOS. A paging list springs back from a drag
  shorter than a page: after two drags that bring nothing new into view, the swipes fling, as
  classic swipes do. A drag that seems to have brought nothing new is judged again on the
settled screen first (the app can be a frame or two behind the drag), since flinging can carry
the element past the screen. Sideways drags cross 70% of the width, past half a page, across
the sideways list the element is in, or the one on screen when the middle has none (a
carousel above the middle of the screen). iOS drags are built
  from explicit move events (`XCPointerEvent`), each with its own start and duration, rather
  than `moveToPoint:atOffset:`, whose timing testmanagerd has not played the same way in every
  Xcode (that remains the fallback). On the web a drag scrolls the element under the point
  directly (`scrollBy`, instant): a wheel event's scroll can land after the screen was read,
  which once put a tap one row off. It goes down through shadow roots and same-origin frames,
  and into a cross-origin frame through that frame's own session (the frame element's frame
  id is its target id). Any pointer input over a cross-origin frame (a wheel, a tap, a press,
  a mouse drag) first waits for the frame to draw: the browser routes it from what the frame
  has drawn, and input sent before the frame's first paint reaches the page under it: a wheel
  scrolls the page, a tap lands on the frame element (issue #326). With no cross-origin frame
  attached, nothing is checked.
- A tap waits for the UI to start reacting, not to finish (see [How waiting works](#how-waiting-works)).

## Build, verification, and diagnostics

`scripts/build.sh` builds the Android APK and, on macOS with Xcode, the iOS simulator
runner bundle. The Go binary embeds those artifacts. Use `--skip-agents` for host-only
changes when the embedded assets already match the intended device code. `agents/ios/build.sh`
also writes `tb-ios-agent.source` beside the bundle: a hash of the agent's source and of the
bundle. CI (`scripts/check-ios-agent.sh`) fails a change to `agents/ios` that does not commit a
rebuilt bundle with it, and a release will not build from a stale one. Without a Mac, take the
`ios-agent` artifact of the change's CI run: it holds both files. Chrome and
the platform SDK tools are host dependencies. The web helper is embedded with the Go
driver source.

| Change | First verification | Device verification |
|---|---|---|
| YAML, matching, runner, CLI, or session | `go test ./...`. Host tests use fake drivers, sockets, or protocol peers for isolated behavior. | Replay an exported flow on a real test target or run the appropriate Buddy Bench flows. |
| Android agent | `./gradlew testDebugUnitTest` from `agents/android`. The Kotlin tests drive platform interfaces with fakes. | Rebuild the agent and run Android bench scenarios on an emulator or device. |
| iOS agent | `swift test` from `agents/ios`. The Swift package tests agent core logic. | Rebuild the XCTest runner and run iOS bench scenarios on a booted simulator. |
| Web driver or helper | Go driver tests exercise CDP behavior through fake peers. The web CI job checks the browser helper. | Serve `bench/web` and run the web journey and scenarios in Chrome. |
| Flutter adapter | Run the package-detection tests and the platform's normal agent tests. | Run Flutter flows on the affected platforms. For mixed UIKit and Flutter routing, run the simulator test linked in the adapter guide. |

For a failed run, start with the failing assertion or action and the flow's
`log.txt`. Compare `screen.txt` and `hierarchy.json` with the screenshot when diagnosing
a missed selector, stale hierarchy, or visual cover. A missing event, an incorrect
selector, and input that arrived before the target was ready can look alike at the
assertion level. The trace helps separate them. For repeated checks, keep the same app
build, flow, device, and retry settings, and record first-attempt outcomes.

### iOS gesture trace

When an iOS gesture reached the app (its "touches completed" came on time) and still had no
effect, the probe's gesture trace says what the app made of it (issue #337). It is off by
default, and then the probe installs none of it (one test of a flag per event). It is on in
CI mode, and anywhere with `TB_IOS_GESTURE_TRACE=1` in tb's environment (`0` turns it off,
in CI too); tb then launches apps with `TB_GESTURE_TRACE` set to
`~/Library/Caches/testbuddy/ios-agent-<build>/gesture-trace-<udid>.log`, beside the runner's
log, and the iOS e2e job copies it into the `ios-e2e` artifact. It changes no input and no
wait: it reads state around what UIKit does anyway, and writes off the main thread.

One gesture runs from a touch-down until 1.5 s after its last lift (longer while a scroll view
it moved still decelerates, up to 5 s), or until the next touch-down more than 500 ms after
the lift; a double tap is one gesture. Its entries go in a ring buffer of 256 (the header says
how many older ones were dropped), and it is written as one block (`TBGestureTrace.h`, the
probe's `tbTrace*`):

```
gesture 3, pid 19325 dev.testbuddy.bench, 2026-11-17 04:18:08.435 UTC, 31 entries
       +0.0 ms  touch 1 began at (201.0,438.0) taps 1, 1.2 ms after the system's event time
       +0.0 ms  scroll #1 …PagingCollectionView down: offset (724.0,0.0) velocity (0,0) paging
       +0.4 ms  recognizer #4 UIScrollViewPanGestureRecognizer sees the touch (on …, possible)
     +265.2 ms  recognizer #4 UIScrollViewPanGestureRecognizer: possible -> began
    +2148.1 ms  touch 1 ended at (0.0,438.0) taps 0, 16.1 ms after the system's event time
    +2148.2 ms  scroll #1 … lift: offset (553.0,0.0) velocity (-4,0) paging tracking dragging pan-began
    +2148.9 ms  scroll #1 … release: offset (553.0,0.0) velocity (0,0) paging decelerating
    +2148.9 ms  page target #1 …: offset (724.0,0.0), at lift (553.0,0.0)
    +2499.4 ms  scroll #1 … settled: offset (724.0,0.0) velocity (0,0) paging
```

How to read it:

- The header's time is UTC wall-clock, to set beside the runner's log, `ios-simulator.log`
  and the flow's trace; each line is in ms from the first touch-down.
- `touch N <phase>`: when `sendEvent:` got each touch phase (moves at most every 100 ms), and
  how long after the system stamped the event. A large figure there is a main thread that was
  busy when the touch came.
- `scroll #N … down / lift`: each scroll view the touch is in, its offset and the finger's
  velocity, and whether it was tracking, dragging or decelerating, and its pan began or failed.
  `release` is right after UIKit handled the lift (the content's own velocity), `settled` when it
  stopped. For a paging scroll view, `page target` is the offset UIKit chose at release, against
  the offset at lift: a swipe that left the page where it was shows a target equal to the start.
- `recognizer #N … sees the touch`: each gesture recognizer on the touch (tap, long press, pan,
  SwiftUI's), with taps required or minimum press. `possible -> began / ended / failed /
  cancelled` are its state changes; a failure or cancel lists those that recognized since the
  touch-down (`after #4 …`): the ones that won. Failures of recognizers not on the touch are
  left out; their successes are marked `(not on the touch)`.
- `main thread stalled N ms`: a main run loop turn longer than 50 ms during the gesture.

### A press cut short by a stall in the app

The first trace of a failed double tap (issue #337) showed the app's main thread stalled as the
touch came down: delivering the down took 124 ms, the lift (sent 129 ms after it) came 5 ms
later, and the press handler (a 75 ms long press) saw a 5 ms press and failed. tb cannot wait
for the app in the middle of a touch: a gesture is one XCTest record on a fixed timeline. So it
says what happened. For each tap, double tap and long press of a probed app, the agent asks the
probe (`dev.testbuddy.press.request.<pid>`, a nonce) to measure each touch: from the system's
down to its lift (the press sent), from the down to its delivery (`sendEvent` returned: the
stall), and from that to the lift's arrival (the press the app saw); the probe publishes the
touch cut shortest (`press.result`, `TBTouchGuard.h` `tbPressRecord`). The agent reads it after
the settle, with no wait, and reports a press the app saw under half of, after a stall of 50 ms
or more (`TouchGuard.Press`). A `tapOn`, `doubleTapOn` or `longPressOn` then notes it in the
trace: "the app saw only N ms of the M ms press, after a K ms stall in its down; a control that
needs a longer press may have missed it", so an assertion that fails after it points there.
It never fails the step: whether the press was long enough depends on the app's own minimum (a
plain button acts on a 5 ms press, a long press recognizes at 0.5 s of tb's 3 s), which tb
cannot know. Nothing is sent again, and without the probe nothing changes. The probe follows
the request from the agent's post, so it measures nothing while none is out. A touch the guard
withheld (#103) is never measured, and one that ended cancelled (#131) is no press.
`bench/checks/ios-press-stall.sh` checks the note on the bench app's stalling boxes.

See [benchmark setup](../bench/README.md), [scenario coverage](../bench/SCENARIOS.md),
and [CI jobs](../.github/workflows/ci.yml).
