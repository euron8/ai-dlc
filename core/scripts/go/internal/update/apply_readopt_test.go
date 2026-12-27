package update

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const applyOvrHead = "---\nshadows: steps/a.md#One\nbase_sha: abc1234\nreason: |\n  Ours is\n  kept.\nkind: x\n---\n"

func TestApplyOverrideParse(t *testing.T) {
	basetest.Beside(t)
	o, err := applyOverrideParse([]byte(applyOvrHead + "\n## One\n---\n"))
	if err != nil || o.Shadows != "steps/a.md#One" || o.BaseSHA != "abc1234" || string(o.Head) != applyOvrHead ||
		string(o.Body) != "\n## One\n---\n" || !slices.Equal(o.Reason, []string{"Ours is", "kept."}) {
		t.Errorf("%+v, %v", o, err)
	}
	for name, bad := range map[string]string{
		"empty": "", "no fence": "shadows: a\n", "not closed": "---\nbase_sha: a\n", "NUL": applyOvrHead + "\x00",
		"no base": "---\nshadows: a\n---\n", "two bases": "---\nbase_sha: a\nbase_sha: b\n---\n",
		"CR fence": "---\r\nbase_sha: a\r\n---\r\n", "BOM": "\ufeff" + applyOvrHead, "bad UTF-8": applyOvrHead + "\xff",
		"backslash in a file": "---\nshadows: s\\.md#One\nbase_sha: a\n---\n", "backslash in a heading": "---\nshadows: s.md#O\\ne\nbase_sha: a\n---\n",
	} {
		if o, err := applyOverrideParse([]byte(bad)); err == nil {
			t.Errorf("%s was read as %+v", name, o)
		}
	}
}

func TestApplyShadowOf(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		value, file string
		anchors     []string
		files       int
	}{
		{"steps/a.md#One, #Two", "steps/a.md", []string{"One", "Two"}, 1},
		{"steps/a.md#One, steps/b.md#Two", "", []string{"One", "Two"}, 2},
		{"steps/a.md", "steps/a.md", nil, 1},
		{"steps/a.md\t#One", "steps/a.md\t", []string{"One"}, 1},
		{"steps/a.md#One#Two, #x#Three", "steps/a.md", []string{"Two", "Three"}, 1},
		{"steps/a .md # One ,\t", "steps/a.md", []string{"One"}, 1},
		{",steps/a.md#One", "", []string{"One"}, 2},
		{"steps/a.md#One, #\t", "steps/a.md", []string{"One", "\t"}, 1},
		{"steps/a.md#One, #Two#", "steps/a.md", []string{"One", ""}, 1},
		{"", "", nil, 1},
	} {
		if s := applyShadowOf(c.value); s.File != c.file || !slices.Equal(s.Anchors, c.anchors) || len(s.Files) != c.files {
			t.Errorf("%q: %+v", c.value, s)
		}
	}
}

func TestApplyDrift(t *testing.T) {
	basetest.Beside(t)
	const old, new = "The first rule everyone here obeys.", "The first rule nobody here obeys now."
	sec := func(s ...string) [][]byte {
		var out [][]byte
		for _, x := range s {
			out = append(out, []byte("## H\n\n"+x+"\n"))
		}
		return out
	}
	for _, c := range []struct {
		name, body       string
		base, theirs     [][]byte
		stale, unadopted []string
	}{
		{"copied the old text", old, sec(old), sec(new), []string{old}, []string{new}},
		{"took the new text", new, sec(old), sec(new), nil, nil},
		{"wrapped at another column", "The first rule nobody\nhere obeys now.", sec(old), sec(new), nil, nil},
		{"quoted only in a comment", "<!-- " + new + " -->", sec(old), sec(new), nil, []string{new}},
		{"a comment mark in a code span", "`<!--` " + new, sec(old), sec(new), nil, nil},
		{"turned round, body keeps the old", old, sec(old), sec("Never: " + old), []string{old}, []string{"Never: " + old}},
		{"turned round, body has the new", "Never: " + old, sec(old), sec("Never: " + old), nil, nil},
		{"moved to another shadowed section", old, sec(old, "x"), sec("x", old), nil, nil},
		{"too short to say", "STOP on any red.", sec("STOP on any red."), sec("x"), nil, nil},
		{"a no-break space ends the line", old, sec(old + "\u00a0"), sec(new), []string{old}, []string{new}},
	} {
		stale, unadopted, err := applyDrift([]byte(c.body), c.base, c.theirs)
		if err != nil || !slices.Equal(stale, c.stale) || !slices.Equal(unadopted, c.unadopted) {
			t.Errorf("%s: stale %q, unadopted %q", c.name, stale, unadopted)
		}
	}
}

func TestApplyDriftDamaged(t *testing.T) {
	basetest.Beside(t)
	ok := [][]byte{[]byte("## H\n")}
	for _, bad := range []string{"\xff", "\x00"} {
		b := [][]byte{[]byte(bad)}
		for i, in := range [][3][][]byte{{b, ok, ok}, {ok, b, ok}, {ok, ok, b}} {
			if s, u, err := applyDrift(in[0][0], in[1], in[2]); err == nil {
				t.Errorf("%q in text %d: %q, %q", bad, i, s, u)
			}
		}
	}
}

func TestApplyStamped(t *testing.T) {
	basetest.Beside(t)
	in := applyOvrHead + "body\nbase_sha: not this one\n"
	got, err := applyStamped([]byte(in), "def", "")
	if want := strings.Replace(in, "abc1234", "def", 1); err != nil || string(got) != want {
		t.Errorf("%q, %v", got, err)
	}
	got, err = applyStamped([]byte(in), "def", `keeps \n and & as they are`)
	want := strings.Replace(strings.Replace(in, "abc1234", "def", 1), "  kept.\n", "  kept.\n  keeps \\n and & as they are\n", 1)
	if err != nil || string(got) != want {
		t.Errorf("%q, %v", got, err)
	}
	last := "---\nbase_sha: a\nreason: r\n---\n"
	if got, err = applyStamped([]byte(last), "b", "n"); err != nil || string(got) != "---\nbase_sha: b\nreason: r\n  n\n---\n" {
		t.Errorf("reason last: %q, %v", got, err)
	}
	for _, c := range [][2]string{{"---\nbase_sha: a\n---\n", "n"}, {applyOvrHead, "two\nlines"}, {"none", ""}} {
		if got, err := applyStamped([]byte(c[0]), "b", c[1]); err == nil {
			t.Errorf("%q with note %q was stamped: %q", c[0], c[1], got)
		}
	}
}

func TestApplyConflictLines(t *testing.T) {
	basetest.Beside(t)
	if got := applyConflictLines([]byte("a\n<<<<<<< x\n=======\n b =======\n>>>>>>> y")); !slices.Equal(got, []int{2, 3, 5}) {
		t.Error(got)
	}
}

func TestApplyAdoptNames(t *testing.T) {
	basetest.Beside(t)
	want := []string{`steps/gate\055validation.md`, "s.md"}
	if got := applyAdoptNames("hooks: "+want[0]+"#A, s.md\n", "hooks"); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
