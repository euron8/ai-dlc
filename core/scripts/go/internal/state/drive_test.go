package state

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func (s *scene) values(res base.Result, want map[string]string) {
	s.t.Helper()
	for k, v := range want {
		if res.Values[k] != v {
			s.t.Errorf("Values[%s] = %q, want %q", k, res.Values[k], v)
		}
	}
}

var sceneSnapshot = record.OutputName + "/" + record.SnapshotName

// Must-not 2, 18, 20, 24: a merge through the real merge: its line first and unchanged, the digest of its own
// directory, one activity line, the one open item closed; the re-run writes nothing.
func TestDriveMerge(t *testing.T) {
	s, dir := mergeReady(t)
	s.put(sceneSnapshot, snapshotWith("- fan-out round stories-p1 since 12", "- fan-out round stories-p10 since 13", "- other"))
	out, res := s.run(0, DriveMergeVerb, "--", dir)
	rec := scenePlanning + "/s9/stories-adversarial-p1.md"
	s.has(out, "MERGED: …", dir+"/ seats=3 marked=0 kind=review", "record "+rec, "header findings_critical=0…", "body CRITICAL=0 MAJOR=3 MINOR=3 NIT=0",
		"stories-adversarial-p1.md:…", "look: …", "SKIPPED cycle-state (no --series)")
	s.values(res, map[string]string{"result": "merged", "digest": "printed", "cycle_state": "skipped", "snapshot": "written", "open_item": "closed",
		"shard_dir": s.w.Root + "/" + dir, "major": "3", "shards": "3"})
	text, err := s.w.FS.ReadFile(s.abs(sceneSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	s.has(string(text), "- fan-out round stories-p10 since 13", "- other",
		"- 2030-01-02T03:04:05Z merged round stories-p1: "+rec+" verdict="+res.Values["verdict"]+" shards=3 critical=0 major=3 underived=0 blocking=3 ceiling=3",
		"- 2030-01-01T00:00:00Z something")
	s.hasNot(string(text), "stories-p1 since")

	s.quiet(func() {
		out, res = s.run(0, DriveMergeVerb, "--", dir)
		s.has(out, "UNCHANGED: …", "record "+rec, "look: …", "SKIPPED cycle-state (no --series)", "SNAPSHOT-UNCHANGED (re-run)")
		s.hasNot(out, "NEXT")
		s.values(res, map[string]string{"result": "unchanged", "snapshot": "unchanged", "open_item": ""})
	})
}

// Must-not 18, 19: a refusal is the merge's own, with nothing after it.
func TestDriveMergeRefused(t *testing.T) {
	s, dir := mergeReady(t)
	s.put(sceneSnapshot, snapshotWith())
	if err := s.w.FS.Remove(s.abs(dir + "/2.md")); err != nil {
		t.Fatal(err)
	}
	s.quiet(func() {
		own := base.Call(s.w, round.MergeAdversarialVerb, dir)
		got := base.Call(s.w, DriveMergeVerb, "--series", "x", "--", dir)
		if own.Exit != 1 || got.Exit != own.Exit || string(got.Printed) != string(own.Printed) || string(got.PrintedErr) != string(own.PrintedErr) || len(got.Values) != len(own.Values) {
			t.Errorf("the merge: %d %q %q\nthe drive: %d %q %q", own.Exit, own.Printed, own.PrintedErr, got.Exit, got.Printed, got.PrintedErr)
		}
	})
}

// Must-not 25, 26: an argument that writes no record is not run, and the direct command is printed.
func TestDriveMergeDryRun(t *testing.T) {
	s, dir := mergeReady(t, basetest.In("a dir"))
	s.quiet(func() {
		_, res := s.run(2, DriveMergeVerb, "--", "--dry-run", s.abs(dir))
		want := "Run it directly: " + lookQuoted(s.w.Root+"/scripts/ai-dlc/go/ai-dlc") + " " + round.MergeAdversarialVerb + " --dry-run " + lookQuoted(s.abs(dir))
		if !strings.Contains(string(res.PrintedErr), want) || len(res.Printed) != 0 {
			t.Errorf("%q\nwant %q", res.PrintedErr, want)
		}
		for _, args := range [][]string{nil, {"--"}, {dir}, {"--series", "--", dir}, {"--series", "", "--", dir}, {"--nope", "--", dir}, {"x", "--", dir}} {
			s.run(2, DriveMergeVerb, args...)
			s.run(2, DriveJoinVerb, args...)
		}
	})
}

// Must-not 22: whatever keeps the snapshot from being written is said, and the record stands with exit 0.
func TestDriveSnapshotNotWritten(t *testing.T) {
	s, dir := mergeReady(t)
	out, res := s.run(0, DriveMergeVerb, "--", dir)
	s.has(out, "SNAPSHOT-NOT-WRITTEN no snapshot at "+sceneSnapshot+"; the command: "+sceneProgram+" "+record.SnapshotUpdateVerb+" --snapshot…")
	s.values(res, map[string]string{"snapshot": "not-written", "result": "merged"})

	// The real budget check refuses a snapshot that is over its ceiling and would grow.
	s, dir = mergeReady(t)
	bad := snapshotWith("- fan-out round stories-p1 since 1", strings.Repeat("- an item that nobody closes\n", 20000))
	s.put("snap.md", bad)
	out, res = s.run(0, DriveMergeVerb, "--snapshot", "snap.md", "--", dir)
	s.has(out, "SNAPSHOT-NOT-WRITTEN "+record.SnapshotUpdateVerb+" exit 1 …")
	s.values(res, map[string]string{"snapshot": "not-written", "result": "merged", "refused": record.SnapshotRefusedBudget})
	if text, err := s.w.FS.ReadFile(s.abs("snap.md")); err != nil || string(text) != bad {
		t.Errorf("a refused update changed the snapshot: %v %q", err, text)
	}
	if len(res.PrintedErr) == 0 {
		t.Error("the update's reason was lost")
	}
}

// Must-not 21: with none or two matching items the activity line is written and no item is closed.
func TestDriveOpenItemNotClosed(t *testing.T) {
	for name, items := range map[string][]string{
		"none":                       {"- fan-out round stories-p10 since 1", "- x"},
		"two":                        {"- fan-out round stories-p1 since 1", "- fan-out round stories-p1 since 2"},
		"on a line below its bullet": {"- x", "  fan-out round stories-p1 since 1"},
		"below a star":               {"* x", "  fan-out round stories-p1 since 1"},
		"in a paragraph":             {"Seen last week: fan-out round stories-p1 since 1 was left open."},
		"in a sub-heading":           {"### fan-out round stories-p1 since 1"},
		"an item and a paragraph":    {"Seen: fan-out round stories-p1 since 1", "", "- fan-out round stories-p1 since 1"},
		"behind a box":               {"- [ ] fan-out round stories-p1 since 1"},
	} {
		s, dir := mergeReady(t)
		s.put(sceneSnapshot, snapshotWith(items...))
		out, res := s.run(0, DriveMergeVerb, "--", dir)
		s.has(out, "OPEN-ITEM-NOT-CLOSED …")
		s.values(res, map[string]string{"snapshot": "written", "open_item": "not-closed"})
		text, _ := s.w.FS.ReadFile(s.abs(sceneSnapshot))
		s.has(string(text), append(items, "- 2030-01-02T03:04:05Z merged round …")...)
		if name == "behind a box" {
			s.has(out, "OPEN-ITEM-NOT-CLOSED 1 lines …", items[0], "close the one this round opened: …")
		}
		if name == "two" {
			s.has(out, items[0], items[1], "close the one this round opened: "+sceneProgram+" "+record.SnapshotUpdateVerb+" --snapshot …")
		}
	}
}

// Must-not 23: with a series, the state is one row, whatever the exit of the convergence rule, and the drive's own
// exit stays 0.
func TestDriveSeries(t *testing.T) {
	for name, c := range map[string]struct {
		majors []int
		series string
		row    string
		state  string
		exit   string
	}{
		"no such series":  {nil, "x", "cycle-state exit=0 SKIP empty…", "skipped", "0"},
		"this round":      {nil, scenePlanning + "/s9/stories-adversarial", "cycle-state exit=0 " + round.ConvStateConverged + " …", round.ConvStateConverged, "0"},
		"a stop":          {[]int{4, 4, 5}, scenePlanning + "/s9/x-adversarial", "cycle-state exit=1 " + round.ConvStateStalled + " …", round.ConvStateStalled, "1"},
		"a stop, unread":  {[]int{4, 4, 5}, scenePlanning + "/s9/x-adversarial", "cycle-state exit=1 " + round.ConvStateStalled + " …", round.ConvStateStalled, "1"},
		"no stop, unread": {[]int{4, 2}, scenePlanning + "/s9/x-adversarial", "cycle-state exit=2 …", "none", "2"},
		"not judged":      {[]int{-1}, scenePlanning + "/s9/x-adversarial", "cycle-state exit=1 no state was given: …", "none", "1"},
	} {
		s, dir := mergeReady(t)
		for i, n := range c.majors {
			s.put(fmt.Sprintf("%s/s9/x-adversarial-p%d.md", scenePlanning, i+1), sceneSeriesPass(n))
		}
		shut := strings.HasSuffix(name, "unread")
		if shut {
			if os.Getuid() == 0 {
				continue // every file can be read
			}
			if err := os.Chmod(s.put(scenePlanning+"/s9/x-resolution-p7.md", "x\n"), 0); err != nil {
				t.Fatal(err)
			}
		}
		out, res := s.run(0, DriveMergeVerb, "--series", c.series, "--", dir)
		if told := strings.Contains(out, round.ConvValueUnjudged+"=") && strings.Contains(out, "READ:"); told != (name == "a stop, unread") {
			t.Errorf("%s: what could not be read is said: %v\n%s", name, told, out)
		}
		if shut && !strings.Contains(out, "x-resolution-p7.md") {
			t.Errorf("the file that could not be read is not named:\n%s", out)
		}
		s.has(out, "look: …", c.row, "SNAPSHOT-NOT-WRITTEN …")
		s.values(res, map[string]string{"cycle_exit": c.exit, "cycle_state": c.state, "result": "merged"})
		if n := strings.Count(out, "cycle-state"); n != 1 || len(res.PrintedErr) != 0 || len(res.Findings) != 0 {
			t.Errorf("%s: %d state rows, findings %v, standard error %q", name, n, res.Findings, res.PrintedErr)
		}
		if name == "not judged" && !strings.Contains(out, " outcome="+round.ConvOutcomeUnadjudicable) {
			t.Errorf("the outcome is not said:\n%s", out)
		}
	}
}

// sceneSeriesPass is one pass of a series, with so many MAJOR findings; below 0 its header has no counts.
func sceneSeriesPass(majors int) string {
	head := []string{"<!-- " + "SKILL_INVOCATION_" + "PROVENANCE v1", "skill: bmad-review", "invoked_at: 2030-01-02T03:04:05Z", "mode: solo", "lead_role: lead",
		"artifact: x", "artifact_sha: -", "verdict: EXIT_CONDITION_NOT_MET"}
	body := ""
	if majors >= 0 {
		head = append(head, "findings_critical: 0", fmt.Sprintf("findings_major: %d", majors), "findings_major_underived: 0", "findings_minor: 0")
	}
	for i := 0; i < majors; i++ {
		body += fmt.Sprintf("\n### F-%d MAJOR a thing\n", i+1)
	}
	return "# Pass\n\n" + strings.Join(append(head, "SKILL_INVOCATION_"+"PROVENANCE_END -->"), "\n") + "\n" + body
}

// Must-not 10, 18, 24, 28: a join through the real join.
func TestDriveJoin(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.In("sub/dir")}, {basetest.Installed()}} {
		s, dir, args := joinReady(t, scenePart, opt...)
		s.put(sceneSnapshot, snapshotWith("- fan-out round stories-repair-p1 since 12"))
		out, res := s.run(0, DriveJoinVerb, append([]string{"--"}, args...)...)
		s.has(out, "JOINED: …", "PLAN-FILE: …", dir+"/ seats=1 marked=0 kind=repair", "record "+scenePlanning+"/s7/stories-repair-p1.md",
			"dispositions entries=1 repaired=1", "part 1.md entries=1 repaired=1 marker=none", "look: …", "SKIPPED cycle-state (no --series)")
		s.values(res, map[string]string{"digest": "printed", "snapshot": "written", "open_item": "closed", "parts": "1", "shard_dir": s.w.Root + "/" + dir})
		text, _ := s.w.FS.ReadFile(s.abs(sceneSnapshot))
		s.has(string(text), "- 2030-01-02T03:04:05Z joined round stories-repair-p1: "+scenePlanning+"/s7/stories-repair-p1.md parts=1 writers=1 escalated=0…")

		// The second join is refused by the join, and nothing follows.
		again, _ := s.run(1, DriveJoinVerb, append([]string{"--"}, args...)...)
		s.hasNot(again, "look:", "SNAPSHOT", "cycle-state")
	}
}

// Must-not 27: D5's own text is owed; until then the verb's name is held here.
func TestDriveVerbNames(t *testing.T) {
	if DriveJoinVerb != "drive join" || DriveMergeVerb != "drive merge" {
		t.Error(DriveJoinVerb, DriveMergeVerb)
	}
}
