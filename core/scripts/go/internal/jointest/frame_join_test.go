package jointest

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// frameAttachSource is a file added to the COPY of the module before it is built, so that the built program
// has two rows with something attached: a deny on a Bash call and context on a prompt. It is never part of
// the module itself. Its init runs after every other file's of the package (its name sorts last) and first
// empties the rows of whatever the hook units attached: the join runs the frame, never a real check.
const frameAttachSource = `package hooks

import "ai-dlc/internal/base"

func init() {
	frameMu.Lock()
	frameAttached = map[frameKey]func(w base.World, p Payload) Answer{}
	frameMu.Unlock()
	Attach("foreground-budget", "PreToolUse", 1, func(w base.World, p Payload) Answer {
		return Answer{Deny: "join deny: " + p.ToolName}
	})
	Attach("pause", "UserPromptSubmit", 1, func(w base.World, p Payload) Answer {
		return Answer{Context: "join context"}
	})
}
`

// frameProject is a temporary project as the harness sees one: the hook entry file under its real name in
// the hooks directory, and (unless bare) a copy of the module where that layout keeps it.
type frameProject struct {
	t    *testing.T
	tr   *tree
	dir  string
	hook string
	home string // an empty home directory: nothing the program starts reaches the real one
}

func newFrameProject(t *testing.T, installed, bare bool) *frameProject {
	t.Helper()
	tr := newEmptyTree(t)
	dir := filepath.Join(filepath.Dir(tr.src), "project")
	goTree := filepath.Join(dir, "core", "scripts", "go")
	marker := filepath.Join(dir, "core", "skills", "ai-"+"dlc")
	if installed {
		goTree = filepath.Join(dir, "scripts", "ai-"+"dlc", "go")
		marker = filepath.Join(dir, ".claude")
	}
	hooks := filepath.Join(dir, ".claude", "hooks")
	for _, d := range []string{marker, hooks, filepath.Dir(goTree)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entry, err := os.ReadFile(filepath.Join(repoRoot(t), "core", "hooks", base.FrameHookFile))
	if err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(hooks, base.FrameHookFile)
	if err := os.WriteFile(hook, entry, 0o755); err != nil {
		t.Fatal(err)
	}
	if !bare {
		tr.copyModule()
		if err := os.WriteFile(filepath.Join(tr.src, "internal", "hooks", "zz_join_attach.go"), []byte(frameAttachSource), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tr.src, goTree); err != nil {
			t.Fatal(err)
		}
		tr.src = goTree
	}
	return &frameProject{t: t, tr: tr, dir: dir, hook: hook, home: tr.home}
}

// hookRun starts the entry file the way the harness does: the project as the working directory and in
// CLAUDE_PROJECT_DIR, the payload on standard input, the event as the one argument.
func (fp *frameProject) hookRun(stdin []byte, extraEnv []string, args ...string) ran {
	fp.t.Helper()
	cmd := exec.Command(fp.hook, args...)
	cmd.Env = append(append(fp.tr.env(true), "CLAUDE_PROJECT_DIR="+fp.dir), extraEnv...)
	cmd.Dir = fp.dir
	cmd.Stdin = bytes.NewReader(stdin)
	out, errb := newCapture(fp.t), newCapture(fp.t)
	cmd.Stdout, cmd.Stderr = out.File, errb.File
	err := cmd.Run()
	r := ran{stdout: out.String(), stderr: errb.String()}
	if ee, ok := err.(*exec.ExitError); ok {
		r.exit = ee.ExitCode()
	} else if err != nil {
		fp.t.Fatalf("%v: %v", args, err)
	}
	return r
}

func frameRecorded(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, dir := range []string{"payloads", "built"} {
		files, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "hooks", "testdata", dir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[dir+"/"+strings.TrimSuffix(filepath.Base(f), ".json")] = b
		}
	}
	if len(out) < 20 {
		t.Fatalf("read %d payload files; the recordings are missing", len(out))
	}
	return out
}

func frameEventOf(t *testing.T, payload []byte) string {
	t.Helper()
	var p struct {
		Event string `json:"hook_event_name"`
	}
	if err := json.Unmarshal(payload, &p); err != nil || p.Event == "" {
		t.Fatalf("a payload with no event: %v", err)
	}
	return p.Event
}

// frameJoinLayout drives the built program through the entry file with every payload on record.
func frameJoinLayout(t *testing.T, installed bool) {
	fp := newFrameProject(t, installed, false)
	recorded := frameRecorded(t)

	// The first SessionStart builds the program in the foreground and then answers.
	first := fp.hookRun(recorded["payloads/SessionStart-startup"], nil, "SessionStart")
	if first.exit != 0 || first.stdout != "{}\n" || fp.tr.builds() != 1 {
		t.Fatalf("the first SessionStart: %+v (builds %d)", first, fp.tr.builds())
	}

	for name, payload := range recorded {
		event := frameEventOf(t, payload)
		r := fp.hookRun(payload, nil, event)
		if r.exit != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", name, r.exit, r.stderr)
			continue
		}
		switch {
		case event == "PreCompact" || event == "PostCompact":
			if r.stdout != "" {
				t.Errorf("%s: a compaction event with nothing to say printed %q", name, r.stdout)
			}
		case name == "payloads/PreToolUse-Bash":
			var o struct {
				H struct {
					Event    string `json:"hookEventName"`
					Decision string `json:"permissionDecision"`
					Reason   string `json:"permissionDecisionReason"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || o.H.Event != "PreToolUse" || o.H.Decision != "deny" || o.H.Reason != "join deny: Bash" {
				t.Errorf("%s: the attached deny did not arrive: %q (%v)", name, r.stdout, err)
			}
		case name == "payloads/UserPromptSubmit":
			if want := `{"hookSpecificOutput":{"hookEventName":"UserPromptSubmit","additionalContext":"join context"}}` + "\n"; r.stdout != want {
				t.Errorf("%s: got %q, want %q", name, r.stdout, want)
			}
		default:
			if r.stdout != "{}\n" {
				t.Errorf("%s: nothing is attached and the program printed %q", name, r.stdout)
			}
		}
	}
	if fp.tr.builds() != 1 {
		t.Errorf("the program was built %d times for one source", fp.tr.builds())
	}

	// The payload reaches the program byte for byte, a large one included: the capture switch writes what
	// the program was given.
	big, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse", "tool_name": "Read", "tool_input": map[string]string{"file_path": "/work/project/x"},
		"tool_response": strings.Repeat("line of a large tool response \\ \" \u00e9\n", 40000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(big) < 1<<20 {
		t.Fatalf("the large payload is only %d bytes", len(big))
	}
	for name, payload := range map[string][]byte{"large": big, "recorded": recorded["payloads/PostToolUse-Bash"], "odd spacing": []byte("{ \"hook_event_name\" :\t\"PostToolUse\" }\n\n")} {
		capDir := filepath.Join(t.TempDir(), "cap")
		r := fp.hookRun(payload, []string{"AI_DLC_HOOK_CAPTURE=" + capDir}, "PostToolUse")
		files, _ := filepath.Glob(filepath.Join(capDir, "PostToolUse-*.json"))
		if r.exit != 0 || r.stdout != "{}\n" || len(files) != 1 {
			t.Errorf("%s: exit %d stdout %q, %d captured files", name, r.exit, r.stdout, len(files))
			continue
		}
		if got, _ := os.ReadFile(files[0]); !bytes.Equal(got, payload) {
			t.Errorf("%s: the program was given %d bytes that differ from the %d sent", name, len(got), len(payload))
		}
	}

	// A payload the program cannot read: the exit is by the registration's event.
	if r := fp.hookRun([]byte("not json"), nil, "PreToolUse"); r.exit != 2 || r.stdout != "" || !strings.HasPrefix(r.stderr, "ai-dlc-hook: ") {
		t.Errorf("an unreadable payload on PreToolUse: %+v", r)
	}
	if r := fp.hookRun([]byte("not json"), nil, "Stop"); r.exit != 1 || r.stdout != "" || !strings.HasPrefix(r.stderr, "ai-dlc-hook: ") {
		t.Errorf("an unreadable payload on Stop: %+v", r)
	}
}

func TestFrameJoinDistribution(t *testing.T) {
	basetest.Beside(t)
	frameJoinLayout(t, false)
}

func TestFrameJoinInstalled(t *testing.T) {
	basetest.Beside(t)
	frameJoinLayout(t, true)
}

// The entry file with no Go tree to start: a tool call is refused, any other event is not, and a start
// with no event is refused.
func TestFrameEntryFileWithoutLaunch(t *testing.T) {
	basetest.Beside(t)
	fp := newFrameProject(t, false, true)
	payload := []byte(`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`)
	for _, c := range []struct {
		name string
		args []string
		env  []string
		exit int
	}{
		{"PreToolUse", []string{"PreToolUse"}, nil, 2},
		{"Stop", []string{"Stop"}, nil, 1},
		{"SessionStart", []string{"SessionStart"}, nil, 1},
		{"PreCompact", []string{"PreCompact"}, nil, 1},
		{"no event", nil, nil, 2},
		{"no project directory, PreToolUse", []string{"PreToolUse"}, []string{"CLAUDE_PROJECT_DIR="}, 2},
		{"no project directory, Stop", []string{"Stop"}, []string{"CLAUDE_PROJECT_DIR="}, 1},
	} {
		r := fp.hookRun(payload, c.env, c.args...)
		if r.exit != c.exit || r.stdout != "" || !strings.HasPrefix(r.stderr, "ai-dlc-hook: ") || strings.Count(r.stderr, "\n") != 1 {
			t.Errorf("%s: exit %d (want %d), stdout %q, stderr %q", c.name, r.exit, c.exit, r.stdout, r.stderr)
		}
	}
	// A launch file that is there and cannot be started is the same refusal.
	goTree := filepath.Join(fp.dir, "core", "scripts", "go")
	if err := os.MkdirAll(goTree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goTree, "launch"), []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := fp.hookRun(payload, nil, "PreToolUse"); r.exit != 2 || !strings.Contains(r.stderr, "cannot be started") {
		t.Errorf("a launch file that cannot be started, PreToolUse: %+v", r)
	}
	if r := fp.hookRun(payload, nil, "Stop"); r.exit != 1 || !strings.Contains(r.stderr, "cannot be started") {
		t.Errorf("a launch file that cannot be started, Stop: %+v", r)
	}
	// The nearest quiet case: a launch file that starts is run with the event and the payload.
	echo := "#!/bin/sh\nprintf 'args=%s stdin=' \"$*\"; cat\n"
	if err := os.WriteFile(filepath.Join(goTree, "launch"), []byte(echo), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(goTree, "launch"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := fp.hookRun(payload, nil, "PreToolUse"); r.exit != 0 || r.stdout != "args=ai-dlc-hook PreToolUse stdin="+string(payload) {
		t.Errorf("a launch file that starts: %+v", r)
	}
}

// An installed project whose Go tree is gone: the refusal says what to type in a terminal outside the session. It is
// the old tree's way back when a stopped update left that one beside its place, and git's otherwise. The command is
// run as it was printed, in a project whose path holds a space and a terminal whose GIT_DIR names another project; the
// tree is in place after it, and an edited file is as it was. Typed late, the command changes nothing.
func TestFrameEntryFileSaysTheWayOut(t *testing.T) {
	basetest.Beside(t)
	payload := []byte(`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`)
	const lead = "outside the session type: "
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name     string
		outgoing bool   // the old tree is beside the place
		place    string // what stands in the place: nothing, an "edited" file and no launch file, or a dead "link"
		says     string
	}{
		{"a stopped update", true, "", "] || mv "},
		{"no old tree", false, "", " git -C "},
		{"an old tree, and an edited file in the place", true, "edited", " git -C "},
		{"an old tree, and a dead link in the place", true, "link", " git -C "},
	} {
		fp := newFrameProject(t, true, true)
		moved := filepath.Join(filepath.Dir(fp.dir), "a project")
		if err := os.Rename(fp.dir, moved); err != nil {
			t.Fatal(err)
		}
		fp.dir, fp.hook = moved, filepath.Join(moved, ".claude", "hooks", base.FrameHookFile)
		other := filepath.Join(filepath.Dir(moved), "other")
		in := func(dir string) string { return filepath.Join(dir, "scripts", "ai-"+"dlc", "go") }
		goTree := in(fp.dir)
		launch, unit := filepath.Join(goTree, "launch"), filepath.Join(goTree, "unit.go")
		sh := func(line string, env ...string) {
			t.Helper()
			cmd := exec.Command("bash", "-c", line)
			cmd.Env, cmd.Dir = append(fp.tr.env(true), env...), fp.home
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %q: %v: %s", c.name, line, err, out)
			}
		}
		for dir, word := range map[string]string{fp.dir: "started", other: "other"} {
			write(filepath.Join(in(dir), "launch"), "#!/bin/sh\necho "+word+"\n")
			write(filepath.Join(in(dir), "unit.go"), word)
			w, _ := basetest.World(t)
			basetest.EmptyAtToChange(t, w, dir, basetest.OtherChange("a project moved to a name with a space, and another one, each committed as this case wrote it"))
			sh(`cd "` + dir + `" && git add -A && git -c user.name=t -c user.email=t@example.invalid commit -q -m tree`)
		}
		// The nearest quiet case: the tree in its place is started, and nothing is said.
		if r := fp.hookRun(payload, nil, "PreToolUse"); r.exit != 0 || r.stdout != "started\n" || r.stderr != "" {
			t.Fatalf("%s: the tree in its place: %+v", c.name, r)
		}
		if err := os.Rename(goTree, goTree+".outgoing"); err != nil {
			t.Fatal(err)
		}
		if !c.outgoing {
			if err := os.RemoveAll(goTree + ".outgoing"); err != nil {
				t.Fatal(err)
			}
		}
		want := "started"
		switch c.place {
		case "edited":
			want = "mine"
			write(unit, want)
		case "link":
			if err := os.Symlink("nowhere", goTree); err != nil {
				t.Fatal(err)
			}
		}
		if r := fp.hookRun(payload, nil, "Stop"); r.exit != 1 || !strings.Contains(r.stderr, lead) || !strings.Contains(r.stderr, c.says) {
			t.Errorf("%s, Stop: %+v", c.name, r)
		}
		r := fp.hookRun(payload, nil, "PreToolUse")
		_, after, found := strings.Cut(r.stderr, lead)
		line, _, ends := strings.Cut(after, "  ")
		if r.exit != 2 || r.stdout != "" || !found || !ends || !strings.Contains(line, c.says) || strings.Count(r.stderr, "\n") != 1 {
			t.Errorf("%s, PreToolUse: %+v", c.name, r)
			continue
		}
		gitDir := "GIT_DIR=" + filepath.Join(other, ".git")
		sh(line, gitDir)
		if r := fp.hookRun(payload, nil, "PreToolUse"); r.exit != 0 || r.stdout != "started\n" {
			t.Errorf("%s: after %q: %+v", c.name, line, r)
		}
		if b, err := os.ReadFile(unit); err != nil || string(b) != want {
			t.Errorf("%s: after %q the unit file holds %q, want %q (%v)", c.name, line, b, want, err)
		}
		write(launch, "#!/bin/sh\necho newer\n")
		if err := os.MkdirAll(goTree+".outgoing", 0o755); err != nil {
			t.Fatal(err)
		}
		sh(line, gitDir)
		if r := fp.hookRun(payload, nil, "PreToolUse"); r.exit != 0 || r.stdout != "newer\n" {
			t.Errorf("%s: %q typed late: %+v", c.name, line, r)
		}
		if _, err := os.Stat(filepath.Join(goTree, "go.outgoing")); err == nil {
			t.Errorf("%s: %q typed late put the old tree inside the new one", c.name, line)
		}
	}
}
