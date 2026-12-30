package derive

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// anotherName is a name that is not the stored name and opens, in dir, what the stored name opens there:
// the first such among the candidates tried. "" when this disk has none of them.
func anotherName(t *testing.T, dir, stored string) string {
	t.Helper()
	want, err := os.Lstat(dir + "/" + stored)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return string(b)
			}
		}
	}
	return ""
}

const onlyStored = "on this disk a name opens by its stored name alone, so no other name can be asked for"

// needOther is anotherName, and the row is skipped where there is none.
func needOther(t *testing.T, dir, stored string) string {
	t.Helper()
	o := anotherName(t, dir, stored)
	if o == "" {
		t.Skip(onlyStored)
	}
	return o
}

func mustLink(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// closeListing makes a directory one that may be entered and not listed.
func closeListing(t *testing.T, dir string) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	if err := os.Chmod(dir, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

const numbered = "grep -n beta data.txt"

// shiftedAt is the record's row for a shift of the derivation at the fourth line of a file.
func (x *tw) shiftedAt(file string) record.OwedRow {
	return record.OwedRow{Kind: record.OwedKindShifted, Key: file + ":4", Command: numbered,
		Recorded: x.digest("1:beta\n"), Actual: x.digest("beta\n"), Range: "a..b", Log: "log.md"}
}

// kestrel is a World whose project is a named directory with a repository of its own.
func kestrel(t *testing.T) (x *tw, top string) {
	t.Helper()
	x = newWorld(t)
	top = x.w.Root
	x.w.Root = top + "/Kestrel"
	x.put("data.txt", "alpha\nbeta\nalpha gamma\n")
	x.put("Marlow.Dir/Finch.Txt", "x\n")
	basetest.EmptyAt(t, x.w, x.w.Root)
	return x, top
}

// A root whose name cannot be resolved is refused by every verb that takes one, and nothing runs there. A
// root that resolves, and one that is not there, keep their answers.
func TestUnresolvedRootIsRefused(t *testing.T) {
	x := owedWorld(t)
	x.put("Marlow.Dir/Inner/data.txt", "alpha\n")
	x.put("Marlow.Dir/Inner/"+implView, view("7", "in_progress"))
	p := x.put("good.md", doc("grep -c alpha data.txt", "1"))
	root := x.w.Root + "/Marlow.Dir/Inner"
	const c = "grep -c alpha data.txt"
	living := []string{out + "/note.md"}

	// The near miss: the same root while its directory can be listed.
	if a := Admit(x.w, root, c); !a.Admitted {
		t.Errorf("a root that resolves: %+v", a)
	}
	if rep := Run(x.w, Options{Targets: []string{p}, Root: root}); rep.Outcome != OutcomeReproduce {
		t.Errorf("a check under a root that resolves: %+v", rep)
	}
	if got, err := Scope(x.w, root, living); err != nil || len(got) != 1 || got[0] != ScopeLiving {
		t.Errorf("a scope under a root that resolves: %v %v", got, err)
	}

	closeListing(t, x.w.Root+"/Marlow.Dir")
	s := x.spy()
	a := Admit(x.w, root, c)
	t.Logf("Admit: %+v", a)
	if a.Admitted || !strings.Contains(a.Unrun, "cannot be resolved") {
		t.Errorf("Admit under a root that cannot be resolved: %+v", a)
	}
	ran := RunCommand(x.w, root, c, time.Time{})
	t.Logf("RunCommand: %+v", ran)
	if !strings.Contains(ran.Unrun, "cannot be resolved") || len(ran.Output) != 0 {
		t.Errorf("RunCommand under a root that cannot be resolved: %+v", ran)
	}
	rep := Run(x.w, Options{Targets: []string{p}, Root: root})
	t.Logf("Run: outcome %s, %d unrun", rep.Outcome, rep.Unrun)
	if rep.Outcome != OutcomeUnrun || rep.Unrun != 1 {
		t.Errorf("a check under a root that cannot be resolved: %+v", rep)
	}
	if segs, err := Operands(x.w, root, c); err == nil {
		t.Errorf("Operands under a root that cannot be resolved: %+v", segs)
	}
	if got := ShiftText(x.w, ShiftOptions{Root: root}, []string{"grep -n alpha data.txt"}); got[0].Eligible {
		t.Errorf("ShiftText under a root that cannot be resolved: %+v", got)
	}
	if s.words+s.runs+s.other != 0 {
		t.Errorf("%d+%d+%d start(s) under a root that cannot be resolved", s.words, s.runs, s.other)
	}
	// The base tree of a line range is run in with no judgement before it.
	if got := ShiftText(x.w, ShiftOptions{Base: root}, []string{"sed -n '1,1p' data.txt"}); got[0].Eligible || s.runs != 0 {
		t.Errorf("a base tree that cannot be resolved: %+v, %d run(s)", got, s.runs)
	}
	got, err := Scope(x.w, root, living)
	t.Logf("Scope: %v, %v", got, err)
	if err == nil || !strings.Contains(err.Error(), "cannot be resolved") {
		t.Errorf("Scope under a root that cannot be resolved: %v %v", got, err)
	}
	// No path at all still needs no root, and a root that is not there keeps its answer.
	if got, err := Scope(x.w, root, nil); err != nil || got != nil {
		t.Errorf("Scope of no path: %v %v", got, err)
	}
	if a := Admit(x.w, "Osprey/Inner", c); a.Admitted || a.Unrun != "" || a.Reason == "" {
		t.Errorf("Admit under a root that is not there: %+v", a)
	}
}

// A directory target whose name cannot be resolved, or was asked for by another name, is taken for no sprint
// directory: its records are checked, not left out.
func TestUnresolvedTargetLeavesNothingOut(t *testing.T) {
	const rec = "story-adversarial-p1.md"
	check := func(x *tw, target string) string {
		r, _, _ := x.run(CheckVerb, target)
		return fmt.Sprintf("exit %d checked %s", r.Exit, r.Values["checked"])
	}
	build := func(t *testing.T) *tw {
		x := newWorld(t)
		x.put("Kestrel/s3/"+rec, doc(countAlpha, "9"))
		x.put("Kestrel/Marlow.Dir/"+rec, doc(countAlpha, "9"))
		mustLink(t, "Marlow.Dir", x.abs("Kestrel/s4"))
		mustLink(t, "s3", x.abs("Kestrel/Osprey"))
		return x
	}
	row := func(label string, target func(t *testing.T, x *tw) string, want string) {
		t.Run(label, func(t *testing.T) {
			x := build(t)
			got := check(x, target(t, x))
			t.Log(got)
			if got != want {
				t.Errorf("%s, want %s", got, want)
			}
		})
	}
	const judged, leftOut = "exit 1 checked 1", "exit 0 checked 0"
	plain := func(rel string) func(*testing.T, *tw) string {
		return func(_ *testing.T, x *tw) string { return x.abs(rel) }
	}
	row("the stored name", plain("Kestrel/s3"), leftOut)
	row("a link to it", plain("Kestrel/Osprey"), leftOut)
	row("a link named as one", plain("Kestrel/s4"), judged)
	row("another name", func(t *testing.T, x *tw) string {
		return x.abs("Kestrel") + "/" + needOther(t, x.abs("Kestrel"), "s3")
	}, judged)
	row("a link named as one, under another name", func(t *testing.T, x *tw) string {
		return x.w.Root + "/" + needOther(t, x.w.Root, "Kestrel") + "/s4"
	}, judged)
	row("a link named as one, that cannot be resolved", func(t *testing.T, x *tw) string {
		closeListing(t, x.abs("Kestrel"))
		return x.abs("Kestrel/s4")
	}, judged)
}

// A recorded line shift is accepted for a file only where the file is under the root by the names both were
// asked for by. One that cannot be resolved is no shift, and the derivation stays stale.
func TestUnresolvedShiftIsStale(t *testing.T) {
	x, top := kestrel(t)
	p := x.put("Marlow.Dir/shift.md", doc(numbered, "1:beta"))
	x.owedRecord(x.shiftedAt("Marlow.Dir/shift.md"))
	kind := func(o Options) string {
		rep := Run(x.w, o)
		if rep.Refused != "" || len(rep.Derivations) != 1 {
			return "refused " + rep.Refused
		}
		return rep.Derivations[0].Kind
	}
	if got := kind(Options{Targets: []string{p}}); got != KindLineShift {
		t.Fatalf("the stored names: %s", got)
	}
	t.Run("cannot be resolved", func(t *testing.T) {
		x.put("Closed/Inner/shift.md", doc(numbered, "1:beta"))
		q := x.abs("Closed/Inner/shift.md")
		x.owedRecord(x.shiftedAt("Marlow.Dir/shift.md"), x.shiftedAt("Closed/Inner/shift.md"))
		if got := kind(Options{Targets: []string{q}}); got != KindLineShift {
			t.Errorf("while it can be: %s", got)
		}
		closeListing(t, x.abs("Closed"))
		got := kind(Options{Targets: []string{q}})
		t.Log(got)
		if got != KindStale {
			t.Errorf("%s, want %s", got, KindStale)
		}
	})
	t.Run("another name", func(t *testing.T) {
		root := top + "/" + needOther(t, top, "Kestrel")
		dir := x.w.Root + "/" + needOther(t, x.w.Root, "Marlow.Dir")
		for _, r := range []struct {
			label string
			o     Options
		}{
			{"the file's directory", Options{Targets: []string{dir + "/shift.md"}}},
			{"the root", Options{Targets: []string{p}, Root: root}},
			{"the root the record's names are under", Options{Targets: []string{p}, ShiftRoot: root}},
			{"the root, in the file's path", Options{Targets: []string{root + "/Marlow.Dir/shift.md"}}},
		} {
			got := kind(r.o)
			t.Logf("%s: %s", r.label, got)
			if got != KindStale {
				t.Errorf("%s by another name: %s, want %s", r.label, got, KindStale)
			}
		}
		if got := kind(Options{Targets: []string{root + "/Marlow.Dir/shift.md"}, Root: root}); got != KindStale {
			t.Errorf("the root by the same other name in both: %s, want %s", got, KindStale)
		}
	})
}

// The directory of a `git -C`: one that cannot be resolved is not this repository's, and neither is one
// that leaves the root and comes back by another name.
func TestUnresolvedGitDirectory(t *testing.T) {
	x, top := kestrel(t)
	x.put("Closed/Inner/f", "x\n")
	admit := func(root, dir string) bool {
		a := Admit(x.w, root, "git -C "+dir+" log --oneline")
		if a.Unrun != "" {
			t.Errorf("-C %s: %s", dir, a.Unrun)
		}
		return a.Admitted
	}
	for _, dir := range []string{".", "Marlow.Dir", "../Kestrel", x.w.Root, x.w.Root + "/Marlow.Dir", "Closed/Inner", x.w.Root + "/Closed/Inner"} {
		if !admit("", dir) {
			t.Errorf("-C %s, by stored names: not admitted", dir)
		}
	}
	t.Run("cannot be resolved", func(t *testing.T) {
		closeListing(t, x.w.Root+"/Closed")
		for _, dir := range []string{"Closed/Inner", x.w.Root + "/Closed/Inner"} {
			got := admit("", dir)
			t.Logf("-C %s: admitted %v", strings.TrimPrefix(dir, top), got)
			if got {
				t.Errorf("-C %s: admitted", dir)
			}
		}
	})
	t.Run("another name", func(t *testing.T) {
		name, sub := needOther(t, top, "Kestrel"), needOther(t, x.w.Root, "Marlow.Dir")
		root := top + "/" + name
		mustLink(t, root+"/Marlow.Dir", x.w.Root+"/Way.In")
		for _, r := range []struct {
			label, root, dir string
			refused          bool // the answer that must stand
		}{
			{"out of the root and back by another name", "", "../" + name, true},
			{"the same, to a directory below", "", "../" + name + "/Marlow.Dir", true},
			{"out of a root given by another name and back", root, "../Kestrel", true},
			{"a link whose text holds another name", "", "Way.In", true},
			{"a directory below the root", "", sub, false},
			{"absolute, the root", "", root, false},
			{"absolute, below the root", "", x.w.Root + "/" + sub, false},
			{"the root by another name, itself", root, ".", false},
			{"the root by another name, a directory below", root, "Marlow.Dir", false},
			{"the root by another name, absolute", root, x.w.Root, false},
		} {
			got := admit(r.root, r.dir)
			t.Logf("%s: admitted %v", r.label, got)
			if r.refused && got {
				t.Errorf("%s: admitted", r.label)
			}
		}
	})
}

// The owed reader: a root that cannot be resolved, and a summary file that cannot, are refused; a derivation
// that names a core file under the root, as the root was given, is still reported.
func TestUnresolvedOwedRoot(t *testing.T) {
	x := owedWorld(t)
	x.w.Root += "/Kestrel"
	x.put(sprintSchemaDist, string(realSchema(t)))
	x.put("core/skills/ai-dlc/core-manifest.md", coreList)
	x.put(implView, view("7", "in_progress"))
	x.put("scripts/ai-dlc/tool.txt", "alpha\n")
	top := strings.TrimSuffix(x.w.Root, "/Kestrel")
	t.Run("cannot be resolved", func(t *testing.T) {
		x.put("Marlow.Dir/Inner/f", "x\n")
		closeListing(t, x.abs("Marlow.Dir"))
		rep := OwedCheck(x.w, OwedOptions{Root: x.abs("Marlow.Dir/Inner")})
		t.Logf("%s: %s", rep.Outcome, strings.ReplaceAll(rep.Refused, top, ""))
		if rep.Outcome != OwedRefused {
			t.Errorf("a root that cannot be resolved: %+v", rep)
		}
		r, _, _ := x.run(OwedVerb, "--summary", x.abs("Marlow.Dir/Inner/s.txt"))
		t.Logf("--summary: exit %d", r.Exit)
		if r.Exit != 2 || x.exists("Marlow.Dir/Inner/s.txt") {
			t.Errorf("a summary file that cannot be resolved: exit %d", r.Exit)
		}
	})
	t.Run("another name", func(t *testing.T) {
		root := top + "/" + needOther(t, top, "Kestrel")
		for _, r := range []struct{ label, given, in string }{
			{"stored in both", x.w.Root, x.w.Root},
			{"another name in both", root, root},
			{"another name in both, ended by a slash", root + "/", root},
		} {
			x.put(out+"/note.md", doc("grep -c alpha "+r.in+"/scripts/ai-dlc/tool.txt", "9"))
			rep := OwedCheck(x.w, OwedOptions{Root: r.given})
			t.Logf("%s: %s, %d open", r.label, rep.Outcome, rep.Open)
			if rep.Outcome != OwedOpen || rep.Open != 1 {
				t.Errorf("%s: %+v", r.label, rep)
			}
		}
		// Through a link as well, no one text is the root's path: refused, whichever the command names.
		mustLink(t, "../Kestrel", x.abs("Way.In"))
		for _, given := range []string{root + "/Way.In", root + "/."} {
			x.put(out+"/note.md", doc("grep -c alpha "+x.w.Root+"/scripts/ai-dlc/tool.txt", "9"))
			rep := OwedCheck(x.w, OwedOptions{Root: given})
			t.Logf("through a link or a dot: %s, %d open", rep.Outcome, rep.Open)
			if rep.Outcome != OwedRefused {
				t.Errorf("another name, through a link or a dot: %+v", rep)
			}
		}
		// The near miss: a link by stored names is the root it leads to.
		if rep := OwedCheck(x.w, OwedOptions{Root: x.abs("Way.In")}); rep.Outcome != OwedOpen || rep.Open != 1 {
			t.Errorf("a link by stored names: %+v", rep)
		}
		x.put("Marlow.Dir/f", "x\n")
		r, _, _ := x.run(OwedVerb, "--summary", x.w.Root+"/"+needOther(t, x.w.Root, "Marlow.Dir")+"/s.txt")
		t.Logf("--summary: exit %d, written %v", r.Exit, x.exists("Marlow.Dir/s.txt"))
		got, err := Scope(x.w, root, []string{out + "/note.md", out + "/planning-artifacts/s7/a.md", out + "/planning-artifacts/s6/a.md"})
		t.Logf("Scope: %v %v", got, err)
	})
}

// A root under a file is not there, and is left as given like any other that is not.
func TestRootUnderAFile(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/Finch.Txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := base.World{Root: dir, Cwd: dir, FS: base.OSFS(dir)}
	for _, p := range []string{w.Root + "/Gone/in", w.Root + "/Finch.Txt/in"} {
		if got, err := rootPath(w, p); err != nil || got != p {
			t.Errorf("%s: %q, %v", p, got, err)
		}
	}
}
