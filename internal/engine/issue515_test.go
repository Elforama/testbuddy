package engine

import (
	"reflect"
	"testing"
)

func reportedDescs(o *Options) *[]string {
	var descs []string
	o.Reporter = ReporterFunc(func(e Event) {
		if !e.Start && e.Status != "" {
			descs = append(descs, e.Desc)
		}
	})
	return &descs
}

func TestIssue515StepScriptRunsOnceAndReportsUsedValue(t *testing.T) {
	f := &fakeDriver{screen: static()}
	o := quick
	descs := reportedDescs(&o)
	res := runSrc(t, f, o, t.TempDir(), "appId: app\n---\n- inputText: ${output.n = (output.n || 0) + 1}\n- assertTrue: ${output.n == 1}\n")
	if !reflect.DeepEqual(f.typed, []string{"1"}) {
		t.Errorf("typed %q, want [1]", f.typed)
	}
	if len(*descs) == 0 || (*descs)[0] != "Input text 1" {
		t.Errorf("reported steps %q, want the first to be \"Input text 1\"", *descs)
	}
	mustPass(t, res)
}

func TestIssue515StepDescriptionStillShowsEvaluatedValue(t *testing.T) {
	f := &fakeDriver{screen: static()}
	o := quick
	descs := reportedDescs(&o)
	res := runSrc(t, f, o, t.TempDir(), "appId: app\n---\n- evalScript: ${output.who = 'ada'}\n- inputText: hi ${output.who}\n")
	mustPass(t, res)
	if len(*descs) < 2 || (*descs)[1] != "Input text hi ada" {
		t.Errorf("reported steps %q, want the second to be \"Input text hi ada\"", *descs)
	}
}
