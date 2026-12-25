package record_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestPendingOverlap(t *testing.T) {
	w, c := basetest.World(t)
	dir := filepath.Join(w.Root, "_bmad-output", ".gate-pending")
	h, err := record.PendingMark(w, "recover", "s", "mine")
	if err == nil || h.File != "" || !record.PendingOverlap(w, h) {
		t.Errorf("no state directory: %+v %v; a hold with no marker keeps the long wait", h, err)
	}
	if _, err := os.Stat(filepath.Dir(dir)); err == nil {
		t.Error("the state directory was created")
	}
	os.Mkdir(filepath.Dir(dir), 0o755)
	if h, err := record.PendingMark(w, "recover", "s/x", "mine"); err == nil || h.File != "" {
		t.Errorf("a session id that is no word: %+v", h)
	}
	if h, err = record.PendingMark(w, "recover", "s", "mine"); err != nil {
		t.Fatal(err)
	}
	now := w.Now().Unix()
	if b, _ := os.ReadFile(filepath.Join(dir, "s.mine.recover")); string(b) != fmt.Sprintf("%d %d\n", w.Pid, now) {
		t.Errorf("the marker holds %q", b)
	}
	if record.PendingOverlap(w, h) {
		t.Error("this call's own marker counts")
	}
	c.SetAlive(501, w.Now().Add(-time.Hour))
	c.SetAlive(502, w.Now().Add(time.Hour)) // a later process that was given a dead hook's pid
	for _, m := range []struct {
		name, text string
		want       bool
	}{
		{"s.mine.advisor", fmt.Sprintf("501 %d\n", now), false},
		{"other.b.recover", fmt.Sprintf("501 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("500 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("502 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("501 %d\n", now-305), false},
		{"s.b.recover", "501\n", false},
		{"s.b.recover", fmt.Sprintf("501 %d\n", now-304), true},
		{"s.b.advisor", fmt.Sprintf("501 %d\n", now), true}, // another gate, another call: held all the same
	} {
		file := filepath.Join(dir, m.name)
		protectedPut(t, file, m.text)
		if got := record.PendingOverlap(w, h); got != m.want {
			t.Errorf("%s %q: %v", m.name, m.text, got)
		}
		os.Remove(file)
	}
	protectedPut(t, filepath.Join(dir, "s.b.recover"), fmt.Sprintf("501 %d\n", now))
	if !record.PendingOverlap(w, h) {
		t.Error("a live marker is missed")
	}
	c.SetDead(501)
	if record.PendingOverlap(w, h) {
		t.Error("the marker counts after its process died")
	}
	if err := record.PendingClear(w, h); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(h.File); err == nil {
		t.Error("the marker is still there")
	}
	if err := record.PendingClear(w, h); err != nil {
		t.Errorf("a second clear: %v", err)
	}
	os.RemoveAll(dir)
	if !record.PendingOverlap(w, h) {
		t.Error("a marker directory that cannot be read keeps the long wait")
	}
}
