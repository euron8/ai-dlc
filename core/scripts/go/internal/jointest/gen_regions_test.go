package jointest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func begin(name, source string) string {
	return "<!-- BEGIN " + "GENERATED: " + name + " — source: " + source + "; do not edit by hand -->"
}

func end(name string) string { return "<!-- END " + "GENERATED: " + name + " -->" }

func TestFromKeptSchema(t *testing.T) {
	there := func(p string) bool { return p == "core/schemas/zz.json" }
	const inst = ".claude/schemas/zz.json"
	for _, c := range []struct {
		label string
		lines []string
		want  string
	}{
		{"by the installed path", []string{"a", begin("zz/one", inst), "b", "c", end("zz"), "d"}, "[3 4]"},
		{"no profile", []string{begin("zz", inst), "b", end("zz")}, "[]"},
		{"by the path under core", []string{begin("zz/one", "schemas/zz.json"), "b", end("zz")}, "[]"},
		{"another name than the schema's", []string{begin("yy/one", inst), "b", end("yy")}, "[]"},
		{"rendered by a program", []string{strings.Replace(begin("zz/one", inst), "; do", "; rendered by x; do", 1), "b", end("zz")}, "[]"},
		{"indented", []string{"  " + begin("zz/one", inst), "b", "  " + end("zz")}, "[2]"},
		{"two regions", []string{begin("zz/a", inst), "b", end("zz"), "c", begin("zz/b", inst), "d", end("zz")}, "[2 6]"},
		{"a schema that is not there", []string{begin("yy/one", ".claude/schemas/yy.json"), "b", end("yy")}, "[]"},
		{"a source that is no schema", []string{begin("zz/one", "SKILL.md past the cut"), "b", end("zz")}, "[]"},
		{"a schema elsewhere", []string{begin("zz/one", "x/schemas/zz.json"), "b", end("zz")}, "[]"},
		{"no closing line", []string{begin("zz/one", inst), "b", "c"}, "[]"},
		{"closed by another name", []string{begin("zz/one", inst), "b", end("yy"), "c", end("zz")}, "[]"},
		{"opened again before it closes", []string{begin("zz/one", inst), "b", begin("zz/two", inst), "c", end("zz")}, "[4]"},
		{"a marker inside a sentence", []string{"see " + begin("zz/one", inst), "b", end("zz")}, "[]"},
		{"a carriage return at the end", []string{begin("zz/one", inst) + "\r", "b", end("zz") + "\r"}, "[]"},
		{"bytes that are no UTF-8 in the name", []string{begin("z\xffz/one", inst), "b", end("z\xffz")}, "[]"},
		{"a non-ASCII space before the marker", []string{"\u00a0" + begin("zz/one", inst), "b", end("zz")}, "[]"},
		{"a NUL after it", []string{begin("zz/one", inst) + "\x00", "b", end("zz")}, "[]"},
	} {
		got := []int{}
		for n := range fromKeptSchema(strings.Join(c.lines, "\n"), there) {
			got = append(got, n)
		}
		sort.Ints(got)
		if fmt.Sprint(got) != c.want {
			t.Errorf("%s: got %v, want %s", c.label, got, c.want)
		}
	}
}

// A listed name between the markers is passed over; the same name on the marker's neighbours, in the marker
// line itself or in a region of another source is found.
func TestOldNamesOutsideTheRegionAreFound(t *testing.T) {
	gone := "zz-gone" + ".sh"
	class := map[string]string{"core/scripts/" + gone: classDelete}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "core", "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"core/schemas/zz.json": "{}\n",
		"a.md": strings.Join([]string{gone, begin("zz/one", ".claude/schemas/zz.json"), gone, end("zz"), gone,
			begin("yy", "SKILL.md"), gone, end("yy"), begin("zz/two "+gone, ".claude/schemas/zz.json"), "x", end("zz")}, "\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	problems, read := namesIn(dir, []string{"a.md"}, finderOf(class), class)
	var at []string
	for _, p := range problems {
		at = append(at, strings.SplitN(p, ":", 3)[1])
	}
	if got := strings.Join(at, " "); read != 1 || got != "1 5 7 9" {
		t.Errorf("found on lines %s, want 1 5 7 9 (read %d): %v", got, read, problems)
	}
}
