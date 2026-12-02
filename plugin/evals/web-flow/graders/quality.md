---
type: llm
focus: {source: file, path: flows/web-login.yaml}
---
This is a tb web flow. PASS only if:
- the header uses `url:` for the staging site (its /login page, or the root with a step that opens /login), not `appId:`;
- it types `${EMAIL}` and `${PASSWORD}` into the fields selected by id (`email`, `password`), taps `submit` by id, and asserts "Dashboard" is visible;
- there are no sleeps or fixed waits.
A `launchApp` step is valid in a tb web flow (it opens the url); `tags:` and `name:` are fine; tapping a field before typing into it is correct.
