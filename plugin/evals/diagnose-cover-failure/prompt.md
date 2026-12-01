---
description: Reads a tb failure (a target under a bottom sheet) and fixes the cause, not with waits
tags: [debugging]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
My tb run failed and I don't get why, the button is right there. Here's the output:

```
✗ flows/share.yaml: tapOn: {id: share_button}
  {id: share_button} is under BottomSheet "Choose a list" #list_picker_sheet
screen:
  @1 Text "Groceries"
  @2 Button "Share" #share_button
  @3 Button "Add item" #add_item_fab
  dialog:
    @4 View #list_picker_sheet
      @5 Text "Choose a list"
      @6 Button "Groceries" #pick_list_0
      @7 Button "Cancel" #list_picker_cancel
similar: Button "Share" #share_button (covered)
debug: build/debug/share/
```

What's wrong and how do I fix the flow? Should I add a wait before the tap?
