package base

import (
	"reflect"
	"strings"
	"testing"
)

func TestCoreEntries(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"empty file", "", nil},
		{"items under no list", "- a\n- b\n", nil},
		{"a list named in prose", "the `core_manifest:` list\n- a\n", nil},
		{"empty list", "core_manifest:\n```\n- a\n", nil},
		{"a list", "core_manifest:\n  - a\n  - b/*.md  \n", []string{"a", "b/*.md"}},
		{"a fence ends it", "core_manifest:\n  - a\n```\n  - b\n", []string{"a"}},
		{"another key ends it", "core_manifest:\n  - a\nmachinery:\n  - b\n", []string{"a"}},
		{"a blank or indented line does not", "core_manifest: \n  - a\n\n  # note\n\t- b\n", []string{"a", "b"}},
		{"an item with no text", "core_manifest:\n  -  \n  - a\n", []string{"a"}},
		{"two lists", "core_manifest:\n - a\nx\ncore_manifest:\n - b\n", []string{"a", "b"}},
		{"carriage returns", "core_manifest:\r\n  - a\r\n\r\n  - b\r\n", nil}, // the key is not alone on its line
	} {
		if got := coreEntries(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCoreGlob(t *testing.T) {
	for entry, want := range map[string]string{
		"team-roles/*.md":             ".claude/team-roles/*.md",
		"hooks/ai-dlc-*":              ".claude/hooks/ai-dlc-*",
		"scripts/ai-dlc/*":            "scripts/ai-dlc/*",
		"scripts/*":                   "scripts/*",
		"fixtures/one/**":             "tests/fixtures/one/**",
		"git-hooks/pre-push":          ".githooks/pre-push",
		"session-driver/*":            ".claude/session-driver/*",
		"schemas/*.json":              ".claude/schemas/*.json",
		"rules/*.md":                  ".claude/rules/*.md",
		"skills/ai-dlc-update/**":     ".claude/skills/ai-dlc-update/**",
		"steps/*.md":                  ".claude/skills/ai-dlc/steps/*.md",
		"SKILL.md":                    ".claude/skills/ai-dlc/SKILL.md",
		"hooks":                       ".claude/skills/ai-dlc/hooks",
		"core/skills/ai-dlc/SKILL.md": ".claude/skills/ai-dlc/SKILL.md",
		"core/fixtures/one/**":        "tests/fixtures/one/**",
		"core/scripts/ai-dlc/*":       "scripts/ai-dlc/*",
	} {
		if got := coreGlob(entry); got != want {
			t.Errorf("%s: %s, want %s", entry, got, want)
		}
	}
}

func TestCoreSet(t *testing.T) {
	const list, none = "core_manifest:\n  - steps/*.md\n", "no list here\n"
	const sites, fixtures = "core_manifest:\n  - core/hooks/*\n", "core_manifest:\n  - core/fixtures/one/**\n"
	there := func(s string) coreFile { return coreFile{Text: s, There: true} }
	broken := coreFile{There: true, Fault: "denied"}
	beside, _ := coreFixtureList(coreManifests[2])
	steps, hooks, one := ".claude/skills/ai-dlc/steps/*.md", ".claude/hooks/*", "tests/fixtures/one/**"
	for _, c := range []struct {
		name  string
		files map[string]coreFile
		globs []string
		used  string
	}{
		{"nothing there", nil, nil, ""},
		{"all without a list", map[string]coreFile{coreManifests[0]: there(none), coreManifests[1]: there("")}, nil, ""},
		{"only an unreadable one", map[string]coreFile{coreManifests[0]: broken}, nil, ""},
		{"the first wins", map[string]coreFile{coreManifests[0]: there(list), coreManifests[1]: there(sites)}, []string{steps}, coreManifests[0]},
		{"past one without a list", map[string]coreFile{coreManifests[0]: there(none), coreManifests[1]: there(list)}, []string{steps}, coreManifests[1]},
		{"past an unreadable one", map[string]coreFile{coreManifests[0]: broken, coreManifests[1]: there(list)}, []string{steps}, coreManifests[1]},
		{"setup sites takes the fixtures", map[string]coreFile{coreManifests[2]: there(sites), beside: there(fixtures)}, []string{hooks, one}, coreManifests[2]},
		{"setup sites with no fixture list", map[string]coreFile{coreManifests[2]: there(sites)}, []string{hooks}, coreManifests[2]},
		{"setup sites with an unreadable one", map[string]coreFile{coreManifests[2]: there(sites), beside: broken}, nil, ""},
		{"core manifest leaves the fixture list alone", map[string]coreFile{coreManifests[0]: there(list), beside: broken}, []string{steps}, coreManifests[0]},
		{"a fixture list alone is no manifest", map[string]coreFile{beside: there(fixtures)}, nil, ""},
		{"a named class", map[string]coreFile{coreManifests[0]: there("core_manifest:\n - a[[:alpha:]]\n")}, nil, ""},
		{"carriage returns at the line ends", map[string]coreFile{coreManifests[0]: there("core_manifest:\r\n  - steps/*.md\r\n"), coreManifests[1]: there(list)}, nil, ""},
		{"a carriage return after one entry", map[string]coreFile{coreManifests[0]: there("core_manifest:\n  - steps/*.md\r\n  - b\n")}, nil, ""},
		{"a carriage return in a manifest with no list", map[string]coreFile{coreManifests[0]: there("none\r\n"), coreManifests[1]: there(list)}, nil, ""},
		{"a carriage return in the fixture list", map[string]coreFile{coreManifests[2]: there(sites), beside: there("core_manifest:\r\n  - core/fixtures/one/**\r\n")}, nil, ""},
	} {
		globs, used, why := coreSet(coreManifests, c.files)
		if !reflect.DeepEqual(globs, c.globs) || used != c.used || (why == "") != (c.globs != nil) {
			t.Errorf("%s: %q %q why %q, want %q %q", c.name, globs, used, why, c.globs, c.used)
		}
	}
	if beside != ".claude/skills/ai-dlc-update/fixture-manifest.md" {
		t.Errorf("the fixture list is looked for at %s", beside)
	}
}

func TestCoreMatch(t *testing.T) {
	for _, c := range []struct {
		pat, s string
		want   bool
	}{
		{"a/b.md", "a/b.md", true},
		{"a/b.md", "a/bxmd", false},
		{"a/b.md", "a/b.md2", false},
		{"a/b.md", "x/a/b.md", false},
		{"a/*.md", "a/b.md", true},
		{"a/*.md", "a/b/c.md", true}, // * crosses /
		{"a/*.md", "a/.md", true},
		{"a/*.md", "a/b.md.txt", false},
		{"a/*.md", "ab.md", false},
		{"a/**", "a/b/c", true},
		{"a/**", "a/", true},
		{"a/**", "a", false},
		{"*a*b", "xaybzab", true},
		{"*a*b", "xaybz", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", true},
		{"a?c", "ac", false},
		{"a?c", "a\u00e9c", true}, // one character, two bytes
		{"[ab]c", "bc", true},
		{"[ab]c", "cc", false},
		{"[!ab]c", "cc", true},
		{"[^ab]c", "ac", false},
		{"[a-c]", "b", true},
		{"[a-c]", "d", false},
		{"[a-c]", "-", false},
		{"[a-]", "-", true},
		{"[]a]", "]", true},
		{"[]a]", "b", false},
		{"[!]a]", "]", false},
		{"[\\]]", "]", true},
		{"x[ab", "x[ab", true}, // never closed: plain
		{"x[ab", "xa", false},
		{`a\*`, "a*", true},
		{`a\*`, "ab", false},
		{"*[0-9].md", "a/12.md", true},
		{"", "", true},
		{"*", "", true},
		{"?", "", false},
	} {
		if got := coreMatch(c.pat, c.s); got != c.want {
			t.Errorf("%q against %q: %v", c.pat, c.s, got)
		}
	}
}

func TestIsCore(t *testing.T) {
	globs := []string{".claude/hooks/ai-dlc-*", "scripts/ai-dlc/*"}
	for p, want := range map[string]string{
		"scripts/ai-dlc/core-paths.sh":       globs[1],
		"./scripts/ai-dlc/core-paths.sh":     globs[1],
		"scripts/ai-dlc/go/internal/base/x":  globs[1],
		".claude/hooks/ai-dlc-core-guard.sh": globs[0],
		".claude/hooks/mine":                 "",
		"scripts/mine":                       "",
		"src/scripts/ai-dlc/core-paths.sh":   "",
	} {
		if got, ok := IsCore(globs, p); got != want || ok != (want != "") {
			t.Errorf("%s: %q %v, want %q", p, got, ok, want)
		}
	}
	if _, ok := IsCore(nil, "a"); ok {
		t.Error("an empty set owns a path")
	}
}

func TestCoreMapLines(t *testing.T) {
	for _, c := range []struct {
		in, out, bad string
		ok           bool
	}{
		{"", "", "", true},
		{"core/hooks/a\nREADME.md\n", ".claude/hooks/a|README.md", "", true},
		{"core/hooks/a", ".claude/hooks/a", "", true},
		{"core/hooks/a\ncore/nowhere/b\ncore/rules/c\n", ".claude/hooks/a", "core/nowhere/b", false},
		{"core\n", "", "core", false},
	} {
		out, bad, ok := coreMapLines(c.in)
		if strings.Join(out, "|") != c.out || bad != c.bad || ok != c.ok {
			t.Errorf("%q: %q %q %v", c.in, out, bad, ok)
		}
	}
}
