package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The shell checks that still run read these files too, so no file of this unit writes a reserved text whole.
func TestRepoReservedTexts(t *testing.T) {
	bs := `\\`
	reserved := map[string]*regexp.Regexp{
		"the state directory's override": regexp.MustCompile("AI_DLC_" + "STATE_DIR"),
		"a harness-origin file":          regexp.MustCompile("harness-origin" + `\.json`),
		"a pause-routing file":           regexp.MustCompile("pause-routing" + `\.json`),
		"a script with a flag":           regexp.MustCompile(`[a-z0-9]\.sh ` + "--[a-z]"),
		"the pipeline root and a name":   regexp.MustCompile("_bmad" + `-output/[A-Za-z]`),
		"a class of space and t":         regexp.MustCompile(`\[ ` + bs + `t`),
		"a whole document path":          regexp.MustCompile(`docs/` + `[A-Za-z0-9_-]+\.md`),
	}
	files, err := filepath.Glob("re*.go")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, f := range append(files, "../checks/repo_rule_pointers_decide.go") {
		if !strings.HasPrefix(f, "render_") && !strings.HasPrefix(f, "repo_") && !strings.HasPrefix(f, "replaced_rl3") && !strings.HasPrefix(f, "../") {
			continue
		}
		b, err := os.ReadFile(f)
		if os.IsNotExist(err) && strings.HasPrefix(f, "../") {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		read++
		for name, re := range reserved {
			if at := re.FindIndex(b); at != nil {
				t.Errorf("%s:%d writes %s: %q", f, 1+strings.Count(string(b[:at[0]]), "\n"), name, b[at[0]:at[1]])
			}
		}
	}
	if read < 15 {
		t.Errorf("only %d files read", read)
	}
}
