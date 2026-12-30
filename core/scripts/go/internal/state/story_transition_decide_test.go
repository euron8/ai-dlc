package state

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Must-not 14, 34
func TestStoryTransitionParse(t *testing.T) {
	four := []string{"s9-1-2", "in-progress", "review", "dev"}
	with := func(more ...string) []string { return append(append([]string(nil), four...), more...) }
	for _, args := range [][]string{nil, {"a"}, four[:3]} {
		if _, usage, _ := storyTransitionParse(args); !usage {
			t.Errorf("%q: no usage", args)
		}
	}
	base := storyTransitionCall{Story: "s9-1-2", From: "in-progress", To: "review", Teammate: "dev"}
	for _, c := range []struct {
		name string
		args []string
		edit func(c *storyTransitionCall)
	}{
		{"the four", four, func(*storyTransitionCall) {}},
		{"no seam", with("--no-seam"), func(c *storyTransitionCall) { c.NoSeam = true }},
		{"both options, either order", with("--worktree", "d", "--no-seam"), func(c *storyTransitionCall) { c.NoSeam, c.Worktree = true, "d" }},
		{"a hyphen further in", with("--worktree", "./-d"), func(c *storyTransitionCall) { c.Worktree = "./-d" }},
		{"ops, an option word among them", with("--", "--set", "a", "--no-seam"), func(c *storyTransitionCall) { c.Ops = []string{"--set", "a", "--no-seam"} }},
		{"no op after --", with("--"), func(c *storyTransitionCall) { c.Ops = []string{} }},
		{"a second --", with("--", "--activity", "--"), func(c *storyTransitionCall) { c.Ops = []string{"--activity", "--"} }},
	} {
		want := base
		c.edit(&want)
		if got, usage, bad := storyTransitionParse(c.args); usage || bad != "" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v %q, want %+v", c.name, got, usage, bad, want)
		}
	}
	if _, _, bad := storyTransitionParse([]string{"1.2", "any.word", "Other_word", "dev-1"}); bad != "" {
		t.Errorf("odd status words: %q", bad)
	}
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a space", []string{"1.2", "in progress", "review", "dev"}, "is not a plain token"},
		{"an empty word", []string{"1.2", "", "review", "dev"}, "is not a plain token"},
		{"a letter outside ASCII", []string{"1.2", "r\u00e9view", "review", "dev"}, "is not a plain token"},
		{"a line break", []string{"1.2", "a", "b", "dev\n"}, "is not a plain token"},
		{"no directory", with("--worktree"), "--worktree needs a directory"},
		{"an empty directory", with("--worktree", ""), "--worktree needs a directory"},
		{"a directory that opens with a hyphen", with("--worktree", "-d"), "opens with a hyphen"},
		{"ops with no --", with("--set", "a", "b"), "follow a literal --; got '--set'"},
		{"the writer's help", with("--", "--help"), "writes no row"},
		{"the writer's help, short", with("--", "--open-item", "x", "-h"), "writes no row"},
		{"another snapshot", with("--", "--snapshot", "x"), "another file"},
	} {
		if _, usage, bad := storyTransitionParse(c.args); usage || !strings.Contains(bad, c.want) {
			t.Errorf("%s: %v %q, want %q", c.name, usage, bad, c.want)
		}
	}
}

// Must-not 11: the path git is given is judged, not the directory it is given for.
func TestStoryTransitionPattern(t *testing.T) {
	for file, want := range map[string]bool{
		"d/story-1-1-a.md": false, "d/a:b.md": false, "/w[1]/d/a.md": false, "d/a{b}(c)!^.md": false, "d/:a.md": false,
		"d/a*.md": true, "d/a?.md": true, "d/[x.md": true, "d/x].md": true, `d/a\b.md`: true, ":d/a.md": true, "/w[1]/:a.md": true, "/w[1]/d*/a.md": true, "/v[1]/a.md": true,
	} {
		if got := storyTransitionPattern("/w[1]", file); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
}

// Must-not 12
func TestStoryTransitionPick(t *testing.T) {
	entries := []storyTransitionEntry{
		{"alpha", "p/story-1-10-ten.md"},
		{"beta", "p/story-1-1.md"},
		{"gamma", "p/story-1-2-two.md"},
		{"s9-1-3", "p/story-7-7.md"},
		{"1-4", ""},
		{"twin-a", "p/story-2-1-a.md"},
		{"twin-b", "p/story-2-1-b.md"},
		{"odd", "p/story-3-1x.md"},
		{"same", "p/story-5-1.md"},
		{"same", "p/story-5-2.md"},
	}
	for id, want := range map[string]string{
		"1.1": "beta", "1-1": "beta", "s9-1-1": "beta", "s09-1-1": "beta",
		"1.10": "alpha", "1.2": "gamma", "s9-1-2": "gamma", "gamma": "gamma",
		"s9-1-3": "s9-1-3", // the key itself, before any reading of it as an index
	} {
		if got, bad := storyTransitionPick(id, 9, entries); bad != "" || got.Key != want {
			t.Errorf("%s: %q %q, want %q", id, got.Key, bad, want)
		}
	}
	for id, want := range map[string]string{
		"1.3":      "matches no entry", // held only by the entry whose key opens with a sprint
		"3.1":      "matches no entry",
		"s8-1-1":   "is of sprint 8 and the implementation view is of sprint 9",
		"2.1":      "matches more than one entry",
		"same":     "matches more than one entry",
		"1-4":      "does not resolve to one story file",
		"nowhere":  "is no entry key and not an",
		"1":        "is no entry key and not an",
		"1.1.1":    "matches no entry",
		"1-1-1":    "matches no entry",
		"-1-1":     "is no entry key and not an",
		"S9-1-1":   "is no entry key and not an",
		"Gamma":    "is no entry key and not an",
		"s9-1-1-1": "matches no entry",
	} {
		if got, bad := storyTransitionPick(id, 9, entries); !strings.Contains(bad, want) || got.Key != "" {
			t.Errorf("%s: %q %q, want %q", id, got.Key, bad, want)
		}
	}
}

// Must-not 10
func TestStoryTransitionSeamTable(t *testing.T) {
	for _, c := range []struct{ mode, excluded, want string }{
		{"safe-seam", "", "SEAM-C: FIRE"},
		{"safe-seam", "A,B", "SEAM-C: FIRE"},
		{"safe-seam", "CC,AC", "SEAM-C: FIRE"},
		{"safe-seam", "C", "SEAM-C: CONTINUE Seam C is in AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED"},
		{"safe-seam", "A, C ,B", "SEAM-C: CONTINUE Seam C is in AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED"},
		{"safe-seam", "A,\tC\n", "SEAM-C: CONTINUE Seam C is in AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED"},
		{"deploy-only", "", "SEAM-C: CONTINUE mode deploy-only reaches Seam A only"},
		{"", "", "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='')"},
		{"off", "", "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='off')"},
		{"Safe-Seam", "", "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='Safe-Seam')"},
		{"safe-seam ", "", "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='safe-seam ')"},
		{"x\nSEAM-C: FIRE", "", `SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE="x\nSEAM-C: FIRE")`},
	} {
		line, seam := storyTransitionSeam(c.mode, c.excluded, true)
		if line != c.want || (seam == "fire") != (c.want == "SEAM-C: FIRE") {
			t.Errorf("%q %q: %q %q, want %q", c.mode, c.excluded, line, seam, c.want)
		}
	}
	if line, seam := storyTransitionSeam("safe-seam", "", false); line != "SEAM-C: CONTINUE settings file unreadable" || seam != "continue" {
		t.Errorf("unreadable: %q %q", line, seam)
	}
}

// Must-not 10
func TestStoryTransitionSettings(t *testing.T) {
	const m, x = storyTransitionModeKey, storyTransitionExcludedKey
	const env = `"env":{"` + m + `":"safe-seam"}`
	// nested is a readable text whose deepest value stands n levels deep.
	nested := func(n int) string {
		return "{" + env + `,"z":` + strings.Repeat("[", n-1) + strings.Repeat("]", n-1) + "}"
	}
	// objects is that text with objects alone, and mixed with arrays and objects in turn.
	objects := func(n int) string {
		return "{" + env + `,"z":` + strings.Repeat(`{"a":`, n-1) + "1" + strings.Repeat("}", n-1) + "}"
	}
	mixed := func(n int) string {
		open, shut := "", ""
		for i := 1; i < n; i++ {
			if i%2 == 1 {
				open, shut = open+"[", "]"+shut
			} else {
				open, shut = open+`{"a":`, "}"+shut
			}
		}
		return "{" + env + `,"z":` + open + "1" + shut + "}"
	}
	for _, c := range []struct {
		text, mode, excluded string
		ok                   bool
	}{
		{`{"env":{"` + m + `":"safe-seam","` + x + `":"C"}}`, "safe-seam", "C", true},
		{`{"env":{"` + m + `":"off","` + m + `":"safe-seam"}}`, "safe-seam", "", true},
		{`{"env":{"` + m + `":"safe-seam"},"env":{}}`, "", "", true},
		{`{"ENV":{"` + m + `":"safe-seam"}}`, "", "", true},
		{`{"env":{"` + strings.Replace(m, "MODE", "mode", 1) + `":"safe-seam"}}`, "", "", true},
		{`{"env":{"` + m + `":null}}`, "", "", true},
		{`{"env":null}`, "", "", true},
		{`{}`, "", "", true},
		{`{"env":{"` + m + `":"safe-seam","` + x + `":["C"]}}`, "", "", false},
		{`{"env":{"` + m + `":["safe-seam"]}}`, "", "", false},
		{`{"env":{"` + m + `":5}}`, "", "", false},
		{`{"env":["safe-seam"]}`, "", "", false},
		{`{"env":{"` + m + `":"safe-seam"},}`, "", "", false},
		{`{"env":{"` + m + `":"safe-seam"}} more`, "", "", false},
		{`[]`, "", "", false},
		{`null`, "", "", false},
		{``, "", "", false},
		// A high surrogate with no low one behind it, wherever it stands.
		{`{"z":"\ud800",` + env + `}`, "", "", false},
		{`{"z":"\uD83D...",` + env + `}`, "", "", false},
		{`{"z":"\ud800x",` + env + `}`, "", "", false},
		{`{"z":"\ud800\n",` + env + `}`, "", "", false},
		{`{"z":"\ud800\u0041",` + env + `}`, "", "", false},
		{`{"z":"\ud800\ue000",` + env + `}`, "", "", false},
		{`{"z":"\udbff",` + env + `}`, "", "", false},
		{`{"z":"\ud800\ud800",` + env + `}`, "", "", false},
		{`{"z":"\udc00\ud800",` + env + `}`, "", "", false},
		{`{"z":"\ud83d\ude00\ud83d",` + env + `}`, "", "", false},
		{`{"\ud800":1,` + env + `}`, "", "", false},
		{`{` + env + `,"z":[{"a":"\ud800"}]}`, "", "", false},
		{`{"env":{"z":"\ud800","` + m + `":"safe-seam"}}`, "", "", false},
		{`{"env":{"` + m + `":"safe-seam","` + x + `":"C\ud83d"}}`, "", "", false},
		{`{"z":"\udc00",` + env + `}`, "safe-seam", "", true},
		{`{"z":"\ud83d\ude00",` + env + `}`, "safe-seam", "", true},
		{`{"z":"\uDBFF\uDFFF",` + env + `}`, "safe-seam", "", true},
		{`{"z":"\ud7ff\ue000",` + env + `}`, "safe-seam", "", true},
		{`{"z":"\\ud800",` + env + `}`, "safe-seam", "", true},
		{`{"z":"\\\ud800",` + env + `}`, "", "", false},
		// Bytes that are no text.
		{`{"z":"` + "\xff" + `",` + env + `}`, "", "", false},
		{`{"z":"` + "a\xc3" + `",` + env + `}`, "", "", false},
		{`{` + env + `}` + "\x00", "", "", false},
		{`{"z":"` + "a\x00b" + `",` + env + `}`, "", "", false},
		{`{"z":"` + "\u00e9 \u2014 \ufffd" + `",` + env + `}`, "safe-seam", "", true},
		// The depth, and brackets that are text.
		{nested(128), "safe-seam", "", true},
		{nested(129), "", "", false},
		{nested(200), "", "", false},
		{objects(128), "safe-seam", "", true},
		{objects(129), "", "", false},
		{objects(200), "", "", false},
		{mixed(128), "safe-seam", "", true},
		{mixed(129), "", "", false},
		{`{"z":` + strings.Repeat(`{"a":`, 126) + `[1]` + strings.Repeat(`}`, 126) + `,` + env + `}`, "safe-seam", "", true},
		{`{"z":` + strings.Repeat(`[{"a":`, 86) + `1` + strings.Repeat(`}]`, 86) + `,` + env + `}`, "", "", false},
		{`{"z":` + strings.Repeat(`[{"a":`, 99) + `1` + strings.Repeat(`}]`, 99) + `,` + env + `}`, "", "", false},
		{`{"env":{"` + m + `":"safe-seam","z":` + strings.Repeat(`{"a":`, 150) + `1` + strings.Repeat(`}`, 150) + `}}`, "", "", false},
		{nested(250), "", "", false},
		{nested(260), "", "", false},
		{nested(9000), "", "", false},
		{`{"z":` + strings.Repeat(`{"a":`, 259) + `1` + strings.Repeat(`}`, 259) + `,` + env + `}`, "", "", false},
		{`{"z":"\"` + strings.Repeat("[{", 300) + `",` + env + `}`, "safe-seam", "", true},
		{`{"z":[` + strings.Repeat("[],{},", 300) + `1],` + env + `}`, "safe-seam", "", true},
	} {
		mode, excluded, ok := storyTransitionSettings([]byte(c.text))
		if ok != c.ok || ok && (mode != c.mode || excluded != c.excluded) {
			t.Errorf("%.120s: %q %q %v", c.text, mode, excluded, ok)
		}
	}
}

func TestStoryTransitionUndo(t *testing.T) {
	for wt, want := range map[string]string{
		"/x/wt":       "git -C '/x/wt' checkout -- a b",
		"/x/it's a/w": `git -C '/x/it'\''s a/w' checkout -- a b`,
	} {
		if got := storyTransitionUndo(wt, []string{"a", "b"}); got != want {
			t.Errorf("%s: %s, want %s", wt, got, want)
		}
	}
}

// A view is the derive's own only when it read what the status judged and its write still stands.
func TestStoryTransitionOthers(t *testing.T) {
	views := []string{"i", "p"}
	had := map[string]string{"i": "one", "p": "one"}
	for _, c := range []struct {
		name    string
		now     map[string]string
		derived []record.SprintDerived
		want    string
	}{
		{"nothing written", had, nil, ""},
		{"both written", map[string]string{"i": "two", "p": "two"}, []record.SprintDerived{{Path: "i", Was: "one", Data: "two"}, {Path: "p", Was: "one", Data: "two"}}, ""},
		{"one written, the other untouched", map[string]string{"i": "two", "p": "one"}, []record.SprintDerived{{Path: "i", Was: "one", Data: "two"}}, ""},
		{"an edit before the derive read it", map[string]string{"i": "one", "p": "two+"}, []record.SprintDerived{{Path: "p", Was: "one+", Data: "two+"}}, "p"},
		{"an edit after the derive wrote it", map[string]string{"i": "one", "p": "two+"}, []record.SprintDerived{{Path: "p", Was: "one", Data: "two"}}, "p"},
		{"an edit of a view not written", map[string]string{"i": "two", "p": "one+"}, []record.SprintDerived{{Path: "i", Was: "one", Data: "two"}}, "p"},
		{"a view taken away", map[string]string{"i": "one"}, nil, "p"},
		{"both edited", map[string]string{"i": "x", "p": "x"}, nil, "i p"},
	} {
		if got := strings.Join(storyTransitionOthers(views, had, c.now, c.derived), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if said := storyTransitionMixed("/w", views, []string{"p"}, []string{"i"}, nil); !strings.Contains(said, "something else wrote p while") || !strings.Contains(said, "this call wrote i and did not commit it") || !strings.Contains(said, "git -C '/w' diff HEAD -- i p") || strings.Contains(said, "checkout") {
		t.Errorf("%q", said)
	}
	if said := storyTransitionMixed("/w", views, nil, nil, errors.New("no leave")); !strings.Contains(said, "is not known (no leave)") || strings.Contains(said, "checkout") {
		t.Errorf("%q", said)
	}
}

// An id names the file whose index is the id's, whole: no index names a file of a longer one.
func TestStoryTransitionPickIndex(t *testing.T) {
	t.Parallel()
	entries := []storyTransitionEntry{
		{"one", "p/story-1-greet.md"},
		{"fa", "p/story-2-2fa.md"},
		{"factor", "p/story-3-2-factor-auth.md"},
		{"deep", "p/story-4-1-2.md"},
	}
	for id, want := range map[string]string{"s8-1": "one", "s8-2": "fa", "s8-3-2": "factor", "3.2": "factor", "s8-4-1-2": "deep", "4.1.2": "deep"} {
		if got, bad := storyTransitionPick(id, 8, entries); bad != "" || got.Key != want {
			t.Errorf("%s: %q %q, want %q", id, got.Key, bad, want)
		}
	}
	for _, id := range []string{"s8-2-2", "2-2", "s8-4-1", "4-1", "s8-3", "8-1"} {
		if got, bad := storyTransitionPick(id, 8, entries); !strings.Contains(bad, "matches no entry") || got.Key != "" {
			t.Errorf("%s: %q %q", id, got.Key, bad)
		}
	}
}
