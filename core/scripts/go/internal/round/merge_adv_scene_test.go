package round

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

const (
	mergeAdvMainTestState  = record.OutputName
	mergeAdvMainTestPlan   = mergeAdvMainTestState + "/" + "planning-artifacts"
	mergeAdvMainTestSprint = mergeAdvMainTestPlan + "/s9"
	mergeAdvMainTestSpawn  = "2030-01-02T03:04:00Z" // when each shard was dispatched
	mergeAdvMainTestAt     = "2030-01-02T03:04:05Z" // when each adversary began
	mergeAdvMainTestWrote  = "2030-01-02T03:05:00Z" // when each shard was written
)

type mergeAdvMainTestObject map[string]any

// mergeAdvMainTestShard is one shard with every record the harness keeps of it. A nil record is not written.
type mergeAdvMainTestShard struct {
	Name, Key, Text string
	Agent, ID       string
	Writes          []mergeAdvMainTestObject // the first is the shard's own
	Seals           []mergeAdvMainTestObject // a seal with no sha256 takes the shard's
	Spawns, Probes  []mergeAdvMainTestObject
	Metas           map[string]string // by agent
}

// mergeAdvMainTestScene is a repository about to be merged.
type mergeAdvMainTestScene struct {
	t      *testing.T
	w      base.World
	ctl    *basetest.Control
	Mode   string
	Dir    string // the shard directory's name
	K      int
	Files  map[string]string
	Shards []*mergeAdvMainTestShard
	Rows   []mergeAdvMainTestObject // more rows of the write ledger
	Raw    map[string]string        // a ledger written as given, by name
	Args   []string                 // before the shard directory
	Prior  map[string]string        // what a ledger held before this pass, by name
	first  int                      // the seats of the passes before
}

func mergeAdvMainTestJSON(t *testing.T, rows ...mergeAdvMainTestObject) string {
	var b strings.Builder
	for _, r := range rows {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	return b.String()
}

// The installed projects a scene of a merge begins from: with the base commit a subject's manifest names, with the rulebook, and with both, the
// base first.
var mergeAdvBasedMade, mergeAdvRuledMade, mergeAdvBasedRuledMade = mergeAdvMainTestMade(true, false), mergeAdvMainTestMade(false, true), mergeAdvMainTestMade(true, true)

func mergeAdvMainTestMade(based, ruled bool) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		w := m.World
		if based {
			const date = "2026-01-01T00:00:00Z"
			out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z"},
				Argv: []string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost", "commit", "-q", "--allow-empty", "-m", "base"}})
			if out.Err != nil || out.Exit != 0 {
				return fmt.Errorf("git commit: %v %s", out.Err, out.Stderr)
			}
		}
		if ruled {
			return convPreparedCommit(w, "2028-01-01T00:00:00Z", convEraRulebook, ConvEraToken+"\n"+ConvNarrowEraToken+"\n", "rule")
		}
		return nil
	}, basetest.Installed())
}

// mergeAdvMainTestNew is a sound repository. files: k stories; document: one whose parts are counted, k
// ignored; subject: two files that are one part each. pass "" is the elicitation round.
func mergeAdvMainTestNew(t *testing.T, mode, pass string, k int) *mergeAdvMainTestScene {
	t.Helper()
	if mode == mergeAdvDeriveSubject {
		w, ctl, _ := mergeAdvBasedMade.Copy(t)
		return mergeAdvMainTestOver(t, w, ctl, mode, pass, k, "HEAD")
	}
	w, ctl := basetest.World(t, basetest.Installed())
	return mergeAdvMainTestOver(t, w, ctl, mode, pass, k, "")
}

// mergeAdvMainTestRuled is mergeAdvMainTestNew in a project whose rulebook, holding the rules an owed set is bound by, was committed before any
// pass opened.
func mergeAdvMainTestRuled(t *testing.T, mode, pass string, k int) *mergeAdvMainTestScene {
	t.Helper()
	made, at := mergeAdvRuledMade, ""
	if mode == mergeAdvDeriveSubject {
		made, at = mergeAdvBasedRuledMade, "HEAD~1"
	}
	w, ctl, _ := made.Copy(t)
	return mergeAdvMainTestOver(t, w, ctl, mode, pass, k, at)
}

// mergeAdvMainTestRuledToChange is mergeAdvMainTestRuled for a test that then changes the repository with git.
func mergeAdvMainTestRuledToChange(t *testing.T, why basetest.WhyChange, mode, pass string, k int) *mergeAdvMainTestScene {
	t.Helper()
	made, at := mergeAdvRuledMade, ""
	if mode == mergeAdvDeriveSubject {
		made, at = mergeAdvBasedRuledMade, "HEAD~1"
	}
	w, ctl, _ := made.CopyToChange(t, why)
	return mergeAdvMainTestOver(t, w, ctl, mode, pass, k, at)
}

// mergeAdvMainTestOver is the scene in a project that is there. at names the base commit a subject's manifest holds; "" has it committed here.
func mergeAdvMainTestOver(t *testing.T, w base.World, ctl *basetest.Control, mode, pass string, k int, at string) *mergeAdvMainTestScene {
	t.Helper()
	storiesTestSchema(t, w, "")
	s := &mergeAdvMainTestScene{t: t, w: w, ctl: ctl, Mode: mode, Files: map[string]string{}, Raw: map[string]string{}}
	switch mode {
	case mergeAdvDeriveFiles:
		for i := 1; i <= k; i++ {
			text := fmt.Sprintf("# Story %d\n\n", i)
			for j := 0; j < 40; j++ {
				text += fmt.Sprintf("line %d of story %d says what it says and no more\n", j, i)
			}
			s.Files[fmt.Sprintf("%s/stories/S%02d.md", mergeAdvMainTestSprint, i)] = text
		}
	case mergeAdvDeriveDocument:
		doc := "# D\n"
		for i := 0; i < 5; i++ {
			doc += fmt.Sprintf("\n## H%d\n\n%s", i, strings.Repeat(fmt.Sprintf("some words of part %d here\n", i), 30))
		}
		s.Files[mergeAdvMainTestDoc] = doc
	case mergeAdvDeriveSubject:
		if at == "" {
			convTestGit(t, w, w.Root, "2026-01-01T00:00:00Z", "commit", "-q", "--allow-empty", "-m", "base")
			at = "HEAD"
		}
		head := strings.TrimRight(string(mergeGit(w, w.Root, "rev-parse", at).Stdout), "\n")
		s.Files["d/SPEC.md"], s.Files["d/prd.md"] = "# Spec\n\nwhat is wanted\n", "# PRD\n\nwhat is built\n"
		s.Files[mergeAdvMainTestSubject] = string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "9", Trunk: "main", Base: head,
			Files: []record.PartSubjectFile{{Stem: "SPEC", Path: "d/SPEC.md"}, {Stem: "prd", Path: "d/prd.md"}}}))
	}
	s.fill(pass)
	return s
}

const (
	mergeAdvMainTestDoc     = "design/arch.md"
	mergeAdvMainTestSubject = mergeAdvMainTestSprint + "/requirements-subject" + ".md"
)

// next is the pass after s, which has been merged; change moves the files it reviews.
func (s *mergeAdvMainTestScene) next(pass string, change func(files map[string]string)) *mergeAdvMainTestScene {
	s.t.Helper()
	n := &mergeAdvMainTestScene{t: s.t, w: s.w, ctl: s.ctl, Mode: s.Mode, Files: maps.Clone(s.Files), Raw: map[string]string{}, Prior: map[string]string{}, first: s.first + 100}
	now := s.tree()
	for _, name := range []string{"/spawn-ledger.jsonl", "/subagent-context.jsonl", "/planning-artifacts" + "/.artifact-writes.jsonl"} {
		_, base := mergeAdvPlaceSplit(name)
		n.Prior[base] = now[mergeAdvMainTestState+name]
	}
	change(n.Files)
	n.fill(pass)
	return n
}

// fill makes the shards of a pass over the files as they are.
func (s *mergeAdvMainTestScene) fill(pass string) {
	s.t.Helper()
	artifact, sha, value := "stories", "-", "stories"
	switch s.Mode {
	case mergeAdvDeriveFiles:
		s.K = 0
		for path := range s.Files {
			if strings.HasPrefix(path, mergeAdvMainTestSprint+"/stories/") {
				s.K++
			}
		}
	case mergeAdvDeriveDocument:
		artifact, value, s.Args = "arch", mergeAdvMainTestDoc, []string{"--document", mergeAdvMainTestDoc}
		mergeAdvKeysTestPut(s.t, s.w, value, s.Files[value])
		d, err := shard.PartSections(s.w, value, "")
		if err != nil || d.Serial != "" {
			s.t.Fatalf("the document has no parts: %v", err)
		}
		s.K, sha = len(d.Rows), seal.Sha([]byte(s.Files[value]))
	case mergeAdvDeriveSubject:
		s.K, artifact, value, s.Args = 2, "requirements", mergeAdvMainTestSubject, []string{"--subject", "9"}
		sha = "SPEC@" + seal.Sha([]byte(s.Files["d/SPEC.md"])) + " prd@" + seal.Sha([]byte(s.Files["d/prd.md"]))
	}
	s.Dir = artifact + "-p" + pass
	if pass == "" {
		s.Dir = artifact + "-elicitation"
		s.Args = append(s.Args, "--elicitation")
	}
	cite := mergeAdvMainArgs{Mode: s.Mode}.Cite()
	keys := []string{}
	for i := 1; i <= s.K; i++ {
		keys = append(keys, fmt.Sprintf("%0*d", len(fmt.Sprint(s.K)), i))
	}
	for i, key := range append(slices.Clone(keys), mergeAdvSetCross) {
		own, cited := sha, key
		if key == mergeAdvSetCross {
			cited = keys[0] + ", " + keys[1]
		} else if s.Mode == mergeAdvDeriveFiles {
			own = seal.Sha([]byte(s.Files[fmt.Sprintf("%s/stories/S%02d.md", mergeAdvMainTestSprint, i+1)]))
		}
		lines := []string{"# Shard " + key, "<!-- " + mergeAdvBlockOpen, "skill: bmad-review", "invoked_at: " + mergeAdvMainTestAt,
			"mode: sharded", "lead_role: lead", "artifact: " + value, "artifact_sha: " + own,
			"findings_critical: 0", "findings_major: 1", "findings_major_underived: 0", "findings_minor: 1", "verdict: EXIT_CONDITION_NOT_MET", mergeAdvBlockClose + " -->",
			"", "## Findings", "", "### F-1 — MAJOR — a broken promise in " + key, cite + ": " + cited, "body of the finding", "",
			"### F-2 — MINOR — a small matter", cite + ": " + cited, "", "## Notes", "text"}
		text := strings.Join(lines, "\n") + "\n"
		if pass == "" {
			text = strings.NewReplacer("bmad-review", "bmad-advanced-elicitation", "verdict: EXIT_CONDITION_NOT_MET\n", "").Replace(text)
		}
		s.add(key, text)
	}
}

// add puts one more shard in the set, with every record of a sound one.
func (s *mergeAdvMainTestScene) add(key, text string) *mergeAdvMainTestShard {
	n := s.first + len(s.Shards) + 1
	one := &mergeAdvMainTestShard{Name: key + ".md", Key: key, Text: text, Metas: map[string]string{}}
	one.Agent, one.ID = s.writer(one, n, mergeAdvMainTestSpawn, mergeAdvMainTestWrote)
	s.Shards = append(s.Shards, one)
	return one
}

// writer records that an agent was dispatched for a shard, wrote it and stopped.
func (s *mergeAdvMainTestScene) writer(one *mergeAdvMainTestShard, n int, spawned, wrote string) (agent, id string) {
	agent, id = fmt.Sprintf("a%016d", n), fmt.Sprintf("toolu_%024d", n)
	path := mergeAdvMainTestSprint + "/shards/" + s.Dir + "/" + one.Name
	one.Writes = append(one.Writes, mergeAdvMainTestObject{"kind": record.ArtifactKindWrite, "ts": wrote, "path": path, "agent_id": agent,
		"root": s.w.Root, "tool": "Write", "transcript_path": s.w.Root + "/t/sess.jsonl"})
	one.Seals = append(one.Seals, mergeAdvMainTestObject{"kind": record.ArtifactKindSeal, "ts": wrote, "path": path, "agent_id": agent,
		"root": s.w.Root, "tool": "Write", "actor": seal.ActorAgent})
	one.Spawns = append(one.Spawns, mergeAdvMainTestObject{"ts": spawned, "role": "adversary", "tool_use_id": id, "invoked_bound": true})
	one.Probes = append(one.Probes, mergeAdvMainTestObject{"ts": wrote, "agent_id": agent, "tool_use_id": id})
	one.Metas[agent] = `{"toolUseId":"` + id + `","agentType":"adversary"}`
	return agent, id
}

// shard is the shard of a key.
func (s *mergeAdvMainTestScene) shard(key string) *mergeAdvMainTestShard {
	for _, one := range s.Shards {
		if one.Key == key {
			return one
		}
	}
	s.t.Fatalf("no shard %s", key)
	return nil
}

// drop takes a shard's file and records away.
func (s *mergeAdvMainTestScene) drop(key string) {
	gone := s.shard(key)
	for i, one := range s.Shards {
		if one == gone {
			s.Shards = append(s.Shards[:i:i], s.Shards[i+1:]...)
			return
		}
	}
}

// edit replaces text in every shard named, or in all; the text must be there.
func (s *mergeAdvMainTestScene) edit(old, text string, keys ...string) {
	for _, one := range s.Shards {
		if len(keys) > 0 && !strings.Contains(" "+strings.Join(keys, " ")+" ", " "+one.Key+" ") {
			continue
		}
		if !strings.Contains(one.Text, old) {
			s.t.Fatalf("%s does not hold %q", one.Name, old)
		}
		one.Text = strings.Replace(one.Text, old, text, 1)
	}
}

// marks ends each shard in its completion marker.
func (s *mergeAdvMainTestScene) marks() {
	for _, one := range s.Shards {
		one.Text = mergeAdvMainTestSeal(one.Text, len(mergeAdvHdrParse([]byte(one.Text), "stories", "").Findings))
	}
}

func (s *mergeAdvMainTestScene) groups() []shard.PartCrossGroup {
	g, err := shard.PartCrossGroups(s.K)
	if err != nil {
		s.t.Fatal(err)
	}
	return g
}

func (s *mergeAdvMainTestScene) dir() string { return mergeAdvMainTestSprint + "/shards/" + s.Dir }

func (s *mergeAdvMainTestScene) out() string {
	return mergeAdvMainTestSprint + "/" + strings.Replace(s.Dir, "-p", "-adversarial-p", 1) + ".md"
}

// save writes the repository.
func (s *mergeAdvMainTestScene) save() {
	s.t.Helper()
	put := func(path, text string) { mergeAdvKeysTestPut(s.t, s.w, path, text) }
	for path, text := range s.Files {
		put(path, text)
	}
	writes := append([]mergeAdvMainTestObject{}, s.Rows...)
	var spawns, probes []mergeAdvMainTestObject
	for _, one := range s.Shards {
		put(s.dir()+"/"+one.Name, one.Text)
		at := time.Date(2030, 1, 2, 3, 5, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(s.w.Root, s.dir(), one.Name), at, at); err != nil {
			s.t.Fatal(err)
		}
		writes = append(writes, one.Writes...)
		for _, row := range one.Seals {
			if row["sha256"] == nil {
				full := mergeAdvMainTestObject{"sha256": seal.Sha([]byte(one.Text))}
				for k, v := range row {
					full[k] = v
				}
				row = full
			}
			writes = append(writes, row)
		}
		spawns, probes = append(spawns, one.Spawns...), append(probes, one.Probes...)
		for agent, meta := range one.Metas {
			put("t/sess/subagents/agent-"+agent+".meta.json", meta)
		}
	}
	for path, rows := range map[string][]mergeAdvMainTestObject{
		mergeAdvMainTestPlan + "/.artifact-writes.jsonl":  writes,
		mergeAdvMainTestState + "/spawn-ledger.jsonl":     spawns,
		mergeAdvMainTestState + "/subagent-context.jsonl": probes,
	} {
		_, name := mergeAdvPlaceSplit(path)
		text, given := s.Raw[name]
		if !given {
			text = s.Prior[name] + mergeAdvMainTestJSON(s.t, rows...)
		}
		if text != "absent" {
			put(path, text)
		}
	}
}

// tree is every file of the repository but git's.
func (s *mergeAdvMainTestScene) tree() map[string]string {
	out := map[string]string{}
	err := filepath.WalkDir(s.w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, s.w.Root), "/")
		if rel == "" {
			rel = "."
		}
		if rel == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[rel] = string(data)
		} else {
			out[rel] = d.Type().String()
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return out
}

// merge runs the verb and gives what it printed on standard output by this run alone.
func (s *mergeAdvMainTestScene) merge(before ...string) (base.Result, string) {
	had := len(s.ctl.Stdout())
	r := MergeAdversarial(s.w, append(append(before, s.Args...), s.dir()))
	return r, s.ctl.Stdout()[had:]
}

// refused runs the verb and holds it to its exit and to leaving the repository as it was.
func (s *mergeAdvMainTestScene) refused(name string, exit int, want string, before ...string) base.Result {
	s.t.Helper()
	was := s.tree()
	had := len(s.ctl.Stderr())
	r, out := s.merge(before...)
	if exit == 2 {
		out = s.ctl.Stderr()[had:]
	} else if !strings.HasPrefix(out, "REFUSED: ") {
		s.t.Errorf("%s: %q does not open as a refusal", name, out)
	}
	if r.Exit != exit || !strings.Contains(out, want) {
		s.t.Errorf("%s: exit %d\n got %q\nwant %q", name, r.Exit, out, want)
	}
	s.same(name, was)
	return r
}

func (s *mergeAdvMainTestScene) same(name string, was map[string]string) {
	s.t.Helper()
	if now := s.tree(); !reflect.DeepEqual(was, now) {
		var moved []string
		for p, text := range now {
			if old, ok := was[p]; !ok || old != text {
				moved = append(moved, p)
			}
		}
		sort.Strings(moved)
		s.t.Errorf("%s: the repository changed: %v", name, moved)
	}
}

// marksAgain ends each shard in a new marker over the text it has now.
func (s *mergeAdvMainTestScene) marksAgain() {
	for _, one := range s.Shards {
		one.Text, _, _ = strings.Cut(one.Text, mergeAdvHdrMarker)
	}
	s.marks()
}

// mergeAdvMainTestSeal ends a shard in a marker the merge admits and that counts its findings.
func mergeAdvMainTestSeal(text string, findings int) string {
	mark := func(sha string) string {
		return fmt.Sprintf("%sstep seat shard sha=%s findings=%d\n", mergeAdvHdrMarker, sha, findings)
	}
	return text + mark(seal.BodyHash([]byte(text+mark("x")), false))
}

// mergeAdvMainTestCase is a repository with one thing changed and what the merge says of it. Want "" is a set
// that merges, and Note is then what is said beside it. An empty Mode is stories, an empty Pass the first.
type mergeAdvMainTestCase struct {
	Name, Mode, Pass string
	Do               func(*mergeAdvMainTestScene)
	Want             string
	Note             string
	Before           []string // arguments
}

func (c mergeAdvMainTestCase) scene(t *testing.T) *mergeAdvMainTestScene {
	t.Helper()
	if c.Mode == "" {
		c.Mode = mergeAdvDeriveFiles
	}
	if c.Pass == "" {
		c.Pass = "1"
	}
	if c.Mode == "elicitation" {
		c.Mode, c.Pass = mergeAdvDeriveSubject, ""
	}
	s := mergeAdvMainTestNew(t, c.Mode, c.Pass, 3)
	c.Do(s)
	s.save()
	return s
}

func mergeAdvMainTestAll(t *testing.T, cases []mergeAdvMainTestCase) {
	t.Helper()
	for _, c := range cases {
		s := c.scene(t)
		if c.Want != "" {
			s.refused(c.Name, 1, c.Want, c.Before...)
			continue
		}
		r, out := s.merge(c.Before...)
		if r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") {
			t.Errorf("%s: %+v %q", c.Name, r, out)
		}
		if (c.Note == "") != (s.ctl.Stderr() == "") || !strings.Contains(s.ctl.Stderr(), c.Note) {
			t.Errorf("%s: standard error %q", c.Name, s.ctl.Stderr())
		}
	}
}
