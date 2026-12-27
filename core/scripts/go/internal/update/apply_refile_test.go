package update

import (
	"encoding/json"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// refileSchema is a schema whose list of skills holds the names given, one to a line.
func refileSchema(names ...string) string {
	var l []string
	for _, n := range names {
		l = append(l, `    "`+n+`"`)
	}
	return "{\n  \"title\": \"x\",\n  \"known_skills\": [\n" + strings.Join(l, ",\n") + "\n  ],\n  \"z\": [\"other\"]\n}\n"
}

func TestApplyRefile(t *testing.T) {
	basetest.Beside(t)
	from, theirs := refileSchema("a", "b"), refileSchema("a", "b", "new")
	const fresh = "{\n  \"known_skills\": [\n    \"mine\"\n  ]\n}\n"
	const outside, notList = "outside its known_skills list", "is not a list of skill names"
	mine := refileSchema("a", "b", "mine")
	for _, c := range []struct {
		name, project string
		ext           string // "-": there is none
		names         string
		out, reason   string
	}{
		{"a name at the end", mine, "-", "mine", fresh, ""},
		{"a name at the start", refileSchema("mine", "a", "b"), "-", "mine", fresh, ""},
		{"two names", refileSchema("a", "m1", "b", "m2"), "-", "m1 m2", "{\n  \"known_skills\": [\n    \"m1\",\n    \"m2\"\n  ]\n}\n", ""},
		{"one name twice", refileSchema("a", "b", "mine", "mine"), "-", "mine", fresh, ""},
		{"a name theirs has and one it lacks", refileSchema("a", "b", "new", "mine"), "-", "mine", fresh, ""},
		{"a name with a letter of two bytes", refileSchema("a", "b", "\u00e9"), "-", "\u00e9", strings.Replace(fresh, "mine", "\u00e9", 1), ""},

		{"an object that holds names", mine, "{\"k\": 1,\n \"known_skills\": [\n   \"old\"\n ], \"l\": 2}", "mine", "{\"k\": 1,\n \"known_skills\": [\n   \"old\",\n   \"mine\"\n ], \"l\": 2}", ""},
		{"an object with an empty list", mine, "{\"known_skills\": []}\n", "mine", "{\"known_skills\": [\n    \"mine\"\n  ]}\n", ""},
		{"a bare list", mine, " [\"old\"]\n", "mine", " [\"old\",\"mine\"]\n", ""},
		{"a list that has the name", mine, "[\"mine\"]", "mine", "[\"mine\"]", ""},
		{"a list that has the name in escapes", mine, `["\u006dine"]`, "mine", `["\u006dine"]`, ""},
		{"an object with no list", mine, "{}", "", "", "known-skills.json: it has no known_skills list"},
		{"an extension that is no JSON", mine, "[\"old\"", "", "", "known-skills.json: it is not one JSON value"},
		{"an empty extension", mine, "", "", "", "known-skills.json: it is not one JSON value"},
		{"an extension of another kind", mine, "3", "", "", "known-skills.json: it is not a JSON object"},
		{"an extension with a number in its list", mine, "[3]", "", "", "known-skills.json: its known_skills " + notList},

		{"no edit", from, "-", "", "", "added no skill name"},
		{"the same as theirs", theirs, "-", "", "", "added no skill name"},
		{"a name taken out", refileSchema("a", "mine"), "-", "", "", `took "b" out`},
		{"names moved", refileSchema("b", "a", "mine"), "-", "", "", `took "b" out`},
		{"an edit beside the list", strings.Replace(mine, `"title": "x"`, `"title": "y"`, 1), "-", "", "", outside},
		{"another list edited too", strings.Replace(mine, `"other"`, `"other", "more"`, 1), "-", "", "", outside},
		{"CR at the line ends", strings.ReplaceAll(mine, "\n", "\r\n"), "-", "", "", outside},
		{"a line end taken off", strings.TrimSuffix(mine, "\n"), "-", "", "", outside},
		{"the list twice", strings.Replace(mine, `"title": "x"`, `"known_skills": ["q"]`, 1), "-", "", "", "stands in it twice"},
		{"the list twice, once in escapes", strings.Replace(mine, `"title": "x"`, `"known_\u0073kills": ["q"]`, 1), "-", "", "", "stands in it twice"},
		{"no list", "{}", "-", "", "", "the project's schema: it has no known_skills list"},
		{"a list of its own", "[]", "-", "", "", "the project's schema: it is not a JSON object"},
		{"no JSON", mine + "}", "-", "", "", "the project's schema: it is not one JSON value"},
		{"a byte order mark", "\ufeff" + mine, "-", "", "", "the project's schema: it is not one JSON value"},
		{"a NUL", strings.Replace(mine, "mine", "mi\x00ne", 1), "-", "", "", "the project's schema: it is not one JSON value"},
		{"a byte that is not UTF-8", strings.Replace(mine, "mine", "mi\xffne", 1), "-", "", "", "the project's schema: it is not UTF-8 text"},
		{"half a character in escapes", strings.Replace(mine, "mine", `\ud800`, 1), "-", "", "", notList},
		{"a control character in escapes", strings.Replace(mine, "mine", `mi\tne`, 1), "-", "", "", notList},
		{"an empty name", refileSchema("a", "b", ""), "-", "", "", notList},
		{"a number in the list", strings.Replace(mine, `"mine"`, "3", 1), "-", "", "", notList},
		{"null in the list", strings.Replace(mine, `"mine"`, "null", 1), "-", "", "", notList},
		{"null for the list", `{"known_skills": null}`, "-", "", "", notList},
	} {
		in := applyRefileIn{Base: []byte(from), Theirs: []byte(theirs), Project: []byte(c.project)}
		if c.ext != "-" {
			in.Extension, in.HasExtension = []byte(c.ext), true
		}
		got := applyRefile(in)
		if c.reason != "" {
			if !strings.Contains(got.Reason, c.reason) || got.Names != nil || got.Extension != nil {
				t.Errorf("%s: %q %q, reason %q", c.name, got.Names, got.Extension, got.Reason)
			}
			continue
		}
		if got.Reason != "" || strings.Join(got.Names, " ") != c.names || string(got.Extension) != c.out || !json.Valid(got.Extension) {
			t.Errorf("%s: %q %q, reason %q", c.name, got.Names, got.Extension, got.Reason)
		}
	}
	// A side that cannot be read settles nothing.
	for _, in := range []applyRefileIn{{Base: nil, Theirs: []byte(theirs)}, {Base: []byte(from), Theirs: []byte("{")}} {
		in.Project = []byte(mine)
		if got := applyRefile(in); !strings.HasPrefix(got.Reason, "the schema at ") || got.Extension != nil {
			t.Errorf("base %q, theirs %q: %+v", in.Base, in.Theirs, got)
		}
	}
	// The project may already hold theirs, with its own name added.
	later := func(s string) []byte { return []byte(strings.Replace(s, `"title": "x"`, `"title": "y"`, 1)) }
	if got := applyRefile(applyRefileIn{Base: []byte(from), Theirs: later(theirs), Project: later(refileSchema("a", "b", "new", "mine"))}); got.Reason != "" || string(got.Extension) != fresh {
		t.Errorf("over theirs: %+v", got)
	}
	// A name that left base's list at theirs was a skill of the release, not the project's.
	if got := applyRefile(applyRefileIn{Base: []byte(from), Theirs: []byte(refileSchema("a")), Project: []byte(from)}); got.Names != nil {
		t.Errorf("a name theirs dropped: %q", got.Names)
	}
}
