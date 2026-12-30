package gate

import (
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func TestArmsStoriesAndSeries(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	known := map[string]ruleFunc{"r": armsPass("PASS")}
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r", Args: []string{"{STORY}"}, Skips: []string{skipNoStories}},
		Row{ID: "x2", Kind: KindScript, Rule: "r", Args: []string{"{STORIES}"}},
		Row{ID: "x3", Kind: KindScript, Rule: "r", Args: []string{"{SERIES}"}}, Row{ID: "26", Kind: KindScript})
	ask := armsToyAsk
	ask.Series = []string{"p/a", "p/b"}
	put(t, w, planDir+"/s7/stories/notes.txt", "")
	put(t, w, planDir+"/s7/stories/.hidden.md", "")
	o := armsWith(w, ask, g, known)
	x1, _ := o.row("x1")
	x2, _ := o.row("x2")
	if x1.Result != resSkip || x1.Evidence != "reason=no-stories" || x2.Result != resFail || x2.Message != "examined-nothing" {
		t.Errorf("a sprint with no story: %+v %+v %s", x1, x2, o.Why)
	}
	ask.Stories = []string{"docs/a.md"}
	o = armsWith(w, ask, g, known)
	x1, _ = o.row("x1")
	x3, _ := o.row("x3")
	last, _ := o.row("26")
	if o.Exit != 0 || x1.Message != "PASS "+w.Root+"/docs/a.md" || last.Message != "runs at close" {
		t.Fatalf("%+v", o)
	}
	file, _, _ := strings.Cut(x3.Evidence, ":")
	if one, two := get(t, w, file), get(t, w, strings.Replace(file, ".0.out", ".1.out", 1)); one != "PASS p/a\n" || two != "PASS p/b\n" {
		t.Errorf("one run for each series: %+v, %q %q", x3, one, two)
	}
	rows, err := record.CheckpointRows(w, o.Nonce)
	for _, r := range rows {
		if r.ID == "26" || r.ID == "12" {
			t.Errorf("the ledger holds a row nobody answered: %+v", r)
		}
	}
	if err != nil || len(rows) != 5 {
		t.Errorf("%+v %v", rows, err)
	}
}

func TestArmsWhereAProjectKeepsItsArms(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->", "1|"))
	armsPutOurs(t, w, "core/skills/ai-dlc/core-manifest"+".md", "x\nconsumer_machinery_home: tools/own/\n")
	put(t, w, "tools/own/a.sh", "echo GATE-ARM EXT-1 PASS examined=1 - own\n")
	o := armsWith(w, armsToyAsk, armsToy(), nil)
	if x, _ := o.row("EXT-1"); o.Exit != 0 || x.Message != "own" {
		t.Fatalf("%+v", o)
	}
	armsPutOurs(t, w, "core/skills/ai-dlc/core-manifest"+".md", "x\xff\nconsumer_machinery_home: tools/own/\n")
	if o := armsWith(w, armsToyAsk, armsToy(), nil); o.Exit != 2 || o.Nonce != "" || !strings.Contains(o.Why, "not UTF-8") {
		t.Errorf("a manifest that is not UTF-8: %+v", o)
	}
	armsPutOurs(t, w, "core/skills/ai-dlc/core-manifest"+".md", "x\nconsumer_machinery_home: tools/own/\n")
	list, _, err := record.LookWorklistRead(w, o.Nonce)
	if err != nil || len(list) != 2 || list[0].Entry != "" || list[1].Entry != "" {
		t.Errorf("a core check whose number an extension reuses names no file: %+v %v", list, err)
	}
	if err := os.Remove(w.Root + "/tools/own/a.sh"); err != nil {
		t.Fatal(err)
	}
	put(t, w, "tools/own/a.sh/x", "")
	if x, _ := armsWith(w, armsToyAsk, armsToy(), nil).row("EXT-1"); x.Result != resFail || !strings.Contains(x.Message, "not a plain file") {
		t.Errorf("a directory for a script: %+v", x)
	}
}

// TestArmsOfTwoManifests: of two manifests the first that names a home says it.
func TestArmsOfTwoManifests(t *testing.T) {
	for first, want := range map[string]string{"x\n": "own", "consumer_machinery_home: " + armsTestHome + "\n": "default",
		"x\rconsumer_machinery_home: " + armsTestHome + "\r": "default", "x\r\nconsumer_machinery_home: " + armsTestHome + "\r\n": "default"} {
		w, _ := armsProject(t)
		w = atRoot(w, w.Root)
		armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->"))
		put(t, w, ".claude/skills/ai-dlc/core-manifest"+".md", first)
		put(t, w, "core/skills/ai-dlc/core-manifest"+".md", "consumer_machinery_home: tools/own/\n")
		put(t, w, "tools/own/a.sh", "echo GATE-ARM EXT-1 PASS examined=1 - own\n")
		put(t, w, armsTestHome+"a.sh", "echo GATE-ARM EXT-1 PASS examined=1 - default\n")
		o := armsWith(w, armsToyAsk, armsToy(), nil)
		if x, _ := o.row("EXT-1"); x.Message != want {
			t.Errorf("%q first: %+v %s", first, x, o.Why)
		}
	}
}

func TestArmsSmallAnswers(t *testing.T) {
	if _, _, refused := armsFlags([]string{"--gate", "story", "--gate", "story"}); !strings.Contains(refused, "given twice") {
		t.Errorf("%q", refused)
	}
	n := func(examined string) answer { return answer{resPass, examined, "-", ""} }
	if got := armsFoldNative([]answer{n("9223372036854775807"), n("1")}); got.Result != resFail {
		t.Errorf("a sum too large to hold: %+v", got)
	}
	if _, refused := fillWords([]string{"{STORIES}"}, rowValues{Stories: []string{"-x.md"}}); refused == "" {
		t.Error("a story that reads as a flag was taken")
	}
	w, c := basetest.World(t)
	c.SetStdin([]byte("typed\n"))
	runRule(w, func(w base.World, _ []string) base.Result {
		if n, _ := w.Stdin.Read(make([]byte, 9)); n != 0 {
			t.Error("a rule read the gate's own standard input")
		}
		return base.Result{}
	}, nil)
	basetest.Stub(t, "check toy", func(base.World, []string) base.Result { return base.Result{} })
	if res := Verdict(w, []string{"gate", "verdict", "check", "toy"}); res.Exit != 2 {
		t.Errorf("the verdict of a verdict: %+v", res)
	}
	m := checks.AdjudMap{NonCatalogUnits: []checks.AdjudMapUnit{{ID: "u", Adjudication: "lead", GateTypes: []string{"story"}}}}
	for id, want := range map[string]string{"u": "", "other": "unit u names gate type story and has no row"} {
		var got []string
		for _, f := range tableFindings(GateRows{ID: "story", Type: "story", Rows: []Row{{ID: id, Kind: KindLead}}}, nil, m) {
			got = append(got, f.Text)
		}
		if text := strings.Join(got, "|"); want == "" && text != "" || !strings.Contains(text, want) {
			t.Errorf("%s: %q", id, text)
		}
	}
}

// TestArmsTheAdoptionRowAnswersItself: the row that asks about spec adoption runs and cites its own output, where
// a row beside it is skipped by that answer.
func TestArmsTheAdoptionRowAnswersItself(t *testing.T) {
	w, _ := armsProject(t)
	adoption := func(w base.World, _ []string) base.Result {
		_, _ = w.Stdout.Write([]byte("before it\n"))
		return base.Result{Status: resSkip, Reason: skipPreAdoption}
	}
	setRules(t, func(w base.World, _ string, args []string) base.Result { return adoption(w, args) }, ruleSpecAdoption)
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: ruleSpecAdoption, Args: []string{"{SPRINT}"}, Skips: []string{skipPreAdoption}},
		Row{ID: "x2", Kind: KindScript, Rule: "r", Args: []string{"{SHA}"}, Skips: []string{skipPreAdoption}})
	o := armsWith(atRoot(w, w.Root), armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS"), ruleSpecAdoption: adoption})
	x1, _ := o.row("x1")
	x2, _ := o.row("x2")
	if o.Exit != 0 || x1.Result != resSkip || x2.Result != resSkip || !strings.Contains(tree(t, w), "/x1.out before it") || strings.Contains(tree(t, w), "/x2.out") {
		t.Errorf("%+v\n%s", o, armsTree(t, w))
	}
}

func TestArmsTwoRowsOfOneRule(t *testing.T) {
	r := func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"arms": "x1\tPASS\t2\t-\tfine\nx2\tFAIL\t1\t-\tno"}, Exit: 1}
	}
	w, _ := armsProject(t)
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"}, Row{ID: "x2", Kind: KindMulti, From: "x1"})
	o := armsWith(atRoot(w, w.Root), armsToyAsk, g, map[string]ruleFunc{"r": r})
	x1, _ := o.row("x1")
	x2, _ := o.row("x2")
	if x1.Result != resPass || x2.Result != resFail || x2.Message != "no" {
		t.Errorf("%+v %+v", x1, x2)
	}
}

// TestArmsAGateOpenedMeanwhile: the rows take their time, and a gate that opened while they ran keeps its marker.
func TestArmsAGateOpenedMeanwhile(t *testing.T) {
	w, c := armsProject(t)
	w = atRoot(w, w.Root)
	pass := map[string]ruleFunc{"r": armsPass("PASS")}
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
	other := g
	other.ID = "toy-2"
	for name, inner := range map[string]struct {
		later time.Duration
		says  string
	}{"a second later": {time.Second, "of gate toy-2 is open"}, "in the same second": {0, "opened in the same second"}} {
		var first armsOutcome
		between := ""
		slow := func(w base.World, args []string) base.Result {
			c.Advance(inner.later)
			first = armsWith(w, armsToyAsk, other, pass)
			between = armsTree(t, w)
			return pass["r"](w, args)
		}
		o := armsWith(w, armsToyAsk, g, map[string]ruleFunc{"r": slow})
		open, err := record.CheckpointOpenNonce(w)
		if first.Exit != 0 || o.Exit != 2 || !strings.Contains(o.Why, inner.says) || err != nil || open.Nonce != first.Nonce || armsTree(t, w) != between {
			t.Errorf("%s: first %+v, then %+v; open %+v %v", name, first, o, open, err)
		}
		if err := record.CheckpointCloseGate(w, first.Nonce); err != nil {
			t.Fatal(err)
		}
		c.Advance(time.Minute)
	}
}

type armsNoRemoveFS struct {
	base.FS
	word string
}

func (f armsNoRemoveFS) Remove(p string) error {
	if strings.HasSuffix(p, f.word) {
		return os.ErrPermission
	}
	return f.FS.Remove(p)
}

// TestArmsAMarkerHalfMade: the gate that was left cannot be forgotten, so the new one is not opened, and OPEN is
// what it was.
func TestArmsAMarkerHalfMade(t *testing.T) {
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
	for _, open := range []string{"", "planning-20290101T000000Z\n"} {
		w, _ := armsProject(t)
		w = atRoot(w, w.Root)
		dir := strings.TrimPrefix(record.CheckpointDir(w), w.Root+"/")
		put(t, w, dir+"/LEFT", "story-20290101T000000Z\tx\ty\tz\n")
		if open != "" {
			put(t, w, dir+"/OPEN", open)
		}
		before := armsTree(t, w)
		broken := w
		broken.FS = armsNoRemoveFS{w.FS, "/LEFT"}
		if o := armsWith(broken, armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS")}); o.Exit != 2 || armsTree(t, w) != before {
			t.Errorf("OPEN %q: %+v\n%s", open, o, armsTree(t, w))
		}
	}
}

// TestArmsAHiddenDirectory: a pattern's star does not take a name that opens with a dot.
func TestArmsAHiddenDirectory(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	put(t, w, "specs/s7/.old/a", "")
	if dir, refused := armsFirstDir(w, "specs/s7/*"); refused == "" {
		t.Errorf("only a hidden one: %q", dir)
	}
	put(t, w, "specs/s7/alpha/a", "")
	for pattern, want := range map[string]string{"specs/s7/*": "alpha", "specs/s7/.*": ".old"} {
		if dir, refused := armsFirstDir(w, pattern); refused != "" || !strings.HasSuffix(dir, "specs/s7/"+want) {
			t.Errorf("%s: %q %s", pattern, dir, refused)
		}
	}
}
