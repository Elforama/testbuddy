package report

import "testing"

func TestIssue498JUnitCasesNameTheirDevice(t *testing.T) {
	_, doc := junit(t, []Suite{{Name: "s", Device: "Pixel 7, Pixel 8", Flows: []Flow{
		{Name: "Login", Device: "Pixel 7", Status: "SUCCESS"},
		{Name: "Login", Device: "Pixel 8", Status: "ERROR", Error: "nope"},
	}}})
	cs := doc.Suites[0].Cases
	if cs[0].Name != "Login [Pixel 7]" || cs[1].Name != "Login [Pixel 8]" {
		t.Errorf("names = %q, %q; want each case to name its device", cs[0].Name, cs[1].Name)
	}
	if cs[0].Classname != "Login" || cs[0].ID != "Login" {
		t.Errorf("id/classname = %q/%q, want Login/Login", cs[0].ID, cs[0].Classname)
	}
}

func TestIssue498SingleDeviceNamesUnchanged(t *testing.T) {
	_, doc := junit(t, []Suite{{Name: "s", Device: "Pixel 7", Flows: []Flow{
		{Name: "Login", Device: "Pixel 7", Status: "SUCCESS"},
		{Name: "Logout", Device: "Pixel 7", Status: "SUCCESS"},
	}}})
	cs := doc.Suites[0].Cases
	if cs[0].Name != "Login" || cs[1].Name != "Logout" {
		t.Errorf("names = %q, %q; want unchanged on one device", cs[0].Name, cs[1].Name)
	}
}
