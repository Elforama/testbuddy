---
type: regex
pattern: '-p\s+ios[^\n]*APP_ID=com\.acme\.Notes|APP_ID=com\.acme\.Notes[^\n]*-p\s+ios'
match: contains
---
The iOS run passes the iOS bundle id: -e APP_ID=com.acme.Notes with -p ios.
