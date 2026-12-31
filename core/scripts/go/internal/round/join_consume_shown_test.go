package round

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A pre-repair copy that cannot be looked at, and the directory of the copies that will not go, are named quoted.
func TestJoinWlConsumeUnlookedShown(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/d\u2028"
	joinRulingTestPut(t, dir+"/.before/st", "x\n")
	unlooked := w
	unlooked.FS = &joinUnlookedFS{FS: w.FS, fail: "lstat " + dir + "/.before/st", spell: func(p string) string { return p }}
	err := joinWlConsume(unlooked, joinWlSpent{dir: dir, copies: []string{".before/st"}})
	if want := "the pre-repair copy " + strconv.Quote(dir+"/.before/st") + " cannot be looked at: "; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("a copy:\n got %v\nwant %q", err, want)
	}
	other := w.Root + "/e\u2028"
	if err := os.MkdirAll(other+"/.before", 0o755); err != nil {
		t.Fatal(err)
	}
	denied := w
	denied.FS = joinWlDenied{w.FS}
	err = joinWlConsume(denied, joinWlSpent{dir: other, copies: []string{".before/gone"}})
	if want := "cannot remove " + strconv.Quote(other+"/.before") + ": "; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("the directory of the copies:\n got %v\nwant %q", err, want)
	}
}
