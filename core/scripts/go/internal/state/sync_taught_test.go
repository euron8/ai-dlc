package state

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The tests run on schemas written here, the provenance marker built from parts: a Go file holding the
// marker whole would be read as a carrier of it.
const (
	syncTestWord   = "SKILL_INVOCATION" + "_PROVENANCE"
	syncTestMarker = syncTestWord + " v1"
	syncTestOpen   = "<!-- " + syncTestMarker
	syncTestClose  = syncTestWord + "_END -->"

	syncTestProvSchema = `{
  "envelope": {"open": "` + syncTestOpen + `", "close": "` + syncTestClose + `", "marker": "` + syncTestMarker + `"},
  "region_slug": "provenance-block",
  "patterns": {
    "iso8601_utc": "^\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}Z$",
    "tool_use_id": "^toolu_[A-Za-z0-9_-]{6,}$",
    "transcript_citation": "^[^\\s@]+@[a-f0-9]{7,40}$",
    "artifact_sha": "^([a-f0-9]{64}|[^\\s=@]+[=@][a-f0-9]{64}( [^\\s=@]+[=@][a-f0-9]{64})+)$",
    "integer": "^\\d+$"
  },
  "known_skills": ["bmad-party-mode", "bmad-review", "ai-dlc-adversary-review"],
  "superseded_skills": {"$comment": ["a note"]},
  "lens_pins": {"$comment": ["a note"], "bmad-review": "adversarial"},
  "stray_scan": {
    "party_mode_skills": ["bmad-party-mode"],
    "scan_exclude_dirs": [".git", "node_modules", "worktrees"],
    "homes": ["out/**", "notes/retro/**"]
  },
  "fields": [
    {"name": "skill", "required": true, "enum_ref": "known_skills", "placeholder": "<skill>", "doc": "the skill that ran"},
    {"name": "lens", "placeholder": "<lens>"},
    {"name": "invoked_at", "required": true, "pattern_ref": "iso8601_utc", "placeholder": "<UTC time, to the second, as it was read>", "doc": "é: read, never typed"},
    {"name": "tool_use_id", "required": true, "pattern_ref": "tool_use_id", "sentinel": "NOT_ACCESSIBLE", "placeholder": "<toolu_...>", "doc": "the call's id"},
    {"name": "mode", "required": true, "enum": ["solo", "subagent"], "doc": "no placeholder"},
    {"name": "lead_role", "required": true, "placeholder": "<role>"},
    {"name": "transcript_path", "pattern_ref": "transcript_citation", "placeholder": "<file>@<sha>", "doc": "where the transcript is"},
    {"name": "artifact", "placeholder": "<path>"},
    {"name": "artifact_sha", "pattern_ref": "artifact_sha", "placeholder": "<sha256>"},
    {"name": "findings_critical", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer", "placeholder": "<n>"},
    {"name": "findings_major", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer", "placeholder": "<n>"},
    {"name": "findings_minor", "required_for_verdict": true, "required_for_evaluation": true, "pattern_ref": "integer", "placeholder": "<n>"},
    {"name": "verdict", "enum": ["EXIT_CONDITION_MET", "CONTINUE", "HARD_BLOCK"], "placeholder": "<verdict>"}
  ],
  "profiles": {
    "$comment": "a note",
    "full": {"fields": "*"},
    "retro-party-mode": {"pin": {"skill": "bmad-party-mode"}, "fields": ["transcript_path", "skill", "invoked_at", "mode"]}
  },
  "rules": {"verdict_requires_counts": {"why": "Counts make the verdict checkable."}}
}
`
	syncTestVerdictSchema = `{
  "envelope": {"marker": "ZZ_VERDICT_MARK v1"},
  "taught_example": {"marker": "ZZ_VERDICT_MARK v1", "verdict": "pass", "items": [], "notes": {"b": "<a> & é", "a": 3}}
}
`
	syncTestVerdictRender = "```json\n" + `{
  "marker": "ZZ_VERDICT_MARK v1",
  "verdict": "pass",
  "items": [],
  "notes": {
    "b": "<a> & \u00e9",
    "a": 3
  }
}` + "\n```"
)

// The provenance example of the retro profile, as its rule gives it: the profile's own field order, the
// pinned skill over the placeholder, the comment from column 45 or one space after a longer line, the
// columns counted in characters.
var syncTestRetroRender = strings.Join([]string{
	"```",
	syncTestOpen,
	"transcript_path: <file>@<sha>" + strings.Repeat(" ", 15) + "# where the transcript is",
	"skill: bmad-party-mode" + strings.Repeat(" ", 22) + "# the skill that ran",
	"invoked_at: <UTC time, to the second, as it was read> # é: read, never typed",
	"mode: " + strings.Repeat(" ", 38) + "# no placeholder",
	syncTestClose,
	"```",
}, "\n")

func syncTestBeginLine(slug, profile, source string) string {
	return "<!-- BEGIN GENERATED: " + slug + "/" + profile + " — source: .claude/schemas/" + source + "; do not edit by hand -->"
}

func syncTestRegion(slug, profile, source, body string) string {
	return syncTestBeginLine(slug, profile, source) + "\n" + body + "\n<!-- END GENERATED: " + slug + " -->\n"
}

func syncTestProvRegion(profile, body string) string {
	return syncTestRegion("provenance-block", profile, "provenance-block"+".json", body)
}

func syncTestVerdictRegion(body string) string {
	return syncTestRegion(syncTaughtVerdictSlug, "example", syncTaughtVerdictFile, body)
}

func syncTestKinds(t *testing.T) []syncTaughtKind {
	t.Helper()
	p, err := syncTaughtProvOf([]byte(syncTestProvSchema))
	if err != nil {
		t.Fatal(err)
	}
	marker, example, err := syncTaughtVerdictOf([]byte(syncTestVerdictSchema))
	if err != nil {
		t.Fatal(err)
	}
	return syncTaughtKinds(p, "provenance-block"+".json", marker, example)
}

// Must-not 18, the two renders.
func TestSyncTaughtRenders(t *testing.T) {
	kinds := syncTestKinds(t)
	if got := kinds[0].Renders["retro-party-mode"]; got != syncTestRetroRender {
		t.Errorf("the retro example:\n%s\nwant\n%s", got, syncTestRetroRender)
	}
	full := strings.Split(kinds[0].Renders["full"], "\n")
	if len(full) != 17 || full[2] != "skill: <skill>"+strings.Repeat(" ", 30)+"# the skill that ran" || full[3] != "lens: <lens>" || full[14] != "verdict: <verdict>" {
		t.Errorf("the full example:\n%s", strings.Join(full, "\n"))
	}
	if len(kinds[0].Renders) != 2 {
		t.Errorf("profiles rendered: %s (a key that is no profile name renders nothing)", kinds[0].known())
	}
	if got := kinds[1].Renders["example"]; got != syncTestVerdictRender || kinds[1].Marker != "ZZ_VERDICT_MARK v1" {
		t.Errorf("the verdict example:\n%s", got)
	}
	// A line of exactly 43 and of 44 characters before the comment.
	p := syncTaughtProv{Open: "o", Close: "c", Fields: map[string]syncTaughtField{
		"a": {Name: "a", Placeholder: strings.Repeat("x", 40), Doc: "d"},
		"b": {Name: "b", Placeholder: strings.Repeat("x", 41), Doc: "d"},
	}, Profiles: map[string]syncTaughtProfile{"p": {Fields: []string{"a", "b"}}}}
	want := "```\no\na: " + strings.Repeat("x", 40) + " # d\nb: " + strings.Repeat("x", 41) + " # d\nc\n```"
	if got := syncTaughtProvRender(p, "p"); got != want {
		t.Errorf("at the column: %q", got)
	}
	for label, bad := range map[string]string{
		"not JSON":                     "{",
		"a list":                       "[]",
		"no envelope":                  `{"region_slug":"s","fields":[],"profiles":{}}`,
		"an empty marker":              strings.Replace(syncTestProvSchema, `"marker": "`+syncTestMarker+`"`, `"marker": ""`, 1),
		"a field named twice":          strings.Replace(syncTestProvSchema, `{"name": "lens", "placeholder": "<lens>"}`, `{"name": "skill"}`, 1),
		"a doc that is no string":      strings.Replace(syncTestProvSchema, `"doc": "the call's id"`, `"doc": 3`, 1),
		"a profile field not declared": strings.Replace(syncTestProvSchema, `["transcript_path", "skill", "invoked_at", "mode"]`, `["transcript_path", "nope"]`, 1),
		"a profile with no fields":     strings.Replace(syncTestProvSchema, `"full": {"fields": "*"}`, `"full": {}`, 1),
		"a pin that is no string":      strings.Replace(syncTestProvSchema, `"pin": {"skill": "bmad-party-mode"}`, `"pin": {"skill": 1}`, 1),
	} {
		if _, err := syncTaughtProvOf([]byte(bad)); err == nil {
			t.Errorf("%s: read without an error", label)
		}
	}
	for label, bad := range map[string]string{
		"no example":        `{"envelope":{"marker":"m"}}`,
		"no marker":         `{"taught_example":{}}`,
		"a fraction":        `{"envelope":{"marker":"m"},"taught_example":{"n":1.5}}`,
		"an exponent":       `{"envelope":{"marker":"m"},"taught_example":{"n":1e3}}`,
		"minus zero":        `{"envelope":{"marker":"m"},"taught_example":{"n":-0}}`,
		"a key given twice": `{"envelope":{"marker":"m"},"taught_example":{"n":1,"n":2}}`,
	} {
		if _, _, err := syncTaughtVerdictOf([]byte(bad)); err == nil {
			t.Errorf("%s: rendered without an error", label)
		}
	}
}

// Must-not 18, the JSON writer: two spaces a level, keys in file order, nothing escaped that the text does
// not need, every character outside printable ASCII as \uXXXX.
func TestSyncJSONPretty(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{}`, `{}`},
		{`[]`, `[]`},
		{`{"a":{},"b":[]}`, "{\n  \"a\": {},\n  \"b\": []\n}"},
		{`"x"`, `"x"`},
		{`null`, `null`},
		{`[true,false,null,0,-12,100000000000000000000]`, "[\n  true,\n  false,\n  null,\n  0,\n  -12,\n  100000000000000000000\n]"},
		{`{"z":1,"a":2,"m":3}`, "{\n  \"z\": 1,\n  \"a\": 2,\n  \"m\": 3\n}"},
		{`{"k":"<>&'/"}`, "{\n  \"k\": \"<>&'/\"\n}"},
		{`{"k":"\u003c"}`, "{\n  \"k\": \"<\"\n}"},
		{`["é","\u0001","\u007f","~"," "]`, "[\n  \"\\u00e9\",\n  \"\\u0001\",\n  \"\\u007f\",\n  \"~\",\n  \" \"\n]"},
		{`["😀"]`, "[\n  \"\\ud83d\\ude00\"\n]"},
		{`["\"\\\n\r\t\b\f"]`, "[\n  \"\\\"\\\\\\n\\r\\t\\b\\f\"\n]"},
		{`{"é":[[],{},[1,[2]]]}`, "{\n  \"\\u00e9\": [\n    [],\n    {},\n    [\n      1,\n      [\n        2\n      ]\n    ]\n  ]\n}"},
		{"  {\"a\" :\n1 }  ", "{\n  \"a\": 1\n}"},
	} {
		v, err := syncJSONParse([]byte(c.in))
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		got, err := syncJSONPretty(v)
		if err != nil || got != c.want {
			t.Errorf("%s: wrote %q (%v), want %q", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{``, `{`, `{} {}`, `{"a":1,}`, "{\"a\":\"\xff\"}", `[1.0]`, `[1e2]`, `[-0]`, `{"a":1,"a":1}`, `["\ud800"]`, `[01]`} {
		v, err := syncJSONParse([]byte(bad))
		if err == nil {
			_, err = syncJSONPretty(v)
		}
		if err == nil {
			t.Errorf("%q: written without an error", bad)
		}
	}
}

// Must-nots 19-21, on the region and fence scan.
func TestSyncTaughtRegionsAndFences(t *testing.T) {
	kinds := syncTestKinds(t)
	retro, verdict := syncTestRetroRender, syncTestVerdictRender
	hand := "```\n" + syncTestOpen + "\nskill: mine\n" + syncTestClose + "\n```\n"
	current := "# T\n\n" + syncTestProvRegion("retro-party-mode", retro) + "\ntail\n"
	stale := strings.Replace(current, "bmad-party-mode", "bmad-other-mode", 1)
	two := current + syncTestVerdictRegion(verdict) + syncTestProvRegion("full", "old\n")
	for _, c := range []struct {
		label, in     string
		rendered      int
		stale, broken string
		next          string
		hand          []int // the line of each hand-written example in the text as written
	}{
		{"no region", "# T\ntext\n", 0, "", "", "# T\ntext\n", nil},
		{"current", current, 1, "", "", current, nil},
		{"current, blank lines around the example", strings.Replace(current, retro, "\n\n"+retro+"\n", 1), 1, "", "", current, nil},
		{"stale", stale, 1, "3", "", current, nil},
		{"an empty region", "# T\n\n" + syncTestProvRegion("retro-party-mode", "") + "\ntail\n", 1, "3", "", current, nil},
		{"a space after the example", strings.Replace(current, retro+"\n", retro+" \n", 1), 1, "3", "", current, nil},
		{"three regions, the last stale", two, 3, "28", "", current + syncTestVerdictRegion(verdict) + syncTestProvRegion("full", kinds[0].Renders["full"]), nil},
		{"unknown profile", strings.Replace(current, "/retro-party-mode", "/nope", 1), 0, "", "sync-taught-profile@3", "", nil},
		{"near miss: a profile name the line's grammar cannot spell opens nothing", strings.Replace(current, "/retro-party-mode", "/Retro", 1), 0, "", "", strings.Replace(current, "/retro-party-mode", "/Retro", 1), []int{4}},
		{"never closed", strings.Replace(current, "<!-- END GENERATED: provenance-block -->\n", "", 1), 0, "", "sync-taught-unclosed@3", "", nil},
		{"closed by the other kind's line only", strings.Replace(current, "END GENERATED: provenance-block -->", "END GENERATED: "+syncTaughtVerdictSlug+" -->", 1), 0, "", "sync-taught-unclosed@3", "", nil},
		{"a second begin before the end", syncTestBeginLine("provenance-block", "full", "provenance-block"+".json") + "\n" + current, 0, "", "sync-taught-unclosed@1", "", nil},
		{"hand-written, outside", current + "\n" + hand, 1, "", "", current + "\n" + hand, []int{16}},
		{"hand-written, before a region", hand + current, 1, "", "", hand + current, []int{1}},
		{"a fence with no marker", current + "```\nplain\n```\n", 1, "", "", current + "```\nplain\n```\n", nil},
		{"the marker outside every fence", current + syncTestOpen + "\n", 1, "", "", current + syncTestOpen + "\n", nil},
		{"a fence that does not start its line", current + " ```\n" + syncTestOpen + "\n ```\n", 1, "", "", current + " ```\n" + syncTestOpen + "\n ```\n", nil},
		{"a hand-written verdict example", "```json\n{\"marker\": \"ZZ_VERDICT_MARK v1\"}\n```\n", 0, "", "", "```json\n{\"marker\": \"ZZ_VERDICT_MARK v1\"}\n```\n", []int{1}},
	} {
		f := syncTaughtRegions(c.in, kinds)
		var staleAt, brokenAt []string
		for _, n := range f.Stale {
			if n.Rule != syncTaughtRuleStale {
				t.Errorf("%s: a stale note under %s", c.label, n.Rule)
			}
			staleAt = append(staleAt, itoa(n.Line))
		}
		for _, n := range f.Broken {
			brokenAt = append(brokenAt, n.Rule+"@"+itoa(n.Line))
		}
		if f.Rendered != c.rendered || strings.Join(staleAt, " ") != c.stale || strings.Join(brokenAt, " ") != c.broken {
			t.Errorf("%s: rendered %d stale %v broken %v, want %d %q %q", c.label, f.Rendered, staleAt, brokenAt, c.rendered, c.stale, c.broken)
		}
		if c.broken != "" {
			if f.Next != c.in {
				t.Errorf("%s: a file with a broken region has a rewrite", c.label)
			}
			continue
		}
		if f.Next != c.next {
			t.Errorf("%s: next\n%q\nwant\n%q", c.label, f.Next, c.next)
		}
		var handAt []int
		for _, n := range syncTaughtHand(c.in, kinds) {
			handAt = append(handAt, n.Line)
		}
		if len(handAt) != len(c.hand) || (len(handAt) > 0 && handAt[0] != c.hand[0]) {
			t.Errorf("%s: hand-written at %v, want %v", c.label, handAt, c.hand)
		}
	}
	// CR LF and CR are read as LF; text that is not UTF-8 is not read.
	if got, err := syncTaughtNormal([]byte("a\r\nb\rc\n")); err != nil || got != "a\nb\nc\n" {
		t.Errorf("line ends: %q, %v", got, err)
	}
	if _, err := syncTaughtNormal([]byte("a\xffb")); err == nil {
		t.Error("bytes that are not UTF-8 were read")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// syncTestTaught puts the two schemas where the World's layout keeps them and returns the directory the
// agent-read directories stand in, from the root.
func syncTestTaught(t *testing.T, w base.World) (top, schemas string) {
	t.Helper()
	rel, ok := base.InLayout(w.Layout, "core/schemas/provenance-block"+".json")
	if !ok {
		t.Fatal("the schema has no path in this layout")
	}
	syncTestPut(t, w, rel, syncTestProvSchema)
	schemas = path.Dir(rel)
	syncTestPut(t, w, schemas+"/"+syncTaughtVerdictFile, syncTestVerdictSchema)
	return path.Dir(schemas), schemas
}

// Must-nots 19-21 through the verb, in both layouts.
func TestSyncTaughtVerb(t *testing.T) {
	syncTestWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		top, _ := syncTestTaught(t, w)
		current := "# T\n\n" + syncTestProvRegion("retro-party-mode", syncTestRetroRender) + "\ntail\n"
		stale := strings.Replace(current, "bmad-party-mode", "bmad-other-mode", 1)
		a, b, d := top+"/skills/ai-dlc/steps/a.md", top+"/team-roles/b.md", top+"/skills/deep/er/d.md"
		syncTestPut(t, w, a, current)
		syncTestPut(t, w, b, "# B\n"+syncTestVerdictRegion(syncTestVerdictRender))
		syncTestPut(t, w, d, strings.ReplaceAll(stale, "\n", "\r\n"))
		syncTestPut(t, w, top+"/skills/notes.txt", stale) // not .md
		syncTestPut(t, w, top+"/elsewhere/x.md", stale)   // not an agent-read directory
		syncTestPut(t, w, "outside/linked/y.md", stale)   // reached only through a link to a directory
		if err := os.Symlink(filepath.Join(w.Root, "outside", "linked"), filepath.Join(w.Root, filepath.FromSlash(top), "skills", "link")); err != nil {
			t.Fatal(err)
		}
		before := syncTestTree(t, w, "")
		res := SyncTaughtSchema(w, []string{"--check"})
		syncTestWant(t, "check", res, 1, "", "sync-taught-stale")
		if res.Findings[0].Path != d || res.Findings[0].Line != 3 {
			t.Errorf("the stale region is named %s:%d", res.Findings[0].Path, res.Findings[0].Line)
		}
		if syncTestTree(t, w, "") != before {
			t.Error("the check changed a file")
		}
		old := syncTestTime(t, filepath.Join(w.Root, filepath.FromSlash(a)))
		syncTestWant(t, "write", SyncTaughtSchema(w, nil), 0, "", "")
		if got := syncTestMust(t, w, d); got != current {
			t.Errorf("the stale file was written as %q", got)
		}
		if syncTestMust(t, w, a) != current || !syncTestTime(t, filepath.Join(w.Root, filepath.FromSlash(a))).Equal(old) {
			t.Error("a file with no stale region was written")
		}
		for _, kept := range []string{top + "/skills/notes.txt", top + "/elsewhere/x.md", "outside/linked/y.md"} {
			if syncTestMust(t, w, kept) != stale {
				t.Errorf("%s was written", kept)
			}
		}
		syncTestWant(t, "check after write", SyncTaughtSchema(w, []string{"--check"}), 0, "", "")
		if !strings.Contains(c.Stdout(), "3 taught example(s)") {
			t.Errorf("the count of examples:\n%s", c.Stdout())
		}

		// A hand-written example beside a stale region: the region is rendered, the example still reported.
		hand := "```\n" + syncTestOpen + "\nskill: mine\n" + syncTestClose + "\n```\n"
		syncTestPut(t, w, a, stale+hand)
		syncTestWant(t, "check, stale and hand-written", SyncTaughtSchema(w, []string{"--check"}), 1, "", "sync-taught-stale sync-taught-hand-written")
		res = SyncTaughtSchema(w, nil)
		syncTestWant(t, "write, hand-written", res, 1, "", "sync-taught-hand-written")
		if res.Findings[0].Path != a || res.Findings[0].Line != 15 || syncTestMust(t, w, a) != current+hand {
			t.Errorf("hand-written: %+v, file %q", res.Findings, syncTestMust(t, w, a))
		}

		// An unknown profile, or a region never closed, in one file: no file is rewritten in that run.
		for label, broken := range map[string]string{
			"sync-taught-profile":  strings.Replace(current, "/retro-party-mode", "/nope", 1),
			"sync-taught-unclosed": strings.Replace(current, "<!-- END GENERATED: provenance-block -->\n", "", 1),
		} {
			syncTestPut(t, w, a, stale)
			syncTestPut(t, w, b, broken)
			before := syncTestTree(t, w, "")
			syncTestWant(t, label+", check", SyncTaughtSchema(w, []string{"--check"}), 1, "", "sync-taught-stale "+label)
			syncTestWant(t, label+", write", SyncTaughtSchema(w, nil), 1, "", "sync-taught-stale "+label)
			if syncTestTree(t, w, "") != before {
				t.Errorf("%s: a file was rewritten", label)
			}
		}
		for _, args := range [][]string{{"--check", "--check"}, {"--root", "."}, {"x"}, {"--chek"}} {
			before := syncTestTree(t, w, "")
			if r := SyncTaughtSchema(w, args); r.Exit != 2 || syncTestTree(t, w, "") != before {
				t.Errorf("%v: exit %d, want 2 and nothing written", args, r.Exit)
			}
		}
	})
}

// Must-not 22: what cannot be read is never "nothing to render" and never a pass.
func TestSyncTaughtUnreadable(t *testing.T) {
	syncTestWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		top, schemas := syncTestTaught(t, w)
		prov := schemas + "/provenance-block" + ".json"
		stale := "# T\n\n" + syncTestProvRegion("retro-party-mode", "old") + "\ntail\n"
		doc := top + "/team-roles/a.md"
		both := func(label string, exit int, status string) {
			t.Helper()
			before := syncTestTree(t, w, "")
			for _, args := range [][]string{nil, {"--check"}} {
				if r := SyncTaughtSchema(w, args); r.Exit != exit || r.Status != status || (status == "SKIP" && r.Reason != "empty") {
					t.Errorf("%s %v: exit %d status %q reason %q, want %d %q", label, args, r.Exit, r.Status, r.Reason, exit, status)
				}
			}
			if syncTestTree(t, w, "") != before {
				t.Errorf("%s: a file changed", label)
			}
		}
		// The World's own tree may hold one of the two directories: the test starts with neither.
		for _, d := range []string{"/skills", "/team-roles"} {
			if err := os.RemoveAll(filepath.Join(w.Root, filepath.FromSlash(top+d))); err != nil {
				t.Fatal(err)
			}
		}
		both("no agent-read directory", 0, "SKIP")
		syncTestPut(t, w, top+"/skills", "a file, not a directory\n")
		both("near miss: a file at a directory's name", 0, "SKIP")
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(top+"/skills")))

		syncTestPut(t, w, doc, stale)
		syncTestWant(t, "control: the stale region is seen", SyncTaughtSchema(w, []string{"--check"}), 1, "", "sync-taught-stale")

		syncTestPut(t, w, prov, "{")
		both("schema not JSON", 2, "")
		syncTestPut(t, w, prov, strings.Replace(syncTestProvSchema, `"doc": "the call's id"`, `"doc": 3`, 1))
		both("a schema an example cannot be rendered from", 2, "")
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(prov)))
		both("schema missing", 2, "")
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(doc)))
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(top+"/team-roles")))
		both("schema missing and no directory", 2, "")
		syncTestPut(t, w, doc, stale)
		syncTestPut(t, w, prov, syncTestProvSchema)

		verdict := schemas + "/" + syncTaughtVerdictFile
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(verdict)))
		both("verdict schema missing", 2, "")
		syncTestPut(t, w, verdict, `{"envelope":{"marker":"m"},"taught_example":{"n":1.5}}`)
		both("a verdict example that cannot be written as it is spelled", 2, "")
		syncTestPut(t, w, verdict, syncTestVerdictSchema)

		syncTestPut(t, w, top+"/team-roles/z.md", "caf\xe9\n")
		both("a file that is not UTF-8", 2, "")
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(top+"/team-roles/z.md")))

		if os.Getuid() != 0 {
			p := filepath.Join(w.Root, filepath.FromSlash(top+"/team-roles/z.md"))
			syncTestPut(t, w, top+"/team-roles/z.md", "plain\n")
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			both("a file that cannot be read", 2, "")
			os.Chmod(p, 0o644)
			os.Remove(p)
		}
		if err := os.Symlink("nowhere.md", filepath.Join(w.Root, filepath.FromSlash(top+"/team-roles/gone.md"))); err != nil {
			t.Fatal(err)
		}
		both("a link that leads nowhere", 2, "")
		os.Remove(filepath.Join(w.Root, filepath.FromSlash(top+"/team-roles/gone.md")))

		syncTestWant(t, "control: everything put back", SyncTaughtSchema(w, []string{"--check"}), 1, "", "sync-taught-stale")
	})
}

// Each row of this unit names a verb this package registers, by the constant.
func TestSyncReplacedRows(t *testing.T) {
	want := map[string]string{
		"render-agent-definitions|":        "ai-dlc " + SyncAgentsVerb,
		"render-agent-definitions|--check": "ai-dlc " + SyncAgentsVerb + " --check",
		"sync-taught-schema|":              "ai-dlc " + SyncTaughtSchemaVerb,
		"sync-taught-schema|--check":       "ai-dlc " + SyncTaughtSchemaVerb + " --check",
		"sync-transient-ignore|":           "ai-dlc " + SyncIgnoreVerb,
		"sync-transient-ignore|--check":    "ai-dlc " + SyncIgnoreVerb + " --check",
		"migrate-artifact-paths|":          "ai-dlc " + SyncArtifactPathsVerb,
		"migrate-artifact-paths|--apply":   "ai-dlc " + SyncArtifactPathsVerb + " --apply",
	}
	seen := 0
	for _, r := range base.ReplacedAll() {
		name, ok := strings.CutPrefix(r.Old, "core/scripts/")
		name, isScript := strings.CutSuffix(name, "."+"sh")
		verb, mine := want[name+"|"+r.Form]
		if !ok || !isScript || !mine {
			continue
		}
		seen++
		if r.Verb != verb {
			t.Errorf("the row for %s %q names %q, want %q", r.Old, r.Form, r.Verb, verb)
		}
		if !base.StartsWithVerb(base.Names(), strings.Split(r.Verb, " ")[1:]) {
			t.Errorf("the row for %s %q names no registered verb: %q", r.Old, r.Form, r.Verb)
		}
	}
	if seen != len(want) {
		t.Errorf("%d of this unit's %d rows are registered", seen, len(want))
	}
	for _, v := range []string{SyncAgentsVerb, SyncIgnoreVerb, SyncTaughtSchemaVerb, SyncArtifactPathsVerb} {
		found := false
		for _, n := range base.Names() {
			found = found || n == v
		}
		if !found {
			t.Errorf("%q is not registered", v)
		}
	}
}

// A string escape that is the first half of a character pair with no second half after it is refused.
func TestSyncJSONHalfPair(t *testing.T) {
	for _, bad := range []string{`["\ud800"]`, `{"\ud800":1}`, `["\ud800x"]`, `["\ud800\u0041"]`, `["\ud83d"]`, `["\uDBFF"]`,
		`["\ud800\ud800\udc00"]`, `["\ud83d\\ude00"]`, `["\\\ud800"]`, `["\ud83d\ude00\ud83d"]`} {
		if v, err := syncJSONParse([]byte(bad)); err == nil {
			t.Errorf("%s: read as %+v", bad, v)
		}
	}
	for in, want := range map[string]string{
		`["\ud83d\ude00"]`: "\U0001f600",
		`["\uD83D\uDE00"]`: "\U0001f600",
		`["\\ud800"]`:      `\ud800`,
		`["\"\\ud800"]`:    `"\ud800`,
		`["\ud7ff\ue000"]`: "\ud7ff\ue000",
		// The second half alone is read, as the replacement character.
		`["\udc00"]`: "\ufffd",
	} {
		v, err := syncJSONParse([]byte(in))
		if err != nil || len(v.Items) != 1 || v.Items[0].Text != want {
			t.Errorf("%s: %+v, %v, want the text %q", in, v, err, want)
		}
	}
}

// Must-not 21: a region in which another region of either kind opens is not closed; no file is written.
func TestSyncTaughtRegionInsideRegion(t *testing.T) {
	prov := syncTestBeginLine("provenance-block", "full", "provenance-block"+".json") + "\n"
	provEnd := "<!-- END GENERATED: provenance-block -->\n"
	verdict := syncTestBeginLine(syncTaughtVerdictSlug, "example", syncTaughtVerdictFile) + "\n"
	verdictEnd := "<!-- END GENERATED: " + syncTaughtVerdictSlug + " -->\n"
	for label, text := range map[string]string{
		"a verdict region inside a provenance region": "# T\n" + prov + syncTestVerdictRegion(syncTestVerdictRender) + "PROSE\n" + provEnd,
		"a provenance region inside a verdict region": "# T\n" + verdict + syncTestProvRegion("retro-party-mode", syncTestRetroRender) + "PROSE\n" + verdictEnd,
	} {
		f := syncTaughtRegions(text, syncTestKinds(t))
		if len(f.Broken) != 1 || f.Broken[0].Rule != syncTaughtRuleUnclosed || f.Broken[0].Line != 2 || f.Next != text {
			t.Errorf("%s: broken %+v", label, f.Broken)
		}
		w, _ := basetest.World(t, basetest.Installed())
		top, _ := syncTestTaught(t, w)
		syncTestPut(t, w, top+"/team-roles/a.md", syncTestProvRegion("full", "old"))
		syncTestPut(t, w, top+"/team-roles/b.md", text)
		before := syncTestTree(t, w, "")
		for _, args := range [][]string{{"--check"}, nil} {
			res := SyncTaughtSchema(w, args)
			syncTestWant(t, label, res, 1, "", "sync-taught-stale sync-taught-unclosed")
			if last := res.Findings[len(res.Findings)-1]; last.Path != top+"/team-roles/b.md" || last.Line != 2 {
				t.Errorf("%s: named at %s:%d", label, last.Path, last.Line)
			}
		}
		if syncTestTree(t, w, "") != before {
			t.Errorf("%s: a file was written", label)
		}
	}
}

// Every line number is the line in the text as given, whatever the regions before it render to.
func TestSyncTaughtLinesAsGiven(t *testing.T) {
	text := "# T\n" + syncTestProvRegion("retro-party-mode", "old") + syncTestVerdictRegion("old")
	at := func(lines []int) {
		t.Helper()
		if len(lines) != 2 || lines[0] != 2 || lines[1] != 5 {
			t.Errorf("stale at lines %v, want 2 and 5", lines)
		}
	}
	var lines []int
	for _, n := range syncTaughtRegions(text, syncTestKinds(t)).Stale {
		lines = append(lines, n.Line)
	}
	at(lines)
	w, _ := basetest.World(t, basetest.Installed())
	top, _ := syncTestTaught(t, w)
	syncTestPut(t, w, top+"/team-roles/a.md", text)
	res := SyncTaughtSchema(w, []string{"--check"})
	syncTestWant(t, "check", res, 1, "", "sync-taught-stale sync-taught-stale")
	lines = nil
	for _, f := range res.Findings {
		lines = append(lines, f.Line)
	}
	at(lines)
}

// A rewritten file keeps its mode, and one that is a link is written where it leads and stays a link.
func TestSyncTaughtModeAndLink(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	top, _ := syncTestTaught(t, w)
	stale, current := syncTestProvRegion("retro-party-mode", "old"), syncTestProvRegion("retro-party-mode", syncTestRetroRender)
	syncTestPut(t, w, top+"/team-roles/a.md", stale)
	syncTestChmod(t, w, top+"/team-roles/a.md", 0o600)
	syncTestPut(t, w, "shared/b.md", stale)
	syncTestLink(t, w, syncTestPath(w, "shared/b.md"), top+"/team-roles/b.md")
	syncTestWant(t, "write", SyncTaughtSchema(w, nil), 0, "", "")
	for _, rel := range []string{top + "/team-roles/a.md", "shared/b.md"} {
		if got := syncTestMust(t, w, rel); got != current {
			t.Errorf("%s: %q", rel, got)
		}
	}
	if got := syncTestMode(t, w, top+"/team-roles/a.md"); got != 0o600 {
		t.Errorf("the mode is %o, want 600", got)
	}
	if !syncTestIsLink(w, top+"/team-roles/b.md") {
		t.Error("the link was replaced")
	}
	syncTestWant(t, "check after", SyncTaughtSchema(w, []string{"--check"}), 0, "", "")
}

// Must-not 31: a schema found only in the tree the program runs from renders nothing, in that tree or this one.
func TestSyncTaughtSchemaOutsideRoot(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	other, _ := basetest.World(t)
	stale := syncTestProvRegion("retro-party-mode", "old")
	top, _ := syncTestTaught(t, other)
	syncTestPut(t, other, top+"/team-roles/a.md", stale)
	syncTestPut(t, w, ".claude/team-roles/a.md", stale)
	c.SetEnv("AI_DLC_ENTRY_DIR", syncTestPath(other, "core/skills"))
	if got := base.InstallRoot(w); got != other.Root {
		t.Fatalf("the install root is %q, want %q", got, other.Root)
	}
	before, beforeOther := syncTestTree(t, w, ""), syncTestTree(t, other, "")
	for _, args := range [][]string{{"--check"}, nil} {
		syncTestWant(t, "schema outside the root", SyncTaughtSchema(w, args), 2, "", "")
	}
	if !strings.Contains(c.Stderr(), "outside the project root") {
		t.Errorf("the refusal does not say why:\n%s", c.Stderr())
	}
	if syncTestTree(t, w, "") != before || syncTestTree(t, other, "") != beforeOther {
		t.Error("a file was written")
	}
}

// Must-not 18: each example this repository carries is rendered, byte for byte, from the schema it was
// recorded with. The recorded files hold tokens where the text names what other checks reserve; the sha256
// of the bytes with the tokens put back is pinned beside them.
func TestSyncTaughtRenderRecorded(t *testing.T) {
	dir := filepath.Join("testdata", "sync_taught")
	pins, err := os.ReadFile(filepath.Join(dir, "sha256.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for _, l := range strings.Split(strings.TrimRight(string(pins), "\n"), "\n") {
		sum, name, ok := strings.Cut(l, "  ")
		if !ok {
			t.Fatalf("pin line %q", l)
		}
		sums[name] = sum
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.tok"))
	if err != nil || len(files) != 6 || len(sums) != 6 {
		t.Fatalf("%d recorded files, %d pins, want 6 of each (%v)", len(files), len(sums), err)
	}
	put := strings.NewReplacer("@@PROV-WORD@@", syncTestWord, "@@VERDICT-WORD@@", "GATE_ADJUDICATION"+"_VERDICT",
		"@@STATE-DIR@@", "_bmad"+"-output", "@@DOCS@@", "docs"+"/", "@@DOT-SH@@", "."+"sh")
	read := func(name, file string) string {
		t.Helper()
		tok, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		text := put.Replace(string(tok))
		if len(text) == 0 || syncTestSum(text) != sums[name] {
			t.Fatalf("%s: the recorded text with its tokens put back is not the pinned bytes", name)
		}
		return text
	}
	p, err := syncTaughtProvOf([]byte(read("schema:provenance-block", "provenance-block"+".json.tok")))
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"adversary-pass", "retro-party-mode", "elicitation"} {
		name := "provenance-block-" + profile
		if want, got := read(name, name+".tok"), syncTaughtProvRender(p, profile); got != want {
			t.Errorf("%s: rendered\n%s\nrecorded\n%s", name, got, want)
		}
	}
	_, got, err := syncTaughtVerdictOf([]byte(read("schema:"+syncTaughtVerdictSlug, syncTaughtVerdictFile+".tok")))
	if err != nil {
		t.Fatal(err)
	}
	name := syncTaughtVerdictSlug + "-example"
	if want := read(name, name+".tok"); got != want {
		t.Errorf("%s: rendered\n%s\nrecorded\n%s", name, got, want)
	}
}
