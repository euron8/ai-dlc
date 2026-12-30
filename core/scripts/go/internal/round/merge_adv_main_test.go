package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// Must-not 1, 5, 6, 11, 16: a sound set of each kind is merged once, merges again unchanged, and is refused
// over bytes that differ; a dry run leaves nothing.
func TestMergeAdversarialSound(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, mode, pass string
		line             string
	}{
		{"stories", mergeAdvDeriveFiles, "1", " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=0 major=4 underived=0 blocking=4 ceiling=3\n"},
		{"document", mergeAdvDeriveDocument, "1", " verdict=EXIT_CONDITION_"},
		{"subject", mergeAdvDeriveSubject, "1", " verdict=EXIT_CONDITION_MET shards=3 critical=0 major=3 underived=0 blocking=3 ceiling=3\n"},
		{"elicitation", mergeAdvDeriveSubject, "", " elicitation shards=3 critical=0 major=3 minor=3 (no verdict)\n"},
	} {
		s := mergeAdvMainTestNew(t, c.mode, c.pass, 3)
		s.marks()
		s.save()
		was := s.tree()
		if r, out := s.merge("--dry-run"); r.Exit != 0 || out != "DRY-RUN: clean\n" || r.Values["result"] != "dry-run" {
			t.Fatalf("%s: dry run %+v %q %s", c.name, r, out, s.ctl.Stderr())
		}
		s.same(c.name+", a dry run", was)
		r, out := s.merge()
		if r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") || !strings.Contains(out, s.out()+c.line) || r.Values["result"] != "merged" {
			t.Fatalf("%s: %+v %q %s", c.name, r, out, s.ctl.Stderr())
		}
		now := s.tree()
		pass := now[s.out()]
		rows, _, _ := record.ArtifactParse([]byte(now[mergeAdvMainTestPlan+"/.artifact-writes.jsonl"]))
		if last := rows[len(rows)-1].Seal; last.Actor != "program:merge-adversarial-shards" || last.SHA256 != seal.Sha([]byte(pass)) || last.Path != s.out() {
			t.Errorf("%s: the program row is %+v", c.name, last)
		}
		snaps := 0
		for path, text := range now {
			if _, name, ok := strings.Cut(path, "/adversarial-snapshots/"); ok && convDigits(name[:1]) {
				if snaps++; name != seal.Sha([]byte(text)) {
					t.Errorf("%s: snapshot %s holds other bytes", c.name, name)
				}
			}
		}
		if strings.Contains(pass, mergeAdvHdrMarker) || strings.Count(pass, mergeAdvBlockOpen) != 1 {
			t.Errorf("%s: a shard's own marker or block is in the pass file", c.name)
		}
		was = now
		r, out = s.merge()
		if r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") || !strings.Contains(out, s.out()+" verdict=") {
			t.Errorf("%s: again %+v %q", c.name, r, out)
		}
		s.same(c.name+", again", was)
		s.edit("body of the finding", "another body", s.Shards[0].Key)
		s.marksAgain()
		s.save()
		s.refused(c.name+", one shard changed", 1, "already exists and differs from this merge; a pass file is never overwritten")
	}
}

// Must-not 2, 5: a ledger that is absent or empty names no writer; one that is not rows stops the merge.
func TestMergeAdversarialLedgers(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, file, text string
		exit             int
		want             string
	}{
		{"no write ledger", ".artifact-writes.jsonl", "absent", 1, "has no row in "},
		{"an empty write ledger", ".artifact-writes.jsonl", "", 1, "has no row in "},
		{"a write ledger that is no rows", ".artifact-writes.jsonl", "{\"kind\":\n", 2, "write ledger"},
		{"no spawn ledger", "spawn-ledger.jsonl", "absent", 1, "which has no row in "},
		{"a spawn ledger that is no rows", "spawn-ledger.jsonl", "nonsense\n", 2, "the spawn ledger "},
		{"a spawn ledger of another dispatch alone", "spawn-ledger.jsonl", "{\"tool_use_id\":\"x\",\"role\":[1]}\n", 1, "which has no row in "},
		{"no probe ledger", "subagent-context.jsonl", "absent", 1, "has no row for that agent; an adversary that has not stopped has not delivered"},
		{"a probe ledger that is no rows", "subagent-context.jsonl", "nonsense\n", 2, "the probe ledger "},
	} {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
		s.Raw[c.file] = c.text
		s.save()
		s.refused(c.name, c.exit, c.want)
	}
}

// Must-not 3: which files a shard directory may hold.
func TestMergeAdversarialSet(t *testing.T) {
	basetest.Beside(t)
	mergeAdvMainTestAll(t, mergeAdvMainTestSets)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
	s.drop("2")
	s.Files[s.dir()+"/x.txt"] = "x"
	s.save()
	r := s.refused("a dry run gives every refusal", 1, "\nREFUSED: shard 2 is missing", "--dry-run")
	if r.Values["owners"] != "2" {
		t.Errorf("owners %+v", r.Values)
	}
}

// Must-not 2, 4, 13: what a shard is refused for once the set is whole.
func TestMergeAdversarialShards(t *testing.T) {
	basetest.Beside(t)
	mergeAdvMainTestAll(t, mergeAdvMainTestShards)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
	s.edit("verdict: ", "verdict: DIVERGENT_HARD_BLOCK\nverdict: ", "2")
	s.save()
	s.refused("a verdict twice and no schema", 2, "which keys count cannot be told")
}

// Must-not 2, 8: which dispatch each shard is credited to, and what a re-run may set aside.
func TestMergeAdversarialWriters(t *testing.T) { mergeAdvMainTestAll(t, mergeAdvMainTestWriters) }

// Must-not 12: a start outside its dispatch's window is refused where the dispatch asked for a stamp, and
// said where it did not.
func TestMergeAdversarialBounds(t *testing.T) { mergeAdvMainTestAll(t, mergeAdvMainTestBounds) }

// Must-not 1, 10: the verdict from the sums, over both ceilings.
func TestMergeAdversarialVerdicts(t *testing.T) {
	basetest.Beside(t)
	for _, c := range mergeAdvMainTestVerdicts {
		r, out := c.scene(t).merge()
		if r.Exit != 0 || !strings.Contains(out, c.Note) {
			t.Errorf("%s: %+v\n got %q\nwant %q", c.Name, r, out, c.Note)
		}
	}
}
