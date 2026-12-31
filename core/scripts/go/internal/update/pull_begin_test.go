package update

import (
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullStart is the start of a step whose commits do not matter.
func pullStart(w base.World, lock bool) (*pullRun, error) {
	p, gitDir, err := pullProject(w)
	if err != nil {
		return nil, err
	}
	return pullBegin(w, pullPair{proj: p, gitDir: gitDir}, lock)
}

func TestPullBegin(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	c.SetNow(time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC))
	refused := func(what string, exit int) {
		t.Helper()
		_, err := pullStart(w, true)
		var r *pullRefused
		if !errors.As(err, &r) || !strings.HasPrefix(r.What, what) || r.Exit != exit {
			t.Errorf("want %s, exit %d: %v", what, exit, err)
		}
	}
	first, err := pullStart(w, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "run-20270102T030405Z-" + strconv.Itoa(w.Pid); first.Name != want {
		t.Errorf("the run's name %q, not %q", first.Name, want)
	}
	lock := first.GitDir + "/ai-dlc-pull/driver.go.lock"
	if _, err := os.Stat(lock); err == nil {
		t.Error("a step that does not write took the lock")
	}
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	runs := func() int {
		names, _ := os.ReadDir(first.GitDir + "/ai-dlc-pull")
		return len(names)
	}
	before := runs()
	pullTestFiles(t, w, lock, map[string]string{"pid": "4242\n"})
	c.SetAlive(4242, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	refused("apply-running pid=4242 lock="+lock, 1)
	pullTestFiles(t, w, lock, map[string]string{"pid": "not a pid\n"})
	refused("driver-lock", 2)
	if runs() != before {
		t.Error("a refused step left a directory")
	}
	// A holder that is gone is taken over.
	pullTestFiles(t, w, lock, map[string]string{"pid": "4243\n"})
	second, err := pullStart(w, true)
	if err != nil {
		t.Fatal(err)
	}
	if second.Name != first.Name+".2" {
		t.Errorf("the second run in one second is %q", second.Name)
	}
	if text, _ := os.ReadFile(lock + "/pid"); string(text) != strconv.Itoa(w.Pid)+"\n" {
		t.Errorf("the lock holds %q", text)
	}
}

func TestPullStatusNow(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	p, err := ProjOpen(w, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	pullTestFiles(t, w, w.Root, map[string]string{"a": "1\r\n", "\"q": "1\n", "t\tb": "1\n", "n\nl": "1\n", "gone": "1\n", ".gitattributes": "a text\n", ".gitignore": "ign/\n*.o\n"})
	pullTestGit(t, w, "add", "-A")
	pullTestGit(t, w, "commit", "-q", "-m", "one")
	pullTestFiles(t, w, w.Root, map[string]string{"a": "2\r\n", "\"q": "2\n", "t\tb": "2\n", "n\nl": "2\n", "new": "x\n", "ign/f": "", "x.o": ""})
	if err := os.Remove(w.Root + "/gone"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", w.Root+"/link"); err != nil {
		t.Fatal(err)
	}
	pullTestGit(t, w, "add", "link")
	rows, err := pullStatusNow(p, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r.Path] = r.XY + " " + r.Work
	}
	two := projBlobID([]byte("2\n"))
	want := map[string]string{"a": " M " + projBlobID([]byte("2\r\n")), "\"q": " M " + two, "t\tb": " M " + two, "n\nl": " M " + two, "gone": " D -", "link": "A  -", "new": "?? -"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if text := pullTestGit(t, w, "cat-file", "blob", projBlobID([]byte("2\r\n"))); text != "2\r\n" {
		t.Errorf("the stored file is %q", text)
	}
	if ign, err := pullIgnoredNow(p); err != nil || !reflect.DeepEqual(ign, []string{"ign/", "x.o"}) {
		t.Errorf("ignored: %q %v", ign, err)
	}
	for rel, want := range map[string]string{"a": projBlobID([]byte("2\r\n")), "gone": "-", "link": "L:a", "ign": "?"} {
		if got, err := pullHeld(p, rel); err != nil || got != want {
			t.Errorf("%s holds %q, not %q (%v)", rel, got, want, err)
		}
	}
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if len(c.Argv) > 1 && c.Argv[1] == "hash-object" {
			out.Exit = 1
		}
		return out
	}
	if p, err = ProjOpen(w, w.Root); err != nil {
		t.Fatal(err)
	}
	if _, err := pullStatusNow(p, true); err == nil {
		t.Error("files that could not be stored were passed over")
	}
}

func TestPullBatch(t *testing.T) {
	basetest.Beside(t)
	long := strings.Repeat("x", 60_000)
	rows := []pullStatusRow{{Path: long}, {Path: "a"}, {Path: long}, {Path: long + long}}
	for _, c := range []struct {
		at   []int
		want int
	}{{[]int{0, 1, 2}, 2}, {[]int{3, 1}, 1}, {[]int{1}, 1}, {[]int{0, 1}, 2}} {
		if got := pullBatch(rows, c.at); got != c.want {
			t.Errorf("%v: %d, not %d", c.at, got, c.want)
		}
	}
	for text, want := range map[string]int{"12\n": 12, "": 0, "0\n": 0, "1 2\n": 0, "-1\n": 0, "99999999999999999999\n": 0} {
		if n, ok := pullPidParse([]byte(text)); ok != (want > 0) || (ok && n != want) {
			t.Errorf("%q: %d %v", text, n, ok)
		}
	}
	if _, err := pullIgnoredParse([]byte("!! a")); err == nil {
		t.Error("a list cut short was read")
	}
	if got, err := pullIgnoredParse([]byte("R  new\x00!! old\x00!! x/\x00")); err != nil || !reflect.DeepEqual(got, []string{"x/"}) {
		t.Errorf("%q %v", got, err)
	}
}
