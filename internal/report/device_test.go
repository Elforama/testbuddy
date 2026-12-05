package report

import (
	"slices"
	"testing"
)

func TestIssue498JUnitCasesNameTheirDevice(t *testing.T) {
	_, doc := junit(t, []Suite{{Name: "s", Device: "Pixel 7, Pixel 8", Flows: []Flow{
		{Name: "Login", Device: "Pixel 7", Status: "SUCCESS"},
		{Name: "Login", Device: "Pixel 8", Status: "ERROR", Error: "nope"},
	}}})
	cs := doc.Suites[0].Cases
	if cs[0].Name != "Login [Pixel 7]" || cs[1].Name != "Login [Pixel 8]" {
		t.Errorf("names = %q, %q; want each case to name its device", cs[0].Name, cs[1].Name)
	}
	if cs[0].ID == cs[1].ID {
		t.Errorf("both cases have id %q; want them to differ", cs[0].ID)
	}
	if cs[0].Classname != "Login" {
		t.Errorf("classname = %q, want Login", cs[0].Classname)
	}
}

func TestIssue498SplitRunNamesUnchanged(t *testing.T) {
	_, doc := junit(t, []Suite{{Name: "s", Device: "A, B", Flows: []Flow{
		{Name: "Login", Device: "A", Status: "SUCCESS"},
		{Name: "Logout", Device: "B", Status: "SUCCESS"},
		{Name: "Login", Status: "SKIPPED"},
	}}})
	cs := doc.Suites[0].Cases
	got := []string{cs[0].ID, cs[0].Name, cs[1].ID, cs[1].Name, cs[2].ID, cs[2].Name}
	want := []string{"Login", "Login", "Logout", "Logout", "Login", "Login"}
	if !slices.Equal(got, want) {
		t.Errorf("ids/names = %q, want %q unchanged without a collision", got, want)
	}
}
