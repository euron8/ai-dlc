package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// `sprint check` asks `check ac-falsifiability --list-defers` which criteria of a done story defer: here the
// two verbs themselves answer each other.
func TestFalsifyDefersThroughSprintCheck(t *testing.T) {
	w, ctl := basetest.World(t)
	const schema = "core/schemas/sprint-status.json"
	data, err := os.ReadFile(filepath.Join(replacedRoot(t), filepath.FromSlash(schema)))
	if err != nil {
		t.Fatal(err)
	}
	mutatePut(t, filepath.Join(w.Root, filepath.FromSlash(schema)), string(data), 0o644)
	s, err := record.SprintLoadSchema(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range record.SprintViews {
		mutatePut(t, record.SprintViewPath(w.Root, view), "sprint: 3\nstatus: in_progress\nstories:\n"+
			"  story-3-2:\n    status: done\n    file: story-3-2-beta.md\n    deferred_acs: [AC2]\n", 0o644)
	}
	story := filepath.Join(w.Root, filepath.FromSlash(s.StoriesDir(3)), "story-3-2-beta.md")
	mutatePut(t, story, "---\nstatus: done\n---\n\n"+falsifyStory("- **AC1 (x).** holds", "- **AC2 (x).** later", "  defers_to: CO-S3-A", "- **AC9 (x).** later", "  defers_to: CO-S3-B"), 0o644)
	res := base.Call(w, record.SprintCheckVerb)
	out := ctl.Stdout() + string(res.Printed)
	if res.Exit != 0 || !strings.Contains(out, "carrying `defers_to` in story-3-2-beta.md that `deferred_acs` does not list: AC9") || strings.Contains(out, "does not list: AC2") {
		t.Errorf("exit %d\n%s%s%s", res.Exit, out, ctl.Stderr(), res.PrintedErr)
	}
}

// The capture `check mutation-red` prints is one `check handoff evidence` takes, and one it refuses once a
// line of the writer's own stands above it.
func TestMutateCaptureIsTaken(t *testing.T) {
	b := handoffSeed(t, "src/a b.txt", "one\nkeep\nthree\n")
	w, ctl, _ := mutateWorldAt(t, b.w)
	mutatePut(t, filepath.Join(w.Cwd, "src", "a b.txt"), "one\nkeep\nthree\n", 0o644)
	if res := Mutate(w, []string{"src/a b.txt", "2", "it's $gone", "grep", "-q", "-x", "keep", "src/a b.txt"}); res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, ctl.Stderr())
	}
	capture := ctl.Stdout()
	at := b.hand(handoffHanded{b.base, "RED: ev/a.txt\n", []string{"ev/a.txt", capture}},
		handoffHanded{b.base, "RED: ev/a.txt\n", []string{"ev/a.txt", "$ mine\n" + capture}})
	b.evidence("the capture as printed", 0, []string{"OK", "!WARN"}, at[0])
	b.evidence("under a line of one's own", 1, []string{"replay-preamble ev/a.txt: line 1"}, at[1])
}
