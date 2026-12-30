package record

import "testing"

// A sprint id is written as --init takes it, in digits, and where it is read, at the left margin. Each refused
// value stands beside one that is written. Without the section named, an indented line is refused too.
func TestSnapshotSprintIsWrittenAsItIsRead(t *testing.T) {
	const line = "- sprint_id: 7\n"
	indented := snapshotTestEdit(t, snapshotTestDoc, line, "  "+line)
	bold := snapshotTestEdit(t, snapshotTestDoc, line, "- **sprint_id:** 7 (b)\n")
	absent := snapshotTestEdit(t, snapshotTestDoc, line, "")
	for _, c := range []struct {
		label, text, value, want string // want is the sprint read afterwards; "" for a refusal
		scoped                   bool   // only the form that names the section
	}{
		{label: "digits", text: snapshotTestDoc, value: "13", want: "13"},
		{label: "digits on an indented line", text: indented, value: "13", want: "13", scoped: true},
		{label: "digits on a bold line", text: bold, value: "13", want: "13"},
		{label: "digits where no line is", text: absent, value: "13", want: "13", scoped: true},
		{label: "a word", text: snapshotTestDoc, value: "none"},
		{label: "a word where no line is", text: absent, value: "none", scoped: true},
		{label: "a word on an indented line", text: indented, value: "TBD"},
		{label: "digits and a letter", text: snapshotTestDoc, value: "13x"},
		{label: "a letter and digits", text: snapshotTestDoc, value: "S13"},
		{label: "two numbers", text: snapshotTestDoc, value: "13 14"},
		{label: "a tab before digits", text: snapshotTestDoc, value: "\t13"},
		{label: "a blank before digits", text: snapshotTestDoc, value: " 13"},
		{label: "a blank behind digits", text: snapshotTestDoc, value: "13 "},
		{label: "nothing", text: snapshotTestDoc, value: ""},
		{label: "digits of another script", text: snapshotTestDoc, value: "\u0661\u0663"},
		{label: "a wide space behind digits", text: snapshotTestDoc, value: "13\u00a0"},
		{label: "a byte that is no text", text: snapshotTestDoc, value: "13\xff"},
		{label: "a NUL", text: snapshotTestDoc, value: "13\x00"},
	} {
		ops := []snapshotOp{{Name: "set-in", A: SnapshotSectionSprint, B: snapshotSprintKey, C: c.value}}
		if !c.scoped {
			ops = append(ops, snapshotOp{Name: "set", A: snapshotSprintKey, B: c.value})
		}
		for _, op := range ops {
			got, _, ref := snapshotTestApply(c.text, op)
			if c.want == "" {
				if ref == nil || ref.Code != snapshotShape {
					t.Errorf("%s, %s: not refused: %+v", c.label, op.Name, ref)
				}
				continue
			}
			if ref != nil {
				t.Errorf("%s, %s: refused: %+v", c.label, op.Name, ref)
				continue
			}
			if id, _ := SnapshotSprintID(SnapshotParse([]byte(got))); id != c.want {
				t.Errorf("%s, %s: the sprint read is %q, want %q", c.label, op.Name, id, c.want)
			}
		}
	}
	// Another key of the section keeps its place and takes any word.
	other := snapshotTestEdit(t, snapshotTestDoc, line, "  - scope: a\n"+line)
	want := snapshotTestEdit(t, other, "  - scope: a\n", "  - scope: none\n")
	if got, _, ref := snapshotTestApply(other, snapshotOp{Name: "set", A: "scope", B: "none"}); ref != nil || got != want {
		t.Errorf("another key: refused %+v, wrote %q", ref, got)
	}
}

// --set of the sprint id replaces its one line and leaves every other as it was: an indented line goes to the section's
// end, its neighbours stay keys, and words that only look like the line stay. What --set cannot tell is refused.
func TestSnapshotSprintReplacesOneLine(t *testing.T) {
	const line = "- sprint_id: 7\n"
	set := func(v string) snapshotOp {
		return snapshotOp{Name: "set-in", A: SnapshotSectionSprint, B: snapshotSprintKey, C: v}
	}
	for _, c := range []struct{ label, have, want string }{
		{"a plain line keeps its place", line + "- below: b\n", "- sprint_id: 8\n- below: b\n"},
		{"neighbours as far in", "  - above: a\n  - sprint_id: 7\n  - below: b\n", "  - above: a\n  - below: b\n- sprint_id: 8\n"},
		{"a neighbour less far in", "  - sprint_id: 7\n - below: b\n", " - below: b\n- sprint_id: 8\n"},
		{"a neighbour behind a tab", "  - sprint_id: 7\n\t- below: b\n", "\t- below: b\n- sprint_id: 8\n"},
		{"words that look like it", line + "- scope: |\n    - sprint_id: 6 is open\n- below: b\n", "- sprint_id: 8\n- scope: |\n    - sprint_id: 6 is open\n- below: b\n"},
		{"two lines", line + "- below: b\n- sprint_id: 6\n", ""},
		{"a line with lines of its own", "- sprint_id: none\n  - below: b\n", ""},
		{"an indented line with lines of its own", "  - sprint_id: 7\n    - below: b\n", ""},
		{"a part of the line above", "- below: b\n  - sprint_id: 7\n", ""},
	} {
		text := snapshotTestEdit(t, snapshotTestDoc, line, c.have)
		got, _, ref := snapshotTestApply(text, set("8"))
		if c.want == "" {
			if ref == nil {
				t.Errorf("%s: not refused, wrote %q", c.label, got)
			}
			continue
		}
		want := snapshotTestEdit(t, snapshotTestDoc, line, c.want)
		if ref != nil || got != want {
			t.Errorf("%s: refused %+v, wrote %q", c.label, ref, got)
			continue
		}
		if again, _, ref := snapshotTestApply(got, set("9")); ref != nil || again != snapshotTestEdit(t, want, "- sprint_id: 8", "- sprint_id: 9") {
			t.Errorf("%s: a second time: refused %+v, wrote %q", c.label, ref, again)
		}
		if again, _, ref := snapshotTestApply(got, snapshotOp{Name: "set", A: "below", B: "d"}); ref != nil || again != snapshotTestEdit(t, want, "- below: b", "- below: d") {
			t.Errorf("%s: its neighbour: refused %+v, wrote %q", c.label, ref, again)
		}
	}
	// An item elsewhere that opens like the line is no sprint line of the section, and stays.
	item := snapshotTestEdit(t, snapshotTestDoc, "- why\n", "- why\n- sprint_id: 6 has two open stories\n  before Friday\n")
	if got, _, ref := snapshotTestApply(item, set("8")); ref != nil || got != snapshotTestEdit(t, item, line, "- sprint_id: 8\n") {
		t.Errorf("an item elsewhere: refused %+v, wrote %q", ref, got)
	}
}
