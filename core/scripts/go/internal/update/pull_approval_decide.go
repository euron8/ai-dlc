package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Whether the operator pre-approved the merge of this pull's update PR, read from the typed requests history.
// An entry counts by its command and its whole trimmed body, never by a phrase inside it. Standing: the newest
// entry of any session that is one of the two fixed texts. Pull: this session's newest `/ai-dlc-update` entry is
// `[<ref>] [apply] merges-approved` with no newer withdrawal. Untangle is never covered. The pull form is for one release:
// the first that is looked up after it. What its session types before that ends it.

const (
	pullRequestsRel = "_bmad-output/" + record.HistoryRequestsName
	pullAnswersRel  = "_bmad-output/" + record.HistoryAnswersName

	pullApprovalStanding = "standing"
	pullApprovalPull     = "pull"

	// The bytes that end a word of a body, and that its ends are trimmed of.
	pullBodySpaces = " \t\r\n"
)

// pullApprovalAnswer is the answer. Exit 0 pre-approved, 1 not, 2 could not tell; only Exit 0 with a Form is a
// yes. Form and Source (the entry's heading) are set on a yes, Reason on anything else.
type pullApprovalAnswer struct {
	Exit   int
	Form   string
	Source string
	Reason string
	// Unbound is set on a yes of the pull form whose entry has no row in the file that the worktrees share.
	Unbound bool
}

func (a pullApprovalAnswer) preapproved() bool { return a.Exit == 0 && a.Form != "" }

// line is the one line the verb prints.
func (a pullApprovalAnswer) line() string {
	if a.preapproved() {
		return "MERGE-PREAPPROVED form=" + a.Form + " source=" + a.Source
	}
	// A reason may carry a path or a heading, and the answer stays one line.
	return "MERGE-NOT-PREAPPROVED " + base.ShownName(strings.NewReplacer("\n", " ", "\r", " ").Replace(a.Reason))
}

func pullApprovalNo(reason string) pullApprovalAnswer {
	return pullApprovalAnswer{Exit: 1, Reason: reason}
}

func pullApprovalUnknown(reason string) pullApprovalAnswer {
	return pullApprovalAnswer{Exit: 2, Reason: reason}
}

// pullApprovalRead is what the history holds that bears on the question.
type pullApprovalRead struct {
	Malformed string // the heading of the first malformed entry: a withdrawal may be lost in it
	Standing  string // "on", "off" or ""
	Stood     string // the heading that says so
	Entry     string // the heading of this session's newest update entry, or ""
	Later     string // the heading of the first entry of this session that stands below it, or ""
	Word      string // what that entry says: "approved", "untangle", "none", "withdrawn", or "" with no entry
}

// pullApprovalScan takes this session's newest update entry by its place in the file, as what was typed after it, and the
// standing texts, of any session, by their times.
func pullApprovalScan(entries []record.DecHistEntry, session string) pullApprovalRead {
	var r pullApprovalRead
	var st, pt string
	var seq, sn, pn int
	for _, e := range entries {
		if e.Malformed {
			return pullApprovalRead{Malformed: e.Heading}
		}
		h := base.FieldsAwk(e.Heading)
		mine := session != "" && pullEntrySession(e) == session
		if mine && r.Entry != "" && r.Later == "" {
			r.Later = e.Heading
		}
		if len(h) != 3 || h[1] != "--" || (h[2] != "(typed)" && h[2] != "/ai-dlc-update") {
			continue
		}
		ts, typed := h[0], h[2] == "(typed)"
		if len(ts) > 19 {
			ts = ts[:19]
		}
		seq++
		body := pullOwnBody(e)
		p := ""
		if typed {
			p = "ai-dlc-update "
		}
		if (body == p+"merges pre-approved" || body == p+"merges not pre-approved") && ts >= st {
			st, sn, r.Stood = ts, seq, e.Heading
			r.Standing = "off"
			if body == p+"merges pre-approved" {
				r.Standing = "on"
			}
		}
		if !typed && mine {
			pt, pn, r.Entry, r.Later, r.Word = ts, seq, e.Heading, "", pullApprovalWord(body)
		}
	}
	if r.Word == "approved" && r.Standing == "off" && (st > pt || (st == pt && sn > pn)) {
		r.Word = "withdrawn"
	}
	return r
}

// pullOwnBody is the operator's own words of an entry: the lines of a quoted earlier entry are left out.
func pullOwnBody(e record.DecHistEntry) string {
	var own []string
	for _, l := range e.Lines {
		if !l.Quoted {
			own = append(own, l.Text)
		}
	}
	return strings.Trim(strings.Join(own, "\n"), pullBodySpaces)
}

func pullEntrySession(e record.DecHistEntry) string {
	for _, l := range e.Fields {
		if strings.HasPrefix(l, "- Session: ") {
			if f := base.FieldsAwk(l); len(f) > 2 {
				return f[2]
			}
		}
	}
	return ""
}

// pullApprovalWord reads the body of an update entry, trimmed.
func pullApprovalWord(body string) string {
	// A carriage return ends a word here as a blank does.
	a := base.FieldsAwk(strings.ReplaceAll(body, "\r", " "))
	for _, w := range a {
		if w == "untangle" {
			return "untangle"
		}
	}
	n := len(a)
	if strings.Contains(body, "\n") || n == 0 || a[n-1] != "merges-approved" {
		return "none"
	}
	if n == 1 || ((n == 2 || (n == 3 && a[1] == "apply")) && !strings.HasPrefix(a[0], "-") && a[0] != "dry-run" && a[0] != "not") {
		return "approved"
	}
	return "none"
}

// pullApprovalRows is what the records hold of the pull entry: the theirs that its first row names in the file the
// repository's worktrees share and in this worktree's own, and the session's first bare command since the entry. Bare is
// looked up for an unbound entry alone.
type pullApprovalRows struct{ Common, Own, Bare string }

// pullApprovalEnded is what ended an unbound approval, "" for nothing: whatever its session typed after it. A bound one
// is ended by nothing, since it covers its own theirs alone.
func pullApprovalEnded(r pullApprovalRead, rows pullApprovalRows) string {
	switch {
	case rows.Common != "" || rows.Own != "":
		return ""
	case r.Later != "":
		return r.Later
	case rows.Bare != "":
		return rows.Bare + " -- /ai-dlc-update, with no word after it"
	}
	return ""
}

// pullApprovalDecide is the answer from what was read. look is asked only when the pull form would answer yes.
func pullApprovalDecide(r pullApprovalRead, session, theirs string, look func(heading string) (pullApprovalRows, error)) pullApprovalAnswer {
	switch {
	case r.Malformed != "":
		return pullApprovalUnknown(pullRequestsRel + " holds a malformed entry (" + r.Malformed + ")")
	case r.Word == "untangle":
		return pullApprovalNo("an untangle run is never covered (" + r.Entry + ")")
	case r.Standing == "on":
		return pullApprovalAnswer{Form: pullApprovalStanding, Source: r.Stood}
	case r.Word == "approved":
		rows, err := look(r.Entry)
		if err != nil {
			return pullApprovalUnknown(err.Error())
		}
		for _, bt := range []string{rows.Common, rows.Own} {
			if bt != "" && bt != theirs {
				return pullApprovalNo("the entry approved another pull (" + r.Entry + ", theirs " + bt + ")")
			}
		}
		if by := pullApprovalEnded(r, rows); by != "" {
			return pullApprovalNo("the entry was not bound to a release before this session's next message (" + r.Entry + ", then " + by + ")")
		}
		return pullApprovalAnswer{Form: pullApprovalPull, Source: r.Entry, Unbound: rows.Common == ""}
	case r.Standing == "off":
		return pullApprovalNo("the operator withdrew it (" + r.Stood + ")")
	case session == "":
		return pullApprovalNo("no standing approval, and no session id to find this pull's entry by")
	case r.Entry != "":
		return pullApprovalNo("no standing approval, and this session's newest entry does not approve (" + r.Entry + ")")
	}
	return pullApprovalNo("no standing approval, and this session typed no /ai-dlc-update entry")
}

// pullApprovalBound reads the `<entry heading><TAB><theirs>` rows of merge-approvals: the first row of the heading,
// or "" with none. A later one was written beside it and binds nothing. Every row must be whole.
func pullApprovalBound(text []byte, heading string) (string, error) {
	s := string(text)
	if s == "" {
		return "", nil
	}
	if strings.IndexByte(s, 0) >= 0 {
		return "", fmt.Errorf("the record holds a NUL byte")
	}
	if !strings.HasSuffix(s, "\n") {
		return "", fmt.Errorf("the record's last line is cut short")
	}
	bound := ""
	for i, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 2 || f[0] == "" || !pullIsID(f[1]) {
			return "", fmt.Errorf("line %d is not an approval row", i+1)
		}
		if bound == "" && f[0] == heading {
			bound = f[1]
		}
	}
	return bound, nil
}
