package round

import (
	"io/fs"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// convUnreadFS refuses one look: an operation on a path. It notes every look made through it.
type convUnreadFS struct {
	base.FS
	refuse string
	seen   map[string]bool
}

func (f convUnreadFS) look(op, path string) error {
	f.seen[op+" "+path] = true
	if op+" "+path == f.refuse {
		return &fs.PathError{Op: op, Path: path, Err: fs.ErrPermission}
	}
	return nil
}

func (f convUnreadFS) ReadFile(p string) ([]byte, error) {
	if err := f.look("read", p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f convUnreadFS) Stat(p string) (base.Info, error) {
	if err := f.look("stat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Stat(p)
}

func (f convUnreadFS) Lstat(p string) (base.Info, error) {
	if err := f.look("lstat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Lstat(p)
}

func (f convUnreadFS) ReadDir(p string) ([]string, error) {
	if err := f.look("readdir", p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f convUnreadFS) Readlink(p string) (string, error) {
	if err := f.look("readlink", p); err != nil {
		return "", err
	}
	return f.FS.Readlink(p)
}

func (f convUnreadFS) SameFile(a, b string) (bool, error) {
	if err := f.look("same", a+" "+b); err != nil {
		return false, err
	}
	return f.FS.SameFile(a, b)
}

// convMemoRun is run with git's reads kept (basetest.Answers), for a scene whose repository no longer changes. The verbs compare no working
// tree with git, and pass no --output to log, show or diff.
func convMemoRun(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return basetest.Answers(run, []string{"rev-parse", "log", "show", "ls-tree", "diff", "merge-base"}, nil)
}

// The answers are kept, and any other git command clears them.
func TestConvMemoRun(t *testing.T) {
	t.Parallel()
	asked := 0
	run := convMemoRun(func(base.Cmd) base.Out { asked++; return base.Out{} })
	want := 0
	for _, read := range []string{"rev-parse", "log", "show", "ls-tree", "diff", "merge-base"} {
		for _, c := range []struct {
			sub    string
			starts int
		}{{read, 1}, {read, 0}, {"commit", 1}, {read, 1}} {
			want += c.starts
			if run(base.Cmd{Argv: []string{"git", c.sub}}); asked != want {
				t.Fatalf("%s: git %s: %d starts, want %d", read, c.sub, asked, want)
			}
		}
	}
}

// convUnreadScene is a project and a series in it, or the pass files of one.
type convUnreadScene struct {
	name string
	w    base.World
	args []string
}

func convUnreadScenes(t *testing.T) []convUnreadScene {
	open := convJoinedOpenSeries(t, false)

	capped := convSceneRuled(t)
	capped.approves(3)
	for n := 1; n <= 3; n++ {
		capped.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	capped.rec("CHANGE_APPROACH", 3, "a", "b")
	capped.pass(4, convVerdictMet, 0, 0, "b", "resolves_divergence: x-resolution-p3.md")

	wrote := string(convCoreBlock("verdict: "+convVerdictNotMet, "findings_critical: 1", "findings_major: 0", "artifact_sha: "+convSceneSha("b"),
		"invoked_at: 2026-05-01T02:00:00Z", "shard_tool_use_ids: 01=toolu_x"))
	changed := convChangedScene(t, wrote, wrote+"more\n", true)

	coe := convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay3)
	doc := "artifact: " + coe.put(convKTestSprint+"/carry-over-evaluation.md", "x\n")
	first, second := coe.pass("coe-adversarial-p1.md", convKDay4, doc), coe.pass("coe-adversarial-p2.md", convKDay5, doc)

	subject := convKTestSubjectScene(t, "0.952.0", convKDay1, "9999.0.0", convKDay3)
	manifest, old := convKTestSprint+"/"+convKManifestName, convSceneSha("a")
	whole := subject.pass("prd-adversarial-p1.md", convKDay4, "artifact: "+manifest, "artifact_sha: SPEC="+old+" prd="+old)
	one := subject.pass("spec-adversarial-p1.md", convKDay4, "artifact: papers/spec.md", "artifact_sha: "+old)

	mapped := convKTestSceneToChange(t, basetest.OnlyThisTest, "0.700.0", convKDay1, "9999.0.0", convKDay3)
	table := "| id | story |\n|--|--|\n| ST5-2.3-01 | 2.3"
	strategy := convKTestSprint + "/" + convJ2Strategy
	for _, text := range []string{table + " |\n", "between\n"} {
		mapped.put(strategy, text)
		convTestGit(t, mapped.w, mapped.w.Root, convKDay1, "add", "-f", strategy)
		convTestGit(t, mapped.w, mapped.w.Root, convKDay1, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
	}
	mapped.put(strategy, table+"a |\n")
	was, now := convSha([]byte(table+" |\n")), convSha([]byte(table+"a |\n"))
	mapped.put(convKTestSprint+"/a-repair-p1.md", convJ2TestTriple(strategy, was, now))
	carried := mapped.pass("a-adversarial-p1.md", convKDay4, "artifact: "+strategy, "artifact_sha: "+was)

	stories := convElicTestNewToChange(t, basetest.OnlyThisTest, 3, basetest.Installed())
	stories.status("full")
	(&convKScene{t, stories.w}).install("0.700.0", convKDay1, "9999.0.0", convKDay3)
	stories.put("stories-adversarial-p1.md", convTestPass("verdict: "+convVerdictMet, "findings_critical: 0", "findings_major: 0",
		"invoked_at: "+convKDay4, "artifact: "+stories.base+"stories"))

	return []convUnreadScene{
		{"an open series with a fault for each open arm", open.w, open.args()},
		{"a capped series walked on a record", capped.w, capped.args()},
		{"a pass whose bytes are not the ledger's", changed.w, changed.args()},
		{"a carry-over evaluation", coe.w, []string{first, second}},
		{"a requirements subject", subject.w, []string{whole}},
		{"a file the subject lists", subject.w, []string{one}},
		{"a test strategy carried by a repair", mapped.w, []string{carried}},
		{"a sprint's stories", stories.w, []string{stories.w.Root + "/" + stories.base + "stories-adversarial-p1.md"}},
	}
}

// convUnreadNamed says whether an answer names what it could not read, beside a verdict no softer than the first:
// every rule's finding still there, and one more or the same state and kinds.
func convUnreadNamed(first, r base.Result) bool {
	had, now := first.Values[ConvValueUnjudged]+first.Values[ConvValueUnverifiable], r.Values[ConvValueUnjudged]+r.Values[ConvValueUnverifiable]
	for _, arm := range strings.Fields(convSceneArms(first.Findings)) {
		if !convJoinedHas(r, arm) {
			return false
		}
	}
	if r.Exit > first.Exit && len(r.Findings) > len(first.Findings) {
		return true
	}
	return len(now) > len(had) && r.Exit == first.Exit && r.Values[ConvValueState] == first.Values[ConvValueState] && r.Values[ConvValueKinds] == first.Values[ConvValueKinds]
}

// Every look a verb makes and every git command it starts is refused once. The verb then could not run, or names
// what it could not read beside a verdict no softer, or its answer is word for word the same and the look was at a
// directory above the project.
func TestConvUnread(t *testing.T) {
	basetest.Beside(t)
	verbs := append([]convJoinedVerb{{"the hooks", ConvHookState}}, convJoinedVerbs...)
	for _, s := range convUnreadScenes(t) {
		run, disk := convMemoRun(s.w.Run), s.w.FS
		for _, v := range verbs {
			ask := func(refuse string, failed int) (base.Result, convUnreadFS, []string) {
				w, files := s.w, convUnreadFS{disk, refuse, map[string]bool{}}
				var gits []string
				w.FS = files
				w.Run = func(c base.Cmd) base.Out {
					if gits = append(gits, strings.Join(c.Argv, " ")); len(gits) == failed {
						return base.Out{Exit: 128}
					}
					return run(c)
				}
				return v.Run(w, s.args), files, gits
			}
			first, files, gits := ask("", 0)
			if first.Exit == 2 {
				t.Errorf("%s, %s: not judged: %+v", s.name, v.Name, first)
				continue
			}
			held := func(name string, r base.Result) {
				couldNot := r.Exit == 2 || v.Name == ConvergeKindsVerb && !strings.Contains(r.Values[ConvValueKinds], "RUNNABLE")
				same := convJoinedAnswer(r, "") == convJoinedAnswer(first, "")
				if !couldNot && !same && !convUnreadNamed(first, r) {
					t.Errorf("%s, %s, %s: %+v", s.name, v.Name, name, r)
				}
				if outside := strings.Contains(name, " /") && !strings.Contains(name, " "+s.w.Root); same && !outside {
					t.Errorf("%s, %s, %s: refused, and the answer is the same", s.name, v.Name, name)
				}
			}
			looks := make([]string, 0, len(files.seen))
			for l := range files.seen {
				looks = append(looks, l)
			}
			sort.Strings(looks)
			for _, l := range looks {
				r, _, _ := ask(l, 0)
				held(l, r)
			}
			for i, g := range gits {
				r, _, _ := ask("", i+1)
				held(g, r)
			}
		}
	}
}
