package jointest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// seeded builds a command line from parts, so no tracked file holds an offender written out whole.
func seeded(program string, words ...string) string {
	return "Run `" + goTree + program + " " + strings.Join(words, " ") + "` first."
}

func TestFindCommands(t *testing.T) {
	text := strings.Join([]string{
		"intro with no command",
		seeded("ai-dlc", "sprint", "status", "--json", "x"),
		"two on a line: " + goTree + "ai-dlc version, then " + goTree + "ai-dlc-update replaced <dir>",
		"the entry file " + goTree + "ai-dlc is one line",
		"a longer name " + goTree + "ai-dlc-pushx go",
		goTree + "launch ai-dlc-hook SessionStart",
		"bash \"$ROOT/" + goTree + "ai-dlc\" no-such x",
		goTree + "ai-dlc \\",
		"  sprint status",
		goTree + "ai-dlc --flag version",
		goTree + "ai-dlc No-Such",
		goTree + "ai-dlc no_such",
		goTree + "ai-dlc \"paths\" \"core\" x.md",
		goTree + "ai-dlc <verb> and " + goTree + "ai-dlc \"$@\" and " + goTree + "ai-dlc $verb",
		goTree + "ai-dlc | head",
		goTree + "launch --build ai-dlc and " + goTree + "launch -x",
	}, "\n")
	got := FindCommands(text)
	want := []Command{
		{2, "ai-dlc", []string{"sprint", "status"}, ""},
		{3, "ai-dlc", []string{"version"}, ""},
		{3, "ai-dlc-update", []string{"replaced"}, ""},
		{4, "ai-dlc", []string{"is", "one", "line"}, ""},
		{5, "ai-dlc-pushx", []string{"go"}, ""},
		{6, "launch", []string{"ai-dlc-hook"}, ""},
		{7, "ai-dlc", []string{"no-such", "x"}, ""},                               // a quoted path
		{8, "ai-dlc", []string{"sprint", "status"}, ""},                           // a continued line, at its first line
		{10, "ai-dlc", nil, "--flag"},                                             // a flag is no verb
		{11, "ai-dlc", nil, "No-Such"},                                            // nor a capital
		{12, "ai-dlc", nil, "no_such"},                                            // nor an underscore
		{13, "ai-dlc", []string{"paths", "core"}, ""},                             // quoted words
		{14, "ai-dlc", nil, ""}, {14, "ai-dlc", nil, ""}, {14, "ai-dlc", nil, ""}, // a placeholder, two variables: unjudged
		{15, "ai-dlc", nil, "|"}, // a shell operator: run with no verb
		{16, "launch", nil, "--build"}, {16, "launch", nil, "-x"},
	}
	if len(got) != len(want) {
		t.Fatalf("found %d commands, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Line != want[i].Line || got[i].Program != want[i].Program || strings.Join(got[i].Words, " ") != strings.Join(want[i].Words, " ") || got[i].Bad != want[i].Bad {
			t.Errorf("command %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestJudge(t *testing.T) {
	reg := map[string][]string{
		"ai-dlc":         {"sprint status", "version", "round wait"},
		"ai-dlc-update":  {"version", "replaced"},
		"ai-dlc-release": {"version", "check"},
	}
	cases := []struct {
		label string
		c     Command
		bad   bool
	}{
		{"a verb", Command{Program: "ai-dlc", Words: []string{"sprint", "status", "now"}}, false},
		{"no verb of that name", Command{Program: "ai-dlc", Words: []string{"sprint", "stats"}}, true},
		{"the first word alone is not the two-word verb", Command{Program: "ai-dlc", Words: []string{"sprint"}}, true},
		{"a verb of another program only", Command{Program: "ai-dlc", Words: []string{"replaced"}}, true},
		{"that verb in its own program", Command{Program: "ai-dlc-update", Words: []string{"replaced"}}, false},
		{"the runner's word", Command{Program: "ai-dlc-release", Words: []string{"verbs"}}, false},
		{"named, not run", Command{Program: "ai-dlc"}, false},
		{"the push program reads the pipeline program's list", Command{Program: "ai-dlc-push", Words: []string{"round", "wait"}}, false},
		{"the push program with a word that is no verb", Command{Program: "ai-dlc-push", Words: []string{"replaced"}}, true},
		{"not one of the five", Command{Program: "ai-dlc-pushx", Words: []string{"version"}}, true},
		{"another file of the Go tree is not a command", Command{Program: "internal"}, false},
		{"go.mod is not a command", Command{Program: "go", Words: []string{"mod"}}, false},
		{"launch and a program", Command{Program: "launch", Words: []string{"ai-dlc-hook"}}, false},
		{"launch and something else", Command{Program: "launch", Words: []string{"sprint"}}, true},
		{"launch --build", Command{Program: "launch", Bad: "--build"}, false},
		{"launch and another flag", Command{Program: "launch", Bad: "-x"}, true},
		{"a flag where the verb belongs", Command{Program: "ai-dlc", Bad: "--flag"}, true},
		{"a capital where the verb belongs", Command{Program: "ai-dlc-update", Bad: "No-Such"}, true},
		{"a shell operator after a verb program: run with no verb", Command{Program: "ai-dlc-release", Bad: "|"}, true},
		{"the push program takes no verb: what follows it is not judged", Command{Program: "ai-dlc-push", Bad: "--force"}, false},
		{"the hook program likewise", Command{Program: "ai-dlc-hook", Bad: "|"}, false},
	}
	for _, c := range cases {
		if got := Judge(c.c, reg, base.StartsWithVerb); (got != "") != c.bad {
			t.Errorf("%s: Judge said %q", c.label, got)
		}
	}
}

func TestLeftAlone(t *testing.T) {
	for path, want := range map[string]bool{
		"CHANGELOG.md":                           true,
		"docs/" + "backlog.archive.md":           true,
		"docs/" + "backlog.md":                   false,
		"docs/analysis/a/b.md":                   true,
		"docs/reviews/r.md":                      true,
		"docs/poc/p.md":                          true,
		"docs/plans/archive/x.md":                true,
		"docs/plans/x.md":                        false,
		"docs/" + "v0.9.0-artifact-size-spec.md": true,
		"docs/" + "vocabulary-index.md":          false,
		"core/skills/ai-dlc/steps/retro.md":      false,
		"core/docs/analysis/not-the-record.md":   false,
	} {
		if got := leftAlone(path); got != want {
			t.Errorf("leftAlone(%q) = %v", path, got)
		}
	}
	if !closedPlan("docs/plans/a.md", "# A plan\n\n**DISCHARGED at v1. DO NOT EXECUTE.**\n") {
		t.Error("a discharged plan is closed")
	}
	if closedPlan("docs/plans/a.md", "# A plan\n\n## RESUME HERE\n"+strings.Repeat("line\n", 12)+"CLOSED far below the head\n") {
		t.Error("a word below the head does not close a plan")
	}
	if closedPlan("core/steps/a.md", "CLOSED\n") {
		t.Error("only a plan can be a closed plan")
	}
}

// repoRoot is the top of the git repository the module sits in.
func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "-C", moduleRoot(t), "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("the join reads tracked files and found no git repository: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// filesToRead is the join's file list: the lines of the file AI_DLC_JOIN_FILES names when it is set, else
// every tracked file less the records left alone. Paths are from the repository root.
func filesToRead(t *testing.T, root, joinFiles string) []string {
	t.Helper()
	var lines []string
	if joinFiles != "" {
		b, err := os.ReadFile(joinFiles)
		if err != nil {
			t.Fatalf("AI_DLC_JOIN_FILES names %s: %v", joinFiles, err)
		}
		lines = strings.Split(string(b), "\n")
	} else {
		out, err := exec.Command("git", "-C", root, "-c", "core.quotePath=false", "ls-files", "-z").Output()
		if err != nil {
			t.Fatalf("git ls-files: %v", err)
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if !leftAlone(p) {
				lines = append(lines, p)
			}
		}
	}
	var files []string
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			files = append(files, l)
		}
	}
	return files
}

// checkFiles reads each file and returns one line per problem, and how many files it read. A listed file
// that cannot be read is a problem, never a skip. A closed plan is read but not judged.
func checkFiles(root string, files []string, registry map[string][]string) (problems []string, read int) {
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
			read++ // a tracked link or submodule entry holds no text of ours
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			problems = append(problems, rel+": cannot be read: "+err.Error())
			continue
		}
		read++
		text := string(b)
		if closedPlan(rel, text) {
			continue
		}
		for _, c := range FindCommands(text) {
			if why := Judge(c, registry, base.StartsWithVerb); why != "" {
				problems = append(problems, rel+":"+itoa(c.Line)+": "+why)
			}
		}
	}
	return problems, read
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// builtRegistry starts each verb program through its entry file and asks for its verbs. The hook and push
// programs take no verb, so they have no list of their own: Judge reads them against ai-dlc's, which is
// the same registry because the three programs link the same packages.
func builtRegistry(t *testing.T) map[string][]string {
	t.Helper()
	cache := t.TempDir()
	reg := map[string][]string{}
	for _, prog := range VerbPrograms {
		cmd := exec.Command(filepath.Join(moduleRoot(t), prog), base.VerbsWord)
		cmd.Env = append(os.Environ(), "AI_DLC_GO_CACHE="+cache)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %s: %v", prog, base.VerbsWord, err)
		}
		names := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(names) == 0 || names[0] == "" {
			t.Fatalf("%s lists no verb", prog)
		}
		reg[prog] = names
	}
	return reg
}

// TestAFileNamesAVerb is the join: every command a tracked file writes for one of the programs starts with
// a verb of that program.
func TestAFileNamesAVerb(t *testing.T) {
	root := repoRoot(t)
	reg := builtRegistry(t)
	files := filesToRead(t, root, os.Getenv("AI_DLC_JOIN_FILES"))
	problems, read := checkFiles(root, files, reg)
	if read == 0 {
		t.Fatalf("the join read no file (%d listed)", len(files))
	}
	for _, p := range problems {
		t.Error(p)
	}
	t.Logf("read %d files", read)
}

// TestTheJoinCanFail runs the same check on seeded files: an offender fails, the nearest correct command
// does not, a listed file that is missing fails, and a list with no file reads nothing.
func TestTheJoinCanFail(t *testing.T) {
	reg := builtRegistry(t)
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bad.md", "# step\n\n"+seeded("ai-dlc", "no-such-noun", "status")+"\n")
	write("good.md", "# step\n\n"+seeded("ai-dlc", "version")+"\n"+seeded("ai-dlc", "paths", "root")+"\n")
	write("list", "good.md\nbad.md\nmissing.md\n\n")

	if problems, read := checkFiles(dir, []string{"good.md"}, reg); len(problems) != 0 || read != 1 {
		t.Errorf("a correct command was reported: %v (read %d)", problems, read)
	}
	problems, read := checkFiles(dir, []string{"bad.md"}, reg)
	if read != 1 || len(problems) != 1 || !strings.Contains(problems[0], "bad.md:3:") || !strings.Contains(problems[0], "no verb") {
		t.Errorf("the seeded offender: %v (read %d)", problems, read)
	}
	problems, _ = checkFiles(dir, []string{"missing.md"}, reg)
	if len(problems) != 1 || !strings.Contains(problems[0], "cannot be read") {
		t.Errorf("a listed file that is missing must be a problem: %v", problems)
	}
	if _, read := checkFiles(dir, nil, reg); read != 0 {
		t.Error("an empty list read something")
	}
	// The list file: only its lines are read, blank lines dropped.
	got := filesToRead(t, dir, filepath.Join(dir, "list"))
	if strings.Join(got, ",") != "good.md,bad.md,missing.md" {
		t.Errorf("AI_DLC_JOIN_FILES list: %v", got)
	}
	problems, read = checkFiles(dir, got, reg)
	if read != 2 || len(problems) != 2 {
		t.Errorf("through the list: read %d, problems %v", read, problems)
	}
}
