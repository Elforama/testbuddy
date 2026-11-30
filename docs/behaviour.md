# Behaviour worth knowing

- One tb at a time per phone or simulator: a `tb test` run, or an open `tb look`/`do`
  session, locks the device, so agents sharing a machine cannot drive the same device at once.
  A second runner is refused straight away with who holds it (or waits, with
  `--wait-for-device`); with several devices, a run uses a free one. Locks go with their
  process, so a crashed run never leaves a device stuck.

- Steps start as soon as the app settles (events), not after screenshot or hierarchy
  comparisons, so flows run faster. A flow that relied on a slow runner to give a slow
  backend time may need an `extendedWaitUntil`.
- `assertNotVisible` passes once the element is absent on a settled screen, instead of
  after a fixed 500 ms absence.
- On iOS, when SpringBoard alone comes in front of the flow's app (the home screen or the app
  switcher, with no alert of its own) without the flow asking for it (`pressKey: home`,
  `stopApp`, `openLink`, ...), a step waiting on the app says so in its trace at once. If the
  app is not back after 5 s, the step fails with what is in front, e.g. "the app switcher
  (com.apple.springboard) is in front, not com.example.app", instead of waiting out its
  timeout. Waits for an element to go (`assertNotVisible`, `notVisible` in `extendedWaitUntil`
  or `assertTrue`) never pass on SpringBoard, since it shows none of the app's elements; a
  `when`/`while` condition is then not met, never failed. System UI SpringBoard shows over the
  app (the contacts access picker, say) does not fail a step early. Steps whose screen reads
  were slow (2 s or more: a starved simulator) wait their full time and say so (issue #142).
- Android animations are off during `tb test` runs.
- On Android, stopping the app also clears what other apps left in its task: a permission or
  Google Play services dialog, a share chooser or a document picker the app opened stays in
  the app's task after `am force-stop`. `stopApp` removes the app's task, dialog and all
  (Android 10 and later; before, the next launch clears it), and `launchApp` after a stop
  (`stopApp`, the default, or `clearState`) starts the app in a clean task. `killApp` keeps
  the task and its saved state, and `launchApp: {stopApp: false}` resumes it as it is.
- In CI, tb gives slow runners more room and a second try where they need it. Outside CI
  none of this applies, and tb behaves and times as without it:
  - an iOS app's first screen read after a launch may take 70 s (XCTest waits up to 60 s for
    a new app to answer; 30 s otherwise), and a launched app whose accessibility has not
    answered yet is waited on and asked again, up to three times (otherwise the launch fails
    with XCTest's error);
  - listing the booted simulators may take 60 s (10 s otherwise);
  - an iOS swipe from an element (`swipe: {from: ...}`) holds the finger still 200 ms before
    it moves, and before it lifts creeps the last 8 points over 1.5 s, so a slider or pager in
    an app that is behind (stalled up to about a second) ends where the finger did (+1.7 s);
    so does a mostly sideways swipe between two points (`start`/`end`) that starts on a
    slider's thumb (other swipes still lift while moving, and may fling; every sideways swipe
    between two points reads the screen first to tell, which costs nothing when the screen in hand
    is current);
  - an iOS swipe or drag waits, at most 3 s, for SpringBoard to keep up before it is played:
    a SpringBoard that is behind holds the app's gestures, and a pager did not turn (no time
    while SpringBoard keeps up; otherwise it is played at once);
  - an iOS swipe that drags a slider's thumb sideways and leaves the slider short of where
    the drag ended (an app stalled longer than the creep) drags it again from its thumb, up
    to twice: only when the drag moved it toward the end or not at all, never a disabled
    slider, one under a window that came up, or from a thumb at the screen's edge (one more
    screen read per such swipe; a further +1.9 s per drag again);
  - a lookup, or a wait for an element to go (`assertNotVisible`, `notVisible` conditions),
    that reaches its deadline while the device has been silent reads the screen once more
    before it judges;
  - an iOS step waiting on the app while SpringBoard alone is in front of it gives the app
    10 s to come back before it fails (5 s otherwise), and a failed query of which app is in
    front reads the last app seen in front, not SpringBoard (otherwise SpringBoard, issue #142);
  - a tap whose target went out of sight, scrolled back to bring it into view, stops scrolling
    once the screen it was on is gone (the tap opened another) and passes (otherwise the
    scroll back goes on for its time);
  - `takeScreenshot` with `cropOn` takes the screenshot up to 3 times while the element moves
    as it is taken (otherwise once: an element that moved fails the command, saying so);
  - an iOS tap whose touch was withheld because the target was moving, or cancelled before it
    ended, is sent again on the target found again (otherwise the step fails and says which);
  - an iOS tap on a button that no control confirmed (SwiftUI), when the screen changed just
    before the touch, looks at the target again 500 ms after the touch, and fails the step,
    saying the target moved from under the tap, when it moved off the point with no sign the
    tap took, as when a layout shift lands just before the touch; it never taps a second time,
    and new content where the target was (a row its tap added) counts as the tap taking
    (otherwise the tap stands at once);
  - an iOS tap on a switch is checked by the switch's value: one that did not move within 1 s
    of the touch or 500 ms of the tap's reply, whichever is later, on a screen where nothing
    else changed either, is tapped once more (held 200 ms), as a switch ignores a touch the
    app gets down and up at once while its main thread is busy (otherwise the tap stands; a
    tap that took costs one screen read). A switch whose value the app sets asynchronously
    later than that still gets the second tap;
  - an Android tap into a window just added (whose input channel may not be up yet) is held
    until that window is 400 ms old (otherwise it is sent at once);
  - an Android tap whose touch the platform refused (nothing reached the app) is sent again
    once (otherwise the step fails, saying the platform refused the touch);
  - a tap that reported nothing and whose row is then gone from a list that otherwise did not
    change is taken to be opening its screen, and is not scrolled back for (otherwise the row
    is scrolled back for, as for one pushed out of view);
  - iOS `inputText` and `eraseText` give the field the focus back with a touch of tb's own
    (otherwise with XCTest's tap, which first waits for the app to go idle, within the same
    time limit), and ask once more when the app answered nothing before any key went;
  - an iOS screen read, `pressKey` or `hideKeyboard` that gave up because the app did not answer
    accessibility in time (its main thread busy), before reading or sending anything, is asked
    once more (otherwise the step fails with the agent's error, which says what it waited for);
  - a find, `scrollUntilVisible` or assert wait whose time ran out while the iOS simulator
    stopped answering, or answered slowly, for 10 s or more during that wait is given the
    stalled time back, once per step and at most its own timeout, and the trace says so; a step
    inside `runFlow`, `repeat` or `retry` counts on its own (otherwise the step fails, naming
    the stall);
  - Android `inputText` waits up to 1 s for a field to take the focus;
  - `waitForAnimationToEnd` on Android and iOS wants the screen still for at least 3 times the
    longest gap between its screenshots (otherwise 250 ms), so an app that stops drawing for
    a moment on a slow runner is not taken for still (no cost while screenshots are under
    about 80 ms apart);
  - Android `hideKeyboard`, when no keyboard has shown since the last tap, waits up to 2.5 s
    after the last action (or the screen's last change, at most 5 s) for one still coming
    up, and closes it (otherwise 1 s, at most 2 s);
  - on the web, a page whose DOM is ready but whose load never ends (an image that never
    answers, say) is waited on until its DOM has been still for 5 s (otherwise 2 s);
  - an Android agent that says hello but does not answer tb's first request within 3 s is asked
    again with 12 s, so a slow device is not taken for a stuck one (otherwise the start fails);
  - an Android emulator whose agent runs but gets no answer from Android itself is restarted,
    once per run, and the agent started again (otherwise the error says to restart it); the
    reboot ends a running `screenrecord` and other sessions' port forwards to it. A reopen of
    a lost emulator mid-run allows 3 min more for that restart (otherwise 3 min in all).
  - an iOS runner whose connection dropped is reconnected, or started again, for up to
    2 min, as a runner can take a minute to start on a slow CI Mac (otherwise 60 s).
  - an Android agent whose connection dropped is reconnected for up to 90 s, as a CI
    emulator can go offline for about a minute under load (otherwise 45 s).
  - an Android `launchApp` whose app is not in front 5 s after the start sends the start
    once more and waits the rest of the 20 s (otherwise one start; the error says what
    `am start` answered and what was in front).
  - Android `inputText` into a field that rewrites what is typed (upper-casing, a mask), which
    gets its keys one at a time, waits up to 1 s for the field to show each key (otherwise
    300 ms), and as long for the text at the end.
  - Android and iOS `eraseText` take a field's text as final once it has stayed the same for
    1 s (otherwise 300 ms), and wait as long for each delete of their one repair.

  CI mode follows `CI=true`, which GitHub Actions and most CI services set; `TB_CI=1` or
  `TB_CI=0` sets it either way. The full list is in
  [docs/architecture.md](architecture.md#what-ci-mode-changes).
- On Android, an accessibility service (part of the agent) is enabled while the agent runs:
  Jetpack Compose reports UI changes only when one is. It is removed when the agent exits.
- On Android, when the agent does not start, the error says whether adb sees the device and
  whether the agent's process runs. One that runs but gets no answer from Android itself
  (seen on CI after a launch that never came up) means the device is stuck: the error says
  to restart it, and in CI mode tb restarts an emulator itself, once per run.
- AI commands (`assertWithAI`, ...) are not supported.
- Web: the browser runs with its password manager and translate bar off (they put UI over
  the page). `swipe`/`scroll` scroll what is under the start point with a mouse wheel event;
  `scrollUntilVisible` scrolls that element directly. A JavaScript dialog is answered as it
  opens, the way a person clicking through would: `alert` and `confirm` with OK, `prompt`
  with OK and its default text, and a `beforeunload` "Leave site?" by leaving. The trace
  (`log.txt`) names each dialog, its message and the answer (`tb do` and `tb look` print it
  as a `note:`); a flow does not tap them. To answer otherwise, or to check that a dialog
  opened, see [JavaScript dialogs](running-tests.md#javascript-dialogs-web).
  A page whose load never ends (an image, media or beacon that never answers, or a
  third-party script or frame) is no longer waited for once its DOM is ready and has been
  still for 2 s (5 s in CI); the trace says it is still loading. The site's own scripts and
  frames, stylesheets and fonts are waited for up to 30 s.
  A tap on a `target=_blank` link, or on a button that calls `window.open`, moves the flow to
  the new tab, as a person's attention would; when that tab closes, the flow goes back to the
  tab that opened it. Network mocks cover new tabs from their first request, and `launchApp`
  closes every tab but the first.
  A `launchApp` or `openLink` to this machine (`localhost`, `*.localhost`, `127.0.0.1`,
  `::1`) whose connection is refused is tried again for up to 3 s, so a dev server started
  just before `tb test` has time to listen; then the step fails saying nothing is listening on
  that host and port. Other hosts, and every other error, fail at once with Chrome's error.
  `0.0.0.0` is not this machine's address but "every interface", so a `0.0.0.0` URL gets no
  retry: when a dev server prints `http://0.0.0.0:3000`, write `http://localhost:3000`.
- `scrollUntilVisibleIn` (tb only) finds an element in a list inside the scrolling page, a
  shelf of cards or a pane: the page scrolls until `list` (any item of that list) is in view,
  then that list scrolls until `element` shows.

  ```yaml
  - scrollUntilVisibleIn: {list: "Card 6-1", element: "Card 6-12", direction: RIGHT}
  ```
- `drag` (tb only; iOS and Android, not web) presses and holds, then drags: drag and drop and list
  reorders (SwiftUI `.onDrag`/`.onMove`, a table view's reorder, Android's `ItemTouchHelper`,
  Compose's `detectDragGesturesAfterLongPress`, a View's long-click drag and drop), which lift a row only after
  a long press, so a `swipe` cannot move them. The finger rests on `from` for `hold` ms (default
  800), moves to `to` in even steps over `duration` ms (default 1000), rests and lifts.
  `start`/`end` points can stand for `from`/`to`. `optional: true` on either selector makes the
  whole step optional, as with `swipe`. A drag longer than 10 s (hold + duration) is cut short in
  the iOS gesture trace (`TB_TRACE_MAX_NS`), a diagnostic only.

  ```yaml
  - drag: {from: {id: reorder_A}, to: {id: reorder_C}}
  ```
- Taps wait for a still screen, steer clear of covers (sticky bars, the keyboard) on Android
  and iOS, give disabled buttons up to 3 s, and system dialogs (Android "isn't responding",
  the iOS notifications alert) are answered ([docs/architecture.md](architecture.md)).
  On Android a tap into a window just added waits for it to take input (up to 100 ms, once),
  and a tap whose touch the platform refused fails the step, saying so (in CI mode it is sent
  again once; one whose release the platform did not deliver fails the step either way: it
  may or may not have taken effect).
