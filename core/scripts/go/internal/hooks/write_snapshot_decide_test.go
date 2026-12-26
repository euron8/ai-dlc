package hooks

import (
	"encoding/json"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func writeSnapshotPayload(t *testing.T, tool, field string, value any) Payload {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"hook_event_name": evPre, "tool_name": tool, "tool_input": map[string]any{field: value}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A file tool's write of the snapshot is refused under every spelling of its name, and nothing else is.
func TestWriteSnapshotAnswer(t *testing.T) {
	name := record.SnapshotName
	for _, c := range []struct {
		why, tool, field, path string
		deny                   bool
	}{
		{"bare name", "Edit", "file_path", name, true},
		{"in a directory", "Write", "file_path", "/p/state/" + name, true},
		{"in any directory", "MultiEdit", "file_path", "elsewhere/" + name, true},
		{"a notebook edit reads its own field", "NotebookEdit", "notebook_path", "x/" + name, true},
		{"upper case", "Edit", "file_path", "x/PIPELINE-SNAPSHOT.MD", true},
		{"mixed case", "Write", "file_path", "Pipeline-Snapshot.md", true},
		{"a newline at the end", "Write", "file_path", "x/" + name + "\n", true},
		{"newlines at the end", "Edit", "file_path", name + "\n\n", true},
		{"a NUL inside", "Edit", "file_path", "x/pipeline-\x00snapshot.md", true},
		{"a NUL at the end", "Write", "file_path", name + "\x00", true},
		{"a doubled slash", "Edit", "file_path", "x//" + name, true},

		{"the history file", "Edit", "file_path", "x/" + record.SnapshotHistoryName, false},
		{"a backup", "Write", "file_path", "x/" + name + ".bak", false},
		{"a longer name", "Edit", "file_path", "x/my-" + name, false},
		{"a directory of that name", "Edit", "file_path", name + "/x.md", false},
		{"a slash at the end", "Write", "file_path", "x/" + name + "/", false},
		{"a space at the end", "Write", "file_path", name + " ", false},
		{"a tab at the end", "Write", "file_path", name + "\t", false},
		{"a carriage return at the end", "Write", "file_path", name + "\r", false},
		{"a newline inside", "Write", "file_path", "pipeline-\nsnapshot.md", false},
		{"a no-break space for the hyphen", "Edit", "file_path", "pipeline\u00a0snapshot.md", false},
		{"a full-width letter", "Edit", "file_path", "\uff50ipeline-snapshot.md", false},
		{"a long s", "Edit", "file_path", "pipeline-\u017fnapshot.md", false},
		{"a Kelvin sign", "Edit", "file_path", "pipeline-snapshot.m\u212a", false},
		{"a dotless i", "Edit", "file_path", "p\u0131peline-snapshot.md", false},
		{"any character for the dot", "Edit", "file_path", "pipeline-snapshotxmd", false},
		{"the wrong field for a notebook edit", "NotebookEdit", "file_path", name, false},
		{"the wrong field for an edit", "Edit", "notebook_path", name, false},
		{"another tool", "Read", "file_path", name, false},
		{"a tool name in another case", "edit", "file_path", name, false},
		{"no path", "Edit", "file_path", "", false},
	} {
		got := writeSnapshotAnswer(writeSnapshotPayload(t, c.tool, c.field, c.path))
		if (got.Deny != "") != c.deny {
			t.Errorf("%s (%s %q): denied %v, want %v", c.why, c.tool, c.path, got.Deny != "", c.deny)
		}
		if got.Context != "" || got.Feedback != "" || got.Allow != "" || got.Message != "" || len(got.Rewrite) > 0 {
			t.Errorf("%s: more than a deny: %+v", c.why, got)
		}
	}
	// A path of another kind is never the snapshot; a tool input that is no object names no path.
	for _, v := range []any{5, true, nil, []string{name}, map[string]string{"a": name}} {
		if got := writeSnapshotAnswer(writeSnapshotPayload(t, "Edit", "file_path", v)); got.Deny != "" {
			t.Errorf("a path given as %v was denied", v)
		}
	}
	p, err := frameParse([]byte(`{"hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":"` + name + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := writeSnapshotAnswer(p); got.Deny != "" {
		t.Error("a tool input that is a string was denied")
	}
}

// The deny names the one writer by a verb that is registered, and only forms its usage carries.
func TestWriteSnapshotDenyNamesAVerb(t *testing.T) {
	text := writeSnapshotDenyText()
	if !strings.Contains(text, "`"+writeSnapshotProgram+record.SnapshotUpdateVerb+"`") {
		t.Fatalf("the deny does not name the verb: %s", text)
	}
	var usage string
	found := false
	for _, v := range base.Verbs() {
		if v.Name == record.SnapshotUpdateVerb {
			found, usage = true, v.Usage
		}
	}
	if !found {
		t.Fatalf("%q is not a registered verb", record.SnapshotUpdateVerb)
	}
	if !strings.Contains(usage, "--help [<op>]") {
		t.Errorf("the deny points at --help and --help <op>, which the verb's usage does not carry: %q", usage)
	}
	if strings.ContainsAny(text, "\"\\\n") {
		t.Errorf("the deny holds a quote, a backslash or a newline: %q", text)
	}
	if strings.Contains(text, ".s"+"h") {
		t.Errorf("the deny names a script: %s", text)
	}
}

// The row is on the table for the four tools, can deny, and the attached function is this one.
func TestWriteSnapshotRow(t *testing.T) {
	for _, tool := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit"} {
		field := "file_path"
		if tool == "NotebookEdit" {
			field = "notebook_path"
		}
		p := writeSnapshotPayload(t, tool, field, "x/"+record.SnapshotName)
		var hit *Row
		for _, sel := range frameSelect(frameTable, evPre, p.MatchField, 1) {
			if sel.Row.Check == "snapshot-edit-deny" {
				r := sel.Row
				hit = &r
			}
		}
		if hit == nil || !hit.CanDeny {
			t.Fatalf("%s: the row is not chosen, or cannot deny: %+v", tool, hit)
		}
		f := frameFuncOf(*hit)
		if f == nil {
			t.Fatalf("%s: nothing is attached to the row", tool)
		}
		if got := f(base.World{}, p); got.Deny == "" {
			t.Errorf("%s: the attached function did not deny", tool)
		}
	}
}
