---
type: llm
focus: {source: file, path: flows/invite.yaml}
---
This is a tb multi-device flow. PASS only if:
- the header has a `devices:` map with two roles, one `platform: ios` and one `platform: android`, each with the app id (in the role or a shared default);
- steps run per role (`- <role>:` blocks and/or `parallel:`) and the code is handed over without a fixed wait: the owner copies the code (`copyTextFrom` on `invite_code`, then an `evalScript` into `output`, or similar) and raises a `signal`, and the joiner `waitForSignal`s before typing it (`inputText: ${output....}` or the copied text);
- the joiner ends by asserting `team_name` shows "Acme QA";
- there are no sleeps, `waitForAnimationToEnd`, index or point taps.
Small syntax differences are fine if the structure is right.
