package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The verb asks the steering check for the kind on the recommended line and for the pass anywhere in the message, and for
// both beside an act that cannot be undone.
func TestDecReviewRelease(t *testing.T) {
	release := []string{"--release", DecReleaseReview, "CHANGE_APPROACH", "in/x-adversarial-p2.md"}
	x := newDec(t)
	x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
	if r, out := x.verify(release...); r.Exit != 0 || len(x.calls) != 1 {
		t.Fatalf("exit %d, %d calls\n%s", r.Exit, len(x.calls), out)
	}
	if a := x.calls[0]; !decHas(a, "--binds", "x-adversarial-p2.md") || decCount(a, "--binds") != 1 ||
		!decHas(a, "--binds-badged", "CHANGE_APPROACH") || decCount(a, "--binds-badged") != 1 {
		t.Errorf("asked: %q", a)
	}
	x = newDec(t)
	x.seed([]string{"**Irreversible act:** `git rm -- x`", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH git rm -- x"})
	if r, out := x.verify(release...); r.Exit != 0 {
		t.Fatalf("exit %d\n%s", r.Exit, out)
	}
	if a := x.calls[0]; !decHas(a, "--binds", "x-adversarial-p2.md") || !decHas(a, "--binds", "git rm -- x") || decCount(a, "--binds") != 2 {
		t.Errorf("asked beside an act: %q", a)
	}
}

// Decisions filed before a review's release was a form of this verb: each has a way on.
func TestDecReviewOlder(t *testing.T) {
	proceed := func(x *dw) (base.Result, string) {
		r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", DecReleaseReview, "CHANGE_APPROACH", "x-adversarial-p2.md")
		return r, out
	}
	x := newDec(t)
	x.seed(nil)
	const filed = "**Filed at step:** requirements.md\n"
	x.put(x.pending, strings.Replace(x.get(x.pending), filed, "", 1))
	if r, out := proceed(x); r.Exit != 1 || !strings.HasPrefix(out, "TIMED-INCOMPLETE ") || !strings.Contains(out, "**Filed at step:**") || strings.Contains(x.get(x.pending), "**Proceeded:**") {
		t.Errorf("no step: exit %d\n%s", r.Exit, out)
	}
	x.seed(nil)
	if r, out := proceed(x); r.Exit != 0 || !strings.Contains(x.get(x.pending), "**Proceeded:** ") {
		t.Errorf("the step added: exit %d\n%s", r.Exit, out)
	}
	x = newDec(t)
	x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
	before := x.get(x.pending)
	if r, out := proceed(x); r.Exit != 1 || !strings.HasPrefix(out, "TIMED-SPENT ") || x.get(x.pending) != before {
		t.Errorf("proceeded by hand: exit %d\n%s", r.Exit, out)
	}
}

func TestDecReviewUse(t *testing.T) {
	entry := func(id string) string {
		return decEntryText("## Story 4 resolved", "**Status:** RESOLVED", "**Timed decision:** "+id)
	}
	auth := func(x *dw) string { return filepath.Join(OutputPath(x.w, decAuthDir), "g.authorization.md") }
	for _, c := range []struct {
		name, want string
		extra      []string
		others     []string
		set        func(x *dw)
	}{
		{"nothing names it", "", []string{"**Proceeded:** 2030-01-02T03:01:00Z"}, nil, nil},
		{"unbound", "**Unbound:**", []string{"**Unbound:** no program reads this decision"}, nil, nil},
		{"an entry", "entry ", nil, []string{entry("DP-7-1")}, nil},
		{"an entry of another decision", "", nil, []string{entry("DP-7-12")}, nil},
		{"an authorization file", "g.authorization.md", nil, nil, func(x *dw) { x.put(auth(x), "timed_decision: DP-7-1\n") }},
		{"the scope confirmation", "scope_confirmed_cite", nil, nil, func(x *dw) { x.put(SnapshotPath(x.w), "- **scope_confirmed_cite**: `DP-7-1`\n") }},
	} {
		x := newDec(t)
		x.seed(c.extra, c.others...)
		if c.set != nil {
			c.set(x)
		}
		got, err := DecReviewUse(x.w, "DP-7-1")
		if err != nil || (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	x := newDec(t)
	x.seed(nil)
	if err := os.MkdirAll(auth(x), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := DecReviewUse(x.w, "DP-7-1"); err == nil {
		t.Errorf("an authorization file that cannot be read: %q", got)
	}
}

func TestDecReviewAnswered(t *testing.T) {
	const act = "2030-01-02T03:01:00.500Z"
	x := newDec(t)
	if got, err := DecReviewAnswered(x.w, "DP-7-1", act); got != nil || err != nil {
		t.Errorf("no history: %q %v", got, err)
	}
	answer := func(at, id string) string {
		return DecHistFormat(DecHistEntry{Heading: at + " -- AskUserQuestion", Before: []string{"- Session: s", "- Question (lead-authored, NOT covered by the hash): " + id + ": which way?"}, Body: "B"})
	}
	for _, c := range []struct{ name, text, want string }{
		{"after", answer("2030-01-02T03:01:01Z", "DP-7-1"), "2030-01-02T03:01:01Z"},
		{"in the same second", answer("2030-01-02T03:01:00Z", "DP-7-1"), ""},
		{"another decision", answer("2030-01-02T03:05:00Z", "DP-7-12"), ""},
		{"the first of two", answer("2030-01-02T03:09:00Z", "DP-7-1") + answer("2030-01-02T03:05:00Z", "DP-7-1"), "2030-01-02T03:05:00Z"},
	} {
		x.put(HistoryAnswersPath(x.w), c.text)
		got, err := DecReviewAnswered(x.w, "DP-7-1", act)
		if (len(got) > 0) != (c.want != "") || err != nil || len(got) > 0 && got[0] != (DecPicked{c.want, "B"}) {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	os.Remove(HistoryAnswersPath(x.w))
	if err := os.MkdirAll(HistoryAnswersPath(x.w), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := DecReviewAnswered(x.w, "DP-7-1", act); err == nil {
		t.Errorf("a history that cannot be read: %q", got)
	}
}
