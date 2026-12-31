package round

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// joinUnlookedFS notes every question put to the file system and refuses one of them.
type joinUnlookedFS struct {
	base.FS
	spell func(string) string // a path without the scene's own directories
	asked []string
	fail  string
	wrote bool // anything
	filed bool // a repair record
}

func (f *joinUnlookedFS) ask(op, p string) error {
	q := op + " " + f.spell(p)
	if !slices.Contains(f.asked, q) {
		f.asked = append(f.asked, q)
	}
	if q == f.fail {
		return &fs.PathError{Op: op, Path: p, Err: fs.ErrPermission}
	}
	return nil
}

func (f *joinUnlookedFS) ReadFile(p string) ([]byte, error) {
	if err := f.ask("read", p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f *joinUnlookedFS) Stat(p string) (base.Info, error) {
	if err := f.ask("stat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Stat(p)
}

func (f *joinUnlookedFS) Lstat(p string) (base.Info, error) {
	if err := f.ask("lstat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Lstat(p)
}

func (f *joinUnlookedFS) ReadDir(p string) ([]string, error) {
	if err := f.ask("list", p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f *joinUnlookedFS) WriteFile(p string, data []byte, mode uint32) error {
	f.wrote = true
	f.filed = f.filed || strings.Contains(joinBase(p), "-repair-p")
	return f.FS.WriteFile(p, data, mode)
}

func (f *joinUnlookedFS) Append(p string, data []byte, mode uint32) error {
	f.wrote = true
	return f.FS.Append(p, data, mode)
}

func (f *joinUnlookedFS) Remove(p string) error {
	f.wrote = true
	return f.FS.Remove(p)
}

// joinUnlookedScene is a run that passes: the World it reads, and the run.
type joinUnlookedScene func(t *testing.T) (w *base.World, run func() base.Result)

func joinUnlookedParty(t *testing.T) *joinTestScene {
	s := joinTestNew(t)
	joinPartTestPut(t, s.w, s.slot+"/shards/stories-party-repair-p1/1.md",
		strings.Replace(joinPartTestGood, "- disposition", "- source: p-tea.md#F-1\n- disposition", 1))
	joinPartTestPut(t, s.w, s.w.Root+"/"+joinSeatRulebook, "The "+joinSeatRowToken+".\n")
	joinPartTestPut(t, s.w, record.OutputPath(s.w, joinSeatParty+"/s7/p-tea.md"), "# seat\n\n## F-1 a finding\nseat-complete: p tea 1 findings=1\n")
	s.args = append(s.args, "--artifact", "stories-party")
	return s
}

// joinSecondRootMark stands for the project's place in the first round's filed plan while it is prepared.
const joinSecondRootMark = "<root>"

// joinSecondRespell writes the filed plan of the repair directory dir with from spelled as to.
func joinSecondRespell(w base.World, dir, from, to string) error {
	at := record.JoinPlanPath(dir)
	plan, err := w.FS.ReadFile(at)
	if err != nil {
		return err
	}
	if !bytes.Contains(plan, []byte(from)) {
		return errors.New(at + " does not name " + from)
	}
	return w.FS.WriteFile(at, bytes.ReplaceAll(plan, []byte(from), []byte(to)), 0o644)
}

// joinSecondMade is a project whose first round is joined and committed, with the parts of the second written. The join's
// seal of its record and its filed plan name the project's place: the seal is left out here and the plan respelled, and
// joinSecondRound writes both for the copy.
var joinSecondMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	slot, dir, args := joinTestLaid(w)
	put := func(path, text string) error {
		if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
			return err
		}
		return w.FS.WriteFile(path, []byte(text), 0o644)
	}
	if err := errors.Join(put(dir+"/1.md", joinPartTestGood), joinTestWrote(w, "a1", "tree/a.md", joinTestFirstWrite(w)),
		put(slot+"/stories-adversarial-p1.md", "# review\n"+base.EraToken+"\n")); err != nil {
		return err
	}
	ledger, err := w.FS.ReadFile(record.ArtifactLedgerPath(w))
	if err != nil {
		return err
	}
	if res := Join(w, args); res.Exit != 0 {
		return errors.New("the first round: " + m.Control.Stderr())
	}
	if err := errors.Join(w.FS.WriteFile(record.ArtifactLedgerPath(w), ledger, 0o644), put(slot+"/shards/stories-repair-p2/1.md", joinPartTestGood),
		joinSecondRespell(w, dir, w.Root, joinSecondRootMark), joinSeatTestGit(w, 1000, "add", "-A")); err != nil {
		return err
	}
	return joinSeatTestGit(w, 1000, "commit", "-q", "--allow-empty", "-m", "x")
})

// joinSecondRound is a copy of joinSecondMade, its seal and its plan written for this place.
func joinSecondRound(t *testing.T) *joinTestScene {
	t.Helper()
	w, c, _ := joinSecondMade.Copy(t)
	s := &joinTestScene{t: t, w: w, c: c}
	s.slot, s.dir, s.args = joinTestLaid(w)
	if err := joinSecondRespell(w, s.dir, joinSecondRootMark, w.Root); err != nil {
		t.Fatal(err)
	}
	out := s.slot + "/stories-repair-p1.md"
	body, err := w.FS.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := seal.Record(w, record.OutputDir(w), joinProgram, seal.Sha(body), out); err != nil || got.Status != seal.RecordAppended {
		t.Fatalf("the seal of the first round's record: %+v, %v", got, err)
	}
	return s
}

var joinUnlookedScenes = map[string]joinUnlookedScene{
	"files": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinTestNew(t)
		return &s.w, func() base.Result { return Join(s.w, s.args) }
	},
	"review pass": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinCoeTestNew(t, "1", "1.md#F-1")
		s.coe("1", ".era", joinCoeTestEra)
		s.coe("1", "1.md", joinCoeTestShard)
		return &s.w, func() base.Result { return Join(s.w, s.args) }
	},
	"party": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinUnlookedParty(t)
		return &s.w, func() base.Result { return Join(s.w, s.args) }
	},
	"party part": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinUnlookedParty(t)
		return &s.w, func() base.Result {
			return JoinPart(s.w, []string{s.slot + "/shards/stories-party-repair-p1/1.md"})
		}
	},
	"party record": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinUnlookedParty(t)
		if res := Join(s.w, s.args); res.Exit != 0 {
			t.Fatal(s.c.Stderr())
		}
		return &s.w, func() base.Result {
			return JoinRecordSources(s.w, []string{"--sprint", "7", s.slot + "/stories-party-repair-p1.md"})
		}
	},
	"document": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinDocTestNew(t)
		s.shifted()
		return &s.w, func() base.Result { res, _, _ := s.join("--keep-sections"); return res }
	},
	"lane": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinDocTestNew(t)
		s.keep()
		s.part(s.lane, "1", "2", "")
		s.row("a1", "2", 500)
		return &s.w, func() base.Result { res, _, _ := s.laneJoin(s.sectionsRel()); return res }
	},
	"subject": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinSubjTestNew(t, joinSubjTestSetup{})
		s.repaired("")
		return &s.w, func() base.Result { res, _, _ := s.join(); return res }
	},
	"worklist": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinSubjTestNew(t, joinSubjTestSetup{})
		s.repaired("")
		if res, _, errs := s.join(); res.Exit != 0 {
			t.Fatal(errs)
		}
		return &s.w, func() base.Result { return joinWlVerb(s.w, []string{s.dir(), "--record", s.rec()}) }
	},
	"document worklist": func(t *testing.T) (*base.World, func() base.Result) {
		w, _ := basetest.World(t)
		joinWlTestDocument(t, w)
		return &w, func() base.Result { return joinWlVerb(w, []string{"r", "--record", "rec.md"}) }
	},
	"second round": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinSecondRound(t)
		return &s.w, func() base.Result { return Join(s.w, append(slices.Clone(s.args), "--pass", "2")) }
	},
	"restarted review": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinCoeTestNew(t, "2", "1.md#F-1")
		s.coe("2", ".era", joinCoeTestEra+base.EraRestart+" 2\n")
		s.coe("2", "1.md", joinCoeTestShard)
		return &s.w, func() base.Result { return Join(s.w, s.args) }
	},
	"serial review": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinCoeTestNew(t, "1", joinCoePassName("1")+"#F-1")
		joinPartTestPut(t, s.w, s.slot+"/"+joinCoePassName("1"), joinCoeTestEra+joinCoeTestShard)
		return &s.w, func() base.Result { return Join(s.w, s.args) }
	},
	"files lane": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinTestNew(t)
		joinPartTestPut(t, s.w, s.slot+"/shards/stories-serial-repair-p1/1.md", joinPartTestGood)
		joinPartTestPut(t, s.w, s.slot+"/shards/stories-repair-p1/sections/notes.md", "no copy\n")
		if err := s.w.FS.Mkdir(s.slot+"/shards/stories-repair-p1/sections/2.md", 0o755); err != nil {
			t.Fatal(err)
		}
		return &s.w, func() base.Result { return Join(s.w, append(slices.Clone(s.args), "--artifact", "stories-serial")) }
	},
	"lane part": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinDocTestNew(t)
		s.keep()
		s.part(s.lane, "1", "2", "")
		s.row("a1", "2", 500)
		return &s.w, func() base.Result { return JoinPart(s.w, []string{s.lane + "/1.md"}) }
	},
	"routed record": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinTestNew(t)
		joinPartTestPut(t, s.w, record.JoinPartitionPath(s.dir), record.JoinPartitionHeader+"\nserial\t2.md#F-9\t-\n")
		if res := Join(s.w, s.args); res.Exit != 0 {
			t.Fatal(s.c.Stderr())
		}
		return &s.w, func() base.Result {
			return JoinRecordEscalations(s.w, []string{"--sprint", "7", s.slot + "/stories-repair-p1.md"})
		}
	},
	"spec": func(t *testing.T) (*base.World, func() base.Result) {
		r := joinSpecTestCommitted(t)
		return &r.w, func() base.Result { return joinUnlookedFault(r.records("x").Fault) }
	},
	"seat round": func(t *testing.T) (*base.World, func() base.Result) {
		s := joinAskTestSeats(t)
		return &s.w, func() base.Result { return joinUnlookedFault(JoinSeatRound(s.w, "p", 7, "").Fault) }
	},
}

func joinUnlookedFault(text string) (res base.Result) {
	if text != "" {
		res.Exit = 2
	}
	return res
}

// joinUnlookedElse is the questions whose refusal ends another way: the scene ("" for any), what the question ends
// with, the exit and what the run says. Each must be met.
var joinUnlookedElse = []struct {
	scene, asks string
	exit        int
	says        string
}{
	// The record is written by then: the run says what was not done, and still files its plan.
	{"", "stat P/" + record.OutputName + "/planning-artifacts", 0, "NOTE: the program seal row for "},
	{"", "stat P/$S", 0, "NOTE: the program seal row for "},
	{"document", "stat P/$S", 2, ""},
	{"lane", "stat P/$S", 2, ""},
	{"party record", "stat P/$S", 2, ""},
	{"routed record", "stat P/$S", 2, ""},
	{"subject", "stat P/" + record.OutputName + "/planning-artifacts", 2, ""},
	{"files", "read P/$S/stories-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/stories-repair-p2.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/stories-serial-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/coe-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/coe-repair-p2.md", 0, "NOTE: the program seal row for "},
	{"party", "read P/$S/stories-party-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/prd-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"", "read P/$S/prd-serial-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"subject", "read P/$S/requirements-repair-p1.md", 0, "NOTE: the program seal row for "},
	{"document", "stat P/$S/prd-repair-p1.md", 0, "permission denied"},
	{"document", "stat P/$S/shards/prd-repair-p1/.subject", 0, "permission denied"},
	{"subject", "stat P/$S/requirements-repair-p1.md", 0, "permission denied"},
	{"subject", "stat P/$S/shards/requirements-repair-p1/.before/SPEC", 0, "permission denied"},
	{"subject", "read P/$S/shards/requirements-repair-p1/.before/SPEC", 0, "permission denied"},
}

// Each question a passing run puts to the file system or to git is refused in turn: no answer of the run may rest
// on it, so the run ends at exit 2.
func TestJoinUnlooked(t *testing.T) {
	var mu sync.Mutex
	met := make([]bool, len(joinUnlookedElse))
	t.Cleanup(func() {
		for i, e := range joinUnlookedElse {
			if !met[i] {
				t.Errorf("no run asks %q (%s)", e.asks, e.scene)
			}
		}
	})
	for name, scene := range joinUnlookedScenes {
		t.Run(name, func(t *testing.T) {
			basetest.Beside(t)
			var w *base.World
			var run func() base.Result
			var f *joinUnlookedFS
			gits, stop := []string{}, ""
			var said *bytes.Buffer
			judge := func(q string) {
				t.Helper()
				said.Reset()
				res := run()
				exit, says := 2, ""
				for i, e := range joinUnlookedElse {
					if (e.scene == "" || e.scene == name) && q == strings.Replace(e.asks, "$S", record.OutputName+"/planning-artifacts/s7", 1) {
						exit, says = e.exit, e.says
						mu.Lock()
						met[i] = true
						mu.Unlock()
					}
				}
				if res.Exit != exit || !strings.Contains(said.String(), says) || exit != 0 && f.filed {
					t.Errorf("%s: exit %d, want %d and %q; filed %v\n%s", q, res.Exit, exit, says, f.filed, said)
				}
			}
			fresh := func() {
				w, run = scene(t)
				said = &bytes.Buffer{}
				w.Stdout, w.Stderr = said, said
				real, err := base.PhysicalPath(w.FS, w.Root, w.Root)
				if err != nil {
					t.Fatal(err)
				}
				root := w.Root
				// Each world stands in a directory of its own name: what is asked of it has one spelling in all of them.
				above := real[:strings.LastIndexByte(real, '/')]
				spell := func(p string) string {
					p = strings.ReplaceAll(strings.ReplaceAll(p, real, "P"), root, "R")
					return strings.ReplaceAll(p, above, "U")
				}
				f = &joinUnlookedFS{FS: w.FS, spell: spell}
				w.FS = f
				// git's reads are kept within one scene's project (basetest.Answers), inside what notes and refuses a command, which so
				// sees each. `status` is not listed. What a run writes is files of the project, which none of the four looks at, and no
				// scene passes --output to log or show.
				start := basetest.Answers(w.Run, []string{"rev-parse", "log", "show", "ls-tree"}, nil)
				w.Run = func(c base.Cmd) base.Out {
					q := spell(strings.Join(c.Argv, " "))
					if !slices.Contains(gits, q) {
						gits = append(gits, q)
					}
					if q == stop {
						return base.Out{Exit: 128, Stderr: []byte("fatal: no\n")}
					}
					return start(c)
				}
			}
			fresh()
			if res := run(); res.Exit != 0 {
				t.Fatalf("control: exit %d", res.Exit)
			}
			asks, cmds := f.asked, gits
			fresh()
			for _, q := range asks {
				f.fail = q
				judge(q)
				if f.wrote {
					fresh()
				}
			}
			f.fail = ""
			for _, q := range cmds {
				stop = q
				judge(q)
				if f.wrote {
					fresh()
				}
			}
			if len(asks) == 0 {
				t.Error("nothing was asked")
			}
		})
	}
}
