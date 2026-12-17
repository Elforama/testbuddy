# Buddy Bench scenarios

Buddy Bench opens on a **scenario list**. Each scenario is a self-contained part of the app
that puts a test runner in a known hard situation: slow screens, janky animations, system
dialogs, overlays, poor accessibility, every standard control, back stacks, and each
platform's own UI toolkits. One flow per scenario (`bench/flows/scenarios/*.yaml`) checks
all of a scenario's edge cases in one run, on Android, iOS and web, with the same ids and
texts (see [SPEC.md](SPEC.md) for the id rules and the original journey).

Rules for every scenario:
- Shared UI uses the same commands and assertions on Android, iOS, and web. Fix
  differences in locating or driving that UI in the runner, driver, or agent.
- A flow can branch when the product or system presents a different user experience.
  Explain the difference next to the branch. Select standalone capability flows in
  the suite when their screen or action exists on only some targets.
- Texts match exactly, including `…` (U+2026).
- Each scenario screen has a **Back** button (id `back`, text "Back") at the top left that
  returns to the scenario list (Android's system back and iOS's swipe-back work too).
- Everything is local and deterministic: no network. Timings are fixed (no randomness).
- State lives in memory for the app process; `launchApp: {clearState: true}` resets it.
- Portrait only (but Android's "Restored feed", which turns: issue #284). Phone sizes. The two-pane screen in "Lists" lays out two panes at any width.

## Flutter regressions

The Flutter edition runs [regression flows](flutter/flows/regressions). The account-list
case uses the transitions screen. The Tab and permission cases use the **Keyboard** and
**Permissions** screens. The other cases open from **Regression scenarios**. Android CI
builds the Flutter app from this repository and runs its applicable flows, re-running a failed
flow once, as for every CI suite: a retried flow shows `(retry 1)` in the log, and the job warns with
its name. The commands below keep `--retries 0`, to reproduce a failure locally.

| Case | What the flow asserts |
|---|---|
| AND-001 | The last PIN confirmation tap returns to Profile and removes the old keypad. |
| AND-002 | A single tap reveals content and moves the toggle, the next tap closes it, and a tap with replay disabled opens it again. |
| AND-003 | A timer shifts the button during the flow and three requested taps produce exactly three taps. |
| AND-004 | After choosing each account, text goes to the amount field. A swallowed reference tap still leaves the correct values in both fields. |
| AND-005 | After reopening the app, Enter and refocus, two Backspaces produce `hel` and two deletions reported by Flutter’s editor. A final edit submits `he`. |
| AND-006 | Enter submits `hello` after the draft survives app restarts, and the keyboard closes. |
| 07 | An explicit animation wait returns promptly on an idle screen and honors its timeout while Flutter repaints a panel. |
| 08 | Two screenshots match after a Flutter route slides into place. |
| 09 | Tab moves keyboard focus to the next field and both values are submitted independently. |
| 10 | Android grants and revokes all-files access. An explicit revocation can kill the foreground process, and the flow verifies the app is usable afterward with access still revoked. |
| 11 | A screenshot crop matches an exact 400×320 physical-pixel reference. |
| 12 | The app receives two simulated locations, one set directly and one delivered at the end of a short route. |

After [building and installing Flutter Buddy Bench](flutter/README.md), run the flows on the
selected device:

```sh
bin/tb test bench/flutter/flows/regressions bench/flutter/flows/device/10-all-files-permission.yaml -p android --device emulator-5554 --retries 0
bin/tb test bench/flutter/flows/regressions -p ios --device "$IOS_UDID" --retries 0
```

The Android CI job fails on a failed regression and uploads its JUnit report and debug
output under `android-regressions/` in the Android artifact. These timings are separate
from the native Buddy Bench timing history.

The native and Flutter editions share two toolkit flows. Android's
[`webview-dom.yaml`](flows/device/android/webview-dom.yaml) checks a debug-enabled WebView
for visible DOM markers omitted from accessibility, including a deeply nested element
and a form whose `id` property is shadowed. iOS's
[`embedded-browser.yaml`](flows/device/ios/embedded-browser.yaml) reads a local sign-in
page presented in the system's embedded browser, then taps its button twice, one step each,
and expects "Sign-in taps: 2": the two taps are not one double tap (issue #264).
iOS's [`nested-button.yaml`](flows/device/ios/nested-button.yaml) opens the native
toolkits' "Nested buttons" screen (`tk_nested`): a card that is itself a button (`nb_card`,
→ `nb_opened` "Opened: N") with a button inside it, "Add to list →" (`nb_add`, → `nb_added`
"Added: N"). It taps the inner button by id, then the card: a button inside another button is
tapped by id (issue #39).
iOS's [`tap-then-away.yaml`](flows/device/ios/tap-then-away.yaml) opens the native toolkits'
"Tap, then away" screen (`tk_away`): "Tap me" (`ta_tap`, a control that draws no pressed
state, → `ta_taps` "Taps: N"), "Back in the foreground: N" (`ta_returns`, counted on each
return from the background) and the device's orientation (`ta_turned`: "Not turned", "Turned
left", "Turned right"). It taps, asserts the count, and at once presses Home and brings the
app back, expecting one return; then, from a fresh launch, rotates right after a tap; then
presses Home with no step after the tap. testmanagerd confirms a tap ~215 ms after it starts,
and refused a Home press sent before that, which passed while the app never left (issue #286).
[`tap-after-return.yaml`](flows/device/ios/tap-after-return.yaml) opens the same screen,
presses Home, brings the app back with `launchApp: {stopApp: false}` and taps "Tap me" at once,
expecting "Taps: 1": SpringBoard lists the app in front while it still animates its window in,
scaled, and a tap then landed ~30 pt above the point, on Back (issue #290).
[`tap-after-rotation.yaml`](flows/device/ios/tap-after-rotation.yaml) does the same right after
turning to landscape and back to portrait.

Android's [`keyboard-scroll-clear.yaml`](flows/device/android/keyboard-scroll-clear.yaml)
scrolls Controls with the keyboard up, and checks that a box the scroll finds flush with the
keyboard's top is brought clear of it, with the status under it (issue #175).
[`keyboard-shelf.yaml`](flows/device/android/keyboard-shelf.yaml) scrolls Lists' shelf under
the keyboard sideways with the keyboard up: the page is dragged to bring the shelf above the
keyboard first, then the shelf is dragged at its own height (issue #193).
[`launch-clean-task.yaml`](flows/device/android/launch-clean-task.yaml) leaves Permissions'
camera dialog up, which is the permission controller's activity in the app's task and
outlives a stop of the app, then launches the app three ways (launchApp, stopApp then
`launchApp: {stopApp: false}`, `launchApp: {clearState: true}`) and expects the scenario list
each time, and the dialog gone right after stopApp: a launch after a stop starts the app in a
clean task, and stopApp leaves no task of the app behind (issue #281).
[`permission-overrides-all.yaml`](flows/device/android/permission-overrides-all.yaml) checks
on Permissions that a named permission wins over `all`, through `launchApp: permissions:` and
`setPermissions:`, both ways: `{all: allow, camera: deny}` from an app with nothing granted
shows "Location: granted" and the camera not granted; `{all: deny, camera: allow}` from an
app with everything granted shows "Camera: granted" and the location not granted (issue #583).
[`guarded-dialog.yaml`](flows/device/android/guarded-dialog.yaml) opens Permissions' guarded
consent dialog, which takes no touch for its first second, and taps "Allow" at once: that
first tap, the first input the dialog's window ever got, changes nothing and is sent again;
then a tap back in the app's window opens it again and "Don't allow" answers it (issue #280).
Android only: the runner's signal is a new window; an iOS in-app alert is in the app's window.
[`late-press-after-dialog.yaml`](flows/device/android/late-press-after-dialog.yaml) closes
Permissions' full-screen notice, then taps "Send", which shows nothing and acts 2 s later: it
must be sent once ("Sent: 1" when "Send settled" shows), as the app's window back from under
the dialog is no new window over the app.
[`slide-drawer.yaml`](flows/device/android/slide-drawer.yaml) opens Native's "Slide drawer", a
slide-type navigation drawer: its toggle reports no click, and opening it slides the whole
screen, the toggle included, right by the drawer's width, with no accessibility event. The
toggle is tapped once: read from the app just before the DOWN, it was still under the touch,
so its move is the tap's own effect, and a
second tap would close the drawer (issue #321). The flow checks the drawer is open (the toggle
right of its items), then opens an item, twice.
[`slide-drawer-testid.yaml`](flows/device/android/slide-drawer-testid.yaml) does the same with
the toggle that has no view id and gets its resource name `drawer-toggle-testid` from an
accessibility delegate, as React Native's testID does, and
[`slide-drawer-text.yaml`](flows/device/android/slide-drawer-text.yaml) with "Open menu", which
has no id and is tapped by its text: the agent finds the very node the tap aimed at, whatever
its id.
A hideKeyboard that comes while the keyboard is still on its way up is checked by
[`android-keyboard-late.sh`](checks/android-keyboard-late.sh): a flow cannot see whether the
keyboard is up afterwards. [`ios-busy-runner.sh`](checks/ios-busy-runner.sh) holds an iOS
runner in a long op from a second connection and checks that the next run reuses it instead of
replacing it (issue #48). [`ios-busy-app.sh`](checks/ios-busy-app.sh) stops the bench app for
40 s while a flow reads the screen, and checks that the agent answers the read before tb gives
up on it, saying what it waited for, and that in CI mode the read is asked once more (issue #130).
[`ios-no-stall-grace.sh`](checks/ios-no-stall-grace.sh) runs the scenarios in CI mode on a
healthy simulator and checks that no step was given more time for a stall (issue #243).
[`ios-press-stall.sh`](checks/ios-press-stall.sh) presses Controls' two stalling boxes, whose
touch-down blocks the app's main thread on purpose (150 ms before a 75 ms press, 2.2 s before
a 1 s press), and checks that tb says when the app saw a press cut short (issue #337): a double
tap and a long press each pass with a note in their trace. A flow cannot see it.
[`android-shell-timeout.py`](checks/android-shell-timeout.py) sends the Android agent an `sh`
op whose command leaves a child running past its timeout, and checks on the device that the
child was killed with it (issue #74). [`android-activity-switch-look.sh`](checks/android-activity-switch-look.sh)
opens eight scenarios from the list, each a new Activity, and checks that `tb do`'s screen and a
`tb look` straight after list the new screen, not the empty gap while one Activity window
replaces the other (issue #585): a flow cannot see what `tb do` and `tb look` report.

The [device flows](flows/device) also check iPhone rotation, browser handoff, and two
Controls and Accessibility cases that run on native iOS and both Flutter builds.
The deep-link flow uses the mobile app scheme by default. For the web fixture, pass
`-e BENCH_NAVIGATION_URL=http://127.0.0.1:7360/#/navigation/level/3`.
Start the local site with `go run ./bench/web` before running `open-browser-link.yaml`.
Pass `-e BENCH_BROWSER_URL=http://127.0.0.1:7360/` for an iOS simulator or
`-e BENCH_BROWSER_URL=http://10.0.2.2:7360/` for a stock Android emulator.
The [portability task list](FLOW-PORTABILITY.md) records the reasoning for the remaining branches.

## Scenario list (start screen)

| Element | Id | Text |
|---|---|---|
| Title | `scenarios_title` | "Scenarios" |
| List | `scenarios` | A vertical scrolling list of rows, one per scenario, in this order. Each row is a button: its id is `scenario_<key>`, its text the scenario's name. 15 rows: on a phone some are below the fold. |

| # | Key | Name |
|---|---|---|
| 1 | `journey` | "Journey" |
| 2 | `slow` | "Slow and janky" |
| 3 | `permissions` | "Permissions" |
| 4 | `overlays` | "Overlays" |
| 5 | `controls` | "Controls" |
| 6 | `navigation` | "Navigation and back stack" |
| 7 | `onboarding` | "Onboarding and login" |
| 8 | `lists` | "Lists" |
| 9 | `a11y_poor` | "Poor accessibility" |
| 10 | `a11y_good` | "Good accessibility" |
| 11 | `native` | "Native toolkits" |
| 12 | `animations` | "Animations" |
| 13 | `errors` | "Errors and retries" |
| 14 | `keyboard` | "Keyboard" |
| 15 | `transitions` | "Screen transitions" |

Each scenario screen's title has id `scenario_title` and the scenario's name as its text.
Scenario screens are taller than the screen where noted: they scroll as one page (a vertical
scroll view, id `page`), so flows use `scrollUntilVisible` to reach lower sections.

---

## 1. Journey

The original Buddy Bench (SPEC.md screens 1-4: Login, Home, Detail, Live), unchanged, opened
from the list. Log out returns to Login; Back on Login returns to the scenario list.

## 2. Slow and janky

Everything here is late, slow or blocks the UI thread, by fixed amounts.

| Element | Id | Behaviour |
|---|---|---|
| Staged load | `stage_text` | When the screen opens: skeleton rows (3 grey bars, ids `skeleton_1..3`, no text) for **2000 ms**, then they are replaced by the text "Loaded" (id `stage_text`) and three rows "Slow row 1", "Slow row 2", "Slow row 3" (ids `slow_row_1..3`) that appear **one at a time, 400 ms apart** (each fades in over 300 ms). |
| Late button | `late_button` | "Late button", added to the screen **3000 ms** after it opens (nothing reserves its space: content below it moves down when it appears). Tap → `late_count` "Late taps: N". |
| Late count | `late_count` | "Late taps: 0" |
| Slow open | `slow_open` | "Open slowly" → after **1200 ms** of nothing visible changing, pushes the Slow detail screen with a **slow transition: 1500 ms** slide (custom, not the platform default). |
| Slow detail | `slow_detail_title` | "Slow detail". Has Back (`back`) which pops with the same 1500 ms transition. |
| Jank button | `jank_button` | "Block UI" → blocks the main thread for **700 ms** (busy loop), then sets `jank_text` "Unblocked N" (N = taps). |
| Jank text | `jank_text` | "Not blocked" |
| Slow list | `slow_list_open` | "Slow list" → opens a screen with a list "Slow item 1"…"Slow item 20" (ids `slow_item_N`) that loads **2500 ms** after opening (a spinner `slow_list_spinner` until then), and more rows "Slow item 21"…"Slow item 40" **2500 ms** after scrolling to the end (spinner at the end meanwhile). Back returns. |
| Relabel | `relabel_open` | "Relabel" → opens a screen (title `relabel_title` "Relabel") with a button `relabel_search` "Search" that, **6000 ms** after the screen opens, takes the label "Search for Roof Repair" in place, then "Search for House Cleaner", "Search for Plumber", … every **3000 ms** (issue #421: a label that changed after the caller's last look). Tap → `relabel_taps` "Search taps: N". Back returns. |

## 3. Permissions

Real runtime permission dialogs from the system. Each button requests one permission and a
status line shows the result: "<Name>: granted" / "<Name>: denied" / "<Name>: not asked".

Its flow opens it with `scrollUntilVisible` straight after `launchApp`, with no lookup
between: the third row is in view once the list has drawn, so the scroll must not swipe
before then and carry it off the top (issue #291). From this change on, the permissions
flow's timings are not like for like with v0.5.3 and earlier, whose flow had an
`assertVisible` between the launch and the scroll (and which can fail the new step).

| Element | Id | Behaviour |
|---|---|---|
| Camera | `perm_camera` / `perm_camera_status` | "Ask camera" / "Camera: not asked". Android `CAMERA`; iOS AVCaptureDevice video; web `getUserMedia({video:true})` (status "denied" when unavailable). |
| Location | `perm_location` / `perm_location_status` | "Ask location" / "Location: not asked". Android `ACCESS_FINE_LOCATION`; iOS when-in-use; web geolocation. |
| Notifications | `perm_notifications` / `perm_notifications_status` | "Ask notifications" / "Notifications: not asked". Android 13+ `POST_NOTIFICATIONS` (older: shows "Notifications: granted" at once); iOS UNUserNotificationCenter alert+badge+sound; web `Notification.requestPermission()`. |
| Contacts | `perm_contacts` / `perm_contacts_status` | "Ask contacts" / "Contacts: not asked". Android `READ_CONTACTS`; iOS CNContactStore; web: shows "Contacts: denied" at once (no such API). |
| Refresh | `perm_refresh` | "Refresh" → re-reads every status from the system (no prompt). |
| In-app rationale | `perm_rationale` | "Ask with rationale" → first shows an **in-app** dialog (id `rationale_dialog`, text "We need your microphone", buttons "Not now" `rationale_no` and "Continue" `rationale_yes`); Continue then requests the microphone (status `perm_mic_status`: "Microphone: …"). |
| Guarded consent | `perm_guarded` / `perm_guarded_status` | **Android only** (issue #280). "Ask consent" / "Consent: not asked" → an in-app dialog (root `guarded_dialog`, text "Share usage data?", buttons "Don't allow" `guarded_deny` and "Allow" `guarded_allow`) that takes no touch for its first **1000 ms**, as Android's own permission dialogs do while they come in. Allow → "Allowed"; Don't allow → "Not allowed". |
| Late send | `perm_fullscreen`, `perm_send` / `perm_sent`, `perm_send_settled` | **Android only** (issue #280). "Full-screen notice" → a full-screen dialog ("Notice" `fullscreen_title`, "Close" `fullscreen_close`). "Send" (`perm_send`, plain text: no ripple, no click reported) → 2000 ms after each press, `perm_sent` "Sent: N" (from "Sent: 0"); 3500 ms after the last press, `perm_send_settled` "Send settled". |
| Post notification | `perm_post` | "Post a notification" (Android/iOS): posts a local notification "Bench says hi" (if allowed); status `perm_post_status` "Posted" / "Not allowed". |

## 4. Overlays

Things drawn over the screen that take touches (or don't). The base screen behind them has a
button "Under" (id `under_button`) that counts taps in `under_count` "Under taps: N", placed
so every overlay below covers it.

| Element | Id | Behaviour |
|---|---|---|
| Modal dialog | `open_dialog` | "Open dialog" → a modal dialog (platform alert style: Android AlertDialog, iOS UIAlertController .alert, web `<dialog>`), title "Delete item?" (`dialog_title`), buttons "Cancel" and "Delete". Delete → `overlay_result` "Deleted"; Cancel → "Cancelled". |
| Bottom sheet | `open_sheet` | "Open sheet" → a bottom sheet (Android BottomSheetDialog-style view, iOS `.sheet` with detents, web a fixed panel) with title "Sheet" (`sheet_title`), a button "Sheet action" (`sheet_action`, → `overlay_result` "Sheet action") and a "Close" button (`sheet_close`). Dragging it down also closes it. |
| Snackbar | `show_snackbar` | "Show snackbar" → a snackbar/toast-like bar at the bottom for **3000 ms**, text "Saved" (`snackbar_text`) with an "Undo" button (`snackbar_undo`, → `overlay_result` "Undone"). It covers the bottom of the screen while shown. |
| Loading veil | `show_veil` | "Show veil" → a see-through dark overlay with a spinner over the whole screen for **1500 ms** that swallows taps. `under_button` stays visible through it (and in the accessibility tree). On iOS, native and Flutter expose a compact spinner inside the larger cover. |
| Hidden veil | `show_hidden_veil` | iOS native only. "Show hidden veil" → the same overlay, spinner included, for **2500 ms**, added to the window over the screen and hidden from accessibility: nothing of it is listed, and `under_button` stays listed under it. Its spinner spins in the render server, so nothing on screen reports a change until it goes. A tap on "Under" while it is up goes to the veil (issue #324). |
| Tooltip | `show_tooltip` | "Show tooltip" → a small popover anchored under the button, text "Tip: long press for more" (`tooltip_text`); a tap anywhere dismisses it **without** passing the tap through. |
| Full-screen cover | `open_cover` | "Open cover" → a full-screen modal (iOS `fullScreenCover`, Android a full-screen dialog, web a fixed full-page div) titled "Cover" (`cover_title`) with "Open sheet on cover" (`cover_sheet`) and "Close cover" (`cover_close`). "Open sheet on cover" presents a sheet over the cover with "Sheet on cover" (`cover_sheet_title`) and "Done" (`cover_sheet_done`, closes the sheet → `cover_result` "Done on cover" on the cover). |
| System overlay | `system_overlay` | **Android only.** "Show floating bubble" → if the app may draw over other apps (`SYSTEM_ALERT_WINDOW`; `perm_overlay_status` "Overlay: allowed/not allowed"), adds a `TYPE_APPLICATION_OVERLAY` window: a 160x160 dp circle labelled "Bubble" (content description "Bubble", id `bubble`) at the bottom right that stays over every app until tapped (tap removes it, `overlay_result` "Bubble closed"). If not allowed, opens the system "Display over other apps" settings page. |
| Browser dialogs | `open_js_dialogs` | **Web only** (issue #91). "Browser dialogs" → a pushed screen (title `js_title`) with a status line `js_result` "No dialog yet" and an iframe (`js_frame`) from the bench's second origin on the next port (see `bench/web/main.go`): `localhost` when the page is on `127.0.0.1`, `127.0.0.1` otherwise, so it is another site and Chrome runs it in its own process. In the iframe: "Alert" (`js_alert`, `alert("Hello from the other origin")` → "Alert closed"), "Confirm" (`js_confirm`, `confirm("Delete it?")` → "Confirmed" or "Kept"), "Prompt" (`js_prompt`, `prompt("Your name?", "Ada")` → "Hello <name>" or "No name"); the iframe posts each result to `js_result`. "Guard leaving" (`js_guard`) adds a `beforeunload` handler to the page (`js_guard_status` "Leaving: free" → "Leaving: guarded"), so leaving the page for another document opens a "Leave site?" dialog. Leaving the screen removes the handler. "Open panel" (`js_panel_open`, issue #315) shows a modal drawer of the page (`js_panel`, `aria-modal`, title "Page panel" `js_panel_title`) over a backdrop that covers the iframe; its "Alert" (`js_panel_alert`) repeats the iframe's, which lies under the backdrop: tapping the panel's closes the panel → `js_result` "Page Alert" (no alert opens). |
| Navigation drawer | `open_drawer` | **Web only** (issue #300). "Open drawer" → a fixed drawer (`drawer`, title "Drawer" `drawer_title`) over a backdrop that covers the page. Its item "Open dialog" (`drawer_item`) repeats the page's `open_dialog` button, which lies under the backdrop: tapping the drawer's closes the drawer → `overlay_result` "Drawer: Open dialog". A tap on the backdrop closes the drawer. |
| Result | `overlay_result` | "Nothing yet" |

## 5. Controls

Every standard control, each with a status line showing its value. The page scrolls (`page`).

| Control | Id | Status (id, initial text) |
|---|---|---|
| Tabs (3: "One", "Two", "Three") | tabs `tab_one`, `tab_two`, `tab_three` | `tabs_status` "Tab: One" |
| Segmented control (S, M, L) | `seg_s`, `seg_m`, `seg_l` | `seg_status` "Size: M" |
| Radio group (Red, Green, Blue) | `radio_red`, `radio_green`, `radio_blue` | `radio_status` "Color: none" |
| Checkboxes (Milk, Eggs) | `check_milk`, `check_eggs` | `check_status` "Basket: empty" ("Basket: Milk", "Basket: Milk, Eggs", ...) |
| Switch | `switch_wifi` (label "Wi-Fi") | `switch_status` "Wi-Fi off" |
| Slider 0–100, step 1, starts 50 | `slider_volume` | `slider_status` "Volume: 50" |
| Stepper (−/+) 0–10, starts 1 | `stepper_minus`, `stepper_plus` | `stepper_status` "Quantity: 1" |
| Dropdown / picker (Apple, Banana, Cherry) | `dropdown_fruit` | `dropdown_status` "Fruit: Apple". Android Spinner (popup list), iOS Menu-style Picker, web `<select>`. Options have texts "Apple", "Banana", "Cherry". |
| Date picker | `date_open` "Pick a date" | `date_status` "Date: none". Opens the platform date picker (Android DatePickerDialog, iOS compact DatePicker, web `<input type=date>` — web may be set by typing). Picking any date shows "Date: YYYY-MM-DD". |
| Chips (filter: Fast, Cheap, Good) | `chip_fast`, `chip_cheap`, `chip_good` | `chip_status` "Filters: none" (selected chips in that order, joined by ", ") |
| Rating (5 stars) | `star_1`..`star_5` | `rating_status` "Rating: 0" |
| Text field | `field_name` (hint "Your name") | `field_status` "Hello, nobody" → "Hello, <text>" as typed |
| Number field | `field_age` (hint "Age", numeric keyboard) | `age_status` "Age: none" |
| Password field | `field_secret` (hint "Secret", secure) | `secret_status` "Secret length: 0" |
| Multiline field | `field_notes` (hint "Notes", 3 lines tall) | `notes_status` "Lines: 0" (number of lines) |
| Search field | `field_search` (hint "Search fruit") | `search_results`: a filtered list of "Apple", "Apricot", "Banana", "Blueberry", "Cherry" (prefix match, case-insensitive), each row id `search_<lowercase name>` |
| Progress bar | `progress_bar` | determinate, `progress_status` "Progress: 0%"; button `progress_go` "Start" fills it 0→100 over **2000 ms** in steps of 10, status follows |
| Expandable section | `expand_toggle` "More options" | reveals `expand_content` "Hidden option" (a switch `switch_hidden`, label "Hidden switch", status `hidden_status` "Hidden off") |
| Disabled button | `disabled_button` "Can't tap me" | disabled; tapping it does nothing (`disabled_status` "Untouched") |
| Long-press button | `longpress_button` "Hold me" | long press (≥ 500 ms) → `longpress_status` "Held"; a plain tap → "Just tapped" |
| Double-tap area | `doubletap_box` "Double-tap me" | double tap → `doubletap_status` "Double-tapped"; single tap → "Single tap" (decided 300 ms after the last tap) |
| Message reaction | `reaction_box` | iOS native and Flutter. The row recognizes a press after 75 ms of contact. Two recognized presses within 350 ms add one reaction. The flow checks `reaction_status` for exactly one reaction. |
| Placeholder edit | `placeholder_digits` | iOS native and Flutter. Type the same digits as the placeholder, then erase two. The separate `placeholder_status` reports the number of characters actually entered. |
| Drawn options | `plan_basic` "Basic", `plan_pro` "Pro" | iOS native only, below `placeholder_status`. Two options drawn by plain UIViews (buttons to accessibility, the selected one with the selected trait): a press shows nothing, so a press on the selected one changes nothing on screen (issue #324). "Basic" starts selected; `plan_status` "Plan: Basic", and once the plan changes "Plan: <name> (press N)", N counting every press on either. |

## 6. Navigation and back stack

| Element | Id | Behaviour |
|---|---|---|
| Depth | `nav_depth` | "Depth 0" on the scenario screen |
| Push | `nav_push` | "Push" → pushes a level screen "Level N" (title id `level_title`) with its own `nav_push`, `nav_pop` "Pop", `nav_home` "Pop to root", and `nav_depth` "Depth N". Up to depth 5. |
| Pop to root | `nav_home` | returns to depth 0 |
| Tabs with own stacks | `nav_tabs` | "Tabbed screens" → a screen with a bottom tab bar, tabs `navtab_feed` "Feed", `navtab_profile` "Profile". Each tab has its own stack: "Open post" (`open_post`) pushes "Post" (`post_title`) inside Feed; switching to Profile and back to Feed shows Post still open. iOS: the Feed stack shows the system navigation bar, whose back button (`BackButton`) pops Post (the flows' way back on iOS, where `back` does nothing; issue #213). A "Close tabs" button (`tabs_close`) returns to the scenario screen. |
| Dialog then back | `nav_dialog` | "Open confirm" → an in-app dialog "Leave?" (`leave_dialog`, buttons "Stay" `leave_stay`, "Leave" `leave_go`). A system back (Android) closes the **dialog only**; Leave pops to the scenario list. |
| Unsaved changes | `nav_form` | "Edit form" → screen with field `form_field` (hint "Title"); going back with text in the field asks "Discard changes?" (`discard_dialog`, "Keep editing" `discard_keep`, "Discard" `discard_yes`). |
| Deep link | — | Android/iOS: the URL `bench://level/3` opens the Navigation scenario at "Level 3" with a stack 0→1→2→3 (back pops to Level 2). Web: `#/navigation/level/3`. |
| Back counter | `back_presses` | Android only: "Back presses: N" counts system back presses the scenario screen intercepted (the first back on the scenario screen is intercepted and counted: "Press back again to leave"; the second leaves). |

## 7. Onboarding and login

Opening it shows onboarding the first time per app launch (in memory).

| Element | Id | Behaviour |
|---|---|---|
| Pager | `pager` | 3 pages, swiped horizontally: titles "Welcome" (`page_1`), "Track things" (`page_2`), "Stay in sync" (`page_3`); page indicator `pager_indicator` "Page N of 3". A swipe turns one page (a paging list: a short drag springs back). |
| Skip | `onboarding_skip` | "Skip" → straight to Sign in |
| Next | `onboarding_next` | "Next" on pages 1–2; on page 3 the button reads "Get started" (`onboarding_done`) → Sign in |
| Sign in: email | `signin_email` | hint "Email" (email keyboard) |
| Sign in: password | `signin_password` | hint "Password" (secure) |
| Remember | `signin_remember` | a checkbox "Remember me" |
| Submit | `signin_submit` | "Sign in". **Disabled until both fields are non-empty.** Validation on submit: bad email (no "@") → `signin_error` "Enter a valid email"; password "wrong" → after **1000 ms** spinner (`signin_spinner`), "Wrong password" (`signin_error`); anything else → after 1000 ms → OTP. |
| OTP | `otp_1`..`otp_6` | six one-digit boxes; typing a digit moves focus to the next box; backspace in an empty box moves back. The code is "123456"; when 6 digits are in: right → "Signed in as <email>" (`signin_done`), wrong → "Wrong code" (`otp_error`) and the boxes clear. |
| Sign out | `signout` | "Sign out" → back to Sign in (onboarding not shown again in this process). |

## 8. Lists

| Element | Id | Behaviour |
|---|---|---|
| Long list | `open_long_list` | "Long list" → 500 rows "Row 1"…"Row 500" (ids `row_N`), with sticky section headers every 25 rows ("Section A", "Section B", … ids `section_A`…), 56 dp rows; tap a row → `picked` "Picked Row N" at the top. |
| Grid | `open_grid` | "Grid" → 3 columns × 40 rows of square cells "Cell 1"…"Cell 120" (`cell_N`), tap → `picked` "Picked Cell N". |
| Carousels | `open_carousels` | "Carousels" → a vertical list of 10 sections "Shelf 1"…"Shelf 10", each with a horizontal row of 15 cards "Card S-N" (`card_S_N`), cards 140 dp wide. Tap → `picked` "Picked Card S-N". |
| Two panes | `open_two_pane` | "Two panes" → master/detail side by side at any width: left pane (40% width) a list "Mail 1"…"Mail 80" (`mail_N`), right pane the selected mail ("Mail N" `mail_detail`, with long text that itself scrolls: `mail_body`, 60 lines "Line K of mail N"). The screen's centre is in the right pane. |
| Pull to refresh | `open_refresh` | "Pull to refresh" → list "Fresh 1"…"Fresh 10"; pulling down refreshes over **1000 ms** (`refresh_spinner`) and increments `refresh_count` "Refreshed N times". |
| Swipe to delete | `open_swipe_delete` | "Swipe to delete" → rows "Task 1"…"Task 8" (`task_N`); swiping a row left reveals/does delete; `delete_status` "Tasks: 8" counts rows left. |
| Reorder | `open_reorder` | "Reorder" → rows "A", "B", "C", "D", "E" (`reorder_A`…) with drag handles (`handle_A`…); long-press-drag a row (or its handle) to move it; `order_status` "Order: ABCDE" follows. iOS (SwiftUI `List` with `.onMove`, no edit mode) and Android (a `RecyclerView` with `ItemTouchHelper`, its own long press on the row, or a long click on the handle; stock rules): a row lifts only after the finger rests on it for a long press, then follows the finger. The lists flow (iOS: issue #330; Android: issue #358; not web) drags `reorder_A` onto `reorder_C` with `drag` (press, hold 800 ms, move) and checks "Order: BCADE"; a `swipe` between the same points, or a `drag` with `hold: 0`, moves nothing. |
| Infinite | `open_infinite` | "Endless feed" → rows "Post 1"…; 20 more rows load **800 ms** after reaching the end (spinner `feed_spinner`), up to Post 200. |
| Empty | `open_empty` | "Empty list" → a list with no rows and an empty-state text "Nothing here yet" (`empty_text`) and a button "Add one" (`empty_add`) that adds "New row 1", "New row 2", … |
| Shelf under keyboard | `open_kb_shelf` | **Android only** (Jetpack Compose). "Shelf under keyboard" → a page that does **not** make room for the keyboard (`adjustNothing`, no `imePadding`): `kb_shelf_picked` "Picked nothing" and `kb_shelf_ready` "Shelf waiting for the keyboard" stay at the top; under them the page `kb_shelf_page` scrolls: a field `kb_shelf_field` (placeholder "Shelf field"), then a sideways shelf `kb_shelf` of 15 cards "Shelf card 1"…"Shelf card 15" (`kb_shelf_card_N`, 140 dp wide, 120 dp tall, the label in the middle), then a screen's height of space. Once the keyboard is up and steady, the screen places the shelf from the keyboard's measured height (its inset, reported even under `adjustNothing`): the shelf's top 40 dp above the keyboard's, whatever the keyboard's height, so a strip of it shows and the cards' labels are under the keyboard; `kb_shelf_ready` then reads "Shelf placed". The page can scroll the shelf up above the keyboard. Tap a card → "Picked Shelf card N". |

## 9. Poor accessibility

The same small form as "Good accessibility", built badly on purpose. Flows reach things by
text, position, or `point:`.

| Element | How it is broken | Behaviour |
|---|---|---|
| Icon buttons | Three icon-only buttons (a heart, a share arrow, a trash can), drawn as images with **no** content description, no id, not marked as buttons (plain tappable views). | Each tap sets `poor_result` (this one *has* an id) to "Liked" / "Shared" / "Trashed". |
| Custom-drawn control | A 5-segment "volume bar" drawn on a canvas, one view, no accessibility children. Tapping segment K (left→right) sets `poor_result` "Volume K". | — |
| Label not linked | A text "Nickname" next to a text field with **no** hint, no label link, no id. | Typing in it shows `poor_result` "Nickname: <text>". |
| Clickable text | A plain text "Continue" that is tappable (not a button, not marked clickable for accessibility). | → `poor_result` "Continued". |
| Duplicate labels | Three rows each with a button "Edit" (no ids), rows titled "Alpha", "Beta", "Gamma". | Edit in row X → `poor_result` "Edit X". |
| Merged container | A card (full width minus margins) with title "Order 42" on top, then a row with the text "3 items" and, at the row's right end, a button "Track", inside a container that is **one accessibility element** (Android: `importantForAccessibility` on the parent with children hidden / `focusable` merge; iOS `accessibilityElements` = [] with `isAccessibilityElement = true` on the card; web `role=button` on the card with children `aria-hidden`). Only the card's merged label is exposed. | Tapping where "Track" is drawn → `poor_result` "Tracking 42". |
| Tiny target | A 12x12 dp tappable dot right of the text "Tiny:". | → `poor_result` "Tiny tapped". |
| Text in an image | An image containing the words "Secret offer" (rendered into a bitmap), no description. | Tap → `poor_result` "Offer opened". |

`poor_result` starts as "Nothing yet".

## 10. Good accessibility

The same controls as Poor accessibility, done right: every element has an id, a label, the
right role and state.

| Element | Id | Label / behaviour |
|---|---|---|
| Like / Share / Trash | `good_like`, `good_share`, `good_trash` | buttons labelled "Like", "Share", "Trash" (content descriptions / accessibility labels) → `good_result` "Liked" / "Shared" / "Trashed" |
| Volume | `good_volume` | an adjustable/slider element labelled "Volume", value "Volume K" (1–5, starts 3); increment/decrement and taps set `good_result` "Volume K" |
| Nickname | `good_nickname` | a field labelled "Nickname" (label linked) → `good_result` "Nickname: <text>" |
| Continue | `good_continue` | a button "Continue" → "Continued" |
| Edit buttons | `edit_alpha`, `edit_beta`, `edit_gamma` | buttons labelled "Edit Alpha", … → "Edit Alpha", … |
| Order card | `order_card` with child button `order_track` "Track order 42" | → "Tracking 42" |
| Tiny target | `good_tiny` "Tiny" | a 48 dp target → "Tiny tapped" |
| Offer | `good_offer` | an image with label "Secret offer" → "Offer opened" |
| Live region | `good_status` | an accessibility live region that announces "Saved" 1000 ms after `good_save` "Save" is tapped |
| Value and label (iOS) | `good_qty_minus`, `good_qty_plus`, `good_push` | iOS only: a quantity stepper whose buttons are labelled "Decrease quantity" / "Increase quantity" with the count as their accessibility value (→ `good_qty_count` "N" between them, `good_result` "Quantity N"), and a switch with its label hidden, labelled "Push notifications" (→ "Push on"/"Push off"). iOS reads such elements with the value as their text (tb issue #1). |

`good_result` starts as "Nothing yet".

## 11. Native toolkits

Each platform shows the same mini screen built with each of its UI toolkits; the scenario
screen lists the toolkits as buttons. Every mini screen has: a title (`tk_title`, the
toolkit's name), a counter button `tk_tap` "Tap" → `tk_count` "Taps: N", a switch `tk_switch`
→ `tk_switch_status` "Off"/"On", a text field `tk_field` (hint "Type here") → `tk_echo`
"Echo: <text>", a list of 30 rows "Toolkit row 1"…"Toolkit row 30" (`tk_row_N`, row 30
needs scrolling), and Back.

| Platform | Buttons (id → toolkit) |
|---|---|
| Android | `tk_views` "Android Views" (XML layouts + RecyclerView), `tk_compose` "Jetpack Compose" (LazyColumn; ids via `testTag` with `testTagsAsResourceId = true`), `tk_webview` "WebView" (a local HTML page in an Android WebView, ids as element `id`s; the WebView leaves the field's placeholder out of accessibility, so flows select `tk_field` by id there) |
| iOS | `tk_swiftui` "SwiftUI" (List), `tk_uikit` "UIKit" (UITableView in a UIViewController, ids via `accessibilityIdentifier`), `tk_webview` "WKWebView" (a local HTML page); also `tk_browser`, `tk_rotation`, `tk_nested` "Nested buttons" and `tk_away` "Tap, then away", for iOS-only device flows |
| Web | `tk_dom` "Plain DOM", `tk_shadow` "Shadow DOM" (all of the mini screen inside an open shadow root), `tk_iframe` "Iframe" (the mini screen in a same-origin iframe), `tk_canvas` "Canvas" (only the counter: a canvas with a drawn "Tap" button at its centre; `tk_count` stays a DOM text) |

The Jetpack Compose screen also has a multi-line field `tk_notes` (`singleLine = false`,
placeholder "Notes") under `tk_echo`, with `tk_notes_lines` "Notes lines: N" counting its
lines: Enter there types a new line (issue #32,
[device/android/compose-multiline.yaml](flows/device/android/compose-multiline.yaml)).
Under it, a single-line field `tk_saved` (placeholder "Saved field") keeps its text the way
many apps do: in a state keyed on a saved value that a view model sets 150 ms after each
change, on another thread; `tk_saved_echo` "Saved: …" shows the saved value. Keys typed faster
than it saves land on an older text when the saved value comes back (issue #598,
[device/android/compose-saved-field.yaml](flows/device/android/compose-saved-field.yaml)).

Android's Native screen also has `tk_interop` "Compose interop", for an Android-only device
flow: Android Views inside Compose. Under `tk_title` "Compose interop", `tk_interop_status`
"Showing page N" and a `HorizontalPager` `tk_interop_pager` of 3 pages (the pages next to
the one shown composed too, `beyondViewportPageCount = 1`), each an `AndroidView`
holding a FrameLayout with a centred TextView "Interop page N". Compose reports the interop
holder not visible to the user while the Views in it report visible: the page shown is seen,
the others are not (issue #319,
[device/android/compose-interop.yaml](flows/device/android/compose-interop.yaml)).

It also has `tk_silent` "Silent text", for another Android-only device flow: text that changes
with no accessibility event. Under the title "Silent text", `tk_silent_label` is a View that
draws "Silent count N" and reports it as its node's text only when asked, and
`tk_silent_bump` "Change silently" adds one to N 500 ms after the tap, redrawing the view and
nothing else (as React Native's new-architecture text can). The node cache keeps the old text,
so tb sees the change only through reads past that cache: its silence re-reads (issue #322),
and the first read of a check (an assertion, a copy, a condition), for a change made while
the step before ran (issue #331: a copy took the old text at once) ([device/android/silent-text.yaml](flows/device/android/silent-text.yaml)).

And `tk_stack` "Kept stack", for an Android-only device flow: a stack that keeps its previous
screen mounted under the one pushed on top, as a JavaScript stack navigator does. In one frame,
the pushed screen is the first child, raised by `translationZ` (drawn on top), and the previous
screen the second, 12 dp lower (so Android lists it after the pushed one), drawn under it; both
draw a solid background, a title and a full-width button at the same place. The pushed screen
has `tk_stack_top_title` "Pushed screen", `tk_stack_status` "Opened N times" and `tk_stack_pop`
"Pop" (hides it); the previous screen has `tk_stack_prev_title` "Previous screen", the line
"Placeholder line" and `tk_stack_prev_open` "Open again" (shows the pushed screen again, N + 1).
The previous screen's button is no cover over "Pop" (issue #320,
[device/android/kept-stack.yaml](flows/device/android/kept-stack.yaml)). The previous screen
still is listed while the pushed one is up: nothing tells tb yet that the pushed one paints
opaque.

And `tk_drawer` "Slide drawer", for an Android-only device flow: a slide-type navigation
drawer, as React Navigation's. Under the title "Slide drawer", `drawer_screen` reads "Screen:
Home" and `drawer_toggle` "☰" ("Show navigation menu") opens the drawer: the whole screen,
header and toggle included, slides right by the drawer's width (70% of the screen) as a
translation, which sends no accessibility event, uncovering the drawer under it ("Menu",
`drawer_accounts` "Accounts", `drawer_budget` "Budget": each shows its name in `drawer_screen`,
"Screen: Accounts", and closes the drawer). The toggle takes its tap in a touch handler and
reports no click, as React Native's Pressable does; the screen takes the touches over the
closed drawer. Its tap must be sent once (issue #321,
[device/android/slide-drawer.yaml](flows/device/android/slide-drawer.yaml)). Under it two more
toggles do the same: "≡" ("Navigation menu"), with no view id, whose node gets the resource
name `drawer-toggle-testid` from an accessibility delegate as React Native's testID does
([slide-drawer-testid.yaml](flows/device/android/slide-drawer-testid.yaml)), and "Open menu",
with no id at all ([slide-drawer-text.yaml](flows/device/android/slide-drawer-text.yaml)).

And `tk_feed` "Loading feed", for an Android-only device flow: a home feed whose posts never
come in. Under the title "Loading feed", a still line "Your feed" and `feed_details_open` "Show
details", then `feed_shimmer` fills the screen down to a still tab bar
("Home", "Search", "Profile" and a `feed_post` "Post" button): three skeleton cards of gray
blocks (#E0E0E0) with a light band (#F7F7F7) sweeping across them every 1300 ms, forever,
drawn from the clock on each frame (as a looping animated image or a hand-made shimmer: the
animator duration scale does not stop it, and it sends no accessibility event). "Show
details" slides a dark panel (`feed_details`, "Details") in from the right over the whole
screen, 300 ms after the tap, for 2000 ms. `waitForAnimationToEnd` on the feed ends within
8 s (the shimmer is a loop, set aside although it covers over a tenth of the screen; it held
the wait to its 15 s timeout before, issue #83), and the one after "Show details" waits out
the slide (2.3 s or more from before the tap) ([device/android/loading-feed.yaml](flows/device/android/loading-feed.yaml)).

And `tk_restore` "Restored feed", for an Android-only device flow: a feed that turns with the
device (the only bench screen not held upright), and reloads its content when it is
recreated. Under the title "Restored feed", `restore_keep` "Keep place: off" (a tap turns it
"on" and back, in memory for the process) and `restore_jump` "Jump to Story 20" (puts Story 20
at the top of the list), then the list `restore_list`: "Top of the feed" (`restore_top`), then
"Story 1"…"Story 40" (56 dp rows). Recreated (a turn), the screen shows the list empty with a
spinner (`restore_spinner`) at its centre for **1000 ms**, then loads its rows: from the top,
its place lost, as an app that opens a new feed on recreation does; or, with "Keep place: on",
at the row that was at the top. A check of the top's absence after a turn waits for the
reloaded rows: it fails when the place was lost and passes when it was kept; it passed on the
empty frame before (issue #284, [device/android/restored-feed.yaml](flows/device/android/restored-feed.yaml)).

The mobile WebView step ([steps/toolkit-webview.yaml](flows/scenarios/steps/toolkit-webview.yaml),
Android and iOS) taps "Tap" three times, one step each, and expects "Taps: 3": the page counts
every click, and three taps on one spot must not be taken as a double tap (on iOS, WKWebView's
double-tap zoom took two and lost a click: issue #212).

## 12. Animations

| Element | Id | Behaviour |
|---|---|---|
| Spinner | `anim_spinner` | indeterminate, forever |
| Marquee | `anim_marquee` | a text "Breaking news: everything is fine" scrolling horizontally forever |
| Pulse | `anim_pulse` | a button "Pulse" that scales 1.0→1.15→1.0 every 800 ms forever; tap → `anim_status` "Pulse tapped" |
| Spring in | `anim_spring_open` | "Spring in" → a button "Sprung" (`anim_sprung`) springs in from off-screen right (overshoots and settles over ~900 ms); tap → `anim_status` "Sprung tapped" |
| Fade in late | `anim_fade_open` | "Fade in" → "Faded" (`anim_faded`) fades in from alpha 0 over **1500 ms** (present in the tree from the start, invisible at first); tap → "Faded tapped" |
| Layout shift | `anim_shift_open` | "Shift" → after 600 ms a 200 dp banner animates in above `anim_target` "Target", pushing it down over 400 ms; tap target → "Target tapped". The flow waits for "Banner" and the end of the shift, then taps the moved target |
| Add row | `anim_add_row` | "Add row", right below "Target"; each tap adds a text "Row N" (N = 1, 2, …) just above it, so its own tap moves it down. No animation; starts with no rows |
| Auto carousel | `anim_carousel` | 5 pages "Slide 1"…"Slide 5" (`slide_N`) auto-advancing every **1500 ms** forever; `anim_carousel_tap` "Stop" stops it and shows `anim_status` "Stopped at Slide N" |
| Progress | `anim_progress` | a determinate bar that fills over 4000 ms, then loops |
| Confetti | `anim_confetti` | "Celebrate" → 60 particles fall over 2500 ms over the whole screen (not touchable); during it, `anim_under` "Under confetti" must still take taps → "Under tapped" |
| Status | `anim_status` | "Idle" |

## 13. Errors and retries

| Element | Id | Behaviour |
|---|---|---|
| Flaky load | `err_load` | "Load data" → spinner 800 ms, then **fails the first time** with `err_message` "Couldn't load. Try again." and a "Retry" button (`err_retry`); the retry succeeds after 800 ms: `err_message` "Loaded 3 items". |
| Form errors | `err_form_submit` | a form with `err_email` (hint "Email") and `err_age` (hint "Age"); Submit validates: inline errors under each field (`err_email_error` "Invalid email", `err_age_error` "Must be 18 or older"); fixing both and submitting → `err_form_status` "Form sent". |
| Empty state | `err_empty` | "Show empty" → `err_message` "No results" with an illustration (decorative, no text). |
| Timeout | `err_timeout` | "Slow request" → spinner for **6000 ms**, then `err_message` "Request timed out". (Longer than tb's 5 s settle default: the screen keeps a spinner going.) |
| Error toast | `err_toast` | "Fail quietly" → a toast/snackbar "Something went wrong" (`err_toast_text`) for 2000 ms (Android: a real `Toast` — not in the accessibility tree; iOS/web: an in-app snackbar). |
| Crash-free ANR | `err_freeze` | **Android only.** "Freeze 6 s" → blocks the main thread for 6000 ms (long enough for the system's "isn't responding" dialog on many devices). Afterwards `err_message` "Thawed". |

## 14. Keyboard

| Element | Id | Behaviour |
|---|---|---|
| Bottom field | `kb_bottom` | a text field (hint "Bottom field") pinned near the bottom of the screen so the soft keyboard covers it unless the screen adjusts; typing → `kb_status` "Bottom: <text>". The screen does **not** resize for the keyboard (Android `adjustNothing`, iOS ignores the keyboard safe area, web fixed position). |
| Below-keyboard button | `kb_submit` | "Submit" right under `kb_bottom` (covered by the keyboard while it is up) → `kb_status` "Submitted" |
| Next chain | `kb_first`, `kb_second`, `kb_third` | hints "First", "Second", "Third"; the IME action is Next (Return on iOS) moving focus to the next field; on Third it is Done, which hides the keyboard and sets `kb_status` "Chain done: <first>/<second>/<third>". |
| Autofocus | `kb_autofocus_open` | "Open autofocus" → a screen whose field `kb_auto` (hint "Focused at start") has focus and the keyboard up as soon as it opens; Back returns. |
| Multiline | `kb_multiline` | hint "Long text"; Enter inserts a newline (does not submit); `kb_lines` "Lines: N" |
| Key field | `kb_keys` | hint "Key field"; its own key handler counts the Backspace keys it gets (Android an `OnKeyListener` on `KEYCODE_DEL` key-downs, iOS the field's `deleteBackward`, web `keydown` with `key === "Backspace"`): `kb_backspaces` "Backspaces: N" (starts "Backspaces: 0"). Each Backspace still deletes a character as usual. Low on the page: an on-screen keyboard covers it. |
| Status | `kb_status` | "Nothing typed" |

The keyboard flow first fills First with "QUICK BROWN FOX FAST", taps it a fifth of the way in
(the caret lands mid-text) and runs `eraseText`: the field must end empty, so the Next chain
that follows reads "Chain done: a/b/c". Erasing deleted only what was before the caret and
passed, leaving "BROWN FOX FAST" (issue #289 on Android and the web, #301 on iOS). These fill,
tap and erase steps were added after v0.5.3: the keyboard flow's timings from before then are
not like for like with later ones.

**Formatted fields (web only for now).** Last on the web screen, `kb_formats_open` ("Open
formatted fields") opens a screen of fields whose value the page changes after the keys:

| Element | Id | Behaviour |
|---|---|---|
| Phone mask | `fmt_phone` | hint "Phone"; every input rewrites the digits as "(555) 123-4567" (at most 10). |
| Debounced search | `fmt_search` | hint "Search"; `fmt_search_results` "Results for: <text>" follows the field 300 ms after the last key. |
| Late rewrite | `fmt_upper` | hint "Upper case"; 150 ms after the last key the value is upper-cased. |
| Controlled field | `fmt_code` | hint "Code"; as a UI framework renders a controlled input: the input event updates state, and the next frame sets the field from it (letters and digits only, upper case). |

[`flows/device/web/typing-formats.yaml`](flows/device/web/typing-formats.yaml) types into each
and checks the final value in the very next step: a `copyTextFrom` (it reads the field once, without waiting) for
the mask and the controlled field, an `assertVisible` (it waits for the value to come) for the
debounced and late ones, after `eraseText` too (coverage from issue #310). It runs in the
web scenario set (CI, `scenarios.py`) as a standalone flow until the Android and iOS apps have
the same screen.

**Popups that close themselves (web only, issue #582).** `popups.html`, a page of its own next to
the app (not a scenario screen), ends the way an OAuth "Sign in with ..." or payment popup does:

| Element | Id | Behaviour |
|---|---|---|
| Open sign-in popup | `popup_open` | `window.open('popup-finish.html', '_blank', 'width=400,height=400')`: a popup with "Finish sign-in" (`popup_finish`), which sets the opener's `popup_status` to "Sign-in: done" and calls `window.close()`. |
| Open help tab | `popup_help` | a `target=_blank` link to `popup-help.html`: a tab with "Close help" (`popup_help_close`), which calls `window.close()`. |
| Status | `popup_status` | "Sign-in: not done", then "Sign-in: done". |

[`flows/device/web/popup-close.yaml`](flows/device/web/popup-close.yaml) finishes the popup and
checks the status on the opener in the very next step, closes the help tab and checks it again,
then finishes a second popup: each time the tab tb drives closes, tb is back on the opener
without an error, and the step right after reads the opener. Before the fix the read right after
the close went to the closed tab and failed ("Session with given id not found") or waited with no
deadline. It runs in the web scenario set (CI, `scenarios.py`) as a standalone flow.

**Contenteditable fields (web only, issue #584).** `editable.html`, a page of its own next to the
app, holds the kinds of field comment boxes, chat inputs and rich text editors use:

| Element | Id | Content |
|---|---|---|
| Note | `editable_note` | `contenteditable` with plain text: "Buy milk". |
| List | `editable_list` | `contenteditable` holding two paragraphs, "First line" and "Second line". |
| Message | `editable_mention` | "Thanks @Sam for this", where "@Sam" (`editable_chip`) is `contenteditable="false"`, as a mention chip is. |
| Letter | `editable_letter` | three paragraphs, "Dear Sam", an empty one (a blank line the user typed) and "Thanks". |
| Comment | `editable_comment` | an empty `contenteditable` with an empty paragraph inside, typed into. |
| Paste here | `editable_paste` | a plain input that takes the pasted text. |

[`flows/device/web/contenteditable-copy.yaml`](flows/device/web/contenteditable-copy.yaml) copies
each field with `copyTextFrom` and checks the copied text with `assertTrue`, types into the
comment and copies it, then pastes it into the input.
[`checks/web-contenteditable-read.sh`](checks/web-contenteditable-read.sh) runs `tb read` on the
same fields, with and without `--equals`. A contenteditable's text is the text it shows, line by
line: each block or `<br>` starts a line, so paragraphs join with one line break and an empty
paragraph or a second `<br>` is a blank line kept in the text; a block's last `<br>` adds no
line; spaces collapse as the page shows them (kept under `white-space: pre*`), a non-breaking
space reads as a space, hidden text is left out and a non-editable chip inside counts. Only the
editing host carries this value; an element inside it reads its own text. Before the fix
`copyTextFrom` took the field's label or nothing ("it has no text") and `tb read` gave "". The
flow runs in the web scenario set (CI, `scenarios.py`) as a standalone flow, the check in the
CI web job.

## 15. Screen transitions

A screen that closes over the next one while the app is busy: it is already gone for
accessibility (what is under it is listed at once), but it stays drawn, perfectly still, and
still takes touches until the app gets to remove it (a JavaScript stack closing a screen while
its JavaScript thread is busy). Nothing on screen moves or redraws meanwhile, so a runner that
waits only for the screen to go still, then taps the next screen as soon as it is listed, taps
the closing one.

| Element | Id | Behaviour |
|---|---|---|
| Choose account | `tr_pick` | "Choose account" → opens the account list over the form, at once (no animation). |
| Account list | `tr_list` | Covers the whole screen under the title bar (from the top of the form to the bottom of the screen): rows "Checking" (`tr_account_checking`), "Savings" (`tr_account_savings`), each 64 dp/pt high, then "Credit card" (`tr_account_credit`), which fills the rest of the list's height. A row tapped picks that account and **closes the list**: from that moment the list is out of the accessibility tree (the form is listed; on Android it must not be listed even with not-important views included, e.g. drawn from the parent's overlay), but for **800 ms** it stays drawn exactly as it was (no fade, no animation, nothing redrawn) and still takes touches: a touch on it in that time picks the row under the touch (on the form's lower part, "Credit card") and starts the 800 ms again. Then the list is removed in one step. |
| Account | `tr_account` | "To: none", then "To: <account>" |
| Amount | `tr_amount` | A number field below the first two rows, under "Credit card" while the list closes. On iOS, native and Flutter dismiss focus once on the first tap after choosing Checking. The flow verifies that erase and type still edit Amount. |
| Summary | `tr_summary` | "Send <amount> to <account>"; "Send nothing to <account>" while the amount is empty (account "none" before a pick) |
