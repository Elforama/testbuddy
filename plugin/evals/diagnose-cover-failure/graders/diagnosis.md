---
type: llm
---
PASS only if the answer:
- says the share button is covered by the "Choose a list" bottom sheet (a modal layer still open), which is why the tap failed;
- fixes it in the flow by dealing with the sheet first: picking a list (pick_list_0) or cancelling it (list_picker_cancel), or by removing whatever step opened it, as the journey requires;
- says no to adding a wait, sleep or retry (tb already waited; the sheet does not go away by itself).
FAIL if it recommends a sleep, retry or longer timeout as the fix, or misses that the sheet covers the button.
