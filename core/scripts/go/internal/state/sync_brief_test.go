package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/round"
)

// Package round writes the words of two verbs of this package by hand, since it cannot import it.
func TestSyncVerbsAreTheOnesABriefNames(t *testing.T) {
	if round.BriefAgentsCheckVerb != SyncAgentsVerb {
		t.Errorf("a brief asks %q for the definitions check, the verb is %q", round.BriefAgentsCheckVerb, SyncAgentsVerb)
	}
	if round.BriefTaughtSchemaCommand != SyncTaughtSchemaVerb {
		t.Errorf("a brief's refusal names %q, the verb is %q", round.BriefTaughtSchemaCommand, SyncTaughtSchemaVerb)
	}
}

// The brief of a round asks the check itself, not a stand-in: a definition that is current drops the sentence
// that sends the reader to the role file, and one that is missing, drifted, not pinned or unreadable keeps it.
func TestSyncAgentsAnswersTheBriefOfARound(t *testing.T) {
	role := syncTestRoles + "adversary.md"
	def := syncTestAgents + "adversary.md"
	region := "<!-- BEGIN GENERATED: " + "provenance-block/" + "adversary-pass — source: a schema -->\n```\n" +
		"SKILL_INVOCATION_" + "PROVENANCE v1\nskill: some-skill\nverdict:\n```\n<!-- END GENERATED: " + "provenance-block -->\n"
	pinned := `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"adversary":{"model":"opus","effort":"high"}}}`
	for _, row := range []struct {
		name    string
		breaks  func(t *testing.T, w base.World)
		current bool
	}{
		{"current", func(*testing.T, base.World) {}, true},
		{"missing", func(t *testing.T, w base.World) {
			if err := os.Remove(filepath.Join(w.Root, def)); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"drifted", func(t *testing.T, w base.World) {
			syncTestPut(t, w, role, "# Adversary, edited\n\n"+region)
		}, false},
		{"no role pinned", func(t *testing.T, w base.World) { syncTestPut(t, w, syncTestSettings, "{}") }, false},
		{"settings that are not JSON", func(t *testing.T, w base.World) { syncTestPut(t, w, syncTestSettings, "{") }, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t, basetest.Installed())
			syncTestPut(t, w, syncTestSettings, pinned)
			syncTestPut(t, w, role, "# Adversary\n\n"+region)
			if r := SyncAgents(w, nil); r.Exit != 0 {
				t.Fatalf("the render: exit %d: %s", r.Exit, c.Stderr())
			}
			row.breaks(t, w)
			syncTestPut(t, w, "in/focus.txt", "Look at the seams.\n")
			syncTestPut(t, w, "in/map.tsv", "1\ta.md\n")
			syncTestPut(t, w, "stories/a.md", "# A\n")
			dir := "_bmad" + "-output/planning-artifacts/s7/"
			r := round.BriefAdversary(w, []string{"--round", "review", "--axis", "files", "--sprint", "7", "--artifact", "stories",
				"--pass", "1", "--shard-dir", dir + "shards/stories-p1", "--map", "in/map.tsv", "--out-dir", dir + "rounds/r1",
				"--focus", "in/focus.txt", "--subject-dir", "stories"})
			if r.Exit != 0 {
				t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
			}
			brief, err := os.ReadFile(filepath.Join(w.Root, dir, "rounds/r1/1.brief"))
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(string(brief), "\n")
			if sent := strings.Contains(first, "FIRST read your full role contract: "+role+" "); sent == row.current {
				t.Errorf("the first line %q: sends the reader to the role file %v, want %v", first, sent, !row.current)
			}
			if sent := strings.Contains(c.Stdout(), "operating contract"); sent == row.current {
				t.Errorf("the prompt carries the contract line %v, want %v", sent, !row.current)
			}
		})
	}
}
