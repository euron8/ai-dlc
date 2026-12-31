package checks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The wide set is every blank either locale knows, and U+0085 beside them.
func TestEscWideBlanks(t *testing.T) {
	n := 0
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		in := strings.ContainsRune(escBlanksWide, r)
		if in {
			n++
		}
		if want := base.IsSpaceEither(r) || r == 0x85; in != want {
			t.Errorf("%U: in the wide set %v, want %v", r, in, want)
		}
	}
	if n < 20 {
		t.Errorf("the wide set holds %d characters: it was not read", n)
	}
}

// What names an entry whose heading ends in a blank outside the plain set cannot be told: every form refuses the
// file, naming the line, whatever the entry's status and whichever sprint its heading names. The same heading
// without that blank, or with it inside, is judged.
func TestEscHeadingThatEndsInAWideBlank(t *testing.T) {
	basetest.Beside(t)
	const at = "2029-01-01T00:00:00Z"
	for _, title := range []string{"S49 live waiver", "live waiver of no sprint"} {
		live := suppressEntry(title, "5", "3", at)
		good := strings.Replace(live, "\"go on\" "+at, escTestSaidAt+" | \""+escTestSaid+"\"", 1)
		if good == live {
			t.Fatal("the citation was not put in")
		}
		wide := func(text, end string) string { return strings.Replace(text, title+"\n", title+end+"\n", 1) }
		for name, c := range map[string]struct {
			text string
			exit int
		}{
			"plain, short citation":              {live, 1},
			"plain, good citation":               {good, 0},
			"plain blanks at the end":            {wide(good, " \t"), 0},
			"a wide blank inside":                {strings.Replace(good, title, title+"\u2003x", 1), 0},
			"a wide blank at the end":            {wide(live, "\u2003"), 2},
			"an ideographic one, good citation":  {wide(good, "\u3000"), 2},
			"a wide blank before a plain one":    {wide(live, "\u2028 "), 2},
			"a next-line character":              {wide(live, "\u0085"), 2},
			"a wide one, plain blanks before it": {wide(live, "  \u1680"), 2},
		} {
			for _, side := range []string{"file", "archive"} {
				w, _, dir := escTestWorld(t)
				stubPut(t, w, suppressLedger, "")
				p := escTestPending(w.Root)
				if side == "archive" {
					escTestPut(t, p, escTestEntry("## S50 a", "RESOLVED", escTestCite))
					p = escArchiveBeside(p)
				}
				escTestPut(t, p, c.text)
				res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
				if res.Exit != c.exit {
					t.Errorf("%q in the %s, %s: exit %d, want %d", title, side, name, res.Exit, c.exit)
				}
			}
		}
	}
	// The refusal is this rule's own: no suppression is asked about here.
	for _, status := range []string{"RESOLVED", "HARD_BLOCK"} {
		for end, want := range map[string]int{"": 0, "\u205f": 2} {
			text := escTestEntry("## S50 a", "RESOLVED", escTestCite) + escTestEntry("## S49 b"+end, status, escTestCite)
			w, c, dir := escTestWorld(t)
			escTestPut(t, escTestPending(w.Root), text)
			for _, args := range [][]string{{"accepted"}, {"sprint", "50", "--dir", dir}} {
				if res := EscResolution(w, args); res.Exit != want {
					t.Errorf("%s, ending %q, %q: exit %d, want %d", status, end, args[0], res.Exit, want)
				}
			}
			if want == 2 && !strings.Contains(c.Stderr(), "line 5: the heading ends in a blank") {
				t.Errorf("the refusal does not name the line: %q", c.Stderr())
			}
			if ans := EscAuditPast(w, []byte(text), []string{escTestPending(w.Root)}, "abc"); ans.Exit != want {
				t.Errorf("%s, ending %q, the audit's question: exit %d, want %d", status, end, ans.Exit, want)
			}
		}
	}
}

// A control byte that is no blank is not text: no form judges the file.
func TestEscControlByte(t *testing.T) {
	basetest.Beside(t)
	for b, want := range map[string]int{"\x01": 2, "\x1f": 2, "\x1b": 2, "\x7f": 2, "\v": 0, "\f": 0, "\t": 0} {
		text := escTestEntry("## 2030-01-01 S50 a", "RESOLVED", escTestCite, "te"+b+"xt")
		w, _, dir := escTestWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, text)
		for _, args := range [][]string{{"accepted"}, {"sprint", "50", "--dir", dir}} {
			if res := EscResolution(w, args); res.Exit != want {
				t.Errorf("%q, %q: exit %d, want %d", b, args[0], res.Exit, want)
			}
		}
		w, _ = escTestStatusWorld(t)
		p = escTestPending(w.Root)
		escTestPut(t, p, text)
		for _, verb := range []func(base.World, []string) base.Result{EscStatus, EscOpen} {
			if res := verb(w, []string{p}); res.Exit != want {
				t.Errorf("%q under a status verb: exit %d, want %d", b, res.Exit, want)
			}
		}
	}
}

// An inline entry with an empty id is judged like any other and owns its opening line alone: the lines under it
// stay the dated entry's.
func TestEscInlineEntryWithAnEmptyID(t *testing.T) {
	inline := func(id, word string) string { return "**[" + id + "]** S" + "tatus: " + word + "\n" }
	head := "## 2030-01-01 S50 a\n"
	tail := escTestStatus + "HARD_BLOCK\nmore\n"
	for _, c := range []struct {
		text  string
		exit  int
		lines string // of the inline row
	}{
		{head + inline("", "RESOLVED") + tail, 0, "2-2"},
		{head + inline("A", "RESOLVED") + tail, 0, "2-4"},
		{head + inline("", "BOGUS") + tail, 1, "2-2"},
		{head + inline("", "") + tail, 1, "2-2"},
	} {
		w, _ := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, c.text)
		out, res := escTestEntries(w, p)
		if res.Exit != c.exit || !strings.Contains(out, "ENTRY\t"+c.lines+"\t") ||
			!strings.Contains(out, "ENTRY\t1-4\tHARD_BLOCK\topen\t") {
			t.Errorf("%q: exit %d printed %q; want %d, the inline row at %s and the dated one whole", c.text, res.Exit, out, c.exit, c.lines)
		}
	}
}

// A sprint is compared as its digits: a number past what a machine word holds names itself and no other.
func TestEscSprintNumberOfAnySize(t *testing.T) {
	const big = "18446744073709551616" // 2 to the 64th
	for header, want := range map[string]bool{"## S" + big + " x": true, "## S0 x": false, "## S" + big + "0 x": false, "## S18446744073709551615 x": false} {
		if got := escNamesSprint(header, escSprintNumber("S"+big)); got != want {
			t.Errorf("%q names sprint %s: %v, want %v", header, big, got, want)
		}
	}
	w, _, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S"+big+" a", "RESOLVED"))
	for sprint, want := range map[string]int{big: 1, "0": 0, "18446744073709551615": 0} {
		if res := EscResolution(w, []string{"sprint", sprint, "--dir", dir}); res.Exit != want {
			t.Errorf("sprint %s: exit %d, want %d", sprint, res.Exit, want)
		}
	}
}

// escTestOneLine fails when a text printed holds the odd name raw: each line must open with one of the words given.
func escTestOneLine(t *testing.T, what, printed string, opens ...string) {
	t.Helper()
	if printed == "" {
		t.Errorf("%s: nothing was printed", what)
	}
	for _, line := range strings.Split(strings.TrimSuffix(printed, "\n"), "\n") {
		ok := false
		for _, o := range opens {
			ok = ok || strings.HasPrefix(line, o)
		}
		if !ok {
			t.Errorf("%s: a line of its own: %q in %q", what, line, printed)
		}
	}
}

// A file name that holds a line end is printed quoted, wherever a rule names it.
func TestEscOddNamesArePrintedQuoted(t *testing.T) {
	basetest.Beside(t)
	const odd = "a\nPASS b"
	st := escTestStatus
	sound := "## 2030-01-01 S50 a\n" + st + "HARD_BLOCK\n"

	// The status verbs: the file absent, a directory, no text, and found wanting.
	w, _ := escTestStatusWorld(t)
	p := filepath.Join(w.Root, odd)
	run := func(what string, exit int) {
		t.Helper()
		at, c := escTestStatusWorld(t)
		res := EscStatus(at, []string{p})
		if res.Exit != exit {
			t.Errorf("%s: exit %d, want %d", what, res.Exit, exit)
		}
		escTestOneLine(t, what, c.Stderr(), EscStatusVerb+": ")
		for _, f := range res.Findings {
			escTestOneLine(t, what, base.FindingLine(f), "esc-")
		}
	}
	run("an odd name that is not there", 0)
	escTestPut(t, p, sound+"\x00")
	run("no text", 2)
	escTestPut(t, p, "## 2030-01-01 a\xff\n"+st+"BOGUS\n")
	run("no UTF-8", 2)
	escTestPut(t, p, "## a\tb\n"+st+"HARD_BLOCK\n")
	run("a tab in a heading", 2)
	escTestPut(t, p, sound)
	run("sound", 0)
	os.Remove(p)
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	run("a directory", 2)

	// A root with an odd name: the rules file, the ledgers and the escalation file under it.
	w, c := escTestStatusWorld(t)
	root := filepath.Join(w.Root, odd)
	escTestPut(t, escTestPending(root), sound+"Core ambiguity: PC-S1-ALPHA\n")
	odder := func() string {
		at, c := escTestStatusWorld(t)
		at.Root = root
		EscStatus(at, []string{escTestPending(root)})
		return c.Stderr()
	}
	escTestOneLine(t, "no rules file under the root", odder(), EscStatusVerb+": ")
	rules, err := os.ReadFile(escTestRulesPath(w.Root, false))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(escTestRulesPath(root, false), 0o755); err != nil {
		t.Fatal(err)
	}
	escTestOneLine(t, "a rules file that is a directory", odder(), EscStatusVerb+": ")
	os.Remove(escTestRulesPath(root, false))
	escTestPut(t, escTestRulesPath(root, false), "nothing published\n")
	escTestOneLine(t, "a rules file with no set", odder(), EscStatusVerb+": ")
	escTestPut(t, escTestRulesPath(root, false), string(rules))
	escTestPut(t, escTestLedger(root, false), "## PC-S1-ALPHA x\n")
	escTestOneLine(t, "a pass", odder(), EscStatusVerb+": ")
	escTestPut(t, escTestLedger(root, true), "\x00")
	escTestOneLine(t, "a ledger that is no text", odder(), EscStatusVerb+": ")
	_ = c

	// The resolution verb: the path of an edit, a transcript, a directory of them, and the project itself.
	w, ctl, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	EscResolution(w, []string{"releases", "CORE-EDIT", odd})
	escTestOneLine(t, "an edit's path", ctl.Stdout(), "NONE: ")
	ask := func(string, string, ...string) escTimed {
		return escTimed{Outcome: record.DecReleased, Line: "TIMED-RELEASED " + odd}
	}
	rec := []escRecord{{Header: "## S50 a", Timed: "DP-50-1"}}
	ans, _, _, _, _ := escAuthorized(rec, "x", false, "CORE-EDIT", []string{odd}, ask)
	escTestOneLine(t, "an edit released", strings.Join(ans.Lines, "\n"), "AUTHORIZED: ", "  \"TIMED", "First: ")
	// The heading that accepted is one line, by a timed decision and by a citation; the value handed on is as written.
	for header, want := range map[string]string{"## S50 a\u2028b": `First: "S50 a\u2028b"`, "## S50 a \"b\"": `First: S50 a "b"`} {
		for how, rec := range map[string]escRecord{"timed": {Header: header, Timed: "DP-50-1"}, "cited": {Header: header, Auth: strings.TrimPrefix(escTestCite, "**Operator authorization:** ")}} {
			ans, _, _, _, _ := escAuthorized([]escRecord{rec}, "x", how == "cited", map[string]string{"timed": "CORE-EDIT"}[how], []string{"e.md"}, ask)
			if n := len(ans.Lines); !ans.Accepted || n == 0 || ans.Lines[n-1] != want || ans.First != escFirstOf(header) {
				t.Errorf("%s, %q: %+v, want the last line %q", how, header, ans, want)
			}
		}
	}
	told := func(string, string, ...string) escTimed {
		return escTimed{Outcome: record.DecRefused, Exit: 1, Line: "TIMED-OTHER " + odd}
	}
	ans, _, _, _, _ = escAuthorized(rec, "x", false, "CORE-EDIT", []string{odd}, told)
	escTestOneLine(t, "an edit refused", strings.Join(ans.Lines, "\n"), "NONE: ", "  DP-50-1: ")
	if err := os.Mkdir(filepath.Join(dir, odd), 0o755); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, []string{"sprint", "50", "--transcript", filepath.Join(dir, odd)}); res.Exit != 2 {
		t.Errorf("a transcript that is a directory: exit %d, want 2", res.Exit)
	}
	escTestOneLine(t, "a transcript that is a directory", ctl.Stderr(), EscResolutionVerb+": ")

	// The project itself, asked from outside every work tree.
	out := escTestStand(t, w, t.TempDir())
	out.Root = filepath.Join(out.Cwd, odd)
	for _, c := range []struct {
		what, text string // of the escalation file; "" is none
		exit       int    // of accepted
	}{
		{"no file", "", 1},
		{"no citation", escTestEntry("## S50 a", "RESOLVED"), 1},
		{"a citation", escTestEntry("## S50 a", "RESOLVED", escTestCite), 0},
		{"no text", "\x00", 2},
		{"a control byte", "\x01", 2},
	} {
		if c.text != "" {
			escTestPut(t, escTestPending(out.Root), c.text)
		}
		for _, args := range [][]string{{"accepted"}, {"releases", "CORE-EDIT", odd}, {"sprint", "50"}} {
			at, ctl, _ := escTestWorld(t)
			at.Root, at.Cwd, at.Run = out.Root, out.Cwd, out.Run
			res := EscResolution(at, args)
			if args[0] == "accepted" && res.Exit != c.exit {
				t.Errorf("%s in an odd project: exit %d, want %d", c.what, res.Exit, c.exit)
			}
			printed := ctl.Stdout() + ctl.Stderr()
			escTestOneLine(t, c.what+" in an odd project, "+args[0], printed, "NONE: ", "AUTHORIZED: ", "First: ", EscResolutionVerb+": ", "esc-", "relabel", "unbounded")
		}
	}
}

// The directory git names is taken whole: a name that ends in a line end or a return is that directory.
func TestEscWorkTreeNameThatEndsInALineEnd(t *testing.T) {
	bogus := "## 2030-01-01 S50 a\n" + escTestStatus + "BOGUS\n"
	for _, end := range []string{"\n", "\r", "\r\n"} {
		w, _ := escTestStatusWorld(t)
		dir := filepath.Join(t.TempDir(), "tree"+end)
		if err := os.Mkdir(dir, 0o755); err != nil {
			if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrInvalid) {
				t.Skipf("the disk takes no such name: %v", err)
			}
			t.Fatal(err)
		}
		at := escTestStand(t, w, dir)
		basetest.EmptyAt(t, w, at.Cwd)
		escTestPut(t, escTestPending(at.Cwd), bogus)
		if res := EscStatus(at, nil); res.Exit != 1 {
			t.Errorf("a work tree whose name ends in %q: exit %d, want its own file's finding, 1", end, res.Exit)
		}
	}
}

// A transcript directory whose own parent cannot be searched may be there: it is not the absent state.
func TestEscTranscriptDirectoryThatCannotBeAsked(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the superuser searches every directory")
	}
	w, _, dir := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	shut := filepath.Join(dir, "shut")
	if err := os.Mkdir(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	// Its twin: the parent can be searched and nothing of that name is in it, so the citation is unchecked.
	for mode, want := range map[os.FileMode]string{0o755: "", 0: "could not be read"} {
		if err := os.Chmod(shut, mode); err != nil {
			t.Fatal(err)
		}
		at := w
		var errs strings.Builder
		at.Stderr = &errs
		res := EscResolution(at, []string{"sprint", "50", "--dir", filepath.Join(shut, "x")})
		if err := os.Chmod(shut, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(errs.String(), "could not be read"); res.Exit != 1+len(want)/len("could not be read") || got != (want != "") {
			t.Errorf("mode %o: exit %d, said %q; want 1, or 2 beside %q", mode, res.Exit, errs.String(), want)
		}
	}
}

// A quote is counted before its letters are made small: a capital that becomes a letter and a mark is one
// character, so it never carries a quote over the floor.
func TestEscQuoteLengthCountsACapitalOnce(t *testing.T) {
	for quote, want := range map[string]int{
		"abcdefghijk":           11,
		"abcdefgh\u0130jk":      11,
		"abcdefgh\u0130j\u0130": 11,
		"abcdefgh\u0130jkl":     12,
		"abcdefghi\u0307jk":     12, // the mark written out is a character of its own
	} {
		text := escTestEntry("## S50 a", "RESOLVED", "Operator authorization: x | \""+quote+"\"")
		exit := 1
		if want >= 12 {
			exit = 0
		}
		w, _, _ := escTestWorld(t)
		escTestPut(t, escTestPending(w.Root), text)
		if res := EscResolution(w, []string{"accepted"}); res.Exit != exit {
			t.Errorf("%q, %d characters: accepted exits %d, want %d", quote, want, res.Exit, exit)
		}
		if ans := EscAuditPast(w, []byte(text), nil, "abc"); ans.Exit != exit {
			t.Errorf("%q, %d characters: the audit's question exits %d, want %d", quote, want, ans.Exit, exit)
		}
	}
}

// escTestSay writes one more operator message, said at the cited time, into a transcript file.
func escTestSay(t *testing.T, file, words string) {
	t.Helper()
	line, err := json.Marshal(map[string]any{"type": "user", "timestamp": "2030-01-02T01:00:05.000Z",
		"message": map[string]any{"role": "user", "content": words}})
	if err != nil {
		t.Fatal(err)
	}
	escTestPut(t, file, string(line)+"\n")
}

// A quote under the floor is too short at the gate too, though the operator said exactly that.
func TestEscSprintShortQuoteThatWasSaid(t *testing.T) {
	for quote, want := range map[string]int{"abcdefgh\u0130jk": 1, "abcdefgh\u0130jkl": 0} {
		w, _, dir := escTestWorld(t)
		escTestSay(t, filepath.Join(dir, "t.jsonl"), quote)
		escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED",
			"Operator authorization: "+escTestSaidAt+" | \""+quote+"\""))
		res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
		if res.Exit != want || want == 1 && escTestRuleNames(res) != escRuleShort {
			t.Errorf("%q: exit %d rules %q, want %d", quote, res.Exit, escTestRuleNames(res), want)
		}
	}
}

// An entry that opens as a lead interpretation is one whatever stands between the digits of its id, a colon or a
// character outside plain ASCII: words the operator said about something else do not resolve it.
func TestEscInterpretationWithAnOddID(t *testing.T) {
	for id, want := range map[string]int{
		"LR-S50-3": 1, "LR-S50-1:2": 1, "LR-S5:-1": 1, "LR-S5\uff10-1": 1, "LR-S50\u00b2-1": 1, "LR-S\u0663-1": 1,
		"LR-S5a-3": 0, "LR-S50": 0, "LR-S50-3-4": 0, // no id: an entry like any other, whose words were said
	} {
		w, _, dir := escTestWorld(t)
		escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED",
			"**Decision/Question:** "+id+" (lead interpretation) -- confirm", escTestCite))
		res := EscResolution(w, []string{"sprint", "50", "--dir", dir})
		if res.Exit != want || want == 1 && escTestRuleNames(res) != escRuleInterpretation {
			t.Errorf("%q: exit %d rules %q, want %d", id, res.Exit, escTestRuleNames(res), want)
		}
	}
	// The exact option still resolves an id with a colon.
	w, _, dir := escTestWorld(t)
	escTestSay(t, filepath.Join(dir, "t.jsonl"), "Confirm LR-S50-1:2")
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED",
		"**Decision/Question:** LR-S50-1:2 (lead interpretation) -- confirm",
		"Operator authorization: "+escTestSaidAt+" | \"Confirm LR-S50-1:2\""))
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 0 {
		t.Errorf("the exact option: exit %d findings %+v, want 0", res.Exit, res.Findings)
	}
}

// A directory whose only transcripts have names that open with a dot holds none; beside another it is read.
func TestEscTranscriptUnderADotName(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string // each says the cited words, but plain.jsonl
		file  bool     // a transcript is named beside the directory
		exit  int
		rules string
	}{
		{"a plain name", []string{"s.jsonl"}, false, 0, ""},
		{"a dot name alone", []string{".x.jsonl"}, false, 1, escRuleNoCorpus},
		{"a dot name and a name of another kind", []string{".x.jsonl", "s.txt"}, false, 1, escRuleNoCorpus},
		{"a dot name beside a plain one", []string{".x.jsonl", "plain.jsonl"}, false, 0, ""},
		{"a dot name and a directory", []string{".x.jsonl", "d.jsonl/s.txt"}, false, 1, escRuleNoCorpus},
		{"a dot name alone, and a transcript named", []string{".x.jsonl"}, true, 0, ""},
	} {
		w, _, said := escTestWorld(t)
		escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
		dir := t.TempDir()
		for _, f := range c.files {
			words := escTestSaid
			if f == "plain.jsonl" {
				words = "nothing of the kind"
			}
			escTestSay(t, filepath.Join(dir, f), words)
		}
		args := []string{"sprint", "50", "--dir", dir}
		if c.file {
			args = append(args, "--transcript", filepath.Join(said, "s.jsonl"))
		}
		if res := EscResolution(w, args); res.Exit != c.exit || escTestRuleNames(res) != c.rules {
			t.Errorf("%s: exit %d rules %q, want %d %q", c.name, res.Exit, escTestRuleNames(res), c.exit, c.rules)
		}
	}
	// A plain name that is there and cannot be read is not the absent state.
	if os.Geteuid() == 0 {
		return
	}
	w, _, _ := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	dir := t.TempDir()
	escTestSay(t, filepath.Join(dir, ".x.jsonl"), escTestSaid)
	escTestSay(t, filepath.Join(dir, "s.jsonl"), escTestSaid)
	if err := os.Chmod(filepath.Join(dir, "s.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 2 {
		t.Errorf("a dot name beside a plain one that cannot be read: exit %d, want 2", res.Exit)
	}
}

// The line that says which transcripts were read names an odd directory quoted.
func TestEscCorpusLineOnAnOddDirectory(t *testing.T) {
	w, c, _ := escTestWorld(t)
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTestCite))
	dir := filepath.Join(t.TempDir(), "a\nPASS b")
	escTestSay(t, filepath.Join(dir, "s.jsonl"), escTestSaid)
	for _, args := range [][]string{{"--dir", dir}, {"--transcript", filepath.Join(dir, "s.jsonl")}} {
		if res := EscResolution(w, append([]string{"sprint", "50"}, args...)); res.Exit != 0 {
			t.Errorf("%s: exit %d findings %+v, want 0", args[0], res.Exit, res.Findings)
		}
	}
	escTestOneLine(t, "a pass over an odd directory", c.Stdout(), EscResolutionVerb+": PASS", "      ")
}
