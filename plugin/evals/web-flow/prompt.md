---
description: Writes and runs a tb flow for a web page in Chrome
tags: [flows, web]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
We have a web app at https://staging.acme.test. Its login page (/login) has inputs with
the HTML ids email and password and a button with the id submit; after login the page
shows a heading "Dashboard".

Write a tb flow at flows/web-login.yaml that logs in with the EMAIL and PASSWORD environment
variables and checks the dashboard loads, and tell me the command to run it on our CI box,
which has no display. Don't run it.
