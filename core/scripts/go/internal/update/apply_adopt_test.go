package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	adoptTable = "<!-- GATE_MANIFEST" + " v1 -->\n| Gate type | Required checks |\n|---|---|\n| universal | 1 |\n| story | 2 |\n<!-- GATE_MANIFEST" + "_END -->\n"
	adoptGate  = "# Gate Validation\n\n## Table\n\n" + adoptTable + "\n## Checks\n\n### 1. A\n<!-- CHECK_LOADED: 1 -->\n\n### 2. B\n<!-- CHECK_LOADED: 2 -->\n"
	adoptHead  = "---\nid: my\nkind: check\nhooks: steps/gate-validation.md\n---\n"
)

// adoptWorld is a project with the gate file and the files given, named from the skill directory.
func adoptWorld(t *testing.T, files map[string]string) (base.World, *basetest.Control, string) {
	t.Helper()
	w, c := basetest.World(t, basetest.Installed())
	skill := w.Root + "/.claude/skills/ai-dlc/"
	all := map[string]string{applyAdoptStep: adoptGate}
	for n, text := range files {
		all[n] = text
	}
	for n, text := range all {
		if err := os.MkdirAll(filepath.Dir(skill+n), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(skill+n, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return w, c, skill
}

// TestApplyAdopt runs the verb on one project a row. A file that want does not name must stay as it was.
func TestApplyAdopt(t *testing.T) {
	basetest.Beside(t)
	x, y := "extensions/x.md", "extensions/sub/y.md"
	mine := adoptHead + "### 40. Mine\ntext\n"
	yours := adoptHead + "### 41. Yours\n"
	with := func(types, id, title string) string {
		return strings.Replace(adoptHead, "validation.md\n", "validation.md\ngate_types: ["+types+"]\n", 1) + "### " + id + ". " + title + "\n<!-- CHECK_LOADED: " + id + " -->\n"
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		args  string
		exit  int
		holds string
		want  map[string]string
	}{
		{"no extensions", nil, "", 0, "nothing to adopt", nil},
		{"no extensions and an answer for one", nil, "--entry x --gate-types story", 2, "no extensions", nil},
		{"owed", map[string]string{x: mine}, "", 1, "WORKLIST\tadopt-checks\textensions/x.md\tdefines 40 as a check that no gate loads. Choose the gates it runs at, from its own text, among: universal story. Then run `scripts/ai-dlc/go/ai-dlc-update apply adopt-checks --entry extensions/x.md --gate-types '<list>' --write`\n", nil},
		{"a name with a tab", map[string]string{"extensions/a\tb.md": mine}, "", 1, "WORKLIST\tadopt-checks\t\"extensions/a\\tb.md\"\t", nil},
		{"an answer and no --write", map[string]string{x: mine}, "--gate-types story", 1, "--gate-types story --write", nil},
		{"--write and no answer", map[string]string{x: mine}, "--write", 2, "No gate type is taken by default", nil},
		{"one extension, one answer for all", map[string]string{x: mine}, "--gate-types story --write", 0, "RESOLVED\tadopt-checks\textensions/x.md\t",
			map[string]string{x: with("story", "40", "Mine") + "text\n"}},
		{"two types", map[string]string{x: mine}, "--gate-types story,universal,story --write", 0, "", map[string]string{x: with("story, universal", "40", "Mine") + "text\n"}},
		{"one answer over two", map[string]string{x: mine, y: yours}, "--gate-types story --write", 2, "one --gate-types for 2 extensions", nil},
		{"an answer each", map[string]string{x: mine, y: yours}, "--entry extensions/x.md --gate-types story --entry y.md --gate-types universal --write", 0, "",
			map[string]string{x: with("story", "40", "Mine") + "text\n", y: with("universal", "41", "Yours")}},
		{"an answer for one of two", map[string]string{x: mine, y: yours}, "--entry x.md --gate-types story --write", 1, "WORKLIST\tadopt-checks\textensions/sub/y.md",
			map[string]string{x: with("story", "40", "Mine") + "text\n"}},
		{"a name two files have", map[string]string{x: mine, "extensions/sub/x.md": yours}, "--entry x.md --gate-types story --write", 2, "names 2 extensions", nil},
		{"the whole path of one of them", map[string]string{x: mine, "extensions/sub/x.md": adoptHead}, "--entry .claude/skills/ai-dlc/extensions/x.md --gate-types story --write", 0, "",
			map[string]string{x: with("story", "40", "Mine") + "text\n"}},
		{"a name no file has", map[string]string{x: mine}, "--entry z.md --gate-types story --write", 2, "no extension of this project", nil},
		{"one extension answered twice", map[string]string{x: mine}, "--entry x.md --gate-types story --entry extensions/x.md --gate-types story --write", 2, "twice", nil},
		{"a type with no row", map[string]string{x: mine}, "--gate-types story,planning --write", 2, "no row for planning; its gate types are: universal story", nil},
		{"a list with no type", map[string]string{x: mine}, "--gate-types , --write", 2, "names no gate type", nil},
		{"--entry with no types", map[string]string{x: mine}, "--entry x.md --write", 2, "must be followed", nil},
		{"--gate-types with no list", map[string]string{x: mine}, "--write --gate-types", 2, "needs a list", nil},
		{"--apply", map[string]string{x: mine}, "--gate-types story --apply", 2, "not an argument", nil},

		{"adopted already", map[string]string{x: with("story", "40", "Mine")}, "--gate-types story --write", 0, "nothing to adopt", nil},
		{"a check core loads", map[string]string{x: adoptHead + "### 1. More\n"}, "", 0, "nothing to adopt", nil},
		{"another file's extension", map[string]string{x: strings.Replace(mine, "steps/gate-validation", "team-roles/lead", 1)}, "", 0, "nothing to adopt", nil},
		{"anchors and no types", map[string]string{x: adoptHead + "### 40. M\n<!-- CHECK_LOADED: 40 -->\n"}, "", 1, "WORKLIST\tadopt-checks-gate-types\t", nil},
		{"types and no anchor", map[string]string{x: strings.Replace(mine, "hooks:", "gate_types: [story]\nhooks:", 1)}, "", 1, "Run `scripts/ai-dlc/go/ai-dlc-update apply adopt-checks --entry extensions/x.md --gate-types story --write", nil},
		{"the same types", map[string]string{x: strings.Replace(mine, "hooks:", "gate_types: [story]\nhooks:", 1)}, "--gate-types story --write", 0, "",
			map[string]string{x: strings.Replace(strings.Replace(mine, "hooks:", "gate_types: [story]\nhooks:", 1), "Mine\n", "Mine\n<!-- CHECK_LOADED: 40 -->\n", 1)}},
		{"other types", map[string]string{x: strings.Replace(mine, "hooks:", "gate_types: [story]\nhooks:", 1)}, "--gate-types universal --write", 2, "says its gate types itself: story", nil},
		{"its own type has no row", map[string]string{x: strings.Replace(mine, "hooks:", "gate_types: [planning]\nhooks:", 1)}, "", 1, "DECISION\tadopt-checks-decide\textensions/x.md\tit is not written: a gate type it names has no row", nil},

		{"another kind", map[string]string{x: strings.Replace(mine, "kind: check", "kind: step-domain", 1)}, "--gate-types story --write", 1, "DECISION\tadopt-checks-decide\textensions/x.md\tit defines 40 as a check that no gate loads, and its kind: is step-domain", nil},
		{"no kind", map[string]string{x: strings.Replace(mine, "kind: check\n", "", 1)}, "", 1, "its kind: is none", nil},
		{"a kind with a tab", map[string]string{x: strings.Replace(mine, "kind: check", "kind: a\tb", 1)}, "", 1, `its kind: is "a\tb"`, nil},
		{"no frontmatter", map[string]string{x: "\ufeff" + mine}, "", 1, "not in a frontmatter", nil},
		{"the gate file by another spelling", map[string]string{x: strings.Replace(mine, "steps/", "steps//", 1)}, "", 1, "does not name the gate file alone", nil},
		{"the gate file named second", map[string]string{x: strings.Replace(mine, "steps/", "SKILL.md, steps/", 1)}, "", 1, "does not name the gate file alone", nil},
		{"a quoted name", map[string]string{x: strings.Replace(mine, "steps/gate-validation.md", `"steps/gate-validation.md"`, 1)}, "--gate-types story --write", 1, "it is not written: ", nil},
		{"one number twice", map[string]string{x: mine + "### 40. Again\n"}, "", 1, "40 stands in two headings", nil},
		{"a heading in the frontmatter", map[string]string{x: strings.Replace(mine, "hooks:", "### 42. A\nhooks:", 1)}, "", 1, "stands in the frontmatter", nil},
		{"a heading after a form feed", map[string]string{x: adoptHead + "a\f### 40. M\n"}, "", 1, "line of its own", nil},
		{"a heading over a bare return", map[string]string{x: adoptHead + "### 40\r. M\n"}, "", 1, "line of its own", nil},
		{"an empty gate_types:", map[string]string{x: strings.Replace(mine, "hooks:", "gate_types:\nhooks:", 1)}, "", 1, "empty or not in the frontmatter", nil},
		{"gate_types: below the frontmatter", map[string]string{x: mine + "gate_types: [story]\n"}, "", 1, "empty or not in the frontmatter", nil},
		{"a file no check reads", map[string]string{"extensions/README.md": mine}, "--gate-types story --write", 1, "no gate would load 40 even with its anchor", nil},

		{"line ends of two bytes, and none at the end", map[string]string{x: strings.TrimSuffix(strings.ReplaceAll(adoptHead+"### 40. M\n", "\n", "\r\n"), "\r\n")}, "--gate-types story --write", 0, "",
			map[string]string{x: strings.TrimSuffix(strings.ReplaceAll(with("story", "40", "M"), "\n", "\r\n"), "\r\n")}},
		{"a wide space after the marks", map[string]string{x: adoptHead + "###\u300040. M\n"}, "--gate-types story --write", 0, "",
			map[string]string{x: strings.Replace(with("story", "40", "M"), "### ", "###\u3000", 1)}},
		{"not UTF-8", map[string]string{x: mine + "\xff"}, "", 2, "not a UTF-8 text file", nil},
		{"another file's extension, not UTF-8", map[string]string{x: "---\nhooks: SKILL.md\n---\n\xff"}, "", 2, "not a UTF-8 text file", nil},
		{"a NUL", map[string]string{x: mine + "\x00"}, "", 2, "NUL", nil},

		{"an override in the gate file's place", map[string]string{x: mine, "overrides/steps__gate-validation.md": "---\nshadows: steps/gate-validation.md\n---\n" + strings.Replace(adoptGate, "| story |", "| close |", 1)},
			"--gate-types story --write", 2, "its gate types are: universal close", nil},
		{"and its anchors count, not core's", map[string]string{x: adoptHead + "### 2. More\n", "overrides/steps__gate-validation.md": "---\nshadows: steps/gate-validation.md\n---\n" + strings.Replace(adoptGate, "LOADED: 2", "LOADED: 3", 1)},
			"", 1, "defines 2 as a check", nil},
		{"one that does not say what it replaces", map[string]string{x: mine, "overrides/steps__gate-validation.md": "---\nid: o\n---\n" + adoptGate}, "", 2, "which gate manifest the lead reads cannot be told", nil},
		{"a check an override loads", map[string]string{x: mine, "overrides/o.md": "---\nshadows: steps/gate-validation.md#40\n---\n### 40. M\n<!-- CHECK_LOADED: 40 -->\n"}, "", 0, "nothing to adopt", nil},
		{"a gate file with no manifest", map[string]string{x: mine, applyAdoptStep: "# G\n"}, "", 2, "the gate manifest cannot be read", nil},
	} {
		w, ctl, skill := adoptWorld(t, c.files)
		r := applyAdopt(w, strings.Fields(c.args))
		text := ctl.Stdout() + ctl.Stderr()
		if r.Exit != c.exit || !strings.Contains(text, c.holds) {
			t.Errorf("%s: exit %d, want %d with %q:\n%s", c.name, r.Exit, c.exit, c.holds, text)
		}
		for n, was := range c.files {
			want, ok := c.want[n]
			if !ok {
				want = was
			}
			if got, _ := os.ReadFile(skill + n); string(got) != want {
				t.Errorf("%s: %s holds\n%q, want\n%q", c.name, n, got, want)
			}
		}
		if c.want != nil && c.exit == 0 {
			if r := applyAdopt(w, nil); r.Exit != 0 {
				t.Errorf("%s: a second run says exit %d\n%s", c.name, r.Exit, ctl.Stdout())
			}
		}
	}
}

func TestApplyAdoptFiles(t *testing.T) {
	basetest.Beside(t)
	x := "extensions/x.md"
	mine := adoptHead + "### 40. Mine\n"
	out := t.TempDir()
	write := []string{"--gate-types", "story", "--write"}
	for _, c := range []struct {
		name  string
		make  func(skill string) error
		args  []string
		exit  int
		holds string
	}{
		{"the mode is kept", func(s string) error { return os.Chmod(s+x, 0o755) }, write, 0, "RESOLVED"},
		{"a file its owner may not write", func(s string) error { return os.Chmod(s+x, 0o444) }, write, 2, "may not write"},
		{"a file that may not be read", func(s string) error { return os.Chmod(s+x, 0) }, nil, 2, "x.md cannot be read"},
		{"a directory that may not be listed", func(s string) error { return os.Mkdir(s+"extensions/d", 0) }, nil, 2, "extensions/d cannot be read"},
		{"a link to nothing", func(s string) error { return os.Symlink("nowhere", s+"extensions/l.md") }, nil, 2, "l.md cannot be read"},
		{"a directory named as a file", func(s string) error { return os.Mkdir(s+"extensions/d.md", 0o755) }, write, 0, "RESOLVED"},
		{"a link to a directory", func(s string) error { return os.Symlink("..", s+"extensions/l") }, nil, 1, "DECISION\tadopt-checks-decide\textensions/l\t"},
		{"a link out of the project", func(s string) error {
			if err := os.Rename(s+x, out+"/x.md"); err != nil {
				return err
			}
			return os.Symlink(out+"/x.md", s+x)
		}, write, 2, "leads out of the project"},
		{"an override that may not be read", func(s string) error {
			if err := os.Mkdir(s+"overrides", 0o755); err != nil {
				return err
			}
			return os.WriteFile(s+"overrides/o.md", []byte("x"), 0)
		}, nil, 2, "o.md cannot be read"},
	} {
		w, ctl, skill := adoptWorld(t, map[string]string{x: mine})
		if err := c.make(skill); err != nil {
			t.Fatal(err)
		}
		before, _ := os.Stat(skill + x)
		if os.Getuid() == 0 && strings.Contains(c.name, "may not") {
			continue
		}
		r := applyAdopt(w, c.args)
		if text := ctl.Stdout() + ctl.Stderr(); r.Exit != c.exit || !strings.Contains(text, c.holds) {
			t.Errorf("%s: exit %d, want %d with %q:\n%s", c.name, r.Exit, c.exit, c.holds, text)
		}
		if after, err := os.Stat(skill + x); err != nil || after.Mode() != before.Mode() {
			t.Errorf("%s: the mode is not kept: %v, %v", c.name, after, err)
		}
		if got, err := os.ReadFile(skill + x); err == nil && c.exit != 0 && string(got) != mine {
			t.Errorf("%s: it was written", c.name)
		}
	}
}
