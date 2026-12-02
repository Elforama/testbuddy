---
description: Makes a video of a flow that a reviewer can follow
tags: [run, video]
max_turns: 15
timeout_seconds: 400
allowed_tools: [Read, Glob, Grep, Skill]
---
I fixed a bug in our checkout and have a passing tb flow, flows/checkout.yaml, for it. I want
to attach a short video of it running on emulator-5554 to my pull request, one a reviewer can
actually follow (see where it taps and what each step is). How do I make that with tb, and
where does the video end up? Don't run anything.
