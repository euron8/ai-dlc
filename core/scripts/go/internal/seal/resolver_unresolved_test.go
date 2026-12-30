package seal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// What the seal answers when a path is asked for by another name than the stored one, and when the stored
// name cannot be resolved. Each row holds the answer the release before this resolver gave (0.1440.0, where
// every name came back as asked), taken by running this file there. A row fails when that answer was strict
// and the answer now is not. An answer that changed is written "<then> -> <now>", and each is held exactly.

// rOtherName is a name that is not the stored name and opens, in dir, what the stored name opens there;
// "" when this disk has none.
func rOtherName(t *testing.T, dir, stored string) string {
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

const rStoredAlone = "on this disk a name opens by its stored name alone, so no other name can be asked for"

// rOther is a stored path with one of its names replaced by another name: the last one that has any, or
// with only set, the last one alone. It skips the row on a disk with none.
func rOther(t *testing.T, stored string, only bool) string {
	t.Helper()
	tail := ""
	for at := stored; at != "/" && at != "."; at = filepath.Dir(at) {
		if o := rOtherName(t, filepath.Dir(at), filepath.Base(at)); o != "" {
			return filepath.Dir(at) + "/" + o + tail
		}
		if only {
			break
		}
		tail = "/" + filepath.Base(at) + tail
	}
	t.Skip(rStoredAlone)
	return ""
}

// rRename makes another name the stored one.
func rRename(t *testing.T, stored string) {
	t.Helper()
	if err := os.Rename(stored, rOther(t, stored, true)); err != nil {
		t.Fatal(err)
	}
}

// rAt is the World with its root and working directory asked for as root.
func rAt(w base.World, root string) base.World {
	w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
	return w
}

func rSay(w base.World, verb string, args ...string) string {
	res := base.Call(w, verb, args...)
	switch res.Exit {
	case 0:
		return strings.TrimRight("exit 0 "+res.Values["row"], " ")
	case 1:
		return "exit 1"
	}
	return "exit 2 " + res.Values["cause"]
}

func rCheck(w base.World, file string) string { return rSay(w, CheckVerb, file) }

// rRecord is what one recording of text for file comes to, in rSay's words. A file the state directory does not
// hold and that reads as a review shard is placed and recorded as one.
func rRecord(w base.World, text, file string) string {
	state, sha := record.OutputDir(w), Sha([]byte(text))
	rec, err := Record(w, state, "merge", sha, file)
	if err == nil && rec.Status == RecordNotRecorded {
		if phys, named, perr := physicalNamed(w, file); perr == nil && (looksReview(phys) || looksReview(named)) {
			var loc ReviewPlace
			if loc, err = ReviewLocate(w, file); err == nil {
				rec, err = RecordReview(w, state, "merge", sha, loc)
			}
		}
	}
	switch {
	case err != nil:
		return "exit 2 " + CauseOf(err)
	case rec.Status == RecordNotRecorded:
		return "exit 2 " + CauseUsage
	case rec.Status == RecordMoved:
		return "exit 1"
	}
	return "exit 0"
}

// rTool is RecordTool's answer. A write that is left with no row is the quiet one: nothing refuses it.
func rTool(w base.World, state, file string) string {
	rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: file, AgentID: tAgent})
	if err != nil {
		return "fault " + CauseOf(err)
	}
	if rec.Status == RecordAppended {
		return "recorded"
	}
	return "no row"
}

func rAdmit(w base.World, file string) string {
	got, err := AdmitMarker(w, []string{file})
	switch {
	case err != nil:
		return "fault " + CauseOf(err)
	case got[0].Admitted:
		return "admitted"
	}
	return "refused"
}

func rStatus(w base.World, state, file string) string {
	got, err := Check(w, state, []string{file})
	if err != nil {
		return "fault " + CauseOf(err)
	}
	if got[0].Status == StatusMismatch {
		return "refused"
	}
	return got[0].Status
}

func rStrict(answer string) bool {
	for _, s := range []string{"none", "exit 0 none", "nothing", "exit 1", "exit 2", "fault", "refused", "recorded", "row seen", "the older row", "the session's", "not attested"} {
		if strings.HasPrefix(answer, s) {
			return true
		}
	}
	return false
}

// rHold compares an answer with the one the same row had when names came back as asked.
func rHold(t *testing.T, before, got string) {
	t.Helper()
	before, want, changed := strings.Cut(before, " -> ")
	if !changed {
		want = before
	}
	if got != want {
		t.Errorf("before %q, now %q, want %q", before, got, want)
	}
	switch {
	case got == before:
		t.Logf("before %q, now %q: no change", before, got)
	case rStrict(before) && !rStrict(got), before == "nothing" && got == "row seen", before == "no row" && got == "recorded": // a new row replaces one that refuses
		t.Errorf("before %q, now %q: softer", before, got)
	default:
		t.Logf("before %q, now %q: changed, not softer", before, got)
	}
}

func rClear(t *testing.T, w base.World) {
	t.Helper()
	if err := os.Remove(record.ArtifactLedgerPath(w)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func rClose(t *testing.T, dir string) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("every directory can be listed by this user")
	}
	if err := os.Chmod(dir, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

const rSealed, rEdited = "sealed\n", "edited\n"

// The reported defect: the shard is changed after its seal, the ledger row's root and the check's root are
// the same other name.
func TestOtherNameReported(t *testing.T) {
	t.Run("root as asked, row as asked", func(t *testing.T) {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), rEdited)
		asked := rAt(w, rOther(t, w.Root, false))
		row := tAgentRow(w, f, rSealed)
		row.Root = asked.Root
		tRow(t, w, row)
		res := base.Call(asked, CheckVerb, tShard(asked, "a.md"))
		t.Logf("exit %d, printed %q, findings %+v", res.Exit, strings.ReplaceAll(string(res.Printed), asked.Root, "<root as asked>"), res.Findings)
		rHold(t, "exit 1", rCheck(asked, tShard(asked, "a.md")))
	})
}

// `seal check` of a shard changed after its seal: every way to ask for the root and for the file, against a
// ledger row with its root and its path as stored or by another name. One digit a cell, the exit; the
// cells are root stored with path (stored, directory by another name, last name by another name), then
// root by another name with the same three.
func TestOtherNameCheckRows(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ root, file, before string }{
		{"stored", "as root", "100100"},
		{"stored", "root stored", "100100"},
		{"stored", "root other", "000100"},
		{"stored", "directory other", "010010"},
		{"stored", "planning other", "000000"},
		{"stored", "last other", "001001"},
		{"stored", "link", "000100"},
		{"other", "as root", "100100"},
		{"other", "root stored", "100000"},
		{"other", "root other", "100100"},
		{"other", "directory other", "010010"},
		{"other", "planning other", "000000"},
		{"other", "last other", "001001"},
		{"other", "link", "100100"},
		{"link", "as root", "100100"},
		{"link", "root stored", "100000"},
		{"link", "root other", "100100"},
		{"link", "directory other", "010010"},
		{"link", "planning other", "000000"},
		{"link", "last other", "001001"},
		{"link", "link", "100100"},
	} {
		t.Run("root "+c.root+", file "+c.file, func(t *testing.T) {
			w, _ := basetest.World(t)
			f := tPut(t, tShard(w, "a.md"), rEdited)
			other := rOther(t, w.Root, false)
			rel := tPath(w, f)
			dir := tPath(w, rOther(t, filepath.Dir(f), true)) + "/a.md"
			plan := tPath(w, rOther(t, filepath.Join(tState(w), tPlan), true)) + "/s3/shards/arch-p1/a.md"
			last := tPath(w, rOther(t, f, true))
			// A link whose text holds the root's other name.
			if err := os.Symlink(filepath.Join(other, record.OutputName, tPlan, "s3"), w.Root+"/Lane"); err != nil {
				t.Fatal(err)
			}
			at := w
			switch c.root {
			case "other":
				at = rAt(w, other)
			case "link":
				way := filepath.Join(t.TempDir(), "Way.In")
				if err := os.Symlink(other, way); err != nil {
					t.Fatal(err)
				}
				at = rAt(w, way)
			}
			file := map[string]string{
				"as root": at.Root + "/" + rel, "root stored": f, "root other": other + "/" + rel,
				"directory other": at.Root + "/" + dir, "planning other": at.Root + "/" + plan,
				"last other": at.Root + "/" + last, "link": at.Root + "/Lane/shards/arch-p1/a.md",
			}[c.file]
			got := ""
			for _, root := range []string{w.Root, other} {
				for _, path := range []string{rel, dir, last} {
					rClear(t, w)
					row := tAgentRow(w, f, rSealed)
					row.Path, row.Root = path, root
					tRow(t, w, row)
					got += rCheck(at, file)[5:6]
				}
			}
			t.Logf("before %s, now %s", c.before, got)
			if got != "111111" { // the shard is changed: however it is asked for, it is refused
				t.Errorf("exits before %s, now %s", c.before, got)
			}
		})
	}
}

// The other reads and writes of the state directory's ledger.
func TestOtherNameState(t *testing.T) {
	basetest.Beside(t)
	type world struct {
		w, at base.World // at is w asked for by another name
		f     string     // the shard, by its stored name
	}
	seal := func(t *testing.T, x world, path, root, actor, text string) {
		t.Helper()
		row := tAgentRow(x.w, x.f, text)
		row.Path, row.Root, row.Actor = path, root, actor
		tRow(t, x.w, row)
	}
	seen := func(ok bool, err error) string {
		switch {
		case err != nil:
			return "fault " + CauseOf(err)
		case ok:
			return "row seen"
		}
		return "nothing seen"
	}
	attested := func(w base.World, file string) string {
		got, err := ProgramRow(w, tState(w), "merge", []string{file})
		switch {
		case err != nil:
			return "fault " + CauseOf(err)
		case got[0].Status == AttestAttested:
			return "attested"
		}
		return "not attested: " + got[0].Status
	}
	// alpha puts a shard in a sprint directory whose stored name has another name, and gives it by both.
	alpha := func(t *testing.T, x world, text string) (stored, asked string) {
		t.Helper()
		sprint := filepath.Join(tState(x.w), tPlan, "s3-Alpha")
		stored = tPut(t, sprint+"/shards/arch-p1/a.md", text)
		return stored, filepath.Dir(sprint) + "/s3-alpha/shards/arch-p1/a.md"
	}
	for _, c := range []struct {
		name, before string
		run          func(t *testing.T, x world) string
	}{
		{"check, the row as asked, its two last directories gone", "exit 1", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			seal(t, x, tPath(x.w, asked), x.w.Root, ActorAgent, rSealed)
			if err := os.RemoveAll(filepath.Dir(filepath.Dir(stored))); err != nil {
				t.Fatal(err)
			}
			return rCheck(x.w, asked)
		}},
		{"newest row, the row as asked, its two last directories gone", "row seen", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			seal(t, x, tPath(x.w, asked), x.w.Root, ActorAgent, rSealed)
			os.RemoveAll(filepath.Dir(filepath.Dir(stored)))
			_, ok, err := NewestRow(x.w, tState(x.w), asked)
			return seen(ok, err)
		}},
		{"check, an older row with the root as stored and the path as asked, a newer one as stored that fits", "exit 1", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			seal(t, x, tPath(x.w, asked), x.w.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, stored), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.at, x.at.Root+"/"+tPath(x.w, asked))
		}},
		{"last tool row, the session's with the root as stored and the path as asked, a newer agent's as stored", "the session's", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			seal(t, x, tPath(x.w, asked), x.w.Root, ActorSession, rEdited)
			seal(t, x, tPath(x.w, stored), x.w.Root, ActorAgent, rEdited)
			got, err := LastToolRow(x.at, tState(x.at), []string{x.at.Root + "/" + tPath(x.w, asked)})
			if err == nil && got[0].Row.Actor == ActorSession {
				return "the session's"
			}
			return seen(err == nil && got[0].Has, err)
		}},
		{"check, an older row through a link whose text is as asked, a newer one as stored that fits", "exit 1", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			link := filepath.Join(tState(x.w), tPlan, "s4")
			if err := os.Symlink(filepath.Dir(filepath.Dir(filepath.Dir(asked))), link); err != nil {
				t.Fatal(err)
			}
			seal(t, x, tPath(x.w, link+"/shards/arch-p1/a.md"), x.w.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, stored), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.w, asked)
		}},
		{"check, last name by another name, a row as stored that fits", "exit 0 none", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.w, rOther(t, x.f, true))
		}},
		{"near miss: check, last name by another name, a row as asked that fits", "exit 0 match", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.w, o)
		}},
		{"newest row, last name by another name, a row as stored that fits", "nothing", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			_, ok, err := NewestRow(x.w, tState(x.w), rOther(t, x.f, true))
			if !ok && err == nil {
				return "nothing"
			}
			return seen(ok, err)
		}},
		{"last tool row, last name by another name, an agent's as stored", "nothing", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			got, err := LastToolRow(x.w, tState(x.w), []string{rOther(t, x.f, true)})
			if err == nil && !got[0].Has {
				return "nothing"
			}
			return seen(err == nil, err)
		}},
		{"check, a link in the shard's place that leads nowhere, by another name", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			os.Remove(x.f)
			if err := os.Symlink("nowhere", x.f); err != nil {
				t.Fatal(err)
			}
			return rCheck(x.w, rOther(t, x.f, true))
		}},
		{"newest row, the planning directory by another name, a row as stored that fits", "nothing", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			plan := filepath.Join(tState(x.w), tPlan)
			_, ok, err := NewestRow(x.w, tState(x.w), rOther(t, plan, true)+strings.TrimPrefix(x.f, plan))
			if !ok && err == nil {
				return "nothing"
			}
			return seen(ok, err)
		}},
		{"an edited shard, recorded by a program under another last name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			rRecord(x.w, rEdited, rOther(t, x.f, true))
			return rCheck(x.w, x.f)
		}},
		{"an edited shard, recorded by a program with the planning directory by another name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			plan := filepath.Join(tState(x.w), tPlan)
			rRecord(x.w, rEdited, rOther(t, plan, true)+strings.TrimPrefix(x.f, plan))
			return rCheck(x.w, x.f)
		}},
		{"an edited shard, written by a tool under another last name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			rTool(x.w, tState(x.w), rOther(t, x.f, true))
			return rCheck(x.w, x.f)
		}},
		{"an edited shard, written by a tool under another name of the root, then checked as stored", "exit 0 match -> exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			rTool(x.at, tState(x.at), x.at.Root+"/"+tPath(x.w, x.f))
			return rCheck(x.w, x.f)
		}},
		{"a shard recorded by another last name and checked by it", "exit 0 match", func(t *testing.T, x world) string {
			rRecord(x.w, rEdited, rOther(t, x.f, true))
			return rCheck(x.w, rOther(t, x.f, true))
		}},
		{"record by another last name", "exit 0, path as asked", func(t *testing.T, x world) string {
			got := rRecord(x.w, rEdited, rOther(t, x.f, true))
			if data, err := os.ReadFile(record.ArtifactLedgerPath(x.w)); err != nil || !strings.Contains(string(data), `"`+tPath(x.w, x.f)+`"`) {
				t.Logf("the row does not carry the stored path: %s %v", data, err)
				return got + ", path as asked"
			}
			return got
		}},
		{"program row as asked, a newer one by it as stored that does not fit", "not attested: differs", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ProgramActor+"merge", rEdited)
			tPut(t, x.f, rSealed)
			if got := rRecord(x.w, rSealed, o); got != "exit 0" {
				t.Fatalf("the record: %s", got)
			}
			tPut(t, x.f, rEdited)
			return attested(x.w, o)
		}},
		{"program row as asked that fits, a newer one by it under the stored path that does not", "attested -> not attested: differs", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ProgramActor+"merge", rEdited)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ProgramActor+"merge", rSealed)
			return attested(x.w, o)
		}},
		{"an edited shard, written by a tool by a relative path, the root by another name: the row's root", "as asked", func(t *testing.T, x world) string {
			rTool(x.at, tState(x.at), tPath(x.w, x.f))
			data, err := os.ReadFile(record.ArtifactLedgerPath(x.w))
			if err != nil || !strings.Contains(string(data), `"`+x.at.Root+`"`) {
				return "not as asked"
			}
			return "as asked"
		}},
		{"an edited shard, written by a tool and checked under another last name", "exit 0 match -> exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			o := rOther(t, x.f, true)
			rTool(x.w, tState(x.w), o)
			return rCheck(x.w, o)
		}},
		{"last tool row, last name by another name, the session's as stored", "nothing -> the session's", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorSession, rEdited)
			got, err := LastToolRow(x.w, tState(x.w), []string{rOther(t, x.f, true)})
			switch {
			case err == nil && !got[0].Has:
				return "nothing"
			case err == nil && got[0].Row.Actor == ActorSession:
				return "the session's"
			}
			return seen(err == nil, err)
		}},
		{"last tool row, a row through a link whose text is as asked, the shard gone", "row seen", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			link := filepath.Join(tState(x.w), tPlan, "s4")
			if err := os.Symlink(filepath.Dir(filepath.Dir(filepath.Dir(asked))), link); err != nil {
				t.Fatal(err)
			}
			seal(t, x, tPath(x.w, link+"/shards/arch-p1/a.md"), x.w.Root, ActorAgent, rSealed)
			os.Remove(stored)
			got, err := LastToolRow(x.w, tState(x.w), []string{asked})
			if err == nil && !got[0].Has {
				return "nothing"
			}
			return seen(err == nil, err)
		}},
		{"last tool row, a row through a link whose text is as asked, the shard a link into a directory that is not there", "row seen", func(t *testing.T, x world) string {
			stored, asked := alpha(t, x, rEdited)
			link := filepath.Join(tState(x.w), tPlan, "s4")
			if err := os.Symlink(filepath.Dir(filepath.Dir(filepath.Dir(asked))), link); err != nil {
				t.Fatal(err)
			}
			seal(t, x, tPath(x.w, link+"/shards/arch-p1/a.md"), x.w.Root, ActorAgent, rSealed)
			os.Remove(stored)
			if err := os.Symlink("gone/a.md", stored); err != nil {
				t.Fatal(err)
			}
			got, err := LastToolRow(x.w, tState(x.w), []string{asked})
			if err == nil && !got[0].Has {
				return "nothing"
			}
			return seen(err == nil, err)
		}},
		{"check, a row of a link to the shard, all by the same other name of the root", "exit 0 match", func(t *testing.T, x world) string {
			link := filepath.Dir(x.f) + "/link.md"
			if err := os.Symlink("a.md", link); err != nil {
				t.Fatal(err)
			}
			seal(t, x, tPath(x.w, link), x.at.Root, ActorAgent, rEdited)
			return rCheck(x.at, x.at.Root+"/"+tPath(x.w, x.f))
		}},
		{"near miss: check, an older row as stored that does not fit and a newer one as asked that does", "exit 0 match", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rEdited)
			return rCheck(x.at, x.at.Root+"/"+tPath(x.w, x.f))
		}},
		{"an edited shard, recorded by a program under another name of the root, then checked as stored", "exit 0 match -> exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			rRecord(x.at, rEdited, x.at.Root+"/"+tPath(x.w, x.f))
			return rCheck(x.w, x.f)
		}},
		{"near miss: program row as asked, a newer one by it as stored that fits", "attested", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ProgramActor+"merge", rEdited)
			rRecord(x.w, rEdited, o)
			return attested(x.w, o)
		}},
		{"check, an older row as asked and a newer one as stored that fits", "exit 0 match -> exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"check, an older row as asked that fits and a newer one as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rEdited)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"check, last name by another name, an older row as asked and a newer one as stored that fits", "exit 1", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.w, o)
		}},
		{"check, both rows fit", "exit 0 match", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rEdited)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"newest row, an older row as asked and a newer one as stored that fits", "row seen -> the older row", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			row, ok, err := NewestRow(x.at, tState(x.at), tShard(x.at, "a.md"))
			if err == nil && ok && row.SHA256 == Sha([]byte(rSealed)) {
				return "the older row"
			}
			return seen(ok, err)
		}},
		{"last tool row, the session's as asked and a newer agent's as stored", "row seen -> the session's", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorSession, rEdited)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rEdited)
			got, err := LastToolRow(x.at, tState(x.at), []string{tShard(x.at, "a.md")})
			if err == nil && got[0].Row.Actor == ActorSession {
				return "the session's"
			}
			return seen(err == nil && got[0].Has, err)
		}},
		{"check, a directory stored by a name outside the sealed set, asked for by one inside it", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ActorAgent, rSealed)
			rRename(t, filepath.Dir(filepath.Dir(x.f)))
			return rCheck(x.w, x.f)
		}},
		{"newest row, root as asked", "row seen", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			_, ok, err := NewestRow(x.at, tState(x.at), tShard(x.at, "a.md"))
			return seen(ok, err)
		}},
		{"last tool row the session's, root as asked", "row seen", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorSession, rEdited)
			got, err := LastToolRow(x.at, tState(x.at), []string{tShard(x.at, "a.md")})
			return seen(err == nil && got[0].Has, err)
		}},
		{"last tool row the session's, path as asked", "row seen", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, o), x.w.Root, ActorSession, rEdited)
			got, err := LastToolRow(x.w, tState(x.w), []string{o})
			return seen(err == nil && got[0].Has, err)
		}},
		{"first tool time, root as asked", "row seen", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			_, ok, err := FirstToolTime(x.at, tState(x.at))
			return seen(ok, err)
		}},
		{"program row, last name by another name, row as stored", "not attested: none", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ProgramActor+"merge", rEdited)
			return attested(x.w, rOther(t, x.f, true))
		}},
		{"program row, last name by another name, an older row as stored fits and a newer as asked does not", "not attested: differs", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tPath(x.w, x.f), x.w.Root, ProgramActor+"merge", rEdited)
			seal(t, x, tPath(x.w, o), x.w.Root, ProgramActor+"merge", rSealed)
			return attested(x.w, o)
		}},
		{"program row, file's root by another name", "not attested: none", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ProgramActor+"merge", rEdited)
			return attested(x.w, tShard(x.at, "a.md"))
		}},
		{"program row, World's root by another name, file as stored", "not attested: none", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.w.Root, ProgramActor+"merge", rEdited)
			return attested(x.at, x.f)
		}},
		{"record, file's root by another name", "exit 2 usage", func(t *testing.T, x world) string {
			return rRecord(x.w, rEdited, tShard(x.at, "a.md"))
		}},
		{"record, World's root by another name, file as stored", "exit 2 usage", func(t *testing.T, x world) string {
			return rRecord(x.at, rEdited, x.f)
		}},
		{"record, both by the same other name", "exit 0", func(t *testing.T, x world) string {
			return rRecord(x.at, rEdited, tShard(x.at, "a.md"))
		}},
		{"record then edit then check, all by the same other name", "exit 1", func(t *testing.T, x world) string {
			tPut(t, x.f, rSealed)
			if got := rRecord(x.at, rSealed, tShard(x.at, "a.md")); got != "exit 0" {
				t.Fatalf("the record: %s", got)
			}
			tPut(t, x.f, rEdited)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"record by another name, then edit, then check as stored", "exit 1", func(t *testing.T, x world) string {
			tPut(t, x.f, rSealed)
			if got := rRecord(x.at, rSealed, tShard(x.at, "a.md")); got != "exit 0" {
				t.Fatalf("the record: %s", got)
			}
			tPut(t, x.f, rEdited)
			return rCheck(x.w, x.f)
		}},
		{"record as stored, then edit, then check by another name", "exit 1", func(t *testing.T, x world) string {
			tPut(t, x.f, rSealed)
			if got := rRecord(x.w, rSealed, x.f); got != "exit 0" {
				t.Fatalf("the record: %s", got)
			}
			tPut(t, x.f, rEdited)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"tool write, file's root by another name", "recorded", func(t *testing.T, x world) string {
			return rTool(x.w, tState(x.w), tShard(x.at, "a.md"))
		}},
		{"tool write, planning directory by another name", "no row", func(t *testing.T, x world) string {
			return rTool(x.w, tState(x.w), rOther(t, filepath.Join(tState(x.w), tPlan), true)+strings.TrimPrefix(x.f, filepath.Join(tState(x.w), tPlan)))
		}},
		{"tool write, a directory stored by a name outside the sealed set, asked for by one inside it", "recorded", func(t *testing.T, x world) string {
			rRename(t, filepath.Dir(filepath.Dir(x.f)))
			return rTool(x.w, tState(x.w), x.f)
		}},
		{"tool write, another tree whose state directory is stored by another name", "recorded", func(t *testing.T, x world) string {
			far := base.World{Root: filepath.Join(x.w.Root, "Kestrel")}
			f := tPut(t, tShard(far, "a.md"), rSealed)
			rRename(t, tState(far))
			return rTool(x.w, tState(x.w), f)
		}},
		{"tool write by another name, then edit, then check by it", "exit 1", func(t *testing.T, x world) string {
			tPut(t, x.f, rSealed)
			if got := rTool(x.at, tState(x.at), tShard(x.at, "a.md")); got != "recorded" {
				t.Fatalf("the write: %s", got)
			}
			tPut(t, x.f, rEdited)
			return rCheck(x.at, tShard(x.at, "a.md"))
		}},
		{"the check a caller makes with only the state directory and the file as asked, root as asked", "refused", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			return rStatus(x.w, tState(x.at), tShard(x.at, "a.md"))
		}},
		{"the check a caller makes with only the state directory as asked, the file as stored, root as asked", "unsealed -> refused", func(t *testing.T, x world) string {
			seal(t, x, tPath(x.w, x.f), x.at.Root, ActorAgent, rSealed)
			return rStatus(x.w, tState(x.at), x.f)
		}},
		{"a state directory named by a step out of it, by another name", "fault usage", func(t *testing.T, x world) string {
			return rStatus(x.w, rOther(t, tState(x.w), true)+"/"+tPlan+"/..", x.f)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			x := world{w: w, f: tPut(t, tShard(w, "a.md"), rEdited)}
			x.at = rAt(w, rOther(t, w.Root, false))
			rHold(t, c.before, c.run(t, x))
		})
	}
}

// A review shard in a second worktree: the file, its worktree, the row and the main checkout, each by
// another name.
func TestOtherNameReview(t *testing.T) {
	basetest.Beside(t)
	type world struct {
		w, at base.World
		wt    string
		f     string
	}
	seal := func(t *testing.T, x world, path, root, text string) {
		t.Helper()
		tRow(t, x.w, record.ArtifactSeal{Path: path, Root: root, Actor: ActorAgent, AgentID: tAgent, Tool: "Write", SHA256: Sha([]byte(text))})
	}
	// gitText gives the worktree a git file whose text holds the main checkout's other name.
	gitText := func(t *testing.T, x world) {
		t.Helper()
		data, err := os.ReadFile(x.wt + "/.git")
		if err != nil || !strings.Contains(string(data), x.w.Root) {
			t.Fatalf("the worktree's git file: %q %v", data, err)
		}
		tPut(t, x.wt+"/.git", strings.Replace(string(data), x.w.Root, x.at.Root, 1))
	}
	rel := tReviewRel("f.md")
	for _, c := range []struct {
		name, before string
		run          func(t *testing.T, x world) string
	}{
		{"check, worktree by another name, row as stored, bytes unchanged", "exit 2 environment", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rEdited)
			return rCheck(x.w, tReviewShard(rOther(t, x.wt, true), "f.md"))
		}},
		{"check, worktree by another name, row as asked, bytes changed", "exit 2 environment", func(t *testing.T, x world) string {
			o := rOther(t, x.wt, true)
			seal(t, x, rel, o, rSealed)
			return rCheck(x.w, tReviewShard(o, "f.md"))
		}},
		{"check, last name by another name, row as stored, bytes unchanged", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rEdited)
			return rCheck(x.w, rOther(t, x.f, true))
		}},
		{"check, last name by another name, row as asked, bytes changed", "exit 1", func(t *testing.T, x world) string {
			o := rOther(t, x.f, true)
			seal(t, x, tReviewRel(filepath.Base(o)), x.wt, rSealed)
			return rCheck(x.w, o)
		}},
		{"check, the tree's first directory by another name, bytes changed", "exit 0 -> exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			top := rOther(t, x.wt+"/"+strings.Split(rel, "/")[0], true)
			return rCheck(x.w, top+rel[strings.Index(rel, "/"):])
		}},
		{"check, the tree's first directory stored by another name, asked for as a review shard, bytes changed", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			rRename(t, x.wt+"/"+strings.Split(rel, "/")[0])
			return rCheck(x.w, x.f)
		}},
		{"check, World's root by another name, bytes changed", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			return rCheck(x.at, x.f)
		}},
		{"check, git's text holds the main checkout's other name, bytes changed", "exit 1", func(t *testing.T, x world) string {
			gitText(t, x)
			seal(t, x, rel, x.wt, rSealed)
			return rCheck(x.w, x.f)
		}},
		{"the comparison a caller makes, the tree's first directory by another name, a row that fits", "fault usage", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rEdited)
			top := rOther(t, x.wt+"/"+strings.Split(rel, "/")[0], true)
			ans, err := ReviewShard(x.w, top+rel[strings.Index(rel, "/"):], false)
			if err != nil {
				return "fault " + CauseOf(err)
			}
			return ans.Status
		}},
		{"an edited shard, recorded with the tree by another name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			rRecord(x.w, rEdited, rOther(t, x.wt, false)+"/"+rel)
			return rCheck(x.w, x.wt+"/"+rel)
		}},
		{"an edited shard, written by a tool with the tree by another name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			rTool(x.w, tState(x.w), rOther(t, x.wt, false)+"/"+rel)
			return rCheck(x.w, x.wt+"/"+rel)
		}},
		{"an edited shard of the main checkout, written by a tool by a relative path, the root by another name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			f := tPut(t, tReviewShard(x.w.Root, "f.md"), rEdited)
			at := rAt(x.w, rOther(t, x.w.Root, false))
			seal(t, x, tPath(x.w, f), x.w.Root, rSealed)
			rTool(at, tState(at), tPath(x.w, f))
			return rCheck(x.w, f)
		}},
		{"an edited shard, recorded under another last name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			rRecord(x.w, rEdited, rOther(t, x.wt+"/"+rel, true))
			return rCheck(x.w, x.wt+"/"+rel)
		}},
		{"an edited shard, written by a tool under another last name, then checked as stored", "exit 1", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rSealed)
			rTool(x.w, tState(x.w), rOther(t, x.wt+"/"+rel, true))
			return rCheck(x.w, x.wt+"/"+rel)
		}},
		{"check, the tree's first directory by another name, a row that fits", "exit 0", func(t *testing.T, x world) string {
			seal(t, x, rel, x.wt, rEdited)
			top := rOther(t, x.wt+"/"+strings.Split(rel, "/")[0], true)
			return rCheck(x.w, top+rel[strings.Index(rel, "/"):])
		}},
		{"record, the tree's first directory by another name", "exit 2 usage", func(t *testing.T, x world) string {
			top := rOther(t, x.wt+"/"+strings.Split(rel, "/")[0], true)
			return rRecord(x.w, rEdited, top+rel[strings.Index(rel, "/"):])
		}},
		{"tool write, the tree's first directory by another name", "no row", func(t *testing.T, x world) string {
			top := rOther(t, x.wt+"/"+strings.Split(rel, "/")[0], true)
			return rTool(x.w, tState(x.w), top+rel[strings.Index(rel, "/"):])
		}},
		{"record, all as stored", "exit 0", func(t *testing.T, x world) string { return rRecord(x.w, rEdited, x.f) }},
		{"record, World's root by another name", "exit 2 usage", func(t *testing.T, x world) string { return rRecord(x.at, rEdited, x.f) }},
		{"record, git's text holds the main checkout's other name", "exit 2 usage", func(t *testing.T, x world) string {
			gitText(t, x)
			return rRecord(x.w, rEdited, x.f)
		}},
		{"record, World's root and git's text by the same other name", "exit 0", func(t *testing.T, x world) string {
			gitText(t, x)
			return rRecord(x.at, rEdited, x.f)
		}},
		{"record, worktree by another name", "exit 2 environment", func(t *testing.T, x world) string {
			return rRecord(x.w, rEdited, tReviewShard(rOther(t, x.wt, true), "f.md"))
		}},
		{"check, a shard of the main checkout, another name above the repository's top, bytes unchanged", "exit 2 environment", func(t *testing.T, x world) string {
			tPut(t, tReviewShard(x.w.Root, "f.md"), rEdited)
			seal(t, x, rel, x.w.Root, rEdited)
			return rCheck(x.at, tReviewShard(x.at.Root, "f.md"))
		}},
		{"the comparison a caller makes of that shard", "fault environment", func(t *testing.T, x world) string {
			tPut(t, tReviewShard(x.w.Root, "f.md"), rEdited)
			seal(t, x, rel, x.w.Root, rEdited)
			ans, err := ReviewShard(x.at, tReviewShard(x.at.Root, "f.md"), false)
			if err != nil {
				return "fault " + CauseOf(err)
			}
			return ans.Status
		}},
		{"record, a shard of the main checkout, another name above the repository's top", "exit 2 environment", func(t *testing.T, x world) string {
			tPut(t, tReviewShard(x.w.Root, "f.md"), rEdited)
			return rRecord(x.at, rEdited, tReviewShard(x.at.Root, "f.md"))
		}},
		{"tool write, worktree by another name", "no row", func(t *testing.T, x world) string {
			return rTool(x.w, tState(x.w), tReviewShard(rOther(t, x.wt, true), "f.md"))
		}},
		{"tool write, the tree's first directory stored by another name", "recorded", func(t *testing.T, x world) string {
			rRename(t, x.wt+"/"+strings.Split(rel, "/")[0])
			return rTool(x.w, tState(x.w), x.f)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, wt := tWorktree(t)
			x := world{w: w, wt: wt}
			x.f = tPut(t, tReviewShard(x.wt, "f.md"), rEdited)
			if err := os.MkdirAll(filepath.Join(tState(w), tPlan), 0o755); err != nil {
				t.Fatal(err)
			}
			x.at = rAt(w, rOther(t, w.Root, false))
			rHold(t, c.before, c.run(t, x))
		})
	}
}

// A shard's name, and the path of its row, with bytes that a separator or a letter could be taken for. Each
// is sealed, then changed; the name beside it that differs in that byte alone has no row.
func TestOddByteNames(t *testing.T) {
	for _, name := range []string{"a\tb.md", "a\nb.md"} { // no row can be told to be such a file's, and none is taken from it
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, name), rSealed)
		if got := rCheck(w, f); got != "exit 2 usage" {
			t.Errorf("%q with no row: %s", name, got)
		}
		tRow(t, w, tAgentRow(w, f, rSealed))
		for _, asked := range []string{f, tPut(t, tShard(w, "a b.md"), rEdited)} {
			if got := rCheck(w, asked); got != "exit 2 ledger" {
				t.Errorf("%q with a row of the path %q: %s", asked, name, got)
			}
		}
	}
	for _, name := range []string{"plain.md", "a\u00a0b.md", "a\u00e9b.md"} {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, name), rSealed)
		tRow(t, w, tAgentRow(w, f, rSealed))
		if got := rCheck(w, f); got != "exit 0 match" {
			t.Errorf("%q as sealed: %s", name, got)
		}
		tPut(t, f, rEdited)
		if got := rCheck(w, f); got != "exit 1" {
			t.Errorf("%q changed: %s", name, got)
		}
		if got := rCheck(w, tPut(t, tShard(w, "a b.md"), rEdited)); got != "exit 0 none" {
			t.Errorf("a name beside %q, with no row: %s", name, got)
		}
		if got := rCheck(w, f+"\x00"); got != "exit 2 environment" {
			t.Errorf("%q and a NUL: %s", name, got)
		}
		if got := rCheck(w, strings.TrimSuffix(f, ".md")+"\xff.md"); got == "exit 0 match" {
			t.Errorf("%q and a byte that is no UTF-8: %s", name, got)
		}
	}
}

// Whether a marked file's marker is admitted.
func TestOtherNameAdmit(t *testing.T) {
	basetest.Beside(t)
	text := "text\n" + seatMarker + "step-3 adversary sha=" + Sha([]byte("text\n")) + "\n"
	for _, c := range []struct {
		name, before string
		run          func(t *testing.T, w base.World, f, other string) string
	}{
		{"root by another name, row as asked, bytes not the row's", "refused", func(t *testing.T, w base.World, f, other string) string {
			row := tAgentRow(w, f, rSealed)
			row.Root = other
			tRow(t, w, row)
			return rAdmit(w, other+"/"+tPath(w, f))
		}},
		{"root by another name, row as stored, bytes not the row's", "refused", func(t *testing.T, w base.World, f, other string) string {
			tRow(t, w, tAgentRow(w, f, rSealed))
			return rAdmit(w, other+"/"+tPath(w, f))
		}},
		{"last name by another name, row as asked, bytes not the row's", "refused", func(t *testing.T, w base.World, f, other string) string {
			o := rOther(t, f, true)
			row := tAgentRow(w, f, rSealed)
			row.Path = tPath(w, o)
			tRow(t, w, row)
			return rAdmit(w, o)
		}},
		{"a row as asked of a tree that is not there", "refused", func(t *testing.T, w base.World, f, other string) string {
			sprint := filepath.Join(tState(w), tPlan, "s3-Alpha")
			tPut(t, sprint+"/shards/arch-p1/a.md", text)
			asked := filepath.Dir(sprint) + "/s3-alpha/shards/arch-p1/a.md"
			row := tAgentRow(w, f, rSealed)
			row.Path, row.Root = tPath(w, asked), w.Root+"/gone"
			tRow(t, w, row)
			return rAdmit(w, asked)
		}},
		{"another tree's state directory by another name, bytes not the row's", "refused", func(t *testing.T, w base.World, f, other string) string {
			far := rAt(w, filepath.Join(w.Root, "Kestrel"))
			g := tPut(t, tShard(far, "a.md"), text)
			tRow(t, far, tAgentRow(far, g, rSealed))
			return rAdmit(w, rOther(t, tState(far), true)+strings.TrimPrefix(g, tState(far)))
		}},
		{"a link into another tree's state directory by another name, bytes not the row's", "admitted -> refused", func(t *testing.T, w base.World, f, other string) string {
			far := rAt(w, filepath.Join(w.Root, "Kestrel"))
			g := tPut(t, tShard(far, "a.md"), text)
			tRow(t, far, tAgentRow(far, g, rSealed))
			if err := os.Symlink(rOther(t, tState(far), true)+"/"+tPlan, w.Root+"/Lane"); err != nil {
				t.Fatal(err)
			}
			return rAdmit(w, w.Root+"/Lane"+strings.TrimPrefix(g, tState(far)+"/"+tPlan))
		}},
		{"a bare marker through a link by another name, the session's ledger holds its row, the other tree's role is closed", "refused", func(t *testing.T, w base.World, f, other string) string {
			return rBareAdmit(t, w, "Run "+oldMarkText+"<shard> when done.\n", false)
		}},
		{"a bare marker through a link to another name of the planning directory, that tree's role is closed", "admitted -> refused", func(t *testing.T, w base.World, f, other string) string {
			return rBareAdmit(t, w, "Run "+oldMarkText+"<shard> when done.\n", true)
		}},
		{"near miss: the same, the other tree's role is open", "admitted", func(t *testing.T, w base.World, f, other string) string {
			return rBareAdmit(t, w, oldFallbackText+"\n", false)
		}},
		{"a step out through a link whose text holds another name, bytes the row's", "refused", func(t *testing.T, w base.World, f, other string) string {
			tRow(t, w, tAgentRow(w, f, text))
			os.Mkdir(w.Root+"/Marlow.Dir", 0o755)
			if err := os.Symlink(other+"/Marlow.Dir", w.Root+"/Lane"); err != nil {
				t.Fatal(err)
			}
			return rAdmit(w, w.Root+"/Lane/../"+tPath(w, f))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			f := tPut(t, tShard(w, "a.md"), text)
			rHold(t, c.before, c.run(t, w, f, rOther(t, w.Root, false)))
		})
	}
}

// rBareAdmit asks for a shard of another tree that ends in a bare marker, through a link whose text holds
// another name of that tree, or with plan of its planning directory. The session's own role file is open, and
// but for plan its ledger holds the shard's row.
func rBareAdmit(t *testing.T, w base.World, role string, plan bool) string {
	t.Helper()
	far := rAt(w, filepath.Join(w.Root, "Kestrel"))
	text := "text\n" + mxBare + "\n"
	g := tPut(t, tShard(far, "a.md"), text)
	if !plan {
		row := tAgentRow(far, g, text)
		row.Root = far.Root
		tRow(t, w, row)
	}
	tPut(t, w.Root+"/core/team-roles/adversary.md", oldFallbackText+"\n")
	tPut(t, far.Root+"/core/team-roles/adversary.md", role)
	to := tState(far) + "/" + tPlan
	if plan {
		to = rOther(t, to, true)
	} else {
		to = rOther(t, far.Root, true) + strings.TrimPrefix(to, far.Root)
	}
	if err := os.Symlink(to+"/s3", w.Root+"/Lane"); err != nil {
		t.Fatal(err)
	}
	return rAdmit(w, w.Root+"/Lane/shards/arch-p1/a.md")
}

// mainInKestrel is a second repository in the project, at Kestrel/main, with one commit and a detached linked worktree outside the project.
var mainInKestrel = basetest.Prepare(func(m *basetest.Making) error {
	at := filepath.Join(m.World.Root, "Kestrel", "main")
	if err := os.MkdirAll(at, 0o755); err != nil {
		return err
	}
	if err := prepGit(m, at, "init", "-q"); err != nil {
		return err
	}
	return prepWorktree(m, at)
})

// A directory that may be entered and not listed: the stored name of what it holds cannot be resolved.
// These rows ask for no other name.
func TestUnresolvedName(t *testing.T) {
	basetest.Beside(t)
	inner := func(w base.World) string { return filepath.Join(w.Root, "Kestrel") }
	for _, c := range []struct {
		name, before string
		run          func(t *testing.T, w base.World) string
	}{
		{"check, a changed shard", "exit 1 -> exit 2 environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tShard(w, "a.md"), rEdited)
			tRow(t, w, tAgentRow(w, f, rSealed))
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rCheck(w, f)
		}},
		{"check, a review shard with no row, no state directory", "exit 1 -> exit 2 environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tReviewShard(w.Root, "f.md"), rEdited)
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rCheck(w, f)
		}},
		{"near miss: the same, listable", "exit 1", func(t *testing.T, w base.World) string {
			return rCheck(w, tPut(t, tReviewShard(w.Root, "f.md"), rEdited))
		}},
		{"check, a review shard with no row, a state directory", "exit 1 -> exit 2 environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tReviewShard(w.Root, "f.md"), rEdited)
			os.MkdirAll(filepath.Join(tState(w), tPlan), 0o755)
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rCheck(w, f)
		}},
		{"admit a bare marker in no state directory, none of the session's", "admitted -> fault environment", func(t *testing.T, w base.World) string {
			f := tPut(t, filepath.Join(w.Root, "Shut", "Notes", "a.md"), "text\n"+mxBare+"\n")
			tPut(t, w.Root+"/core/team-roles/adversary.md", oldFallbackText+"\n")
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rAdmit(w, f)
		}},
		{"near miss: the same marker, listable", "admitted", func(t *testing.T, w base.World) string {
			f := tPut(t, filepath.Join(w.Root, "Shut", "Notes", "a.md"), "text\n"+mxBare+"\n")
			tPut(t, w.Root+"/core/team-roles/adversary.md", oldFallbackText+"\n")
			return rAdmit(w, f)
		}},
		{"tool write of a shard", "recorded -> fault environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tShard(w, "a.md"), rSealed)
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rTool(w, tState(w), f)
		}},
		{"near miss: tool write of a shard, listable", "recorded", func(t *testing.T, w base.World) string {
			return rTool(w, tState(w), tPut(t, tShard(w, "a.md"), rSealed))
		}},
		{"tool write of a shard, then edit, then listable again and checked", "exit 1 -> fault environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tShard(w, "a.md"), rSealed)
			shards := filepath.Dir(filepath.Dir(f))
			rClose(t, shards)
			if got := rTool(w, tState(w), f); rStrict(got) && got != "recorded" {
				return got // the write itself is refused: nothing after it stands on a row
			}
			os.Chmod(shards, 0o755)
			tPut(t, f, rEdited)
			return rCheck(w, f)
		}},
		{"tool write of a review shard whose main checkout is in such a directory", "recorded -> fault environment", func(t *testing.T, _ base.World) string {
			w, _, places := mainInKestrel.Copy(t) // its own state, in place of the row's World
			f := tPut(t, tReviewShard(places["wt"], "f.md"), rSealed)
			rClose(t, inner(w))
			return rTool(w, tState(w), f)
		}},
		{"record of a shard", "exit 0 -> exit 2 environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tShard(w, "a.md"), rEdited)
			rClose(t, filepath.Dir(f))
			return rRecord(w, rEdited, f)
		}},
		{"record of a review shard, a state directory", "exit 0 -> exit 2 environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tReviewShard(w.Root, "f.md"), rEdited)
			os.MkdirAll(filepath.Join(tState(w), tPlan), 0o755)
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rRecord(w, rEdited, f)
		}},
		{"record of a review shard, no state directory", "exit 2 usage", func(t *testing.T, w base.World) string {
			f := tPut(t, tReviewShard(w.Root, "f.md"), rEdited)
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rRecord(w, rEdited, f)
		}},
		{"a state directory that is not there, in such a directory", "none -> fault environment", func(t *testing.T, w base.World) string {
			sub := base.World{Root: inner(w) + "/Finch"}
			os.MkdirAll(sub.Root, 0o755)
			rClose(t, inner(w))
			return rStatus(w, tState(sub), tPut(t, tShard(w, "a.md"), rEdited))
		}},
		{"near miss: the same, listable, for a state directory that is not there", "none", func(t *testing.T, w base.World) string {
			sub := base.World{Root: inner(w) + "/Finch"}
			os.MkdirAll(sub.Root, 0o755)
			return rStatus(w, tState(sub), tPut(t, tShard(w, "a.md"), rEdited))
		}},
		{"tool write in another tree, the session's state directory not there and in such a directory", "recorded -> fault environment", func(t *testing.T, w base.World) string {
			sub := base.World{Root: inner(w) + "/Finch"}
			os.MkdirAll(sub.Root, 0o755)
			rClose(t, inner(w))
			return rTool(w, tState(sub), tPut(t, tShard(w, "a.md"), rSealed))
		}},
		{"admit, the path as it reads is in such a directory, a file of the sealed set", "refused -> fault environment", func(t *testing.T, w base.World) string {
			return rUnresolvedAdmit(t, w, "a.md")
		}},
		{"admit, the path as it reads is in such a directory, a file outside the sealed set", "admitted -> fault environment", func(t *testing.T, w base.World) string {
			return rUnresolvedAdmit(t, w, "a.txt")
		}},
		{"admit, a marked shard whose bytes are not its row's", "refused -> fault environment", func(t *testing.T, w base.World) string {
			f := tPut(t, tShard(w, "a.md"), "text\n"+seatMarker+"step-3 adversary sha="+Sha([]byte("text\n"))+"\n")
			tRow(t, w, tAgentRow(w, f, rSealed))
			rClose(t, filepath.Dir(filepath.Dir(f)))
			return rAdmit(w, f)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			rHold(t, c.before, c.run(t, w))
		})
	}
}

// rUnresolvedAdmit asks for a file by a step out through a link: as it reads the path is under a directory
// that may not be listed, and what the system opens is under one that may.
func rUnresolvedAdmit(t *testing.T, w base.World, name string) string {
	t.Helper()
	shut, open := base.World{Root: filepath.Join(w.Root, "Kestrel")}, base.World{Root: filepath.Join(w.Root, "Marlow.Dir")}
	text := "text\n" + seatMarker + "step-3 adversary\n"
	f := tPut(t, tShard(shut, name), text)
	tPut(t, tShard(open, name), text)
	os.Mkdir(open.Root+"/Finch", 0o755)
	if err := os.Symlink(open.Root+"/Finch", shut.Root+"/Lane"); err != nil {
		t.Fatal(err)
	}
	rClose(t, shut.Root)
	return rAdmit(w, shut.Root+"/Lane/../"+tPath(shut, f))
}
