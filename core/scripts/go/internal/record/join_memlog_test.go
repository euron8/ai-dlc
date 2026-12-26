package record

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestJoinMemlogLines(t *testing.T) {
	through := " p1: " + JoinMemlogPhrase + " a"
	for _, c := range []struct {
		line string
		want JoinMemlogRow
	}{
		{"- (event) Render" + through, JoinMemlogRow{Kind: JoinMemlogRender, Through: true}},
		{" \t* (event by lead)\tRender" + through, JoinMemlogRow{Kind: JoinMemlogRender, Through: true}},
		{"-(event) Rendered" + through, JoinMemlogRow{Kind: JoinMemlogRender, Through: true}},
		{"- (event) Render (fold): ran no renderer", JoinMemlogRow{Kind: JoinMemlogRender}},
		{"- (event) Render p1: Re-derived from memlog through a", JoinMemlogRow{Kind: JoinMemlogRender}},
		{"- (event) render" + through, JoinMemlogRow{}},
		{"- (event)Render" + through, JoinMemlogRow{}},
		{"- (event)\u00a0Render" + through, JoinMemlogRow{}},
		{"- (events) Render" + through, JoinMemlogRow{}},
		{"(event) Render" + through, JoinMemlogRow{}},
		{"- (event) Hand-edit" + through, JoinMemlogRow{}},
		{"- (decision) a", JoinMemlogRow{Kind: JoinMemlogDecision}},
		{"- (decision by pm) b", JoinMemlogRow{Kind: JoinMemlogDecision}},
		{"- (decision by \xff) b", JoinMemlogRow{Kind: JoinMemlogDecision}},
		{"- (Decision) a", JoinMemlogRow{}},
		{"- (decisions) a", JoinMemlogRow{}},
		{"- (event) Correction p2: line 12 \"x\"", JoinMemlogRow{Kind: JoinMemlogCorrection, Names: 12}},
		{"- (event) Correction p2:line 007x", JoinMemlogRow{Kind: JoinMemlogCorrection, Names: 7}},
		{"- (event) Correction p2: line twelve", JoinMemlogRow{Kind: JoinMemlogCorrection}},
		{"- (event) Correction p2: the line 12", JoinMemlogRow{Kind: JoinMemlogCorrection}},
		{"- (event) Correction p2: Line 12", JoinMemlogRow{Kind: JoinMemlogCorrection}},
		{"- (event at 10:30) Correction p2: line 12", JoinMemlogRow{Kind: JoinMemlogCorrection}},
		{"- (event) Correction p2: line 99999999999999999999", JoinMemlogRow{Kind: JoinMemlogCorrection}},
	} {
		got := JoinMemlogParse([]byte("x\n" + c.line)).Rows
		if c.want.Kind == "" {
			if len(got) != 0 {
				t.Errorf("%q: got %+v, want no row", c.line, got)
			}
			continue
		}
		c.want.Line, c.want.Text = 2, c.line
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%q: got %+v, want %+v", c.line, got, c.want)
		}
	}
}

func TestJoinMemlogFrontmatter(t *testing.T) {
	for _, c := range []struct {
		name, text  string
		front, body []string
		end         int
		open        bool
	}{
		{"nothing", "", nil, nil, 0, false},
		{"closed", "---\nupdated: x\n---\n- (decision) a\n", []string{"updated: x"}, []string{"- (decision) a"}, 3, false},
		{"none", "# t\n---\nb", nil, []string{"# t", "---", "b"}, 0, false},
		{"never closed", "---\na\n", nil, []string{"---", "a"}, 0, true},
		{"a carriage return is part of the line", "---\r\na\n---\n", nil, []string{"---\r", "a", "---"}, 0, false},
	} {
		m := JoinMemlogParse([]byte(c.text))
		if m.FrontEnd != c.end || m.FrontOpen != c.open || len(m.Body) != len(c.body) ||
			(len(c.body) > 0 && !reflect.DeepEqual(m.Body, c.body)) || !reflect.DeepEqual(m.Front, c.front) {
			t.Errorf("%s: got %+v", c.name, m)
		}
	}
	if m := JoinMemlogParse([]byte("---\nx: y\n---\n- (decision) a\n")); len(m.Rows) != 1 || m.Rows[0].Line != 4 {
		t.Errorf("line numbers count the frontmatter: %+v", m.Rows)
	}
}

func TestJoinMemlogOfSprint(t *testing.T) {
	w, _ := basetest.World(t)
	put := func(dir string) string {
		t.Helper()
		d := OutputPath(w, "specs/"+dir)
		if err := w.FS.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.WriteFile(d+"/"+JoinMemlogName, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return d + "/" + JoinMemlogName
	}
	check := func(what string, sprint int, path string, found int) {
		t.Helper()
		p, n, err := JoinMemlogOfSprint(w, sprint)
		if err != nil || p != path || n != found {
			t.Errorf("%s: got %q %d %v, want %q %d", what, p, n, err, path, found)
		}
	}
	check("no specs directory", 7, "", 0)
	put("s70/k")
	put("s7")
	put("s7/.hidden")
	put("s7/deep/er")
	check("none one level down", 7, "", 0)
	one := put("s7/k")
	check("one", 7, one, 1)
	check("no sprint", 0, "", 0)
	put("s7/other")
	check("two", 7, "", 2)
	if err := w.FS.WriteFile(OutputPath(w, "specs/s8"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("a file where the directory would be", 8, "", 0)
}
