package record

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Text the program did not write is matched as the shell programs match it: each test puts a byte the Go
// library calls a blank, or a letter it folds to an ASCII one, where the answer is decided, with the plain
// text beside it. Where the shell program is in the tree and runs, it is asked the same question.

const m1aSh = "." + "sh"

// m1aBlanks are the characters the library's own blank set holds beyond space, tab and newline.
var m1aBlanks = []string{"\r", "\v", "\f", "\u0085", "\u00a0", "\u2003"}

// m1aC says whether b is in the C locale's [[:space:]].
func m1aC(b string) bool { return len(b) == 1 }

// m1aOld finds a shell program by walking up from the test's directory, in the distribution or installed. In
// the distribution not finding it is a failure, never a silent pass.
func m1aOld(t *testing.T, rels ...string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dist := false
	for ; ; d = filepath.Dir(d) {
		for _, rel := range rels {
			if p := filepath.Join(d, rel); m1aThere(p) {
				return p
			}
		}
		dist = dist || m1aThere(filepath.Join(d, "VERSION")) && m1aThere(filepath.Join(d, "core"))
		if filepath.Dir(d) == d {
			break
		}
	}
	if dist {
		t.Fatalf("%s is not in the distribution: the comparison did not run", rels[0])
	}
	t.Skipf("%s is not in this tree; nothing to compare with", rels[0])
	return ""
}

func m1aThere(p string) bool { _, err := os.Stat(p); return err == nil }

func m1aScript(t *testing.T, name string) string {
	t.Helper()
	return m1aOld(t, "core/scripts/"+name+m1aSh, "scripts/ai-dlc/"+name+m1aSh)
}

func m1aHook(t *testing.T, name string) string {
	t.Helper()
	return m1aOld(t, "core/hooks/"+name+m1aSh, ".claude/hooks/"+name+m1aSh)
}

// m1aLocales runs f once under each locale; the UTF-8 one is skipped, with the reason, where the box has none.
func m1aLocales(t *testing.T, f func(t *testing.T, utf8 bool, env []string)) {
	for _, name := range []string{"C", "en_US.UTF-8"} {
		t.Run(name, func(t *testing.T) {
			if name != "C" {
				w, _ := basetest.World(t)
				out := w.Run(base.Cmd{Argv: []string{"locale", "-a"}})
				if !strings.Contains("\n"+string(out.Stdout), "\n"+name+"\n") {
					t.Skip("this machine has no locale " + name)
				}
			}
			f(t, name != "C", []string{"LC_ALL=" + name, "LANG=" + name})
		})
	}
}

// m1aBash runs a few lines of shell; $1 and on are args.
func m1aBash(t *testing.T, w base.World, env []string, text string, args ...string) string {
	t.Helper()
	out := w.Run(base.Cmd{Argv: append([]string{"bash", "-c", text, "x"}, args...), Env: env, Unset: []string{"LC_ALL", "LC_CTYPE", "LANG"}})
	if out.Err != nil || out.Exit != 0 || len(out.Stderr) > 0 {
		t.Fatalf("the shell: exit %d %v\n%s", out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

func m1aRequest(heading, body string, after ...string) string {
	return DecHistFormat(DecHistEntry{Heading: heading, After: after, Body: body})
}

// The replies found for a decision, against the program's own history reader: the first word of a heading and
// the id of a tag line end at a space or a tab alone.
func TestM1aDecHistoryWords(t *testing.T) {
	const tag = "- Pending decision: DP-7-1"
	type row struct {
		label, text string
		want        string
	}
	rows := func(b string) []row {
		dated := func(b string) string {
			return m1aRequest("2030-01-02"+b+"x -- a", "one", tag) + m1aRequest("2030-01-02 -- b", "two", tag)
		}
		return []row{
			{"heading, " + strconv.Quote(b), dated(b), "2030-01-02" + b + "x -- a\nBODY one\n"},
			{"heading, a tab", dated("\t"), "2030-01-02 -- b\nBODY two\n"},
			{"tag, " + strconv.Quote(b), m1aRequest("2030-01-02 -- a", "one", tag+b+"x"), ""},
			{"tag at the line's end, " + strconv.Quote(b), m1aRequest("2030-01-02 -- a", "one", tag+b), ""},
			{"tag, a tab", m1aRequest("2030-01-02 -- a", "one", tag+"\tx"), "2030-01-02 -- a\nBODY one\n"},
		}
	}
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		p := HistoryRequestsPath(w)
		for _, b := range m1aBlanks {
			for _, c := range rows(b) {
				transcriptWrite(t, p, c.text)
				got := ""
				for _, r := range decHistory(decHists{Requests: DecHistParse([]byte(c.text), nil, false).Entries}, "DP-7-1", "", "", true) {
					got += r.Heading + "\n"
					for _, l := range r.Body {
						got += "BODY " + l + "\n"
					}
				}
				said := m1aBash(t, w, env, `. "$1"; TD_ROOT="$2"; td_history DP-7-1 "" "" newest || :`, old, w.Root)
				if got != c.want || got != said {
					t.Errorf("%s: %q, the program %q, want %q", c.label, got, said, c.want)
				}
			}
		}
	})
}

// A reply is the recommended literal once the blanks round it are off, where it is one in either reading.
func TestM1aDecAgreesBlanks(t *testing.T) {
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, utf8 bool, env []string) {
		w, _ := basetest.World(t)
		for _, b := range append([]string{" ", "\t"}, m1aBlanks...) {
			for _, body := range []string{b + "HOLD key" + b, "HOLD key\n" + b, "DP-7-1:" + b + "HOLD key", "HOLD" + b + "key"} {
				want := (m1aC(b) && body != "HOLD"+b+"key") || body == "HOLD key"
				if got := decAgrees(strings.Split(body, "\n"), "DP-7-1", []string{"HOLD key"}); got != want {
					t.Errorf("%q: agrees %v, want %v", body, got, want)
				}
				// Compared with the program where the two readings agree.
				if utf8 && !m1aC(b) {
					continue
				}
				said := m1aBash(t, w, env, `. "$1"; TD_DP=DP-7-1; TD_BIND="HOLD key"; if td_agrees "$2"; then echo true; else echo false; fi`, old, body)
				if said != fmt.Sprintln(want) {
					t.Errorf("%q: the program says %s, want %v", body, said, want)
				}
			}
		}
	})
}

// The advice line for an operator message near the act: the heading's time is its first word, cut at a space or
// a tab to be compared and at a space alone to be printed.
func TestM1aDecAdvise(t *testing.T) {
	const tag = "- Pending decision: DP-7-9"
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		for _, b := range append([]string{"\t"}, m1aBlanks...) {
			near := "2030-01-02T03:05:00Z" + b + "x -- a" // five minutes on: the range's last second
			next := "2030-01-02T05:00:00Z" + b + "x -- b"
			wantNear := "LATE-OPERATOR-RECORD 2030-01-02T03:00:00Z"
			if b == "\t" {
				wantNear += " " + near
			}
			for _, c := range []struct{ label, text, want string }{
				{"near", m1aRequest(near, "one"), wantNear},
				{"next", m1aRequest("2030-01-02T03:00:00Z -- a", "one", tag) + m1aRequest(next, "two"),
					"LATE-OPERATOR-RECORD 2030-01-02T05:00:00Z" + b + "x " + next},
				{"plain", m1aRequest("2030-01-02T03:05:00Z -- a", "one"), "LATE-OPERATOR-RECORD 2030-01-02T03:00:00Z 2030-01-02T03:05:00Z -- a"},
			} {
				transcriptWrite(t, HistoryRequestsPath(w), c.text)
				got := decAdvise(decHists{Requests: DecHistParse([]byte(c.text), nil, false).Entries}, "2030-01-02T03:00:00Z")
				said := m1aBash(t, w, env, `. "$1"; TD_ROOT="$2"; P_LATE=2030-01-02T03:00:00Z; TD_NOTE=""; td_advise; printf %s "$TD_NOTE"`, old, w.Root)
				if got != c.want || said != got+"\n" {
					t.Errorf("%s %q: %q, the program %q, want %q", c.label, b, got, said, c.want)
				}
			}
		}
	})
}

// The line that shows a reply made after the act opens with the heading's text up to its first space.
func TestM1aDecLateLines(t *testing.T) {
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		for _, b := range append([]string{"\t", " "}, m1aBlanks...) {
			head := "2030-01-02T03:02:00Z" + b + "x -- a"
			first, _, _ := strings.Cut(head, " ")
			for _, stands := range []bool{true, false} {
				x := newDec(t)
				extra, irr := []string{"**Proceeded:** 2030-01-02T03:01:00Z"}, "0"
				if stands {
					extra, irr = []string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** c"}, "1"
				}
				x.seed(extra)
				x.put(HistoryRequestsPath(x.w), m1aRequest(head, "too late?", "- Pending decision: DP-7-1"))
				r, out := x.verify(decHold...)
				got, want := r.Values["late"], "LATE-OPERATOR-RECORD "+first+" "+head+"\nBODY too late?"
				if !stands {
					got, _, _ = strings.Cut(r.Values["line"], " the operator answered")
					want = "TIMED-LATE-ANSWER " + first
				}
				if got != want {
					t.Errorf("%q, the act stands %v: %q, want %q\n%s", b, stands, got, want, out)
				}
				said := m1aBash(t, x.w, env, `. "$1"; TD_ROOT="$2"; TD_DP=DP-7-1; TD_NOTE=""; TD_BIND=""; E_LA=""; E_IRR="$3"; td_late 2030-01-02T03:01:00Z || :; printf %s "$TD_NOTE"`, old, x.w.Root, irr)
				if !strings.HasPrefix(said, want) {
					t.Errorf("%q, the act stands %v: the program %q, want %q", b, stands, said, want)
				}
			}
		}
	})
}

// The exit status shown for an act that failed is what follows the last space of its result line.
func TestM1aDecArmFailedAct(t *testing.T) {
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		for _, b := range append([]string{"\t", " "}, m1aBlanks...) {
			result := "2030-01-02T03:01:05Z rc=2" + b + "x"
			want := "(" + result[strings.LastIndex(result, " ")+1:] + ")"
			x := newDec(t)
			x.seed([]string{"**Irreversible act:** deploy", "**Act performer:** lead", "**Act check:** 2030-01-02T03:01:00Z MATCH", "**Act result:** " + result})
			_, out, _ := x.run(DecArmVerb, "--dir", x.dir)
			said := m1aBash(t, x.w, append([]string{"AI_DLC_PROJECT_ROOT=" + x.w.Root}, env...), `. "$1"; td_now() { TD_E=1900000000; TD_NOW=2030-03-17T17:46:40Z; }; TD_ROOT="$2"; TD_PEND="$3"; TD_SPRINT=""; td_records; td_arm "" 0`, old, x.w.Root, x.pending)
			for who, text := range map[string]string{"the Go": out, "the program": said} {
				if !strings.Contains(text, "ACT-FAILED: DP-7-1 was checked, ran and failed "+want+": ") {
					t.Errorf("%q: %s does not show %q: %q", b, who, want, text)
				}
			}
		}
	})
}

// The two records a decision can release outside its entries are counted as the program counts them, any white
// space of the C locale standing where a space does.
func TestM1aDecRecordsCounted(t *testing.T) {
	old := m1aScript(t, "timed-decision")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		for _, b := range append([]string{" ", "\t"}, m1aBlanks...) {
			for _, c := range []struct{ auth, cite string }{
				{b + "timed_decision: DP-7-1", "scope_confirmed_cite: DP-7-1"},
				{"timed_decision:" + b + "DP-7-1", "scope_confirmed_cite: DP-7-1"},
				{"timed_decision: DP-7-1", "scope_confirmed_cite" + b + ": DP-7-1"},
				{"timed_decision: DP-7-1", "scope_confirmed_cite:" + b + "DP-7-1"},
			} {
				x := newDec(t)
				x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
				x.put(filepath.Join(OutputPath(x.w, decAuthDir), "g1"+decAuthSuffix), "nonce: n\n"+c.auth+"\n")
				x.put(SnapshotPath(x.w), "# Snapshot\n\n"+c.cite+"\n")
				r, _ := x.verify(decHold...)
				want := m1aC(b)
				said := m1aBash(t, x.w, env, `. "$1"; TD_ROOT="$2"; TD_RECS=""; if td_one_record DP-7-1 > /dev/null; then echo false; else echo true; fi`, old, x.w.Root)
				if got := r.Values["token"] == "TIMED-REUSED"; got != want || said != fmt.Sprintln(want) {
					t.Errorf("%q %q: named by two records %v, the program %s, want %v", c.auth, c.cite, got, said, want)
				}
			}
		}
	})
}

// The attestation reader against the program's: a result column, a word that voids and a word of failure in
// either case.
func TestM1aGatelogAttestLetters(t *testing.T) {
	old := m1aScript(t, "validate-h2-attestation")
	root := filepath.Dir(filepath.Dir(filepath.Dir(old)))
	table := func(head, cell string) string {
		return "| Check | " + head + " | E |\n|---|---|---|\n| H2 | " + cell + " | @S |\n"
	}
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		run := func(args ...string) string {
			out := w.Run(base.Cmd{Dir: root, Argv: append([]string{"bash", old}, args...), Env: env, Unset: []string{"LC_ALL", "LC_CTYPE", "LANG"}})
			if out.Err != nil || out.Exit > 1 || len(out.Stderr) > 0 {
				t.Fatalf("the old reader: %+v %s", out, out.Stderr)
			}
			return string(out.Stdout)
		}
		digest := strings.TrimSpace(run("--digest"))
		span := "H2_ATTESTED v1 sprint=7 digest=" + digest
		log := filepath.Join(w.Root, "log.md")
		for _, c := range []struct {
			log   string
			state GatelogAttestState
			line  int
		}{
			{table("RESULT", "PASS"), GatelogAttested, 3},
			{table("Re\u017fult", "PASS"), GatelogAttestLocated, 3},
			{table("statu\u017f", "PASS"), GatelogAttestLocated, 3},
			{table("Result", "PASS (void)"), GatelogAttestLocated, 3},
			{"@S\nsuperseded: @S\n", GatelogAttestRevoked, 2},
			{"@S\nThe attestation above is void.\n", GatelogAttestRevoked, 2},
		} {
			text := strings.ReplaceAll(c.log, "@S", span)
			got := GatelogAttest([]byte(text), 7, digest)
			if got.State != c.state || got.Line != c.line {
				t.Errorf("%q: %+v, want %s at %d", c.log, got, c.state, c.line)
			}
			transcriptWrite(t, log, text)
			said := run("--verify", "--sprint", "7", "--gate-log", log)
			want := map[GatelogAttestState]string{
				GatelogAttested:      "\n" + span + "\n",
				GatelogAttestRevoked: fmt.Sprintf(":%d REVOKES ", c.line),
				GatelogAttestLocated: fmt.Sprintf(":%d QUOTES an H2_ATTESTED span for sprint 7 %s,", c.line, got.Why),
			}[c.state]
			if !strings.Contains(said, want) {
				t.Errorf("%q: the old reader does not say %q:\n%s", c.log, want, said)
			}
		}
	})
}

// Read beside no counterpart, not run: no program reads the log's sections or counts the ledger's bad lines, so
// the blanks dropped are the C locale's.
func TestM1aGatelogTrims(t *testing.T) {
	for _, b := range m1aBlanks {
		keep := b
		if m1aC(b) {
			keep = ""
		}
		if b == "\r" {
			continue // a carriage return inside these lines is a blank to both, and at a line's end is cut first
		}
		log := "## Gate Log: Sprint 7 " + b + "title" + b + "\n" +
			"Gate: " + b + "g1" + b + " | nonce: " + b + "n1" + b + "\n" +
			"story_status:\n  s-1" + ": " + b + "done" + b + "\n  " + b + "s-2: open\n" +
			"other: " + b + "v" + b + "\n\n" +
			"| 1 | " + b + "PASSED" + b + " |\n"
		s := GatelogSections([]byte(log))[0]
		other, _ := s.Field("other")
		got := []string{s.Title, s.Gate, s.Nonce, other}
		for _, st := range s.Stories {
			got = append(got, st.Story, st.State)
		}
		got = append(got, s.Rows[0].Cells[1])
		want := []string{keep + "title" + keep, keep + "g1" + keep, keep + "n1" + keep, keep + "v" + keep,
			"s-1", keep + "done" + keep, keep + "s-2", "open", keep + "PASSED" + keep}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", b, got, want)
		}
		_, skipped := GatelogMetricsParse([]byte(b + "\n{\"v\":1}\n"))
		if want := len(keep); (skipped == 1) != (want > 0) {
			t.Errorf("%q alone on a ledger line: %d lines skipped", b, skipped)
		}
	}
}

// Read beside its counterpart, not run. White space round a list's items and before an
// extension's lines is Python's: the Unicode blanks and the four separators U+001C to U+001F.
func TestM1aGatesliceBlanks(t *testing.T) {
	mark := func(id string) string { return "<!-- CHECK_LOADED: " + id + " -->" }
	if spans, _ := gatesliceSpans([]string{mark("a1")}); len(spans) != 1 {
		t.Fatalf("control: %v", spans)
	}
	if spans, _ := gatesliceSpans([]string{mark("a\u200b1")}); len(spans) != 1 {
		t.Errorf("a character that is no blank: %v", spans)
	}
	for _, b := range []string{"\v", "\x1c", "\x1f", "\u0085", "\u00a0", "\u2003"} {
		// a check stays in the plan in either reading
		if spans, _ := gatesliceSpans([]string{mark("a" + b + "1")}); len(spans) != 1 {
			t.Errorf("an id holding %q was left out: %v", b, spans)
		}
		if got := gatesliceArmLine("<!-- GATE_ARM: x | na"+b+"tive -->", ""); got.ArmError != "no-match" {
			t.Errorf("an arm line's count holding %q: %+v", b, got)
		}
		if got := gatesliceArmLine(b+"<!-- GATE_ARM: x | native -->", ""); got.ArmError != "indented" {
			t.Errorf("an arm line after %q: %+v", b, got)
		}
		if got := gatesliceList(b + "a" + b + "," + b); !reflect.DeepEqual(got, []string{"a"}) {
			t.Errorf("a list with %q: %q", b, got)
		}
		if got := gatesliceField("hooks: "+b+"x"+b+"\n", "hooks"); got != "x" {
			t.Errorf("a field with %q: %q", b, got)
		}
		if got := gatesliceEntryTypes("gate_types: \"" + b + "[a, b]" + b + "\"\n"); !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Errorf("quoted types with %q: %q", b, got)
		}
		// a line of blanks alone between the anchor and its arm line is passed over
		_, arms := gatesliceExtension(gatesliceLayer{Text: mark("a1") + "\n" + b + "\n" + b + "\n" + b + "\n<!-- GATE_ARM: x | native -->\n"})
		if arms["a1"].Arm != "x" {
			t.Errorf("lines of %q before the arm line: %+v", b, arms)
		}
	}
	if got := gatesliceArmLine("<!-- GATE_ARM: x | native -->", ""); got.Arm != "x" || got.ArmError != "" {
		t.Errorf("control: %+v", got)
	}
	if got := gatesliceArmLine("<!-- GATE_ARM: x | 2 -->", ""); got.ArmError != "count" {
		t.Errorf("control, a count: %+v", got)
	}
}

// A request for a handoff and a row that only talks of one, against the old library: letters match in either
// case, and a request holds in either reading.
func TestM1aHandoffLetters(t *testing.T) {
	lib := m1aHook(t, "ai-dlc-handoff-pending")
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the old library needs jq")
	}
	real, err := os.ReadFile(m1aOld(t, "core/schemas/pause-routing.json", ".claude/schemas/pause-routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		schema, _ := OursPath(w, "core/schemas/pause-routing.json")
		transcriptWrite(t, schema, string(real))
		transcriptWrite(t, HandoffPauseFlagPath(w), "")
		for _, c := range []struct {
			words string
			want  bool
		}{
			{"HAND OFF THIS", true},
			{"Pick this up in a new session", true},
			{"do a handoff, see the RESUME prompt", false},
			{"do a handoff, see the re\u017fume prompt", true},
			{"do a handoff and ACKNOWLEDGE handoff", false},
			{"do a handoff and ac\u212anowledge handoff", true},
		} {
			transcriptWrite(t, HandoffLogPath(w), "## 2030-01-02T03:00:01Z -- USER_PAUSE\n- Session: s1\n- Prompt (first 120 chars): "+c.words+"\n")
			got, _, _ := HandoffPending(w, "s1")
			said := m1aBash(t, w, env, `. "$1"; if ai_dlc_handoff_pending "$2" s1 "$3"; then echo true; else echo false; fi`, lib, OutputDir(w), schema)
			if got != c.want || said != fmt.Sprintln(c.want) {
				t.Errorf("%q: pending %v, the old library %s, want %v", c.words, got, said, c.want)
			}
		}
	})
	// The shipping declaration's mention pattern is read, and a request holds in either reading.
	var r handoffRouting
	if json.Unmarshal(real, &r) != nil {
		t.Fatal("the shipping declaration is not JSON")
	}
	if _, err := base.FoldASCII(r.Mention); err != nil {
		t.Errorf("the shipping declaration is not read: %v", err)
	}
	_, mention, ok := handoffPatterns([]byte(`{"handoff_intent_pattern":"x","handoff_mention_exclusion_pattern":"\\Qy"}`))
	if !ok || mention.MatchString("y") || mention.MatchString("") {
		t.Error("a pattern the rewrite refuses releases")
	}
}

// A record line's words match in either case, letter by letter.
func TestM1aHandoffRecordLetters(t *testing.T) {
	for line, want := range map[string]bool{
		"## HANDOFF " + "POINT": true, "- **Handoff " + "Point** x": true, "handoff " + "point": true,
		"handoff  " + "point": false, "hando\ufb00 " + "point": false, "handoff po\u0131nt": false,
	} {
		if got := HandoffRecordLine(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}

// One agent's row, against the dispatch hook's own reader, whose function is taken from the hook by name.
func TestM1aInflightRowOf(t *testing.T) {
	hook := m1aHook(t, "ai-dlc-inflight-row")
	const title = "## In-Flight Teammates"
	const row = "| a1 dev | dev | out/a | t | in-flight |"
	cases := map[string]string{
		"plain":                   title + "\n| " + InflightHeader + " |\n" + row + "\n",
		"a tab after the agent":   title + "\n" + InflightHeader + "\na1\tdev | dev | out/a | t | in-flight\n",
		"a tab in the heading":    "##\tIn-Flight Teammates\n" + InflightHeader + "\n" + row + "\n",
		"two spaces in it":        "##  In-Flight Teammates\n" + InflightHeader + "\n" + row + "\n",
		"a tab in the next one":   title + "\n" + InflightHeader + "\n##\tNext\n" + row + "\n",
		"the next one":            title + "\n" + InflightHeader + "\n## Next\n" + row + "\n",
		"Status in capitals":      title + "\nagent | role | deliverable | dispatched-at | Status\n" + row + "\n",
		"lines that end in CR":    title + "\r\n| " + InflightHeader + " |\r\n" + row + "\r\n",
		"status last, before CR":  title + "\r\n" + InflightHeader + "\r\n" + row + "\r\n",
		"a status that opens so":  title + "\n" + InflightHeader + "\na1 | r | d | t | Status\n",
		"a row with a short tail": title + "\n" + InflightHeader + "\na1 | r | d\n",
	}
	for _, b := range m1aBlanks {
		cases["agent, "+strconv.Quote(b)] = title + "\n" + InflightHeader + "\na1" + b + "dev | dev | out/a | t | in-flight\n"
		cases["before the bar, "+strconv.Quote(b)] = title + "\n" + InflightHeader + "\n" + b + row + "\n"
		cases["after the bar, "+strconv.Quote(b)] = title + "\n| " + InflightHeader + " |" + b + "\n" + row + b + "\n"
	}
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		p := filepath.Join(w.Root, "snap")
		found := 0
		for name, text := range cases {
			transcriptWrite(t, p, text)
			said := m1aBash(t, w, env, `eval "$(sed -n '/^row_of() {/,/^}/p' "$1")"; SNAP="$2"; row_of a1`, hook, p)
			got := ""
			if _, status, deliverable, ok := InflightParse([]byte(text)).RowOf("a1"); ok {
				got = status + "\t" + deliverable + "\n"
				found++
			}
			if got != said {
				t.Errorf("%s: %q, the hook reads %q", name, got, said)
			}
		}
		if found == 0 || found == len(cases) {
			t.Errorf("%d of %d rows found: the cases do not tell", found, len(cases))
		}
	})
}

// The status cell the snapshot's writer keys on is the one named status exactly, while the table reader takes a
// last cell that is status in any letter case as the header, as the stop guard does.
func TestM1aInflightStatusCell(t *testing.T) {
	old := m1aScript(t, "snapshot-update")
	lib := m1aHook(t, "ai-dlc-handoff-pending")
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		for _, name := range []string{"status", "Status", "STATUS"} {
			w, _ := basetest.World(t)
			p := SnapshotPath(w)
			text := "## In-Flight Teammates\nagent | role | deliverable | dispatched-at | " + name + "\na1 | r | d | t | in-flight\n"
			transcriptWrite(t, p, text)
			tab := InflightParse([]byte(text))
			if tab.HeaderLine != 1 || len(tab.Rows) != 1 {
				t.Errorf("%s: the header is line %d, %d rows", name, tab.HeaderLine, len(tab.Rows))
			}
			if said := m1aBash(t, w, env, `. "$1"; ai_dlc_inflight_table "$2"`, lib, p); said != "0\n1\n" {
				t.Errorf("%s: the stop guard reads %q", name, said)
			}
			if got := tab.StatusColumn >= 0; got != (name == "status") {
				t.Errorf("%s: a status column %v", name, got)
			}
			out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"bash", old, "--snapshot", p, "--row-status", "a1", "stopped"},
				Env: append([]string{"AI_DLC_PROJECT_ROOT=" + w.Root}, env...), Unset: []string{"LC_ALL", "LC_CTYPE", "LANG"}})
			if refused := strings.Contains(string(out.Stderr), "the header names no column status"); refused != (name != "status") || (out.Exit != 0) != refused {
				t.Errorf("%s: the writer: exit %d %s", name, out.Exit, out.Stderr)
			}
		}
	})
}

// The table is read with the spaces and letters of either locale: work in flight in either reading is
// reported, and no more rows are counted than either counts.
func TestM1aInflightToken(t *testing.T) {
	lib := m1aHook(t, "ai-dlc-handoff-pending")
	const head, section = "## In-Flight Teammates", "## In-Flight Teammates\n" + InflightHeader + "\n"
	texts := map[string]bool{ // the text, and whether the Go must find work in flight whatever the reader says
		section + "a1 | r | d | t | in-flight\n":          true,
		section + "a1 | r | d | t | IN-FLIGHT, since t\n": true,
		section + "a1 | r | d | t | in-flight;x\n":        true,
		section + "a1 | r | d | t | stopped\n":            false,
		section + "a1 | r | d | t | in-flightx\n":         false,
		section + "a1 | r | d | t | not in-flight\n":      false,
		section: false,
	}
	wide := append([]string{"\u017f", "\u212a", "\u0130", "\u0131", "\u200b", "\u2013"}, m1aBlanks...)
	for _, c := range wide {
		for _, status := range []string{"in-flight" + c + "x", "in-flight" + c, c + "in-flight", "in" + c + "-flight", "in-" + c + "flight", c + "n-flight", "in-fl" + c + "ght", "in-flight" + c + "(verify)"} {
			texts[section+"a1 | r | d | t | "+status+"\n"] = false
		}
		for _, text := range []string{
			"##" + c + " In-Flight Teammates\n" + InflightHeader + "\na1 | r | d | t | in-flight\n",
			"##" + c + "In-Flight Teammates\n" + InflightHeader + "\na1 | r | d | t | in-flight\n",
			section + c + "| a1 | r | d | t | in-flight |\n",
			section + "| a1 | r | d | t | in-flight |" + c + "\n",
			section + "| a1 | r | d | t | in-flight | " + c + " |\n",
			head + "\n| " + InflightHeader + " |" + c + "\n| a1 | r | d | t | in-flight |\n",
			section + "##" + c + "Notes\na1 | r | d | t | in-flight\n",
			section + "a1 | r | d | t | stopped\n##" + c + " In-Flight Teammates\n" + InflightHeader + "\na2 | r | d | t | in-flight\n",
		} {
			texts[text] = false
		}
	}
	flying := map[string]bool{}
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		p := filepath.Join(w.Root, "snap")
		for text := range texts {
			transcriptWrite(t, p, text)
			said := strings.Split(m1aBash(t, w, env, `. "$1"; ai_dlc_inflight_table "$2"`, lib, p), "\n")
			if len(said) < 2 {
				t.Fatalf("%q: the stop guard said %q", text, said)
			}
			tab := InflightParse([]byte(text))
			if said[0] == "0" {
				flying[text] = true
				if !tab.AnyInFlight() {
					t.Errorf("%v %q: the stop guard finds work in flight, the Go none", env, text)
				}
			}
			if n, err := strconv.Atoi(said[1]); err != nil || tab.DataRows() > n {
				t.Errorf("%v %q: %d rows, the stop guard counts %q", env, text, tab.DataRows(), said[1])
			}
		}
	})
	quiet := 0
	for text, must := range texts {
		got := InflightParse([]byte(text)).AnyInFlight()
		if must && !got {
			t.Errorf("%q: no work in flight", text)
		}
		if !got {
			quiet++
			if flying[text] {
				t.Errorf("%q: quiet, and the stop guard is not", text)
			}
		}
	}
	if quiet < 4 || len(flying) < 20 {
		t.Errorf("%d texts are quiet and the stop guard found work in %d of %d: the cases do not tell", quiet, len(flying), len(texts))
	}
}

// A request and a record line are read with the spaces and letters of either locale.
func TestM1aHandoffSpacesOfEitherLocale(t *testing.T) {
	lib := m1aHook(t, "ai-dlc-handoff-pending")
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the old library needs jq")
	}
	real, err := os.ReadFile(m1aOld(t, "core/schemas/pause-routing.json", ".claude/schemas/pause-routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]int{"handoff": 1, "Handoff.": 1, "carry on": -1, "the handoffs went well": -1} // 1 must be a request, -1 must not
	point := "HANDOFF " + "POINT"
	lines := map[string]int{"## " + point: 1, "- **" + point + "** x": 1, point: 1, "see the " + point + " below": -1, "x ## " + point: -1}
	for _, c := range append([]string{"\u200b"}, m1aBlanks...) {
		for _, s := range []string{"handoff" + c, c + "handoff", "Done." + c + "handoff", "handoff" + c + ".", "hand" + c + "off this"} {
			words[s] = 0
		}
		for _, s := range []string{c + "**" + point, "-" + c + "## **" + point, "- ##" + c + " **" + point, "##" + c + point, c + point, "-" + c + point} {
			lines[s] = 0
		}
	}
	asked, found := 0, 0
	m1aLocales(t, func(t *testing.T, _ bool, env []string) {
		w, _ := basetest.World(t)
		schema, _ := OursPath(w, "core/schemas/pause-routing.json")
		transcriptWrite(t, schema, string(real))
		transcriptWrite(t, HandoffPauseFlagPath(w), "")
		for s, must := range words {
			transcriptWrite(t, HandoffLogPath(w), "## 2030-01-02T03:00:01Z -- USER_PAUSE\n- Session: s1\n- Prompt (first 120 chars): "+s+"\n")
			got, _, _ := HandoffPending(w, "s1")
			said := m1aBash(t, w, env, `. "$1"; if ai_dlc_handoff_pending "$2" s1 "$3"; then echo true; else echo false; fi`, lib, OutputDir(w), schema) == "true\n"
			if said {
				asked++
			}
			if (said && !got) || (must == 1 && !(got && said)) || (must == -1 && (got || said)) {
				t.Errorf("%v %q: pending %v, the old library %v", env, s, got, said)
			}
		}
		p := filepath.Join(w.Root, "snap")
		for s, must := range lines {
			transcriptWrite(t, p, "# x\n"+s+"\nprose\n")
			got := len(HandoffRecordLines([]byte("# x\n"+s+"\nprose\n"))) == 1
			said := m1aBash(t, w, env, `. "$1"; ai_dlc_handoff_records "$2" || true`, lib, p) != ""
			if said {
				found++
			}
			if (said && !got) || (must == 1 && !(got && said)) || (must == -1 && (got || said)) {
				t.Errorf("%v %q: a record line %v, the old library %v", env, s, got, said)
			}
		}
	})
	if asked < 6 || found < 8 {
		t.Errorf("the old library took %d requests and %d record lines: the cases do not tell", asked, found)
	}
}
