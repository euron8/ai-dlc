package base

import (
	"strings"
	"testing"
	"time"
)

const (
	oddName  = "a\nPASS: forged"
	oddShown = `"a\nPASS: forged"`
)

// The rows of the paths verbs hold a file's name on one line.
func TestPathRowsStayOnOneLine(t *testing.T) {
	at := time.Unix(1893553445, 0)
	if got, want := mtimeLine(oddName, at, true), oddShown+"\t1893553445\t2030-01-02T03:04:05Z"; got != want {
		t.Errorf("a time: %q, want %q", got, want)
	}
	if got, want := mtimeLine(oddName, at, false), oddShown+"\tMISSING"; got != want {
		t.Errorf("no time: %q, want %q", got, want)
	}
	var b strings.Builder
	auditPrintPaths(&b, []string{oddName, "plain name.md"})
	auditPrintOffenders(&b, []auditOffender{{Commit: "c1", Path: oddName, Subject: "s"}})
	auditPrintAcquitted(&b, []auditAcquit{{Offender: auditOffender{Commit: "c1", Path: oddName}, Reconcile: "c2"}})
	want := "  " + oddShown + "\n  plain name.md\n  c1 " + oddShown + " :: s\n  c1 " + oddShown + " == reconcile c2\n"
	if b.String() != want {
		t.Errorf("the core audit's rows:\n%s\nwant\n%s", b.String(), want)
	}
}
