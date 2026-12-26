package checks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

const manifestRows = "| Gate type | Required checks |\n|---|---|\n| universal | 1, 2 |\n| story | 5 |\n"

func manifestAnchorLine(id string) string { return "<!-- CHECK_LOADED: " + id + " -->\n" }

func manifestTable(rows string) string {
	return "<!-- GATE_MANIFEST" + " v1 -->\n" + rows + "<!-- GATE_MANIFEST" + "_END -->\n"
}

func manifestGate(rows string, ids ...string) string {
	s := "# Gate Validation\n\n## Table (checks that load)\n\n" + manifestTable(rows) + "\n## Checks\n\n"
	for _, id := range ids {
		s += "### " + id + ". Title\n" + manifestAnchorLine(id) + "text of " + id + "\n\n"
	}
	return s
}

func manifestLayer(keys, body string) string { return "---\n" + keys + "\n---\n" + body }

const manifestHooks = "hooks: steps/gate-validation.md"

// manifestRun runs the verb on a project of the given files, named from the skill directory.
func manifestRun(t *testing.T, files map[string]string, opts ...basetest.Option) (base.Result, base.World) {
	t.Helper()
	w, _ := basetest.World(t, opts...)
	skill := w.Root + "/core/skills/ai-dlc/"
	if w.Layout == base.Installed {
		skill = w.Root + "/.claude/skills/ai-dlc/"
	}
	for name, text := range files {
		checksPut(t, skill+name, text)
	}
	return base.Call(w, checks.ManifestVerb), w
}

func manifestRules(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

const manifestStep = "steps/gate-validation.md"

func TestManifestResolves(t *testing.T) {
	basetest.Beside(t)
	good := manifestGate(manifestRows, "1", "2", "5")
	marker := func(types string) string { return "\n<!-- GATE_TYPES:" + types + "-->\n" }
	// One group per rule: the offender and the nearest text that is none.
	for _, c := range []struct {
		label  string
		files  map[string]string
		rules  string // of the findings, in order; "" is a pass
		key    string
		value  string
		source string
	}{
		{"a table and its anchors", map[string]string{manifestStep: good}, "", "missing", "", "core"},
		{"an id with no anchor", map[string]string{manifestStep: manifestGate(manifestRows, "1", "2")}, "manifest-missing", "missing", "5", "core"},
		{"an anchor not alone on its line", map[string]string{manifestStep: strings.Replace(good, "ED: 5 -->", "ED: 5 --> ", 1)}, "manifest-missing", "missing", "5", "core"},
		{"an anchor with another space in its id", map[string]string{manifestStep: strings.Replace(good, "ED: 5 -->", "ED: 5\u00a0 -->", 1)}, "manifest-missing", "missing", "5", "core"},
		{"an anchor with no claim", map[string]string{manifestStep: manifestGate(manifestRows, "1", "2", "5", "6")}, "manifest-orphan", "orphan", "6", "core"},
		{"both", map[string]string{manifestStep: manifestGate(manifestRows, "1", "2", "6")}, "manifest-missing manifest-orphan", "orphan", "6", "core"},
		{"carriage returns", map[string]string{manifestStep: strings.ReplaceAll(good, "\n", "\r\n")}, "", "orphan", "", "core"},

		{"text and an id outside ASCII", map[string]string{manifestStep: strings.ReplaceAll(manifestGate("| universal | 1, Z |\n", "1", "Z"), "Z", "\u00e9\ufffd"),
			"extensions/a.md": manifestLayer(manifestHooks, "\u00e9\n"), "overrides/a.md": manifestLayer("shadows: steps/retro.md", "\ufffd\n")}, "", "missing", "", "core"},
		{"an extension, declared", map[string]string{manifestStep: good,
			"extensions/checks/a.md": manifestLayer(manifestHooks+"\ngate_types: [story]", "## 40. T\n"+manifestAnchorLine("40"))}, "", "gate_types", "40->story", "core"},
		{"a NUL in the gate file and in an override", map[string]string{manifestStep: good + "\x00\n",
			"overrides/a.md": manifestLayer("shadows: steps/retro.md", "\x00\n")}, "", "missing", "", "core"},
		{"a NUL in an anchor's id", map[string]string{manifestStep: strings.Replace(good, "ED: 5 -->", "ED: 5\x00 -->", 1)}, "manifest-missing manifest-orphan", "missing", "5", "core"},
		{"an extension, declared in quotes", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: \"story, universal\"", manifestAnchorLine("40"))}, "", "gate_types", "40->story|universal", "core"},
		{"an extension, declared by a marker", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, manifestAnchorLine("40")+marker(" story "))}, "", "gate_types", "40->story", "core"},
		{"an extension, not declared", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, "## 40. T\n"+manifestAnchorLine("40"))}, "manifest-orphan", "orphan", "40", "core"},
		{"a marker that names no type", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: story", manifestAnchorLine("40")+marker(" ")+manifestAnchorLine("41"))}, "manifest-orphan", "orphan", "40", "core"},
		{"a marker for another check", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, manifestAnchorLine("40")+marker("story")+manifestAnchorLine("41"))}, "manifest-orphan", "orphan", "41", "core"},
		{"an id the table names, anchored in an extension", map[string]string{manifestStep: manifestGate(manifestRows, "1", "2"),
			"extensions/a.md": manifestLayer(manifestHooks, manifestAnchorLine("5"))}, "", "missing", "", "core"},
		{"the same, in the layer's README", map[string]string{manifestStep: manifestGate(manifestRows, "1", "2"),
			"extensions/README.md": manifestLayer(manifestHooks, manifestAnchorLine("5"))}, "manifest-missing", "missing", "5", "core"},

		{"GM1: a heading alone", map[string]string{manifestStep: good,
			"extensions/checks/a.md": manifestLayer(manifestHooks, "### Check 19b — T\n")}, "GM1", "unloadable", "19b", "core"},
		{"GM1: a heading set off by a no-break space", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, "###\u00a040. x\n### Check 41\u3000. x\n")}, "GM1 GM1", "unloadable", "40\n41", "core"},
		{"GM1: the same, anchored and declared", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: story", "###\u00a040. x\n"+manifestAnchorLine("40"))}, "", "unloadable", "", "core"},
		{"GM1: beside a carriage return", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, "a\r## H7. T\n## \r8. T\n")}, "GM1 GM1", "unloadable", "8\nH7", "core"},
		{"GM1: a heading core anchors", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks, "### Check 5 — more\n")}, "", "unloadable", "", "core"},
		{"GM1: an entry that hooks another file", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer("hooks: steps/retro.md", "### 19b. T\n")}, "", "unloadable", "", "core"},

		{"GM2: the wrong hook", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer("hooks: steps/retro.md\ngate_types: story", manifestAnchorLine("40"))}, "GM2", "gate_types_refused", "extensions/a.md", "core"},
		{"GM2: the wrong hook, by a marker", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer("hooks: steps/retro.md", manifestAnchorLine("40")+marker("story"))}, "GM2", "gate_types", "", "core"},
		{"GM2: no anchor", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: story", "text\n")}, "GM2", "gate_types", "", "core"},
		{"GM2: a type with no row", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: retro", manifestAnchorLine("40"))}, "GM2 manifest-orphan", "orphan", "40", "core"},
		{"GM2: one type of two with no row", map[string]string{manifestStep: good,
			"extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: story, Story", manifestAnchorLine("40"))}, "GM2", "gate_types", "40->story", "core"},

		{"an override that carries the table", map[string]string{manifestStep: good,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md#Table (checks that load)", manifestTable("| universal | 1, 2, 5, 34 |\n")+manifestAnchorLine("34"))},
			"", "manifest_source", "overrides/a.md", "overrides/a.md"},
		{"an override's table is the one judged", map[string]string{manifestStep: good,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md", manifestTable("| universal | 1, 2, 5, 34 |\n"))},
			"manifest-missing", "missing", "34", "overrides/a.md"},
		{"an override of another section", map[string]string{manifestStep: good,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md#5. Title", "text\n")}, "", "missing", "", "core"},
		{"an override of words an earlier heading holds", map[string]string{manifestStep: good,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md#gate", "text\n")}, "", "missing", "", "core"},
		{"an override of another file", map[string]string{manifestStep: good,
			"overrides/a.md": manifestLayer("shadows: steps/retro.md", manifestTable("| universal | 9 |\n"))}, "", "missing", "", "core"},
	} {
		r, _ := manifestRun(t, c.files)
		want := 0
		if c.rules != "" {
			want = 1
		}
		if r.Exit != want || manifestRules(r) != c.rules {
			t.Errorf("%s: exit %d, %q; want %q\n%s%s", c.label, r.Exit, manifestRules(r), c.rules, r.Printed, r.PrintedErr)
		}
		if r.Values[c.key] != c.value || r.Values["manifest_source"] != c.source {
			t.Errorf("%s: %s is %q, want %q; source %q", c.label, c.key, r.Values[c.key], c.value, r.Values["manifest_source"])
		}
		if out := string(r.Printed); !strings.Contains(out, "manifest source: "+c.source+"\n") || !strings.Contains(out, "anchor sources: core(") ||
			strings.Contains(out, "PASS") != (want == 0) || len(r.PrintedErr) != 0 {
			t.Errorf("%s: printed\n%s%s", c.label, out, r.PrintedErr)
		}
	}
}

// No verdict: exit 2, nothing on Stdout, no finding, and what is wrong on Stderr.
func TestManifestCannotRun(t *testing.T) {
	good := manifestGate(manifestRows, "1", "2", "5")
	table := manifestTable(manifestRows)
	over := func(shadows, body string) map[string]string {
		return map[string]string{manifestStep: good, "overrides/a.md": manifestLayer("shadows: "+shadows, body)}
	}
	two := over("steps/gate-validation.md", table)
	two["overrides/b.md"] = manifestLayer("shadows: steps/gate-validation.md#5. Title", table)
	for label, c := range map[string]struct {
		files map[string]string
		says  string
	}{
		"no gate file":                  {nil, "no gate-validation.md found"},
		"an empty gate file":            {map[string]string{manifestStep: ""}, "no '<!-- CHECK_LOADED"},
		"no anchors":                    {map[string]string{manifestStep: manifestGate(manifestRows)}, "no '<!-- CHECK_LOADED"},
		"no region":                     {map[string]string{manifestStep: strings.Replace(good, "_END", "", 1)}, "region in"},
		"no rows":                       {map[string]string{manifestStep: manifestGate("", "1")}, "holds no row"},
		"no universal row":              {map[string]string{manifestStep: manifestGate("| story | 1 |\n", "1")}, "no 'universal' row"},
		"ids of other bytes, no UTF-8":  {map[string]string{manifestStep: strings.Replace(manifestGate("| universal | 1, A\xe2\x80 |\n", "1", "5"), "ED: 5 ", "ED: A\xff\xff ", 1)}, "is not a UTF-8 text file"},
		"an extension that is no UTF-8": {map[string]string{manifestStep: good, "extensions/a.md": manifestLayer(manifestHooks, "\xff\n")}, "extensions/a.md cannot be read: it is not a UTF-8 text file"},
		"an extension that holds a NUL": {map[string]string{manifestStep: good, "extensions/a.md": manifestLayer(manifestHooks+"\ngate_types: story", "## 40. T\n"+manifestAnchorLine("40")+"\x00\n")}, "extensions/a.md cannot be read: it holds a NUL byte"},
		"an override that is no UTF-8":  {over("steps/retro.md", "\xff\n"), "overrides/a.md cannot be read: it is not a UTF-8 text file"},
		"two overrides with a table":    {two, "overrides/a.md, overrides/b.md"},
		"a whole-file shadow, bare":     {over("steps/gate-validation.md", "text\n"), "carries no"},
		"a section shadow, bare":        {over("steps/gate-validation.md#Table (checks that load)", "text\n"), "carries no"},
		"the same in other case":        {over("steps/gate-validation.md### TABLE  (Checks that\u00a0load)", "text\n"), "carries no"},
		"the same with a Kelvin sign":   {over("steps/gate-validation.md#Table (chec\u212as that load)", "text\n"), "cannot be told"},
		"the same by its first words":   {over("steps/gate-validation.md#Table", "text\n"), "carries no"},
		"the same as a second section":  {over("steps/gate-validation.md#5. Title, #Table (checks that load)", "text\n"), "carries no"},
		"the same after another file":   {over("steps/retro.md#A, steps/gate-validation.md#Table", "text\n"), "carries no"},
		"the same in quotes":            {over("\"steps/gate-validation.md#Table\"", "text\n"), "carries no"},
		"a table after another file":    {over("steps/retro.md#A, steps/gate-validation.md#Table", table), "does not open with"},
		"a table, shadowed in quotes":   {over("'steps/gate-validation.md'", table), "does not open with"},
	} {
		r, _ := manifestRun(t, c.files)
		if r.Exit != 2 || len(r.Printed) != 0 || r.Findings != nil || r.Values != nil || !strings.Contains(string(r.PrintedErr), c.says) {
			t.Errorf("%s: exit %d, want 2 and %q\n%s%s", label, r.Exit, c.says, r.Printed, r.PrintedErr)
		}
	}
}

// An enforcement map that holds a NUL gives no verdict on what it carries; the same map without one does.
func TestManifestMapZero(t *testing.T) {
	gate, m := manifestGate(manifestCarryRows, "1", "2", "5", "6", "7"), "checks:\n  - id: \"5\"\n"
	for text, ok := range map[string]bool{m: true, m + "# x\n": true, m + "# x\x00\n": false} {
		w, _ := manifestCarryWorld(t, gate, text, "")
		if _, err := checks.ManifestCarry(w, "", manifestTableRows); (err == nil) != ok || !ok && !strings.Contains(err.Error(), "U+0000") {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestManifestUnreadable(t *testing.T) {
	good := manifestGate(manifestRows, "1", "2", "5")
	entry := manifestLayer(manifestHooks, "text\n")
	for _, name := range []string{manifestStep, "extensions/a.md", "extensions/checks", "overrides/a.md", "overrides"} {
		_, w := manifestRun(t, map[string]string{manifestStep: good, "extensions/a.md": entry, "extensions/checks/b.md": entry, "overrides/a.md": entry})
		if r := base.Call(w, checks.ManifestVerb); r.Exit != 0 {
			t.Fatalf("%s: exit %d before\n%s", name, r.Exit, r.PrintedErr)
		}
		p := w.Root + "/core/skills/ai-dlc/" + name
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		r := base.Call(w, checks.ManifestVerb)
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if os.Getuid() != 0 && (r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "cannot be read") && !strings.Contains(string(r.PrintedErr), "cannot read")) {
			t.Errorf("%s unreadable: exit %d\n%s%s", name, r.Exit, r.Printed, r.PrintedErr)
		}
	}
	// A link that leads nowhere is an entry that cannot be read; one that leads to a directory is no entry.
	_, w := manifestRun(t, map[string]string{manifestStep: good, "extensions/a.md": entry})
	link := w.Root + "/core/skills/ai-dlc/extensions/z.md"
	for to, want := range map[string]int{"nowhere.md": 2, w.Root: 0, "a.md": 0} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		if r := base.Call(w, checks.ManifestVerb); r.Exit != want {
			t.Errorf("a link to %s: exit %d, want %d\n%s", to, r.Exit, want, r.PrintedErr)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManifestWhichFile(t *testing.T) {
	good, bad := manifestGate(manifestRows, "1", "2", "5"), manifestGate(manifestRows, "1", "2")
	for dir, opts := range map[string][]basetest.Option{"core": nil, ".claude": {basetest.Installed()}} {
		r, w := manifestRun(t, map[string]string{manifestStep: bad}, append(opts, basetest.In("sub"))...)
		if want := w.Root + "/" + dir + "/skills/ai-dlc/" + manifestStep; r.Exit != 1 || r.Findings[0].Path != want {
			t.Errorf("%s: exit %d, %+v; want a finding in %s", dir, r.Exit, r.Findings, want)
		}
		// A file named by the caller is taken from where the caller stands, with the layers beside it.
		checksPut(t, w.Cwd+"/skills/ai-dlc/"+manifestStep, good)
		checksPut(t, w.Cwd+"/skills/ai-dlc/extensions/a.md", manifestLayer(manifestHooks, "## 40. T\n"))
		if r := base.Call(w, checks.ManifestVerb, "skills/ai-dlc/"+manifestStep); r.Exit != 1 || manifestRules(r) != "GM1" || r.Values["layers"] != "resolved" {
			t.Errorf("%s, a named file: exit %d\n%s%s", dir, r.Exit, r.Printed, r.PrintedErr)
		}
		// Anywhere else it is judged alone, and the report says so.
		checksPut(t, w.Cwd+"/xskills/ai-dlc/"+manifestStep, good)
		if r := base.Call(w, checks.ManifestVerb, "xskills/ai-dlc/"+manifestStep); r.Exit != 0 || r.Values["layers"] != "not-resolved" ||
			!strings.HasPrefix(string(r.Printed), "layers: NOT RESOLVED") {
			t.Errorf("%s, a file elsewhere: exit %d\n%s%s", dir, r.Exit, r.Printed, r.PrintedErr)
		}
		for _, args := range [][]string{{"nowhere.md"}, {w.Cwd}, {"a", "b"}} {
			if r := base.Call(w, checks.ManifestVerb, args...); r.Exit != 2 || len(r.PrintedErr) == 0 {
				t.Errorf("%s, %q: exit %d", dir, args, r.Exit)
			}
		}
	}
}

// The gate file of the tree this is built in resolves.
func TestManifestRealFile(t *testing.T) {
	repo := adjudRepo(t)
	w, _ := basetest.World(t)
	r := base.Call(w, checks.ManifestVerb, filepath.Join(repo, "core/skills/ai-dlc", manifestStep))
	if r.Exit != 0 || r.Values["layers"] != "resolved" || strings.Count(r.Values["rows"], "\n") < 4 {
		t.Errorf("exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

// An override that names a heading with letters outside ASCII: the same bytes claim the section, letters that
// differ in case leave it untold, and another heading is another section.
func TestManifestShadowLetters(t *testing.T) {
	const pass, bare, untold = "", "carries no", "cannot be told"
	for _, c := range []struct{ heading, section, says string }{
		{"Table", "TABLE", bare},
		{"Table", "Tables", pass},
		{"Écran — Table", "Écran — Table", bare},
		{"Écran — Table", "Écran — TABLE", bare},
		{"Écran — Table", "écran — table", untold},
		{"Écran — Table", "écran", untold},
		{"Écran — Table", "Écran – Table", pass},
		{"Écran — Table", "Été — Liste", pass},
		{"Table", "Été — Liste", pass},
		{"A → B", "A ✓ B", untold},
		{"Tests", "Te\u017fts", untold},
		{"λόγος", "λόγοσ", untold},
		{"Straße", "STRASSE", untold},
		{"\u1fb3", "\u03b1\u03b9", untold},
		{"\u1f88", "\u1f00\u03b9", untold},
		{"\ufb13", "\u0574\u0576", untold},
	} {
		gate := strings.Replace(manifestGate(manifestRows, "1", "2", "5"), "Table (checks that load)", c.heading, 1)
		r, _ := manifestRun(t, map[string]string{manifestStep: gate,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md#"+c.section, "text\n")})
		said := string(r.PrintedErr)
		if c.says == pass {
			if r.Exit != 0 || r.Values["manifest_source"] != "core" {
				t.Errorf("%q for %q: exit %d\n%s", c.section, c.heading, r.Exit, said)
			}
			continue
		}
		if r.Exit != 2 || !strings.Contains(said, c.says) || !strings.Contains(said, "overrides/a.md") ||
			c.says == untold && (!strings.Contains(said, c.section) || !strings.Contains(said, "'"+c.heading+"'")) {
			t.Errorf("%q for %q: exit %d, want 2 and %q\n%s", c.section, c.heading, r.Exit, c.says, said)
		}
	}
}

// A heading before the manifest's is found first. One that holds the section only when letters outside ASCII are
// not told apart leaves it untold which heading is meant.
func TestManifestShadowEarlier(t *testing.T) {
	const pass, bare, untold = "", "carries no", "cannot be told"
	for _, c := range []struct{ earlier, section, says string }{
		{"Notes", "Écran", bare},
		{"Écrans", "Écran", pass},
		{"écrans", "Écran", untold},
		{"écrans", "écran", pass},
		{"écrans", "Écran — Table", bare},
		{"Tab\u017f", "tabs", untold},
	} {
		gate := strings.Replace(manifestGate(manifestRows, "1", "2", "5"), "## Table (checks that load)",
			"## "+c.earlier+"\n\ntext\n\n## Écran — Table, tabs", 1)
		r, _ := manifestRun(t, map[string]string{manifestStep: gate,
			"overrides/a.md": manifestLayer("shadows: steps/gate-validation.md#"+c.section, "text\n")})
		if said := string(r.PrintedErr); c.says == pass && (r.Exit != 0 || r.Values["manifest_source"] != "core") ||
			c.says != pass && (r.Exit != 2 || !strings.Contains(said, c.says)) {
			t.Errorf("%q after %q: exit %d, want %q\n%s", c.section, c.earlier, r.Exit, c.says, said)
		}
	}
}
