package prov

import (
	"strings"
	"testing"
)

// Must-not 17, 18: the stray decision over one file's lines.
func TestStrayDecision(t *testing.T) {
	s := tSchema(t, nil)
	party := skillBlock("bmad-party-mode")
	gen := func(body string) string {
		return "<!-- BEGIN GENERATED: provenance-block/retro -->\n" + body + "\n<!-- END GENERATED: provenance-block -->\n"
	}
	for _, c := range []struct {
		name, text string
		hit        bool
		line       int
	}{
		{"a party-mode block", doc(party.block()), true, 6},
		{"opened by a marker inside a line", "x\nsee the " + tMarker + " below\n  skill: bmad-party-mode\n", true, 3},
		{"never closed", tOpen + "\nskill: bmad-party-mode\n", true, 2},
		{"a comment after the skill", tOpen + "\nskill: bmad-party-mode   # copied\n" + tClose + "\n", true, 2},
		{"after a block that never closes", "# T\n" + tOpen + "\nskill: bmad-prd\n\ntext\nskill: bmad-party-mode\n", true, 6},
		{"the second of two blocks", doc(skillBlock("bmad-prd").block(), party.block()), true, 17},

		{"a line after another skill's closed block", doc(skillBlock("bmad-prd").block()) + "\nskill: bmad-party-mode\n", false, 0},
		{"another skill", doc(skillBlock("bmad-prd").block()), false, 0},
		{"the skill line with no marker before it", "# T\nskill: bmad-party-mode\n", false, 0},
		{"the skill line before the marker", "skill: bmad-party-mode\n" + tOpen + "\nskill: bmad-prd\n" + tClose + "\n", false, 0},
		{"a longer skill name", tOpen + "\nskill: bmad-party-mode-two\n" + tClose + "\n", false, 0},
		{"the name in another field", tOpen + "\nlead_role: bmad-party-mode\n" + tClose + "\n", false, 0},
		{"the rendered taught region", "# Role\n" + gen(party.block()) + "after\n", false, 0},
		{"a block after the region", gen(skillBlock("bmad-prd").block()) + party.block() + "\n", true, 0},
		{"another region's lines are not cut", "<!-- BEGIN GENERATED: other-slug/x -->\n" + party.block() + "\n<!-- END GENERATED: other-slug -->\n", true, 0},
	} {
		skill, line, hit := strayIn(s, c.text)
		if hit != c.hit {
			t.Errorf("%s: hit %v, want %v", c.name, hit, c.hit)
			continue
		}
		if hit && (skill != "bmad-party-mode" || (c.line != 0 && line != c.line)) {
			t.Errorf("%s: skill %q line %d, want line %d", c.name, skill, line, c.line)
		}
	}
}

// Must-not 22: every spelling of a home matches; a pattern that cannot be judged is an error.
func TestHomePatterns(t *testing.T) {
	for in, want := range map[string]string{
		"out/**": "out/**", "./out/**": "out/**", "out//x/**": "out/x/**", "a/../out/**": "out/**",
		"notes/design.md": "notes/design.md", "./notes//design.md": "notes/design.md",
	} {
		if got, err := normHome(in); err != nil || got != want {
			t.Errorf("normHome(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"/abs/**", "../up/**", "..", "a/../../b", ".", "./**", "**", "out/*", "out/*.md", "*/x/**", "out/**/x"} {
		if got, err := normHome(bad); err == nil {
			t.Errorf("normHome(%q) = %q with no error", bad, got)
		}
	}
	if _, err := normHomes([]string{"out/**", "../x"}); err == nil {
		t.Error("a list with one bad pattern was accepted")
	}

	homes, err := normHomes([]string{"./out/**", "notes//retro/**", "notes/design.md"})
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{
		"out/a.md": true, "out/deep/er/a.md": true, "notes/retro/s1/retro.md": true, "notes/design.md": true,
		"outside/a.md": false, "out": false, "x/out/a.md": false, "notes/design.md.bak": false, "notes/other.md": false,
		"sub/notes/design.md": false,
	} {
		if inHome(rel, homes) != want {
			t.Errorf("inHome(%q) = %v, want %v", rel, !want, want)
		}
	}
	// Only a home that is one whole directory of the root is skipped by name.
	whole := wholeTop(homes)
	if !whole["out"] || whole["notes"] || whole["retro"] || len(whole) != 1 {
		t.Errorf("wholeTop = %v", whole)
	}
}

func TestExtensionHomes(t *testing.T) {
	for name, data := range map[string]string{"not JSON": "{", "a byte that is no UTF-8": "{\"party_mode_homes\": [\"t\xff/**\"]}", "homes not a list": `{"party_mode_homes": "x/**"}`, "an empty home": `{"party_mode_homes": ["x/**", " "]}`} {
		if got, err := extHomes([]byte(data)); err == nil {
			t.Errorf("extHomes(%s) = %v with no error: a broken extension read as no extra home", name, got)
		}
	}
	for name, data := range map[string]string{"a list of skills": `["a"]`, "an object without homes": `{"known_skills": ["a"]}`} {
		if got, err := extHomes([]byte(data)); err != nil || len(got) != 0 {
			t.Errorf("extHomes(%s) = %v, %v", name, got, err)
		}
	}
	if got, err := extHomes([]byte(`{"party_mode_homes": ["x/**", "y.md"]}`)); err != nil || strings.Join(got, ",") != "x/**,y.md" {
		t.Errorf("extHomes = %v, %v", got, err)
	}
}

func TestBinaryIsDecidedOnTheFirstWindow(t *testing.T) {
	if !isBinary([]byte("ab\x00cd")) || isBinary([]byte("plain text")) {
		t.Error("a NUL in the first bytes decides")
	}
	late := append([]byte(strings.Repeat("a", binaryWindow)), 0)
	if isBinary(late) {
		t.Error("a NUL past the window made the file binary")
	}
}
