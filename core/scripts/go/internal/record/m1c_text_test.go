package record

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const m1cUTF8 = "en_US.UTF-8"

// The bytes the Go library takes as space and the shell programs may not, and which of them [[:space:]] is
// under the C locale.
var m1cSpaces = []struct {
	s string
	c bool
}{
	{" ", true}, {"\t", true}, {"\r", true}, {"\v", true}, {"\f", true},
	{"\u0085", false}, {"\u00a0", false}, {"\u2003", false},
}

// m1cLocales is C and, where the box has it, a UTF-8 locale.
func m1cLocales(w base.World) (names []string, both bool) {
	out := w.Run(base.Cmd{Argv: []string{"locale", "-a"}})
	if out.Err == nil && strings.Contains("\n"+string(out.Stdout), "\n"+m1cUTF8+"\n") {
		return []string{"C", m1cUTF8}, true
	}
	return []string{"C"}, false
}

func m1cSkipUnlessBoth(t *testing.T, both bool) {
	t.Helper()
	if !both {
		t.Skip("the box has no " + m1cUTF8 + ": compared under C alone")
	}
}

func TestM1cRotateSpaces(t *testing.T) {
	for _, w := range m1cSpaces {
		want := w.s != "\u0085"
		if c := snapshotRotateCutHistory([]byte("## a\n"+w.s+"[MOVED x\n"), 10); (c.Refuse != "") != want {
			t.Errorf("a marker after %q: %q", w.s, c.Refuse)
		}
		if got := snapshotRotateIsSection("## Recent Activity" + w.s + "\n"); got != want {
			t.Errorf("a section name before %q: %v", w.s, got)
		}
	}
	if c := snapshotRotateCutHistory([]byte("## a\nx[MOVED x\n"), 10); c.Refuse != "" {
		t.Errorf("a marker after a letter: %q", c.Refuse)
	}
	if snapshotRotateIsSection("## Recent Activity x\n") {
		t.Error("a longer heading is a section")
	}
}

// The rotation program and the Go on the same histories, read with the spaces of either locale.
func TestM1cRotateAsTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	script := transcriptShell(t, w, "scripts", "rotate-snapshot-archive")
	locales, both := m1cLocales(w)
	history := filepath.Join(w.Root, "h.md")
	refuses, section := map[string]bool{}, map[string]bool{}
	run := func(locale, text, keep string) (string, int) {
		t.Helper()
		if err := os.WriteFile(history, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"bash", script, history, "--keep-entries", keep}, Env: []string{"LC_ALL=" + locale}})
		if out.Err != nil || out.Exit > 1 {
			t.Fatalf("%s: %q: exit %d, %v: %s", locale, text, out.Exit, out.Err, out.Stderr)
		}
		return string(out.Stdout), out.Exit
	}
	marker := func(s string) string { return "## a\n" + s + "[MOVED x\n" }
	pasted := func(s string) string { return "## one\n\n## Recent Activity" + s + "\n\nx\n" }
	for _, locale := range locales {
		for _, sp := range append(m1cSpaces, struct {
			s string
			c bool
		}{"x", false}) {
			if _, exit := run(locale, marker(sp.s), "10"); exit == 1 {
				refuses[sp.s] = true
			}
			if out, _ := run(locale, pasted(sp.s), "1"); strings.Contains(out, "nothing to rotate") {
				section[sp.s] = true
			}
		}
	}
	m1cSkipUnlessBoth(t, both)
	if refuses["x"] || section["x"] || !refuses[" "] || !section[" "] {
		t.Fatalf("the shell program does not tell the controls apart: %v %v", refuses, section)
	}
	for _, sp := range m1cSpaces {
		if c := snapshotRotateCutHistory([]byte(marker(sp.s)), 10); (c.Refuse != "") != refuses[sp.s] {
			t.Errorf("a marker after %q: %q, refused by the shell program: %v", sp.s, c.Refuse, refuses[sp.s])
		}
		if c := snapshotRotateCutHistory([]byte(pasted(sp.s)), 1); (len(c.Moved) == 0) != section[sp.s] {
			t.Errorf("a section name before %q: %d entries moved, uncut by the shell program: %v", sp.s, c.MovedEntries, section[sp.s])
		}
	}
}

func TestM1cWindowText(t *testing.T) {
	for _, w := range m1cSpaces {
		space := w.s != "\u0085"                                         // a space in one of the locales is enough: the number is read
		if n, ok := WindowParse("400" + w.s + "k"); !ok || n != 400000 { // the number at the head counts before a k
			t.Errorf("%q before the k: %d %v", w.s, n, ok)
		}
		for _, raw := range []string{w.s + "400k" + w.s, "400" + w.s + "000"} {
			if n, ok := WindowParse(raw); ok != space || ok && n != 400000 {
				t.Errorf("%q: %d %v", raw, n, ok)
			}
		}
	}
	for raw, want := range map[string]bool{"400K": true, "1M": true, "400\u212a": true, "400\u017f": false} {
		if _, ok := WindowParse(raw); ok != want {
			t.Errorf("%q: %v", raw, ok)
		}
	}
	for id, want := range map[string]string{
		"HAIKU": "HAIKU", "x-Opus-1": "OPUS", "hai\u212au": "OTHER", "ha\u0130ku": "OTHER", "ha\u0131ku": "OTHER", "opu\u017f": "OTHER",
	} {
		if got := WindowFamily(id); got != want {
			t.Errorf("%q: %s, want %s", id, got, want)
		}
	}
	for id, bare := range map[string]bool{"Haiku": true, "OPUS[1M]": true, "hai\u212au": false, "ha\u0130ku": false} {
		if _, why := WindowAliasDefault(id); strings.HasPrefix(why, "bare alias") != bare {
			t.Errorf("%q: %s", id, why)
		}
	}
}

// The hooks' library, its functions called by name.
func TestM1cWindowAsTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	lib := transcriptShell(t, w, "hooks", "ai-dlc-window")
	locales, both := m1cLocales(w)
	for _, locale := range locales {
		env := []string{"LC_ALL=" + locale}
		for _, sp := range m1cSpaces {
			if locale == "C" && sp.s[0] >= 0x80 && sp.s != "\u0085" {
				continue // C reads no number there and passes the declared window over; the Go reads it, as UTF-8 does
			}
			raw := "400" + sp.s + "000"
			got := "none"
			if n, ok := WindowParse(raw); ok {
				got = strconv.FormatInt(n, 10)
			}
			if sh := transcriptBash(t, w, `. "$1"; ai_dlc_parse_window "$2" || printf none`, env, lib, raw); got != sh {
				t.Errorf("%s: %q: %s, the shell function %s", locale, raw, got, sh)
			}
		}
		for _, raw := range []string{"400", "0400", "0400k", "0100", "01000", "0050000", "0200000", "0900000", "01001", "077", "099", "08", "0", "00", "1001", "50000", "400kk", "1e3k", "0x190k", "-5k", "xm",
			"99999999999999999999", "99999999999999999999k", "400\u212a"} {
			if locale == "C" && raw[len(raw)-1] >= 0x80 {
				continue // as for the wide spaces
			}
			got := "none"
			if n, ok := WindowParse(raw); ok {
				got = strconv.FormatInt(n, 10)
			}
			if sh := transcriptBash(t, w, `. "$1"; n="$(ai_dlc_parse_window "$2" 2>/dev/null)" && printf %s "$n" || printf none`, env, lib, raw); got != sh {
				t.Errorf("%s: %q: %s, the shell function %s", locale, raw, got, sh)
			}
		}
		ids := []string{"Haiku", "x-OPUS-1", "sonnet[1M]", "opu\u017f", "ha\u0131ku"}
		if locale == "C" {
			ids = append(ids, "hai\u212au", "ha\u0130ku")
		}
		for _, id := range ids {
			if sh := transcriptBash(t, w, `. "$1"; ai_dlc_model_family "$2"`, env, lib, id); WindowFamily(id) != sh {
				t.Errorf("%s: %q: %s, the shell function %s", locale, id, WindowFamily(id), sh)
			}
			_, why := WindowAliasDefault(id)
			if sh := transcriptBash(t, w, `. "$1"; ai_dlc_alias_default "$2"`, env, lib, id); !strings.HasSuffix(sh, "|"+why) {
				t.Errorf("%s: %q: %s, the shell function %s", locale, id, why, sh)
			}
		}
	}
	m1cSkipUnlessBoth(t, both)
}

// Read beside its counterpart, not run: the hook reads these lines in its body, not in a function.
func TestM1cSensorValuesAsTheyStand(t *testing.T) {
	good := StatefileSensorParse([]byte("last_level=red\nturn_counter=5\nwindow_declared=1\n"))
	if good.LastLevel != "red" || good.TurnCounter != StatefileKnown(5) || !good.WindowDeclared {
		t.Fatalf("the plain file: %+v", good)
	}
	for _, sp := range m1cSpaces {
		for _, f := range []func(string) string{func(v string) string { return v + sp.s }, func(v string) string { return sp.s + v }} {
			s := StatefileSensorParse([]byte("last_level=" + f("red") + "\nturn_counter=" + f("5") + "\nwindow_declared=" + f("1") + "\n"))
			if s.LastLevel != "" || s.TurnCounter.Known || s.WindowDeclared {
				t.Errorf("%q beside a value: %+v", sp.s, s)
			}
		}
	}
}

// jq is what the hook reads the ledger with.
func TestM1cVerdictRowsAsJq(t *testing.T) {
	w, _ := basetest.World(t)
	if out := w.Run(base.Cmd{Argv: []string{"jq", "--version"}}); out.Err != nil || out.Exit != 0 {
		t.Skip("jq is not on the path")
	}
	locales, both := m1cLocales(w)
	p := filepath.Join(w.Root, "rows.jsonl")
	for _, sp := range m1cSpaces {
		line := sp.s + `{"v":1,"ts":"t","stem":"s"}` + sp.s + "\n"
		rows, skipped := StatefileVerdictParse([]byte(line))
		want := sp.s == " " || sp.s == "\t" || sp.s == "\r"
		if (len(rows) == 1) != want || (skipped == 1) == want {
			t.Errorf("%q around a row: %d rows, %d skipped", sp.s, len(rows), skipped)
		}
		if err := os.WriteFile(p, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, locale := range locales {
			out := w.Run(base.Cmd{Argv: []string{"jq", "-n", "--slurpfile", "r", p, "$r"}, Env: []string{"LC_ALL=" + locale}})
			if (out.Exit == 0) != (len(rows) == 1) {
				t.Errorf("%s: %q around a row: %d rows, jq exit %d", locale, sp.s, len(rows), out.Exit)
			}
		}
	}
	m1cSkipUnlessBoth(t, both)
}

// No shell counterpart: a line of anything but C white space is a line, and one that is no object is counted.
func TestM1cTranscriptBlankLines(t *testing.T) {
	for _, sp := range m1cSpaces {
		lines, skipped := TranscriptParse([]byte(sp.s+"\n{\"type\":\"user\"}\n"), TranscriptOptions{})
		if len(lines) != 1 || lines[0].N != 2 || (skipped == 0) != sp.c {
			t.Errorf("%q alone on a line: %d lines, %d skipped", sp.s, len(lines), skipped)
		}
	}
}

// The update program's own line that reads the stamp's commit, taken from the program and run.
func TestM1cStampAsTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	script := transcriptShell(t, w, "skills/ai-dlc-update/reconcile", "pull")
	locales, both := m1cLocales(w)
	p := filepath.Join(w.Root, "stamp")
	for _, sp := range m1cSpaces {
		text := "version: 1.2.3\ncommit:" + sp.s + "abc" + sp.s + "def\n"
		want := "abc"
		if !sp.c {
			want = sp.s + "abc" + sp.s + "def"
		}
		s, err := StatefileStampParse([]byte(text))
		if err != nil || s.Commit != want {
			t.Errorf("%q in a stamp: %q %v, want %q", sp.s, s.Commit, err, want)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, locale := range locales {
			if locale != "C" && !sp.c {
				continue // compared where the separator is one in every locale
			}
			const program = `l="$(grep '^  base="$(sed -n .*commit:' "$1")"; [ -n "$l" ] || exit 9; st="$2"; eval "$l"; printf %s "$base"`
			if sh := transcriptBash(t, w, program, []string{"LC_ALL=" + locale}, script, p); sh != s.Commit {
				t.Errorf("%s: %q in a stamp: %q, the shell program %q", locale, sp.s, s.Commit, sh)
			}
		}
	}
	m1cSkipUnlessBoth(t, both)
}

// Read beside its counterpart, not run.
func TestM1cBmadCopyValue(t *testing.T) {
	s, err := SprintLoadSchema(newWorld(t).w)
	if err != nil {
		t.Fatal(err)
	}
	for v, want := range map[string]bool{
		"x": true, "\u200bx": true, "": true, "{": true, "# c": true,
		"\v": false, "\f": false, "\x1c": false, "\x1f": false, "\u0085": false, "\u00a0": false, "\u2003": false,
	} {
		if got := sprintIsBmadCopy(s, []byte("development_status: "+v+"\n")); got != want {
			t.Errorf("a value %q: %v", v, got)
		}
	}
}

// Read beside its counterpart, not run: a story file is read with every line ending folded.
func TestM1cEdgesFromLoneCarriageReturns(t *testing.T) {
	for _, end := range []string{"\n", "\r\n", "\r"} {
		x := edgeTree(t)
		x.put(x.storyRel(3, "story-3-2-beta.md"), strings.ReplaceAll(storyText("review", "needs_tip: [3.1]"), "\n", end))
		if r, out, _ := x.run(SprintEdgesVerb); r.Exit != 0 || !strings.Contains(out, "it's-two\tstory-3-1\t") {
			t.Errorf("lines ending %q: exit %d %q", end, r.Exit, out)
		}
	}
}

// The log is this program's own: a value keeps every character that is no C white space.
func TestM1cCompactionValues(t *testing.T) {
	for _, sp := range m1cSpaces {
		want := "b"
		if !sp.c {
			want = "b" + sp.s
		}
		got := StatefileCompactionParse([]byte("## t" + sp.s + "\n- branch: b" + sp.s + "\n"))
		if len(got) != 1 || got[0].Branch != want || got[0].At != "t"+strings.TrimPrefix(want, "b") {
			t.Errorf("%q after a value: %+v", sp.s, got)
		}
	}
}

// A family's declared window with a no-break space in it is used, and is not passed over for a larger default.
func TestWindowDeclaredWithAWideSpace(t *testing.T) {
	w, c := basetest.World(t)
	c.SetEnv("AI_DLC_MODEL_OPUS_WINDOW", "400\u00a0k")
	if a := WindowModelWindow(w, "opus"); a.Window != 400000 || !a.Declared {
		t.Errorf("%+v", a)
	}
	c.SetEnv("AI_DLC_MODEL_OPUS_WINDOW", "400\u0085000") // no space in either locale
	if a := WindowModelWindow(w, "opus"); a.Declared || !strings.Contains(a.Source, "rejected") {
		t.Errorf("%+v", a)
	}
}
