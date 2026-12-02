---
description: Handles a run refused because another tb holds the device
tags: [gotchas, run]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
I ran `tb test flows/ -p android` and it stopped straight away with:

    device emulator-5554 is in use by tb session "rec" (tb open/do/look)

It's my only emulator. I was exploring the app in another terminal earlier. What do I do?
Don't run anything.
