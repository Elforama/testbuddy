---
description: Plans recording a flow from a live tb session and saving it
tags: [session]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
I have an Android emulator, emulator-5554, with our shop app (com.acme.shop) installed. I
want a tb flow that adds the first product on the home screen to the cart, but I don't know
the app's ids. I'd like to explore it live and have the steps saved as a flow I can replay.

Don't run anything; give me the exact tb commands in order and what to look at between them.
