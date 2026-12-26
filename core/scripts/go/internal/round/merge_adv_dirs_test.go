package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const mergeAdvDirTestPlan = "st/" + "planning-artifacts"

// Must-not 15: a sound directory, one of no pass, and each way to be misplaced or misnamed.
func TestMergeAdvCheckShardDirs(t *testing.T) {
	w, _ := basetest.World(t)
	plan := mergeAdvDirTestPlan
	for _, c := range []struct{ dir, state, text string }{
		{plan + "/s9/shards/stories-p2", MergeAdvDirOK, ""},
		{"/r/" + plan + "/s9/shards/stories-p2/", MergeAdvDirOK, ""},
		{plan + "/s9/shards/adversarial-notes-p1", MergeAdvDirOK, ""},
		{plan + "/s9/shards/requirements-elicitation", MergeAdvDirSkip, ""},
		{plan + "/s9/shards/stories--p1", MergeAdvDirSkip, ""},
		{plan + "/s9/shards/coe-adversarial-p01", MergeAdvDirRefused, "shard directory coe-adversarial-p01 names the series, not the artifact: the dir is s<N>/shards/<artifact>-p<M>/ and this would write coe-adversarial-adversarial-p1.md"},
		{plan + "/s9/stories-p2", MergeAdvDirRefused, plan + "/s9/stories-p2 is not under a shards/ directory"},
		{plan + "/x9/shards/stories-p2", MergeAdvDirRefused, plan + "/x9 is not a sprint directory s<N>"},
		{"st/plan/s9/shards/stories-p2", MergeAdvDirRefused, "st/plan/s9 is not under a " + "planning-artifacts/ directory"},
		{"st/plan/s9/shards/no pass", MergeAdvDirRefused, "is not under a "},
		{"st/a\tb/s9/shards/stories-p2", MergeAdvDirRefused, "st/a b/s9 is not under a "},
		{"", MergeAdvDirRefused, " is not under a shards/ directory"},
	} {
		rows, err := MergeAdvCheckShardDirs(w, []string{c.dir})
		if err != nil || len(rows) != 1 || rows[0].Dir != c.dir || rows[0].State != c.state || !strings.HasPrefix(rows[0].Text, c.text) && !strings.Contains(rows[0].Text, c.text) || (c.text == "") != (rows[0].Text == "") {
			t.Errorf("%q: %+v %v", c.dir, rows, err)
		}
	}
	if _, err := MergeAdvCheckShardDirs(w, nil); err == nil {
		t.Error("no directory named is no answer")
	}
	if got := (MergeAdvDirRow{"d", MergeAdvDirRefused, "why"}).Line() + (MergeAdvDirRow{Dir: "d", State: MergeAdvDirOK}).Line(); got != "REFUSED\td\twhyOK\td" {
		t.Errorf("%q", got)
	}
}

// Must-not 3, 15: a directory that exists is placed by the names the caller wrote, a link under its own.
func TestMergeAdvPlaceLocate(t *testing.T) {
	w, _ := basetest.World(t)
	shards := mergeAdvDirTestPlan + "/s9/shards"
	if err := w.FS.Mkdir(shards+"/stories-p2", 0o755); err != nil {
		t.Fatal(err)
	}
	mergeAdvKeysTestPut(t, w, "file", "x")
	for from, to := range map[string]string{"link": shards + "/stories-p2", shards + "/arch-p3": "stories-p2"} {
		if err := os.Symlink(to, filepath.Join(w.Root, from)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ dir, base, refusal string }{
		{shards + "/stories-p2", "stories-p2", ""},
		{"./" + shards + "//stories-p2/", "stories-p2", ""},
		{w.Root + "/" + shards + "/stories-p2", "stories-p2", ""},
		{shards + "/../shards/stories-p2", "stories-p2", ""},
		{shards + "/arch-p3", "arch-p3", ""},
		{"link", "", w.Root + "/link is not under a shards/ directory"},
		{shards + "/none-p1", "", "shard directory " + shards + "/none-p1 does not exist; pass the directory " + mergeProgram + " part dir printed"},
		{"file", "", "shard directory file does not exist"},
		{"file/..", "", "shard directory file/.. does not exist"},
		{"", "", "shard directory  does not exist"},
	} {
		at, refusal, _ := mergeAdvPlaceLocate(w, c.dir)
		if c.refusal != "" {
			if !strings.HasPrefix(refusal, c.refusal) {
				t.Errorf("%q: %q", c.dir, refusal)
			}
			continue
		}
		if refusal != "" || at.Base != c.base || at.SprintDir != w.Root+"/"+mergeAdvDirTestPlan+"/s9" || at.ShardDir != at.SprintDir+"/shards/"+c.base {
			t.Errorf("%q: %+v %q", c.dir, at, refusal)
		}
	}
	at, _, _ := mergeAdvPlaceLocate(w, shards+"/stories-p2")
	rec, refusal := mergeAdvPlaceRecPaths(at)
	state := w.Root + "/st"
	if refusal != "" || rec.State != state || rec.Spawns != state+"/spawn-ledger"+".jsonl" || rec.Probes != state+"/subagent-context"+".jsonl" ||
		rec.Writes != rec.Planning+"/.artifact-writes"+".jsonl" || rec.Prefix != shards+"/stories-p2/" {
		t.Errorf("%+v %q", rec, refusal)
	}
}
