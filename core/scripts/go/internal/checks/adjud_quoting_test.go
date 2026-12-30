package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// adjudQuoted is a gate whose one failed check has its SUPPRESSED entries in the escalation file of another project,
// whose requests history holds theirs, while the operator's one message is message.
type adjudQuoted struct {
	adjudTree
	other, path, dir string
}

func newAdjudQuoted(t *testing.T, theirs, message string, entries int) adjudQuoted {
	t.Helper()
	a := newAdjudTree(t)
	other, pending := escQuoteProject(t, theirs)
	text := ""
	for i := range entries {
		text += adjudEntry([]string{"S4 five", "S4 five again"}[i], "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`)
	}
	escTestPut(t, pending, text)
	a.put(suppressLedger, "")
	a.c.SetEnv(adjudEscalationsEnv, pending)
	return adjudQuoted{a, other, a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5"))),
		a.operator("2030-01-02T02:00:05Z", message)}
}

// adjudQuotedUnknown opens the line that says one SUPPRESSED entry in force could not be checked. Each such entry is
// also asked about as a waiver, in a line of its own.
const adjudQuotedUnknown = "UNVERIFIABLE: the in-force SUPPRESSED entry "

func (q adjudQuoted) judge() base.Result {
	q.t.Helper()
	return q.run("verdict", "planning", q.path, "--transcript-dir", q.dir)
}

// Words that stand only in an entry recorded by the project of the escalation file, and pasted into a message, lift no
// failed check.
func TestAdjudQuotedByTheFilesProject(t *testing.T) {
	recorded := escQuoteRecorded(adjudQuote)
	for _, c := range []struct {
		name, theirs, message string
		exit                  int
		outcome, reason       string
	}{
		{"a paste the other project recorded", recorded, recorded, 1, "blocked", adjudUnverifiedCite},
		{"the same words typed outside that paste", recorded, adjudQuote + "\n" + recorded, 0, "pass-suppressed", ""},
		{"a paste nobody recorded", "", recorded, 0, "pass-suppressed", ""},
	} {
		q := newAdjudQuoted(t, c.theirs, c.message, 1)
		r := q.judge()
		if r.Exit != c.exit || r.Values["outcome"] != c.outcome || r.Values["blocking_reason"] != c.reason {
			t.Errorf("%s: %+v\n%s", c.name, r, r.PrintedErr)
		}
	}
}

// A history of that project that cannot be read, and a project that cannot be looked for, are no answer for any entry
// that waits on the transcripts. Neither is replaced by a look at the root's history alone.
func TestAdjudQuotedByTheFilesProjectUnknown(t *testing.T) {
	recorded := escQuoteRecorded(adjudQuote)

	q := newAdjudQuoted(t, "", recorded, 2)
	if err := os.MkdirAll(filepath.Join(q.other, record.OutputName, record.HistoryRequestsName), 0o755); err != nil {
		t.Fatal(err)
	}
	r := q.judge()
	if r.Exit != 1 || r.Values["outcome"] != "blocked" || r.Values["blocking_reason"] != adjudVerifierError ||
		strings.Count(string(r.PrintedErr), adjudQuotedUnknown) != 2 {
		t.Errorf("an unreadable history: %+v\n%s", r, r.PrintedErr)
	}

	// The operator's own words, which a look at the root alone would find.
	q = newAdjudQuoted(t, "", adjudQuote, 2)
	q.w.FS = base.FSOver(escQuoteBlind{q.w.FS, filepath.Join(q.other, record.OutputName)}, q.w.FS)
	r = q.judge()
	if r.Exit != 1 || r.Values["outcome"] != "blocked" || r.Values["blocking_reason"] != adjudVerifierError ||
		strings.Count(string(r.PrintedErr), adjudQuotedUnknown) != 2 || !strings.Contains(string(r.PrintedErr), "cannot be found") {
		t.Errorf("a project that cannot be looked for: %+v\n%s", r, r.PrintedErr)
	}
}
