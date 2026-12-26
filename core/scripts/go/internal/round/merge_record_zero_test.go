package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Must-not 30, 31, 33: a lead record that holds a zero byte is refused by every verb that reads or writes one, exit 2,
// and stays as it is. The same record without the byte is read and written.
func TestMergeRecordZeroByte(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("pytest", "echo '4 passed'\n")
	path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	sound := "dispatch: " + f.sha + "\nworktree: " + f.tree + "\n"
	for _, v := range []struct {
		name string
		verb func(base.World, []string) base.Result
		args []string
	}{
		{"dispatch", MergeRecordDispatch, []string{"s1-1-1", f.sha}},
		{"partition", MergeRecordPartition, []string{dir}},
		{"run", MergeRecordRun, []string{dir, "--", "./pytest"}},
		{"sprint dispatched", func(w base.World, _ []string) base.Result { return MergeSprintDispatched(w, "1") }, nil},
	} {
		for _, had := range []string{"\x00" + sound, strings.Replace(sound, "dispatch", "disp\x00atch", 1), sound + "note: \x00\n", sound} {
			mergeRecordPut(t, path, had)
			res, out := f.run(v.verb, v.args...)
			if had == sound {
				if res.Exit != 0 {
					t.Errorf("%s, a sound record: %+v %q", v.name, res, out)
				}
				continue
			}
			if b, _ := os.ReadFile(path); res.Exit != 2 || !strings.Contains(out, "holds a zero byte") || string(b) != had {
				t.Errorf("%s, %q: %+v %q, the record %q", v.name, had, res, out, b)
			}
		}
	}
}
