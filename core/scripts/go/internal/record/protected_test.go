package record_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// protectedShellFile finds one of the shell libraries these functions stand in for, and fails without it.
func protectedShellFile(t *testing.T, name string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		p := filepath.Join(d, "core", "hooks", name+".sh")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		if filepath.Dir(d) == d {
			t.Fatalf("no core/hooks/%s above the test's directory", name)
		}
	}
}

// protectedBash runs a script with a library's path as its first argument. Nothing the libraries read from
// the environment is inherited.
func protectedBash(t *testing.T, w base.World, lib, script string, env []string, args ...string) string {
	t.Helper()
	out := w.Run(base.Cmd{
		Argv: append([]string{"bash", "-c", `. "$1" || exit 97; shift; ` + script, "bash", protectedShellFile(t, lib)}, args...),
		Unset: []string{"CLAUDE_PROJECT_DIR", "AI_DLC_PSET_LAZY", "AI_DLC_WINDOW_FILE", "AI_DLC_WINDOW_MAX_AGE",
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW", "AI_DLC_MODEL_FABLE_WINDOW", "AI_DLC_MODEL_OPUS_WINDOW",
			"AI_DLC_MODEL_SONNET_WINDOW", "AI_DLC_MODEL_HAIKU_WINDOW", "AI_DLC_MODEL_OTHER_WINDOW"},
		Env: append([]string{"HOME=" + w.Root}, env...),
	})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("%s: exit %d, %v: %s", lib, out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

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
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for _, rel := range []string{".claude/skills/ai-dlc", "skills/ai-dlc"} {
			w, _ := basetest.World(t, layout...)
			protectedPut(t, filepath.Join(w.Root, rel, "extensions/protected-paths.json"),
				`{"protected_paths":["notes/*.md"],"excluded_paths":["notes/old/*"]}`)
			set := record.ProtectedLoad(w)
			if set.BadFile != "" {
				t.Fatalf("malformed: %s", set.BadFile)
			}
			var paths []string
			var want strings.Builder
			for _, c := range protectedPaths {
				p := strings.Replace(c.path, "ROOT", w.Root, 1)
				paths = append(paths, p)
				got, whole := set.Protected(p), set.WholeRead(p)
				if got != c.protected || whole != c.whole {
					t.Errorf("%s: protected %v, whole read %v", c.path, got, whole)
				}
				fmt.Fprintf(&want, "%s|%s|%v|%v\n", p, set.Normalize(p).Norm, got, whole)
			}
			shell := protectedBash(t, w, "ai-dlc-protected-set", `
for p; do
  a=false; b=false
  is_protected "$p" && a=true
  normalize_to "$p"; is_whole_read_norm "$_PS_N" "$p" && b=true
  printf '%s|%s|%s|%s\n' "$p" "$_PS_N" "$a" "$b"
done`, []string{"CLAUDE_PROJECT_DIR=" + w.Root}, paths...)
			if shell != want.String() {
				t.Errorf("the shell answers\n%s\nGo answers\n%s", shell, want.String())
			}
		}
	}
}

// The matcher against what executes such patterns: a shell case.
func TestProtectedGlobAgainstTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	patterns := []string{"a/*", "*/x.md", "a?c", "[ab]c", "[!ab]c", "[^ab]c", "[a-c]x", "[]]x", "[[:digit:]]x", "[ab", `a\*b`, "**", "*-archive-*.md"}
	texts := []string{"a/b/c", "a/", "a", "x.md", "q/w/x.md", "a/c", "ac", "bc", "cc", "bx", "dx", "]x", "7x", "[ab", "a*b", "aXb", "p-archive-3.md"}
	set := record.ProtectedSet{}
	args := []string{}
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
	shell := protectedBash(t, w, "ai-dlc-protected-set", `
while [ $# -gt 0 ]; do
  r=false; case "$2" in $1) r=true ;; esac
  printf '%s %s %s\n' "$1" "$2" "$r"; shift 2
done`, nil, args...)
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
