---
description: Writes one flow that drives two devices and syncs them with signals
tags: [flows, multi-device]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
Our app com.acme.teams lets one user create a team and get an invite code (shown in a text
with id invite_code after tapping the button with id create_team), and another user join by
typing that code into the field with id join_code_input and tapping join_button; the joiner
then sees a text with id team_name reading "Acme QA".

Write one tb flow at flows/invite.yaml that tests this with the owner on an iOS simulator and
the joiner on an Android emulator at the same time. Both are already signed in. Don't run it.
