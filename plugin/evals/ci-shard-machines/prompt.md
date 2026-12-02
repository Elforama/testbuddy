---
description: Splits a tb suite across several CI machines with --shard
tags: [ci, run]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
Our tb suite in flows/ (about 40 Android flows for com.acme.shop) takes too long on one
GitHub Actions runner. Write .github/workflows/e2e.yml that splits the suite across 4
runners in parallel, each with its own Android emulator, and keeps a JUnit report from every
runner. The app builds with `./gradlew assembleDebug` into
app/build/outputs/apk/debug/app-debug.apk. Write real steps, not placeholders. Don't run
anything.
