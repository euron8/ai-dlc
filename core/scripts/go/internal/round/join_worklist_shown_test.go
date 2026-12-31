package round

import (
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// joinWlDenied is a World's files with every removal refused.
type joinWlDenied struct{ base.FS }

func (joinWlDenied) Remove(p string) error {
	return &fs.PathError{Op: "remove", Path: p, Err: fs.ErrPermission}
}

// Each error of a worklist quotes the directory, manifest or record it names.
func TestJoinWorklistErrorsShown(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/d\u2028"
	q := strconv.Quote
	says := func(label string, w base.World, at, rec, want string) {
		t.Helper()
		_, err := JoinWorklist(w, at, rec, true)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s:\n got %v\nwant %q", label, err, want)
		}
	}
	says("no repair dir", w, dir, "", "no repair dir at "+q(dir))
	joinRulingTestPut(t, dir+"/x", "")
	says("no record", w, dir, "r\u2028.md", "no record at "+q(w.Root+"/r\u2028.md"))
	joinRulingTestPut(t, dir+"/.subject", "")
	says("a split with no part", w, dir, "", q(dir+"/.subject")+" names no part")
	joinRulingTestPut(t, dir+"/.subject", "part\n")
	says("a split that cannot be read", w, dir, "", q(dir+"/.subject")+": ")
	other := w.Root + "/m\u2028"
	joinRulingTestPut(t, other+"/sections/.manifest", "document\t\n")
	says("a manifest with no document", w, other, "", q(other+"/sections/.manifest")+" names no document")
	joinRulingTestPut(t, other+"/sections/.manifest", "part\n")
	says("a manifest that cannot be read", w, other, "", q(other+"/sections/.manifest")+": ")
	unlooked := w
	unlooked.FS = &joinUnlookedFS{FS: w.FS, fail: "stat " + dir, spell: func(p string) string { return p }}
	says("a dir that cannot be looked at", unlooked, dir, "", q(dir)+" cannot be looked at: ")
	unlooked.FS = &joinUnlookedFS{FS: w.FS, fail: "stat " + w.Root + "/r\u2028.md", spell: func(p string) string { return p }}
	says("a record that cannot be looked at", unlooked, dir, "r\u2028.md", q(w.Root+"/r\u2028.md")+" cannot be looked at: ")
	joinRulingTestPut(t, dir+"/.before/st", "x\n")
	denied := w
	denied.FS = joinWlDenied{w.FS}
	err := joinWlConsume(denied, joinWlSpent{dir: dir, copies: []string{".before/st"}})
	if err == nil || !strings.Contains(err.Error(), "cannot remove the pre-repair copy "+q(dir+"/.before/st")+": ") {
		t.Errorf("a copy that will not go: %v", err)
	}
}
