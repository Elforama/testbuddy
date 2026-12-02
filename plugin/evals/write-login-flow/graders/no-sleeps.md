---
type: regex
target: {source: file, path: flows/sign-in.yaml}
pattern: '(?:sleep|waitForAnimationToEnd|retry:)'
flags: i
match: not_contains
---
No sleeps, retries or animation waits.
