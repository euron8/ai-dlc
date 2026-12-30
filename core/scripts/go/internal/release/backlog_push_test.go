package release

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pushSound is a receipt that anchors and guards the one file it reads.
const pushSound = "grep -q alpha_word src/a.txt || exit 9; grep -qx 'needle' src/a.txt"

// pushRepo is a tree whose base ref holds the step files and a ledger with the open receipts given.
func pushRepo(t *testing.T, lines ...string) (base.World, *basetest.Control) {
	t.Helper()
	w, c, _ := rotWorldToChange(t)
	effFiles(t, w)
	put(t, w, "src/a.txt", "top\nalpha_word\n")
	put(t, w, "src/b.txt", "beta\n")
	ledger := pre + entry("1", "open\nverify: manual")
	for i, l := range lines {
		ledger += entry(string(rune('2'+i)), sh(l))
	}
	put(t, w, ledgerRel, ledger)
	put(t, w, archiveRel, "# Archive\n\n")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, save(t, w))
	return w, c
}

func pushRules(r base.Result) string { return r.Values["rules"] }

func TestBacklogReceiptsVerb(t *testing.T) {
	w, c := pushRepo(t, pushSound)
	before := git(t, w, "status", "--porcelain")
	// Through the runner: the checkout is removed when the verb ends.
	if exit := base.RunProgram(w, "ai-dlc-release", strings.Split(VerbBacklogReceipts, " ")); exit != 0 {
		t.Fatalf("a sound ledger: exit %d\n%s\n%s", exit, c.Stdout(), c.Stderr())
	}
	// The receipt was run and traced.
	for _, want := range []string{"R13: 1 open shell receipt(s): 1 judged", "open receipt BL-2: "} {
		if !strings.Contains(c.Stdout(), want) {
			t.Errorf("the run does not say %q:\n%s", want, c.Stdout())
		}
	}
	if after := git(t, w, "status", "--porcelain"); after != before {
		t.Errorf("the caller's tree changed: %q", after)
	}
	if list := git(t, w, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("a worktree stays registered:\n%s", list)
	}
}

func TestBacklogReceiptsVerbRefuses(t *testing.T) {
	w, c := pushRepo(t, pushSound, traceUnguarded)
	r := backlogReceiptsVerb(w, nil)
	if r.Exit != 1 || pushRules(r) != "R10 R13" || r.Values["findings"] != "3" {
		t.Fatalf("a read with no anchor and no guard: %+v\n%s", r, c.Stderr())
	}
	// Typed by hand, a ceiling can be named; the push's own values stand for the rest.
	// One of them lets its own rule pass; TestBacklogReceiptsArgs holds which option is which ceiling.
	_, lim, err := backlogReceiptsArgs([]string{"--max-unanchored", "1"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := backlogRunOpen(w, backlogPushBase, lim)
	if err != nil {
		t.Fatal(err)
	}
	if v := backlogTextRules(run); v.Err != nil || len(v.Findings) != 0 || !strings.Contains(strings.Join(v.Notes, "\n"), "1 entries unanchored") {
		t.Errorf("--max-unanchored 1: %+v", v)
	}
	if r = backlogReceiptsVerb(w, []string{"--max-unanchored", "1", "--max-unguarded", "1"}); r.Exit != 0 || len(r.Findings) != 0 {
		t.Errorf("both ceilings at 1: %+v", r)
	}
}

// A partial entry with a receipt that can close it is a text rule's finding.
func TestBacklogReceiptsVerbTextRule(t *testing.T) {
	w, _ := pushRepo(t)
	put(t, w, ledgerRel, pre+entry("1", "**PARTIAL (v1.5.0).** half\n"+sh(pushSound)))
	save(t, w)
	if r := backlogReceiptsVerb(w, nil); r.Exit != 1 || !strings.Contains(" "+pushRules(r)+" ", " R12 ") {
		t.Errorf("a partial entry with a shell receipt: %+v", r)
	}
}

// A tree with no commit has nothing to check out or compare.
func TestBacklogReceiptsVerbNoCommit(t *testing.T) {
	w, c := basetest.World(t)
	put(t, w, "VERSION", "1.5.0\n")
	put(t, w, ledgerRel, pre+entry("1", "open\nverify: manual"))
	for name, run := range map[string]func(base.World, []string) base.Result{VerbBacklogReceipts: backlogReceiptsVerb, VerbBacklogCloses: backlogClosesVerb} {
		if r := run(w, nil); r.Exit != 2 || r.Status != "" || len(r.Findings) != 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if n := strings.Count(c.Stderr(), "has no commit"); n != 2 {
		t.Errorf("the refusal is not named twice (%d):\n%s", n, c.Stderr())
	}
}

func TestBacklogReceiptsVerbCannotRun(t *testing.T) {
	w, c := pushRepo(t, pushSound)
	for _, args := range [][]string{
		{"--max-unguarded"}, {"--max-unguarded", "x"}, {"--max-unguarded", "-1"}, {"--nothing", "1"}, {"extra"},
		{"--base"}, {"--base", ""}, {"--base", "-x"},
	} {
		if r := backlogReceiptsVerb(w, args); r.Exit != 2 || len(r.Findings) != 0 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	// No base to compare with is never a pass.
	if r := backlogReceiptsVerb(w, []string{"--base", "no-such-ref"}); r.Exit != 2 {
		t.Errorf("a base that is no ref: %+v", r)
	}
	git(t, w, "update-ref", "-d", "refs/remotes/"+backlogPushBase)
	if r := backlogReceiptsVerb(w, nil); r.Exit != 2 {
		t.Errorf("no base ref: %+v\n%s", r, c.Stderr())
	}
	if r := backlogClosesVerb(w, nil); r.Exit != 2 || r.Status != "" {
		t.Errorf("closes with no base ref: %+v", r)
	}
	// Nor is a ledger that cannot be read.
	w2, _ := pushRepo(t)
	if err := w2.FS.Remove(w2.Root + "/" + ledgerRel); err != nil {
		t.Fatal(err)
	}
	if r := backlogReceiptsVerb(w2, nil); r.Exit != 2 {
		t.Errorf("no ledger: %+v", r)
	}
}

func TestBacklogReceiptsArgs(t *testing.T) {
	ref, lim, err := backlogReceiptsArgs(nil)
	if err != nil || ref != backlogPushBase || lim != backlogPushLimits {
		t.Errorf("no argument: %q %+v %v", ref, lim, err)
	}
	want := backlogLimits{ProseClosable: 2, Unscorable: 3, OutOfPopulation: 4, Unstable: 5, CannotMeasure: 6, Unanchored: 7, Unguarded: 8, MinEntries: 9, TracedRemoval: true}
	ref, lim, err = backlogReceiptsArgs(strings.Split("--base topic --max-prose-closable 2 --max-unscorable 3 --max-out-of-population 4 --max-unstable 5 --max-cannot-measure 6 --max-unanchored 7 --max-unguarded 8 --min-entries 9", " "))
	if err != nil || ref != "topic" || !reflect.DeepEqual(lim, want) {
		t.Errorf("every option: %q %+v %v", ref, lim, err)
	}
	if backlogPushLimits != (backlogLimits{ProseClosable: 1, Unscorable: 28, OutOfPopulation: 1, MinEntries: 1, TracedRemoval: true}) {
		t.Errorf("the push's own values moved: %+v", backlogPushLimits)
	}
}

// A run started from inside a receipt of the same ledger runs no receipt again.
func TestBacklogReceiptsVerbReentered(t *testing.T) {
	w, c := pushRepo(t, traceUnguarded)
	r0, err := backlogRunOpen(w, backlogPushBase, backlogPushLimits)
	if err != nil || r0.Reentered {
		t.Fatalf("%+v %v", r0, err)
	}
	hand := []string{"--max-unanchored", "1"}
	c.SetEnv(backlogReentryEnv, backlogReentryKey(r0.Common, r0.L.Top, r0.L.Path))
	if r := backlogReceiptsVerb(w, hand); r.Exit != 0 || !strings.Contains(c.Stdout(), "R13: not run") {
		t.Errorf("inside a receipt: %+v\n%s", r, c.Stdout())
	}
	c.SetEnv(backlogReentryEnv, "another ledger")
	if r := backlogReceiptsVerb(w, hand); r.Exit != 1 || pushRules(r) != "R13" {
		t.Errorf("inside another ledger's receipt: %+v", r)
	}
}

func TestBacklogClosesVerb(t *testing.T) {
	w, c := pushRepo(t)
	r := backlogClosesVerb(w, nil)
	if r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" || len(r.Findings) != 0 {
		t.Fatalf("a push that adds nothing to the archive: %+v\n%s", r, c.Stderr())
	}
	if r := backlogClosesVerb(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("an argument: %+v", r)
	}
	// A close this push adds is judged; the same entry already in the archive at the base is not.
	open := pre + entry("1", "open\nverify: manual")
	put(t, w, ledgerRel, open+entry("7", effFiling))
	save(t, w)
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	put(t, w, ledgerRel, open)
	put(t, w, archiveRel, "# Archive\n\n"+entry("7", effFellClose))
	save(t, w)
	if r = backlogClosesVerb(w, nil); r.Exit != 0 || r.Status != "" || r.Values["judged"] != "1" {
		t.Errorf("a sound close: %+v\n%s", r, c.Stderr())
	}
	put(t, w, archiveRel, "# Archive\n\n"+entry("7", effSwap(effFellClose, "before 10 after 5", "before 5 after 10")))
	save(t, w)
	if r = backlogClosesVerb(w, nil); r.Exit != 1 || r.Values["judged"] != "1" || len(r.Findings) == 0 {
		t.Errorf("a close whose figures say the opposite: %+v", r)
	}
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	if r = backlogClosesVerb(w, nil); r.Status != "SKIP" || r.Exit != 0 {
		t.Errorf("the same close already on the base: %+v", r)
	}
}

// Every group of rules is reached through the verb.
func TestBacklogReceiptsVerbRunsEveryGroup(t *testing.T) {
	for _, c := range []struct{ rule, added string }{
		{"R8", entry("5", sh("exit 1")+"\n**LANDED (v1.5.0).** ok")},
		{"E3", entry("6", "**DEFECT.** See "+effTable+".\nverify: manual")},
		{"CITE1", entry("7", "text\n**LANDED (v1.5.0).** src/a.txt:1 \"never there\"\nverify: manual")},
		{"R12", entry("8", "**PARTIAL (v1.5.0).** half\n"+sh(pushSound))},
		{"R7", entry("9", sh("exit 9"))},
	} {
		w, _ := pushRepo(t)
		put(t, w, ledgerRel, pre+entry("1", "open\nverify: manual")+c.added)
		save(t, w)
		r := backlogReceiptsVerb(w, nil)
		if r.Exit != 1 || !strings.Contains(" "+pushRules(r)+" ", " "+c.rule+" ") {
			t.Errorf("%s: Exit %d, rules %q, findings %+v", c.rule, r.Exit, pushRules(r), r.Findings)
		}
	}
}

// The base ref is moved, as by a fetch, right after it was first asked for, and HEAD after the run opened: every rule judges the commits that
// they named then.
func TestBacklogBaseAskedOnce(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{"src/a.txt": "text\n", ledgerRel: pre + entry("1", "verify: manual")})
	root := strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+entry("2", "**LANDED (v1.5.0, verified "+root[:12]+").**\nverify: manual"))
	save(t, w)
	other := strings.TrimRight(git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit-tree", "-m", "another history", "HEAD^{tree}"), "\n")
	run, moved := w.Run, false
	w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if !moved && strings.Contains(strings.Join(c.Argv, " "), backlogPushBase) {
			moved = true
			git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, other)
		}
		return out
	}
	r, err := backlogRunOpen(w, backlogPushBase, backlogPushLimits)
	if err != nil || !moved {
		t.Fatalf("%v, moved %v", err, moved)
	}
	if r.MergeBase != root {
		t.Errorf("the merge base is %q, want %q", r.MergeBase, root)
	}
	if v := backlogTextShaRule(r, nil); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("a sha on the base: %+v", v)
	}
	if s, err := backlogScoreStart(r); err != nil || s.base != root {
		t.Errorf("the scorer: %+v %v, want the base %q", s, err, root)
	}
	put(t, w, "src/a.txt", "the phrase\n")
	save(t, w)
	if got, err := backlogEffTreeOf(r).Touched("src/a.txt", "the phrase"); err != nil || got {
		t.Errorf("a phrase that came after the run opened: %v %v", got, err)
	}
}
