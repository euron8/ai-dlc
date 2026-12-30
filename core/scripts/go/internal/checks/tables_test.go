package checks

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const tablesStory = "st/s.md"

// tablesBed is a repository with a story, an architecture document and a PRD, and a commit to ask about.
type tablesBed struct {
	carriedBed
	base, head string
}

func tablesSeed(t *testing.T, story string) *tablesBed {
	t.Helper()
	b := &tablesBed{carriedBed: carriedSeed(t)}
	b.base = b.commit(tablesStory, story, tablesArchitect, "a\n", tablesPRD, "p\n")
	b.head = b.base
	return b
}

// The first commits that more than one test begins from: a story that names nothing, and one that names a file of sprint 3.
var (
	tablesX     = committed(tablesStory, "x\n", tablesArchitect, "a\n", tablesPRD, "p\n")
	tablesNamed = committed(tablesStory, tablesPlanning+"/s3/a.yaml\n", tablesArchitect, "a\n", tablesPRD, "p\n")
)

func tablesFrom(t *testing.T, made *basetest.Prepared, why basetest.WhyChange) *tablesBed {
	t.Helper()
	b := &tablesBed{carriedBed: carriedToChange(t, made, why)}
	b.base = testTip(t, b.w.Root, "")
	b.head = b.base
	return b
}

// next commits files on top; it is the head asked about from here on.
func (b *tablesBed) next(files ...string) { b.t.Helper(); b.head = b.commit(files...) }

// opened is the repository opened as one call of the verb opens it. It is a value of the test that asks, for the rows up to the next
// command that writes with git; after that the test opens again.
func (b *tablesBed) opened(table string, more ...string) tablesCommits {
	b.t.Helper()
	a, usage, refused := tablesParse(append([]string{table, "--story-file", tablesStory, "--base", b.base, "--sha", b.head}, more...))
	if usage || refused != "" {
		b.t.Fatalf("table %s: the arguments are refused: %s", table, refused)
	}
	c, refused := tablesOpen(b.w, a)
	if refused != "" {
		b.t.Fatalf("table %s: %s", table, refused)
	}
	return c
}

// judged is the verb's answer about a story whose text at sha is given, in a repository opened before: what the verb does after its
// opening, which is the same for every row. Each outcome has a row that calls the verb.
func (b *tablesBed) judged(c tablesCommits, sha, story, text string) base.Result {
	b.t.Helper()
	var out, said bytes.Buffer
	c.w.Stdout, c.w.Stderr = &out, &said
	c.head, c.story, c.text, c.ask.Story = sha, story, []byte(text), story
	v, refused := c.judge()
	var res base.Result
	if refused != "" {
		res = tablesRefuse(c.w, refused)
	} else {
		res = tablesSay(c.w, c.ask, v)
	}
	res.Printed, res.PrintedErr = out.Bytes(), said.Bytes()
	return res
}

func (b *tablesBed) at(table string, more ...string) base.Result {
	b.t.Helper()
	return base.Call(b.w, TablesVerb, append([]string{table, "--story-file", tablesStory, "--base", b.base, "--sha", b.head}, more...)...)
}

// tablesWant holds an answer to its exit, its SKIP word, what it says on either stream, and some of its values,
// written "key=value".
func tablesWant(t *testing.T, name string, res base.Result, exit int, reason, say string, values ...string) {
	t.Helper()
	text := string(res.Printed) + string(res.PrintedErr)
	if res.Exit != exit || res.Reason != reason || (res.Status == "SKIP") != (reason != "") || !strings.Contains(text, say) {
		t.Errorf("%s: exit %d %q\n%s\nwant exit %d %q %q", name, res.Exit, res.Reason, text, exit, reason, say)
	}
	if exit == 2 && (res.Values != nil || !strings.HasPrefix(string(res.PrintedErr), "REFUSED: ") && !strings.HasPrefix(string(res.PrintedErr), "usage: ")) {
		t.Errorf("%s: a refusal with values %v and %q", name, res.Values, res.PrintedErr)
	}
	if exit != 2 && res.Values["examined"] == "" {
		t.Errorf("%s: no examined: %v", name, res.Values)
	}
	for _, kv := range values {
		k, v, _ := strings.Cut(kv, "=")
		if got, ok := res.Values[k]; !ok || got != v {
			t.Errorf("%s: %s is %q, want %q", name, k, got, v)
		}
	}
}

func TestTablesCannotRun(t *testing.T) {
	basetest.Beside(t)
	b := tablesFrom(t, tablesX, basetest.OnlyThisTest)
	bad := b.commit(tablesStory, "[TODO]\n")
	b.write(b.w.Root, "ok.plan", "sha: "+b.head+"\nbase: "+b.base+"\nstory-file: "+tablesStory+"\n", "torn.plan", "sha: "+b.head+"\nbase: "+b.base+"\nstory-file: "+tablesStory, "empty.plan", "", "sub/x", "", "r.md", "x\n", "shut", "x")
	if err := os.Chmod(filepath.Join(b.w.Root, "shut"), 0); err != nil {
		t.Fatal(err)
	}
	b.lead() // the schema stays, the sprint status goes
	if err := os.Remove(record.SprintViewPath(b.w.Root, record.SprintImplementation)); err != nil {
		t.Fatal(err)
	}
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, say string
		args      string
	}{
		{"nothing", "usage: ", ""},
		{"no such table", "usage: ", "5"},
		{"a flag with no value", "usage: ", "4 --plan"},
		{"a word", "usage: ", "4 x y"},
		{"a flag not built", "usage: ", "4 --plan ok.plan --sprint-status x"},
		{"two story files", "usage: ", "4 --plan ok.plan --story-file a.md --story-file b.md"},
		{"no story named", "are needed", "4 --base HEAD --sha HEAD"},
		{"no such plan", "plan no.plan", "4 --plan no.plan"},
		{"an unreadable plan", "plan shut", "4 --plan shut --story-file st/s.md --base HEAD --sha HEAD"},
		{"a directory for a plan", "plan sub", "4 --plan sub"},
		{"an empty plan", "are needed", "4 --plan empty.plan"},
		{"a plan still being written", "are needed", "4 --plan torn.plan"},
		{"no such head", "nope names no commit", "4 --story-file st/s.md --base HEAD --sha nope"},
		{"no such base", "nope names no commit", "4 --story-file st/s.md --base nope --sha HEAD"},
		{"an option for a head", "--all names no commit", "4 --story-file st/s.md --base HEAD --sha --all"},
		{"no such story", "st/no.md is no file", "4 --story-file st/no.md --base HEAD --sha HEAD"},
		{"a directory for a story", "st is no file", "4 --story-file st --base HEAD --sha HEAD"},
		{"a story by another path", "is not a path from the top", "4 --story-file st/../st/s.md --base HEAD --sha HEAD"},
		{"a story with a dot part", "is not a path from the top", "4 --story-file st/./s.md --base HEAD --sha HEAD"},
		{"a story with an empty part", "is not a path from the top", "4 --story-file st//s.md --base HEAD --sha HEAD"},
		{"a story with a control byte", "is not a path from the top", "4 --story-file st/s\x01.md --base HEAD --sha HEAD"},
		{"a root that is a file", "is not a directory", "4 --plan ok.plan --root r.md"},
		{"a root that is missing", "is not a directory", "4 --plan ok.plan --root no"},
		{"a root below the top", "is not the top", "4 --plan ok.plan --root sub"},
		{"a root in no repository", "is in no git worktree", "4 --plan ok.plan --root " + outside},
		{"no sprint", "needs --sprint", "7 --plan ok.plan --lead-root ."},
		{"a sprint that is no number", "needs --sprint", "7 --plan ok.plan --lead-root . --sprint s3x"},
		{"no lead checkout", "needs --lead-root", "7 --plan ok.plan --sprint 3"},
		{"a missing lead checkout", "--lead-root no", "7 --plan ok.plan --sprint 3 --lead-root no"},
		{"no sprint status", "the sprint status under", "7 --plan ok.plan --sprint 3 --lead-root ."},
		{"19m with a plan", "takes --review alone", "19m --plan ok.plan --review r.md"},
		{"19m with no review", "needs --review", "19m"},
		{"19m, no such review", "review no.md", "19m --review no.md"},
		{"19m, an unreadable review", "review shut", "19m --review shut"},
		{"19m, a directory", "review sub", "19m --review sub"},
	} {
		tablesWant(t, c.name, base.Call(b.w, TablesVerb, strings.Split(c.args, " ")...), 2, "", c.say)
	}
	// The plan names a commit that fails and one that passes: neither is taken for the other.
	good := b.head
	rest := "base: " + b.base + "\nstory-file: " + tablesStory + "\n"
	for _, c := range []struct{ name, plan, say string }{
		{"no space after the key", "sha:" + bad + "\nsha: " + good + "\n" + rest, "line 1: sha: is not followed by a space"},
		{"a tab after the key", "sha:\t" + bad + "\nsha: " + good + "\n" + rest, "line 1: sha: is not followed by a space"},
		{"nothing after the key", "sha:\nsha: " + good + "\n" + rest, "line 1: sha: is not followed by a space"},
		{"a head given twice", "sha: " + good + "\nsha: " + bad + "\n" + rest, "line 2: sha: is given a second time"},
		{"a base given twice", "sha: " + good + "\n" + rest + "base: " + bad + "\n", "line 4: base: is given a second time"},
		{"a story given twice", "sha: " + good + "\n" + rest + "story-file: " + tablesStory + "\n", "line 4: story-file: is given a second time"},
		{"other keys beside the three", "gate: 3\nsha: " + good + "\nshadow:x\nnote:a\nnote:b\n sha:x\nnext sha: x\n" + rest, ""},
	} {
		b.write(b.w.Root, "c.plan", c.plan)
		exit, say := 2, c.say
		if say == "" {
			exit, say = 0, "4 PASS"
		}
		tablesWant(t, c.name, base.Call(b.w, TablesVerb, "4", "--plan", "c.plan"), exit, "", say)
	}
	tablesWant(t, "the plan's three", base.Call(b.w, TablesVerb, "4", "--plan", "ok.plan"), 0, "", "4 PASS", "examined=1")
	tablesWant(t, "a flag over the plan", base.Call(b.w, TablesVerb, "4", "--plan", "ok.plan", "--sha", "nope"), 2, "", "nope names no commit")
}

func TestTablesPlaceholders(t *testing.T) {
	basetest.Beside(t)
	const rec = "## Dev Agent Record\n"
	rows := []struct {
		name, text string
		exit       int
		say        string
	}{
		{"clean", rec + "- Files: a\n- Model: b\n", 0, "4 PASS examined=1 placeholders=0 empty_dev_record_fields=0"},
		{"a template mark", "{{name}}\n", 1, "placeholders=1 "},
		{"a mark that is not closed", "{{name}\n", 0, ""},
		{"marks in a fence", "```\n[TODO]\n[TBD]\n<placeholder>\n```\n", 1, "placeholders=3 "},
		{"an empty field, then a field", rec + "- Files:\n- Model: b\n", 1, "fields=1"},
		{"an empty field at the end", rec + "Files:\n", 1, "fields=1"},
		{"an empty field, then a heading", rec + "**Files:**\n\n## Next\n", 1, "fields=1"},
		{"an empty field, then the record again", rec + "Files:\n" + rec + "x\n", 1, "fields=1"},
		{"a value below", rec + "Files:\n- a\n", 0, ""},
		{"a deeper field below", rec + "- Files:\n  - a: b\n", 0, ""},
		{"an empty field outside the record", "Files:\n\n" + rec + "x\n\n## Next\nFiles:\n", 0, ""},
		{"an empty field under a deeper heading", rec + "### Sub\nFiles:\n", 1, "fields=1"},
		{"the record's heading in a fence", "```\n" + rec + "```\nFiles:\n", 0, ""},
		{"a heading in a fence ends nothing", rec + "```\n# x\n```\nFiles:\n", 1, "fields=1"},
		{"carriage returns", rec + "- Files:\r\n\r\n- Model: b\r\n", 1, "fields=1"},
		{"a long name outside ASCII", rec + "N" + strings.Repeat("\u00e9", 40) + ":\n", 1, "fields=1"},
		{"a fence nothing closes", "a\n````\n```\n", 1, "4 FAIL examined=1 " + tablesStory + ":2 a fence opened at line 2 is never closed"},
		{"a tilde fence closed", "~~~\n```\n~~~~\n", 0, ""},
	}
	// One commit holds every row's story, each alone in its directory, and a row reads that directory only.
	odd := []string{"s\u00e9.md", "a\"b.md", "a\\b.md", "a\tb.md", "a\x7fb.md"}
	files := []string{"st/deep/\u00e9.md", "[TODO]\n", "st/x.txt", "[TODO]\n", "other/x.md", "[TODO]\n", "top.md", "x\n"}
	at := func(i int) string { return fmt.Sprintf("row%d/s.md", i) }
	for i, c := range rows {
		files = append(files, at(i), c.text)
	}
	for i, name := range odd {
		dir := fmt.Sprintf("own%d", i)
		files = append(files, dir+"/alone/"+name, "x\n", dir+"/bad/"+name, "[TODO]\n",
			dir+"/badplus/"+name, "[TODO]\n", dir+"/badplus/a b.md", "x\n", dir+"/plus/"+name, "x\n", dir+"/plus/a b.md", "x\n")
		for _, d := range []string{"alone", "bad", "badplus", "plus"} {
			files = append(files, dir+"/"+d+"/s.txt", "x\n")
		}
	}
	b := tablesFrom(t, tablesX, basetest.OnlyThisTest)
	b.next(files...)
	c4 := b.opened("4") // no row writes with git
	for i, c := range rows {
		tablesWant(t, c.name, b.judged(c4, b.head, at(i), c.text), c.exit, "", strings.ReplaceAll(c.say, tablesStory, at(i)))
	}
	tablesWant(t, "every document beside the story", b.at("4"), 1, "", "placeholders=1 ", "examined=1", "evidence="+tablesStory+":1")

	// A name git prints in quotes: judged, and not counted as examined.
	for i, name := range odd {
		ask := func(dir string) base.Result {
			return b.judged(c4, b.head, fmt.Sprintf("own%d/%s/s.txt", i, dir), "x\n")
		}
		tablesWant(t, name+" alone", ask("alone"), 1, "", "examined nothing", "outcome=examined-nothing", "examined=0")
		tablesWant(t, name+" alone, with a finding", ask("bad"), 1, "", "placeholders=1 ", "examined=0")
		tablesWant(t, name+" with a finding, beside a plain name", ask("badplus"), 1, "", "placeholders=1 ", "examined=1")
		tablesWant(t, name+" beside a plain name", ask("plus"), 0, "", "4 PASS", "examined=1")
	}
	tablesWant(t, "nothing to examine", base.Call(b.w, TablesVerb, "4", "--story-file", "top.md", "--base", b.base, "--sha", b.head), 1, "",
		"examined nothing", "outcome=examined-nothing", "examined=0", "evidence=top.md:1")
}

// tablesLinked is a project whose second commit takes the placeholder out of the story, and a linked worktree at the first.
var tablesLinked = linked([]string{tablesStory, "[TODO]\n", tablesArchitect, "a\n", tablesPRD, "p\n"}, []string{tablesStory, "fine\n"})

// What is judged is the commit, whatever the working tree or the caller's place say; a caller whose GIT_DIR is
// another repository's is refused.
func TestTablesFrozen(t *testing.T) {
	basetest.Beside(t)
	w, _, places := tablesLinked.Copy(t)
	b, wt := &tablesBed{carriedBed: carriedBed{t, w}}, places[linkedName]
	b.base, b.head = closeHead(t, wt), testTip(t, w.Root, "")
	b.write(b.w.Root, tablesStory, "[TODO]\n", "st/untracked.md", "[TODO]\n")
	tablesWant(t, "clean commit, dirty tree", b.at("4"), 0, "", "4 PASS examined=1 ")
	b.write(b.w.Root, tablesStory, "fine\n")
	ask := func(root string) base.Result {
		return base.Call(b.w, TablesVerb, "4", "--root", root, "--story-file", tablesStory, "--base", b.base, "--sha", "HEAD")
	}
	tablesWant(t, "HEAD of a second worktree", ask(wt), 1, "", "placeholders=1 ")
	tablesWant(t, "HEAD of the first", ask("."), 0, "", "4 PASS")

	other, _, _ := handoffShallow.ReadOnly(t)
	for name, value := range map[string]string{"GIT_DIR": "/.git", "GIT_WORK_TREE": "", "GIT_COMMON_DIR": "/.git", "GIT_INDEX_FILE": "/.git/index"} {
		b.w = basetest.Inherit(b.w, name, other.Root+value)
	}
	if out := base.Git(b.w, b.w.Root, "rev-parse", "--show-toplevel"); strings.TrimSuffix(string(out.Stdout), "\n") != other.Root {
		t.Fatalf("the environment does not lead git away: %s", out.Stdout)
	}
	if r := ask(wt); r.Exit != 2 || !strings.Contains(string(r.Printed)+string(r.PrintedErr), "GIT_DIR names "+other.Root) {
		t.Errorf("an inherited repository: exit %d %s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

// lead makes the bed's own root the lead checkout of sprint 3, whose entries are the given story files.
func (b *tablesBed) lead(files ...string) {
	b.t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		b.t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	const dist = "core/schemas/sprint-status" + ".json"
	from, _ := base.InLayout(base.LayoutOf(root, has), dist)
	schema, err := os.ReadFile(filepath.Join(root, from))
	if err != nil {
		b.t.Fatal(err)
	}
	view := "sprint: 3\nstatus: in-progress\n"
	for i, f := range files {
		if i == 0 {
			view += "stories:\n"
		}
		view += "  3-" + string(rune('1'+i)) + "-x:\n    status: draft\n    file: " + f + "\n"
	}
	to, _ := base.InLayout(b.w.Layout, dist)
	b.write(b.w.Root, to, string(schema))
	b.write("/", record.SprintViewPath(b.w.Root, record.SprintImplementation), view)
}

func (b *tablesBed) seven(more ...string) base.Result {
	return b.at("7", append([]string{"--sprint", "s3", "--lead-root", "."}, more...)...)
}

func TestTablesArtifacts(t *testing.T) {
	basetest.Beside(t)
	const (
		front = "---\ndeferred_acs: [AC2]\n---\n"
		here  = "a.yaml"
	)
	var (
		s3   = tablesPlanning + "/s3/"
		gone = tablesPlanning + "/gone.md"
	)
	rows := []struct {
		name, text string
		exit       int
		say        string
	}{
		{"all there", s3 + here + "\n", 0, "7 PASS examined=3 refs=1 architecture=1 entries=1\n"},
		{"names nothing", "x\n", 1, "empty-referenced-set"},
		{"names one only in a fence", "```\n" + s3 + here + "\n```\n", 1, "empty-referenced-set"},
		{"absent everywhere", s3 + here + " " + s3 + "no.md\n", 1, "missing=" + s3 + "no.md"},
		{"removed since the base", s3 + here + " " + gone + "\n", 1, "missing=" + gone},
		{"at the lead's HEAD", s3 + here + " " + s3 + "lead.md\n", 0, "refs=2 architecture=1 entries=1 lead=1\n"},
		{"in the lead's tree alone", s3 + here + " " + s3 + "loose.md\n", 1, "missing=" + s3 + "loose.md"},
		{"to be produced, on the bullet", front + s3 + here + "\n- **AC2 (later)** `" + s3 + "no.md`\n", 0, "produced=1"},
		{"to be produced, in brackets", front + s3 + here + "\n`" + s3 + "no.md` (by AC2)\n", 0, "produced=1"},
		{"the bullet of another criterion", front + s3 + here + "\n- **AC1 (later)** " + s3 + "no.md\n", 1, "missing="},
		{"produced, said in a fence", front + s3 + here + " " + s3 + "no.md\n```\n" + s3 + "no.md (AC2)\n```\n", 1, "missing="},
		{"produced among the stories", front + s3 + here + "\n" + s3 + "stories/no.md (AC2)\n", 1, "missing="},
		{"produced in another sprint", front + s3 + here + "\n" + tablesPlanning + "/s4/no.md (AC2)\n", 1, "missing="},
		{"produced, front matter not closed", "---\ndeferred_acs: [AC2]\n" + s3 + here + "\n" + s3 + "no.md (AC2)\n", 1, "missing="},
		{"a produced one run on outside ASCII", front + s3 + here + "\n" + s3 + "no.md\u00e9\n" + s3 + "no.md (AC2)\n", 1, "missing="},
		{"a removed one is not produced", "---\ndeferred_acs: [AC2]\n---\n" + s3 + here + "\n" + s3 + "was.md (AC2)\n", 1, "missing=" + s3 + "was.md"},
		{"a fence nothing closes", s3 + here + "\n```\n", 1, "7 FAIL examined=1 " + tablesStory + ":"},
	}
	// One commit holds every row's story, at a path of its own; the first row's is the one the verb is asked about.
	at := func(i int) string {
		if i == 0 {
			return tablesStory
		}
		return fmt.Sprintf("st/row%d.md", i)
	}
	files := []string{tablesArchitect, "a\n", tablesPRD, "p\n", s3 + here, "", gone, "", s3 + "was.md", ""}
	for i, c := range rows {
		files = append(files, at(i), c.text)
	}
	b := &tablesBed{carriedBed: carriedSeed(t)}
	b.base = b.commit(files...)
	b.git(b.w.Root, "rm", "-q", gone, s3+"was.md")
	b.next()
	b.commit(s3+"lead.md", "") // past the head asked about
	b.write(b.w.Root, s3+"loose.md", "")
	c7 := b.opened("7", "--sprint", "s3", "--lead-root", ".") // no row writes with git
	for i, c := range rows {
		b.lead(at(i))
		tablesWant(t, c.name, b.judged(c7, b.head, at(i), c.text), c.exit, "", strings.ReplaceAll(c.say, tablesStory, at(i)))
	}
	b.lead(tablesStory)
	tablesWant(t, "all there, by the verb", b.seven(), rows[0].exit, "", rows[0].say)
}

func TestTablesArtifactsAround(t *testing.T) {
	basetest.Beside(t)
	s3 := tablesPlanning + "/s3/"
	story := s3 + "a.yaml\n"
	const second = "st/t.md" // names a file that is nowhere
	b := tablesFrom(t, tablesNamed, basetest.BetweenRuns)
	b.next(s3+"a.yaml", "", second, story+s3+"no.md\n")
	first := b.head
	// The rows after a write with git open again.
	seven := func() base.Result {
		return b.judged(b.opened("7", "--sprint", "3", "--lead-root", "."), b.head, tablesStory, story)
	}
	b.lead()
	tablesWant(t, "no entry for the story", b.seven(), 1, "", "story-not-in-sprint-status", "evidence="+tablesStory+":1", "examined=2")
	b.lead(tablesStory)
	b.write(b.w.Root, s3+"stories/one.md", "x\n")
	tablesWant(t, "a story file no entry names", seven(), 1, "", "story-files-without-entry=one.md")
	b.lead(tablesStory, s3+"stories/one.md")
	tablesWant(t, "both named", b.seven(), 0, "", "entries=2")
	b.next(s3+"stories/two.md", story)
	if err := os.Remove(filepath.Join(b.w.Root, s3+"stories/two.md")); err != nil {
		t.Fatal(err)
	}
	tablesWant(t, "a story not among the sprint's", base.Call(b.w, TablesVerb, "7", "--story-file", s3+"stories/two.md", "--base", b.base, "--sha", b.head, "--sprint", "3", "--lead-root", "."), 2, "",
		"is not among the story files of sprint 3")

	// back puts the first commit and the lead checkout of its one story in place again.
	back := func() {
		b.t.Helper()
		b.git(b.w.Root, "reset", "-q", "--hard", first)
		b.head = first
		b.lead(tablesStory)
	}
	back()
	b.lead(second)
	view, err := os.ReadFile(record.SprintViewPath(b.w.Root, record.SprintImplementation))
	if err != nil {
		t.Fatal(err)
	}
	bare := t.TempDir()
	b.write("/", record.SprintViewPath(bare, record.SprintImplementation), string(view), filepath.Join(bare, second), story)
	alone := b.opened("7", "--sprint", "3", "--lead-root", bare)
	tablesWant(t, "a lead checkout with no history", b.judged(alone, first, second, story+s3+"no.md\n"), 1, "", " missing="+s3+"no.md\n")

	later := func(files ...string) {
		b.t.Helper()
		b.write(b.w.Root, files...)
		b.git(b.w.Root, "add", "-A")
		when := time.Now().Add(time.Hour).Format(time.RFC3339)
		out := b.w.Run(base.Cmd{Dir: b.w.Root, Argv: []string{"git", "-c", "user.name=s", "-c", "user.email=s@invalid", "commit", "-q", "-m", "later"}, Env: []string{"GIT_COMMITTER_DATE=" + when}})
		if out.Exit != 0 {
			t.Fatalf("commit: %s", out.Stderr)
		}
		b.head = b.git(b.w.Root, "rev-parse", "HEAD")
	}
	b.lead(tablesStory)
	later(tablesPRD, "newer\n")
	tablesWant(t, "the PRD is newer", seven(), 1, "", "stale=arch:")
	b.next(s3+"architecture-3.md", "x\n")
	tablesWant(t, "the sprint has its own", seven(), 0, "", "architecture=2")

	back()
	b.git(b.w.Root, "rm", "-q", tablesArchitect)
	b.next(tablesPlanning+"/\u00e9/architecture.md", "x\n")
	tablesWant(t, "no architecture document", seven(), 1, "", "no-architecture-doc")
	back()
	b.git(b.w.Root, "rm", "-q", tablesPRD)
	b.next()
	tablesWant(t, "no PRD", seven(), 1, "", "no-prd")
}

func TestTablesReads(t *testing.T) {
	basetest.Beside(t)
	p := tablesPlanning + "/"
	b := tablesSeed(t, "see "+p+"a.md. and `"+p+"s3/b.yaml`\n```\n"+p+"fenced.md\n```\n"+p+"dir "+p+"\u00e9.md\n")
	b.next(tablesStory, p+"later.md\n", p+"ARCHITECTURE-SPINE.md", "", p+"s1/architecture-x.md", "", p+"\u00e9/architecture.md", "", p+"n\nl/architecture.md", "", p+"my-architecture.md", "")
	want := strings.Join([]string{p + "ARCHITECTURE-SPINE.md", p + "a.md", tablesPRD, p + "s1/architecture-x.md", p + "s3/b.yaml", tablesArchitect}, "\n")
	res := b.at("7-reads")
	tablesWant(t, "the list", res, 0, "", "", "reads="+want, "examined=6")
	if string(res.Printed) != want+"\n" || len(res.PrintedErr) != 0 {
		t.Errorf("printed %q and %q, want %q", res.Printed, res.PrintedErr, want)
	}

	b = tablesSeed(t, p+"a.md\n~~~\n")
	res = b.at("7-reads")
	tablesWant(t, "a fence nothing closes", res, 2, "", "REFUSED: 7-reads: "+tablesStory+": a fence opened at line 2 is never closed")
	if len(res.Printed) != 0 {
		t.Errorf("a refusal printed %q", res.Printed)
	}
	const bad, fresh = "st/bad.md", "st/new.md"
	before := b.base
	b.next(tablesStory, "fine\n", fresh, "x\n", bad, p+"a.md\n\xff\n")
	mid := b.head
	tablesWant(t, "a fence closed since the base", b.at("7-reads"), 2, "", "never closed")
	ask := func(table, story, from, to string, more ...string) base.Result {
		return base.Call(b.w, TablesVerb, append([]string{table, "--story-file", story, "--base", from, "--sha", to}, more...)...)
	}
	tablesWant(t, "a story absent at the base", ask("7-reads", fresh, before, mid), 2, "", fresh+" is no file that can be read at "+before)
	tablesWant(t, "a story that is not UTF-8", ask("7-reads", bad, mid, mid), 2, "", "is not a UTF-8 text file")
	tablesWant(t, "7, the same", ask("7", bad, mid, mid, "--sprint", "3", "--lead-root", "."), 2, "", "is not a UTF-8 text file")
	b.git(b.w.Root, "rm", "-q", fresh, tablesArchitect, tablesPRD)
	b.next(tablesStory, "x\n")
	tablesWant(t, "a story absent at the head", ask("7-reads", fresh, mid, b.head), 2, "", fresh+" is no file that can be read at "+b.head)
	b.base = b.head
	tablesWant(t, "nothing named and nothing there", b.at("7-reads"), 0, "", "", "reads="+tablesPRD+"\n"+tablesArchitect)
}

func TestTablesDelta(t *testing.T) {
	basetest.Beside(t)
	const smoke = "first_run_failures transient_failures_cleared_on_retry\npersistent_failures per_action_attribution\n"
	rows := []struct {
		name, table string
		files       []string
		exit        int
		reason, say string
	}{
		{"empty", "8", nil, 0, "not-in-scope", "empty delta"},
		{"no claim", "8", []string{"n", "x\n"}, 0, "not-in-scope", "no deployment claim"},
		{"a claim", "8", []string{"n", "Deployment is COMPLETE\n"}, 1, "", "smoke fields missing: first_run_failures transient"},
		{"a claim with three", "8", []string{"n", "deployed to x\n" + strings.Replace(smoke, "persistent_", "x_", 1)}, 1, "", "missing: persistent_failures\n"},
		{"a claim with all", "8", []string{"n", "deployed to x\n" + smoke}, 0, "", "8 PASS examined=1 "},
		{"a plan to deploy", "8", []string{"n", "to be deployed to x\ndeploy done: PENDING\n"}, 0, "not-in-scope", ""},
		{"a claim, one letter outside ASCII", "8", []string{"n", "deployment \u0130s complete\n"}, 1, "", "smoke fields missing"},
		{"pending, but not in ASCII", "8", []string{"n", "deployed to x pend\u0130ng\n"}, 1, "", "smoke fields missing"},
		{"nothing touched", "10", []string{"n", "x\n"}, 0, "not-in-scope", "no query, schema"},
		{"a schema file", "10", []string{"a/x.GraphQL", "x\n"}, 1, "", "(a/x.GraphQL) with no field-by-field"},
		{"an api file, compared", "10", []string{"api/x", "Field-by field\n"}, 0, "", "10 PASS examined=1 "},
		{"compared in the story", "10", []string{"api/x", "x\n", tablesStory, "FIELD BY FIELD\n"}, 0, "", ""},
		{"compared in the story, on a line that is not UTF-8", "10", []string{"api/x", "x\n", tablesStory, "\xff field-by-field\n"}, 1, "", "with no field-by-field"},
		{"compared in the story, on a line with half a character", "10", []string{"api/x", "x\n", tablesStory, "\xa0 field-by-field\n"}, 1, "", "with no field-by-field"},
		{"compared in the story, beside letters outside ASCII", "10", []string{"api/x", "x\n", tablesStory, "\u00e9\u00a0 field-by-field\n"}, 0, "", "10 PASS examined=1 "},
		{"compared in the story, below a line that is not UTF-8", "10", []string{"api/x", "x\n", tablesStory, "\xff\nfield-by-field\n"}, 0, "", "10 PASS examined=1 "},
		{"compared, but not in ASCII", "10", []string{"api/x", "f\u0130eld by field\n"}, 1, "", "with no field-by-field"},
		{"compared, past a line that is not UTF-8", "10", []string{"api/x", "\xff\nfield by field\n"}, 1, "", "with no field-by-field"},
		{"smoke fields past a line that is not UTF-8", "8", []string{"n", "deployed to x\n\xff\n" + smoke}, 1, "", "smoke fields missing"},
		{"a claim past a line that is not UTF-8", "8", []string{"n", "\xff\ndeployed to x\n"}, 1, "", "smoke fields missing"},
		{"documents and tests", "10", []string{"docs/schema.x", "a/tests/schema.go", "schema.md"}, 0, "not-in-scope", ""},
		{"a document's name outside ASCII", "10", []string{"docs/\u00e9/schema.x", "x\n"}, 1, "", "with no field-by-field"},
	}
	// Every row's commit stands on the same base, laid with one start of git; git makes each row's delta.
	b := tablesFrom(t, tablesX, basetest.BetweenRuns)
	steps, story := make([]handoffStep, len(rows)), make([]string, len(rows))
	for i, c := range rows {
		if len(c.files)%2 == 1 { // names alone
			var named []string
			for _, f := range c.files {
				named = append(named, f, "x\n")
			}
			c.files = named
		}
		steps[i], story[i] = handoffStep{from: b.base, files: c.files, branch: fmt.Sprintf("row%d", i)}, "x\n"
		if at := slices.Index(c.files, tablesStory); at >= 0 {
			story[i] = c.files[at+1]
		}
	}
	heads := b.lay(b.w.Run, "", steps...)
	// No row writes with git.
	opened := map[string]tablesCommits{"8": b.opened("8"), "10": b.opened("10")}
	for i, c := range rows {
		tablesWant(t, c.table+": "+c.name, b.judged(opened[c.table], heads[i], tablesStory, story[i]), c.exit, c.reason, c.say)
		if c.name == "a claim with all" || c.name == "compared in the story" { // the verb hands on the delta, and the story at the head
			b.head = heads[i]
			tablesWant(t, c.table+": "+c.name+", by the verb", b.at(c.table), c.exit, c.reason, c.say)
		}
	}

	b.base = b.commit("old", "field by field\n"+smoke+strings.Repeat("l\n", 9))
	b.git(b.w.Root, "mv", "old", "new")
	b.next("api/x", "deployed to x\n")
	tablesWant(t, "8: smoke fields in a file that only moved", b.at("8"), 1, "", "smoke fields missing")
	tablesWant(t, "10: evidence in a file that only moved", b.at("10"), 1, "", "with no field-by-field")

	// An attributes file in the working tree that says -diff: the added lines are not seen, the changed names are.
	b.base = b.head
	b.next("api/y", "field by field\ndeployed to x\n")
	eight, ten := b.opened("8"), b.opened("10") // nothing below writes with git
	tablesWant(t, "8: a claim that is seen", b.judged(eight, b.head, tablesStory, "x\n"), 1, "", "smoke fields missing")
	tablesWant(t, "10: evidence that is seen", b.at("10"), 0, "", "10 PASS examined=1 ")
	b.write(b.w.Root, ".gitattributes", "* -diff\n")
	tablesWant(t, "8: a claim that is hidden", b.at("8"), 0, "not-in-scope", "no deployment claim", "examined=1")
	tablesWant(t, "10: evidence that is hidden", b.judged(ten, b.head, tablesStory, "x\n"), 1, "", "with no field-by-field", "examined=1")
}

func TestTablesMap(t *testing.T) {
	const (
		head = "## Self-Discrimination Map\n"
		all  = "Pattern 1: CLEAR\nPattern 2: revised\nPattern 3: N/A\n"
	)
	b := carriedPlain(t)
	for _, c := range []struct {
		name, text  string
		exit        int
		reason, say string
	}{
		{"complete", "x\n" + head + all, 0, "", "19m PASS examined=1 Self-Discrimination Map at line 2: "},
		{"empty", "", 0, "no-map-heading", ""},
		{"no heading", all, 0, "no-map-heading", ""},
		{"the heading in a fence", "```\n" + head + "```\n" + all, 0, "no-map-heading", ""},
		{"a shorter fence line closes nothing", "````\n```\n" + head + all, 1, "", "19m FAIL examined=1 r.md:1 a fence opened at line 1 is never closed, and the Self-Discrimination Map heading at line 3 stands in it"},
		{"a longer fence line closes", "```\n````\n" + head + all, 0, "", "PASS"},
		{"a tilde line closes no backtick fence", "```\n~~~\n" + head + all + "```\n", 0, "no-map-heading", ""},
		{"an example in a longer fence is no map", "````\n```\n" + head + all + "```\n````\n", 0, "no-map-heading", ""},
		{"a backtick after the opening run opens nothing", "``` a ` b\n" + head + all, 0, "", "PASS"},
		{"a fence nothing closes below a complete map", head + all + "```\n" + head, 0, "", "PASS"},
		{"a fence nothing closes below a map that says not applicable", head + "N/A\n```\n" + head, 1, "", "opened at line 3 is never closed"},
		{"a fence nothing closes with no map in it", "```\n" + all, 0, "no-map-heading", ""},
		{"a map in a closed fence, then one nothing closes", "```\n" + head + "```\n~~~\n", 0, "no-map-heading", ""},
		{"a closing line with a carriage return closes nothing", "```\r\n```\r\n" + head + all, 1, "", "opened at line 1 is never closed"},
		{"by slug", head + "reviewer-asserts-without-rerun: clear\nancestor-check-fabrication: clear\nrubber-stamp-without-repl: not matched\n", 0, "", "PASS"},
		{"complete only as a whole", head + "Pattern 1: clear\n## Next\nPattern 2: clear\nPattern 3: clear\n", 0, "", "(whole review)"},
		{"the second section", head + "x\n" + head + all, 0, "", "line 3: Patterns 1-3 named and disposed of (section 2 of 2)"},
		{"no pattern", head + "x\n", 1, "", "missing=1,2,3 "},
		{"one missing", "x\n" + head + "Pattern 1 clear\nPattern 3 clear\n", 1, "", "r.md:2 "},
		{"one not disposed of", head + "Pattern 1\nPattern 2 clear\nPattern 3 clear\n", 1, "", "undispositioned=1 "},
		{"disposed of below", head + "Pattern 1\n\nCLEAR\nPattern 2 clear\nPattern 3 clear\n", 0, "", "PASS"},
		{"a number that is longer", head + "Pattern 12 clear\nPattern 2 clear\nPattern 3 clear\n", 1, "", "missing=1 "},
		{"not applicable", head + "N/A, no tests\n", 0, "map-not-applicable", ""},
		{"one of two not applicable", head + "N/A\n" + head + "x\n", 1, "", "missing=1,2,3 "},
		{"a pattern beside not applicable", head + "N/A\nPattern 1\n", 1, "", "missing=2,3 "},
		{"a slug with a Kelvin sign beside not applicable", head + "N/A\nancestor-chec\u212a-fabrication\n", 1, "", "missing=1,3 "},
		{"disposed of outside ASCII", head + "Pattern 1 rev\u0130sed\nPattern 2 clear\nPattern 3 clear\n", 1, "", "undispositioned=1 "},
		{"a heading with a no-break space", "##\u00a0Self-Discrimination Map\nx\n", 1, "", "missing=1,2,3 "},
		{"not UTF-8", head + all + "\xff\n", 2, "", "is not a UTF-8 text file"},
		{"a NUL", head + all + "\x00\n", 2, "", "is not a UTF-8 text file"},
	} {
		b.write(b.w.Root, "r.md", c.text)
		tablesWant(t, c.name, base.Call(b.w, TablesVerb, "19m", "--review", "r.md"), c.exit, c.reason, c.say)
	}
	tablesWant(t, "none", base.Call(b.w, TablesVerb, "19m", "--review", "none"), 0, "no-review-file", "", "examined=0")
	tablesWant(t, "several", base.Call(b.w, TablesVerb, "19m", "--review", "multi-index"), 0, "multi-index", "", "examined=0")
}

// The freeze check's own question reaches the real 7-reads: a frozen worktree may move past its pin by a path
// Check 7 reads and by no other.
var (
	tablesRead   = tablesPlanning + "/brief.md"
	tablesUnread = tablesPlanning + "/other.md"
)

// tablesPinned is a story that reads one of two planning files, and a linked worktree at its commit.
var tablesPinned = linked([]string{tablesStory, "status: dev\n" + tablesRead + "\n## Acceptance Criteria\n1. one\n", tablesArchitect, "a\n", tablesPRD, "p\n",
	tablesRead, "a\n", tablesUnread, "a\n"}, nil)

func TestTablesFreezeAdmits(t *testing.T) {
	read, other := tablesRead, tablesUnread
	w, _, places := tablesPinned.CopyToChange(t, basetest.BetweenRuns)
	b, wt := &tablesBed{carriedBed: carriedBed{t, w}}, places[linkedName]
	b.base = closeHead(t, wt)
	b.write("/", record.MergePlanDir(b.w, "3")+"/1-1-g2-p1.plan",
		"gate: 2\nsha: "+b.base+"\nworktree: "+wt+"\nbase: "+b.base+"\nstory-file: "+tablesStory+"\n")
	move := func(w base.World, path string) base.Result {
		b.git(wt, "reset", "-q", "--hard", b.base)
		b.write(wt, path, "b\n")
		b.git(wt, "commit", "-q", "-a", "-m", "past the pin")
		return base.Call(w, round.MergeFreezeCheckVerb, wt, b.base)
	}
	// A git hook exports the project's own GIT_DIR, which is not the worktree's.
	for name, w := range map[string]base.World{"no GIT_DIR": b.w, "the project's own": basetest.Inherit(b.w, "GIT_DIR", b.w.Root+"/.git")} {
		if res := move(w, read); res.Exit != 0 || res.Values["freeze"] != "held-records-only" {
			t.Errorf("a path Check 7 reads, %s: %d %v %s", name, res.Exit, res.Values, res.Printed)
		}
	}
	if res := move(b.w, other); res.Exit != 1 || res.Values["freeze"] != "void" || !strings.Contains(string(res.Printed), other) || strings.Contains(string(res.Printed), "read set is unknown") {
		t.Errorf("another path: %d %v %s", res.Exit, res.Values, res.Printed)
	}
	basetest.Stub(t, TablesVerb, func(base.World, []string) base.Result { return base.Result{Exit: 2} })
	if res := move(b.w, read); res.Exit != 1 || !strings.Contains(string(res.Printed), "read set is unknown") {
		t.Errorf("the same path with no list: %d %s", res.Exit, res.Printed)
	}
}
