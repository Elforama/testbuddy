package main

import "fmt"

const agentGuide = `## UI testing with tb (Test Buddy)

tb drives Android emulators and devices, iOS simulators, and Chrome from the shell.
Interactive sessions stay connected between calls through a background daemon.

Set up:
- tb doctor [--json]              what is ready and what to fix: "ok ..." or "problem ...: <fix>" per
                                  check (adb, devices, Xcode, simulators, Chrome, the daemon); changes no device
- tb init [--dry-run]             registers tb's MCP server with Claude Code, Codex and Gemini CLI
                                  where installed and writes tb's agent skill; --dry-run prints what
                                  it would do and changes nothing
- tb skill install [--project]    writes this skill for Codex, Gemini CLI, GitHub Copilot, Cursor and Claude Code

Explore an app:
- tb devices                      list devices: free, in use (by whom), or your session
- tb open -p android|ios|web [--name alice] --app APP_ID   or -d DEVICE instead of -p; --name for multi-device work
                                  connects, launches the app (web: loads the URL) as a launchApp step
                                  does, and prints its screen: the launch is the first recorded step.
                                  Without --app it attaches to the device as it is, launches nothing and
                                  says what is in front. Reset app data: tb do 'launchApp: {clearState: true}'
                                  (a second recorded launch: tb clear before it keeps the saved flow to one).
                                  --app with another app later in the session records that launch with its app
- tb look [-d alice]              screen as one line per element: @ref Kind "label" #id state;
                                  indented under "row:", "grid 3 cols:", "column scrollable:" etc.
                                  where layout matters (unindented lines stack top to bottom);
                                  scroll areas say what is out of view: "(12 more below)";
                                  "partly off-screen" / "covered by keyboard|modal|@N": scroll
                                  or close that first; *@ref = new since your last look/do.
                                  A Slider or Progress shows its reading as value=, not as its
                                  label. --json: the same as JSON, plus covered, offscreen,
                                  scroll (vertical/horizontal) and tappable per element
- tb do [-d alice] 'tapOn: @5' 'inputText: "hi"' 'pressKey: Enter'
                                  runs flow commands (@ref, or 'tapOn: #id' as look prints it); prints ok/FAILED per command,
                                  then what changed: + new, ~ changed, - gone (or the whole new screen)
                                  a FAILED step also says if the app crashed, "crashed: <app>:
                                  <exception and the frame that threw it>", and prints the app's
                                  last error log lines ("log: ..."): an app bug, not a test bug
- tb do --secret PW 'inputText: ${PW}'   types a password or code that tb never shows or saves:
                                  PW comes from the environment (or --secret PW=value) and is 6
                                  characters or more; output and listings show ••• in its place,
                                  tb save writes ${PW} and says to replay with -e PW=...
- tb wait [-d alice] "Welcome" [--gone] [--timeout 10000]   waits on device events, no polling
- tb applog [-d alice] [--since 60]   the app's error log on demand (Android, iOS simulator):
                                  the crash with its stack, then the error lines
- tb locate [-d alice] [--json] '{text: "Edit"}'   every match of a selector and the one tb picks
- tb read [-d alice] "Total" [--equals "€24.99"]   one value instead of a look: prints ok "Total" = "€24.99"
                                  and touches nothing. The value is a switch's or checkbox's on/off, a
                                  field's text (by its label or hint), a slider's reading, the rest of
                                  a text that starts with the label and a separator ("Total: €24.99"),
                                  or what stands beside the label, and then the line says so:
                                  ok "Total" = "€24.99" (text to its right). Beside means a control
                                  inside the label, the one other text on its row, or a field, slider
                                  or unlabelled switch right of or under it; '#id' reads the element
                                  with that id. It answers only when it is sure. Exit 1: not on screen
                                  (with a "similar:" line), on screen "but tb cannot tell its value:
                                  use tb look", or not --equals ("Total" shows "€24.99", not "€20.00").
                                  Not recorded.
- tb collect [-d alice] [--direction up] [--rows 50] [--max-scrolls 10]
                                  a whole list in one call: scrolls the screen's main scroll area a
                                  page at a time and prints each row once, in list order, without
                                  @refs, then the screen as it is now (with @refs). The first line
                                  names the area and says why it stopped: "collected 22 rows of
                                  #feed in 5 scrolls: the page stopped changing" (two drags in a row
                                  changed nothing: the end, as far as tb can tell), reached --rows
                                  (default 100) or --max-scrolls (default 30, at most 200); "no
                                  scroll area on this screen" means it dragged nothing. The list
                                  stays scrolled where it stopped, and --direction up at the top of
                                  a list can pull to refresh. Not recorded.
- tb watch [-d alice] --until "Done"   streams screen changes as they happen
- tb look --shot                  adds a small screenshot path; use only when the listing is not enough
- tb save --preview [-d alice] [--json]   shows the recorded YAML and warnings without writing
- tb save flows/name.yaml [-d alice]   writes the commands that passed as a flow
- tb save --path checkout [-d alice]   on a screen you will need again: writes them as paths/<app>/checkout.yaml,
                                  ending with an assertVisible of the screen's heading (edit it if another text is better)
- tb go checkout [-d alice]       in any later session: runs that path and shows the screen ("arrived at ...");
                                  it restarts the app (the path begins with launchApp) and runs in the session's app.
                                  tb go alone lists the app's paths, and tb open names them. If it fails, go on by
                                  hand and edit the failing step in the file: do not save over it from that session
- TB_SESSION_OWNER=agent-1        makes your sessions yours: other agents are refused on them
- TB_DEVICE=emulator-5554        pins an agent to its device: the session commands' default -d
  (not with -p; with several devices connected and none named, tb asks which)
- tb close -d alice               releases the device (tb test/replay take it from your own idle session)
                                  (Ctrl-C that command, or tb daemon stop, to end a stuck one)
- tb replay flows/name.yaml -d DEVICE   verifies a flow once on that device
                                  the flow starts with a required launchApp (tb open --app records it);
                                  close the session after saving
                                  use the device serial, simulator UDID or unique name, or -d web --headless
- tb replay flows/name.yaml -d alice --from 4   after a replay failed at "step 3 of 7" and you did that step
                                  yourself (tb do): runs steps 4 to 7 on the app as it is, no launchApp.
                                  On a device you hold in an open session they run in that session (it stays
                                  open); a browser needs it: -d NAME --from 1 runs the whole flow there

Know the app by its screens (tb map -h):
- tb map [-d alice] [--app APP_ID] [--time 10m]   crawl the app once: every screen, the taps
                                  between them, a name and an anchor element for each; saved in
                                  .tb/map/. Labels with delete, pay, send, sign out ... are
                                  not tapped (--allow RE). Stop and rerun: it continues
- tb map show [SCREEN] [--edges]  the screens, one line each (id, name, aka aliases); or one screen
                                  with its actions. Read it first and name screens by its ids or names
- tb map alias <NAME>[, NAME...] --screen SCREEN   other names for a screen, e.g. the words of your
                                  task; show lists them, later lookups find them (--remove)
- tb map find <words>             screens by any of their names, or by an element they hold
- tb map path <SCREEN> [-o f.yaml]   a flow from launch to the screen, asserting each screen on the way
- tb map leads <ACTION> --on SCREEN --to SCREEN [--run]   "does this button lead there?": the map's
                                  answer and the flow that proves it; --run runs it on the device
- tb map where | tb map go <SCREEN>   the screen the device is on / take the device to a screen
                                      (not recorded for tb save; tb go runs a saved path and is)
- tb map check                    walk every mapped link again; lists what changed (exit 1)
                                  A name that fits several screens, or none, lists candidates and exits 2: use the id, then alias it.

Run tests:
- tb test flows/ -p android       run YAML flows; Maestro flows run unchanged (tb test -h); -p or a device is required
- tb test flows/ -p ios --json    machine-readable results: each flow's status, seconds and error; a
                                  failed flow's debugDir (log.txt: what tb did; screen.txt: the screen;
                                  app.log: a "crashed:" line if the app crashed, and its error log)
- tb test flows/ -p ios --timeline also timeline.html per flow: each step's screens, taps and trace
- tb test flows/ -p ios --record  record each flow's screen, start to finish (in the reports and timeline)
- tb replay f.yaml -d D --record --annotate  a video a person can follow (for a PR): captions, touches, no rush
- tb mark "event {k: v}"  while a --annotate run records: show the event in the video (the app can POST $TB_EVENTS_URL)
- tb test flows/ -p android --shard-split 2  spread over devices; multi-device flows declare devices: in their config
- tb test flows/ -p android --shard 2/4  on CI: this machine runs the 2nd of 4 shares of the suite (same flows and N on every machine)
- tb check --lint flows/          syntax, plus fragile steps: coordinates, index selectors, accidental
                                  regex text ("Sign in?"), optional assertions, flows that assert nothing
- tb a11y [--changed]             check app code (no device) for elements tb cannot detect or tap;
                                  prints ok, or ":line Kind #id ✗ check" per element, then each check's fix once
- tb a11y --fix [--dry-run]       add the missing ids/testIDs/data-testids/testTags in place, named after
                                  what each element does; lists what it left for a person

Write flows: assert each action's outcome (assertVisible: {id: status, text: "Saved"}), and assert
the new screen before acting on it. Lookups already wait 17 s: extendedWaitUntil only for longer,
no sleeps. Selectors: id > id+text > exact text (a full-match regex) > relative > index.

Tips: refs come from the latest look/do output. Prefer ids (#id) and visible text in saved
flows. Exit codes: 0 ok, 1 failed, 2 bad input. On a failed do/wait, read the error and the
"similar:" line before looking again: it lists elements close to the text (or, without text,
the id) that matched nothing, one typo in a longer word included, each with its @ref. With --json the failed step has a
"reason": not_found, screen_changed (look again), assertion_failed or other.
`

func cmdGuide([]string) int {
	fmt.Print(agentGuide)
	return 0
}
