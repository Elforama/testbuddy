# Agent protocol

The host (`tb`) talks to one on-device agent per device over a single TCP connection.
Android: the agent listens on the abstract unix socket `testbuddy-agent`, reached through
`adb forward tcp:0 localabstract:testbuddy-agent`. iOS simulator: the XCUITest runner listens
on `127.0.0.1:<port>` directly (the simulator shares the Mac's loopback).

## Framing

One JSON object per line (UTF-8, `\n`-terminated), both directions. A message that carries
binary data (a screenshot) has a `"bin": N` field; exactly N raw bytes follow its newline.

## Messages

**Requests** (host → agent): `{"id": 7, "op": "tap", ...params}`. `id` is unique per connection.

**Responses** (agent → host): `{"id": 7, "ok": true, ...result}` or
`{"id": 7, "ok": false, "error": "human readable reason"}`. An error may add `"transient": true`:
the device, not the request, failed this time, and the host may ask again (the iOS agent's
launch readiness, and its typing that gave up before any key, below). Exactly one per request.
The agent runs a connection's requests one at a time, in order (Android: one reader thread per
connection; iOS: a serial queue, with the liveness exceptions below), and events keep flowing
while a request runs. The host usually has one request out at a time, but not always: a request
it gave up on may still be running when it sends the next (which then waits behind it on the
device), `keep` is sent at cleanup whatever is pending, and on a new connection the mock
location is set again before other requests (`location`, below). Answers are matched to
requests by `id`, never by order.

**Request tokens** (Android, `rid`): every op that changes the device (`tap`, `doubleTap`,
`press`, `swipe`, `key`, `type`, `erase`, `clear`, `sh`, `rotate`) carries a string `rid`,
unique per driver (a prefix taken when tb starts, then a counter). When the connection drops before the answer, the host reconnects and sends
the same request again with the same `rid`: the agent answers it from its first run (waiting
for it if it is still going, up to 120 s) instead of tapping or typing twice. The agent keeps the
answers to the last 256 tokened requests, across connections; reads carry no token and are sent
again as they are.

**Events** (agent → host, unsolicited, no `id`):

| Event | Fields | Meaning |
|---|---|---|
| `hello` | `platform`, `version`, `w`, `h`, `seq`, platform extras | First message on every connection. The host waits for it before sending requests. |
| `changed` | `seq`, optional `pkg` | The UI changed. Coalesced (at most one per ~30 ms); on Android the last change of a burst is pushed when its 30 ms window ends, so the latest `seq` arrives even on a screen that never settles. |
| `settled` | `seq` | No change for the quiet window since change `seq`. |

`seq` is the agent's UI change counter: it increases on every UI change the agent observes. The
host never polls; it waits for `changed`/`settled` events, or asks an op that waits on the device.

## Ops

Coordinates are in the same space as node bounds (Android: pixels; iOS: points).

| Op | Params | Result |
|---|---|---|
| `ping` | | `seq` |
| `info` | | `w`, `h`, `keyboard` (bool), platform extras |
| `tree` | `all`, `fresh` (bool); iOS `replyMs` (see "iOS deadlines"); Android `waitQuiet` (bool: first wait, up to `timeout` ms (default 3000), until no change is pending, as `quiet` does; the read happens either way); Android diagnostics: `profile`, `prefetchChildren`, `includeHidden` (bool) | `seq`, `keyboard`, `windows: [Window]` (see below); optional Android `profile` |
| `tap` | `x`, `y` + settle params | action result |
| `doubleTap` | `x`, `y` + settle params | action result |
| `press` | `x`, `y`, `ms` (hold) + settle params | action result |
| `swipe` | `x1`,`y1`,`x2`,`y2`, `ms` (duration), `drag` (bool), `rest` (bool), `hold` (iOS, Android ms), `ci` (iOS bool, sent only in CI mode) + settle params | action result, + `unconfirmed` (iOS, true only): no "touches completed" came from the app, and testmanagerd confirmed the swipe only when its own 5 s wait for one timed out ("event will be implicitly confirmed"): its touches may not have reached the app (issue #111; scrollUntilVisible says so). `delivery` (iOS, with `ci` only): a token for the `delivery` op (see "iOS undelivered input"); scrollUntilVisible sends a drag that moved nothing again at once only on `"notDelivered"`. `ci` (iOS): the swipe or drag waits, at most 3 s, for SpringBoard to answer promptly that it keeps up before it is played (issue #137); without it, it is played at once. `rest` (iOS; a swipe from an element, or between two points from a slider's thumb, sent only in CI mode): the finger stays still 200 ms before it moves, and creeps the last 8 pt over 1.5 s before it lifts, so an app that is behind on a slow runner sees where it went down and still gets moves after a stall of up to about a second (issues #127, #182). `drag`: a drag that does not fling, the content stops at the lift (Android: back-dated moves sent at once, then a still pointer and a CANCEL for up/down drags; iOS: a short kick, a fast stretch and a slow tail). `ms` is then unused. `hold` (iOS, Android; more than 0; the flow's `drag`, issues #330, #358): a press-and-hold drag: the finger stays still `hold` ms where it goes down (long enough for a long press to lift a row for drag and drop or a reorder), moves to the end in even steps of at most 20 pt (Android: 20 dp, and a step a frame, at least a frame apart: a long drag with a short `ms` takes longer) over `ms` (at least 100 ms), stays still 300 ms there (Android: a MOVE each frame, the first six a settle 6 dp past the drop point and back) and lifts; `drag` and `rest` are then unused. Android: a DOWN the platform refuses fails the request, and nothing more is sent |
| `key` | `code` (Android key code), `long` (bool), iOS `replyMs` (see "iOS deadlines") | action result. iOS maps: 66 → return, 67 → delete, 3 → home, 26 → lock, 24/25 volume |
| `type` | `text`, `verifyFirst` (Android bool), `replyMs` (iOS: see "iOS typing deadline"), `ci` (bool, see "CI mode") | action result. Types into the focused field. With `verifyFirst`, checks the first code point against fresh focused-field state, waiting on accessibility callbacks for up to 1 s and retrying once, only on proof the key was lost (issue #299), before sending the remainder; with `ci` too, a field not focused yet is first waited for, up to 1 s (issue #97). A native text field that did not show the first key as typed (it rewrites what is typed) gets the rest one key at a time, each once the field shows the one before, and its text is checked at the end: keys lost are typed again once, and a field still missing them fails the request (issue #279: see "Android checked typing"). The result adds `typing` (`acknowledged`, `repaired`) when the keys did not all go in chunks. |
| `erase` | `n`, `replyMs` (iOS: see "iOS typing deadline", as for `type`), `ci` (bool, as for `type`) | action result; Android and iOS add `erase: "repaired"` when the field was put right after the DELs. Deletes n characters from the end of the text (see "Android erasing", "iOS erasing"). |
| `clear` | iOS `replyMs` (see "iOS deadlines") | `cleared` (bool): empties the focused field in one step when possible (iOS: select all, then delete; key by key when the field refuses select-all) |
| `settle` | `since` (the agent's own `seq`, as this connection's agent counts it; -1: any change counts; default: the current one), `noChange` (ms), `timeout` (ms), optional `react` (bool, default false) | `result`: `changed` / `no_change` / `timeout`, `seq`; `react` answers on first change. Waits as an action's settle does, for something done when the count was `since`: a change after it that holds the UI unsettled (on Android, not a restless one: a ticker's changes bump `seq` but are no change here), then a quiet window. The host sends its own counts as the answering agent's: after a reconnect, minus the new connection's base, and -1 for a count from an earlier agent (an `editorTarget` count from another connection, say). Android agents before 0.1.48 compared `since` with their count of those changes alone, which is behind `seq` on a screen with a ticker: a `since` taken from `seq` there answered `changed` at once (issue #74) |
| `quiet` | `timeout` (ms) | `quiet` (bool): true once no change is pending |
| `awaitPackage` | `pkg`, `timeout` (ms) | `found` (bool): the app owns the foreground. Event-driven. |
| `foreground` | | `pkg`: the foreground app's package / bundle id |
| `screenshot` | `scale` (0–1), `format` (`png`/`jpeg`), `quality` | `w`, `h`, `format`, binary image |
| `rotate` | `to`: `portrait` / `landscapeLeft` / `landscapeRight` / `upsideDown` | |
| `setQuiet` | `ms` | the quiet window, ms |
| `exit` | | the agent exits |

Android Enter first uses an advertised IME action on a focused single-line editor (API 30+). Multiline fields, long presses and unsupported providers keep ordinary key injection. This avoids a keyboard consuming Enter only to commit/dismiss its composition; a handled editor action is never followed by another Enter. A field is multi-line when its accessibility node says so, or when the editor's keyboard settings (its `EditorInfo`) ask for no Enter action or multi-line text: a multi-line Jetpack Compose field reports this only there (issue #32).

The agent reads those settings before every Enter that could become the action, and only then. Since agent 0.1.49 the read starts no process (issue #99): the agent asks the input method service for its dump in its own process, through the service's binder (the call `dumpsys` makes, with the same output and the same DUMP permission of the shell user), with a 2 s timeout. Where the service cannot be reached that way, `dumpsys` runs in a shell process as before. They are not kept per editor: a Compose field can restart input with other settings on the same accessibility node, which shows nothing of it (no input type, no multi-line), and right after a focus change several reads in a row can still show the editor before, so a kept answer could stay wrong for the field's life. Each read is made cheap instead:

- Android 12+: `dumpsys input_method --proto`, the input method service's state, about 15 ms (issue #143). Android 15+ print it as an IME trace file of one entry (`IMMTRACE` magic); 12-14 print the service's state bare (the entry's field 3, nothing around it). The current editor is the service's `cur_attribute` (field 7) in both.
- A proto dump that timed out: no text dump (the input method service is stuck, and the text dump needs it too); the settings are unknown. While an in-process dump is still stuck, the next is not started and counts as timed out.
- Android 11, or where the proto gives nothing usable: the text dump `dumpsys input_method`, 220-300 ms, which can also wait on the app's main thread. The current editor is the service's `curEditorInfo:` section (Android 14+). Before 14 the service prints none: it is the app's input client's `mCurrentTextBoxAttribute:` (`mCurrentEditorInfo:` from 14), then the keyboard's own `mInputEditorInfo:`, which can lag behind a focus change (issue #70). Android 11-13 can print a second client section (the last focused window's); the section whose `packageName` is the focused field's app is preferred. Settings naming another app decide nothing.

Android API 33+ Backspace uses an optional editor connection when the accessibility service is enabled. `editorTarget` returns `seq` (the change count before the Backspace, which the host passes back as the `settle` op's `since` once the editor has sent it; agents before 0.1.48 sent their count of solid changes here, which their `settle` compared with, issue #74) and an optional `target` containing `pkg`, `window`, node `hashCode`, `id` and `cls`, and prepares action tracking without injecting input or serializing a screen. The host sends that descriptor through an ADB forward to `localabstract:testbuddy-editor` (direct shell-to-app sockets are blocked by Android). The service accepts only shell/root peers, matches the fresh focus and input-session identity, and sends one soft DEL DOWN/UP pair through the app's InputConnection. No field text is transported.

The editor reply is `sent`, `unavailable` (no dispatch), `rejected`, or `error`. Readiness waits wake on input callbacks, with a 1 s bound. The host waits on ordinary agent settle callbacks after `sent`. On `unavailable`, it passes the original descriptor as `expectedEditor` in the hardware `key` request. The shell checks fresh focus immediately before injecting. A rejected request or any uncertain reply fails without another delete. Missing editors, disabled accessibility support and older APIs retain the existing key path. The `key` reply reports `keyPath` (`hardware` or `editor-action`) for diagnostics.

When updating its installed accessibility helper, the driver checks package-manager results. A signature mismatch permits replacement of **only** `dev.testbuddy.agent`; other installation failures stop startup with their actual error.

Android also supports `hideKeyboard` (`timeout` in ms → `hidden` bool and `seq`). The agent checks for an input-method window before sending Back and waits for its disappearance on window callbacks. It sends no key when the keyboard is absent. With `pendingMs`, a keyboard not up yet may still be coming (for the field the last tap focused, or the screen it opened): when no read has found the keyboard up since the last tap, double tap or long press (within 10 s), the agent waits for one on window callbacks until `pendingMs` after the last action ended, or after the screen's last change while it keeps changing (at most twice `pendingMs`). One that shows and stays up for 100 ms is closed the same way (`late: true`; issue #175). The host sends 1000, or 2500 in CI mode.

Android screen reads enumerate windows once and derive `keyboard` from that same observation.
On API 33+, child-node reads use uninterrupted hybrid descendant prefetching by default;
`prefetchChildren: false` selects the previous child-fetch behavior for comparisons. Older
Android versions retain their existing child API. This changes acquisition only: complete
snapshots, fresh-cache reads and snapshot history are preserved.

With `profile: true`, an Android tree reply includes `profile` with `totalMs`, `cacheMs`,
`windowsMs`, `rootsMs`, `childrenMs`, `walkEncodeMs`, the corresponding `*Calls` counters,
and the number of serialized `nodes`. Root/child timings include cached and remote API calls.
`walkEncodeMs` is the remaining local traversal, cached-attribute access and JSON-writing time.
These timings exclude response string/UTF-8 conversion, socket transfer and host decoding.
Profiling is off by default and then reads no timing clocks.

If Android's direct focus lookup cannot observe an editable field before checked typing,
`type` returns `verifyUnavailable: true` without injecting text. The runner then uses its
full-screen first-key check, preserving support for custom accessibility widgets.

**Android checked typing** (agent 0.1.54, issues #279, #297 and #299). Its postcondition, for a
native plain-text field (an `EditText` node that is not a password, Compose text fields
included): the field holds the text it held before with the selection replaced by the typed
text, case aside, and leaving out keys the app rejected. A field whose app replaces each value
(upper-casing, masks, formatters) restarts its input on each key, and a key sent before that
restart is through edits the value from before the key ahead of it, which it overwrites: the
field ends with a subsequence of the text. So:

- The first key is read back, up to 1 s. A key the field did not show is typed again (once)
  only on proof that it did not land (issue #299): the field's app sent an accessibility event
  of its own UI (a content, text, selection, focus or window change; not the keyboard's or the
  system's) after the key went in, and the field, read every frame, still did not show the key
  a per-key cap (300 ms; 1 s with `ci`) after the first such event seen. Those events come from
  the thread that handles the key: a View or Compose app's UI thread, which has handled the key
  when its waited-for injection returns, or a Flutter engine's semantics updates. A field only
  behind (a cold Flutter frame, a GC stall) sends nothing meanwhile and shows the key later:
  typed again on elapsed time alone, it got the key twice. Frames are no proof: a spinner draws
  on the render thread while the UI thread is stalled, and a Flutter app's frames go to a
  SurfaceView that the window's frame stats do not count (on an API 36 emulator they showed
  none while its caret blinked). With no proof within another second plus the cap, a native
  field fails the request: `the field did not show the first key ("c") ...`; another field's
  rest goes on without the key typed again.
- A field that does not show the first key as typed gets the rest
  one key at a time ("acknowledged"): each key once the field shows the change the key before
  made, waited for on accessibility events and read every frame, up to 300 ms (1 s with `ci`).
  A key the field shows no change for counts as rejected by the app (a filter). A first key
  with no case (a digit, a space, a sign) shown as typed says nothing of what the field does
  to letters ("42 quick brown foxes" into an upper-casing field): the keys go one at a time
  until a letter with a case shows as typed or a key is rewritten, or until the rest holds no
  letter with a case. A key the field drops (no change within the cap: a filter) ends that
  probe too, and the rest goes in chunks: a filter rewrites no letters, and each key filtered
  cost the cap ("1 2 3 4 a" into a field that strips spaces took 1.2 s, issue #299). A field
  whose input type is a phone number, a number or a date (from the node, else from the
  keyboard's editor settings when both packages are known and are the field's app), where a formatter may rewrite letter-less text partway through
  ("555" as typed, then "(555) 1"), is probed through keys with no case and dropped keys too,
  until a key is rewritten: from there it is typed one key at a time and judged. A field that
  shows its keys as typed gets the rest in chunks, as before.
- Only keys typed one at a time get a verdict. Keys in chunks get none, and are never
  repaired: a field that is only behind (a Flutter field shows keys several frames late, or in
  bursts) shows the same subsequence a field that lost keys would, and a repair on it typed
  keys twice ("gamma" became "gammamma", issue #297). So a plain field that lost keys in
  chunks (a slow app under load) is not caught here; the flow's next assertion is. Its text
  is a subsequence of what was typed, as a filter's is: neither rewrites, so nothing in the
  field tells a loss from the app's own dropping, and a verdict could act on a filter (issue
  #299 looked for a positive signal and found none that a filter or a field behind does not
  also give).
- Except in a Compose field (a field under an `androidx.compose.ui.platform` host view, and no
  WebView between them; issues #595 and #598): its rest always goes one key at a time
  ("paced"), never in chunks. A Compose app often keeps the field's text in a state that its
  view model sets later (a `remember(value)` keyed on the saved value, a value that goes
  through a reducer on another thread): under load the saved value comes back after newer
  keys, the field shows that older text again for a while, and a key that lands then is
  applied to it. In chunks the field ended with most of the text gone ("QA Test Biz" became
  "Q " or "QA Tet"), and #595's repair of one lost key could not mend it. So each key goes in
  once the field shows the key before, holds that text for a quiet window (two frames to start),
  and does not show an older text of this typing again: a field back on an older text is
  waited for (up to the cap plus a second) until it comes back to the newest one, and the
  quiet window grows to the delay seen between a text and its late return plus two frames, up
  to the cap. The field keeps its caret where it was on the older text, so the caret is put
  back after the typed text before the next key (keys after it went in in the middle: "Q Test
  BizA"). Maestro gets by with a fixed 75 ms after each key and no read-back; here a field that
  saves at once costs about the quiet window a key. A key whose result is not the text before
  plus that key (an app that inserts, clears or formats) is followed by a quiet window of the
  cap. A key that landed on an older text (the field shows an older text plus that key), or a
  key that showed nothing and then came with a later one (it was only late), makes the text
  judged at the end: it must be the text typed, leaving out keys the field rejected, or it is
  repaired (deleted back to the first key out of place and typed again one key at a time, each
  DEL after the same wait) and then must match, or the request fails with `typing lost keys`.
  Once a field was seen back on an older text, a key that showed nothing counts as lost, not
  rejected (a key handled while the older text showed can vanish when the newer one comes
  back), and the text is read for a quiet window of the cap after the last key and judged the
  same way. Without either the end text gets no verdict, as for any field, so an app that
  clears or cuts its text (a code field, a chip input) passes. A key that shows nothing, with
  no event, in a field that took a key of its kind, is not taken as filtered at once: the agent
  waits for the field to hold still, and if it still holds the text before that key, sends the
  key once more. On the testbuddy CI emulator a key typed while the field took back its saved
  text vanished with no event and no older text seen ("QA Test Biz" became "QA Test Bi" and
  "QA TestBiz", and the step passed). A key that shows on the second try was lost; it stays
  marked as missed, so a late copy of it still makes the end text judged and repaired. A key
  that shows on neither try counts as rejected (a filter), and the same character is not sent
  twice again in that typing, so a filter costs one more key per character it drops. A key
  answered with a text this typing never showed, that is the text typed so far with
  characters missing (not empty, in order), also makes the end text judged: on that emulator
  a save landed between reads, the field went from "QA Test Bi" to "QA TestBi" when "z" went
  in, and as that text was never seen before it did not count as an older one.
- At the end of keys typed one at a time, the field's text is read until its last key shows,
  something that is not part of the text shows, or the text has stayed the same for two
  frames, up to the cap. Keys are taken as lost when the text has keys missing, its last key
  is there (a lost key is lost to the key after it, so the last one never is), and a missing
  key is one the field was seen to show. A loss is acted on only when it is final: the text
  has stayed the same for the whole cap and still shows it (it is judged again, up to 3
  times, while it changes; one that keeps changing gets no verdict).
- The repair: the keys from the first one missing are deleted, one DEL at a time and read after
  each (a DEL deletes a whole emoji), and typed again one key at a time, once ("repaired"), in
  the same field only. Before each DEL the text must still be the one read last: a text that
  moved on before the first DEL is judged again (once). A DEL the field does not show within
  the cap stops the repair, as does a text that moved on after a DEL or a focus that moves.
  Each key typed again must add itself to the text and nothing else: a field that shows more
  (keys that were only late) or anything else stops the repair at that key. A repair that
  stops, or keys still missing, fails the request: `typing lost keys: the field holds "QUIK",
  expected "quick brown fox" (...)`, the reason in the brackets.
- No verdict, and nothing deleted, for anything else: keys in chunks, a mask's or formatter's
  characters, autocorrection, a text cut short or cleared by the app (a max length, a code
  field that clears itself), focus that moved, custom and password fields.
- A key typed one at a time that the field does not show within the cap counts as rejected
  only once its app showed it was running after the key (an accessibility event of its own UI,
  or a frame its window presented) and the field still did not show it a cap after that (issue
  #299). Until then the key is waited for, up to 1 s more, so the next key cannot overwrite a
  key that is only late: on an emulator under load "fast" typed into an upper-casing field
  became "FAT" and passed. A filter's app sends no event when it drops a key (seen on the
  device), but a View or Compose app draws after a key, so a filtered key costs about the cap.
  A frame is weak proof (a spinner draws while the UI thread is stalled), so a key behind a
  stalled app next to a spinner can still count as rejected and go unseen, as before; it never
  types a key twice. An app that shows neither (an idle Flutter app: its frames are not
  counted) waits the whole extra second per dropped key, then the key counts as rejected.
- A key typed one at a time that never shows through that wait, in a field that has taken a
  key of its kind (a letter, a digit, a space, or the same character), was lost, not filtered
  (issue #299: on a loaded emulator an upper-casing field never showed the "s" of "runs", and
  the step passed):
  a filter drops a kind of key, and this field takes that kind. It is sent once more only on
  proof it was lost, as for the first key: an event of the app's own UI after the key, then a
  cap with no change. Never on the wait's time bound, and never on frames alone (an app
  stalled 1.5 s on "c" showed the original late while a copy went in unwatched: "abcd" became
  "ABCCD"); those only count the key rejected, as before. Unless the field shows a change
  first (the key, only late), the key goes once more and must show as the text before it plus
  that key and nothing else, and stay so for a cap; anything else fails the request. The reply
  says `repaired`. A kind the field never took stays its filter's, and is sent once.
- A full field: one at the max length its node reports gets no key more, and the rest counts
  as rejected (the request passes, as on main). An app that caps its text in its change
  handler reports no max length: when a key sent again still does not show, the next key goes
  once. Not shown either, with the app shown running through both waits (an event of its own
  UI) and the field still the same a cap later, the field is full (the rest rejected, the
  request passes); shown, keys arrived after a gap, a real loss, and the request fails: `the
  field did not take "e" ...`. A last key sent again is taken as the field being full on the
  same proof. A wait that ended on its time bound or on frames is an app that may be stalled
  with the keys queued (they showed later: "ABCCD"): the request fails, `the app stopped
  responding while typing: ...`.
- A field that cannot be read between keys typed one at a time, from an app that sends no event
  for 1 s, fails the request: `the app stopped responding while typing: ...`.
- Known limits (issue #299): a formatter in a field whose input type says text (not phone,
  number or date) that rewrites letter-less text partway through still gets chunks and no
  verdict. A first key lost on an idle screen, whose app's UI sends no event within that wait,
  is not typed again: the request fails, naming the first key. The proof that a key was lost
  is an event of the app's own UI after the key: it only holds if no such event can arrive
  while the key is still queued. Synchronous injection rules that out for View and Compose
  fields; for a Flutter field, whose engine handles keys apart from its UI events, a key still
  queued while the UI keeps sending events can be taken for lost and typed twice.

**Android erasing** (agent 0.1.53, issue #289). `erase` deletes `n` characters from the end
of the focused field's text, as Maestro's `eraseText` does (n DEL presses; the flow's default
is 50, which erases a field holding no more). Its postcondition, for a native plain-text field
as above: the field holds its old text less its last n characters (empty when it held no
more), counted in graphemes, as a DEL deletes (a field that deletes code points leaves a
longer prefix, which passes too). So:

- The caret goes to the end first (`ACTION_SET_SELECTION`, else the End key), always: a tap
  leaves it where the finger landed, and a field's reported selection is not trusted to skip
  that. The DELs then wait until the field reports the caret at the end, on events and every
  frame, up to the cap: a Compose field answers the action at once but moves its caret a frame
  later, and DELs sent before that took what was before the old caret (`S FAST` left).
- n DEL keys follow, in chunks, the last waited for: the app sees key presses, and code boxes
  whose DEL in an empty box moves the focus back get the rest, as from a keyboard.
- The field is read back, on accessibility events and every frame, until it holds the expected
  text or has stayed the same for a whole cap of 300 ms (1 s with `ci`), up to three caps. One
  read when it shows the DELs at once. A field still catching up (a lagging read, as in issue
  #297) is never repaired; one still changing after the three caps gets no verdict.
- Only what DELs leave when they went wrong is judged, as typing judges only lost keys: text
  left over at the end (a prefix of the old text), or the old text with a run taken out before
  its end (a caret that was not at the end). Any other text is the app's own (a mask, a
  formatter, a `+1 ` prefix or a `0` it puts back): no verdict, nothing set or deleted.
- Judged, still and not right: one repair (`erase: "repaired"`), on a fresh read. Erasing it all sets
  the text empty (`ACTION_SET_TEXT`). Text left over at the end is deleted one DEL at a time,
  the field read afresh before each DEL, and a DEL it shows no change for ends it. Text taken
  from before the end (a caret that could not be moved) is set to what the erase leaves. A field
  that goes back to the very text it held after a repair it took writes that text itself: no
  verdict, and so does a repair DEL the field does not show (a mask that puts its separator
  back: `12/31` shown as `12/31/`). Still not right, the request fails, saying whether the text
  set was refused: `erasing: the field holds "S FAST", expected "" (...)`. `erase: "repaired"`
  is said only of a field that was put right.
- Known gap: a field that refuses both ways of moving its caret (the selection action and the
  End key) and whose app quietly undoes an accepted `ACTION_SET_TEXT` passes holding the tail
  the DELs left: the text set's undo reads as the app's own text.
- No verdict for custom and password fields, or when the focus left the field after the DELs.
- A Compose field (issue #598) gets its DELs one at a time, not at once: each once the field
  holds its text for a quiet window (two frames to start; 300 ms once its text grew back, a
  save of an older text landing late), with the caret put at the end first. When it shows what
  the erase leaves, it must hold that for the cap; a late save that brings text back is erased
  again (`erase: "repaired"`), up to the request's own deadline, after which it fails as above.
  In a burst, DELs that landed on a text a late save brought back left part of it in the field
  ("QA Test Biz" erased by 20 left "Te", and the next text typed ended "...882Te"), and the
  erase passed: the field showed "" once, before the saves came back.

`pressKey: Backspace` is a `key` request, one DEL at the caret, and none of this applies.

**iOS erasing** (issue #301). The same postcondition and rules as Android's, for a field that
reports its text (not a secure field, nor one whose value reads as its placeholder); `erase`
deletes `n` characters from the end, no more than the field holds. What differs:

- XCTest has no selection action and reports no caret. The caret goes to the end with the down
  arrow, typed as a hardware key: it moves the caret a line down, and from the last line (a
  single-line field's only one) to the end of the text. One goes for every line the text can
  take: one a line break, and one for every field width / 16 points of characters; those past
  the end do nothing. 16 points undercounts wider text (CJK, emoji, large type, padding): the
  caret then stays above the end, and the read-back fails the step (it is seen, not silent).
  A field under 28 points tall (too short for two lines) holding no line break gets exactly
  one; XCTest reports a multi-line SwiftUI TextField as a text field, so the element type
  cannot tell, and two wrapped body lines fit in ~41 points. XCTest reports no caret, so no
  down arrow can tell it reached the end: they all go, while the op's time lasts (before the
  DELs, the time kept for the keys); out of time, the request fails with nothing deleted.
  Each costs ~0.25 s (its record's confirmation); the read-back of a field that took the DELs
  ~0.1 s. Each is its own event record, confirmed before the next (a
  record plays only the first key of its path). Measured on the simulator: Control-E stops at
  the end of a line on screen; ⌘→, ⌘↓, End, Page Down and ⌘A are not taken with the
  simulator's hardware keyboard disconnected (its default); forward delete deletes nothing.
- The focus is read after the down arrows and before any DEL: a down arrow that moved it (an
  app's key command, a search field's suggestions, a web view) fails the request with nothing
  deleted, `erasing: the focus moved to X from field Y with the down arrows ...`. No field
  focused (the keyboard laying out again) is read again for up to a cap first. Fields with no
  identifier all read as "": a move between two of them is not caught there.
- No race to wait out: the caret moves as the app handles the key on its main thread, and
  testmanagerd confirms the key's record once the app has it, before the DELs go, so the DELs
  come after the move in the app's event queue (Android's selection action is a second channel,
  which Compose applied a frame late).
- The field is read back as on Android: until right or the same for a whole cap of 300 ms (1 s
  with `ci`), up to three caps; only an unerased start of the old text, or the old text with a
  run taken out before its end, is judged.
- The one repair is DELs from the end (XCTest cannot set a field's text, and ⌘A is not taken):
  the caret to the end again, then one DEL at a time, the field read afresh before each and the
  DEL waited for up to the cap. Text taken from before the end of a partial erase cannot be put
  back by DELs: the request fails at once, `erasing: the field holds "QUICK N FOX FAST",
  expected "QUICK BROWN FOX " (the DELs took text from before the end: ...)`. Otherwise, still
  wrong after the repair: `erasing: the field holds "X", expected "Y" (...)`. A repair DEL the
  field does not show on the old text's start is the app's own (a mask), no verdict, but only
  when the DELs took something: a field they left whole had its caret at the start, and fails.
- The host's reply limit allows for the repair and for 100 down arrows before the DELs and
  100 before the repair (`driver/ios/input.go`, `eraseBudget`).

Android only: `sh` (`cmd`, `timeout` → `code`, `out`, `timedOut` when it ran past `timeout`):
runs a shell command as the shell user. A command past its timeout is killed with every
process it started (issue #74), and the reply does not wait for a process that outlives the
command and keeps its output open (one left in the background) for more than a second: such a
child's output after the command ended is cut off.
`clicks` (→ `clicks`): the agent's count of view clicks so far (accessibility
`TYPE_VIEW_CLICKED` and `TYPE_VIEW_LONG_CLICKED` events); compared with an action's
`clicksBefore`, it tells whether a tap reached a view whose click event came after the reply.
`keep` (→ `idleMs`): the agent stays up to 30 minutes without a connection instead of one
minute (`tb test --keep-agents`; sent at cleanup, see "Messages").
`animations` (`on` bool): the host turned animations off or on (the agent reads the setting at
start); see [architecture](architecture.md#screens-that-never-stop-moving).
`location` (`lat`, `lon`, `everyMs` (default 1000) → `providers`; or `off: true` → `off`): mock
location on Android 12+. The agent adds the shell's test providers (gps, network, fused) the
first time, sets the point on each, and sends it again every `everyMs` on a thread of its own
(the fused provider forgets a fix that does not come again), off the request path: the host
sends one request per point and nothing in between (issue #72). A new point replaces the
repeated one. The repeats end and the providers are removed on `off`, when the agent exits on
its own (`exit`, the idle exit), and 50 s after the connection that set the point closed, unless
a new connection set a point by then: the host sets it again on any new connection, so the
location holds through a drop (the grace outlasts the host's 45 s reconnect window and ends
before the agent's 60 s orphan exit). An agent stopped with a signal cannot: it lists the
providers it added in `/data/local/tmp/tb-location-providers` while they are on, and the host
removes the ones listed when it stops an agent (`tb release`, a new agent's start). The
providers are listed before they are added. `hello` carries `location` (bool): a point is on. A
host that did not set one (a run that follows a killed one, within the grace) sends `off` when it
connects. Fails when no provider can be added, or the point cannot
be set; providers that request added are removed again. It carries no request token: sending
a point again is harmless.

iOS only: `launch` (`bundleId`, `args` [string], `env` {string:string}), `terminate` (`bundleId`),
`activate` (`bundleId`), `appState` (`bundleId` → `state`). More in [iOS](#ios) below.

### Settle params (on every action op)

| Param | Default | Meaning |
|---|---|---|
| `settle` | `true` | `false`: answer as soon as the input is injected |
| `react` | `false` | `true`: answer `changed` as soon as the UI starts changing, without waiting for it to settle (the host waits for that when it next needs a still screen) |
| `noChange` | 250 | ms to wait for the UI to start changing before answering `no_change` |
| `timeout` | 5000 | the longest settle wait, ms |

Action result: `result` (`changed` / `no_change` / `timeout`), `injectMs`, `settleMs`, `seq`.
Android adds `clicked` (bool: a view reported a click during the action) and `clicksBefore`
(the agent's click count before it; see `clicks`).

**Android touches into a new window** (issue #204). Android drops a touch sent into a window
just added whose input channel is not up yet (InputDispatcher: NO_INPUT_CHANNEL), and no app
sees it. The agent notes when each window is first listed (on `TYPE_WINDOWS_CHANGED`, at the
event's time; windows there when it started are old), and with `ci` (bool, sent by the host
in CI mode; #204 was seen on a CI emulator only) holds a `tap`, `doubleTap` or `press` until
the top-most window at its point is 400 ms old. Without `ci` the touch is sent at once (agent
0.1.50; 0.1.44 to 0.1.49 held it until the window was 100 ms old). Other windows coming or going never hold it; with no window that young on
screen nothing is read. The reply's `windowWaitMs` says how long it held the touch (absent when
it did not). A `tap` whose touch the platform did not inject says so in `notInjected`: `down`
(the DOWN was refused and nothing else was sent: no app saw a tap, so the host in CI mode sends
it again once, and fails the step if it is refused again; outside CI mode it fails the step at
once, saying the platform refused the touch) or `up` (the UP, injected waiting for the
result, was not delivered; the agent then sends a CANCEL so no touch is left down). After `up`
the DOWN may have reached the app, so the host does not send the tap again: the step fails,
saying the tap may or may not have taken effect.

**Android first input into a window** (agent 0.1.55, issue #280). The agent also remembers,
for every window id it saw being added, when it first came and whether it took input: a touch
(`tap`, `doubleTap`, `press`, `swipe` at its start point) or a key (`key`, `type`, `erase`,
`clear`, for the active window). This record outlives the window list: a full-screen dialog
drops the app's window from it, and the window comes back with its id. Windows there when the
agent started are old, and so is any id no higher than the highest listed then (ids only grow:
a window hidden at the start and listed later). While a window on screen is under 1.5 s old,
the agent reads the window at the input's point; a `tap`, `doubleTap` or `press` reply then
carries `firstInWindow` (bool: the first input that window ever got; a DOWN the platform
refused counts as none), `windowAgeMs` (since that window first came) and `windowOver` (bool:
it came in over the app: the class of its window-state event is not an Activity its package
declares (a Dialog, a sheet, a popup; asked of the package manager), and it came while a window
of its own package, or of the last input's package, was listed; false for every Activity but
one of another package floating on the last input's package's window, inset on every side
within its last listed bounds, that window off the list since (the runtime permission dialog, issue #317), and for a window
whose window-state event the agent did not see; it fails closed: any of the
window's events naming an Activity, a view's class, or a first event more than 1 s from the
window's coming makes it false). With no window that young nothing is read and none is sent; a window older than
that never qualifies, so its input need not be noted. The host sends again a tap that provably
changed nothing whose touch was `firstInWindow` and `windowOver` into a window under 1.5 s old
(docs/architecture.md, "Sends again a tap that provably changed nothing"). iOS's `appActive:
false` on a tap (issue #290) feeds the same rule, for a guarded tap only with `touch: "none"`.

**Android aimed touch** (agent 0.1.58, issue #321). Every `tree` reply carries `read`, the
agent's number for that read (numbers start at random, so one from before an agent restart names
no read of this agent). The agent keeps the nodes of its last 8 reads; it evicts a whole read at
a time, all its windows together, when a ninth comes. Of each read it keeps only the nodes a tap
may aim at: shown, with text, a description, a resource id or a hint, or clickable,
long-clickable, checkable, editable or focusable (not bare containers). A `tap`, `doubleTap` or
`press` may carry `aim: {"read": <read>, "window": <window id>, "ref": <place>}`: the very node
the host aims at, `ref` being its place, from 1, among all the nodes written for that window in
that read, whether it has a resource id, a delegate's id (React Native's testID), is a virtual
node (Compose) or has no id at all. Right before the DOWN the agent refreshes that node
(`AccessibilityNodeInfo.refresh()`: it asks the app's process for it by its source id, past the
node cache, so its bounds are current, a translation no event told of included), and when it is
still there, shown, and still the same node, the reply carries `aimAt: [l, t, r, b]`, where it
was then. The same node: its resource id, text, description and class unchanged by the refresh,
since a recycled view (a list row rebound in place, a reused lazy item) keeps its accessibility
id and answers with its new content. The refresh runs on a thread of its own and the touch waits
for it 100 ms at most; one still running from before is not waited on. `aimMs` is how long the
agent spent on it (about 1 ms on an emulator). No `aimAt`: a read or node not kept, a node gone,
not shown or rebound, or a refresh over its budget. When `aimAt` contains
the touch's point, the host does not take a move of the target found after a tap no view
reported as clicked for a layout shift that made the touch miss, and does not tap it again
"where it is".

### Window

```json
{"id": 12, "type": 1, "active": true, "focused": true, "pkg": "com.app", "title": "...",
 "b": [l, t, r, b], "nodes": [Node, ...]}
```

`type`: 1 application, 2 input method (keyboard), 3 system, 4 accessibility overlay.
Windows are ordered top-most first.

### Node

Nodes are a pre-order list with depths (no nesting); the host rebuilds the tree.

```json
{"d": 2, "b": [l, t, r, b], "c": "android.widget.Button", "t": "Sign in", "cd": "desc",
 "id": "com.app:id/go", "h": "hint", "e": "error", "sd": "state", "v": "value", "f": 4099}
```

Empty strings and zero flags are omitted.

| Key | Android | iOS |
|---|---|---|
| `c` | class name | element type name, e.g. `Button`, `StaticText`, `TextField` |
| `t` | text | title, else value (fields: their value) |
| `cd` | content description | label |
| `id` | resource id | identifier |
| `h` | hint text | placeholderValue |
| `v` | | value (raw) |
| `pb` | | Optional sub-point bounds `[left, top, right, bottom]` when an edge is fractional. `cropOn` takes the crop's origin and size from these, each truncated toward zero to whole points, then scaled to pixels, so one element crops to one size wherever it sits on screen (issue #323). An element partly off screen crops to its on-screen part, the intersection of its bounds with the screen (issue #495); Maestro instead starts the crop at the screen edge and keeps the element's full size, taking in pixels beyond the element. This is not Maestro's arithmetic: Maestro truncates each edge, so its crop size still depends on position, by up to a point. With `cropOn` only, `assertScreenshot` compares a crop and a reference that differ by at most 1 px in width and height on their common area; a bigger difference fails on size. A full-screen `assertScreenshot` still requires an exact size match. Only the iOS agent sends `pb`. |

Flags `f` (bits): 1 clickable, 2 enabled, 4 focused, 8 scrollable, 16 checked, 32 selected,
64 checkable, 128 password, 256 editable, 512 long-clickable, 1024 focusable,
2048 showing hint, 4096 visible to user, 8192 can scroll forward (more below or to the right),
16384 can scroll backward (more above or to the left). The last two are Android only.

Android also sends, when the app reports them, `ci`: a list's `[rows, columns]` (-1 when
unknown) and `ii`: an item's `[row, column]` in its list.

## iOS

The agent is an XCUITest runner (`agents/ios`), listening on `127.0.0.1:<TB_PORT>`. Points, not
pixels. How it learns about changes, and what is pushed versus read, is in
[research/ios-events.md](research/ios-events.md).

**hello / info extras**: `agent` (agent version), `build` (the build id the host started it with,
`TB_BUILD`; `version` carries it too), `udid` (the simulator), `pid`, `axHook` (bool: the
accessibility notification hook is installed). `info` also has `seq`, `settledSeq`, `quietMs`,
`axRegistered`, `treeMode`; `keyboard` costs a query, pass `"keyboard": false` to skip it.

**Liveness (issue #48)**: the agent runs requests one at a time, and some take long (a launch
waits up to a minute). The hello, `ping` and `info` with `"keyboard": false` are answered at once
instead, even while another request runs: a runner that is only busy still answers the host's
probe and is not replaced. These answers carry `busy`, the op running (`""` when none),
`busyMs`, how long it has run, and `busyLimitMs`, when it counts as stuck (90 s, or the op's own
`timeout` plus 30 s if longer); `keyboard` is the one seen at the last tree read. Once the op has
run past its limit they wait behind it again, so silence to them means the runner is stuck, and
the host replaces it. The host waits for a busy runner of its build to finish its op before
using it, up to that limit.

**One client (issue #47)**: the runner pushes events to one connection, its client. A
connection that comes while there is one does not close it: it gets the hello and answers to
`ping` and `info` (the probe, which another simulator's tb sends to the ports it looks at), and
becomes the client at its first other request, or when the client leaves (the newest
connection still open then). The client it replaces is closed then. With no client, a new
connection is the client at once. Events reach the client only after its hello.

**Windows**: the foreground app (type 1, `id` its pid, `pkg` its bundle id, `title` its name); the
keyboard (type 2) split out of the app's tree when it shows; a SpringBoard alert over the app
(type 3, permission prompts and the like). SpringBoard alone (the home screen) is a type 1 window
with `pkg` `com.apple.springboard`. `tree` also returns `timing`: `snapMs`, `walkMs`, `nodes`, `mode`.
A read that waited 1 s or more for the agent's main thread (held by an earlier XCTest call still
waiting on the app) also returns `mainWaitMs`, that wait in ms; a prompt read leaves it out, as an
older agent always does (issue #255). The host only names it in a slow read's stall signs ("app
main thread held for 12.7 s"); it changes no timing.
With `ci` (bool, sent by the host in CI mode; a launch's own `ci` counts too, and the agent's
own screen reads for other ops follow the last `tree` or launch), a failed query of the app in front (an empty list of
active applications: an accessibility timeout on a starved simulator) reads the last app seen
in front if XCTest still has it in the foreground, or asks again twice and then reads
SpringBoard; in a launch's first-tree wait it says it is not known and the wait asks again
(issue #142). Without `ci`, it reads SpringBoard at once.

**Nodes**: `c` is the XCUIElement type name (`Button`, `StaticText`, `TextField`, `SecureTextField`,
`Switch`, `Cell`, `Other`, `Key`, ...). Flags: clickable (1) for buttons, cells, links, keys,
switches, segmented controls and text fields; enabled (2); focused (4) = keyboard focus; scrollable
(8) for scroll views, tables and collection views; checked (16) for a switch, toggle or checkbox
whose value is `"1"` (or React Native's spelled `"checkbox, checked"`); selected (32);
checkable (64); password (128) for secure fields; editable (256) and focusable (1024) for text
inputs; showing hint (2048) when a field's value is its placeholder; visible (4096) unless the
frame is empty or outside the app's frame.

**iOS launch readiness.** With `pid` and `readTree: true`, `awaitPackage` resolves for the
specific launched process once its accessibility tree is readable. It returns the normal tree
fields and generation in that response. The host can consume this tree once while the
generation is current. Foreground changes wake the waiter. An exited PID fails immediately
when observed. A system permission alert can be returned above the launched app. While the
app is not ready yet (XCTest's ui-testing error 10001) the agent keeps waiting. With `ci: true`
(sent only in CI mode) it also keeps waiting while the app is not answering accessibility yet:
XCTest's "Error getting main window" (automation-support error 8) with `kAXErrorIPCTimeout`
(issue #85), `kAXErrorServerNotFound` (issue #126) or `kAXErrorCannotComplete`; without it
those fail the launch at once. After one of the accessibility errors it reads again on the next
event or after 250 ms. If the wait ends on one of them, the error reply carries
`"transient": true`. In CI mode the host asks the same launch again (up to three asks, at least
0.5 s apart, within the first ask's reply timeout plus one more budget) when the answer is late,
the error is marked transient, or, from an agent that does not mark it, the error's text is
that "Error getting main window" family; every other error fails the launch at once. Outside
CI mode it asks again only after a late answer, once. Each retry is written to the run's trace.

**iOS input after a return to the foreground** (issue #290). An app brought back from the
background (`launchApp` without `stopApp`) is listed in front, with its whole tree, as soon as
SpringBoard starts the animation that opens it; until that ends UIKit holds the app inactive and
SpringBoard draws its window scaled, so a touch lands where the scaled window is (on a
simulator, ~30 pt above the point: a tap on a counter took the Back button above it). The probe
publishes each app's phase: the state of `dev.testbuddy.lifecycle.<pid>` (0 unknown, 1 active,
2 entering, 3 inactive, 4 background), set from UIApplication's foreground, active, resign and
background notifications, a process starting at entering, and a post of
`dev.testbuddy.probe.changed.lifecycle` on each change, which wakes the agent. `awaitPackage`
(once the app is in front; with `readTree`, each read of the launch's first tree is held
while the launched pid is entering and in front, its phase read from the notify state whether
or not the agent has heard the probe's hello), `activate`, and every input action to a probed
app (`tap`, `doubleTap`, `press`, `swipe`, `key`, `type`, `erase`, `clear`, `hideKeyboard`)
first wait while the app in front is entering (or background: it is listed in front before
UIKit tells it it is coming back) and still in front, up to 3 s and the op's time left
(`awaitPackage`: its `timeout`; `activate`: its 10 s gate bound; actions: their deadline).
Inactive is not waited on (Control Center: the touch is for that). UIKit posts no "will resign
active" to an app that never became active: one launched under a system alert stays entering,
and the wait ends when SpringBoard lists itself in front. A reply whose op waited carries
`awaitedInputMs`; `appActive: false` when the app was still entering and in front at the end of
the wait (the input went anyway; the agent logs it). The host writes to the run's trace a wait
of 50 ms or more ("dev.app was coming to the foreground: waited 256 ms for it to take input",
"tap: the app was ...") and every `appActive: false` ("... was still coming to the foreground
after 3000 ms; going on anyway").
`appActive: false` on a tap is the iOS input to the shared "a tap that provably did nothing"
rule (issue #280): it marks a touch that reached a window not yet taking input, as
`windowOver` does on Android: with the rule's shared checks (nothing changed, no click, the same screen, the target at the same bounds), the tap is sent again, at most twice; a guarded tap only when its receipt says `touch: "none"`.

**iOS targeted input.** For a unique named app button, `tap` can carry `targetID`,
`targetPID` and `targetSeq`. The iOS agent checks the live frame even when the tree generation
still matches, because layout can move before the change event arrives. In a
probed simulator app, a single armed touch at the requested point can also be withheld at
delivery when its unique accessibility frame has moved: off the point, or (issue #103) with its
middle more than half a point from where the agent's own check read it just before sending the
touch. A move that starts in that gap can leave the point on the frame while SwiftUI's button,
laid out where the move ends, does not take the touch. `targetMoving: true` drops the second
check, for a target that never stops moving; the runner sends it on the one newly resolved
attempt after a withheld tap. The arm is one-use and expires after a second.
The agent waits briefly for the probe's completion callback for that touch, because XCTest can
report completion before UIKit processes the touch ending. The probe acknowledges rejection
after consuming that touch through its end, with a flag (the top bit of its rejected state) when
it withheld the touch because the target moved. Multi-touch or incomplete identification yields
no rejection receipt. The agent returns `withheld: "preflight"` (its own check, on a fresh read
of the app, did not find exactly one enabled button with that id, nested in another button or
not, under the point; issue #39: it then also returns `withheldWhy`, what it found, and
`liveFrame` `[l,t,r,b]`, the button's frame, when it found one), `"delivery"` (the probe did) or `"moved"` (the probe found the target moved
since the agent's read, issue #103) when no tap reached the app, permitting one newly resolved
attempt; after `"moved"` the runner makes it only in CI mode, and elsewhere fails the step,
saying the target was moving. A matching touch-driven UIKit
action can return `clicked: true`. SwiftUI gestures may provide no such action receipt; the
probe can instead report `targeted: true` when it observed the full touch that began at the
named button's live frame. When the probe saw that touch end cancelled (issue #131: the
system took it back before it lifted, so no button acted on it) and no control reported its
action, the agent returns `cancelled: true` instead. In CI mode the runner finds the target
again and taps it again, at most twice; elsewhere it fails the step, saying the touch was
cancelled before it ended. A touch the probe watched (a probed app, a named target, not
withheld) also returns `touch` (issue #134), how the probe saw it end: `"ended"` (it lifted;
`targeted` says whether it began on the target's live frame), `"cancelled"`, or `"none"` (no
receipt for it within the agent's short wait). It changes nothing the runner does: the tap's
trace line ends with the receipt, e.g. `(sent in 41 ms, waited 212 ms; touch targeted,
clicked)`, or `touch cancelled`, `touch withheld at moved`, `touch lifted, not seen on the
target`, `no touch receipt`, `no probe` ("clicked" only for this receipt's `clicked: true`).
An older agent sends no `touch`: its untargeted touch's line then says nothing of how it
ended, as that is unknown. A tap with `targetID` and `targetSeq` that was not withheld also
returns `changedSinceRead` (issue #149): whether the UI made a solid change (one that holds
it unsettled; a ticker's restless changes do not count) after the change count `targetSeq`,
taken just before the touch went out, so the tap's own press and action do not count. SwiftUI
routes a touch to a new layout at once while the frames read stay at the old one for a while:
only after such a change can a touch reported on the target have landed off it. In CI mode
the runner then reads the target again 500 ms after the touch, and fails the step when it
moved off the point with no sign the tap took (it never taps a second time). An older agent sends no
`changedSinceRead`: the runner takes it as no change, and never looks again. For consecutive
probe-guarded taps, the runner can reuse an already
visible button after a fresh observation agrees on its identity, location, window, scroll
container, and screen structure. With only a touch receipt, it also checks that the next
button stays put. Other targets follow the usual settling path. The runner does not implicitly
replay an ambiguous guarded tap. For typing immediately after
a named editable-field tap, `type` carries the target ID and PID and checks keyboard focus
before sending characters. It can refocus the field once and waits on agent notifications.
With `ci: true` (CI mode) the refocus is a touch at the middle of the field's part on screen
through the same input path as `tap` (no XCTest wait for the app to go idle; another field's
keyboard is hidden first, and a field off screen is not touched, issue #46); without it, any
keyboard is hidden first and the field is tapped with XCTest's `XCUIElement.tap()`, bounded by
the op's deadline like every other wait.

**iOS undelivered input (issue #334).** `tap`, `doubleTap` and `press` carry `ci: true` in the
host's CI mode. With it, a `tap` or `doubleTap` whose touch nothing says reached the app (no
probe receipt that saw it end, no control's action) answers `delivery`, a token; without it
the agent tracks nothing (no token, no asks to the app), as the host asks only in CI mode. The
token (each agent's tokens start at a random base: a token from an agent that ran before names
nothing, and is answered unknown). The agent works the verdict out from then on, off the op's
thread. The host may ask `delivery` with `token` and `timeout` (ms, at most 5000), and does so
only in CI mode, after the tap's settle; the agent answers `verdict`:
`"delivered"` (the app in front, or any process but SpringBoard, reported the touches
completed from the last lift on: testmanagerd's user-testing notification), `"notDelivered"`
(only SpringBoard, told by its pid, reported them, and the app answered the agent's two asks to
say when its run loop is idle, XCTest's `notifyWhenRunLoopIdle`, asked 250 ms after that report
and 500 ms after the first answer, each within 100 ms, with no report from it all along; those
answers come over the automation session, not testmanagerd's relay, hence the 500 ms and the
promptness) or `"unknown"` (a late answer, no verdict 1.2 s after SpringBoard's report, no
report from any process within 500 ms of the lift, SpringBoard's pid not known, an unknown
token, or the timeout). With it come `reportMs`, when SpringBoard's report came (ms after the
lift; absent without one), and `answerMs`, each idle answer's lag (ms), and `pending: true`
when the timeout came before the agent decided (the evidence is then what it had seen so far).
A `swipe` with `ci: true` answers a `delivery` token too (issue #111: scrollUntilVisible asks
about a drag or fling that left its list unmoved). A swipe testmanagerd confirmed only
implicitly (`unconfirmed`), with no report from any process, is `"unknown"` at once, never
`"notDelivered"`: that confirmation does not show the system routed the touches. `reportMs` is
then its time and `implicit: true` says so (the host never sends such a swipe again). The host writes them
to the trace for any verdict but `"delivered"`, every replay's included. When the app's own
report comes within 3 s after a `"notDelivered"`, the agent logs it ("the app's own report came
… after the notDelivered verdict"). Only `"notDelivered"` lets the host send the tap again (CI mode, an
element of the app's own window). Swipes carry no token (issue #337). An older agent sends no
token, and the host does not ask.

**iOS watched taps (issue #324).** A `tap` on a button found by its text (no `targetID`) can
carry `watchFrame` `[l,t,r,b]`, the button's bounds in points as the runner read them. In a
probed app the agent arms that touch as a named one, with the marker `TBWatchedTouch` in place
of the id's hash (TBTouchGuard.h); the probe never withholds it, and its receipt says whether
the touch reached the button (`tbTouchReachedTarget`): walking up from UIKit's hit-test view, an
accessibility element with the button's bounds (each edge within 1.5 pt; never for a button as
big as half the screen) comes before any view that lies outside the button or is hidden, all
but transparent or `accessibilityElementsHidden`. The agent then returns `reached: true`: the
touch went to the button's own view or one inside it, not to something over it. A veil hidden
from accessibility is not, even inside a container the button's size (no element), nor is an
overlay the button's size over it; SwiftUI's and
Flutter's buttons have no view of their own (the touch goes to a hosting view), so theirs never
reach. The runner uses it only to tell a press that changed nothing because there was nothing to
change (React Native's Button, custom-drawn options) from one a hidden veil took, which it
sends again once the screen changes (`swallowedByHidden`). An older agent or probe sends no
`reached`: unknown, as before.

**iOS typing deadline (issue #46).** `type` and `erase` carry `replyMs`, how long the host waits
for their answer. Every XCTest read they make (which field has the focus, the keyboard, the
field's frame) waits for the app on the agent's main thread, and an app whose main thread is
busy answers none: the agent gives up on such a read at its own deadline (2 s before `replyMs`,
less the time kept for the keys) instead of waiting with it. Before any key it answers
`"transient": true` with what it waited for ("typing did not start: the app did not answer
accessibility for 16.0 s (checking which field has keyboard focus); no keys were sent"). In CI
mode the host asks once more as a new request, noted in the trace; elsewhere that error fails
the step. Keys that went but were not confirmed are reported (how many of how many) and never
sent again: that error is not transient.

**iOS deadlines (issue #130).** The same deadline bounds `tree`, `key` and `hideKeyboard` when
they carry `replyMs`; the host sends it on each, and without it they wait as before. `clear` is
always bounded, like `type` and `erase`: by `replyMs`, or without it by the host formula with a
5 s `timeout` (it answers within 18 s). The host never sends `clear`. A tree read the app has
not answered by then answers `"transient": true`, saying whether it waited for the main thread
(held by an earlier call to the app) or in the snapshot: "reading the screen did not finish: the
app did not answer accessibility for 30.0 s (taking the snapshot); nothing was read". The host
gives a read 2 s more than its 30 s (the agent answers 2 s before `replyMs`, so the app keeps its
30 s) and, in CI mode, asks once more. `clear`, `key` and `hideKeyboard` answer transient only
when nothing was sent ("hiding the keyboard did not start: ...; nothing was sent"); the host
asks `key` and `hideKeyboard` once more in CI mode, as for `type`. A call given up on that still
holds the agent's main thread is reported by the liveness probe as `busy` (`"<op> (given up on,
still holding the main thread)"`): past its op's limit the runner counts as stuck (issue #48).
A record played while an earlier one is still unconfirmed waits for it until the op's deadline
(10 s without one), then for its own confirmation for its own timeout, cut to what is left; if
the earlier one is still unconfirmed at the deadline, the record is not sent.
Every other device event waits the same way (issue #286), at most: `key`'s Home, Lock and
volume buttons until `replyMs`'s deadline, `rotate` 5 s, `launch`, `activate` and `terminate`
10 s each, and the `XCUIElement.tap()` with which `type` and `erase` refocus a field (outside CI
mode) until the op's deadline. testmanagerd refuses a device event while a gesture is
unconfirmed. One still waiting at its bound is not sent and answers transient ("rotating the
device did not start: ...; the device was not turned"). A device call that keeps running after
its op gave up on it (on the main thread) stays the event the next one waits for, and an XCTest
issue it raises late is only logged, never the next op's error.

**XCTest issues (issue #286).** An op never answers ok over a fatal XCTest issue raised during
it: XCTest reports some failures only as an issue, never by throwing. Fatal: a failed device
event or app lifecycle call ("Failed to press …", "Failed to synthesize event", "Failed to set
device orientation", "Failed to launch", "Failed to activate application", "Failed to
terminate"); transient when testmanagerd refused the event outright ("only one gesture can be
performed at a time": nothing happened) only when raised inside the op's own device call. A
`key` whose button the runtime lacks fails too (Lock on a runtime without XCUIDevice's
`pressLockButton`: "XCUIDevice.pressLockButton is missing"); before issue #286 the step
passed. The error says so: "pressing key 3: XCTest reported:
Failed to press Home button: …; nothing was sent". Other issues (XCTest's QoS warnings, reads
the agent deals with itself) are logged, and pushed as `xctIssue` events while `axTrace` is on.

**CI mode (`ci`).** The agents cannot read the host's environment, so the host tells them when
it runs in CI mode (`internal/ci`: `TB_CI`, else `CI=true`) with `"ci": true` on the requests
whose behaviour it changes, and sends nothing for it otherwise: Android `type` with
`verifyFirst` (the focus wait), iOS `awaitPackage` with `readTree` (waiting on accessibility
errors) and iOS `type` and `erase` (the refocus touch). An agent treats a missing `ci` as off.

**Action ops**: `tap` takes an optional `hold` (ms, default 18; the engine sends 10, or 20 for
switches and other tracking controls, alert and sheet buttons, and taps at a point). `type`
no longer fails when no field reports keyboard focus: it types at the first key's slow rate. Results add `probed` (bool: the
foreground app has the probe, so every change is pushed) and, rarely, `seenBy: "read"`: an app
without the probe changed in place, seen by one read after it reported idle (see ios-events.md).
`key` maps Android codes: 66 return, 67 delete, 61 tab, 111 escape, 3 home, 26 lock, 24/25
volume; 4 (back) is an error.

**iOS-only ops**

| Op | Params | Result |
|---|---|---|
| `launch` | `bundleId`, `args` [string], `env` {string:string} | `state`. XCTest's launch (no probe; the host launches with `simctl` instead) |
| `terminate` / `activate` | `bundleId` | |
| `appState` | `bundleId` | `state`: XCUIApplication.State (1 not running, 2 suspended, 3 background, 4 foreground) |
| `hideKeyboard` | `ci` (bool, sent only in CI mode) + settle params | action result + `hidden`. The probe resigns the first responder; without it, a short drag (scroll views dismiss the keyboard on drag). With `ci` those drags wait for SpringBoard first, as a `swipe` with `ci` does (issue #137); the agent's swipes then follow this request's mode |
| `treeMode` | `mode`: `public` / `fast` | the snapshot method (`public` = XCUIApplication.snapshot(), the default; `fast` = trimmed attributes through testmanagerd) |

Diagnostics (research; not used by the engine): `methods` (`class`, `protocol` bool → selectors with
type encodings), `axRegister` / `axUnregister` (`ids` → `ok`, `failed`), `axChange` (`ids` that count
as a change), `axTrace` (`on`: push every raw notification), `axStats` (`counts` by notification id,
`-1` = probe; `registered`), `fgReport` (what each foreground lookup returns), `idle` (`cap` → `idle`,
`ms`: one app-idle round trip).

**Extra events** (only while `axTrace` is on): `ax` (`n`, `name`, `pid`, `bundle`, `ms`, `payload`),
`probe` (`pid`, `count`; count 0 = the probe loaded), `appState` (`pid`, `bundle`, `state`),
`orientation` (`kind`: `device` / `interface`, `value`), `xctIssue` (`text`, `fatal`).

`rotate` returns once the app has turned (UIKit's OrientationChanged notification, at the end of
the rotation animation) and settled; `foreground` also returns `active` (every app the
accessibility client lists, with pids) and `ms`.


### Android mounted-cover readiness

`awaitCoverGone` takes `window` (accessibility window ID), `pkg`, `nodeId`, `class`,
`x`, `y`, and `timeout` (milliseconds). It returns `observed`, `gone`, and `seq`.
The agent observes a previously identified cover at the next input point, including
invisible nodes, and wakes on device events until that node no longer covers the
point. It does not stream repeated screen snapshots to the runner. The runner
refuses the tap if an observed cover persists through the timeout.

Normal `tree` reads still omit hidden nodes. Android's diagnostic-only
`includeHidden: true` includes them with their original visibility flag; `all`
continues to control window inclusion rather than node visibility.
