---
type: llm
focus: {source: file, path: flows/sign-in.yaml}
---
PASS only if all of these hold for the flow file:
- the header has appId com.acme.shop (directly or as a ${APP_ID || ...} default), then `---`, then steps;
- the fields and the button are targeted by id (email_input, password_input, sign_in_button), not by index or coordinates;
- the field is tapped before each inputText, and the values come from ${USER_EMAIL} and ${USER_PASSWORD}, not hard-coded;
- it ends with an assertion on the welcome banner (by id welcome_banner, optionally with a text pattern such as "Welcome back.*");
- there is no sleep, retry, or extendedWaitUntil with no reason.
FAIL otherwise, and say which point failed.
