package checks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// specJoinWire puts a stand-in behind the reader of the locked blocks: a file whose blocks are parted by a line
// of `==`.
func specJoinWire(t *testing.T) {
	t.Helper()
	locked := specJoinLocked
	t.Cleanup(func() { specJoinLocked = locked })
	specJoinLocked = func(w base.World, path string) ([]string, error) {
		b, err := w.FS.ReadFile(path)
		return strings.Split(string(b), "==\n"), err
	}
}

var specJoinWorldFiles = map[string]string{
	"spec/SPEC.md":    "- **CAP-1** one\n- **CAP-2** two\n",
	"spec/.memlog.md": "- (capability) CAP-1 LR-S1-1\n- (capability) CAP-2 LR-S1-2\n",
	"prd":             "- FR-1 (CAP-1)\n- FR-2 (CAP-2)\n",
	"story":           "---\ncapabilities: [CAP-1]\nfrs: [FR-1]\n---\n",
	"spine":           "- **Binds:** CAP-1, CAP-2\n",
	"lint":            "{\"total_findings\": 0}\n",
	"trace":           "{\"gate_status\": \"PASS\"}\n",
	"base":            "# none\n",
	"locked":          "- LR-S1-1\n==\n- LR-S1-2\n",
}

var specJoinAll = []string{"--spec", "spec", "--prd", "prd", "--story", "story", "--spine", "spine", "--spine-lint", "lint",
	"--trace-verdict", "trace", "--baseline", "base", "--locked-requirements", "locked"}

func specJoinWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, ctl := basetest.World(t, opts...)
	for name, text := range specJoinWorldFiles {
		mutatePut(t, filepath.Join(w.Cwd, name), text, 0o644)
	}
	return w, ctl
}

func TestSpecJoinVerb(t *testing.T) {
	specJoinWire(t)
	const pass = "join (1) reads 2 locked requirement(s) from locked (declared in its LOCKED_REQUIREMENTS block)\n" +
		"check spec-join: PASS (2 locked requirement(s), 2 capability(ies), 1 story(ies), 0 recorded note(s), 0 baselined)\n" +
		"  spec:          spec\n  prd:           prd\n  stories:       story\n  spine:         spine\n  spine-lint:    lint\n  trace-verdict: trace\n"
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("deep/er")}} {
		w, ctl := specJoinWorld(t, opts...)
		if res := SpecJoin(w, specJoinAll); res.Exit != 0 || res.Status != "" || ctl.Stdout() != pass || ctl.Stderr() != "" {
			t.Errorf("a set that joins: exit %d %q\n%s%s", res.Exit, res.Status, ctl.Stdout(), ctl.Stderr())
		}
	}
	w, ctl := specJoinWorld(t)
	if res := SpecJoin(w, []string{"--spec", "spec", "--prd", "prd"}); res.Exit != 0 || !strings.Contains(ctl.Stdout(), "  stories:       (none)\n  spine:         (none given)\n") ||
		!strings.Contains(ctl.Stdout(), "from spec/.memlog.md (every LR-<...>") {
		t.Errorf("the two named alone: exit %d\n%s%s", res.Exit, ctl.Stdout(), ctl.Stderr())
	}

	// The root's files answer for no path of a caller standing below it.
	w, ctl = specJoinWorld(t)
	w2, _ := basetest.World(t, basetest.In("deep"))
	for name, text := range specJoinWorldFiles {
		mutatePut(t, filepath.Join(w2.Root, name), text, 0o644)
	}
	if res := SpecJoin(w2, specJoinAll); res.Exit != 2 {
		t.Errorf("paths that are the root's: exit %d", res.Exit)
	}
	var up []string
	for i, a := range specJoinAll {
		if i%2 == 1 {
			a = "../" + a
		}
		up = append(up, a)
	}
	if res := SpecJoin(w2, up); res.Exit != 0 {
		t.Errorf("paths that climb to the root's: exit %d", res.Exit)
	}
}

func TestSpecJoinVerbRefusals(t *testing.T) {
	specJoinWire(t)
	run := func(name string, change func(w base.World), exit int, says string) {
		t.Helper()
		w, ctl := specJoinWorld(t)
		change(w)
		res := SpecJoin(w, specJoinAll)
		if res.Exit != exit || res.Status != "" || !strings.Contains(ctl.Stdout()+ctl.Stderr(), says) {
			t.Errorf("%s: exit %d %q, want %d and %q\n%s%s", name, res.Exit, res.Status, exit, says, ctl.Stdout(), ctl.Stderr())
		}
		if exit != 0 && strings.Contains(ctl.Stdout(), ": PASS (") {
			t.Errorf("%s: printed a pass", name)
		}
		if _, one := specJoinWorldFiles[strings.TrimSuffix(name, " missing")]; one && strings.Count(ctl.Stderr(), "\n") != 1 {
			t.Errorf("%s: more was judged after the refusal\n%s", name, ctl.Stderr())
		}
	}
	put := func(name, text string) func(w base.World) {
		return func(w base.World) { mutatePut(t, filepath.Join(w.Cwd, name), text, 0o644) }
	}
	// What each file is when it holds nothing.
	empty := map[string]struct {
		exit int
		says string
	}{
		"spec/SPEC.md": {2, "EXAMINED NOTHING"}, "spec/.memlog.md": {2, "EXAMINED NOTHING"}, "prd": {2, "EXAMINED NOTHING"},
		"story": {1, "no 'capabilities:' frontmatter field"}, "spine": {2, "EXAMINED NOTHING"}, "lint": {2, "total_findings"},
		"trace": {2, "gate_status"}, "base": {0, "PASS"}, "locked": {2, "EXAMINED NOTHING"},
	}
	for name := range specJoinWorldFiles {
		path := func(w base.World) string { return filepath.Join(w.Cwd, name) }
		run(name+" missing", func(w base.World) { os.Remove(path(w)) }, 2, "check spec-join: DISARMED — ")
		run(name+" a directory", func(w base.World) { os.Remove(path(w)); os.Mkdir(path(w), 0o755) }, 2, "DISARMED — ")
		run(name+" empty", put(name, ""), empty[name].exit, empty[name].says)
		if os.Getuid() != 0 {
			run(name+" unreadable", func(w base.World) { os.Chmod(path(w), 0) }, 2, "could not be read")
		}
		if name != "spec/.memlog.md" {
			run(name+" not UTF-8", put(name, specJoinWorldFiles[name]+"\xff\n"), 2, "not UTF-8 text")
			run(name+" with a NUL", put(name, specJoinWorldFiles[name]+"\x00\n"), 2, "NUL byte")
		}
	}
	run("a spec that is a file", func(w base.World) {
		os.RemoveAll(filepath.Join(w.Cwd, "spec"))
		mutatePut(t, filepath.Join(w.Cwd, "spec"), "x", 0o644)
	}, 2, "--spec must name the spec folder")

	// One finding of each join, through the verb.
	run("a requirement with no capability", put("spec/.memlog.md", "- (capability) CAP-1 LR-S1-1\n- (note) LR-S1-2\n"), 1, "FAIL: LR-S1-2 appears")
	run("a capability with no requirement", put("prd", "- FR-1 CAP-1\n"), 1, "FAIL: CAP-2 is defined in SPEC.md but no functional requirement in prd")
	run("a story's unknown capability", put("story", "capabilities: [CAP-9]\n"), 1, "FAIL: story cites 'CAP-9' and spec/SPEC.md defines")
	run("a capability with no decision", put("spine", "- **Binds:** CAP-1\n"), 1, "FAIL: CAP-2 is defined in SPEC.md but no architecture decision in spine")
	run("a high lint finding", put("lint", "{\"total_findings\": 1, \"severity\": \"high\"}"), 1, "FAIL: lint_spine.py reported 1 high")
	run("a failed trace", put("trace", "{\"gate_status\": \"FAIL\"}"), 1, "FAIL: the traceability gate")
	run("a baseline entry that is fixed", put("base", "fr:CAP-2\n"), 1, "FAIL: baseline entry 'fr:CAP-2' in base did NOT reproduce")
	run("a finding the baseline holds", func(w base.World) {
		put("base", "fr:CAP-2\n")(w)
		put("prd", "- FR-1 CAP-1\n")(w)
	}, 0, "1 baselined)")
	run("a finding, then a file that is missing", func(w base.World) {
		put("prd", "- FR-1 CAP-1\n")(w)
		os.Remove(filepath.Join(w.Cwd, "trace"))
	}, 2, "FAIL: CAP-2 is defined")
	run("requirements of another sprint", put("locked", "- LR-S7-1\n"), 2, "EXAMINED NOTHING — all 1")
}

func TestSpecJoinVerbArguments(t *testing.T) {
	specJoinWire(t)
	for _, args := range [][]string{nil, {"-h"}, {"--help"}, {"--spec"}, {"--spec", "spec"}, {"--prd", "prd"}, {"--spec", "spec", "--prd"},
		{"--spec", "", "--prd", "prd"}, {"--spec", "spec", "--prd", ""}, {"--spec", "spec", "--prd", "prd", "--nope"},
		{"--spec", "spec", "--prd", "prd", "more"}, {"--spec", "spec", "--prd", "prd", "--story"}, {"--spec", "spec", "--prd", "prd", "--story", ""},
		{"--spec", "spec", "--prd", "prd", "--locked-requirements", ""}, {"--spec", "spec", "--prd", "prd", "--baseline", ""}} {
		w, ctl := specJoinWorld(t)
		if res := SpecJoin(w, args); res.Exit != 2 || ctl.Stderr() == "" || ctl.Stdout() != "" {
			t.Errorf("%q: exit %d\n%s%s", args, res.Exit, ctl.Stdout(), ctl.Stderr())
		}
	}
	for flag, says := range map[string]string{"--locked-requirements": "falls back to scanning the memlog", "--spine": "name the file, or drop the flag"} {
		w, ctl := specJoinWorld(t)
		if SpecJoin(w, []string{"--spec", "spec", "--prd", "prd", flag, ""}); !strings.Contains(ctl.Stderr(), says) {
			t.Errorf("%s with an empty value: %q", flag, ctl.Stderr())
		}
	}
}

func TestSpecJoinLockedReader(t *testing.T) {
	// The locked file through the reader of the blocks itself.
	locked := specJoinLocked
	specJoinWire(t)
	specJoinLocked = locked
	for _, r := range []struct {
		name, text string
		exit       int
		says       string
	}{
		{"two blocks, two closer spellings", "x\n" + anchorOpen + "- LR-S1-1\n" + anchorShut + "mid LR-S1-9\n<!-- LOCKED_REQUIREMENTS_BEGIN -->\n- LR-S1-2\n<!-- END S1 LOCKED requirements -->\n", 0, "reads 2 locked requirement(s) from locked"},
		{"an opener with no closer", anchorOpen + "- LR-S1-1\n- LR-S1-2\n", 2, "could not extract LOCKED_REQUIREMENTS blocks from locked: 1 LOCKED_REQUIREMENTS opener(s) with no recognised closer"},
		{"a line that cannot be told from an opener", "<!-- LOCKED_REQUIREMENTS\u00e9 -->\n- LR-S1-1\n- LR-S1-2\n" + anchorShut, 2, "could not extract LOCKED_REQUIREMENTS blocks from locked"},
		{"no block", "- LR-S1-1\n- LR-S1-2\n", 2, "EXAMINED NOTHING"},
	} {
		w, ctl := specJoinWorld(t)
		mutatePut(t, filepath.Join(w.Cwd, "locked"), r.text, 0o644)
		if res := SpecJoin(w, specJoinAll); res.Exit != r.exit || !strings.Contains(ctl.Stdout()+ctl.Stderr(), r.says) {
			t.Errorf("%s: exit %d\n%s%s", r.name, res.Exit, ctl.Stdout(), ctl.Stderr())
		}
	}
	specJoinLocked = func(base.World, string) ([]string, error) { return nil, errors.New("an opener with no closer") }
	w, ctl := specJoinWorld(t)
	if res := SpecJoin(w, specJoinAll); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "could not extract LOCKED_REQUIREMENTS blocks from locked: an opener with no closer") {
		t.Errorf("blocks that do not list: exit %d\n%s", res.Exit, ctl.Stderr())
	}
}

// The memlog as the verb reads it: the file's own lines, tags and bytes.
func TestSpecJoinMemlog(t *testing.T) {
	specJoinWire(t)
	const one = "- (capability) CAP-1 LR-S1-1\n"
	const owed = "FAIL: LR-S1-2 appears in the memlog"
	for _, c := range []struct {
		name, text string
		exit       int
		says       string
	}{
		{"an author's entry, starred and set in", one + " \t*\t(capability by bmad-spec) CAP-2 LR-S1-2\n", 0, "PASS"},
		{"the plural, with no blank before the tag", one + "-(capabilities) CAP-2 LR-S1-2\n", 0, "PASS"},
		{"behind a frontmatter", "---\ntitle: x\n---\n" + one + "- (capability) CAP-2 LR-S1-2\n", 0, "PASS"},
		{"no line end at the end", one + "- (capability) CAP-2 LR-S1-2", 0, "PASS"},
		{"lines that end in a carriage return", "- (capability) CAP-1 LR-S1-1\r\n- (capability) CAP-2 LR-S1-2\r\n", 0, "PASS"},
		{"a disposition", one + "- (disposition by pm) LR-S1-2 NO-CAPABILITY it only reads the others\n", 0, "1 recorded note(s)"},
		{"another type that opens alike", one + "- (capability-review) CAP-2 LR-S1-2\n", 1, owed},
		{"another case", one + "- (Capability) CAP-2 LR-S1-2\n", 1, owed},
		{"a tag that does not close", one + "- (capability CAP-2 LR-S1-2\n", 1, owed},
		{"a tag with no bullet", one + "(capability) CAP-2 LR-S1-2\n", 1, owed},
		{"a tag that does not open the line", one + "x - (capability) CAP-2 LR-S1-2\n", 1, owed},
		{"a blank outside ASCII before the tag", one + "-\u00a0(capability) CAP-2 LR-S1-2\n", 1, owed},
		{"a blank outside ASCII inside the tag", one + "- (capability\u00a0by x) CAP-2 LR-S1-2\n", 1, owed},
		{"an entry that is not UTF-8", one + "- (capability) CAP-2 LR-S1-2 \xff\n", 1, owed},
		{"an entry that holds a NUL", one + "- (capability) CAP-2 \x00LR-S1-2\n", 1, owed},
		{"an entry wrapped onto a second line", one + "- (capability) CAP-2\n  LR-S1-2\n", 1, owed},
		{"no capability entry", "- (note) CAP-1 LR-S1-1\n- (event) CAP-2 LR-S1-2\n", 2, "contains no '(capability)' entries"},
	} {
		w, ctl := specJoinWorld(t)
		mutatePut(t, filepath.Join(w.Cwd, "spec/.memlog.md"), c.text, 0o644)
		if res := SpecJoin(w, specJoinAll); res.Exit != c.exit || !strings.Contains(ctl.Stdout()+ctl.Stderr(), c.says) {
			t.Errorf("%s: exit %d, want %d and %q\n%s%s", c.name, res.Exit, c.exit, c.says, ctl.Stdout(), ctl.Stderr())
		}
	}
}
