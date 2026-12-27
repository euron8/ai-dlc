package hooks

import (
	"os"
	"testing"

	"ai-dlc/internal/record"
)

func TestLifeDriverSignal(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		idle := func(name string, want bool) {
			t.Helper()
			if a := lifeDriverSignal(r.w, r.p); a.Deny+a.Allow+a.Context+a.Message+a.Terminal+a.Feedback != "" || a.Rewrite != nil {
				t.Errorf("%s: it answered %+v", name, a)
			}
			if got, err := record.HandoffDriverSignalled(r.w, record.HandoffDriverIdle); err != nil || got != want {
				t.Errorf("%s: idle %v, %v", name, got, err)
			}
		}
		idle("not paused", false)
		whole := r.w.FS
		r.pause("")
		r.w.FS = lifeFaultFS{FS: whole, at: record.HandoffPauseFlagPath(r.w), stat: true}
		idle("flag unreadable", false)
		r.w.FS = whole
		flag := record.HandoffPauseFlagPath(r.w)
		if err := os.Remove(flag); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(flag, 0o755); err != nil {
			t.Fatal(err)
		}
		idle("a directory stands at the flag", false)
		if err := os.Remove(flag); err != nil {
			t.Fatal(err)
		}
		r.put(flag+".to", "")
		if err := os.Symlink(flag+".to", flag); err != nil {
			t.Fatal(err)
		}
		idle("paused, by a link to a file", true)
		if got, _ := record.HandoffDriverSignalled(r.w, record.HandoffDriverTurns); got {
			t.Error("turns was written")
		}
	})
	// A signal that cannot be written is not told.
	r := newLifeRig(t)
	r.pause("")
	dir, err := record.HandoffDriverDir(r.w)
	if err != nil {
		t.Fatal(err)
	}
	r.put(dir, "a file where the directory goes")
	if a := lifeDriverSignal(r.w, r.p); a.Deny+a.Allow+a.Context+a.Message+a.Terminal+a.Feedback != "" || a.Rewrite != nil {
		t.Errorf("it answered %+v", a)
	}
}
