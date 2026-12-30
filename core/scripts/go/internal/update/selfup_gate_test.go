package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const selfupTool = "core/skills/ai-dlc-update/reconcile/tool.txt"

// selfupWorld is a release repository and a project at its first release.
type selfupWorld struct {
	*selfupRepo             // the project
	dist        *selfupRepo // the releases
	ask         selfupAsk
	safe        map[string]IncomingVerdict // by release; IncomingOK for one not named
	v           []string                   // the releases' commits
}

func selfupAnchorText(ids ...string) string {
	text := "# gates\n"
	for _, id := range ids {
		text += "<!-- CHECK_LOADED: " + id + " -->\n"
	}
	return text
}

// selfupHeld is what a prepared world knows of itself beside its files.
type selfupHeld struct {
	v                       []string
	head, on, release, line string
}

// The two prepared worlds: at release 1.0.0 with one tool file at "one", in both repositories; and the same with a release 1.1.0 that has it at "two".
var (
	selfupFirstHeld, selfupNextHeld selfupHeld

	selfupFirstMade = selfupPrepared(&selfupFirstHeld, func(*selfupWorld) {})
	selfupNextMade  = selfupPrepared(&selfupNextHeld, func(x *selfupWorld) { x.release("1.1.0", map[string]string{selfupTool: "two\n"}) })
)

// selfupPrepared is a world made once in this process, the project and, in the place "releases", the releases.
func selfupPrepared(h *selfupHeld, more func(*selfupWorld)) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		releases := m.World
		releases.Root = m.Place("releases")
		t := preparing{}
		mine, dist := selfupRepoOver(t, m.World, m.Control), selfupRepoOver(t, releases, m.Control)
		mine.git("init", "-q", "-b", "main", releases.Root)
		x := selfupWorldFill(mine, dist)
		more(x)
		*h = selfupHeld{slices.Clone(x.v), x.head, x.on, x.dist.head, x.dist.on}
		return nil
	}, basetest.Installed())
}

// selfupWorldCopy is a copy of the world with release 1.1.0, for a test in which git changes neither repository.
func selfupWorldCopy(t *testing.T) *selfupWorld {
	t.Helper()
	w, c, places := selfupNextMade.Copy(t)
	return selfupWorldOver(t, w, c, places, &selfupNextHeld)
}

// selfupWorldToChange is a copy of a prepared world for a test that then adds releases with git.
func selfupWorldToChange(t *testing.T, made *basetest.Prepared, h *selfupHeld, why basetest.WhyChange) *selfupWorld {
	t.Helper()
	w, c, places := made.CopyToChange(t, why)
	return selfupWorldOver(t, w, c, places, h)
}

func selfupWorldOver(t *testing.T, w base.World, c *basetest.Control, places basetest.Places, h *selfupHeld) *selfupWorld {
	releases := w
	releases.Root = places["releases"]
	mine, dist := selfupRepoOver(t, w, c), selfupRepoOver(t, releases, c)
	mine.head, mine.on, dist.head, dist.on = h.head, h.on, h.release, h.line
	return selfupWorldOn(mine, dist, slices.Clone(h.v))
}

func selfupWorldFill(mine, releases *selfupRepo) *selfupWorld {
	mine.t.Helper()
	files := map[string]string{selfupHookFile: "#!/bin/sh\n", selfupMapFile: "map\n", selfupGateFile: selfupAnchorText("a"), selfupTool: "one\n"}
	dist := map[string]string{"VERSION": "1.0.0\n"}
	project := map[string]string{}
	for core, body := range files {
		dist[core] = body
		place, err := selfupPlace(core)
		must(mine.t, err)
		project[place] = body
	}
	releases.first(dist)
	project[StampRel] = "version: 1.0.0\ncommit: " + releases.head + "\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n"
	return selfupWorldOn(mine.first(project), releases, []string{releases.head})
}

func selfupWorldOn(project, releases *selfupRepo, v []string) *selfupWorld {
	x := &selfupWorld{selfupRepo: project, dist: releases, safe: map[string]IncomingVerdict{}, v: v}
	x.ask = selfupAsk{
		clone:     func(base.World, string) (string, bool, error) { return x.dist.w.Root, true, nil },
		machinery: func(*Dist, string, string) ([]string, error) { return []string{selfupHookFile, selfupTool}, nil },
		buckets:   selfupPlainBuckets,
		safe: func(_ base.World, _ *Dist, _ Proj, _ Stamp, theirs string) (IncomingVerdict, error) {
			if v, ok := x.safe[theirs]; ok {
				return v, nil
			}
			return IncomingVerdict{Outcome: IncomingOK}, nil
		},
	}
	return x
}

// selfupPlainBuckets is a small classifier: a changed file is the release's to write, or both sides changed it.
func selfupPlainBuckets(_ base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFile] {
	a := ClassifyAnswer[ClassifyFile]{State: ClassifyRan}
	changed, err := r.Dist.Changes(r.Base, r.Theirs, "core")
	if err != nil {
		return ClassifyAnswer[ClassifyFile]{}
	}
	for _, c := range changed {
		place, _ := selfupPlace(c.Path)
		mine, _, _ := r.Proj.Hash(place)
		was, _, _ := r.Dist.Blob(r.Base, c.Path)
		now, _, _ := r.Dist.Blob(r.Theirs, c.Path)
		f := ClassifyFile{Core: c.Path, Project: place, Bucket: ClassifyBothChanged}
		switch mine {
		case now:
			f.Bucket = ClassifyAtTheirs
		case was:
			f.Bucket = ClassifyUpstreamOnly
		}
		a.Rows = append(a.Rows, f)
	}
	return a
}

// release commits the next version with these files and answers its commit.
func (x *selfupWorld) release(version string, files map[string]string) string {
	x.t.Helper()
	x.dist.put("VERSION", version+"\n")
	for p, body := range files {
		x.dist.put(p, body)
	}
	x.dist.git("add", "-A")
	x.dist.git("commit", "-q", "-m", version)
	x.v = append(x.v, x.dist.git("rev-parse", "HEAD"))
	return x.v[len(x.v)-1]
}

func (x *selfupWorld) gate() SelfupAnswer {
	x.t.Helper()
	a, err := selfupGate(x.w, x.ask, SelfupRange{Base: x.v[0], Theirs: x.v[len(x.v)-1], Consumer: x.w.Root})
	if err != nil {
		x.t.Fatal(err)
	}
	return a
}

func selfupShown(a SelfupAnswer) string {
	var b strings.Builder
	for _, r := range a.Rows {
		b.WriteString(selfupRowLine(r) + "\n")
	}
	return b.String()
}

func (x *selfupWorld) place(core string) string {
	x.t.Helper()
	p, err := selfupPlace(core)
	if err != nil {
		x.t.Fatal(err)
	}
	return p
}

func TestSelfupGateClean(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldCopy(t)
	theirs := x.v[1]
	a := x.gate()
	if a.Outcome != SelfupOK || len(a.Rows) != 1 || a.SafeStop != "" || a.Carried != nil {
		t.Fatalf("%+v", a)
	}
	rec, err := selfupRecordParse([]byte(x.read(a.Record)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, in := range rec.Inputs {
		got[in.Core] = in.Digest
	}
	if len(got) != 5 || got[selfupNoCore] != selfupAbsent || got[selfupTool] != x.git("rev-parse", "HEAD:"+x.place(selfupTool)) || got[selfupHookFile] == "" || got[selfupMapFile] == "" || got[selfupGateFile] == "" {
		t.Errorf("inputs: %v", got)
	}
	if rec.BaseSha != x.v[0] || rec.TheirsSha != theirs || rec.SkillCommit != x.v[0] {
		t.Errorf("range: %+v", rec)
	}
	gitDir := filepath.Join(x.w.Root, ".git")
	if list, err := SelfupArtifacts(x.w, gitDir, theirs); err != nil || len(list) != 1 || list[0] != a.Record {
		t.Errorf("artifacts: %q, %v", list, err)
	}
	if got := x.git("status", "--porcelain", "-uall"); got != "?? "+a.Record {
		t.Errorf("the gate changed more than its record:\n%s", got)
	}
	// The same second again: a record is never written over.
	first := x.read(a.Record)
	if b := x.gate(); b.Record == a.Record || x.read(a.Record) != first || b.Outcome != SelfupOK {
		t.Errorf("the second record: %s", b.Record)
	}
}

func TestSelfupGateCarries(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldToChange(t, selfupFirstMade, &selfupFirstHeld, basetest.OnlyThisTest)
	x.put(x.place(selfupTool), "mine\n")
	x.release("1.1.0", map[string]string{selfupTool: "two\n", selfupHookFile: "#!/bin/sh\n:\n"})
	a := x.gate()
	if a.Outcome != SelfupOK || len(a.Carried) != 1 || a.Carried[0] != selfupTool || !strings.HasPrefix(selfupShown(a), selfupRowCarry+"\t"+selfupTool+"\t") {
		t.Errorf("%+v", a)
	}
	if x.read(x.place(selfupTool)) != "mine\n" {
		t.Error("the project's edit is gone")
	}
}

// Each thing that cannot be read is UNDECIDED with a row about it, and never OK.
func TestSelfupGateUndecided(t *testing.T) {
	basetest.Beside(t)
	bad := errors.New("broken")
	x := selfupWorldCopy(t)
	again := x.keep(x.w.Root)
	for name, k := range map[string]struct {
		spoil func(*selfupWorld)
		says  string
		none  bool // no record can be written
	}{
		"the clone": {func(x *selfupWorld) {
			x.ask.clone = func(base.World, string) (string, bool, error) { return "", false, bad }
		}, "broken", false},
		"no clone": {func(x *selfupWorld) {
			x.ask.clone = func(base.World, string) (string, bool, error) { return "", false, nil }
		}, "pull resolve", false},
		"both refs": {func(x *selfupWorld) { x.v[0], x.v[1] = "nobase", "notheirs" }, "nobase", false},
		"the stamp": {func(x *selfupWorld) { os.Remove(filepath.Join(x.w.Root, StampRel)) }, "no stamp", false},
		"the machinery": {func(x *selfupWorld) {
			x.ask.machinery = func(*Dist, string, string) ([]string, error) { return nil, bad }
		}, "broken", false},
		"empty machinery": {func(x *selfupWorld) {
			x.ask.machinery = func(*Dist, string, string) ([]string, error) { return nil, nil }
		}, "is empty", false},
		"the classifier": {func(x *selfupWorld) {
			x.ask.buckets = func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFile] { return ClassifyAnswer[ClassifyFile]{} }
		}, "classified", false},
		"no rows": {func(x *selfupWorld) {
			x.ask.buckets = func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFile] {
				return ClassifyAnswer[ClassifyFile]{State: ClassifyRan}
			}
		}, "named no file", false},
		"a new bucket": {func(x *selfupWorld) {
			x.ask.buckets = func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFile] {
				return ClassifyAnswer[ClassifyFile]{State: ClassifyRan, Rows: []ClassifyFile{{Core: selfupTool, Bucket: "NEW"}}}
			}
		}, "does not know", false},
		"the hook": {func(x *selfupWorld) {
			p := filepath.Join(x.w.Root, x.place(selfupHookFile))
			os.Remove(p)
			os.Mkdir(p, 0o755)
		}, "not a plain file", false},
		"the gate file": {func(x *selfupWorld) { os.Remove(filepath.Join(x.w.Root, x.place(selfupGateFile))) }, "the project has no", false},
		"the Go tree":   {func(x *selfupWorld) { x.safe[x.v[1]] = IncomingVerdict{Outcome: "unheard-of"} }, "unheard-of", false},
		"the record":    {func(x *selfupWorld) { x.put("_bmad-"+"output", "a file") }, "could not be recorded", true},
	} {
		again()
		k.spoil(x)
		a := x.gate()
		if a.Outcome != SelfupUndecided || !strings.Contains(selfupShown(a), k.says) || (a.Record == "") != k.none {
			t.Errorf("%s: %s, record %q\n%s", name, a.Outcome, a.Record, selfupShown(a))
		}
		if name == "both refs" && !strings.Contains(selfupShown(a), "notheirs") {
			t.Errorf("only one of two faults was said:\n%s", selfupShown(a))
		}
	}
}

func TestSelfupGateLayout(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldCopy(t)
	x.put("inner/file", "x")
	a, err := selfupGate(x.w, x.ask, SelfupRange{Base: x.v[0], Theirs: x.v[1], Consumer: filepath.Join(x.w.Root, "inner")})
	if err != nil || a.Outcome != SelfupUndecided || !strings.Contains(selfupShown(a), "UNSUPPORTED LAYOUT") {
		t.Errorf("%v\n%s", err, selfupShown(a))
	}
}

func TestSelfupGateDefers(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldToChange(t, selfupNextMade, &selfupNextHeld, basetest.OnlyThisTest)
	clean := x.v[1]
	x.release("1.2.0", map[string]string{selfupGateFile: selfupAnchorText("a", "b")})
	x.release("1.3.0", nil)
	x.safe[x.v[3]] = IncomingVerdict{Outcome: IncomingEdited, Paths: []string{"scripts/ai-dlc/go/x.go"}, Detail: "put it back"}
	a := x.gate()
	shown := selfupShown(a)
	if a.Outcome != SelfupDefer || a.SafeStop != clean || !strings.Contains(shown, "check(s) [b]") || !strings.Contains(shown, "x.go put it back") || !strings.Contains(shown, "pull to 1.1.0 FIRST") {
		t.Fatalf("%+v\n%s", a, shown)
	}
	if a.Record == "" {
		t.Error("a DEFER left no record")
	}
	x.safe[x.v[3]] = IncomingVerdict{Outcome: IncomingAbsent}
	if a = x.gate(); a.Outcome != SelfupDefer || a.SafeStop != clean {
		t.Errorf("a release with no Go tree: %+v\n%s", a, selfupShown(a))
	}
	// The machinery of that stop is here already: going there first buys nothing, unless an apply was cut short.
	x.put(StampRel, "version: 1.0.0\ncommit: "+x.v[0]+"\nskill_version: 1.1.0\nskill_commit: "+clean+"\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n")
	if a = x.gate(); a.SafeStop != "" || !strings.Contains(selfupShown(a), "SPLIT BUYS NOTHING") {
		t.Errorf("landed already:\n%s", selfupShown(a))
	}
	x.put(KeyApplyingRel, "")
	finish := func(base, theirs string) string {
		return "finish that apply (run `scripts/ai-dlc/go/ai-dlc-update pull apply " + base + " " + theirs + "` (with --carried-machinery-slice, if the pull was applied with it), do what it hands back, then run `scripts/ai-dlc/go/ai-dlc-update pull finish " + base + " " + theirs + "` (with --carried-machinery-slice, if the pull was applied with it)), then run the gate again."
	}
	if a = x.gate(); a.SafeStop != clean || !strings.Contains(selfupShown(a), "left unfinished") || !strings.Contains(selfupShown(a), finish("'<base>'", "'<theirs>'")) {
		t.Errorf("an unfinished apply:\n%s", selfupShown(a))
	}
	x.put(KeyApplyingRel, "base: "+x.v[0]+"\ntheirs: "+x.v[3]+"\n")
	if a = x.gate(); !strings.Contains(selfupShown(a), finish(x.v[0], x.v[3])) {
		t.Errorf("an unfinished apply that its mark names:\n%s", selfupShown(a))
	}
	if faults := (typedProject{t: t, w: x.w}).typed(selfupShown(a), []string{PullApplyVerb, x.v[0], x.v[3]}, []string{PullFinishVerb, x.v[0], x.v[3]}); len(faults) > 0 {
		t.Error(strings.Join(faults, "\n"))
	}
	// The program may stand in another tree than the project that the gate was given: the mark is the project's.
	elsewhere := x.w
	elsewhere.Root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(elsewhere.Root, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(elsewhere.Root, KeyApplyingRel), []byte("base: "+x.v[1]+"\ntheirs: "+x.v[2]+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	two, failed := selfupGate(elsewhere, x.ask, SelfupRange{Base: x.v[0], Theirs: x.v[len(x.v)-1], Consumer: x.w.Root})
	if failed != nil || !strings.Contains(selfupShown(two), finish(x.v[0], x.v[3])) {
		t.Errorf("two roots: %v\n%s", failed, selfupShown(two))
	}
	os.Remove(filepath.Join(x.w.Root, KeyApplyingRel))
	x.put(x.place(selfupTool), "mine\n")
	if a = x.gate(); strings.Contains(selfupShown(a), "SPLIT BUYS NOTHING") {
		t.Errorf("the machinery is the project's own and was said to have landed:\n%s", selfupShown(a))
	}
}

func TestSelfupSafeStop(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldToChange(t, selfupNextMade, &selfupNextHeld, basetest.BetweenRuns)
	run := func() (string, error) {
		d, stopped := selfupOpen(x.w, x.ask, SelfupRange{Dist: x.dist.w.Root, Base: x.v[0], Theirs: x.v[len(x.v)-1], Consumer: x.w.Root}, (*selfupDesk).cutShort)
		if stopped != nil {
			var why []string
			for _, r := range stopped {
				why = append(why, r.Text)
			}
			return "", errors.New(strings.Join(why, " "))
		}
		return d.safeStop()
	}
	if stop, err := run(); stop != "" || err != nil {
		t.Errorf("no release between: %q %v", stop, err)
	}
	x.release("1.2.0", map[string]string{"docs.md": "no machinery since 1.1.0, but since the base\n"})
	x.release("1.3.0", nil)
	x.release("1.4.0", nil)
	x.safe[x.v[3]] = IncomingVerdict{Outcome: IncomingBuildFailed}
	built := 0
	safe := x.ask.safe
	x.ask.safe = func(w base.World, d *Dist, p Proj, s Stamp, theirs string) (IncomingVerdict, error) {
		built++
		return safe(w, d, p, s, theirs)
	}
	if stop, err := run(); stop != x.v[2] || err != nil || built != 2 {
		t.Errorf("the newest that passes: %q %v after %d builds", stop, err, built)
	}
	machinery := x.ask.machinery
	x.ask.machinery = func(*Dist, string, string) ([]string, error) { return []string{selfupHookFile}, nil }
	if stop, err := run(); stop != "" || err != nil {
		t.Errorf("releases that bring no machinery: %q %v", stop, err)
	}
	x.ask.machinery = func(d *Dist, from, theirs string) ([]string, error) {
		if theirs == x.v[3] {
			return nil, errors.New("broken")
		}
		return machinery(d, from, theirs)
	}
	if stop, err := run(); stop != x.v[2] || err != nil {
		t.Errorf("a release that cannot be read hides a clean one: %q %v", stop, err)
	}
	x.ask.machinery = func(*Dist, string, string) ([]string, error) { return nil, errors.New("broken") }
	if stop, err := run(); err == nil {
		t.Errorf("nothing could be read: %q", stop)
	}
	x.ask.machinery = machinery
	if err := os.Remove(filepath.Join(x.w.Root, x.place(selfupGateFile))); err != nil {
		t.Fatal(err)
	}
	if stop, err := run(); err == nil {
		t.Errorf("no release could be judged: %q", stop)
	}
	x.v[0] = "nobase"
	if _, err := run(); err == nil || !strings.Contains(err.Error(), "nobase") {
		t.Errorf("a base that does not resolve is not named: %v", err)
	}
}

func TestSelfupGateVerbExits(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldCopy(t)
	args := []string{x.v[0], x.v[1], x.w.Root}
	r := selfupGateWith(x.w, x.ask, args)
	if r.Exit != 0 || r.Values["outcome"] != SelfupOK || r.Values["record"] == "" || !strings.HasPrefix(x.c.Stdout(), selfupRowOK+"\t-\t") {
		t.Errorf("%+v\n%s", r, x.c.Stdout())
	}
	x.safe[x.v[1]] = IncomingVerdict{Outcome: IncomingRunFailed}
	if r := selfupGateWith(x.w, x.ask, args); r.Exit != 1 {
		t.Errorf("DEFER: %+v", r)
	}
	if r := selfupGateWith(x.w, x.ask, []string{x.v[0], "nothing", x.w.Root}); r.Exit != 2 || r.Values["outcome"] != SelfupUndecided {
		t.Errorf("UNDECIDED: %+v", r)
	}
	for _, bad := range [][]string{nil, args[:2], append(args[:3:3], "x"), {"--dist", "", "a", "b", "c"}, {"--all", "b", "c"}, {"a", "", "c"}, {"--dist", "x"}} {
		if r := selfupGateWith(x.w, x.ask, bad); r.Exit != 2 || r.Values != nil {
			t.Errorf("%q: %+v", bad, r)
		}
	}
}

// keep holds the directories in memory and says how to have them, and what the world answers, as they are now: that costs a
// table's row less than a world of its own.
func (x *selfupWorld) keep(dirs ...string) (again func()) {
	x.t.Helper()
	var kept []fstest.MapFS
	for _, d := range dirs {
		kept = append(kept, keptTree(x.t, d))
	}
	ask, v := x.ask, slices.Clone(x.v)
	return func() {
		x.t.Helper()
		for i, d := range dirs {
			layTree(x.t, d, kept[i])
		}
		x.ask, x.v, x.safe = ask, slices.Clone(v), map[string]IncomingVerdict{}
	}
}
