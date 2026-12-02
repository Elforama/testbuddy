---
type: llm
---
PASS only if the answer explains that a tb session named "rec" (from `tb open`) still holds the device's lock, and the fix is to end that session with `tb close -d rec` (or `tb close all`), then run the tests again.
It may also offer: running the tests on another free device, `tb test --wait-for-device <time>` to wait for it, or `tb devices` to see who holds what.
FAIL if its main fix is restarting the emulator, killing adb or tb processes, deleting lock files, or `tb release` (that stops an agent left by a crashed run; it is not how to end an open session).
