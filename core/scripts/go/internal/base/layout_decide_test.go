package base

import "testing"

func TestMapToInstalled(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"core/scripts/go/launch", "scripts/ai-dlc/go/launch", true},
		{"core/fixtures/x/run", "tests/fixtures/x/run", true},
		{"core/git-hooks/pre-push", ".githooks/pre-push", true},
		{"core/hooks/h", ".claude/hooks/h", true},
		{"core/skills/ai-dlc/core-manifest.md", ".claude/skills/ai-dlc/core-manifest.md", true},
		{"core/schemas/", ".claude/schemas/", true},
		{"docs/" + "backlog.md", "docs/" + "backlog.md", true}, // not under core/: unchanged
		{"corex/scripts/a", "corex/scripts/a", true},           // the nearest quiet case: not the core/ prefix
		{"core", "", false},
		{"core/", "", false},
		{"core/ci-templates/a.yml", ".github/workflows/a.yml", true},
		{"core/nowhere/a.yml", "", false}, // a top install does not place
		{"core/scripts", "", false},       // a top with nothing under it
	}
	for _, c := range cases {
		got, ok := MapToInstalled(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("MapToInstalled(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if got, ok := InLayout(Distribution, "core/hooks/h"); got != "core/hooks/h" || !ok {
		t.Errorf("InLayout(Distribution) changed the path: %q %v", got, ok)
	}
	if got, ok := InLayout(Installed, "core/hooks/h"); got != ".claude/hooks/h" || !ok {
		t.Errorf("InLayout(Installed) = %q %v", got, ok)
	}
}
