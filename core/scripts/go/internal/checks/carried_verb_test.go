package checks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/shard"
)

const (
	carriedP1  = "reviews/1-2-code-review.md"
	carriedP2  = "reviews/1-2-code-review-p2.md"
	carriedQ1  = "reviews/1-2-qa-validation.md"
	carriedQ2  = "reviews/1-2-qa-validation-p2.md"
	carriedOne = carriedMark + "## Findings\n#### One\n"
	carriedYes = "carried: One \u2014 resolved\n"
)

// carriedBed is a test World with a repository a test commits to.
type carriedBed struct {
	t *testing.T
	w base.World
}

func carriedSeed(t *testing.T, opts ...basetest.Option) carriedBed {
	t.Helper()
	w, _ := basetest.World(t, opts...)
	return carriedBed{t, w}
}

// write puts files under a directory: name, text, name, text...
func (b carriedBed) write(dir string, files ...string) {
	b.t.Helper()
	for i := 0; i < len(files); i += 2 {
		p := filepath.Join(dir, files[i])
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			b.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
			b.t.Fatal(err)
		}
	}
}

func (b carriedBed) git(dir string, args ...string) string {
	b.t.Helper()
	out := base.Git(b.w, dir, append([]string{"-c", "user.name=seed", "-c", "user.email=seed@invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		b.t.Fatalf("git %q: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// commit writes files and commits all of the root; it returns the commit.
func (b carriedBed) commit(files ...string) string {
	b.t.Helper()
	b.write(b.w.Root, files...)
	b.git(b.w.Root, "add", "-A")
	b.git(b.w.Root, "commit", "-q", "--allow-empty", "-m", "seed")
	return b.git(b.w.Root, "rev-parse", "HEAD")
}

func (b carriedBed) ask(args ...string) base.Result {
	b.t.Helper()
	return base.Call(b.w, CarriedVerb, args...)
}

// want asks and holds the answer to an exit, a reason ("" for no SKIP) and what the first line said holds: on
// Stderr for a non-zero exit, on Stdout otherwise.
func (b carriedBed) want(name string, exit int, reason, say string, args ...string) base.Result {
	b.t.Helper()
	res := b.ask(args...)
	first := carriedFirst(res.Printed)
	if exit != 0 {
		first = carriedFirst(res.PrintedErr)
	}
	if res.Exit != exit || res.Reason != reason || (res.Status == "SKIP") != (reason != "") || !strings.Contains(first, say) {
		b.t.Errorf("%s: exit %d %s %s\nout %s\nerr %s\nwant exit %d %s %q", name, res.Exit, res.Status, res.Reason, res.Printed, res.PrintedErr, exit, reason, say)
	}
	return res
}

func TestCarriedCannotRun(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.commit(carriedGoPaths[1], "module x\n")
	b.write(b.w.Root, carriedP1, carriedOne, carriedP2, carriedYes, "reviews/nul.md", carriedOne+"\x00", "reviews/shut.md", carriedOne)
	if err := os.Chmod(filepath.Join(b.w.Root, "reviews/shut.md"), 0); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{}, {carriedP1}, {"--list"}, {carriedP1, carriedP2, carriedP2}, {"--list", carriedP1, carriedP2},
	} {
		b.want(strings.Join(args, " "), 2, "", "usage: "+CarriedVerb, args...)
	}
	bad := []string{"reviews/absent.md", "reviews", "", "reviews/nul.md"}
	if os.Getuid() != 0 {
		bad = append(bad, "reviews/shut.md")
	}
	for _, p := range bad {
		for _, args := range [][]string{{p, carriedP2}, {carriedP1, p}, {"--list", p}, {"--classes", p}} {
			res := b.want(strings.Join(args, " "), 2, "", "REFUSED: ", args...)
			if len(res.Printed) > 0 || res.Values != nil {
				t.Errorf("%q: %q %q", args, res.Printed, res.Values)
			}
		}
	}
	b.want("the readable pair", 0, "", "PASS: 1 prior", carriedP1, carriedP2)

	// An empty prior leaves nothing to carry; an empty pass answers nothing.
	b.write(b.w.Root, "reviews/empty.md", "")
	b.want("an empty prior", 0, "", "PASS: 0 prior", "reviews/empty.md", carriedP2)
	b.want("an empty pass", 1, "", "has no carried: line", carriedP1, "reviews/empty.md")
	if res := b.want("no classes", 0, "", "", "--classes", "reviews/empty.md"); res.Values["classes"] != "" || !carriedHas(res.Values, "classes") {
		t.Errorf("%q", res.Values)
	}
}

func carriedHas(m map[string]string, k string) bool { _, ok := m[k]; return ok }

func TestCarriedRowsAlone(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.write(b.w.Root, carriedP1, carriedMark+"## Findings\n### Critical\nA lead-in.\n#### B  b.\nClass: CODE\nFiles: b.go\n#### H\nhandover: AC-1\n### Important\n#### A\n",
		"reviews/bad.md", carriedMark+"## Findings\n#### A\nClass: EVIDENCE\n### Critical\n- foo\n")
	res := b.want("list", 0, "", "B b.", "--list", carriedP1)
	if string(res.Printed) != "B b.\nH\nA\n" || !strings.HasPrefix(string(res.PrintedErr), "NOTE: ") || res.Values != nil {
		t.Errorf("list: %q %q %q", res.Printed, res.PrintedErr, res.Values)
	}
	res = b.want("classes", 0, "", "CODE", "--classes", carriedP1)
	const rows = "CODE\tB b.\tb.go\n-\tA\t-"
	if string(res.Printed) != rows+"\n" || res.Values["classes"] != rows || carriedHas(res.Values, "outcome") {
		t.Errorf("classes: %q %q", res.Printed, res.Values)
	}
	res = b.want("list of an uncarryable one", 1, "", "FAIL: ", "--list", "reviews/bad.md")
	if string(res.Printed) != "A\n" || res.Values["outcome"] != "uncarryable" {
		t.Errorf("list: %q %q", res.Printed, res.Values)
	}
	res = b.want("classes of an uncarryable one", 1, "", "FAIL: ", "--classes", "reviews/bad.md")
	if len(res.Printed) > 0 || res.Values["outcome"] != "uncarryable" || carriedHas(res.Values, "classes") {
		t.Errorf("classes: %q %q", res.Printed, res.Values)
	}
}

// The first line on Stderr is the failure, and the refusal, whatever notes there are.
func TestCarriedFailureFirst(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.write(b.w.Root, carriedP1, carriedMark+"## Findings\n### Critical\nA lead-in.\n#### One\n", carriedP2, "x\n", "reviews/open.md", "carried: One \u2014 open\n")
	res := b.want("a failure", 1, "", "FAIL: prior Critical finding", carriedP1, carriedP2)
	if !strings.Contains(string(res.PrintedErr), "\nNOTE: ") || len(res.Printed) > 0 {
		t.Errorf("%q %q", res.Printed, res.PrintedErr)
	}
	b.want("a refusal", 2, "", "REFUSED: ", carriedP1, "reviews/open.md")

	// The pair form as a caller of the function gets it.
	b.want("the verb", 1, "", "FAIL: ", carriedP1, carriedP2)
	if res := CarriedPair(b.w, []string{carriedP1, carriedP2}); res.Exit != 1 {
		t.Errorf("CarriedPair: %+v", res)
	}
	if res := CarriedPair(b.w, []string{"--list", carriedP1}); res.Exit != 2 {
		t.Errorf("CarriedPair takes two files and no form: %+v", res)
	}
	if res := CarriedList(b.w, []string{carriedP1}); res.Exit != 0 {
		t.Errorf("CarriedList: %+v", res)
	}
}

// The rule binds from the commit that added it, whichever of the four files that commit added.
func TestCarriedEpoch(t *testing.T) {
	basetest.Beside(t)
	for _, rule := range append(append([]string{}, carriedOldPaths...), carriedGoPaths...) {
		b := carriedSeed(t)
		b.commit(carriedP1, carriedOne, carriedP2, "x\n")
		b.want(rule+": no rule yet", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
		b.commit(rule, "x\n")
		b.want(rule+": a pass from before it", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
		b.write(b.w.Root, "reviews/1-2-code-review-p3.md", "x\n")
		b.want(rule+": a new pass", 1, "", "has no carried: line", carriedP1, "reviews/1-2-code-review-p3.md")
		b.commit()
		b.want(rule+": a pass from after it", 1, "", "has no carried: line", carriedP1, "reviews/1-2-code-review-p3.md")
	}
}

func TestCarriedEpochIsTheEarliest(t *testing.T) {
	basetest.Beside(t)
	// The rule taken out and brought back: what lies between is bound.
	b := carriedSeed(t)
	b.commit(carriedGoPaths[0], "x\n")
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.git(b.w.Root, "rm", "-q", carriedGoPaths[0])
	b.commit()
	b.commit(carriedGoPaths[0], "y\n")
	b.want("between", 1, "", "has no carried: line", carriedP1, carriedP2)

	// The older program first, the module later: a pass between the two is bound.
	b = carriedSeed(t)
	b.commit(carriedOldPaths[1], "x\n")
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.commit(carriedGoPaths[1], "x\n")
	b.want("after the first of two", 1, "", "has no carried: line", carriedP1, carriedP2)

	// A pass from before both: the answer names both.
	b = carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	old := b.commit(carriedOldPaths[1], "x\n")
	b.want("before the only one", 0, "pre-adoption", "does not descend from "+old[:12]+" ", carriedP1, carriedP2)
	module := b.commit(carriedGoPaths[1], "x\n")
	b.want("before both", 0, "pre-adoption", "descends from neither "+old[:12]+" nor "+module[:12]+" ", carriedP1, carriedP2)

	// And the other way round.
	b = carriedSeed(t)
	b.commit(carriedGoPaths[1], "x\n")
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.commit(carriedOldPaths[1], "x\n")
	b.want("after the module", 1, "", "has no carried: line", carriedP1, carriedP2)

	// Brought on two branches: a pass that has either one is bound.
	b = carriedSeed(t)
	root := b.commit()
	b.commit(carriedOldPaths[1], "x\n")
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.git(b.w.Root, "checkout", "-q", "-b", "side", root)
	b.commit(carriedGoPaths[1], "x\n")
	b.git(b.w.Root, "merge", "-q", "--no-edit", "main")
	b.want("on one of two branches", 1, "", "has no carried: line", carriedP1, carriedP2)
}

// The rule in the checkout and in no commit has no epoch, and binds.
func TestCarriedEpochUncommitted(t *testing.T) {
	basetest.Beside(t)
	for _, rule := range append(append([]string{}, carriedOldPaths...), carriedGoPaths...) {
		b := carriedSeed(t)
		b.commit(carriedP1, carriedOne, carriedP2, "x\n")
		b.write(b.w.Root, rule, "x\n")
		res := b.want(rule+" untracked", 1, "", "has no carried: line", carriedP1, carriedP2)
		if !strings.Contains(string(res.PrintedErr), "NOTE: "+b.w.Root+"/"+rule+" is untracked") {
			t.Errorf("%s", res.PrintedErr)
		}
		b.commit(".gitignore", rule+"\n") // the commit leaves the ignored file out
		res = b.want(rule+" ignored", 1, "", "has no carried: line", carriedP1, carriedP2)
		if !strings.Contains(string(res.PrintedErr), "is gitignored") {
			t.Errorf("%s", res.PrintedErr)
		}
	}
	// A module not committed yet beside an older program that is: the epoch is the older one's.
	b := carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.commit(carriedOldPaths[0], "x\n")
	b.write(b.w.Root, carriedGoPaths[0], "x\n")
	b.want("the older epoch", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
}

func TestCarriedNoHistoryBinds(t *testing.T) {
	b := carriedSeed(t)
	b.write(b.w.Root, carriedP1, carriedOne, carriedP2, "x\n")
	b.want("no commit at all", 1, "", "has no carried: line", carriedP1, carriedP2)
	out := t.TempDir()
	b.write(out, "p1.md", carriedOne, "p2.md", "x\n")
	b.want("no repository", 1, "", "has no carried: line", out+"/p1.md", out+"/p2.md")
	run := b.w.Run
	b.w.Run = func(c base.Cmd) base.Out { return base.Out{Err: os.ErrNotExist} }
	b.want("a git that does not start", 2, "", "does not say which repository", carriedP1, carriedP2)
	b.w.Run = run
}

func TestCarriedShallow(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.commit(carriedGoPaths[1], "x\n")
	b.commit(carriedP1, carriedOne, carriedP2, carriedYes)
	at := t.TempDir()
	b.git(b.w.Root, "clone", "-q", "--depth", "1", "file://"+b.w.Root, at+"/shallow")
	b.git(b.w.Root, "clone", "-q", "file://"+b.w.Root, at+"/whole")
	s := at + "/shallow/"
	for _, args := range [][]string{{s + carriedP1, s + carriedP2}, {"--list", s + carriedP1}, {"--classes", s + carriedP1}} {
		b.want("shallow", 2, "", "is a shallow repository", args...)
	}
	b.want("whole", 0, "", "PASS: ", at+"/whole/"+carriedP1, at+"/whole/"+carriedP2)

	// Whether it is shallow is not known: the question is refused.
	run := b.w.Run
	b.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--is-shallow-repository") {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	b.want("not known", 2, "", "does not say whether", carriedP1, carriedP2)
}

// The review's own repository decides, not the one the caller stands in.
func TestCarriedSecondWorktree(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	root := b.commit()
	b.commit(carriedGoPaths[1], "x\n")
	wt := t.TempDir() + "/wt"
	b.git(b.w.Root, "worktree", "add", "-q", "--detach", wt, root)
	b.write(wt, carriedP1, carriedOne, carriedP2, "x\n")
	b.want("a worktree cut before the rule", 0, "pre-adoption", "PENDING: ", wt+"/"+carriedP1, wt+"/"+carriedP2)
	b.git(wt, "checkout", "-q", "--detach", "main")
	b.want("a worktree with the rule", 1, "", "has no carried: line", wt+"/"+carriedP1, wt+"/"+carriedP2)
}

func TestCarriedInheritedGitDir(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.commit(carriedGoPaths[1], "x\n")
	b.write(b.w.Root, carriedP1, carriedOne, carriedP2, "x\n")
	other := carriedSeed(t) // a repository with no rule in it: asked, it would answer PENDING
	other.commit("a", "a\n")
	env := func() []string {
		d := other.w.Root + "/.git"
		return append(basetest.CleanEnv(), "GIT_DIR="+d, "GIT_WORK_TREE="+other.w.Root, "GIT_COMMON_DIR="+d, "GIT_INDEX_FILE="+d+"/index")
	}
	b.w.Run = base.OSRunExits(b.w.Cwd, env, base.NewExits())
	if out := base.Git(b.w, b.w.Root, "rev-parse", "--show-toplevel"); strings.TrimSuffix(string(out.Stdout), "\n") != other.w.Root {
		t.Fatalf("the environment does not lead git away: %s", out.Stdout)
	}
	b.want("inherited", 1, "", "has no carried: line", carriedP1, carriedP2)
}

func TestCarriedStandingBelow(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t, basetest.In("reviews"))
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.commit(carriedGoPaths[1], "x\n")
	b.want("relative to the caller", 0, "pre-adoption", "PENDING: ", "1-2-code-review.md", "../reviews/1-2-code-review-p2.md")
	inherits := b
	inherits.w = basetest.Inherit(b.w, "GIT_REFERENCE_BACKEND", "none://nowhere") // one git cannot open
	inherits.want("under another reference backend", 0, "pre-adoption", "PENDING: ", "1-2-code-review.md", "../reviews/1-2-code-review-p2.md")
	if err := os.Symlink(b.w.Root+"/reviews", b.w.Root+"/link"); err != nil {
		t.Fatal(err)
	}
	b.want("through a link", 0, "pre-adoption", "PENDING: ", "../link/1-2-code-review.md", "../link/1-2-code-review-p2.md")
}

// A prior is held to the heading form when it carries a reviewed sha and is not from before the rule.
func TestCarriedHeldPrior(t *testing.T) {
	basetest.Beside(t)
	const bullet = "## Findings\n### Critical\n- foo\n"
	b := carriedSeed(t)
	b.commit("reviews/early.md", carriedMark+bullet)
	b.want("no rule on the history", 1, "", "cannot be carried", "--list", "reviews/early.md")
	b.commit(carriedGoPaths[1], "x\n")
	b.want("from before the module alone", 1, "", "cannot be carried", "--list", "reviews/early.md")
	b = carriedSeed(t)
	b.commit("reviews/early.md", carriedMark+bullet)
	b.commit(carriedOldPaths[1], "x\n")
	b.commit("reviews/late.md", carriedMark+bullet, "reviews/unmarked.md", bullet)
	b.write(b.w.Root, "reviews/new.md", carriedMark+bullet)
	b.want("from before the rule", 0, "", "", "--list", "reviews/early.md")
	b.want("from after it", 1, "", "cannot be carried", "--list", "reviews/late.md")
	b.want("being written", 1, "", "cannot be carried", "--list", "reviews/new.md")
	b.want("with no reviewed sha", 0, "", "", "--list", "reviews/unmarked.md")
	b.write(b.w.Root, carriedP2, "x\n")
	b.want("the pair, from before", 0, "", "PASS: 0", "reviews/early.md", carriedP2)
	b.want("the pair, from after", 1, "", "cannot be carried", "reviews/late.md", carriedP2)
}

func TestCarriedGate2(t *testing.T) {
	basetest.Beside(t)
	const with, without = "# QA\n## Carried Findings\n", "# QA\n"
	for _, role := range carriedRolePaths {
		b := carriedSeed(t)
		none := b.commit(carriedGoPaths[1], "x\n")
		before := b.commit(role, without)
		after := b.commit(role, with)
		b.write(b.w.Root, carriedQ1, carriedOne, carriedP1, carriedOne)
		pass := func(sha string) { b.write(b.w.Root, carriedQ2, "reviewed-sha: "+sha+"\n") }

		pass(before)
		b.want("asked by no role file", 0, "pre-adoption", "LEGACY: ", carriedQ1, carriedQ2)
		pass(after)
		b.want("asked at the sha", 1, "", "has no carried: line", carriedQ1, carriedQ2)
		b.write(b.w.Root, carriedP2, "reviewed-sha: "+before+"\n")
		b.want("gate 1", 1, "", "has no carried: line", carriedP1, carriedP2)

		// The sha decides against the checkout, and the checkout where the sha does not.
		b.write(b.w.Root, role, without)
		pass(after)
		b.want("the sha over the checkout", 1, "", "has no carried: line", carriedQ1, carriedQ2)
		for _, sha := range []string{none, "", "main", strings.Repeat("1", 40), before + "\nreviewed-sha: " + after} {
			pass(sha)
			b.write(b.w.Root, role, without)
			b.want("on disk without: "+sha, 0, "pre-adoption", "(on disk: ", carriedQ1, carriedQ2)
			b.write(b.w.Root, role, with)
			b.want("on disk with: "+sha, 1, "", "has no carried: line", carriedQ1, carriedQ2)
		}

		// A role file that cannot be read lets nothing go unchecked.
		pass(none)
		if os.Getuid() != 0 {
			b.write(b.w.Root, role, without)
			if err := os.Chmod(filepath.Join(b.w.Root, role), 0); err != nil {
				t.Fatal(err)
			}
			b.want("a file shut to the reader", 1, "", "has no carried: line", carriedQ1, carriedQ2)
		}
		if err := os.Remove(filepath.Join(b.w.Root, role)); err != nil {
			t.Fatal(err)
		}
		b.want("no role file", 1, "", "has no carried: line", carriedQ1, carriedQ2)
		if err := os.Mkdir(filepath.Join(b.w.Root, role), 0o755); err != nil {
			t.Fatal(err)
		}
		b.want("a directory", 1, "", "has no carried: line", carriedQ1, carriedQ2)
		b.want("the list is not asked of a role file", 0, "", "One", "--list", carriedQ1)
	}
}

// The routing question of a re-review, asked through the real verb.
func TestCarriedRoutesThePriorReview(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	reviewed := b.commit(carriedGoPaths[1], "module x\n", "src/a.go", "package a\n",
		"core/skills/ai-dlc/artifact-path-grammar.md", "# g\n\n```scan-roots\nreviews\n```\n\nareas:\n  reviews\n",
		"core/skills/ai-dlc/layer-contract.yaml", "x: y\n")
	sha := b.commit("reviews/evidence.txt", "x\n")
	for _, c := range []struct {
		name, findings string
		word           shard.PartRouteWord
		say            string
	}{
		{"classed", "#### A\nClass: EVIDENCE\n### Critical\n#### B\nClass: BOOKKEEPING\nFiles: x.md\n", shard.PartRouteRoute, "2 Critical/Important finding(s)"},
		{"handed over", "#### A\nClass: EVIDENCE\n#### H\nhandover: AC-1\n", shard.PartRouteRoute, "1 Critical/Important finding(s)"},
		{"a code finding", "#### A\nClass: EVIDENCE\n#### B\nClass: CODE\n", shard.PartRouteFull, "is Class CODE"},
		{"two classes", "#### A\nClass: EVIDENCE\nClass: EVIDENCE\n", shard.PartRouteFull, "the class of the prior finding 'A' could not be decided (?)"},
		{"empty files", "#### A\nClass: EVIDENCE\nFiles:\n", shard.PartRouteFull, "the files of the prior finding 'A' could not be decided (?)"},
		{"no class", "#### A\n", shard.PartRouteFull, "carries no Class line"},
		{"uncarryable", "#### A\nClass: EVIDENCE\n### Critical\n- foo\n", shard.PartRouteFull, "exited non-zero: FAIL: "},
		{"no finding", "### Critical\nNone.\n", shard.PartRouteFull, "carries no Critical or Important finding"},
	} {
		b.write(b.w.Root, carriedP1, "reviewed-sha: "+reviewed+"\n## Findings\n"+c.findings)
		if a := shard.PartRoute(b.w, b.w.Root, carriedP1, sha, ""); a.Word != c.word || !strings.Contains(a.Line, c.say) {
			t.Errorf("%s: %s, want %s saying %q", c.name, a.Line, c.word, c.say)
		}
	}
}

// carriedOpens is a file layer that notes each file whose bytes are asked for, and opens plain files only.
type carriedOpens struct {
	base.FS
	asked *[]string
}

func (o carriedOpens) opens(p string) error {
	*o.asked = append(*o.asked, filepath.Base(p))
	if st, err := o.Stat(p); err == nil && !st.IsRegular {
		return os.ErrInvalid
	}
	return nil
}

func (o carriedOpens) ReadFile(p string) ([]byte, error) {
	if err := o.opens(p); err != nil {
		return nil, err
	}
	return o.FS.ReadFile(p)
}

func (o carriedOpens) ReadTail(p string, most int64) ([]byte, error) {
	if err := o.opens(p); err != nil {
		return nil, err
	}
	return o.FS.ReadTail(p, most)
}

// A fifo named as a review is refused, and its bytes are never asked for: with no writer that would wait for ever.
func TestCarriedFifo(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.write(b.w.Root, carriedP1, carriedOne)
	if err := syscall.Mkfifo(filepath.Join(b.w.Root, "reviews/fifo.md"), 0o644); err != nil {
		t.Skip(err)
	}
	var asked []string
	b.w.FS = carriedOpens{b.w.FS, &asked}
	const fifo = "reviews/fifo.md"
	for _, args := range [][]string{{carriedP1, fifo}, {fifo, carriedP1}, {"--list", fifo}, {"--classes", fifo}} {
		b.want(strings.Join(args, " "), 2, "", fifo+" is not a readable file", args...)
	}
	if !slices.Equal(asked, []string{filepath.Base(carriedP1)}) { // once, as the prior of the first pair
		t.Errorf("asked for the bytes of %q", asked)
	}
}
