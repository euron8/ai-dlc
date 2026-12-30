package hooks

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// writeAskedGone answers that nothing is there to the first read of a path that ends in one name.
type writeAskedGone struct {
	base.FS
	end   string
	times int
}

func (f *writeAskedGone) ReadFile(p string) ([]byte, error) {
	if strings.HasSuffix(p, f.end) {
		if f.times++; f.times == 1 {
			return nil, fs.ErrNotExist
		}
	}
	return f.FS.ReadFile(p)
}

// writeAskedOutside is a directory that no repository holds.
func writeAskedOutside(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); !os.IsNotExist(err) {
			t.Fatalf("%s has a .git, or it cannot be looked for (%v): the test's directory is in a repository", d, err)
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

// The recorder asks git which worktree holds a review shard. Where it takes no row, the hook decides whether to say so
// from that same answer, and git is asked no second time.
func TestWriteSealAsksGitOnce(t *testing.T) {
	const shard = "docs" + "/reviews/s3/shards/1-code-review-p1/a.md"
	const top, common, unplaced = "--show-toplevel", "--git-common-dir", " cannot be placed in a git worktree: git cannot name the worktree holding it"
	call := func(t *testing.T, w base.World, file string) string {
		t.Helper()
		a := writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
			"tool_input": map[string]any{"file_path": file}}))
		if a.Deny != "" || a.Allow != "" || a.Context != "" || a.Message != "" || a.Terminal != "" || len(a.Rewrite) > 0 {
			t.Errorf("answered more than feedback: %+v", a)
		}
		return a.Feedback
	}
	said := func(file, why string) string {
		return "AI/DLC content seal: this write of " + file + " was NOT recorded (" + why + "). " +
			"A later check of a file under seal finds no row for the bytes that are on disk now. " +
			"The write itself stands. Report this to the lead; do not add a row by hand.\n"
	}
	count := func(w *base.World) map[string]int {
		asked, run := map[string]int{}, w.Run
		w.Run = func(c base.Cmd) base.Out {
			asked[c.Argv[len(c.Argv)-1]]++
			return run(c)
		}
		return asked
	}
	for _, c := range []struct {
		name string
		make func(t *testing.T, w *base.World) (file, feedback string)
		rows int
		want map[string]int
	}{
		{"no worktree holds the file", func(t *testing.T, w *base.World) (string, string) {
			dir := writeAskedOutside(t)
			writeCorePut(t, dir, shard, "a\n")
			return dir + "/" + shard, said(dir+"/"+shard, dir+"/"+shard+unplaced)
		}, 0, map[string]int{top: 1}},
		{"a review tree that is not the checkout's", func(t *testing.T, w *base.World) (string, string) {
			writeCorePut(t, w.Root, "sample/"+shard, "a\n")
			return "sample/" + shard, ""
		}, 0, map[string]int{top: 1, common: 1}},
		{"a shard by its stored names alone", func(t *testing.T, w *base.World) (string, string) {
			writeCorePut(t, w.Root, shard, "a\n")
			other := strings.Replace(shard, "/shards/", "/SHARDS/", 1)
			if !writeSameLetters(t, *w, shard, other) {
				t.Skip("the disk tells letters apart: the file has no other name")
			}
			return other, said(other, other+" is not under seal")
		}, 0, map[string]int{top: 1, common: 1}},
		{"gone for the recorder, there for the hook", func(t *testing.T, w *base.World) (string, string) {
			writeCorePut(t, w.Root, shard, "a\n")
			gone := &writeAskedGone{FS: w.FS, end: "/a.md"}
			w.FS = gone
			t.Cleanup(func() {
				if gone.times != 1 {
					t.Errorf("the file was read %d times, want the one read that finds nothing", gone.times)
				}
			})
			return shard, said(shard, w.Root+"/"+shard+" is not a file that is there")
		}, 0, map[string]int{top: 1, common: 1}},
		{"a recorded shard", func(t *testing.T, w *base.World) (string, string) {
			writeCorePut(t, w.Root, shard, "a\n")
			return shard, ""
		}, 1, map[string]int{top: 1, common: 1}},
		{"git fails", func(t *testing.T, w *base.World) (string, string) {
			writeCorePut(t, w.Root, shard, "a\n")
			w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
			return shard, said(shard, w.Root+"/"+shard+unplaced)
		}, 0, map[string]int{top: 1}},
		// The recorder takes a relative path from the root with no link in it, the hook from the root as it was given:
		// the answer is about another spelling, and the feedback prints the hook's.
		{"a relative path, the root reached through a link", func(t *testing.T, w *base.World) (string, string) {
			dir, link := writeAskedOutside(t), filepath.Join(writeAskedOutside(t), "link")
			writeCorePut(t, dir, shard, "a\n")
			for at, to := range map[string]string{w.Root + "/out": dir, link: w.Root} {
				if err := os.Symlink(to, at); err != nil {
					t.Fatal(err)
				}
			}
			w.Root = link
			if phys, err := base.PhysicalPath(w.FS, "/", link); err != nil || phys == w.Root {
				t.Fatalf("the root %s is its own physical path %s (%v)", w.Root, phys, err)
			}
			return "out/" + shard, said("out/"+shard, link+"/out/"+shard+unplaced)
		}, 0, map[string]int{top: 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := writeWorld(t)
			file, feedback := c.make(t, &w)
			asked := count(&w)
			if got := call(t, w, file); got != feedback {
				t.Errorf("feedback\n%q, want\n%q", got, feedback)
			}
			if n := writeSealRows(t, w); n != c.rows {
				t.Errorf("%d rows, want %d", n, c.rows)
			}
			if !maps.Equal(asked, c.want) {
				t.Errorf("git was asked %v, want %v", asked, c.want)
			}
		})
	}
	t.Run("git does not finish once", func(t *testing.T) {
		w, _ := writeWorld(t)
		writeCorePut(t, w.Root, shard, "a\n")
		run, calls := w.Run, 0
		w.Run = func(c base.Cmd) base.Out {
			if calls++; calls == 1 {
				return base.Out{Exit: -1, Err: base.ErrTimeout}
			}
			return run(c)
		}
		asked := count(&w)
		if got, want := call(t, w, shard), said(shard, w.Root+"/"+shard+unplaced); got != want {
			t.Errorf("feedback\n%q, want\n%q", got, want)
		}
		if n := writeSealRows(t, w); n != 0 || !maps.Equal(asked, map[string]int{top: 1}) {
			t.Errorf("the failure: %d rows, git was asked %v", n, asked)
		}
		if got, n := call(t, w, shard), writeSealRows(t, w); got != "" || n != 1 || !maps.Equal(asked, map[string]int{top: 2, common: 1}) {
			t.Errorf("the next write: %q, %d rows, git was asked %v over both", got, n, asked)
		}
	})
}
