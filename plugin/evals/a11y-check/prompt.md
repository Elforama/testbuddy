---
description: Checks new app code for elements tb cannot find or tap before writing flows
tags: [a11y]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
I just added a new settings screen to our SwiftUI app in Sources/Settings/ on my branch.
Before I write tb flows for it, I want to know whether tb will be able to find and tap
everything on it, without running the app. How do I check, and what do I do with what it
reports? Don't run anything.
