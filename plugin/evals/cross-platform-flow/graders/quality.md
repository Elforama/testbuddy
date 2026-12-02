---
type: llm
focus: {source: file, path: flows/open-note.yaml}
---
This is a tb flow meant for both iOS and Android. PASS only if:
- the app id comes from a variable with a default, such as `appId: ${APP_ID || 'com.acme.notes'}`, not one hard-coded id;
- it taps `note_row_0` by id and asserts the editor (`note_title`) before going back;
- going back is platform-specific: Android's `back` and an iOS navigation-bar button tap (for example `tapOn: {id: BackButton}`) are each inside a `runFlow` with `when: {platform: ...}` (or an equivalent condition);
- it then asserts `notes_list`.
FAIL if a bare `back` step runs on iOS too.
