---
description: Explains how to map an app with tb map safely and reach a screen by name
tags: [map]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
I want tb to learn every screen of our iOS app (bundle id com.acme.notes) on the booted
simulator so my agents can jump straight to a screen like "Notification settings" and write
flows that reach it. The app needs a sign-in first and we have a flow for that at
flows/login.yaml. This is a shared staging account, so it must not delete or send anything.

Don't run anything; just give me the exact tb commands, in order, and what to watch out for.
