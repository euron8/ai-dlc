package checks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// specEsc is a name with a control byte that fits in one line of a file, and how a check shows it.
const specEsc, specEscShown = "o\x1bd", `o\x1bd`

// specOddRoot moves the World's project under a directory with such a name.
func specOddRoot(t *testing.T, w base.World) base.World {
	t.Helper()
	to := filepath.Join(t.TempDir(), specEsc)
	if err := os.Rename(w.Root, to); err != nil {
		t.Fatal(err)
	}
	w.Root, w.Cwd, w.FS = to, to, base.OSFS(to)
	return w
}

// specSaid runs a verb and gives its exit and all it printed.
func specSaid(w base.World, verb func(base.World, []string) base.Result, args []string) (int, string) {
	var out strings.Builder
	w.Stdout, w.Stderr = &out, &out
	return verb(w, args).Exit, out.String()
}

// Each answer that names a file, a directory, a cite or an argument names it quoted.
func TestSpecNamesInEachAnswer(t *testing.T) {
	const rel = specEsc + "/f"
	rec := anchorRecord()
	files := func(kv ...string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			for i := 0; i < len(kv); i += 2 {
				mutatePut(t, filepath.Join(w.Cwd, kv[i]), kv[i+1], 0o644)
			}
		}
	}
	story := func(lines ...string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			anchorTree(t, w, anchorStory(lines...))
			mutatePut(t, filepath.Join(w.Root, specEsc, rec), "# Locked\n\n## LR-1\n- kept\n", 0o644)
			mutatePut(t, filepath.Join(w.Root, specEsc, "index", rec), "This is a condensed index, not the byte-verbatim record.\n## LR-1\n- kept\n", 0o644)
		}
	}
	const s1 = "plan/stories/s1.md"
	bare := func(t *testing.T) base.World { w, _ := basetest.World(t); return w }
	lexicon := func(t *testing.T) base.World { w, _ := falsifyWorld(t); return w }
	rooted := func(t *testing.T) base.World { w, _ := falsifyWorld(t); return specOddRoot(t, w) }
	oddRoot := func(t *testing.T) base.World { w, _ := basetest.World(t); return specOddRoot(t, w) }
	scoped := func(t *testing.T) base.World {
		x := scopeNew(t)
		mutatePut(t, filepath.Join(x.w.Cwd, specEsc, "answers.md"), mutateRead(t, record.OutputPath(x.w, record.HistoryAnswersName)), 0o644)
		return x.w
	}
	scopeRecord := func(fields ...string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			(&scopeWorld{t: t, w: w}).record(fields...)
			mutatePut(t, filepath.Join(w.Cwd, rel), mutateRead(t, record.SnapshotPath(w)), 0o644)
		}
	}
	both := func(fs ...func(*testing.T, base.World)) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			for _, f := range fs {
				f(t, w)
			}
		}
	}
	yes, cite, none := "scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body), "scope_deferred_items: none"
	window := func(status, floor string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			mutatePut(t, filepath.Join(w.Cwd, rel), falsifyStory("- **AC1 (x).** ok", "  run_not_before: 2026-10-10T00:00:00Z"), 0o644)
			if status != "" {
				mutatePut(t, record.SprintViewPath(w.Root, record.SprintViews[0]), status, 0o644)
			}
			if floor != "" {
				falsifyFloor(t, w, floor)
			}
		}
	}
	ask := func(t *testing.T) base.World {
		c := coverageNew(t, coverageAsk("2026-01-01T00:00:00Z", "do CAP-1"))
		mutatePut(t, filepath.Join(c.w.Cwd, "req"), mutateRead(t, c.requests), 0o644)
		mutatePut(t, filepath.Join(c.w.Cwd, rel), mutateRead(t, c.requests), 0o644)
		return c.w
	}
	covers := func(more ...string) []string { return append([]string{"--requests", "req", "--sprint", "7"}, more...) }
	join := func(t *testing.T) base.World { w, _ := specJoinWorld(t); return w }
	specJoinWire(t)
	scopeWire(t)

	for _, r := range []struct {
		name  string
		world func(*testing.T) base.World
		setup func(*testing.T, base.World)
		verb  func(base.World, []string) base.Result
		args  []string
		exit  int
		says  string
	}{
		{"anchor argument", bare, story("- x"), Anchor, []string{s1, "--" + specEsc}, 2, "unknown argument"},
		{"anchor pointer, sprint in doubt", bare, story("requires_context: "+rec+"#"+specEsc+"LR-S2\u0663-1", "- x"), Anchor, []string{s1}, 1, "requires_context: a character outside ASCII"},
		{"anchor pointer, lines in doubt", bare, story("requires_context: "+rec+"#\u0663-\u0665"+specEsc, "- x"), Anchor, []string{s1}, 1, "requires_context"},
		{"anchor pointer, no file", bare, story("requires_context: "+specEsc+"/none.md#LR-1", "- x"), Anchor, []string{s1}, 1, "requires_context artifact"},
		{"anchor pointer, no anchor", bare, story("requires_context: "+rec+"#"+specEsc, "- x"), Anchor, []string{s1}, 1, "requires_context anchor"},
		{"anchor pointer, no anchor in an odd file", bare, story("requires_context: "+specEsc+"/"+rec+"#LR-7", "- x"), Anchor, []string{s1}, 1, "requires_context anchor"},
		{"anchor claim of no form", bare, story("full_text_source: "+specEsc, "- x"), Anchor, []string{s1}, 1, "form"},
		{"anchor claim on another file", bare, story("full_text_source: "+specEsc+".md:LR-1", "- x"), Anchor, []string{s1}, 1, "source of record is"},
		{"anchor record names", bare, story("full_text_source: "+rec+":LR-1", "- x"), Anchor, []string{s1, "--sor", specEsc}, 1, "source of record is"},
		{"anchor claim, sprint in doubt", bare, story("full_text_source: "+rec+":"+specEsc+"LR-S2\u0663-1", "- x"), Anchor, []string{s1}, 1, "full_text_source: a character outside ASCII"},
		{"anchor claim, lines in doubt", bare, story("full_text_source: "+rec+":\u0663-\u0665"+specEsc, "- x"), Anchor, []string{s1}, 1, "full_text_source"},
		{"anchor claim, no file", bare, story("full_text_source: "+specEsc+"/none.md:LR-1", "- x"), Anchor, []string{s1, "--sor", "none.md"}, 1, "not found on disk"},
		{"anchor claim on an index", bare, story("full_text_source: "+specEsc+"/index/"+rec+":LR-1", "- kept"), Anchor, []string{s1}, 1, "self-declares"},
		{"anchor claim, no anchor", bare, story("full_text_source: "+rec+":"+specEsc, "- x"), Anchor, []string{s1}, 1, "dangling full_text_source"},
		{"anchor claim, no anchor in an odd file", bare, story("full_text_source: "+specEsc+"/"+rec+":LR-7", "- x"), Anchor, []string{s1}, 1, "dangling full_text_source"},
		{"anchor bullet that is not there", bare, story("full_text_source: "+specEsc+"/"+rec+":LR-1", "- lost"), Anchor, []string{s1}, 1, "not byte-present"},
		{"anchor record of a pass", bare, both(story("full_text_source: "+specEsc+"/"+specEsc+":LR-1", "- kept"), files(specEsc+"/"+specEsc, "## LR-1\n- kept\n")), Anchor, []string{s1, "--sor", specEsc}, 0, "verified against"},

		{"falsify option", lexicon, files(), Falsify, []string{"--" + specEsc}, 2, "unknown option"},
		{"falsify cited path", lexicon, files("s.md", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: "+specEsc+"/none")), Falsify, []string{"s.md"}, 1, "that path is not on disk"},
		{"falsify cited anchor", lexicon, files("s.md", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: e.md:"+specEsc), "e.md", "x\n"), Falsify, []string{"s.md"}, 1, "is absent from"},
		{"falsify cited file and anchor", lexicon, files("s.md", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: "+rel+":gone"), rel, "x\n"), Falsify, []string{"s.md"}, 1, "is absent from"},
		{"falsify lexicon", rooted, files("s.md", falsifyStory("- **AC1 (x).** ok")), Falsify, []string{"s.md"}, 0, "lexicon:"},
		{"falsify, no sprint status", rooted, window("", "5"), Falsify, []string{rel}, 2, "no sprint-status file exists"},
		{"falsify, a sprint in doubt", rooted, window("sprint:\u00a0300\nsprint: 2\n", "5"), Falsify, []string{rel}, 2, "which sprint this is"},
		{"falsify, no sprint", rooted, window("name: x\n", "5"), Falsify, []string{rel}, 2, "no top-level integer"},
		{"falsify, a sprint past the floor's digits", rooted, window("sprint: 99999999999999999999999999\n", "5"), Falsify, []string{rel}, 2, "which is no sprint number"},
		{"falsify, a status that is not text", rooted, window("\xff\n", "5"), Falsify, []string{rel}, 2, "could not be read"},
		{"falsify, a close that is no time", rooted, window("sprint: 7\nplanned_close: soon\n", "5"), Falsify, []string{rel}, 1, "planned-close-malformed"},
		{"falsify, no close", lexicon, window("sprint: 7\n", "5"), Falsify, []string{rel}, 1, "planned-close-missing"},
		{"falsify, a window after the close", lexicon, window("sprint: 7\nplanned_close: 2026-01-01T00:00:00Z\n", "5"), Falsify, []string{rel}, 1, "run-window-after-close"},

		{"coverage argument", ask, files(), Coverage, []string{"--" + specEsc, "x"}, 2, "unknown argument"},
		{"coverage step", ask, files(), Coverage, covers("--brief", "b", "--gate-step", specEsc), 2, "must be a step file"},
		{"coverage brief, no such step file", ask, files(), Coverage, covers("--brief", rel+"x", "--gate-step", "none.md"), 2, "the brief is not there"},
		{"coverage brief, not owed yet", ask, func(t *testing.T, w base.World) { specShapeRoute(t, w) }, Coverage, covers("--brief", rel+"x", "--gate-step", "research.md"), 0, "is not owed at"},
		{"coverage brief, owed at the step", ask, func(t *testing.T, w base.World) { specShapeRoute(t, w) }, Coverage, covers("--brief", rel+"x", "--gate-step", "dev.md"), 2, "the brief is not there: "},
		{"coverage snapshot", ask, files("b", "# B\n", rel, "user_request_cite:\u00a0x\n"), Coverage, covers("--brief", "b", "--snapshot", rel), 2, "stands beside it"},
		{"coverage requests of the harness", ask, files("b", "# B\n", rel, record.DecHistFormat(coverageAsk("2026-01-01T00:00:00Z", "[raised] x"))), Coverage, []string{"--requests", rel, "--sprint", "7", "--brief", "b"}, 2, "raised by the harness"},
		{"coverage malformed request", ask, files("b", "# B\n", rel, strings.Replace(record.DecHistFormat(coverageAsk("2026-01-01T00:00:00Z", "do CAP-1")), "- Bytes: 8", "- Bytes: 80", 1)), Coverage, []string{"--requests", rel, "--sprint", "7", "--brief", "b"}, 2, "malformed entry"},
		{"coverage brief in doubt", ask, files(rel, anchorStory("- LR-S7-\u0661 x")), Coverage, covers("--brief", rel), 2, "stands where a digit would"},

		{"shape, no directory", oddRoot, func(t *testing.T, w base.World) { specShapeRoute(t, w) }, SpecShapeSprint, []string{"7", "none.md"}, 1, "is absent at"},
		{"shape, not owed yet", oddRoot, func(t *testing.T, w base.World) { specShapeRoute(t, w) }, SpecShapeSprint, []string{"7", "research.md"}, 0, "is not owed at"},
		{"shape, no route table", oddRoot, files(), SpecShapeSprint, []string{"7", "none.md"}, 2, "cannot be classified"},
		{"shape, no specification", oddRoot, func(t *testing.T, w base.World) { os.MkdirAll(w.Root+"/"+specShapeDir("7"), 0o755) }, SpecShapeSprint, []string{"7", "none.md"}, 1, "holds no"},
		{"shape, two specifications", oddRoot, files(specShapeDir("7")+"/a/SPEC.md", "x", specShapeDir("7")+"/b/SPEC.md", "x"), SpecShapeSprint, []string{"7", "none.md"}, 2, "requires exactly one"},

		{"scope argument", scoped, files(), Scope, []string{"--" + specEsc}, 2, "unknown argument"},
		{"scope field in doubt", scoped, scopeRecord("scope_confirmed:\u3000confirmed", cite, none), Scope, []string{"--snapshot", rel}, 2, "stands beside it"},
		{"scope colon in doubt", scoped, scopeRecord(yes, cite, "scope_deferred_items\u00a0: [CO-S7-X]", none), Scope, []string{"--snapshot", rel}, 2, "before its colon"},
		{"scope, no cite", scoped, scopeRecord(yes, none), Scope, []string{"--answers", specEsc + "/answers.md"}, 1, "there is no scope_confirmed_cite"},
		{"scope, none over answers", scoped, scopeRecord(yes, "scope_confirmed_cite: none", none), Scope, []string{"--answers", specEsc + "/answers.md"}, 1, "recorded answers"},
		{"scope, a malformed answer", scoped, both(scopeRecord(yes, cite, none), files(rel, strings.Replace(record.DecHistFormat(scopeAnswer), "- Bytes: 7", "- Bytes: 70", 1))), Scope, []string{"--answers", rel}, 1, "malformed entry"},
		{"scope, an answer whose time is not text", scoped, both(scopeRecord(yes, cite, none), files(rel, strings.Replace(record.DecHistFormat(scopeAnswer), "00Z --", "00Z\xff --", 1))), Scope, []string{"--answers", rel}, 1, "not UTF-8 text"},
		{"scope, an item that was not filed", scoped, both(scopeRecord(yes, cite, "scope_deferred_items: [CO-S7-A]"), files(rel, "x\n")), Scope, []string{"--backlog", rel}, 1, "resolves to no"},
		{"scope, an item with no status", scoped, both(scopeRecord(yes, cite, "scope_deferred_items: [CO-S7-A]"), files(rel, "### CO-S7-A\n")), Scope, []string{"--backlog", rel}, 1, "carries no status line"},
		{"scope, a closed item", scoped, both(scopeRecord(yes, cite, "scope_deferred_items: [CO-S7-A]"), files(rel, "### CO-S7-A\n"+scopeStatus+"CLOSED\n")), Scope, []string{"--backlog", rel}, 1, "CLOSED item"},
		{"scope, no such repository directory", scoped, scopeRecord(yes, cite), Scope, []string{"--repo", specEsc + "/none"}, 2, "git cannot be asked"},
		{"scope, no repository", scoped, func(t *testing.T, w base.World) {
			scopeRecord(yes, cite)(t, w)
			os.RemoveAll(filepath.Join(w.Root, ".git"))
		}, Scope, []string{"--repo", specEsc}, 1, "is not a git work tree"},
		{"scope, no commit", scoped, func(t *testing.T, w base.World) {
			scopeRecord(yes, cite)(t, w)
			base.OSRunEnv(filepath.Join(w.Cwd, specEsc), basetest.CleanEnv)(base.Cmd{Argv: []string{"git", "init", "-q"}})
		}, Scope, []string{"--repo", specEsc}, 1, "has no commit"},
		{"scope, no stamp", scoped, func(t *testing.T, w base.World) {
			scopeRecord(yes, cite)(t, w)
			gitCommit(t, filepath.Join(w.Cwd, specEsc), "2026-01-01T00:00:00Z")
		}, Scope, []string{"--repo", specEsc}, 1, "predates the field"},
		{"scope, a damaged repository inside another", scoped, func(t *testing.T, w base.World) {
			scopeRecord(yes, cite)(t, w)
			gitCommit(t, filepath.Join(w.Cwd, specEsc), "2026-01-01T00:00:00Z")
			mutatePut(t, filepath.Join(w.Cwd, specEsc, "in", ".git", "HEAD"), "", 0o644)
		}, Scope, []string{"--repo", specEsc + "/in"}, 2, "passes over the repository of"},

		{"join, a baseline line that did not reproduce", join, files(rel, "fr:CAP-9\n"), SpecJoin, []string{"--spec", "spec", "--prd", "prd", "--baseline", rel}, 1, "did NOT reproduce"},
		{"join, a baseline line that did", join, files(rel, "story:"+specEsc+"\n", specEsc+"/"+specEsc, "---\nfrs: [FR-1]\n---\n"), SpecJoin, []string{"--spec", "spec", "--prd", "prd", "--baseline", rel, "--story", specEsc + "/" + specEsc}, 0, "BASELINED"},
		{"join, a stale odd line", join, files("b", "story:"+specEsc+"\n"), SpecJoin, []string{"--spec", "spec", "--prd", "prd", "--baseline", "b"}, 1, "did NOT reproduce"},
	} {
		w := r.world(t)
		r.setup(t, w)
		exit, said := specSaid(w, r.verb, r.args)
		if exit != r.exit || !strings.Contains(said, r.says) || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
			t.Errorf("%s: exit %d, want %d and %q: %q", r.name, exit, r.exit, r.says, said)
		}
	}

	// A session that was not captured, and an anchor of digits outside ASCII around a control character.
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000001"
	c := coverageNew(t, coverageAsk("2026-01-01T00:00:00Z", "do CAP-1"))
	home := t.TempDir()
	c.ctl.SetEnv("HOME", home)
	mutatePut(t, filepath.Join(home, ".claude", "projects", record.TranscriptSlug(c.w.Root), id+".jsonl"), "{}\n", 0o644)
	mutatePut(t, filepath.Join(c.w.Cwd, rel), mutateRead(t, c.requests), 0o644)
	if exit, said := specSaid(c.w, Coverage, []string{"--requests", rel, "--sprint", "7", "--brief", "b", "--session", id}); exit != 2 || !strings.Contains(said, "none is this one") || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
		t.Errorf("a session that was not captured: exit %d %q", exit, said)
	}
	// A cite of a request whose hash line holds no hash: one the harness raised, and one that only quotes.
	earlier := coverageAsk("2026-01-01T00:00:00Z", "do CAP-1")
	for body, says := range map[string]string{"[raised] a task ended": "an entry the harness raised", strings.TrimSuffix(record.DecHistFormat(earlier), "\n"): "only quotes an earlier one"} {
		c := coverageNew(t, earlier, coverageAsk("2026-01-02T00:00:00Z", body))
		mutatePut(t, c.requests, strings.Replace(mutateRead(t, c.requests), coverageSum(body), specEsc, 1), 0o644)
		mutatePut(t, filepath.Join(c.w.Cwd, "b"), "# B\n", 0o644)
		if exit, said := specSaid(c.w, Coverage, []string{"--requests", c.requests, "--sprint", "7", "--brief", "b", "--cite-sha", specEsc}); exit != 2 || !strings.Contains(said, says) || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
			t.Errorf("%s: exit %d %q", says, exit, said)
		}
	}
	for _, form := range []string{"requires_context: " + rec + "#", "full_text_source: " + rec + ":"} {
		w := bare(t)
		story(form+"\u009b3-\u0665", "- x")(t, w)
		if exit, said := specSaid(w, Anchor, []string{s1}); exit != 1 || !strings.Contains(said, "a character outside ASCII in anchor") || strings.Contains(said, "\u009b") {
			t.Errorf("%s: exit %d %q", form, exit, said)
		}
	}

	// The two errors of the blocks' reader, and the answer to a path whose `..` a link turns.
	w := bare(t)
	mutatePut(t, filepath.Join(w.Cwd, rel), "<!-- LOCKED_REQUIREMENTS\u00e9 -->\n- x\n"+anchorShut, 0o644)
	mutatePut(t, filepath.Join(w.Root, "a", "b", "x"), "x", 0o644)
	mutatePut(t, filepath.Join(w.Root, "a", "s.md"), "x", 0o644)
	if err := os.Symlink("../a/b", filepath.Join(w.Root, specEsc, "l")); err != nil {
		t.Fatal(err)
	}
	_, errDir := AnchorBlocks(w, filepath.Join(w.Cwd, specEsc))
	_, errDoubt := AnchorBlocks(w, filepath.Join(w.Cwd, rel))
	_, errUp := anchorStoryDir(w, specEsc+"/l/../s.md")
	for name, err := range map[string]error{"a directory": errDir, "a line in doubt": errDoubt, "a `..` behind a link": errUp} {
		if err == nil || !strings.Contains(err.Error(), specEscShown) || strings.Contains(err.Error(), "\x1b") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// specFaults is a file layer whose calls fail from the one numbered at, or that one alone.
type specFaults struct {
	base.FS
	n    *int
	at   int
	once bool
}

func (f specFaults) hit() bool {
	*f.n++
	return *f.n == f.at || !f.once && *f.n > f.at
}

var errSpecFault = errors.New("the disk answers no more")

func (f specFaults) ReadFile(p string) ([]byte, error) {
	if f.hit() {
		return nil, errSpecFault
	}
	return f.FS.ReadFile(p)
}
func (f specFaults) Stat(p string) (base.Info, error) {
	if f.hit() {
		return base.Info{}, errSpecFault
	}
	return f.FS.Stat(p)
}
func (f specFaults) Lstat(p string) (base.Info, error) {
	if f.hit() {
		return base.Info{}, errSpecFault
	}
	return f.FS.Lstat(p)
}
func (f specFaults) ReadDir(p string) ([]string, error) {
	if f.hit() {
		return nil, errSpecFault
	}
	return f.FS.ReadDir(p)
}
func (f specFaults) WriteFile(p string, b []byte, mode uint32) error {
	if f.hit() {
		return errSpecFault
	}
	return f.FS.WriteFile(p, b, mode)
}
func (f specFaults) Append(p string, b []byte, mode uint32) error {
	if f.hit() {
		return errSpecFault
	}
	return f.FS.Append(p, b, mode)
}
func (f specFaults) Mkdir(p string, mode uint32) error {
	if f.hit() {
		return errSpecFault
	}
	return f.FS.Mkdir(p, mode)
}
func (f specFaults) Remove(p string) error {
	if f.hit() {
		return errSpecFault
	}
	return f.FS.Remove(p)
}
func (f specFaults) SameFile(a, b string) (bool, error) {
	if f.hit() {
		return false, errSpecFault
	}
	return f.FS.SameFile(a, b)
}

// Each call to the disk that a check makes fails once, alone and with every call after it: no name is printed
// as it is, and each of the answers listed is given with the name quoted.
// One project serves every pass of a row: `again`, where a check writes, puts it back as it was. The test command and
// git are answered in the test, for a program that starts is no part of the question.
func TestSpecNamesWhenTheDiskFails(t *testing.T) {
	const rel = specEsc + "/f.md"
	for _, r := range []struct {
		name  string
		world func(t *testing.T) (w base.World, again func())
		verb  func(base.World, []string) base.Result
		args  []string
		says  []string
	}{
		{"mutation-red", func(t *testing.T) (base.World, func()) {
			w, ctl, _ := mutateWorld(t)
			return w, func() {
				tmp := filepath.Join(t.TempDir(), specEsc)
				os.Mkdir(tmp, 0o755)
				ctl.SetEnv("TMPDIR", tmp)
				mutatePut(t, filepath.Join(w.Cwd, specEsc, "__pycache__", "f.pyc"), "x", 0o644)
				mutatePut(t, filepath.Join(w.Cwd, rel), "one\nkeep\n", 0o644)
			}
		}, Mutate, []string{rel, "2", "gone", "grep", "-q", "keep", rel},
			[]string{"no such file", "unreadable", "not writable", "cannot tell whether a backup", "cannot make", "cannot back up", "could not be cleared", "cannot write", "did NOT restore", "are at:", "PROVEN"}},
		{"ac-falsifiability", func(t *testing.T) (base.World, func()) {
			w, _ := falsifyWorld(t)
			w = specOddRoot(t, w)
			mutatePut(t, filepath.Join(w.Cwd, specEsc, "e"), "here\n", 0o644)
			mutatePut(t, filepath.Join(w.Cwd, rel), falsifyStory("- **AC1 (x).** ok", "  prior_evidence: "+specEsc+"/e:here", "  run_not_before: 2026-10-10T00:00:00Z"), 0o644)
			mutatePut(t, record.SprintViewPath(w.Root, record.SprintViews[0]), "sprint: 7\nplanned_close: 2026-11-01T00:00:00Z\n", 0o644)
			falsifyFloor(t, w, "5")
			return w, func() {}
		}, Falsify, []string{"--stories-dir", specEsc},
			[]string{"could not be listed", "could not be looked at", "the cited file", "could not be read"}},
		{"spec-shape", func(t *testing.T) (base.World, func()) {
			w, _ := basetest.World(t)
			w = specOddRoot(t, w)
			mutatePut(t, filepath.Join(w.Root, specShapeDir("7"), "a", "SPEC.md"), specShapeGood, 0o644)
			return w, func() {}
		}, SpecShapeSprint, []string{"7", "none.md"}, []string{"could not be looked at", "could not be listed"}},
		{"draft-stamps", func(t *testing.T) (base.World, func()) {
			w, _ := basetest.World(t)
			draftsPut(t, w, draftsLayerDirs()[0]+"/"+specEsc, "x\n")
			return w, func() {}
		}, Drafts, nil, []string{"could not be read"}},
	} {
		heard, heads := "", map[string]base.Out{}
		made, again := r.world(t)
		for _, once := range []bool{true, false} {
			for at := 1; ; at++ {
				again()
				w := made
				n := 0
				w.FS = specFaults{w.FS, &n, at, once}
				// mutation-red may pass where the first failure came after its test had run on the mutant and the file holds its bytes.
				tested, greps, real := 0, 0, w.Run
				w.Run = func(c base.Cmd) base.Out {
					if c.Argv[0] == "grep" {
						if greps++; greps == 2 { // the first is the baseline
							tested = n
						}
						b, err := os.ReadFile(filepath.Join(made.Cwd, rel))
						if err != nil {
							return base.Out{Exit: 2}
						}
						if strings.Contains(string(b), "keep") {
							return base.Out{}
						}
						return base.Out{Exit: 1}
					}
					asked := strings.Join(c.Argv, "\x00")
					if _, ok := heads[asked]; !ok {
						heads[asked] = real(c)
					}
					return heads[asked]
				}
				exit, said := specSaid(w, r.verb, r.args)
				late := r.name == "mutation-red" && tested > 0 && at > tested && mutateRead(t, filepath.Join(w.Cwd, rel)) == "one\nkeep\n"
				if exit == 0 && n >= at && !late {
					t.Errorf("%s, call %d of the disk failed, alone %v, and the answer is a pass: %q", r.name, at, once, said)
				}
				if strings.Contains(said, "\x1b") {
					t.Errorf("%s, call %d, alone %v: a name printed as it is: %q", r.name, at, once, said)
				}
				heard += said
				if n < at {
					break
				}
			}
		}
		for _, s := range r.says {
			if !strings.Contains(heard, s) {
				t.Errorf("%s: no failure gave %q", r.name, s)
			}
		}
	}
}

// The answers of mutation-red that name its target, its parser or a backup.
func TestMutateNamesAreShownQuoted(t *testing.T) {
	const py, txt = specEsc + "/f.py", specEsc + "/f.txt"
	grep := func(text, file string) []string { return []string{"grep", "-q", text, file} }
	for _, r := range []struct {
		name   string
		args   []string
		exit   int
		says   string
		backup bool
	}{
		{"no parser", append([]string{py, "2", "gone"}, grep("keep", py)...), 2, "is Python source", false},
		{"too few lines", append([]string{txt, "9", "gone"}, grep("keep", txt)...), 2, "cannot be mutated", false},
		{"the line itself", append([]string{txt, "2", "keep"}, grep("keep", txt)...), 2, "is the line it replaces", false},
		{"a parser that does not start", append([]string{"--syntax-check", specEsc + "/none", py, "2", "gone"}, grep("keep", py)...), 2, "could not be run", false},
		{"a parser that fails the file", append([]string{"--syntax-check", "grep " + specEsc, py, "2", "gone"}, grep("keep", py)...), 2, "as it is (exit", false},
		{"a parser that fails the mutant", append([]string{"--syntax-check", "grep -q -e keep -e " + specEsc, py, "2", "gone"}, grep("keep", py)...), 2, "passes the baseline and fails", false},
		{"proven", append([]string{txt, "2", "gone"}, grep("keep", txt)...), 0, "PROVEN: ", false},
		{"unproven", append([]string{txt, "2", "gone"}, grep("one", txt)...), 1, "UNPROVEN: ", false},
		{"a backup of other bytes", append([]string{txt, "2", "gone"}, grep("keep", txt)...), 2, "a backup of an earlier run is still at", true},
	} {
		w, ctl, _ := mutateWorld(t)
		tmp := filepath.Join(t.TempDir(), specEsc)
		os.Mkdir(tmp, 0o755)
		ctl.SetEnv("TMPDIR", tmp)
		mutatePut(t, filepath.Join(w.Cwd, py), "one\nkeep\n", 0o644)
		mutatePut(t, filepath.Join(w.Cwd, txt), "one\nkeep\n", 0o644)
		if r.backup {
			phys, err := base.PhysicalPath(w.FS, w.Cwd, txt)
			if err != nil {
				t.Fatal(err)
			}
			mutatePut(t, filepath.Join(tmp, MutateBackupName(phys), "backup"), "other\n", 0o600)
		}
		exit, said := specSaid(w, Mutate, r.args)
		if exit != r.exit || !strings.Contains(said, r.says) || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
			t.Errorf("%s: exit %d, want %d and %q: %q", r.name, exit, r.exit, r.says, said)
		}
	}

	// The directory a run stands in is shown quoted in its capture.
	w, _, _ := mutateWorld(t)
	w = specOddRoot(t, w)
	w.Run = base.OSRunEnv(w.Cwd, basetest.CleanEnv)
	if exit, said := specSaid(w, Mutate, append([]string{"lib.txt", "2", "gone"}, grep("keep", "lib.txt")...)); exit != 0 || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
		t.Errorf("a run in an odd directory: exit %d %q", exit, said)
	}
	// So is a parser that starts for the file and not for the mutant.
	w, _, _ = mutateWorld(t)
	mutatePut(t, filepath.Join(w.Cwd, py), "one\nkeep\n", 0o644)
	real, parsed := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "true" {
			if parsed++; parsed == 2 {
				return base.Out{Err: errors.New("gone")}
			}
		}
		return real(c)
	}
	if exit, said := specSaid(w, Mutate, append([]string{"--syntax-check", "true " + specEsc, py, "2", "gone"}, grep("keep", py)...)); exit != 2 || !strings.Contains(said, "could not be run on the mutant") || !strings.Contains(said, "true "+specEscShown) || strings.Contains(said, "\x1b") {
		t.Errorf("a parser that does not start again: exit %d %q", exit, said)
	}
	// So is a target another run holds.
	w, _, _ = mutateWorld(t)
	mutatePut(t, filepath.Join(w.Cwd, txt), "one\nkeep\n", 0o644)
	w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("held") }
	if exit, said := specSaid(w, Mutate, append([]string{txt, "2", "gone"}, grep("keep", txt)...)); exit != 2 || !strings.Contains(said, specEscShown+"/f.txt\" cannot be held") {
		t.Errorf("a target that is held: exit %d %q", exit, said)
	}
}

// So is a target whose bytes will not come back.
func TestMutateTargetThatDoesNotComeBackIsShownQuoted(t *testing.T) {
	w, _, _ := mutateWorld(t)
	n := 0
	g := &mutateGuard{target: filepath.Join(w.Cwd, specEsc), orig: []byte("one\n"), mode: 0o644}
	err := g.back(specFaults{w.FS, &n, 1, false})
	if err == nil || !strings.Contains(err.Error(), specEscShown+`" does not hold the bytes it held`) || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("%v", err)
	}
}
