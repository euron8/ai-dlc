package hooks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

// printedType types the one command of a verb that a text prints between backticks, as it is printed.
func printedType(t *testing.T, w base.World, text, verb string) base.Result {
	t.Helper()
	at := strings.Index(text, "`"+round.WaitCommand(verb))
	if at < 0 {
		t.Fatalf("no command of %q in %q", verb, text)
	}
	line, _, _ := strings.Cut(text[at+1:], "`")
	return base.Call(w, verb, base.FieldsBlank(strings.TrimPrefix(line, round.WaitCommand(verb)))...)
}

// The commands of the path hook's texts: the scan roots are printed, and the remedy moves the file to its place.
func TestWriteArtpathPrintedCommands(t *testing.T) {
	w := writePlaceWorld(t)
	a := writeArtpathWrite(w, writeArtpathCall(t, evPre, "Write", map[string]any{"file_path": "docs/reviews/s312-x.md", "content": ""}, nil))
	if res := printedType(t, w, a.Context, base.PathsArtifactVerb); res.Exit != 0 || !strings.Contains(string(res.Printed), "docs/reviews docs/log") {
		t.Errorf("the scan roots: %+v", res)
	}
	const from, to = "docs/reviews/it's new/s312-x.md", "docs/reviews/s312/it's new/x.md"
	writeArtpathPut(t, w, from, "kept\n")
	_, remedy, ok := strings.Cut(writeArtpathRun(t, w, "touch s312-x.md", nil), "    remedy: ")
	remedy, _, _ = strings.Cut(remedy, "\n")
	if !ok {
		t.Fatal("no remedy")
	}
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", remedy}}); out.Err != nil || out.Exit != 0 {
		t.Errorf("%s: %+v", remedy, out)
	}
	if b, err := w.FS.ReadFile(w.Root + "/" + to); string(b) != "kept\n" {
		t.Errorf("not at its place: %q %v", b, err)
	}
	if _, err := w.FS.Lstat(w.Root + "/" + from); !base.NothingThere(err) {
		t.Errorf("still at its old place: %v", err)
	}
}

// Printed for one place, the second command moves nothing and fails, and so does one onto a link that leads nowhere.
func TestWriteArtpathCommandsOnePlace(t *testing.T) {
	w := writePlaceWorld(t)
	run := func(from, to string) int {
		t.Helper()
		_, remedy, _ := strings.Cut(writeArtpathLine(from, writeArtpathPlace{Dest: to}), "    remedy: ")
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", remedy}})
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		return out.Exit
	}
	holds := func(at, want string) {
		t.Helper()
		if b, err := w.FS.ReadFile(w.Root + "/" + at); string(b) != want {
			t.Errorf("%s holds %q (%v), want %q", at, b, err, want)
		}
	}
	const one, two, place = "docs/reviews/s312-\u00e9.md", "docs/reviews/\u00c9-s312.md", "docs/reviews/s312/\u00e9.md"
	writeArtpathPut(t, w, one, "first")
	writeArtpathPut(t, w, two, "second")
	if first, second := run(one, place), run(two, place); first != 0 || second == 0 {
		t.Errorf("exits %d and %d", first, second)
	}
	holds(place, "first")
	holds(two, "second")
	const link = "docs/reviews/s312/l.md"
	if err := os.Symlink("nowhere", w.Root+"/"+link); err != nil {
		t.Fatal(err)
	}
	if exit := run(two, link); exit == 0 {
		t.Error("onto a link that leads nowhere: exit 0")
	}
	holds(two, "second")
	if st, err := w.FS.Lstat(w.Root + "/" + link); err != nil || !st.IsLink {
		t.Errorf("the link is gone: %+v %v", st, err)
	}
}

// The render command of each note cures what the note says, once the settings are what the note asks for.
func TestAgentDispatchPrintedRender(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	const settings, def = ".claude/settings.json", ".claude/agents/dev.md"
	for _, c := range []struct {
		name, note string
		files      map[string]string
		mend       bool                    // the settings are to be mended first
		spoil      func(path string) error // done to the settings file, nil for nothing
	}{
		{"stale", "Re-render: ", map[string]string{def: agentTestDef("sonnet", "low", "dev")}, false, nil},
		{"none there", "Render it: ", map[string]string{def: "-"}, false, nil},
		{"none owed", "a render writes no definition for this role", map[string]string{settings: strings.Replace(agentTestSettings, `"dev":{"model":"sonnet",`, `"dev":{`, 1)}, true, nil},
		{"no settings", "a render writes no definition for this role", map[string]string{settings: "-"}, true, nil},
		{"settings no render takes", "mend that file first, then render: ", map[string]string{settings: agentTestSettings + "{}", def: agentTestDef("sonnet", "low", "dev")}, true, nil},
		{"settings nobody may read", "permission denied): mend that file first, then render: ", nil, true, func(path string) error { return os.Chmod(path, 0) }},
		{"settings that are a directory", "what the settings pin is not known), so it was NOT selected, and nothing binds this role's effort. No definition can be rendered from .claude/settings.json as it stands (it is no plain file): mend that file first, then render: ", nil, true, func(path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Mkdir(path, 0o755)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := agentTestOwn(t, shared)
			agentTestPlant(t, w.Root, agentTestTree(), c.files)
			at := w.Root + "/" + settings
			if c.spoil != nil {
				if err := c.spoil(at); err != nil {
					t.Fatal(err)
				}
				if _, err := os.ReadFile(at); err == nil {
					t.Skip("this user reads every file")
				}
			}
			// A line that only the guard writes is taken out, so each call is corrected and its notes are said.
			call := agentTestCase{in: agentTestWith(agentTestCall("dev", agentTestDL), "model", "haiku", "prompt", "base-contract-current: x\n\nRead .claude/team-roles/dev.md first."+agentTestDL, "subagent_type", "x-escalated")}
			_, second := agentTestRun(w, call.payload(t, w.Root))
			if !strings.Contains(second.Context, c.note) {
				t.Fatalf("said %q, want %q", second.Context, c.note)
			}
			if c.mend {
				if err := os.RemoveAll(at); err != nil {
					t.Fatal(err)
				}
				agentTestPlant(t, w.Root, map[string]string{settings: agentTestSettings})
			}
			// Exit 1 is the render's answer in every case: the settings give adversary an effort that is no effort, which it says after
			// writing the rest.
			if res := printedType(t, w, second.Context, state.SyncAgentsVerb); res.Exit != 1 || !strings.Contains(string(res.PrintedErr), "adversary(loud)") {
				t.Errorf("the render: %+v %s", res, res.PrintedErr)
			}
			if _, second = agentTestRun(w, call.payload(t, w.Root)); strings.Contains(second.Context, "NOTE") || !strings.Contains(second.Context, "model=sonnet, effort=high") {
				t.Errorf("after the render: %q", second.Context)
			}
		})
	}
}
