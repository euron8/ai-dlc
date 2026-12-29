package jointest

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// nameList reads the committed list and returns its classes and a finder over it.
func nameList(t *testing.T) (map[string]string, *base.OldFinder) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleRoot(t), "internal", "jointest", "testdata", "deleted-names.txt"))
	if err != nil {
		t.Fatal(err)
	}
	class, trouble := ParseNames(string(b))
	for _, p := range trouble {
		t.Error("deleted-names.txt: " + p)
	}
	return class, finderOf(class)
}

func finderOf(class map[string]string) *base.OldFinder {
	var olds []string
	for p := range class {
		olds = append(olds, p)
	}
	sort.Strings(olds)
	return base.NewOldFinder(olds)
}

// namesIn reads each file and returns one line per old name found, and how many files it read. A listed file
// that cannot be read is a problem, never a skip. A closed plan is read but not judged.
func namesIn(root string, files []string, f *base.OldFinder, class map[string]string) (problems []string, read int) {
	for _, rel := range files {
		p := rel
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, rel)
		}
		st, err := os.Lstat(p)
		if err != nil {
			problems = append(problems, rel+": cannot be read: "+err.Error())
			continue
		}
		if !st.Mode().IsRegular() {
			problems = append(problems, rel+": not a regular file, so not judged")
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			problems = append(problems, rel+": cannot be read: "+err.Error())
			continue
		}
		read++
		if !closedPlan(rel, string(b)) {
			problems = append(problems, OldNamesIn(rel, string(b), f, class)...)
		}
	}
	return problems, read
}

// TestNoFileNamesADeletedFile is the join: no file someone reads or runs names a file the cutover deletes. With AI_DLC_JOIN_FILES set it judges the files that file lists, all of them;
// unset, every tracked file but the ones leftAlone and mayNameOld put outside it.
func TestNoFileNamesADeletedFile(t *testing.T) {
	class, f := nameList(t)
	n := map[string]int{}
	for _, c := range class {
		n[c]++
	}
	for _, c := range []string{classDelete, classTest} {
		if n[c] == 0 {
			t.Fatalf("the name list has no %s line", c)
		}
	}
	root, list := repoRoot(t), os.Getenv("AI_DLC_JOIN_FILES")
	files := filesToRead(t, root, list)
	var still []string
	if list == "" {
		files, still = SplitTree(files, class)
	}
	problems, read := namesIn(root, files, f, class)
	if list == "" {
		problems = LessOpenPlans(problems, openPlans)
	}
	if read == 0 {
		t.Fatalf("the join read no file (%d listed)", len(files))
	}
	for _, p := range append(still, problems...) {
		t.Error(p)
	}
	t.Logf("read %d files against %d names", read, len(class))
}

// TestTheOldNameJoinCanFail runs the same check on seeded files, their names built from parts.
func TestTheOldNameJoinCanFail(t *testing.T) {
	script := "core/scripts/" + "zz-gone" + ".sh"
	kept := "core/scripts/" + "zz-kept" + ".sh"
	class, trouble := ParseNames("# head\n\ndelete\t" + script + "\ndelete\t" + kept + "\ntest\tcore/fixtures/zz-old/\n")
	if len(trouble) != 0 || len(class) != 3 {
		t.Fatalf("the seeded list: %v %v", class, trouble)
	}
	f := finderOf(class)
	dir := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bad.md", "# step\n\nRun `zz-gone"+".sh --x`.\nThen zz-kept"+".sh.\nSee core/fixtures/zz-old/.\n")
	write("good.md", "# step\n\nRun `my-zz-gone"+".sh`; the zz-old case; the zz-gone record.\n")
	write("docs/plans/open.md", "# plan\nzz-gone"+".sh\n")
	write("docs/plans/closed.md", "# plan\nCLOSED\nzz-gone"+".sh\n")

	if problems, read := namesIn(dir, []string{"good.md", "docs/plans/closed.md"}, f, class); len(problems) != 0 || read != 2 {
		t.Errorf("text that names no old file was reported: %v (read %d)", problems, read)
	}
	problems, read := namesIn(dir, []string{"bad.md", "docs/plans/open.md"}, f, class)
	want := []string{"bad.md:3: names " + script, "bad.md:4: names " + kept, "bad.md:5: names core/fixtures/zz-old/", "docs/plans/open.md:2: names " + script}
	if read != 2 || len(problems) != len(want) {
		t.Fatalf("the seeded offenders: %v (read %d)", problems, read)
	}
	for i := range want {
		if !strings.HasPrefix(problems[i], want[i]+", ") {
			t.Errorf("problem %d: got %q, want it to start %q", i, problems[i], want[i])
		}
	}
	if err := os.Symlink("bad.md", filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"docs", "link.md"} {
		if problems, read := namesIn(dir, []string{p}, f, class); read != 0 || len(problems) != 1 || !strings.Contains(problems[0], "not a regular file") {
			t.Errorf("%s, a directory or a link, must be a problem and not a file read: %v (read %d)", p, problems, read)
		}
	}
	if problems, read := namesIn(dir, []string{"missing.md"}, f, class); read != 0 || len(problems) != 1 || !strings.Contains(problems[0], "cannot be read") {
		t.Errorf("a listed file that is missing must be a problem: %v (read %d)", problems, read)
	}
}

func TestParseNamesRefuses(t *testing.T) {
	for _, c := range []struct{ label, text string }{
		{"no tab", "delete core/a.sh"},
		{"no path", "delete\t"},
		{"a blank in the path", "delete\tcore/a b"},
		{"a carriage return", "delete\tcore/a\r"},
		{"an unknown class", "gone\tcore/a"},
		{"a test with no slash", "test\tcore/fixtures/a"},
		{"a script with one", "delete\tcore/a/"},
		{"a script inside the old tests", "delete\tcore/fixtures/a/b"},
		{"a test elsewhere", "test\tcore/other/a/"},
		{"a directory inside a test", "test\tcore/fixtures/a/b/"},
		{"a path listed twice", "delete\tcore/a\ndelete\tcore/a"},
	} {
		if _, trouble := ParseNames(c.text); len(trouble) != 1 {
			t.Errorf("%s: %v", c.label, trouble)
		}
	}
}

func TestMayNameOld(t *testing.T) {
	class := map[string]string{"scripts/zz-gone": classDelete}
	for path, want := range map[string]bool{
		"scripts/zz-gone":                               true,
		"scripts/zz-gone-too":                           false,
		"core/fixtures/a/run":                           true,
		"core/scripts/go/internal/base/x.go":            true,
		"core/scripts/other":                            false,
		"core/schemas/x.json":                           false,
		"core/skills/ai-dlc-update/reconcile/a.md":      false,
		"core/skills/ai-dlc-update/SKILL.md":            false,
		"core/skills/ai-dlc-update/fixture-manifest.md": false,
		"core/skills/ai-dlc/layer-contract.yaml":        false,
		"core/skills/ai-dlc/enforcement-map.yaml":       false,
		"core/skills/ai-dlc/core-manifest.md":           false,
		"templates/settings.json.template":              false,
		"CLAUDE.md":                                     false,
	} {
		if got := mayNameOld(path, class); got != want {
			t.Errorf("mayNameOld(%q) = %v", path, got)
		}
	}
}

func TestSplitTree(t *testing.T) {
	class := map[string]string{"scripts/zz-gone": classDelete}
	judge, still := SplitTree([]string{"scripts/zz-gone", "core/fixtures/a/x", "core/fixtures/b/x", "core/scripts/go/x.go", "README.md"}, class)
	if strings.Join(judge, " ") != "README.md" {
		t.Errorf("judged %v", judge)
	}
	if len(still) != 2 || !strings.HasPrefix(still[0], "scripts/zz-gone: still tracked") || !strings.HasPrefix(still[1], "core/fixtures/: 2 files") {
		t.Errorf("still tracked: %v", still)
	}
	if _, still := SplitTree([]string{"README.md"}, class); len(still) != 0 {
		t.Errorf("nothing deleted is left, yet: %v", still)
	}
}

func TestLessOpenPlans(t *testing.T) {
	hit := func(path string, line string) string {
		return path + ":" + line + ": names a, which the cutover deletes"
	}
	a, b, step := "docs/plans/a.md", "docs/plans/b.md", "core/steps/a.md"
	plans := map[string]int{a: 2}
	for _, c := range []struct {
		label    string
		problems []string
		want     string
	}{
		{"its own count", []string{hit(a, "1"), hit(a, "9")}, ""},
		{"a name more", []string{hit(a, "1"), hit(a, "2"), hit(a, "9")}, a + ": 3 names of what the cutover deletes, and openPlans says 2"},
		{"no name left", nil, a + ": 0 names of what the cutover deletes, and openPlans says 2"},
		{"another plan", []string{hit(a, "1"), hit(a, "9"), hit(b, "1")}, hit(b, "1")},
		{"a file that ships", []string{hit(a, "1"), hit(a, "9"), hit(step, "1")}, hit(step, "1")},
		{"a listed plan nobody could read", []string{hit(a, "1"), hit(a, "9"), a + ": cannot be read: x"}, a + ": cannot be read: x"},
	} {
		if got := strings.Join(LessOpenPlans(c.problems, plans), "\n"); got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
}

func TestKeptLine(t *testing.T) {
	const manifest, anchors = "core/skills/ai-dlc-update/fixture-manifest.md", "core/schemas/audit-anchors.json"
	old := "`scripts/ai-dlc/validate-audit-anchors" + ".sh"
	header := `    "RENDERED from it by ` + old + " --render` and byte-checked by\","
	for _, c := range []struct {
		rel, line string
		want      bool
	}{
		{manifest, "  - core/fixtures/a/**", true},
		{manifest, "see core/fixtures/a/", false},
		{manifest, header, false},
		{anchors, header, true},
		{anchors, `    "  Written by ` + old + " --close-record`, never by hand.\",", true},
		{anchors, header + " ", false},
		{anchors, `    "Run ` + old + "`.\",", false},
		{anchors, "  - core/fixtures/a/**", false},
		{"core/schemas/x.json", header, false},
		{"docs/x.md", "  - core/fixtures/a/**", false},
	} {
		if got := keptLine(c.rel, c.line); got != c.want {
			t.Errorf("keptLine(%q, %q) = %v", c.rel, c.line, got)
		}
	}
}
