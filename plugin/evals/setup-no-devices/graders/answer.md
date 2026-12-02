---
type: llm
---
PASS only if the answer says:
- physical iPhones are not supported: tb drives iOS simulators, and one must be booted (for example from Simulator.app or `xcrun simctl boot`);
- Android needs a running emulator (or a USB phone with debugging on);
- `tb doctor` checks the setup and prints the fix for what is missing.
The exact commands used to boot or check devices are up to the answer; any correct way passes.
It may say starting an emulator or simulator is the user's choice, and that tb does not install the app under test.
FAIL if it claims tb can drive the plugged-in iPhone with some extra setup (WebDriverAgent, a developer certificate, enabling UI automation), or invents commands like `tb setup ios` or `tb connect`.
