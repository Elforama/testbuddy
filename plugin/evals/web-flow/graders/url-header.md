---
type: regex
target: {source: file, path: flows/web-login.yaml}
pattern: '^url:\s*\S*staging\.acme\.test'
flags: m
match: contains
---
The flow is a web flow: a url header for the staging site.
