package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// shellWords cuts a printed command into words as a shell does one that quotes with `'` alone.
func shellWords(line string) (words []string) {
	word, quoted := "", false
	for _, r := range line + " " {
		switch {
		case r == '\'':
			quoted = !quoted
		case r == ' ' && !quoted:
			if word != "" {
				words = append(words, word)
			}
			word = ""
		default:
			word += string(r)
		}
	}
	return words
}

// Where the snapshot and the sprint status name two variants, a command that `check fold-architect` prints, typed as it
// stands, brings the two records into line, and the check then answers.
func TestSpawnVariantCommandIsFollowed(t *testing.T) {
	for _, c := range []struct {
		name, snapshot, views, verb string
		printed                     int // the commands of the refusal
		after                       string
	}{
		{"the sprint was re-routed", "bug", "carry-over", record.SprintSetVerb, 2, "bug"},
		{"the snapshot is wrong", "carry-over", "bug", record.SnapshotUpdateVerb, 2, "bug"},
		{"the snapshot was never given its variant", "none", "bug", record.SnapshotUpdateVerb, 1, "bug"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := groundWorld(t)
			view := func(variant string) string { return "sprint: 3\nstatus: in_progress\nvariant: " + variant + "\n" }
			files := map[string]string{"core/skills/ai-dlc/steps/route-fresh-start" + ".md": "| Variant | Pipeline Sequence |\n|---|---|\n| carry-over | architecture |\n| bug | dev |\n"}
			for _, v := range record.SprintViews {
				files[strings.TrimPrefix(record.SprintViewPath("", v), "/")] = view(c.views)
			}
			strategyPut(t, w, files)
			// A new snapshot holds `pipeline_variant: none`.
			snapshot := func(args ...string) {
				t.Helper()
				if r := base.Call(w, record.SnapshotUpdateVerb, args...); r.Exit != 0 {
					t.Fatalf("%q: exit %d %s", args, r.Exit, r.PrintedErr)
				}
			}
			snapshot("--init", "bug-investigation"+".md", "3")
			if c.snapshot != "none" {
				snapshot("--set", "pipeline_variant", c.snapshot, record.SnapshotSectionPosition)
			}
			check := func() base.Result {
				return base.Call(w, checks.SpawnFoldVerb, "plan/s3/fold-architecture-x"+".md", "plan/s3/bug-fix-oneshot-x"+".md")
			}
			r := check()
			const program = "scripts/ai-dlc/go/ai-dlc"
			printed := 0
			var cmds [][]string // those of the case's verb
			for _, ln := range strings.Split(string(r.PrintedErr), "\n") {
				if rest := strings.TrimSpace(ln); strings.HasPrefix(rest, program+" ") {
					printed++
					if words := shellWords(rest); len(words) > 2 && words[1]+" "+words[2] == c.verb {
						cmds = append(cmds, words)
					}
				}
			}
			if r.Exit != 2 || printed != c.printed || len(cmds) != 1 {
				t.Fatalf("exit %d, %d commands, of %s %q: %s", r.Exit, printed, c.verb, cmds, r.PrintedErr)
			}
			if got := base.Call(w, c.verb, cmds[0][3:]...); got.Exit != 0 {
				t.Fatalf("%q: exit %d %s", cmds[0], got.Exit, got.PrintedErr)
			}
			if got := check(); got.Exit != 0 || got.Values["outcome"] != checks.SpawnOutcomeNotOwed {
				t.Fatalf("after %q: %+v %s", cmds[0], got.Values, got.PrintedErr)
			}
			for _, v := range record.SprintViews {
				if data, err := os.ReadFile(record.SprintViewPath(w.Root, v)); err != nil || string(data) != view(c.after) {
					t.Errorf("%s: %v %q", v, err, data)
				}
			}
		})
	}
}
