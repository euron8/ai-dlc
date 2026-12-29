package round

import (
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
)

func TestWaitProgressUp(t *testing.T) {
	for path, want := range map[string]string{"/a/b/c": "/a/b/c /a/b /a /", "/a/": "/a /", "/": "/"} {
		if got := strings.Join(waitProgressUp(path), " "); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

func TestWaitProgressSkipped(t *testing.T) {
	for name, want := range map[string]bool{
		".git": true, waitBeatsName: true, ".beat-inflight": true, "..beat-inflight.ai-dlc-tmp123": true, "..beat-inflight.ai-dlc-tmp": false,
		".gitignore": false, "git": false, ".wait-beat": false, "beat-inflight": false, ".beat-inflight.ai-dlc-tmp123": false, "": false, record.OutputName: false,
	} {
		if waitProgressSkipped(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
	for path, want := range map[string]string{"a/.git": ".git", "a/.git//": ".git", ".git": ".git", "/": "", "a": "a"} {
		if got := waitProgressLast(path); got != want {
			t.Errorf("the last name of %q is %q", path, got)
		}
	}
}

func TestWaitProgressNewer(t *testing.T) {
	at := time.Unix(1000, 5)
	if waitProgressNewer(at, at) || waitProgressNewer(at.Add(-1), at) || !waitProgressNewer(at.Add(1), at) {
		t.Error("a file is newer than the mark by any time at all, and never when the times are one")
	}
}
