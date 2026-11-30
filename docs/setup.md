# Setting up tb

**Devices.** Start an Android emulator (or plug in a phone with USB debugging), boot an iOS
simulator, or have Google Chrome installed for web flows. With no phone running, `tb test`
starts one of the platform asked for: with `-p android` the first Android emulator (AVD) it
finds, with `-p ios` (on a Mac) a shut-down iPhone simulator of the newest iOS. It says which, waits for the boot, and leaves
it running (not on CI, where devices are set up on purpose). `tb test` and `tb open` need the
platform: `-p android`, `ios` or `web`, unless a device is named (`-d`, `--device`, `TB_DEVICE`)
or the flows name it (`url:` for the web, `devices:` roles); `tb open --app` with a URL is web.

### tb doctor and tb init

With `tb` on PATH, two commands set a machine up:

```sh
tb doctor            # what is ready, and the fix for what is not
tb init              # offer tb to the coding agents installed here, then run the doctor checks
```

`tb doctor` boots, stops and changes no device, browser or daemon. It does run
`adb devices`, which starts adb's own server when none is running. It prints one line per
check, `ok <what>` or `problem <what>: <the fix>`, then the platforms that are ready:

```
ok adb /Users/me/Library/Android/sdk/platform-tools/adb
problem android R58M unauthorized: unlock it and accept its "Allow USB debugging" prompt (replug the cable if none shows)
ok xcode /Applications/Xcode.app/Contents/Developer
problem ios simulators none booted: boot one (xcrun simctl boot "<name>"; xcrun simctl list devices names them), or let tb test -p ios boot one
ok chrome /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
ok daemon not running (tb starts it when needed)
ready: web; fix: android R58M
```

It exits 0 when at least one platform is usable and nothing is broken. A platform that is
not set up (no adb, no booted simulator, no Chrome) is a problem line with its fix, but only
something broken fails the check: a device adb lists as `unauthorized` or `offline`, or an
`adb devices` that fails. A daemon left running by another tb build is an `ok` line: the
next tb command replaces it (and closes its sessions). A Mac with only the command line
tools has no simulators: `problem xcode not installed`. Off a Mac, iOS is an
`ok ios needs a Mac` line. `--json` gives the same as one object (`ok`, `usable`,
`checks`).

`tb init` registers tb's MCP server (`tb mcp`) with each coding agent it finds on PATH,
through that client's own command, then writes tb's agent skill as `tb skill install` does
([Use with AI coding agents](../README.md#use-with-ai-coding-agents)):

| Client | Command `tb init` runs | Skipped when |
|---|---|---|
| Claude Code | `claude mcp add --scope user tb -- <tb> mcp` | `~/.claude.json` has an MCP server `tb`, or the test-buddy plugin is installed |
| Codex | `codex mcp add tb -- <tb> mcp` | `~/.codex/config.toml` has `[mcp_servers.tb]` |
| Gemini CLI | `gemini mcp add --scope user tb <tb> mcp` | `~/.gemini/settings.json` has an MCP server `tb` |

`<tb>` is the `tb` on PATH when that is the one that ran, else the full path of the one
that ran; a temporary build (`go run ./cmd/tb init`) is refused, since agents could not
start it later. It prints one line per client (`added`,
`skipped` with the reason, or `failed` with what the client said). `tb init --dry-run`
prints the commands and folders instead. Cursor and GitHub Copilot get the skill; to give
them the MCP server too, see [Use with AI coding agents](../README.md#use-with-ai-coding-agents).

### Build from source

Go 1.27+, plus the Android SDK to rebuild the Android agent and Xcode for the iOS agent:

```sh
scripts/build.sh               # builds both agents, then bin/tb (one file, agents embedded)
scripts/build.sh --skip-agents # bin/tb with the agents already in the source tree
```

To release, set the new version in `cmd/tb/main.go` and `plugin/.claude-plugin/plugin.json`,
merge, then push a tag (`git tag v0.4.0 && git push origin v0.4.0`), or run the Release
workflow from the Actions tab on `main` (Run workflow), which tags `v<version>` itself. Only
the repository's owner can start that run; the workflow stops anyone else's. The Release
workflow builds tb for macOS, Windows and Linux, runs each binary on its own system, and
publishes the archives on the release.

### Layout

| Path | What |
|---|---|
| `cmd/tb` | The CLI: test runner, agent commands, MCP server |
| `internal/flow` | Flow YAML parser (+ multi-device extension) |
| `internal/engine` | Runs commands; event-driven element waits |
| `internal/match` | Selector semantics |
| `internal/js` | Flow JavaScript (goja) |
| `internal/legacy` | Maestro's names (`maestro` object, `MAESTRO_*`, `.maestro`), accepted as aliases |
| `internal/orchestrate` | Device pool, work queue, multi-device flows |
| `internal/look` | Compact screen listing, refs, diffs |
| `internal/a11y` | `tb a11y`: static checks of app code for UI tb cannot detect or tap |
| `internal/session`, `internal/daemon` | The background daemon agents talk to |
| `internal/driver/android`, `agents/android` | Android driver and on-device agent (Kotlin) |
| `internal/driver/ios`, `agents/ios` | iOS driver and XCUITest agent (Swift) |
| `internal/driver/web` | Chrome driver (DevTools protocol) and its in-page script |
| `bench/` | Buddy Bench: the same test app for Android, iOS and web, its flows, and the benchmark |
| `docs/` | Architecture, protocol, multi-device syntax, research notes, [roadmap](roadmap.md) |

## Agents

The agent needs shell access on a host with `tb` and the required device tools or browser.
The skill's `references/` hold the CLI reference, YAML flow format, gotchas, debugging guide
and multi-device guide, and a test (`cmd/tb/skill_test.go`) keeps the skill in the
[Agent Skills](https://agentskills.io/specification) format. `tb skill install --project`
writes both `.agents/skills/tb` and `.claude/skills/tb` under the current folder, whatever
is installed on the machine. In this repository the skill is already in `.agents/skills`,
and `GEMINI.md` imports `AGENTS.md`.

The Claude Code plugin in `plugin/` puts the `tb` CLI (macOS, Apple silicon, both device
agents built in) on Claude's PATH while the plugin is on. From a clone,
`claude plugin marketplace add ./` works too, or `claude --plugin-dir plugin` for one
session. `scripts/build-plugin.sh` refreshes the bundled binary and validates the plugin.
