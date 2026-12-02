---
type: regex
pattern: 'tb test\s+\S*web-login\.yaml[^\n]*(-p\s+web|-d\s+web)[^\n]*--headless|tb test\s+\S*web-login\.yaml[^\n]*--headless[^\n]*(-p\s+web|-d\s+web)'
match: contains
---
The answer runs the flow in headless Chrome: tb test ... -p web --headless.
