# Running tests

### tb test

```sh
tb test flows/login.yaml -p android
tb test flows/login.yaml -d emulator-5554   # a named device needs no -p
tb test flows/ -p android -e PASSWORD=secret --include-tags smoke
tb test flows/ -p android --format junit --output report.xml
tb test flows/ -p android --shard-split 3 # three devices pull flows from one queue
tb test flows/ -p android --shard 2/4     # CI: this machine runs the 2nd of 4 fixed shares
tb test flows/ -p android --retries 1     # re-run a failed flow, on another device if one is free
tb test flows/login.yaml -p android --from 12  # start at step 12, on the screen the device is on now
tb test flows/ -p android --json          # machine-readable results
tb test flows/ -p android --timeline      # also an HTML timeline of each flow: steps, screens, taps
tb test flows/ -p android --record        # record each flow's screen, start to finish, into the reports
tb replay flows/f.yaml -d DEV --record --annotate  # a video a person can follow, to attach to a PR
tb check --lint flows/                    # syntax, plus steps that run but break easily
```

Each flow goes to a device that has its app (a `url:` flow goes to Chrome).

`--shard I/N` splits a suite across CI machines: run the same command on N machines, each
with its own I, and each runs only its share. The split is fixed from the flow list before
the run, not a shared queue, so every machine needs the same flow arguments, tags and N;
flows in `executionOrder` stay together on share 1 (`continueOnFailure: false` stops only
that share), and a share with no flows passes with an empty report. Give
each machine its own `--output`.

`tb test` takes the usual options (`-e`, `-p`, `--device`, `--config`, `--include-tags`,
`--exclude-tags`, `--shard-split`, `--shard-all`, `--shard`, `--format`, `--output`,
`--test-suite-name`, `--debug-output`, `--flatten-debug-output`). When a step fails it prints
the screen as it was, with elements similar to what it looked for, and saves a screenshot,
the screen listing and the hierarchy in the debug folder. Every flow also gets a `log.txt`
there: what tb did, step by step, with times (what each lookup found, where each tap went
and whether the screen changed, every wait and what it waited for). `TB_DEBUG=1` prints it
as the run goes. Each flow has a debug folder of its own, named after the flow; flows of a
run that share a name add their directory (`smoke-login`, `smoke-signup`), a retry adds
`-retry-N`.

`tb check --lint flows/` also lists steps that run but break easily: taps and swipes by
coordinates, selectors that rely on match order (`index`), text read as a regex that
matches more than written (`"Sign in?"` also matches "Sign in"; an id like that never
matches; escape it: `'Sign in\?'`), optional assertions that can never fail, flows that
assert nothing, header keys tb does not read (a mistyped `tgas:` keeps the flow out of
`--include-tags` runs; the warning names the key it is closest to: "did you mean tags?"),
and keys written twice in one map (YAML keeps the last). Warnings do not fail the check unless you pass `--fail-on warning`; `--json`
gives each flow with its error or warnings. `tb save --preview` warns about the same things.

`--timeline` also writes `timeline.html` in each flow's debug folder: one page per flow
with every step, nested as it ran, the screen before and after it with each tap and swipe
drawn where it went, its error, and its trace lines; a bar shows where the time went, and a
link jumps to the failed step. Screenshots are embedded, so the page can be shared as one
file. While the flow runs they wait in a temp file, not in memory, and are copied into the
page one at a time; the temp file is removed when the flow ends (if it cannot be written,
they stay in memory and the flow's log says so). Each screenshot waits for the screen to settle (at most a second) and is never taken
between finding a target and acting on it, so a timeline makes a run slower (the bench
journey on Android: 24 s instead of 21 s), not different. `tb replay --timeline` writes one
too.

`--record` records each flow's screen from its start to its end, as `recording.mp4` in its
debug folder (`recording-<role>.mp4` per device in a multi-device flow), and puts it in every
report: the console and `--json` (`videos`) give its path, the HTML report plays it, JUnit
lists it as a `video` property and as a `[[ATTACHMENT|path]]` line (CI systems such as
Jenkins and GitLab show it with the test case), and the timeline plays it, with a "▶ Video"
link on each step that jumps to that moment. Android uses `screenrecord` (in 3-minute parts
before Android 14, `recording-part2.mp4`, ...), iOS `simctl io recordVideo`, and the web
Chrome's screencast encoded with `ffmpeg` (on PATH, or `TB_FFMPEG`). A flow's own
`startRecording` takes the device for its stretch; the run's recording stops before it and
starts again after, so the files cover the whole run, in order. A device that cannot record
says why in the log and the flow goes on. A recording whose stop failed is still listed when
the device saved something, and may be incomplete. Without `--record`, nothing is recorded.
`tb replay --record` records too.

`--annotate` (with `--record` only) makes a video a person can follow, one to attach to a pull
request: tb otherwise acts as soon as the screen lets it, too fast to see what each step did.
A step that taps or swipes is held until two seconds have passed since its touch, so its result
shows under its own caption: on a slow device most of a step is the wait for its target, and
the touch comes at its end. Another step that acts on the app (typing, a launch, back, ...)
and took less than two seconds is held until it has lasted two seconds; one that took longer is
not lengthened. `--annotate=TIME` (or `--annotate TIME`) sets that time (2s by default): `0.5s`, `500ms`, `3s`,
or seconds, `1`, up to a minute; `--annotate=0` holds nothing and only draws the captions and
touches. Checks, scripts and failed steps are not held. Once the recording stops, tb draws
on it a ring where each tap, double tap and long press landed, moving along each swipe over a line with an arrow from
where the swipe, scroll or drag began to where it ended, and adds a dark band below the recording that names the step that was running (the text is
also written beside the video as `recording.srt`). The band is extra height, so the text
never covers the app. The devices cannot show tb's own touches (iOS and Chrome have no
setting for it, and Android's "Show taps" is a dot too small and brief for a video), so tb
draws them, and the band's text, itself, and `ffmpeg` (on PATH, or `TB_FFMPEG`) only places
them on the video, the same on every platform: no subtitle support is needed from ffmpeg.
The video comes out at a steady 30 frames a second (Android records only when the screen
changes). Without ffmpeg the video is kept as recorded and the log says why.

With `--annotate`, the videos can also show events from outside the flow: an app's tracking
calls, a backend's webhooks, a script's notes, to check that the right event fired at the
right moment. While the run lasts tb takes them at `POST http://127.0.0.1:7357/event`
(`--events-port N` for another port, `0` for none) and stamps each as it arrives, by the same
clock as the captions, so the sender needs no clock and nothing to do with the video:

```bash
tb test flows/checkout.yaml -p android --record --annotate  # prints the events URL
tb mark "purchase_completed {sku: 42}"                 # from another shell or a script
curl --data-binary '{"event":"purchase","properties":{"sku":42}}' http://127.0.0.1:7357/event
```

A debug build can forward its tracking there as it is (a text body, a line an event, or JSON:
`"text"`, a list of events, or `{"event" or "name", "properties", "props" or "params"}`). An
Android device reaches the endpoint on its own `localhost` (tb sets up `adb reverse`), a
simulator and a web page (CORS is allowed) on the computer's; the URL is in
`$TB_EVENTS_URL`, and in the flows' `${TB_EVENTS_URL}` to pass to the app at launch. An event
can name its `device` (serial, name or role; or `?device=`, or `tb mark -d`); one that names
none goes to every device recording at the time. An event sent after its flow began but
before the video started, or between two flows on a device, shows at the video's first frame
with its time before 0; when the run ends, tb says how many events are in no video. Each video shows its events in a band below
the step's text, one row per event with its time, the newest highlighted, each up for 2 s:
a burst gets a row per event, as many as the run's busiest moment needs (up to 6). A bigger
burst holds the video's frame, marked "paused for events", until each event has been up a
second, so none goes by unread; the video then runs longer than the run, and the rows keep
the real times. Events near the end hold the last frame, marked "paused for events", until each has been up
its 2 s. Text in scripts the built-in font lacks (CJK, Arabic, Hebrew, symbols) is drawn with a font
of the computer's that has it, or as `[U+8D2D]` if none does; emoji usually come out that way,
since colour emoji fonts have no outlines to draw.
A held video has no sound (screen recordings rarely have any). The events are
also written beside the video as `recording.events.json`.

A few things to know when sending from an app: an Android app's debug build must allow
cleartext HTTP to `127.0.0.1` (a `network_security_config` domain entry), and `adb reverse`
replaces any reverse you had on the same port for the run; a physical iPhone cannot reach the
computer's `127.0.0.1` (a simulator can); a text body sent with `curl` needs `--data-binary`
(`-d` joins its lines into one event). `-e TB_EVENTS_URL=...` gives the flows another URL (a
proxy in front of tb, say). The endpoint takes events from any page open on the computer
during the run, so it is for test runs on your own machine.

The captions and touches are kept in sync with the video in a few ways. An Android video says itself when each frame showed (`screenrecord` stamps every frame), so tb reads when its first frame showed, measures the device's clock against its own, and times everything from there ("recording.mp4 runs 640 ms ahead of tb's clock (its frame times say so)"); the rest of this paragraph is for when a video does not say. Each driver says when
its video actually began (the first frame tb took, on the web; when `screenrecord` said it
started, on Android), rather than tb taking the moment its start returned. An iOS simulator's
video begins only at the first change on screen, which on a still screen can come long after
the recording started; so right after it starts, tb shows the next minute in the simulator's
status bar for 0.3 s, then clears it, and the video begins at that change. A simulator whose
status bar has overrides of its own (screenshots at 9:41) is left alone. The video does not always begin at that change, so tb looks for it in the video (the status bar's clock changing, then changing back) and times everything from where it shows ("recording.mp4 runs 2433 ms behind tb's clock (its start mark shows at 2.43 s)"). Without a mark found,
before drawing, tb checks against the video itself: the screen changes just after each
touch, so tb finds where the picture changes and the shift that puts each touch just before
a change. When most touches (three in five, two or more) agree on a shift over 150 ms,
everything moves by it and the log says so ("recording.mp4 runs 420 ms behind tb's clock (6
of 7 touches line up)"); each part of a long Android recording is checked on its own. With
fewer touches, or touches that do not line up, the video is drawn by tb's clock and `log.txt`
says why. A web video is not checked: tb takes its frames itself, so its clock is exact.

On Android, `tb test` turns system animations off for the run and restores them after
(`--keep-animations` to leave them). Web: `--headless` and `--screen-size WxH` (each side from 200 to 10000).

### Mock network requests (web)

`mockNetwork` (tb only) answers a web flow's requests without a server: test empty lists,
errors and slow responses on demand. Mocks add up (the latest matching one wins) and last
until `clearNetworkMocks` or the end of the flow; a `tb do` session keeps them until cleared.

```yaml
url: https://shop.example.com
---
- mockNetwork:
    url: "*/api/items*"            # * any characters, ? one character
    method: GET                    # any method when left out
    status: 200                    # default 200
    file: fixtures/items.json      # or body: '...'
    delay: 1500                    # ms, to see the spinner
- mockNetwork: {url: "*/api/cart", status: 500, body: "Server error"}
- mockNetwork: {url: "*/ads/*", fail: true}   # the request fails like a network error
- launchApp
- assertVisible: "No items yet"
- clearNetworkMocks
```

Mocks cover the page and its cross-origin iframes (not web workers). `body`, `url`, `method`
and header values take `${}`; build a JSON body in one expression
(`body: '${JSON.stringify({items: [NAME]})}'`) or use `file:` (sent as is). Without a
`Content-Type` header tb sends `application/json` for a `.json` file or a JSON body, else
`text/plain`. A page fetching a mocked API on another origin needs no CORS headers in the mock:
tb adds them (the page's origin, credentials allowed) unless the mock sets its own
`Access-Control-Allow-Origin`. tb also answers the `OPTIONS` preflight, at once (no `delay`),
when a mock covers the URL for the method the preflight asks about, even a mock with another
`method`; a preflight for an unmocked method goes on to the network. On Android and iOS the
step fails (or warns when `optional: true`).

### JavaScript dialogs (web)

tb answers `alert`, `confirm` and `prompt` as they open (OK; a prompt with its default
text). `answerDialogs` (tb only) chooses the answer for the dialogs that open from then on,
in every tab, until the flow chooses again:

```yaml
- answerDialogs: CANCEL                 # confirm() returns false, prompt() null
- tapOn: "Delete"
- assertVisible: "Kept"
- answerDialogs: {text: "Grace"}        # OK; prompt() returns "Grace"
- answerDialogs: {button: OK, text: "${NAME}", label: Sign as, optional: true}
- answerDialogs: OK                     # the default again
```

The map form takes `button` (OK or CANCEL; none means OK), `text`, `label` and `optional`.
`button` and `text` take `${}`; `text` with CANCEL is an error. An alert gets OK and a
`beforeunload` "Leave site?" is left whatever the choice. A flow starts and ends with the
default; a `tb do` session keeps its choice until it changes it. On Android and iOS the step
fails (or warns when `optional: true`).

Since tb answers a dialog as it opens, `assertVisible` cannot see it. `assertDialog` (tb only;
Maestro has no command for browser dialogs) checks that one opened, and what it said:

```yaml
- tapOn: "Delete"
- assertDialog: "Delete it?"                       # its message
- assertDialog: {text: "Delete .*", type: confirm} # alert, confirm, prompt or beforeunload
- tapOn: "Save"
- assertDialog                                     # any dialog
```

It looks at the dialogs opened since the last step that acted on the page (a tap, typing,
a navigation): checks in between, such as `assertVisible` or another `assertDialog`, do not
start a new window, so a flow can check the page first and several dialogs in a row. One that
opens a moment later (a timer) is waited for, up to the lookup timeout. Put `assertDialog`
before the next action: once that action runs, a dialog that opened before it no longer
counts, even one a timer opened after the `tapOn` that started it. The message is matched
like an element's text (a regex for the whole message, or the exact message) and takes `${}`.
Dialogs in every tab and frame count, a cross-origin iframe's included. The map form also
takes `label` and `optional`. When none matches, the step fails and lists the dialogs that did
open, with tb's answer to each. On Android and iOS the step fails (or warns when
`optional: true`). In a `tb do` / `tb look` session, which writes no trace, each dialog tb
answered is printed as a `note:` line under the step it opened in (in `--json`, the step's
`notes`); one that opens between commands is printed by the next `tb do`, or after the
listing by the next `tb look` (`notes` in its `--json`). Dialogs from before the session
opened are not printed, and do not count for its first `assertDialog`.
