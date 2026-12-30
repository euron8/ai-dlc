package record

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// dw is a test World for the decision verbs: an escalation file, a transcript directory named for the
// project, and a stand-in for the steering check.
type dw struct {
	*tw
	pending string
	dir     string     // a transcript directory of this project
	calls   [][]string // the arguments of each call of the steering check
	answer  func(n int, args []string) base.Result
}

const (
	decTestMatch = "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"
	decTestHead  = "## E-1 2030-01-02T02:00:00Z which way"
)

func decSays(exit int, answer string) base.Result {
	return base.Result{Exit: exit, Values: map[string]string{"answer": answer}}
}

func newDec(t *testing.T) *dw {
	t.Helper()
	x := &dw{tw: newWorld(t)}
	x.pending = DecPendingPaths(x.w)[0]
	x.dir = filepath.Join(t.TempDir(), TranscriptSlug(x.w.Root))
	if err := os.MkdirAll(x.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	x.answer = func(int, []string) base.Result { return decSays(0, decTestMatch) }
	basetest.Stub(t, DecSteeringVerb, func(w base.World, args []string) base.Result {
		x.calls = append(x.calls, args)
		return x.answer(len(x.calls), args)
	})
	return x
}

// seed writes the escalation file: one timed decision DP-7-1 with the extra lines, then other entries.
func (x *dw) seed(extra []string, others ...string) {
	x.t.Helper()
	x.put(x.pending, "# Pending\n\n"+decEntryText(decTestHead, decTimed("DP-7-1", extra...)...)+strings.Join(others, ""))
}

func (x *dw) verify(args ...string) (base.Result, string) {
	x.t.Helper()
	r, out, _ := x.run(DecVerifyVerb, append([]string{"DP-7-1", "--dir", x.dir}, args...)...)
	return r, out
}

func decHas(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func decCount(args []string, flag string) int {
	n := 0
	for _, a := range args {
		if a == flag {
			n++
		}
	}
	return n
}

var decHold = []string{"--release", "HOLD", "key"}

func TestDecVerifyReleases(t *testing.T) {
	x := newDec(t)
	x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
	before := x.get(x.pending)
	r, out := x.verify(append(decHold, "--also", "CO-3")...)
	v := r.Values
	if r.Exit != 0 || v["outcome"] != DecReleased || v["token"] != "MATCH" || v["line"] != decTestMatch ||
		v["shown"] != "2030-01-02T02:00:00Z" || v["stated"] != "2030-01-02T03:00:00Z" || v["act"] != "2030-01-02T03:01:00Z" || v["late"] != "" {
		t.Fatalf("exit %d values %v\n%s", r.Exit, v, out)
	}
	if out != decTestMatch+"\n" {
		t.Errorf("printed %q", out)
	}
	if x.get(x.pending) != before {
		t.Error("verify changed the escalation file")
	}
	if len(x.calls) != 1 {
		t.Fatalf("%d calls of the steering check", len(x.calls))
	}
	a := x.calls[0]
	old := "timed-decision" + ".sh proceed DP-7-1"
	if a[0] != "--dir" || a[1] != x.dir || a[2] != "DP-7-1" || !decHas(a, "--since", "2029-12-26T02:00:00Z") ||
		!decHas(a, "--binds-badged", "HOLD key") || !decHas(a, "--binds-badged", "CO-3") || decCount(a, "--binds") != 0 ||
		!decHas(a, "--acted-path", old) || !decHas(a, "--acted-path", "ai-dlc decision proceed DP-7-1") ||
		!decHas(a, "--pending", x.pending) || decCount(a, "--pending") != 1 {
		t.Errorf("the steering check was asked: %q", a)
	}
}

func TestDecVerifyRefusals(t *testing.T) {
	proceeded := "**Proceeded:** 2030-01-02T03:01:00Z"
	second := decEntryText("## E-2 another", decTimed("DP-7-1")...)
	for _, c := range []struct {
		label   string
		extra   []string
		others  []string
		args    []string
		answer  base.Result
		exit    int
		outcome string
		token   string
		calls   int
	}{
		{"no entry is the decision", nil, nil, nil, decSays(0, decTestMatch), 1, DecRefused, "TIMED-NO-ENTRY", 0},
		{"two entries are the decision", []string{proceeded}, []string{second}, decHold, decSays(0, decTestMatch), 1, DecRefused, "TIMED-NO-ENTRY", 0},
		{"reversed", []string{proceeded, "**Reversed:** by the operator"}, nil, decHold, decSays(0, decTestMatch), 1, DecRefused, "TIMED-REVERSED", 0},
		{"unbound", []string{proceeded, "**Unbound:** no program reads this decision"}, nil, decHold, decSays(0, decTestMatch), 1, DecRefused, "TIMED-UNBOUND", 0},
		{"no block in the transcript", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-NO-HEADING x"), 1, DecRefused, "NOMATCH-NO-HEADING", 1},
		{"the window has not passed", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-EARLY until later"), 1, DecRefused, "NOMATCH-EARLY", 1},
		{"the binding is not on the line, and nobody replied", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-UNBOUND x"), 1, DecRefused, "NOMATCH-UNBOUND", 2},
		{"the operator spoke, about something else", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:00Z"), 1, DecRefused, "NOMATCH-OPERATOR-SPOKE", 1},
		{"no dated act: the match names none", []string{proceeded}, nil, decHold, decSays(0, "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z"), 1, DecRefused, "TIMED-NOT-PROCEEDED", 1},
		{"no dated act: the only call is this very check", []string{proceeded}, nil, decHold, decSays(0, "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:04:05Z"), 1, DecRefused, "TIMED-NOT-PROCEEDED", 1},
		{"the transcript was pruned", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-TRANSCRIPT-PRUNED x"), 2, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
		{"the transcript holds no record", []string{proceeded}, nil, decHold, decSays(1, "NOMATCH-NO-RECORDS"), 2, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
		{"the steering check could not run", []string{proceeded}, nil, decHold, decSays(2, ""), 2, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
		{"a match that came with a failing exit", []string{proceeded}, nil, decHold, decSays(2, decTestMatch), 2, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
		{"pruned, read closed", []string{proceeded}, nil, append([]string{"--closed"}, decHold...), decSays(1, "NOMATCH-TRANSCRIPT-PRUNED x"), 1, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
		{"pruned, an act that cannot be undone", []string{"**Irreversible act:** `git rm -- x`", "**Act performer:** lead"}, nil, decHold, decSays(1, "NOMATCH-TRANSCRIPT-PRUNED x"), 1, DecUnverifiable, "TIMED-UNVERIFIABLE", 1},
	} {
		x := newDec(t)
		if c.label != "no entry is the decision" {
			x.seed(c.extra, c.others...)
		} else {
			x.put(x.pending, "# Pending\n\n"+decEntryText("## E-9", decTimed("DP-7-9")...))
			c.args = decHold
		}
		before := x.get(x.pending)
		x.answer = func(int, []string) base.Result { return c.answer }
		r, out := x.verify(c.args...)
		if r.Exit != c.exit || r.Values["outcome"] != c.outcome || r.Values["token"] != c.token || len(x.calls) != c.calls {
			t.Errorf("%s: exit %d outcome %q token %q after %d calls\n%s", c.label, r.Exit, r.Values["outcome"], r.Values["token"], len(x.calls), out)
		}
		if x.get(x.pending) != before {
			t.Errorf("%s: the escalation file changed", c.label)
		}
	}

	// The nearest sound entry to each refusal above releases.
	x := newDec(t)
	x.seed([]string{proceeded}, decEntryText("## E-2 another", decTimed("DP-7-11")...))
	if r, out := x.verify(decHold...); r.Exit != 0 {
		t.Errorf("a second entry for another decision refused: %s", out)
	}

	// The second question after an unbound answer carries no binding at all.
	x = newDec(t)
	x.seed([]string{proceeded})
	x.answer = func(int, []string) base.Result { return decSays(1, "NOMATCH-UNBOUND x") }
	x.verify(decHold...)
	if len(x.calls) != 2 || decCount(x.calls[0], "--binds-badged") != 1 || decCount(x.calls[1], "--binds-badged")+decCount(x.calls[1], "--binds") != 0 ||
		decCount(x.calls[1], "--acted-path") != 2 {
		t.Errorf("the two questions: %q", x.calls)
	}
}

func TestDecVerifyCouldNotAsk(t *testing.T) {
	proceeded := []string{"**Proceeded:** 2030-01-02T03:01:00Z"}
	for _, c := range []struct {
		label  string
		break_ func(x *dw) []string // returns the corpus arguments
	}{
		{"a transcript directory of another project", func(x *dw) []string {
			d := filepath.Join(x.t.TempDir(), "-some-other-project")
			os.MkdirAll(d, 0o755)
			return []string{"--dir", d}
		}},
		{"a transcript directory that is not there", func(x *dw) []string { return []string{"--dir", x.dir + "-gone"} }},
		{"a transcript file that is not there", func(x *dw) []string { return []string{"--transcript", filepath.Join(x.dir, "s.jsonl")} }},
		{"no corpus named and no session id", func(x *dw) []string { return nil }},
		{"a history that cannot be read", func(x *dw) []string {
			os.MkdirAll(HistoryAnswersPath(x.w), 0o755)
			return []string{"--dir", x.dir}
		}},
		{"an authorization file that cannot be read", func(x *dw) []string {
			os.MkdirAll(filepath.Join(OutputPath(x.w, decAuthDir), "g1.authorization.md"), 0o755)
			return []string{"--dir", x.dir}
		}},
	} {
		x := newDec(t)
		x.seed(proceeded)
		corpus := c.break_(x)
		r, out, _ := x.run(DecVerifyVerb, append(append([]string{"DP-7-1"}, corpus...), decHold...)...)
		if r.Exit != 2 || r.Values["outcome"] != DecUnverifiable || len(x.calls) != 0 {
			t.Errorf("%s: exit %d outcome %q, %d calls\n%s", c.label, r.Exit, r.Values["outcome"], len(x.calls), out)
		}
	}
	// An escalation file that cannot be read.
	x := newDec(t)
	os.MkdirAll(filepath.Dir(x.pending), 0o755)
	os.WriteFile(x.pending, []byte("x"), 0o000)
	if os.Geteuid() != 0 {
		if r, out := x.verify(decHold...); r.Exit != 2 || r.Values["outcome"] != DecUnverifiable {
			t.Errorf("an unreadable escalation file: exit %d\n%s", r.Exit, out)
		}
	}
}

// With no steering check built the question cannot be asked, and nothing is released.
func TestDecVerifyWithNoSteeringCheck(t *testing.T) {
	proceeded := []string{"**Proceeded:** 2030-01-02T03:01:00Z"}
	w, _ := basetest.World(t)
	y := &tw{t: t, w: w}
	y.put(DecPendingPaths(w)[0], decEntryText(decTestHead, decTimed("DP-7-1", proceeded...)...))
	d := filepath.Join(t.TempDir(), TranscriptSlug(w.Root))
	os.MkdirAll(d, 0o755)
	if r, out, _ := y.run(DecVerifyVerb, "DP-7-1", "--dir", d, "--release", "HOLD", "key"); r.Exit != 2 || r.Values["outcome"] != DecUnverifiable || !strings.Contains(out, "not built") {
		t.Errorf("no steering check: exit %d\n%s", r.Exit, out)
	}
}

func TestDecVerifyCannotUndoBinds(t *testing.T) {
	x := newDec(t)
	x.seed([]string{"**Irreversible act:** `git rm -- x`", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH git rm -- x"})
	r, out := x.verify(decHold...)
	if r.Exit != 0 {
		t.Fatalf("exit %d\n%s", r.Exit, out)
	}
	a := x.calls[0]
	if !decHas(a, "--binds", "git rm -- x") || !decHas(a, "--binds-badged", decCannotUndo) || !decHas(a, "--binds-badged", "HOLD key") ||
		!decHas(a, "--acted-path", "ai-dlc decision pre-act DP-7-1") || decHas(a, "--acted-path", "ai-dlc decision proceed DP-7-1") {
		t.Errorf("asked: %q", a)
	}
	// Filed at deploy validation with no undo command: the same class, and incomplete without its act.
	x = newDec(t)
	x.put(x.pending, decEntryText(decTestHead, strings.Split(strings.Replace(strings.Join(decTimed("DP-7-1"), "\n"), "requirements.md", "deploy-validate.md", 1), "\n")...))
	if r, _ := x.verify(decHold...); r.Exit != 1 || r.Values["token"] != "TIMED-INCOMPLETE" {
		t.Errorf("a deploy filing with no act: exit %d %v", r.Exit, r.Values)
	}
	// The operator performs the act: it is dated by the proceed call.
	x = newDec(t)
	x.seed([]string{"**Irreversible act:** deploy", "**Act performer:** operator", "**Proceeded:** p"})
	x.verify(decHold...)
	if a := x.calls[0]; !decHas(a, "--acted-path", "ai-dlc decision proceed DP-7-1") {
		t.Errorf("asked: %q", a)
	}
}

func TestDecOneRecord(t *testing.T) {
	proceeded := []string{"**Proceeded:** 2030-01-02T03:01:00Z"}
	entry := decEntryText("## Story 4 resolved", "**Status:** RESOLVED", "**Timed decision:** DP-7-1")
	entry2 := decEntryText("## Story 5 resolved", "**Status:** RESOLVED", "**Timed decision:** DP-7-1")
	auth := func(x *dw, id string) {
		x.put(filepath.Join(OutputPath(x.w, decAuthDir), "g-"+id+".authorization.md"), "nonce: n\n  timed_decision: "+id+"\n")
	}
	cite := func(x *dw, id string) {
		x.put(SnapshotPath(x.w), "# Snapshot\n\n- **scope_confirmed_cite**: `"+id+"`\n")
	}
	for _, c := range []struct {
		label  string
		others []string
		set    func(x *dw)
		reused bool
	}{
		{"one entry", []string{entry}, nil, false},
		{"one authorization file", nil, func(x *dw) { auth(x, "DP-7-1") }, false},
		{"the scope confirmation", nil, func(x *dw) { cite(x, "DP-7-1") }, false},
		{"two entries", []string{entry, entry2}, nil, true},
		{"an entry and an authorization file", []string{entry}, func(x *dw) { auth(x, "DP-7-1") }, true},
		{"an authorization file and the scope confirmation", nil, func(x *dw) { auth(x, "DP-7-1"); cite(x, "DP-7-1") }, true},
		{"an entry and records of other decisions", []string{entry}, func(x *dw) { auth(x, "DP-7-12"); cite(x, "DP-7-10") }, false},
	} {
		x := newDec(t)
		x.seed(proceeded, c.others...)
		if c.set != nil {
			c.set(x)
		}
		r, out := x.verify(decHold...)
		if got := r.Values["token"] == "TIMED-REUSED"; got != c.reused || (c.reused && r.Exit != 1) || (!c.reused && r.Exit != 0) {
			t.Errorf("%s: exit %d\n%s", c.label, r.Exit, out)
		}
	}
}

func TestDecOperatorReplies(t *testing.T) {
	proceeded := "**Proceeded:** 2030-01-02T03:01:00Z"
	old := DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(none)", "an older message"))
	tagged := func(at, body string) string {
		return DecHistFormat(decReqEntry(at, "(none)", body, "- Pending decision: DP-7-1"))
	}
	for _, c := range []struct {
		label    string
		extra    []string
		requests string
		answers  string
		answer   base.Result
		outcome  string
		token    string
		reply    string
		late     string
	}{
		{"a tagged reply before the act", []string{proceeded}, tagged("2030-01-02T02:30:00Z", "no, wait"), "", decSays(0, decTestMatch),
			DecAnswered, "TIMED-ANSWERED", "no, wait", ""},
		{"a captured answer whose question names the decision", []string{proceeded}, "", DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "DP-7-1: which?", "B\nreally")), decSays(0, decTestMatch),
			DecAnswered, "TIMED-ANSWERED", "B\nreally", ""},
		{"the newest of two replies", []string{proceeded}, tagged("2030-01-02T02:30:00Z", "first") + tagged("2030-01-02T02:40:00Z", "second"), "", decSays(0, decTestMatch),
			DecAnswered, "TIMED-ANSWERED", "second", ""},
		{"a reply that quotes an older entry", []string{proceeded}, old + tagged("2030-01-02T02:30:00Z", strings.TrimSuffix(old, "\n")+"only this"), "", decSays(0, decTestMatch),
			DecAnswered, "TIMED-ANSWERED", "only this", ""},
		{"the steering check saw the operator speak, and the reply is on record", []string{proceeded}, tagged("2030-01-02T02:30:00Z", "stop"), "", decSays(1, "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:10Z"),
			DecAnswered, "TIMED-ANSWERED", "stop", ""},
		{"an unbound answer hid a reply", []string{proceeded}, tagged("2030-01-02T02:30:00Z", "the other option"), "", base.Result{},
			DecAnswered, "TIMED-ANSWERED", "the other option", ""},
		{"a reply to another decision", []string{proceeded}, DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", "x", "- Pending decision: DP-7-11")), "", decSays(0, decTestMatch),
			DecReleased, "MATCH", "", ""},
		{"a late reply the entry does not dispose of", []string{proceeded}, tagged("2030-01-02T03:02:00Z", "HOLD key"), "", decSays(0, decTestMatch),
			DecRefused, "TIMED-LATE-ANSWER", "", ""},
		{"a late reply that is the literal, named by the entry", []string{proceeded, "**Late answer:** ## 2030-01-02T03:02:00Z -- (none)"}, tagged("2030-01-02T03:02:00Z", "HOLD key"), "", decSays(0, decTestMatch),
			DecReleased, "MATCH", "", ""},
		{"a late reply that disagrees, named by the entry", []string{proceeded, "**Late answer:** 2030-01-02T03:02:00Z -- (none)"}, tagged("2030-01-02T03:02:00Z", "undo it"), "", decSays(0, decTestMatch),
			DecRefused, "TIMED-LATE-ANSWER", "", ""},
		{"a late reply after an act that cannot be undone", []string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** c"}, tagged("2030-01-02T03:02:00Z", "too late?"), "", decSays(0, decTestMatch),
			DecReleased, "MATCH", "", "LATE-OPERATOR-RECORD 2030-01-02T03:02:00Z 2030-01-02T03:02:00Z -- (none)\nBODY too late?"},
		{"a late untagged message the steering check dated", []string{proceeded}, DecHistFormat(decReqEntry("2030-01-02T03:03:00Z", "(none)", "by the way")), "",
			base.Result{Values: map[string]string{"answer": decTestMatch, "late": "2030-01-02T03:03:00Z"}},
			DecReleased, "MATCH", "", "LATE-OPERATOR-RECORD 2030-01-02T03:03:00Z 2030-01-02T03:03:00Z -- (none)"},
	} {
		x := newDec(t)
		x.seed(c.extra)
		if c.requests != "" {
			x.put(HistoryRequestsPath(x.w), c.requests)
		}
		if c.answers != "" {
			x.put(HistoryAnswersPath(x.w), c.answers)
		}
		x.answer = func(n int, args []string) base.Result {
			if c.answer.Values == nil { // unbound first, then the operator spoke
				if n == 1 {
					return decSays(1, "NOMATCH-UNBOUND x")
				}
				return decSays(1, "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:10Z")
			}
			return c.answer
		}
		r, out := x.verify(decHold...)
		v := r.Values
		wantExit := 1
		if c.outcome == DecReleased {
			wantExit = 0
		}
		if r.Exit != wantExit || v["outcome"] != c.outcome || v["token"] != c.token || v["reply"] != c.reply || v["late"] != c.late {
			t.Errorf("%s: exit %d values %q\n%s", c.label, r.Exit, v, out)
		}
		if c.outcome == DecAnswered && (!strings.HasPrefix(v["heading"], "2030-01-02T02:") || !strings.Contains(out, "BODY "+strings.Split(c.reply, "\n")[0]+"\n")) {
			t.Errorf("%s: heading %q, printed\n%s", c.label, v["heading"], out)
		}
	}
}

func TestDecProceed(t *testing.T) {
	x := newDec(t)
	x.seed(nil, decEntryText("## E-2", decTimed("DP-7-2")...))
	before := x.get(x.pending)
	r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key")
	if r.Exit != 0 || r.Values["outcome"] != DecReleased || out != decTestMatch+"\n" {
		t.Fatalf("exit %d %v\n%s", r.Exit, r.Values, out)
	}
	want := strings.Replace(before, "**Proceeds at:** 2030-01-02T03:00:00Z\n", "**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:04:05Z\n", 1)
	if got := x.get(x.pending); got != want {
		t.Fatalf("the file after proceed:\n%s", got)
	}
	// Verify's question, then the stricter one with no act.
	if len(x.calls) != 2 || decCount(x.calls[0], "--acted-path") != 2 || !decHas(x.calls[0], "--acted-path", "ai-dlc decision proceed DP-7-1") ||
		decCount(x.calls[1], "--acted-path") != 0 || !decHas(x.calls[0], "--binds-badged", "HOLD key") || !decHas(x.calls[1], "--binds-badged", "HOLD key") {
		t.Errorf("asked: %q", x.calls)
	}
	// A second proceed is spent and writes nothing.
	r, _, _ = x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key")
	if r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || x.get(x.pending) != want {
		t.Errorf("a second proceed: exit %d %v", r.Exit, r.Values)
	}

	for _, c := range []struct {
		label  string
		extra  []string
		rel    []string
		answer base.Result
		exit   int
		token  string
	}{
		{"the window has not passed", nil, decHold, decSays(1, "NOMATCH-EARLY x"), 1, "NOMATCH-EARLY"},
		{"could not ask", nil, decHold, decSays(1, "NOMATCH-NO-RECORDS"), 2, "TIMED-UNVERIFIABLE"},
		{"an act the lead performs", []string{"**Irreversible act:** deploy", "**Act performer:** lead"}, decHold, decSays(0, decTestMatch), 1, "TIMED-WRONG-MODE"},
		{"NONE for a value that ships", []string{"**Ships value:** price"}, []string{"--release", "NONE"}, decSays(0, decTestMatch), 1, "TIMED-UNBOUND"},
		{"a header no entry has", nil, []string{"--release", "RESOLVE", "no such header"}, decSays(0, decTestMatch), 1, "TIMED-UNBOUND"},
		{"no --release", nil, nil, decSays(0, decTestMatch), 2, ""},
		{"ENTRY, which belongs to verify", nil, []string{"--release", "ENTRY", "h"}, decSays(0, decTestMatch), 2, ""},
	} {
		x := newDec(t)
		x.seed(c.extra)
		before := x.get(x.pending)
		x.answer = func(int, []string) base.Result { return c.answer }
		r, out, errOut := x.run(DecProceedVerb, append([]string{"DP-7-1", "--dir", x.dir}, c.rel...)...)
		if c.token == "TIMED-WRONG-MODE" && !strings.Contains(out+errOut, "cannot be undone; run scripts/ai-dlc/go/ai-dlc decision pre-act DP-7-1") {
			t.Errorf("%s: the refusal does not name the command\n%s%s", c.label, out, errOut)
		}
		if r.Exit != c.exit || r.Values["token"] != c.token {
			t.Errorf("%s: exit %d %v\n%s%s", c.label, r.Exit, r.Values, out, errOut)
		}
		if c.token == "" && (r.Values["outcome"] != "" || !strings.Contains(errOut, "usage: "+DecProceedVerb)) {
			t.Errorf("%s: a usage error answered %v\n%s", c.label, r.Values, errOut)
		}
		if x.get(x.pending) != before {
			t.Errorf("%s: a refusal changed the file", c.label)
		}
	}

	// An operator reply on record refuses, with nothing written.
	x = newDec(t)
	x.seed(nil)
	x.put(HistoryRequestsPath(x.w), DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", "no", "- Pending decision: DP-7-1")))
	before = x.get(x.pending)
	if r, _, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key"); r.Exit != 1 || r.Values["outcome"] != DecAnswered || r.Values["reply"] != "no" || x.get(x.pending) != before {
		t.Errorf("proceed after a reply: exit %d %v", r.Exit, r.Values)
	}

	// NONE: a decision no program reads. Both lines, in order, below the window's lines.
	x = newDec(t)
	x.seed(nil)
	before = x.get(x.pending)
	r, _, _ = x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "NONE")
	want = strings.Replace(before, "03:00:00Z\n", "03:00:00Z\n**Unbound:** no program reads this decision\n**Proceeded:** 2030-01-02T03:04:05Z\n", 1)
	if r.Exit != 0 || x.get(x.pending) != want || decCount(x.calls[0], "--binds-badged") != 0 {
		t.Errorf("NONE: exit %d\n%s", r.Exit, x.get(x.pending))
	}
	if r, _ := x.verify(decHold...); r.Exit != 1 || r.Values["token"] != "TIMED-UNBOUND" {
		t.Errorf("verify of an unbound decision: %v", r.Values)
	}
}

// decAct is an entry's lines for an act the lead performs.
func decAct(act string, extra ...string) []string {
	return append([]string{"**Irreversible act:** `" + act + "`", "**Act performer:** lead"}, extra...)
}

// session gives the World a session whose transcript is this project's.
func (x *dw) session() {
	x.t.Helper()
	home := x.t.TempDir()
	x.c.SetEnv("HOME", home)
	x.c.SetEnv(decSessionEnv, "sess-1")
	p := filepath.Join(home, ".claude", "projects", TranscriptSlug(x.w.Root), "sess-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func TestDecPreAct(t *testing.T) {
	x := newDec(t)
	x.session()
	marker := filepath.Join(x.w.Root, "ran")
	// The act itself proves the check was on disk before it started.
	act := "grep -q '^[*][*]Act check:[*][*] 2030-01-02T03:04:05Z MATCH' " + x.pending + " && echo acted >> " + marker
	x.seed(decAct(act))
	r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", act)
	v := r.Values
	if r.Exit != 0 || v["outcome"] != DecReleased || v["result_recorded"] != "yes" || v["token"] != "MATCH" || !strings.HasSuffix(out, "TIMED-ACT rc=0\n") {
		t.Fatalf("exit %d %v\n%s", r.Exit, v, out)
	}
	if got, _ := os.ReadFile(marker); string(got) != "acted\n" {
		t.Fatalf("the act ran %q", got)
	}
	got := x.get(x.pending)
	if !strings.Contains(got, "**Act performer:** lead\n\n") || !strings.Contains(got,
		"**Proceeds at:** 2030-01-02T03:00:00Z\n**Act check:** 2030-01-02T03:04:05Z MATCH "+act+"\n**Act result:** 2030-01-02T03:04:05Z rc=0\n") {
		t.Fatalf("the file after the act:\n%s", got)
	}
	if b := x.calls[0]; len(x.calls) != 2 || b[0] != "--dir" || !decHas(b, "--acted-path", "ai-dlc decision pre-act DP-7-1") || !decHas(b, "--binds", act) || !decHas(b, "--binds-badged", decCannotUndo) {
		t.Errorf("asked first: %q", x.calls)
	}
	a := x.calls[1]
	if a[0] != "--transcript" || !strings.HasSuffix(a[1], "sess-1.jsonl") || decCount(a, "--since")+decCount(a, "--acted-path") != 0 ||
		!decHas(a, "--binds", act) || !decHas(a, "--binds-badged", decCannotUndo) {
		t.Errorf("asked: %q", a)
	}
	// One decision releases one act.
	r, _, _ = x.run(DecPreActVerb, "DP-7-1", "--", act)
	if after, _ := os.ReadFile(marker); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || string(after) != "acted\n" || x.get(x.pending) != got {
		t.Errorf("a second act: exit %d %v", r.Exit, r.Values)
	}

	// An act dated before its time, which verify and arm would refuse once it is done, is not run. The stricter question alone would let it.
	x = newDec(t)
	x.session()
	x.seed(decAct("echo acted >> " + marker + "2"))
	x.answer = func(_ int, args []string) base.Result {
		if decCount(args, "--acted-path") > 0 {
			return decSays(1, "NOMATCH-ACTED-EARLY 2030-01-02T02:20:00Z")
		}
		return decSays(0, decTestMatch)
	}
	before := x.get(x.pending)
	if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", "echo acted >> "+marker+"2"); r.Exit != 1 || r.Values["token"] != "NOMATCH-ACTED-EARLY" || x.get(x.pending) != before {
		t.Errorf("an act dated early: exit %d %v", r.Exit, r.Values)
	}
	if _, err := os.Stat(marker + "2"); err == nil {
		t.Error("an act dated early was run")
	}

	// An act that fails is reported as failed, and recorded.
	x = newDec(t)
	x.session()
	x.seed(decAct("exit 3"))
	r, out, _ = x.run(DecPreActVerb, "DP-7-1", "--", "exit 3")
	if r.Exit != 1 || r.Values["outcome"] != DecActFailed || r.Values["act_rc"] != "3" || r.Values["token"] != "MATCH" || r.Values["result_recorded"] != "yes" ||
		!strings.Contains(x.get(x.pending), "**Act result:** 2030-01-02T03:04:05Z rc=3\n") || !strings.HasSuffix(out, "TIMED-ACT rc=3\n") {
		t.Errorf("a failed act: exit %d %v\n%s", r.Exit, r.Values, out)
	}
	// A failed act that is no merge may not run again.
	if r, _, _ = x.run(DecPreActVerb, "DP-7-1", "--", "exit 3"); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" {
		t.Errorf("a failed act run again: %v", r.Values)
	}

	// The check alone, with no command: the check line and no result line.
	x = newDec(t)
	x.session()
	x.seed(decAct("deploy now"))
	r, _, _ = x.run(DecPreActVerb, "DP-7-1")
	if got := x.get(x.pending); r.Exit != 0 || r.Values["result_recorded"] != "yes" || !strings.Contains(got, "**Act check:** 2030-01-02T03:04:05Z MATCH\n") || strings.Contains(got, "Act result") {
		t.Errorf("the check alone: exit %d\n%s", r.Exit, got)
	}

	for _, c := range []struct {
		label  string
		lines  []string
		args   []string
		answer base.Result
		reqs   string
		token  string
		exit   int
		stale  bool
	}{
		{"a command that is not the named act", decAct("touch ran"), []string{"--", "touch ran; touch more"}, decSays(0, decTestMatch), "", "TIMED-UNBOUND", 1, false},
		{"the operator performs the act", []string{"**Irreversible act:** touch ran", "**Act performer:** operator"}, []string{"--", "touch ran"}, decSays(0, decTestMatch), "", "TIMED-NOT-LEADS", 1, false},
		{"no performer named", []string{"**Irreversible act:** touch ran"}, []string{"--", "touch ran"}, decSays(0, decTestMatch), "", "TIMED-INCOMPLETE", 1, false},
		{"no act named", nil, []string{"--", "touch ran"}, decSays(0, decTestMatch), "", "TIMED-INCOMPLETE", 1, false},
		{"due more than a day ago", decAct("touch ran"), []string{"--", "touch ran"}, decSays(0, decTestMatch), "", "TIMED-STALE", 1, true},
		{"the operator answered", decAct("touch ran"), []string{"--", "touch ran"}, decSays(0, decTestMatch),
			DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", "do not", "- Pending decision: DP-7-1")), "TIMED-ANSWERED", 1, false},
		{"no block in this session's transcript", decAct("touch ran"), []string{"--", "touch ran"}, decSays(1, "NOMATCH-NO-HEADING x"), "", "NOMATCH-NO-HEADING", 1, false},
		{"could not ask: always read closed", decAct("touch ran"), []string{"--", "touch ran"}, decSays(1, "NOMATCH-TRANSCRIPT-PRUNED x"), "", "TIMED-UNVERIFIABLE", 1, false},
		{"a corpus named", decAct("touch ran"), []string{"--dir", "d", "--", "touch ran"}, decSays(0, decTestMatch), "", "", 2, false},
		{"two arguments after the dashes", decAct("touch ran"), []string{"--", "touch", "ran"}, decSays(0, decTestMatch), "", "", 2, false},
	} {
		x := newDec(t)
		x.session()
		x.seed(c.lines)
		if c.reqs != "" {
			x.put(HistoryRequestsPath(x.w), c.reqs)
		}
		if c.stale {
			// Due at 03:00:00 on the 2nd: one second past a day later.
			x.c.SetNow(basetest.Start.Add(-4*60*1e9-5*1e9).AddDate(0, 0, 1).Add(1e9))
		}
		before := x.get(x.pending)
		x.answer = func(int, []string) base.Result { return c.answer }
		r, out, errOut := x.run(DecPreActVerb, append([]string{"DP-7-1"}, c.args...)...)
		if r.Exit != c.exit || r.Values["token"] != c.token || x.exists("ran") || x.get(x.pending) != before {
			t.Errorf("%s: exit %d %v, ran %v\n%s%s", c.label, r.Exit, r.Values, x.exists("ran"), out, errOut)
		}
		if c.token == "TIMED-ANSWERED" && !strings.Contains(out, decAnsweredHint) {
			t.Errorf("%s: no word to act on the reply:\n%s", c.label, out)
		}
	}

	// Exactly a day past its time is not stale.
	x = newDec(t)
	x.session()
	x.seed(decAct("touch ran"))
	x.c.SetNow(basetest.Start.Add(-4*60*1e9-5*1e9).AddDate(0, 0, 1))
	if r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran"); r.Exit != 0 || !x.exists("ran") {
		t.Errorf("a day to the second: exit %d\n%s", r.Exit, out)
	}
}

// crossFS is the World's file system with another writer in it: before a chosen read of one file it lets
// the test change that file on disk.
type crossFS struct {
	base.FS
	path  string
	reads int
	cross func(read int)
}

func (c *crossFS) ReadFile(p string) ([]byte, error) {
	if p == c.path {
		c.reads++
		if c.cross != nil {
			c.cross(c.reads)
		}
	}
	return c.FS.ReadFile(p)
}

func (x *dw) crossing(cross func(read int)) {
	x.w.FS = &crossFS{FS: x.w.FS, path: x.pending, cross: cross}
}

func (x *dw) appendTo(text string) {
	x.t.Helper()
	f, err := os.OpenFile(x.pending, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		x.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		x.t.Fatal(err)
	}
}

// insertLine puts a line into DP-7-1's entry, as another writer would.
func (x *dw) insertLine(line string) {
	x.t.Helper()
	out, ok := DecEntryInsert([]byte(x.get(x.pending)), "DP-7-1", line)
	if !ok {
		x.t.Fatal("no entry to insert into")
	}
	if err := os.WriteFile(x.pending, out, 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func TestDecCrossingWrites(t *testing.T) {
	proceed := func(x *dw) (base.Result, string) {
		r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key")
		return r, out
	}
	// The verb reads the file once to decide (read 1); each attempt to write reads it again.

	// One change before the compare: the retry succeeds and both texts are in the file.
	x := newDec(t)
	x.seed(nil)
	x.crossing(func(read int) {
		if read == 2 {
			x.appendTo("## E-9 filed by an agent\nits words\n")
		}
	})
	r, out := proceed(x)
	got := x.get(x.pending)
	if r.Exit != 0 || strings.Count(got, "**Proceeded:** 2030-01-02T03:04:05Z\n") != 1 || !strings.HasSuffix(got, "## E-9 filed by an agent\nits words\n") {
		t.Errorf("one crossing edit: exit %d\n%s\n%s", r.Exit, out, got)
	}

	// A change at every attempt: nothing of ours is written and the other writer's bytes stand.
	x = newDec(t)
	x.seed(nil)
	seeded := x.get(x.pending)
	x.crossing(func(read int) {
		if read >= 2 {
			x.appendTo("edit " + string(rune('0'+read)) + "\n")
		}
	})
	r, out = proceed(x)
	if got := x.get(x.pending); r.Exit != 2 || r.Values["token"] != "TIMED-INCOMPLETE" || got != seeded+"edit 2\nedit 3\nedit 4\n" {
		t.Errorf("a crossing edit at every attempt: exit %d %v\n%s\n%s", r.Exit, r.Values, out, got)
	}

	// The crossing writer proceeded the decision itself: no second line, and a refusal.
	x = newDec(t)
	x.seed(nil)
	x.crossing(func(read int) {
		if read == 2 {
			x.insertLine("**Proceeded:** by another call")
		}
	})
	r, out = proceed(x)
	if got := x.get(x.pending); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || strings.Count(got, "**Proceeded:**") != 1 {
		t.Errorf("a crossing proceed: exit %d %v\n%s\n%s", r.Exit, r.Values, out, got)
	}
	// The crossing writer reversed it.
	x = newDec(t)
	x.seed(nil)
	x.crossing(func(read int) {
		if read == 2 {
			x.appendTo("**Reversed:** by the operator\n")
		}
	})
	if r, _ = proceed(x); r.Exit != 1 || r.Values["token"] != "TIMED-REVERSED" || strings.Contains(x.get(x.pending), "**Proceeded:**") {
		t.Errorf("a crossing reversal: exit %d %v", r.Exit, r.Values)
	}

	// The same three failures on the act's result line: the act's own outcome, with the result not recorded.
	for _, c := range []struct {
		act     string
		exit    int
		outcome string
	}{{"touch ran", 0, DecReleased}, {"touch ran; exit 4", 1, DecActFailed}} {
		x = newDec(t)
		x.session()
		x.seed(decAct(c.act))
		x.crossing(func(read int) {
			if read >= 3 {
				x.appendTo("edit\n")
			}
		})
		r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", c.act)
		got := x.get(x.pending)
		if r.Exit != c.exit || r.Values["outcome"] != c.outcome || r.Values["result_recorded"] != "no" || !x.exists("ran") ||
			len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, "its result line was not recorded") ||
			!strings.Contains(got, "**Act check:**") || strings.Contains(got, "**Act result:**") || !strings.HasSuffix(got, "edit\nedit\nedit\n") {
			t.Errorf("%q with its result line crossed: exit %d %v %v\n%s\n%s", c.act, r.Exit, r.Values, r.Findings, out, got)
		}
	}

	// The check line crossed at every attempt: the act is not released and does not run.
	x = newDec(t)
	x.session()
	x.seed(decAct("touch ran"))
	x.crossing(func(read int) {
		if read >= 2 {
			x.appendTo("edit\n")
		}
	})
	if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran"); r.Exit != 2 || x.exists("ran") || strings.Contains(x.get(x.pending), "Act check") {
		t.Errorf("the check line crossed: exit %d %v, ran %v", r.Exit, r.Values, x.exists("ran"))
	}
	// Another call checked the act first: this one refuses and the act runs once at most.
	x = newDec(t)
	x.session()
	x.seed(decAct("touch ran"))
	x.crossing(func(read int) {
		if read == 2 {
			x.insertLine("**Act check:** 2030-01-02T03:04:04Z MATCH touch ran")
		}
	})
	if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran"); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || x.exists("ran") || strings.Count(x.get(x.pending), "**Act check:**") != 1 {
		t.Errorf("a crossing act check: exit %d %v, ran %v", r.Exit, r.Values, x.exists("ran"))
	}
}

func TestDecArm(t *testing.T) {
	entry := func(id, due string, extra ...string) string {
		lines := strings.Split(strings.Replace(strings.Join(decTimed(id, extra...), "\n"), "2030-01-02T03:00:00Z", due, 1), "\n")
		return decEntryText("## E "+id+" 2030-01-01T00:00:00Z", lines...)
	}
	checked := []string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH"}
	metrics := func(x *dw, ts string) {
		x.put(GatelogMetricsPath(x.w), `{"gate":"a","ts":"2030-01-01T00:00:00Z"}`+"\n"+`{"gate":"b","ts":"`+ts+`"}`+"\n")
	}
	for _, c := range []struct {
		label                 string
		text                  string
		args                  []string
		since                 string
		answer                base.Result
		exit                  int
		examined, failed, act string
		findings, calls       int
	}{
		{"nothing in the file", "# Pending\n", nil, "", decSays(0, decTestMatch), 0, "0", "0", "0", 0, 0},
		{"a due act with its dated release", entry("DP-7-1", "2030-01-02T03:00:00Z", checked...), nil, "", decSays(0, decTestMatch), 0, "1", "0", "0", 0, 1},
		{"a due act with no dated release", entry("DP-7-1", "2030-01-02T03:00:00Z", checked...), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 1, "1", "1", "0", 1, 1},
		{"a due act that could not be verified", entry("DP-7-1", "2030-01-02T03:00:00Z", checked...), nil, "", decSays(1, "NOMATCH-NO-RECORDS"), 1, "1", "1", "0", 1, 1},
		{"due before the last gate", entry("DP-7-1", "2030-01-02T01:00:00Z", checked...), nil, "2030-01-02T02:00:00Z", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
		{"due at the last gate's second", entry("DP-7-1", "2030-01-02T02:00:00Z", checked...), nil, "2030-01-02T02:00:00Z", decSays(0, decTestMatch), 0, "1", "0", "0", 0, 1},
		{"the gate's time given on the command line", entry("DP-7-1", "2030-01-02T01:00:00Z", checked...), []string{"--since-gate", "2030-01-02T00:30:00Z"}, "2030-01-02T02:00:00Z", decSays(0, decTestMatch), 0, "1", "0", "0", 0, 1},
		{"not yet due", entry("DP-7-1", "2030-01-02T04:00:00Z", checked...), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
		{"an act that can be undone", entry("DP-7-1", "2030-01-02T03:00:00Z"), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
		{"reversed or not taken", entry("DP-7-1", "2030-01-02T03:00:00Z", append(checked, "**Reversed:** r")...) + entry("DP-7-2", "2030-01-02T03:00:00Z", append(checked, "**Not taken:** dropped")...), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
		{"no readable time", entry("DP-7-1", "soon", checked...), nil, "", decSays(0, decTestMatch), 1, "1", "1", "0", 1, 0},
		{"unbound", entry("DP-7-1", "2030-01-02T03:00:00Z", append(checked, "**Unbound:** u")...), nil, "", decSays(0, decTestMatch), 1, "1", "1", "0", 1, 0},
		{"an act that ran and failed is on record", entry("DP-7-1", "2030-01-02T03:00:00Z", append(checked, "**Act result:** 2030-01-02T03:01:05Z rc=2")...), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 0, "1", "0", "1", 0, 0},
		{"before deploy: a value of the sprint whose window is open", entry("DP-7-1", "2030-01-02T04:00:00Z", "**Ships value:** price"), []string{"--before-deploy", "--sprint", "S7"}, "", decSays(0, decTestMatch), 1, "1", "1", "0", 1, 0},
		{"before deploy: a value of the sprint, due long before the last gate", entry("DP-7-1", "2030-01-01T03:00:00Z", "**Ships value:** price", "**Proceeded:** p"), []string{"--before-deploy", "--sprint", "S7"}, "2030-01-02T02:00:00Z", decSays(0, decTestMatch), 0, "1", "0", "0", 0, 1},
		{"before deploy: a value of another sprint, due before the last gate", entry("DP-6-1", "2030-01-01T03:00:00Z", "**Ships value:** price", "**Proceeded:** p"), []string{"--before-deploy", "--sprint", "S7"}, "2030-01-02T02:00:00Z", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
		{"a value that ships, with no deploy asked", entry("DP-7-1", "2030-01-02T03:00:00Z", "**Ships value:** price"), nil, "", decSays(1, "NOMATCH-NO-HEADING x"), 0, "0", "0", "0", 0, 0},
	} {
		x := newDec(t)
		x.put(x.pending, c.text)
		if c.since != "" {
			metrics(x, c.since)
		}
		x.answer = func(int, []string) base.Result { return c.answer }
		r, out, _ := x.run(DecArmVerb, append([]string{"--dir", x.dir}, c.args...)...)
		v := r.Values
		if r.Exit != c.exit || v["examined"] != c.examined || v["failed"] != c.failed || v["act_failed"] != c.act || len(r.Findings) != c.findings || len(x.calls) != c.calls {
			t.Errorf("%s: exit %d %v, %d findings, %d calls\n%s", c.label, r.Exit, v, len(r.Findings), len(x.calls), out)
		}
		if x.get(x.pending) != c.text {
			t.Errorf("%s: arm changed the file", c.label)
		}
		if c.calls == 1 && c.label != "before deploy: a value of the sprint, due long before the last gate" {
			if a := x.calls[0]; !decHas(a, "--binds-badged", decCannotUndo) {
				t.Errorf("%s: asked %q", c.label, a)
			}
		}
	}
	// A value that ships is bound to its text.
	x := newDec(t)
	x.put(x.pending, entry("DP-7-1", "2030-01-02T03:00:00Z", "**Ships value:** price 9", "**Proceeded:** p"))
	x.run(DecArmVerb, "--dir", x.dir, "--before-deploy", "--sprint", "7")
	if len(x.calls) != 1 || !decHas(x.calls[0], "--binds-badged", "price 9") {
		t.Errorf("a shipping value: %q", x.calls)
	}
	for _, args := range [][]string{{"--before-deploy"}, {"--since-gate", "yesterday"}, {"--nope"}, {"DP-7-1"}} {
		x := newDec(t)
		x.put(x.pending, "# Pending\n")
		if r, _, errOut := x.run(DecArmVerb, args...); r.Exit != 2 || r.Values != nil || !strings.Contains(errOut, "usage: "+DecArmVerb) {
			t.Errorf("arm %q: exit %d %v\n%s", args, r.Exit, r.Values, errOut)
		}
	}
}

func TestDecOursTranscriptDir(t *testing.T) {
	x := newDec(t)
	x.put("f", "x")
	x.commit("one")
	other := t.TempDir()
	mk := func(name string) string {
		d := filepath.Join(other, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		return d
	}
	if !DecOursTranscriptDir(x.w, mk(TranscriptSlug(x.w.Root))) {
		t.Error("the root's own directory was refused")
	}
	if DecOursTranscriptDir(x.w, mk(TranscriptSlug(x.w.Root)+"-2")) || DecOursTranscriptDir(x.w, mk("-another-project")) {
		t.Error("another project's directory was taken")
	}
	// The root reached through a link: a session started at the real path is this project's.
	link := filepath.Join(other, "link")
	if err := os.Symlink(x.w.Root, link); err != nil {
		t.Fatal(err)
	}
	viaLink := x.w
	viaLink.Root = link
	if !DecOursTranscriptDir(viaLink, filepath.Join(other, TranscriptSlug(x.w.Root))) || !DecOursTranscriptDir(viaLink, mk(TranscriptSlug(link))) {
		t.Error("the root's real path, or the path as given, was refused")
	}
	// A linked worktree answers for its own sessions and for its main checkout's.
	wt := filepath.Join(other, "wt")
	x.git("worktree", "add", "-q", "--detach", wt)
	inWT := x.w
	inWT.Root, inWT.Cwd = wt, wt
	inWT.FS, inWT.Run = base.OSFS(wt), base.OSRunEnv(wt, basetest.CleanEnv)
	if !DecOursTranscriptDir(inWT, mk(TranscriptSlug(wt))) || !DecOursTranscriptDir(inWT, filepath.Join(other, TranscriptSlug(x.w.Root))) {
		t.Error("a linked worktree's own session, or its main checkout's, was refused")
	}
	if DecOursTranscriptDir(inWT, filepath.Join(other, "-another-project")) {
		t.Error("a linked worktree took another project's directory")
	}
	// The directory is the one the path leads to: this project's under a link of another name, and after
	// a ".." that climbs from where a link leads. A path that does not resolve is nobody's, whatever name
	// it ends in.
	ours := filepath.Join(other, TranscriptSlug(x.w.Root))
	inside := mk(TranscriptSlug(x.w.Root) + "/inside")
	if err := os.Symlink(ours, filepath.Join(other, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(mk("-another-project"), "hop")); err != nil {
		t.Fatal(err)
	}
	if !DecOursTranscriptDir(x.w, filepath.Join(other, "alias")) || !DecOursTranscriptDir(x.w, filepath.Join(other, "-another-project", "hop")+"/..") {
		t.Error("this project's directory, reached through a link, was refused")
	}
	if DecOursTranscriptDir(x.w, filepath.Join(other, "nope")+"/../"+TranscriptSlug(x.w.Root)) {
		t.Error("a path that does not resolve was taken as this project's")
	}
}

func TestDecUsage(t *testing.T) {
	for _, c := range [][]string{
		{DecVerifyVerb}, {DecVerifyVerb, "DP-7"}, {DecVerifyVerb, "dp-7-1"}, {DecVerifyVerb, "DP-7-1", "--release"},
		{DecVerifyVerb, "DP-7-1", "--pending"}, {DecVerifyVerb, "DP-7-1", "--", "x"}, {DecVerifyVerb, "DP-7-1", "extra"},
		{DecProceedVerb, "--release", "HOLD", "k", "DP-7-1"}, {DecPreActVerb, "DP-7-1", "--transcript", "f"}, {DecPreActVerb, "DP-7-1", "--", ""},
	} {
		x := newDec(t)
		x.seed([]string{"**Proceeded:** p"})
		r, _, errOut := x.run(c[0], c[1:]...)
		if r.Exit != 2 || r.Values != nil || !strings.Contains(errOut, "usage: "+c[0]) || len(x.calls) != 0 {
			t.Errorf("%q: exit %d %v\n%s", c, r.Exit, r.Values, errOut)
		}
	}
	// verify with no --release, on a sound entry.
	x := newDec(t)
	x.seed([]string{"**Proceeded:** p"})
	if r, _ := x.verify(); r.Exit != 2 || r.Values != nil {
		t.Errorf("verify with no --release: exit %d %v", r.Exit, r.Values)
	}
}

func TestDecReplacedRowsNameRegisteredVerbs(t *testing.T) {
	verbs, notes := 0, 0
	for _, r := range decReplaced() {
		if !strings.HasPrefix(r.Old, "core/scripts/") || !strings.HasSuffix(r.Old, ".s"+"h") {
			t.Fatalf("row %q names %q", r.Form, r.Old)
		}
		if r.Verb == "" {
			if r.Note == "" {
				t.Errorf("row %q has neither a verb nor a note", r.Form)
			}
			notes++
			continue
		}
		verbs++
		name, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		x := newWorld(t)
		if res, _, errOut := x.run(name, "--no-such-flag", "x", "y"); !ok || res.Exit != 2 || strings.Contains(errOut, "not built") || !strings.Contains(errOut, "usage: "+name) {
			t.Fatalf("row %q names %q, which is not a verb this package registers (exit %d: %s)", r.Form, r.Verb, res.Exit, errOut)
		}
		found := false
		for _, row := range base.Replaced(r.Old) {
			found = found || row == r
		}
		if !found {
			t.Errorf("row %q is not in the table", r.Form)
		}
	}
	if verbs != 6 || notes != 4 {
		t.Fatalf("%d rows with a verb and %d with a note, want 6 and 4", verbs, notes)
	}
	x := newWorld(t)
	if _, _, errOut := x.run("decision release"); !strings.Contains(errOut, "not built") {
		t.Fatalf("an unregistered name was not refused as not built: %s", errOut)
	}
}

func TestDecEntriesReadAndWrite(t *testing.T) {
	x := newDec(t)
	x.seed(nil)
	es, err := DecEntriesRead(x.w, DecPendingPaths(x.w))
	if err != nil || len(es) != 1 || es[0].ID != "DP-7-1" || es[0].File != x.pending || !DecEntryDue(es[0], x.w.Now()) {
		t.Fatalf("read: %v %+v", err, es)
	}
	os.Chmod(x.pending, 0o600)
	before := []byte(x.get(x.pending))
	out, err := DecEntryWrite(x.w, x.pending, "DP-7-1", before, nil, "**Operator reply:** go")
	st, _ := os.Stat(x.pending)
	if err != nil || x.get(x.pending) != string(out) || !strings.Contains(string(out), "03:00:00Z\n**Operator reply:** go\n") || st.Mode().Perm() != 0o600 {
		t.Errorf("write: %v, mode %v\n%s", err, st.Mode(), out)
	}
	if _, err := DecEntryWrite(x.w, x.pending, "DP-7-9", out, nil, "x"); err == nil || x.get(x.pending) != string(out) {
		t.Errorf("a write for a decision the file does not hold: %v", err)
	}
	// Bytes the caller decided on that the file no longer holds: decided again on the file's own.
	if got, err := DecEntryWrite(x.w, x.pending, "DP-7-1", before, func(e DecEntry) error {
		if e.Reply != "go" {
			t.Errorf("decided again on %+v", e)
		}
		return nil
	}, "**Proceeded:** p"); err != nil || strings.Count(string(got), "**Operator reply:** go") != 1 || !strings.Contains(string(got), "**Proceeded:** p\n") {
		t.Errorf("a write on stale bytes: %v\n%s", err, got)
	}
	if es, err := DecEntriesRead(x.w, []string{filepath.Join(x.w.Root, "absent.md")}); err != nil || len(es) != 0 {
		t.Errorf("a file that is not there: %v %v", err, es)
	}
}

// stubActs makes every `bash -c` the World starts a stand-in that records the command and answers rc; git
// and the rest run as before. The act must have both streams to write to; what it says is not handed back.
func (x *dw) stubActs(rc int) *[]string {
	ran := &[]string{}
	real := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) == 3 && c.Argv[0] == "bash" && c.Argv[1] == "-c" {
			*ran = append(*ran, c.Argv[2])
			if c.Group != base.GroupShared {
				x.t.Errorf("the act shares its group's signals as %d", c.Group)
			}
			if c.Stdout == nil || c.Stderr == nil {
				x.t.Errorf("the act has no stream to write to: %+v", c)
				return base.Out{Exit: rc}
			}
			c.Stdout.Write([]byte("act output\n"))
			return base.Out{Exit: rc}
		}
		return real(c)
	}
	return ran
}

// The act writes to the streams of the caller themselves, not to a copy handed on at its end: what a process it
// leaves running prints later is not cut off, and the call does not wait for that process.
func TestDecPreActStreams(t *testing.T) {
	const act = "echo said; echo wrong >&2; exit 3"
	x := newDec(t)
	x.session()
	x.seed(decAct(act))
	var ran []base.Cmd
	real := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" {
			ran = append(ran, c)
		}
		return real(c)
	}
	r := DecPreAct(x.w, []string{"DP-7-1", "--", act})
	if len(ran) != 1 || ran[0].Stdout != x.w.Stdout || ran[0].Stderr != x.w.Stderr {
		t.Fatalf("the act was not started once on the caller's own streams: %+v", ran)
	}
	if r.Exit != 1 || r.Values["act_rc"] != "3" || !strings.HasSuffix(x.c.Stdout(), "\nsaid\nTIMED-ACT rc=3\n") || x.c.Stderr() != "wrong\n" {
		t.Errorf("exit %d %v, printed %q and %q", r.Exit, r.Values, x.c.Stdout(), x.c.Stderr())
	}
}

func TestDecPreActRerun(t *testing.T) {
	merge := "gh pr merge 5 --squash"
	for _, c := range []struct {
		label  string
		act    string
		rc     int // of the first run
		reruns bool
	}{
		{"a merge that failed runs again", merge, 1, true},
		{"a merge that succeeded does not", merge, 0, false},
		{"another act that failed does not", "deploy --now", 1, false},
	} {
		x := newDec(t)
		x.session()
		x.seed(decAct(c.act))
		orig := x.w.Run
		ran := x.stubActs(c.rc)
		r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", c.act)
		wantExit := 0
		if c.rc != 0 {
			wantExit = 1
		}
		if r.Exit != wantExit || len(*ran) != 1 || (*ran)[0] != c.act || !strings.Contains(out, "act output\n") {
			t.Fatalf("%s: first run exit %d, ran %q\n%s", c.label, r.Exit, *ran, out)
		}
		after := x.get(x.pending)
		*ran = nil
		x.w.Run = orig
		again := x.stubActs(0)
		r, out, _ = x.run(DecPreActVerb, "DP-7-1", "--", c.act)
		got := x.get(x.pending)
		if c.reruns {
			if r.Exit != 0 || r.Values["outcome"] != DecReleased || len(*again) != 1 || (*again)[0] != c.act ||
				strings.Count(got, "**Act check:**") != 2 || strings.Count(got, "**Act result:**") != 2 || !strings.Contains(got, "rc=1\n") {
				t.Errorf("%s: exit %d %v, ran %q\n%s\n%s", c.label, r.Exit, r.Values, *again, out, got)
			}
			// The merge went through: a third run is spent.
			if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", c.act); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || len(*again) != 1 {
				t.Errorf("%s: a run after the merge went through: exit %d %v, ran %q", c.label, r.Exit, r.Values, *again)
			}
			continue
		}
		if r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || len(*again) != 0 || got != after {
			t.Errorf("%s: exit %d %v, ran %q", c.label, r.Exit, r.Values, *again)
		}
	}
}

// A reply the capture hook records while the steering check is out is read: the histories are read again
// after the check answers.
func TestDecReplyDuringTheCheck(t *testing.T) {
	reply := DecHistFormat(decReqEntry("2030-01-02T03:04:00Z", "(none)", "no, stop", "- Pending decision: DP-7-1"))
	for _, c := range []struct {
		label string
		verb  string
		lines []string
		args  []string
	}{
		{"pre-act", DecPreActVerb, decAct("touch ran"), []string{"--", "touch ran"}},
		{"proceed", DecProceedVerb, nil, []string{"--dir", "", "--release", "HOLD", "key"}},
	} {
		for _, during := range []bool{true, false} {
			x := newDec(t)
			x.session()
			x.seed(c.lines)
			before := x.get(x.pending)
			x.answer = func(int, []string) base.Result {
				if during {
					x.put(HistoryRequestsPath(x.w), reply)
				}
				return decSays(0, decTestMatch)
			}
			args := append([]string{"DP-7-1"}, c.args...)
			if c.verb == DecProceedVerb {
				args[2] = x.dir
			}
			r, out, _ := x.run(c.verb, args...)
			if during {
				if r.Exit != 1 || r.Values["outcome"] != DecAnswered || r.Values["reply"] != "no, stop" || x.exists("ran") || x.get(x.pending) != before {
					t.Errorf("%s, a reply during the check: exit %d %v, ran %v\n%s", c.label, r.Exit, r.Values, x.exists("ran"), out)
				}
			} else if r.Exit != 0 || r.Values["outcome"] != DecReleased {
				t.Errorf("%s, no reply: exit %d %v\n%s", c.label, r.Exit, r.Values, out)
			}
		}
	}
	// A history that turns unreadable while the check is out: the question was not answered.
	x := newDec(t)
	x.session()
	x.seed(decAct("touch ran"))
	x.answer = func(int, []string) base.Result {
		os.MkdirAll(HistoryRequestsPath(x.w), 0o755)
		return decSays(0, decTestMatch)
	}
	if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran"); r.Exit != 1 || r.Values["outcome"] != DecUnverifiable || x.exists("ran") {
		t.Errorf("a history unreadable after the check: exit %d %v", r.Exit, r.Values)
	}
	// arm reads them again for every decision it asks about.
	x = newDec(t)
	checked := []string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH"}
	x.put(x.pending, decEntryText("## E DP-7-1 2030-01-01T00:00:00Z", decTimed("DP-7-1", checked...)...)+
		decEntryText("## E DP-7-2 2030-01-01T00:00:00Z", decTimed("DP-7-2", checked...)...))
	x.answer = func(n int, _ []string) base.Result {
		if n == 2 {
			x.put(HistoryRequestsPath(x.w), DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", "not that one", "- Pending decision: DP-7-2")))
		}
		return decSays(0, decTestMatch)
	}
	if r, out, _ := x.run(DecArmVerb, "--dir", x.dir); r.Exit != 1 || r.Values["examined"] != "2" || r.Values["failed"] != "1" {
		t.Errorf("arm, a reply to the second decision during its check: exit %d %v\n%s", r.Exit, r.Values, out)
	}
}

// replaceLine rewrites one line of the escalation file, as another writer would.
func (x *dw) replaceLine(old, new string) {
	x.t.Helper()
	text := x.get(x.pending)
	if !strings.Contains(text, old) {
		x.t.Fatalf("no line %q to replace", old)
	}
	if err := os.WriteFile(x.pending, []byte(strings.Replace(text, old, new, 1)), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

// A crossing edit that changes what the decision was made on: nothing is written and no act runs.
func TestDecCrossingEditMovesTheDecision(t *testing.T) {
	for _, c := range []struct {
		label    string
		old, new string
	}{
		{"the act", "**Irreversible act:** `touch ran`", "**Irreversible act:** `touch other`"},
		{"the performer", "**Act performer:** lead", "**Act performer:** operator"},
		{"the time", "**Proceeds at:** 2030-01-02T03:00:00Z", "**Proceeds at:** 2030-01-02T09:00:00Z"},
		{"the status", "**Status:** DECIDED_AUTONOMOUSLY", "**Status:** RESOLVED"},
		{"the window", "**Veto window:** open " + decTestDash + " DP-7-1", "**Veto window:** closed " + decTestDash + " DP-7-1"},
		{"not taken", "**Act performer:** lead", "**Act performer:** lead\n**Not taken:** dropped"},
		{"the step it was filed at", "**Filed at step:** requirements.md", "**Filed at step:** stories.md"},
		{"an undo command", "**Act performer:** lead", "**Act performer:** lead\n**Reversible:** `git revert abc`"},
		{"its header", decTestHead, decTestHead + " (refiled)"},
	} {
		x := newDec(t)
		x.session()
		x.seed(decAct("touch ran"))
		x.crossing(func(read int) {
			if read == 2 {
				x.replaceLine(c.old, c.new)
			}
		})
		r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran")
		if got := x.get(x.pending); r.Exit != 2 || r.Values["outcome"] != DecUnverifiable || x.exists("ran") || strings.Contains(got, "Act check") {
			t.Errorf("pre-act with %s changed under it: exit %d %v, ran %v\n%s", c.label, r.Exit, r.Values, x.exists("ran"), out)
		}
	}
	// An edit elsewhere in the same entry, and one in another entry, do not stop the act.
	for _, edit := range []func(x *dw){
		func(x *dw) {
			x.replaceLine("**Act performer:** lead", "**Act performer:** lead\nA note the lead added.")
		},
		func(x *dw) { x.appendTo("## E-9\nanother entry\n") },
	} {
		x := newDec(t)
		x.session()
		x.seed(decAct("touch ran"))
		x.crossing(func(read int) {
			if read == 2 {
				edit(x)
			}
		})
		if r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran"); r.Exit != 0 || !x.exists("ran") {
			t.Errorf("pre-act with a harmless crossing edit: exit %d\n%s", r.Exit, out)
		}
	}
	// proceed: a value that ships appears during --release NONE.
	x := newDec(t)
	x.seed(nil)
	x.crossing(func(read int) {
		if read == 2 {
			x.replaceLine("**Proceeds at:** 2030-01-02T03:00:00Z", "**Proceeds at:** 2030-01-02T03:00:00Z\n**Ships value:** price")
		}
	})
	if r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "NONE"); r.Exit != 2 || strings.Contains(x.get(x.pending), "Proceeded") {
		t.Errorf("proceed NONE with a shipping value added under it: exit %d %v\n%s", r.Exit, r.Values, out)
	}
}

// The line goes into the entry the reader takes for the decision, never to a window line that is no entry's.
func TestDecEntryInsertOnlyIntoTheDecisionsEntry(t *testing.T) {
	win := "**Veto window:** open " + decTestDash + " DP-7-1"
	own := decEntryText("## E-1", decTimed("DP-7-1")...)
	want := strings.Replace(own, "03:00:00Z\n", "03:00:00Z\nL\n", 1)
	for _, c := range []struct {
		label  string
		before string
	}{
		{"the same window line above the first header", "# Pending\n" + win + "\n**Proceeds at:** x\n\n"},
		{"a second window line in an earlier entry of another decision", decEntryText("## E-0", append(decTimed("DP-6-6"), win, "**Proceeds at:** y")...)},
	} {
		out, ok := DecEntryInsert([]byte(c.before+own), "DP-7-1", "L")
		if !ok || string(out) != c.before+want {
			t.Errorf("%s: %v\n%s", c.label, ok, out)
		}
	}
	if _, ok := DecEntryInsert([]byte(own+strings.Replace(own, "E-1", "E-2", 1)), "DP-7-1", "L"); ok {
		t.Error("a line was inserted where two entries are the decision")
	}
	// Through the verb: the act runs once, however the file is laid out.
	x := newDec(t)
	x.session()
	x.put(x.pending, "# Pending\n"+win+"\n\n"+decEntryText(decTestHead, decTimed("DP-7-1", decAct("echo x >> ran")...)...))
	x.run(DecPreActVerb, "DP-7-1", "--", "echo x >> ran")
	r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", "echo x >> ran")
	if got := x.get("ran"); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || got != "x\n" {
		t.Errorf("a second pre-act: exit %d %v, the act ran %q", r.Exit, r.Values, got)
	}
}

// seedWith writes DP-7-1's entry with one of its standard lines replaced ("" drops the line).
func (x *dw) seedWith(old, new string, extra ...string) {
	x.t.Helper()
	var lines []string
	hit := false
	for _, l := range decTimed("DP-7-1", extra...) {
		if strings.HasPrefix(l, old) {
			hit = true
			if new == "" {
				continue
			}
			l = new
		}
		lines = append(lines, l)
	}
	if !hit {
		x.t.Fatalf("no line starts %q", old)
	}
	x.put(x.pending, "# Pending\n\n"+decEntryText(decTestHead, lines...))
}

// A result line belongs to the check above it.
func TestDecActResultBelongsToItsCheck(t *testing.T) {
	merge := "gh pr merge 5"
	text := decEntryText("## E", decTimed("DP-7-1", "**Irreversible act:** `"+merge+"`", "**Act performer:** lead",
		"**Act check:** T1 MATCH "+merge, "**Act result:** T1 rc=1", "**Act check:** T2 MATCH "+merge)...)
	e := DecEntriesParse("f", []byte(text))[0]
	if e.ActResult != "" || decMayRerun(merge, e) || decActFailed(e) {
		t.Errorf("a second check with no result of its own: result %q, may rerun %v, failed %v", e.ActResult, decMayRerun(merge, e), decActFailed(e))
	}
	e = DecEntriesParse("f", []byte(text+"**Act result:** T2 rc=1\n"))[0]
	if e.ActResult != "T2 rc=1" || !decMayRerun(merge, e) || !decActFailed(e) {
		t.Errorf("a second check that failed: %+v", e)
	}
	// Through the verbs: the merge failed, ran again, and its second result could not be written. A third
	// run is refused, and arm asks about the decision instead of calling it failed.
	x := newDec(t)
	x.session()
	x.seed(decAct(merge))
	orig := x.w.Run
	x.stubActs(1)
	x.run(DecPreActVerb, "DP-7-1", "--", merge)
	x.w.Run = orig
	again := x.stubActs(0)
	x.crossing(func(read int) {
		if read >= 3 {
			x.appendTo("edit\n")
		}
	})
	r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", merge)
	if r.Exit != 0 || r.Values["result_recorded"] != "no" || len(*again) != 1 {
		t.Fatalf("the second run: exit %d %v, ran %q\n%s", r.Exit, r.Values, *again, out)
	}
	x.crossing(nil)
	if r, _, _ := x.run(DecPreActVerb, "DP-7-1", "--", merge); r.Exit != 1 || r.Values["token"] != "TIMED-SPENT" || len(*again) != 1 {
		t.Errorf("a third run: exit %d %v, ran %q", r.Exit, r.Values, *again)
	}
	x.calls = nil
	if r, _, _ := x.run(DecArmVerb, "--dir", x.dir); r.Values["act_failed"] != "0" || r.Values["examined"] != "1" || len(x.calls) != 1 {
		t.Errorf("arm on a second check with no result: %v, %d calls", r.Values, len(x.calls))
	}
}

func TestDecHistRead(t *testing.T) {
	x := newDec(t)
	req, ans := HistoryRequestsPath(x.w), HistoryAnswersPath(x.w)
	if _, err := DecHistRead(x.w, req); err == nil {
		t.Error("a history that is not there was read")
	}
	answer := DecHistFormat(decAnsEntry("2030-01-02T03:04:30Z", "q?", "an answer"))
	x.put(req, DecHistFormat(decReqEntry("2030-01-02T03:05:00Z", "(none)", "mine\n"+strings.TrimSuffix(answer, "\n")+"end")))
	quoted := func(l DecHistList) int {
		n := 0
		for _, e := range l.Entries {
			_, q := decLinesOf(e)
			n += len(q)
		}
		return n
	}
	if l, err := DecHistRead(x.w, req); err != nil || !l.Whole || len(l.Entries) != 1 || quoted(l) != 0 {
		t.Errorf("requests with no answers beside them: %v %+v", err, l)
	}
	x.put(ans, answer)
	if l, err := DecHistRead(x.w, req); err != nil || len(l.Entries) != 1 || quoted(l) != 10 {
		t.Errorf("requests beside the answers they quote: %v, %d quoted", err, quoted(l))
	}
	if l, err := DecHistRead(x.w, ans); err != nil || len(l.Entries) != 1 || l.Entries[0].Body != "an answer" {
		t.Errorf("the answers history: %v %+v", err, l)
	}
	// A file of another name has no second history beside it.
	other := filepath.Join(filepath.Dir(req), "copy.md")
	x.put(other, x.get(req))
	if l, err := DecHistRead(x.w, other); err != nil || quoted(l) != 0 {
		t.Errorf("a file of another name: %v, %d quoted", err, quoted(l))
	}
	// The second history is there and cannot be read.
	os.Remove(ans)
	os.MkdirAll(ans, 0o755)
	if _, err := DecHistRead(x.w, req); err == nil || !strings.Contains(err.Error(), HistoryAnswersName) {
		t.Errorf("an unreadable second history: %v", err)
	}
	// An error made here names an odd path quoted, on one line.
	odd := filepath.Dir(req) + "/odd\nname"
	os.MkdirAll(odd+"/"+HistoryAnswersName, 0o755)
	x.put(odd+"/"+HistoryRequestsName, x.get(req))
	for _, p := range []string{odd + "/none", odd + "/" + HistoryRequestsName} {
		if _, err := DecHistRead(x.w, p); err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), `odd\nname`) {
			t.Errorf("%q: %q", p, err)
		}
	}
}

func TestDecEntryStatesAndTokens(t *testing.T) {
	proceeded := "**Proceeded:** 2030-01-02T03:01:00Z"
	// No Filed-at-step line: the class cannot be read.
	x := newDec(t)
	x.seedWith("**Filed at step:**", "", proceeded)
	if r, _ := x.verify(decHold...); r.Exit != 1 || r.Values["token"] != "TIMED-INCOMPLETE" || len(x.calls) != 0 {
		t.Errorf("no Filed at step: exit %d %v", r.Exit, r.Values)
	}
	// Filed at deploy validation WITH an undo command: an act that can be undone, read open.
	x = newDec(t)
	x.seedWith("**Filed at step:**", "**Filed at step:** deploy-validate.md", "**Reversible:** `git revert abc`", proceeded)
	if r, out := x.verify(decHold...); r.Exit != 0 || decHas(x.calls[0], "--binds-badged", decCannotUndo) || decCount(x.calls[0], "--binds") != 0 {
		t.Errorf("a deploy filing with an undo command: exit %d, asked %q\n%s", r.Exit, x.calls, out)
	}
	x = newDec(t)
	x.seedWith("**Filed at step:**", "**Filed at step:** deploy-validate.md", "**Reversible:** `git revert abc`", proceeded)
	x.answer = func(int, []string) base.Result { return decSays(1, "NOMATCH-NO-RECORDS") }
	if r, _ := x.verify(decHold...); r.Exit != 2 {
		t.Errorf("the same, could not ask: exit %d, want the open reading", r.Exit)
	}

	// Each token the steering check prints for "no" is a refusal carrying that token.
	for _, tok := range []string{"NOMATCH-EARLY", "NOMATCH-ACTED-EARLY", "NOMATCH-ENTRY", "NOMATCH-NO-RECOMMENDATION", "NOMATCH-NO-HEADING"} {
		x := newDec(t)
		x.seed([]string{proceeded})
		x.answer = func(int, []string) base.Result { return decSays(1, tok+" some words") }
		if r, _ := x.verify(decHold...); r.Exit != 1 || r.Values["outcome"] != DecRefused || r.Values["token"] != tok {
			t.Errorf("%s: exit %d %v", tok, r.Exit, r.Values)
		}
	}

	// Could not ask, read closed: exit 1, still unverifiable.
	for _, c := range []struct {
		label  string
		answer base.Result
		dir    string
	}{
		{"no records", decSays(1, "NOMATCH-NO-RECORDS"), ""},
		{"the check exited 2", decSays(2, ""), ""},
		{"another project's directory", decSays(0, decTestMatch), "other"},
	} {
		x := newDec(t)
		x.seed([]string{proceeded})
		x.answer = func(int, []string) base.Result { return c.answer }
		dir := x.dir
		if c.dir != "" {
			dir = filepath.Join(t.TempDir(), "-another-project")
			os.MkdirAll(dir, 0o755)
		}
		r, out, _ := x.run(DecVerifyVerb, "DP-7-1", "--dir", dir, "--closed", "--release", "HOLD", "key")
		if r.Exit != 1 || r.Values["outcome"] != DecUnverifiable {
			t.Errorf("%s, closed: exit %d %v\n%s", c.label, r.Exit, r.Values, out)
		}
	}

	// The steering check could not answer for a damaged line: its note is the reason, and it stands on one line.
	for _, closed := range []bool{false, true} {
		x := newDec(t)
		x.seed([]string{proceeded})
		const note = "line 2 of /talk/s.jsonl is damaged, and it can have held what refuses DP-7-1."
		basetest.Stub(t, DecSteeringVerb, func(w base.World, _ []string) base.Result {
			fmt.Fprintln(w.Stderr, note)
			return decSays(2, "")
		})
		args, exit, more := decHold, 2, ""
		if closed {
			args, exit, more = append([]string{"--closed"}, decHold...), 1, " (closed: only the operator's own words release this)"
		}
		r, out := x.verify(args...)
		if want := "TIMED-UNVERIFIABLE the steering check exited 2: " + note + more + "\n"; r.Exit != exit || r.Values["outcome"] != DecUnverifiable || !strings.Contains(out, want) {
			t.Errorf("a damaged line, closed %v: exit %d %v, want %q\n%s", closed, r.Exit, r.Values, want, out)
		}
	}

	// A transcript named through a link and a "..": the directory judged is the one the file read is in.
	// Another project's file reached through a link in ours is another project's; ours reached through a
	// link in theirs is ours.
	{
		x := newDec(t)
		x.seed([]string{proceeded})
		x.answer = func(int, []string) base.Result { return decSays(0, decTestMatch) }
		theirs := filepath.Join(t.TempDir(), "-another-project")
		for _, d := range []string{filepath.Join(theirs, "deep"), filepath.Join(x.dir, "deep")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		x.put(filepath.Join(theirs, "s.jsonl"), "{}\n")
		x.put(filepath.Join(x.dir, "s.jsonl"), "{}\n")
		if err := os.Symlink(filepath.Join(theirs, "deep"), filepath.Join(x.dir, "ln")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(x.dir, "deep"), filepath.Join(theirs, "ln")); err != nil {
			t.Fatal(err)
		}
		r, out, _ := x.run(DecVerifyVerb, "DP-7-1", "--transcript", x.dir+"/ln/../s.jsonl", "--closed", "--release", "HOLD", "key")
		if r.Exit != 1 || r.Values["outcome"] != DecUnverifiable {
			t.Errorf("another project's transcript through our link: exit %d %v\n%s", r.Exit, r.Values, out)
		}
		r, out, _ = x.run(DecVerifyVerb, "DP-7-1", "--transcript", theirs+"/ln/../s.jsonl", "--closed", "--release", "HOLD", "key")
		if r.Values["outcome"] == DecUnverifiable {
			t.Errorf("our transcript through their link: exit %d %v\n%s", r.Exit, r.Values, out)
		}
	}
	for path, want := range map[string]string{
		"/a/ln/../" + HistoryRequestsName: "/a/ln/../" + HistoryAnswersName,
		"/a/ln/../" + HistoryAnswersName:  "/a/ln/../" + HistoryRequestsName,
		HistoryRequestsName:               "./" + HistoryAnswersName,
		"/" + HistoryRequestsName:         "/" + HistoryAnswersName,
		"/a/other.md":                     "",
	} {
		if got, _ := decHistBeside(path); got != want {
			t.Errorf("decHistBeside(%q) = %q, want %q", path, got, want)
		}
	}

	// The authorization directory cannot be listed: the one-record rule could not be checked.
	x = newDec(t)
	x.seed([]string{proceeded})
	x.put(OutputPath(x.w, decAuthDir), "a file where the directory belongs")
	if r, _ := x.verify(decHold...); r.Exit != 2 || r.Values["outcome"] != DecUnverifiable || len(x.calls) != 0 {
		t.Errorf("an authorization directory that cannot be listed: exit %d %v", r.Exit, r.Values)
	}
	// A file there of another name is no authorization file.
	x = newDec(t)
	x.seed([]string{proceeded}, decEntryText("## Story 4 resolved", "**Status:** RESOLVED", "**Timed decision:** DP-7-1"))
	x.put(filepath.Join(OutputPath(x.w, decAuthDir), "g.authorization.md.bak"), "timed_decision: DP-7-1\n")
	if r, out := x.verify(decHold...); r.Exit != 0 {
		t.Errorf("a file that only looks like an authorization file: exit %d\n%s", r.Exit, out)
	}
	// An entry and the scope confirmation: two records.
	x.put(SnapshotPath(x.w), "# Snapshot\n\n- **scope_confirmed_cite**: `DP-7-1`\n")
	if r, _ := x.verify(decHold...); r.Exit != 1 || r.Values["token"] != "TIMED-REUSED" {
		t.Errorf("an entry and the scope confirmation: exit %d %v", r.Exit, r.Values)
	}
}

func TestDecPreActAndProceedRefusals(t *testing.T) {
	named := decEntryText("## Story 4 resolved", "**Status:** RESOLVED", "**Timed decision:** DP-7-1")
	for _, c := range []struct {
		label string
		seed  func(x *dw)
		token string
	}{
		{"an unbound entry", func(x *dw) { x.seed(decAct("touch ran", "**Unbound:** no program reads this decision")) }, "TIMED-UNBOUND"},
		{"a reversed entry", func(x *dw) { x.seed(decAct("touch ran", "**Reversed:** by the operator")) }, "TIMED-REVERSED"},
		{"a decision two records name", func(x *dw) {
			x.seed(decAct("touch ran"), named, strings.Replace(named, "Story 4", "Story 5", 1))
		}, "TIMED-REUSED"},
		{"no readable time", func(x *dw) { x.seedWith("**Proceeds at:**", "**Proceeds at:** soon", decAct("touch ran")...) }, "TIMED-INCOMPLETE"},
	} {
		x := newDec(t)
		x.session()
		c.seed(x)
		before := x.get(x.pending)
		r, out, _ := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran")
		if r.Exit != 1 || r.Values["token"] != c.token || x.exists("ran") || x.get(x.pending) != before || len(x.calls) != 0 {
			t.Errorf("pre-act on %s: exit %d %v, ran %v, %d calls\n%s", c.label, r.Exit, r.Values, x.exists("ran"), len(x.calls), out)
		}
	}
	operators := []string{"**Irreversible act:** deploy the site", "**Act performer:** operator"}
	// The operator performs the act: proceed releases it, bound to the act and the warning.
	x := newDec(t)
	x.seed(operators)
	r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key")
	if r.Exit != 0 || !strings.Contains(x.get(x.pending), "**Proceeded:** 2030-01-02T03:04:05Z\n") ||
		!decHas(x.calls[0], "--binds", "deploy the site") || !decHas(x.calls[0], "--binds-badged", decCannotUndo) {
		t.Errorf("proceed where the operator acts: exit %d, asked %q\n%s", r.Exit, x.calls, out)
	}
	// The same decision, read closed because its act cannot be undone.
	x = newDec(t)
	x.seed(operators)
	x.answer = func(int, []string) base.Result { return decSays(1, "NOMATCH-NO-RECORDS") }
	if r, _, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key"); r.Exit != 1 || r.Values["outcome"] != DecUnverifiable {
		t.Errorf("proceed where the operator acts, could not ask: exit %d %v", r.Exit, r.Values)
	}
	// NONE is refused for an act that cannot be undone.
	x = newDec(t)
	x.seed(operators)
	before := x.get(x.pending)
	if r, _, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "NONE"); r.Exit != 1 || r.Values["token"] != "TIMED-UNBOUND" || x.get(x.pending) != before || len(x.calls) != 0 {
		t.Errorf("proceed NONE on an act that cannot be undone: exit %d %v", r.Exit, r.Values)
	}

	// Crossing edits that settle the decision another way.
	for _, c := range []struct {
		label string
		verb  string
		line  string
		token string
	}{
		{"proceed, marked unbound under it", DecProceedVerb, "**Unbound:** no program reads this decision", "TIMED-UNBOUND"},
		{"pre-act, marked unbound under it", DecPreActVerb, "**Unbound:** no program reads this decision", "TIMED-UNBOUND"},
		{"pre-act, reversed under it", DecPreActVerb, "**Reversed:** by the operator", "TIMED-REVERSED"},
	} {
		x := newDec(t)
		x.session()
		args := []string{"DP-7-1", "--dir", x.dir, "--release", "HOLD", "key"}
		if c.verb == DecPreActVerb {
			x.seed(decAct("touch ran"))
			args = []string{"DP-7-1", "--", "touch ran"}
		} else {
			x.seed(nil)
		}
		x.crossing(func(read int) {
			if read == 2 {
				x.insertLine(c.line)
			}
		})
		r, out, _ := x.run(c.verb, args...)
		if got := x.get(x.pending); r.Exit != 1 || r.Values["token"] != c.token || x.exists("ran") || strings.Contains(got, "Act check") || strings.Contains(got, "**Proceeded:**") {
			t.Errorf("%s: exit %d %v, ran %v\n%s", c.label, r.Exit, r.Values, x.exists("ran"), out)
		}
	}
}

func TestDecRepliesThroughVerify(t *testing.T) {
	proceeded := []string{"**Proceeded:** 2030-01-02T03:01:00Z"}
	tagged := func(at, body string) string {
		return DecHistFormat(decReqEntry(at, "(none)", body, "- Pending decision: DP-7-1"))
	}
	for _, c := range []struct {
		label    string
		requests string
		answers  string
		reply    string
	}{
		{"an answer whose body names the decision", "", DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "something else", "I mean DP-7-1: go")), "I mean DP-7-1: go"},
		{"the newer is the captured answer", tagged("2030-01-02T02:30:00Z", "typed first"), DecHistFormat(decAnsEntry("2030-01-02T02:40:00Z", "DP-7-1?", "answered second")), "answered second"},
		{"the newer is the typed reply", tagged("2030-01-02T02:40:00Z", "typed second"), DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "DP-7-1?", "answered first")), "typed second"},
	} {
		x := newDec(t)
		x.seed(proceeded)
		if c.requests != "" {
			x.put(HistoryRequestsPath(x.w), c.requests)
		}
		x.put(HistoryAnswersPath(x.w), c.answers)
		if r, out := x.verify(decHold...); r.Exit != 1 || r.Values["outcome"] != DecAnswered || r.Values["reply"] != c.reply {
			t.Errorf("%s: exit %d %v\n%s", c.label, r.Exit, r.Values, out)
		}
	}
}

func TestDecArmAfterTheLastGateAndAlso(t *testing.T) {
	checked := []string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH"}
	for _, c := range []struct {
		due      string
		examined string
	}{{"2030-01-02T02:00:01Z", "1"}, {"2030-01-02T01:59:59Z", "0"}} {
		x := newDec(t)
		x.seedWith("**Proceeds at:**", "**Proceeds at:** "+c.due, checked...)
		x.put(GatelogMetricsPath(x.w), `{"gate":"b","ts":"2030-01-02T02:00:00Z"}`+"\n")
		if r, out, _ := x.run(DecArmVerb, "--dir", x.dir); r.Exit != 0 || r.Values["examined"] != c.examined {
			t.Errorf("due %s against a gate at 02:00:00: exit %d %v\n%s", c.due, r.Exit, r.Values, out)
		}
	}
	x := newDec(t)
	x.seed(checked)
	x.run(DecArmVerb, "--dir", x.dir, "--also", "CO-3")
	if len(x.calls) != 1 || !decHas(x.calls[0], "--binds-badged", "CO-3") {
		t.Errorf("arm with --also asked %q", x.calls)
	}
}

// The entries of the open-and-due table, each quoting a route: the route reader takes the timed decisions
// that were not reversed, whatever else closed them.
func TestDecRouteOverEntryStates(t *testing.T) {
	route := "ROUTE next S7"
	for _, c := range []struct {
		label string
		extra []string
		found bool
	}{
		{"waiting", nil, true},
		{"proceeded", []string{"**Proceeded:** p"}, true},
		{"not taken", []string{"**Not taken:** dropped"}, true},
		{"reversed", []string{"**Reversed:** r"}, false},
	} {
		es := DecEntriesParse("f", []byte(decEntryText("## E", decTimed("DP-7-1", append(c.extra, route)...)...)))
		if _, ok := DecEntryRoute(es, "next", "S7"); ok != c.found {
			t.Errorf("%s: found %v", c.label, ok)
		}
		if _, ok := DecEntryRoute(es, "retro", "S7"); ok {
			t.Errorf("%s: the other route was found", c.label)
		}
	}
	if _, ok := DecEntryRoute(DecEntriesParse("f", []byte(decEntryText("## E", "**Status:** OPEN", route))), "next", "S7"); ok {
		t.Error("an entry that is no timed decision gave a route")
	}
}

// An escalation file that is a link is written where it leads, and stays a link.
func TestDecWriteThroughALink(t *testing.T) {
	x := newDec(t)
	x.seed(nil)
	real := filepath.Join(x.w.Root, "kept", "pending-real.md")
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(x.pending, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, x.pending); err != nil {
		t.Fatal(err)
	}
	r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "HOLD", "key")
	st, err := os.Lstat(x.pending)
	b, _ := os.ReadFile(real)
	if r.Exit != 0 || err != nil || st.Mode()&os.ModeSymlink == 0 || !strings.Contains(string(b), "**Proceeded:** 2030-01-02T03:04:05Z\n") {
		t.Errorf("proceed on a linked file: exit %d, mode %v\n%s\n%s", r.Exit, st.Mode(), out, b)
	}
}

// A path with ".." after a link names the file the system opens, for the reads and for the write: the
// ".." climbs from where the link leads. The file beside the link, which the path is once its ".." is
// taken as text, is neither read nor written.
func TestDecWriteLandsInTheFileRead(t *testing.T) {
	x := newDec(t)
	x.session()
	x.seed(decAct("echo x >> ran"))
	far := filepath.Join(t.TempDir(), "far")
	if err := os.MkdirAll(filepath.Join(far, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(far, "deep"), filepath.Join(filepath.Dir(x.pending), "lnk")); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(far, filepath.Base(x.pending))
	if err := os.Rename(x.pending, real); err != nil {
		t.Fatal(err)
	}
	const beside = "the file beside the link: no entry here\n"
	if err := os.WriteFile(x.pending, []byte(beside), 0o644); err != nil {
		t.Fatal(err)
	}
	via := filepath.Dir(x.pending) + "/lnk/../" + filepath.Base(x.pending)
	r1, out, _ := x.run(DecPreActVerb, "DP-7-1", "--pending", via, "--", "echo x >> ran")
	r2, _, _ := x.run(DecPreActVerb, "DP-7-1", "--pending", via, "--", "echo x >> ran")
	written, err := os.ReadFile(real)
	if r1.Exit != 0 || r2.Exit != 1 || r2.Values["token"] != "TIMED-SPENT" || x.get("ran") != "x\n" || err != nil ||
		strings.Count(string(written), "**Act check:**") != 1 || x.get(x.pending) != beside {
		t.Errorf("exits %d and %d %v, the act ran %q, the file the link leads to: %v\n%s\nbeside the link: %q\n%s",
			r1.Exit, r2.Exit, r2.Values, x.get("ran"), err, written, x.get(x.pending), out)
	}
}

// The directory the project's worktrees share is asked of git once for all the decisions an arm checks. An answer git did
// not give is asked for again.
func TestDecArmAsksForTheSharedDirectoryOnce(t *testing.T) {
	entry := func(id string) string {
		return decEntryText("## E "+id+" 2030-01-01T00:00:00Z", decTimed(id, "**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH")...)
	}
	for _, c := range []struct {
		name  string
		fails int // so many first questions get no answer
		want  int
	}{{"git answers", 0, 1}, {"git does not answer at first", 1, 2}} {
		x := newDec(t)
		x.put(x.pending, entry("DP-7-1")+entry("DP-7-2")+entry("DP-7-3"))
		x.answer = func(int, []string) base.Result { return decSays(0, decTestMatch) }
		asked, run := 0, x.w.Run
		x.w.Run = func(cmd base.Cmd) base.Out {
			if slices.Contains(cmd.Argv, "--git-common-dir") {
				if asked++; asked <= c.fails {
					return base.Out{Exit: 128}
				}
			}
			return run(cmd)
		}
		if r, out, _ := x.run(DecArmVerb, "--dir", x.dir); r.Exit != 0 || r.Values["examined"] != "3" || asked != c.want {
			t.Errorf("%s: exit %d %v, git was asked %d times, want %d\n%s", c.name, r.Exit, r.Values, asked, c.want, out)
		}
	}
}

// A decision whose act no call of the transcript dates names the call to run, whole.
func TestDecVerifyNamesTheActCall(t *testing.T) {
	const said = "the window has passed, so run "
	for _, c := range []struct {
		label, call string
		seed, rel   []string
		others      []string
	}{
		{"proceed", "`scripts/ai-dlc/go/ai-dlc decision proceed DP-7-1 --release HOLD key` now", []string{"**Proceeded:** 2030-01-02T03:01:00Z"}, decHold, nil},
		{"proceed", "`scripts/ai-dlc/go/ai-dlc decision proceed DP-7-1 --release HOLD 'a key'` now", []string{"**Proceeded:** 2030-01-02T03:01:00Z"}, []string{"--release", "HOLD", "a key"}, nil},
		{"proceed", "`scripts/ai-dlc/go/ai-dlc decision proceed DP-7-1 --release <KIND> <target>...` now", []string{"**Proceeded:** 2030-01-02T03:01:00Z"}, []string{"--release", "ENTRY", "## E-2 a call"},
			[]string{decEntryText("## E-2 a call", "**Status:** RESOLVED", "**Timed decision:** DP-7-1")}},
		{"pre-act", "`scripts/ai-dlc/go/ai-dlc decision pre-act DP-7-1` now", []string{"**Irreversible act:** `git rm -- x`", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH git rm -- x"}, decHold, nil},
	} {
		x := newDec(t)
		x.seed(c.seed, c.others...)
		x.answer = func(int, []string) base.Result { return decSays(0, "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z") }
		want := "TIMED-NOT-PROCEEDED no successful `decision " + c.label + " DP-7-1` call is in the transcript; " + said + c.call
		if r, out := x.verify(c.rel...); r.Exit != 1 || !strings.Contains(out, want+"\n") {
			t.Errorf("%s: exit %d, want %q in\n%s", c.label, r.Exit, want, out)
		}
	}
}
