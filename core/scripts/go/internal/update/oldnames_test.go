package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestOldNamesParse(t *testing.T) {
	for _, c := range []struct {
		args string
		want oldNamesArgs
		ok   bool
	}{
		{"", oldNamesArgs{}, true},
		{"p", oldNamesArgs{Root: "p"}, true},
		{"--dist d p --theirs c", oldNamesArgs{"p", "d", "c", false}, true},
		{"--all p", oldNamesArgs{Root: "p", All: true}, true},
		{"--all --all", oldNamesArgs{}, false},
		{"p q", oldNamesArgs{}, false},
		{"--dist", oldNamesArgs{}, false},
		{"--dist --theirs", oldNamesArgs{}, false},
		{"--dist a --dist b", oldNamesArgs{}, false},
		{"--any", oldNamesArgs{}, false},
	} {
		if got, ok := oldNamesParse(strings.Fields(c.args)); ok != c.ok || ok && got != c.want {
			t.Errorf("%q: %+v %v", c.args, got, ok)
		}
	}
	if _, ok := oldNamesParse([]string{""}); ok {
		t.Error("an empty root was taken")
	}
}

// Only what lies under core/ is installed: the distribution's own README is not the project's.
func TestOldNamesOurs(t *testing.T) {
	ours := map[string]bool{}
	oldNamesOurs(ours, []DistFile{{Path: "README.md"}, {Path: "docs/a.md"}, {Path: "core/hooks/a"}, {Path: "core/scripts/go/go.mod"}, {Path: "core/none/x"}})
	if len(ours) != 2 || !ours[".claude/hooks/a"] || !ours["scripts/ai-dlc/go/go.mod"] {
		t.Errorf("ours: %v", ours)
	}
}

func TestOldNames(t *testing.T) {
	basetest.Beside(t)
	dw, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	dist, old, check := dw.Root, "core/hooks/ai-dlc-zz-old"+".sh", "check-version"+".sh"
	put(t, dist, "README.md", "ours\n")
	put(t, dist, old, "runs "+check+"\n")
	test := base.ShippedTestNames()[0]
	put(t, dist, "core/fixtures/"+test+"/run", check)
	git(t, dw, dist, "add", "-A")
	git(t, dw, dist, "commit", "-qm", "the installed release")
	installed := git(t, dw, dist, "rev-parse", "HEAD")
	put(t, dist, "core/scripts/go/new.txt", "x\n")
	must(t, os.RemoveAll(filepath.Join(dist, "core/fixtures")))
	git(t, dw, dist, "add", "-A")
	git(t, dw, dist, "commit", "-qm", "the next release")

	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	call := func(args ...string) (base.Result, string, string) {
		out, told := len(c.Stdout()), len(c.Stderr())
		r := OldNames(w, args)
		return r, c.Stdout()[out:], c.Stderr()[told:]
	}
	stamp := func(commit string) { put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+commit+"\n") }
	refused := func(label, says string, args ...string) {
		t.Helper()
		if r, out, told := call(args...); r.Exit != 2 || out != "" || !strings.Contains(told, says) {
			t.Errorf("%s: exit %d, printed %q, told %q", label, r.Exit, out, told)
		}
	}
	refused("no stamp", "has no "+StampRel, "--dist", dist)
	stamp(installed)
	refused("no clone and no --dist", "--dist")
	refused("two roots", "usage: ", "a", "b")
	refused("a release the repository does not hold", "cannot be told", "--dist", dist, "--theirs", "none-such")

	// Ours, though it names an old file; a name that is only like one, and names of the project's own files.
	put(t, w.Root, ".claude/hooks/ai-dlc-zz-old"+".sh", check+"\n")
	put(t, w.Root, "notes.md", "my-"+check+" tools/"+check+" history.py runner.py\n")
	put(t, w.Root, "tools/"+check, "the project's own\n")
	r, out, told := call("--dist", dist)
	if first, _, _ := strings.Cut(out, "\n"); r.Exit != 0 || first != "none" || r.Values["outcome"] != "none" || told != "" {
		t.Fatalf("nothing to find: exit %d, %q, told %q", r.Exit, out, told)
	}

	// The new release's file is written and the stamp not moved: ours only when --theirs says so.
	put(t, w.Root, "scripts/ai-dlc/go/new.txt", check+"\n")
	if _, out, _ := call("--dist", dist); !strings.HasPrefix(out, "found\nscripts/ai-dlc/go/new.txt: scripts/"+check+" at 1\n") {
		t.Errorf("a new file of ours, not said to be: %q", out)
	}
	if _, out, _ := call("--dist", dist, "--theirs", "HEAD"); !strings.HasPrefix(out, "none\n") {
		t.Errorf("a new file of ours: %q", out)
	}

	// One of each: tracked, untracked, ignored, local settings, not text, a link, a repository, and a leftover.
	put(t, w.Root, ".gitignore", "ignored\n"+oldNamesLocal+"\n")
	put(t, w.Root, "README.md", "see\nscripts/ai-dlc/"+check+" and tests/fixtures/"+test+"/run\n"+check+"\n")
	ledger, snapshot := "_bmad-output/ai-dlc-update/push-candidate-ledger.md", "_bmad-output/pipeline-snapshot.md"
	record, rendered, own := "_bmad-output/s1/log.md", ".claude/agents/dev.md", ".claude/agents/mine.md"
	for _, f := range []string{ledger, snapshot, own} {
		put(t, w.Root, f, check+"\n")
	}
	put(t, w.Root, record, check+"\n"+check+"\n")
	put(t, w.Root, rendered, "---\n<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/render-agent-definitions"+".sh from x -->\n"+check+"\n")
	put(t, w.Root, ".claude/agents/qa.md", "---\n<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/go/ai-dlc sync agents from x -->\n"+check+"\n")
	put(t, w.Root, "gone.md", check)
	put(t, w.Root, "bin/"+check, "the project's own\n")
	git(t, w, w.Root, "add", "README.md", ".gitignore", "gone.md", "bin")
	must(t, os.RemoveAll(filepath.Join(w.Root, "bin")))
	must(t, os.Remove(filepath.Join(w.Root, "gone.md")))
	put(t, w.Root, "ignored", check)
	put(t, w.Root, oldNamesLocal, check)
	put(t, w.Root, "picture", check+"\x00")
	must(t, os.Symlink("README.md", filepath.Join(w.Root, "link")))
	put(t, w.Root, "tests/fixtures/"+test+"/run", check)
	put(t, w.Root, "tests/fixtures/mine/run", "bin/"+check) // the project's own, tracked and deleted: as gone as ours
	basetest.EmptyAtToChange(t, w, filepath.Join(w.Root, "inner"), basetest.BetweenRuns)
	put(t, w.Root, "inner/f", check)
	git(t, w, filepath.Join(w.Root, "inner"), "add", "f")
	git(t, w, filepath.Join(w.Root, "inner"), "commit", "-qm", "f")
	if _, out, _ = call(w.Root, "--dist", dist); strings.Contains(out, "Old tests of AI/DLC") || !strings.HasSuffix(out, " 0 old tests left, 0 directories to look at\n") {
		t.Errorf("a test that the installed release still has, and no other release named:\n%s", out)
	}
	r, out, told = call(w.Root, "--dist", dist, "--theirs", "HEAD")
	version, program := "scripts/"+check, "ai-dlc-update"
	listed := own + ": " + version + " at 1\n" + oldNamesLocal + ": " + version + " at 1\n" +
		"README.md: " + version + " at 2, 3; core/fixtures/" + test + "/ at 2\n" +
		ledger + ": " + version + " at 1\n" +
		snapshot + ": " + version + " at 1\n" +
		"tests/fixtures/mine/run: " + version + " at 1\n"
	want := "found\n" + listed +
		"\nWhat took the place of each:\n" +
		version + ": run scripts/ai-dlc/go/" + program + " latest\n" +
		"core/fixtures/" + test + "/: an old test of AI/DLC, deleted: nothing runs in its place\n" +
		"\nOld tests of AI/DLC that are still here, each file on disk as we shipped it (an edit that is only staged is not seen); delete each directory:\ntests/fixtures/" + test + "/\n" +
		"\nNot judged:\ninner/: a link or another repository, not a file\nlink: a link or another repository, not a file\npicture: not text\n" +
		"\nnot listed: 2 places in 1 files, the pipeline's own records under _bmad-output/; --all lists them\n" +
		"not listed: 3 places in 2 files, agent definitions, which `scripts/ai-dlc/go/ai-dlc sync agents` renders; --all lists them\n" + oldNamesNot + "\n" +
		"3 files of the pipeline's records and of rendered agent definitions were not searched for words that may mean an old file; --all does\n"
	if r.Exit != 0 || r.Values["outcome"] != "found" || told != "" || !strings.HasPrefix(out, want) || !strings.HasSuffix(out, " 8 places in 6 files listed, 0 words to look at, 1 old tests left, 0 directories to look at\n") {
		t.Errorf("exit %d, told %q, printed\n%s\nwant\n%s", r.Exit, told, out, want)
	}
	_, out, _ = call(w.Root, "--all", "--dist", dist, "--theirs", "HEAD")
	for _, line := range []string{record + ": " + version + " at 1, 2\n", rendered + ": ", ".claude/agents/qa.md: ", ledger + ": ", snapshot + ": ", own + ": "} {
		if !strings.Contains(out, "\n"+line) {
			t.Errorf("--all: no line %q in\n%s", line, out)
		}
	}
	if strings.Contains(out, "not listed") || strings.Contains(out, "not searched") || !strings.HasSuffix(out, " 13 places in 9 files listed, 0 words to look at, 1 old tests left, 0 directories to look at\n") {
		t.Errorf("--all left something out:\n%s", out)
	}

	if os.Getuid() != 0 {
		must(t, os.Chmod(filepath.Join(w.Root, "notes.md"), 0))
		refused("a file nobody may read", "notes.md", "--dist", dist)
		must(t, os.Chmod(filepath.Join(w.Root, "notes.md"), 0o644))
	}
	stamp("1234567890123456789012345678901234567890")
	refused("a stamp of a release nobody has", "cannot be told", "--dist", dist)

	// With the project's own clone, the project is opened once.
	stamp(installed)
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: "file://" + dist})
	must(t, err)
	counted, count := startsOf(w)
	if r := OldNames(counted, nil); r.Exit != 0 || r.Values["outcome"] != "found" {
		t.Errorf("with the project's clone: %+v %s", r, c.Stderr())
	}
	placedOnce(t, w.Root, count)
	if n := count(" rev-parse -q --verify --end-of-options " + installed + "^{commit}"); n != 1 {
		t.Errorf("the installed release's id was asked for %d times, want once", n)
	}
}

// A name is the project's own when the project has that file, as written or beside the file that names it; never when it
// says where a file of ours lies or lay.
func TestOldNamesOwn(t *testing.T) {
	olds := []string{"core/scripts/zz-a.sh", "scripts/zz-b.sh", "core/hooks/zz-h.sh", "core/scripts/zz-c.sh"}
	files := []string{"tools/zz-a.sh", "scripts/zz-a.sh", "scripts/zz-b.sh", "zz-b.sh", "scripts/ai-dlc/zz-a.sh", "docs/x.md", "hooks/zz-h.sh", "ai-dlc/zz-c.sh"}
	own := oldNamesOwn(files, olds)
	for _, c := range []struct {
		label, in, name string
		want            bool
	}{
		{"from the project's root", "README.md", "tools/zz-a.sh", true},
		{"with ./ in front", "README.md", "./tools/zz-a.sh", true},
		{"a file at the root with ./ in front, from elsewhere", "docs/x.md", "./zz-b.sh", true},
		{"under a variable", "docs/x.md", "ROOT/tools/zz-a.sh", true},
		{"up from the naming file", "docs/x.md", "../tools/zz-a.sh", true},
		{"bare, beside the naming file", "tools/x.md", "zz-a.sh", true},
		{"bare, and beside nothing", "docs/x.md", "zz-a.sh", false},
		{"bare, at the project's root", "docs/x.md", "zz-b.sh", true},
		{"a path that only ends in a root file's name", "docs/x.md", "other/zz-b.sh", false},
		{"the project's own at the path of a tool that was never installed", "README.md", "scripts/zz-b.sh", true},
		{"the installed path, where an edited old file was kept", "README.md", "scripts/ai-dlc/zz-a.sh", false},
		{"that file, named bare beside it", "scripts/ai-dlc/x.md", "zz-a.sh", false},
		{"the path in the distribution", "README.md", "core/scripts/zz-a.sh", false},
		{"another directory", "README.md", "src/zz-a.sh", false},
		{"the project's own at the end of an installed path", "docs/x.md", "hooks/zz-h.sh", true},
		{"the installed path, which ends in that file's path", ".claude/settings.json", ".claude/hooks/zz-h.sh", false},
		{"the installed path behind \\n of a JSON text", ".claude/settings.json", "n.claude/hooks/zz-h.sh", false},
		{"the installed path under a variable", ".claude/settings.json", "DIR/.claude/hooks/zz-h.sh", false},
		{"the installed path, which ends in ai-dlc/ of the project's own", "README.md", "scripts/ai-dlc/zz-c.sh", false},
	} {
		if got := own.names(c.in, c.name); got != c.want {
			t.Errorf("%s: %q in %s is own: %v", c.label, c.name, c.in, got)
		}
	}
}

func TestOldNamesKind(t *testing.T) {
	for path, want := range map[string]string{
		"_bmad-output/planning-artifacts/carry-over-backlog.md":         "", // `retro falsifiers` runs its Falsifier lines
		"_bmad-output/planning-artifacts/carry-over-backlog-archive.md": oldNamesRecords,
		"_bmad-output/planning-artifacts/s1/carry-over-backlog.md":      oldNamesRecords,
		"_bmad-output/pipeline-snapshot.md":                             "",
		LedgerFile:                                                      "",
		"docs/escalations/pending.md":                                   "",
	} {
		if got := oldNamesKind(path, "text"); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

// oldNamesLeftReleases is the release history of TestOldNamesLeft and, at the place "shallow", a clone of it that holds one commit. One test takes
// it, for the clone: a shallow clone is a shape.
var oldNamesLeftReleases = basetest.Prepare(func(m *basetest.Making) error {
	t, dw, dist, names := preparing{}, m.World, m.World.Root, base.ShippedTestNames()
	older, edited, extra, linked, whole := names[0], names[1], names[2], names[4], names[5]
	hollow, moved, side, loose := names[6], names[8], names[9], names[10]
	first := "runs check-version" + ".sh\n"
	for _, text := range []string{first, "second\n"} {
		for _, name := range []string{older, edited, extra, linked, whole, hollow, moved, side, loose} {
			put(t, dist, "core/fixtures/"+name+"/run", text)
			put(t, dist, "core/fixtures/"+name+"/in/two words", text)
		}
		gitMade(dw, dist, "add", "-A")
		gitMade(dw, dist, "commit", "-qm", text)
	}
	main := gitMade(dw, dist, "rev-parse", "--abbrev-ref", "HEAD")
	for _, b := range []struct{ branch, name string }{{"merged", side}, {"never-merged", loose}} {
		gitMade(dw, dist, "checkout", "-q", "-b", b.branch, main)
		put(t, dist, "core/fixtures/"+b.name+"/run", b.branch+"\n")
		gitMade(dw, dist, "commit", "-qam", b.branch)
	}
	gitMade(dw, dist, "checkout", "-q", main)
	gitMade(dw, dist, "merge", "-q", "--no-ff", "-m", "merge", "merged")
	must(t, os.RemoveAll(filepath.Join(dist, "core/fixtures")))
	put(t, dist, "README.md", "ours\n")
	put(t, dist, "core/fixtures/"+older+"-more/run", "still shipped, under a longer name\n")
	gitMade(dw, dist, "add", "-A")
	gitMade(dw, dist, "commit", "-qm", "the release without them")
	gitMade(dw, dist, "clone", "-q", "--depth", "1", "file://"+dist, m.Place("shallow"))
	return nil
})

// A directory under an old test's name is one to delete only when all that lies in it is what we once shipped there.
func TestOldNamesLeft(t *testing.T) {
	basetest.Beside(t)
	dw, _, places := oldNamesLeftReleases.CopyToChange(t, basetest.OtherChange("a tree is removed from the release, and a prepared copy holds its objects packed, so the pack is unpacked first"))
	dist, names := dw.Root, base.ShippedTestNames()
	older, edited, extra, foreign, linked, whole := names[0], names[1], names[2], names[3], names[4], names[5]
	hollow, empty, moved, side, loose := names[6], names[7], names[8], names[9], names[10]
	first := "runs check-version" + ".sh\n"

	w, c := basetest.World(t, basetest.Installed())
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+git(t, dw, dist, "rev-parse", "HEAD")+"\n")
	at := func(name string) string { return "tests/fixtures/" + name + "/" }
	put(t, w.Root, at(older)+"run", first)
	put(t, w.Root, at(older)+"in/two words", "second\n")
	put(t, w.Root, at(edited)+"run", "second, and a line of the project's\n")
	put(t, w.Root, at(edited)+"in/two words", "second\n")
	put(t, w.Root, at(extra)+"run", "second\n")
	put(t, w.Root, at(extra)+"mine", "kept nowhere else\n")
	put(t, w.Root, ".gitignore", "mine\n")
	for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
		put(t, w.Root, at(foreign)+n, "the project's own test\n")
	}
	put(t, w.Root, at(hollow)+"run", "second\n")
	must(t, os.MkdirAll(filepath.Join(w.Root, at(hollow), "mine/deep"), 0o755))
	must(t, os.MkdirAll(filepath.Join(w.Root, at(empty)), 0o755))
	put(t, w.Root, at(moved)+"run", "second\n")
	put(t, w.Root, at(moved)+"other", "second\n") // ours, and never at that place
	put(t, w.Root, at(side)+"run", "merged\n")
	put(t, w.Root, at(loose)+"run", "never-merged\n")
	put(t, w.Root, "elsewhere/run", "second\n")
	must(t, os.Symlink("../../elsewhere", filepath.Join(w.Root, "tests/fixtures", linked)))
	put(t, w.Root, at(whole)+"run", "second\n")
	must(t, os.Symlink("run", filepath.Join(w.Root, at(whole), "a-link")))

	r := OldNames(w, []string{"--dist", dist})
	out := c.Stdout()
	if r.Exit != 0 || r.Values["outcome"] != "found" {
		t.Fatalf("exit %d, told %q", r.Exit, c.Stderr())
	}
	_, rest, _ := strings.Cut(out, "delete each directory:\n")
	remove, look, _ := strings.Cut(rest, "\n\nDirectories under the name of an old test")
	if remove != at(older)+"\n"+at(side) {
		t.Errorf("to delete: %q, want only %s and %s", remove, at(older), at(side))
	}
	if !strings.Contains(look, "A file that git does not hold is lost when you delete it.") {
		t.Errorf("no word of what is lost: %q", look)
	}
	for _, line := range []string{at(edited) + ": run", at(extra) + ": mine", at(foreign) + ": 1, 2, 3, 4, 5 and 1 more",
		at(linked) + ": the directory itself is a link", at(whole) + ": a-link",
		at(hollow) + ": mine/deep/(an empty directory)", at(empty) + ": (an empty directory)", at(moved) + ": other", at(loose) + ": run"} {
		if !strings.Contains(look, "\n"+line+"\n") {
			t.Errorf("no line %q in\n%s", line, look)
		}
	}
	if strings.Contains(out, at(older)+"run: ") {
		t.Errorf("a file that goes with its directory is listed for its text:\n%s", out)
	}
	if !strings.HasSuffix(out, " 2 old tests left, 9 directories to look at\n") {
		t.Errorf("the last line of\n%s", out)
	}

	// A history that is not whole, or cannot be read, is no answer.
	refused := func(label, says, from string) {
		t.Helper()
		seen, told := len(c.Stdout()), len(c.Stderr())
		if r := OldNames(w, []string{"--dist", from}); r.Exit != 2 || len(c.Stdout()) != seen || !strings.Contains(c.Stderr()[told:], says) {
			t.Errorf("%s: exit %d, printed %q, told %q", label, r.Exit, c.Stdout()[seen:], c.Stderr()[told:])
		}
	}
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if len(cmd.Argv) > 1 && cmd.Argv[1] == "diff-tree" {
			return base.Out{Exit: 128}
		}
		return run(cmd)
	}
	refused("a listing that fails", "the files of the old tests could not be listed", dist)
	w.Run = run
	refused("a shallow clone", "only a part of the history", places["shallow"])
	tree := git(t, dw, dist, "rev-parse", "HEAD~1:core/fixtures/"+older)
	// The objects of the copy are in one pack. It goes first: unpack-objects writes no object that the repository has.
	packs, err := filepath.Glob(filepath.Join(dist, ".git/objects/pack/*"))
	must(t, err)
	var pack []byte
	for _, file := range packs {
		if strings.HasSuffix(file, ".pack") {
			if pack != nil {
				t.Fatalf("more than one pack: %q", packs)
			}
			pack, err = os.ReadFile(file)
			must(t, err)
		}
		must(t, os.Remove(file))
	}
	if out := dw.Run(base.Cmd{Dir: dist, Argv: []string{"git", "unpack-objects", "-q"}, Stdin: pack}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("unpack-objects: exit %d %v\n%s", out.Exit, out.Err, out.Stderr)
	}
	gone := object(dist, tree)
	must(t, os.Remove(gone))
	refused("a tree that is missing", "could not be listed", dist)
}

// What `replaced` shows for a person to look at: a word that can be the whole name of an old file, in whatever form.
func TestOldNamesLoose(t *testing.T) {
	sh, py := ".sh", ".py"
	rows := []base.Replacement{{Old: "core/scripts/validate-zz-audit" + sh}, {Old: "core/scripts/zz-status" + sh}, {Old: "core/scripts/ai_dlc/zz_layer" + py},
		{Old: "core/hooks/ai-dlc-zz" + sh}, {Old: "core/scripts/zz-step" + sh}, {Old: "core/scripts/zz-both" + sh}, {Old: "core/scripts/partition-zz" + sh}, {Old: "core/scripts/report-zz" + sh}}
	mine := []string{"tools/validate-zz-audit" + sh, "x.md", "tests/zz-status/run"}
	ours := map[string]bool{"scripts/ai-dlc/validate-zz-audit" + sh: true, "scripts/ai-dlc/go/partition_zz.go": true, "tests/fixtures/zz/partition-zz" + sh: true, ".claude/skills/zz/zz-both" + sh: true, ".claude/skills/ai-dlc/steps/zz-step.md": true}
	olds := oldNamesList(rows, nil)
	l := oldNamesLooseOf(rows, nil, oldNamesOwn(mine, olds), ours)
	for _, c := range []struct {
		text string
		want bool
	}{
		{"run validate-zz-audit first", true},
		{"scripts/ai-dlc/validate-zz-audit first", true},
		{"_validate-zz-audit" + sh + "_ says", true},
		{"__scripts/ai-dlc/validate-zz-audit" + sh + "__ says", true},
		{"**validate-zz-audit** says", true},
		{"for f in scripts/ai-dlc/validate-*" + sh + "; do", true},
		{"every validate-*" + sh, true},
		{"scripts/ai-dlc/*" + sh, true},
		{"bash scripts/ai-dlc/validate-$x" + sh, true},
		{"bash \"$D/validate-${S}" + sh + "\"", true},
		{"scripts/ai-dlc/validate-{zz-audit,b}" + sh, true},
		{"VALIDATE-ZZ-AUDIT" + strings.ToUpper(sh), true},
		{"scripts/ai-dlc/\"validate-zz-audit\"" + sh, true},
		{`scripts\/ai-dlc\/validate-zz-audit\` + sh, true},
		{"-m ai_dlc.zz_layer", true},
		{"`partition-zz --map f`", true}, // a Go file and a file in an old test have the name too
		{"_partition-zz" + sh + "_", true},
		{"[Partition-zz](x.md)", true},
		{"grep [p]artition-zz" + sh, true},
		{"partition\u2014zz", true},
		{"partition&#45;*" + sh, true},
		{"run `partition*` first", true},
		{"scripts/ai-dlc/validate-${{ zz.check }}" + sh, true},
		{"bash scripts/ai-dlc/validate-$1" + sh, true},
		{"validate-\"$1\"" + sh, true},
		{"validate-$(zz)" + sh, true},
		{"scripts/ai-dlc/$1" + sh, true},
		{"rm scripts/ai-dlc/validate-zz-audit.*", true},
		{"validate-zz-audit.$ext", true},
		{"**validate-zz-audit.** Then", true},
		{"_scripts/ai-dlc/validate-zz-audit" + sh + "._", true},
		{"validate-zz-audit's", true},
		{"Is it validate-zz-audit?", true},
		{"scripts/ai-dlc/[a-w]*" + sh, true},
		{"[vV]alidate-*" + sh, true},
		{"validate-[[:alpha:]]*" + sh, true},
		{"find . -name '*-zz-audit" + sh + "'", true},
		{"**validate-*" + sh + "**", true},
		{"f\"validate-{zz}" + sh + "\"", true},
		{`grep -E 'validate-.*\` + sh + `'`, true},
		{"validate-\u2026" + sh, true},
		{`ai\_dlc.zz_layer`, true},
		{`"cd x\nvalidate-zz-audit` + sh + `"`, true},
		{"print-*-zz-audit" + sh, false},
		{"zz-audit-*" + sh, false},
		{"tests/zz-status/run" + sh, false}, // a directory
		{"validate-zz-audit/zz-step", true},
		{"`zz-status`/`qq`", true}, // two names, each in code; the first is a directory here too
		{"bash \"$D/$KIND-zz-audit" + sh + "\"", true},
		{"bash \"$D/$KIND-audit" + sh + "\"", true},
		{"scripts/ai-dlc/[v]alidate-zz-audit" + sh, true},
		{"\"$D\"/{validate,check}-*" + sh, true},
		{"{validate,check}*" + sh, true},
		{"{validate-zz,x}-*" + sh, true},
		{"{qq,rr}-*" + sh, false},
		{`run \report-zz`, true},
		{`"cd x\nreport-zz"`, true},
		{`scripts\ai-dlc\report-zz`, true},
		{`"scripts\ai-dlc\validate-zz-audit"`, true},
		{`print(r"validate-zz-audit")`, true},
		{`f'validate-zz-audit'`, true},
		{"`validate?`", false},
		{"zz-step" + sh, true},
		{"scripts/ai-dlc/zz-step", true},
		{"zz/v*" + sh, false},
		{"zz/validate-audit*zz" + sh, false},
		{"zz/audit*" + sh, false},
		{"`validate-zz-audit`/`zz`", true},
		{"zz/*udit" + sh, false},
		{"validate-*.json", false},
		{"'validate-' + name", true},
		{"{b,c}" + sh, false},
		{"internal/zz/partition-zz.go", false},
		{"zz/{b,c}-*" + sh, false},
		{"partition-*" + sh, true},
		{"{partition-zz,b}" + sh, true},
		{"scripts/ai-dlc/partition-[a-z]*" + sh, true},
		{"the .claude/hooks/ai-dlc-zz hook", true},

		{"`tools/validate-zz-audit" + sh + "`", false},
		{"_tools/validate-zz-audit" + sh + "_", false},
		{"_.claude/skills/zz/zz-both" + sh + "_", false}, // still shipped, there
		{"print-zz-status" + sh, false},
		{"zz-status.yaml", false},
		{"the zz-step", false},
		{"--include='*" + sh + "'", false},
		{"zz/qq_*" + py, false},
		{"zz_layer" + py, false},
	} {
		if got := l.mays("x.md", "\n"+c.text+"\n", nil); (len(got) > 0) != c.want || len(got) > 0 && got[0].Line != 2 {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
	if got := l.mays("x.md", `validate-zz-audit a\b`, nil); len(got) != 1 {
		t.Errorf("a line that is read in three ways: %v", got)
	}
	if got := l.mays("x.md", "validate-zz-audit", []base.OldHit{{Line: 1}}); len(got) > 0 {
		t.Errorf("a line that is listed already: %v", got)
	}
	r := oldNamesReport{May: []oldNamesMay{{"a.md", 1, "x-*"}, {"a.md", 4, "y"}, {"a.md", 9, "x-*"}, {"b.md", 2, "y"}}}
	if out := r.Text(nil); !strings.HasPrefix(out, "found\n") || !strings.Contains(out, "look at each:\na.md: x-* at 1, 9; y at 4\nb.md: y at 2\n") {
		t.Errorf("printed\n%s", out)
	}
}
