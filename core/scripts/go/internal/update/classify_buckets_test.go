package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// classifyWholePlaces is the parts of core that hold a file in each state.
var classifyWholePlaces = []string{"core/rules/", "core/skills/ai-dlc/steps/", "core/fixtures/fx/", "core/ci-templates/"}

// classifyWholeStates is the states of each part: every one in the first, or, in the first part alone, only the one of a name
// outside ASCII.
func classifyWholeStates(accented bool) map[string][]string {
	places := classifyWholePlaces
	// Every state in one part of core; in the others the states whose answer depends on the part.
	states := map[string][]string{places[0]: {"absent", "base", "self", "theirs", "edited", "bit", "link-base", "link-self", "link-theirs", "link-none", "dir", "é b"}}
	for _, p := range places[1:] {
		states[p] = []string{"absent", "self"}
	}
	if accented {
		states = map[string][]string{places[0]: {"é b"}}
	}
	return states
}

// classifyWholeCommit commits the release of classifyWhole in the repository of w.
func classifyWholeCommit(t testing.TB, w base.World, accented bool) {
	t.Helper()
	places, states := classifyWholePlaces, classifyWholeStates(accented)
	text := func(name, at string) string { return name + " at " + at + "\n" }
	for i, at := range []string{"base", "self", "theirs"} {
		for _, place := range places {
			for _, s := range states[place] {
				if at != "base" {
					put(t, w.Root, place+"A-"+s+".md", text("A-"+s, at))
				}
				put(t, w.Root, place+"M-"+s+".md", text("M-"+s, at))
				if at == "base" {
					put(t, w.Root, place+"D-"+s+".md", text("D-"+s, at))
					put(t, w.Root, place+"X-"+s+".sh", "bit moves\n")
				}
				if at == "theirs" {
					must(t, os.Remove(filepath.Join(w.Root, place+"D-"+s+".md")))
					must(t, os.Chmod(filepath.Join(w.Root, place+"X-"+s+".sh"), 0o755))
				}
			}
		}
		put(t, w.Root, "core/fixtures/ours/run.sh", at)
		put(t, w.Root, "core/fixtures/ours/.dist-only", "")
		put(t, w.Root, "core/scripts/moved.sh", at)
		put(t, w.Root, "core/scripts/moved-mine.sh", at)
		put(t, w.Root, "core/scripts/plain.sh", at)
		put(t, w.Root, "core/scripts/lib/below.sh", at)
		put(t, w.Root, "core/scripts/still.sh", "never changes")
		gitMade(w, w.Root, "add", "-A")
		classifyCommit(t, w, w.Root, "-qm", fmt.Sprint(i))
	}
}

// classifyWholeAll is the release with every state, which more than one test reads.
var classifyWholeAll = basetest.Prepare(func(m *basetest.Making) error {
	classifyWholeCommit(preparing{}, m.World, false)
	return nil
})

// classifyWhole is a release repository of three commits, the base, the one the project's machinery is at and
// theirs, and a project that holds, for each kind of change and each part of core, one file in every state.
func classifyWhole(t *testing.T, accented bool) (w base.World, r ClassifyRefs, dist string, sited []string) {
	t.Helper()
	var dw base.World
	if accented { // one test alone begins from this release
		dw, _ = basetest.WorldToChange(t, basetest.OnlyThisTest)
		classifyWholeCommit(t, dw, true)
	} else {
		dw, _, _ = classifyWholeAll.Copy(t)
	}
	w, _ = basetest.World(t, basetest.Installed())
	places, states := classifyWholePlaces, classifyWholeStates(accented)
	text := func(name, at string) string { return name + " at " + at + "\n" }
	elsewhere := t.TempDir()
	for _, place := range places {
		for _, kind := range []string{"A", "M", "D"} {
			for _, s := range states[place] {
				name := kind + "-" + s
				at, _ := base.MapToInstalled(place + name + ".md")
				full := filepath.Join(w.Root, at)
				switch s {
				case "absent":
				case "base", "self", "theirs", "edited":
					put(t, w.Root, at, text(name, s))
				case "bit":
					put(t, w.Root, at, text(name, "theirs"))
					must(t, os.Chmod(full, 0o755))
				case "link-none", "link-base", "link-self", "link-theirs":
					must(t, os.MkdirAll(filepath.Dir(full), 0o755))
					to := filepath.Join(elsewhere, strings.ReplaceAll(at, "/", "_"))
					if s != "link-none" {
						put(t, elsewhere, filepath.Base(to), text(name, strings.TrimPrefix(s, "link-")))
					}
					must(t, os.Symlink(to, full))
				case "dir":
					must(t, os.MkdirAll(full, 0o755))
				default:
					put(t, w.Root, at, text(name, "base"))
				}
			}
		}
		for _, s := range []string{"base", "bit", "edited"} {
			if place != places[0] {
				continue
			}
			at, _ := base.MapToInstalled(place + "X-" + s + ".sh")
			put(t, w.Root, at, "bit moves\n")
			if s == "bit" {
				must(t, os.Chmod(filepath.Join(w.Root, at), 0o755))
			}
			if s == "edited" {
				put(t, w.Root, at, "mine\n")
			}
		}
	}
	put(t, w.Root, "scripts/moved.sh", "base")
	put(t, w.Root, "scripts/moved-mine.sh", "mine")
	put(t, w.Root, "scripts/still.sh", "never changes")
	put(t, w.Root, "scripts/lib/below.sh", "mine, and no business of core's")
	put(t, w.Root, "scripts/ai-dlc/plain."+"sh", "self")
	put(t, w.Root, ".claude/fixtures/fx/M-base.md", text("M-base", "base"))
	put(t, w.Root, ".claude/fixtures/fx/M-edited.md", "mine")
	put(t, w.Root, ".claude/fixtures/never/known.md", "mine")
	put(t, w.Root, ".claude/git-hooks/x/y", "mine")
	self := git(t, dw, dw.Root, "rev-parse", "HEAD~1")
	put(t, w.Root, StampRel, "version: 1\ncommit: "+git(t, dw, dw.Root, "rev-parse", "HEAD~2")+"\nskill_version: 2\nskill_commit: "+self+
		"\ninstalled_at: 2030-01-01T00:00:00Z\nupstream: x\n")
	r, err := ClassifyOpen(w, dw.Root, "HEAD~2", "HEAD", w.Root)
	must(t, err)
	return w, r, dw.Root, []string{"core/skills/ai-dlc/steps/A-absent.md"}
}

func classifyPrinted(rows []ClassifyFile) (out []string) {
	for _, f := range rows {
		b := f.Bucket
		if f.Now != "" {
			b += " -> now at " + f.Now
		}
		out = append(out, string(f.Git)+"\t"+f.Core+"\t"+f.Project+"\t"+b)
	}
	return out
}

// Where the Go is stricter than the shell, by kind of change and state of the project's copy. The shell follows
// a link and takes a directory, or a link to nothing, for an absent file.
var classifyStricter = map[string][2]string{
	"A-link-self": {ClassifyUpstreamAdd, ClassifyBothAdded},
	"A-link-none": {ClassifyUpstreamAdd, ClassifyBothAdded},
	"A-dir":       {ClassifyUpstreamAdd, ClassifyBothAdded},
	"M-link-base": {ClassifyUpstreamOnly, ClassifyBothChanged},
	"M-link-self": {ClassifyUpstreamOnly, ClassifyBothChanged},
	"D-link-base": {ClassifyUpstreamDeleted, ClassifyUpstreamDeletedMine},
}

func TestClassifyBucketsAgainstTheShell(t *testing.T) {
	answers := classifyRecorded(t, 2)
	classifyBoth(t, func(t *testing.T, env []string) {
		// Only a name outside ASCII can read otherwise in the other locale, and the shell starts git for each file.
		accented, least, differ := false, 50, len(classifyStricter)
		if strings.Contains(env[0], "UTF-8") {
			accented, least, differ = true, 5, 0
		}
		_, r, dist, _ := classifyWhole(t, accented)
		a := classifyBuckets(r, nil)
		if err := a.Err(); err != nil {
			t.Fatal(err)
		}
		got := classifyPrinted(a.Rows)
		root := r.Proj.Root()
		out := answers.of(t, dist, root).ask(t, env[0], root, "preclassify.sh", dist, r.Base, r.Theirs, root)
		if out.Exit != 0 {
			t.Fatalf("the shell ended %d: %s", out.Exit, out.Stderr)
		}
		want := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
		if len(want) < least || len(want) != len(got) || !strings.Contains(string(out.Stdout), "é b") {
			t.Fatalf("%d rows from the shell, %d from the Go", len(want), len(got))
		}
		used := map[string]bool{}
		for i := range want {
			if want[i] == got[i] {
				continue
			}
			name := strings.TrimSuffix(filepath.Base(strings.Split(want[i], "\t")[1]), ".md")
			d, known := classifyStricter[name]
			if !known || !strings.HasSuffix(want[i], "\t"+d[0]) || strings.TrimSuffix(want[i], d[0])+d[1] != got[i] {
				t.Errorf("shell %q\n   go %q", want[i], got[i])
			}
			used[name] = true
		}
		if len(used) != differ {
			t.Errorf("differences met: %v", used)
		}
	})
}

func TestClassifyUntangleAgainstTheShell(t *testing.T) {
	basetest.Beside(t)
	w, r, dist, _ := classifyWhole(t, false)
	r.Base = r.Theirs
	a := ClassifyUntangle(w, r)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	got := classifyPrinted(a.Rows)
	root := r.Proj.Root()
	out := classifyRecorded(t, 1).of(t, dist, root).ask(t, "LC_ALL=C", root, "preclassify.sh", dist, r.Base, r.Theirs, root, "--untangle")
	want := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if out.Exit != 0 || len(want) < 20 {
		t.Fatalf("the shell ended %d with %d rows: %s", out.Exit, len(want), out.Stderr)
	}
	scripts, tests := 0, 0
	for _, g := range got {
		switch {
		case strings.HasPrefix(g, "U\tcore/scripts/"): // the shell's list names them in a project's form, and finds none
			scripts++
		case strings.HasPrefix(g, "U\tcore/fixtures/"): // the shell lists its own tests by name, and this one is not there
			tests++
		case !slices.Contains(want, g):
			name := strings.TrimSuffix(filepath.Base(strings.Split(g, "\t")[1]), ".md")
			if !slices.Contains([]string{"A-dir", "M-dir", "A-link-none", "M-link-none"}, name) || !strings.HasSuffix(g, ClassifyBothChanged) {
				t.Errorf("the Go alone says %q", g)
			}
		}
	}
	if len(got)-scripts-tests != len(want) || scripts != 5 || tests == 0 {
		t.Errorf("%d rows from the shell, %d from the Go, %d of them scripts, %d tests", len(want), len(got), scripts, tests)
	}
	if slices.ContainsFunc(got, func(g string) bool { return strings.Contains(g, "fixtures/ours/") }) {
		t.Error("a test that does not ship is listed")
	}
}

func TestClassifyTemplatesAgainstTheShell(t *testing.T) {
	basetest.Beside(t)
	from := classifyFiles{"templates/CLAUDE.md.template": "1", "templates/coding-conventions.md.template": "1", "templates/QUICKSTART.md.template": "1", "templates/settings.json.template": "1"}
	w, _, r := classifyPair(t, from, classifyFiles{"templates/CLAUDE.md.template": "2", "templates/QUICKSTART.md.template": "2", "templates/settings.json.template": "2"},
		classifyFiles{"CLAUDE.md": "x", "docs/coding-conventions.md": "x", ".claude/settings.json": "{}"})
	a := ClassifyTemplates(w, r)
	var got []string
	for _, c := range a.Rows {
		got = append(got, "T\t"+c.Template+"\t"+c.Project+"\t"+c.Bucket)
	}
	dist, root := r.Dist.Dir(), r.Proj.Root()
	out := classifyRecorded(t, 1).of(t, dist, root).ask(t, "LC_ALL=C", root, "preclassify.sh", dist, r.Base, r.Theirs, root, "--templates")
	if want := string(out.Stdout); a.Err() != nil || out.Exit != 0 || len(got) != 4 || strings.Join(got, "\n")+"\n" != want {
		t.Errorf("go %q %v\nshell %q %s", got, a.Err(), want, out.Stderr)
	}
}

func TestClassifySitedAndUnplaced(t *testing.T) {
	basetest.Beside(t)
	_, _, r := classifyPair(t, nil, classifyFiles{"core/new-top/x.md": "1", "core/loose.md": "1", "core/rules/s.md": "1", "core/rules/t\tb\nc.md": "1", "docs/x": "1"}, nil)
	a := classifyBuckets(r, []string{"core/rules/s.md"})
	want := []string{"core/loose.md " + ClassifyNotPlaced, "core/new-top/x.md " + ClassifyNotPlaced, "core/rules/s.md " + ClassifyUpstreamAddTokens, "core/rules/t\tb\nc.md " + ClassifyUpstreamAdd}
	var got []string
	for _, f := range a.Rows {
		got = append(got, f.Core+" "+f.Bucket)
	}
	if a.Err() != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v", got, a.Err())
	}
}

// What cannot be read is a refusal beside the rows that could be judged.
func TestClassifyBucketsRefuse(t *testing.T) {
	basetest.Beside(t)
	_, _, r := classifyPair(t, classifyFiles{"core/rules/a.md": "1", "core/rules/b.md": "1"}, classifyFiles{"core/rules/a.md": "2", "core/rules/b.md": "2"},
		classifyFiles{".claude/rules/a.md": "1", ".claude/rules/b.md": "1", ".claude/fixtures/x/f": "1"})
	root := r.Proj.Root()
	if a := classifyBuckets(r, nil); a.Err() != nil || len(a.Rows) != 3 {
		t.Fatalf("control: %+v", a)
	}
	for _, c := range []struct {
		name, path string
		rows       int
	}{{"file", ".claude/rules/a.md", 2}, {"directory above", ".claude/rules", 1}, {"old place", ".claude/fixtures/x", 2}} {
		must(t, os.Chmod(filepath.Join(root, c.path), 0))
		a := classifyBuckets(r, nil)
		must(t, os.Chmod(filepath.Join(root, c.path), 0o755))
		if a.State != ClassifyPartial || a.Err() == nil || len(a.Rows) != c.rows {
			t.Errorf("%s unreadable: %+v", c.name, a)
		}
	}
	put(t, root, StampRel, "version: 1\nskill_commit:\n\x00")
	if a := classifyBuckets(r, nil); a.Err() == nil {
		t.Errorf("a damaged stamp: %+v", a)
	}
	bad := r
	bad.Theirs = strings.Repeat("0", 40)
	for name, a := range map[string]error{"buckets": classifyBuckets(bad, nil).Err(), "untangle": ClassifyUntangle(base.World{}, bad).Err(), "templates": ClassifyTemplates(base.World{}, bad).Err()} {
		if a == nil {
			t.Errorf("%s: a commit that is not there gives no refusal", name)
		}
	}
}

func TestClassifyListsAreTheKeptOnes(t *testing.T) {
	kept := classifyKeptList(t, "core_manifest:")
	for i, s := range kept {
		if s == "core/scripts/ai-dlc/*" {
			kept[i] = "core/scripts/*"
		}
	}
	if len(kept) == 0 || !slices.Equal(slices.Sorted(slices.Values(kept)), slices.Sorted(slices.Values(classifyCore))) {
		t.Errorf("setup-sites.md has %q", kept)
	}
}
