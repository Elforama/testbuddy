# App maps: what was built, how it tested, what is open

Status: **built and tested** (2026-11-23), not released. `tb map` is documented in the
[CLI reference](../../.agents/skills/tb/references/cli.md#map-an-app) and its design in the
[architecture guide](../architecture.md#app-maps). The local model that would plan on the map
is still [on hold](local-flow-model.md).

## What exists

- **`tb map`** crawls an app and saves its screens, the taps between them, a name and an
  anchor element for each (`.tb/map/<app>-<platform>.json`). It can stop and continue.
- **Without a device:** `show` (text, JSON, HTML), `find`, `name`, `path`, `leads`, `diff`,
  `cover`.
- **On a device:** `where`, `go`, `check`, and `--run` on `path` and `leads`.
- **Forms and sign-in:** `--inputs FILE|auto` and `--start-flow`.
- The same calls as one MCP tool (`map`), a section in the agent guide and in both skills.
- Tests: `internal/appmap` (a scripted fake app), `internal/session` (the daemon call on the
  fake driver), `cmd/tb` (the commands on a saved map).

Not built from the first plan: the route as evidence on Android and iOS (top activity, view
controller class), names from the app's source files, and a screenshot comparison for apps
with nothing to read. None was needed by the apps tested.

## How it was tested

One script ran the same four checks on every map:

1. **Go:** take the device to up to 30 screens by id, then ask `tb map where` which screen
   it is on. A pass is the same screen.
2. **Leads:** for up to 30 mapped links, run `tb map leads ACTION --on SCREEN --to SCREEN
   --run`: the flow tb writes (launch, path, assert each screen's anchor, tap, assert the
   target's anchor) must pass.
3. **Wrong target:** the same command with a screen the action does not lead to. The flow
   must fail.
4. **Check:** `tb map check`, every link again.

The apps: this repository's bench app on web, Android and iOS, and a second, third-party
set of test apps that tb was never developed against: a React Native shop app (onboarding,
sign-in by phone and code, tabs, shop, cart, chats, settings), a Jetpack Compose app, and a
Flutter app with no ids at all.

## Results

| App | Platform | Screens, overlays, states | Mapping | Go by name | Flows that prove a link | Wrong target caught | Links on re-check |
|---|---|---|---|---|---|---|---|
| Bench app | web | 37, 6, 11 | 210 taps in 303 s | 30 of 30 | 29 of 30 | 4 of 4 | 205 of 206, 1 screen lost |
| Bench app | Android | 37, 4, 9 | 191 taps in 602 s | 28 of 30 | 29 of 30 | 4 of 4 | 231 of 234, 2 screens lost |
| Bench app | iOS | 43, 4, 9 | 216 taps in 722 s (budget ended, 94 actions left) | 29 of 30 | 28 of 30 | 4 of 4 | 207 of 213 |
| Compose app | Android | 13, 0, 1 | 42 taps in 94 s | 14 of 14 | 30 of 30 | 4 of 4 | 55 of 55 |
| Flutter app, no ids | Android | 15, 0, 4 | 65 taps in 141 s | 19 of 19 | 30 of 30 | 4 of 4 | 82 of 82 |
| Shop app behind sign-in | Android | 34, 5, 1 | 197 taps in 963 s (budget ended, 45 actions left) | 30 of 30 | 30 of 30 | 4 of 4 | 216 of 220 |
| Shop app behind sign-in | iOS | 35, 2, 2 | 151 taps in 853 s (budget ended, 65 actions left) | 29 of 30 | 29 of 30 | 4 of 4 | 148 of 149 |

Each row is the last run of that app. "Mapping" is the crawl alone, and every crawl had a
time limit of 8 to 16 minutes; the bench app on Android and iOS and the shop app reached it.
Across the seven runs: 179 of 183 screens reached by name, 205 of 210 generated flows
passed, all 28 flows that assert a wrong target failed as they should, and 1,144 of 1,159
links held on re-check, with 3 screens not reached again.

One miss deserves a name: on iOS, `tb map go` reported arriving at one state of the "Errors
and retries" screen while the device showed a sibling state of it. Every other miss was
reported as a failure by tb itself.

The second set of apps did as well as our own: nothing in tb was changed for them, and the
fixes they led to (below) are general.

## Issues found

### Fixed during testing

| Issue | Seen on | Fix |
|---|---|---|
| A long screen scrolled to another position was mapped as a new screen (the listing holds only the viewport) | Bench web: "Controls" became five screens | A listing is scored as a window onto the screen: what is seen must belong to it, and features found while scrolling count as its own |
| A read right after a tap could show the old screen or a half-drawn one, which produced false "stays here" links and screens the crawl "could not get back to" | Android, iOS | Read until two reads agree; after a tap that seems to do nothing, read once more; on arrival, retry until the expected screen shows |
| An app whose first frame comes late was mapped as one empty screen | Flutter app | An empty listing is never a screen: wait for content |
| Dialogs listed without the screen under them were separate screens named after the button that opened them | Android | Content that starts below the top fifth of the screen, or a second window of the app, is an overlay of the screen it came from |
| Screens built from one layout under different titles were merged ("Plain DOM", "Shadow DOM", "Iframe") | Bench web | Reached by different buttons with different titles: separate screens, told apart by title |
| Every chat thread was its own screen (12 of them), because their rows have ids by name (`chat-maya`) | Shop app | Six or more sibling actions whose ids share a prefix are rows of one list; their detail screens merge and the title is marked as varying |
| That rule then merged two entries of a menu whose ids also share a prefix ("Pull to refresh" and "Endless feed" became "Lists item") | Bench Android | Rows merge only while every row tried so far opened that same screen; a menu's rows do not |
| Numbered actions down a feed ("Like 74", "Like 78", ...) were all tapped | Shop app | Actions whose ids differ only by a number are sampled like rows |
| A screen's anchor was a spinner, or an element its own dialog also shows | Bench web | No spinners or progress bars as anchors; a screen's overlays and states do not count against its anchor |
| Titles were taken from a field's label, a selected tab or a line ending in a colon | Compose app | Those are skipped |
| `tb map check` relaunched the app for every link (16 minutes on Android; far longer behind a sign-in) | All | It now continues from where the last link left it |
| `tb map cover` could not follow flows that open the app through a sub-flow with variables | Bench flows | Sub-flows and their `env` are followed |
| A tap sent right after a relaunch was sometimes dropped by the app while the engine reported it as done, so the crawl "could not get back" to screens it had found | Open-source Android apps | A return by relaunch reads the first screen before it replays the path, and tries once more when it ends somewhere else |

### Open

1. **Screens that load slowly, and anchors that belong to one state.** The bench "Slow
   detail" screen was recorded while loading. Later arrivals see the loaded screen, so `go`
   and `check` report it lost. In the same way the cart's anchor is `cart-empty`, true only
   while the cart is empty. The crawl needs to learn which elements of a screen stay, wait
   for the settled version when it records, and anchor on what stays.
2. **Transient UI.** Snackbars and tooltips are mapped as states, and a flow that asserts
   one fails when it has already gone. They should be seen as "appears, then leaves" and not
   kept as places.
3. **Screens that differ only by a number.** "Level 1", "Level 2" and "Level 3" are one
   screen, so "Pop" leads to different places depending on depth, and `check` reports the
   link as changed.
4. **Names where the screen has no title.** The topmost text is used: a tab label
   ("Running" for a task list) or a button label ("Show dialog"). The label tapped to open
   the screen is kept as another name, so `find` still works, but the display name is poor.
   A small model helps here (below).
5. **Speed.** The settle reads cost time: the Compose app took 94 s to map, up from 56 s.
   tb's drivers know when the device reported a change; using that would skip most re-reads.
6. **Behind a sign-in, every return to the start signs in again.** With `--clear-state` and
   a start flow, reaching a screen takes about 10 s on Android and 15 s on iOS, against 1 to
   4 s without. Mapping without clearing state, or keeping one signed-in session, would cut
   this.
7. **A link from a list row is recorded against that row's id.** When the list shows
   other rows later (a filter chip was left on), the id is gone and `check` reports the link
   as failed (`wish-1` in the shop app). The link should be kept against the row shape.
8. **Back links are true only for the path the crawl took.** "Back" from the cart led to
   the product in the crawl and to the shop in `check`. Paths written by `tb map path` avoid
   back links where another route exists; `check` should not treat them as fixed.
9. **Screens that appear only the Nth time** (a rating prompt on the second order) were
   mapped once and could not be reached again.
10. **System permission alerts on iOS** were listed but their buttons could not be tapped by
   the crawl ("Don't Allow" not found). Not investigated.
11. **`tb map cover` reads flow files only.** It cannot follow taps by text that changes or
   steps that depend on state: on the bench flows it followed 114 of 290 taps.
12. **Input values are stored in the map file in clear text.**
13. **`go` can accept a sibling state.** When it expects a screen it accepts a looser match
    than when it identifies one, to tolerate content that changed. Two states of one screen
    can be that close: once on iOS it reported arriving at the state it was not on.
14. **`tb do` reports "0 elements" right after `launchApp` on the Flutter app.** The same
    late first frame, in the interactive session itself.

15. **First-run dialogs break paths.** A welcome or terms dialog shown once is part of every
    path recorded behind it and never shows again. Mapping with `--clear-state` avoids it;
    the crawl could notice it and say so.
16. **Android's file picker can be taken for the app's own overlay** and tapped inside: an
    export saved files to the device's Downloads folder.
17. **The engine reports a dropped tap as done.** The crawl now works around it (above); a
    flow run does not.
18. **No hint for a command from another tool's vocabulary.** `tapon` gets "Did you mean
    tapOn?", `clickOn` gets nothing.

## Mapping apps tb has never seen

Twenty open-source Android apps from F-Droid, picked at random across categories and
filtered to those unlikely to need an account, were each installed on an emulator, mapped for
up to five minutes with `--clear-state --inputs auto --shots`, then removed.

| | Before the relaunch fix, state kept | After, state cleared |
|---|---|---|
| Apps mapped | 19 of 20 | 20 of 20 |
| Screens and overlays captured, each with a screenshot | 137 | 273 |
| Median per app | 3 | 7.5 |
| Apps with five or more | 6 | 12 |

`--shots DIR` saves a screenshot of each new screen, named by its id, and records it in the
map. A few apps have almost nothing to map (a canvas, a single screen).

## Repairing a flow that fails

For 16 of those apps, flows written by `tb map path` that pass were broken in nine ways
(a typo in a label, a label from another screen, a missing step, steps out of order, a wrong
assertion, an unknown command, bad YAML, an extra step, a wrong app id) and run on the
device: 353 failing flows with their real errors. A fix counts when it gives back the same
steps as the passing flow, so another fix that would also pass counts as wrong.

| Fixer | Fixed, of 353 |
|---|---|
| Rules on the error text alone | 199 |
| Rules that propose fixes and dry-run each against the map, first one | 303 |
| The same, any of its candidates (4 on average) | 332 |
| Qwen3.5 4B writing the fixed file | 147 |
| Best model under 1 GB writing the fixed file (Qwen3.5 0.8B) | 62 |
| Best model picking from the candidates (Qwen3.5 2B, 1.3 GB) | 238 |
| Smallest models picking from the candidates (270M to 1.2B) | 150 to 190 |

- The dry run walks the flow over the map's links: every element must exist on the screen
  the flow would be on, and the flow must end on the goal screen. It needs no device.
- The rules were written against three of the apps; on the 13 others the first candidate
  was right for 245 of 291 and some candidate for 270.
- Small untuned models cannot write a fix, with or without examples in the prompt. Picking
  from tb's candidates is the only format that works, and it is still behind the dry run.
- A model is worth asking only where several candidates pass the dry run, and would need
  fine-tuning for that.

Models ran through llama.cpp on one Mac, 4-bit weights, 0.1 to 1.9 s per answer.

## Can a small local model help?

Yes, in two places, and neither needs screenshots.

### Finding a screen from a phrase

56 phrases a person might use ("shopping basket", "passcode setup", "list of
conversations") were matched to the screens of three apps. Top-1 means the right screen came
first.

| Method | Download | Top-1 | Top-3 | Time per phrase |
|---|---|---|---|---|
| `tb map find` today (words only) | none | 24 of 56 (43%) | 26 | under 1 ms |
| all-MiniLM-L6, over each screen's names | 25 MB | 45 (80%) | 49 | 1 ms |
| bge-small-en, over names | 37 MB | 45 (80%) | 48 | 2 ms |
| EmbeddingGemma 2, over names | 310 MB | 49 (88%) | 50 | 5 ms |
| EmbeddingGemma 2, over names and the listing | 310 MB | 47 (84%) | 53 (95%) | 5 ms |
| EmbeddingGemma 2, over the screenshot only | 865 MB | 42 (75%) | 52 | 5 ms, plus 0.18 s per screenshot once |

- **A 25 MB text model nearly doubles the hit rate** of word matching, at 1 ms a phrase.
- **EmbeddingGemma 2 is the best** and reads screenshots too, but its image side adds 555 MB
  and did not beat text where a listing exists. It still found the right screen from the
  screenshot alone three times in four, which is the fallback for a canvas or a game.

### Naming a screen

Five small vision models named 102 screens of four apps, once from the screenshot and once
from the `tb look` listing. An answer counts when it is short and agrees with a name a
person accepted for that screen.

| Model | Download | Right from the screenshot | Right from the listing | Median time (screenshot, listing) |
|---|---|---|---|---|
| SmolVLM2-256M | 279 MB | 5 of 102 | 28 | 0.52 s, 0.09 s |
| LFM2.5-VL-450M | 332 MB | 61 (60%) | 68 (67%) | 0.20 s, 0.04 s |
| SmolVLM2-500M | 546 MB | 10 | 23 | 0.24 s, 0.11 s |
| LFM2.5-VL-1.6B | 1.3 GB | 54 (53%) | 47 (46%) | 0.61 s, 0.07 s |
| Qwen3-VL-2B | 2.3 GB | 71 (70%) | 65 (64%) | 0.64 s, 0.09 s |

- **LFM2.5-VL-450M is the smallest that works,** and it does better and five times faster
  from the listing than from the screenshot.
- **Qwen3-VL-2B is the best namer** but is seven times the download.
- **The two SmolVLM2 models do not follow the instruction** (they answer in sentences).
- **Choosing among tb's own candidate names** (title, tapped label, headings) was right
  5 to 6 times in 7 for the three good models, from the listing. Seven cases is too few to
  rank them.

### What this suggests

1. Ship semantic `tb map find` first: one 25 MB text embedding model, no vision, no
   generation. It removes most "no screen called that" answers.
2. Use a small generative model only to pick the display name where tb's candidates
   disagree, from the listing. Start with LFM2.5-VL-450M (229 MB without its image part).
3. Keep screenshots for screens with nothing to read.

Scores are from one run on one Mac (Apple M5 Pro, llama.cpp 1.0.0, 8-bit or 4-bit weights),
graded by a word-overlap rule against names accepted by hand, so they rank the models more
reliably than they measure them.

## Next

1. Fix the open issues that cost reliability: slow-loading screens (1), transient UI (2)
   and row links (7). They account for nearly every miss in the results table.
2. Use the driver's change counter to drop the fixed re-reads (5).
3. Add semantic `find` behind the planned add-on, with the 25 MB model.
4. Map a few real apps (the roadmap names Thunderbird and RN Tester) before release.
