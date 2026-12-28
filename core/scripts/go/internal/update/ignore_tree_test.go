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

// A project whose rule hides files of the Go tree, and which committed the tree without them, updates to a release that ships the tree's
// own ignore file. The commit holds the tree whole, or it is refused and the printed command makes it whole, or it holds none of it.
func TestUpdateOfAHiddenGoTree(t *testing.T) {
	const whole, refused, none = "whole", "refused", "none"
	const inClone = "an extension, in a clone of the project"
	const kept, names = applyGoTreeRel + "/internal/kept.go", applyGoTreeRel + "/internal/names.txt"
	for _, x := range []struct {
		name, rule, force, ends string
		blind                   []string // what git is told
	}{
		{"no rule", "", "", whole, nil},
		{"an extension", "*.txt\n", "", whole, nil},
		{inClone, "*.txt\n", "", whole, nil},
		{"a directory's name in the tree", "testdata/\n", "", whole, nil},
		{"a directory above it, and a part committed", "go/\n", kept, refused, nil},
		{"a directory above it, and nothing committed", "go/\n", "", none, nil},
		{"a file taken for unchanged", "", "", refused, []string{"update-index", "--assume-unchanged", "--", names}},
		{"a file taken for one outside the checkout", "", "", refused, []string{"update-index", "--skip-worktree", "--", names}},
		{"a sparse checkout without the tree", "go/\n", kept, refused, []string{"config", "core.sparseCheckout", "true"}},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			files, rules := treeFiles(t)
			k.at(k.typedRelease(files, classifyFiles{applyGoTreeCore + ".gitignore": rules, applyGoTreeCore + "internal/new.txt": "c\n", applyGoTreeCore + "internal/names.txt": "a2\n"}), k.b)
			held := func() []string {
				return strings.Fields(git(t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD", "--", applyGoTreeRel+"/"))
			}
			if x.rule != "" {
				git(t, k.w, k.w.Root, "rm", "-rq", "--cached", "--", applyGoTreeRel)
				put(t, k.w.Root, ".gitignore", x.rule)
				k.commit()
				if x.force != "" {
					git(t, k.w, k.w.Root, "add", "-f", "--", x.force)
					git(t, k.w, k.w.Root, "commit", "-q", "-m", "a part")
				}
				if slices.Contains(held(), applyGoTreeRel+"/internal/names.txt") && slices.Contains(held(), applyGoTreeRel+"/internal/testdata/one.tsv") {
					t.Fatalf("the rule hid nothing: %q", held())
				}
			}
			sparse := x.blind != nil && x.blind[0] == "config"
			if x.blind != nil && !sparse {
				git(t, k.w, k.w.Root, x.blind...)
			}
			k.github()
			pair := []string{k.b, k.th}
			if x.name == inClone { // it has what the project committed, and no more
				must(t, os.Remove(filepath.Join(k.w.Root, names)))
				text := k.types("the apply", append([]string{PullApplyVerb}, pair...), 1)
				if !strings.Contains(text, "REFUSED apply-go-tree-conflict rc=1") || !strings.Contains(text, names+" is missing") {
					t.Fatalf("the tree is not whole:\n%s", text)
				}
				k.line("what puts it back", text, lineOf(t, text, "git -C "), names)
			}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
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
				if len(held()) != 0 || !strings.Contains(said, note) {
					t.Errorf("a tree kept out on purpose: %q\n%s", held(), said)
				}
				return
			}
			if got := held(); !slices.Equal(got, ships) || len(ships) < 5 || strings.Contains(said, note) || strings.Contains(said, "deliver-ignored-untracked") {
				t.Errorf("the commit holds %q, the release ships %q\n%s", got, ships, said)
			}
		})
	}
}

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
			w, c := basetest.World(t, basetest.Installed())
			put(t, w.Root, ignoreContract(), ignoreTestKeys)
			git(t, w, w.Root, "add", "-A")
			git(t, w, w.Root, "commit", "-q", "-m", "one")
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

// The kept shell engine's deliver, on the state its apply leaves: a project older than the Go engine runs it once more. What a refusal
// prints is typed until the commit holds the tree whole, and no file of the user's is in it.
func TestShellDeliverOfAHiddenGoTree(t *testing.T) {
	const kept, names, one = applyGoTreeRel + "/internal/kept.go", applyGoTreeRel + "/internal/names.txt", applyGoTreeRel + "/internal/testdata/one.tsv"
	const secret = applyGoTreeRel + "/internal/secret.txt"
	for _, x := range []struct {
		name, rule, force string
		cut, none         bool
		mine              []string // the user's own files
		gone              []string // files of the release that are not on disk
		sparse            bool
	}{
		{name: "no rule"},
		{name: "an extension", rule: "*.txt\n"},
		{name: "a directory above it, and a part committed", rule: "go/\n", force: kept, cut: true},
		{name: "a directory above it, and nothing committed", rule: "go/\n", none: true},
		{name: "files that are not on disk", rule: "*.txt\ntestdata/\n", gone: []string{names, one}, cut: true},
		{name: "the user's own text at a name of the release", rule: "*.txt\n", mine: []string{names, secret}, cut: true},
		{name: "a sparse checkout without the tree", rule: "go/\n", force: kept, sparse: true, cut: true},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			files, rules := treeFiles(t)
			k.at(k.typedRelease(files, classifyFiles{applyGoTreeCore + ".gitignore": rules}), k.b)
			g := func(args ...string) string { return git(t, k.w, k.w.Root, args...) }
			g("rm", "-rq", "--cached", "--", applyGoTreeRel)
			put(t, k.w.Root, ".gitignore", x.rule)
			if x.force != "" {
				g("add", "-f", "--", x.force)
			}
			k.commit()
			for _, f := range x.gone {
				must(t, os.Remove(filepath.Join(k.w.Root, f)))
			}
			for _, f := range x.mine {
				put(t, k.w.Root, f, "mine\n")
			}
			g("checkout", "-q", "-b", "ai-dlc-update/x")
			const run = "run-20260101T000000Z-1"
			records := filepath.Join(k.gitDir, "ai-dlc-pull")
			put(t, records, "dirty-snapshot", "ai-dlc-dirty-snapshot 2 "+k.th+" "+run+"\n")
			ignored := "ai-dlc-dirty-ignored 1 " + k.th + " " + run + "\n"
			for _, l := range strings.Split(g("status", "--porcelain=v1", "--ignored=matching", "--untracked-files=normal"), "\n") {
				if strings.HasPrefix(l, "!! ") {
					ignored += l + "\n"
				}
			}
			put(t, records, "dirty-snapshot.ignored", ignored)
			put(t, k.w.Root, applyGoTreeRel+"/.gitignore", rules) // what the apply wrote
			if x.sparse {
				put(t, k.gitDir, "info/sparse-checkout", "/*\n!/"+applyGoTreeRel+"/\n")
				g("config", "core.sparseCheckout", "true")
			}

			var ships []string
			for _, f := range strings.Fields(git(t, k.w, k.r.Dist.dir, "ls-tree", "-r", "--name-only", k.th, "--", applyGoTreeCore)) {
				ships = append(ships, applyGoTreeRel+"/"+strings.TrimPrefix(f, applyGoTreeCore))
			}
			held := func() []string {
				return strings.Fields(g("ls-tree", "-r", "--name-only", "HEAD", "--", applyGoTreeRel+"/"))
			}
			before := held()
			deliver := func() string {
				out := k.w.Run(base.Cmd{Argv: []string{"bash", filepath.Join(classifyReconcile(t), "pull.sh"), "deliver", k.r.Dist.dir, k.b, k.w.Root, k.th}})
				said := string(out.Stdout) + string(out.Stderr)
				if out.Err != nil || out.Exit != 2 { // the project has no remote, so the step always ends in a refusal
					t.Fatalf("exit %d %v\n%s", out.Exit, out.Err, said)
				}
				return said
			}
			const cut, past = "REFUSED deliver-not-whole rc=1", "REFUSED deliver-no-remote "
			said := deliver()
			refused := func() string {
				t.Helper()
				if !strings.Contains(said, cut) || strings.Contains(said, past) || !slices.Equal(held(), before) {
					t.Fatalf("not refused before the commit: %q\n%s", held(), said)
				}
				_, text, _ := strings.Cut(said, "No commit was made. ")
				return text
			}
			gone := x.gone
			if x.mine != nil {
				if text := refused(); !strings.HasPrefix(text, "1 of them are not the release's in this project, "+names+" among them") || strings.Contains(text, "`") {
					t.Fatalf("the user's file is not named alone:\n%s", said)
				}
				must(t, os.Remove(filepath.Join(k.w.Root, names)))
				gone, said = []string{names}, deliver()
			}
			if x.cut {
				text := refused()
				var may []string
				for _, f := range gone {
					may = append(may, f)
				}
				if len(gone) > 0 {
					git(t, k.w, k.r.Dist.dir, "config", "core.autocrlf", "true") // the line writes what the release holds all the same
					k.line("what puts them on disk", text, lineOf(t, text, "mkdir "), may...)
					if got, err := os.ReadFile(filepath.Join(k.w.Root, names)); err != nil || string(got) != "a\n" {
						t.Errorf("%q is written, %v", got, err)
					}
				}
				may = nil
				for _, f := range ships {
					may = append(may, "index:"+f)
				}
				k.line("the remedy", text, lineOf(t, text, "git --literal-pathspecs add "), may...)
				said = deliver()
			}
			if strings.Contains(said, cut) || !strings.Contains(said, past) {
				t.Errorf("it did not go on to the push:\n%s", said)
			}
			if got := held(); x.none && len(got) != 0 || !x.none && (!slices.Equal(got, ships) || len(ships) < 4) {
				t.Errorf("the commit holds %q, the release ships %q\n%s", got, ships, said)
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
// tree is left out.
func TestPullSelectInTheGoTree(t *testing.T) {
	const ships, mine = applyGoTreeRel + "/testdata/one.tsv", applyGoTreeRel + "-mine/one.tsv"
	row := func(p string) pullStatusRow {
		return pullStatusRow{XY: "??", Index: "-", Work: "-", Path: p, Pair: "-"}
	}
	got := pullSelect(pullSelectIn{Now: []pullStatusRow{row(mine), row(ships)}, Ignored: []string{applyGoTreeRel + "/testdata/", applyGoTreeRel + "-mine/"}})
	if len(got.Take) != 1 || got.Take[0].Path != ships || !slices.Equal(got.WasIgnored, []string{mine}) {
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
		late       bool // while deliver runs
	}{
		{name: "as the release ships it"},
		{name: "a file is gone", gone: true},
		{name: "a file of the user's", mine: true},
		{name: "a file goes while deliver runs", gone: true, late: true},
		{name: "a file of the user's comes while deliver runs", mine: true, late: true},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			files, rules := treeFiles(t)
			k.at(k.typedRelease(files, classifyFiles{applyGoTreeCore + ".gitignore": rules}), k.b)
			git(t, k.w, k.w.Root, "rm", "-rq", "--cached", "--", applyGoTreeRel)
			put(t, k.w.Root, ".gitignore", "testdata/\n")
			k.commit()
			k.github()
			k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
			k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
			change := func() {
				if x.gone {
					must(t, os.Remove(filepath.Join(k.w.Root, names)))
				}
				if x.mine {
					put(t, k.w.Root, mine, "mine\n")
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
			if x.gone || x.mine {
				refused := func() string {
					t.Helper()
					text := k.types("refused", deliver, 1)
					if !strings.Contains(text, "REFUSED deliver-not-whole rc=1") || x.gone && !strings.Contains(text, names) || x.mine && !strings.Contains(text, mine) || head() != before {
						t.Fatalf("not refused before the commit:\n%s", text)
					}
					k.printed("then", text, deliver)
					return text
				}
				text := refused()
				if x.late {
					text = refused()
				}
				if x.gone {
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
