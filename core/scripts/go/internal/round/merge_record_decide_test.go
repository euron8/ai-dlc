package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/shard"
)

func TestMergeRecordNames(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for name, want := range map[string]string{
		"1-1-qa-validation-0123456789ab": "1-1", "B1-qa-validation-0123456789ab-p2": "B1",
		"1-qa-validation-0123456789ab-p2-qa-validation-0123456789ab-p3": "1-qa-validation-0123456789ab-p2",
		"1-1-qa-validation-0123456789ac":                                "!", "1-1-code-review-0123456789ab": "!", "1-1-qa-validation-0123456789abc": "!",
		// a pass suffix must be digits
		"1-1-qa-validation-0123456789ab-p10": "1-1", "1-1-qa-validation-0123456789ab-p": "!", "1-1-qa-validation-0123456789ab-pfoo": "!",
		"1-1-qa-validation-0123456789ab-p-2": "!", "1-1-qa-validation-0123456789ab-p+2": "!", "1-1-qa-validation-0123456789ab-p2x": "!",
	} {
		got, ok := mergeRecordShardIndex(name, sha)
		if !ok {
			got = "!"
		}
		if got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"1-1-qa-validation.md": "1-1", "1-1-qa-validation-p2.md": "1-1", "-qa-validation.md": "", "-qa-validation-p2.md": "",
		"1-1-qa-validation": "", "1-1-code-review.md": "", "1-1-qa-validation-2.md": "",
		"1-1-qa-validation-p10.md": "1-1", "1-1-qa-validation-p.md": "", "1-1-qa-validation-pfoo.md": "", "1-1-qa-validation-p-2.md": "", "1-1-qa-validation-p2x.md": "",
	} {
		if got := mergeRecordFileIndex(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// Must-not 34
func TestMergeRecordRunParse(t *testing.T) {
	a, ok := mergeRecordRunParse([]string{"t", "--dir", "a", "--frozen", "f", "--dir", "b", "--", "--dir", "x"})
	if !ok || a.target != "t" || a.dir != "b" || a.frozen != "f" || strings.Join(a.argv, " ") != "--dir x" {
		t.Errorf("%+v %v", a, ok)
	}
	for _, args := range []string{"", " ", "t", "t --", "t x -- y", "t --dir", "t --dir  -- y", "t --sha f -- y"} {
		if a, ok := mergeRecordRunParse(strings.Split(args, " ")); ok {
			t.Errorf("%q was taken: %+v", args, a)
		}
	}
	for dir, out := range map[string]bool{"": false, "a/b": false, "a..b": false, "/a": true, "..": true, "a/..": true, "a/../b": true} {
		if mergeRecordRunDirOut(dir) != out {
			t.Errorf("--dir %q", dir)
		}
	}
}

// Must-not 34
func TestMergeRecordRunSummary(t *testing.T) {
	for _, c := range []struct{ name, output, want string }{
		{"pytest", "x.py::test_a PASSED [ 50%]\n\x1b[32m===== \x1b[1m3 passed\x1b[0m, 1 failed in 1.20s =====\x1b[0m\n9 failed\n", "3 passed, 1 failed in 1.20s"},
		{"pytest runs twice", "=== 1 passed in 1s ===\n=== 2 passed in 1s ===\n", "2 passed in 1s"},
		{"vitest", " \x1b[2mTest Files \x1b[22m 2 passed (2)\r\n      Tests  7 passed (7)\r\n   Duration 1s\r\n", "Test Files  2 passed (2); Tests  7 passed (7)"},
		{"vitest, no Tests line below", "Test Files  2 passed\n\nTests  7 passed\n", "Test Files  2 passed"},
		{"another runner", "\x1b]0;4 failed\x07go\nTests: 12 PASSED, 0 failed\ndone\n", "Tests: 12 PASSED, 0 failed"},
		{"no newline at the end", "3 errors", "3 errors"},
		{"one test's progress alone", "a PASSED 1 passed [ 10%]\nx::y 1 passed\n", ""},
		{"no count", "all passed\n3 passedly\n", ""},
		{"nothing", "", ""},
	} {
		got, ok := mergeRecordRunSummary([]byte(c.output))
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q %v, want %q", c.name, got, ok, c.want)
		}
	}
}

// Must-not 34
func TestMergeRecordRunQuote(t *testing.T) {
	for want, argv := range map[string][]string{
		"pytest -m 'a and b' tests/x.py::t": {"pytest", "-m", "a and b", "tests/x.py::t"},
		`a '' 'it'\''s' '$HOME'`:            {"a", "", "it's", "$HOME"},
		"'x y'":                             {"x\ny"},
		"'t u'":                             {"t\tu"},
		"A_z.9/=:,+@-":                      {"A_z.9/=:,+@-"},
	} {
		got := mergeRecordRunInvocation(argv)
		if got != want {
			t.Errorf("%q: %s, want %s", argv, got, want)
		}
	}
	if got := mergeRecordRunNorm("`== 3  passed\tin 1s ==`\r"); got != "3 passed in 1s" {
		t.Errorf("norm: %q", got)
	}
	if mergeRecordRunNorm("3 passed") == mergeRecordRunNorm("3passed") {
		t.Error("two results compare as one")
	}
}

// Must-not 25, 32
func TestMergePathDecisions(t *testing.T) {
	for _, c := range []struct{ p, want string }{
		{"a/b", "/c/a/b"}, {"./a/b//", "/c/a/b"}, {".", "/c"}, {"./", "/c"}, {"/x/", "/x"}, {"a/../b", "/c/a/../b"}, {"../b", "/c/../b"},
	} {
		if got := mergePathSpelled("/c", c.p); got != c.want {
			t.Errorf("spelled %q: %q", c.p, got)
		}
	}
	if got := mergePathUp("/a/b/c/d", 2); got != "/a/b" {
		t.Errorf("up: %q", got)
	}
	if got := mergePathUp("/a", 3); got != "" {
		t.Errorf("up past the root: %q", got)
	}
	for p, want := range map[string]string{"a": ".", "a/b": "a", "/a": "/", "a//b/": "a", "./a": "."} {
		if got := mergePathDirname(p); got != want {
			t.Errorf("dirname %q: %q", p, got)
		}
	}
	for dir, want := range map[string]string{"x/s12": "12", "s1/": "1", "x/s": "", "x/s2x": "", "x/12": "", "x/S1": "", "s1/x": "", ".": ""} {
		if got, ok := mergePathReviewSprint(dir); got != want || ok != (want != "") {
			t.Errorf("sprint of %q: %q %v", dir, got, ok)
		}
	}
	const slot = mergePathReviews + "s4/"
	for rel, want := range map[string]string{
		slot + "shards/x": "4", slot + "shards/": "", slot + "shards": "", slot + "shards/x/y": "", slot + "other/x": "",
		mergePathReviews + "s4a/shards/x": "", "x/" + slot + "shards/x": "",
	} {
		if got, ok := mergePathShardSprint(rel); got != want || ok != (want != "") {
			t.Errorf("slot of %q: %q %v", rel, got, ok)
		}
	}
	for _, c := range []struct {
		l, p string
		ok   bool
	}{{"/a/s1", "/b/s1", true}, {"/a/x", "/b/y", true}, {"/a/s1", "/a/s2", false}, {"/a/s1", "/a/x", false}, {"/a/x", "/a/s1", false}} {
		if got := mergePathTwoSprints(c.l, c.p); (got == "") != c.ok {
			t.Errorf("%s, %s: %q", c.l, c.p, got)
		}
	}
	if !strings.Contains(mergePathNoSlotText("w", "g", "r"), "ai-dlc "+shard.PartDiffMapVerb+", then ") {
		t.Error("the remedy does not name the partition verb")
	}
}

// Must-not 27, 42
func TestMergeEraDecisions(t *testing.T) {
	old := "- column-0 `Canonical result:` copied from `--" + "record-run`, alone"
	for text, held := range map[string]bool{old: true, "x " + MergeRunSentinel + " y": true, "column-0 `Canonical result:` copied by hand": false, "": false} {
		if got := mergeEraOf([]byte(text), mergeEraRunSentinels...); (got == mergeEraHeld) != held {
			t.Errorf("%q: %s", text, got)
		}
	}
	has, not := []byte("x S y"), []byte("x")
	for _, c := range []struct {
		installed []byte
		at        mergeEraRole
		base      bool
		want      string
	}{
		{has, mergeEraRole{Found: true, Text: not, At: "p"}, false, mergeEraByRole},
		{has, mergeEraRole{Found: true, Text: not, At: "p"}, true, mergeEraLegacy},
		{not, mergeEraRole{Found: true, Text: has, At: "p"}, true, mergeEraByBase},
		{not, mergeEraRole{}, false, mergeEraAbsent},
		{not, mergeEraRole{Found: true, Text: has, At: "p"}, false, mergeEraByBase},
		{not, mergeEraRole{Found: true, Text: not, At: "p"}, false, mergeEraLegacy},
	} {
		if got := mergeEraSerial(c.installed, c.at, c.base, "S"); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}
