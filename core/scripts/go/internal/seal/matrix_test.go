package seal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The generated matrix of the comparison and the marker admission: every layout of the state, planning and
// shard directories (plain, or a link under the same name or another), every spelling of a file's path
// that the system resolves, and every state of a sealed file. It asserts this package's answers only.

// mxLayout is which directory of a world is a link, and what stands beside it.
type mxLayout struct {
	name   string
	linked string // "", "state", "plan", "shard", "shard-inside", "plan-named" or "shard-nested"
	other  bool   // the link leads to a directory of another name
	decoy  bool   // files of the same names stand where a spelling reads without its links
}

func mxLayouts() []mxLayout {
	var out []mxLayout
	for _, l := range []mxLayout{
		{name: "no link"},
		{name: "state link", linked: "state"}, {name: "state link, other name", linked: "state", other: true},
		{name: "planning link", linked: "plan"}, {name: "planning link, other name", linked: "plan", other: true},
		{name: "shard link", linked: "shard"}, {name: "shard link, other name", linked: "shard", other: true},
		{name: "shard link to another place in the state directory", linked: "shard-inside"},
		{name: "planning link into another directory named as the state directory", linked: "plan-named"},
		{name: "shard link below two directories named as the state directory", linked: "shard-nested"},
	} {
		out = append(out, l)
		l.name, l.decoy = l.name+", decoy", true
		out = append(out, l)
	}
	return out
}

var mxShardParts = []string{tPlan, "s3", "shards", "arch-p1"}

const (
	mxBare      = seatMarker + "step-3 adversary shard=a"
	mxKept      = "kept.md"      // sealed, marked, unchanged
	mxChanged   = "changed.md"   // sealed, then rewritten: its marker carries the new body's hash
	mxRewritten = "rewritten.md" // sealed, then rewritten: no marker
)

func mxMarked(body string) string { return body + mxBare + " sha=" + Sha([]byte(body)) + "\n" }

func mxLink(t *testing.T, to, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// mxMove puts a directory elsewhere and leaves a link to it where it stood.
func mxMove(t *testing.T, at, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(at, to); err != nil {
		t.Fatal(err)
	}
	mxLink(t, to, at)
}

// mxSpelling is one way to write a file's path: the text before the file's name. Every one is built by
// joining text, never cleaned.
type mxSpelling struct{ name, before string }

func mxSpellings(root, direct string) []mxSpelling {
	out := record.OutputName
	shard := strings.Join(mxShardParts, "/")
	rest := strings.Join(mxShardParts[1:], "/")
	last := mxShardParts[len(mxShardParts)-1]
	var all []mxSpelling
	add := func(name, before string) { all = append(all, mxSpelling{name, before}) }
	add("absolute", root+"/"+out+"/"+shard+"/")
	add("relative", out+"/"+shard+"/")
	add("absolute, dots", root+"/"+out+"/./"+tPlan+"/./"+rest+"/./")
	add("relative, dots", "./"+out+"/"+shard+"/")
	add("absolute, doubled slashes", root+"/"+out+"//"+strings.Join(mxShardParts, "//")+"//")
	add("relative, doubled slashes", out+"//"+shard+"//")
	for _, k := range []struct{ name, pre string }{{"absolute", root + "/"}, {"relative", ""}} {
		s := k.pre + out
		add(k.name+", into a state subdirectory and back", s+"/zz/../"+shard+"/")
		add(k.name+", into a planning subdirectory and back", s+"/"+tPlan+"/zz/../"+rest+"/")
		add(k.name+", into a shard subdirectory and back", s+"/"+shard+"/zz/../")
		add(k.name+", out of the state directory and back", s+"/../"+out+"/"+shard+"/")
		add(k.name+", out of the state directory from a subdirectory", s+"/zz/../../"+out+"/"+shard+"/")
		add(k.name+", out of the planning directory and back", s+"/"+tPlan+"/../"+tPlan+"/"+rest+"/")
		add(k.name+", out of the planning directory from a subdirectory", s+"/"+tPlan+"/zz/../../"+tPlan+"/"+rest+"/")
		add(k.name+", out of the shard directory and back", s+"/"+shard+"/../"+last+"/")
		add(k.name+", out of the shard directory from a subdirectory", s+"/"+shard+"/zz/../../"+last+"/")
	}
	a := root + "/a/"
	add("second link to the state directory", a+"st/"+shard+"/")
	add("second link to the state directory, into a subdirectory and back", a+"st/zz/../"+shard+"/")
	add("second link to the state directory, out and back", a+"st/../"+out+"/"+shard+"/")
	add("second link to a state subdirectory, and out", a+"ln/../"+shard+"/")
	add("relative, second link to a state subdirectory, and out", "a/ln/../"+shard+"/")
	add("second link to the planning directory", a+"pl/"+rest+"/")
	add("second link to the planning directory, out and back", a+"pl/../"+tPlan+"/"+rest+"/")
	add("second link to the shard directory", a+"sh/")
	add("second link to the shard directory, out and back", a+"sh/../"+last+"/")
	add("second link named as the planning directory", root+"/a2/"+tPlan+"/"+rest+"/")
	add("second link named as the planning directory, out and back", root+"/a2/"+tPlan+"/../"+tPlan+"/"+rest+"/")
	add("second link below a directory named as the planning directory", root+"/b/"+tPlan+"/"+rest+"/")
	add("second link named as the state directory", root+"/c/"+out+"/"+shard+"/")
	add("relative, second link named as the state directory", "c/"+out+"/"+shard+"/")
	add("second link named as the state directory, into a subdirectory and back", root+"/c/"+out+"/zz/../"+shard+"/")
	add("second link named as the state directory, to its parent", root+"/d/"+out+"/"+shard+"/")
	add("the directory the links lead to, named directly", direct+"/")
	return all
}

// mxWorld builds one layout: three sealed files recorded while every directory is plain, two of them
// rewritten after their seal, then the layout's link, then the second links the spellings pass through.
func mxWorld(t *testing.T, l mxLayout) (base.World, string) {
	t.Helper()
	w, _ := basetest.World(t)
	root, state := w.Root, tState(w)
	shard := state + "/" + strings.Join(mxShardParts, "/")
	tPut(t, root+"/core/team-roles/adversary.md", "Run "+oldMarkText+"<shard> when done.\n")
	tPut(t, shard+"/"+mxKept, mxMarked("text\n"))
	tPut(t, shard+"/"+mxChanged, mxMarked("old\n"))
	tPut(t, shard+"/"+mxRewritten, "old\n")
	for _, f := range []string{mxKept, mxChanged, mxRewritten} {
		rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: shard + "/" + f, AgentID: tAgent})
		if err != nil || rec.Status != RecordAppended {
			t.Fatalf("%s: the seal of %s: %+v %v", l.name, f, rec, err)
		}
	}
	tPut(t, shard+"/"+mxChanged, mxMarked("new\n"))
	tPut(t, shard+"/"+mxRewritten, "new\n")
	switch l.linked {
	case "state":
		to := root + "/data/" + record.OutputName
		if l.other {
			to = root + "/data/store"
		}
		mxMove(t, state, to)
	case "plan", "shard":
		away, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		at, name := state+"/"+tPlan, tPlan
		if l.linked == "shard" {
			at, name = shard, mxShardParts[len(mxShardParts)-1]
		}
		if l.other {
			name = "store"
		}
		mxMove(t, at, away+"/"+name)
	case "shard-inside":
		mxMove(t, shard, state+"/store")
	case "plan-named", "shard-nested":
		away, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if l.linked == "plan-named" {
			mxMove(t, state+"/"+tPlan, away+"/"+record.OutputName+"/"+tPlan)
		} else {
			mxMove(t, shard, away+"/"+record.OutputName+"/x/"+record.OutputName+"/"+strings.Join(mxShardParts, "/"))
		}
	}
	for _, d := range []string{state + "/zz", state + "/" + tPlan + "/zz", shard + "/zz"} {
		tPut(t, d+"/keep", "")
	}
	mxLink(t, state+"/zz", root+"/a/ln")
	mxLink(t, state, root+"/a/st")
	mxLink(t, state+"/"+tPlan, root+"/a/pl")
	mxLink(t, shard, root+"/a/sh")
	mxLink(t, state+"/"+tPlan, root+"/a2/"+tPlan)
	mxLink(t, state+"/"+tPlan+"/s3", root+"/b/"+tPlan+"/s3")
	mxLink(t, state, root+"/c/"+record.OutputName)
	mxLink(t, root, root+"/d")
	if l.decoy {
		for _, f := range []string{mxKept, mxChanged, mxRewritten} {
			tPut(t, root+"/a/"+strings.Join(mxShardParts, "/")+"/"+f, "decoy\n")
		}
	}
	direct, err := filepath.EvalSymlinks(shard)
	if err != nil {
		t.Fatal(err)
	}
	return w, direct
}

// A sealed file that was changed after its seal is never admitted and never compares as matching,
// whatever its marker says, in any layout and under any spelling that reaches it. A file sealed before a
// directory above it became a link, and not changed since, is still admitted by its plain name.
func TestSealMatrix(t *testing.T) {
	t.Parallel()
	// The layouts are apart from one another, each with a project of its own; their counts are added under mu, and
	// judged once every layout has ended.
	var mu sync.Mutex
	reached := map[string]int{}
	cells, changedCells := 0, 0
	var names []string
	for _, s := range mxSpellings("", "") {
		names = append(names, s.name)
	}
	t.Run("layouts", func(t *testing.T) {
		for _, l := range mxLayouts() {
			t.Run(l.name, func(t *testing.T) {
				basetest.Beside(t)
				w, direct := mxWorld(t, l)
				state := tState(w)
				for _, f := range []string{mxKept, mxChanged, mxRewritten} {
					want, err := os.Stat(state + "/" + strings.Join(mxShardParts, "/") + "/" + f)
					if err != nil {
						t.Fatalf("%s: %v", l.name, err)
					}
					for _, s := range mxSpellings(w.Root, direct) {
						p := s.before + f
						full := p
						if !strings.HasPrefix(p, "/") {
							full = w.Root + "/" + p
						}
						st, err := os.Stat(full)
						reaches := err == nil && os.SameFile(st, want)
						mu.Lock()
						cells++
						if reaches {
							reached[s.name]++
							if f != mxKept {
								changedCells++
							}
						}
						mu.Unlock()
						if !reaches {
							continue // the spelling names no file, or another one, in this layout
						}
						if f == mxKept && s.name != "absolute" && s.name != "relative" {
							continue // the file that holds its seal is judged by its plain names
						}
						where := l.name + " | " + s.name + " | " + f
						got, cerr := Check(w, state, []string{p})
						adm, aerr := AdmitMarker(w, []string{p})
						switch f {
						case mxChanged, mxRewritten:
							if cerr == nil && got[0].Status == StatusMatch {
								t.Errorf("%s: the comparison answers %s for a file changed after its seal", where, got[0].Status)
							}
							if f == mxChanged && aerr == nil && adm[0].Admitted {
								t.Errorf("%s: the marker of a file changed after its seal is admitted", where)
							}
						case mxKept:
							if cerr != nil || got[0].Status != StatusMatch {
								t.Errorf("%s: the comparison of a file that holds its seal: %v %+v", where, cerr, got)
							}
							if aerr != nil || !adm[0].Admitted {
								t.Errorf("%s: the marker of a file that holds its seal: %v %+v", where, aerr, adm)
							}
						}
					}
				}
			})
		}
	})
	// The matrix must have judged something: every spelling reaches the file in some layout, and the plain
	// names reach all three files in all of them.
	for _, n := range names {
		if reached[n] == 0 {
			t.Errorf("the spelling %q reaches the file in no layout, so it judged nothing", n)
		}
	}
	if all := len(mxLayouts()) * 3; reached["absolute"] != all || reached["relative"] != all {
		t.Errorf("the plain names reach %d and %d of %d files", reached["absolute"], reached["relative"], all)
	}
	if want := len(mxLayouts()) * len(names) * 3; cells != want || changedCells == 0 {
		t.Errorf("%d cells of %d, %d of them a changed file that was reached", cells, want, changedCells)
	}
	t.Logf("%d layouts, %d spellings, 3 files: %d cells, %d of them a changed file reached", len(mxLayouts()), len(names), cells, changedCells)
}

// One row per group of layouts, by name.
func TestChangedFileBehindALink(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, linked, spelling string }{
		{"the planning directory is a link out of the state directory", "plan", "absolute"},
		{"the shard directory is a link out of the state directory", "shard", "relative"},
		{"the shard directory is a link to another place in the state directory", "shard-inside", "absolute"},
		{"the shard directory is a link to another place in the state directory, that place named directly", "shard-inside", "the directory the links lead to, named directly"},
		{"the planning directory is a link into another directory named as the state directory", "plan-named", "second link to the planning directory"},
		{"the shard directory is a link below two directories named as the state directory", "shard-nested", "second link to the shard directory"},
		{"no link, named through a second link to the shard directory", "", "second link to the shard directory"},
		{"no link, named through a second link to the planning directory", "", "second link to the planning directory"},
		{"no link, named through a second link below a directory named as the planning directory", "", "second link below a directory named as the planning directory"},
		{"no link, named through a second link named as the state directory", "", "second link named as the state directory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, direct := mxWorld(t, mxLayout{name: c.name, linked: c.linked})
			var p string
			for _, s := range mxSpellings(w.Root, direct) {
				if s.name == c.spelling {
					p = s.before + mxChanged
				}
			}
			if p == "" {
				t.Fatalf("no spelling %q", c.spelling)
			}
			adm, err := AdmitMarker(w, []string{p})
			if err != nil || adm[0].Admitted {
				t.Fatalf("the marker of a file changed after its seal, named %s: %v %+v", p, err, adm)
			}
			if !strings.Contains(adm[0].Text, "changed after its last sealed write") {
				t.Errorf("the refusal does not say the file changed: %s", adm[0].Text)
			}
			if got, err := Check(w, tState(w), []string{p}); err != nil || got[0].Status != StatusMismatch {
				t.Errorf("the comparison: %v %+v", err, got)
			}
		})
	}
}

// Where a file's rows are kept, and where they cannot be looked up.
func TestRowsOfAFileBehindALink(t *testing.T) {
	basetest.Beside(t)
	shard := strings.Join(mxShardParts, "/")
	admit := func(t *testing.T, w base.World, file string) Admission {
		t.Helper()
		adm, err := AdmitMarker(w, []string{file})
		if err != nil {
			t.Fatalf("AdmitMarker(%s): %v", file, err)
		}
		return adm[0]
	}
	t.Run("a file written after the planning directory became a link has no row to be compared with", func(t *testing.T) {
		for _, linked := range []string{"plan", "shard"} {
			w, _ := mxWorld(t, mxLayout{name: linked, linked: linked})
			late := tPut(t, tState(w)+"/"+shard+"/late.md", mxMarked("late\n"))
			rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: late, AgentID: tAgent})
			if err != nil || rec.Status != RecordNotRecorded {
				t.Fatalf("%s: the write is recorded: %+v %v", linked, rec, err)
			}
			if a := admit(t, w, late); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
				t.Errorf("%s: a sealed file whose row cannot be looked up: %+v", linked, a)
			}
			if got, err := Check(w, tState(w), []string{late}); err != nil || got[0].Status != StatusNone {
				t.Errorf("%s: its comparison: %v %+v", linked, err, got)
			}
			if row, ok, err := NewestRow(w, tState(w), late); err != nil || ok {
				t.Errorf("%s: its newest row: %+v %v %v", linked, row, ok, err)
			}
		}
		// The same file where the state directory itself holds it: its rows were looked for and there
		// are none, and the marker is admitted.
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		late := tPut(t, tState(w)+"/"+shard+"/late.md", mxMarked("late\n"))
		if a := admit(t, w, late); !a.Admitted {
			t.Errorf("a sealed file with no row, in the state directory: %+v", a)
		}
	})
	t.Run("the rows of a file behind a link are found by the file they open", func(t *testing.T) {
		for _, linked := range []string{"plan", "shard"} {
			w, _ := mxWorld(t, mxLayout{name: linked, linked: linked})
			kept := tState(w) + "/" + shard + "/" + mxKept
			row, ok, err := NewestRow(w, tState(w), kept)
			if err != nil || !ok || row.Actor != ActorAgent {
				t.Errorf("%s: the newest row: %+v %v %v", linked, row, ok, err)
			}
			tool, err := LastToolRow(w, tState(w), []string{kept})
			if err != nil || !tool[0].Has || tool[0].Row.SHA256 != row.SHA256 {
				t.Errorf("%s: the last tool row: %+v %v", linked, tool, err)
			}
		}
	})
	t.Run("a file outside the sealed set stays outside it behind a link", func(t *testing.T) {
		w, _ := basetest.World(t)
		tPut(t, w.Root+"/core/team-roles/adversary.md", "Run "+oldMarkText+"<shard> when done.\n")
		text := "text\n" + mxBare + "\n"
		epic := tPut(t, tState(w)+"/"+tPlan+"/epics/part-1.md", text)
		if rec, err := Record(w, tState(w), "mx", Sha([]byte(text)), epic); err != nil || rec.Status != RecordAppended {
			t.Fatalf("Record: %+v %v", rec, err)
		}
		away, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		mxMove(t, tState(w)+"/"+tPlan, away+"/"+tPlan)
		if a := admit(t, w, epic); !a.Admitted {
			t.Errorf("a bare marker on a file outside the sealed set: %+v", a)
		}
		if got, err := Check(w, tState(w), []string{epic}); err != nil || got[0].Status != StatusUnsealed {
			t.Errorf("its comparison: %v %+v", err, got)
		}
	})
	t.Run("a file of another project's state directory, named through a link", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := w.Root + "/second/" + record.OutputName
		f := tPut(t, state+"/"+shard+"/x.md", mxMarked("old\n"))
		if rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool: %+v %v", rec, err)
		}
		mxLink(t, state+"/"+shard, w.Root+"/lk")
		if a := admit(t, w, w.Root+"/lk/x.md"); !a.Admitted {
			t.Errorf("a file that holds its seal: %+v", a)
		}
		tPut(t, f, mxMarked("new\n"))
		if a := admit(t, w, w.Root+"/lk/x.md"); a.Admitted || !strings.Contains(a.Text, "changed after its last sealed write") {
			t.Errorf("a file changed after its seal: %+v", a)
		}
	})
	t.Run("a row of another tree under the same path is not this file's", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		f := tPut(t, tState(w)+"/"+shard+"/o.md", mxMarked("new\n"))
		tPut(t, w.Root+"/second/keep", "")
		tRow(t, w, programSeal(tPath(w, f), w.Root+"/second", ProgramWait, Sha([]byte("old\n")), ""))
		if a := admit(t, w, f); !a.Admitted {
			t.Errorf("a file with no row of its own tree: %+v", a)
		}
		if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusNone {
			t.Errorf("its comparison: %v %+v", err, got)
		}
		// A row under its path whose tree cannot be read is a fault.
		tPut(t, w.Root+"/lock/tree/keep", "")
		tRow(t, w, programSeal(tPath(w, f), w.Root+"/lock/tree", ProgramWait, Sha([]byte("old\n")), ""))
		if err := os.Chmod(w.Root+"/lock", 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(w.Root+"/lock", 0o755) })
		_, err := AdmitMarker(w, []string{f})
		tFault(t, "a row whose tree cannot be read", err, CauseEnvironment)
		if err := os.Chmod(w.Root+"/lock", 0o755); err != nil {
			t.Fatal(err)
		}
		if a := admit(t, w, f); !a.Admitted {
			t.Errorf("a file with rows of other trees only: %+v", a)
		}
		// A row under its path whose tree is not there: whether it is this file's cannot be told.
		tRow(t, w, programSeal(tPath(w, f), "/elsewhere", ProgramWait, Sha([]byte("old\n")), ""))
		if a := admit(t, w, f); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
			t.Errorf("a file with a row whose tree is gone: %+v", a)
		}
		// A row of its own tree places it again: writing the file again is the way out.
		tRow(t, w, programSeal(tPath(w, f), w.Root, ProgramWait, Sha([]byte(mxMarked("new\n"))), ""))
		if a := admit(t, w, f); !a.Admitted {
			t.Errorf("a file sealed again beside a row whose tree is gone: %+v", a)
		}
		// The same tree under another name of it is this tree: d is a link to it.
		tRow(t, w, programSeal(tPath(w, f), w.Root+"/d", ProgramWait, Sha([]byte("old\n")), ""))
		if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("its comparison with a row under another name of the tree: %v %+v", err, got)
		}
		// A newer row that only opens the file and matches does not clear it.
		tRow(t, w, programSeal(tPath(w, f), w.Root+"/c", ProgramWait, Sha([]byte(mxMarked("new\n"))), ""))
		if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("its comparison after a matching row that only opens it: %v %+v", err, got)
		}
		// A row whose tree is no absolute path names no tree that can be found.
		e := tPut(t, tState(w)+"/"+shard+"/o4.md", mxMarked("new\n"))
		tRow(t, w, programSeal(tPath(w, e), ".", ProgramWait, Sha([]byte("old\n")), ""))
		if got, err := Check(w, tState(w), []string{e}); err != nil || got[0].Status != StatusNone {
			t.Errorf("its comparison with a row whose tree is no absolute path: %v %+v", err, got)
		}
		if a := admit(t, w, e); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
			t.Errorf("a file with a row whose tree is no absolute path: %+v", a)
		}
		// A row whose tree is no text at all cannot be read, and no file is judged by its ledger.
		n := tPut(t, tState(w)+"/"+shard+"/o5.md", mxMarked("new\n"))
		tRow(t, w, programSeal(tPath(w, n), "./o5", ProgramWait, Sha([]byte("old\n")), ""))
		led, err := os.ReadFile(record.ArtifactLedgerPath(w))
		if err != nil || strings.Count(string(led), `"root":"./o5"`) != 1 {
			t.Fatalf("the row to rewrite: %v", err)
		}
		tPut(t, record.ArtifactLedgerPath(w), strings.Replace(string(led), `"root":"./o5"`, `"root":7`, 1))
		_, err = AdmitMarker(w, []string{n})
		tFault(t, "a file with a row whose tree is a number", err, CauseLedger)
		tPut(t, record.ArtifactLedgerPath(w), string(led)) // the row as it was
		// A row whose tree is a file names no tree that is there.
		g := tPut(t, tState(w)+"/"+shard+"/o2.md", mxMarked("new\n"))
		tPut(t, w.Root+"/afile", "")
		tRow(t, w, programSeal(tPath(w, g), w.Root+"/afile", ProgramWait, Sha([]byte("old\n")), ""))
		if a := admit(t, w, g); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
			t.Errorf("a file with a row whose tree is a file: %+v", a)
		}
		h := tPut(t, tState(w)+"/"+shard+"/o3.md", mxMarked("new\n"))
		tRow(t, w, programSeal(tPath(w, h), w.Root+"/afile/below", ProgramWait, Sha([]byte("old\n")), ""))
		if a := admit(t, w, h); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
			t.Errorf("a file with a row whose tree lies below a file: %+v", a)
		}
	})
	t.Run("a row that only opens the same file never clears what the row under its own path refuses", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		f := tState(w) + "/" + shard + "/" + mxChanged
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// c holds a link to the state directory, so this row's tree and path open the same file.
		tRow(t, w, programSeal(tPath(w, f), w.Root+"/c", ProgramWait, Sha(data), ""))
		if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("the comparison: %v %+v", err, got)
		}
		if a := admit(t, w, f); a.Admitted {
			t.Errorf("the marker: %+v", a)
		}
		// The other way round: the row under its own path matches, and a newer row that opens the file
		// does not.
		k := tState(w) + "/" + shard + "/" + mxKept
		tRow(t, w, programSeal(tPath(w, k), w.Root+"/c", ProgramWait, Sha([]byte("other\n")), ""))
		if got, err := Check(w, tState(w), []string{k}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("the comparison of a file whose newest row differs: %v %+v", err, got)
		}
		if a := admit(t, w, k); a.Admitted {
			t.Errorf("the marker of a file whose newest row differs: %+v", a)
		}
	})
	t.Run("a ledger that cannot be read admits nothing that is named through a link", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "inside", linked: "shard-inside"})
		tPut(t, record.ArtifactLedgerPath(w), "{torn\n")
		_, err := AdmitMarker(w, []string{tState(w) + "/" + shard + "/" + mxKept})
		tFault(t, "a sealed file named through the link", err, CauseLedger)
		_, err = AdmitMarker(w, []string{w.Root + "/a/sh/" + mxKept})
		tFault(t, "the same file named through a second link", err, CauseLedger)
	})
	t.Run("a row that names no tree, and one whose tree is no path", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "plan", linked: "plan"})
		kept := tState(w) + "/" + shard + "/" + mxKept
		line := tSeal(programSeal(tPath(w, kept), "/no-tree", ProgramWait, Sha([]byte("other\n")), ""))
		// A tree that is a number cannot be read: no file is judged by its ledger.
		was := strings.Join(tLedgerLines(t, w), "")
		mxRawRow(t, w, line, `"root":"/no-tree"`, `"root":5`)
		_, err := Check(w, tState(w), []string{kept})
		tFault(t, "after a row whose tree is a number", err, CauseLedger)
		tPut(t, record.ArtifactLedgerPath(w), was)
		// A row that names no tree is this tree's, and it is found by the file it opens.
		mxRawRow(t, w, line, `"root":"/no-tree"`, `"root":null`)
		if got, err := Check(w, tState(w), []string{kept}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("after a row that names no tree: %v %+v", err, got)
		}
	})
	t.Run("every state directory that could keep the file's rows is asked", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		second := w.Root + "/second/" + record.OutputName
		f := tPut(t, second+"/"+shard+"/x.md", mxMarked("text\n"))
		if rec, err := RecordTool(w, second, ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool: %+v %v", rec, err)
		}
		if a := admit(t, w, f); !a.Admitted {
			t.Fatalf("a file that holds its seal in its own state directory: %+v", a)
		}
		// The session's ledger holds a newer row for the same file, and the file is not that row's.
		tRow(t, w, programSeal(record.OutputName+"/"+shard+"/x.md", w.Root+"/second", ProgramWait, Sha([]byte("other\n")), ""))
		if a := admit(t, w, f); a.Admitted || !strings.Contains(a.Text, "changed after its last sealed write") {
			t.Errorf("a file one ledger matches and another does not: %+v", a)
		}
		// A state directory below another directory of the same name: the inner one keeps the rows.
		inner := w.Root + "/nest/" + record.OutputName + "/proj/" + record.OutputName
		g := tPut(t, inner+"/"+shard+"/y.md", mxMarked("old\n"))
		if rec, err := RecordTool(w, inner, ToolWrite{Tool: "Write", FilePath: g, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool: %+v %v", rec, err)
		}
		tPut(t, g, mxMarked("new\n"))
		mxLink(t, inner+"/"+shard, w.Root+"/lk2")
		if a := admit(t, w, w.Root+"/lk2/y.md"); a.Admitted || !strings.Contains(a.Text, "changed after its last sealed write") {
			t.Errorf("a changed file of a state directory below another of the same name: %+v", a)
		}
		// A file spelled under a state directory that is not the session's, written after its shard
		// directory became a link out of it.
		away, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		mxMove(t, second+"/"+shard, away+"/shard")
		late := tPut(t, second+"/"+shard+"/late.md", mxMarked("late\n"))
		if a := admit(t, w, late); a.Admitted || !strings.Contains(a.Text, "cannot be established") {
			t.Errorf("a sealed file of another state directory whose rows cannot be looked up: %+v", a)
		}
	})
}

// mxRawRow appends a ledger line with one piece of its text replaced.
func mxRawRow(t *testing.T, w base.World, line, old, with string) {
	t.Helper()
	raw := strings.Replace(line, old, with, 1)
	if raw == line {
		t.Fatalf("the row %s holds no %s", line, old)
	}
	if !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	f, err := os.OpenFile(record.ArtifactLedgerPath(w), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(raw); err != nil {
		t.Fatal(err)
	}
}

// mxProject seals two files of a second project under the World's root: kept and changed (rewritten after
// its seal, its marker carrying the new body's hash), in the directory rel of that project's state
// directory. It returns the project's state directory.
func mxProject(t *testing.T, w base.World, name, rel, kept, changed string) string {
	t.Helper()
	state := w.Root + "/" + name + "/" + record.OutputName
	for _, f := range []string{kept, changed} {
		p := tPut(t, state+"/"+rel+"/"+f, mxMarked("old\n"))
		rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: p, AgentID: tAgent})
		if err != nil || rec.Status != RecordAppended {
			t.Fatalf("the seal of %s: %+v %v", p, rec, err)
		}
	}
	tPut(t, state+"/"+rel+"/"+changed, mxMarked("new\n"))
	return state
}

// A file changed after its seal is refused when the path to it is made these ways: with a ".." after a link,
// through the state directory of another project, by a link that stands for the file itself, and with a
// ledger or a row's directory that cannot be read.
func TestChangedFileNamedOtherWays(t *testing.T) {
	basetest.Beside(t)
	shard := strings.Join(mxShardParts, "/")
	const part, partKept = "changed.part-1of2.jsonl", "kept.part-1of2.jsonl"
	refused := func(t *testing.T, w base.World, file, want string) {
		t.Helper()
		adm, err := AdmitMarker(w, []string{file})
		if err != nil || adm[0].Admitted || !strings.Contains(adm[0].Text, want) {
			t.Errorf("the marker of a changed file named %s: %v %+v", file, err, adm)
		}
	}
	admitted := func(t *testing.T, w base.World, file string) {
		t.Helper()
		if adm, err := AdmitMarker(w, []string{file}); err != nil || !adm[0].Admitted {
			t.Errorf("the marker of an unchanged file named %s: %v %+v", file, err, adm)
		}
	}
	away := func(t *testing.T) string {
		t.Helper()
		d, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	const dotdot, changed = `its ".." follows a link`, "changed after its last sealed write"

	t.Run("a .. after a link into the directory the shard link leads to", func(t *testing.T) {
		w, direct := mxWorld(t, mxLayout{name: "shard", linked: "shard"})
		mxLink(t, direct+"/zz", w.Root+"/al/k")
		refused(t, w, w.Root+"/al/k/../"+mxChanged, dotdot)
		refused(t, w, w.Root+"/al/k/../"+mxKept, dotdot)
	})
	t.Run("a .. after a link into a sealed directory that is not the planning directory", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, ".", "gate-adjudication", partKept, part)
		tPut(t, state+"/gate-adjudication/zz/keep", "")
		mxLink(t, state+"/gate-adjudication/zz", w.Root+"/al/k")
		refused(t, w, w.Root+"/al/k/../"+part, dotdot)
		if got, err := Check(w, tState(w), []string{w.Root + "/al/k/../" + part}); err != nil || got[0].Status != StatusMismatch {
			t.Errorf("the comparison: %v %+v", err, got)
		}
	})
	t.Run("another project's file, by its plain name, behind a link", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", "gate-adjudication", partKept, part)
		mxMove(t, state+"/gate-adjudication", away(t)+"/ga")
		refused(t, w, state+"/gate-adjudication/"+part, changed)
		admitted(t, w, state+"/gate-adjudication/"+partKept)
	})
	t.Run("another project's file that a row of the session's ledger opens and matches", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", "gate-adjudication", partKept, part)
		tRow(t, w, programSeal(record.OutputName+"/gate-adjudication/"+part, w.Root+"/B", ProgramWait, Sha([]byte(mxMarked("new\n"))), ""))
		if got, err := Check(w, tState(w), []string{state + "/gate-adjudication/" + part}); err != nil || got[0].Status != StatusMatch {
			t.Errorf("the session's comparison: %v %+v", err, got)
		}
		refused(t, w, state+"/gate-adjudication/"+part, changed)
	})
	t.Run("another project's state directory is a link", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", "gate-adjudication", partKept, part)
		mxMove(t, state, away(t)+"/store")
		refused(t, w, state+"/gate-adjudication/"+part, changed)
		admitted(t, w, state+"/gate-adjudication/"+partKept)
	})
	t.Run("another project's file through a link whose target passes through its state directory", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", shard, mxKept, mxChanged)
		mxMove(t, state+"/"+tPlan, away(t)+"/store")
		tPut(t, w.Root+"/B/bs/"+record.OutputName+"/keep", "")
		mxLink(t, state+"/"+tPlan, w.Root+"/B/bs/"+record.OutputName+"/q")
		at := w.Root + "/B/bs/" + record.OutputName + "/q/" + strings.Join(mxShardParts[1:], "/") + "/"
		refused(t, w, at+mxChanged, changed)
		admitted(t, w, at+mxKept)
	})
	t.Run("another project's state directory named and then climbed out of", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", shard, mxKept, mxChanged)
		store := away(t) + "/store"
		mxMove(t, state+"/"+shard, store)
		mxLink(t, store, w.Root+"/B/al")
		refused(t, w, state+"/../al/"+mxChanged, changed)
		admitted(t, w, state+"/../al/"+mxKept)
	})
	t.Run("a .. after a link, where the state directory is spelled under another project that shares the shard", func(t *testing.T) {
		w, _ := basetest.World(t)
		state := mxProject(t, w, "B", shard, mxKept, mxChanged)
		store := away(t) + "/store"
		mxMove(t, state+"/"+shard, store)
		tPut(t, w.Root+"/M/zz/keep", "")
		mxLink(t, store, w.Root+"/M/"+record.OutputName+"/"+shard)
		mxLink(t, w.Root+"/M/zz", w.Root+"/B/k")
		refused(t, w, w.Root+"/B/k/../"+record.OutputName+"/"+shard+"/"+mxChanged, changed)
		refused(t, w, w.Root+"/M/"+record.OutputName+"/"+shard+"/"+mxChanged, "cannot be established")
	})
	t.Run("a state directory spelled through a link to the project, its planning directory a link", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "plan", linked: "plan"})
		const unplaced = "cannot be established"
		through := w.Root + "/d/" + record.OutputName + "/" + shard + "/"
		tPut(t, tState(w)+"/"+shard+"/late.md", mxMarked("late\n"))
		refused(t, w, through+"late.md", unplaced)
		refused(t, w, w.Root+"/c/"+record.OutputName+"/"+shard+"/late.md", unplaced)
		tPut(t, tState(w)+"/"+shard+"/lost.md", mxMarked("new\n"))
		tRow(t, w, programSeal(record.OutputName+"/"+shard+"/lost.md", "/gone", ProgramWait, Sha([]byte(mxMarked("old\n"))), ""))
		refused(t, w, through+"lost.md", unplaced)
		refused(t, w, through+mxChanged, changed)
		in := w
		in.Cwd = w.Root + "/d"
		refused(t, in, record.OutputName+"/"+shard+"/late.md", unplaced)
	})
	t.Run("a row whose own name is a link that cannot be followed is a fault", func(t *testing.T) {
		w, _ := basetest.World(t)
		far := away(t)
		target := tPut(t, far+"/t.md", mxMarked("old\n"))
		f := tState(w) + "/" + shard + "/x.md"
		tPut(t, tState(w)+"/"+shard+"/keep", "")
		mxLink(t, target, far+"/lock/l")
		mxLink(t, far+"/lock/l", f)
		if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("the seal: %+v %v", rec, err)
		}
		tPut(t, target, mxMarked("new\n"))
		refused(t, w, target, changed)
		if err := os.Chmod(far+"/lock", 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(far+"/lock", 0o755) })
		_, err := AdmitMarker(w, []string{target})
		tFault(t, "the file the row leads to, named directly", err, CauseEnvironment)
	})
	t.Run("a link to a sealed file that cannot be followed is a fault", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		f := tState(w) + "/" + shard + "/" + mxChanged
		mxLink(t, f, w.Root+"/fl/"+mxChanged)
		refused(t, w, w.Root+"/fl/"+mxChanged, changed)
		w.FS = mxRefusing{FS: w.FS, under: f}
		_, err := AdmitMarker(w, []string{w.Root + "/fl/" + mxChanged})
		tFault(t, "the link, its file refused", err, CauseEnvironment)
		_, err = Check(w, tState(w), []string{w.Root + "/fl/" + mxChanged})
		tFault(t, "the comparison of the link, its file refused", err, CauseEnvironment)
		// With no row to lead to the file either, the link alone cannot be followed.
		v, _ := mxWorld(t, mxLayout{name: "no link"})
		g := tPut(t, tState(v)+"/"+shard+"/norow.md", mxMarked("new\n"))
		mxLink(t, g, v.Root+"/fl/norow.md")
		v.FS = mxRefusing{FS: v.FS, under: g}
		_, err = Check(v, tState(v), []string{v.Root + "/fl/norow.md"})
		tFault(t, "the comparison of a link to a file with no row, its file refused", err, CauseEnvironment)
	})
	t.Run("a ledger that cannot be read admits no marker under the state directory", func(t *testing.T) {
		w, direct := mxWorld(t, mxLayout{name: "inside", linked: "shard-inside"})
		tPut(t, record.ArtifactLedgerPath(w), "{torn\n")
		_, err := AdmitMarker(w, []string{direct + "/" + mxChanged})
		tFault(t, "the directory the shard link leads to, named directly", err, CauseLedger)
	})
	t.Run("a link that stands for the file", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		f := tState(w) + "/" + shard + "/"
		mxLink(t, f+mxChanged, f+"other.md")
		refused(t, w, f+"other.md", changed)
		mxLink(t, f+mxChanged, w.Root+"/fl/"+mxChanged)
		refused(t, w, w.Root+"/fl/"+mxChanged, changed)
		mxLink(t, f+mxKept, w.Root+"/fl/"+mxKept)
		admitted(t, w, w.Root+"/fl/"+mxKept)
		for _, p := range []string{f + "other.md", w.Root + "/fl/" + mxChanged} {
			if got, err := Check(w, tState(w), []string{p}); err != nil || got[0].Status != StatusMismatch {
				t.Errorf("the comparison of %s: %v %+v", p, err, got)
			}
		}
	})
	t.Run("a sealed file that is a link, named by the file it leads to", func(t *testing.T) {
		w, _ := basetest.World(t)
		target := tPut(t, away(t)+"/t.md", mxMarked("old\n"))
		f := tState(w) + "/" + shard + "/x.md"
		tPut(t, tState(w)+"/"+shard+"/keep", "")
		mxLink(t, target, f)
		rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent})
		if err != nil || rec.Status != RecordAppended {
			t.Fatalf("the seal of %s: %+v %v", f, rec, err)
		}
		admitted(t, w, target)
		tPut(t, target, mxMarked("new\n"))
		refused(t, w, target, changed)
		refused(t, w, f, changed)
	})
	t.Run("a row whose directory cannot be searched is a fault, never a row of another file", func(t *testing.T) {
		w, _ := mxWorld(t, mxLayout{name: "no link"})
		far := away(t)
		at := tState(w) + "/" + shard
		if err := os.Rename(at, far+"/store"); err != nil {
			t.Fatal(err)
		}
		mxLink(t, far+"/store", far+"/lock/l")
		mxLink(t, far+"/lock/l", at)
		if err := os.Chmod(far+"/lock", 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(far+"/lock", 0o755) })
		_, err := AdmitMarker(w, []string{far + "/store/" + mxChanged})
		tFault(t, "the directory named directly", err, CauseEnvironment)
		if err := os.Chmod(far+"/lock", 0o755); err != nil {
			t.Fatal(err)
		}
		refused(t, w, far+"/store/"+mxChanged, changed)
	})
}

// mxRefusing is a file system whose Lstat refuses every path under one directory, as the path resolver
// may for a directory it cannot tell the names of; every other answer is the real one.
type mxRefusing struct {
	base.FS
	under string
}

func (f mxRefusing) Lstat(p string) (base.Info, error) {
	if p == f.under || strings.HasPrefix(p, f.under+"/") {
		return base.Info{}, errors.New("refused by the test")
	}
	return f.FS.Lstat(p)
}

// A path the resolver refuses is a Fault in every verb, never a softer answer.
func TestResolverRefusal(t *testing.T) {
	shard := strings.Join(mxShardParts, "/")
	w, _ := mxWorld(t, mxLayout{name: "no link"})
	dir := tState(w) + "/" + shard
	f := dir + "/" + mxKept
	refusing := w
	refusing.FS = mxRefusing{FS: w.FS, under: dir}

	if _, err := Check(refusing, tState(w), []string{f}); err == nil {
		t.Errorf("Check answers for a file that cannot be placed")
	}
	_, err := AdmitMarker(refusing, []string{f})
	tFault(t, "AdmitMarker", err, CauseEnvironment)
	_, err = AdmitMarker(refusing, []string{dir + "/zz/../" + mxKept})
	tFault(t, "AdmitMarker, a path with a .. in it", err, CauseEnvironment)
	if rec, err := RecordTool(refusing, tState(w), ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err == nil {
		t.Errorf("RecordTool answers for a file that cannot be placed: %+v", rec)
	}
	if rec, err := Record(refusing, tState(w), ProgramWait, Sha([]byte("x")), f); err == nil {
		t.Errorf("Record answers for a file that cannot be placed: %+v", rec)
	}
	var out, errOut strings.Builder
	cli := refusing
	cli.Stdout, cli.Stderr = &out, &errOut
	if res := runCheck(cli, []string{f}); res.Exit != 2 {
		t.Errorf("seal check: exit %d, %q %q", res.Exit, out.String(), errOut.String())
	}
	if res := runRecord(cli, []string{ProgramWait, Sha([]byte("x")), f}); res.Exit != 2 {
		t.Errorf("seal record: exit %d, %q", res.Exit, errOut.String())
	}

	// What is not there is no refusal: a state directory whose parent does not exist, a file whose
	// directory does not exist.
	if _, err := Check(w, w.Root+"/nowhere/"+record.OutputName, []string{f}); err != nil {
		t.Errorf("Check with a state directory whose parent does not exist: %v", err)
	}
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: dir + "/nodir/x/y.md", AgentID: tAgent}); err != nil || rec.Status != RecordNotRecorded {
		t.Errorf("RecordTool for a file whose directory does not exist: %+v %v", rec, err)
	}

	// A state directory that is not there, under a directory the resolver refuses.
	gone := w
	gone.FS = mxRefusing{FS: w.FS, under: w.Root + "/elsewhere"}
	if _, err := Check(gone, w.Root+"/elsewhere/"+record.OutputName, []string{f}); err == nil {
		t.Errorf("Check answers for a state directory whose parent cannot be resolved")
	}
	if rec, err := RecordTool(gone, w.Root+"/elsewhere/"+record.OutputName, ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err == nil {
		t.Errorf("RecordTool answers for a state directory whose parent cannot be resolved: %+v", rec)
	}
}

// A file of the sealed set whose row cannot be established is refused however a link names it: a link
// to its directory, to a directory above it, or to the file, whose target reads through the state
// directory.
func TestFileNamedThroughALinkIntoTheStateDirectory(t *testing.T) {
	basetest.Beside(t)
	shard := strings.Join(mxShardParts, "/")
	rest := strings.Join(mxShardParts[1:], "/")
	refused := func(t *testing.T, w base.World, p string) {
		t.Helper()
		if adm, err := AdmitMarker(w, []string{p}); err != nil || adm[0].Admitted {
			t.Errorf("%s: admitted (%v)", p, err)
		}
	}
	for _, linked := range []string{"plan", "shard"} {
		t.Run("the "+linked+" directory a link", func(t *testing.T) {
			w, _ := mxWorld(t, mxLayout{name: linked, linked: linked})
			tPut(t, tState(w)+"/"+shard+"/late.md", mxMarked("late\n"))
			tPut(t, tState(w)+"/"+shard+"/lost.md", mxMarked("new\n"))
			tRow(t, w, programSeal(record.OutputName+"/"+shard+"/lost.md", "/gone", ProgramWait, Sha([]byte(mxMarked("old\n"))), ""))
			for _, f := range []string{"late.md", "lost.md"} {
				mxLink(t, tState(w)+"/"+shard+"/"+f, w.Root+"/fl/"+f)
				refused(t, w, tState(w)+"/"+shard+"/"+f)
				refused(t, w, w.Root+"/a/sh/"+f)
				refused(t, w, w.Root+"/a/pl/"+rest+"/"+f)
				refused(t, w, w.Root+"/a/st/"+shard+"/"+f)
				refused(t, w, w.Root+"/fl/"+f)
				mxLink(t, w.Root+"/a/sh", w.Root+"/two/"+f+".d")
				refused(t, w, w.Root+"/two/"+f+".d/"+f)
			}
		})
	}
	t.Run("a part outside the planning directory", func(t *testing.T) {
		away := t.TempDir()
		w, _ := basetest.World(t)
		tPut(t, tState(w)+"/planning-artifacts/keep", "")
		tPut(t, tState(w)+"/gate-adjudication/late.part-1of2.jsonl", mxMarked("late\n"))
		mxMove(t, tState(w)+"/gate-adjudication", away+"/ga")
		mxLink(t, tState(w)+"/gate-adjudication", w.Root+"/g")
		mxLink(t, w.Root, w.Root+"/d")
		refused(t, w, tState(w)+"/gate-adjudication/late.part-1of2.jsonl")
		refused(t, w, w.Root+"/g/late.part-1of2.jsonl")
		refused(t, w, w.Root+"/d/"+record.OutputName+"/gate-adjudication/late.part-1of2.jsonl")
	})
}

// A row whose tree is spelled otherwise than the comparison resolves it is still the file's row: the file
// edited after that seal is refused, and the file as sealed matches.
func TestRowRootSpelledOtherwise(t *testing.T) {
	shard := strings.Join(mxShardParts, "/")
	for _, sp := range []struct{ name, root string }{
		{"through a link to the tree", "/d"},
		{"with a dot step", "/."},
		{"with a doubled slash", "//"},
		{"through a directory and back", "/" + record.OutputName + "/.."},
		{"through a link and a dot step", "/d/./"},
	} {
		t.Run(sp.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			mxLink(t, w.Root, w.Root+"/d")
			root := w.Root + sp.root
			sealed := mxMarked("old\n")
			f := tPut(t, tState(w)+"/"+shard+"/x.md", sealed)
			tRow(t, w, programSeal(tPath(w, f), root, ProgramWait, Sha([]byte(sealed)), ""))
			if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusMatch {
				t.Fatalf("the file as sealed: %v %+v", err, got)
			}
			if adm, err := AdmitMarker(w, []string{f}); err != nil || !adm[0].Admitted {
				t.Errorf("the file as sealed: %v %+v", err, adm)
			}
			tPut(t, f, mxMarked("new\n"))
			if got, err := Check(w, tState(w), []string{f}); err != nil || got[0].Status != StatusMismatch {
				t.Errorf("the file edited after its seal: %v %+v", err, got)
			}
			if adm, err := AdmitMarker(w, []string{f}); err != nil || adm[0].Admitted || !strings.Contains(adm[0].Text, "changed after its last sealed write") {
				t.Errorf("the file edited after its seal: %v %+v", err, adm)
			}
		})
	}
}

// The path is spelled under two directories of the ledger's name, and a ".." after a link takes the system
// to a third one, which holds the file and has no row for it.
func TestInnerStateDirectorySpelledOnly(t *testing.T) {
	basetest.Beside(t)
	shard, out := strings.Join(mxShardParts, "/"), record.OutputName
	for _, c := range []struct {
		name string
		same bool   // the inner directory is a link to the outer one
		row  string // the tree of the file's row in the inner directory's ledger; "" for no row
		want string
	}{
		{"the inner one is the outer one, no row", true, "", "cannot be established"},
		{"the inner one is the outer one, a row whose tree is gone", true, "/gone", "cannot be established"},
		{"the inner one is its own, the file's row differs", false, "own", "changed after its last sealed write"},
		{"the inner one is its own, no row", false, "", "cannot be established"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			outer, third := w.Root+"/X/"+out, w.Root+"/Z/"+out
			inner, root := outer+"/in/"+out, w.Root+"/X/"+out+"/in"
			tPut(t, outer+"/"+tPlan+"/keep", "")
			tPut(t, third+"/"+tPlan+"/keep", "")
			tPut(t, w.Root+"/Z/zz/keep", "")
			tPut(t, third+"/"+shard+"/x.md", mxMarked("new\n"))
			mxLink(t, w.Root+"/Z/zz", outer+"/in/k")
			if c.same {
				mxLink(t, outer, inner)
				root = w.Root + "/X"
			} else {
				tPut(t, inner+"/"+tPlan+"/keep", "")
			}
			mxLink(t, third+"/"+shard, inner+"/"+shard)
			if c.row != "" {
				if c.row != "own" {
					root = c.row
				}
				at := w
				at.Root = outer + "/in"
				tRow(t, at, programSeal(out+"/"+shard+"/x.md", root, ProgramWait, Sha([]byte(mxMarked("old\n"))), ""))
			}
			adm, err := AdmitMarker(w, []string{outer + "/in/k/../" + out + "/" + shard + "/x.md"})
			if err != nil || adm[0].Admitted || !strings.Contains(adm[0].Text, c.want) {
				t.Errorf("want a refusal saying %q: %v %+v", c.want, err, adm)
			}
		})
	}
}
