---
description: Works by screen name on an app tb has already mapped
tags: [map]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
Our Android app com.acme.notes is already mapped with tb map on emulator-5554. I need two
things: a flow at flows/notification-settings.yaml that reaches the "Notification settings"
screen, and a check that the Save button on the note editor really takes you back to the
home list.

Don't run anything; give me the tb commands and say how you'd handle a screen name that
doesn't match.
