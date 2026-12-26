package record

import (
	"strings"
	"testing"
)

// positionWideRows are one position bullet each, the plain one first.
func positionWideRows() []string {
	rows := []string{"- current_step_file: a.md"}
	for _, c := range []string{"\u00a0", "\u2003"} {
		rows = append(rows, "- current_step_file:"+c+"a.md", "- current_step_file: a.md"+c, "- current_step_file:"+c+"a.md"+c,
			"- current_step_file: a.md"+c+"\u2014 soon", c+"- current_step_file: a.md", c+"- current_step_file:"+c+"a.md"+c)
	}
	return rows
}

// The recover hook reads the file of every row under a UTF-8 locale.
func TestPositionOfOneBulletAgainstShell(t *testing.T) {
	prog := m1bShellPath(t, "hooks", "ai-dlc-recover")
	parts := m1bPart(t, prog, "AI_DLC_POS_BULLET_RE=", "'") + m1bPart(t, prog, "AI_DLC_POS_LABEL_RE=", "'") + m1bPart(t, prog, "AI_DLC_POS_BASE_SED=", "'") +
		m1bPart(t, prog, "pos_value()", "}") + m1bPart(t, prog, "pos_base()", "}")
	rows := positionWideRows()
	script := parts + `for l; do if printf '%s\n' "$l" | grep -iE "$AI_DLC_POS_BULLET_RE" | grep -ivE "$AI_DLC_POS_LABEL_RE" >/dev/null; then pos_base "$(pos_value "$l")"; else echo; fi; done`
	read := 0
	m1bBoth(t, script, rows, func(t *testing.T, i int, got string) {
		if got == "a.md" {
			read++
		}
	})
	if read < len(rows)+1 { // every row under the UTF-8 locale, the plain one under both
		t.Errorf("the hook read the file %d times of %d rows", read, len(rows))
	}
}

// One position bullet is one file, whatever white space stands beside its name; it is the file the recover hook
// reads under a UTF-8 locale. Two files stay two under either locale.
func TestPositionOfOneBulletWithAWideSpace(t *testing.T) {
	const head = "## Pipeline Position\n"
	for _, row := range positionWideRows() {
		r := SnapshotPosition(SnapshotParse([]byte(head + row + "\n")))
		if r.StepFile != "a.md" || !r.FromBullet || r.Loose || r.Ambiguous {
			t.Errorf("%q: %+v", row, r)
		}
	}
	for _, two := range []string{
		"- current_step_file: a.md\n\u00a0- current_step_file: b.md\n",
		"- current_step_file:\u00a0a.md\n- current_step_file: b.md\n",
		"- current_step_file: a.md\n- current_step_file:\u00a0a.md\n",          // two names under the C locale
		"- current_step_file:\u00a0- b.md\n- current_step_file:\u00a0- c.md\n", // two names under a UTF-8 locale alone
	} {
		if r := SnapshotPosition(SnapshotParse([]byte(head + two))); !r.Ambiguous || r.StepFile != "" {
			t.Errorf("%s: %+v", strings.ReplaceAll(two, "\n", "|"), r)
		}
	}
	// A bullet of the section comes before a line elsewhere that names the key.
	if r := SnapshotPosition(SnapshotParse([]byte("## Notes\n- current_step_file: old.md\n" + head + "\u00a0- current_step_file: a.md\n"))); r.StepFile != "a.md" {
		t.Errorf("a line of another section was read: %+v", r)
	}
}

// A snapshot that is not text is said to be that, wherever the byte stands, and is read as its bytes are: the shell
// reads the bullet under one locale or none, so a caller that refuses on a step file still has it.
func TestPositionOfASnapshotThatIsNoText(t *testing.T) {
	const head = "## Pipeline Position\n"
	for _, bad := range []string{"\xff", "\xa0", "\xc2", "\x00"} {
		for _, c := range []struct{ text, file string }{
			{head + "-" + bad + "current_step_file: a.md\n", "a.md"},
			{head + "- current_step_file" + bad + ": a.md\n", "a.md"},
			{head + "- current_step_file: a" + bad + "b.md\n", "a" + bad + "b.md"},
			{head + "- current_step_file: a.md\n## Notes\n" + bad + "\n", "a.md"},
		} {
			if r := SnapshotPosition(SnapshotParse([]byte(c.text))); !r.NotText || r.StepFile != c.file || !r.FromBullet || r.Loose || r.Ambiguous {
				t.Errorf("%q: %+v", c.text, r)
			}
			near := strings.ReplaceAll(c.text, bad, "")
			if r := SnapshotPosition(SnapshotParse([]byte(near))); r.NotText || r.StepFile == "" {
				t.Errorf("%q: %+v", near, r)
			}
		}
		if r := SnapshotPosition(SnapshotParse([]byte("## Pipeline " + bad + "Position\n- current_step_file: a.md\n"))); !r.NotText || r.StepFile != "a.md" || !r.Loose {
			t.Errorf("the heading with %q: %+v", bad, r)
		}
		two := head + "- current_step_file: a.md\n- current_step_file: b.md\n" + bad + "\n"
		if r := SnapshotPosition(SnapshotParse([]byte(two))); !r.NotText || r.StepFile != "" || !r.Ambiguous {
			t.Errorf("%q: %+v", two, r)
		}
	}
}
