package round

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/steer"
)

func TestConvVerbWordsAreTheOnesTranscriptsAreReadBy(t *testing.T) {
	if ConvergeVerb != steer.VerbRoundConverge || ConvergeStateVerb != steer.VerbRoundConvergeState || ConvergeKindsVerb != steer.VerbRoundConvergeKinds {
		t.Fatalf("verbs %q %q %q", ConvergeVerb, ConvergeStateVerb, ConvergeKindsVerb)
	}
	names := map[string]bool{}
	for _, n := range base.Names() {
		names[n] = true
	}
	for _, v := range []string{ConvergeVerb, ConvergeStateVerb, ConvergeKindsVerb} {
		if !names[v] {
			t.Errorf("%q is not registered", v)
		}
	}
}

func TestConvStateWords(t *testing.T) {
	stops := ConvStopStates()
	sort.Strings(stops)
	want := []string{"CAPPED", "CEILING", "DIVERGENT", "REOPENED", "STALLED", "UNFILLED"}
	if !reflect.DeepEqual(stops, want) {
		t.Fatalf("stops %v", stops)
	}
	for _, s := range want {
		if !ConvStateIsStop(s) {
			t.Errorf("%s is a stop", s)
		}
	}
	for _, s := range []string{ConvStateContinue, ConvStateConverged, ConvStateResolved, "", "capped", "CAPPED ", "STOP"} {
		if ConvStateIsStop(s) {
			t.Errorf("%q is not a stop", s)
		}
	}
	if ConvStallThreshold != 2 || ConvReleaseCeilingDefault != 1 {
		t.Fatalf("threshold %d ceiling %d", ConvStallThreshold, ConvReleaseCeilingDefault)
	}
}

func TestReplacedRowsOfD2(t *testing.T) {
	old := convReplacedOld()
	wantVerb := map[string]string{
		"--series <prefix> | <pass file>...": "round converge",
		"--cycle-state":                      "round converge-state",
		"--kind-check":                       "round converge-kinds",
	}
	wantEmpty := []string{"--arms", "repair_field (read out of the file)", "vac_main (sourced)"}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	var empty []string
	seen := map[string]bool{}
	for _, r := range base.ReplacedAll() {
		if r.Old != old {
			continue
		}
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %q: exactly one of a verb and a note", r.Form)
		}
		if r.Verb == "" {
			empty = append(empty, r.Form)
			continue
		}
		verb, _ := strings.CutPrefix(r.Verb, "ai-dlc ")
		if verb != wantVerb[r.Form] {
			t.Errorf("row %q names %q, want %q", r.Form, verb, wantVerb[r.Form])
		}
		if !registered[verb] {
			t.Errorf("row %q names %q, which this package does not register", r.Form, verb)
		}
		seen[r.Form] = true
	}
	sort.Strings(empty)
	if !reflect.DeepEqual(empty, wantEmpty) {
		t.Errorf("rows with no command: %v, want %v", empty, wantEmpty)
	}
	if len(seen) != len(wantVerb) {
		t.Errorf("rows with a command: %v", seen)
	}
}

func TestConvRepairReaders(t *testing.T) {
	text := []byte("# record\n" +
		"- **edit sites:** two\n" +
		"artifact_sha_before: aaaa\n" +
		"  _edit:_ `" + convTestDoc("x") + "` line 4\n" +
		"- edit: second\n" +
		"- checks: [\"7\", '9b', 12] and 3\n" +
		"- empty:\n")
	if !ConvRepairField("edit", text) || ConvRepairField("artifact", text) || ConvRepairField("derivation", text) {
		t.Fatalf("field: edit %v artifact %v derivation %v", ConvRepairField("edit", text), ConvRepairField("artifact", text), ConvRepairField("derivation", text))
	}
	if got := ConvRepairValue("edit", text); got != convTestDoc("x") {
		t.Errorf("value of edit: %q", got)
	}
	if got := ConvRepairValue("artifact", text); got != "" {
		t.Errorf("value of artifact: %q", got)
	}
	if got := ConvRepairValue("artifact_sha_before", text); got != "aaaa" {
		t.Errorf("value of the before sha: %q", got)
	}
	if got, want := ConvRepairList("checks", text), []string{"7", "9b", "12", "and", "3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("list of checks: %q", got)
	}
	if got, want := ConvRepairList("edit", text), []string{convTestDoc("x"), "line", "4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("list of edit: %q", got)
	}
	if ConvRepairList("empty", text) != nil || ConvRepairList("absent", text) != nil || ConvRepairValue("empty", text) != "" {
		t.Errorf("an empty value and an absent label give nothing")
	}
	if ConvRepairField("edit", nil) {
		t.Errorf("no bytes carry no label")
	}
}

func convLiveAt(sec int) time.Time { return time.Unix(1700000000+int64(sec), 0) }

func TestConvLivePick(t *testing.T) {
	f := func(name string, sec int) ConvLiveFile { return ConvLiveFile{Name: name, ModTime: convLiveAt(sec)} }
	cases := []struct {
		what   string
		sprint string
		hasDir bool
		dirs   []string
		files  []ConvLiveFile
		scope  string
		prefix string
	}{
		{"the newest conforming name wins", "289", true, nil,
			[]ConvLiveFile{f("prd-adversarial-p1.md", 1), f("prd-adversarial-p2.md", 2), f("arch-adversarial-pass3.md", 3)},
			ConvLiveScopeSeries, "arch-adversarial-"},
		{"a name that does not end in the token is never the series, even when newest", "289", true, nil,
			[]ConvLiveFile{f("s289-adversarial-pass1-discovery.md", 9), f("prd-adversarial-sprint-150.md", 8), f("prd-adversarial-p1.md", 1)},
			ConvLiveScopeSeries, "prd-adversarial-"},
		{"only names that do not end in the token", "289", true, nil,
			[]ConvLiveFile{f("s289-adversarial-pass1-discovery.md", 9), f("prd-adversarial-p.md", 8), f("prd-adversarial-q1.md", 7), f("prd-adversarial-p1.txt", 6)},
			ConvLiveScopeNone, ""},
		{"records beside the passes are skipped", "5", true, nil,
			[]ConvLiveFile{f("x-adversarial-resolution-p2.md", 9), f("x-adversarial-repair-p1.md", 8), f("x-adversarial-p1.md", 1)},
			ConvLiveScopeSeries, "x-adversarial-"},
		{"the word before adversarial is the artifact's", "5", true, nil,
			[]ConvLiveFile{f("repair-plan-adversarial-p1.md", 9), f("x-adversarial-p1.md", 1)},
			ConvLiveScopeSeries, "repair-plan-adversarial-"},
		{"the record word with both dashes, before adversarial", "5", true, nil,
			[]ConvLiveFile{f("x-repair-plan-adversarial-p1.md", 9), f("y-resolution-z-adversarial-p1.md", 8)},
			ConvLiveScopeSeries, "x-repair-plan-adversarial-"},
		{"the word without its closing dash is not a record", "5", true, nil,
			[]ConvLiveFile{f("x-adversarial-repairs-p1.md", 9)},
			ConvLiveScopeSeries, "x-adversarial-repairs-"},
		{"no adversarial before the token", "5", true, nil,
			[]ConvLiveFile{f("x-review-p1.md", 9), f(".x-adversarial-p1.md", 8)},
			ConvLiveScopeNone, ""},
		{"equal times: name order", "5", true, nil,
			[]ConvLiveFile{f("b-adversarial-p1.md", 4), f("a-adversarial-p1.md", 4), f("c-adversarial-p1.md", 4)},
			ConvLiveScopeSeries, "a-adversarial-"},
		{"equal times, given the other way round", "5", true, nil,
			[]ConvLiveFile{f("c-adversarial-p1.md", 4), f("a-adversarial-p1.md", 4), f("b-adversarial-p1.md", 4)},
			ConvLiveScopeSeries, "a-adversarial-"},
		{"an empty directory", "5", true, nil, nil, ConvLiveScopeNone, ""},
		{"an empty sprint id", "", true, nil, []ConvLiveFile{f("x-adversarial-p1.md", 1)}, ConvLiveScopeUnresolved, ""},
		{"a sprint id that is not digits", "5a", true, nil, []ConvLiveFile{f("x-adversarial-p1.md", 1)}, ConvLiveScopeUnresolved, ""},
		{"no sprint directory at all", "5", false, nil, nil, ConvLiveScopeNone, ""},
		{"a sprint before its first artifact", "5", false, []string{"s3", "s4"}, nil, ConvLiveScopePending, ""},
		{"sprint 1 is never pending", "1", false, []string{"s0", "s2x"}, nil, ConvLiveScopeMisdeclared, ""},
		{"the sprint before is absent", "5", false, []string{"s3"}, nil, ConvLiveScopeMisdeclared, ""},
		{"a later sprint exists", "5", false, []string{"s4", "s6"}, nil, ConvLiveScopeMisdeclared, ""},
		{"a later sprint written with a zero first", "5", false, []string{"s4", "s06"}, nil, ConvLiveScopeMisdeclared, ""},
		{"a name that is not all digits is no later sprint", "5", false, []string{"s4", "s9-old"}, nil, ConvLiveScopePending, ""},
		{"ten follows nine", "10", false, []string{"s9"}, nil, ConvLiveScopePending, ""},
		{"nine is not ninety", "10", false, []string{"s90"}, nil, ConvLiveScopeMisdeclared, ""},
	}
	for _, c := range cases {
		scope, prefix := ConvLivePick(c.sprint, c.hasDir, c.dirs, c.files)
		if scope != c.scope || prefix != c.prefix {
			t.Errorf("%s: got %s %q, want %s %q", c.what, scope, prefix, c.scope, c.prefix)
		}
	}
}

// convLivePut writes a file under the test's root and sets when it was changed.
func convLivePut(t *testing.T, root, rel string, sec int) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, convLiveAt(sec), convLiveAt(sec)); err != nil {
		t.Fatal(err)
	}
}

func TestConvLiveRead(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("some/where")}} {
		w, _ := basetest.World(t, opts...)
		// A project directory carrying the record words does not empty the pick.
		art := w.Root + "/made-up-repair-/plans"
		rel := "made-up-repair-/plans"
		convLivePut(t, w.Root, rel+"/s7/prd-adversarial-p1.md", 1)
		convLivePut(t, w.Root, rel+"/s7/prd-adversarial-p2.md", 5)
		convLivePut(t, w.Root, rel+"/s7/arch-adversarial-resolution-p2.md", 9)
		convLivePut(t, w.Root, rel+"/s7/arch-adversarial-pass1-notes.md", 8)
		convLivePut(t, w.Root, rel+"/s7/x-adversarial-p9.md/inside-adversarial-p1.md", 20) // a directory named as a pass
		convLivePut(t, w.Root, rel+"/s8/later-adversarial-p1.md", 30)                      // newer, another sprint's
		convLivePut(t, w.Root, rel+"/s9x/keep", 1)
		got := convLiveRead(w, art, "7")
		want := ConvLive{Sprint: "7", Dir: art + "/s7", Series: art + "/s7/prd-adversarial-", Scope: ConvLiveScopeSeries}
		if got != want {
			t.Errorf("sprint 7: got %+v, want %+v", got, want)
		}
		if got := convLiveRead(w, art, "9"); got.Scope != ConvLiveScopePending || got.Series != "" || got.Dir != art+"/s9" {
			t.Errorf("sprint 9: %+v", got)
		}
		if got := convLiveRead(w, art, "12"); got.Scope != ConvLiveScopeMisdeclared || got.Series != "" {
			t.Errorf("sprint 12: %+v", got)
		}
		if got := convLiveRead(w, art, ""); got != (ConvLive{Scope: ConvLiveScopeUnresolved}) {
			t.Errorf("no sprint id: %+v", got)
		}
		if got := convLiveRead(w, w.Root+"/nowhere", "7"); got.Scope != ConvLiveScopeNone {
			t.Errorf("no planning directory: %+v", got)
		}
		// A project that declares no sprint: unresolved, however many series stand in its directories.
		if got := ConvLiveSeries(w, art); got.Unread == "" || got != (ConvLive{Scope: ConvLiveScopeUnresolved, Unread: got.Unread}) {
			t.Errorf("no declared sprint: %+v", got)
		}
	}
}

// An argument fault is the same answer from all three verbs: Exit 2, the usage, no state and no outcome.
func TestConvVerbsArgumentFault(t *testing.T) {
	basetest.Beside(t)
	for name, verb := range map[string]func(base.World, []string) base.Result{
		ConvergeVerb: Converge, ConvergeStateVerb: ConvergeState, ConvergeKindsVerb: ConvergeKinds,
	} {
		w, c := basetest.World(t)
		r := verb(w, []string{"--series"})
		if r.Exit != 2 || r.Status != "" || r.Values[ConvValueState] != "" {
			t.Errorf("%s: got %+v", name, r)
		}
		if !strings.Contains(c.Stderr(), name) {
			t.Errorf("%s: stderr %q does not name the verb", name, c.Stderr())
		}
		// The nearest miss: the flag with its value is read, and the series that is not there is answered.
		w, _ = basetest.World(t)
		if r := verb(w, []string{"--series", w.Root + "/none-"}); r.Exit == 2 {
			t.Errorf("%s: a series named in full answered exit 2: %+v", name, r)
		}
	}
}
