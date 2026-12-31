package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestClassifySaidOf(t *testing.T) {
	const finding = "R-one: a b/c: d.md:0: check 3 failed at 4 passes\n"
	for _, c := range []struct {
		name  string
		out   base.Out
		texts bool
		want  classifySaid
	}{
		{"pass", base.Out{Stdout: []byte("check suppressions: gates 3, entries 4\n")}, false, classifySaid{classifySaidPass, ""}},
		{"rules once and in order", base.Out{Exit: 1, Stdout: []byte("Z: p:1: x\n" + finding + finding)}, false, classifySaid{classifySaidFail, "R-one, Z"}},
		{"texts", base.Out{Exit: 1, Stdout: []byte(finding)}, true, classifySaid{classifySaidFail, "R-one check 3 failed at N passes"}},
		{"nothing to judge", base.Out{Stdout: []byte("EXAMINED NOTHING: 2 files\nSKIP empty\n")}, false, classifySaid{classifySaidSkip, "empty"}},
		{"a finding exit with no finding", base.Out{Exit: 1, Stdout: []byte("SKIP empty\nno colon here\n")}, false, classifySaid{}},
		{"refused", base.Out{Exit: 2, Stdout: []byte(finding)}, false, classifySaid{}},
		{"not run", base.Out{Err: base.ErrTimeout}, false, classifySaid{}},
	} {
		if got := classifySaidOf(c.out, c.texts); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestClassifyGist(t *testing.T) {
	for in, want := range map[string]string{
		"STALLED: check 4 failed at 3 consecutive passes, a/b-p3.md to c/d;": "STALLED: check 4 failed at N consecutive passes, PATH to PATH",
		`the series "s 12 x" has 12, and "a/b" (13)`:                         `the series "s 12 x" has N, and "a/b" (N)`,
		"7 of 3b": "N of 3b",
		"":        "",
	} {
		if got := classifyGist(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func classifyRuleOf(verb string) classifyRule {
	for _, u := range classifyRules {
		if u.verb == verb {
			return u
		}
	}
	panic(verb)
}

func TestClassifyRuleRecords(t *testing.T) {
	files := []string{
		classifyOut + "s2/x-adversarial-p1.md", classifyOut + "s3/x-adversarial-p1.md", classifyOut + "s3/x-adversarial-pass12.md",
		classifyOut + "s3/adversarial-report.md", classifyOut + "s3/s2/y-adversarial-p1.md", classifyOut + "s2-adversarial-p1.md",
		classifyOut + "s99999999999999999999/adversarial-p1.md", classifyOut + "g/a.verdict.json", classifyOut + "g/b.verdict.json",
		classifyOut + "s0/z-adversarial-p1.md",
	}
	for _, c := range []struct {
		verb       string
		sprint     int
		series     string
		historical int
	}{
		{"round converge", 3, classifyOut + "s2-adversarial- " + classifyOut + "s3/s2/y-adversarial- " + classifyOut + "s3/x-adversarial- " + classifyOut + "s99999999999999999999/adversarial-", 2},
		// The first sprint has none before it, and 1 is also what a project with no status file is at.
		{"round converge", 1, classifyOut + "s0/z-adversarial- " + classifyOut + "s2-adversarial- " + classifyOut + "s2/x-adversarial- " + classifyOut + "s3/s2/y-adversarial- " + classifyOut + "s3/x-adversarial- " + classifyOut + "s99999999999999999999/adversarial-", 0},
		{"round converge", 0, classifyOut + "s0/z-adversarial- " + classifyOut + "s2-adversarial- " + classifyOut + "s2/x-adversarial- " + classifyOut + "s3/s2/y-adversarial- " + classifyOut + "s3/x-adversarial- " + classifyOut + "s99999999999999999999/adversarial-", 0},
		{"provenance check", 4, classifyOut + "s2-adversarial-p1.md " + classifyOut + "s99999999999999999999/adversarial-p1.md", 6},
		{"check adjudication series", 4, classifyOut + "g", 0},
		{"check suppressions", 4, "", 0},
	} {
		u := classifyRuleOf(c.verb)
		judged, historical := u.records(files, c.sprint)
		if got := strings.Join(u.series(judged), " "); got != c.series || historical != c.historical {
			t.Errorf("%s at sprint %d: %s, %d historical", c.verb, c.sprint, got, historical)
		}
	}
	for _, c := range []struct {
		verb    string
		sprint  int
		metrics bool
		want    string
	}{
		{"round converge", 3, true, "round converge --series S"},
		{"provenance check", 3, true, "provenance check S"},
		{"check adjudication series", 3, true, "check adjudication series --sprint 3 S"},
		{"check adjudication series", 1, true, "check adjudication series S"},
		{"check snapshot-conservation", 3, true, "check snapshot-conservation --snapshot S"},
		{"check suppressions", 3, true, "check suppressions --escalations S --gate-metrics " + classifyGateMetrics},
		{"check suppressions", 3, false, "check suppressions --escalations S"},
	} {
		if got := strings.Join(classifyRuleOf(c.verb).args("S", c.sprint, c.metrics), " "); got != c.want {
			t.Errorf("%s: %s", c.verb, got)
		}
	}
}

func TestClassifyRuleDecide(t *testing.T) {
	pass, fail, other, skip, none := classifySaid{classifySaidPass, ""}, classifySaid{classifySaidFail, "A"}, classifySaid{classifySaidFail, "B"}, classifySaid{classifySaidSkip, "empty"}, classifySaid{}
	const stable, changes, unknown = ClassifyPredicateStable, ClassifyPredicateReclassifies, ClassifyPredicateUndecidable
	for _, c := range []struct {
		name  string
		pairs [][2]classifySaid
		moved bool
		want  []string // each row's status, and a changed series
	}{
		{"same", [][2]classifySaid{{pass, pass}, {fail, fail}}, false, []string{stable}},
		{"changed", [][2]classifySaid{{pass, fail}, {fail, fail}, {fail, other}}, false, []string{changes, changes + " 0", changes + " 2"}},
		{"nothing to judge on both sides", [][2]classifySaid{{skip, skip}}, false, []string{stable}},
		{"one side found nothing at all", [][2]classifySaid{{skip, fail}, {skip, skip}}, false, []string{unknown}},
		{"one series lost its verdict", [][2]classifySaid{{fail, skip}, {fail, fail}}, false, []string{changes, changes + " 0"}},
		{"no answer", [][2]classifySaid{{none, none}, {pass, pass}}, false, []string{unknown}},
		{"no answer on one side, another changed", [][2]classifySaid{{pass, none}, {pass, fail}}, false, []string{unknown, changes, changes + " 1"}},
		{"the records moved", [][2]classifySaid{{pass, fail}}, true, []string{unknown}},
	} {
		var all []classifyJudged
		for i, p := range c.pairs {
			all = append(all, classifyJudged{string(rune('0' + i)), p[0], p[1]})
		}
		var got []string
		for _, r := range classifyRuleOf("provenance check").decide(all, 9, 5, c.moved) {
			if r.Subject != "provenance check" {
				r.Status += " " + r.Subject
			} else if !strings.HasPrefix(r.Counts, "records=9 series=") || !strings.HasSuffix(r.Counts, " historical=5") {
				t.Errorf("%s: %s", c.name, r.Counts)
			}
			got = append(got, r.Status)
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// classifyRuleLaunch stands for a release's launcher: its verbs and its judge are files of its tree. The judge runs
// with the rule's arguments.
const classifyRuleLaunch = `#!/bin/bash
src="$(cd "$(dirname "$0")" && pwd -P)"
if [ "$1" = --build ]; then [ ! -e "$src/$2.broken" ]; exit; fi
[ "$1" = ai-dlc ] || exit 7
shift
[ "$1" != verbs ] || exec cat "$src/verbs"
[ -z "${GIT_DIR+x}${AI_DLC_VERDICT_SCHEMA+x}${AI_DLC_ENFORCEMENT_MAP+x}" ] || exit 8
. "$src/judge"
`

func classifyRuleTree(verbs, judge string) classifyFiles {
	return classifyFiles{incomingGo + "/launch": classifyRuleLaunch, incomingGo + "/verbs": verbs, incomingGo + "/judge": judge}
}

func classifyRuleRows(t *testing.T, a ClassifyAnswer[ClassifyPredicate], hidden ...string) string {
	t.Helper()
	must(t, a.Err())
	var out []string
	for _, r := range a.Rows {
		for _, h := range hidden {
			if strings.Contains(r.Detail, h) {
				t.Errorf("the row names a place on this machine: %s", r.Detail)
			}
		}
		out = append(out, r.Status+" "+r.Subject+" | "+r.Counts+" | "+r.Detail)
	}
	return strings.Join(out, "\n")
}

func TestClassifyPredicates(t *testing.T) {
	basetest.Beside(t)
	schema, err := os.ReadFile("../../../../schemas/sprint-status.json")
	must(t, err)
	// The base release and the incoming one differ in the word a record must hold, which stands in their rulebooks.
	const judge = `
said() { echo "$1: $series:0: text"; exit 1; }
for series; do :; done
[ -f "$PWD/docs/escalations/pending.md" ] && [ "$AI_DLC_ESCALATIONS" = "$PWD/docs/escalations/pending.md" ] || exit 9
[ "$AI_DLC_KNOWN_SKILLS_EXT" = "$PWD/.claude/skills/ai-dlc/extensions/known-skills.json" ] || exit 9
case "$1 $2" in
"provenance check") grep -q "$(cat "$AI_DLC_PROJECT_ROOT/.claude/skills/ai-dlc/word")" "$series" || said NO-WORD ;;
"check adjudication") [ "$4 $5" = "--sprint 3" ] || exit 9; exit 2 ;;
"check snapshot-conservation") [ "$AI_DLC_PROJECT_ROOT" = "$PWD" ] || exit 9; echo "SKIP empty" ;;
"check suppressions") # the first answer of all differs: the clock moved between the two
  [ "$6" = _bmad-output/implementation-artifacts/gate-metrics.jsonl ] || exit 9
  [ -e "$TMPDIR/asked" ] || { : > "$TMPDIR/asked"; series=$4; said EXPIRED; } ;;
esac
`
	verbs := "check adjudication series\ncheck snapshot-conservation\ncheck suppressions\nprovenance check\n"
	from := classifyRuleTree(verbs, judge)
	from["core/skills/ai-dlc/word"] = "red"
	theirs := classifyRuleTree(verbs+"round converge\n", judge)
	theirs["core/skills/ai-dlc/word"] = "blue"
	project := classifyFiles{
		".claude/schemas/sprint-status.json":                        string(schema),
		classifyOut + "implementation-artifacts/sprint-status.yaml": "sprint: 3\nstatus: in-progress\n",
		classifyGateMetrics:                     "",
		"docs/escalations/pending.md":           "",
		classifyOut + "s2/a-adversarial-p1.md":  "red",
		classifyOut + "s3/a-adversarial-p1.md":  "red",
		classifyOut + "s3/b-adversarial-p1.md":  "red blue",
		classifyOut + "s3/g/x.verdict.json":     "{}",
		classifyOut + "s3/pipeline-snapshot.md": "x",
	}
	w, c, r := classifyPair(t, from, theirs, project)
	tmp := t.TempDir()
	c.SetEnv("TMPDIR", tmp)
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if len(cmd.Argv) > 1 && cmd.Argv[1] == classifyProgram {
			cmd.Env = append(cmd.Env, "TMPDIR="+tmp)
		}
		return run(cmd)
	}
	a := ClassifyPredicates(w, r)
	got := classifyRuleRows(t, a, r.Dist.Dir(), w.Root, tmp)
	want := strings.Join([]string{
		"PREDICATE-UNDECIDABLE round converge | records=2 historical=1 | the base release has no rule `round converge`",
		"PREDICATE-RECLASSIFIES provenance check | records=2 series=2 changed=1 unanswered=0 nothing-to-judge=0 historical=1 | ",
		"PREDICATE-RECLASSIFIES " + classifyOut + "s3/a-adversarial-p1.md |  | provenance check: pass -> fail (NO-WORD)",
		"PREDICATE-UNDECIDABLE check adjudication series | records=1 series=1 changed=0 unanswered=1 nothing-to-judge=0 historical=0 | ",
		"PREDICATE-STABLE check snapshot-conservation | records=1 series=1 changed=0 unanswered=0 nothing-to-judge=1 historical=0 | ",
		"PREDICATE-STABLE check suppressions | records=1 series=1 changed=0 unanswered=0 nothing-to-judge=0 historical=0 | ",
	}, "\n")
	lines, wants := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range wants {
		if i >= len(lines) || !strings.HasPrefix(lines[i], wants[i]) || len(lines) != len(wants) {
			t.Fatalf("got\n%s\nwant\n%s\nnotes %q", got, want, a.Notes)
		}
	}
	if _, err := os.Stat(tmp + "/asked"); err != nil || len(a.Notes) != 0 {
		t.Errorf("the clock was not moved (%v), or a note: %q", err, a.Notes)
	}
	left, err := filepath.Glob(tmp + "/ai-dlc-classify.*")
	if err != nil || len(left) != 0 {
		t.Errorf("left behind: %v %v", left, err)
	}

	// A record written while the rules run.
	must(t, os.Remove(tmp+"/asked"))
	ask := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if strings.Contains(strings.Join(cmd.Argv, " "), "provenance check") {
			put(t, w.Root, classifyOut+"s3/b-adversarial-p1.md", "red blue and more")
		}
		return ask(cmd)
	}
	got = classifyRuleRows(t, ClassifyPredicates(w, r))
	if !strings.Contains(got, "PREDICATE-UNDECIDABLE provenance check") || strings.Contains(got, "RECLASSIFIES") {
		t.Errorf("records that moved: %s", got)
	}
}

func TestClassifyPredicatesWithoutARun(t *testing.T) {
	basetest.Beside(t)
	tree := classifyRuleTree("provenance check\n", "exit 0")
	project := classifyFiles{classifyOut + "a-adversarial-p1.md": "x"}
	dist := "" // the release of "only a schema moved", which "no record" reads too
	for _, c := range []struct {
		name         string
		from, theirs classifyFiles
		project      classifyFiles
		want         string // every rule's row starts with its status and ends with this
		first        int    // which row is looked at; -1: all
	}{
		{"nothing moved", tree, classifyFiles{"core/other": "x"}, project, ClassifyPredicateStable + "nothing was run", -1},
		{"no Go tree in the base", classifyFiles{"core/schemas/a.json": "1"}, tree, project, ClassifyPredicateUndecidable + "the base release has no Go tree, so its rules cannot be asked", -1},
		{"no Go tree on either side", classifyFiles{"core/schemas/a.json": "1"}, nil, project, ClassifyPredicateUndecidable + "the base release has no Go tree, so its rules cannot be asked", -1},
		{"only a schema moved", tree, classifyFiles{"core/schemas/a.json": "1"}, project, ClassifyPredicateStable + "do not show", 1},
		{"theirs does not build", tree, classifyFiles{incomingGo + "/ai-dlc.broken": "x"}, project, ClassifyPredicateUndecidable + "the Go programs of the incoming release do not build, so its rules cannot be asked", 1},
		{"no record", tree, classifyFiles{"core/schemas/a.json": "1"}, nil, ClassifyPredicateUndecidable + "not the same as no verdict changing", -1},
	} {
		var w base.World
		var r ClassifyRefs
		if c.name == "no record" {
			w, _ = basetest.World(t, basetest.Installed())
			var err error
			r, err = ClassifyOpen(w, dist, "HEAD~1", "HEAD", w.Root)
			must(t, err)
		} else {
			w, _, r = classifyPair(t, c.from, c.theirs, c.project)
		}
		if c.name == "only a schema moved" {
			dist = r.Dist.Dir()
		}
		a := ClassifyPredicates(w, r)
		must(t, a.Err())
		if len(a.Rows) != len(classifyRules) {
			t.Fatalf("%s: %d rows", c.name, len(a.Rows))
		}
		for i, row := range a.Rows {
			tail, _ := strings.CutPrefix(c.want, row.Status)
			if (c.first < 0 || c.first == i) && !strings.HasSuffix(row.Detail, tail) {
				t.Errorf("%s: %+v, notes %q", c.name, row, a.Notes)
			}
		}
	}
}
