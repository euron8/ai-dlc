package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/seal"
)

func mergeAdvMainTestPut(name, text string) func(*mergeAdvMainTestScene) {
	return func(s *mergeAdvMainTestScene) { s.Files[s.dir()+"/"+name] = text }
}

func mergeAdvMainTestEdit(old, text string, keys ...string) func(*mergeAdvMainTestScene) {
	return func(s *mergeAdvMainTestScene) { s.edit(old, text, keys...) }
}

// mergeAdvMainTestSets: which files a shard directory may hold.
var mergeAdvMainTestSets = []mergeAdvMainTestCase{
	{Name: "missing", Do: func(s *mergeAdvMainTestScene) { s.drop("2") }, Want: "shard 2 is missing from "},
	{Name: "no cross shard", Do: func(s *mergeAdvMainTestScene) { s.drop("cross") }, Want: "is missing from "},
	{Name: "a stranger", Do: mergeAdvMainTestPut("notes.txt", "x"), Want: "notes.txt is not a shard name"},
	{Name: "a name with no number", Do: mergeAdvMainTestPut("cross-x.md", "x"), Want: "cross-x.md is not a shard name"},
	{Name: "a directory", Do: mergeAdvMainTestPut("sub/x", "x"), Want: "sub is not a regular file"},
	{Name: "an ordinal twice", Do: mergeAdvMainTestPut("02.md", "x"), Want: "shard 2 was delivered more than once in "},
	{Name: "outside the map", Do: mergeAdvMainTestPut("4.md", "x"), Want: "4.md names ordinal 4, outside 1..3 (the story count of "},
	{Name: "a mix of cross shapes", Do: mergeAdvMainTestPut("cross-1.md", "x"), Want: "mixes cross.md with cross-<g>.md"},
	{Name: "a draft", Do: mergeAdvMainTestPut("2.md.draft", "x"), Note: "NOTE: ignored draft 2.md.draft"},
	{Name: "a grouped cross draft beside a lone cross shard", Do: mergeAdvMainTestPut("cross-2.md.draft", "x"), Note: "NOTE: ignored draft cross-2.md.draft"},
	{Name: "a draft of no shard", Do: mergeAdvMainTestPut("cross-9.md.draft", "x"), Want: "cross-9.md.draft is a draft of cross-9, which is no shard of this set"},
	{Name: "a dotfile", Do: mergeAdvMainTestPut(".DS_Store", "x")},
	{Name: "finished, all", Do: func(s *mergeAdvMainTestScene) { s.marks() }},
	{Name: "finished, all but one", Do: func(s *mergeAdvMainTestScene) {
		s.marks()
		s.shard("2").Text = strings.Split(s.shard("2").Text, mergeAdvHdrMarker)[0]
	}, Want: "2.md does not end in 'seat-complete: ' while another shard in "},
	{Name: "a marker of other text", Do: func(s *mergeAdvMainTestScene) { s.marks(); s.edit("body of", "bodies of", "2") }, Want: "2.md"},
	{Name: "a marker that counts wrong", Do: func(s *mergeAdvMainTestScene) {
		s.marks()
		one := s.shard("2")
		one.Text = mergeAdvMainTestSeal(strings.Split(one.Text, mergeAdvHdrMarker)[0], 5)
	}, Want: "findings=5' but its ## Findings section heads 2 finding(s)"},
}

// mergeAdvMainTestShards: what one shard may say.
var mergeAdvMainTestShards = []mergeAdvMainTestCase{
	{Name: "a count that is not the findings'", Do: mergeAdvMainTestEdit("findings_major: 1", "findings_major: 2", "1"), Want: "declares 0 CRITICAL / 2 MAJOR but"},
	{Name: "a count with a leading zero", Do: mergeAdvMainTestEdit("findings_major: 1", "findings_major: 01", "1"), Want: "1.md"},
	{Name: "a minor count past any number", Do: mergeAdvMainTestEdit("findings_minor: 1", "findings_minor: 99999999999999999999", "1"), Want: "more than can be summed"},
	{Name: "another shard's ordinal", Do: mergeAdvMainTestEdit("stories: 1", "stories: 2", "1"), Want: "1.md:18 (shard 1) cites 2; a per-ordinal shard"},
	{Name: "an ordinal of no story", Do: mergeAdvMainTestEdit("stories: 1", "stories: 7", "1"), Want: "cites ordinal 7, outside 1..3"},
	{Name: "a citation that is no list", Do: mergeAdvMainTestEdit("stories: 1", "stories: one", "1"), Want: "stories: 'one' is not <ordinal>"},
	{Name: "a cross finding over one story", Do: mergeAdvMainTestEdit("stories: 1, 2", "stories: 2", "cross"), Want: "(cross-story shard) cites only 2;"},
	{Name: "a skill of its own", Do: mergeAdvMainTestEdit("bmad-review", "bmad-other", "2"), Want: "declares skill 'bmad-other' where another shard declares 'bmad-review'"},
	{Name: "a mode of its own", Do: mergeAdvMainTestEdit("mode: sharded", "mode: x", "2"), Want: "declares mode 'x' where"},
	{Name: "records that disagree", Do: func(s *mergeAdvMainTestScene) {
		s.edit("mode: sharded", "resolves_divergence: a.md\nmode: sharded", "1")
		s.edit("mode: sharded", "resolves_divergence: b.md\nmode: sharded", "2")
	}, Want: "2.md resolves_divergence disagrees with another shard"},
	{Name: "one record, spelled twice", Do: func(s *mergeAdvMainTestScene) {
		s.edit("mode: sharded", "resolves_divergence: "+mergeAdvMainTestSprint+"/a.md\nmode: sharded", "1")
		s.edit("mode: sharded", "resolves_divergence: ./"+mergeAdvMainTestSprint+"/a.md\nmode: sharded", "2")
		s.Files[mergeAdvMainTestSprint+"/a.md"] = "x"
	}},
	{Name: "a verdict twice", Do: func(s *mergeAdvMainTestScene) {
		convTwiceSchema(s.t, s.w)
		s.edit("verdict: ", "verdict: DIVERGENT_HARD_BLOCK\nverdict: ", "2")
	}, Want: "2.md: `verdict` is given twice with different values"},
	{Name: "the same mode twice", Do: mergeAdvMainTestEdit("mode: sharded", "mode: sharded # one\nmode: sharded", "2")},
	{Name: "another dispatch's id", Do: mergeAdvMainTestEdit("mode: sharded", "tool_use_id: toolu_"+strings.Repeat("9", 24)+"\nmode: sharded", "1"), Want: "1.md self-reports tool_use_id toolu_999"},
	{Name: "an id of no known shape", Do: mergeAdvMainTestEdit("mode: sharded", "tool_use_id: mine\nmode: sharded", "1")},
	{Name: "a citation of the other axis", Mode: mergeAdvDeriveDocument, Do: mergeAdvMainTestEdit("body of the finding", "stories: 1", "1"), Want: "carries a 'stories:' line"},
	{Name: "that word inside a line", Mode: mergeAdvDeriveDocument, Do: mergeAdvMainTestEdit("body of the finding", "the stories: 1", "1")},
	{Name: "a finding opened as a section", Do: mergeAdvMainTestEdit("## Notes", "## F-9 a finding", "1"), Want: "opens a finding with `## `"},
	{Name: "a section with no id", Do: mergeAdvMainTestEdit("## Notes", "## Findings of others", "1")},
	{Name: "a story's other bytes", Do: func(s *mergeAdvMainTestScene) { s.Files[mergeAdvMainTestSprint+"/stories/S01.md"] += "more\n" }, Want: "the shard reviewed other bytes"},
	{Name: "another document", Mode: mergeAdvDeriveDocument, Do: func(s *mergeAdvMainTestScene) {
		s.Files["design/b.md"] = "x"
		s.edit("design/arch.md", "design/b.md", "2")
	}, Want: "not --document "},
	{Name: "the subject's other bytes", Mode: mergeAdvDeriveSubject, Do: func(s *mergeAdvMainTestScene) { s.Files["d/prd.md"] += "more\n" }, Want: "the shard reviewed other bytes"},
	{Name: "a seal of other bytes", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Seals[0]["sha256"] = strings.Repeat("0", 64) }, Want: "1.md "},
	{Name: "the session wrote it last", Do: func(s *mergeAdvMainTestScene) {
		row := s.shard("1").Seals[0]
		row["actor"], row["agent_id"] = seal.ActorSession, ""
	}, Want: "1.md was last written by the top-level session (Write at "},
}

const (
	mergeAdvMainTestOld   = "2030-01-02T02:00:00Z" // an earlier writer's
	mergeAdvMainTestRerun = "1.md@" + mergeAdvMainTestSpawn
)

// earlier records another agent that was dispatched for a shard and wrote it before its own adversary did.
func (s *mergeAdvMainTestScene) earlier(key string) (agent, id string) {
	one := s.shard(key)
	agent, id = s.writer(one, 50, mergeAdvMainTestOld, mergeAdvMainTestOld)
	for _, rows := range []*[]mergeAdvMainTestObject{&one.Writes, &one.Seals, &one.Spawns, &one.Probes} {
		last := len(*rows) - 1
		*rows = append([]mergeAdvMainTestObject{(*rows)[last]}, (*rows)[:last]...)
	}
	return agent, id
}

// wrote adds a write row of an agent.
func (s *mergeAdvMainTestScene) wrote(agent, path, ts string) {
	s.Rows = append(s.Rows, mergeAdvMainTestObject{"kind": "artifact-write", "ts": ts, "path": path, "agent_id": agent,
		"root": s.w.Root, "tool": "Write", "transcript_path": s.w.Root + "/t/sess.jsonl"})
}

// mergeAdvMainTestWriters: who wrote each shard, and what a re-run sets aside.
var mergeAdvMainTestWriters = []mergeAdvMainTestCase{
	{Name: "two dispatches", Do: func(s *mergeAdvMainTestScene) { s.earlier("1") }, Want: "1.md was written by more than one adversary dispatch (toolu_"},
	{Name: "a re-run", Do: func(s *mergeAdvMainTestScene) { s.earlier("1") }, Before: []string{"--rerun", mergeAdvMainTestRerun}},
	{Name: "a re-run of a seat that never stopped", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		s.earlier("1")
		s.shard("1").Probes = s.shard("1").Probes[1:]
	}},
	{Name: "a re-run over a draft", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/1.md.draft", "2030-01-02T01:59:00Z")
	}},
	{Name: "a re-run with nothing before it", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(*mergeAdvMainTestScene) {}},
	{Name: "a re-run over another role", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		s.earlier("1")
		s.shard("1").Spawns[0]["role"] = "dev"
	}, Want: "1.md carries rows --rerun would supersede from agent a0000000000000050, dispatch toolu_000000000000000000000050, dispatched as role dev;"},
	{Name: "a re-run of a seat whose two records differ", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		s.earlier("1")
		s.shard("1").Probes[0]["tool_use_id"] = "toolu_" + strings.Repeat("9", 24)
	}, Want: "the meta file was rewritten after the agent stopped"},
	{Name: "a re-run that began at another time", Before: []string{"--rerun", "1.md@2030-01-02T03:02:59Z"}, Do: func(s *mergeAdvMainTestScene) { s.earlier("1") },
		Want: "--rerun 1.md@2030-01-02T03:02:59Z: the start is 61 s from dispatch toolu_"},
	{Name: "a re-run at the edge of its time", Before: []string{"--rerun", "1.md@2030-01-02T03:03:00Z"}, Do: func(s *mergeAdvMainTestScene) { s.earlier("1") }},
	{Name: "a re-run before the old seat stopped", Before: []string{"--rerun", "1.md@2030-01-02T02:10:00Z"}, Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/1.md", "2030-01-02T02:30:00Z")
	}, Want: "both before the re-run start and at 2030-01-02T02:30:00Z, after it;"},
	{Name: "a superseded seat that wrote another shard", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/2.md", mergeAdvMainTestOld)
	}, Want: "is a superseded writer of 1.md and also wrote " + mergeAdvMainTestSprint},
	{Name: "two seats that wrote in turn", Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/1.md", "2030-01-02T03:05:30Z")
	}, Want: "DOUBLE-WRITE 1.md: "},
	{Name: "two seats that wrote in turn, a re-run", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/1.md", "2030-01-02T03:05:30Z")
	}, Want: "was written by a0000000000000050 (2030-01-02T02:00:00Z..2030-01-02T03:05:30Z), a0000000000000001 (2030-01-02T03:05:00Z..2030-01-02T03:05:00Z); no --rerun 1.md@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored); its bytes on disk were last sealed by agent a0000000000000001 --"},
	{Name: "two seats in turn and no seal", Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, s.dir()+"/1.md.draft", "2030-01-02T03:05:30Z")
		s.shard("1").Seals = nil
	}, Want: "; no agent seal row exists for 1.md,"},
	{Name: "a re-run with no start", Do: func(*mergeAdvMainTestScene) {}, Before: []string{"--rerun", "1.md"}, Want: "--rerun 1.md is not <shard>.md@<ISO>"},
	{Name: "a re-run with a fraction", Do: func(*mergeAdvMainTestScene) {}, Before: []string{"--rerun", "1.md@2030-01-02T03:04:00.5Z"}, Want: "the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '2030-01-02T03:04:00.5Z')"},
	{Name: "a re-run of no shard", Do: func(*mergeAdvMainTestScene) {}, Before: []string{"--rerun", "9.md@" + mergeAdvMainTestSpawn}, Want: "9.md is not a shard under "},
	{Name: "a shard re-run twice", Do: func(*mergeAdvMainTestScene) {}, Before: []string{"--rerun", mergeAdvMainTestRerun, "--rerun", mergeAdvMainTestRerun}, Want: "--rerun names 1.md twice;"},
	{Name: "no meta file", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Metas = nil }, Want: ".meta.json is absent; its dispatch id cannot be derived"},
	{Name: "a meta file with no id", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Metas[s.shard("1").Agent] = "{}" }, Want: "carries no toolUseId;"},
	{Name: "a seat that has not stopped", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Probes = nil }, Want: "an adversary that has not stopped has not delivered"},
	{Name: "a dispatch nobody recorded", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Spawns = nil }, Want: "a dispatch the guard never recorded is not an adversary"},
	{Name: "another role", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Spawns[0]["role"] = "dev" }, Want: "dispatched as role dev; only an adversary writes an adversary shard"},
	{Name: "no role", Do: func(s *mergeAdvMainTestScene) { delete(s.shard("1").Spawns[0], "role") }, Want: "dispatched as role <none>;"},
	{Name: "a row with no transcript", Do: func(s *mergeAdvMainTestScene) { delete(s.shard("1").Writes[0], "transcript_path") }},
	{Name: "a row with no transcript of a seat unknown to the probe", Do: func(s *mergeAdvMainTestScene) {
		delete(s.shard("1").Writes[0], "transcript_path")
		s.shard("1").Probes = nil
	}, Want: "in a row that predates transcript_path"},
	{Name: "one dispatch for two shards", Do: func(s *mergeAdvMainTestScene) {
		one := s.shard("2")
		one.Metas[one.Agent] = `{"toolUseId":"` + s.shard("1").ID + `"}`
		one.Probes[0]["tool_use_id"] = s.shard("1").ID
	}, Want: "which also wrote shard 1; one dispatch delivered two shards"},
	{Name: "a write in another tree", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Writes[0]["root"] = "/elsewhere" }, Want: "written under /elsewhere, not this tree ("},
	{Name: "a row that names no tree", Do: func(s *mergeAdvMainTestScene) { delete(s.shard("1").Writes[0], "root") }},
	{Name: "a shard nobody wrote", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Writes = nil }, Want: "1.md has no row in "},
	{Name: "a seat of two passes", Do: func(s *mergeAdvMainTestScene) {
		s.wrote(s.shard("1").Agent, mergeAdvMainTestSprint+"/shards/stories-p2/1.md", mergeAdvMainTestWrote)
	}, Want: "stories-p2/1.md at " + mergeAdvMainTestWrote + ", under another shard dir; one dispatch delivers one shard of one pass, never shards for two merges -- no --rerun"},
	{Name: "a superseded seat of two passes", Before: []string{"--rerun", mergeAdvMainTestRerun}, Do: func(s *mergeAdvMainTestScene) {
		agent, _ := s.earlier("1")
		s.wrote(agent, mergeAdvMainTestSprint+"/shards/stories-p2/1.md", mergeAdvMainTestOld)
	}, Want: "under another shard dir;"},
	{Name: "a seat of an elicitation round and a pass", Mode: "elicitation", Do: func(s *mergeAdvMainTestScene) {
		s.wrote(s.shard("1").Agent, mergeAdvMainTestSprint+"/shards/requirements-p1/1.md", mergeAdvMainTestWrote)
	}, Want: "never shards for two merges\n"},
	{Name: "a seat that wrote in a round and in a series", Do: func(s *mergeAdvMainTestScene) {
		s.wrote(s.shard("1").Agent, mergeAdvMainTestSprint+"/rounds/shards/x-p1/a.md", mergeAdvMainTestWrote)
		s.wrote(s.shard("1").Agent, mergeAdvMainTestSprint+"/shards/stories-adversarial-p1/a.md", mergeAdvMainTestWrote)
	}},
}

func mergeAdvMainTestBegan(at string, bound bool) func(*mergeAdvMainTestScene) {
	return func(s *mergeAdvMainTestScene) {
		s.edit("invoked_at: "+mergeAdvMainTestAt, "invoked_at: "+at, "1")
		if !bound {
			delete(s.shard("1").Spawns[0], "invoked_bound")
		}
	}
}

// mergeAdvMainTestClock gives shard 1 its start, and its dispatch and its last write their times.
func mergeAdvMainTestClock(at, dispatched, wrote string, bound bool) func(*mergeAdvMainTestScene) {
	return func(s *mergeAdvMainTestScene) {
		mergeAdvMainTestBegan(at, bound)(s)
		one := s.shard("1")
		one.Spawns[0]["ts"], one.Writes[0]["ts"], one.Seals[0]["ts"] = dispatched, wrote, wrote
	}
}

const (
	mergeAdvMainTestLast  = "1969-12-31T23:59:59Z"
	mergeAdvMainTestFirst = "1970-01-01T00:00:00Z"
	mergeAdvMainTestYear0 = "0000-01-02T03:04:05Z"
)

// mergeAdvMainTestBounds: when a shard says its adversary began.
var mergeAdvMainTestBounds = []mergeAdvMainTestCase{
	{Name: "61 s before its dispatch", Do: mergeAdvMainTestBegan("2030-01-02T03:02:59Z", true), Want: "claims invoked_at 2030-01-02T03:02:59Z, 61 s before its dispatch toolu_"},
	{Name: "60 s before its dispatch", Do: mergeAdvMainTestBegan("2030-01-02T03:03:00.75Z", true)},
	{Name: "61 s after its last write", Do: mergeAdvMainTestBegan("2030-01-02T03:06:01Z", true), Want: "claims invoked_at 2030-01-02T03:06:01Z, 61 s after its dispatch toolu_"},
	{Name: "60 s after its last write", Do: mergeAdvMainTestBegan("2030-01-02T03:06:00Z", true)},
	{Name: "no time of any day", Do: mergeAdvMainTestBegan("2030-13-02T03:06:00Z", true), Want: "invoked_at 2030-13-02T03:06:00Z is not a calendar time"},
	{Name: "no stamp was asked for, before", Do: mergeAdvMainTestBegan("2030-01-02T03:02:59Z", false), Note: "WARN: "},
	{Name: "no stamp was asked for, after", Do: mergeAdvMainTestBegan("2030-01-02T03:06:01Z", false), Note: "so it merges unrefused"},
	{Name: "no stamp was asked for, no time", Do: mergeAdvMainTestBegan("2030-13-02T03:06:00Z", false), Note: "is not a calendar time"},
	{Name: "a dispatch time that is none", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Spawns[0]["ts"] = "noon" }, Want: "carries a spawn-ledger ts that is not ISO 8601 (noon)"},
	{Name: "a write time that is none", Do: func(s *mergeAdvMainTestScene) { s.shard("1").Writes[0]["ts"] = "noon" }, Want: "carries a ts that is not ISO 8601"},
	{Name: "a write time that is none, unasked", Do: func(s *mergeAdvMainTestScene) {
		s.shard("1").Writes[0]["ts"] = "noon"
		delete(s.shard("1").Spawns[0], "invoked_bound")
	}},
	{Name: "a minute of 60 s", Do: mergeAdvMainTestBegan("2030-01-02T03:04:60Z", true), Want: "invoked_at 2030-01-02T03:04:60Z is not a calendar time"},
	{Name: "no stamp was asked for, a minute of 60 s", Do: mergeAdvMainTestBegan("2030-01-02T03:04:60Z", false), Note: "invoked_at 2030-01-02T03:04:60Z is not a calendar time"},
	{Name: "a day its month has not", Do: mergeAdvMainTestBegan("2030-02-30T03:04:05Z", true), Want: "invoked_at 2030-02-30T03:04:05Z is not a calendar time"},
	{Name: "no stamp was asked for, a day its month has not", Do: mergeAdvMainTestBegan("2030-02-30T03:04:05Z", false), Note: "invoked_at 2030-02-30T03:04:05Z is not a calendar time"},
	{Name: "a dispatch in a minute of 60 s", Do: mergeAdvMainTestClock(mergeAdvMainTestAt, "2030-01-02T03:03:60Z", mergeAdvMainTestWrote, true), Want: "carries a spawn-ledger ts that is not ISO 8601 (2030-01-02T03:03:60Z)"},
	{Name: "a write on a day its month has not", Do: mergeAdvMainTestClock(mergeAdvMainTestAt, mergeAdvMainTestSpawn, "2030-02-30T03:05:00Z", true), Want: "carries a ts that is not ISO 8601"},
	{Name: "the last second of 1969", Do: mergeAdvMainTestClock(mergeAdvMainTestLast, mergeAdvMainTestFirst, mergeAdvMainTestFirst, true), Want: "invoked_at " + mergeAdvMainTestLast + " is not a calendar time"},
	{Name: "no stamp was asked for, the last second of 1969", Do: mergeAdvMainTestClock(mergeAdvMainTestLast, mergeAdvMainTestFirst, mergeAdvMainTestFirst, false), Note: "invoked_at " + mergeAdvMainTestLast + " is not a calendar time"},
	{Name: "the second before the last of 1969", Do: mergeAdvMainTestClock("1969-12-31T23:59:58Z", mergeAdvMainTestFirst, mergeAdvMainTestFirst, true), Want: "is not a calendar time"},
	{Name: "the first second of 1970", Do: mergeAdvMainTestClock(mergeAdvMainTestFirst, mergeAdvMainTestFirst, mergeAdvMainTestFirst, true)},
	{Name: "a dispatch in the last second of 1969", Do: mergeAdvMainTestClock(mergeAdvMainTestFirst, mergeAdvMainTestLast, mergeAdvMainTestFirst, true), Want: "carries a spawn-ledger ts that is not ISO 8601 (" + mergeAdvMainTestLast + ")"},
	{Name: "a write in the last second of 1969", Do: mergeAdvMainTestClock(mergeAdvMainTestFirst, mergeAdvMainTestFirst, mergeAdvMainTestLast, true), Want: "carries a ts that is not ISO 8601"},
	{Name: "the year 0", Do: mergeAdvMainTestClock(mergeAdvMainTestYear0, mergeAdvMainTestYear0, mergeAdvMainTestYear0, true), Want: "invoked_at " + mergeAdvMainTestYear0 + " is not a calendar time"},
	{Name: "no stamp was asked for, the year 0", Do: mergeAdvMainTestClock(mergeAdvMainTestYear0, mergeAdvMainTestYear0, mergeAdvMainTestYear0, false), Note: "invoked_at " + mergeAdvMainTestYear0 + " is not a calendar time"},
	{Name: "the last second of 1899", Do: mergeAdvMainTestClock("1899-12-31T23:59:59Z", "1900-01-01T00:00:00Z", "1900-01-01T00:00:00Z", true), Want: "is not a calendar time"},
	{Name: "the first second of 1900", Do: mergeAdvMainTestClock("1900-01-01T00:00:00Z", "1900-01-01T00:00:00Z", "1900-01-01T00:00:00Z", true)},
	{Name: "the last second of the year 9999", Do: mergeAdvMainTestClock("9999-12-31T23:59:59Z", "9999-12-31T23:59:59Z", "9999-12-31T23:59:59Z", true)},
}

// critical makes the first finding of a shard a CRITICAL.
func (s *mergeAdvMainTestScene) critical(keys ...string) {
	s.edit("findings_critical: 0", "findings_critical: 1", keys...)
	s.edit("findings_major: 1", "findings_major: 0", keys...)
	s.edit("F-1 — MAJOR", "F-1 — CRITICAL", keys...)
}

// underived says of a shard's MAJOR that it is underived.
func (s *mergeAdvMainTestScene) underived(keys ...string) {
	s.edit("findings_major_underived: 0", "findings_major_underived: 1", keys...)
}

// mergeAdvMainTestVerdicts: Note is the end of the MERGED line.
var mergeAdvMainTestVerdicts = []mergeAdvMainTestCase{
	{Name: "over the MAJOR ceiling", Do: func(*mergeAdvMainTestScene) {}, Note: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=0 major=4 underived=0 blocking=4 ceiling=3\n"},
	{Name: "at the MAJOR ceiling", Do: func(s *mergeAdvMainTestScene) { s.underived("2") }, Note: " verdict=EXIT_CONDITION_MET shards=4 critical=0 major=4 underived=1 blocking=3 ceiling=3\n"},
	{Name: "one CRITICAL", Do: func(s *mergeAdvMainTestScene) { s.critical("2") }, Note: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=1 major=3 underived=0 blocking=3 ceiling=3\n"},
	{Name: "a part and a cross shard with one CRITICAL", Do: func(s *mergeAdvMainTestScene) {
		s.critical("2", "cross")
		for _, key := range []string{"2", "cross"} {
			s.edit("findings_major: 0", "findings_critical_prior_scope: 1\nfindings_major: 0", key)
			s.edit("a broken promise in "+key, "the ledger drops every second row silently", key)
			s.edit("body of the finding", "quote: S02: line 3 of story 2 says what it says", key)
		}
	}, Note: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=1 major=2 underived=0 blocking=2 ceiling=3\n"},
	{Name: "a shard that declares the divergence", Do: mergeAdvMainTestEdit("EXIT_CONDITION_NOT_MET", "DIVERGENT_HARD_BLOCK", "2"), Note: " verdict=DIVERGENT_HARD_BLOCK shards=4 critical=0 major=4 underived=0 blocking=4 ceiling=3\n"},
	{Name: "a cross shard for each group", Do: func(s *mergeAdvMainTestScene) { s.grouped() }, Note: " critical=0 "},
}

// grouped puts a cross shard for each group in place of the lone one.
func (s *mergeAdvMainTestScene) grouped() {
	text := s.shard(mergeAdvSetCross).Text
	s.drop(mergeAdvSetCross)
	for i, g := range s.groups() {
		_, ordinals, _ := strings.Cut(g.Line(), "\t")
		ords := strings.Split(ordinals, ",")
		one := s.add(fmt.Sprintf("%s-%d", mergeAdvSetCross, g.Number), strings.ReplaceAll(text, ": 1, 2\n", ": "+ords[0]+", "+ords[1]+"\n"))
		one.Agent, one.ID, one.Writes, one.Seals, one.Spawns, one.Probes = "", "", nil, nil, nil, nil
		one.Metas = map[string]string{}
		one.Agent, one.ID = s.writer(one, 20+i, mergeAdvMainTestSpawn, mergeAdvMainTestWrote)
	}
}
