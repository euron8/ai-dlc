package hooks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func writeProtectLogText(t *testing.T, w base.World) string {
	t.Helper()
	b, err := os.ReadFile(record.OutputPath(w, writeProtectLogName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeProtectLayer(t *testing.T, w base.World, text string) string {
	t.Helper()
	file := filepath.Join(w.Root, ".claude/skills/ai-dlc/extensions/protected-paths.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

const (
	writeProtectExec  = "mcp__context-mode__ctx_execute"
	writeProtectIndex = "mcp__context-mode__ctx_index"
	writeProtectBatch = "mcp__plugin_context-mode_context-mode__ctx_batch"
)

// The whole log over a run of calls, in both layouts: the header once and first, an entry for each refusal and
// for each allowed call with paths, none for a call with no path.
func TestWriteProtectLog(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := writeTestWorld(t, opts...)
		calls := []struct {
			tool, input string
			deny        bool
		}{
			{writeProtectExec, `{"code":"1"}`, false},
			{writeProtectIndex, `{"path":"CLAUDE.md"}`, true},
			{writeProtectIndex, `{"path":"a.md\nb.md"}`, false},
			{writeProtectBatch, `{"commands":["true",{"label":"x","command":"cat SKILL.md CLAUDE.md"}]}`, true},
			{writeProtectBatch, `{"commands":["cat .claude/z .claude/a .claude/z"]}`, false},
			{writeProtectBatch, `{"commands":["true"]}`, false},
			{writeProtectExec, `{"code":"` + writeProtectReader + `"}`, true},
		}
		for i, c := range calls {
			a := writeProtect(w, writeProtectPayload(t, c.tool, c.input))
			if (a.Deny != "") != c.deny {
				t.Errorf("%s: deny %q, want %v", c.input, a.Deny, c.deny)
			}
			first, rest, _ := strings.Cut(a.Context, "\n")
			if c.deny && (!strings.Contains(first, "ai-dlc-protect") || !strings.Contains(first, evPre) || rest == "") {
				t.Errorf("%s: the context is not under its line of origin: %q", c.input, a.Context)
			}
			if !c.deny && (a.Context != "" || a.Message != "") {
				t.Errorf("%s: an allowed call says %+v", c.input, a)
			}
			if i == 0 && writeProtectLogText(t, w) != writeProtectHeader {
				t.Errorf("after a call with no path the log is %q", writeProtectLogText(t, w))
			}
		}
		at := "## 2030-01-02T03:04:05Z -- "
		want := writeProtectHeader +
			at + writeProtectIndex + " -- PROTECTED\n- Session: s-1\n- Decision: deny\n- Protected paths detected:\n  - `CLAUDE.md`\n\n" +
			at + writeProtectIndex + " -- allowed\n- Session: s-1\n- Paths: a.md, b.md\n\n" +
			at + writeProtectBatch + " -- PROTECTED\n- Session: s-1\n- Decision: deny\n- Protected paths detected:\n" +
			"  - `CLAUDE.md`\n  - `SKILL.md`\n- Offending commands: command 2 of 2 (label \"x\")\n\n" +
			at + writeProtectBatch + " -- allowed\n- Session: s-1\n- Paths: .claude/a, .claude/z\n\n" +
			at + writeProtectExec + " -- PROTECTED\n- Session: s-1\n- Decision: deny\n- Protected paths detected:\n  - `" +
			writeProtectReader + "`\n\n"
		if got := writeProtectLogText(t, w); got != want {
			t.Errorf("the log is\n%s\nwant\n%s", got, want)
		}
	}
}

// The header goes into an absent and an empty log, never over or after what one holds, and once when several
// calls start together. It is there before a payload with no input is judged.
func TestWriteProtectHeader(t *testing.T) {
	for name, had := range map[string]string{"empty": "", "entries": "## old\n"} {
		w, _ := writeTestWorld(t)
		path := record.OutputPath(w, writeProtectLogName)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(had), 0o644); err != nil {
			t.Fatal(err)
		}
		writeProtect(w, Payload{})
		want := had
		if had == "" {
			want = writeProtectHeader
		}
		if got := writeProtectLogText(t, w); got != want {
			t.Errorf("%s: the log is %q", name, got)
		}
	}
	w, _ := writeTestWorld(t)
	// The calls are threads here and processes in use: a lock one process holds is refused to its own threads,
	// so they wait for one another on a lock of the test's.
	var held sync.Mutex
	w.Lock = func(base.LockSpec) (func(), error) { held.Lock(); return held.Unlock, nil }
	var group sync.WaitGroup
	p := writeProtectPayload(t, writeProtectIndex, `{"path":"CLAUDE.md"}`)
	for range 12 {
		group.Go(func() { writeProtect(w, p) })
	}
	group.Wait()
	got := writeProtectLogText(t, w)
	if !strings.HasPrefix(got, writeProtectHeader) || strings.Count(got, writeProtectHeader) != 1 || strings.Count(got, " -- PROTECTED\n") != 12 {
		t.Errorf("twelve calls at once leave %q", got)
	}
}

// Another call that writes the header while this one waits for the lock leaves nothing to write.
func TestWriteProtectHeaderTaken(t *testing.T) {
	w, _ := writeTestWorld(t)
	w.Lock = func(base.LockSpec) (func(), error) {
		return func() {}, os.WriteFile(record.OutputPath(w, writeProtectLogName), []byte(writeProtectHeader+"## first\n\n"), 0o644)
	}
	writeProtect(w, Payload{})
	if got := writeProtectLogText(t, w); got != writeProtectHeader+"## first\n\n" {
		t.Errorf("the log is %q", got)
	}
}

// A session name cannot break an entry's lines.
func TestWriteProtectSessionLine(t *testing.T) {
	w, _ := writeTestWorld(t)
	p := writeProtectPayload(t, writeProtectIndex, `{"path":"a"}`)
	p.SessionID = "s\n## x"
	writeProtect(w, p)
	if got := writeProtectLogText(t, w); !strings.Contains(got, "- Session: s ## x\n") {
		t.Errorf("the log is %q", got)
	}
}

// A project file that is malformed protects every path the call names, and the refusal names the file. A call
// with no path goes on, and each command of a batch counts as one. A sound file adds to the set.
func TestWriteProtectLayerFile(t *testing.T) {
	for _, text := range []string{"", "{", "[]", `{"protected_paths":"a"}`, `{"excluded_paths":[1]}`, "{\"protected_paths\":[\"notes/a.md\"]}\x00", "{\"protected_paths\":[\"notes/\xff\"]}",
		`{"protected_paths":["notes/\u0000"]}`, `{"protected_paths":["notes/\ud800"]}`, `{"x":` + strings.Repeat("[", 300) + strings.Repeat("]", 300) + `}`} {
		w, _ := writeTestWorld(t, basetest.Installed())
		file := writeProtectLayer(t, w, text)
		for tool, input := range map[string]string{
			writeProtectIndex:                                  `{"path":"README.md"}`,
			"mcp__context-mode__ctx_execute_file":              `{"path":[]}`,
			"mcp__plugin_context-mode_context-mode__ctx_index": `{"path":{"a":null}}`,
			writeProtectExec:                                   `{"file":"x-archive.md\n"}`,
			writeProtectBatch:                                  `{"commands":["cat .claude/other"]}`,
		} {
			a := writeProtect(w, writeProtectPayload(t, tool, input))
			if !strings.Contains(a.Deny, file) || !strings.Contains(a.Context, "\n") {
				t.Errorf("layer %q, %s: %+v", text, input, a)
			}
		}
		for _, input := range []string{`{"commands":["true"]}`, `{"commands":["cat notes/a.md"]}`, `{"commands":[{"label":"l","command":"cat x"}]}`} {
			if a := writeProtect(w, writeProtectPayload(t, writeProtectBatch, input)); !strings.Contains(a.Deny, file) {
				t.Errorf("layer %q, batch %s: %+v", text, input, a)
			}
		}
		if got := writeProtectLogText(t, w); strings.Contains(got, "cat ") || !strings.Contains(got, "  - `command 1 of the batch`\n") {
			t.Errorf("layer %q: the log holds a command: %q", text, got)
		}
		if got := writeProtectLogText(t, w); strings.Count(got, "- Cause: malformed layer file `"+file+"` (fail-closed)\n") != 8 ||
			strings.Contains(got, "Offending") {
			t.Errorf("layer %q: the log is %q", text, got)
		}
		for tool, input := range map[string]string{
			writeProtectIndex: `{"content":"x","path":""}`,
			writeProtectExec:  `{"code":"cat CLAUDE.md"}`,
			writeProtectBatch: `{"commands":[""]}`,
		} {
			if a := writeProtect(w, writeProtectPayload(t, tool, input)); a.Deny != "" {
				t.Errorf("layer %q, %s with no path: %q", text, input, a.Deny)
			}
		}
	}
	w, _ := writeTestWorld(t, basetest.Installed())
	writeProtectLayer(t, w, `{"protected_paths":["notes/a.md","*.pem"],"excluded_paths":["CLAUDE.md"]}`)
	for input, deny := range map[string]bool{"cat notes/a.md": true, "cat k/x.pem": true, "cat notes/b.md": false, "cat CLAUDE.md": false} {
		a := writeProtect(w, writeProtectPayload(t, writeProtectBatch, writeProtectJSON(map[string]any{"commands": []string{input}})))
		if (a.Deny != "") != deny {
			t.Errorf("%s: deny %q, want %v", input, a.Deny, deny)
		}
	}
	// A first directory with a blank in its name.
	w, _ = writeTestWorld(t, basetest.Installed())
	writeProtectLayer(t, w, `{"protected_paths":["my area/x.md"]}`)
	for input, deny := range map[string]bool{"cat 'my area/x.md'": true, "cat my area/x.md": true, "cat 'my area/y.md'": false, "cat area/x.md": false} {
		a := writeProtect(w, writeProtectPayload(t, writeProtectBatch, writeProtectJSON(map[string]any{"commands": []string{input}})))
		if (a.Deny != "") != deny {
			t.Errorf("%s: deny %q, want %v", input, a.Deny, deny)
		}
	}
}

// A log that cannot be written changes nothing of what is allowed or refused, and nothing that is not a plain file
// is opened. An entry that was not written whole is told to the operator; a call with no entry says nothing.
func TestWriteProtectLogUnwritable(t *testing.T) {
	const lost = "ai-dlc-protect: this call's entry was not written whole to the context-mode protection log: "
	breaks := map[string]struct {
		breakIt func(w *base.World, dir, log string) error
		why     string // what the message must hold after its opening words; "" for no message
	}{
		"the directory is a file": {func(_ *base.World, dir, _ string) error { return os.WriteFile(dir, nil, 0o644) }, "director"},
		"the log is a directory":  {func(_ *base.World, _, log string) error { return os.MkdirAll(log, 0o755) }, "the log is not a plain file"},
		"no lock": {func(w *base.World, _, _ string) error {
			w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("held") }
			return nil
		}, ""},
		"the entry is not appended": {func(w *base.World, _, _ string) error {
			w.FS = writeProtectNoAppend{w.FS, false}
			return nil
		}, "no append"},
		"the header is not appended": {func(w *base.World, _, _ string) error {
			w.FS = writeProtectNoAppend{w.FS, true}
			return nil
		}, ""},
	}
	for name, c := range breaks {
		w, _ := writeTestWorld(t)
		if err := c.breakIt(&w, record.OutputDir(w), record.OutputPath(w, writeProtectLogName)); err != nil {
			t.Fatal(err)
		}
		told := func(call string, a Answer) {
			t.Helper()
			if c.why == "" {
				if a.Message != "" {
					t.Errorf("%s, %s: message %q, want none", name, call, a.Message)
				}
			} else if why, ok := strings.CutPrefix(a.Message, lost); !ok || !strings.Contains(why, c.why) {
				t.Errorf("%s, %s: message %q, want %q and %q", name, call, a.Message, lost, c.why)
			}
		}
		if a := writeProtect(w, Payload{}); a.Message != "" {
			t.Errorf("%s, no entry: message %q", name, a.Message)
		}
		a := writeProtect(w, writeProtectPayload(t, writeProtectIndex, `{"path":"CLAUDE.md"}`))
		if a.Deny == "" || a.Context == "" {
			t.Errorf("%s: %+v, want a refusal with context", name, a)
		}
		told("a refused call", a)
		a = writeProtect(w, writeProtectPayload(t, writeProtectIndex, `{"path":"README.md"}`))
		if a.Deny != "" {
			t.Errorf("%s: an allowed call is refused: %q", name, a.Deny)
		}
		told("an allowed call", a)
		if name == "no lock" || name == "the header is not appended" {
			if got := writeProtectLogText(t, w); strings.Count(got, "## ") != 2 {
				t.Errorf("%s: the entries are lost: %q", name, got)
			}
		}
	}
}

// writeProtectNoAppend refuses the append of the header, or of anything but the header.
type writeProtectNoAppend struct {
	base.FS
	header bool
}

func (f writeProtectNoAppend) Append(path string, data []byte, mode uint32) error {
	if (string(data) == writeProtectHeader) == f.header {
		return errors.New("no append")
	}
	return f.FS.Append(path, data, mode)
}

// Through the frame: the row is attached, and a refusal goes out with its context.
func TestWriteProtectAttached(t *testing.T) {
	f := frameFuncOf(Row{Check: "protect", Event: evPre, Phase: 1})
	if f == nil {
		t.Fatal("the row has no function")
	}
	w, _ := writeTestWorld(t)
	if a := f(w, writeProtectPayload(t, writeProtectIndex, `{"path":"CLAUDE.md"}`)); a.Deny == "" || a.Context == "" {
		t.Errorf("the row answers %+v", a)
	}
}

// A first directory or a name that holds a blank is found word by word too, below a directory that is excluded as
// well; and a word that is a pattern stands for the names it matches where the call is made.
func TestWriteProtectWords(t *testing.T) {
	for _, r := range []struct {
		patterns, command string
		deny              bool
	}{
		{`"my area/x.md"`, "cat x/node_modules/my/stories/a.md", true},
		{`"my area/x.md","*/x.md"`, "cat x/node_modules/my/stories/a.md", true},
		{`"big area/x.md"`, "cat x/node_modules/area/stories/a.md", true},
		{`"big\tarea/x.md"`, "cat x/node_modules/area/stories/a.md", true},
		{`"big area/x.md","*/x.md"`, "cat x/node_modules/area/x.md", true},
		{`"a+b/x.md"`, "cat x/node_modules/aab/stories/a.md", true},
		{`"my notes.md","*otes.md"`, "cat x/node_modules/notes.md", true},
		{`"*otes.md"`, "cat x/node_modules/notes.md", true},
		{`"*otes.md"`, "cat 'x/node_modules/my notes.md'", true},
		{`"[ab]x/y.md"`, "cat x/node_modules/ax/stories/a.md", true},
		{`"(a b/x.md"`, "cat '(a b/x.md'", true},

		{`"my area/x.md"`, "cat x/node_modules/your/stories/a.md", false},
		{`"my area/x.md"`, "cat x/node_modules/my/other/a.md", false},
		{`"my/x.md"`, "cat x/node_modules/area/stories/a.md", false},
		{`"a+b/x.md"`, "cat x/node_modules/acb/stories/a.md", false},
		{`"my notes.md"`, "cat x/node_modules/notes.md", false},
		{`"*otes.md"`, "cat x/node_modules/votes.md", false}, // no such name here
		{`"*otes.md"`, "cat x/node_modules/notes.txt", false},
		{`"*idden.md"`, "cat x/node_modules/.hidden.md", false},
		{`"ADR-*.md"`, "cat ADR-list.txt notes.md", false},
		{`"ADR-*.md"`, "cat ADR-1.md", true},
		{`"[(a]x/y.md","my area/x.md"`, "cat x/node_modules/my/stories/a.md", true},
		{`"(a/y.md","my area/x.md"`, "cat x/node_modules/my/stories/a.md", true},
		{`".*"`, "cat .a/node_modules/x", true},
		{`"*idden.md"`, "cat ./node_modules/x", false},
		{`"my [[.a.]]b/x.md"`, "cat x/node_modules/[[.a.]]b/stories/a.md", true},
		{`"my n?tes.md","*tes.md"`, "cat x/node_modules/n?tes.md", true}, // notes.md is here, and the word is kept
		{`"*ines.md"`, "cat x/node_modules/lines.md", true},
		{`"(a{20}){60}/x.md"`, "true", true},
		{`"a{20}/x.md"`, "true", false},
		{`"[!b]x/y.md"`, "cat x/node_modules/ax/stories/a.md", true},
		{`"[!a]x/y.md"`, "cat x/node_modules/ax/stories/a.md", false},
		{`"?+x.md","*ax.md"`, "cat x/node_modules/aax.md", true}, // a name here is read as an expression too
		{`"*ax.md"`, "cat x/node_modules/aax.md", false},
		{`"[ab]x/y.md","qax foo.md"`, "cat qax/node_modules/ax/stories/a.md", true},
		{`"[ab]x/y.md"`, "cat x/node_modules/bx/stories/a.md", false},
		{`"(a b/x.md"`, "cat b/x.md", false},
		// A name that only begins like a protected one is another name.
		{`"zz/x.md"`, "cat docs/stories/a.mdx", false},
		{`"zz/x.md"`, "cat docs/stories/a.md", true},
		{`"zz/x.md"`, "cat docs/stories/a.md.", true},
		{`"zz/x.md"`, "cat docs/stories/a.md*", true},
		{`"zz/x.md"`, "cat docs/stories/a.mdx docs/stories/a.md", true},
		{`"*.js"`, "cat package.json", false},
		{`"*.js"`, "npx jest a.jsx", false},
		{`"*.js"`, "npx jest a.js", true},
		{`"*/adr/*.md"`, "cat docs/adr/1.mdx", false},
		{`"*/adr/*.md"`, "cat docs/adr/1.md", true},
		// A name with a count that no expression has is looked for as it is written, and refuses nothing else.
		{`"r{2*.md"`, "git status", false},
		{`"r{2024}/x.md"`, "git status", false},
		{`"r{2024}/x.md"`, "cat 'r{2024}/x.md'", true},
	} {
		w, _ := writeTestWorld(t, basetest.Installed())
		writeProtectLayer(t, w, `{"protected_paths":[`+r.patterns+`]}`)
		for _, name := range []string{"notes.md", "my notes.md", ".hidden.md", "a+x.md", "ax/k", "ab/k", "zz\nlines.md", "r{2024}.md", "r{2,1}.md"} {
			writeCorePut(t, w.Root, name, "k\n")
		}
		a := writeProtect(w, writeProtectPayload(t, writeProtectBatch, writeProtectJSON(map[string]any{"commands": []string{r.command}})))
		if (a.Deny != "") != r.deny {
			t.Errorf("%s, %s: deny %q, want %v", r.patterns, r.command, a.Deny, r.deny)
		}
	}
}

// A word that is a pattern, where the names cannot be listed, stands for any name.
func TestWriteProtectWordsUnlisted(t *testing.T) {
	set := record.ProtectedSet{Patterns: []string{"ADR-*.md"}}
	for _, r := range []struct {
		held map[string][]string
		want bool
	}{{nil, true}, {map[string][]string{"ADR-*.md": nil}, false}, {map[string][]string{"ADR-*.md": {"ADR-a b.md"}}, true}} {
		_, others, _ := writeProtectPatterns(set.Patterns, r.held)
		found := false
		for _, re := range others {
			found = found || re.MatchString("ADR-a b.md")
		}
		if found != r.want {
			t.Errorf("held %q: found %v, want %v", r.held, found, r.want)
		}
	}
	w, _ := writeTestWorld(t)
	writeCorePut(t, w.Root, "ADR-1.md", "k\n")
	if held := writeProtectHeld(w, set.Patterns); !slices.Equal(held["ADR-*.md"], []string{"ADR-1.md"}) {
		t.Errorf("held is %q", held)
	}
	writeProtectLayer(t, w, `{"protected_paths":["ADR-*.md"]}`)
	ask := func() string {
		return writeProtect(w, writeProtectPayload(t, writeProtectBatch, `{"commands":["cat 'ADR-a b.md'"]}`)).Deny
	}
	if deny := ask(); deny != "" {
		t.Errorf("no such name here: %q", deny)
	}
	w.FS = writeProtectNoList{w.FS}
	if ask() == "" {
		t.Error("the names could not be listed, and the command passes")
	}
}

// writeProtectNoList is a file system in which no directory can be listed.
type writeProtectNoList struct{ base.FS }

func (writeProtectNoList) ReadDir(string) ([]string, error) { return nil, fs.ErrPermission }
