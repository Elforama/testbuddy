---
type: regex
target: {source: file, path: .github/workflows/e2e.yml}
pattern: '--shard[\s=]+\$\{\{\s*matrix\.[\w-]+\s*\}\}/4'
match: contains
---
Each runner passes its own share with --shard <matrix index>/4.
