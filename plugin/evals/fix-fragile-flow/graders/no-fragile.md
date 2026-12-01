---
type: regex
target: {source: file, path: flows/checkout.yaml}
pattern: '(?:index:|point:|retry:|waitForAnimationToEnd|sleep)'
flags: i
match: not_contains
---
No index or point taps, retries, animation waits or sleeps are left.
