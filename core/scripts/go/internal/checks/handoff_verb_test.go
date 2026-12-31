package checks

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	handoffAt     = "stories/1-1-a.md"
	handoffStatus = "---\nstatus: review\n---\n# A\n"
	handoffDone   = "## Dev Agent Record\nBuilt it.\n"
	handoffRows   = "## Strategy Test IDs\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n"
)

// handoffBed is a repository with the sprint schema beside it, whose first commit is the base of every range. A test
// makes one, lays the commits of all its cases in it with few starts of git, and asks about the cases side by side.
type handoffBed struct {
	carriedBed
	base string
	refs *int // the branches grow has made
	mem  *handoffMemory
}

func handoffSeed(t *testing.T, files ...string) handoffBed {
	t.Helper()
	w, c := basetest.WorldToChange(t, basetest.OtherChange("the first commit is laid with one start of git, as many as a copy of it takes"))
	b := handoffOver(t, w, c)
	b.base = b.commit(files...)
	return b
}

// handoffLinked is the bed over a copy of a prepared project with a linked worktree. The base is where main stands.
func handoffLinked(t *testing.T, made *basetest.Prepared) (b handoffBed, link string) {
	t.Helper()
	w, c, places := made.CopyToChange(t, basetest.BetweenRuns)
	b = handoffOver(t, w, c)
	b.base, *b.refs = testTip(t, w.Root, ""), 1
	return b, places[linkedName]
}

func handoffOver(t *testing.T, w base.World, c *basetest.Control) handoffBed {
	t.Helper()
	c.SetEnv("TMPDIR", t.TempDir())
	b := handoffBed{carriedBed: carriedBed{t, w}, refs: new(int),
		mem: &handoffMemory{run: w.Run, kept: map[string]base.Out{}, made: map[string]bool{}}}
	b.w.Run = b.mem.Run
	schema, ok := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
	if !ok {
		t.Fatal("no place for the schema")
	}
	b.write(w.Root, schema, handoffSchema(t))
	return b
}

var handoffSha = regexp.MustCompile("(^|[^0-9a-f])[0-9a-f]{40}([^0-9a-f]|$)")

// handoffMemory keeps git's own answers to a fixed list of questions that nothing in a test changes: `rev-parse
// --show-toplevel`, `hash-object -t tree --stdin` (the empty tree), and a `cat-file`, `ls-tree`, `rev-parse`,
// `merge-base`, `diff` or `log` that names an object by its full id and does not name HEAD. Every other command is
// run each time. A failure is never kept: an Err, or an exit other than 0. For a commit that grow laid,
// `rev-parse --verify <sha>^{commit}` is answered from `made`, with no start of git.
type handoffMemory struct {
	run  func(base.Cmd) base.Out
	lock sync.Mutex
	kept map[string]base.Out
	made map[string]bool // the commits grow laid: git named each when it laid it
}

func (m *handoffMemory) lasts(c base.Cmd) bool {
	asked := strings.Join(c.Argv, " ") + " " + string(c.Stdin)
	if strings.HasSuffix(asked, " rev-parse --show-toplevel ") || strings.HasSuffix(asked, " hash-object -t tree --stdin ") {
		return true
	}
	return handoffSha.MatchString(asked) && !strings.Contains(asked, "HEAD") &&
		slices.ContainsFunc([]string{"cat-file", "ls-tree", "rev-parse", "merge-base", "diff", "log"}, func(s string) bool { return slices.Contains(c.Argv, s) })
}

func (m *handoffMemory) Run(c base.Cmd) base.Out {
	if !m.lasts(c) {
		return m.run(c)
	}
	last := c.Argv[len(c.Argv)-1]
	key := c.Dir + "\x00" + strings.Join(c.Argv, "\x00") + "\x00\x00" + string(c.Stdin)
	m.lock.Lock()
	out, ok := m.kept[key]
	sha, commit := strings.CutSuffix(last, "^{commit}")
	made := commit && m.made[sha] && slices.Contains(c.Argv, "--verify")
	m.lock.Unlock()
	if made {
		return base.Out{Stdout: []byte(sha + "\n")}
	}
	if !ok {
		if out = m.run(c); out.Err != nil || out.Exit != 0 {
			return out
		}
		m.lock.Lock()
		m.kept[key] = out
		m.lock.Unlock()
	}
	out.Stdout, out.Stderr = bytes.Clone(out.Stdout), bytes.Clone(out.Stderr)
	return out
}

// handoffStep is a commit to lay: files over the tree of its parent, less those gone, and with the submodules.
type handoffStep struct {
	from   string // a commit, ":n" for the nth step of the same call, "" for a commit with no parent
	files  []string
	gone   string
	module string // the path of a submodule at the bed's base
	branch string // "" for a branch of its own
}

// grow lays the commits with one start of git and returns them in order. The working tree is not touched.
func (b handoffBed) grow(steps ...handoffStep) []string {
	b.t.Helper()
	for i := range steps {
		if steps[i].branch == "" {
			*b.refs++
			steps[i].branch = fmt.Sprintf("c%d", *b.refs)
		}
	}
	shas := b.lay(b.mem.run, b.base, steps...)
	b.mem.lock.Lock()
	defer b.mem.lock.Unlock()
	for _, sha := range shas {
		b.mem.made[sha] = true
	}
	return shas
}

// lay writes commits, each on the branch it names, with one start of git, and returns them in order. The working tree is not touched.
// module is the commit a submodule stands at.
func (b carriedBed) lay(run func(base.Cmd) base.Out, module string, steps ...handoffStep) []string {
	b.t.Helper()
	var in bytes.Buffer
	for i, s := range steps {
		fmt.Fprintf(&in, "commit refs/heads/%s\nmark :%d\ncommitter seed <seed@invalid> 1893553445 +0000\ndata 5\nseed\n\n", s.branch, i+1)
		if s.from != "" {
			fmt.Fprintf(&in, "from %s\n", s.from)
		}
		for k := 0; k < len(s.files); k += 2 {
			fmt.Fprintf(&in, "M 100644 inline %s\ndata %d\n%s\n", s.files[k], len(s.files[k+1]), s.files[k+1])
		}
		if s.gone != "" {
			fmt.Fprintf(&in, "D %s\n", s.gone)
		}
		if s.module != "" {
			fmt.Fprintf(&in, "M 160000 %s %s\n", module, s.module)
		}
		fmt.Fprintf(&in, "\nget-mark :%d\n", i+1)
	}
	in.WriteString("done\n")
	out := run(base.Cmd{Dir: b.w.Root, Argv: []string{"git", "-c", "fastimport.unpackLimit=1", "fast-import", "--quiet", "--done"}, Stdin: in.Bytes()})
	shas := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if out.Err != nil || out.Exit != 0 || len(shas) != len(steps) {
		b.t.Fatalf("git fast-import: exit %d %v %s, %d commits of %d", out.Exit, out.Err, out.Stderr, len(shas), len(steps))
	}
	return shas
}

// commit writes files to the working tree and commits them on main, where HEAD stands; it returns the commit.
func (b handoffBed) commit(files ...string) string {
	b.t.Helper()
	b.write(b.w.Root, files...)
	step := handoffStep{files: files, branch: "main"}
	if *b.refs > 0 {
		step.from = "refs/heads/main^0"
	}
	*b.refs++
	return b.grow(step)[0]
}

// handoffEach asks about n cases, eight at a time.
func handoffEach(n int, ask func(i int)) {
	var wait sync.WaitGroup
	next := make(chan int)
	for range min(n, 8) {
		wait.Go(func() {
			for i := range next {
				ask(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wait.Wait()
}

func handoffSchema(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; filepath.Dir(d) != d; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas", ".claude/schemas"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, "sprint-status.json")); err == nil {
				return string(data)
			}
		}
	}
	t.Fatal("the schema is in neither layout above the test")
	return ""
}

// want calls a verb and holds it to an exit and to words: on a non-zero exit the first must stand in the first
// line on Stderr; a word opening with "!" must be nowhere.
func (b handoffBed) want(name string, exit int, words []string, verb string, args ...string) base.Result {
	b.t.Helper()
	res := base.Call(b.w, verb, args...)
	all := string(res.Printed) + string(res.PrintedErr)
	bad := res.Exit != exit || res.Status != ""
	for i, word := range words {
		if no, ok := strings.CutPrefix(word, "!"); ok {
			bad = bad || strings.Contains(all, no)
		} else if exit != 0 && i == 0 {
			bad = bad || !strings.Contains(carriedFirst(res.PrintedErr), word)
		} else {
			bad = bad || !strings.Contains(all, word)
		}
	}
	if first := carriedFirst(res.PrintedErr); exit == 1 && !strings.HasPrefix(first, "REFUSED ") || exit != 0 && strings.HasPrefix(first, "WARN ") {
		bad = true
	}
	if bad {
		b.t.Errorf("%s: exit %d %s\nout %s\nerr %s\nwant exit %d %q", name, res.Exit, res.Status, res.Printed, res.PrintedErr, exit, words)
	}
	return res
}

func (b handoffBed) evidence(name string, exit int, words []string, frozen string) base.Result {
	b.t.Helper()
	return b.want(name, exit, words, HandoffEvidenceVerb, handoffAt, b.base, frozen)
}

// handoffRowPath finds what each row of a shared commit has for itself: its captures and its tests.
var handoffRowPath = regexp.MustCompile(`\b(ev|t)/`)

// handoffRowStory is the story of the ith row of a shared commit.
func handoffRowStory(i int) string { return fmt.Sprintf("stories/1-1-r%d.md", i) }

// handoffRow is a row's text or path with the names that are the row's own, so that many rows lie in one commit.
func handoffRow(i int, s string) string {
	return handoffRowPath.ReplaceAllString(strings.ReplaceAll(s, handoffAt, handoffRowStory(i)), fmt.Sprintf("${1}/%d/", i))
}

func handoffRowOf(i int, texts []string) (own []string) {
	for _, s := range texts {
		own = append(own, handoffRow(i, s))
	}
	return own
}

// rowEvidence asks about the ith row of a shared commit.
func (b handoffBed) rowEvidence(i int, name string, exit int, words []string, frozen string) {
	b.t.Helper()
	b.want(name, exit, handoffRowOf(i, words), HandoffEvidenceVerb, handoffRowStory(i), b.base, frozen)
}

// block is the story's block as the verb prints it at a commit.
func (b handoffBed) block(frozen string) string {
	b.t.Helper()
	return string(b.want("the block", 0, nil, HandoffDarVerb, handoffAt, frozen).Printed)
}

// handoffHanded is a story handed over: the commits before it, the text it cites with, and the files beside it.
type handoffHanded struct {
	from, text string
	files      []string
}

// hand lays, for each, a commit with the story, and on it one with the story and its block; it returns the latter.
func (b handoffBed) hand(stories ...handoffHanded) []string {
	b.t.Helper()
	bare, whole := make([]handoffStep, len(stories)), make([]handoffStep, len(stories))
	for i, s := range stories {
		bare[i] = handoffStep{from: s.from, files: append([]string{handoffAt, handoffStatus + s.text + handoffDone}, s.files...)}
	}
	shas := b.grow(bare...)
	handoffEach(len(stories), func(i int) {
		whole[i] = handoffStep{from: shas[i], files: []string{handoffAt, handoffStatus + stories[i].text + handoffDone + b.block(shas[i])}}
	})
	return b.grow(whole...)
}

// "could not run" is exit 2 with its reason first, for every verb, and never a pass.
func TestHandoffCannotRun(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	b.commit(handoffAt, handoffStatus+handoffDone, "stories/empty.md", "", "stories/blank.md", " \n\n")
	b.write(b.w.Root, "stories/shut.md", handoffStatus)
	outside := t.TempDir()
	if err := os.Chmod(filepath.Join(b.w.Root, "stories/shut.md"), 0); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"stories/out.md": outside + "/x.md", "stories/loop.md": "loop.md", "lnk": outside} {
		if err := os.Symlink(to, filepath.Join(b.w.Root, link)); err != nil {
			t.Fatal(err)
		}
	}
	b.write(outside, "x.md", handoffStatus+handoffDone)
	forms := map[string]func(story, ref string) []string{
		HandoffEvidenceVerb: func(s, r string) []string { return []string{s, b.base, r} },
		HandoffSmokeVerb:    func(s, r string) []string { return []string{s, b.base, r} },
		HandoffStrategyVerb: func(s, r string) []string { return []string{r, s} },
		HandoffCapturesVerb: func(s, r string) []string { return []string{s, r} },
		HandoffDarVerb:      func(s, r string) []string { return []string{s, r} },
	}
	var asks []func()
	ask := func(f func()) { asks = append(asks, f) }
	for verb, form := range forms {
		ask(func() { b.want(verb+": a good story", 0, nil, verb, form(handoffAt, "HEAD")...) })
		bad := []string{"stories/absent.md", "absent/x.md", "stories", "stories/", "", "stories/..", "../x.md", outside + "/x.md", "stories/out.md", "stories/loop.md", "lnk/x.md"}
		if os.Getuid() != 0 {
			bad = append(bad, "stories/shut.md")
		}
		if verb != HandoffEvidenceVerb { // which refuses it: nothing says `review` in it
			bad = append(bad, "stories/empty.md", "stories/blank.md")
		}
		for _, s := range bad {
			ask(func() {
				res := b.want(verb+" "+s, 2, []string{verb + ": UNEVALUABLE"}, verb, form(s, "HEAD")...)
				if len(res.Printed) > 0 && verb != HandoffSmokeVerb || res.Values["unevaluable"] == "" {
					t.Errorf("%s %q: %q %q", verb, s, res.Printed, res.Values)
				}
			})
		}
		for _, ref := range []string{"nowhere", "", "--all", "HEAD:stories"} {
			ask(func() { b.want(verb+" at "+ref, 2, []string{"does not resolve"}, verb, form(handoffAt, ref)...) })
		}
		ask(func() { b.want(verb+" -C", 2, []string{"-C needs a directory"}, verb, "-C") })
		in := func(dir string) []string { return append([]string{"-C", dir}, form(handoffAt, "HEAD")...) }
		ask(func() { b.want(verb+" -C nothing", 2, []string{"-C needs a directory"}, verb, in("")...) })
		ask(func() { b.want(verb+" outside a repository", 2, []string{"no working tree"}, verb, in(outside)...) })
		ask(func() { b.want(verb+" -C a file", 2, []string{"not a directory"}, verb, in(handoffAt)...) })
		ask(func() { b.want(verb+" with nothing", 2, []string{"usage: " + verb}, verb) })
	}
	ask(func() {
		b.want("an empty story", 1, []string{"REFUSED status-missing", "REFUSED dar-missing"}, HandoffEvidenceVerb, "stories/empty.md", b.base, "HEAD")
	})
	for _, verb := range []string{HandoffEvidenceVerb, HandoffSmokeVerb} {
		ask(func() { b.want(verb+" base", 2, []string{"base does not resolve"}, verb, handoffAt, "nowhere", "HEAD") })
	}
	ask(func() {
		b.want("gate2 alone", 2, []string{"usage: "}, HandoffEvidenceVerb, "--gate2", handoffAt, b.base)
	})
	handoffEach(len(asks), func(i int) { asks[i]() })
}

// Must-not 10, 11 and 14 to 16: each capture arm on its offender and on the nearest miss.
func TestHandoffEvidenceCaptures(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, handoffGoPaths[1], "module x\n", ".gitignore", "test-results/\n")
	good := "$ pytest -q\nhead: " + b.base + "\n"
	cases := []struct {
		name, text string
		files      []string
		exit       int
		words      []string
	}{
		{"clean", "see `ev/a.txt`\n", []string{"ev/a.txt", good}, 0, []string{"OK", "!WARN", "SKIP STATUS"}},
		{"red, not tracked", "RED: ev/r.txt\n", nil, 1, []string{"red-untracked ev/r.txt"}},
		{"red by its name", "see ev/a-mut.txt\n", nil, 1, []string{"red-untracked ev/a-mut.txt"}},
		{"red, tracked", "RED: ev/r.txt\n", []string{"ev/r.txt", good}, 0, []string{"!red-untracked"}},
		{"red, outside", "RED: ../ev/r.txt\n", nil, 1, []string{"red-untracked ../ev/r.txt", "outside the repository"}},
		{"not red, not tracked", "see ev/r.txt\n", nil, 0, []string{"WARN capture-unresolved ev/r.txt: not tracked"}},
		{"not red, outside", "see ../r.txt\n", nil, 0, []string{"WARN capture-unresolved ../r.txt: resolves outside"}},
		{"not red, left out by .gitignore", "see test-results/full.txt\n", nil, 0, []string{"!capture-unresolved"}},
		{"red, left out by .gitignore", "RED test-results/full.txt\n", nil, 1, []string{"red-untracked"}},
		{"no command", "ev/a.txt\n", []string{"ev/a.txt", "3 passed\nhead: " + b.base + "\n"}, 1, []string{"no-command ev/a.txt"}},
		{"command on line 26", "ev/a.txt\n", []string{"ev/a.txt", strings.Repeat("x\n", 25) + good}, 1, []string{"no-command ev/a.txt"}},
		{"an empty capture", "ev/a.txt\n", []string{"ev/a.txt", ""}, 1, []string{"no-command ev/a.txt"}},
		{"-k", "ev/a.txt\n", []string{"ev/a.txt", "$ pytest -k a or b\nhead: " + b.base + "\n"}, 1, []string{"k-unquoted ev/a.txt: line 1"}},
		{"-k quoted", "ev/a.txt\n", []string{"ev/a.txt", "$ pytest -k 'a or b'\nhead: " + b.base + "\n"}, 0, nil},
		{"placeholder", "ev/a.txt\n", []string{"ev/a.txt", "$ run <dir>\nhead: " + b.base + "\n"}, 1, []string{"placeholder ev/a.txt: line 1 carries <dir>"}},
		{"placeholder let off", "ev/a.txt\n", []string{"ev/a.txt", "$ run <redacted>\nhead: " + b.base + "\n"}, 0, nil},
		{"no head", "ev/a.txt\n", []string{"ev/a.txt", "$ run\n"}, 1, []string{"head-missing ev/a.txt"}},
		{"head unknown", "ev/a.txt\n", []string{"ev/a.txt", "$ run\nhead: 0123456789\n"}, 0, []string{"WARN head-unresolved"}},
		{"head differs", "ev/a.txt\n", []string{"ev/a.txt", good, "src/x.go", "x"}, 0, []string{"WARN head-tree ev/a.txt", "in 1 file(s)"}},
		{"replay", "ev/a.txt\n", []string{"ev/a.txt", "$ scripts/ai-dlc/g" + "o/ai-dlc check mutation-red a\\ b\nmutation-red replay\nhead: " + b.base + "\n"}, 0, []string{"!WARN"}},
		{"replay with a line of one's own", "ev/a.txt\n", []string{"ev/a.txt", "$ mine\nhead: " + b.base + "\n$ tool\nmutation-red replay\n"}, 1, []string{"replay-preamble ev/a.txt: line 1"}},
		{"glob", "ev/a-{1,2}.txt\n", []string{"ev/a-1.txt", good}, 1, []string{"glob-cited ev/a-{1,2}.txt"}},
		{"glob, all there", "ev/a-{1,2}.txt\n", []string{"ev/a-1.txt", good, "ev/a-2.txt", good}, 0, []string{"!glob-cited"}},
		{"glob in a capture directory", "ev/a.txt and ev/b-*\n", []string{"ev/a.txt", good}, 1, []string{"glob-cited ev/b-*"}},
		{"row citing nothing", "## Strategy Test IDs\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n| S | | test | t/a.py |\n| T | | test | ../a.py |\n", nil, 0,
			[]string{"WARN ac-citation-unresolved " + handoffAt + ": S case - (test) cites t/a.py, and t/a.py is not tracked", "T case - (test) cites ../a.py, and resolves outside"}},
		{"row citing a file", "## Strategy Test IDs\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n| S | | test | t/a.py |\n", []string{"t/a.py", "x"}, 0, []string{"!ac-citation"}},
	}
	// A row that holds the program to the number of files changed has a commit of its own; the others lie in one.
	alone := func(i int) bool {
		return slices.ContainsFunc(cases[i].words, func(s string) bool { return s == "!WARN" || strings.Contains(s, "file(s)") })
	}
	var stories []handoffHanded
	shared := handoffStep{from: b.base}
	for i, c := range cases {
		if alone(i) {
			stories = append(stories, handoffHanded{b.base, c.text, c.files})
		} else {
			shared.files = append(shared.files, handoffRowOf(i, append([]string{handoffAt, handoffStatus + c.text + handoffDone}, c.files...))...)
		}
	}
	bare := b.grow(shared)[0]
	blocks := handoffStep{from: bare, files: make([]string, 0, 2*len(cases))}
	for i, c := range cases {
		if !alone(i) {
			text := b.want("the block of "+c.name, 0, nil, HandoffDarVerb, handoffRowStory(i), bare).Printed
			blocks.files = append(blocks.files, handoffRowStory(i), handoffRow(i, handoffStatus+c.text+handoffDone)+string(text))
		}
	}
	whole := b.grow(blocks)[0]
	later := b.grow(handoffStep{from: b.base, files: []string{"ev/old.txt", "no command\n"}}, handoffStep{from: ":1", files: []string{"side", "x"}})
	at := b.hand(append(stories, handoffHanded{later[0], "ev/old.txt\n", nil})...)
	last := at[len(stories)]
	dir := b.grow(handoffStep{from: last, files: []string{handoffAt, handoffStatus + "RED ev/d.txt\n" + handoffDone, "ev/d.txt/x", "y"}})[0]
	own := map[int]string{}
	for i := range cases {
		if alone(i) {
			own[i] = at[len(own)]
		}
	}
	from := b
	from.base = later[0]
	handoffEach(len(cases)+4, func(i int) {
		switch i - len(cases) {
		case 0: // A capture outside the range is not this story's.
			from.evidence("out of range", 0, []string{"!no-command"}, last)
		case 1: // The range itself.
			b.want("empty range", 0, []string{"WARN range-empty"}, HandoffEvidenceVerb, handoffAt, last, last)
		case 2:
			b.want("side base", 0, []string{"WARN range-base"}, HandoffEvidenceVerb, handoffAt, later[1], last)
		case 3: // A file of this name that is a directory is no capture.
			from.evidence("a directory", 1, []string{"red-untracked ev/d.txt"}, dir)
		default:
			if c := cases[i]; own[i] != "" {
				b.evidence(c.name, c.exit, c.words, own[i])
			} else {
				b.rowEvidence(i, c.name, c.exit, c.words, whole)
			}
		}
	})
}

// Must-not 11 and the strict tier's two sources.
func TestHandoffStrictTier(t *testing.T) {
	basetest.Beside(t)
	bare := "$ run <dir>\n"
	cases := []struct {
		name  string
		files []string
		exit  int
		word  string
	}{
		{"neither", nil, 0, "WARN head-missing"},
		{"the older program without its mark", []string{handoffOldPaths[0], "--render-dar\n#  " + handoffStrictMark[2:] + "\n"}, 0, "WARN head-missing"},
		{"the older program with it", []string{handoffOldPaths[0], "--render-dar\n" + handoffStrictMark + "\n"}, 1, "REFUSED placeholder"},
		{"the same, in the distribution", []string{handoffOldPaths[1], "--render-dar\n" + handoffStrictMark + "\n"}, 1, "REFUSED placeholder"},
		{"this module alone", []string{handoffGoPaths[0], "module x\n"}, 1, "REFUSED placeholder"},
		{"the same, in the distribution", []string{handoffGoPaths[1], "module x\n"}, 1, "REFUSED placeholder"},
		// What the range brings does not bind the range.
		{"the module in the range", nil, 0, "WARN head-missing"},
	}
	b := handoffSeed(t)
	bases, stories := make([]handoffStep, len(cases)), make([]handoffHanded, len(cases))
	for i, c := range cases {
		bases[i] = handoffStep{files: c.files}
	}
	shas := b.grow(bases...)
	for i := range cases {
		stories[i] = handoffHanded{shas[i], "ev/a.txt\n", []string{"ev/a.txt", bare}}
	}
	stories[len(cases)-1].files = append(stories[len(cases)-1].files, handoffGoPaths[0], "module x\n")
	at := b.hand(stories...)
	handoffEach(len(cases), func(i int) {
		b, words := b, []string{cases[i].word, "placeholder ev/a.txt", "head-missing ev/a.txt"}
		b.base = shas[i]
		b.evidence(cases[i].name, cases[i].exit, words, at[i])
	})
}

// Must-not 12 and 13: the block at the frozen commit, and the commit the rule dates from.
const (
	handoffCiting = handoffStatus + "see ev/a.txt\n" + handoffDone
	handoffOneRun = "$ x\nhead: 0123456\n"
)

// handoffShallow is a history of the older program with a story, cloned to a depth that leaves that commit out. It is only
// read: by the test of the shallow clone, and as the other repository that a caller's environment names.
var handoffShallow = basetest.Share(func(k *basetest.Making) error {
	m := making{w: k.World}
	m.commit(handoffOldPaths[0], "--render-dar", handoffAt, handoffCiting, "ev/a.txt", handoffOneRun)
	m.commit("x", "x")
	m.commit("y", "y")
	m.git(m.w.Root, "clone", "-q", "--depth", "2", "file://"+m.w.Root, k.Place("shallow"))
	return m.err
})

func TestHandoffBlockEpoch(t *testing.T) {
	basetest.Beside(t)
	story := handoffCiting
	old := func(text string) handoffStep { return handoffStep{files: []string{handoffOldPaths[0], text}} }
	render, mod := old("--render-dar"), handoffStep{files: []string{handoffGoPaths[0], "module x\n"}}
	added := handoffStep{files: []string{handoffAt, story}}
	swap := mod
	swap.gone = handoffOldPaths[0]
	head := handoffOneRun
	cases := []struct {
		name  string
		steps []handoffStep
		exit  int
		word  string
	}{
		{"no epoch", []handoffStep{added}, 0, "undecidable: no commit"},
		{"after the render", []handoffStep{render, added}, 1, "REFUSED dar-heads-missing"},
		{"before the render", []handoffStep{added, render}, 0, "legacy: "},
		{"after the older program, before its render", []handoffStep{old("x"), added, render}, 0, "legacy: "},
		{"after the module alone", []handoffStep{mod, added}, 1, "REFUSED dar-heads-missing"},
		{"before the module alone", []handoffStep{added, mod}, 0, "legacy: "},
		{"the render is the epoch though the module is older", []handoffStep{mod, added, render}, 0, "legacy: "},
		{"the render is the epoch though the module is younger", []handoffStep{render, added, swap}, 1, "REFUSED dar-heads-missing"},
	}
	b := handoffSeed(t)
	var steps []handoffStep
	var ends []int
	for _, c := range cases {
		from := b.base
		for _, s := range append(c.steps, handoffStep{files: []string{"ev/a.txt", head}}) {
			s.from = from
			steps = append(steps, s)
			from = fmt.Sprintf(":%d", len(steps))
		}
		ends = append(ends, len(steps)-1)
	}
	shas := b.grow(steps...)
	_, _, places := handoffShallow.ReadOnly(t)

	// The block itself, by the evidence check, which judges it.
	block := b
	block.base = b.grow(render)[0]
	counted := story + "Full-collection run: ev/a.txt\n"
	first := b.grow(handoffStep{from: block.base, files: []string{handoffAt, counted, "ev/a.txt", head + "2 passed\n9 failed\n"}})[0]
	text := b.block(first)
	if want := handoffBlockOpen + "\n- `ev/a.txt` \u2014 head `0123456` \u2014 `$ x` \u2014 `9 failed`\n" + handoffBlockClose + "\n"; text != want {
		t.Errorf("block %q, want %q", text, want)
	}
	whole := counted + text
	open := strings.TrimSuffix(whole, handoffBlockClose+"\n")
	dir := handoffStatus + "see ev/d.txt\n" + handoffDone
	// shown is the story with the block as it shows a capture of this command and this count, "" for none.
	shown := func(command, count string) string {
		if count != "" {
			count = " \u2014 `" + count + "`"
		}
		return strings.NewReplacer("`$ x`", "`"+command+"`", " \u2014 `9 failed`", count).Replace(whole)
	}
	capture := func(text string) handoffStep { return handoffStep{files: []string{"ev/a.txt", text}} }
	blocks := []struct {
		name, story string
		more        handoffStep
		exit        int
		words       []string
	}{
		{"the same", whole, handoffStep{}, 0, []string{"OK"}},
		{"with carriage returns", strings.ReplaceAll(whole, "\n", "\r\n"), handoffStep{}, 0, []string{"OK"}},
		{"one word", strings.Replace(whole, "9 failed", "9 passed", 1), handoffStep{}, 1, []string{"REFUSED dar-heads-stale", "line 2 of the block"}},
		{"twice", whole + text, handoffStep{}, 1, []string{"REFUSED dar-heads-duplicate", "2 capture-heads blocks"}},
		{"a citation inside", strings.Replace(whole, "\n- `", "\nRED ev/gone.txt\n- `", 1), handoffStep{}, 1, []string{"REFUSED dar-heads-stale", "!red-untracked"}},
		{"never closed", open, handoffStep{}, 1, []string{"REFUSED dar-heads-stale", "line 3 of the block: story [<none>]"}},
		// A cited name that is tracked as a directory, or as a submodule, is no capture and is not passed over.
		{"a directory alone", dir, handoffStep{files: []string{"ev/d.txt/x", "y"}}, 1, []string{"REFUSED capture-not-a-file", "ev/d.txt is tracked"}},
		{"a directory beside a capture", strings.Replace(whole, "see ev/a.txt\n", "see ev/a.txt ev/d.txt\n", 1), handoffStep{files: []string{"ev/d.txt/x", "y"}}, 1, []string{"REFUSED capture-not-a-file"}},
		{"a submodule", strings.Replace(dir, "ev/d.txt", "ev/m.txt", 1), handoffStep{module: "ev/m.txt"}, 1, []string{"REFUSED capture-not-a-file", "ev/m.txt is tracked"}},
		// A capture whose line two readers may show two ways, and the nearest ones that are shown one way.
		{"a command ending in a wide blank", shown("$ x\u00a0", "9 failed"), capture("$ x\u00a0\nhead: 0123456\n9 failed\n"), 1, []string{"REFUSED capture-in-doubt", "ev/a.txt: its command line"}},
		{"a command holding one", shown("$ x\u00a0y", "9 failed"), capture("$ x\u00a0y\nhead: 0123456\n9 failed\n"), 0, []string{"OK"}},
		{"a count beginning with one", shown("$ x", "\u00a09 failed"), capture("$ x\nhead: 0123456\n\u00a09 failed\n"), 1, []string{"REFUSED capture-in-doubt", "ev/a.txt: its count"}},
		{"a count holding one", shown("$ x", "9 failed \u00a0 y"), capture("$ x\nhead: 0123456\n9 failed \u00a0 y\n"), 0, []string{"OK"}},
		// A line that is not UTF-8 is in doubt when its last byte is A0, whatever character that byte is part of.
		// The second command line is there for the rule that asks for one in UTF-8.
		{"a command not UTF-8 ending in A0", shown("$ x \xff \u00e0", "9 failed"), capture("$ x \xff \u00e0\n$ y\nhead: 0123456\n9 failed\n"), 1, []string{"REFUSED capture-in-doubt", "ev/a.txt: its command line", "the byte A0"}},
		{"the same, blanks after it", shown("$ x \xff\u4e20", "9 failed"), capture("$ x \xff\u4e20 \t\r\n$ y\nhead: 0123456\n9 failed\n"), 1, []string{"REFUSED capture-in-doubt", "ev/a.txt: its command line"}},
		{"the same letter before the end", shown("$ x \xff \u00e0 z", "9 failed"), capture("$ x \xff \u00e0 z\n$ y\nhead: 0123456\n9 failed\n"), 0, []string{"OK"}},
		{"a command not UTF-8 ending in another letter", shown("$ x \xff \u00c5", "9 failed"), capture("$ x \xff \u00c5\n$ y\nhead: 0123456\n9 failed\n"), 0, []string{"OK"}},
		{"a command in UTF-8 ending in A0", shown("$ \u00e0", "9 failed"), capture("$ \u00e0\nhead: 0123456\n9 failed\n"), 0, []string{"OK"}},
		{"a count not UTF-8 ending in A0", shown("$ x", "x \xff 5 passed \u00e0"), capture("$ x\nhead: 0123456\nx \xff 5 passed \u00e0\n"), 1, []string{"REFUSED capture-in-doubt", "ev/a.txt: its count"}},
		{"a count in UTF-8 ending in A0", shown("$ x", "5 passed \u00e0"), capture("$ x\nhead: 0123456\n5 passed \u00e0\n"), 0, []string{"OK"}},
		{"a NUL in a count", shown("$ x", "6 failed"), capture("$ x\nhead: 0123456\n6 fai\x00led\n"), 1, []string{"REFUSED capture-in-doubt", "holds a NUL"}},
		{"a NUL that takes the count away", shown("$ x", ""), capture("$ x\nhead: 0123456\n6 failed\x00x\n"), 1, []string{"REFUSED capture-in-doubt", "holds a NUL"}},
		{"a NUL in a capture cited for no count", strings.Replace(shown("$ x", ""), "Full-collection run: ", "", 1), capture("$ x\nhead: 0123456\n6 fai\x00led\n"), 0, []string{"OK"}},
		{"a NUL in a count cited below a fence nothing closes", strings.Replace(shown("$ x", "6 failed"), "Full-collection run: ev/a.txt\n", "", 1) + "```\nFull-collection run: ev/a.txt\n", capture("$ x\nhead: 0123456\n6 fai\x00led\n"), 1, []string{"REFUSED capture-in-doubt", "holds a NUL"}},
		{"a name tracked as nothing", strings.Replace(dir, "ev/d.txt", "ev/none.txt", 1), handoffStep{module: "ev/m.txt"}, 0, []string{"OK", "!capture-not-a-file"}},
	}
	// The rows lie in one commit, but for those with a submodule.
	steps = nil
	shared, alone := handoffStep{from: block.base}, map[int]int{}
	for i, c := range blocks {
		if c.more.module != "" {
			alone[i] = len(steps)
			c.more.from, c.more.files = first, append([]string{handoffAt, c.story}, c.more.files...)
			steps = append(steps, c.more)
			continue
		}
		files := append([]string{handoffAt, c.story}, c.more.files...)
		if !slices.Contains(c.more.files, "ev/a.txt") {
			files = append(files, "ev/a.txt", head+"2 passed\n9 failed\n")
		}
		shared.files = append(shared.files, handoffRowOf(i, files)...)
	}
	rows := b.grow(shared)[0]
	at := b.grow(append(steps, handoffStep{from: first, files: []string{handoffAt, open + "RED ev/gone.txt\n"}},
		handoffStep{from: first, files: []string{handoffAt, counted, "ev/a.txt", "$ x\nmutation-red replay\nhead: 0123456\n1 failed\n"}})...)

	var asks []func()
	for i, c := range cases {
		asks = append(asks, func() { b.evidence(c.name, c.exit, []string{c.word, "dar-heads-missing"}, shas[ends[i]]) })
	}
	for i, c := range blocks {
		asks = append(asks,
			func() {
				if n, ok := alone[i]; ok {
					block.evidence(c.name, c.exit, c.words, at[n])
				} else {
					block.rowEvidence(i, c.name, c.exit, c.words, rows)
				}
			})
	}
	asks = append(asks, func() { // Where a shallow history ends every file counts as added, so the block is owed.
		b.want("shallow", 1, []string{"REFUSED dar-heads-missing"}, HandoffEvidenceVerb, "-C", places["shallow"], handoffAt, "HEAD~1", "HEAD")
	}, func() {
		block.evidence("a citation after an opener never closed", 1, []string{"REFUSED ", "red-untracked ev/gone.txt"}, at[len(alone)])
	}, func() { // A replay's own count is not shown.
		if got := b.block(at[len(alone)+1]); strings.Contains(got, "failed") {
			t.Errorf("a replay's count is shown: %s", got)
		}
	})
	handoffEach(len(asks), func(i int) { asks[i]() })
}

// handoffWithModule is a project whose first commit has the module and whose second is empty, and a linked worktree at the first.
var handoffWithModule = linked([]string{handoffGoPaths[1], "module x\n"}, nil)

// Must-not 9 and 20: the commit is read, not the working tree; the repository named, not another; and one story
// has one answer however it is spelled.
func TestHandoffWhatIsRead(t *testing.T) {
	basetest.Beside(t)
	b, other := handoffLinked(t, handoffWithModule)
	good := "$ x\nhead: " + b.base + "\n"
	files := []string{"ev/a.txt", good, "t/a.py", "def t():\n"}
	text := "RED ev/a.txt\n" + handoffRows + "| S | c | test | t/a.py::t |\n"
	story := handoffStatus + text + handoffDone
	b.commit(append([]string{handoffAt, story}, files...)...)
	story += b.block("HEAD")
	frozen := b.commit(handoffAt, story)
	lf := b.hand(handoffHanded{b.base, "RED ev/b.txt\n", []string{"ev/b.txt", good}})[0]
	crlf := b.grow(handoffStep{from: lf, files: []string{handoffAt, strings.ReplaceAll(b.git(b.w.Root, "show", lf+":"+handoffAt)+"\n", "\n", "\r\n")}})[0]
	var asks []func()
	all := func(b handoffBed, name string, story string, opts ...string) {
		asked := map[string][]string{
			HandoffEvidenceVerb: {story, b.base, frozen}, HandoffSmokeVerb: {story, b.base, frozen}, HandoffStrategyVerb: {frozen, story},
			HandoffCapturesVerb: {story, frozen}, HandoffDarVerb: {story, frozen},
		}
		for verb, args := range asked {
			asks = append(asks, func() {
				res := b.want(name+" "+verb, 0, nil, verb, append(slices.Clone(opts), args...)...)
				if verb == HandoffCapturesVerb && string(res.Printed) != "ev/a.txt\n" {
					t.Errorf("%s: captures %q", name, res.Printed)
				}
			})
		}
	}
	ask := func() {
		handoffEach(len(asks), func(i int) { asks[i]() })
		asks = nil
	}
	root := b.w.Root
	b.git(other, "checkout", "-q", "--detach", frozen)
	all(b, "as it lies", handoffAt)
	all(b, "absolute", root+"/"+handoffAt)
	all(b, "the long way", "stories/../stories/./1-1-a.md")
	// A second worktree, and a caller under a git hook's environment.
	all(b, "another worktree", handoffAt, "-C", other)
	all(b, "another worktree, absolute", other+"/"+handoffAt, "-C", other)
	asks = append(asks, func() {
		b.want("another worktree's story", 2, []string{"outside the repository"}, HandoffCapturesVerb, "-C", other, root+"/"+handoffAt, frozen)
	})
	all(b, "from a subdirectory", handoffAt, "-C", "stories")

	// Here and below what is read is the question, so every answer is git's of that moment.
	b.w.Run = b.mem.run
	hooked := b
	// As a git hook leaves it: the repository in the environment, and beside it names that lead nowhere, unless the
	// command drops them.
	for _, v := range base.GitVars() {
		at := "/nonexistent"
		if v == "GIT_DIR" {
			at = root + "/.git"
		}
		hooked.w = basetest.Inherit(hooked.w, v, at)
	}
	all(hooked, "under a hook's environment", handoffAt)
	ask()

	// The working tree says otherwise in every file.
	b.write(root, handoffAt, "# nothing\n", "ev/a.txt", "no command\n", "t/a.py", "", handoffGoPaths[1], "")
	all(b, "a dirty tree", handoffAt)
	ask()
	b.write(root, append([]string{handoffAt, story, handoffGoPaths[1], "module x\n"}, files...)...)
	// And the other way round: what only the working tree holds does not count.
	bad := b.commit(handoffAt, "# A\nRED ev/b.txt\n")
	b.write(root, handoffAt, handoffStatus+handoffDone, "ev/b.txt", good)
	// A story that is not committed is shown, and never handed over.
	b.write(root, "stories/new.md", handoffStatus+handoffDone)
	asks = append(asks, func() {
		b.want("mended in the tree alone", 1, []string{"REFUSED red-untracked", "REFUSED status-missing", "REFUSED dar-missing"}, HandoffEvidenceVerb, handoffAt, b.base, bad)
	}, func() {
		b.want("captures of a new story", 0, nil, HandoffCapturesVerb, "stories/new.md", "HEAD")
	}, func() {
		b.evidence("crlf", 0, []string{"OK", "!WARN"}, crlf)
	})
	for _, verb := range []string{HandoffEvidenceVerb, HandoffSmokeVerb} {
		asks = append(asks, func() {
			b.want(verb+" of a new story", 1, []string{"REFUSED story-untracked"}, verb, "stories/new.md", b.base, "HEAD")
		})
	}
	ask()
}

// Must-not 16.
func TestHandoffCapturesList(t *testing.T) {
	b := handoffSeed(t)
	b.commit(handoffAt, handoffStatus+"ev/b.txt ./ev/B.txt "+b.w.Root+"/ev/a.txt ../x.txt ev/gone.txt ev/sub/../c.log\nnamed.txt other.txt\n",
		"ev/a.txt", "", "ev/b.txt", "", "ev/B.log", "", "ev/c.log", "", "ev/named.txt", "", "ev/deep/named.txt", "", "elsewhere/other.txt", "", "named.txt", "", "ev/\u00e9.txt", "")
	res := b.want("list", 0, nil, HandoffCapturesVerb, handoffAt, "HEAD")
	names := strings.Split(res.Values["captures"], "\n")
	want := "ev/a.txt\nev/b.txt\nev/c.log\nev/named.txt\n"
	if string(res.Printed) != want || strings.Join(names, "\n")+"\n" != want {
		t.Errorf("%q %q, want %q", res.Printed, names, want)
	}
	b.commit(handoffAt, handoffStatus+"nothing, named.txt\n")
	if res := b.want("none", 0, nil, HandoffCapturesVerb, handoffAt, "HEAD"); len(res.Printed) > 0 {
		t.Errorf("%q", res.Printed)
	}
	order := b.grow(handoffStep{files: []string{handoffAt, handoffStatus + "ev/a.txt ev/B.txt ev/a-1.txt ev/_.txt\n", "ev/a.txt", "", "ev/B.txt", "", "ev/a-1.txt", "", "ev/_.txt", ""}})[0]
	if res := b.want("order", 0, nil, HandoffCapturesVerb, handoffAt, order); string(res.Printed) != "ev/B.txt\nev/_.txt\nev/a-1.txt\nev/a.txt\n" {
		t.Errorf("%q", res.Printed)
	}
}

// Must-not 17.
func TestHandoffStatusArm(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	view := strings.TrimPrefix(record.SprintViewPath("", record.SprintImplementation), "/")
	entry := func(status string) string {
		return "sprint: 1\nstatus: in_progress\nstories:\n  1-1-a:\n    status: " + status + "\n    file: " + handoffAt + "\n"
	}
	as := func(status string) string { return "---\nstatus: " + status + "\n---\n" + handoffDone }
	steps := []handoffStep{
		{from: b.base, files: []string{handoffAt, as("review")}},
		{files: []string{view, entry("review")}},
		{files: []string{view, entry("ready")}},
		{files: []string{view, strings.Replace(entry("review"), handoffAt, "stories/other.md", 1)}},
		{files: []string{view, entry("ready-for-dev"), handoffAt, as("ready-for-dev")}},
		{files: []string{handoffAt, "# A\n" + handoffDone}},
		{files: []string{handoffAt, as("review"), view, entry("review")}},
		{files: []string{handoffAt, as("review") + "RED ev/none.txt\n"}},
	}
	for i := range steps[1:] {
		steps[i+1].from = fmt.Sprintf(":%d", i+1)
	}
	at := b.grow(steps...)
	asks := []func(){
		func() {
			b.evidence("no view", 0, []string{"SKIP STATUS (implementation-view row for " + handoffAt, "OK"}, at[0])
		},
		func() { b.evidence("both review", 0, []string{"!SKIP STATUS", "OK"}, at[1]) },
		func() { b.evidence("they differ", 1, []string{"REFUSED status-yaml-mismatch"}, at[2]) },
		func() {
			b.want("at gate 2", 0, []string{"SKIP STATUS (--gate2"}, HandoffEvidenceVerb, "--gate2", handoffAt, b.base, at[2])
		},
		func() { b.evidence("no entry", 0, []string{"SKIP STATUS (implementation-view row"}, at[3]) },
		func() { b.evidence("not review", 1, []string{"REFUSED status-not-review", "!mismatch"}, at[4]) },
		func() {
			b.want("not review at gate 2", 1, []string{"REFUSED status-not-review"}, HandoffEvidenceVerb, "--gate2", handoffAt, b.base, at[4])
		},
		func() { b.evidence("no status", 1, []string{"REFUSED status-missing"}, at[5]) },
	}
	handoffEach(len(asks), func(i int) { asks[i]() })
	// Without the schema nothing about the status can be said, and that is not a pass.
	if err := os.RemoveAll(filepath.Join(b.w.Root, "core/schemas")); err != nil {
		t.Fatal(err)
	}
	b.evidence("no schema", 2, []string{"UNEVALUABLE", "the status of"}, at[6])
	// A refusal outranks it.
	b.evidence("no schema, and a refusal", 1, []string{"REFUSED red-untracked", "UNEVALUABLE"}, at[7])
}

// Must-not 9 and 18.
func TestHandoffSmokeArms(t *testing.T) {
	basetest.Beside(t)
	const contract = ".claude/skills/ai-dlc/layer-contract.yaml"
	section := func(s string) string { return handoffStatus + handoffDone + "## Smoke Test Updates\n" + s + "\n" }
	cases := []struct {
		name  string
		base  []string
		story string
		files []string
		exit  int
		words []string
	}{
		{"undeclared", nil, "", []string{"web/a.js", "x"}, 0, []string{"SKIP SMOKE-SURFACE (undeclared", "!SMOKE OK"}},
		{"declared none", []string{handoffSurfaceUsual, "# c\nNone\n"}, "", []string{"web/a.js", "x"}, 0, []string{"SMOKE NO-SURFACE", "!SMOKE OK"}},
		{"empty", []string{handoffSurfaceUsual, "# c\n\n"}, "", nil, 0, []string{"SKIP SMOKE-SURFACE (empty", "!SMOKE OK"}},
		{"not touched", []string{handoffSurfaceUsual, "web/*.js\n", "web/a.js", "x"}, "", []string{"src/b", "x"}, 0, []string{"SMOKE OK (no smoke-surface path changed"}},
		{"touched", []string{handoffSurfaceUsual, "web/*.js\n", "web/a.js", "x"}, "None, `web/t.spec.js`", []string{"web/a.js", "y"}, 1, []string{"smoke-listed-absent", "REFUSED smoke-not-updated"}},
		{"touched, prose alone", []string{handoffSurfaceUsual, "web/*.js\n", "web/a.js", "x"}, "None needed.", []string{"web/a.js", "y"}, 1, []string{"REFUSED smoke-not-updated"}},
		{"touched, an unchanged test listed", []string{handoffSurfaceUsual, "web/*.js\n", "web/a.js", "x", "t/s.js", "x"}, "`t/s.js`", []string{"web/a.js", "y"}, 1, []string{"REFUSED smoke-not-updated"}},
		{"touched and tested", []string{handoffSurfaceUsual, "web/*.js\n", "web/a.js", "x"}, "`t/s.js`", []string{"web/a.js", "y", "t/s.js", "z"}, 0, []string{"SMOKE OK (t/s.js changed in range"}},
		{"listed, absent", nil, "`t/s.js`", nil, 1, []string{"REFUSED smoke-listed-absent"}},
		{"listed, removed", nil, "removed `t/s.js`", nil, 0, nil},
		{"listed, a directory", nil, "`t/x.d` `t/` `t/nope`", []string{"t/x.d/f", "x"}, 0, nil},
		{"surface changed in range", []string{handoffSurfaceUsual, "none\n"}, "", []string{handoffSurfaceUsual, "web/\n"}, 1, []string{"REFUSED smoke-surface-edited"}},
		{"surface emptied in range, its paths touched", []string{handoffSurfaceUsual, "web/\n", "web/a.js", "x"}, "", []string{handoffSurfaceUsual, "none\n", "web/a.js", "y"}, 1, []string{"REFUSED smoke-surface-edited", "REFUSED smoke-not-updated"}},
		{"contract turned in range, its paths touched", []string{contract, handoffSurfaceKey + " etc/s.txt\n", "etc/s.txt", "web/\n", "etc/n.txt", "none\n", "web/a.js", "x"}, "", []string{contract, handoffSurfaceKey + " etc/n.txt\n", "web/a.js", "y"}, 1, []string{"REFUSED smoke-not-updated"}},
		{"surface added in range", nil, "", []string{handoffSurfaceUsual, "none\n"}, 1, []string{"REFUSED smoke-surface-edited"}},
		{"a pathspec git rejects", []string{handoffSurfaceUsual, ":(bogus)x\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "rejected a pathspec"}},
		{"a pathspec matching nothing", []string{handoffSurfaceUsual, "none.\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "match no path"}},
		{"a surface the story makes", []string{handoffSurfaceUsual, "app/\n"}, "`app/t.js`", []string{"app/t.js", "x"}, 0, []string{"SMOKE OK"}},
		{"another file by contract", []string{contract, "x: 1\n" + handoffSurfaceKey + " etc/s.txt\n", "etc/s.txt", "none\n", handoffSurfaceUsual, "web/\n"}, "", nil, 0, []string{"declared none in etc/s.txt"}},
		{"another file, spelled from here", []string{contract, handoffSurfaceKey + " ./etc/s.txt\n", "etc/s.txt", "none\n"}, "", nil, 0, []string{"declared none in etc/s.txt"}},
		{"an empty path by contract", []string{contract, handoffSurfaceKey + "  \n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "with no path"}},
		{"a path by contract, after a blank outside ASCII", []string{contract, handoffSurfaceKey + "\u00a0etc/s.txt\n", "etc/s.txt", "web/a.js\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "outside ASCII"}},
		{"a tracked path outside ASCII", []string{contract, handoffSurfaceKey + " etc/\u00e9.txt\n", "etc/\u00e9.txt", "none\n"}, "", nil, 0, []string{"SMOKE NO-SURFACE"}},
		{"a contract that is not UTF-8", []string{contract, "x: \xff\n" + handoffSurfaceKey + " etc/s.txt\n", "etc/s.txt", "none\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "not UTF-8"}},
		{"the same, declaring nothing", []string{contract, "x: \xff\n"}, "", nil, 0, []string{"SKIP SMOKE-SURFACE (undeclared: no docs"}},
		{"a directory by contract", []string{contract, handoffSurfaceKey + " etc\n", "etc/s.txt", "none\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "is a directory"}},
		{"a NUL in none", []string{handoffSurfaceUsual, "no\x00ne\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "holds a NUL"}},
		{"a NUL after none", []string{handoffSurfaceUsual, "none\x00x\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "holds a NUL"}},
		{"a NUL in a pathspec, its path touched", []string{handoffSurfaceUsual, "web/\x00zz\nsrc/\n", "web/a.js", "x", "src/b", "x"}, "None.", []string{"web/a.js", "y"}, 1, []string{"REFUSED smoke-surface-unevaluable", "holds a NUL"}},
		{"a NUL in the story", nil, "None.\x00", nil, 1, []string{"REFUSED story-nul"}},
		{"a tracked path ending in a wide blank", []string{contract, handoffSurfaceKey + " etc/s.txt\u00a0\n", "etc/s.txt\u00a0", "none\n", "etc/s.txt", "web/\n", "web/a.js", "x"}, "None.", []string{"web/a.js", "y"}, 1, []string{"REFUSED smoke-surface-unevaluable", "begins or ends with a blank outside ASCII"}},
		{"a tracked path beginning with one", []string{contract, handoffSurfaceKey + " \u00a0etc/s.txt\n", "\u00a0etc/s.txt", "none\n"}, "", nil, 1, []string{"REFUSED smoke-surface-unevaluable", "begins or ends with a blank outside ASCII"}},
		{"a tracked path holding one", []string{contract, handoffSurfaceKey + " etc/s\u00a0x.txt\n", "etc/s\u00a0x.txt", "none\n"}, "", nil, 0, []string{"SMOKE NO-SURFACE"}},
		{"surface ignored", []string{".gitignore", "*.txt\n"}, "", nil, 0, []string{"WARN smoke-surface-ignored", "or un-ignore it (`!docs/smoke-surface.txt` in .gitignore)", "SKIP SMOKE-SURFACE (undeclared"}},
		{"surface directory ignored", []string{".gitignore", "docs/\n"}, "", nil, 0, []string{"WARN smoke-surface-ignored", "no negation can"}},
		{"surface ignored from its directory", []string{"docs/.gitignore", "*\n!.gitignore\n"}, "", nil, 0, []string{"`!smoke-surface.txt` in docs/.gitignore"}},
		{"surface let back in", []string{".gitignore", "*.txt\n!docs/smoke-surface.txt\n"}, "", nil, 0, []string{"!smoke-surface-ignored"}},
	}
	b := handoffSeed(t)
	// The working tree has no say.
	b.write(b.w.Root, "docs/smoke-surface.txt", "web/zzz\n")
	var steps []handoffStep
	for i, c := range cases {
		steps = append(steps, handoffStep{files: c.base},
			handoffStep{from: fmt.Sprintf(":%d", 2*i+1), files: append([]string{handoffAt, section(c.story)}, c.files...)})
	}
	at := b.grow(steps...)
	handoffEach(len(cases), func(i int) {
		c, b, tmp := cases[i], b, t.TempDir()
		b.base = at[2*i]
		env := b.w.Env
		b.w.Env = func(name string) string {
			if name == "TMPDIR" {
				return tmp
			}
			return env(name)
		}
		b.want(c.name, c.exit, c.words, HandoffSmokeVerb, handoffAt, b.base, at[2*i+1])
		if i%8 == 1 { // the same arms, in the whole judgement
			b.evidence(c.name, c.exit, c.words, at[2*i+1])
		}
		if left, err := os.ReadDir(tmp); err != nil || len(left) > 0 {
			t.Errorf("%s: left behind %v %v", c.name, left, err)
		}
	})
}

// Must-not 15 and 19.
func TestHandoffStrategyVerb(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	table := func(rows ...string) string {
		return "# S\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n" + strings.Join(rows, "\n") + "\n"
	}
	good := table("| S-1 | a | test | `t/a.py::A::one` and ./t/a.py::two |", "| S-2 | c | test | t/a.py::two |", "| S-3 | b | manual | by hand |", "| S-4 | b | test | test_x |")
	was := b.commit("t/a.py", "class A:\n    def one(self):\n        pass\nasync def two():\n    pass\n", "s/good.md", good, "s/no.md", "# no table\n")
	b.want("good", 0, []string{"4 row(s) in 1 story"}, HandoffStrategyVerb, "HEAD", "s/good.md")
	b.want("two stories", 0, []string{"in 2 story"}, HandoffStrategyVerb, "HEAD", "s/good.md", b.w.Root+"/s/no.md")
	cases := map[string][]string{
		"a tab in an id":       {"| S\t1 | a | manual | x |", "cell-tab s/x.md: "},
		"a tab in a case":      {"| S-1 | a\ttest | manual | x |", "cell-tab s/x.md: "},
		"a tab in a kind":      {"| S-1 | a | test\tx | t/none.py::one |", "cell-tab s/x.md: "},
		"a marker as an id":    {"| SHORT | a | manual | x |", "id-reserved s/x.md: SHORT"},
		"the other marker":     {"| `UNCLOSED` | a | manual | x |", "id-reserved s/x.md: UNCLOSED"},
		"a NUL in the story":   {"| S-1 | a | test | t/a.py::two |\n\x00", "story-nul s/x.md"},
		"file not tracked":     {"| S-1 | a | test | t/b.py::one |", "node-missing s/x.md: S-1 case a names t/b.py::one, and t/b.py is not tracked"},
		"no such def":          {"| S-1 | a | test | t/a.py::three |", "defines no class or def 'three'"},
		"no such method":       {"| S-1 | a | test | t/a.py::A::three |", "defines no class or def 'three'"},
		"the second of two":    {"| S-1 | a | test | t/a.py::two t/a.py::four |", "'four'"},
		"a path git has not":   {"| S-1 | a | test | t/../t/a.py::two |", "is not tracked"},
		"a rooted path":        {"| S-1 | a | test | /t/a.py::two |", "is not tracked"},
		"empty kind":           {"| S-1 | a | | t/a.py::two |", "empty-cell s/x.md: S-1 case a has an empty Kind cell"},
		"empty kind, no case":  {"| S-1 | | ` ` | t/a.py::two |", "case - has an empty Kind cell"},
		"empty resolves":       {"| S-1 | a | test | ` ` |", "has an empty Resolves to cell"},
		"empty case":           {"| S-1 | | test | t/a.py::two |", "empty-cell s/x.md: S-1 case - has an empty Case cell"},
		"empty case, manual":   {"| S-1 | ` ` | manual | by hand |", "empty-cell s/x.md: S-1 case - has an empty Case cell"},
		"empty id":             {"| | a | test | t/a.py::two |", "has an empty Strategy id cell"},
		"short":                {"| S-1 | a | test |", "short-row s/x.md: S-1"},
		"short, no id":         {"| | a |", "short-row s/x.md: <blank id>"},
		"a fence never closed": {"| S-1 | a | test | t/a.py::two |\n```", "fence-unclosed s/x.md: a fence opened at line 7"},
	}
	names := slices.Sorted(maps.Keys(cases))
	rows := handoffStep{from: was} // each row's story lies in one commit
	own := func(i int) string { return fmt.Sprintf("s/x%d.md", i) }
	for i, name := range names {
		rows.files = append(rows.files, own(i), table(cases[name][0]))
	}
	at := b.grow(rows)[0]
	handoffEach(len(names), func(i int) {
		b.want(names[i], 1, []string{"REFUSED ", strings.ReplaceAll(cases[names[i]][1], "s/x.md", own(i))}, HandoffStrategyVerb, at, own(i))
	})
	near := b.grow(handoffStep{from: was, files: []string{"s/x.md", table("|\tS-1\t|\ta\t|\ttest\t| t/a.py::two\tx |", "| SHORT-1 | a | manual | x |", "| Short | UNCLOSED | manual | SHORT |")}})[0]
	b.want("tabs around cells and in the last, and ids near a marker", 0, []string{"3 row(s)"}, HandoffStrategyVerb, near, "s/x.md")
	b.write(b.w.Root, "s/loose.md", "# S\n\x00", "s/whole.md", "# S\n")
	b.want("a NUL in a story not committed", 1, []string{"REFUSED story-nul s/loose.md"}, HandoffStrategyVerb, was, "s/loose.md")
	b.want("none in it", 0, nil, HandoffStrategyVerb, was, "s/whole.md")
	// The ref is what is read.
	b.commit("t/a.py", "", "s/x.md", table("| S-1 | a | test | t/a.py::two |"))
	b.want("at the new commit", 1, []string{"REFUSED node-missing"}, HandoffStrategyVerb, "HEAD", "s/x.md")
	b.want("at the old one", 0, nil, HandoffStrategyVerb, was, "s/good.md")
	// A refusal stands whichever story could not be read.
	for _, names := range [][]string{{"s/x.md", "s/absent.md"}, {"s/absent.md", "s/x.md"}} {
		b.want(strings.Join(names, " "), 1, []string{"REFUSED node-missing", "cannot read s/absent.md"}, HandoffStrategyVerb, append([]string{"HEAD"}, names...)...)
	}
	b.want("one of two cannot be read", 2, []string{"cannot read s/absent.md"}, HandoffStrategyVerb, was, "s/good.md", "s/absent.md")
}

// Asked from a directory below the top level, a spelling opening with "./" and a glob are refused; from the top level
// they are read, and a plain path is read from either.
func TestHandoffSubdirectory(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, "sub/x", "x")
	good := "$ x\nhead: " + b.base + "\n"
	section := "## Smoke Test Updates\n"
	contract := []string{".claude/skills/ai-dlc/layer-contract.yaml", handoffSurfaceKey + " ./etc/s.txt\n", "etc/s.txt", "none\n"}
	plain := []string{contract[0], handoffSurfaceKey + " etc/s.txt\n", "etc/s.txt", "none\n"}
	cases := []struct {
		name, verb, text string
		base, files      []string
		below            int // the exit from below; from the top level each passes
		word             string
	}{
		{"node", HandoffStrategyVerb, handoffRows + "| S | c | test | ./t/a.py::one |\n", nil, []string{"t/a.py", "def one():\n"}, 1, "REFUSED node-missing"},
		{"plain node", HandoffStrategyVerb, handoffRows + "| S | c | test | t/a.py::one |\n", nil, []string{"t/a.py", "def one():\n"}, 0, ""},
		{"smoke test", HandoffSmokeVerb, section + "`./t/s.js`\n", nil, []string{"t/s.js", "x"}, 1, "REFUSED smoke-listed-absent"},
		{"smoke test removed", HandoffSmokeVerb, section + "removed `./t/s.js`\n", nil, nil, 0, ""},
		{"plain smoke test", HandoffSmokeVerb, section + "`t/s.js`\n", nil, []string{"t/s.js", "x"}, 0, ""},
		{"surface", HandoffSmokeVerb, "", contract, nil, 1, "REFUSED smoke-surface-unevaluable"},
		{"plain surface", HandoffSmokeVerb, "", plain, nil, 0, ""},
		{"glob", HandoffEvidenceVerb, "ev/z-*.txt\n", nil, []string{"ev/z-1.txt", good}, 1, "REFUSED glob-cited"},
		{"plain capture", HandoffEvidenceVerb, "ev/z-1.txt\n", nil, []string{"ev/z-1.txt", good}, 0, ""},
	}
	var steps []handoffStep
	for i, c := range cases {
		steps = append(steps, handoffStep{from: b.base, files: append([]string{"base", "x"}, c.base...)},
			handoffStep{from: fmt.Sprintf(":%d", 2*i+1), files: append([]string{handoffAt, handoffStatus + c.text + handoffDone}, c.files...)})
	}
	at := b.grow(steps...)
	handoffEach(2*len(cases), func(i int) {
		c, dir, exit, words := cases[i/2], ".", 0, []string(nil)
		if i%2 == 1 {
			if dir, exit = "sub", c.below; exit != 0 {
				words = []string{c.word}
			}
		}
		args := []string{"-C", dir, handoffAt, at[i/2*2], at[i/2*2+1]}
		if c.verb == HandoffStrategyVerb {
			args = []string{"-C", dir, at[i/2*2+1], handoffAt}
		}
		b.want(c.name+" from "+dir, exit, words, c.verb, args...)
	})
}

// A NUL byte in a story is refused, whatever the text around it says without it.
func TestHandoffStoryZero(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	cases := []struct {
		name, text string
		exit       int
	}{
		{"none", handoffDone, 0},
		{"in the heading", "## Dev Agent\x00 Record\nBuilt it.\n", 1},
		{"before the text", "## Dev Agent Record\n\x00Built it.\n", 1},
		{"before the only value", "## Dev Agent Record\n### Model:\x00 opus\n", 1},
	}
	rows := handoffStep{from: b.base}
	for i, c := range cases {
		rows.files = append(rows.files, handoffRowStory(i), handoffStatus+c.text)
	}
	at := b.grow(rows)[0]
	for i, c := range cases {
		var words []string
		if c.exit != 0 {
			words = []string{"REFUSED story-nul"}
		}
		b.rowEvidence(i, c.name, c.exit, words, at)
	}
}

// handoffWithin is a project whose linked worktree stands inside it.
var handoffWithin = basetest.Prepare(func(k *basetest.Making) error {
	m := making{w: k.World}
	m.commit(".gitignore", "/wt\n")
	m.git(m.w.Root, "worktree", "add", "-q", "--detach", m.w.Root+"/wt/one")
	return m.err
})

// A row citing a file by a path in another worktree is read only where that worktree is at the commit judged.
func TestHandoffRowWorktree(t *testing.T) {
	basetest.Beside(t)
	b, _ := handoffLinked(t, handoffWithin)
	row := func(p string) string { return handoffRows + "| S | c | test | `" + p + "` |\n" }
	at := b.w.Root + "/wt/one"
	frozen := b.commit(handoffAt, handoffStatus+row(at+"/t/gone.py")+row(b.w.Root+"/t/lost.py")+row("/api/x.py")+handoffDone, "t/a.py", "x")
	b.git(at, "checkout", "-q", "--detach", frozen)
	b.evidence("at the commit", 0, []string{"cites " + at + "/t/gone.py, and t/gone.py is not tracked", "lost.py is not tracked", "!/api/x.py"}, frozen)
	b.git(at, "checkout", "-q", "--detach", b.base)
	b.evidence("elsewhere", 0, []string{"!t/gone.py is not tracked", "lost.py is not tracked"}, frozen)
}

// Each git call of each verb fails once, in a run that passes and in one that refuses: the first then says what
// could not be judged, by its exit when a listing, a text or a diff a refusal hangs on is lost and at least by a
// warning otherwise, and the second never passes.
func TestHandoffGitFails(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, handoffOldPaths[1], "--render-dar\n"+handoffStrictMark+"\n", ".gitignore", "*.log\n", handoffSurfaceUsual, "web/\n",
		".claude/skills/ai-dlc/layer-contract.yaml", handoffSurfaceKey+" "+handoffSurfaceUsual+"\n")
	text := "Full-collection run: ev/a.txt\nev/b.log\n" + handoffRows + "| S | c | test | t/a.py::t |\n## Smoke Test Updates\n`t/s.js`\n"
	good := b.hand(handoffHanded{b.base, text, []string{"ev/a.txt", "$ x\nhead: " + b.base + "\n1 passed\n", "t/a.py", "def t():\n", "t/s.js", "x", "web/a.js", "y"}})[0]
	data := b.git(b.w.Root, "show", good+":"+handoffAt)
	bad := b.grow(handoffStep{from: good, files: []string{handoffAt, strings.NewReplacer("`t/s.js`", "None.", "::t |", "::u |", "1 passed`", "2 passed`").Replace(data) + "\n"}})[0]
	// call asks with the git call numbered fail failing, and returns that call and how many there were. The status
	// arm is another package's reading; its git calls are left alone.
	call := func(fail int, ask func(handoffBed) base.Result) (res base.Result, argv string, calls int) {
		b, run := b, b.w.Run
		b.w.Run = func(c base.Cmd) base.Out {
			if len(c.Argv) > 2 && c.Argv[2] == "log.showSignature=false" {
				if calls++; calls == fail {
					argv = strings.Join(c.Argv[3:], " ")
					return base.Out{Exit: 128}
				}
			}
			return run(c)
		}
		return ask(b), argv, calls
	}
	forms := map[string]func(ref string) []string{
		HandoffEvidenceVerb: func(r string) []string { return []string{"--gate2", handoffAt, b.base, r} },
		HandoffSmokeVerb:    func(r string) []string { return []string{handoffAt, b.base, r} },
		HandoffStrategyVerb: func(r string) []string { return []string{r, handoffAt} },
		HandoffCapturesVerb: func(r string) []string { return []string{handoffAt, r} },
		HandoffDarVerb:      func(r string) []string { return []string{handoffAt, r} },
	}
	for verb, form := range forms {
		for ref, exit := range map[string]int{good: 0, bad: 1} {
			if verb == HandoffCapturesVerb || verb == HandoffDarVerb {
				exit = 0
			}
			clean, _, total := call(0, func(b handoffBed) base.Result { return b.want(verb, exit, nil, verb, form(ref)...) })
			if total < 4 {
				t.Fatalf("%s: %d git calls seen", verb, total)
			}
			handoffEach(total, func(i int) {
				res, argv, _ := call(i+1, func(b handoffBed) base.Result { return base.Call(b.w, verb, form(ref)...) })
				hard := (strings.HasPrefix(argv, "ls-tree ") || strings.HasPrefix(argv, "cat-file blob ") || strings.HasPrefix(argv, "diff ")) &&
					!strings.Contains(res.Values["warnings"], "head-tree ev/a.txt: git diff ") && !strings.Contains(res.Values["warnings"], "gitignore-unreadable ")
				if res.Exit == 0 && (exit != 0 || hard || res.Values["warnings"] == clean.Values["warnings"]) {
					t.Errorf("%s, clean exit %d: passes though `git %s` failed\n%s%s", verb, exit, argv, res.Printed, res.PrintedErr)
				}
			})
		}
	}
}

// A replay capture the range changed says where its mutation ran, and that is held against the worktree the
// story's lead record names.
func TestHandoffReplayCwd(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, "seed", "x")
	strict := b.grow(handoffStep{from: b.base, files: []string{handoffGoPaths[1], "module x\n"}})[0]
	trees, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt, sibling, gone := trees+"/p-s3-story-1", trees+"/p-s3-story-10", trees+"/p-s3-story-5"
	if err := errors.Join(os.MkdirAll(wt+"/sub", 0o755), os.MkdirAll(sibling, 0o755), os.Symlink(wt, trees+"/link"), os.Symlink("loop", trees+"/loop")); err != nil {
		t.Fatal(err)
	}
	put := func(name, key, value string) {
		t.Helper()
		path, err := record.MergeLeadPath(b.w, b.w.Root, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := record.MergeLeadPut(b.w, path, key, value); err != nil {
			t.Fatal(err)
		}
	}
	put("s3-1", "worktree", wt)
	put("s3-3", "dispatch", b.base)
	put("s3-4-2a", "worktree", wt)
	put("s3-5", "worktree", gone)
	put("s3-7", "worktree", trees+"/loop/w")
	b.write(trees, "p-s3-story-8", "a plain file\n")
	put("s3-8", "worktree", trees+"/p-s3-story-8")
	put("s3-9", "worktree", trees+"/p-s3-story-8/w")
	broken, err := record.MergeLeadPath(b.w, b.w.Root, "s3-6")
	if err != nil {
		t.Fatal(err)
	}
	b.write(filepath.Dir(broken), "s3-6", "worktree: /a\x00\n")
	stories, err := record.StoriesDeclared(b.w)
	if err != nil {
		t.Fatal(err)
	}
	// As the replay writes it: its head, then where it ran.
	replay := func(head string, lines ...string) string {
		return string(record.CaptureFormat(record.Capture{Command: MutateCommand([]string{"a.go"}), Head: head})) + strings.Join(lines, "")
	}
	ran := func(dir string) string {
		return replay(b.base, MutateBody(MutateRun{Cwd: base.ShownName(dir), Target: "a.go", LineS: "1", Test: []string{"true"}, Mutated: "RED"}))
	}
	refused := []string{"REFUSED replay-cwd ev/a.txt", wt, "re-take the replay with the worktree as the working directory", "!check mutation-red"}
	warned := func(word string) []string { return []string{"WARN replay-cwd ev/a.txt", word} }
	quiet := []string{"!replay-cwd", "!REPLAY-CWD"}
	skipped := []string{"SKIP REPLAY-CWD", "!REFUSED"}
	cases := []struct {
		name, story, capture, record string
		lax, otherCase               bool
		exit                         int
		words                        []string
	}{
		{name: "the worktree", story: "story-1-a.md", capture: ran(wt), words: quiet},
		{name: "below the worktree", story: "story-1-a.md", capture: ran(wt + "/sub"), words: quiet},
		{name: "the worktree by a link", story: "story-1-a.md", capture: ran(trees + "/link/sub"), words: quiet},
		{name: "the worktree in another letter case", story: "story-1-a.md", capture: ran(trees + "/P-S3-STORY-1/sub"), otherCase: true, words: quiet},
		{name: "a worktree that cannot be looked at", story: "story-7-a.md", capture: ran(sibling), exit: 2, words: []string{"the story's worktree", "cannot be looked at"}},
		{name: "a name the replay quoted", story: "story-1-a.md", capture: ran(wt + "/a\x1bb"), words: quiet},
		{name: "a sibling whose name starts the same", story: "story-1-a.md", capture: ran(sibling), exit: 1, words: append([]string{refused[0], sibling}, refused[1:]...)},
		{name: "the primary tree", story: "story-1-a.md", capture: ran(b.w.Root), exit: 1, words: refused},
		{name: "a base before the strict tier", story: "story-1-a.md", capture: ran(sibling), lax: true, words: warned("is not the story's worktree")},
		{name: "a lead-executed story", story: "story-1-a.md", capture: ran(sibling), record: "lead (self-executed): done.\n", words: warned("is not the story's worktree")},
		{name: "a lettered story", story: "story-4-2a-b.md", capture: ran(sibling), exit: 1, words: refused},
		{name: "a cwd line elsewhere is not read", story: "story-1-a.md", capture: ran(wt) + "  cwd:        " + sibling + "\n", words: quiet},
		{name: "no cwd line under the head", story: "story-1-a.md", capture: replay(b.base, "  target:     a.go:1\n  cwd:        "+sibling+"\n"), words: warned("no 'cwd:' line")},
		{name: "a relative cwd", story: "story-1-a.md", capture: ran("sub"), words: warned("not an absolute path")},
		{name: "an empty cwd", story: "story-1-a.md", capture: ran(""), words: warned("not an absolute path")},
		{name: "a cwd that cannot be looked at", story: "story-1-a.md", capture: ran(trees + "/loop/x"), words: warned("cannot be looked at")},
		{name: "the worktree is gone", story: "story-5-a.md", capture: ran(sibling), words: warned("is not there")},
		{name: "in the worktree that is gone", story: "story-5-a.md", capture: ran(gone), words: quiet},
		{name: "below the worktree that is gone", story: "story-5-a.md", capture: ran(gone + "/sub"), words: quiet},
		{name: "a plain file in the worktree's place", story: "story-8-a.md", capture: ran(sibling), words: warned("is not there")},
		{name: "a plain file above the worktree", story: "story-9-a.md", capture: ran(sibling), words: warned("is not there")},
		{name: "no lead record", story: "story-2-a.md", capture: ran(sibling), words: skipped},
		{name: "a record with no worktree line", story: "story-3-a.md", capture: ran(sibling), words: skipped},
		{name: "a name with no index", story: "notes.md", capture: ran(sibling), words: skipped},
		{name: "a record that cannot be read", story: "story-6-a.md", capture: ran(sibling), exit: 2, words: []string{"holds a zero byte"}},
		{name: "a capture that is no replay", story: "story-1-a.md", capture: "$ run\n  head:       " + b.base + "\n  cwd:        " + sibling + "\n", words: quiet},
		{name: "the worktree and no head", story: "story-1-a.md", capture: replay("", "  cwd:        "+wt+"\n"), exit: 1, words: []string{"REFUSED head-missing ev/a.txt", "!replay-cwd"}},
		{name: "another tree and no head", story: "story-1-a.md", capture: replay("", "  cwd:        "+sibling+"\n"), exit: 1, words: []string{"REFUSED replay-cwd ev/a.txt", "REFUSED head-missing ev/a.txt"}},
	}
	text := func(i int) string { return handoffStatus + "see `ev/a.txt`\n" + handoffDone + cases[i].record }
	from := func(i int) string {
		if cases[i].lax {
			return b.base
		}
		return strict
	}
	bare := make([]handoffStep, len(cases))
	for i, c := range cases {
		bare[i] = handoffStep{from: from(i), files: []string{stories.Dir("3") + "/" + c.story, text(i), "ev/a.txt", c.capture}}
	}
	shas := b.grow(bare...)
	whole := make([]handoffStep, len(cases))
	for i, c := range cases {
		path := stories.Dir("3") + "/" + c.story
		block := b.want("the block of "+c.name, 0, nil, HandoffDarVerb, path, shas[i]).Printed
		whole[i] = handoffStep{from: shas[i], files: []string{path, text(i) + string(block)}}
	}
	at := b.grow(whole...)
	for i, c := range cases {
		if c.otherCase {
			t.Run(c.name, func(t *testing.T) {
				if _, err := os.Stat(trees + "/P-S3-STORY-1"); err != nil {
					t.Skip("on this disk a name opens by its stored name alone")
				}
				b.want(c.name, c.exit, c.words, HandoffEvidenceVerb, stories.Dir("3")+"/"+c.story, from(i), at[i])
			})
			continue
		}
		b.want(c.name, c.exit, c.words, HandoffEvidenceVerb, stories.Dir("3")+"/"+c.story, from(i), at[i])
	}

	// A git call that fails is not an absent record.
	failing := b
	failing.w.Run = func(cmd base.Cmd) base.Out {
		if slices.Contains(cmd.Argv, "--git-common-dir") {
			return base.Out{Exit: 128}
		}
		return b.w.Run(cmd)
	}
	failing.want("git does not say", 2, []string{"is not in a git repository"}, HandoffEvidenceVerb, stories.Dir("3")+"/"+cases[0].story, strict, at[0])

	// Nor is a stories declaration that cannot be read; this is the first reason the call gives.
	schema, ok := base.InLayout(b.w.Layout, "core/schemas/sprint-status.json")
	if !ok {
		t.Fatal("no place for the schema")
	}
	b.write(b.w.Root, schema, "not a schema")
	path := stories.Dir("3") + "/" + cases[0].story
	b.want("the stories declaration cannot be read", 2, []string{"replay-cwd " + path + ": "}, HandoffEvidenceVerb, path, strict, at[0])
}
