package round

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A git that failed once has not said what the install history is: the next arm of the same run asks again, and the
// sentence about the failure names it.
func TestConvKHistoryFailureIsNotKept(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1)
	r := convTestOpen(t, s.w, convModeFull, s.pass("x-adversarial-p1.md", convKDay4))
	run := r.w.Run
	r.w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128, Stderr: []byte("fatal: broken\n")} }
	if _, state := r.convKStamp("0.700.0"); state != convKStampUnread || r.k.fault == nil {
		t.Fatalf("a failed git: %q, fault %v", state, r.k.fault)
	}
	asked := 0
	r.w.Run = func(c base.Cmd) base.Out { asked++; return run(c) }
	if stamp, state := r.convKStamp("0.700.0"); stamp == "" || state != "" {
		t.Errorf("asked again: %q %q", stamp, state)
	}
	was := asked
	if stamp, _ := r.convKStamp("0.700.0"); stamp == "" || asked != was {
		t.Errorf("an answer is read once a run: %q, %d more commands", stamp, asked-was)
	}
}

// answerEndFS runs do once, ahead of the first read of a file of that name.
type answerEndFS struct {
	base.FS
	name string
	do   func()
}

func (f *answerEndFS) ReadFile(p string) ([]byte, error) {
	if do := f.do; do != nil && filepath.Base(p) == f.name {
		f.do = nil
		do()
	}
	return f.FS.ReadFile(p)
}

// Another process commits code in the frozen worktree once the freeze is judged held: the records are not committed on
// top of a commit no gate has seen.
func TestMergeGate3PersistHeadMoved(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev", basetest.OtherChange("the commit comes in the middle of the run"))
	f.passed()
	mergeRecordPut(t, record.CheckpointDir(f.w)+"/OPEN", "other\n") // read after the freeze and before the commit
	moved := ""
	f.w.FS = &answerEndFS{FS: f.w.FS, name: "OPEN", do: func() {
		f.put("src/a.go", "b\n")
		mergeRecordGit(t, f.w, f.tree, "commit", "-q", "-m", "code", "--", "src/a.go")
		moved = f.head()
	}}
	persist, gate3, out := f.start("x/s3/1-1-code-review.md")
	if moved == "" || moved == f.pin {
		t.Fatal("nothing moved")
	}
	if persist != "refused" || gate3 != "none" || f.head() != moved || f.staged() != "" || !strings.Contains(out, " to "+moved+" while the freeze was judged") {
		t.Errorf("%s %s %q; HEAD %s, staged %q", persist, gate3, out, f.head(), f.staged())
	}
}
