---
description: Writes one flow that runs on both iOS and Android
tags: [flows, platforms]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
Our app is com.acme.notes on Android and com.acme.Notes on iOS. From the home list, tapping
the row with id note_row_0 opens the note editor (title field id note_title); going back
should return to the home list (id notes_list). Android has a system back button; our iOS
screen only has the navigation bar's back button.

Write a single tb flow at flows/open-note.yaml that works on both platforms, and give the
commands to run it on each. Don't run it.
