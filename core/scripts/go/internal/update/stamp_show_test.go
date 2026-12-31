package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The stamp of a branch is read from its commit, whatever the project's files say.
func TestStampShow(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.WorldToChange(t, basetest.OnlyThisTest)
	var h ledgerTestHistory
	for _, b := range [][]string{
		{"whole", StampRel, "version: 1.2.3\ncommit: abc1234\nskill_version: 1.3.0\nskill_commit: def5678\ninstalled_at: then\n"},
		{"legacy", StampRel, "1.2.3 @ abc1234\n"},
		{"twice", StampRel, "commit: abc1234\ncommit: def5678\n"},
		{"raw", StampRel, "commit: abc1234\n\x00"},
		{"directory", StampRel + "/x", "commit: abc1234\n"},
		{"none", "other.txt", "text\n"},
	} {
		h.commit(b[0], "", "", b[0], b[1:]...)
	}
	h.write(t, w, w.Root)
	put(t, w.Root, StampRel, "version: 9.9.9\ncommit: 9999999\n")
	for _, c := range []struct {
		args     []string
		exit     int
		out, err string
	}{
		{[]string{"whole"}, 0, "version: 1.2.3\ncommit: abc1234\nskill_version: 1.3.0\nskill_commit: def5678\n", ""},
		{[]string{"legacy"}, 0, "version: 1.2.3\ncommit: abc1234\n", ""},
		{[]string{"none"}, 1, "", "none holds no " + StampRel},
		{[]string{"twice"}, 2, "", "gives commit twice"},
		{[]string{"raw"}, 2, "", "not text"},
		{[]string{"directory"}, 2, "", "could not be read"},
		{[]string{"no-such-branch"}, 2, "", "names no commit"},
		{[]string{"--all"}, 2, "", "takes one"},
		{nil, 2, "", "takes one"},
	} {
		out, said := len(ctl.Stdout()), len(ctl.Stderr())
		r := stampShowRun(w, c.args)
		if r.Exit != c.exit || ctl.Stdout()[out:] != c.out || !strings.Contains(ctl.Stderr()[said:], c.err) {
			t.Errorf("%q: exit %d\n%s%s", c.args, r.Exit, ctl.Stdout()[out:], ctl.Stderr()[said:])
		}
	}
}
