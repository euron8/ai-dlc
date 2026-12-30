package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const writeArtpathGrammar = "# g\n\n```scan-roots\narea/reviews\narea/log\n```\n\nareas:\n  area/reviews\n"

// writeArtpathWorld is a project with the stamp, a grammar of two scan roots, two declared ids and one
// ignored directory.
func writeArtpathWorld(t *testing.T) base.World {
	t.Helper()
	w, _ := writeTestWorld(t, basetest.Installed())
	return writeArtpathOver(t, w)
}

// writeArtpathWorldToChange is writeArtpathWorld for a test that then changes the repository with git itself.
func writeArtpathWorldToChange(t *testing.T, why basetest.WhyChange) base.World {
	t.Helper()
	w, _ := writeTestWorldToChange(t, why, basetest.Installed())
	return writeArtpathOver(t, w)
}

func writeArtpathOver(t *testing.T, w base.World) base.World {
	t.Helper()
	skill := ".claude/skills/ai-dlc/"
	writeArtpathPut(t, w, ".claude/.ai-dlc-version", "1\n")
	writeArtpathPut(t, w, skill+"artifact-path-grammar.md", writeArtpathGrammar)
	writeArtpathPut(t, w, skill+"layer-contract.yaml", "consumer_artifact_paths_file: "+skill+"artifact-paths.md\n")
	writeArtpathPut(t, w, skill+"artifact-paths.md", "not-sprint-ids:\n  s93-2\n")
	writeArtpathPut(t, w, ".gitignore", "area/reviews/ign/\n")
	writeArtpathPut(t, w, "area/reviews/real/keep.md", "k\n")
	writeArtpathPut(t, w, "area/plans/keep.md", "k\n")
	return w
}

func writeArtpathPut(t *testing.T, w base.World, name, text string) {
	t.Helper()
	p := filepath.Join(w.Root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeArtpathCall(t *testing.T, event, tool string, input, response any) Payload {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"hook_event_name": event, "tool_name": tool, "tool_input": input, "tool_response": response})
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func writeArtpathTry(t *testing.T, w base.World, path any) Answer {
	t.Helper()
	return writeArtpathWrite(w, writeArtpathCall(t, evPre, "Write", map[string]any{"file_path": path, "content": "x"}, nil))
}

func writeArtpathRun(t *testing.T, w base.World, command string, response any) string {
	t.Helper()
	a := writeArtpathBash(w, writeArtpathCall(t, evPost, "Bash", map[string]any{"command": command}, response))
	if a.Deny != "" || a.Context != "" || a.Message != "" {
		t.Errorf("a finished call gets feedback only: %+v", a)
	}
	return a.Feedback
}

func TestWriteArtpathWrite(t *testing.T) {
	w := writeArtpathWorld(t)
	away := t.TempDir()
	link := func(to, at string) {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	link(away, filepath.Join(w.Root, "area/reviews/away"))
	link("area/reviews", filepath.Join(w.Root, "short"))
	other := filepath.Join(t.TempDir(), "p")
	link(w.Root, other)

	r := w.Root + "/"
	const std = "area/reviews/s312/x.md"
	folded := "" // where the disk takes other letters for the same name, the path is the scan root's
	if writeSameLetters(t, w, "area", "Area") {
		folded = std
	}
	rows := []struct {
		name string
		path any
		want string // the suggested destination; "" for no objection
	}{
		{"absolute", r + "area/reviews/s312-x.md", std},
		{"relative to the root", "area/reviews/s312-x.md", std},
		{"the second scan root", r + "area/log/x-s312.md", "area/log/s312/x.md"},
		{"a directory that is not there", r + "area/reviews/new/deep/s312-x.md", "area/reviews/s312/new/deep/x.md"},
		{"in the slot", r + "area/reviews/s312/s312-x.md", std},
		{"a leading dot", "./area/reviews/s312-x.md", std},
		{"doubled slashes", r + "/area//reviews//s312-x.md", std},
		{"dots inside", r + "area/./reviews/./s312-x.md", std},
		{"up and back", r + "area/plans/../reviews/s312-x.md", std},
		{"up from a directory that is not there", r + "area/reviews/gone/../s312-x.md", std},
		{"out of the root and back", r + "../" + filepath.Base(w.Root) + "/area/reviews/s312-x.md", std},
		{"the root by another name", other + "/area/reviews/s312-x.md", std},
		{"through a link into a scan root", r + "short/s312-x.md", std},
		{"through a link out of the project", r + "area/reviews/away/s312-x.md", "area/reviews/s312/away/x.md"},
		{"the root by another name and a link out", other + "/area/reviews/away/s312-x.md", "area/reviews/s312/away/x.md"},
		{"up from a link that leads out", r + "area/reviews/away/../s312-x.md", std},
		{"a trailing newline", r + "area/reviews/s312-x.md\n", std},
		{"trailing newlines", r + "area/reviews/s312-x.md\n\n", std},
		{"a NUL", r + "area/reviews/s3\x0012-x.md", std},
		{"a NUL and a newline at the end", r + "area/reviews/s312-x.md\n\x00", std},
		{"a trailing slash", r + "area/reviews/s312-x.md/", std},
		{"a declared id beside the sprint", r + "area/reviews/s93-2-s312.md", "area/reviews/s312/s93-2.md"},
		{"a letter outside ASCII after the sprint", r + "area/reviews/s312-\u00e9.md", "area/reviews/s312/\u00e9.md"},
		{"a letter outside ASCII before the sprint", r + "area/reviews/\u00e9-s312.md", "area/reviews/s312/\u00e9.md"},
		{"a no-break space in the name", r + "area/reviews/s312-x\u00a0.md", "area/reviews/s312/x\u00a0.md"},
		{"a blank in the name", r + "area/reviews/s312-x y.md", "area/reviews/s312/x y.md"},
		// The destination is shown quoted, as Go quotes a string.
		{"a carriage return at the end", r + "area/reviews/s312-x.md\r", `"area/reviews/s312/x.md\r"`},
		// "!" and a reason: refused with no destination.
		{"a tab in the name", r + "area/reviews/s312-x\ty.md", "!the path holds a tab or a newline"},
		{"a newline inside", r + "area/reviews/s312-x\n.md", "!the path holds a tab or a newline"},

		{"no sprint", r + "area/reviews/x.md", ""},
		{"the sprint in the slot", r + "area/reviews/s312/x.md", ""},
		{"the sprint in another directory's name", r + "area/reviews/s312-dir/x.md", ""},
		{"no scan root", r + "area/plans/s312-x.md", ""},
		{"beside a scan root", r + "area/reviewsx/s312-x.md", ""},
		{"a scan root in other letters", r + "Area/reviews/s312-x.md", folded},
		{"out through ..", r + "area/reviews/../plans/s312-x.md", ""},
		{"outside the project", away + "/area/reviews/s312-x.md", ""},
		{"above the project", "../area/reviews/s312-x.md", ""},
		{"ignored", r + "area/reviews/ign/s312-x.md", ""},
		{"two sprints", r + "area/reviews/s311/s312-x.md", ""},
		{"two sprints in the name", r + "area/reviews/s311-s312.md", ""},
		{"the name is a slot", r + "area/reviews/s312", ""},
		{"a declared id only", r + "area/reviews/s93-2-x.md", ""},
		{"a full-width letter", r + "area/reviews/\uff53312-x.md", ""},
		{"a blank after the number, so no token", r + "area/reviews/s312 x.md", ""},
		{"no path", "", ""},
		{"only newlines", "\n\n", ""},
		{"null", nil, ""},
		{"not a string", 312, ""},
	}
	for _, x := range rows {
		a := writeArtpathTry(t, w, x.path)
		if x.want == "" {
			if a.Deny != "" || a.Context != "" {
				t.Errorf("%s (%q): refused: %s", x.name, x.path, a.Deny)
			}
			continue
		}
		said := "Write it to `" + x.want + "` instead"
		if why, none := strings.CutPrefix(x.want, "!"); none {
			said = "Where it belongs cannot be told: " + why
		}
		if !strings.Contains(a.Deny, said) {
			t.Errorf("%s (%q): want %s, got %q", x.name, x.path, x.want, a.Deny)
		}
		if !strings.Contains(a.Context, writeArtpathContext) || a.Context == writeArtpathContext || !strings.Contains(a.Context, "ai-dlc-artifact-path-guard") {
			t.Errorf("%s: the context is not under its line of origin: %q", x.name, a.Context)
		}
	}
	if a := writeArtpathWrite(w, writeArtpathCall(t, evPre, "Write", "text", nil)); a.Deny != "" {
		t.Error("a tool input that is no object is refused")
	}
}

// What is not there is no objection, and a git that cannot answer leaves the path judged.
func TestWriteArtpathWriteCannotTell(t *testing.T) {
	const bad = "area/reviews/s312-x.md"
	skill := ".claude/skills/ai-dlc/"
	rm := func(name string) func(t *testing.T, w *base.World) {
		return func(t *testing.T, w *base.World) {
			if err := os.Remove(filepath.Join(w.Root, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows := []struct {
		name   string
		change func(t *testing.T, w *base.World)
		denied bool
	}{
		{"as it is", func(*testing.T, *base.World) {}, true},
		{"no stamp", rm(".claude/.ai-dlc-version"), false},
		{"the stamp is a directory", func(t *testing.T, w *base.World) {
			rm(".claude/.ai-dlc-version")(t, w)
			os.Mkdir(w.Root+"/.claude/.ai-dlc-version", 0o755)
		}, false},
		{"the stamp in the other layout", func(t *testing.T, w *base.World) { w.Layout = base.Distribution }, true},
		{"no grammar", rm(skill + "artifact-path-grammar.md"), false},
		{"declared ids that cannot be read", func(t *testing.T, w *base.World) {
			writeArtpathPut(t, *w, skill+"artifact-paths.md", "\xff\n")
		}, true},
		{"git cannot start", func(t *testing.T, w *base.World) {
			w.Run = func(base.Cmd) base.Out { return base.Out{Err: os.ErrNotExist} }
		}, true},
		{"git fails", func(t *testing.T, w *base.World) {
			w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
		}, true},
	}
	for _, x := range rows {
		w := writeArtpathWorld(t)
		x.change(t, &w)
		if a := writeArtpathTry(t, w, bad); (a.Deny != "") != x.denied {
			t.Errorf("%s: %q", x.name, a.Deny)
		}
	}
}

func writeArtpathMarks(t *testing.T, w base.World) map[string]string {
	t.Helper()
	got := map[string]string{}
	dirs, _ := filepath.Glob(filepath.Join(w.Root, ".git/ai-dlc-artifact-path-reported/*"))
	for _, d := range dirs {
		if strings.HasPrefix(filepath.Base(d), writeArtpathWork) {
			continue
		}
		b, err := os.ReadFile(d + "/path")
		if err != nil {
			t.Errorf("a marker with no path: %v", err)
		}
		got[filepath.Base(d)] = string(b)
	}
	return got
}

func TestWriteArtpathBashOnce(t *testing.T) {
	w := writeArtpathWorld(t)
	const bad = "area/reviews/s312-x.md"
	writeArtpathPut(t, w, bad, "x")
	got := writeArtpathRun(t, w, "touch "+bad, nil)
	line := "- " + bad + " -> area/reviews/s312/x.md    remedy: mkdir -p 'area/reviews/s312' && [ ! -e 'area/reviews/s312/x.md' ] && [ ! -L 'area/reviews/s312/x.md' ] && mv -n '" + bad + "' 'area/reviews/s312/x.md'\n"
	if strings.Count(got, line) != 1 || strings.Count(got, "\n- ") != 1 {
		t.Fatalf("got %q", got)
	}
	if m := writeArtpathMarks(t, w); len(m) != 1 || m[writeArtpathKey(bad)] != bad+"\n" {
		t.Errorf("markers %q", m)
	}
	if got := writeArtpathRun(t, w, "touch "+bad, nil); got != "" {
		t.Errorf("reported twice: %s", got)
	}
	// Gone, then made again: the marker goes with the file.
	os.Remove(w.Root + "/" + bad)
	if got := writeArtpathRun(t, w, "rm "+bad, nil); got != "" || len(writeArtpathMarks(t, w)) != 0 {
		t.Errorf("a marker outlives its file: %q", got)
	}
	writeArtpathPut(t, w, bad, "x")
	if got := writeArtpathRun(t, w, "touch "+bad, nil); !strings.Contains(got, line) {
		t.Errorf("a file made again is not reported: %q", got)
	}
	left, _ := os.ReadDir(w.Root + "/.git/ai-dlc-artifact-path-reported")
	if len(left) != 1 {
		t.Errorf("working directories left behind: %v", left)
	}
}

// A misnamed file whose name holds a blank is reported, and both words of the remedy are quoted.
func TestWriteArtpathBashBlankName(t *testing.T) {
	w := writeArtpathWorld(t)
	const bad = "area/reviews/s312-x y.md"
	writeArtpathPut(t, w, bad, "x")
	got := writeArtpathRun(t, w, "touch '"+bad+"'", nil)
	line := "- " + bad + " -> area/reviews/s312/x y.md    remedy: mkdir -p 'area/reviews/s312' && [ ! -e 'area/reviews/s312/x y.md' ] && [ ! -L 'area/reviews/s312/x y.md' ] && mv -n '" + bad + "' 'area/reviews/s312/x y.md'\n"
	if strings.Count(got, line) != 1 || strings.Count(got, "\n- ") != 1 {
		t.Errorf("got %q", got)
	}
}

func TestWriteArtpathBashWhich(t *testing.T) {
	w := writeArtpathWorldToChange(t, basetest.OnlyThisTest)
	git := func(args ...string) {
		t.Helper()
		if out := base.Git(w, w.Root, args...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	names := []string{
		"area/reviews/s312-named.md", "area/log/it's s/s312-quote.md", "area/reviews/s312-\u00e9.md", "area/reviews/s312-other.md",
		"area/reviews/s312-tracked.md", "area/reviews/ign/s312-ignored.md", "area/plans/s312-plan.md", "area/reviews/s311/s312-two.md",
		"area/reviews/s93-2-id.md", "area/reviews/s312/fine.md",
	}
	for _, n := range names {
		writeArtpathPut(t, w, n, "x")
	}
	os.Symlink("nowhere", w.Root+"/area/reviews/s312-dangling.md")
	git("add", "area/reviews/s312-tracked.md")
	var said []string
	for _, n := range names {
		if n != "area/reviews/s312-other.md" {
			said = append(said, "/x/"+filepath.Base(n))
		}
	}
	got := writeArtpathRun(t, w, "make things", map[string]any{"stdout": strings.Join(said, "\n") + "\ns312-dangling.md", "stderr": ""})
	for _, n := range names[:3] {
		if !strings.Contains(got, "- "+n+" -> ") {
			t.Errorf("%s is not reported", n)
		}
	}
	if n := strings.Count(got, "\n- "); n != 3 {
		t.Errorf("%d reported: %s", n, got)
	}
	// The one left out is reported by the call that names it.
	if got := writeArtpathRun(t, w, "x", "wrote s312-\x00other.md\n"); strings.Count(got, "\n- ") != 1 || !strings.Contains(got, "s312-other.md") {
		t.Errorf("got %q", got)
	}
}

// No git before a word that could be blamed, and none at all where the check does not apply.
func TestWriteArtpathBashNoGit(t *testing.T) {
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, "area/reviews/s312-x.md", "x")
	gits, run := 0, w.Run
	w.Run = func(c base.Cmd) base.Out { gits++; return run(c) }
	for _, text := range []string{"", "ls", "cat area/reviews/s312/x.md", "ls s312", "echo xs312-x.md", "\uff53312-x.md"} {
		writeArtpathRun(t, w, text, map[string]any{"stdout": text})
		if gits != 0 {
			t.Fatalf("%q started git", text)
		}
	}
	os.Rename(w.Root+"/.claude/.ai-dlc-version", w.Root+"/.claude/kept")
	if got := writeArtpathRun(t, w, "s312-x.md", nil); got != "" || gits != 0 {
		t.Errorf("no stamp: %q, %d gits", got, gits)
	}
	os.Rename(w.Root+"/.claude/kept", w.Root+"/.claude/.ai-dlc-version")
	if got := writeArtpathRun(t, w, "s312-x.md", nil); got == "" || gits == 0 {
		t.Errorf("the control: %q, %d gits", got, gits)
	}
}

func TestWriteArtpathBashFailures(t *testing.T) {
	w := writeArtpathWorld(t)
	const a, b = "area/reviews/s312-a.md", "area/reviews/s312-b.md"
	writeArtpathPut(t, w, a, "x")
	if writeArtpathRun(t, w, a, nil) == "" {
		t.Fatal("not reported")
	}
	writeArtpathPut(t, w, b, "x")
	real := w.Run
	fail := func(word string, out base.Out) {
		w.Run = func(c base.Cmd) base.Out {
			if c.Argv[1] == word {
				return out
			}
			return real(c)
		}
	}
	// A listing with a complaint keeps the marker of a file that is there, and drops one whose file is gone.
	fail("ls-files", base.Out{Stderr: []byte("warning: could not open directory\n")})
	writeArtpathRun(t, w, b, nil)
	if len(writeArtpathMarks(t, w)) != 1 {
		t.Error("a partial listing dropped the marker of a file that is there")
	}
	os.Remove(w.Root + "/" + a)
	writeArtpathRun(t, w, b, nil)
	if len(writeArtpathMarks(t, w)) != 0 {
		t.Error("a partial listing kept the marker of a file that is gone")
	}
}

// The second file's marker cannot be written: the first is still reported, and the second leaves nothing.
type writeArtpathFull struct {
	base.FS
	part string
}

func (f writeArtpathFull) WriteFile(p string, data []byte, mode uint32) error {
	if strings.Contains(p, f.part) {
		return os.ErrPermission
	}
	return f.FS.WriteFile(p, data, mode)
}

func TestWriteArtpathBashFullDisk(t *testing.T) {
	w := writeArtpathWorld(t)
	const a, b = "area/reviews/s312-a.md", "area/reviews/s312-b.md"
	writeArtpathPut(t, w, a, "x")
	writeArtpathPut(t, w, b, "x")
	disk := w.FS
	w.FS = writeArtpathFull{disk, writeArtpathKey(b)}
	got := writeArtpathRun(t, w, a+" "+b, nil)
	if !strings.Contains(got, a) || strings.Contains(got, b) {
		t.Errorf("got %q", got)
	}
	if left, _ := os.ReadDir(w.Root + "/.git/ai-dlc-artifact-path-reported"); len(left) != 1 {
		t.Errorf("left %v", left)
	}
	w.FS = disk
	if got := writeArtpathRun(t, w, a+" "+b, nil); strings.Contains(got, a) || !strings.Contains(got, b) {
		t.Errorf("the next call: %q", got)
	}
}

// What a dead process left half made goes; a living one's stays.
func TestWriteArtpathLeftovers(t *testing.T) {
	w := writeArtpathWorld(t)
	alive := w.Alive
	w.Alive = func(pid int) (started time.Time, ok bool) {
		if pid == 77 {
			return started, true
		}
		return alive(pid)
	}
	marks := ".git/ai-dlc-artifact-path-reported/"
	writeArtpathPut(t, w, marks+".work-77-1-1/path", "x\n")
	writeArtpathPut(t, w, marks+".work-78-1-1/.path"+base.TempMark+"1", "x\n")
	writeArtpathPut(t, w, marks+"5-5/other", "a marker with no path\n")
	writeArtpathRun(t, w, "s312-x.md", nil)
	left, _ := os.ReadDir(w.Root + "/" + marks)
	if len(left) != 1 || left[0].Name() != ".work-77-1-1" {
		t.Errorf("left %v", left)
	}
}

// An inherited repository variable must not point the question elsewhere.
func TestWriteArtpathGitEnv(t *testing.T) {
	w := writeArtpathWorld(t)
	other, _ := writeTestWorld(t)
	w.Run = base.OSRunExits(w.Cwd, func() []string {
		return append(basetest.CleanEnv(), "GIT_DIR="+other.Root+"/.git", "GIT_WORK_TREE="+other.Root, "GIT_LITERAL_PATHSPECS=1",
			"GIT_REFERENCE_BACKEND=none://"+other.Root) // one git cannot open: no question here reads a ref
	}, base.NewExits())
	writeArtpathPut(t, w, "area/reviews/s312-x.md", "x")
	if got := writeArtpathRun(t, w, "s312-x.md", nil); !strings.Contains(got, "s312-x.md") {
		t.Errorf("not reported: %q", got)
	}
	if len(writeArtpathMarks(t, w)) != 1 {
		t.Error("the marker is not in the project's own repository")
	}
	if a := writeArtpathTry(t, w, "area/reviews/ign/s312-x.md"); a.Deny != "" {
		t.Error("an ignored path is refused")
	}
}

// The claim rests on this: the system refuses to rename a directory onto one that holds a file.
func TestWriteArtpathRenameRefuses(t *testing.T) {
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, "m/won/path", "first\n")
	writeArtpathPut(t, w, "m/late/path", "second\n")
	if err := w.FS.Rename("m/late", "m/won"); err == nil {
		t.Error("a filled directory was replaced")
	}
	if b, _ := os.ReadFile(w.Root + "/m/won/path"); string(b) != "first\n" {
		t.Errorf("the winner's path is %q", b)
	}
}

const (
	writeArtpathContenders = 4
	writeArtpathFiles      = 25
)

// Four processes at once, on twenty-five files each of them names: every file is reported by exactly one,
// and no marker is ever seen without its path.
func TestWriteArtpathManyProcesses(t *testing.T) {
	name := func(i int) string { return fmt.Sprintf("area/reviews/s312-%02d.md", i) }
	command := ""
	for i := 0; i < writeArtpathFiles; i++ {
		command += name(i) + "\n"
	}
	if os.Getenv("AI_DLC_ARTPATH_CONTENDER") != "" {
		w := base.RealWorld()
		ready := os.NewFile(3, "ready")
		ready.Write([]byte("r"))
		ready.Close()
		io.Copy(io.Discard, os.Stdin)
		p := writeArtpathCall(t, evPost, "Bash", map[string]any{"command": command}, nil)
		fmt.Print(writeArtpathBash(w, p).Feedback)
		return
	}
	w := writeArtpathWorld(t)
	for i := 0; i < writeArtpathFiles; i++ {
		writeArtpathPut(t, w, name(i), "x")
	}
	goR, goW, err := os.Pipe() // the contenders wait for its end
	if err != nil {
		t.Fatal(err)
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outs := make([]bytes.Buffer, writeArtpathContenders)
	ended := make(chan error, writeArtpathContenders)
	for i := range outs {
		c := exec.Command(os.Args[0], "-test.run=^TestWriteArtpathManyProcesses$")
		c.Env = append(basetest.CleanEnv(), "AI_DLC_ARTPATH_CONTENDER=1", "AI_DLC_PROJECT_ROOT="+w.Root)
		c.Dir, c.Stdin, c.Stdout, c.Stderr, c.ExtraFiles = w.Root, goR, &outs[i], os.Stderr, []*os.File{readyW}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { ended <- c.Wait() }()
	}
	goR.Close()
	readyW.Close()
	if ready, err := io.ReadAll(readyR); err != nil || len(ready) != writeArtpathContenders {
		t.Errorf("%d contenders of %d got ready (%v)", len(ready), writeArtpathContenders, err)
	}
	readyR.Close()
	goW.Close()
	for left := writeArtpathContenders; left > 0; {
		select {
		case err := <-ended:
			left--
			if err != nil {
				t.Errorf("a contender: %v", err)
			}
		default:
			writeArtpathMarks(t, w)
		}
	}
	all, winners := "", 0
	for i := range outs {
		all += outs[i].String()
		if strings.Contains(outs[i].String(), "\n- ") {
			winners++
		}
	}
	for i := 0; i < writeArtpathFiles; i++ {
		if n := strings.Count(all, "\n- "+name(i)+" -> "); n != 1 {
			t.Errorf("%s: reported %d times", name(i), n)
		}
	}
	if n := len(writeArtpathMarks(t, w)); n != writeArtpathFiles {
		t.Errorf("%d markers", n)
	}
	if left, _ := filepath.Glob(w.Root + "/.git/ai-dlc-artifact-path-reported/.*"); len(left) != 0 {
		t.Errorf("working directories left behind: %v", left)
	}
	t.Logf("%d of %d processes reported something", winners, writeArtpathContenders)
}

// The Write arm judges two readings of a target: the file the system opens, and the path as the writing tool
// folds it. Each alone refuses; the folded one never makes a refusal of the other quiet.
func TestWriteArtpathBothReadings(t *testing.T) {
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, "area/reviews/sub/keep.md", "k\n")
	if err := os.Symlink("../reviews/sub", filepath.Join(w.Root, "area/plans/into")); err != nil {
		t.Fatal(err)
	}
	r := w.Root + "/"
	for _, x := range []struct {
		why, path      string
		opened, folded string // where each reading puts the target, from the root
		want           string
	}{
		{"the system opens it under a scan root, the folded path is beside one",
			r + "area/plans/into/../s312-x.md", "area/reviews/s312-x.md", "area/plans/s312-x.md", "area/reviews/s312/x.md"},
		{"neither reading is under a scan root",
			r + "area/reviews/sub/../../plans/into/../../plans/s312-x.md", "area/plans/s312-x.md", "area/plans/s312-x.md", ""},
		{"both readings give the one file under a scan root",
			r + "area/plans/into/../../reviews/s312-x.md", "area/reviews/s312-x.md", "area/reviews/s312-x.md", "area/reviews/s312/x.md"},
		{"both readings give the one file, by a longer way",
			r + "area/plans/into/../../reviews/sub/../s312-x.md", "area/reviews/s312-x.md", "area/reviews/s312-x.md", "area/reviews/s312/x.md"},
	} {
		rels, _ := writeArtpathRels(w, x.path)
		has := func(rel string) bool {
			for _, got := range rels {
				if got == rel {
					return true
				}
			}
			return false
		}
		if !has(x.opened) || !has(x.folded) {
			t.Errorf("%s: the readings are %q, want %q and %q", x.why, rels, x.opened, x.folded)
		}
		a := writeArtpathTry(t, w, x.path)
		if x.want == "" && a.Deny != "" || x.want != "" && !strings.Contains(a.Deny, "Write it to `"+x.want+"` instead") {
			t.Errorf("%s: want %q, got %q", x.why, x.want, a.Deny)
		}
	}
	// The first row is the one that tells: without the system's reading it would pass.
	if got := writeFolded(r + "area/plans/into/../s312-x.md"); got != writeFolded(r)+"/area/plans/s312-x.md" {
		t.Errorf("the folded reading: %q", got)
	}
	// And the other way: a target only the folded reading puts under a scan root is refused too.
	away := t.TempDir()
	if err := os.Symlink(away, filepath.Join(w.Root, "area/reviews/out")); err != nil {
		t.Fatal(err)
	}
	if a := writeArtpathTry(t, w, r+"area/reviews/out/../s312-x.md"); !strings.Contains(a.Deny, "area/reviews/s312/x.md") {
		t.Errorf("only the folded reading is under a scan root: %q", a.Deny)
	}
}

// "./" names in front of a full path: the file a tool that drops them would write is judged too.
func TestWriteArtpathDotBeforeFullPath(t *testing.T) {
	w := writeArtpathWorld(t)
	for path, want := range map[string]bool{
		"./" + w.Root + "/area/reviews/s312-x.md":   true,
		"././" + w.Root + "/area/reviews/s312-x.md": true,
		"./" + w.Root + "/area/plans/s312-x.md":     false,
		"./" + w.Root + "/area/reviews/x.md":        false,
	} {
		if a := writeArtpathTry(t, w, path); (a.Deny != "") != want {
			t.Errorf("%q: refused %v, want %v", path, a.Deny != "", want)
		}
	}
}

// A target is under a scan root by the names it was asked for too, where only a link says them.
func TestWriteArtpathAskedNames(t *testing.T) {
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, "area/reviews/x.md", "x")
	writeRestore(t, w, "area/reviews", "area/REVIEWS")
	if !writeSameLetters(t, w, "area/reviews", "area/REVIEWS") {
		t.Skip("the disk tells letters apart")
	}
	os.Symlink("area/reviews", w.Root+"/alias")
	for path, denied := range map[string]bool{"alias/s312-x.md": true, "alias/new/s312-x.md": true, "alias/x.md": false, "other/s312-x.md": false} {
		if a := writeArtpathTry(t, w, path); (a.Deny != "") != denied {
			t.Errorf("%s: %q", path, a.Deny)
		}
	}
}

// An ignored name clears itself alone: another name of the same target that is not ignored is still refused.
func TestWriteArtpathIgnoredOtherName(t *testing.T) {
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, "area/reviews/ign/keep.md", "k\n")
	os.Symlink("ign", w.Root+"/area/reviews/toign")
	os.Symlink("../real", w.Root+"/area/reviews/ign/toreal")
	for path, denied := range map[string]bool{
		"area/reviews/ign/s312-x.md": false, "area/reviews/toign/s312-x.md": true, "area/reviews/ign/toreal/s312-x.md": true,
	} {
		if a := writeArtpathTry(t, w, path); (a.Deny != "") != denied {
			t.Errorf("%s: %q", path, a.Deny)
		}
	}
}
