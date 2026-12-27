package gate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// What another package does with what this one writes, and this one with what another answers: both sides real.

// joinSaid runs a verb's function and gives its result and all it printed.
func joinSaid(w base.World, f ruleFunc, args ...string) (base.Result, string) {
	r := runRule(w, f, args)
	return r.Result, r.Panic + strings.Join(r.Lines, "\n")
}

// TestJoinLookGate: `look gate` reads the ledger, the worklist and the plan as the gate wrote them.
func TestJoinLookGate(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"})
	o := armsWith(w, armsToyAsk, g, map[string]ruleFunc{"r": armsPass("PASS")})
	if o.Exit != 0 {
		t.Fatalf("%+v", o)
	}
	res, said := joinSaid(w, state.LookGate, "story", "--tasks-dir", w.Root)
	for _, want := range []string{o.Nonce + ".tsv: checks=3 pass=1", ": 1 " + resPending, ": 2 " + resPending, "worklist"} {
		if !strings.Contains(said, want) {
			t.Errorf("%q is not said (%+v):\n%s", want, res, said)
		}
	}
	if strings.Contains(said, "UNRESOLVED") {
		t.Errorf("something cannot be read:\n%s", said)
	}

	b := newTransitionBed(t)
	b.ready()
	b.pass(b.args("1", "1")...)
	res, said = joinSaid(b.w, state.LookGate, "1-1", "--sprint", "7", "--tasks-dir", b.w.Root)
	if !strings.Contains(said, "1-1-g1-p1.plan") || !strings.Contains(said, record.LookPlanGateLog) || strings.Contains(said, "UNRESOLVED") {
		t.Errorf("the plan of gate 1 (%+v):\n%s", res, said)
	}
}

// joinFinished is a project whose retro of sprint 3 is merged and pushed, with verdicts of sprints 3 and 4 live.
func joinFinished(t *testing.T) (w base.World, mine, other string) {
	t.Helper()
	w, _ = basetest.World(t)
	for _, name := range []string{"pipeline-state-paths.json", "audit-anchors.json"} {
		armsPutOurs(t, w, "core/schemas/"+name, transitionShipped(t, "schemas/"+name))
	}
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		c.Env = append([]string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}, c.Env...)
		return run(c)
	}
	put(t, w, outDir+"/keep", "")
	must := func(f ruleFunc, args ...string) {
		t.Helper()
		if res, said := joinSaid(w, f, args...); res.Exit != 0 {
			t.Fatalf("%v: %+v\n%s", args, res, said)
		}
	}
	must(record.SnapshotUpdate, "--init", "retro"+".md", "3")
	must(state.RetroAnchor, "3")
	mine = rotatePut(t, w, "p", rotateT1, "p-s3-x", "FAIL")
	other = rotatePut(t, w, "q", rotateT1, "q-s4-x", "FAIL")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "merged")
	bare := filepath.Join(t.TempDir(), "origin.git")
	git(t, w, w.Root, "init", "-q", "--bare", "-b", "main", bare)
	git(t, w, w.Root, "remote", "add", "origin", bare)
	git(t, w, w.Root, "push", "-q", "origin", "main")
	return w, mine, other
}

// TestJoinRetroFinishRotates: `retro finish` calls the rotation, and what it moved is in finish's own commit.
func TestJoinRetroFinishRotates(t *testing.T) {
	w, mine, other := joinFinished(t)
	res, said := joinSaid(w, state.RetroFinish, "3", "7")
	if res.Exit != 0 || res.Values["outcome"] != "closed" || !strings.Contains(said, "moved 1 verdict(s)") {
		t.Fatalf("%+v\n%s", res, said)
	}
	at := rotateArchive("s3") + filepath.Base(mine) + ".verdict.json"
	if get(t, w, mine+".verdict.json") != "" || get(t, w, at) == "" || get(t, w, other+".verdict.json") == "" {
		t.Errorf("the verdicts stand elsewhere:\n%s", tree(t, w))
	}
	if left := git(t, w, w.Root, "status", "--porcelain"); left != "" {
		t.Errorf("left out of the commits: %s", left)
	}
	if git(t, w, w.Root, "ls-tree", "--name-only", "-r", "origin/main", "--", at) != at {
		t.Error("the moved verdict was not pushed")
	}
}

// TestJoinRetroFinishRefused: a rotation that refuses ends finish before it commits or pushes, and one that could
// not run is no refusal.
func TestJoinRetroFinishRefused(t *testing.T) {
	for name, k := range map[string]struct {
		set  func(t *testing.T, w base.World, mine string)
		exit int
		says string
	}{
		"a damaged verdict": {func(t *testing.T, w base.World, mine string) { put(t, w, mine+".verdict.json", "{") }, -1, "do not read as a verdict"},
		"a directory that cannot be listed": {func(t *testing.T, w base.World, mine string) {
			dir := filepath.Dir(w.Root + "/" + mine)
			if err := os.Chmod(dir, 0o300); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		}, 2, "could not run"},
	} {
		t.Run(name, func(t *testing.T) {
			w, mine, _ := joinFinished(t)
			head := git(t, w, w.Root, "rev-parse", "HEAD")
			k.set(t, w, mine)
			alone, _ := joinSaid(w, Rotate, "--sprint", "s3", "--apply")
			want := k.exit
			if want < 0 {
				want = alone.Exit
			}
			res, said := joinSaid(w, state.RetroFinish, "3", "7")
			if alone.Exit == 0 || res.Exit != want || !strings.Contains(said, k.says) {
				t.Errorf("the rotation alone %d, finish %+v\n%s", alone.Exit, res, said)
			}
			if git(t, w, w.Root, "rev-parse", "HEAD") != head || git(t, w, w.Root, "rev-parse", "origin/main") != head {
				t.Error("it committed or pushed")
			}
		})
	}
}

// TestJoinRulesAreTheVerbs: a rule the gate calls is the function its package runs under that name.
func TestJoinRulesAreTheVerbs(t *testing.T) {
	of := map[string]uintptr{}
	for _, v := range base.Verbs() {
		of[v.Name] = reflect.ValueOf(v.Run).Pointer()
	}
	own := map[string]bool{prov.StraysVerb: true, ruleLogEvidence: true} // called through a function of this package's
	for name, f := range ruleFuncs {
		if at, ok := of[name]; own[name] != (at != reflect.ValueOf(f).Pointer()) || !ok && name != ruleLogEvidence {
			t.Errorf("%s: the gate calls another function than the verb (registered: %v)", name, ok)
		}
	}
}

// TestJoinEveryRowsRule: each script row reaches the rule it names with words that rule takes, in every gate. What
// a rule finds in a project this small is its own matter; that it was asked a question it understands is ours.
func TestJoinEveryRowsRule(t *testing.T) {
	for _, g := range GateTable() {
		t.Run(g.ID, func(t *testing.T) {
			w, _ := armsProject(t)
			w = atRoot(w, w.Root)
			put(t, w, planDir+"/s7/stories/a.md", "---\nstatus: review\n---\n# A\n")
			put(t, w, pendingFile, "")
			put(t, w, "talk/t.jsonl", "")
			put(t, w, planDir+"/s7/r.md", "# R\n")
			put(t, w, outDir+"/specs/s7/one/SPEC.md", "# S\n")
			put(t, w, "docs/retro/s7/retro"+".md", "# Retro\n")
			armsPutOurs(t, w, "core/skills/ai-dlc/artifact-path-grammar"+".md", transitionShipped(t, "skills/ai-dlc/artifact-path-grammar"+".md"))
			armsPutOurs(t, w, "core/skills/ai-dlc/layer-contract"+".yaml", transitionShipped(t, "skills/ai-dlc/layer-contract"+".yaml"))
			git(t, w, w.Root, "add", "-A")
			git(t, w, w.Root, "commit", "-q", "-m", "one")
			sha := git(t, w, w.Root, "rev-parse", "HEAD")
			ask := armsAsk{Gate: g.ID, Sprint: "7", Step: "s.md", Base: sha, Sha: sha, Transcript: "talk/t.jsonl", TranscriptDir: "talk",
				Worktree: w.Root, Review: w.Root + "/" + planDir + "/s7/r.md", Series: []string{planDir + "/s7/x"}}
			o := armsGate(w, ask)
			if o.Exit == 2 {
				t.Fatalf("%+v", o)
			}
			asked := 0
			for _, row := range g.Rows {
				if row.Kind != KindScript || row.atClose() {
					continue
				}
				asked++
				got, _ := o.row(row.ID)
				file, _, _ := strings.Cut(got.Evidence, ":")
				text := got.Message + "\n" + get(t, w, file)
				if got.Result != resPass && got.Result != resFail && got.Result != resSkip || strings.Contains(text, "usage: ") || strings.Contains(text, "panic") {
					t.Errorf("row %s, %s: %+v\n%s", row.ID, row.Rule, got, text)
				}
			}
			if asked == 0 {
				t.Error("no row was asked")
			}
			if g.ID != "retro" {
				return
			}
			for id, want := range map[string]string{"retro-2": resFail, "retro-3": resFail, "retro-4": resFail, "retro-5": "", "retro-artifact-paths": resPass} {
				if got, ok := o.row(id); !ok || want != "" && got.Result != want || !strings.Contains(got.Message, " exit ") {
					t.Errorf("%s is not answered by its own line of the retro gate: %+v", id, got)
				}
			}
		})
	}
}

// TestJoinEscalationsOfTheProject: the row on resolved escalations judges the project's own file, whether the project
// is the top of its repository or a directory in it.
func TestJoinEscalationsOfTheProject(t *testing.T) {
	for _, below := range []bool{false, true} {
		for text, want := range map[string]string{"## S7-LEAD-1 [lead]\n**Status:** RESOLVED\n": resFail, "": resSkip} {
			w, _ := armsProject(t)
			if below {
				top := t.TempDir()
				if err := errors.Join(os.Rename(w.Root, top+"/p"), os.Rename(top+"/p/.git", top+"/.git")); err != nil {
					t.Fatal(err)
				}
				w.Root = top + "/p"
			}
			w = atRoot(w, w.Root)
			put(t, w, pendingFile, text)
			put(t, w, "talk/t.jsonl", "")
			o := armsGate(w, armsAsk{Gate: "bug-investigation", Sprint: "7", Step: "s.md", Transcript: "talk/t.jsonl", TranscriptDir: "talk"})
			if got, ok := o.row("2a"); !ok || got.Result != want {
				t.Errorf("below the top %v, %q: %+v, want %s (exit %d)", below, text, got, want, o.Exit)
			}
		}
	}
}

// TestJoinConvergence: the row on the convergence of a review runs the real rule on each series, and a pass that
// did not judge everything says what.
func TestJoinConvergence(t *testing.T) {
	w, c := armsProject(t)
	w = atRoot(w, w.Root)
	put(t, w, "talk/t.jsonl", "")
	at := planDir + "/s7/"
	pass := func(series, verdict, critical string) {
		put(t, w, at+series+"-adversarial-p1"+".md", "# pass\n<!-- SKILL_INVOCATION_"+"PROVENANCE v1\nverdict: "+verdict+"\nfindings_critical: "+critical+
			"\nfindings_major: 0\ninvoked_at: 2026-05-01T01:00:00Z\nSKILL_INVOCATION_"+"PROVENANCE_END -->\nbody\n")
	}
	pass("met", "EXIT_CONDITION_MET", "0")
	pass("also", "EXIT_CONDITION_MET", "0")
	pass("open", "EXIT_CONDITION_NOT_MET", "1")
	for name, k := range map[string]struct {
		series []string
		want   string
		says   string
	}{
		"converged":        {[]string{"met"}, resPass, unjudgedMark},
		"both converged":   {[]string{"met", "also"}, resPass, " ; " + unjudgedMark},
		"one has not":      {[]string{"met", "open"}, resFail, "rc=1 converge-d"},
		"there is no pass": {[]string{"none"}, resFail, "rc=1 "},
	} {
		c.Advance(time.Minute)
		ask := armsToyAsk
		ask.Transcript, ask.TranscriptDir = "talk/t.jsonl", "talk"
		for _, s := range k.series {
			ask.Series = append(ask.Series, at+s+"-adversarial-")
		}
		o := armsWith(w, ask, armsToy(rowConverge()...), ruleFuncs)
		if got, ok := o.row("24"); !ok || got.Result != k.want || !strings.Contains(got.Message, k.says) {
			t.Errorf("%s: exit %d %s\n%+v", name, o.Exit, o.Why, got)
		}
	}
}

// landedRules is what the rules are before a test puts something in place of one.
var landedRules = ruleFuncs

// TestJoinCloseBudget: a close whose snapshot is weighed and whose entry is judged by the real rules. The entry's
// figure is the one the budget rule printed.
func TestJoinCloseBudget(t *testing.T) {
	real := func(f *closeFx) {
		setRules(f.t, func(w base.World, verb string, args []string) base.Result {
			f.judged++
			return landedRules[verb](w, args)
		}, ruleBudget, ruleLogEvidence)
		basetest.Stub(f.t, ruleBudget, landedRules[ruleBudget])
		basetest.Stub(f.t, ruleConservation, landedRules[ruleConservation])
	}
	f := closeWorld(t, "planning")
	real(f)
	if exit, text := f.close(); exit != 0 {
		t.Fatalf("%d %s", exit, text)
	}
	if f.judged != 2 {
		t.Errorf("the two rules were asked %d times", f.judged)
	}
	rows := record.GatelogSections([]byte(get(t, f.w, f.at(record.GatelogPath(f.w)))))
	last := rows[len(rows)-1].Rows
	if row := last[len(last)-1]; row.Check != "14" || !strings.Contains(row.Evidence, " tok") || !strings.Contains(row.Evidence, "no spawn ledger") {
		t.Errorf("%+v", row)
	}
	if res, said := joinSaid(f.w, landedRules[ruleLogEvidence], ""); res.Exit != 0 {
		t.Errorf("the live log does not pass the rule it was judged by: %+v\n%s", res, said)
	}

	f = closeWorld(t, "planning")
	setRules(t, func(w base.World, verb string, args []string) base.Result {
		if verb == ruleBudget {
			fmt.Fprintln(w.Stdout, "within its budget, and no figure said")
			return base.Result{}
		}
		return landedRules[verb](w, args)
	}, ruleBudget, ruleLogEvidence)
	if exit, text := f.close(); exit != 1 || !strings.Contains(text, "GATE-RESULT 15 FAIL") {
		t.Errorf("an entry that cites no figure passes the rule on evidence: %d %s", exit, text)
	}

	f = closeWorld(t, "planning")
	real(f)
	long := filepath.Join(t.TempDir(), strings.Repeat("a", 200), "p")
	if err := os.MkdirAll(filepath.Dir(long), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.w.Root, long); err != nil {
		t.Fatal(err)
	}
	f.w.Root, f.w.Cwd = long, long
	if exit, text := f.close(); exit != 0 {
		t.Errorf("a project with a long path cannot close: %d %s", exit, text)
	}

	// Another file of the snapshot's name is measured too: the log cites the project's own.
	for _, dir := range []string{"a", strings.Repeat("a", 200)} {
		f = closeWorld(t, "planning")
		real(f)
		own := f.at(record.SnapshotPath(f.w))
		other := filepath.Join(filepath.Dir(own), dir, filepath.Base(own))
		put(t, f.w, other, get(t, f.w, own)+strings.Repeat("- one more line\n", 400))
		if exit, text := f.close(); exit != 0 {
			t.Fatalf("another snapshot in %d letters: %d %s", len(dir), exit, text)
		}
		rows := record.GatelogSections([]byte(get(t, f.w, f.at(record.GatelogPath(f.w)))))
		last := rows[len(rows)-1].Rows
		if said := last[len(last)-1].Evidence; !strings.Contains(said, " tok") || strings.Contains(said, dir+"/") {
			t.Errorf("the log cites another file's figure: %s", said)
		}
	}

	f = closeWorld(t, "planning")
	real(f)
	path := f.at(record.SnapshotPath(f.w))
	put(t, f.w, path, get(t, f.w, path)+"\n## Notes\n\n"+strings.Repeat("- a line that is far too long for one reading\n", 4000))
	f.wantNothing(1, "GATE-RESULT 14 FAIL")
}
