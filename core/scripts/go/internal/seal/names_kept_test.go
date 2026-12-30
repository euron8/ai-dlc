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

// Each call resolves several paths from the root, or one path several times. That the root lists the first name of
// them all is asked of it once in a call, and again in the next call; a call that takes several files asks once for the
// state directory and once for each file, and AdmitMarker once for the links on the way and once for each state directory.
func TestACallAsksADirectoryOnce(t *testing.T) {
	const text, prog = "finding\n" + seatMarker + "review code-reviewer\n", "round-merge"
	sha := Sha([]byte(text))
	for _, c := range []struct {
		name string
		asks int
		call func(w base.World, state, file, review string) error
	}{
		{"AdmitMarker", 2, func(w base.World, _, file, _ string) error { _, err := AdmitMarker(w, []string{file}); return err }},
		{"Check", 2, func(w base.World, state, file, _ string) error { _, err := Check(w, state, []string{file}); return err }},
		{"NewestRow", 1, func(w base.World, state, file, _ string) error { _, _, err := NewestRow(w, state, file); return err }},
		{"LastToolRow", 2, func(w base.World, state, file, _ string) error {
			_, err := LastToolRow(w, state, []string{file})
			return err
		}},
		{"FirstToolTime", 1, func(w base.World, state, _, _ string) error { _, _, err := FirstToolTime(w, state); return err }},
		{"ProgramRow", 2, func(w base.World, state, file, _ string) error {
			_, err := ProgramRow(w, state, prog, []string{file})
			return err
		}},
		{"Record", 1, func(w base.World, state, file, _ string) error {
			_, err := Record(w, state, prog, sha, file)
			return err
		}},
		{"RecordReview", 1, func(w base.World, state, _, review string) error {
			place := ReviewPlace{File: review, Top: w.Root, Rel: tReviewRel("f.md"), State: state}
			_, err := RecordReview(w, state, prog, sha, place)
			return err
		}},
		{"RecordFor", 1, func(w base.World, state, file, _ string) error {
			_, err := RecordFor(w, state, prog, sha, file, record.ArtifactSeal{Path: tPath(w, file), Root: w.Root})
			return err
		}},
		{"RecordTool", 1, func(w base.World, state, file, _ string) error {
			_, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: file, AgentID: tAgent})
			return err
		}},
		{"ReviewLocate", 1, func(w base.World, _, _, review string) error { _, err := ReviewLocate(w, review); return err }},
		{"ReviewShard", 1, func(w base.World, _, _, review string) error { _, err := ReviewShard(w, review, false); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			file, review := tPut(t, tShard(w, "a.md"), text), tPut(t, tReviewShard(w.Root, "f.md"), text)
			tRow(t, w, tAgentRow(w, file, text))
			asks, f := failAt(w, func(q string) bool { return q == "list /" }, 1<<30, false)
			for call := 1; call <= 2; call++ {
				if err := c.call(asks, tState(w), file, review); err != nil {
					t.Fatal(err)
				}
				if f.asked != call*c.asks {
					t.Fatalf("after call %d the root was listed %d times, want %d in each call", call, f.asked, c.asks)
				}
			}
		})
	}
}

// renaming gives a directory its other spelling at the first question about that spelling, as another program would.
type renaming struct {
	base.FS
	from, to string
	done     bool
}

func (r *renaming) Lstat(p string) (base.Info, error) {
	if p == r.to && !r.done {
		r.done = true
		if err := os.Rename(r.from, r.to); err != nil {
			return base.Info{}, err
		}
	}
	return r.FS.Lstat(p)
}

// The one row is of b.md, under another spelling of its directory, with other bytes. In the middle of the call the
// directory takes that spelling: while a.md is judged, or while b.md is judged in the first of two state directories that
// are one under two names. b.md is still found to be the row's.
func TestARenameInTheMiddleOfACallIsSeen(t *testing.T) {
	const body, changed = "finding\n", "a Write/Edit whose seal has not landed yet" // mismatchText's words
	for _, c := range []struct {
		name string
		call func(t *testing.T, w base.World, files []string) (found bool, err error)
	}{
		{"AdmitMarker", func(_ *testing.T, w base.World, files []string) (bool, error) {
			got, err := AdmitMarker(w, files)
			return err == nil && got[0].Admitted && !got[1].Admitted && strings.Contains(got[1].Text, changed), err
		}},
		{"AdmitMarker, one file and two state directories", func(t *testing.T, w base.World, files []string) (bool, error) {
			link := filepath.Join(t.TempDir(), "way")
			if err := os.Symlink(w.Root, link); err != nil {
				return false, err
			}
			got, err := AdmitMarker(w, []string{filepath.Join(link, tPath(w, files[1]))})
			return err == nil && !got[0].Admitted && strings.Contains(got[0].Text, changed), err
		}},
		{"Check", func(_ *testing.T, w base.World, files []string) (bool, error) {
			got, err := Check(w, tState(w), files)
			return err == nil && got[0].Status == StatusNone && got[1].Status == StatusMismatch, err
		}},
		{"LastToolRow", func(_ *testing.T, w base.World, files []string) (bool, error) {
			got, err := LastToolRow(w, tState(w), files)
			return err == nil && !got[0].Has && got[1].Has && got[1].Row.Actor == ActorSession, err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			shards := filepath.Join(tState(w), tPlan, "s3", "shards")
			var files []string
			for _, n := range []string{"a.md", "b.md"} {
				files = append(files, tPut(t, filepath.Join(shards, "Heron", n), mxMarked(body)))
			}
			if _, err := os.Lstat(filepath.Join(shards, "heron")); err != nil {
				t.Skip("this disk opens a directory by its stored name alone: it has no other spelling")
			}
			tRow(t, w, record.ArtifactSeal{
				Path:  strings.Replace(tPath(w, files[1]), "Heron", "heron", 1),
				Actor: ActorSession, Tool: "Write", SHA256: Sha([]byte("other\n")),
			})
			r := &renaming{FS: w.FS, from: filepath.Join(shards, "Heron"), to: filepath.Join(shards, "heron")}
			w.FS = r
			found, err := c.call(t, w, files)
			if names, lerr := os.ReadDir(shards); lerr != nil || len(names) != 1 || names[0].Name() != "heron" {
				t.Fatalf("the directory was not renamed: %v, %v", names, lerr)
			}
			if err != nil || !r.done || !found {
				t.Errorf("renamed %v, b.md found to be the row's %v, %v", r.done, found, err)
			}
		})
	}
}
