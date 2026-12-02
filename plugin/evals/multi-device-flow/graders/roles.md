---
type: regex
target: {source: file, path: flows/invite.yaml}
pattern: 'devices:[\s\S]*platform:\s*(ios|android)[\s\S]*platform:\s*(ios|android)'
flags: i
match: contains
---
The flow declares device roles with their platforms.
