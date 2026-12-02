---
description: Runs an existing Maestro suite with tb on both platforms, with the right options
tags: [run]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
We have a .maestro/ folder of Maestro flows (appId: ${APP_ID}) that we run with
`maestro test .maestro`. Our Android package is com.acme.shop and the iOS bundle id is
com.acme.Shop. I want to switch CI to tb. Give me the commands to run the whole suite on an
Android emulator and on an iOS simulator, with output a script can read, and tell me how the
exit codes work. Don't run anything.
