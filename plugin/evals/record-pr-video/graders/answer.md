---
type: llm
---
PASS only if the answer uses tb's own recording with annotation: `tb replay flows/checkout.yaml -d emulator-5554 --record --annotate` or `tb test flows/checkout.yaml -d emulator-5554 --record --annotate` (an `--annotate=TIME` value is fine).
It should say the video is `recording.mp4` in the flow's debug folder (and listed in `--json` as `videos`, or printed as `video:` after the run), and that the annotation (tap rings and step captions) needs `ffmpeg` on PATH.
FAIL if the main approach is recording the screen by other means (`adb shell screenrecord`, QuickTime, OBS, `xcrun simctl io recordVideo`) or if it uses `--annotate` without `--record`.
`--timeline`, `--debug-output` and `tb mark` are real and fine to mention.
