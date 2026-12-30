package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const armsExtFile = "core/skills/ai-dlc/extensions/ours.md"

const armsTestHome = "scripts/ai-dlc" + "-local/"

// armsProject is a small project with this repository's own gate file, enforcement map and schemas in it.
func armsProject(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	armsInDistribution(t)
	w, c := basetest.World(t, opts...)
	if err := armsLay(w); err != nil {
		t.Fatal(err)
	}
	return w, c
}

// armsInDistribution skips the test in an installed tree.
func armsInDistribution(t *testing.T) {
	t.Helper()
	if _, err := os.Stat("../../../../../core/skills/ai-dlc/steps"); err != nil {
		t.Skipf("not in the distribution: %v", err)
	}
}

// armsLay puts armsProject's files into a project.
func armsLay(w base.World) error {
	files := []string{"core/skills/ai-dlc/steps/gate-validation" + ".md", "core/skills/ai-dlc/enforcement-map" + ".yaml"}
	dir, err := shippedDir()
	if err != nil {
		return err
	}
	schemas, err := filepath.Glob(dir + "/schemas/*.json")
	if err != nil || len(schemas) == 0 {
		return fmt.Errorf("no schema: %v", err)
	}
	for _, s := range schemas {
		files = append(files, "core/schemas/"+filepath.Base(s))
	}
	return madeOurs(w, shipped, files...)
}

// armsPutOurs puts one of our files where the World's layout has it.
func armsPutOurs(t *testing.T, w base.World, dist, text string) {
	t.Helper()
	p, ok := record.OursPath(w, dist)
	if !ok {
		t.Fatalf("%s has no place in this layout", dist)
	}
	put(t, w, strings.TrimPrefix(p, w.Root+"/"), text)
}

func armsPass(line string) ruleFunc {
	return func(w base.World, args []string) base.Result {
		_, _ = w.Stdout.Write([]byte(line + " " + strings.Join(args, " ") + "\n"))
		return base.Result{}
	}
}

func armsFails(line string) ruleFunc {
	return func(w base.World, args []string) base.Result {
		_, _ = w.Stdout.Write([]byte("looked\n" + line + "\n"))
		return base.Result{Exit: 1}
	}
}

// armsToy is a gate of a few rows whose judgment rows are the story gate's.
func armsToy(rows ...Row) GateRows {
	return GateRows{ID: "toy", Type: "story", Rows: joinRows(judgment("1", "2"), rows, lead("12", "H1"))}
}

var armsToyAsk = armsAsk{Gate: "toy", Sprint: "7", Step: "s.md"}

func armsTree(t *testing.T, w base.World) string {
	var kept []string
	for _, l := range strings.Split(tree(t, w), "\n") {
		if name, _, _ := strings.Cut(l, " "); !strings.Contains(name, "/"+armsRunDir+"/2") { // the rows' own output files
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

func TestArmsACleanGateIsOpened(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(name, func(t *testing.T) {
			w, _ := armsProject(t, opts...)
			w = atRoot(w, w.Root)
			put(t, w, planDir+"/s7/stories/a.md", "a\n")
			put(t, w, planDir+"/s7/stories/b.md", "b\n")
			g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r", Args: []string{"{STORY}"}},
				Row{ID: "x2", Kind: KindScript, Rule: "r", Args: []string{"{STORIES:--story}", "{SPRINT}"}})
			o := armsWith(w, armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS")})
			if o.Exit != 0 || o.Nonce != "story-"+w.Now().UTC().Format("20060102T150405Z") {
				t.Fatalf("%+v", o)
			}
			if x, _ := o.row("x1"); x.Result != resPass || x.Examined != "2" {
				t.Errorf("one run for each story: %+v", x)
			}
			x, _ := o.row("x2")
			if want := "PASS --story " + planDir + "/s7/stories/a.md --story " + planDir + "/s7/stories/b.md 7"; x.Message != want {
				t.Errorf("%q, want %q", x.Message, want)
			}
			file, _, _ := strings.Cut(x.Evidence, ":")
			if get(t, w, file) != x.Message+"\n" {
				t.Errorf("the evidence %s names a file that holds %q", x.Evidence, get(t, w, file))
			}
			open, err := record.CheckpointOpenNonce(w)
			if err != nil || open.Nonce != o.Nonce {
				t.Errorf("open: %+v %v", open, err)
			}
			rows, _ := record.CheckpointRows(w, o.Nonce)
			said := ""
			for _, r := range rows {
				said += r.ID + "=" + r.Verdict + " "
			}
			if said != "1=PENDING 2=PENDING x1=PASS x2=PASS " {
				t.Errorf("ledger: %s", said)
			}
			list, there, err := record.LookWorklistRead(w, o.Nonce)
			if err != nil || !there || len(list) != 2 || list[0].Check != "1" || list[1].Check != "2" || list[0].Offset == 0 {
				t.Errorf("worklist: %+v %v %v", list, there, err)
			}
			rec, err := record.GateRunRead(w, o.Nonce)
			if err != nil || rec.Gate != "toy" || rec.Sprint != "7" || strings.Join(rec.Judgment, " ") != "1 2" || len(rec.Stories) != 2 || len(rec.Rows) != 6 {
				t.Errorf("record: %+v %v", rec, err)
			}
			if strings.Join(o.LeadRows, " ") != "H1" {
				t.Errorf("owed: %v", o.LeadRows)
			}
			lines := armsLines("toy", o, "again")
			end := lines[len(lines)-3:]
			if end[0] != "LEAD-ROWS: H1" || end[1] != "ADJUDICATE "+o.Worklist+" nonce="+o.Nonce ||
				end[2] != "GATE-RUN toy arms ADJUDICATE nonce="+o.Nonce+" pass=2 fail=0 skip=0 pending=4" {
				t.Errorf("%s", strings.Join(end, "\n"))
			}
		})
	}
}

func TestArmsAFailedRowOpensNothing(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	before := armsTree(t, w)
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "bad"}, Row{ID: "x2", Kind: KindScript, Rule: "good"},
		Row{ID: "x3", Kind: KindScript, Rule: "panics"}, Row{ID: "x4", Kind: KindScript, Rule: "silent"})
	o := armsWith(w, armsToyAsk, g, map[string]ruleFunc{"bad": armsFails("FAIL it is wrong"), "good": armsPass("PASS"),
		"panics": func(base.World, []string) base.Result { panic("nil map") },
		"silent": func(base.World, []string) base.Result { return base.Result{} }})
	if o.Exit != 1 || o.Nonce != "" || armsTree(t, w) != before {
		t.Fatalf("%+v\n%s", o, armsTree(t, w))
	}
	text := strings.Join(armsLines("toy", o, "again"), "\n")
	for _, want := range []string{"GATE-RESULT x1 FAIL", "GATE-RESULT x2 PASS", "x3 FAIL", "the rule panicked: nil map", "x4 FAIL", "the rule returned nothing",
		"REMEDY x1 ", "REMEDY x3 ", "REMEDY x4 ", "GATE-RUN toy arms FAIL nonce=- pass=1 fail=3 skip=0 pending=4"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "REMEDY x2") || strings.Contains(text, "LEAD-ROWS") {
		t.Errorf("%s", text)
	}
}

func TestArmsAnotherOpenGate(t *testing.T) {
	w, c := armsProject(t)
	w = atRoot(w, w.Root)
	known := map[string]ruleFunc{"r": armsPass("PASS")}
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
	first := armsWith(w, armsToyAsk, g, known)
	if first.Exit != 0 {
		t.Fatalf("%+v", first)
	}
	c.Advance(time.Minute)
	other := g
	other.ID = "toy-2"
	before := tree(t, w)
	if o := armsWith(w, armsToyAsk, other, known); o.Exit != 2 || !strings.Contains(o.Why, "of gate toy is open") || tree(t, w) != before {
		t.Errorf("%+v", o)
	}
	again := armsWith(w, armsToyAsk, g, known)
	if again.Exit != 0 || again.Nonce == first.Nonce {
		t.Errorf("the same gate again: %+v", again)
	}
	rec := outDir + "/" + armsRunDir + "/" + again.Nonce + ".json"
	put(t, w, rec, "{")
	c.Advance(time.Minute)
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 2 || !strings.Contains(o.Why, "cannot be read") {
		t.Errorf("a record that cannot be read: %+v", o)
	}
	marker := strings.TrimPrefix(record.CheckpointDir(w), w.Root+"/") + "/OPEN"
	kept := get(t, w, marker)
	put(t, w, marker, "a/b\n")
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 2 || !strings.Contains(o.Why, "when that refuses the nonce, delete the file ") {
		t.Errorf("a marker close would not take: %+v", o)
	}
	put(t, w, marker, kept)
	if err := os.Remove(filepath.Join(w.Root, rec)); err != nil {
		t.Fatal(err)
	}
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 0 {
		t.Errorf("an open nonce no gate run left: %+v", o)
	}
}

// TestArmsCannotRun: each of these ends before a row runs, and nothing is written.
func TestArmsCannotRun(t *testing.T) {
	run := false
	known := map[string]ruleFunc{"r": func(base.World, []string) base.Result { run = true; return base.Result{} }}
	row := func(args ...string) []Row { return []Row{{ID: "x1", Kind: KindScript, Rule: "r", Args: args}} }
	for name, c := range map[string]struct {
		ask  func(*armsAsk)
		rows []Row
		why  string
	}{
		"no sprint":            {func(a *armsAsk) { a.Sprint = "" }, row(), "--sprint"},
		"a sprint with words":  {func(a *armsAsk) { a.Sprint = "s7" }, row(), "--sprint"},
		"a sprint, zero first": {func(a *armsAsk) { a.Sprint = "07" }, row(), "without zeros in front"},
		"a sprint too long":    {func(a *armsAsk) { a.Sprint = "10000000000000000000" }, row(), "is not a sprint number"},
		"a step with a path":   {func(a *armsAsk) { a.Step = "a/s.md" }, row(), "--step"},
		"unfilled":             {nil, row("{SHA}"), "{SHA} is unfilled"},
		"not a sha":            {func(a *armsAsk) { a.Sha = "HEAD" }, row("{SHA}"), "outside its grammar"},
		"a flag for a value":   {func(a *armsAsk) { a.Transcript = "--count" }, row("{TRANSCRIPT}"), "outside its grammar"},
		"no such directory":    {nil, row("docs/*"), "matches no directory"},
		"no such rule":         {nil, []Row{{ID: "x1", Kind: KindScript, Rule: "q"}}, "not there"},
		"a judgment row more":  {nil, judgment("17"), "disagree with the checks an adjudicator judges at story: 17"},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := armsProject(t)
			w = atRoot(w, w.Root)
			ask := armsToyAsk
			if c.ask != nil {
				c.ask(&ask)
			}
			before := tree(t, w)
			if o := armsWith(w, ask, armsToy(c.rows...), known); o.Exit != 2 || !strings.Contains(o.Why, c.why) || run {
				t.Errorf("%+v, ran %v", o, run)
			}
			if tree(t, w) != before {
				t.Error("something was written")
			}
		})
	}
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	whole := armsToy()
	whole.ID = "story"
	if o := armsWith(w, armsToyAsk, whole, known); o.Exit != 2 || !strings.Contains(o.Why, "disagree") {
		t.Errorf("a gate that lacks a judgment row of its type: %+v", o)
	}
}

func TestArmsPreAdoption(t *testing.T) {
	early := func(w base.World, _ []string) base.Result {
		_, _ = w.Stdout.Write([]byte("before adoption\n"))
		return base.Result{Status: resSkip, Reason: skipPreAdoption}
	}
	for name, c := range map[string]struct {
		adoption ruleFunc
		want     string
	}{
		"before":             {early, "SKIP"},
		"after":              {armsPass("PASS"), "PASS"},
		"cannot be told":     {func(base.World, []string) base.Result { return base.Result{Exit: 2} }, "PASS"},
		"a word and no skip": {func(base.World, []string) base.Result { return base.Result{Reason: skipPreAdoption} }, "PASS"},
		"skips for others":   {func(base.World, []string) base.Result { return base.Result{Status: resSkip, Reason: skipEmpty} }, "PASS"},
	} {
		w, _ := armsProject(t)
		w = atRoot(w, w.Root)
		g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r", Skips: []string{skipPreAdoption}}, Row{ID: "x2", Kind: KindScript, Rule: "r"})
		o := armsWith(w, armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS ran"), ruleSpecAdoption: c.adoption})
		x1, _ := o.row("x1")
		x2, _ := o.row("x2")
		if x1.Result != c.want || x2.Result != resPass || c.want == resSkip && x1.Evidence != "reason=pre-adoption" {
			t.Errorf("%s: %+v %+v %s", name, x1, x2, o.Why)
		}
	}
	// A project's check may skip for the same reason, but not one whose script has the old name of the rule itself.
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	arm := func(s string) string { return "<!-- GATE_ARM: " + s + " | native | skip=pre-adoption -->" }
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|"+arm("a.sh"), "EXT-2|"+arm(adoptScript)))
	put(t, w, armsTestHome+"a.sh", "echo GATE-ARM EXT-1 FAIL examined=1 - no\n")
	put(t, w, armsTestHome+adoptScript, "echo GATE-ARM EXT-2 FAIL examined=1 - no\n")
	o := armsWith(w, armsToyAsk, armsToy(), map[string]ruleFunc{ruleSpecAdoption: early})
	one, _ := o.row("EXT-1")
	two, _ := o.row("EXT-2")
	if one.Result != resSkip || two.Result != resFail || two.Message != "no" {
		t.Errorf("%+v %+v %s", one, two, o.Why)
	}
}

func TestArmsSharedRule(t *testing.T) {
	arms := "x1\tPASS\t2\t-\tfine\nx2\tSKIP\t0\treason=empty\tnone"
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"}, Row{ID: "x2", Kind: KindMulti, From: "x1", Skips: []string{skipEmpty}},
		Row{ID: "x3", Kind: KindMulti, From: "x1"})
	for name, c := range map[string]struct {
		res  base.Result
		want string
	}{
		"each its own":      {base.Result{Values: map[string]string{"arms": arms + "\nx3\tPASS\t1\t-\tok"}}, "PASS SKIP PASS"},
		"one unanswered":    {base.Result{Values: map[string]string{"arms": arms}}, "PASS SKIP FAIL"},
		"a skip undeclared": {base.Result{Values: map[string]string{"arms": arms + "\nx3\tSKIP\t0\treason=empty\t"}}, "PASS SKIP FAIL"},
		"looked at nothing": {base.Result{Values: map[string]string{"arms": arms + "\nx3\tPASS\t0\t-\t"}}, "PASS SKIP FAIL"},
		"another's row":     {base.Result{Values: map[string]string{"arms": arms + "\nx9\tPASS\t1\t-\tok"}}, "FAIL FAIL FAIL"},
		"twice":             {base.Result{Values: map[string]string{"arms": arms + "\nx1\tPASS\t1\t-\tok"}}, "FAIL FAIL FAIL"},
		"refused, no FAIL":  {base.Result{Exit: 1, Values: map[string]string{"arms": arms + "\nx3\tPASS\t1\t-\tok"}}, "FAIL FAIL FAIL"},
		"refused, one FAIL": {base.Result{Exit: 1, Values: map[string]string{"arms": arms + "\nx3\tFAIL\t1\t-\tno"}}, "PASS SKIP FAIL"},
		"skips and answers": {base.Result{Status: resSkip, Reason: "empty", Values: map[string]string{"arms": arms + "\nx3\tPASS\t1\t-\tok"}}, "FAIL FAIL FAIL"},
		"no answer":         {base.Result{}, "FAIL FAIL FAIL"},
	} {
		w, _ := armsProject(t)
		o := armsWith(atRoot(w, w.Root), armsToyAsk, g, map[string]ruleFunc{"r": func(base.World, []string) base.Result { return c.res }})
		var got []string
		for _, id := range []string{"x1", "x2", "x3"} {
			x, _ := o.row(id)
			got = append(got, x.Result)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %s", name, got, c.want)
		}
	}
	// A row that passed without judging everything shows how much it did not judge.
	w, _ := armsProject(t)
	o := armsWith(atRoot(w, w.Root), armsToyAsk, g, map[string]ruleFunc{"r": func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"arms": arms + "\nx3\tPASS\t1\t-\trule exit 0: unjudged=2 " + strings.Repeat("w", 200)}}
	}})
	if x, _ := o.row("x3"); x.Result != resPass || !strings.Contains(x.Message, "unjudged=2") {
		t.Errorf("%+v", x)
	}
}

// armsEntry is an extension of the gate file that defines checks, each with the lines given for it.
func armsEntry(checks ...string) string {
	text := "---\nhooks: steps/gate-validation.md\n---\n"
	for _, c := range checks {
		id, more, _ := strings.Cut(c, "|")
		text += "\n### Check " + id + "\n\n<!-- CHECK_LOADED: " + id + " -->\n<!-- GATE_TYPES: story -->\n" + more + "\nIts text.\n"
	}
	return text
}

func TestArmsProjectChecks(t *testing.T) {
	const home = armsTestHome
	arm := func(s string) string { return "<!-- GATE_ARM: " + s + " -->" }
	for name, c := range map[string]struct {
		arm, script string
		mode        os.FileMode
		want        string // the row's result and a part of its line
		owed        string
	}{
		"no arm is the lead's":       {"", "", 0, "PENDING|lead (extension", "H1 EXT-1"},
		"passes":                     {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=3 f:1 fine\n", 0o644, "PASS|examined=3 evidence=f:1 fine", "H1"},
		"fails":                      {arm("a.sh | native"), "echo GATE-ARM EXT-1 FAIL examined=3 f:1 wrong; exit 1\n", 0o644, "FAIL|evidence=f:1 wrong", ""},
		"looks at nothing":           {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=0 f:1\n", 0o644, "FAIL|examined-nothing", ""},
		"no answer":                  {arm("a.sh | native"), "echo all well\n", 0o644, "FAIL|no-verdict", ""},
		"no count":                   {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS fine\n", 0o644, "FAIL|no-count", ""},
		"declared skip":              {arm("a.sh | native | skip=none-yet"), "echo GATE-ARM EXT-1 SKIP examined=0 reason=none-yet x\n", 0o644, "SKIP|reason=none-yet", "H1"},
		"undeclared skip":            {arm("a.sh | native | skip=none-yet"), "echo GATE-ARM EXT-1 SKIP examined=0 reason=other x\n", 0o644, "FAIL|undeclared-skip:other", ""},
		"a skip word and a CR":       {arm("a.sh | native | skip=none-yet"), "printf 'GATE-ARM EXT-1 SKIP examined=0 reason=none-yet\\r\\n'\n", 0o644, "FAIL|undeclared-skip:none-yet?", ""},
		"a skip word and a tab":      {arm("a.sh | native | skip=none-yet"), "printf 'GATE-ARM EXT-1 SKIP examined=0 reason=none-yet\\t\\n'\n", 0o644, "FAIL|undeclared-skip:none-yet?", ""},
		"a skip word, a tab, more":   {arm("a.sh | native | skip=none-yet"), "printf 'GATE-ARM EXT-1 SKIP examined=0 reason=none-yet\\tmore\\n'\n", 0o644, "FAIL|undeclared-skip:none-yet?", ""},
		"a skip word and a space":    {arm("a.sh | native | skip=none-yet"), "printf 'GATE-ARM EXT-1 SKIP examined=0 reason=none-yet \\n'\n", 0o644, "SKIP|reason=none-yet", "H1"},
		"a pass and a CR":            {arm("a.sh | native"), "printf 'GATE-ARM EXT-1 PASS examined=2 f:1\\r\\n'\n", 0o644, "PASS|examined=2 evidence=f:1 ", "H1"},
		"a pass, a tab, more":        {arm("a.sh | native"), "printf 'GATE-ARM EXT-1 PASS examined=2 f:1\\tmore x\\n'\n", 0o644, "PASS|examined=2 evidence=f:1 more x", "H1"},
		"a NUL in the evidence":      {arm("a.sh | native"), "printf 'GATE-ARM EXT-1 PASS examined=1 a\\000b\\n'\n", 0o644, "FAIL|holds a NUL", ""},
		"a count of 19 digits":       {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=1000000000000000000 -\n", 0o644, "FAIL|no-count", ""},
		"a count of 18 digits":       {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=100000000000000000 -\n", 0o644, "PASS|examined=100000000000000000", "H1"},
		"a stories flag in capitals": {arm("a.sh {STORIES:--Story} | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|a word of its own", ""},
		"stories inside a word":      {arm("a.sh x{STORIES:--story} | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|a word of its own", ""},
		"a star in a script":         {arm("a*.sh | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|must be a bare script name", ""},
		"a quote in a placeholder":   {arm("a.sh {STO\"\"RY} | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|inside a placeholder", ""},
		"a skip through a quote":     {arm("a.sh {STO\"\"RIES} | native | skip=no-stories"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|inside a placeholder", ""},
		"quotes around placeholders": {arm("a.sh \"{SPRINT}\" | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "PASS|examined=1", "H1"},
		"a set in a pattern":         {arm("a.sh core/[!s]* | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|holds a bracket", ""},
		"a backslash in a pattern":   {arm("a.sh 'co\\re*' | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|holds a bracket", ""},
		"a pattern of stars":         {arm("a.sh cor* | native"), "echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "PASS|examined=1", "H1"},
		"another check":              {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=1 -; echo GATE-ARM EXT-2 PASS examined=1 -\n", 0o644, "FAIL|undeclared id", ""},
		"exits 1 with a pass":        {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=1 -; exit 1\n", 0o644, "FAIL|arm-error rc=1", ""},
		"a form feed for a blank":    {arm("a.sh | native"), `echo GATE-ARM EXT-1 PASS examined=1 -; printf "GATE-ARM EXT-1 FAIL\\fexamined=1 - no\n"` + "\n", 0o644, "FAIL|not <id> <result>", ""},
		"a carriage return for one":  {arm("a.sh | native"), `echo GATE-ARM EXT-1 PASS examined=1 -; printf "GATE-ARM EXT-1\\rFAIL examined=1 - no\n"` + "\n", 0o644, "FAIL|not <id> <result>", ""},
		"a word alone":               {arm("a.sh | native"), "echo GATE-ARM EXT-1; echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|not <id> <result>", ""},
		"a late FAIL of its child":   {arm("a.sh | native"), "echo GATE-ARM EXT-1 PASS examined=1 -; (while kill -0 $$ 2>/dev/null; do sleep 0.05; done; echo GATE-ARM EXT-1 FAIL examined=1 - late) &\n", 0o644, "FAIL|late", ""},
		"a warning with no line end": {arm("a.sh | native"), "printf careful >&2; echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|no-verdict", ""},
		"a pass on the other stream": {arm("a.sh | native"), "echo careful; echo GATE-ARM EXT-1 PASS examined=1 - >&2\n", 0o644, "PASS|examined=1", "H1"},
		"a FAIL then a pass":         {arm("a.sh | native"), "echo GATE-ARM EXT-1 FAIL examined=1 - no; echo GATE-ARM EXT-1 PASS examined=1 -\n", 0o644, "FAIL|no", ""},
		"no such script":             {arm("b.sh | native"), "echo\n", 0o644, "FAIL|b.sh is not in the consumer machinery home", ""},
		"a value unfilled":           {arm("a.sh {SHA} | native"), "echo\n", 0o644, "FAIL|{SHA} is unfilled", ""},
		"a path for a script":        {arm("../a.sh | native"), "echo\n", 0o644, "FAIL|must be a bare script name", ""},
		"a value for a script":       {arm("{STEP} | native"), "echo\n", 0o644, "FAIL|must be a bare script name", ""},
		"two dots in a script":       {arm("a..sh | native"), "echo\n", 0o644, "FAIL|must be a bare script name", ""},
		"a quote left open":          {arm("a.sh 'x | native"), "echo\n", 0o644, "FAIL|left open", ""},
		"a refused line":             {" " + arm("a.sh | native"), "echo\n", 0o644, "FAIL|GATE_ARM line refused (indented)", ""},
		"its values":                 {arm("a.sh {SPRINT} '{STEP} x' | native"), `echo "GATE-ARM EXT-1 PASS examined=$# $1/$2"; [ "$PWD" -ef "$AI_DLC_PROJECT_ROOT" ]` + "\n", 0o644, "PASS|examined=2 evidence=7/s.md x", "H1"},
		"a file run as itself":       {arm("a.tool | native"), "#!/bin/sh\necho GATE-ARM EXT-1 PASS examined=1 - own\n", 0o755, "PASS|own", "H1"},
		"a file that cannot be run":  {arm("a.tool | native"), "#!/bin/sh\necho GATE-ARM EXT-1 PASS examined=1 - own\n", 0o644, "FAIL|make it executable", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := armsProject(t)
			run, calls := w.Run, 0
			w.Run = func(c base.Cmd) base.Out {
				if c.Timeout == armsLimit { // what an arm's child prints after the arm has ended is heard only by a call like this
					if calls++; !c.ToOutputEnd {
						t.Errorf("%q is not read to its output's end", c.Argv)
					}
					if c.Group != base.GroupSharedINT {
						t.Errorf("%q has group %v, want GroupSharedINT", c.Argv, c.Group)
					}
				}
				return run(c)
			}
			w = atRoot(w, w.Root)
			armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|"+c.arm))
			file := "a.sh"
			if strings.Contains(c.arm, "a.tool") {
				file = "a.tool"
			}
			put(t, w, home+file, c.script)
			if err := os.Chmod(filepath.Join(w.Root, home+file), c.mode|0o400); err != nil {
				t.Fatal(err)
			}
			o := armsWith(w, armsToyAsk, armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"}), map[string]ruleFunc{"r": armsPass("PASS")})
			if calls == 0 && strings.Contains(c.script, "late") {
				t.Error("the arm's call was never seen")
			}
			x, ok := o.row("EXT-1")
			result, part, _ := strings.Cut(c.want, "|")
			line := "examined=" + x.Examined + " evidence=" + x.Evidence + " " + x.Message
			if !ok || x.Result != result || !strings.Contains(line, part) || strings.Join(o.LeadRows, " ") != c.owed {
				t.Errorf("%s %s; owed %v; %s", x.Result, line, o.LeadRows, o.Why)
			}
			if ours, _ := o.row("x1"); ours.Result != resPass {
				t.Errorf("our own row did not answer: %+v", ours)
			}
		})
	}
}

// TestArmsProgram is the other process of TestArmsEndsBySignal: the program itself.
func TestArmsProgram(t *testing.T) {
	if os.Getenv("AI_DLC_GATE_ARMS_PROGRAM") == "" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Args = append([]string{"ai-dlc"}, os.Args[i+1:]...)
			break
		}
	}
	base.Main()
}

// A project's arm that signals its group ends gate arms by that signal, and no result is printed. The arm that
// signals nothing prints its row in the same harness.
func TestArmsEndsBySignal(t *testing.T) {
	for name, row := range map[string]struct {
		script string
		exit   int    // the signal rows' exit; unused when want is set
		want   string // a row that is printed; "": the program ends by the signal, with exit and no result
	}{
		"TERM to the group":          {"kill 0\n", 143, ""},
		"INT ignored by the arm":     {"trap '' INT; kill -INT 0; echo GATE-ARM EXT-1 PASS examined=1 -; exit 0\n", 130, ""},
		"a child signals later, out": {"echo GATE-ARM EXT-1 PASS examined=1 -; (while kill -0 $$ 2>/dev/null; do sleep 0.02; done; kill 0) &\n", 143, ""},
		"no signal":                  {"echo GATE-ARM EXT-1 PASS examined=1 -\n", -1, "GATE-RESULT EXT-1 PASS examined=1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _ := armsProject(t)
			at := atRoot(w, w.Root)
			armsPutOurs(t, at, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->"))
			put(t, at, armsTestHome+"a.sh", row.script)
			if err := os.Chmod(filepath.Join(w.Root, armsTestHome+"a.sh"), 0o755); err != nil {
				t.Fatal(err)
			}
			put(t, at, "t.jsonl", "")
			out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{os.Args[0], "-test.run=^TestArmsProgram$", "--", "gate", "arms", "--gate", "story", "--sprint", "7", "--step", "s.md",
				"--series", "p/a", "--transcript", "t.jsonl", "--transcript-dir", ".", "--root", w.Root},
				Env: []string{"AI_DLC_PROJECT_ROOT=" + w.Root, "AI_DLC_GATE_ARMS_PROGRAM=yes"}, OwnGroup: true}) // the arm's signal never reaches the test
			said := string(out.Stdout) + string(out.Stderr)
			if row.want != "" {
				if out.Err != nil || !strings.Contains(said, row.want) {
					t.Errorf("err %v, want %q:\n%s", out.Err, row.want, said)
				}
				return
			}
			if out.Exit != row.exit || out.Err != nil || strings.Contains(said, "GATE-RESULT") || strings.Contains(said, "GATE-RUN") {
				t.Errorf("exit %d, err %v, want %d and no result:\n%s", out.Exit, out.Err, row.exit, said)
			}
		})
	}
}

func TestArmsProjectChecksThatClash(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	known := map[string]ruleFunc{"r": armsPass("PASS")}
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
	armsPutOurs(t, w, armsExtFile, armsEntry("x1|<!-- GATE_ARM: a.sh | native -->"))
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 2 || !strings.Contains(o.Why, "its id is a core row") {
		t.Errorf("%+v", o)
	}
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|", "EXT-2|"))
	armsPutOurs(t, w, "core/skills/ai-dlc/extensions/theirs.md", armsEntry("EXT-1|"))
	o := armsWith(w, armsToyAsk, g, known)
	one, _ := o.row("EXT-1")
	two, _ := o.row("EXT-2")
	if o.Exit != 1 || one.Result != resFail || two.Result != resPending {
		t.Errorf("%+v", o)
	}
}

// TestArmsAnArmThatHangs: an arm past its limit is its own row's FAIL.
func TestArmsAnArmThatHangs(t *testing.T) {
	w, _ := armsProject(t)
	run, asked := w.Run, time.Duration(0)
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 1 && strings.HasSuffix(c.Argv[1], "/a.sh") {
			asked = c.Timeout
			return base.Out{Stdout: []byte("GATE-ARM EXT-1 PASS examined=1 -\n"), Err: base.ErrTimeout}
		}
		return run(c)
	}
	w = atRoot(w, w.Root)
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->"))
	put(t, w, armsTestHome+"a.sh", "sleep 9\n")
	o := armsWith(w, armsToyAsk, armsToy(), nil)
	if x, _ := o.row("EXT-1"); x.Result != resFail || !strings.Contains(x.Message, "did not end in 1800 s") || asked != armsLimit {
		t.Errorf("%+v, limit %v", x, asked)
	}
}

// TestArmsAnOutputThatStaysOpen: an arm that passes and ends, and leaves a child that never closes its output, is its
// own row's FAIL at the limit, which is cut to 3 s here. That the arm is read to its output's end is asked of the call itself: on
// a slow computer the limit alone would end one that is not.
func TestArmsAnOutputThatStaysOpen(t *testing.T) {
	w, _ := armsProject(t)
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Timeout == armsLimit {
			if c.Timeout = 3 * time.Second; !c.ToOutputEnd {
				t.Error("the arm is not read to its output's end")
			}
		}
		return run(c)
	}
	w = atRoot(w, w.Root)
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->"))
	put(t, w, armsTestHome+"a.sh", "echo GATE-ARM EXT-1 PASS examined=1 -; sleep 600 &\n")
	o := armsWith(w, armsToyAsk, armsToy(), nil)
	if x, _ := o.row("EXT-1"); x.Result != resFail || !strings.Contains(x.Message, "held its output open") || o.Nonce != "" {
		t.Errorf("%+v, nonce %q", x, o.Nonce)
	}
}

// armsBrokenFS fails every write to a path that holds a word.
type armsBrokenFS struct {
	base.FS
	word string
}

func (f armsBrokenFS) WriteFile(p string, b []byte, m uint32) error {
	if strings.Contains(p, f.word) {
		return os.ErrPermission
	}
	return f.FS.WriteFile(p, b, m)
}

// TestArmsAWriteThatFails: no gate is open and nothing of it stays, whichever write failed.
func TestArmsAWriteThatFails(t *testing.T) {
	for _, word := range []string{"worklist", "gate-checkpoint/story", armsRunDir + "/story", "gate-checkpoint/OPEN", "x1.out"} {
		w, _ := armsProject(t)
		before := armsTree(t, w)
		w.FS = armsBrokenFS{w.FS, word}
		g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
		o := armsWith(atRoot(w, w.Root), armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS")})
		if o.Exit != 2 || armsTree(t, w) != before {
			t.Errorf("%s: %+v\n%s", word, o, armsTree(t, w))
		}
	}
}

func TestArmsVerb(t *testing.T) {
	everyRulePasses(t)
	w, c := armsProject(t)
	if res := Arms(w, []string{"--gate", "bug-investigation", "--sprint", "7", "--step", "bug-investigation.md"}); res.Exit != 2 || !strings.Contains(c.Stderr(), "{TRANSCRIPT_DIR} is unfilled") {
		t.Errorf("%+v %s", res, c.Stderr())
	}
	for _, args := range [][]string{{"--gate"}, {"--gate", "story", "--gate", "story"}, {"--nonce", "x"}, {"--gate", ""}, {"story"}} {
		if res := Arms(w, args); res.Exit != 2 {
			t.Errorf("%q: %+v", args, res)
		}
	}
	if res := Arms(w, []string{"--gate", "stories", "--sprint", "7", "--step", "s.md"}); res.Exit != 2 || !strings.Contains(c.Stderr(), `"stories" is not a gate`) {
		t.Errorf("%+v %s", res, c.Stderr())
	}
	// A real gate through the real rules of this tree: the escalations file and the attestation are not there.
	put(t, w, "t.jsonl", "")
	res := Arms(w, []string{"--gate", "bug-investigation", "--sprint", "7", "--step", "b.md", "--transcript", "t.jsonl", "--transcript-dir", "."})
	if out := c.Stdout(); res.Exit != 1 || !strings.Contains(out, "GATE-RESULT H2 FAIL") || !strings.Contains(out, "GATE-RESULT 2a PASS") || !strings.Contains(out, "GATE-RUN bug-investigation arms FAIL nonce=-") {
		t.Errorf("%+v\n%s\n%s", res, out, c.Stderr())
	}
}
