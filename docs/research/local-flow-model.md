# A local model that writes tb flows from a prompt

Status: **on hold** (2026-11-23). Mapping the app came first and is built
([app-map.md](app-map.md)); this plan builds on the map.

First measurements of small local models are in
[app-map.md](app-map.md#can-a-small-local-model-help): a 25 MB text embedding model for
matching a phrase to a screen, and LFM2.5-VL-450M (229 MB without its image part) as the
smallest model that names a screen usably from its `tb look` listing. Both run through
llama.cpp, the runtime this plan already assumes. They cover naming and finding only; the
step-picking model this plan describes is untested.

## Goal

- A model small enough to install as a tb add-on and run on the user's machine.
- Given a prompt ("make sure button A leads to screen B", "validate X happens"), it reads
  screens, takes actions and produces a YAML flow.
- Driven from the tb CLI, so another model (Claude) or a person can use it.

## Recommendation

Build the agent loop in Go inside tb, with the model as a small pluggable part that only
picks the next step. Then fine-tune the smallest model that passes an eval set. The loop does
most of the work, so the model can be small: the estimate is 0.5B to 2B parameters, a 0.4 to
1.5 GB download.

## Measured screen sizes

`tb look` on dense pages in headless Chrome and on a recorded Android bench screen. Tokens
are estimated at about 3.3 characters each, not counted with a tokenizer.

| Screen | Elements | Characters | Tokens (est.) |
|---|---|---|---|
| Android bench "Inputs" screen | 22 | 954 | ~300 |
| Wikipedia main page | 109 | 5,661 | ~1.7k |
| Hacker News front page | 223 | 7,591 | ~2.3k |
| GitHub repository page | 117 | 16,731 | ~5k |
| Raw hierarchy of the Android screen | n/a | 37,098 | ~11k |

- The text listing is the right input: `tb look --json` is 1.5 to 3 times larger and the raw
  hierarchy about 39 times larger.
- Lines are bounded: labels are clipped at 80 characters and hints at 40
  (`internal/look/look.go`). The longest line seen was 167 characters.
- Size follows the viewport, not the page: off-screen content is a count such as
  `(61 more below)`.
- `tb do` returns only what changed: a tap that opened a small screen printed 426
  characters.

## Context budget per step

Only the current screen goes in at full size. Earlier screens become one line each.

| Part | Tokens |
|---|---|
| Fixed instructions (flow rules are trained in, not sent) | ~150 |
| User prompt | 20 to 100 typical, 500 cap |
| Checklist of sub-goals | ~150 |
| Steps so far (about 20 each, 60-step cap) | up to 1.2k |
| Screens visited (one line each, 50 cap) | up to 1.25k |
| Current screen (after compaction) | 300 typical, 4k cap |
| Output (one step and its assertion) | under 40 |

About 2k to 3k tokens on a typical mobile step and 7.5k worst case. A 16k window is enough.

## Design

1. **tb owns the loop:** look, ask the model for one step, validate it, run it with `tb do`,
   record it. `tb save` already turns `@refs` into stable selectors, so the model never
   writes YAML.
2. **The model chooses, it does not compose.** tb lists the legal actions for the current
   screen and the candidate assertions from the diff, ranked by the skill's selector rules. A
   grammar limits output to those, so it cannot invent an element.
3. **The verdict comes from `tb replay`, not the model.** A flow is reported as written only
   after it replays green. If the model cannot find a path, it reports where it stopped and
   writes nothing it did not observe.
4. **Guardrails in the loop:** a step cap, loop detection by screen signature, backtracking
   by replaying the recorded prefix, and a deny-list for destructive taps (delete, pay,
   send) unless a flag allows them.
5. **Screen compaction before the model sees it:** collapse repeated rows and drop elements
   unrelated to the prompt on very large screens.

## CLI

```
tb ai install [--model small|base]
tb make "make sure Save on the edit screen returns to the list" -d DEVICE --app ID -o flows/save.yaml --json
```

- `--json` streams one event per step, then a result with `status` (`written`, `not_found`,
  `blocked`), the YAML, the replay result and any question it needs answered.
- The same call is exposed as an MCP tool next to the existing ones.
- `--model-endpoint URL` points it at any OpenAI-compatible server instead of the add-on.

## Packaging

tb is pure Go and cross-compiled with cgo off (`.github/workflows/release.yml`), so linking
an inference library into the binary would break that. The add-on is two downloads into
`$TB_HOME/ai/`: a pinned llama.cpp runtime per platform and the weights file. The daemon
starts it on demand and stops it when idle. llama.cpp provides grammar-constrained output and
prompt-cache reuse, so each step only processes the new screen.

## Training

1. **Hindsight labels from flows that already pass:** run the bench and example flows,
   capture the screen before each step, and have a large model write the prompt a person
   would have given.
2. **Teacher runs:** a large model drives the same loop on open-source apps (Maestro's demo
   app, RN Tester, Thunderbird, AndroidWorld's apps). Keep only runs whose flow replays green
   twice.
3. **Negatives:** prompts for things that do not exist, dead ends and permission dialogs, so
   it learns to say "not found".
4. **Fine-tune three sizes on the same data** (about 0.5B, 1.5 to 2B, 3 to 4B), quantize to
   4-bit, and ship the smallest that passes. Qwen's 1.5B to 2B models are a starting list to
   benchmark, not a decision.
5. **Eval on apps held out of training:** about 150 hand-checked prompts, a fifth of them
   impossible. The key metric is the false-pass rate: a flow that replays green but does not
   test what was asked.

## Phases (rough)

| Phase | Work | Time |
|---|---|---|
| 0 | Loop, `tb make`, grammar, eval set, run against an endpoint | 1 to 2 weeks |
| 1 | Screen compaction, data pipeline | 1 to 2 weeks |
| 2 | Fine-tune, quantize, pick a size | 2 to 3 weeks |
| 3 | `tb ai install`, MCP tool, docs | 1 to 2 weeks |

Phase 0 gives the ceiling with a large model and the floor with an untuned small one, which
decides whether custom training is needed at all.

## Other ideas

- **Map the app first** (chosen as the first step: [app-map.md](app-map.md)).
- **A ranker instead of a generator:** a 20 to 100 MB scoring model picks the element, and
  the generative model is used once per prompt to split it into sub-goals.
- **Ask when unsure:** on a low-confidence step it returns the screen and candidates as a
  question, which Claude or the person answers.
- **Source hints:** `tb a11y` already reads app source, so ids and routes from the repo can
  shorten exploration.

## Open decisions

- **Teacher model:** is a hosted large model acceptable for generating training data on
  open-source and bench apps?
- **Minimum hardware:** Apple Silicon only, or CPU-only Linux CI runners too? CPU-only pushes
  towards the 0.5B size.
- **Download size:** about 0.4 GB, 1 to 1.5 GB, or up to 2.5 GB?

No speeds are measured yet. The target is under 1 second per step on Apple Silicon and under
5 seconds on a CPU-only runner.

## Sources

- [Small language model benchmarking and fine-tuning (arXiv 2607.16202)](https://arxiv.org/pdf/2607.16202)
- [5 Small Language Models for Agentic Tool Calling](https://www.kdnuggets.com/5-small-language-models-for-agentic-tool-calling)
- [llama.cpp GBNF grammar guide](https://raw.githubusercontent.com/ggml-org/llama.cpp/HEAD/grammars/README.md)
- [llama.cpp KV cache reuse tutorial](https://github.com/ggml-org/llama.cpp/discussions/13606)
- [Succeed or Learn Slowly (arXiv 2509.01720)](https://arxiv.org/pdf/2509.01720)
- [UI-Voyager (arXiv 2603.24533)](https://arxiv.org/pdf/2603.24533)
- [AndroidWorld (arXiv 2405.14573)](https://arxiv.org/pdf/2405.14573)
