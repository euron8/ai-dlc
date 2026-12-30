package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// treeFiles is a small Go tree with a file for each kind of rule to hide, and the ignore file that ships in the real one.
func treeFiles(t *testing.T) (all classifyFiles, rules string) {
	t.Helper()
	text, err := os.ReadFile("../../.gitignore")
	must(t, err)
	return classifyFiles{
		applyGoTreeCore + "internal/kept.go":          "package internal\n",
		applyGoTreeCore + "internal/names.txt":        "a\n",
		applyGoTreeCore + "internal/testdata/one.tsv": "b\n",
	}, string(text)
}

// hides commits the project without what rule hides of its Go tree, but with the file force, where one is named.
func (k *newerKit) hides(rule, force string) {
	k.t.Helper()
	git(k.t, k.w, k.w.Root, "rm", "-rq", "--cached", "--", applyGoTreeRel)
	put(k.t, k.w.Root, ".gitignore", rule)
	k.commit()
	if force != "" {
		git(k.t, k.w, k.w.Root, "add", "-f", "--", force)
		git(k.t, k.w, k.w.Root, "commit", "-q", "-m", "a part")
	}
	if held := k.goTreeHeld(); slices.Contains(held, applyGoTreeRel+"/internal/names.txt") && slices.Contains(held, applyGoTreeRel+"/internal/testdata/one.tsv") {
		k.t.Fatalf("the rule hid nothing: %q", held)
	}
}

// goTreeHeld is the files of the Go tree in the project's commit.
func (k *newerKit) goTreeHeld() []string {
	k.t.Helper()
	return strings.Fields(git(k.t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD", "--", applyGoTreeRel+"/"))
}

// treeLaid is a project at a release with a Go tree, with a remote, where the next release brings the tree's ignore file and a new file and
// changes one. It says the ids of the two releases.
func treeLaid(k *newerKit) (remote, said string) {
	files, rules := treeFiles(k.t)
	k.at(k.typedRelease(files, classifyFiles{applyGoTreeCore + ".gitignore": rules, applyGoTreeCore + "internal/new.txt": "c\n", applyGoTreeCore + "internal/names.txt": "a2\n"}), k.b)
	return k.github(), k.b + " " + k.th
}

const treeKeptGo = applyGoTreeRel + "/internal/kept.go"

var (
	treeLaidKept = settled(treeLaid)
	// treePartKept hides the tree but for one file, and is updated and finished.
	treePartKept = settled(func(k *newerKit) (remote, said string) {
		remote, said = treeLaid(k)
		k.hides("go/\n", treeKeptGo)
		k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
		return remote, said
	})
	// treeRuleKept is updated and finished to a release that adds only the tree's ignore file, and its rule hides a directory of the tree.
	treeRuleKept = settled(func(k *newerKit) (remote, said string) {
		files, rules := treeFiles(k.t)
		k.at(k.typedRelease(files, classifyFiles{applyGoTreeCore + ".gitignore": rules}), k.b)
		k.hides("testdata/\n", "")
		remote = k.github()
		k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
		return remote, k.b + " " + k.th
	})
)

// treeKit is a copy of a kept project whose releases are its own.
func treeKit(t *testing.T, s *settledKept) *newerKit {
	t.Helper()
	k, _, said := s.kit(t)
	k.b, k.th, _ = strings.Cut(said, " ")
	return k
}

// A project whose rule hides files of the Go tree, and which committed the tree without them, updates to a release that ships the tree's
// own ignore file. The commit holds the tree whole, or it is refused and the printed command makes it whole, or it holds none of it.
func TestUpdateOfAHiddenGoTree(t *testing.T) {
	const whole, refused, none = "whole", "refused", "none"
	const inClone = "an extension, in a clone of the project"
	const names = applyGoTreeRel + "/internal/names.txt"
	for _, x := range []struct {
		name, rule, force, ends string
		blind                   []string // what git is told
	}{
		{"no rule", "", "", whole, nil},
		{inClone, "*.txt\n", "", whole, nil},
		{"a directory's name in the tree", "testdata/\n", "", whole, nil},
		{"a directory above it, and a part committed", "go/\n", treeKeptGo, refused, nil},
		{"a directory above it, and nothing committed", "go/\n", "", none, nil},
		{"a file taken for unchanged", "", "", refused, []string{"update-index", "--assume-unchanged", "--", names}},
		{"a file taken for one outside the checkout", "", "", refused, []string{"update-index", "--skip-worktree", "--", names}},
		{"a sparse checkout without the tree", "go/\n", treeKeptGo, refused, []string{"config", "core.sparseCheckout", "true"}},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			from := treeLaidKept
			if x.force != "" {
				from = treePartKept
			}
			k := treeKit(t, from)
			if x.rule != "" && x.force == "" {
				k.hides(x.rule, "")
			}
			sparse := x.blind != nil && x.blind[0] == "config"
			if x.blind != nil && !sparse {
				git(t, k.w, k.w.Root, x.blind...)
			}
			pair := []string{k.b, k.th}
			if x.name == inClone { // it has what the project committed, and no more
				must(t, os.Remove(filepath.Join(k.w.Root, names)))
				text := k.types("the apply", append([]string{PullApplyVerb}, pair...), 1)
				if !strings.Contains(text, "REFUSED apply-go-tree-conflict rc=1") || !strings.Contains(text, names+" is missing") {
					t.Fatalf("the tree is not whole:\n%s", text)
				}
				k.line("what puts it back", text, lineOf(t, text, "git -C "), names)
			}
			if x.force == "" {
				k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
				k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
			}
			if sparse { // earlier, git takes the files off the disk and the apply asks for them
				put(t, k.gitDir, "info/sparse-checkout", "/*\n!/"+applyGoTreeRel+"/\n")
				git(t, k.w, k.w.Root, x.blind...)
			}
			deliver := append([]string{PullDeliverVerb}, pair...)
			var ships []string
			for _, f := range strings.Fields(git(t, k.w, k.r.Dist.dir, "ls-tree", "-r", "--name-only", k.th, "--", applyGoTreeCore)) {
				ships = append(ships, applyGoTreeRel+"/"+strings.TrimPrefix(f, applyGoTreeCore))
			}
			const cut, note = "REFUSED deliver-not-whole rc=1", "NOTE deliver-not-in-commit "
			var said string
			if x.ends == refused {
				before := git(t, k.w, k.w.Root, "rev-parse", "HEAD")
				said = k.types("cut", deliver, 1)
				if !strings.Contains(said, cut) || !strings.Contains(said, applyGoTreeRel+"/internal/names.txt") || git(t, k.w, k.w.Root, "rev-parse", "HEAD") != before {
					t.Fatalf("not refused before the commit:\n%s", said)
				}
				_, text, _ := strings.Cut(said, "No commit was made. ")
				var may []string
				for _, f := range ships {
					may = append(may, "index:"+f)
				}
				if strings.Contains(strings.Join(x.blind, " "), "update-index") {
					const list = "git --literal-pathspecs ls-files -z -- " + applyGoTreeRel + " | git update-index -z "
					k.line("look again", text, lineOf(t, text, list+"--no-assume-unchanged"), may...)
					k.line("look again", text, lineOf(t, text, list+"--no-skip-worktree"), may...)
				}
				k.line("the remedy", text, lineOf(t, text, "git --literal-pathspecs add "), may...)
				said = k.printed("then", text, deliver)[0][0]
			}
			said += k.types("the delivery", deliver, 0)
			if x.ends == none {
				if len(k.goTreeHeld()) != 0 || !strings.Contains(said, note) {
					t.Errorf("a tree kept out on purpose: %q\n%s", k.goTreeHeld(), said)
				}
				return
			}
			if got := k.goTreeHeld(); !slices.Equal(got, ships) || len(ships) < 5 || strings.Contains(said, note) || strings.Contains(said, "deliver-ignored-untracked") {
				t.Errorf("the commit holds %q, the release ships %q\n%s", got, ships, said)
			}
		})
	}
}

// ignoreMade is a project that has committed the contract the check reads.
var ignoreMade = basetest.Prepare(func(m *basetest.Making) error {
	put(preparing{}, m.World.Root, ignoreContract(), ignoreTestKeys)
	gitMade(m.World, m.World.Root, "add", "-A")
	gitMade(m.World, m.World.Root, "commit", "-q", "-m", "one")
	return nil
}, basetest.Installed())

// What the installer asks: one warning for the whole tree, with its count, and a command that puts the files in.
func TestIgnoreCheckOfTheGoTree(t *testing.T) {
	for _, x := range []struct {
		name, rule string
		hidden     int
	}{
		{"no rule", "", 0},
		{"an extension", "*.txt\n", 0},
		{"a directory's name in the tree", "testdata/\n", 0},
		{"a directory above it", "go/\n", 4},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			w, c, _ := ignoreMade.CopyToChange(t, basetest.BetweenRuns)
			files, rules := treeFiles(t)
			files[applyGoTreeCore+".gitignore"] = rules
			var may []string
			for core, text := range files {
				at, ok := base.MapToInstalled(core)
				if !ok {
					t.Fatal(core)
				}
				put(t, w.Root, at, text)
				may = append(may, "index:"+at)
			}
			put(t, w.Root, ".gitignore", x.rule)
			typedBystanders(t, w.Root)
			res, out, _, hidden := ignoreRun(w, c)
			if x.hidden == 0 {
				if res.Exit != 0 || hidden != "" || res.Values["outcome"] != ignoreClear {
					t.Errorf("exit %d, %v\n%s", res.Exit, res.Values, out)
				}
				return
			}
			if res.Exit != 0 || hidden != applyGoTreeRel || res.Values["outcome"] != ignoreHidden || !strings.Contains(out, "IGNORED HERE: 4 file(s) of it") {
				t.Fatalf("exit %d, %v\n%s", res.Exit, res.Values, out)
			}
			p := typedProject{t: t, w: w}
			line := lineOf(t, out, "git ")
			if o := p.line(line, may...); o.Exit != 0 {
				t.Fatalf("`%s`: exit %d %s", line, o.Exit, o.Stderr)
			}
			// A file that the tree's own rules leave out is nothing to warn of.
			put(t, w.Root, applyGoTreeRel+"/internal/.DS_Store", "x")
			if res, out, _, _ := ignoreRun(w, c); res.Exit != 0 || res.Values["outcome"] != ignoreClear {
				t.Errorf("after the command: exit %d, %v\n%s", res.Exit, res.Values, out)
			}
			must(t, os.Remove(filepath.Join(w.Root, applyGoTreeRel, ".gitignore")))
			put(t, w.Root, applyGoTreeRel+"/more.go", "package more\n")
			if res, out, _, _ := ignoreRun(w, c); res.Exit != 2 || strings.Contains(out, "unchecked=") {
				t.Errorf("the tree's rules cannot be read: exit %d\n%s", res.Exit, out)
			}
		})
	}
}

// A project below the top of its repository, under a rule that the tree's own file cannot undo: the question is answered there too.
func TestIgnoreCheckBelowTheTop(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	put(t, w.Root, ".gitignore", "go/\n")
	w.Root = filepath.Join(w.Root, "sub")
	w.Cwd = w.Root
	put(t, w.Root, ignoreContract(), ignoreTestKeys)
	_, rules := treeFiles(t)
	put(t, w.Root, applyGoTreeRel+"/.gitignore", rules)
	put(t, w.Root, applyGoTreeRel+"/kept.go", "package kept\n")
	put(t, w.Root, applyGoTreeRel+"/.DS_Store", "x")
	if res, out, _, hidden := ignoreRun(w, c); res.Exit != 0 || hidden != applyGoTreeRel || !strings.Contains(out, "IGNORED HERE: 2 file(s) of it") {
		t.Errorf("exit %d, %v\n%s", res.Exit, res.Values, out)
	}
}

// A file that was ignored when the pull began: one in the Go tree is taken, which deliver has found to be the release's, and one beside the
// tree is left out. A rule for a directory names the directory, one for an extension the file itself.
func TestPullSelectInTheGoTree(t *testing.T) {
	const ships, alone, mine = applyGoTreeRel + "/testdata/one.tsv", applyGoTreeRel + "/internal/names.txt", applyGoTreeRel + "-mine/one.tsv"
	row := func(p string) pullStatusRow {
		return pullStatusRow{XY: "??", Index: "-", Work: "-", Path: p, Pair: "-"}
	}
	got := pullSelect(pullSelectIn{Now: []pullStatusRow{row(mine), row(alone), row(ships)}, Ignored: []string{applyGoTreeRel + "/testdata/", alone, applyGoTreeRel + "-mine/"}})
	if len(got.Take) != 2 || got.Take[0].Path != alone || got.Take[1].Path != ships || !slices.Equal(got.WasIgnored, []string{mine}) {
		t.Errorf("taken %v, left %v", got.Take, got.WasIgnored)
	}
}

// The Go tree is judged by any base that deliver is given, and once more in what it is about to commit: a file that goes, or one of the
// user's that comes, before deliver or while it asks for the pull request, is refused. What the refusals print leads to a whole commit.
func TestDeliverOfAGoTreeThatChanged(t *testing.T) {
	const names, one, mine = applyGoTreeRel + "/internal/names.txt", applyGoTreeRel + "/internal/testdata/one.tsv", applyGoTreeRel + "/internal/testdata/mine.tsv"
	for _, x := range []struct {
		name       string
		gone, mine bool
		over       bool // the user's text at a name of the release
		late       bool // while deliver runs
	}{
		{name: "as the release ships it"},
		{name: "a file is gone", gone: true},
		{name: "a file of the user's", mine: true},
		{name: "the user's own text at a name of the release", over: true},
		{name: "a file goes while deliver runs", gone: true, late: true},
		{name: "a file of the user's comes while deliver runs", mine: true, late: true},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k := treeKit(t, treeRuleKept)
			change := func() {
				if x.gone {
					must(t, os.Remove(filepath.Join(k.w.Root, names)))
				}
				if x.mine {
					put(t, k.w.Root, mine, "mine\n")
				}
				if x.over {
					put(t, k.w.Root, names, "mine\n")
				}
			}
			head := func() string { return git(t, k.w, k.w.Root, "rev-parse", "HEAD") }
			before, deliver := head(), []string{PullDeliverVerb, k.th, k.th} // not the release the project came from
			if x.late {
				run, asked := k.w.Run, false
				k.w.Run = func(c base.Cmd) base.Out {
					if c.Argv[0] == "gh" && !asked {
						asked = true
						change()
					}
					return run(c)
				}
			} else {
				change()
			}
			if x.gone || x.mine || x.over {
				refused := func() string {
					t.Helper()
					text := k.types("refused", deliver, 1)
					if !strings.Contains(text, "REFUSED deliver-not-whole rc=1") || (x.gone || x.over) && !strings.Contains(text, names) || x.mine && !strings.Contains(text, mine) || head() != before {
						t.Fatalf("not refused before the commit:\n%s", text)
					}
					k.printed("then", text, deliver)
					return text
				}
				text := refused()
				if x.late {
					text = refused()
				}
				if x.over && !(strings.Contains(text, names+" was edited") && strings.Contains(text, "`, which writes over every change to its files")) {
					t.Errorf("the line that writes over the user's text does not say so:\n%s", text)
				}
				if x.gone || x.over {
					git(t, k.w, filepath.Join(k.gitDir, "ai-dlc-dist"), "config", "core.autocrlf", "true") // the line writes what the release holds all the same
					k.line("what puts it back", text, lineOf(t, text, "git -C "), names)
				} else if strings.Contains(text, "`git -C ") {
					t.Errorf("nothing is missing, and a line that writes over the tree is printed:\n%s", text)
				} else {
					must(t, os.Remove(filepath.Join(k.w.Root, mine)))
				}
			}
			said := k.types("the delivery", deliver, 0)
			if held := git(t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD", "--", names, applyGoTreeRel+"/internal/testdata/"); head() == before || held != names+"\n"+one {
				t.Errorf("the commit holds %q\n%s", held, said)
			}
		})
	}
}
