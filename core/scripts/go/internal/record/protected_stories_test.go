package record_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	protectedSchema = ".claude/schemas/sprint-status.json"
	protectedOwn    = ".claude/skills/ai-dlc/extensions/protected-paths.json"
)

// protectedProject is an installed project that lies in a directory named work, with a schema of the given text;
// "" is no schema.
func protectedProject(t *testing.T, schema string) (w base.World, said *strings.Builder) {
	t.Helper()
	w, _ = basetest.World(t, basetest.Installed())
	w.Root = filepath.Join(w.Root, "work/proj")
	said = &strings.Builder{}
	w.Stderr = said
	if err := os.MkdirAll(w.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	if schema != "" {
		protectedPut(t, filepath.Join(w.Root, protectedSchema), schema)
	}
	return w, said
}

func protectedPlace(dir string) string {
	return `{"story_file":{"stories_dir":` + strconv.Quote(dir) + `,"stories_dir_sprint_placeholder":"{sprint}"}}`
}

// The stories are protected where the schema declares them, by every spelling of the path, and the files beside them
// are not.
func TestProtectedStoriesPlace(t *testing.T) {
	for _, c := range []struct {
		dir     string
		yes, no []string
	}{
		{"_bmad-output/planning-artifacts/s{sprint}/stories",
			[]string{"_bmad-output/planning-artifacts/s3/stories/a.md"}, []string{"_bmad-output/planning-artifacts/s3/a.md"}},
		{"work/items/s{sprint}",
			[]string{"work//items/s3/a.md", "work/items/.//./s3/a.md", "work/./items/s3/a.md", "work/items/s[34]/a.md",
				"work/items/s1[0-9]/*.md", "work/items/*/a.md", "work/items/?3/a.md", "work/items/[s]3/a.md", "work/items/s3/\u00e9\u00a0\t.md",
				"work/items/s3/a.md", "./work/items/s03/a.md", "ROOT/work/items/s12/a.md", "/else/wt/work/items/s3/a.md",
				"ROOT/.claude/worktrees/w/work/items/s3/a.md", "work/items/s*/a.md", "work/items/s?/*.md",
				"x/stories/a.md",                                     // a directory named stories stays protected
				"work/items/s\u00a03/a.md",                           // a byte outside ASCII is not told from a digit
				"items/s3/a.md", "work/*/s3/a.md", "*/items/s3/a.md", // as `s3/stories/a.md` and `*/stories/a.md` are
				"homework/items/s3/a.md", "x/items/s3/a.md", // the stricter side of the star in front
				"SKILL.md", "ROOT/SKILL.md", "ROOT/CLAUDE.md", "ROOT/notes/a.md"}, // the project lies under a directory named work
			[]string{"work/items/readme.md", "work/items/s\t3/a.md", "work/items//src/a.md", "work/*/a.md", "s3/a.md", "work/*/readme.md", "work/items/s3/a.txt", "work/items/src/a.md", "work/s3/a.md", "ROOT/work/a.md",
				"ROOT/other/SKILL.md", "work/items/s3/a-archive.md"}},
		// A known root inside the place: a path under it is cut there before it is judged.
		{"work/docs/s{sprint}", []string{"work/docs/s3/a.md", "ROOT/work/docs/s3/a.md"}, []string{"work/docs/a.md", "docs/a.md"}},
		{"s{sprint}/docs", []string{"s3/docs/a.md", "docs/a.md"}, []string{"s3/a.md"}},
		// A place that says little is matched from the project root on, and takes no path in the middle.
		{"{sprint}", []string{"3/a.md", "ROOT/3/a.md"}, []string{"v2/a.md", "docs/2024/a.md", "src/3/main.go", "docs/3/README.md", "src/*/a.md"}},
		{"stories-{sprint}", []string{"stories-3/a.md", "./stories-3/a.md"}, []string{"docs/stories-3/a.md", "my-stories-3/a.md"}},
		{"{sprint}/s{sprint}", []string{"3/s3/a.md"}, []string{"docs/3/s3/a.md", "v3/s3/a.md", "s3/a.md"}},
		{"work/{sprint}/s{sprint}", []string{"work/3/s3/a.md"}, []string{"docs/3/s3/a.md", "3/s3/a.md"}},
		// With a fixed name beside it, a common one too, it is that name's directory only.
		{"docs/s{sprint}", []string{"docs/s3/README.md"}, []string{"docs/README.md", "docs/setup/README.md", "src/s3/README.md", "docs/x3/README.md"}},
		{"src/{sprint}", []string{"src/3/README.md"}, []string{"src/3/main.go", "src/a/README.md", "lib/3/README.md", "docs/2024/a.md"}},
		{"work/{sprint}", []string{"work/3/a.md", "work/*/a.md"}, []string{"*/*/README.md", "packages/*/*/README.md", "x/*/3/a.md", "work/a.md", "work/x/a.md", "docs/3/a.md"}},
		{"s{sprint}", []string{"s3/a.md", "ROOT/s3/a.md"}, []string{"src/a.md", "a.md", "src/*/a.md", "*/x/a.md", "docs/s3/README.md", "docs3/README.md", "x/docs3/a.md"}},
		{"\u00e9t\u00e9/s{sprint}", []string{"\u00e9t\u00e9/s3/a.md"}, []string{"ete/s3/a.md", "\u00e9t\u00e9/a.md"}},
		{"a\u00a0b/s{sprint}", []string{"a\u00a0b/s3/a.md"}, []string{"a b/s3/a.md"}},
		{"it/{sprint}", []string{"it/3/a.md"}, []string{"it/x/a.md"}},
		{"my work/s{sprint}", []string{"my work/s3/a.md", `my\ work/s3/a.md`}, []string{"work/s3/a.md", "my work/a.md"}},
		{"w[ab]*?/s{sprint}", []string{"w[ab]*?/s3/a.md", `w\[ab\]\*\?/s3/a.md`, "w[ab]xy/s3/a.md"}, []string{"wa/s3/a.md", "waxy/s3/a.md"}},
		// A character that a shell takes only behind a backslash: the command holds both.
		{"a(b)/s{sprint}", []string{`a\(b\)/s3/a.md`}, []string{`a\(b\)/a.md`, `a\(c\)/s3/a.md`}},
		{`w\k/s{sprint}`, []string{`w\k/s3/a.md`, `w\\k/s3/a.md`}, []string{"wk/s3/a.md"}},
	} {
		w, said := protectedProject(t, protectedPlace(c.dir))
		protectedPut(t, filepath.Join(w.Root, protectedOwn), `{"protected_paths":["notes/*.md"]}`)
		set := record.ProtectedLoad(w)
		if set.BadFile != "" || said.String() != "" {
			t.Errorf("%s: malformed %q, said %q", c.dir, set.BadFile, said)
		}
		for want, paths := range map[bool][]string{true: c.yes, false: c.no} {
			for _, p := range paths {
				p = strings.Replace(p, "ROOT", w.Root, 1)
				if got := set.Protected(p); got != want {
					t.Errorf("%s: %s protected %v, patterns %q", c.dir, p, got, append(set.Patterns[len(set.Patterns)-2:], set.Rooted...))
				}
				if want && !set.WholeRead(p) {
					t.Errorf("%s: a Read of %s is not whole", c.dir, p)
				}
			}
		}
	}
}

// A place matched from the root is matched so in a worktree inside the project too, for a Read.
func TestProtectedStoriesWorktreeRead(t *testing.T) {
	w, _ := protectedProject(t, protectedPlace("s{sprint}"))
	set := record.ProtectedLoad(w)
	if !set.WholeRead(".claude/worktrees/w/s3/a.md") || set.WholeRead(".claude/worktrees/w/docs/a.md") {
		t.Errorf("from the root %q", set.Rooted)
	}
}

// A project's own list that names `stories/x.md` cuts every path at stories, and the declared place is cut there too.
func TestProtectedStoriesOwnRoot(t *testing.T) {
	for _, dir := range []string{"work/s{sprint}/stories", "_bmad-output/planning-artifacts/s{sprint}/stories"} {
		w, _ := protectedProject(t, protectedPlace(dir))
		protectedPut(t, filepath.Join(w.Root, protectedOwn), `{"protected_paths":["stories/x.md"]}`)
		set, dir := record.ProtectedLoad(w), strings.Replace(dir, "{sprint}", "3", 1)
		if !set.Protected(dir+"/a.md") || !set.WholeRead(dir+"/a.md") || set.Protected(dir+"/a.txt") || set.Protected("work/s3/a.md") {
			t.Errorf("%s: patterns %q, from the root %q", dir, set.Patterns, set.Rooted)
		}
	}
}

// What a schema that gives no place answers: every path is protected only when a schema that is there cannot be read
// as one JSON text; a value that makes no pattern is told in one line; any other leaves the core list and says nothing.
func TestProtectedStoriesNoPlace(t *testing.T) {
	none, _ := protectedProject(t, "")
	core := record.ProtectedLoad(none)
	const slot = `"stories_dir_sprint_placeholder":"{sprint}"`
	for name, c := range map[string]struct {
		schema    string
		bad, told bool
	}{
		"absent":               {"", false, false},
		"cut short":            {`{"story_file":{"stories_dir":"work/s{sprint}",`, true, false},
		"two texts":            {protectedPlace("work/s{sprint}") + "{}", true, false},
		"empty":                {" ", true, false},
		"not UTF-8":            {"{\"a\":\"\xff\"}", true, false},
		"a NUL":                {"{}\x00", true, false},
		"a list":               {`[]`, false, false},
		"null":                 {`null`, false, false},
		"no story_file":        {`{}`, false, false},
		"story_file a text":    {`{"story_file":"x"}`, false, false},
		"no stories_dir":       {`{"story_file":{` + slot + `}}`, false, false},
		"stories_dir empty":    {protectedPlace(""), false, false},
		"stories_dir a number": {`{"story_file":{"stories_dir":3,` + slot + `}}`, false, false},
		"no slot in it":        {protectedPlace("work/items"), false, true},
		"no slot named":        {`{"story_file":{"stories_dir":"work/s{sprint}"}}`, false, true},
		"from the disk's root": {protectedPlace("/work/s{sprint}"), false, true},
		"a slash in the slot":  {`{"story_file":{"stories_dir":"work/s/x","stories_dir_sprint_placeholder":"s/x"}}`, false, true},
		"a tab in it":          {protectedPlace("work\t/s{sprint}"), false, true},
		"as shipped":           {protectedPlace("_bmad-output/planning-artifacts/s{sprint}/stories"), false, false},
		"a slash at the end":   {protectedPlace("work/s{sprint}/"), false, true},
		"a dot step":           {protectedPlace("./work/s{sprint}"), false, true},
		"a step up":            {protectedPlace("../work/s{sprint}"), false, true},
		"a line end":           {protectedPlace("work\n/s{sprint}"), false, true},
		"a NUL in it":          {`{"story_file":{"stories_dir":"work\u0000/s{sprint}",` + slot + `}}`, false, true},
		"half a pair":          {`{"story_file":{"stories_dir":"work\ud800/s{sprint}",` + slot + `}}`, false, true},
		"another key broken":   {`{"keys":3,"story_file":{"stories_dir":"work/items/s{sprint}",` + slot + `}}`, false, false},
	} {
		w, said := protectedProject(t, c.schema)
		file := filepath.Join(w.Root, protectedSchema)
		set := record.ProtectedLoad(w)
		if (set.BadFile == file) != c.bad || !c.bad && set.BadFile != "" || set.Protected("src/a.go") != c.bad {
			t.Errorf("%s: malformed %q", name, set.BadFile)
		}
		// The core list and no more: a pattern beside it would take a path that is a pattern itself.
		if !c.bad && name != "another key broken" && (!slices.Equal(set.Patterns, core.Patterns) || len(set.Rooted) > 0) {
			t.Errorf("%s: more than the core list: %q", name, set.Patterns)
		}
		if !set.Protected("CLAUDE.md") || !set.Protected("x/stories/a.md") {
			t.Errorf("%s: the core list is lost", name)
		}
		if got := set.Protected("work/items/s3/a.md"); got != (c.bad || name == "another key broken") {
			t.Errorf("%s: a story in another place is protected: %v", name, got)
		}
		line := said.String()
		if c.told != (strings.Count(line, "\n") == 1 && strings.HasPrefix(line, "ai-dlc: the stories directory \"") &&
			strings.HasSuffix(line, "\" that "+file+" declares makes no pattern, so only stories in a directory named stories are protected\n")) || !c.told && line != "" {
			t.Errorf("%s: said %q", name, line)
		}
	}
}

// A schema that is there and is no file that can be read.
func TestProtectedStoriesUnreadable(t *testing.T) {
	for name, put := range map[string]func(file string) error{
		"a link to nowhere": func(file string) error { return os.Symlink("gone", file) },
		"a directory":       func(file string) error { return os.Mkdir(file, 0o755) },
		"no permission":     func(file string) error { return os.WriteFile(file, []byte("{}"), 0) },
	} {
		if name == "no permission" && os.Getuid() == 0 {
			continue
		}
		w, _ := protectedProject(t, "")
		file := filepath.Join(w.Root, protectedSchema)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := put(file); err != nil {
			t.Fatal(err)
		}
		if set := record.ProtectedLoad(w); set.BadFile != file || !set.Protected("src/a.go") {
			t.Errorf("%s: malformed %q", name, set.BadFile)
		}
		// The project's own list comes first when both are at fault: its message is the one that helps.
		own := filepath.Join(w.Root, protectedOwn)
		protectedPut(t, own, "{")
		if set := record.ProtectedLoad(w); set.BadFile != own || !record.ProtectedOwnFile(set.BadFile) || record.ProtectedOwnFile(file) {
			t.Errorf("%s, and a malformed list: malformed %q", name, set.BadFile)
		}
	}
}

// TestStoriesShipped: the place that stands in when no schema says one is the place that the shipped schema declares.
func TestStoriesShipped(t *testing.T) {
	data, err := os.ReadFile("../../../../schemas/sprint-status.json")
	if err != nil {
		t.Fatal(err)
	}
	none, _ := protectedProject(t, "")
	shipped, _ := protectedProject(t, string(data))
	want, got := record.ProtectedLoad(shipped).Stories, record.ProtectedLoad(none).Stories
	if got != want || !strings.Contains(string(data), strconv.Quote(got.Template)) {
		t.Errorf("without a schema the stories lie in %q, the shipped schema declares %q", got, want)
	}
}
