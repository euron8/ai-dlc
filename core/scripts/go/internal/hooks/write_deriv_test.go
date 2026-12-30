package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/round"
)

// writeDerivBench is a project AI/DLC is installed into, with a temporary directory of its own.
type writeDerivBench struct {
	t   *testing.T
	w   base.World
	c   *basetest.Control
	tmp string
}

func writeDerivNew(t *testing.T) writeDerivBench {
	t.Helper()
	w, c := writeWorld(t)
	return writeDerivOver(t, w, c)
}

// writeDerivNewToChange is writeDerivNew for a test that then changes the repository with git itself.
func writeDerivNewToChange(t *testing.T, why basetest.WhyChange) writeDerivBench {
	t.Helper()
	w, c := writeTestWorldToChange(t, why, basetest.Installed())
	writeSkillDir(t, w)
	return writeDerivOver(t, w, c)
}

func writeDerivOver(t *testing.T, w base.World, c *basetest.Control) writeDerivBench {
	t.Helper()
	b := writeDerivBench{t, w, c, t.TempDir()}
	c.SetEnv("TMPDIR", b.tmp)
	return b
}

func (b writeDerivBench) path(name string) string {
	if strings.HasPrefix(name, "/") {
		return name
	}
	return b.w.Root + "/" + name
}

func (b writeDerivBench) put(name, text string) {
	b.t.Helper()
	if err := os.MkdirAll(filepath.Dir(b.path(name)), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(b.path(name), []byte(text), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func (b writeDerivBench) link(to, name string) {
	b.t.Helper()
	if err := os.Symlink(to, b.path(name)); err != nil {
		b.t.Fatal(err)
	}
}

func writeDerivPayload(t *testing.T, tool string, input map[string]any) Payload {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"hook_event_name": evPost, "tool_name": tool, "tool_input": input})
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	p.Deadline = basetest.Start.Add(time.Hour)
	return p
}

// write puts the text at a path and gives the check the Write that did it. The mask is gone afterwards.
func (b writeDerivBench) write(name, text string) Answer {
	b.t.Helper()
	b.put(name, text)
	return b.check(writeDerivPayload(b.t, "Write", map[string]any{"file_path": b.path(name), "content": text}))
}

func (b writeDerivBench) check(p Payload) Answer {
	b.t.Helper()
	a := writeDeriv(b.w, p)
	if left, err := os.ReadDir(b.tmp); err != nil || len(left) != 0 {
		b.t.Errorf("left in the temporary directory: %v %v", left, err)
	}
	if strings.Contains(a.Feedback+a.Context, "mask.md") {
		b.t.Errorf("the mask is named: %q", a.Feedback+a.Context)
	}
	return a
}

func writeDerivQuiet(t *testing.T, label string, a Answer) {
	t.Helper()
	if a.Feedback != "" || a.Context != "" || a.Deny != "" || a.Message != "" {
		t.Errorf("%s: %+v, want nothing", label, a)
	}
}

func writeDerivSays(t *testing.T, label string, a Answer, pieces ...string) {
	t.Helper()
	for _, p := range pieces {
		if !strings.Contains(a.Feedback, p) {
			t.Errorf("%s: feedback %q, want %q in it", label, a.Feedback, p)
		}
	}
	if a.Feedback == "" || a.Context != "" || a.Deny != "" {
		t.Errorf("%s: %+v, want feedback alone", label, a)
	}
}

func TestWriteDerivWrite(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	writeDerivQuiet(t, "reproduces", b.write("n.md", "x\n"+writeDerivFenced("$ grep -c . data.txt", "2")))
	writeDerivSays(t, "stale", b.write("n.md", "x\n"+writeDerivFenced("$ grep -c . data.txt", "3")), "derivation-stale: n.md:3:", "recorded: 3; actual: 2")
	writeDerivSays(t, "refused", b.write("n.md", writeDerivFenced("$ rm data.txt")), "derivation-refused: n.md:2:")
	writeDerivSays(t, "never closed", b.write("n.md", writeDerivFence+"derived\n$ grep -c . data.txt\n2\n"), "derivation-grammar: n.md:1:")
	writeDerivSays(t, "carriage returns", b.write("n.md", writeDerivFence+"derived\r\n$ grep -c . data.txt\r\n2\r\n"+writeDerivFence+"\r\n"), "derivation-grammar: n.md:1:")
	writeDerivQuiet(t, "a record whose later copy is sound", b.write("plan/s1/doc-repair-p2.md",
		writeDerivFenced("$ grep -c . data.txt", "3")+writeDerivFenced("$ grep -c . data.txt", "2")))
	writeDerivSays(t, "indented", b.write("n.md", "- a\n  "+writeDerivFence+"derived\n  $ grep -c . data.txt\n  3\n  "+writeDerivFence+"\n"), "derivation-stale: n.md:3:")
}

// Only what the call wrote is judged: the first block of the file is stale all along.
func TestWriteDerivTouchedOnly(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	old := writeDerivFenced("$ grep -c a data.txt", "old")
	b.put("n.md", old+"prose\n"+writeDerivFenced("$ grep -c . data.txt", "3"))
	in := func(more map[string]any) Payload {
		more["file_path"] = b.path("n.md")
		tool := "Edit"
		if more["edits"] != nil {
			tool = "MultiEdit"
		}
		return writeDerivPayload(t, tool, more)
	}
	writeDerivQuiet(t, "prose", b.check(in(map[string]any{"new_string": "prose"})))
	writeDerivQuiet(t, "part of a line", b.check(in(map[string]any{"new_string": "$ grep -c . data"})))
	for label, p := range map[string]Payload{
		"an edit of the output": in(map[string]any{"new_string": "3"}),
		"the second edit":       in(map[string]any{"edits": []any{map[string]any{"new_string": "prose"}, map[string]any{"new_string": "$ grep -c . data.txt"}}}),
	} {
		a := b.check(p)
		writeDerivSays(t, label, a, "derivation-stale: n.md:7:")
		if strings.Contains(a.Feedback, "n.md:2:") {
			t.Errorf("%s: the block it did not touch is reported: %q", label, a.Feedback)
		}
	}
}

func TestWriteDerivCouldNotRun(t *testing.T) {
	stale := writeDerivFenced("$ grep -c . data.txt", "3")
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	writeDerivSays(t, "control", b.write("n.md", stale), "derivation-stale")
	writeDerivQuiet(t, "not markdown", b.write("n.txt", stale))
	writeDerivQuiet(t, "other letters", b.write("n.MD", stale))
	writeDerivQuiet(t, "no block", b.write("n.md", "$ grep -c . data.txt\n3\n"))
	in := func(file any) Payload {
		return writeDerivPayload(t, "Write", map[string]any{"file_path": file, "content": stale})
	}
	writeDerivQuiet(t, "missing", b.check(in(b.path("gone.md"))))
	writeDerivQuiet(t, "no path", b.check(in("")))
	writeDerivQuiet(t, "a path of another kind", b.check(in([]any{"n.md"})))
	if err := os.Mkdir(b.path("d.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDerivQuiet(t, "a directory", b.check(in(b.path("d.md"))))
	b.put("n.md", stale)
	writeDerivSays(t, "a path with newlines after it", b.check(in(b.path("n.md")+"\n\n")), "derivation-stale: n.md:2:")
	writeDerivSays(t, "a path with a NUL in it", b.check(in(b.path("n\x00.md"))), "derivation-stale: n.md:2:")
	writeDerivQuiet(t, "a path with a carriage return after it", b.check(in(b.path("n.md")+"\r")))

	b.c.SetEnv("TMPDIR", b.tmp)
	b.w.Layout = base.Distribution
	writeDerivQuiet(t, "not installed", b.check(in(b.path("n.md"))))
}

// The mask stands outside the tree the commands run in, or a command over that tree would count it.
func TestWriteDerivMaskOutsideTree(t *testing.T) {
	b := writeDerivNew(t)
	if err := os.Mkdir(b.path("tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.c.SetEnv("TMPDIR", b.path("tmp"))
	writeDerivQuiet(t, "a count of the files", b.write("n.md", writeDerivFenced("$ grep -rlF needle .", "./n.md")))
}

func TestWriteDerivDeadline(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	for label, out := range map[string]string{"a stale block": "3", "a sound block": "2"} {
		text := writeDerivFenced("$ grep -c . data.txt", out)
		b.put("n.md", text)
		p := writeDerivPayload(t, "Write", map[string]any{"file_path": b.path("n.md"), "content": text})
		p.Deadline = basetest.Start.Add(writeDerivSpare)
		a := b.check(p)
		writeDerivSays(t, label, a, "UNRUN: n.md:2 ")
		if strings.Contains(a.Feedback, "derivation-stale") {
			t.Errorf("%s: a passed deadline reads as stale: %q", label, a.Feedback)
		}
	}
	text := writeDerivFenced("$ grep -c . data.txt", "2")
	b.put("n.md", text)
	p := writeDerivPayload(t, "Write", map[string]any{"file_path": b.path("n.md"), "content": text})
	p.Deadline = basetest.Start.Add(writeDerivSpare + time.Minute)
	writeDerivQuiet(t, "time enough", b.check(p))
}

// The exit function runs before the mask is written, as when the frame stopped waiting for the row.
func TestWriteDerivLateMask(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	ran := 0
	b.w.AtExit = func(f func(base.World)) { ran++; f(b.w) }
	writeDerivSays(t, "after the exit function", b.write("n.md", writeDerivFenced("$ grep -c . data.txt", "3")), "NOT checked")
	if ran != 1 {
		t.Errorf("%d exit functions", ran)
	}
	// The exit function removes a mask that is there.
	tmp := &writeDerivTemp{dir: b.tmp + "/own"}
	if !tmp.write(b.w.FS, "x\n") {
		t.Fatal("the mask was not written")
	}
	if _, err := os.Stat(tmp.file()); err != nil {
		t.Fatal(err)
	}
	tmp.close(b.w.FS)
	if tmp.write(b.w.FS, "x\n") {
		t.Error("a mask was written after the end")
	}
	if left, _ := os.ReadDir(b.tmp); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

func (b writeDerivBench) git(dir string, args ...string) {
	b.t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@invalid"}, args...)
	if out := base.Git(b.w, dir, args...); out.Err != nil || out.Exit != 0 {
		b.t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
}

// writeDerivCheckouts is a copy of writeDerivMade for the project at sub, and the second checkout of it.
func writeDerivCheckouts(t *testing.T, sub string) (b writeDerivBench, second string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	w, c, places := writeDerivMade[sub].Copy(t)
	w.Root += sub
	b = writeDerivBench{t, w, c, t.TempDir()}
	c.SetEnv("TMPDIR", b.tmp)
	return b, places[madeTree]
}

func TestWriteDerivCheckout(t *testing.T) {
	three := writeDerivFenced("$ grep -c . data.txt", "3")
	two := writeDerivFenced("$ grep -c . data.txt", "2")
	for _, sub := range []string{"", "/app"} {
		b, second := writeDerivCheckouts(t, sub)
		envs := map[string]func() []string{
			"plain": basetest.CleanEnv,
			"a repository named by the environment": func() []string {
				return append(basetest.CleanEnv(), "GIT_DIR="+strings.TrimSuffix(b.w.Root, sub)+"/.git")
			},
			"a reference backend git cannot open": func() []string {
				return append(basetest.CleanEnv(), "GIT_REFERENCE_BACKEND=none://"+second)
			},
		}
		for label, env := range envs {
			label += " " + sub
			b := b
			b.w.Run = base.OSRunExits(b.w.Cwd, env, base.NewExits())
			writeDerivQuiet(t, label+": the second checkout", b.write(second+sub+"/notes/n.md", three))
			writeDerivSays(t, label+": the second checkout, stale", b.write(second+sub+"/notes/n.md", two), "actual: 3")
			writeDerivQuiet(t, label+": the project", b.write("notes/n.md", two))
			writeDerivSays(t, label+": the project, stale", b.write("notes/n.md", three), "actual: 2")
		}
	}
	// Another repository inside the project is not a checkout of it.
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	b.put("inner/data.txt", "a\n")
	basetest.EmptyAt(t, b.w, b.path("inner"))
	writeDerivQuiet(t, "another repository", b.write("inner/n.md", two))
}

const writeDerivShards = "plan/s1/shards/"

// writeDerivSplit makes a split of plan/doc.md into two sections, and returns its directory.
func (b writeDerivBench) split(rows string) string {
	dir := writeDerivShards + "doc-repair-p1"
	b.put("plan/doc.md", "a\nb\n")
	b.put("other.md", "a\nb\n")
	b.put(dir+"/sections/1.md", "a\n")
	b.put(dir+"/sections/2.md", "b\n")
	b.put(dir+"/sections/.manifest", "document\t"+b.w.Root+"/plan/doc.md\nsha256\tx\npart\t1\t1\t1\ta\npart\t2\t2\t2\tb\n"+rows)
	return dir
}

// Every recorded output here is wrong, so a pair that is judged is reported and a pair that is not is quiet.
func TestWriteDerivSection(t *testing.T) {
	b := writeDerivNew(t)
	dir := b.split("")
	b.link("plan", "alias")
	b.link("plan/s1", "deep")
	b.put("old/plan/doc.md", "a\n")
	pair := func(command string) string { return writeDerivFenced("$ "+command, "9") }
	for _, place := range []string{dir + "/sections/2.md", dir + "/2.md"} {
		for _, c := range []string{
			"grep -c . plan/doc.md", "grep -c . ./plan/doc.md", "grep -c . " + b.w.Root + "/plan/doc.md", "grep -c . alias/doc.md",
			"grep -c . '" + b.w.Root + "/alias/doc.md'",
		} {
			writeDerivQuiet(t, place+" "+c, b.write(place, pair(c)))
		}
		for _, c := range []string{
			"grep -c . other.md", "grep -c . old/plan/doc.md", "grep -c . plan/doc.mdx", "grep -c . plan/s1/doc.md", "grep -c . plan/\u00a0doc.md",
			"grep -c . deep/../doc.md",
			"grep -c . PLAN/doc.md", "grep -c . plan/DOC.md", "grep -c . " + b.w.Root + "/PLAN/doc.md",
		} {
			writeDerivSays(t, place+" "+c, b.write(place, pair(c)), "derivation-")
		}
		writeDerivSays(t, place+": beside an exempt pair", b.write(place, writeDerivFenced("$ grep -c . plan/doc.md", "9", "$ grep -c . other.md", "9")),
			"derivation-stale: "+place+":4:")
		writeDerivSays(t, place+": an exempt pair never closed", b.write(place, writeDerivFence+"derived\n$ grep -c . plan/doc.md\n9\n"), "derivation-grammar: "+place+":1:")
	}
	writeDerivSays(t, "a copy the split does not list", b.write(dir+"/sections/3.md", pair("grep -c . plan/doc.md")), "derivation-stale")
	writeDerivSays(t, "a part the split does not list", b.write(dir+"/3.md", pair("grep -c . plan/doc.md")), "derivation-stale")
	writeDerivSays(t, "the document itself", b.write("plan/doc.md", pair("grep -c . other.md")), "derivation-stale")
	writeDerivSays(t, "a file elsewhere", b.write("n.md", pair("grep -c a plan/doc.md")), "derivation-stale")
}

// A split whose manifest exempts nothing.
func TestWriteDerivManifest(t *testing.T) {
	text := writeDerivFenced("$ grep -c . plan/doc.md", "9")
	for label, rows := range map[string]string{
		"put together again":               "assembled\tx\n",
		"put together again, with no hash": "assembled\n",
		"a second document":                "document\t/x\n",
		"a row that is no part":            "part\t3\n",
	} {
		b := writeDerivNew(t)
		dir := b.split(rows)
		writeDerivSays(t, label, b.write(dir+"/2.md", text), "derivation-stale: "+dir+"/2.md:2:")
	}
	b := writeDerivNew(t)
	dir := b.split("assembled\tx\n")
	writeDerivQuiet(t, "a copy after the assembly", b.write(dir+"/sections/2.md", text))
}

// Every recorded output here is right, and the pair is refused all the same.
func TestWriteDerivDoomed(t *testing.T) {
	b := writeDerivNew(t)
	dir := b.split("")
	b.link("../"+dir+"/sections", "plan/into")
	b.link("../"+dir+"/sections/1.md", "plan/one.md")
	b.link(dir, "short")
	b.put(dir+"/sections.bak/1.md", "a\n")
	for _, c := range []string{
		dir + "/sections/1.md", "./" + dir + "/sections/1.md", b.w.Root + "/" + dir + "/sections/1.md", "plan/into/1.md", "plan/one.md",
		"short/sections/1.md", "\"plan/into/1.md\"", "plan/../short/sections/1.md", "plan//into/1.md",
	} {
		text := writeDerivFenced("$ grep -c . "+c, "1")
		writeDerivSays(t, c, b.write(dir+"/2.md", text), dir+"/2.md:2  $ grep -c . ", "plan/doc.md,", dir+"/sections/.")
		if strings.HasPrefix(c, "plan/into") {
			writeDerivQuiet(t, "from a file elsewhere: "+c, b.write("n.md", text))
			writeDerivSays(t, "an ordinal the split does not list: "+c, b.write(dir+"/02.md", text), "removed when the document")
			writeDerivSays(t, "never closed: "+c, b.write(dir+"/2.md", strings.TrimSuffix(text, writeDerivFence+"\n")), "removed when the document")
		}
	}
	writeDerivQuiet(t, "a directory beside it", b.write(dir+"/2.md", writeDerivFenced("$ grep -c . "+dir+"/sections.bak/1.md", "1")))
	b.link(dir, "linked")
	writeDerivSays(t, "a part named through a link", b.write("linked/2.md", writeDerivFenced("$ grep -c . plan/into/1.md", "1")), "removed when the document")
	b.put("n.md", "x\n")
	b.put(dir+"/2.md", writeDerivFenced("$ grep -c . plan/into/1.md", "1")+"prose\n")
	writeDerivQuiet(t, "a pair the call did not touch", b.check(writeDerivPayload(t, "Edit", map[string]any{"file_path": b.path(dir + "/2.md"), "new_string": "prose"})))
	broken := writeDerivNew(t)
	dir = broken.split("part\t3\n")
	writeDerivSays(t, "a manifest that cannot be read", broken.write(dir+"/2.md", writeDerivFenced("$ grep -c . "+dir+"/sections/1.md", "1")), "removed when the document")
}

// A part with no manifest beside it: a lane's, by round's own test, when round one's copies are kept; else a part as any.
func TestWriteDerivLane(t *testing.T) {
	b := writeDerivNew(t)
	kept := b.path(b.split("assembled\tx\n") + "/sections")
	part := writeDerivShards + "doc-serial-repair-p1/2.md"
	other := writeDerivShards + "doc-later-repair-p1/2.md"
	reads := writeDerivFenced("$ grep -c . plan/doc.md", "9")
	names := writeDerivFenced("$ grep -c plan/doc.md other.md", "9")
	copies := writeDerivFenced("$ grep -c . "+writeDerivShards+"doc-repair-p1/sections/1.md", "1")
	sound := writeDerivFenced("$ grep -c . other.md", "2")

	writeDerivQuiet(t, "a lane: reads the document", b.write(part, reads))
	writeDerivSays(t, "a lane: only names the document", b.write(part, names), "derivation-stale: "+part+":2:")
	writeDerivSays(t, "a lane: the kept copies", b.write(part, copies), "removed when the document", "deferred to the join")
	writeDerivQuiet(t, "a lane: another file", b.write(part, sound))
	writeDerivSays(t, "a lane: another file, stale", b.write(part, writeDerivFenced("$ grep -c . other.md", "3")), "derivation-stale")

	writeDerivSays(t, "no lane: reads the document", b.write(other, reads), "derivation-stale")
	writeDerivQuiet(t, "no lane: a file beside it", b.write(other, sound))
	writeDerivQuiet(t, "no lane: another part's copies", b.write(other, copies))

	// What is a lane is round's answer, whatever the directory is called.
	lanes := 0
	for _, name := range []string{"doc-serial-repair-p1", "doc-serial-repair-p2", "doc-later-repair-p1", "doc-serial-repair-p01", "new-serial-repair-p1"} {
		at, err := round.JoinLaneCopiesAt(b.w, b.path(writeDerivShards+name))
		if err != nil || at != "" && at != kept {
			t.Fatalf("%s: %q %v", name, at, err)
		}
		if a := b.write(writeDerivShards+name+"/2.md", copies); (a.Feedback != "") != (at != "") {
			t.Errorf("%s: round says %q, the check %q", name, at, a.Feedback)
		}
		if at != "" {
			lanes++
		}
	}
	if lanes != 1 {
		t.Errorf("%d lanes among the names, want 1", lanes)
	}

	// A lane's name whose pass is no number, or with nothing before it, is never "no lane".
	for _, name := range []string{"doc-serial-repair-p1b", "doc-serial-repair-p", "doc-serial-repair-px", "doc-serial-repair-p1-2",
		"doc-serial-repair-p+1", "doc-serial-repair-p\u0661", "-serial-repair-p1", "doc-serial-repair-p1-serial-repair-p1b"} {
		twin := strings.Replace(name, "-serial-repair-p", "-repair-p", 1)
		b.put(writeDerivShards+twin+"/sections/.manifest", "document\t"+b.w.Root+"/plan/doc.md\npart\t1\t1\t1\ta\n")
		b.put(writeDerivShards+twin+"/sections/1.md", "a\n")
		pair := writeDerivFenced("$ grep -c . "+writeDerivShards+twin+"/sections/1.md", "1")
		writeDerivSays(t, name, b.write(writeDerivShards+name+"/2.md", pair), "NOT checked", "cannot be read")
	}
	writeDerivQuiet(t, "a number with no copies kept", b.write(writeDerivShards+"new-serial-repair-p10/2.md", sound))
	writeDerivQuiet(t, "the last pass in the name is the one read", b.write(writeDerivShards+"doc-serial-repair-px-serial-repair-p2/2.md", sound))

	// A manifest of its own is asked before the lane test.
	b.put(writeDerivShards+"doc-serial-repair-p1/sections/.manifest", "document\t"+b.w.Root+"/other.md\npart\t2\t1\t1\ta\n")
	writeDerivSays(t, "its own manifest: reads the lane's document", b.write(part, reads), "derivation-stale")
	writeDerivQuiet(t, "its own manifest: names its document", b.write(part, writeDerivFenced("$ grep -c . other.md", "9")))
}

// Round one's directory is there and cannot be looked at: no answer about a lane, so no verdict on the pairs.
func TestWriteDerivLaneUnread(t *testing.T) {
	for label, mode := range map[string]os.FileMode{"not entered": 0o000, "not listed": 0o300} {
		b := writeDerivNew(t)
		sections := b.path(b.split("") + "/sections")
		if err := os.Chmod(sections, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(sections, 0o755) })
		if _, err := os.ReadDir(sections); err == nil {
			t.Skip("this user reads every directory")
		}
		part := writeDerivShards + "doc-serial-repair-p1/2.md"
		for _, command := range []string{"grep -c . other.md", "grep -c . " + writeDerivShards + "doc-repair-p1/sections/1.md"} {
			writeDerivSays(t, label+": "+command, b.write(part, writeDerivFenced("$ "+command, "2")), "NOT checked", part, sections)
		}
		writeDerivQuiet(t, label+": nothing touched", b.write(part, "prose\n"))
	}
}

// A project asked for in other letters than the disk holds exempts no pair by a name from it: the pair is judged.
func TestWriteDerivRootOtherLetters(t *testing.T) {
	b := writeDerivNew(t)
	dir := b.split("")
	pair := writeDerivFenced("$ grep -c . plan/doc.md", "9")
	writeDerivQuiet(t, "as the disk holds it", b.write(dir+"/2.md", pair))
	above, name := filepath.Split(b.w.Root)
	other := strings.ToUpper(filepath.Base(above)) + "/" + name
	if !writeSameLetters(t, b.w, "plan", "../../"+other+"/plan") {
		t.Skip("the disk tells letters apart")
	}
	b.w.Root = filepath.Dir(filepath.Dir(b.w.Root)) + "/" + other
	writeDerivSays(t, "in other letters", b.write(dir+"/2.md", pair), "derivation-stale")
}

// An output that is not UTF-8 text is not compared: that is said, and is no "stale".
func TestWriteDerivNotText(t *testing.T) {
	b := writeDerivNew(t)
	b.c.SetEnv("LC_ALL", "en_US.UTF-8")
	b.put("data.txt", "caf\xff\n")
	b.put("text.txt", "caf\u00e9\n")
	writeDerivQuiet(t, "text", b.write("n.md", writeDerivFenced("$ cat text.txt", "caf\u00e9")))
	for label, text := range map[string]string{
		"recorded": writeDerivFenced("$ cat text.txt", "caf\xff"), "printed": writeDerivFenced("$ cat data.txt", "caf\u00e9"),
	} {
		b.put("n.md", text)
		a := b.check(writeDerivPayload(t, "Edit", map[string]any{"file_path": b.path("n.md"), "new_string": strings.SplitN(text, "\n", 3)[1]}))
		writeDerivSays(t, label, a, "not UTF-8 text")
		if strings.Contains(a.Feedback, "derivation-stale") {
			t.Errorf("%s: %q", label, a.Feedback)
		}
	}
}

// A part of a split is one by the names it was asked for too, where only a link says them; and a link never exempts.
func TestWriteDerivAskedNames(t *testing.T) {
	b := writeDerivNew(t)
	dir := b.split("")
	at := strings.TrimSuffix(filepath.Dir(dir), "/shards")
	writeRestore(t, b.w, at+"/shards", at+"/SHARDS")
	if !writeSameLetters(t, b.w, at+"/shards", at+"/SHARDS") {
		t.Skip("the disk tells letters apart")
	}
	b.link(dir, "alias")
	copies := writeDerivFenced("$ grep -c . "+dir+"/sections/1.md", "1")
	writeDerivSays(t, "a pair over a section copy", b.write("alias/2.md", copies), "removed when the document")
	writeDerivQuiet(t, "the same pair elsewhere", b.write("n.md", copies))
	writeDerivSays(t, "a pair over the document", b.write("alias/2.md", writeDerivFenced("$ grep -c . plan/doc.md", "9")), "derivation-stale")
}

// A part of a split is one by its stored name too, asked for in other letters.
func TestWriteDerivStoredNames(t *testing.T) {
	b := writeDerivNew(t)
	dir := b.split("")
	other := strings.TrimSuffix(filepath.Dir(dir), "/shards") + "/SHARDS"
	if !writeSameLetters(t, b.w, filepath.Dir(dir), other) {
		t.Skip("the disk tells letters apart")
	}
	copies := writeDerivFenced("$ grep -c . "+dir+"/sections/1.md", "1")
	writeDerivSays(t, "a pair over a section copy", b.write(other+"/"+filepath.Base(dir)+"/2.md", copies), "removed when the document")
	writeDerivQuiet(t, "the same pair elsewhere", b.write("n.md", copies))
}
