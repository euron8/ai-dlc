package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// joinCoeTestNew is a repair round of the chain-of-evidence review: one part whose entry names source.
func joinCoeTestNew(t *testing.T, pass, source string) *joinTestScene {
	t.Helper()
	s := joinTestNew(t)
	s.dir = s.slot + "/shards/coe-repair-p" + pass
	s.args[3], s.args[5] = "coe", pass
	joinPartTestPut(t, s.w, s.dir+"/1.md", strings.Replace(joinPartTestGood, "- disposition:", "- source: "+source+"\n- disposition:", 1))
	return s
}

func (s *joinTestScene) coe(pass, name, text string) {
	s.t.Helper()
	joinPartTestPut(s.t, s.w, s.slot+"/shards/coe-p"+pass+"/"+name, text)
}

func (s *joinTestScene) wantCoe(label string, exit int, says string) {
	s.t.Helper()
	res, out, errs := s.join()
	if res.Exit != exit || says == "" && errs != "" || !strings.Contains(errs, says) || (exit == 0) != strings.Contains(out, "JOINED: ") {
		s.t.Errorf("%s: exit %d out %q err %q", label, res.Exit, out, errs)
	}
}

const (
	joinCoeTestEra   = base.EraToken + "\n"
	joinCoeTestShard = "## Findings\n### F-1 MAJOR a finding\n"
)

func TestJoinCoeShards(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		label, source, says string
	}{
		{"resolved", "1.md#F-1", ""},
		{"resolved from the shards directory", "shards/coe-p1/1.md#F-1", ""},
		{"an id not there", "1.md#F-2", "1.md: source 1.md#F-2 is UNRESOLVED"},
		{"a shard not there", "2.md#F-1", "names no seat file"},
		{"a shard whose name opens with a dot", ".h.md#F-1", "names no seat file"},
		{"the pass file, when there are shards", "coe-adversarial-p1.md#F-1", "names no seat file"},
	} {
		s := joinCoeTestNew(t, "1", c.source)
		s.coe("1", ".era", joinCoeTestEra)
		s.coe("1", "1.md", joinCoeTestShard)
		s.coe("1", ".h.md", joinCoeTestShard)
		joinPartTestPut(t, s.w, s.slot+"/coe-adversarial-p1.md", joinCoeTestShard)
		exit := 0
		if c.says != "" {
			exit = 1
		}
		s.wantCoe(c.label, exit, c.says)
	}
}

func TestJoinCoeSerial(t *testing.T) {
	basetest.Beside(t)
	const name = "coe-adversarial-p1.md"
	for _, c := range []struct {
		label, source, pass, says string
	}{
		{"every finding closed", name + "#F-1", joinCoeTestShard + "### F-2 MINOR b\n", ""},
		{"a finding left open", name + "#F-1", joinCoeTestShard + "### F-2 CRITICAL b\n", "REFUSED: " + name + "#F-2 is a CRITICAL/MAJOR finding of the serial pass 1"},
		{"a finding the pass does not carry", name + "#F-3", "## Findings\n### F-1 MINOR a\n", "UNRESOLVED"},
		{"a pass with no byte", name + "#F-1", "", "names no seat file"},
		{"spelled from the current directory", "./" + name + "#F-1", joinCoeTestShard, " alone); a party repair applies"},
		{"spelled from the top", "/" + name + "#F-1", joinCoeTestShard, "names a file outside ("},
		{"spelled from the sprint", "s7/" + name + "#F-1", joinCoeTestShard, "names a file outside ("},
		{"spelled from the planning directory", "planning-artifacts/s7/" + name + "#F-1", joinCoeTestShard, "names a file outside ("},
		{"spelled below its own name", name + "/" + name + "#F-1", joinCoeTestShard, "names a file outside ("},
	} {
		s := joinCoeTestNew(t, "1", c.source)
		s.coe("1", ".era", joinCoeTestEra)
		s.coe("1", ".h.md", joinCoeTestShard) // no shard: its name opens with a dot
		joinPartTestPut(t, s.w, s.slot+"/"+name, c.pass)
		exit := 0
		if c.says != "" {
			exit = 1
		}
		s.wantCoe(c.label, exit, c.says)
	}
	// The whole path of the pass file is no spelling of it either.
	s := joinCoeTestNew(t, "1", "x")
	joinPartTestPut(t, s.w, s.dir+"/1.md", strings.Replace(joinPartTestGood, "- disposition:", "- source: "+s.slot+"/"+name+"#F-1\n- disposition:", 1))
	s.coe("1", ".era", joinCoeTestEra)
	joinPartTestPut(t, s.w, s.slot+"/"+name, joinCoeTestShard)
	s.wantCoe("spelled whole", 1, "names a file outside ("+s.slot+"/"+name+" alone)")

	s = joinCoeTestNew(t, "1", name+"#F-1")
	s.coe("1", ".era", joinCoeTestEra)
	s.wantCoe("no pass file", 1, "REFUSED: no serial pass-1 record at "+s.slot+"/"+name)
}

func TestJoinCoeEra(t *testing.T) {
	basetest.Beside(t)
	const skip = "COE-SOURCES: SKIP pre-era coe\n"
	const bad = "1.md#F-9"
	s := joinCoeTestNew(t, "1", bad)
	s.wantCoe("no shard directory", 0, skip)
	s = joinCoeTestNew(t, "1", bad)
	s.coe("1", ".era", "ai-dlc-era: another\n")
	s.coe("1", "1.md", joinCoeTestShard)
	s.wantCoe("another era", 0, skip)
	// The token in the pass file alone: the shard directory has no era file.
	s = joinCoeTestNew(t, "1", bad)
	joinPartTestPut(t, s.w, s.slot+"/coe-adversarial-p1.md", joinCoeTestEra+joinCoeTestShard)
	s.wantCoe("no era file", 0, skip)

	for _, c := range []struct {
		label, era string
		exit       int
		says       string
	}{
		{"a later pass with no era file", "", 0, ""},
		{"a later pass, no restart line", joinCoeTestEra, 0, skip},
		{"a restart of another pass", joinCoeTestEra + base.EraRestart + " 3\n", 0, skip},
		{"a restart line with more on it", joinCoeTestEra + base.EraRestart + " 2 x\n", 0, skip},
		{"a restart", joinCoeTestEra + base.EraRestart + " 2\n", 1, "source 1.md#F-9 is UNRESOLVED"},
	} {
		s := joinCoeTestNew(t, "2", bad)
		s.coe("1", ".era", joinCoeTestEra)
		s.coe("2", "1.md", joinCoeTestShard)
		if c.era != "" {
			s.coe("2", ".era", c.era)
		}
		s.wantCoe(c.label, c.exit, c.says)
	}
}
