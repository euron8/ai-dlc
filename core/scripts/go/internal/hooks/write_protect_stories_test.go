package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A context-mode call that names a story is refused where the schema declares the stories, and not beside it; a
// schema that cannot be read refuses every path, and the refusal names the schema.
func TestWriteProtectStoriesPlace(t *testing.T) {
	w, _ := writeWorld(t)
	schema := filepath.Join(w.Root, ".claude/schemas/sprint-status.json")
	put := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(schema), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(schema, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	judge := func(tool, input string, deny bool) string {
		t.Helper()
		a := writeProtect(w, writeProtectPayload(t, tool, input))
		if (a.Deny != "") != deny {
			t.Errorf("%s: deny %q, want %v", input, a.Deny, deny)
		}
		return a.Deny + "\n" + a.Context
	}
	for _, c := range []struct{ dir, story, other string }{
		{"work/items/s{sprint}", "work/items/s3/a.md", "work/items/readme.md"},
		{"work/items/s{sprint}", "work//items/./s3/a.md", "work//items/./readme.md"},
		{"work/items/s{sprint}", "work/items/s[34]/a.md", "work/items/x[34]/a.md"},
		{"work/items/s{sprint}", "work/items/s1[0-9]/*.md", "work/items/s1[0-9]/*.txt"},
		{"work/items/s{sprint}", "work/items/*/a.md", "work/items/x*/a.md"},
		{"work/docs/s{sprint}", "work/docs/s3/a.md", "work/docs/readme.md"},
		{"my work/s{sprint}", "my work/s3/a.md", "my work/readme.md"},
		{"my work/s{sprint}", `my\\ work/s3/a.md`, `my\\ work/readme.md`},
		{"s{sprint}", "s3/a.md", "docs/s3/README.md"},
		{"s{sprint}", "./s*/a.md", "docs3/README.md"},
		{"{sprint}", "3/a.md", "docs/2024/a.md"},
		{"{sprint}", "3/a.md", "$DIR/docs/a.md"},
		{"s{sprint}", "s[34]/a.md", "docs/s[34]/a.md"},
		{"{sprint}/cards", "s/3/cards/a.md", "s/x/cards/a.md"},
		{"w[a]/s{sprint}", "w[a]/s3/a.md", "w[a]/readme.md"},
	} {
		put(`{"story_file":{"stories_dir":"` + c.dir + `","stories_dir_sprint_placeholder":"{sprint}"}}`)
		for path, deny := range map[string]bool{c.story: true, c.other: false} {
			judge(writeProtectIndex, `{"path":"`+path+`"}`, deny)
			judge(writeProtectBatch, `{"commands":["true",{"label":"x","command":"cat '`+path+`'"}]}`, deny)
		}
	}
	// What the base answers for the shipped place, the declared one answers too, with the same steps left out.
	for _, c := range []struct {
		dir, story string
		deny       bool
	}{
		{"cd _bmad-output && cat ", "planning-artifacts/s3/stories/a.md", true},
		{"cd work && cat ", "items/s3/a.md", true},
		{"cat ", "_bmad-output/*/s3/stories/a.md", true},
		{"cat ", "work/*/s3/a.md", true},
		{"cd _bmad-output/planning-artifacts/s3 && cat ", "stories/a.md", false},
		{"cd work/items && cat ", "s3/a.md", false},
	} {
		put(`{"story_file":{"stories_dir":"work/items/s{sprint}","stories_dir_sprint_placeholder":"{sprint}"}}`)
		judge(writeProtectBatch, `{"commands":["`+c.dir+c.story+`"]}`, c.deny)
	}
	// The place spelled with a variable, a list or a quote in one of its two steps, as the shipped place is refused.
	for command, deny := range map[string]bool{
		`cat work/items/s$n/a.md`: true, `cat work/items/s${n}/a.md`: true, `cat work/items/s{3,4}/a.md`: true,
		`cat work/items/s$(echo 3)/a.md`: true, `cat work/items/"s3"/a.md`: true, `cat work/items/'s3'/a.md`: true,
		`cat work/items/s"3"/a.md`: true, `cat work/"items"/s3/a.md`: true, `cat "$ROOT/work/items"/s3/a.md`: true,
		`cat "work/items/s3"/a.md`: true, `cat $DIR/s3/a.md`: true, `cat work/{items,x}/s3/a.md`: true,
		`cat "$ROOT/work/items/s3/a.md"`: true,
		"cat work/items/s`echo 3`/a.md":  true, "cat work/items/`echo s3`/a.md": true, "cat `echo work/items`/s3/a.md": true,
		`cat $(dirname a/b)/s3/a.md`: true, `cat ${D%/}/s3/a.md`: true, `cat work/items/s${n#*/}/a.md`: true,
		`cat work/items/s$((n+1))/a.md`:             true,
		"echo 'see `other/s3/a.md`'":                false,
		"git commit -m 'Move `x` to `lib/s3/a.md`'": false, "echo 'the `x` (`lib/s3/a.md`)'": false, "echo '| `a` | `b` | `lib/s3/a.md` |'": false,
		"echo 'the `x`s and `lib/s3/a.md`'": false, "echo 'drop `x`, see `lib/s3/a.md` and `y`'": false,
		"echo 'the `items/` dir and `src/x/readme.md`'": false, "cat `ls docs`/readme.md": false, `cat $(dirname a/b)/readme.md`: false,
		`cat "other/s3/a.md"`: false, `cat "$DIR/readme.md"`: false, `cat $DIR/x/readme.md`: false, `cat work/"items"/readme.md`: false,
		`cat work/items/"readme.md"`: false, `for d in a b; do cat $d/a.md; done`: false, `cat docs/{a,b}/c.md`: false,
	} {
		in, err := json.Marshal(map[string][]string{"commands": {command}})
		if err != nil {
			t.Fatal(err)
		}
		judge(writeProtectBatch, string(in), deny)
	}
	// A place that is a number at the root takes no path only because a variable begins it.
	put(`{"story_file":{"stories_dir":"{sprint}","stories_dir_sprint_placeholder":"{sprint}"}}`)
	judge(writeProtectBatch, `{"commands":["cat 3/a.md"]}`, true)
	judge(writeProtectBatch, `{"commands":["cat $DIR/x/a.md"]}`, false)
	judge(writeProtectBatch, `{"commands":["cat $1/a.md"]}`, false)
	judge(writeProtectBatch, `{"commands":["cat ${1}/a.md"]}`, false)
	// A project's own pattern with a set still finds what it found: the longer path is excluded, the one in it is not.
	writeProtectLayer(t, w, `{"protected_paths":["*/notes/s[0-9]*.md","[Nn]*/p.md"]}`)
	judge(writeProtectBatch, `{"commands":["cat x/notes/s1.md[a]-archive.md"]}`, true)
	judge(writeProtectBatch, `{"commands":["cat [z]notes/p.md"]}`, true)
	judge(writeProtectBatch, `{"commands":["cat x/notes/t1.md"]}`, false)
	writeProtectLayer(t, w, `{}`)
	// A slash read once, for every protected path; an ordinary command is let through as before.
	for command, deny := range map[string]bool{
		"cat docs//coding-conventions.md": true, "cat docs/./escalations/.//pending.md": true,
		"curl https://example.com//a/readme.md": false, "./x --all": false, "cat a/./b": false, "cat a//b.md": false,
	} {
		judge(writeProtectBatch, `{"commands":["`+command+`"]}`, deny)
	}
	judge(writeProtectIndex, `{"path":"docs//coding-conventions.md"}`, true)
	judge(writeProtectIndex, `{"path":"docs//other.md"}`, false)
	writeProtectLayer(t, w, `{"protected_paths":["*/notes/plan.md"]}`)
	judge(writeProtectBatch, `{"commands":["cat x/notes//plan.md"]}`, true)
	judge(writeProtectBatch, `{"commands":["cat x/notes//other.md"]}`, false)
	put("{")
	if said := judge(writeProtectIndex, `{"path":"src/a.go"}`, true); !strings.Contains(said, schema) || !strings.Contains(said, "Repair that file") || strings.Contains(said, "protected-paths.json") {
		t.Errorf("the refusal does not name the schema alone: %q", said)
	}
	judge(writeProtectBatch, `{"commands":["cat src/a.go"]}`, true)
	if log := writeProtectLogText(t, w); !strings.Contains(log, "- Cause: unreadable schema `"+schema+"`") || strings.Contains(log, "layer file") {
		t.Errorf("the log does not name the schema: %q", log)
	}
	if err := os.Remove(schema); err != nil {
		t.Fatal(err)
	}
	// A fault that is none of the JSON: the refusal is true of it too.
	if err := os.Mkdir(schema, 0o755); err != nil {
		t.Fatal(err)
	}
	if said := judge(writeProtectIndex, `{"path":"src/a.go"}`, true); !strings.Contains(said, "cannot be opened, or is not one JSON text in UTF-8") || !strings.Contains(said, schema) {
		t.Errorf("a schema that is a directory: %q", said)
	}
	if err := os.Remove(schema); err != nil {
		t.Fatal(err)
	}
	judge(writeProtectIndex, `{"path":"src/a.go"}`, false)
	writeProtectLayer(t, w, "{")
	if said := judge(writeProtectIndex, `{"path":"src/a.go"}`, true); !strings.Contains(said, "protected-paths.json is malformed") {
		t.Errorf("a malformed list: %q", said)
	}
}
