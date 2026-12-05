package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func videoSrcIn(t *testing.T, root, video, page string) string {
	t.Helper()
	r := New()
	now := time.Now()
	r.Video("", video, now, now.Add(time.Second))
	r.Finish(Meta{Flow: "F", Status: "passed"})
	out := filepath.Join(root, page)
	if err := r.WriteFile(out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "<video ")
	if i < 0 {
		t.Fatal("no video element")
	}
	tag := s[i : i+strings.Index(s[i:], ">")+1]
	j := strings.Index(tag, `src="`)
	if j < 0 {
		t.Fatalf("no src in %s", tag)
	}
	return tag[j+5 : j+5+strings.Index(tag[j+5:], `"`)]
}

func TestIssue511VideoOutsideTimelineDirKeepsItsLink(t *testing.T) {
	root := t.TempDir()
	video := filepath.Join(root, "videos", "flow.mp4")
	src := videoSrcIn(t, root, video, filepath.Join("debug", "timeline.html"))
	if want := "file://" + filepath.ToSlash(video); src != want {
		t.Errorf("src = %q, want %q", src, want)
	}
}

func TestIssue511VideoNameWithHashIsEncoded(t *testing.T) {
	root := t.TempDir()
	src := videoSrcIn(t, root, filepath.Join(root, "startRecording", "take #2.mp4"), "timeline.html")
	if want := "startRecording/take%20%232.mp4"; src != want {
		t.Errorf("src = %q, want %q", src, want)
	}
}

func TestIssue511VideoNameWithColonStaysRelative(t *testing.T) {
	root := t.TempDir()
	src := videoSrcIn(t, root, filepath.Join(root, "login:step.mp4"), "timeline.html")
	if want := "./login:step.mp4"; src != want {
		t.Errorf("src = %q, want %q", src, want)
	}
}
