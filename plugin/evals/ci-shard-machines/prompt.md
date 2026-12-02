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
runner. Assume a step that builds and installs the app and one that starts an emulator
already exist; you can stub them as run steps. Don't run anything.
