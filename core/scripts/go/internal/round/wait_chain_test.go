package round

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const waitChainTestShell = 900002

func waitChainTestWorld(t *testing.T) (base.World, *basetest.Control, time.Time) {
	w, c := basetest.World(t, basetest.Ppid(waitChainTestShell))
	now := time.Now()
	c.SetNow(now)
	c.SetEnv("TZ", "UTC")
	started := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	c.SetAlive(waitChainTestShell, started)
	return w, c, started
}

func TestWaitChainSecondWaitOfOneShell(t *testing.T) {
	for _, state := range []string{"", "elsewhere"} {
		w, c, started := waitChainTestWorld(t)
		c.SetEnv(waitStateName(), state)
		if waitChainCheck(w, 600) {
			t.Error("the first wait is chained")
		}
		marker := waitCounterDir(w) + "/" + waitChainName(waitChainTestShell)
		if got, want := waitLeaseTestGet(marker), strconv.FormatInt(w.Now().Unix(), 10)+" Thu Jan 2 03:04:05 2020"; got != want {
			t.Errorf("the marker is %q, want %q", got, want)
		}
		c.Advance(24 * time.Hour) // at any age
		if !waitChainCheck(w, 600) {
			t.Error("the second wait is not chained")
		}
		if got := waitLeaseTestGet(marker); !waitHasPrefix(got, strconv.FormatInt(w.Now().Unix(), 10)+" ") {
			t.Errorf("the second wait left the marker %q", got)
		}
		c.SetAlive(waitChainTestShell, started.Add(time.Second))
		if waitChainCheck(w, 600) {
			t.Error("a later process under the same id chains")
		}
		if c.Stderr() != "" {
			t.Errorf("said %q", c.Stderr())
		}
	}
}

func TestWaitChainShellThatCannotBeRead(t *testing.T) {
	for _, tc := range []struct {
		what string
		set  func(w *base.World, c *basetest.Control)
	}{
		{"no parent", func(w *base.World, c *basetest.Control) { w.Ppid = 0 }},
		{"parent gone", func(w *base.World, c *basetest.Control) { c.SetDead(waitChainTestShell) }},
		{"start not known", func(w *base.World, c *basetest.Control) { c.SetAlive(waitChainTestShell, time.Time{}) }},
	} {
		w, c, _ := waitChainTestWorld(t)
		tc.set(&w, c)
		for i := 0; i < 2; i++ {
			if waitChainCheck(w, 600) {
				t.Errorf("%s: call %d is chained", tc.what, i+1)
			}
		}
		if n := strings.Count(c.Stderr(), "NOTE: "); n != 2 {
			t.Errorf("%s: %d notes: %q", tc.what, n, c.Stderr())
		}
		if _, err := os.Stat(waitCounterDir(w) + "/" + waitChainName(0)); err == nil {
			t.Errorf("%s: a marker for no process", tc.what)
		}
	}
}

func TestWaitChainMarkerOfOneField(t *testing.T) {
	w, _, _ := waitChainTestWorld(t)
	waitLeaseTestPut(t, waitCounterDir(w)+"/"+waitChainName(waitChainTestShell), strconv.FormatInt(w.Now().Unix(), 10))
	if waitChainCheck(w, 600) {
		t.Error("a marker with no start chains")
	}
}

func TestWaitChainOldMarkersGo(t *testing.T) {
	w, c, started := waitChainTestWorld(t)
	dir := waitCounterDir(w) + "/"
	old := w.Now().Add(-661 * time.Second)
	c.SetAlive(100001, started)
	c.SetAlive(100002, started.Add(time.Hour))
	for name, tc := range map[string]struct {
		text string
		old  bool
		kept bool
	}{
		waitChainName(100001): {"1000 Thu Jan 2 03:04:05 2020", true, true},  // the shell is still running
		waitChainName(100002): {"1000 Thu Jan 2 03:04:05 2020", true, false}, // its id is a later process's
		waitChainName(100003): {"1000 Thu Jan 2 03:04:05 2020", true, false}, // it is gone
		waitChainName(100004): {"1000", true, false},                         // it says no start
		waitChainName(100005): {"1000 Thu Jan 2 03:04:05 2020", false, true}, // gone, not old yet
		waitChainHead + "x":   {"1000 Thu Jan 2 03:04:05 2020", true, false}, // names no process
		"12345.since":         {"1000", true, true},                          // no marker
	} {
		waitLeaseTestPut(t, dir+name, tc.text)
		if tc.old {
			if err := os.Chtimes(dir+name, old, old); err != nil {
				t.Fatal(err)
			}
		}
		defer func() {
			if _, err := os.Stat(dir + name); (err == nil) != tc.kept {
				t.Errorf("%s (%q): kept %v, want %v", name, tc.text, err == nil, tc.kept)
			}
		}()
	}
	waitChainCheck(w, 600)
}
