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

// Settings that the finish had as the release wants them and that were put back afterwards hold no delivery. A note tells it, and what it
// prints mends them.
func TestDeliverTellsOfOwedSettings(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const mine, first, second = "{\"mine\": 1}\n", "{}\n", "{\"aiDlcModels\": {\"A\": \"1\"}}\n"
	k.at(k.typedRelease(classifyFiles{settingsTemplatePath: first}, classifyFiles{settingsTemplatePath: second}), k.b)
	put(t, k.w.Root, settingsPath, mine)
	k.commit()
	pair := []string{k.b, k.th}
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	merge := []string{SettingsMergeVerb, "--base", k.b, "--theirs", k.th}
	k.types("the merge", merge, 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	whole := k.read(filepath.Join(k.w.Root, settingsPath))
	put(t, k.w.Root, settingsPath, mine)
	k.types("recorded", append(append([]string{PullRecordVerb}, pair...), "--", settingsPath), 0)
	said := k.types("no origin", append([]string{PullDeliverVerb, "--whole", settingsPath}, pair...), 1)
	_, note, told := strings.Cut(said, "NOTE deliver-owed "+settingsPath+" ")
	if !told {
		t.Fatal(said)
	}
	note, _, _ = strings.Cut(note, "\n")
	k.printed("the note", note, merge, append([]string{PullDeliverVerb, "--whole", settingsPath}, pair...))
	k.types("the merge again", merge, 0)
	if got := k.read(filepath.Join(k.w.Root, settingsPath)); got != whole {
		t.Errorf("the settings are %s", got)
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+settingsPath); strings.TrimSpace(got) == strings.TrimSpace(whole) {
		t.Fatal("the settings are in the commit before the delivery the note gave")
	}
	// The project has no origin, so the delivery ends with status 1 once it has committed.
	k.types("the delivery the note gave", append([]string{PullDeliverVerb, "--whole", settingsPath}, pair...), 1)
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+settingsPath); strings.TrimSpace(got) != strings.TrimSpace(whole) {
		t.Errorf("the settings in the commit are %s", got)
	}
}

// Where git does not look at modes, the commit has the release's all the same, and a note names each file.
func TestDeliverGivesTheReleasesMode(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const program, made, plain = "new.sh", "made.sh", "was.sh"
	files := k.typedRelease(classifyFiles{"core/scripts/" + made: "made\n", "core/scripts/" + plain: "was\n"}, classifyFiles{"core/scripts/" + program: "new\n"})
	dist := k.r.Dist.dir
	for name, mode := range map[string]os.FileMode{program: 0o755, made: 0o755, plain: 0o644} {
		must(t, os.Chmod(filepath.Join(dist, "core/scripts", name), mode))
	}
	git(t, k.w, dist, "commit", "-qam", "modes")
	const composed, decomposed = "caf\u00e9.sh", "cafe\u0301.sh" // a Mac's git takes the second for the first, so it is staged by its name alone
	blob := strings.TrimSpace(string(k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "hash-object", "-w", "--stdin"}, Stdin: []byte("wide\n")}).Stdout))
	if out := k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "update-index", "-z", "--index-info"}, Stdin: []byte("100755 " + blob + "\tcore/scripts/" + decomposed + "\x00")}); out.Exit != 0 {
		t.Fatalf("%s", out.Stderr)
	}
	git(t, k.w, dist, "commit", "-qm", "a wide name")
	k.th = git(t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(t, err)
	k.at(files, k.b)
	git(t, k.w, k.w.Root, "config", "core.fileMode", "false")
	k.commit()
	pair := []string{k.b, k.th}
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	said := k.types("no origin", append([]string{PullDeliverVerb}, pair...), 1)
	held := string(k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"git", "ls-tree", "-r", "-z", "--name-only", "HEAD"}}).Stdout)
	if got := strings.Contains(said, "NOTE deliver-composed-mode git holds the names of 1 file(s) "); got != strings.Contains(held, composed) || !got && !strings.Contains(held, decomposed) {
		t.Errorf("told of the composed name: %v\n%s", got, said)
	}
	for name, want := range map[string]string{program: "100755", made: "100755", plain: "100644"} {
		at := pullScripts + name
		if got := git(t, k.w, k.w.Root, "ls-tree", "HEAD", "--", at); !strings.HasPrefix(got, want+" ") {
			t.Errorf("the commit holds %s as %q", at, got)
		}
		if got := git(t, k.w, k.w.Root, "ls-files", "-s", "--", at); !strings.HasPrefix(got, want+" ") {
			t.Errorf("the index holds %s as %q", at, got)
		}
		if told := strings.Contains(said, "NOTE deliver-mode-set "+at+":"); told != (want == "100755") {
			t.Errorf("%s: told %v\n%s", at, told, said)
		}
	}
}

// Marks of a conflict that somebody wrote into a file by hand, a link where the release dropped a file, and a merged file that was put back
// are each told of, and hold nothing. What was so before is not.
func TestDeliverTellsOfWhatCameByHand(t *testing.T) {
	basetest.Beside(t)
	const marks, both = "<<<<<<< mine\na\n=======\nb\n>>>>>>> theirs\n", "core/scripts/both.md"
	const at, stays, gone = pullScripts + "both.md", pullScripts + "stays.md", pullScripts + "gone.sh"
	const had = pullScripts + "had.md" // the project took the release's change before the update
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{both: "1\n2\n3\n4\n5\n", "core/scripts/stays.md": "1\n2\n3\n4\n5\n", "core/scripts/had.md": "1\n2\n3\n4\n5\n", "core/scripts/gone.sh": "gone\n"},
		classifyFiles{both: "1\n2\n3\n4\nfive\n", "core/scripts/stays.md": "1\n2\n3\n4\nfive\n", "core/scripts/had.md": "1\n2\n3\n4\nfive\n", "core/scripts/gone.sh": ""}), k.b)
	put(t, k.w.Root, at, "one\n2\n3\n4\n5\n")
	put(t, k.w.Root, stays, "one\n2\n3\n4\n5\n")
	put(t, k.w.Root, had, "one\n2\n3\n4\nfive\n")
	put(t, k.w.Root, "had.md", marks)
	put(t, k.w.Root, "has.md", "text\n")
	k.commit()
	pair := []string{k.b, k.th}
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	put(t, k.w.Root, at, "one\n2\n3\n4\nfive\n")
	put(t, k.w.Root, stays, "one\n2\n3\n4\nfive\n")
	// That one needs no merge, and the finish is told so as its row asks.
	var mark []string
	for _, l := range strings.Split(k.read(filepath.Join(k.w.Root, applyMarkerRel)), "\n") {
		if !strings.HasSuffix(l, "\t"+had) {
			mark = append(mark, l)
		}
	}
	put(t, k.w.Root, applyMarkerRel, strings.Replace(strings.Join(mark, "\n"), "classify-hashes: 3\n", "classify-hashes: 2\n", 1))
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	deliver := append([]string{PullDeliverVerb, "--whole", "had.md", "--whole", "has.md", "--whole", gone, "--whole", at}, pair...)
	put(t, k.w.Root, "had.md", "more\n"+marks)
	put(t, k.w.Root, "has.md", "text\n"+marks)
	put(t, k.w.Root, at, "one\n2\n3\n4\n5\n")
	must(t, os.Symlink("nowhere", filepath.Join(k.w.Root, gone)))
	k.types("recorded", append(append([]string{PullRecordVerb}, pair...), "--", at, gone), 0)
	said := k.types("no origin", deliver, 1)
	for note, want := range map[string]bool{
		"NOTE deliver-conflict-marks has.md: line(s) 2 6 ": true, "NOTE deliver-conflict-marks had.md": false,
		"NOTE deliver-link " + gone + ":": true, "NOTE deliver-as-before " + at + " ": true, "NOTE deliver-as-before " + stays: false, "NOTE deliver-as-before " + had: false} {
		if strings.Contains(said, note) != want {
			t.Errorf("%q: told %v\n%s", note, !want, said)
		}
	}
}

// A finish in the middle of a merge is refused, as the apply is.
func TestFinishInTheMiddle(t *testing.T) {
	basetest.Beside(t)
	k, _, _ := midwayKept.kit(t)
	base.Git(k.w, k.w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "merge", "theirs")
	finish := []string{PullFinishVerb, k.b, k.th}
	stamp := k.read(filepath.Join(k.w.Root, StampRel))
	k.printed("in the middle", k.types("in the middle", finish, 1), finish)
	if k.read(filepath.Join(k.w.Root, StampRel)) != stamp {
		t.Error("it stamped")
	}
	git(t, k.w, k.w.Root, "merge", "--abort")
	k.types("the finish", finish, 0)
}

// Programs of the Go tree whose mode alone is another one are put right by the chmod that is printed, in the delivery and in a finish with no
// mark, whose apply would be refused.
func TestGoTreeModesAreMended(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	pair := []string{k.b, k.th}
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	const file = applyGoTreeRel + "/a.go"
	for _, c := range []struct {
		name, code string
		verb       []string
	}{{"the delivery", "deliver-not-whole", append([]string{PullDeliverVerb}, pair...)}, {"the finish", "finish-go-tree", append([]string{PullFinishVerb}, pair...)}} {
		must(t, os.Chmod(filepath.Join(k.w.Root, file), 0o755))
		row := k.types(c.name, c.verb, 1)
		if c.code == "finish-go-tree" {
			row = rowOf(t, k.rows(row), c.code)
		} else if !strings.Contains(row, "NOTE "+c.code+" "+applyGoTreeRel+" ") {
			t.Fatal(row)
		}
		if strings.Contains(row, "pull apply") {
			t.Errorf("%s names an apply that is refused: %s", c.name, row)
		}
		k.line(c.name, row, "chmod -x "+file, file)
		if info, err := os.Stat(filepath.Join(k.w.Root, file)); err != nil || info.Mode().Perm()&0o111 != 0 {
			t.Errorf("%s: %v %v", c.name, info.Mode(), err)
		}
	}
}

// A series of reverts whose stopped commit the user made by hand is open too, and the line for a series of cherry-picks ends it.
func TestDeliverInASeriesOfReverts(t *testing.T) {
	basetest.Beside(t)
	k, _, _ := midwayKept.kit(t)
	g := func(args ...string) base.Out {
		return base.Git(k.w, k.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.editor=true"}, args...)...)
	}
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	if out := g("revert", "--no-edit", "HEAD~1", "HEAD"); out.Exit == 0 {
		t.Fatal("it went through")
	}
	put(t, k.w.Root, "own.md", "resolved\n")
	for _, step := range [][]string{{"add", "own.md"}, {"rm", "-q", "-f", "--ignore-unmatch", "gone.md"}, {"checkout", "HEAD", "--", midwayPlain}, {"commit", "-q", "--allow-empty", "-m", "by hand"}} {
		if out := g(step...); out.Exit != 0 {
			t.Fatalf("%q: %s%s", step, out.Stdout, out.Stderr)
		}
	}
	if _, err := os.Lstat(filepath.Join(k.gitDir, "REVERT_HEAD")); err == nil {
		t.Fatal("the revert is still open")
	}
	deliver := []string{PullDeliverVerb, k.b, k.th}
	text := k.types("in the series", deliver, 1)
	if !strings.Contains(text, "a "+pullSeries+" is not ended") {
		t.Error(text)
	}
	k.line("in the series", text, "git cherry-pick --quit", "git:sequencer/abort-safety", "git:sequencer/head", "git:sequencer/todo", "git:sequencer/opts")
	k.types("the delivery", deliver, 0)
}

func TestPullAnyStaged(t *testing.T) {
	for xy, want := range map[string]bool{"M ": true, "R ": true, "UU": true, " A": true, " R": true, " C": true, " M": false, " D": false, "??": false} {
		if got := pullAnyStaged([]pullStatusRow{{XY: "??"}, {XY: xy}}); got != want {
			t.Errorf("%q: %v", xy, got)
		}
	}
}

// A name is looked for among those that a volume may take for it, not among all.
func TestApplyAlike(t *testing.T) {
	like := applyAlike(slices.Values([]string{"a/Up.sh", "a/up.sh", "b/other.sh", "caf\u00e9"}))
	for rel, want := range map[string][]string{"a/UP.sh": {"a/Up.sh", "a/up.sh", "caf\u00e9"}, "c": {"caf\u00e9"}, "cafe\u0301": {"a/Up.sh", "a/up.sh", "b/other.sh", "caf\u00e9"}} {
		if got := slices.Sorted(like(rel)); !slices.Equal(got, want) {
			t.Errorf("%q: %q", rel, got)
		}
	}
}
