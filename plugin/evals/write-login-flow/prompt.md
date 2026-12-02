---
description: Writes a Maestro-style flow for tb with id selectors, an assertion after each action and no sleeps
tags: [flows]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
Our Android app is com.acme.shop. The sign-in screen has an email field (id email_input), a
password field (id password_input) and a "Sign in" button (id sign_in_button). After a good
sign-in the home screen shows a text with id welcome_banner reading "Welcome back, <name>".

Write a UI test flow for tb at flows/sign-in.yaml that signs in with the email and password
from the environment variables USER_EMAIL and USER_PASSWORD and checks we land on home. Don't
run it on a device.
