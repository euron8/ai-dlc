package record

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The engine is the one of the tree the program was started from, by that tree's layout, and the root's only
// when no entry directory says which tree that is.
func TestEngineDirIsTheEntryTreesOverTheRoots(t *testing.T) {
	for _, row := range []struct {
		name          string
		marker, entry string // of the entry's tree
		engine        string // under the entry's tree
		rootOpts      []basetest.Option
		rootEngine    string // under the root, whose layout is the other one
	}{
		{"an installed entry", ".claude", "scripts/ai-dlc/go", "scripts/ai-dlc", nil, "core/scripts"},
		{"a distribution entry", "core/skills/ai-dlc", "core/scripts/go", "core/scripts", []basetest.Option{basetest.Installed()}, "scripts/ai-dlc"},
	} {
		w, c := basetest.World(t, row.rootOpts...)
		tree, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{row.marker, row.entry} {
			if err := os.MkdirAll(filepath.Join(tree, dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		c.SetEnv("AI_DLC_ENTRY_DIR", tree+"/"+row.entry)
		if got, want := EngineDir(w), tree+"/"+row.engine; got != want {
			t.Errorf("%s: %q, want %q", row.name, got, want)
		}
		c.SetEnv("AI_DLC_ENTRY_DIR", "")
		if got, want := EngineDir(w), w.Root+"/"+row.rootEngine; got != want {
			t.Errorf("%s, with none: %q, want %q", row.name, got, want)
		}
	}
}

// A NUL ends the line, as for every brief line, and bytes that are not UTF-8 are part of the path as they stand.
func TestBriefEngineCutsAtANulAndKeepsBytesThatAreNotUTF8(t *testing.T) {
	for _, row := range []struct{ name, text, want string }{
		{"a NUL", "<lead engine>: /a\x00junk\n", "/a"},
		{"bytes that are not UTF-8", "<lead engine>: /a\xff\xc3/b\n", "/a\xff\xc3/b"},
	} {
		if got, ok := BriefEngine(row.text); !ok || got != row.want {
			t.Errorf("%s: %q (named %v), want %q", row.name, got, ok, row.want)
		}
	}
}

// A line the writers quoted reads as the path itself; a quoted text they would not have written is left as it is. A
// line that opens with a slash is the path as it stands, whatever it holds.
func TestBriefEngineReadsBackOnlyWhatAWriterQuoted(t *testing.T) {
	control, bytes := "/a\x1bb/scripts/ai-dlc", "/a\xff\xc3/scripts/ai-dlc"
	for _, row := range []struct{ name, value, want string }{
		{"a control character", base.ShownName(control), control},
		{"bytes that are not UTF-8", base.ShownName(bytes), bytes},
		{"a quoted plain path", `"/a/scripts/ai-dlc"`, `"/a/scripts/ai-dlc"`},
		{"an escape ShownName does not write", `"/a\u001bb"`, `"/a\u001bb"`},
		{"a plain path with a space", "/a b/scripts/ai-dlc", "/a b/scripts/ai-dlc"},
		{"a plain path with a quote in it", "/a'b/scripts/ai-dlc", "/a'b/scripts/ai-dlc"},
		{"a shell word with a space", base.ShellWord("/a b/scripts/ai-dlc"), "/a b/scripts/ai-dlc"},
		{"a shell word with a quote", base.ShellWord("/a'b/scripts/ai-dlc"), "/a'b/scripts/ai-dlc"},
		{"a shell word with a backslash and a space", base.ShellWord(`/a \n/scripts/ai-dlc`), `/a \n/scripts/ai-dlc`},
		{"a shell word with a control character", base.ShellWord(control), control},
		{"a shell word with bytes that are not UTF-8", base.ShellWord(bytes), bytes},
		{"quotes no writer puts round that path", `'/a/scripts/ai-dlc'`, `'/a/scripts/ai-dlc'`},
		{"a quote that is not closed", `'/a b`, `'/a b`},
		{"a lone quote", `'`, `'`},
		{"an escape no writer writes", `$'/a\x1bb'`, `$'/a\x1bb'`},
		{"an escape cut short", `$'/a\03'`, `$'/a\03'`},
	} {
		if got, ok := BriefEngine("<lead engine>: " + row.value + "\n"); !ok || got != row.want {
			t.Errorf("%s: %q (named %v), want %q", row.name, got, ok, row.want)
		}
	}
}
