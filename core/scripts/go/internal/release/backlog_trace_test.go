package release

import (
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func TestBacklogTraceDecide(t *testing.T) {
	many := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, "f/"+strconv.Itoa(100+i))
		}
		return out
	}
	cases := []struct {
		name            string
		named, reads    []string
		driver          string
		verdict, detail string
		remove, enum    []string
		unread          int
	}{
		{"names nothing, reads nothing", nil, nil, "", "judge", "", nil, nil, 0},
		{"reads what it names", []string{"a", "b"}, []string{"a", "c"}, "", "judge", "", []string{"a"}, []string{"c"}, 1},
		{"reads none of what it names", []string{"a"}, []string{"c"}, "", "refused", "no-named-read", nil, nil, 0},
		{"its script was not read", []string{"a", "run"}, []string{"a"}, "run", "refused", "must-hit:run", nil, nil, 0},
		{"its script was read", []string{"a", "run"}, []string{"a", "run"}, "run", "judge", "", []string{"a", "run"}, nil, 0},
		{"a script it does not name", []string{"a"}, []string{"a"}, "run", "judge", "", []string{"a"}, nil, 0},
		{"as many as are removed", many(backlogTraceMaxRemovals), many(backlogTraceMaxRemovals), "", "judge", "", many(backlogTraceMaxRemovals), nil, 0},
		{"one more", many(backlogTraceMaxRemovals + 1), many(backlogTraceMaxRemovals + 1), "", "overflow", strconv.Itoa(backlogTraceMaxRemovals + 1), nil, nil, 0},
	}
	for _, c := range cases {
		p := backlogTraceDecide(c.named, c.reads, c.driver)
		if p.Verdict != c.verdict || p.Detail != c.detail {
			t.Errorf("%s: %s %q, want %s %q", c.name, p.Verdict, p.Detail, c.verdict, c.detail)
			continue
		}
		if c.verdict == "judge" && (!reflect.DeepEqual(p.Remove, c.remove) || !reflect.DeepEqual(p.Enum, c.enum) || p.Unread != c.unread) {
			t.Errorf("%s: %+v", c.name, p)
		}
	}
}

// A file only one reading of white space names never makes a receipt judged that the other reading refuses.
func TestBacklogTraceDecideAll(t *testing.T) {
	reads := []string{"b"}
	both := []string{"a", "b"}
	if p := backlogTraceDecideAll(both, [2][]string{{"a"}, both}, reads, ""); p.Verdict != "refused" || p.Detail != "no-named-read" {
		t.Errorf("one reading reads nothing it names: %+v", p)
	}
	if p := backlogTraceDecideAll(both, [2][]string{both, {"a"}}, reads, ""); p.Verdict != "refused" {
		t.Errorf("the other way round: %+v", p)
	}
	if p := backlogTraceDecideAll(both, [2][]string{{"b"}, both}, reads, ""); p.Verdict != "judge" || !reflect.DeepEqual(p.Remove, []string{"b"}) || p.Unread != 1 {
		t.Errorf("both readings can be judged: %+v", p)
	}
}

// The second reading takes a no-break space for white space; what it adds is named, and each reading's own
// set is kept.
func TestBacklogTraceNamedBothReadings(t *testing.T) {
	script := "tools/run" + scoreExt
	tracked := []string{"src/b.txt", script}
	read := func(p string) ([]byte, bool) {
		if p == script {
			return []byte("grep -q x src/b.txt\n"), true
		}
		return nil, false
	}
	named, each, unread := backlogTraceNamed("bash"+backlogTraceNBSP+script, tracked, read)
	if unread != 0 || !reflect.DeepEqual(named, tracked) {
		t.Fatalf("named %v unread %d", named, unread)
	}
	if !reflect.DeepEqual(each[0], []string{script}) || !reflect.DeepEqual(each[1], tracked) {
		t.Errorf("the two readings: %v", each)
	}
	named, each, _ = backlogTraceNamed("bash "+script, tracked, read)
	if !reflect.DeepEqual(named, tracked) || !reflect.DeepEqual(each[0], tracked) || !reflect.DeepEqual(each[1], tracked) {
		t.Errorf("a plain space: %v %v", named, each)
	}
}

func TestBacklogTraceCeiling(t *testing.T) {
	cases := []struct {
		unguarded, judged, ceiling int
		pass                       bool
	}{
		{0, 1, 0, true}, {1, 1, 0, false}, {1, 1, 1, true}, {1, 1, 2, false}, {0, 0, 0, true}, {0, 0, 1, false}, {2, 3, 1, false},
	}
	for _, c := range cases {
		if why := backlogTraceCeiling(c.unguarded, c.judged, c.ceiling); (why == "") != c.pass {
			t.Errorf("%d unguarded of %d judged against %d: %q", c.unguarded, c.judged, c.ceiling, why)
		}
	}
	// With nothing judged the answer says so: a count of 0 there is not "lower the ceiling".
	if why := backlogTraceCeiling(0, 0, 1); !strings.Contains(why, "measures nothing") {
		t.Errorf("nothing judged: %q", why)
	}
	if why := backlogTraceCeiling(0, 1, 1); !strings.Contains(why, "lower it to 0") {
		t.Errorf("one judged, none unguarded: %q", why)
	}
}

func TestBacklogTraceRecord(t *testing.T) {
	manifest := backlogTraceJudge + "\nlabel BL-1\nreceipt x\n"
	rows := []backlogTraceRow{
		{Guarded: true, Label: "BL-1", Path: "src/a.txt", Exit: 9, Why: "exit-9"},
		{Label: "BL-1", Path: backlogTraceEnumTag + "(2)", Exit: 1, Why: "-"},
	}
	rec := backlogTraceRecord(manifest, 1, 2, 2, rows)
	got, a, b, c, ok := backlogTraceReplay(rec, manifest)
	if !ok || a != 1 || b != 2 || c != 2 || !reflect.DeepEqual(got, rows) {
		t.Fatalf("a record is not read back: %v %d %d %d %v", got, a, b, c, ok)
	}
	if _, _, _, _, ok := backlogTraceReplay(backlogTraceRecord(manifest, 0, 0, 0, nil), manifest); !ok {
		t.Errorf("a record with no row is not read back")
	}
	bad := map[string]string{
		"another manifest":      strings.Replace(rec, "receipt x", "receipt y", 1),
		"another judge":         strings.Replace(rec, backlogTraceJudge, "r13-judge 7", 1),
		"cut short":             strings.TrimSuffix(rec, "\n"),
		"no counts":             strings.Replace(rec, backlogTracePopMark+"1 2 2\n", "", 1),
		"a count not a number":  strings.Replace(rec, backlogTracePopMark+"1 2 2", backlogTracePopMark+"1 x 2", 1),
		"a row of another form": rec + "R13-PASS BL-1 src/a.txt exit=9 exit-9\n",
		"an unknown word":       strings.Replace(rec, "UNGUARDED-READ", "READ", 1),
		"empty":                 "",
	}
	for name, text := range bad {
		if _, _, _, _, ok := backlogTraceReplay(text, manifest); ok {
			t.Errorf("%s: replayed", name)
		}
	}
}

const (
	traceGuarded   = "[ -r src/a.txt ] || exit 9; grep -qx 'needle' src/a.txt"
	traceUnguarded = "grep -qx 'needle' src/b.txt"
)

// traceRepo is a tree with one open shell receipt per line given.
func traceRepo(t *testing.T, lines ...string) base.World {
	t.Helper()
	ledger := pre
	for i, l := range lines {
		ledger += entry(strconv.Itoa(i+1), sh(l))
	}
	if len(lines) == 0 {
		ledger += entry("1", "verify: manual")
	}
	w, _ := scoreRepo(t, map[string]string{"src/a.txt": "alpha\n", "src/b.txt": "beta\n", ledgerRel: ledger})
	return w
}

func traceFindings(v backlogVerdict) string {
	var out []string
	for _, f := range v.Findings {
		if f.Rule != "R13" {
			out = append(out, "?"+f.Rule)
			continue
		}
		label, _, _ := strings.Cut(f.Text, ":")
		if f.Line == 0 {
			label = "whole"
		}
		out = append(out, label)
	}
	return strings.Join(out, " ")
}

func traceNote(v backlogVerdict, part string) bool {
	for _, n := range v.Notes {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

func TestBacklogTraceRuleGuardedAndNot(t *testing.T) {
	w := traceRepo(t, traceGuarded, traceUnguarded)
	before := git(t, w, "status", "--porcelain")
	r := scoreRunOf(t, w)
	v := backlogTraceRule(r)
	if v.Err != nil {
		t.Fatal(v.Err)
	}
	if got := traceFindings(v); got != "BL-2 whole" {
		t.Errorf("findings %q, want the unguarded read of BL-2 and the count: %+v", got, v)
	}
	if !traceNote(v, "R13-PASS\tBL-1\tsrc/a.txt\texit=9") || !traceNote(v, "2 judged") {
		t.Errorf("notes: %q", v.Notes)
	}
	if !traceNote(v, "UNGUARDED-READ\tBL-2\tsrc/b.txt\texit=2\t-") {
		t.Errorf("the unguarded row is not printed: %q", v.Notes)
	}
	for _, f := range v.Findings {
		if f.Line != 0 && !strings.HasPrefix(r.L.Doc.Lines[f.Line-1], "## BL-2 ") {
			t.Errorf("a finding that names another heading: %+v", f)
		}
	}
	names, _ := w.FS.ReadDir(filepath.Join(r.Common, backlogTraceStore))
	if len(names) != 0 {
		t.Errorf("a refused run wrote records: %v", names)
	}
	if after := git(t, w, "status", "--porcelain"); after != before {
		t.Errorf("the caller's tree changed: %q", after)
	}

	// The ceiling binds from both sides.
	r = scoreRunOf(t, w)
	r.Limits.Unguarded = 1
	if v = backlogTraceRule(r); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("one unguarded read against a ceiling of 1: %+v", v)
	}
	r = scoreRunOf(t, w)
	r.Limits.Unguarded = 2
	if v = backlogTraceRule(r); v.Err != nil || traceFindings(v) != "whole" || !traceNote(v, "2 replayed") {
		t.Errorf("one unguarded read against a ceiling of 2: %+v", v)
	}
}

func TestBacklogTraceRuleRecords(t *testing.T) {
	w := traceRepo(t, traceGuarded)
	r := scoreRunOf(t, w)
	v := backlogTraceRule(r)
	if v.Err != nil || len(v.Findings) != 0 || !traceNote(v, "1 judged, 0 replayed") || !traceNote(v, "1 named removals") {
		t.Fatalf("a guarded receipt: %+v", v)
	}
	store := filepath.Join(r.Common, backlogTraceStore)
	names, _ := w.FS.ReadDir(store)
	if len(names) != 1 || !strings.HasSuffix(names[0], ".green") {
		t.Fatalf("records: %v", names)
	}
	rec, _ := w.FS.ReadFile(filepath.Join(store, names[0]))
	if !strings.HasPrefix(string(rec), backlogTraceJudge+"\n") {
		t.Errorf("a record that does not open with its judge: %q", rec)
	}
	if v = backlogTraceRule(scoreRunOf(t, w)); v.Err != nil || len(v.Findings) != 0 || !traceNote(v, "0 judged, 1 replayed") {
		t.Errorf("the second run did not replay: %+v", v)
	}
	// A record that is not whole, or was written for something else, is measured again.
	for name, text := range map[string]string{
		"cut short":    strings.TrimSuffix(string(rec), "\n"),
		"another":      "r13-judge 7\nlabel BL-1\n" + backlogTraceRowsMark + "\n" + backlogTracePopMark + "0 0 0\n",
		"a green word": "green\n",
	} {
		if err := w.FS.WriteFile(filepath.Join(store, names[0]), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if v = backlogTraceRule(scoreRunOf(t, w)); v.Err != nil || !traceNote(v, "1 judged, 0 replayed") {
			t.Errorf("%s: replayed: %+v", name, v)
		}
	}
	// A changed file is a changed key.
	put(t, w, "src/a.txt", "alpha two\n")
	save(t, w)
	if v = backlogTraceRule(scoreRunOf(t, w)); v.Err != nil || !traceNote(v, "1 judged, 0 replayed") {
		t.Errorf("a changed named file replayed: %+v", v)
	}
}

func TestBacklogTraceRuleNotRun(t *testing.T) {
	w := traceRepo(t, traceUnguarded)
	r := scoreRunOf(t, w)
	r.Limits.TracedRemoval = false
	if v := backlogTraceRule(r); v.Err != nil || len(v.Findings) != 0 || !traceNote(v, "not run") {
		t.Errorf("switched off: %+v", v)
	}
	r = scoreRunOf(t, w)
	r.Reentered = true
	if v := backlogTraceRule(r); v.Err != nil || len(v.Findings) != 0 || !traceNote(v, "not run") {
		t.Errorf("inside a receipt: %+v", v)
	}
	r = scoreRunOf(t, w)
	r.MergeBase = ""
	if v := backlogTraceRule(r); v.Err == nil {
		t.Errorf("no base is a pass: %+v", v)
	}
}

func TestBacklogTraceRuleNothingOpen(t *testing.T) {
	w := traceRepo(t)
	r := scoreRunOf(t, w)
	if v := backlogTraceRule(r); v.Err != nil || len(v.Findings) != 0 || !traceNote(v, "not a clean result") {
		t.Errorf("no open shell receipt, ceiling 0: %+v", v)
	}
	r.Limits.Unguarded = 1
	if v := backlogTraceRule(r); v.Err != nil || traceFindings(v) != "whole" {
		t.Errorf("no open shell receipt, ceiling 1: %+v", v)
	}
}

// Where access times do not record reads, or cannot be set back, nothing is judged.
func TestBacklogTraceRuleProbe(t *testing.T) {
	for _, c := range []struct {
		name string
		want string
		fail func(base.Cmd) bool
	}{
		{"the epoch cannot be set", "(epoch-refused)", func(c base.Cmd) bool { return c.Argv[0] == "touch" && len(c.Argv) > 1 && c.Argv[1] == "-a" }},
		{"a read moves nothing", "(read-not-moved)", func(c base.Cmd) bool { return c.Argv[0] == "cat" }},
	} {
		w := traceRepo(t, traceGuarded)
		real := w.Run
		fail := c.fail
		w.Run = func(cmd base.Cmd) base.Out {
			if fail(cmd) {
				if cmd.Argv[0] == "cat" {
					return base.Out{}
				}
				return base.Out{Exit: 1}
			}
			return real(cmd)
		}
		r := scoreRunOf(t, w)
		v := backlogTraceRule(r)
		if v.Err == nil || len(v.Findings) != 0 || !strings.Contains(v.Err.Error(), c.want) {
			t.Errorf("%s: %+v", c.name, v)
		}
		if names, _ := w.FS.ReadDir(filepath.Join(r.Common, backlogTraceStore)); len(names) != 0 {
			t.Errorf("%s: records written: %v", c.name, names)
		}
	}
}

// A receipt whose script is not read by its own run, and one that reads nothing it names, are refusals.
func TestBacklogTraceRuleRefusals(t *testing.T) {
	w := traceRepo(t, "[ -r src/a.txt ] || exit 9; exit 1")
	if v := backlogTraceRule(scoreRunOf(t, w)); v.Err == nil || !strings.Contains(v.Err.Error(), "R13-REFUSED BL-1 no-named-read") {
		t.Errorf("names a file and reads none: %+v", v)
	}
}

// A receipt that measures nothing only while it is traced is refused; one that measures nothing either
// way is counted and not judged.
func TestBacklogTraceRuleTracedRunDiffers(t *testing.T) {
	w := traceRepo(t, `[ -z "${GIT_CONFIG_COUNT:-}" ] || exit 9; exit 1`)
	if v := backlogTraceRule(scoreRunOf(t, w)); v.Err == nil || !strings.Contains(v.Err.Error(), "traced-run-differs") {
		t.Errorf("measures nothing only when traced: %+v", v)
	}
	w = traceRepo(t, "exit 9")
	if v := backlogTraceRule(scoreRunOf(t, w)); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("measures nothing either way: %+v", v)
	}
}
