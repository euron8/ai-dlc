package update

import (
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullCutFromPick(t *testing.T) {
	basetest.Beside(t)
	const m = "checkout: moving from "
	for _, c := range []struct{ name, reflog, branch, want string }{
		{"one move", m + "main to work\n", "work", "main"},
		{"the oldest of two", m + "late to work\ncommit: x\n" + m + "first to work\n", "work", "first"},
		{"no move", m + "main to other\n", "work", ""},
		{"dots are themselves", m + "main to v1x2\n", "v1.2", ""},
		{"dots", m + "main to v1.2\n", "v1.2", "main"},
		{"a suffix of another branch", m + "main to x/work\n" + m + "main to homework\n", "work", ""},
		{"moving away from it", m + "work to main\n", "work", ""},
		{"not a checkout line", "commit: " + m + "main to work\n", "work", ""},
		{"the two ends share bytes", m + "to work\n", "work", ""},
		{"no source", m + " to work\n", "work", ""},
		{"a line end after the name", m + "main to work\r\n", "work", ""},
		{"nothing", "", "work", ""},
	} {
		got, found := pullCutFromPick([]byte(c.reflog), c.branch)
		if got != c.want || found != (c.want != "") {
			t.Errorf("%s: %q %v, want %q", c.name, got, found, c.want)
		}
	}
}
