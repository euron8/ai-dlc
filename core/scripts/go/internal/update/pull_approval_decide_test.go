package update

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// pullTestEntry is an entry as the capture hook writes it.
func pullTestEntry(minute, command, session, body string) string {
	return record.DecHistFormat(record.DecHistEntry{
		Heading: "2026-12-26T10:" + minute + ":00Z -- " + command,
		Before:  []string{"- Session: " + session},
		Body:    body,
	})
}

func TestPullApprovalHistory(t *testing.T) {
	basetest.Beside(t)
	const u, ty = "/ai-dlc-update", "(typed)"
	on := pullTestEntry("01", ty, "other", "ai-dlc-update merges pre-approved")
	off := func(m string) string { return pullTestEntry(m, ty, "other", "ai-dlc-update merges not pre-approved") }
	ask := func(m, body string) string { return pullTestEntry(m, u, "s1", body) }

	const (
		standing = "MERGE-PREAPPROVED form=standing source=2026-12-26T10:"
		pull     = "MERGE-PREAPPROVED form=pull source=2026-12-26T10:02:00Z -- /ai-dlc-update"
		notNew   = "MERGE-NOT-PREAPPROVED no standing approval, and this session's newest entry does not approve"
		noEntry  = "MERGE-NOT-PREAPPROVED no standing approval, and this session typed no"
		withdrew = "MERGE-NOT-PREAPPROVED the operator withdrew it"
		ended    = "MERGE-NOT-PREAPPROVED the entry was not bound to a release before this session's next message"
	)
	for _, c := range []struct {
		name, history, session string
		exit                   int
		want                   string // the line's start
	}{
		{"nothing", "", "s1", 1, noEntry},
		{"standing, typed", on, "s1", 0, standing + "01"},
		{"standing, the command", pullTestEntry("01", u, "other", "merges pre-approved"), "s1", 0, standing + "01"},
		{"standing text with the wrong prefix", pullTestEntry("01", u, "other", "ai-dlc-update merges pre-approved"), "s1", 1, noEntry},
		{"standing text inside more", pullTestEntry("01", ty, "other", "ai-dlc-update merges pre-approved please"), "s1", 1, noEntry},
		{"another command", pullTestEntry("01", "/ai-dlc", "s1", "merges pre-approved"), "s1", 1, noEntry},
		{"a heading of more words", pullTestEntry("01", u+" x", "s1", "merges pre-approved"), "s1", 1, noEntry},
		{"a heading without the dashes", strings.Replace(on, " -- ", " - ", 1), "s1", 1, noEntry},
		{"withdrawn", on + off("02"), "s1", 1, withdrew},
		{"given again", off("01") + pullTestEntry("02", u, "o", "merges pre-approved"), "s1", 0, standing + "02"},
		{"an older withdrawal further down", pullTestEntry("03", u, "o", "merges pre-approved") + off("02"), "s1", 0, standing + "03"},
		{"the same second, the later line wins", pullTestEntry("01", u, "o", "merges pre-approved") + off("01"), "s1", 1, withdrew},
		{"the same second by its first 19 bytes", strings.Replace(pullTestEntry("01", u, "o", "merges pre-approved"), ":00Z", ":00.9Z", 1) + strings.Replace(off("01"), ":00Z", ":00.1Z", 1), "s1", 1, withdrew},
		{"pull", ask("02", "merges-approved"), "s1", 0, pull},
		{"pull with a ref", ask("02", "v1.2 merges-approved\n"), "s1", 0, pull},
		{"pull with apply", ask("02", "main apply merges-approved\r\n"), "s1", 0, pull},
		{"a third word that is not apply", ask("02", "main push merges-approved"), "s1", 1, notNew},
		{"four words", ask("02", "a apply b merges-approved"), "s1", 1, notNew},
		{"an option", ask("02", "--x merges-approved"), "s1", 1, notNew},
		{"dry-run", ask("02", "dry-run merges-approved"), "s1", 1, notNew},
		{"not", ask("02", "not merges-approved"), "s1", 1, notNew},
		{"a full stop", ask("02", "merges-approved."), "s1", 1, notNew},
		{"a vertical tab", ask("02", "merges-approved\v"), "s1", 1, notNew},
		{"a no-break space", ask("02", "main\u00a0merges-approved"), "s1", 1, notNew},
		{"a wide space", ask("02", "main\u3000merges-approved"), "s1", 1, notNew},
		{"a byte-order mark", ask("02", "\ufeffmerges-approved"), "s1", 1, notNew},
		{"a byte that is not UTF-8", ask("02", "merges-approved\xff"), "s1", 1, notNew},
		{"a tab between", ask("02", "main\tmerges-approved"), "s1", 0, pull},
		{"two lines", ask("02", "main\nmerges-approved"), "s1", 1, notNew},
		{"untangle", ask("02", "untangle merges-approved"), "s1", 1, "MERGE-NOT-PREAPPROVED an untangle run"},
		{"untangle before standing", on + ask("02", "main\runtangle"), "s1", 1, "MERGE-NOT-PREAPPROVED an untangle run"},
		{"another session", pullTestEntry("02", u, "s2", "merges-approved"), "s1", 1, noEntry},
		{"no session", ask("02", "merges-approved"), "", 1, "MERGE-NOT-PREAPPROVED no standing approval, and no session id"},
		{"an entry without a session", pullTestEntry("02", u, "", "merges-approved"), "", 1, "MERGE-NOT-PREAPPROVED no standing approval, and no session id"},
		{"the newest entry does not", ask("02", "merges-approved") + ask("03", "main"), "s1", 1, notNew},
		{"withdrawal after the pull", ask("02", "merges-approved") + off("03"), "s1", 1, withdrew},
		{"withdrawal before the pull", off("01") + ask("02", "merges-approved"), "s1", 0, pull},
		{"withdrawal, same second, later", ask("02", "merges-approved") + off("02"), "s1", 1, withdrew},
		{"withdrawal, same second, earlier", off("02") + ask("02", "merges-approved"), "s1", 0, pull},
		{"prose after the pull", ask("02", "merges-approved") + pullTestEntry("03", ty, "s1", "wait") + pullTestEntry("04", ty, "s2", "x"), "s1", 1, ended + " (2026-12-26T10:02:00Z -- /ai-dlc-update, then 2026-12-26T10:03:00Z -- (typed))"},
		{"prose after the pull, same second", ask("02", "merges-approved") + pullTestEntry("02", ty, "s1", "wait"), "s1", 1, ended},
		{"prose after the pull, the clock stepped back", ask("02", "merges-approved") + pullTestEntry("01", ty, "s1", "wait"), "s1", 1, ended},
		{"another command after the pull", ask("02", "merges-approved") + pullTestEntry("03", "/ai-dlc", "s1", "resume"), "s1", 1, ended},
		{"a heading of more words after the pull", ask("02", "merges-approved") + pullTestEntry("03", u+" x", "s1", "y"), "s1", 1, ended},
		{"prose before the pull", pullTestEntry("01", ty, "s1", "wait") + ask("02", "merges-approved"), "s1", 0, pull},
		{"prose of another session after the pull", ask("02", "merges-approved") + pullTestEntry("03", ty, "s2", "wait"), "s1", 0, pull},
		{"an approval after an ended one", ask("00", "merges-approved") + pullTestEntry("01", ty, "s1", "wait") + ask("02", "merges-approved"), "s1", 0, pull},
		{"the last entry in the file is the newest", ask("05", "main") + ask("02", "merges-approved"), "s1", 0, pull},
		{"an orphan with a later time", ask("05", "merges-approved") + ask("02", "main"), "s1", 1, notNew},
		{"a malformed entry after", on + strings.Replace(off("02"), "- Bytes: ", "- Bytes: 9", 1), "s1", 2, "MERGE-NOT-PREAPPROVED " + pullRequestsRel + " holds a malformed entry"},
		{"no count", on + "## 2026-12-26T10:02:00Z -- (typed)\n\n```text\nx\n```\n", "s1", 2, "MERGE-NOT-PREAPPROVED " + pullRequestsRel + " holds a malformed entry"},
	} {
		list := record.DecHistParse([]byte(c.history), nil, false)
		a := pullApprovalDecide(pullApprovalScan(list.Entries, c.session), c.session, "", func(string) (pullApprovalRows, error) { return pullApprovalRows{}, nil })
		if a.Exit != c.exit || !strings.HasPrefix(a.line(), c.want) || a.preapproved() != (c.exit == 0) {
			t.Errorf("%s: %d %q", c.name, a.Exit, a.line())
		}
	}

	// A quoted entry is not the words of the entry that quotes it.
	quote := ask("01", "main")
	body := "merges not pre-approved\n" + strings.TrimSuffix(quote, "\n\n")
	list := record.DecHistParse([]byte(on+quote+pullTestEntry("03", u, "o", body)), nil, false)
	if r := pullApprovalScan(list.Entries, "s1"); r.Standing != "off" {
		t.Errorf("a withdrawal with a quoted entry below it: %+v", r)
	}
}

func TestPullApprovalBound(t *testing.T) {
	basetest.Beside(t)
	other := strings.Repeat("f", 40)
	r := pullApprovalRead{Entry: "h", Word: "approved"}
	later := pullApprovalRead{Entry: "h", Word: "approved", Later: "n"}
	for _, c := range []struct {
		name    string
		read    pullApprovalRead
		theirs  string
		rows    pullApprovalRows
		err     error
		exit    int
		unbound bool
	}{
		{"bound to it", r, pullTestSha, pullApprovalRows{Common: pullTestSha}, nil, 0, false},
		{"bound to another", r, other, pullApprovalRows{Common: pullTestSha}, nil, 1, false},
		{"bound, none asked", r, "", pullApprovalRows{Common: pullTestSha}, nil, 1, false},
		{"bound, a later message", later, pullTestSha, pullApprovalRows{Common: pullTestSha, Bare: "t"}, nil, 0, false},
		{"bound in the worktree's own file", later, pullTestSha, pullApprovalRows{Own: pullTestSha}, nil, 0, true},
		{"bound to another in the worktree's own file", r, other, pullApprovalRows{Own: pullTestSha}, nil, 1, false},
		{"the files differ, asked for the shared one's", r, pullTestSha, pullApprovalRows{Common: pullTestSha, Own: other}, nil, 1, false},
		{"the files differ, asked for the own one's", r, other, pullApprovalRows{Common: pullTestSha, Own: other}, nil, 1, false},
		{"unbound", r, "", pullApprovalRows{}, nil, 0, true},
		{"unbound, a later message", later, pullTestSha, pullApprovalRows{}, nil, 1, false},
		{"unbound, a later bare command", r, pullTestSha, pullApprovalRows{Bare: "t"}, nil, 1, false},
		{"not told", r, pullTestSha, pullApprovalRows{}, errors.New("x"), 2, false},
	} {
		a := pullApprovalDecide(c.read, "s1", c.theirs, func(string) (pullApprovalRows, error) { return c.rows, c.err })
		if a.Exit != c.exit || a.Unbound != c.unbound {
			t.Errorf("%s: %+v %q", c.name, a, a.line())
		}
	}
	for _, c := range []struct {
		name, text, want string
		ok               bool
	}{
		{"empty", "", "", true},
		{"the first row", "g\t" + other + "\nh\t" + pullTestSha + "\nh\t" + other + "\n", pullTestSha, true},
		{"another heading", "hh\t" + pullTestSha + "\n", "", true},
		{"no theirs", "h\t\n", "", false},
		{"no tab", "h\n", "", false},
		{"three fields", "h\t" + pullTestSha + "\tx\n", "", false},
		{"a short id", "h\tabc\n", "", false},
		{"cut short", "h\t" + pullTestSha, "", false},
		{"a NUL", "h\x00\t" + pullTestSha + "\n", "", false},
	} {
		got, err := pullApprovalBound([]byte(c.text), "h")
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
}
