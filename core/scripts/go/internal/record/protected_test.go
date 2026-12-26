package record_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func protectedPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// protectedPaths are tried on Go and on the shell library. ROOT stands for the project root.
var protectedPaths = []struct {
	path      string
	protected bool
	whole     bool
}{
	{"CLAUDE.md", true, true},
	{"./CLAUDE.md", true, true},
	{"ROOT/CLAUDE.md", true, true},
	{"sub/CLAUDE.md", true, true},
	{"SKILL.md", true, true},
	{"other/SKILL.md", false, false},
	{".claude/skills/ai-dlc/steps/route.md", true, true},
	{".claude/skills/ai-dlc", true, true}, // a directory that holds rulebook files
	{".claude/team-roles", true, true},
	{".claude/skills/other/x.md", false, true},
	{".claude/hooks/x", false, true},
	{"docs" + "/coding-conventions.md", true, true},
	{"docs", false, false},
	{"/tmp/story-wt/" + "docs" + "/coding-conventions.md", true, true},
	{"_bmad-output/pipeline-snapshot.md", true, true},
	{"_bmad-output" + "/pipeline-snapshot-archive.md", false, true}, // an archive may be consolidated
	{"_bmad-output/operator-requests-history.md", false, true},
	{"_bmad-output/implementation-artifacts/gate-log*.md", true, true}, // a glob that covers the live log
	{"_bmad-output/implementation-artifacts", false, true},
	{"_bmad-output" + "/shot.PNG", false, false},
	{"_bmad-output/planning-artifacts/prd.md", false, true},
	{"/tmp/wt/_bmad-output/planning-artifacts/s3/stories/a.md", true, true},
	{"stories/a.md", false, false},
	{"deep/er/stories/x/a.md", true, true},
	{"ROOT/pre-ai-dlc/1/CLAUDE.md", true, true},
	{"docs" + "/pre-ai-dlc/1/.claude/schemas/x.json", false, true},
	{"/pre/pre-ai-dlc/1/.claude/schemas/x.json", true, true}, // a directory above the project excludes nothing
	{"node_modules/p/CLAUDE.md", true, true},
	{"web/node_modules/p/CLAUDE.md", false, false},
	{"ROOT/.claude/worktrees/w/_bmad-output/pipeline-snapshot.md", false, true},
	{"ROOT/.claude/worktrees/w/" + "docs" + "/coding-conventions.md", false, true},
	{"ROOT/.claude/worktrees/w/src/a.go", false, false},
	{"notes/plan.md", true, true}, // the consumer's own
	{"/elsewhere/notes/plan.md", true, true},
	{"notes/old/plan.md", false, false},
	{"src/main.go", false, false},
	{"", false, false},
}

func TestProtectedAgainstTheShell(t *testing.T) {
	kept := basetest.Kept(t, 4)
	for name, layout := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		for _, rel := range []string{".claude/skills/ai-dlc", "skills/ai-dlc"} {
			t.Run(name+" "+rel, func(t *testing.T) {
				w, _ := basetest.World(t, layout...)
				const own = `{"protected_paths":["notes/*.md"],"excluded_paths":["notes/old/*"]}`
				protectedPut(t, filepath.Join(w.Root, rel, "extensions/protected-paths.json"), own)
				set := record.ProtectedLoad(w)
				if set.BadFile != "" {
					t.Fatalf("malformed: %s", set.BadFile)
				}
				asked := []string{"is_protected, normalize_to, is_whole_read_norm", own}
				var want strings.Builder
				for _, c := range protectedPaths {
					p := strings.Replace(c.path, "ROOT", w.Root, 1)
					asked = append(asked, p)
					got, whole := set.Protected(p), set.WholeRead(p)
					if got != c.protected || whole != c.whole {
						t.Errorf("%s: protected %v, whole read %v", c.path, got, whole)
					}
					fmt.Fprintf(&want, "%s|%s|%v|%v\n", p, set.Normalize(p).Norm, got, whole)
				}
				if shell := kept.Calls(t, "{ROOT}", w.Root, "{OUT}", record.OutputName).Answer(asked...).Out; shell != want.String() {
					t.Errorf("the shell answers\n%s\nGo answers\n%s", shell, want.String())
				}
			})
		}
	}
}

// The matcher against the kept answer of what executes such patterns: a shell case.
func TestProtectedGlobAgainstTheShell(t *testing.T) {
	calls := basetest.Kept(t, 1).Calls(t)
	patterns := []string{"a/*", "*/x.md", "a?c", "[ab]c", "[!ab]c", "[^ab]c", "[a-c]x", "[]]x", "[[:digit:]]x", "[ab", `a\*b`, "**", "*-archive-*.md"}
	texts := []string{"a/b/c", "a/", "a", "x.md", "q/w/x.md", "a/c", "ac", "bc", "cc", "bx", "dx", "]x", "7x", "[ab", "a*b", "aXb", "p-archive-3.md"}
	set := record.ProtectedSet{}
	args := []string{"case"}
	var want strings.Builder
	yes := 0
	for _, p := range patterns {
		for _, s := range texts {
			args = append(args, p, s)
			set.Excludes = []string{p}
			ok := set.Excluded(s)
			if ok {
				yes++
			}
			fmt.Fprintf(&want, "%s %s %v\n", p, s, ok)
		}
	}
	shell := calls.Answer(args...).Out
	if shell != want.String() || yes < 20 {
		t.Errorf("%d matches; the shell answers\n%s\nGo answers\n%s", yes, shell, want.String())
	}
}

func TestProtectedLoad(t *testing.T) {
	w, _ := basetest.World(t)
	if s := record.ProtectedLoad(w); s.BadFile != "" || s.Protected("src/a.go") || !s.Protected("CLAUDE.md") {
		t.Errorf("no consumer file: %+v", s)
	}
	second := filepath.Join(w.Root, "skills/ai-dlc/extensions/protected-paths.json")
	first := filepath.Join(w.Root, ".claude/skills/ai-dlc/extensions/protected-paths.json")
	protectedPut(t, second, "{")
	if s := record.ProtectedLoad(w); s.BadFile != second || !s.Protected("src/a.go") || !s.WholeRead("src/a.go") {
		t.Errorf("a malformed file: %+v", s)
	}
	protectedPut(t, first, `{"protected_paths":["src/*"]}`)
	if s := record.ProtectedLoad(w); s.BadFile != "" || !s.Protected("src/a.go") || s.Protected("lib/a.go") {
		t.Errorf("the first file found is the one read: %+v", s)
	}
	if os.Getuid() == 0 {
		return
	}
	if err := os.Chmod(first, 0); err != nil {
		t.Fatal(err)
	}
	if s := record.ProtectedLoad(w); s.BadFile != first || !s.Protected("lib/a.go") {
		t.Errorf("a file that cannot be read: %+v", s)
	}
}
