package checks

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	suppressBold   = "**S" + "tatus:** "
	suppressWord   = "S" + "tatus: "
	suppressEscDir = "docs/escalations/"
	suppressEsc    = suppressEscDir + "pending.md"
	suppressOld    = suppressEscDir + suppressArchiveName
	suppressLedger = record.OutputName + "/" + record.GatelogMetricsRel
)

// suppressWorld is a project whose enforcement map names the checks 5, 7 and H2 and the unit U1.
func suppressWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	dir := "core/skills/ai-dlc/"
	if w.Layout == base.Installed {
		dir = ".claude/skills/ai-dlc/"
	}
	stubPut(t, w, dir+"enforcement-map.yaml", "catalog: core\nchecks:\n  - id: \"5\"\n    title: five\n  - id: 7\n    title: seven\n  - id: H2\n    title: h\nnon_catalog_units:\n  - id: U1\n    title: unit\n")
	return w, c
}

// suppressEntry is a well-formed SUPPRESSED entry; auth is its time.
func suppressEntry(head, target, expires, auth string) string {
	return "## " + head + "\n" + suppressBold + "SUPPRESSED (operator)\n**Suppresses:** " + target + " — why\n**Expires after:** " +
		expires + "\n**Operator authorization:** \"go on\" " + auth + "\n\n"
}

// suppressLine is one gate metrics row; more is further members, each opening with a comma.
func suppressLine(at, catalog, check, verdict, more string) string {
	return `{"v":1,"ts":"` + at + `","catalog":"` + catalog + `","check": "` + check + `","verdict":"` + verdict + `"` + more + "}\n"
}

func suppressRowsOf(t *testing.T, w base.World) ([]SuppressInForceRow, []SuppressWaiverRow) {
	t.Helper()
	opts := SuppressOptions{Escalations: suppressEsc}
	in, err := SuppressInForce(w, opts)
	if err != nil {
		t.Fatal(err)
	}
	wv, err := SuppressWaivers(w, opts)
	if err != nil {
		t.Fatal(err)
	}
	return in, wv
}

func TestSuppressRowColumns(t *testing.T) {
	for label, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		w, _ := suppressWorld(t, opts...)
		long := "S1 " + strings.Repeat("é", 100)
		stubPut(t, w, suppressEsc, suppressEntry(long+" \t", "[ext] 5", "02", "2029-01-01T00:00:00Z")+
			"### waived one\n"+suppressBold+"OVERRIDDEN\n**Suppresses:** 7\n**Operator authorization:** \"let it\" later\n"+
			"## closed\n"+suppressBold+"RESOLVED\n**[A1]** "+suppressWord+"OVERRIDDEN\n"+
			suppressEntry("bare", "H2", "1", "2029-01-01T00:00:00Z"))
		stubPut(t, w, suppressLedger, suppressLine("2029-01-02T00:00:00Z", "ext", "5", "PASS", "")+
			suppressLine("2029-01-02T00:00:00Z", "core", "7", "PASS", "")+suppressLine("2029-01-03T00:00:00Z", "", "5", "PASS", ""))
		in, wv := suppressRowsOf(t, w)
		// H2 is recorded by no gate, so both gates are charged to it and its one-gate lifetime is over.
		wantIn := []SuppressInForceRow{{Catalog: "ext", Check: "5", Expires: "02", Elapsed: "1", Auth: `"go on" 2029-01-01T00:00:00Z`,
			Short: "## S1 " + strings.Repeat("é", 86), Key: long, At: "2029-01-01T00:00:00"}}
		if !reflect.DeepEqual(in, wantIn) {
			t.Errorf("%s: in force %+v", label, in)
		}
		wantW := []SuppressWaiverRow{
			{Status: "SUPPRESSED", Catalog: "ext", Check: "5", Expires: "02", Auth: `"go on" 2029-01-01T00:00:00Z`, Key: long, At: "2029-01-01T00:00:00"},
			{Status: "OVERRIDDEN", Auth: `"let it" later`, Key: "waived one"},
		}
		if !reflect.DeepEqual(wv, wantW) {
			t.Errorf("%s: waivers %+v", label, wv)
		}
	}
}

// Must-not 43, 44: no target, no lifetime, no authorization, a lifetime outside 1..3, a target the catalog does
// not have, a future authorization: none is in force. The nearest entry that is right is.
func TestSuppressRowsRefuseShape(t *testing.T) {
	basetest.Beside(t)
	const at = "2029-01-01T00:00:00Z"
	good := suppressEntry("e", "5", "1", at)
	for _, c := range []struct {
		name, entry string
		listed      bool
	}{
		{"well formed", good, true},
		{"no target", strings.Replace(good, "**Suppresses:** 5", "suppresses 5", 1), false},
		{"no lifetime", strings.Replace(good, "**Expires after:** 1", "expires", 1), false},
		{"no authorization", strings.Replace(good, "**Operator authorization:**", "operator", 1), false},
		{"an authorization with no time", strings.Replace(good, at, "yesterday", 1), false},
		{"lifetime 0", suppressEntry("e", "5", "0", at), false},
		{"lifetime 3", suppressEntry("e", "5", "3", at), true},
		{"lifetime 4", suppressEntry("e", "5", "4", at), false},
		{"lifetime 18", suppressEntry("e", "5", "18", at), false},
		{"lifetime past any integer", suppressEntry("e", "5", "99999999999999999999", at), false},
		{"a check of no catalog", suppressEntry("e", "924", "1", at), false},
		{"a unit of the map", suppressEntry("e", "U1", "1", at), true},
		{"two hours ahead of the clock", suppressEntry("e", "5", "1", "2030-01-02T05:04:05Z"), true},
		{"a second more", suppressEntry("e", "5", "1", "2030-01-02T05:04:06Z"), false},
		{"another status", strings.Replace(good, "SUPPRESSED", "DEFERRED", 1), false},
	} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, c.entry)
		stubPut(t, w, suppressLedger, "")
		in, wv := suppressRowsOf(t, w)
		if (len(in) == 1) != c.listed || (len(wv) == 1) != c.listed {
			t.Errorf("%s: in force %+v, waivers %+v", c.name, in, wv)
		}
	}
}

// Must-not 42: the lifetime is counted in gates that recorded the check in its own catalog, after the
// authorization, one per gate time.
func TestSuppressRowsLifetime(t *testing.T) {
	const old, at = "2028-01-01T00:00:00Z", "2029-01-01T00:00:00Z"
	g := func(day, catalog, check string) string {
		return suppressLine("2029-01-0"+day+"T00:00:00Z", catalog, check, "FAIL", "")
	}
	for _, c := range []struct {
		name, metrics, elapsed string
	}{
		{"no gate yet", "", "0"},
		{"a gate before it", suppressLine(old, "core", "5", "FAIL", ""), "0"},
		{"one gate, two rows", g("2", "core", "5") + g("2", "", "5"), "1"},
		{"a second gate", g("2", "core", "5") + g("3", "core", "5"), ""},
		{"gates that did not load it", g("2", "core", "5") + g("3", "core", "7") + g("4", "ext", "5"), "1"},
		{"a check no gate records", g("2", "core", "7") + g("3", "core", "7"), ""},
	} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, suppressEntry("e", "[core] 5", "1", at))
		stubPut(t, w, suppressLedger, c.metrics)
		in, _ := suppressRowsOf(t, w)
		if c.elapsed == "" && len(in) != 0 || c.elapsed != "" && (len(in) != 1 || in[0].Elapsed != c.elapsed) {
			t.Errorf("%s: %+v, want elapsed %q", c.name, in, c.elapsed)
		}
	}
}

// Must-not 45, 49: an entry only the archive holds is not listed, and with no metrics file no suppression is.
func TestSuppressRowsArchiveAndNoMetrics(t *testing.T) {
	w, _ := suppressWorld(t)
	stubPut(t, w, suppressEsc, "## x\n"+suppressBold+"OVERRIDDEN\n")
	stubPut(t, w, suppressOld, suppressEntry("e", "5", "1", "2029-01-01T00:00:00Z"))
	stubPut(t, w, suppressLedger, "")
	if in, wv := suppressRowsOf(t, w); len(in) != 0 || len(wv) != 1 {
		t.Errorf("an archived entry is listed: %+v %+v", in, wv)
	}
	w, _ = suppressWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "5", "1", "2029-01-01T00:00:00Z")+"## x\n"+suppressBold+"OVERRIDDEN\n")
	if in, wv := suppressRowsOf(t, w); len(in) != 0 || len(wv) != 1 || wv[0].Status != "OVERRIDDEN" {
		t.Errorf("listed with no metrics file: %+v %+v", in, wv)
	}
	named := SuppressOptions{Escalations: suppressEsc, GateMetrics: "gone.jsonl"}
	if in, err := SuppressInForce(w, named); err != nil || len(in) != 0 {
		t.Errorf("a named metrics file that is not there: %+v %v", in, err)
	}
	for _, rel := range []string{"docs/" + suppressLedger, record.OutputName + "/" + suppressMetricsName} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, suppressEntry("e", "5", "1", "2029-01-01T00:00:00Z"))
		stubPut(t, w, rel, "")
		if in, _ := suppressRowsOf(t, w); len(in) != 1 {
			t.Errorf("metrics at %s are not read", rel)
		}
	}
}

// A timed decision's time is where its own entry says it proceeds, in the escalation file or in the archive.
func TestSuppressRowsTimedDecision(t *testing.T) {
	entry := "## e\n" + suppressBold + "SUPPRESSED\n**Suppresses:** 5\n**Expires after:** 1\n**Timed decision:** DP-1-2\n"
	decision := "## d\n**Veto window:** DP-1-2\n**Proceeds at:** 2029-01-01 10:00\n"
	for _, c := range []struct {
		name, pending, archive string
		listed                 bool
	}{
		{"beside it", entry + decision, "", true},
		{"in the archive", entry, decision, true},
		{"with an operator line that carries no time", entry + "**Operator authorization:**\n**Operator authorization:** \"q\"\n" + decision, "", false},
		{"nowhere", entry, "## d\n**Veto window:** DP-1-3\n**Proceeds at:** 2029-01-01 10:00\n", false},
		{"the file's own time wins", entry + strings.Replace(decision, "2029", "2031", 1), decision, false},
	} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, c.pending)
		stubPut(t, w, suppressOld, c.archive)
		stubPut(t, w, suppressLedger, "")
		in, _ := suppressRowsOf(t, w)
		if (len(in) == 1) != c.listed || c.listed && in[0].Auth != "Timed decision: DP-1-2" {
			t.Errorf("%s: %+v", c.name, in)
		}
	}
}

// A timed decision the escalation file dates itself needs no archive: with none there, the entry is listed and
// judged as it is with an empty one.
func TestSuppressRowsNoArchive(t *testing.T) {
	entry := "## e\n" + suppressBold + "SUPPRESSED\n**Suppresses:** 5\n**Expires after:** 1\n**Timed decision:** DP-1-2\n"
	decision := "## d\n**Veto window:** DP-1-2\n**Proceeds at:** 2029-01-01 10:00\n"
	for _, c := range []struct {
		name, pending string
		listed, exit  int
	}{
		{"dated beside it", entry + decision, 1, 0},
		{"dated nowhere", entry, 0, 1},
	} {
		w, ctl := suppressWorld(t)
		stubPut(t, w, suppressEsc, c.pending)
		stubPut(t, w, suppressLedger, "")
		if in, wv := suppressRowsOf(t, w); len(in) != c.listed || len(wv) != c.listed {
			t.Errorf("%s: in force %+v, waivers %+v", c.name, in, wv)
		}
		if r := Suppress(w, []string{"--escalations", suppressEsc}); r.Exit != c.exit {
			t.Errorf("%s: exit %d, want %d; %s", c.name, r.Exit, c.exit, ctl.Stderr())
		}
	}
}

// An entry whose heading ends in a wide blank is refused by both lists, with its line: whether a waiver names it
// cannot be told. One that holds the blank inside is an entry like any other, and one that is closed is not read.
func TestSuppressRowsWideBlank(t *testing.T) {
	basetest.Beside(t)
	opts := SuppressOptions{Escalations: suppressEsc}
	fresh := suppressEntry("x", "5", "3", "2030-01-01T00:00:00Z")
	try := func(text string) (in, wv error) {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, "# Escalations\n\n"+text)
		_, in = SuppressInForce(w, opts)
		_, wv = SuppressWaivers(w, opts)
		return in, wv
	}
	heads := map[string]bool{"e\u2003f": true, "e": true, "e\u0085": true, "e\u200b": true, "e\u00e9": true, "e\u1680": false,
		"e\u2028": false, "e\u2029": false, "e\u202f": false, "e\u205f": false, "e\u3000": false}
	for r := rune(0x2000); r <= 0x200a; r++ {
		heads["e"+string(r)] = false
	}
	for head, listed := range heads {
		for _, text := range []string{"## " + head + "\n" + suppressBold + "OVERRIDDEN\n", strings.Replace(fresh, "## x\n", "## "+head+"\n", 1)} {
			in, wv := try(text)
			for _, err := range []error{in, wv} {
				if listed != (err == nil) || err != nil && !strings.Contains(err.Error(), "line 3") {
					t.Errorf("%q: %v", text, err)
				}
			}
		}
		if in, wv := try("## " + head + "\n" + suppressBold + "RESOLVED\n"); in != nil || wv != nil {
			t.Errorf("%q, closed: %v, %v", head, in, wv)
		}
	}
}

// What cannot be read is an error, never an empty list; a file that is not there is an empty list.
func TestSuppressRowsCannotRun(t *testing.T) {
	both := func(w base.World, o SuppressOptions) (int, []error) {
		in, e1 := SuppressInForce(w, o)
		wv, e2 := SuppressWaivers(w, o)
		return len(in) + len(wv), []error{e1, e2}
	}
	entry := suppressEntry("e", "5", "1", "2029-01-01T00:00:00Z")
	for _, c := range []struct {
		name  string
		make  func(w base.World)
		opts  SuppressOptions
		fails bool
	}{
		{"no file", func(base.World) {}, SuppressOptions{Escalations: suppressEsc}, false},
		{"an empty file", func(w base.World) { stubPut(t, w, suppressEsc, "") }, SuppressOptions{Escalations: suppressEsc}, false},
		{"no file named", func(base.World) {}, SuppressOptions{}, true},
		{"a directory", func(w base.World) { stubPut(t, w, suppressEsc+"/x", "") }, SuppressOptions{Escalations: suppressEsc}, true},
		{"a link that leads nowhere", func(w base.World) { _ = os.Symlink("gone", w.Root+"/dead.md") }, SuppressOptions{Escalations: "dead.md"}, true},
		{"an unreadable file", func(w base.World) {
			stubPut(t, w, suppressEsc, entry)
			_ = os.Chmod(w.Root+"/"+suppressEsc, 0)
		}, SuppressOptions{Escalations: suppressEsc}, true},
		{"a line a no-break space decides", func(w base.World) { stubPut(t, w, suppressEsc, entry+"Check\u00a05\n") }, SuppressOptions{Escalations: suppressEsc}, true},
		{"a zero byte in a line", func(w base.World) { stubPut(t, w, suppressEsc, entry+"x\x00y\n") }, SuppressOptions{Escalations: suppressEsc}, true},
		{"an archive that opens with a decision time, the decision dated beside the entry", func(w base.World) {
			stubPut(t, w, suppressEsc, "## e\n"+suppressBold+"SUPPRESSED\n**Suppresses:** 5\n**Expires after:** 1\n**Timed decision:** DP-1-2\n## d\n**Veto window:** DP-1-2\n**Proceeds at:** 2029-01-01 10:00\n")
			stubPut(t, w, suppressOld, "**Proceeds at:** 2099-01-01 10:00\n")
		}, SuppressOptions{Escalations: suppressEsc}, true},
		{"a line that is no text", func(w base.World) { stubPut(t, w, suppressEsc, entry+"x\xffy\n") }, SuppressOptions{Escalations: suppressEsc}, true},
		{"a map that is not there", func(w base.World) { stubPut(t, w, suppressEsc, entry) }, SuppressOptions{Escalations: suppressEsc, EnforcementMap: "gone.yaml"}, true},
		{"a map of one check", func(w base.World) {
			stubPut(t, w, suppressEsc, entry)
			stubPut(t, w, "one.yaml", "checks:\n  - id: 5\n")
		}, SuppressOptions{Escalations: suppressEsc, EnforcementMap: "one.yaml"}, true},
		{"metrics with a line that is not JSON", func(w base.World) {
			stubPut(t, w, suppressEsc, entry)
			stubPut(t, w, suppressLedger, suppressLine("2029-01-02T00:00:00Z", "core", "5", "PASS", "")+"{\"ts\":\"2029\n")
		}, SuppressOptions{Escalations: suppressEsc}, true},
		{"metrics that are a directory", func(w base.World) {
			stubPut(t, w, suppressEsc, entry)
			stubPut(t, w, suppressLedger+"/x", "")
		}, SuppressOptions{Escalations: suppressEsc}, true},
	} {
		w, _ := suppressWorld(t)
		c.make(w)
		n, errs := both(w, c.opts)
		for _, err := range errs {
			if (err != nil) != c.fails {
				t.Errorf("%s: error %v", c.name, err)
			}
		}
		if n != 0 {
			t.Errorf("%s: %d rows", c.name, n)
		}
	}
}

// A suppression whose catalog, or whose check of the map, holds a backslash is an error for the lists and exit 2
// for the verb; so is an archived one for the verb.
func TestSuppressTargetBackslash(t *testing.T) {
	const at = "2029-01-01T00:00:00Z"
	const names = "checks:\n  - id: \"5\"\n    title: five\n  - id: a\\b\n    title: odd\n"
	for _, c := range []struct {
		name, pending, archive string
		lists, verb            bool // refused
	}{
		{"a plain catalog", suppressEntry("e", "[ext/a-1.2] 5", "1", at), "", false, false},
		{"an octal escape", suppressEntry("e", `[c\157re] 5`, "1", at), "", true, true},
		{"two backslashes", suppressEntry("e", `[x\\y] 5`, "1", at), "", true, true},
		{"an escaped quote", suppressEntry("e", `[x\"y] 5`, "1", at), "", true, true},
		{"an escaped slash", suppressEntry("e", `[x\/y] 5`, "1", at), "", true, true},
		{"a check of the map", suppressEntry("e", `a\b`, "1", at), "", true, true},
		{"a backslash in the heading", suppressEntry(`e\f`, "5", "1", at), "", false, false},
		{"a closed entry", strings.Replace(suppressEntry("e", `[x\y] 5`, "1", at), "SUPPRESSED", "DEFERRED", 1), "", false, false},
		{"an archived one", "", suppressEntry("e", `[x\\y] 5`, "1", at), false, true},
		{"an archived plain one", "", suppressEntry("e", "[x-y] 5", "1", at), false, false},
	} {
		w, ctl := suppressWorld(t)
		stubPut(t, w, "map.yaml", names)
		stubPut(t, w, suppressEsc, c.pending)
		stubPut(t, w, suppressOld, c.archive)
		stubPut(t, w, suppressLedger, "")
		opts := SuppressOptions{Escalations: suppressEsc, EnforcementMap: "map.yaml"}
		_, e1 := SuppressInForce(w, opts)
		_, e2 := SuppressWaivers(w, opts)
		if (e1 != nil) != c.lists || (e2 != nil) != c.lists {
			t.Errorf("%s: the lists: %v, %v", c.name, e1, e2)
		}
		if r := Suppress(w, []string{"--escalations", suppressEsc, "--enforcement-map", "map.yaml"}); (r.Exit == 2) != c.verb {
			t.Errorf("%s: exit %d; %s", c.name, r.Exit, ctl.Stderr())
		}
	}
}

// The clock is the World's.
func TestSuppressRowsClock(t *testing.T) {
	w, c := suppressWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "5", "1", "2031-01-01T00:00:00Z"))
	stubPut(t, w, suppressLedger, "")
	if in, _ := suppressRowsOf(t, w); len(in) != 0 {
		t.Errorf("in force before its authorization: %+v", in)
	}
	c.SetNow(time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC))
	if in, _ := suppressRowsOf(t, w); len(in) != 1 {
		t.Error("not in force at its authorization")
	}
}
