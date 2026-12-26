package jointest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/hooks"
)

// TestWriteSitesPatterns: every pattern the tracked setup sites declare is taken by the guard, and each site,
// pattern or block, is found in the distribution's own copy of the file it names.
func TestWriteSitesPatterns(t *testing.T) {
	dist := installDistRoot(t)
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(dist, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	text := read("core/skills/ai-dlc-update/reconcile/setup-sites.md")
	sites := hooks.WriteCoreSites(text)
	declared := len(regexp.MustCompile(`(?m)^[ \t]*match:`).FindAllString(text, -1))
	patterns := 0
	for _, s := range sites {
		lines := strings.Split(read(s.File), "\n")
		if s.Block {
			at, end := -1, -1
			for i, line := range lines {
				if at < 0 && s.Heading != "" && strings.HasPrefix(line, s.Heading) {
					at = i
				} else if at >= 0 && end < 0 && s.Next != "" && strings.HasPrefix(line, s.Next) {
					end = i
				}
			}
			if end < 0 {
				t.Errorf("site %s: no block from %q to %q in %s", s.ID, s.Heading, s.Next, s.File)
			}
			continue
		}
		patterns++
		re, why := hooks.WriteCoreSitePattern(s.Match)
		if re == nil {
			t.Errorf("site %s: %q is not taken: %s", s.ID, s.Match, why)
			continue
		}
		found := false
		for _, line := range lines {
			// The line setup fills holds a {token} in the distribution's copy.
			found = found || strings.Contains(line, "{") && re.Declares(line)
		}
		if !found {
			t.Errorf("site %s: %q matches no line with a token in %s", s.ID, s.Match, s.File)
		}
	}
	if patterns == 0 || patterns != declared {
		t.Errorf("%d patterns read, %d match: lines in the file", patterns, declared)
	}
}
