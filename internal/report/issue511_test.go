package report

import (
	"path/filepath"
	"strings"
	"testing"
)

func videoSrc(t *testing.T, dir, video string) string {
	t.Helper()
	f := Flow{Name: "Login", Status: "SUCCESS", Videos: []string{video}}
	out := string(HTMLIn([]Suite{{Name: "s", Flows: []Flow{f}}}, false, dir))
	i := strings.Index(out, `<video src="`)
	if i < 0 {
		t.Fatal("no video element")
	}
	rest := out[i+len(`<video src="`):]
	return rest[:strings.Index(rest, `"`)]
}

func TestIssue511VideoLinkWithHashIsEncoded(t *testing.T) {
	dir := t.TempDir()
	src := videoSrc(t, dir, filepath.Join(dir, "Login", "startRecording", "take #2.mp4"))
	if want := "Login/startRecording/take%20%232.mp4"; src != want {
		t.Errorf("src = %q, want %q", src, want)
	}
}

func TestIssue511VideoLinkOutsideReportDirIsEncodedFileURL(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(filepath.Dir(dir), "elsewhere", "take #2.mp4")
	src := videoSrc(t, dir, video)
	encoded := strings.NewReplacer(" ", "%20", "#", "%23").Replace(filepath.ToSlash(video))
	if want := "file://" + encoded; src != want {
		t.Errorf("src = %q, want %q", src, want)
	}
}
