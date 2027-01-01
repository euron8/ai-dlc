package update

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	keptSameAt    = ".claude/fixtures/same/run.sh"
	keptChangedAt = ".claude/fixtures/changed/run.sh"
	keptModeAt    = ".claude/fixtures/mode/run.sh"
)

// The row of a kept copy and the marker are told together: a copy the release did not change, a changed one, a mode alone,
// and a retired use beside an unchanged copy.
func TestKeptFinishPlan(t *testing.T) {
	basetest.Beside(t)
	blob := func(c, mode string) applySide { return applySide{Blob: strings.Repeat(c, 40), Mode: mode} }
	refs := applyForms{Base: "B", Theirs: "T"}
	copyOf := func(theirs applySide, retired ...string) applyFile {
		return applyFile{Core: "core/git-hooks/pre-push", Project: ".claude/git-hooks/pre-push", Bucket: ClassifyOrphanedMine,
			Ours: blob("3", "644"), Base: blob("1", "644"), Theirs: theirs, Retired: retired}
	}
	const merge, idle, used = "merge the release's change into it", "the release did not change it in this pull: it stays, and nothing is to be done",
		"the release did not change it in this pull. The finish asks after it, for it still uses line 3, X"
	for _, c := range []struct {
		name     string
		file     applyFile
		recorded bool
		says     string
		not      string
	}{
		{"unchanged", copyOf(blob("1", "644")), false, idle, merge},
		{"content changed", copyOf(blob("2", "644")), true, merge, idle},
		{"mode only", copyOf(blob("1", "755")), true, merge, idle},
		{"unchanged and it uses a retired name", copyOf(blob("1", "644"), "line 3, X"), true, used, merge},
	} {
		p, err := applyPlanOf(applyFacts{Refs: refs, Files: []applyFile{c.file}})
		must(t, err)
		if len(p.Rows) != 1 || p.Rows[0].Code != applyKeptCode || p.Rows[0].Kind != ApplyWorklist {
			t.Fatalf("%s: %+v", c.name, p.Rows)
		}
		if d := p.Rows[0].Detail; !strings.Contains(d, c.says) || strings.Contains(d, c.not) {
			t.Errorf("%s: %q", c.name, d)
		}
		if got := len(p.Marker.Classify.Files) == 1; got != c.recorded {
			t.Errorf("%s: recorded %+v", c.name, p.Marker.Classify)
		}
	}
}

// A marker with no count line records nothing of the pull, and the row says so; with the line, it records. A line that an
// earlier run carried for an unchanged copy goes.
func TestKeptFinishMarker(t *testing.T) {
	basetest.Beside(t)
	blob := func(c string) applySide { return applySide{Blob: strings.Repeat(c, 40), Mode: "644"} }
	refs := applyForms{Base: "B", Theirs: "T"}
	file := applyFile{Core: "core/git-hooks/pre-push", Project: ".claude/git-hooks/pre-push", Bucket: ClassifyOrphanedMine,
		Ours: blob("3"), Base: blob("1"), Theirs: blob("2")}
	unchanged := file
	unchanged.Theirs = file.Base
	usedSame := unchanged
	usedSame.Retired = []string{"line 3, X"}
	was := applyMarkerFile{Blob: blob("9").Blob, Mode: "644", Path: file.Project}
	const older = "An older engine wrote " + applyMarkerRel + ", so the finish does not check this file"
	for _, c := range []struct {
		name  string
		file  applyFile
		kept  applyMarkerSet
		files []applyMarkerFile
		says  string
		older bool
	}{
		{"no count line", file, applyMarkerSet{State: applyMarkerUnrecorded}, nil, "merge the release's change into it by hand, its mode too", true},
		{"no count line, unchanged with a retired name", usedSame, applyMarkerSet{State: applyMarkerUnrecorded}, nil,
			"the release did not change it in this pull, and it still uses line 3, X", true},
		{"no count line, unchanged", unchanged, applyMarkerSet{State: applyMarkerUnrecorded}, nil, "nothing is to be done", false},
		{"the count line", file, applyMarkerSet{State: applyMarkerRecorded}, []applyMarkerFile{{Blob: file.Ours.Blob, Mode: "644", Path: file.Project}},
			"take its `classify:` line out", false},
		{"a second run keeps the line of a changed copy", file, applyMarkerSet{applyMarkerRecorded, []applyMarkerFile{was}}, []applyMarkerFile{was},
			"take its `classify:` line out", false},
		{"a second run drops the line of an unchanged copy", unchanged, applyMarkerSet{applyMarkerRecorded, []applyMarkerFile{was}}, nil,
			"nothing is to be done", false},
	} {
		p, err := applyPlanOf(applyFacts{Refs: refs, Files: []applyFile{c.file}, Same: true,
			Kept: applyMarker{Classify: c.kept, Template: applyMarkerSet{State: applyMarkerRecorded}, Filled: applyMarkerSet{State: applyMarkerRecorded}}})
		must(t, err)
		d := p.Rows[0].Detail
		if !strings.Contains(d, c.says) || strings.Contains(d, older) != c.older || c.older && (strings.Contains(d, "classify") || strings.Contains(d, "number on")) {
			t.Errorf("%s: %q", c.name, d)
		}
		if !slices.Equal(p.Marker.Classify.Files, c.files) || p.Marker.Classify.State != c.kept.State {
			t.Errorf("%s: the marker holds %+v", c.name, p.Marker.Classify)
		}
	}
}

// keptProgram is the installed path of a program that a release replaced and the kit's releases do not ship.
func keptProgram(t *testing.T) string {
	t.Helper()
	for _, r := range base.ReplacedAll() {
		if strings.HasPrefix(r.Old, "core/skills/ai-dlc-update/") {
			at, ok := base.MapToInstalled(r.Old)
			if ok {
				return at
			}
		}
	}
	t.Fatal("no replaced program")
	return ""
}

var keptCopied struct {
	sync.Mutex
	*newerCopy
	a, b string
}

// keptKit is a test's own copy of what makeKeptKit made, once for the process.
func keptKit(t *testing.T) (k *newerKit, a, b string) {
	t.Helper()
	keptCopied.Lock()
	defer keptCopied.Unlock()
	if keptCopied.newerCopy == nil {
		m, a, b := makeKeptKit(t)
		keptCopied.a, keptCopied.b = a, b
		keptCopied.newerCopy = &newerCopy{m.r.Dist.dir, m.w.Root, kitFiles(t, m.r.Dist.dir), kitFiles(t, m.w.Root), m.b, m.th, m.drops, m.side, m.from, m.now}
	}
	c := keptCopied.newerCopy
	dw, _ := basetest.WorldToChange(t, basetest.OtherChange("some of these tests commit in the release's clone, and all of them lay theirs by this one call"))
	kitLay(t, dw.Root, c.release)
	return c.project(t, dw.Root, c.own), keptCopied.a, keptCopied.b
}

// makeKeptKit is the newer kit with two releases more, a and b, over a project at a. Between a and b the tests "changed",
// "cl" and "ign" change in text, "mode" in mode and "gone" and "late" are deleted; "same", "used", "rev", "mo" and "lk"
// do not change.
func makeKeptKit(t *testing.T) (k *newerKit, a, b string) {
	t.Helper()
	k = newNewerKit(t)
	dir := k.r.Dist.dir
	git(t, k.w, dir, "checkout", "-q", "-b", "kept", k.th)
	names := []string{"same", "used", "rev", "mo", "lk", "changed", "cl", "ign", "mode", "gone", "late"}
	files := maps.Clone(k.now)
	for _, n := range names {
		files["core/fixtures/"+n+"/run.sh"] = "a\n"
		put(t, dir, "core/fixtures/"+n+"/run.sh", "a\n")
	}
	git(t, k.w, dir, "add", "-A")
	git(t, k.w, dir, "commit", "-qm", "a")
	a = git(t, k.w, dir, "rev-parse", "HEAD")
	for _, n := range []string{"changed", "cl", "ign"} {
		put(t, dir, "core/fixtures/"+n+"/run.sh", "b\n")
	}
	must(t, os.Chmod(filepath.Join(dir, "core/fixtures/mode/run.sh"), 0o755))
	must(t, os.Remove(filepath.Join(dir, "core/fixtures/gone/run.sh")))
	must(t, os.Remove(filepath.Join(dir, "core/fixtures/late/run.sh")))
	put(t, dir, "VERSION", "1.2.0\n")
	git(t, k.w, dir, "add", "-A")
	git(t, k.w, dir, "commit", "-qam", "b")
	b = git(t, k.w, dir, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir, Refs: []string{b}})
	must(t, err)
	k.at(files, a)
	return k, a, b
}

// keptRowOf is the detail of the one row of a code about a subject, "" where there is none.
func keptRowOf(rows, code, subject string) string {
	for _, l := range strings.Split(rows, "\n") {
		if f := strings.SplitN(l, "\t", 4); len(f) == 4 && f[1] == code && f[2] == subject {
			return f[3]
		}
	}
	return ""
}

// The apply and the finish of a pull, over copies at an older place of tests.
func TestKeptFinishPull(t *testing.T) {
	marker := func(k *newerKit) (out []string) {
		m, there, err := applyMarkerRead(k.w)
		must(k.t, err)
		if !there {
			k.t.Fatal("no marker")
		}
		for _, f := range m.Classify.Files {
			out = append(out, f.Path)
		}
		slices.Sort(out)
		return out
	}
	t.Run("each kind", func(t *testing.T) {
		basetest.Beside(t)
		k, a, b := keptKit(t)
		program := keptProgram(t)
		const usedAt, revAt = ".claude/fixtures/used/run.sh", ".claude/fixtures/rev/run.sh"
		for _, at := range []string{keptSameAt, keptChangedAt, keptModeAt, revAt} {
			put(t, k.w.Root, at, "mine\n")
		}
		put(t, k.w.Root, usedAt, "sh "+program+"\n")
		put(t, k.w.Root, "tests/fixtures/rev/run.sh", "sh "+program+"\n")
		k.commit()
		k.github()
		rows := k.rows(k.types("the apply", []string{PullApplyVerb, a, b}, 0))
		if got, want := marker(k), []string{keptChangedAt, keptModeAt, usedAt}; !slices.Equal(got, want) {
			t.Errorf("recorded %q, want %q\n%s", got, want, rows)
		}
		for core, want := range map[string]string{"same": "nothing is to be done", "rev": "nothing is to be done", "changed": "merge the release's change into it",
			"mode": "merge the release's change into it", "used": "it still uses line 1, "} {
			if d := keptRowOf(rows, applyKeptCode, "core/fixtures/"+core+"/run.sh"); !strings.Contains(d, want) {
				t.Errorf("%s: %q does not hold %q\n%s", core, d, want, rows)
			}
		}
		finish := []string{PullFinishVerb, a, b}
		// What names the retired program says how it is run now; the commands of the way on stand behind it.
		wayOn := func(detail string) string {
			_, after, found := strings.Cut(detail, "names none of these")
			if !found {
				t.Fatalf("no way on: %q", detail)
			}
			return after
		}
		k.printed("the apply row of the used copy", wayOn(keptRowOf(rows, applyKeptCode, "core/fixtures/used/run.sh")), finish, finish)
		rows = k.rows(k.types("the finish", finish, 1))
		k.printed("the finish row of the used copy", wayOn(keptRowOf(rows, "finish-classify-unmerged", usedAt)), finish, finish)
		for at, want := range map[string]string{keptChangedAt: "merge the release's change into it", keptModeAt: "merge the release's change into it",
			usedAt: "there is nothing to merge", keptSameAt: "", revAt: ""} {
			d := keptRowOf(rows, "finish-classify-unmerged", at)
			if (want == "") != (d == "") || !strings.Contains(d, want) {
				t.Errorf("%s: %q, want %q\n%s", at, d, want, rows)
			}
		}
		// The other callers ask the installed place, as before.
		refs := ClassifyRefs{Dist: k.r.Dist, Proj: k.r.Proj, Base: a, Theirs: b}
		if in := ClassifyRetiredNamesIn(k.w, refs, "core/fixtures/rev/run.sh"); in.Err() != nil || len(in.Rows) != 1 || in.Rows[0].Path != "tests/fixtures/rev/run.sh" {
			t.Errorf("the installed place: %+v", in)
		}
		if at := classifyRetiredNamesAt(k.w, refs, "core/fixtures/rev/run.sh", revAt); at.Err() != nil || len(at.Rows) != 0 {
			t.Errorf("the old place: %+v", at)
		}
	})
	t.Run("an older marker line for an unchanged copy", func(t *testing.T) {
		basetest.Beside(t)
		k, a, b := keptKit(t)
		put(t, k.w.Root, keptSameAt, "mine\n")
		k.commit()
		k.github()
		k.types("the apply", []string{PullApplyVerb, a, b}, 0)
		line := applyMarkerFile{Blob: git(t, k.w, k.w.Root, "hash-object", "--", keptSameAt), Mode: "644", Path: keptSameAt}
		write := func() {
			m, _, err := applyMarkerRead(k.w)
			must(t, err)
			m.Classify.Files = append(m.Classify.Files, line)
			must(t, applyMarkerWrite(k.w, m))
		}
		write()
		k.types("the apply again", []string{PullApplyVerb, a, b}, 0)
		if got := marker(k); len(got) != 0 {
			t.Errorf("the second apply holds %q", got)
		}
		write()
		k.types("the finish", []string{PullFinishVerb, a, b}, 0)
	})
}

// What the delivery says of kept copies, and that the commands it prints carry one.
func TestKeptFinishDeliver(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	const (
		dirty, merged, ignored = keptSameAt, keptChangedAt, ".claude/fixtures/ign/run.sh"
		modeOnly, link, clean  = ".claude/fixtures/mo/run.sh", ".claude/fixtures/lk/run.sh", ".claude/fixtures/cl/run.sh"
		unknown                = ".claude/fixtures/uu/run.sh"
		gone                   = "tests/fixtures/gone/run.sh"
		late                   = "tests/fixtures/late/run.sh"
	)
	for _, at := range []string{dirty, merged, modeOnly, clean, late} {
		put(t, k.w.Root, at, "mine\n")
	}
	must(t, os.MkdirAll(filepath.Dir(filepath.Join(k.w.Root, link)), 0o755))
	must(t, os.Symlink("../same/run.sh", filepath.Join(k.w.Root, link)))
	put(t, k.w.Root, ".gitignore", ".claude/fixtures/ign/\n")
	k.commit()
	put(t, k.w.Root, dirty, "mine\nuncommitted\n")
	put(t, k.w.Root, merged, "mine\nuncommitted\n")
	put(t, k.w.Root, ignored, "mine\n")
	put(t, k.w.Root, unknown, "mine\n")
	put(t, k.w.Root, gone, "mine\n")
	must(t, os.Chmod(filepath.Join(k.w.Root, modeOnly), 0o755))
	k.github()
	// The report is written for the operator to approve, and only then is one copy first edited.
	k.types("the dry run", []string{PullDryRunVerb, a, b}, 0)
	put(t, k.w.Root, late, "mine\nedited after the report\n")
	k.types("the apply", []string{PullApplyVerb, a, b}, 0)
	for _, at := range []string{merged, ignored, clean} {
		put(t, k.w.Root, at, "mine\nmerged b\n")
	}
	k.types("the finish", []string{PullFinishVerb, a, b}, 0)
	out := k.types("the delivery", []string{PullDeliverVerb, a, b}, 0)
	message := git(t, k.w, k.w.Root, "show", "-s", "--format=%B", "HEAD")
	note := func(text, at string) string {
		for _, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(l, "NOTE deliver-kept-uncommitted "+at+" ") {
				return l
			}
		}
		return ""
	}
	again := func(at string) string {
		return pullDeliverAgain(pullPair{dist: k.r.Dist.dir, from: a, theirs: b}, nil, at)
	}
	for _, at := range []string{dirty, merged, modeOnly, ignored, gone, late} {
		for where, text := range map[string]string{"stdout": out, "the commit message": message} {
			l := note(text, at)
			if !strings.Contains(l, "`git --literal-pathspecs add -f -- "+nextQuote(at)+"`") || !strings.Contains(l, again(at)) {
				t.Errorf("%s in %s: %q, want the add and %s", at, where, l, again(at))
			}
			// Only a copy whose core file the release changed has a merge of the release's that is not asked for again.
			if got, want := strings.Contains(l, "merge of this release"), at == merged || at == ignored; got != want {
				t.Errorf("%s in %s: the merge sentence is %v: %q", at, where, got, l)
			}
		}
	}
	for _, at := range []string{link, clean, unknown} {
		if l := note(out, at); l != "" {
			t.Errorf("%s: %q", at, l)
		}
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+clean); got != "mine\nmerged b" {
		t.Errorf("the commit holds %q for the clean copy", got)
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+merged); got != "mine" {
		t.Errorf("the commit holds %q for the merged dirty copy", got)
	}
	// The two printed commands, typed as they stand, for every copy that has them.
	p := typedProject{t: t, w: k.w}
	for _, at := range []string{dirty, ignored, merged, gone, modeOnly, late} {
		spans := strings.Split(note(out, at), "`")
		if len(spans) < 5 {
			t.Fatalf("%s: no two commands: %q", at, note(out, at))
		}
		if got := p.line(spans[1], "index:"+at); got.Err != nil || got.Exit != 0 {
			t.Fatalf("`%s`: exit %d %s", spans[1], got.Exit, got.Stderr)
		}
		words, said := p.received(spans[3])
		if said != "" || len(words) < 2 {
			t.Fatalf("`%s`: %q %s", spans[3], words, said)
		}
		k.types("the printed deliver", append([]string{words[0] + " " + words[1]}, words[2:]...), 0)
	}
	for at, want := range map[string]string{dirty: "mine\nuncommitted", ignored: "mine\nmerged b", merged: "mine\nmerged b",
		gone: "mine", modeOnly: "mine", late: "mine\nedited after the report"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+at); got != want {
			t.Errorf("%s: the commit holds %q, want %q", at, got, want)
		}
	}
}

// The report prints no line of a kept copy that no commit holds, and prints a committed one's as before.
func TestKeptFinishReport(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	const committed, uncommitted, ignored = keptChangedAt, ".claude/fixtures/cl/run.sh", ".claude/fixtures/ign/run.sh"
	put(t, k.w.Root, committed, "line of the commit\n")
	put(t, k.w.Root, uncommitted, "line of the commit too\n")
	put(t, k.w.Root, ".gitignore", ".claude/fixtures/ign/\n")
	k.commit()
	render := func() string {
		got, err := ReportRender(k.w, ReportRefs{Dist: k.r.Dist.dir, Base: a, Theirs: b})
		must(t, err)
		return got.Text
	}
	if got := render(); !strings.Contains(got, "line of the commit too") {
		t.Fatalf("the committed copy is not printed:\n%s", got)
	}
	put(t, k.w.Root, uncommitted, "secret uncommitted\n")
	put(t, k.w.Root, ignored, "secret ignored\n")
	got := render()
	for _, want := range []string{"line of the commit\n", "ONLY IN OURS: 1 line(s), not shown", "diff <(git -C "} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not printed:\n%s", want, got)
		}
	}
	if strings.Contains(got, "secret") || strings.Count(got, "line(s), not shown") != 2 {
		t.Errorf("a line that no commit holds is printed, or not both copies are counted:\n%s", got)
	}
	// No id of bytes that no commit holds: the report's text reaches the pull request's body.
	id := regexp.MustCompile(`[0-9a-f]{40}`) // 40 of a longer run too, so a 64-hex id is found
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "not shown") && id.MatchString(line) {
			t.Errorf("an id beside an unprinted copy: %q", line)
		}
	}
	for _, at := range []string{uncommitted, ignored} {
		if own := git(t, k.w, k.w.Root, "hash-object", "--", at); !id.MatchString(own) || strings.Contains(got, own) {
			t.Errorf("%s: its id %q is in the report:\n%s", at, own, got)
		}
	}
}

// A finish that is withheld for a copy puts its path among those the delivery takes. The commit takes nothing of one
// that is then kept as it is, and a part of one that the change is then merged into beside an uncommitted edit.
func TestKeptFinishDeliverWithheld(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	const asIs, merged = keptChangedAt, ".claude/fixtures/cl/run.sh"
	const gone, forced = ".claude/fixtures/mode/run.sh", ".claude/fixtures/mo/run.sh"
	const kept = ".claude/fixtures/ign/run.sh" // its edit the operator commits during the pull, before the merge
	for _, at := range []string{asIs, merged, gone, kept} {
		put(t, k.w.Root, at, "one\n\n\n\n\nmine\n")
	}
	k.commit()
	put(t, k.w.Root, asIs, "one\n\n\n\n\nmine, uncommitted\n")
	put(t, k.w.Root, merged, "one\n\n\n\n\nmine, uncommitted\n")
	put(t, k.w.Root, kept, "one\n\n\n\n\nmine, uncommitted\n")
	git(t, k.w, k.w.Root, "rm", "-q", "--cached", "--", gone)
	put(t, k.w.Root, ".gitignore", ".claude/fixtures/mode/\n.claude/fixtures/mo/\n")
	put(t, k.w.Root, forced, "ignored, then added\n")
	k.github()
	k.types("the apply", []string{PullApplyVerb, a, b}, 0)
	git(t, k.w, k.w.Root, "add", "-f", "--", forced)
	k.types("the finish that is withheld", []string{PullFinishVerb, a, b}, 1)
	git(t, k.w, k.w.Root, "commit", "-qm", "the operator's edit", "--", kept)
	put(t, k.w.Root, kept, "one, merged b\n\n\n\n\nmine, uncommitted\n")
	// Two are kept as they are, which takes their lines out of the marker; the release's change goes into the other.
	m, _, err := applyMarkerRead(k.w)
	must(t, err)
	m.Classify.Files = slices.DeleteFunc(m.Classify.Files, func(f applyMarkerFile) bool { return f.Path == asIs || f.Path == gone })
	must(t, applyMarkerWrite(k.w, m))
	put(t, k.w.Root, merged, "one, merged b\n\n\n\n\nmine, uncommitted\n")
	k.types("the finish", []string{PullFinishVerb, a, b}, 0)
	// The copy that is removed from the index is named without the add the note prints: naming it commits no removal.
	out := k.types("the delivery", []string{PullDeliverVerb, "--whole", gone, a, b}, 0)
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+gone); got != "one\n\n\n\n\nmine" || strings.Contains(out, "NOTE deliver-dirty-whole "+gone+" ") {
		t.Errorf("a removed copy that is named: the commit holds %q\n%s", got, out)
	}
	for at, want := range map[string]string{forced: "ignored, then added", kept: "one, merged b\n\n\n\n\nmine, uncommitted"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+at); got != want || strings.Contains(out, "NOTE deliver-kept-uncommitted "+at+" ") {
			t.Errorf("%s: the commit holds %q, want %q and no note\n%s", at, got, want, out)
		}
	}
	note := func(at string) string {
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "NOTE deliver-kept-uncommitted "+at+" ") {
				return l
			}
		}
		return ""
	}
	for at, want := range map[string]string{asIs: "which is uncommitted, or ignored", merged: "commits in part", gone: "which is uncommitted, or ignored"} {
		if !strings.Contains(note(at), want) {
			t.Errorf("%s: %q does not hold %q\n%s", at, note(at), want, out)
		}
	}
	for at, want := range map[string]string{asIs: "one\n\n\n\n\nmine", merged: "one, merged b\n\n\n\n\nmine"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+at); got != want {
			t.Errorf("%s: the commit holds %q, want %q", at, got, want)
		}
	}
	if got := git(t, k.w, k.w.Root, "status", "--porcelain", "--", asIs); got != " M "+asIs {
		t.Errorf("the copy kept as it is reads %q", got)
	}
	// The two printed commands, typed as they stand.
	p := typedProject{t: t, w: k.w}
	for _, at := range []string{asIs, merged, gone} {
		spans := strings.Split(note(at), "`")
		if len(spans) < 5 {
			t.Fatalf("%s: no two commands: %q", at, note(at))
		}
		if got := p.line(spans[1], "index:"+at); got.Err != nil || got.Exit != 0 {
			t.Fatalf("`%s`: exit %d %s", spans[1], got.Exit, got.Stderr)
		}
		words, said := p.received(spans[3])
		if said != "" || len(words) < 2 {
			t.Fatalf("`%s`: %q %s", spans[3], words, said)
		}
		k.types("the printed deliver", append([]string{words[0] + " " + words[1]}, words[2:]...), 0)
	}
	for at, want := range map[string]string{asIs: "one\n\n\n\n\nmine, uncommitted", merged: "one, merged b\n\n\n\n\nmine, uncommitted", gone: "one\n\n\n\n\nmine"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+at); got != want {
			t.Errorf("%s: the commit holds %q after its commands, want %q", at, got, want)
		}
	}
}

// A copy whose directory the project's commit spells in another case is that file: a clean one is not told of, and a
// changed one is named as git names it.
func TestKeptFinishNames(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const stored, asked = ".claude/Keptcase/run.sh", ".claude/keptcase/run.sh"
	put(t, k.w.Root, stored, "mine\n")
	k.commit()
	proj, _, err := pullProject(k.w)
	must(t, err)
	if _, there, err := proj.Lstat(asked); err != nil || !there {
		t.Skipf("a name opens by its stored name alone here: %v", err)
	}
	d := &pullDelivery{pullRun: &pullRun{W: k.w, Proj: proj}, copies: []applyTakenCopy{{Path: asked}}}
	notes, err := d.keptNotes(pullGathered{}, pullMerged{})
	must(t, err)
	held, err := reportHeld(proj, asked)
	must(t, err)
	if len(notes) != 0 || !held {
		t.Errorf("a clean committed copy: held %v, notes %q", held, notes)
	}
	put(t, k.w.Root, stored, "mine, changed\n")
	notes, err = d.keptNotes(pullGathered{Now: []pullStatusRow{{Path: stored}}}, pullMerged{})
	must(t, err)
	held, err = reportHeld(proj, asked)
	must(t, err)
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "NOTE deliver-kept-uncommitted "+stored+" ") || held {
		t.Errorf("a changed copy: held %v, notes %q", held, notes)
	}
}

// Rendering reads the report that stands, so one that cannot be read ends both verbs with exit 2.
func TestKeptFinishReportUnreadable(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	args := []string{"--dist", k.r.Dist.dir, a, b}
	w := k.w
	run := func(form func(base.World, []string) base.Result, lead ...string) (int, string) {
		var out, said strings.Builder
		w.Stdout, w.Stderr = &out, &said
		return form(w, append(lead, args...)).Exit, said.String()
	}
	other := filepath.Join(w.Root, "other.md")
	got, err := ReportRender(w, ReportRefs{Dist: k.r.Dist.dir, Base: a, Theirs: b})
	must(t, err)
	put(t, w.Root, "other.md", got.Text)
	// The kit's releases have no hook check, so a render of them exits 2 of itself: what tells is the report's own line.
	const unread = "is not a plain file"
	if exit, said := run(reportVerifyVerb, other); exit != 0 || strings.Contains(said, unread) {
		t.Errorf("verify with no report standing: exit %d %s", exit, said)
	}
	if _, said := run(reportRenderVerb); strings.Contains(said, unread) {
		t.Errorf("render with no report standing: %s", said)
	}
	must(t, os.MkdirAll(filepath.Join(w.Root, ReportRel), 0o755))
	for name, call := range map[string]func() (int, string){
		"render": func() (int, string) { return run(reportRenderVerb) },
		"verify": func() (int, string) { return run(reportVerifyVerb, other) },
	} {
		if exit, said := call(); exit != 2 || !strings.Contains(said, unread) {
			t.Errorf("%s with a directory at the report: exit %d %s", name, exit, said)
		}
	}
}

// A copy left unprinted stays unprinted once it is committed, so the report that was approved still verifies. A copy at an
// old place is asked what it uses where it stands, and a file at the release's place is asked as before.
func TestKeptFinishReportStands(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	program := keptProgram(t)
	const oldUses, oldPlain, current = keptChangedAt, ".claude/fixtures/cl/run.sh", "tests/fixtures/cl/run.sh"
	put(t, k.w.Root, oldUses, "sh "+program+"\n")
	put(t, k.w.Root, oldPlain, "mine\n")
	put(t, k.w.Root, current, "sh "+program+"\n")
	k.commit()
	put(t, k.w.Root, oldPlain, "secret uncommitted\n")
	refs := ReportRefs{Dist: k.r.Dist.dir, Base: a, Theirs: b}
	got, err := ReportRender(k.w, refs)
	must(t, err)
	block := func(text, at string) string {
		_, rest, found := strings.Cut(text, "OURS   "+at+" (")
		if !found {
			t.Fatalf("no block of %s:\n%s", at, text)
		}
		rest, _, _ = strings.Cut(rest, "\n\n")
		return rest
	}
	const uses = "OURS still references what THEIRS eliminated"
	for at, want := range map[string]bool{oldUses: true, oldPlain: false, current: true} {
		if is := strings.Contains(block(got.Text, at), uses); is != want {
			t.Errorf("%s: a use is listed: %v\n%s", at, is, block(got.Text, at))
		}
	}
	put(t, k.w.Root, ReportRel, got.Text)
	git(t, k.w, k.w.Root, "add", "--", oldPlain)
	git(t, k.w, k.w.Root, "commit", "-qm", "the copy", "--", oldPlain)
	v, err := ReportVerify(k.w, refs, ReportVerifyOptions{Report: filepath.Join(k.w.Root, ReportRel), ForApply: true})
	must(t, err)
	if v.Outcome != ReportCurrent {
		t.Errorf("the report reads %v once the copy is committed: %s", v.Outcome, v.Cause)
	}
	// Within the pull the committed copy stays unprinted, changed or not, and the count of its lines still moves.
	for _, c := range []struct{ content, count string }{
		{"secret uncommitted\n", "1"},
		{"secret again\n", "1"},
		{"secret uncommitted\nsecret more\n", "2"},
	} {
		put(t, k.w.Root, oldPlain, c.content)
		git(t, k.w, k.w.Root, "commit", "--allow-empty", "-qm", "the copy again", "--", oldPlain)
		again, err := ReportRender(k.w, refs)
		must(t, err)
		if want := "ONLY IN OURS: " + c.count + " line(s), not shown"; !strings.Contains(block(again.Text, oldPlain), want) ||
			strings.Contains(again.Text, "secret") {
			t.Errorf("%q committed under this pull's report, want %q and no line of it:\n%s", c.content, want, again.Text)
		}
	}
	// The same bytes, committed, under a report of another pull: they print.
	put(t, k.w.Root, ReportRel, strings.Replace(got.Text, "_base_ `"+a+"`", "_base_ `"+k.th+"`", 1))
	other, err := ReportRender(k.w, refs)
	must(t, err)
	if !strings.Contains(other.Text, "secret uncommitted") || strings.Contains(other.Text, "not shown") {
		t.Errorf("another pull's report keeps a committed line unprinted:\n%s", other.Text)
	}
}

// A commit of the project that cannot be read is a line of its own for a copy that the status does not list.
func TestKeptFinishUnread(t *testing.T) {
	basetest.Beside(t)
	k := newPullKit(t)
	put(t, k.w.Root, keptSameAt, "mine\n")
	w := k.w
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "ls-tree") {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	proj, _, err := pullProject(w)
	must(t, err)
	d := &pullDelivery{pullRun: &pullRun{W: w, Proj: proj}, copies: []applyTakenCopy{{Path: keptSameAt}}}
	notes, err := d.keptNotes(pullGathered{}, pullMerged{})
	must(t, err)
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "NOTE deliver-kept-uncommitted "+keptSameAt+" whether a commit holds this file of yours could not be told") {
		t.Errorf("%q", notes)
	}
}

// A git that cannot say what the commit holds ends the render: the report never says of that copy that no commit held it.
// A branch with no commit yet is an answer, and holds nothing.
func TestKeptFinishReportUnheld(t *testing.T) {
	basetest.Beside(t)
	k, a, b := keptKit(t)
	const at = ".claude/fixtures/cl/run.sh"
	put(t, k.w.Root, at, "mine\n")
	k.commit()
	refs := ReportRefs{Dist: k.r.Dist.dir, Base: a, Theirs: b}
	got, err := ReportRender(k.w, refs)
	must(t, err)
	if !strings.Contains(got.Text, "OURS   "+at+" (") || strings.Contains(got.Text, reportUnheldWords) {
		t.Fatalf("a committed copy renders:\n%s", got.Text)
	}
	w := k.w
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "ls-tree") && slices.Contains(c.Argv, "HEAD") && slices.Contains(c.Argv, at) {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	var out, said strings.Builder
	w.Stdout, w.Stderr = &out, &said
	const untold = "whether the project's commit holds " + at + " could not be told"
	if exit := reportRenderVerb(w, []string{"--dist", k.r.Dist.dir, a, b}).Exit; exit != 2 || !strings.Contains(said.String(), untold) ||
		strings.Contains(out.String(), reportUnheldWords) {
		t.Errorf("render: exit %d %s\n%s", exit, said.String(), out.String())
	}
	put(t, k.w.Root, ReportRel, got.Text)
	if _, err := ReportVerify(w, refs, ReportVerifyOptions{Report: filepath.Join(w.Root, ReportRel), ForApply: true}); err == nil ||
		!strings.Contains(err.Error(), untold) {
		t.Errorf("verify: %v", err)
	}
	proj, _, err := pullProject(k.w)
	must(t, err)
	// A copy that went while the render ran: that no commit holds it is not established.
	if held, err := reportHeld(proj, at+".gone"); held || err == nil {
		t.Errorf("a copy that is not there: held %v, %v", held, err)
	}
	// A branch whose file git cannot read is not a branch with no commit.
	ref, tip := git(t, k.w, k.w.Root, "symbolic-ref", "HEAD"), git(t, k.w, k.w.Root, "rev-parse", "HEAD")
	put(t, k.w.Root, ".git/"+ref, "garbage\n")
	if held, err := reportHeld(proj, at); held || err == nil || !strings.Contains(err.Error(), untold) {
		t.Errorf("a damaged branch: held %v, %v", held, err)
	}
	put(t, k.w.Root, ".git/"+ref, tip+"\n")
	git(t, k.w, k.w.Root, "checkout", "-q", "--orphan", "unborn")
	if held, err := reportHeld(proj, at); held || err != nil {
		t.Errorf("a branch with no commit: held %v, %v", held, err)
	}
	// The same branch where git does not say that it has no ref.
	w = k.w
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "show-ref") {
			return base.Out{Exit: 1}
		}
		return run(c)
	}
	unsaid, _, err := pullProject(w)
	must(t, err)
	if held, err := reportHeld(unsaid, at); held || err == nil || !strings.Contains(err.Error(), untold) {
		t.Errorf("a ref that git cannot tell of: held %v, %v", held, err)
	}
}
