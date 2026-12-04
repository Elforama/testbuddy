package flow

import "testing"

func TestIssue461SwipeRejectsUnknownKeys(t *testing.T) {
	want := `Unknown Property: "durration" is not an option of swipe`
	runErrCases(t, hdr, []errCase{
		{"direction only", "- swipe: {direction: UP, durration: 2000}\n", want, 3},
		{"start and end", "- swipe: {start: \"10%,10%\", end: \"10%,90%\", durration: 2000}\n", want, 3},
		{"start and end in pixels", "- swipe: {start: \"1,1\", end: \"2,2\", durration: 2000}\n", want, 3},
		{"from and direction", "- swipe: {from: X, direction: UP, durration: 2000}\n", want, 3},
		{"from with start and end", "- swipe: {start: \"1,1\", end: \"2,2\", from: X}\n", "swipe takes from + direction or start/end, not both", 3},
	})
}

func TestIssue461SwipeAcceptsEveryMaestroKey(t *testing.T) {
	opts := "duration: 300, label: L, optional: true, waitToSettleTimeoutMs: 200"
	for _, body := range []string{
		"- swipe: {direction: UP, " + opts + "}\n",
		"- swipe: {start: \"10%,10%\", end: \"10%,90%\", " + opts + "}\n",
		"- swipe: {from: {id: card}, direction: LEFT, " + opts + "}\n",
	} {
		c := step(t, body)
		if c.Duration != 300 || c.Label != "L" || !c.Optional || c.WaitToSettleTimeoutMs != 200 {
			t.Errorf("%q: %+v", body, c)
		}
	}
}

func TestIssue461MapFormsRejectUnknownKeys(t *testing.T) {
	runErrCases(t, hdr, []errCase{
		{"assertTrue", "- assertTrue: {condition: \"${true}\", bogus: 1}\n", `"bogus" is not an option of assertTrue`, 3},
		{"inputText", "- inputText: {text: hi, bogus: 1}\n", `"bogus" is not an option of inputText`, 3},
		{"evalScript", "- evalScript: {script: \"1\", bogus: 1}\n", `"bogus" is not an option of evalScript`, 3},
		{"setOrientation", "- setOrientation: {orientation: PORTRAIT, bogus: 1}\n", `"bogus" is not an option of setOrientation`, 3},
		{"setAirplaneMode", "- setAirplaneMode: {value: enabled, bogus: 1}\n", `"bogus" is not an option of setAirplaneMode`, 3},
		{"setDarkMode", "- setDarkMode: {value: enabled, bogus: 1}\n", `"bogus" is not an option of setDarkMode`, 3},
		{"assertWithAI", "- assertWithAI: {assertion: ok, bogus: 1}\n", `"bogus" is not an option of assertWithAI`, 3},
		{"extractTextWithAI", "- extractTextWithAI: {query: q, outputVariable: v, bogus: 1}\n", `"bogus" is not an option of extractTextWithAI`, 3},
		{"assertNoDefectsWithAI", "- assertNoDefectsWithAI: {bogus: 1}\n", `"bogus" is not an option of assertNoDefectsWithAI`, 3},
	})
}

func TestIssue461MapFormsAcceptTheirKeys(t *testing.T) {
	for _, body := range []string{
		"- assertTrue: {condition: \"${true}\", label: L, optional: true}\n",
		"- inputText: {text: hi, label: L, optional: true}\n",
		"- evalScript: {script: \"1\", label: L, optional: true}\n",
		"- setOrientation: {orientation: PORTRAIT, label: L, optional: true}\n",
		"- setAirplaneMode: {value: enabled, label: L, optional: true}\n",
		"- setDarkMode: {value: disabled, label: L, optional: true}\n",
		"- assertWithAI: {assertion: ok, label: L, optional: false}\n",
		"- extractTextWithAI: {query: q, outputVariable: v, label: L, optional: true}\n",
		"- assertNoDefectsWithAI: {label: L, optional: true}\n",
	} {
		if c := step(t, body); c.Label != "L" {
			t.Errorf("%q: label = %q", body, c.Label)
		}
	}
}
