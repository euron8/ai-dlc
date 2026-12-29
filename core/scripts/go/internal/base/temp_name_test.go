package base

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTempNames(t *testing.T) {
	for _, c := range []struct {
		name string
		temp bool   // git ignores it
		leaf string // the file it is written for; "" for none
	}{
		{".a.md.ai-dlc-tmp42", true, "a.md"},
		{"..beat.ai-dlc-tmp1", true, ".beat"},
		{".a.ai-dlc-tmp1.ai-dlc-tmp2", true, "a.ai-dlc-tmp1"}, // a write to a name that is one itself
		{"\xff.ai-dlc-tmp7", true, ""},
		{".\xff.ai-dlc-tmp7", true, "\xff"},
		{"x.lock.ai-dlc-tmp-dead.77", true, ""},
		{".a.ai-dlc-tmp7.md", true, ""},
		{".a.md.ai-dlc-tmp", false, ""},
		{"..ai-dlc-tmp5", true, ""},
		{".ai-dlc-tmp5", true, ""},
		{"a.md.ai-dlc-tmp42", true, ""},
		{".ai-dlc-tmpl.md", false, ""},
		{".a.ai-dlc-tmpl.ai-dlc-tmp3", true, "a.ai-dlc-tmpl"},
		{"ai-dlc-tmp42", false, ""},
		{".a.md.AI-DLC-TMP42", false, ""},
		{".a.md.ai-dlc-tmp\u0664", false, ""}, // a digit outside ASCII
		{".a.md.tmp42", false, ""},
		{".notes.tmp2.md", false, ""},
		{"yarn.lock.break", false, ""},
		{"", false, ""},
	} {
		if got := IsTempName(c.name); got != c.temp {
			t.Errorf("%q: a temporary name: %v", c.name, got)
		}
		leaf, ok := TempFileOf(c.name)
		if leaf != c.leaf || ok != (c.leaf != "") {
			t.Errorf("%q: written for %q (%v), want %q", c.name, leaf, ok, c.leaf)
		}
	}
}

// The name a write really makes is one of those: read from the error of a write that finds a directory there.
func TestWriteFileNamesItsTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, "x.md"), 0o755))
	err := OSFS(dir).WriteFile("x.md", nil, 0o644)
	link, is := err.(*os.LinkError)
	if !is {
		t.Fatalf("a write over a directory: %v", err)
	}
	if leaf, ok := TempFileOf(filepath.Base(link.Old)); !ok || leaf != "x.md" || !IsTempName(filepath.Base(link.Old)) {
		t.Errorf("it was written through %q", link.Old)
	}
}

// While a dead holder's lock is cleared, its directory stands under a temporary name, and the file breakers take turns
// on under the name every release has: a program of another release waits on the same file.
func TestLockBreakNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the.lock")
	plantLock(t, dir, deadPid(t))
	old := lockTookPause
	defer func() { lockTookPause = old }()
	var there []string
	lockTookPause = func() { there = listNames(t, filepath.Dir(dir)) }
	unlock, err := OSLock(os.Getpid(), osAliveTest)(LockSpec{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if len(there) != 2 || !IsTempName(there[0]) || there[1] != "the.lock.break" {
		t.Errorf("beside the lock while it is cleared: %q", there)
	}
	if left := listNames(t, filepath.Dir(dir)); len(left) != 0 {
		t.Errorf("left: %q", left)
	}
}

func osAliveTest(pid int) (time.Time, bool) { return time.Time{}, pid == os.Getpid() }
