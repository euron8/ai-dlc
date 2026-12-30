package record

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func TestSprintTimeOK(t *testing.T) {
	for s, want := range map[string]bool{
		"2026-10-29T09:36:22Z": true, "2026-12-31T23:59:59Z": true, "0000-01-01T00:00:00Z": true,
		"2026-13-01T00:00:00Z": false, "2026-00-01T00:00:00Z": false, "2026-01-32T00:00:00Z": false, "2026-01-00T00:00:00Z": false,
		"2026-01-01T24:00:00Z": false, "2026-01-01T00:60:00Z": false, "2026-01-01T00:00:60Z": false,
		"2026-01-01T00:00:00": false, "2026-01-01T00:00:00z": false, "2026-01-01 00:00:00Z": false, "2026-01-01T00:00:00+00": false,
		"2026-1-01T00:00:00Z": false, "2026-01-01T00:00:00Z ": false, "\u0662026-01-01T00:00:00Z": false, "": false,
	} {
		if SprintTimeOK(s) != want {
			t.Errorf("time %q", s)
		}
	}
}

func TestSprintSetKey(t *testing.T) {
	for name, want := range map[string]string{
		"story-4-1-903b-w.md": "story-3-4-1", "story-4-login.md": "story-3-4", "story-4.md": "story-3-4", "story-3-3.md": "story-3-3-3",
		"story-login.md": "", "story-4login.md": "", "story-4.txt": "", "xstory-4.md": "", "story--4.md": "",
	} {
		if got := sprintSetKey(3, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		// The index read back finds the file, as every other reader of an index does.
		if want != "" && len(sprintIndexFiles([]string{name}, strings.TrimPrefix(want, "story-3-"))) != 1 {
			t.Errorf("%s: its index does not find it", name)
		}
	}
}

func TestSprintSetArgs(t *testing.T) {
	for line, want := range map[string]bool{
		"--planned-close x": true, "--story a --add": true, "--story a --deferred-acs x": true, "--story a --clear-ac x": true,
		"--story a --add --key k --deferred-acs x --planned-close y --sprint 3 --root d": true, "--story a --clear-ac x --planned-close y": true,
		"--story a --clear-ac x --listed-in-error": true, "--story a --listed-in-error": false, "--story a --add --listed-in-error": false,
		"--story a --add --refile": true, "--story a --add --refile --key k": true, "--story a --refile": false, "--story a --add --refile --refile": false,
		"--story a --deferred-acs x --refile": false, "--story a --deferred-acs x --listed-in-error": false, "--story a --clear-ac x --listed-in-error --listed-in-error": false,
		"": false, "--sprint 3": false, "--story a": false, "--story a --planned-close x": false, "--add": false, "--deferred-acs x": false,
		"--clear-ac x": false, "--key k --story a --deferred-acs x": false, "--story a --add --clear-ac x": false,
		"--story a --deferred-acs x --clear-ac y": false, "--story a --clear-ac x --clear-ac y": false, "--story a --add --add": false,
		"--planned-close x --sprint 3x": false, "--planned-close": false, "word --planned-close x": false,
		"--variant x": true, "--variant x --planned-close y --sprint 3 --root d": true, "--story a --add --variant x": true,
		"--story a --variant x": false, "--variant": false, "--variant x --variant y": false,
	} {
		if _, ok := sprintSetArgs(strings.Fields(line)); ok != want {
			t.Errorf("%q: %v", line, ok)
		}
	}
	if _, ok := sprintSetArgs([]string{"--planned-close", "x", "--root", ""}); ok {
		t.Error("an empty --root was taken")
	}
}

func TestSprintSetAcs(t *testing.T) {
	s := schemaOf(t)
	for value, want := range map[string]string{"AC5": "AC5", "AC5,AC6.1": "AC5 AC6.1", "AC6,AC5": "AC6 AC5", "none": ""} {
		if ids, why := sprintSetAcs(s, value); why != "" || strings.Join(ids, " ") != want {
			t.Errorf("%q: %q %s", value, ids, why)
		}
	}
	for _, value := range []string{"", ",", "AC5,", "AC5, AC6", "AC5,AC5", "AC5,none", "none,AC5", "None", "[AC5]", "AC\u00e9", "AC5\nx", "AC5\x00", "AC\xff"} {
		if _, why := sprintSetAcs(s, value); why == "" {
			t.Errorf("%q was taken", value)
		}
	}
}

const (
	setTime  = "2026-12-31T10:00:00Z"
	setTop   = "sprint: 3\nstatus: in_progress\n"
	setFile  = "story-1-a.md"
	setRel   = "_bmad-output/planning-artifacts/s3/stories/" + setFile
	setHead  = setTop + "stories:\n"
	setOne   = "  story-3-1:\n    status: review\n    file: " + setRel + "\n"
	setTwo   = "  story-3-2:\n    status: done\n    file: story-2-b.md\n"
	setAdded = "  story-3-1:\n    status: draft\n    file: " + setRel + "\n"
)

// setPlan decides over views given as text; "" is a view that is not there. An entry leads to the file it names.
func setPlan(t *testing.T, impl, plan string, ask sprintSetAsk) sprintSetPlan {
	t.Helper()
	s := schemaOf(t)
	var views []sprintStoryView
	for i, text := range []string{impl, plan} {
		v := sprintStoryView{View: SprintViews[i], Path: SprintViews[i] + ".yaml", There: text != ""}
		if v.There {
			v.File = sprintParseFile(s, []byte(text))
		}
		views = append(views, v)
	}
	ask.Sprint, ask.Stories = 3, s.StoriesDir(3)
	if ask.Status == "" {
		ask.Status = "draft"
	}
	return sprintSetDecide(s, views, ask, func(view string, e SprintEntry) (string, []string, bool) {
		one := e.Fields["file"]
		if strings.HasPrefix(one, "#") {
			one = "" // a comment where the way would be
		}
		return one, nil, one != "" && path.Base(one) == ask.Name
	})
}

func setAdd(a sprintSetAsk) sprintSetAsk {
	a.Add, a.Story, a.Name = true, setFile, setFile
	return a
}

func setAcs(ids ...string) sprintSetAsk {
	return sprintSetAsk{Story: setFile, Name: setFile, HasAcs: true, Acs: ids}
}

func setClear(id string) sprintSetAsk {
	return sprintSetAsk{Story: setFile, Name: setFile, Clear: id}
}

// Each row is one view's text and either its exact bytes afterwards or a part of the refusal.
func TestSprintSetOneView(t *testing.T) {
	planned := sprintSetAsk{Planned: setTime}
	routed := sprintSetAsk{Variant: "bug"}
	line := "planned_close: " + setTime + "\n"
	with := func(more string) string { return setHead + setOne + more + setTwo }
	refile := setAdd(sprintSetAsk{Refile: true})
	house := "sprint_2_housekeeping:\n  envelope_status: done\n  closure_evidence: \"x\"\n"
	for _, tc := range []struct {
		name, was string
		ask       sprintSetAsk
		want      string // the new text; the old one for a run that writes nothing
		refused   string
	}{
		// The planned close.
		{name: "added after the status", was: setTop + "stories:\n", ask: planned, want: setTop + line + "stories:\n"},
		{name: "added after a status with a comment", was: "status: active # x\nsprint: 3\n", ask: planned, want: "status: active # x\n" + line + "sprint: 3\n"},
		{name: "added, no final newline", was: "sprint: 3\nstatus: active", ask: planned, want: "sprint: 3\nstatus: active\nplanned_close: " + setTime},
		{name: "replaced", was: setTop + "planned_close: 2026-01-01T00:00:00Z\nname: x\n", ask: planned, want: setTop + line + "name: x\n"},
		{name: "replaced, quoted, the comment stays", was: setTop + "planned_close: \"2026 # x\"   # the end\n", ask: planned, want: setTop + "planned_close: " + setTime + " # the end\n"},
		{name: "a tab before the comment", was: setTop + "planned_close: " + setTime + "\t# x\n", ask: planned, want: setTop + "planned_close: " + setTime + " # x\n"},
		{name: "an empty one", was: setTop + "planned_close:\n", ask: planned, want: setTop + line},
		{name: "a malformed one", was: setTop + "planned_close: \"soon\n", ask: planned, want: setTop + line},
		{name: "text after the time", was: setTop + "planned_close: " + setTime + "# x\n", ask: planned, want: setTop + line},
		{name: "there already", was: setTop + line, ask: planned, want: setTop + line},
		{name: "there already with a comment", was: setTop + "planned_close: " + setTime + "  # x\n", ask: planned, want: setTop + "planned_close: " + setTime + "  # x\n"},
		{name: "twice", was: setTop + line + line, ask: planned, refused: "on lines 3 and 4"},
		{name: "an indented one is another key", was: setTop + "x:\n  planned_close: soon\n", ask: planned, want: setTop + line + "x:\n  planned_close: soon\n"},
		{name: "no status line", was: "sprint: 3\n", ask: planned, refused: "no top-level `status:` line"},
		{name: "no status line, but the field", was: "sprint: 3\nplanned_close: x\n", ask: planned, want: "sprint: 3\n" + line},
		{name: "a carriage return alone", was: "sprint: 3\rstatus: active\r", ask: planned, refused: "carriage return alone"},
		{name: "carriage returns and line feeds", was: "sprint: 3\r\nstatus: active\r\nx: 1\n", ask: planned, want: "sprint: 3\r\nstatus: active\r\nplanned_close: " + setTime + "\r\nx: 1\n"},

		// The variant.
		{name: "variant added after the status", was: setTop + "stories:\n", ask: routed, want: setTop + "variant: bug\nstories:\n"},
		{name: "variant replaced, the comment stays", was: setTop + "variant: carry-over   # routed\nname: x\n", ask: routed, want: setTop + "variant: bug # routed\nname: x\n"},
		{name: "variant there already, with a comment", was: setTop + "variant: bug  # x\n", ask: routed, want: setTop + "variant: bug  # x\n"},
		{name: "variant twice", was: setTop + "variant: full\nvariant: bug\n", ask: routed, refused: "`variant:` stands at column 0 on lines 3 and 4"},
		{name: "an indented variant is another key", was: setTop + "x:\n  variant: full\n", ask: routed, want: setTop + "variant: bug\nx:\n  variant: full\n"},
		{name: "variant, no status line", was: "sprint: 3\n", ask: routed, refused: "no top-level `status:` line to write `variant:` after"},
		{name: "variant, no status line, but the field", was: "sprint: 3\nvariant: full\n", ask: routed, want: "sprint: 3\nvariant: bug\n"},
		{name: "variant added in CRLF", was: "sprint: 3\r\nstatus: active\r\nx: 1\r\n", ask: routed, want: "sprint: 3\r\nstatus: active\r\nvariant: bug\r\nx: 1\r\n"},
		{name: "variant replaced in CRLF", was: "sprint: 3\r\nstatus: active\r\nvariant: full\r\n", ask: routed, want: "sprint: 3\r\nstatus: active\r\nvariant: bug\r\n"},
		{name: "variant and the planned close", was: setTop + "name: x\n", ask: sprintSetAsk{Planned: setTime, Variant: "bug"}, want: setTop + "variant: bug\n" + line + "name: x\n"},

		// A new entry.
		{name: "under the comments that roll writes", was: sprintEnvelope(3, "n", "", ""), ask: setAdd(sprintSetAsk{}), want: sprintEnvelope(3, "n", "", "") + setAdded},
		{name: "after the last entry, before the next key", was: setHead + setTwo + "    notes: |\n      long: text\n\n# about the close\n" + house, ask: setAdd(sprintSetAsk{}),
			want: setHead + setTwo + "    notes: |\n      long: text\n" + setAdded + "\n# about the close\n" + house},
		{name: "at the file's indents", was: setHead + "    a:\n          status: done\nx: 1\n", ask: setAdd(sprintSetAsk{}),
			want: setHead + "    a:\n          status: done\n    story-3-1:\n          status: draft\n          file: " + setRel + "\nx: 1\n"},
		{name: "after an entry with no field", was: setHead + "   a:\n", ask: setAdd(sprintSetAsk{}), want: setHead + "   a:\n   story-3-1:\n     status: draft\n     file: " + setRel + "\n"},
		{name: "no final newline", was: strings.TrimSuffix(setHead+setTwo, "\n"), ask: setAdd(sprintSetAsk{}), want: strings.TrimSuffix(setHead+setTwo+setAdded, "\n")},
		{name: "CRLF", was: strings.ReplaceAll(setHead+setTwo, "\n", "\r\n"), ask: setAdd(sprintSetAsk{}), want: strings.ReplaceAll(setHead+setTwo+setAdded, "\n", "\r\n")},
		{name: "with a list and the time, line ends mixed", was: "sprint: 3\r\nstatus: active\nstories:\n" + setTwo + "x: 1\n", ask: setAdd(sprintSetAsk{Planned: setTime, HasAcs: true, Acs: []string{"AC5", "AC6"}}),
			want: "sprint: 3\r\nstatus: active\nplanned_close: " + setTime + "\r\nstories:\n" + setTwo +
				"  story-3-1:\r\n    status: draft\r\n    deferred_acs: [AC5, AC6]\r\n    file: " + setRel + "\r\nx: 1\n"},
		{name: "a key of the caller", was: setHead, ask: setAdd(sprintSetAsk{Key: "login"}), want: setHead + strings.Replace(setAdded, "story-3-1", "login", 1)},
		{name: "a status that needs quotes", was: setHead, ask: setAdd(sprintSetAsk{Status: "@x"}), want: setHead + strings.Replace(setAdded, "draft", `"@x"`, 1)},
		{name: "a status no reader reads back", was: setHead, ask: setAdd(sprintSetAsk{Status: `@"x`}), refused: "would not read as it was asked for"},
		{name: "a status with a control character", was: setHead, ask: setAdd(sprintSetAsk{Status: "a\x01"}), refused: "control character"},
		{name: "no stories key", was: setTop, ask: setAdd(sprintSetAsk{}), want: setHead + setAdded},
		{name: "an empty flow mapping", was: setTop + "stories: {}\n", ask: setAdd(sprintSetAsk{}), want: setHead + setAdded},
		{name: "an empty flow list", was: setTop + "stories: [ ]  # none yet\n# x\nname: n\n", ask: setAdd(sprintSetAsk{}), want: setTop + "stories:  # none yet\n" + setAdded + "# x\nname: n\n"},
		{name: "no stories key, no final newline, after a close block", was: "sprint: 3\r\nstatus: active\r\n" + strings.TrimSuffix(strings.ReplaceAll(house, "\n", "\r\n"), "\r\n"), ask: setAdd(sprintSetAsk{Planned: setTime}),
			want: "sprint: 3\r\nstatus: active\r\n" + strings.ReplaceAll(line+house+"stories:\n"+strings.TrimSuffix(setAdded, "\n"), "\n", "\r\n")},
		{name: "null", was: setTop + "stories: null\n", ask: setAdd(sprintSetAsk{}), want: setHead + setAdded},
		{name: "Null, its comment", was: setTop + "stories: Null # none yet\n", ask: setAdd(sprintSetAsk{}), want: setTop + "stories: # none yet\n" + setAdded},
		{name: "NULL, no final newline", was: setTop + "stories: NULL", ask: setAdd(sprintSetAsk{}), want: strings.TrimSuffix(setHead+setAdded, "\n")},
		{name: "a tilde", was: setTop + "stories: ~\n", ask: setAdd(sprintSetAsk{}), want: setHead + setAdded},
		{name: "a tilde over an indented line", was: setTop + "stories: ~\n  a: b\n", ask: setAdd(sprintSetAsk{}), refused: "Make that line `stories:` alone"},
		{name: "a word that begins as null", was: setTop + "stories: nullable\n", ask: setAdd(sprintSetAsk{}), refused: "Make that line `stories:` alone"},
		{name: "a flow mapping that holds an entry", was: setTop + "stories: {a: b}\n", ask: setAdd(sprintSetAsk{}), refused: "Make that line `stories:` alone"},
		{name: "an empty flow mapping over an indented line", was: setTop + "stories: {}\n  # x\n  a: b\n", ask: setAdd(sprintSetAsk{}), refused: "Make that line `stories:` alone"},
		{name: "an empty flow mapping with a word after it", was: setTop + "stories: {} x\n", ask: setAdd(sprintSetAsk{}), refused: "Make that line `stories:` alone"},
		{name: "a list", was: setHead + "  - id: story-3-2\n", ask: setAdd(sprintSetAsk{}), refused: "Make it a mapping"},
		{name: "two stories keys", was: setHead + "stories:\n", ask: setAdd(sprintSetAsk{}), refused: "`stories:` stands at column 0 on lines 3 and 4"},

		// An entry that is there.
		{name: "there already", was: with(""), ask: setAdd(sprintSetAsk{}), want: with("")},
		{name: "there with no status", was: setHead + "  story-3-1:\n    # note\n    file: " + setRel + "\n" + setTwo, ask: setAdd(sprintSetAsk{}),
			want: setHead + "  story-3-1:\n    status: draft\n    # note\n    file: " + setRel + "\n" + setTwo},
		{name: "there under another key", was: setHead + "  login:\n    status: done\n    file: x/" + setFile + "\n", ask: setAdd(sprintSetAsk{}), want: setHead + "  login:\n    status: done\n    file: x/" + setFile + "\n"},
		{name: "there under another key than the one given", was: with(""), ask: setAdd(sprintSetAsk{Key: "login"}), refused: "would give it a second one"},
		{name: "there under two keys", was: with("  login:\n    file: " + setRel + "\n"), ask: setAdd(sprintSetAsk{}), refused: "selects more than one entry: `story-3-1` (implementation, line 4), `login`"},
		{name: "there twice under one key", was: with(setOne), ask: setAcs("AC5"), refused: "selects more than one entry"},
		{name: "the key leads to another file", was: setHead + strings.Replace(setOne, setFile, "story-1-z.md", 1), ask: setAdd(sprintSetAsk{}), refused: "is taken in implementation.yaml, line 4"},
		{name: "the given key leads to another file", was: setHead + setTwo, ask: setAdd(sprintSetAsk{Key: "story-3-2"}), refused: "`story-3-2` is taken"},
		{name: "the key leads nowhere", was: setHead + "  story-3-1:\n    status: done\n", ask: setAdd(sprintSetAsk{}), refused: "it leads to no story file"},

		// --refile: the test's readers take the value of `file:` as the way, and none for a value of "".
		{name: "refile: no file line, after the last field and its value", was: setHead + "  story-3-1:\n    status: done\n    notes: |\n      a\n      # b\n\n# c\n" + setTwo, ask: refile,
			want: setHead + "  story-3-1:\n    status: done\n    notes: |\n      a\n      # b\n    file: " + setRel + "\n\n# c\n" + setTwo},
		{name: "refile: after a list at the key's indent", was: setHead + "  story-3-1:\n    deferred_acs: [AC5]\n    tags:\n    - a", ask: refile,
			want: setHead + "  story-3-1:\n    status: draft\n    deferred_acs: [AC5]\n    tags:\n    - a\n    file: " + setRel},
		{name: "refile: an entry with no field", was: setHead + "  story-3-1:\n" + setTwo, ask: refile, want: setHead + "  story-3-1:\n    status: draft\n    file: " + setRel + "\n" + setTwo},
		{name: "refile: an empty value, the comment and the line end stay", was: "sprint: 3\nstatus: active\nstories:\n  story-3-1:\r\n    file:   # gone\r\n    status: done\r\n", ask: refile,
			want: "sprint: 3\nstatus: active\nstories:\n  story-3-1:\r\n    file:   " + setRel + " # gone\r\n    status: done\r\n"},
		{name: "refile: a quoted empty value", was: setHead + "  story-3-1:\n    status: done\n    file: \"\"  # gone\n", ask: refile, want: setHead + "  story-3-1:\n    status: done\n    file: " + setRel + "  # gone\n"},
		{name: "refile: with a list and the time", was: setHead + "  story-3-1:\n    status: done\n", ask: setAdd(sprintSetAsk{Refile: true, Planned: setTime, HasAcs: true, Acs: []string{"AC5"}}),
			want: setTop + line + "stories:\n  story-3-1:\n    status: done\n    deferred_acs: [AC5]\n    file: " + setRel + "\n"},
		{name: "refile: nothing needs it", was: with(""), ask: refile, want: with("")},
		{name: "refile: no entry", was: setHead + setTwo, ask: refile, want: setHead + setTwo + setAdded},
		{name: "refile: two file lines", was: setHead + "  story-3-1:\n    file:\n    status: done\n    file:\n", ask: refile, refused: "`file:` on lines 5 and 7"},
		{name: "refile: a value over two lines", was: setHead + "  story-3-1:\n    file:\n      a.md\n    status: done\n", ask: refile, refused: "goes on over line 6"},
		{name: "refile: another story's entry", was: setHead + strings.Replace(setOne, setFile, "story-1-z.md", 1), ask: refile, refused: "name another key"},

		// The list.
		{name: "a new list goes after the status", was: with(""), ask: setAcs("AC5", "AC6"),
			want: setHead + "  story-3-1:\n    status: review\n    deferred_acs: [AC5, AC6]\n    file: " + setRel + "\n" + setTwo},
		{name: "none", was: with(""), ask: setAcs(), want: setHead + "  story-3-1:\n    status: review\n    deferred_acs: []\n    file: " + setRel + "\n" + setTwo},
		{name: "a longer list, the comment stays", was: with("    deferred_acs: [AC5]  # owed\n    x: 1\n"), ask: setAcs("AC5", "AC6"), want: with("    deferred_acs: [AC5, AC6]  # owed\n    x: 1\n")},
		{name: "the same list", was: with("    deferred_acs: [AC5]\n"), ask: setAcs("AC5"), want: with("    deferred_acs: [AC5]\n")},
		{name: "a shorter list", was: with("    deferred_acs: [AC5, AC6, AC7]\n"), ask: setAcs("AC6"), refused: "lacks AC5, AC7"},
		{name: "none over a list", was: with("    deferred_acs: [AC5]\n"), ask: setAcs(), refused: "lacks AC5"},
		{name: "a wrapped list", was: with("    deferred_acs: [AC5,\n      # why\n  AC6]\n    x: 1\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n      # why\n    x: 1\n")},
		{name: "a list never closed", was: with("    deferred_acs: [AC5\n    x: 1\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n    x: 1\n")},
		{name: "a block list", was: with("    deferred_acs:\n      - AC5\n      - AC6\n    x: 1\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n    x: 1\n")},
		{name: "a block list at the field's indent", was: with("    deferred_acs:\n    - AC5\n    tags:\n    - AC6\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n    tags:\n    - AC6\n")},
		{name: "a block list at the key's indent", was: with("    deferred_acs:\n  - AC5\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n")},
		{name: "too deep", was: with("      deferred_acs: [AC5]\n    x: 1\n"), ask: setAcs("AC7"),
			want: setHead + "  story-3-1:\n    status: review\n    deferred_acs: [AC7]\n    file: " + setRel + "\n    x: 1\n" + setTwo},
		{name: "at a tab", was: with("\tdeferred_acs: [AC5]\n"), ask: setAcs("AC7"),
			want: setHead + "  story-3-1:\n    status: review\n    deferred_acs: [AC7]\n    file: " + setRel + "\n" + setTwo},
		{name: "twice", was: with("    deferred_acs: [AC5]\n    x: 1\n    deferred_acs: [AC6]\n"), ask: setAcs("AC7"), want: with("    deferred_acs: [AC7]\n    x: 1\n")},
		{name: "at the indent of the keys", was: with("  deferred_acs:\n    - AC5\n"), ask: setAcs("AC7"), refused: "reads as a story of that name"},
		{name: "wrapped to column 0", was: with("    deferred_acs: [AC5,\nAC6]\n"), ask: setAcs("AC7"), refused: "Correct the file"},
		{name: "only the last entry", was: setHead + setTwo + strings.TrimSuffix(setOne, "\n"), ask: setAcs("AC7"), want: setHead + setTwo + "  story-3-1:\n    status: review\n    deferred_acs: [AC7]\n    file: " + setRel},
		{name: "an entry with a list and no other field at the end", was: strings.TrimSuffix(with(""), "\n") + "\n    deferred_acs:\n      - AC5", ask: sprintSetAsk{Story: "story-3-2", Name: "story-2-b.md", HasAcs: true, Acs: []string{"AC7"}},
			want: with("") + "    deferred_acs: [AC7]"},
		{name: "no entry", was: setHead + setTwo, ask: setAcs("AC5"), refused: "no entry leads to the story file " + setFile},

		// One id out of the list.
		{name: "one id", was: with("    deferred_acs: [AC5, AC6] # owed\n"), ask: setClear("AC5"), want: with("    deferred_acs: [AC6] # owed\n")},
		{name: "the last id", was: with("    deferred_acs: [AC5]\n"), ask: setClear("AC5"), want: with("    deferred_acs: []\n")},
		{name: "an id that is not there", was: with("    deferred_acs: [AC5]\n"), ask: setClear("AC"), refused: "no view lists AC "},
		{name: "no list at all", was: with(""), ask: setClear("AC5"), refused: "no view lists AC5"},
		{name: "a list that is none", was: with("    deferred_acs: [AC5,\n      AC6]\n"), ask: setClear("AC5"), refused: "is not one list"},
		{name: "two lists", was: with("    deferred_acs: [AC5]\n    deferred_acs: [AC5]\n"), ask: setClear("AC5"), refused: "it stands on 2 lines, 7 and 8"},

		{name: "another sprint", was: "sprint: 4\nstatus: active\n", ask: planned, refused: "holds sprint 4, not 3"},
		{name: "no sprint", was: "status: active\n", ask: planned, refused: "Write this line there, above `stories:`, over any other `sprint:` line at the margin:\nsprint: <N>\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := setPlan(t, tc.was, "", tc.ask)
			got := tc.was
			if len(p.Writes) > 0 {
				got = p.Writes[0].Data
			}
			all := strings.Join(p.Refusal, "\n")
			if tc.refused != "" {
				if p.Exit != 1 || !strings.Contains(all, tc.refused) || !strings.HasSuffix(all, "Nothing was written.") || p.Writes != nil {
					t.Fatalf("exit %d, %d writes, refusal %q\nwant %q", p.Exit, len(p.Writes), all, tc.refused)
				}
				return
			}
			if p.Exit != 0 || all != "" || got != tc.want {
				t.Fatalf("exit %d %s\n%q\nwant\n%q", p.Exit, all, got, tc.want)
			}
			if len(p.Writes) == 0 && tc.want != tc.was || len(p.Writes) > 0 && tc.want == tc.was {
				t.Fatalf("%d writes", len(p.Writes))
			}
			if !strings.Contains(strings.Join(p.Lines, "\n"), "planning:       no status file on disk") {
				t.Fatalf("the absent view is not named: %q", p.Lines)
			}
			// A second run writes nothing. A cleared id is gone, so there the second run refuses.
			if again := setPlan(t, got, "", tc.ask); len(again.Writes) != 0 || (again.Exit != 0) != (tc.ask.Clear != "") {
				t.Fatalf("the second run: exit %d, %q", again.Exit, again.Writes)
			}
		})
	}
}

func TestSprintSetTwoViews(t *testing.T) {
	acs := func(ids string) string { return setHead + setOne + "    deferred_acs: " + ids + "\n" }
	login := setHead + strings.Replace(setOne, "story-3-1", "login", 1)
	for _, tc := range []struct {
		name, impl, plan string
		ask              sprintSetAsk
		wantImpl         string
		wantPlan         string
		refused          string
	}{
		{name: "an entry in one view goes to the other under its key", impl: login, plan: setHead, ask: setAdd(sprintSetAsk{}), wantImpl: login, wantPlan: setHead + strings.Replace(setAdded, "story-3-1", "login", 1)},
		{name: "and the other way", impl: setHead, plan: login, ask: setAdd(sprintSetAsk{}), wantImpl: setHead + strings.Replace(setAdded, "story-3-1", "login", 1), wantPlan: login},
		{name: "that key is another story's there", impl: login, plan: setHead + strings.Replace(setTwo, "story-3-2", "login", 1), ask: setAdd(sprintSetAsk{}), refused: "`login` is taken in planning.yaml"},
		{name: "one story, two keys", impl: login, plan: setHead + setOne, ask: setAdd(sprintSetAsk{}), refused: "selects more than one key"},
		{name: "one story, two keys, its list", impl: login, plan: setHead + setOne, ask: setAcs("AC5"), refused: "selects more than one key"},
		{name: "a list needs the entry in both", impl: setHead + setOne, plan: setHead, ask: setAcs("AC5"), refused: "planning.yaml has no entry `story-3-1`"},
		{name: "an id held by the second view alone", impl: acs("[AC5]"), plan: acs("[AC5, AC6]"), ask: setAcs("AC5"), refused: "lacks AC6"},
		{name: "views that differ, a list that holds both", impl: acs("[AC5]"), plan: acs("[AC6]"), ask: setAcs("AC5", "AC6"), wantImpl: acs("[AC5, AC6]"), wantPlan: acs("[AC5, AC6]")},
		{name: "clear in views that differ", impl: acs("[AC5]"), plan: acs("[AC5, AC6]"), ask: setClear("AC5"), wantImpl: acs("[]"), wantPlan: acs("[AC6]")},
		{name: "clear what the second view alone holds", impl: acs("[AC5]"), plan: acs("[AC6]"), ask: setClear("AC6"), wantImpl: acs("[AC5]"), wantPlan: acs("[]")},
		{name: "clear with the entry in one view", impl: setHead, plan: acs("[AC6]"), ask: setClear("AC6"), wantImpl: setHead, wantPlan: acs("[]")},
		{name: "clear beside a list that is none", impl: acs("[AC5]"), plan: acs("AC5"), ask: setClear("AC5"), refused: "in planning.yaml is not one list"},
		{name: "a refusal in the second view alone", impl: setHead, plan: setHead + "  - id: x\n", ask: setAdd(sprintSetAsk{}), refused: "planning.yaml: the block under `stories:`"},
		{name: "no stories key in the second view alone", impl: setHead, plan: setTop, ask: setAdd(sprintSetAsk{}), wantImpl: setHead + setAdded, wantPlan: setHead + setAdded},
		{name: "a second view of another sprint", impl: setTop, plan: "sprint: 4\nstatus: active\n", ask: sprintSetAsk{Planned: setTime}, refused: "planning.yaml holds sprint 4"},
		{name: "the variant of views that differ", impl: setTop + "variant: bug\n", plan: setTop + "variant: full\n", ask: sprintSetAsk{Variant: "bug"}, wantImpl: setTop + "variant: bug\n", wantPlan: setTop + "variant: bug\n"},
		{name: "two variant lines in the second view alone", impl: setTop, plan: setTop + "variant: full\nvariant: bug\n", ask: sprintSetAsk{Variant: "bug"}, refused: "planning.yaml: `variant:` stands at column 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := setPlan(t, tc.impl, tc.plan, tc.ask)
			if tc.refused != "" {
				if all := strings.Join(p.Refusal, "\n"); p.Exit != 1 || !strings.Contains(all, tc.refused) || p.Writes != nil {
					t.Fatalf("exit %d, %d writes, %q\nwant %q", p.Exit, len(p.Writes), all, tc.refused)
				}
				return
			}
			got := map[string]string{SprintImplementation: tc.impl, SprintPlanning: tc.plan}
			for _, w := range p.Writes {
				got[w.View] = w.Data
			}
			if p.Exit != 0 || got[SprintImplementation] != tc.wantImpl || got[SprintPlanning] != tc.wantPlan {
				t.Fatalf("exit %d %q\n%q\n%q", p.Exit, p.Refusal, got[SprintImplementation], got[SprintPlanning])
			}
		})
	}
	// What a malformed value held is printed, line by line.
	p := setPlan(t, setHead+setOne+"    deferred_acs:\n      - AC5\n", "", setAcs("AC7"))
	if all := strings.Join(p.Lines, "\n"); !strings.Contains(all, "was deferred_acs:\n") || !strings.Contains(all, "was - AC5\n") || !strings.Contains(all, "now deferred_acs: [AC7]") {
		t.Fatalf("%s", all)
	}
}

// typed reads the commands of `sprint set` that a message prints, as a shell would, each `<id>` replaced.
func typed(t *testing.T, text, id string) [][]string {
	t.Helper()
	return typedOf(t, SprintSetVerb, text, "<id>", id)
}

// typedOf is that for another verb and another blank to fill.
func typedOf(t *testing.T, verb, text, blank, fill string) (cmds [][]string) {
	t.Helper()
	program := "scripts/ai-dlc/go/ai-dlc"
	for _, ln := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(ln), program+" "+verb+" ")
		if !ok {
			continue
		}
		var words []string
		word, quoted, double, escaped := "", false, false, false
		for _, r := range rest + " " {
			switch {
			case escaped:
				word, escaped = word+string(r), false
			case r == '\\' && !quoted:
				escaped = true
			case r == '\'' && !double:
				quoted = !quoted
			case r == '"' && !quoted:
				double = !double
			case r == ' ' && !quoted && !double:
				words = append(words, strings.ReplaceAll(word, blank, fill))
				word = ""
			default:
				word += string(r)
			}
		}
		cmds = append(cmds, words)
	}
	if len(cmds) == 0 {
		t.Fatalf("no command in %q", text)
	}
	return cmds
}

// setTree is a sprint 3 as roll makes it, with one story file.
func setTree(t *testing.T) *tw {
	x := newWorld(t)
	x.put(implView, sprintEnvelope(3, "n", "", ""))
	x.put(planView, sprintEnvelope(3, "n", "", ""))
	x.put(x.storyRel(3, setFile), storyText("draft"))
	return x
}

// The verb is registered in package state, with the readers that prove a ground. Here the check says yes, but for AC90,
// which it refuses, and AC91, which it cannot read. AC92 rests on a file that is not as it was read.
func init() {
	base.Register(base.Verb{Name: SprintSetVerb, Usage: SprintSetUsage, Run: func(w base.World, args []string) base.Result {
		return SprintSet(w, args, func(w base.World, a SprintSetGroundAsk) (SprintSetGround, error) {
			data, err := w.FS.ReadFile(a.Tree + "/" + a.File)
			switch a.ID {
			case "AC90":
				return SprintSetGround{Refusal: []string{"not proved.", "why"}}, nil
			case "AC91":
				return SprintSetGround{}, os.ErrPermission
			case "AC92":
				data = append(data, 'x')
			}
			return SprintSetGround{Lines: []string{fmt.Sprintf("ground %d %s %s %s", a.Sprint, a.Key, a.ID, a.File)}, Read: []SprintSetRead{{a.Tree + "/" + a.File, data}}}, err
		})
	}})
}

func (x *tw) set(exit int, args ...string) (out, errOut string) {
	x.t.Helper()
	r, out, errOut := x.run(SprintSetVerb, args...)
	wantExit(x.t, r, exit, out, errOut)
	return out, errOut
}

func (x *tw) both(want string) {
	x.t.Helper()
	for _, v := range []string{implView, planView} {
		if got := x.get(v); got != want {
			x.t.Fatalf("%s:\n%q\nwant\n%q", v, got, want)
		}
	}
}

// From roll to close: what the verb writes is what the other sprint verbs read.
func TestSprintSetEndToEnd(t *testing.T) {
	x := newWorld(t)
	x.put(implView, viewText(2, "done"))
	x.put(planView, viewText(2, "done"))
	if r, out, errOut := x.run(SprintRollVerb, "--sprint", "3", "--name", "n"); r.Exit != 0 {
		t.Fatalf("%s%s", out, errOut)
	}
	rolled := x.get(implView)
	x.put(x.storyRel(3, "story-3-x.md"), storyText("done"))
	x.put(x.storyRel(3, "story-4-1-903b-w.md"), storyText("done"))
	r, out, _ := x.run(SprintDeriveVerb)
	if r.Exit != 1 || !strings.Contains(out, "`scripts/ai-dlc/go/ai-dlc sprint set --story <file> --add`") {
		t.Fatalf("derive over no entry: exit %d %s", r.Exit, out)
	}
	out, _ = x.set(0, "--planned-close", setTime, "--story", "story-4-1-903b-w.md", "--add", "--deferred-acs", "AC5,AC6")
	wantHas(t, "stdout", out, "tree "+x.w.Root)
	wantHas(t, "stdout", out, "wrote "+x.abs(implView))
	wantHas(t, "stdout", out, "wrote "+x.abs(planView))
	x.set(0, "--story", "3", "--add")
	want := strings.Replace(rolled, "status: in_progress\n", "status: in_progress\nplanned_close: "+setTime+"\n", 1) +
		"  story-3-4-1:\n    status: done\n    deferred_acs: [AC5, AC6]\n    file: " + x.storyRel(3, "story-4-1-903b-w.md") + "\n" +
		"  story-3-3:\n    status: done\n    file: " + x.storyRel(3, "story-3-x.md") + "\n"
	x.both(want)
	if f, _, err := SprintRead(x.w, x.w.Root, SprintPlanning); err != nil || f.PlannedClose != setTime {
		t.Fatalf("planned close %q %v", f.PlannedClose, err)
	}
	out, _ = x.set(0, "--story", "story-3-4-1", "--add", "--deferred-acs", "AC5,AC6", "--planned-close", setTime)
	wantHas(t, "stdout", out, "PASS: nothing to write")
	r, out, errOut := x.run(SprintDeriveVerb, "--check")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "0 drifted key(s) over 2 stories")
	r, out, errOut = x.run(SprintCheckVerb)
	wantExit(t, r, 0, out, errOut)
	r, out, errOut = x.run(SprintCloseVerb, "--evidence", "e")
	wantExit(t, r, 1, out, errOut)
	wantHas(t, "stderr", errOut, "deferred_acs AC5, AC6")
	// A shorter list is refused; the commands of the second way out clear each id.
	_, errOut = x.set(1, "--story", "4-1", "--deferred-acs", "none")
	for _, c := range typed(t, errOut, "")[1:] {
		x.set(0, c...)
	}
	x.both(strings.Replace(want, "[AC5, AC6]", "[]", 1))
	r, out, errOut = x.run(SprintCloseVerb, "--evidence", "e")
	wantExit(t, r, 0, out, errOut)
}

func TestSprintSetPrintedCommands(t *testing.T) {
	x := setTree(t)
	rolled := x.get(implView)
	// No entry: the printed command adds it, and keeps every other word.
	_, errOut := x.set(1, "--story", setFile, "--deferred-acs", "AC5", "--sprint", "3", "--root", x.w.Root, "--planned-close", setTime)
	x.both(rolled)
	x.set(0, typed(t, errOut, "")[0]...)
	want := strings.Replace(rolled, "in_progress\n", "in_progress\nplanned_close: "+setTime+"\n", 1) + strings.Replace(setAdded, "draft\n", "draft\n    deferred_acs: [AC5]\n", 1)
	x.both(want)
	// A name with no index, a space and an apostrophe.
	odd := "story-log in's.md"
	x.put(x.storyRel(3, odd), storyText("draft"))
	_, errOut = x.set(1, "--story", odd, "--add")
	x.set(0, typed(t, errOut, "login")[0]...)
	want += "  login:\n    status: draft\n    file: " + x.storyRel(3, odd) + "\n"
	x.both(want)
	x.put(x.storyRel(3, "story-login.md"), storyText("draft"))
	_, errOut = x.set(1, "--story", "story-login.md", "--add")
	wantHas(t, "stderr", errOut, "gives no index")
	x.set(0, "--story", "story-login.md", "--add", "--key", "story-3-login")
	want += "  story-3-login:\n    status: draft\n    file: " + x.storyRel(3, "story-login.md") + "\n"
	x.both(want)
	// The key of the name is another file's.
	x.put(x.storyRel(3, "story-1-b.md"), storyText("draft"))
	_, errOut = x.set(1, "--story", "story-1-b.md", "--add")
	wantHas(t, "stderr", errOut, "`story-3-1` is taken")
	x.set(0, typed(t, errOut, "story-3-1b")[0]...)
	x.both(want + "  story-3-1b:\n    status: draft\n    file: " + x.storyRel(3, "story-1-b.md") + "\n")
	// An entry in one view, with a list: the other view's new entry says what it lacks.
	y := setTree(t)
	y.put(implView, setHead+setOne+"    deferred_acs: [AC5]\n")
	out, _ := y.set(0, "--story", setFile, "--add")
	y.set(0, typed(t, out, "")[0]...)
	wantHas(t, "the planning view", y.get(planView), "    deferred_acs: [AC5]\n")
	// An id to clear, and no entry.
	z := setTree(t)
	_, errOut = z.set(1, "--story", setFile, "--clear-ac", "AC5")
	z.set(0, typed(t, errOut, "")[0]...)
	z.both(rolled + setAdded)
}

func TestSprintSetPaths(t *testing.T) {
	x := setTree(t)
	rolled := x.get(implView)
	x.put(x.storyRel(2, setFile), storyText("done"))
	// A file of the same name in another sprint's directory is another story.
	for _, p := range []string{x.storyRel(2, setFile), x.abs(x.storyRel(2, setFile)), "stories/" + setFile, x.storyRel(3, "story-9.md")} {
		_, errOut := x.set(1, "--story", p, "--add")
		wantHas(t, "stderr", errOut, "no story file of sprint 3")
	}
	x.both(rolled)
	// A relative path is read from the root of the tree, not from where the caller stands.
	at := x.w
	at.Cwd = x.w.Root + "/core"
	r := base.Call(at, SprintSetVerb, "--root", x.w.Root, "--story", x.storyRel(3, setFile), "--add")
	wantExit(t, r, 0, string(r.Printed), string(r.PrintedErr))
	x.both(rolled + setAdded)
	x.set(0, "--story", x.abs(x.storyRel(3, setFile)), "--deferred-acs", "AC5")
	for _, p := range []string{x.storyRel(2, setFile), x.abs(x.storyRel(2, setFile))} {
		x.set(1, "--story", p, "--clear-ac", "AC5")
		x.set(1, "--story", p, "--deferred-acs", "AC5,AC6")
	}
	x.both(rolled + strings.Replace(setAdded, "draft\n", "draft\n    deferred_acs: [AC5]\n", 1))
	// The entry leads to its file by another name: a link is that file.
	y := setTree(t)
	if err := os.Symlink(y.abs(y.storyRel(3, setFile)), y.abs("_bmad-output/planning-artifacts/link.md")); err != nil {
		t.Fatal(err)
	}
	linked := setHead + "  login:\n    status: draft\n    file: ../planning-artifacts/link.md\n"
	y.put(implView, linked)
	y.put(planView, linked)
	out, _ := y.set(0, "--story", setFile, "--add")
	wantHas(t, "stdout", out, "nothing to write")
	// A file that the new entry would lead to first.
	z := setTree(t)
	z.put("_bmad-output/implementation-artifacts/"+setRel, storyText("done"))
	_, errOut := z.set(1, "--story", setFile, "--add")
	wantHas(t, "stderr", errOut, "implementation-artifacts/"+setRel+", which stands in the way")
	z.both(rolled)
}

func TestSprintSetRefusals(t *testing.T) {
	x := setTree(t)
	rolled := x.get(implView)
	x.put(x.storyRel(3, "story-5.md"), "# no status\n")
	x.put(x.storyRel(3, "story-6.md"), "---\nstatus:\n---\n")
	x.put(x.storyRel(3, "story-7-a.md"), storyText("draft"))
	x.put(x.storyRel(3, "story-7-b.md"), storyText("draft"))
	for _, tc := range []struct {
		args []string
		exit int
		says string
	}{
		{[]string{"--story", setFile}, 2, "usage: sprint set"},
		{[]string{"--planned-close", "2026-12-31"}, 2, "is not a time"},
		{[]string{"--story", setFile, "--deferred-acs", ""}, 2, "is not an AC id"},
		{[]string{"--story", setFile, "--clear-ac", "a b"}, 2, "is not an AC id"},
		{[]string{"--story", setFile, "--add", "--key", "a: b"}, 2, "is not a key"},
		{[]string{"--story", "7", "--add"}, 2, "names 2 story files"},
		{[]string{"--story", "a b", "--add"}, 2, "neither an entry key"},
		{[]string{"--story", "8", "--add"}, 1, "names no story file"},
		{[]string{"--story", "8", "--clear-ac", "AC5"}, 1, "selects no entry"},
		{[]string{"--story", "story-8.md", "--add"}, 1, "names no story file"},
		{[]string{"--story", "story-5.md", "--add"}, 1, "states no status"},
		{[]string{"--story", "story-6.md", "--add"}, 1, "its `status:` is empty"},
		{[]string{"--planned-close", setTime, "--sprint", "4"}, 1, "holds sprint 3, not 4"},
	} {
		_, errOut := x.set(tc.exit, tc.args...)
		wantHas(t, strings.Join(tc.args, " "), errOut, tc.says)
	}
	x.both(rolled)
	// No view; then one; then two that disagree, or whose number does not read.
	y := newWorld(t)
	_, errOut := y.set(1, "--planned-close", setTime)
	wantHas(t, "stderr", errOut, "there is no status file")
	y.put(planView, setTop)
	out, _ := y.set(0, "--planned-close", setTime)
	wantHas(t, "stdout", out, "implementation: no status file on disk")
	if y.exists(implView) || y.get(planView) != setTop+"planned_close: "+setTime+"\n" {
		t.Fatalf("%q", y.get(planView))
	}
	y.put(implView, "sprint: 4\nstatus: active\n")
	y.set(1, "--planned-close", "2027-01-01T00:00:00Z")
	y.put(implView, "sprint: 99999999999999999999\nstatus: active\n")
	y.set(2, "--planned-close", "2027-01-01T00:00:00Z")
	y.set(2, "--planned-close", "2027-01-01T00:00:00Z", "--sprint", "3")
	if y.get(planView) != setTop+"planned_close: "+setTime+"\n" {
		t.Fatal("a refused run wrote")
	}
	// Two views that are one file.
	z := setTree(t)
	if err := os.Remove(z.abs(planView)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(z.w.Root, implView), z.abs(planView)); err != nil {
		t.Fatal(err)
	}
	_, errOut = z.set(1, "--planned-close", setTime)
	wantHas(t, "stderr", errOut, "one file on disk")
	z.both(rolled)
}

func TestSprintSetFailedWriteThenRerun(t *testing.T) {
	x := setTree(t)
	rolled := x.get(implView)
	real := x.w.FS
	args := []string{"--story", setFile, "--add", "--planned-close", setTime}
	x.w.FS = &failFS{FS: real, fail: planView}
	_, errOut := x.set(2, args...)
	wantHas(t, "stderr", errOut, "the earlier writes are in place")
	if x.get(planView) != rolled || x.get(implView) == rolled {
		t.Fatal("not the state between the two writes")
	}
	x.w.FS = real
	x.set(0, args...)
	x.both(strings.Replace(rolled, "in_progress\n", "in_progress\nplanned_close: "+setTime+"\n", 1) + setAdded)
	// A view that another hand writes while the verb runs is not written over.
	y := setTree(t)
	y.w.FS = &editFS{FS: y.w.FS, onRead: setFile, edit: y.abs(planView), with: "sprint: 3\nstatus: done\n"}
	_, errOut = y.set(2, "--story", setFile, "--add")
	wantHas(t, "stderr", errOut, "changed while this ran")
	if y.get(implView) != rolled || y.get(planView) != "sprint: 3\nstatus: done\n" {
		t.Fatal("a view was written")
	}
}

// A printed command writes the tree that the refused one was asked for, wherever it is typed.
func TestSprintSetPrintedCommandKeepsItsTree(t *testing.T) {
	x := setTree(t)
	const other = "work tree's/"
	list := "    deferred_acs: [AC5]\n"
	files := map[string]string{implView: x.get(implView), planView: x.get(planView), x.storyRel(3, setFile): storyText("draft"), x.storyRel(3, "story-login.md"): storyText("draft")}
	for rel, text := range files {
		x.put(rel, text)
		x.put(other+rel, text)
	}
	lead := files[implView]
	call := func(cwd string, exit int, args ...string) string {
		t.Helper()
		at := x.w
		at.Cwd = cwd
		r := base.Call(at, SprintSetVerb, args...)
		wantExit(t, r, exit, string(r.Printed), string(r.PrintedErr))
		x.both(lead) // the tree the caller stands in is never the one written
		return string(r.PrintedErr)
	}
	inOther := func(want string) {
		t.Helper()
		for _, v := range []string{implView, planView} {
			if got := x.get(other + v); got != want {
				t.Fatalf("%s:\n%q\nwant\n%q", v, got, want)
			}
		}
	}
	root := x.abs(strings.TrimSuffix(other, "/"))
	// The entry is missing: --root relative to where the caller stands, --sprint given.
	msg := call(x.w.Root, 1, "--story", setFile, "--deferred-acs", "AC5", "--sprint", "3", "--root", strings.TrimSuffix(other, "/"))
	wantHas(t, "stderr", msg, " --sprint 3 --root '"+strings.ReplaceAll(root, "'", `'\''`)+"'")
	call(x.w.Root+"/core", 0, typed(t, msg, "")[0]...)
	want := lead + strings.Replace(setAdded, "draft\n", "draft\n"+list, 1)
	inOther(want)
	// An id that the new list lacks; the tree is the one the caller stands in, and the command is typed elsewhere.
	msg = call(root, 1, "--story", setFile, "--deferred-acs", "none")
	call(x.w.Root, 0, typed(t, msg, "")[0]...)
	inOther(want)
	call(x.w.Root, 0, typed(t, msg, "")[1]...)
	want = strings.Replace(want, "[AC5]", "[]", 1)
	inOther(want)
	// A name with no index.
	msg = call(x.w.Root, 1, "--story", "story-login.md", "--add", "--sprint", "3", "--root", root)
	call(x.w.Root, 0, typed(t, msg, "login")[0]...)
	inOther(want + "  login:\n    status: draft\n    file: " + x.storyRel(3, "story-login.md") + "\n")
}

// The commands of a refusal, typed in their order, end where the refused call was to end.
func TestSprintSetPrintedCommandsReachTheGoal(t *testing.T) {
	list := func(ids string) string {
		return setHead + strings.Replace(setAdded, "draft\n", "draft\n    deferred_acs: "+ids+"\n", 1)
	}
	closed := func(text string) string {
		return strings.Replace(text, "in_progress\n", "in_progress\nplanned_close: "+setTime+"\n", 1)
	}
	for name, want := range map[string]string{"keep": "[AC6, AC5, AC8]", "listed in error": "[AC6]"} {
		x := setTree(t)
		x.put(implView, list("[AC5]"))
		x.put(planView, list("[AC5, AC8]"))
		_, errOut := x.set(1, "--planned-close", setTime, "--story", setFile, "--add", "--key", "story-3-1", "--deferred-acs", "AC6", "--sprint", "3", "--root", x.w.Root)
		if x.get(implView) != list("[AC5]") || x.get(planView) != list("[AC5, AC8]") {
			t.Fatal("a refused run wrote")
		}
		wantHas(t, "stderr", errOut, "To keep AC5, AC8, make the same call with the whole list:")
		wantHas(t, "stderr", errOut, "An id that was listed in error is cleared by itself, and then the first call is made again:")
		cmds := typed(t, errOut, "")
		if len(cmds) != 4 {
			t.Fatalf("%d commands, want one that keeps, two that clear and the first call: %q", len(cmds), cmds)
		}
		way := cmds[1:]
		if name == "keep" {
			way = cmds[:1]
		}
		for _, c := range way {
			x.set(0, c...)
		}
		x.both(closed(list(want)))
	}
	// One view alone has the entry, under a key that the file's name does not give.
	y := setTree(t)
	login := setHead + strings.Replace(setAdded, "story-3-1", "login", 1)
	y.put(implView, login)
	y.put(planView, setHead)
	_, errOut := y.set(1, "--story", setFile, "--deferred-acs", "AC5", "--planned-close", setTime)
	wantHas(t, "stderr", errOut, y.abs(planView)+" has no entry `login`")
	if y.get(implView) != login || y.get(planView) != setHead {
		t.Fatal("a refused run wrote")
	}
	for _, c := range typed(t, errOut, "") {
		y.set(0, c...)
	}
	y.both(closed(strings.Replace(login, "draft\n", "draft\n    deferred_acs: [AC5]\n", 1)))
}

func TestSprintSetListedInError(t *testing.T) {
	x := setTree(t)
	list := func(ids string) string {
		return setHead + strings.Replace(setAdded, "draft\n", "draft\n    deferred_acs: "+ids+"\n", 1)
	}
	was := list("[AC5, AC90, AC91, AC92]")
	x.put(implView, was)
	x.put(planView, was)
	for _, tc := range []struct {
		id   string
		exit int
		says string
	}{
		{"AC90", 1, "sprint set: not proved.\nwhy\nNothing was written."}, {"AC91", 2, "permission"}, {"AC92", 2, "changed while this ran"},
		{"AC7", 1, "no view lists AC7"},
	} {
		out, errOut := x.set(tc.exit, "--story", setFile, "--clear-ac", tc.id, "--listed-in-error")
		wantHas(t, tc.id, errOut, tc.says)
		if out != "" {
			t.Errorf("%s: %s", tc.id, out)
		}
		x.both(was)
	}
	out, _ := x.set(0, "--story", setFile, "--clear-ac", "AC5", "--listed-in-error")
	wantHas(t, "stdout", out, "ground 3 story-3-1 AC5 "+setRel+"\n")
	x.both(list("[AC90, AC91, AC92]"))
	// Without the flag no ground is asked for.
	out, _ = x.set(0, "--story", setFile, "--clear-ac", "AC90")
	if strings.Contains(out, "ground") {
		t.Error(out)
	}
	x.both(list("[AC91, AC92]"))
	// An entry with no story file has nothing to prove it by.
	gone := strings.Replace(list("[AC5]"), setFile, "story-1-gone.md", 1)
	x.put(implView, gone)
	x.put(planView, gone)
	if err := os.Remove(x.abs(setRel)); err != nil {
		t.Fatal(err)
	}
	_, errOut := x.set(1, "--story", "story-3-1", "--clear-ac", "AC5", "--listed-in-error")
	wantHas(t, "stderr", errOut, "leads to no story file of sprint 3")
	x.both(gone)
}

// A key that is taken: each way out that the refusal prints is typed to the end, and one that would be refused is not
// printed.
func TestSprintSetTakenKeyIsFollowed(t *testing.T) {
	const comment = "    # by hand\n"
	head := setTop + "stories:\n"
	nowhere := head + "  story-3-1:\n    status: review\n" + comment + "    file: gone.md # moved\n    x: 1\n"
	filed := strings.Replace(nowhere, "gone.md", setRel, 1)
	other := head + strings.Replace(setOne, setFile, "story-8-z.md", 1)
	for _, tc := range []struct {
		name, impl, plan string
		more             []string // story files of the sprint beside the one asked for
		refile, key      bool     // which ways are printed
		wantImpl         string   // after --refile
		wantPlan         string
		says             string
	}{
		// Two files answer to the key's stem, so an entry whose own file is gone leads to neither.
		{name: "two files", impl: nowhere, plan: nowhere, more: []string{"story-1-b.md"}, refile: true, key: true, wantImpl: filed, wantPlan: filed, says: "it leads to 2 files"},
		{name: "no file", impl: strings.ReplaceAll(nowhere, "story-3-1", "login"), plan: strings.ReplaceAll(nowhere, "story-3-1", "login"), refile: true, key: true,
			wantImpl: strings.ReplaceAll(filed, "story-3-1", "login"), wantPlan: strings.ReplaceAll(filed, "story-3-1", "login"), says: "it leads to no story file"},
		{name: "one view leads there", impl: filed, plan: nowhere, more: []string{"story-1-b.md"}, refile: true, wantImpl: filed, wantPlan: filed, says: "No other key can be given"},
		{name: "one view has no entry", impl: head, plan: nowhere, more: []string{"story-1-b.md"}, refile: true, key: true, wantImpl: head + setAdded, wantPlan: filed, says: "2 files"},
		{name: "another story", impl: other, plan: other, more: []string{"story-8-z.md"}, key: true, says: "it leads to " + strings.Replace(setRel, setFile, "story-8-z.md", 1)},
		{name: "another story in the second view alone", impl: nowhere, plan: other, more: []string{"story-1-b.md", "story-8-z.md"}, key: true, says: "--refile cannot give it this story's file: "},
		{name: "two file lines in the second view alone", impl: nowhere, plan: nowhere + "    file: gone.md\n", more: []string{"story-1-b.md"}, key: true, says: "`file:` on lines 7 and 9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := "story-3-1"
			args := []string{"--story", setFile, "--add", "--sprint", "3"}
			if tc.name == "no file" {
				key = "login"
				args = append(args, "--key", key)
			}
			tree := func() (*tw, [][]string) {
				x := setTree(t)
				args := append(args, "--root", x.w.Root)
				x.put(implView, tc.impl)
				x.put(planView, tc.plan)
				for _, name := range tc.more {
					x.put(x.storyRel(3, name), storyText("done"))
				}
				_, errOut := x.set(1, args...)
				wantHas(t, "stderr", errOut, tc.says)
				wantHas(t, "stderr", errOut, "the key `"+key+"` is taken in ")
				if x.get(implView) != tc.impl || x.get(planView) != tc.plan {
					t.Fatal("a refused run wrote")
				}
				cmds := typed(t, errOut, "story-3-fresh")
				if n := len(cmds); tc.refile && tc.key && n != 2 || tc.refile != tc.key && n != 1 || sprintIn(cmds[0], "--refile") != tc.refile {
					t.Fatalf("%d commands: %q", n, cmds)
				}
				return x, cmds
			}
			x, cmds := tree()
			if !tc.refile {
				x.set(1, append(args, "--root", x.w.Root, "--refile")...)
				if x.get(implView) != tc.impl || x.get(planView) != tc.plan {
					t.Fatal("a refused --refile wrote")
				}
			} else {
				out, _ := x.set(0, cmds[0]...)
				if x.get(implView) != tc.wantImpl || x.get(planView) != tc.wantPlan {
					t.Fatalf("after --refile:\n%q\n%q", x.get(implView), x.get(planView))
				}
				// The status is derive's, by the command that is printed.
				next := typedOf(t, SprintDeriveVerb, out, "", "")[0]
				r, dout, derr := x.run(SprintDeriveVerb, next...)
				wantExit(t, r, 0, dout, derr)
				if got := x.get(planView); got != strings.Replace(tc.wantPlan, "status: review", "status: draft", 1) {
					t.Fatalf("after derive: %q", got)
				}
				out, _ = x.set(0, cmds[0]...)
				wantHas(t, "the second run", out, "PASS: nothing to write")
			}
			if tc.key {
				y, cmds := tree()
				y.set(0, cmds[len(cmds)-1]...)
				added := strings.Replace(setAdded, "story-3-1", "story-3-fresh", 1)
				if y.get(implView) != tc.impl+added || y.get(planView) != tc.plan+added {
					t.Fatalf("after --key:\n%q\n%q", y.get(implView), y.get(planView))
				}
			}
		})
	}
}

// A run that failed between the two views is completed by the same call, and an id listed in error is cleared by the
// commands of the refusal, in their order.
func TestSprintSetRefileRerunAndList(t *testing.T) {
	nowhere := setHead + "  story-3-1:\n    status: draft\n    deferred_acs: [AC5]\n    file: gone.md\n"
	seed := func() *tw {
		x := setTree(t)
		x.put(x.storyRel(3, "story-1-b.md"), storyText("done"))
		x.put(implView, nowhere)
		x.put(planView, nowhere)
		return x
	}
	x := seed()
	real := x.w.FS
	args := []string{"--story", setFile, "--add", "--refile"}
	x.w.FS = &failFS{FS: real, fail: planView}
	_, errOut := x.set(2, args...)
	wantHas(t, "stderr", errOut, "the earlier writes are in place")
	x.w.FS = real
	if x.get(planView) != nowhere || x.get(implView) == nowhere {
		t.Fatal("not the state between the two writes")
	}
	x.set(0, args...)
	x.both(strings.Replace(nowhere, "gone.md", setRel, 1))
	for i, want := range []string{"[AC6, AC5]", "[AC6]"} {
		y := seed()
		_, errOut := y.set(1, append(args, "--deferred-acs", "AC6")...)
		y.both(nowhere)
		cmds := typed(t, errOut, "")
		if len(cmds) != 4 {
			t.Fatalf("%d commands, want one that keeps, one that files, one that clears and the first call: %q", len(cmds), cmds)
		}
		way := cmds[:1]
		if i == 1 {
			way = cmds[1:]
		}
		for _, c := range way {
			y.set(0, c...)
		}
		y.both(strings.Replace(strings.Replace(nowhere, "gone.md", setRel, 1), "[AC5]", want, 1))
	}
}

// A list that would drop an id does not hide --refile: the entry gets its file by itself, and the first call then ends in the
// refusal about the id, whose commands end where it was to end.
func TestSprintSetTakenKeyWithAListIsFollowed(t *testing.T) {
	nowhere := setHead + "  login:\n    status: draft\n    deferred_acs: [AC5]\n    file: gone.md\n"
	x := setTree(t)
	x.put(implView, nowhere)
	x.put(planView, nowhere)
	_, errOut := x.set(1, "--story", setFile, "--add", "--key", "login", "--deferred-acs", "AC6")
	x.both(nowhere)
	if strings.Contains(errOut, "--refile cannot") {
		t.Fatalf("%s", errOut)
	}
	cmds := typed(t, errOut, "other")
	if len(cmds) != 3 || !sprintIn(cmds[0], "--refile") || sprintIn(cmds[0], "--deferred-acs") {
		t.Fatalf("%q", cmds)
	}
	filed := strings.Replace(nowhere, "gone.md", setRel, 1)
	x.set(0, cmds[0]...)
	x.both(filed)
	_, errOut = x.set(1, cmds[1]...)
	wantHas(t, "stderr", errOut, "the new list lacks AC5")
	x.set(0, typed(t, errOut, "")[0]...)
	x.both(strings.Replace(filed, "[AC5]", "[AC6, AC5]", 1))
}

// --clear-ac over a list that cannot be read prints the call that replaces the list.
func TestSprintSetClearOverAnUnreadableListIsFollowed(t *testing.T) {
	x := setTree(t)
	was := setHead + setOne + "    deferred_acs: AC5\n"
	x.put(implView, was)
	x.put(planView, was)
	_, errOut := x.set(1, "--story", setFile, "--clear-ac", "AC5", "--listed-in-error", "--sprint", "3")
	x.both(was)
	x.set(0, typedOf(t, SprintSetVerb, errOut, "<ids>", "AC6,AC7")[0]...)
	x.both(setHead + setOne + "    deferred_acs: [AC6, AC7]\n")
}

// A view that has no `stories:` is derive's nothing-to-derive; the call that derive names goes through.
func TestSprintSetAddsTheStoriesKey(t *testing.T) {
	x := setTree(t)
	x.put(implView, setTop)
	x.put(planView, setTop)
	r, out, errOut := x.run(SprintDeriveVerb)
	if r.Exit != 1 || !strings.Contains(out, "`scripts/ai-dlc/go/ai-dlc sprint set --story <file> --add`") {
		t.Fatalf("derive: exit %d %s%s", r.Exit, out, errOut)
	}
	out, _ = x.set(0, "--story", setFile, "--add")
	wantHas(t, "stdout", out, "stories: (absent) -> added at the end of the file")
	x.both(setHead + setAdded)
	r, out, errOut = x.run(SprintDeriveVerb, "--check")
	wantExit(t, r, 0, out, errOut)
}

// What check says of a list is followed to the end: an unreadable one, and two views that disagree.
func TestSprintCheckListCommandIsFollowed(t *testing.T) {
	for name, lists := range map[string][2]string{"unreadable": {"AC5", "AC5"}, "two lists": {"[AC5]", "[]"}} {
		x := setTree(t)
		of := func(list string) string { return setHead + setAdded + "    deferred_acs: " + list + "\n" }
		x.put(implView, of(lists[0]))
		x.put(planView, of(lists[1]))
		r, _, _ := x.run(SprintCheckVerb)
		if r.Exit != 1 || len(r.Findings) == 0 {
			t.Fatalf("%s: exit %d, %v", name, r.Exit, r.Findings)
		}
		_, cmd, _ := strings.Cut(r.Findings[len(r.Findings)-1].Text, "`scripts/")
		cmd, _, _ = strings.Cut(cmd, "`")
		x.set(0, typedOf(t, SprintSetVerb, "scripts/"+cmd, "<ids>", "AC5")[0]...)
		x.both(of("[AC5]"))
		if r, out, errOut := x.run(SprintCheckVerb); r.Exit != 0 {
			t.Fatalf("%s: after the command: %s%s", name, out, errOut)
		}
	}
}

// The variant alone, on the views a roll with none makes.
func TestSprintSetVariant(t *testing.T) {
	x := setTree(t)
	rolled := x.get(implView)
	top := func(lines string) string {
		return strings.Replace(rolled, "status: in_progress\n", "status: in_progress\n"+lines, 1)
	}
	out, _ := x.set(0, "--variant", "bug")
	wantHas(t, "stdout", out, "variant: (absent) -> bug")
	x.both(top("variant: bug\n"))
	out, _ = x.set(0, "--variant", "bug")
	wantHas(t, "stdout", out, "PASS: nothing to write")
	out, _ = x.set(0, "--variant", "carry-over")
	wantHas(t, "stdout", out, "variant: was `bug`, now carry-over")
	x.both(top("variant: carry-over\n"))
	for _, v := range []string{"none", "a b", "-x", ".x", "a:b", "'bug'", "bug\n", "bug\u00e9", "bug\x00"} {
		_, errOut := x.set(2, "--variant", v)
		wantHas(t, v, errOut, "is not one word")
	}
	_, errOut := x.set(2, "--variant", "")
	wantHas(t, "stderr", errOut, "usage: sprint set")
	x.both(top("variant: carry-over\n"))
	x.set(0, "--variant", "bug", "--planned-close", setTime)
	x.both(top("planned_close: " + setTime + "\nvariant: bug\n"))
	// One view alone.
	y := newWorld(t)
	y.put(planView, setTop)
	out, _ = y.set(0, "--variant", "bug")
	wantHas(t, "stdout", out, "implementation: no status file on disk")
	if y.exists(implView) || y.get(planView) != setTop+"variant: bug\n" {
		t.Fatalf("%q", y.get(planView))
	}
}

// With the planned close and the variant both asked for, a printed command carries both or neither: the commands that
// do one thing first leave both to the call that is made again.
func TestSprintSetVariantInPrintedCommands(t *testing.T) {
	list := func(ids string) string {
		return setHead + strings.Replace(setAdded, "draft\n", "draft\n    deferred_acs: "+ids+"\n", 1)
	}
	gone := func(key string) string {
		return setHead + "  " + key + ":\n    status: draft\n    deferred_acs: [AC5]\n    file: gone.md\n"
	}
	for _, c := range []struct {
		name, impl, plan string
		more             string // a second story file of the sprint
		args             []string
		exit, all, both  int
	}{
		{"the other view defers", setHead + setOne + "    deferred_acs: [AC5]\n", setHead, "", nil, 0, 1, 0},
		{"ids cleared first", list("[AC5]"), list("[AC5, AC8]"), "", []string{"--deferred-acs", "AC6"}, 1, 4, 2},
		{"the file first, then an id cleared", gone("story-3-1"), gone("story-3-1"), "story-1-b.md", []string{"--refile", "--deferred-acs", "AC6"}, 1, 4, 2},
		{"the file first, for a taken key", gone("login"), gone("login"), "", []string{"--key", "login", "--deferred-acs", "AC6"}, 1, 3, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := setTree(t)
			x.put(implView, c.impl)
			x.put(planView, c.plan)
			if c.more != "" {
				x.put(x.storyRel(3, c.more), storyText("done"))
			}
			args := append([]string{"--story", setFile, "--add", "--planned-close", setTime, "--variant", "bug"}, c.args...)
			out, errOut := x.set(c.exit, args...)
			cmds := typed(t, out+errOut, "story-3-fresh")
			both := 0
			for _, cmd := range cmds {
				if sprintIn(cmd, "--variant") != sprintIn(cmd, "--planned-close") {
					t.Errorf("one of the two without the other: %q", cmd)
				}
				if sprintIn(cmd, "--variant") {
					both++
				}
			}
			if len(cmds) != c.all || both != c.both {
				t.Fatalf("%d commands, %d with both, want %d and %d: %q", len(cmds), both, c.all, c.both, cmds)
			}
		})
	}
}
