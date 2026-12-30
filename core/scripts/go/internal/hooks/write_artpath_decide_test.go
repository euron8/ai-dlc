package hooks

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/state"
)

// A name is ours to judge when it carries a token and is no slot, whatever other bytes it holds.
func TestWriteArtpathNamed(t *testing.T) {
	for name, want := range map[string]bool{
		"s312-x.md": true, "x-s312.md": true, "x-S312-y.md": true, "sprint-312.md": true, "s312.md": true, "S312": true, "s312-": true,
		"s312": false, "x.md": false, "": false, "xs312.md": false, "s312x.md": false, "x_s312.md": false, "Sprint-312.md": false,
		"s312-x y.md": true, "s312-x\t.md": true, "s312-x.md\r": true, "s312 x.md": false,
		"s312-é.md": true, "é-s312.md": true, "s312-x\u00a0.md": true, "s312-\u2014.md": true, "s312-\xff.md": true, "és312.md": false, "s312é.md": false,
		"\uff53312-x.md": false, "s\uff13\uff11.md": false, "s312-x,y.md": true, "s312-x\n.md": true, "x\u2013s312.md": false,
	} {
		if got := writeArtpathNamed(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestWriteArtpathJudge(t *testing.T) {
	r := state.SyncPathsRules{Roots: []string{"a"}, Areas: []string{"a/b"}, NotSprint: []string{"s93-2", "adr-s162"}}
	const two, reads = "!names 2 different sprints", "!where `check artifact-paths` answers AMBIGUOUS"
	rows := []struct{ rel, want string }{ // want "": not blamed; "!" and a reason: blamed, and no place
		{"a/b/s312-x.md", "a/b/s312/x.md"},
		{"a/b/x-s312-y.md", "a/b/s312/x-y.md"},
		{"a/b/x-S312.md", "a/b/s312/x.md"},
		{"a/b/sprint-312-x.md", "a/b/s312/x.md"},
		{"a/b/x-sprint-312.md", "a/b/s312/x.md"},
		{"a/b/s312.md", "a/b/s312/b.md"},
		{"a/b/s312.tar.gz", "a/b/s312/b.tar.gz"},
		{"a/b/x-s312.tar.gz", "a/b/s312/x.tar.gz"},
		{"a/b/S312", "a/b/s312/b"},
		{"a/b/.x-s312.md", "a/b/s312/.x.md"},
		{"a/b/x--s312--y.md", "a/b/s312/x-y.md"},
		{"a/b/x-sprint-312-s312.md", "a/b/s312/x.md"},
		{"a/b/sprint-sprint-12.md", "a/b/s12/sprint.md"},
		{"a/b/sprint-s312-5.md", reads}, // taking one token out must not leave another
		{"a/b/s007-x-s7.md", two},       // one sprint, two spellings
		{"a/b/s007-x.md", "a/b/s7/x.md"},
		{"a/b/s0-x.md", "a/b/s0/x.md"},

		// numbers of more than fifteen digits are one number to the judge of the name; the place tells them apart
		{"a/b/s1234567890123456/x-s1234567890123457.md", two},
		{"a/b/s123456789012345/x-s123456789012346.md", ""},

		// the slot is there already
		{"a/b/s312/s312-x.md", "a/b/s312/x.md"},
		{"a/b/s312/sub/s312-x.md", "a/b/s312/sub/x.md"},
		{"a/b/s7/s007-x.md", two},
		{"a/b/s007/s007-x.md", "a/b/s007/x.md"},
		{"a/b/S312/s312-x.md", "a/b/s312/x.md"}, // not a slot
		{"a/b/xs312/s312-x.md", "a/b/s312/xs312/x.md"},

		// quiet
		{"a/b/s312", ""}, {"a/b/x.md", ""}, {"a/b/s312/x.md", ""}, {"a/s312-dir/x.md", ""}, {"s312-x.md", ""},
		{"a/b/s312-s313.md", ""}, {"a/b/s311/s312-x.md", ""}, {"a/sprint-311/s312-x.md", ""}, {"a/x.S311/s312-x.md", ""},
		{"a/b/s312-\u00e9.md", "a/b/s312/\u00e9.md"}, {"a/b/s312-x\u00a0.md", "a/b/s312/x\u00a0.md"}, {"a/b/\u00e9-s312.md", "a/b/s312/\u00e9.md"}, {"a/b/", ""},

		// blanks and control characters in a name
		{"a/b/s312-x y.md", "a/b/s312/x y.md"},
		{"a/b/s312-x.md\r", "a/b/s312/x.md\r"},
		{"a/b/s312-x\t.md", "!the path holds a tab or a newline"},
		{"a/b/s312 x.md", ""},

		// a directory's name may hold any character
		{"a/\u00e9 b/s312-x.md", "a/\u00e9 b/s312/x.md"},
		{"a/\uff53311/s312-x.md", "a/\uff53311/s312/x.md"},

		// declared ids
		{"a/b/s93-2.md", ""}, {"a/b/x-s93-2-y.md", ""}, {"a/b/S93-2.md", ""}, {"a/b/adr-s162.md", ""},
		{"a/b/s93-2-s312.md", "a/b/s312/s93-2.md"},
		{"a/b/s312-ADR-S162-x.md", "a/b/s312/ADR-S162-x.md"},
		{"a/s93-2/s312-x.md", "a/s93-2/s312/x.md"},
		{"a/b/s93-3.md", "a/b/s93/3.md"}, // near a declared id, not it
		{"a/b/xs93-2-s93.md", "a/b/s93/xs93-2.md"},
	}
	for _, c := range rows {
		blamed := writeArtpathBlamed(c.rel, r.NotSprint)
		if blamed != (c.want != "") {
			t.Errorf("%q: blamed %v, want %q", c.rel, blamed, c.want)
		}
		if !blamed {
			continue
		}
		at := writeArtpathPlaceOf(r, nil, c.rel, state.SyncPathsHeader{})
		if why, none := strings.CutPrefix(c.want, "!"); none {
			if at.Dest != "" || !strings.Contains(at.Why, why) {
				t.Errorf("%q: %+v, want no place and %q", c.rel, at, why)
			}
			continue
		}
		if at.Dest != c.want || at.Why != "" {
			t.Errorf("%q: %+v, want %q", c.rel, at, c.want)
		}
		// What is suggested must itself pass, and stay where it is put.
		if writeArtpathBlamed(at.Dest, r.NotSprint) {
			t.Errorf("%q: the suggestion %q is blamed again", c.rel, at.Dest)
		}
		name, _ := base.ArtifactMask(r.NotSprint, at.Dest[strings.LastIndexByte(at.Dest, '/')+1:])
		if base.SprintToken(name) {
			t.Errorf("%q: the suggestion %q carries a token", c.rel, at.Dest)
		}
	}
	// Without the declarations the same names are blamed.
	if !writeArtpathBlamed("a/b/s93-2.md", nil) {
		t.Error("an id nobody declared is not blamed")
	}
	// Where the declarations could not be read there is a reason and no place.
	if at := writeArtpathPlaceOf(r, errors.New("trouble"), "a/b/s312-x.md", state.SyncPathsHeader{}); at.Dest != "" || !strings.Contains(at.Why, "trouble") {
		t.Errorf("unread: %+v", at)
	}
}

func TestWriteArtpathUnder(t *testing.T) {
	roots := []string{"a/b", "", "c"}
	for rel, want := range map[string]bool{"a/b/x": true, "c/d/x": true, "a/bc/x": false, "a/x": false, "a/b": false, "x/a/b/y": false, "A/b/x": false, "a/b\u00a0/x": false} {
		if got := writeArtpathUnder(roots, rel); got != want {
			t.Errorf("%q: %v", rel, got)
		}
	}
}

func TestWriteArtpathSpelled(t *testing.T) {
	for in, want := range map[string]string{
		"/p/a/x": "/p/a/x", "//p//a/x": "/p/a/x", "/p/./a/x/.": "/p/a/x", "/p/b/../a/x": "/p/a/x", "/p/../../a": "/a", "/": "/",
		"/p/..a/x": "/p/..a/x", "/p/\uff0e\uff0e/x": "/p/\uff0e\uff0e/x", "/p/ /x": "/p/ /x",
	} {
		if got := writeFolded(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestWriteArtpathWords(t *testing.T) {
	for text, want := range map[string]bool{
		"mv x a/s312-x.md": true, "s312-x.md": true, "a\ts312-x.md\tb": true, "a\rs312-x.md\r": true, "\u00a0s312-x.md\u00a0": true,
		"\u00e9s312-x.md": true, "\uff0fs312-x.md\uff0f": true, "'s312.md'": true, "(sprint-3)": true, "-S3": true,
		"": false, "ls a/s312/x.md": false, "ls a/s312": false, "x.md": false, "xs312.md": false, "s 312": false, "\uff53312-x": false, "s31\uff12-": false,
	} {
		if got := writeArtpathWords([]string{"nothing here", text}); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if writeArtpathWords([]string{"s", "312-x.md"}) {
		t.Error("two texts are read as one word")
	}
	if writeArtpathWords(nil) {
		t.Error("no text holds a word")
	}
}

func TestWriteArtpathTexts(t *testing.T) {
	join := func(cmd, resp string) string {
		return strings.Join(writeArtpathTexts(json.RawMessage(cmd), json.RawMessage(resp)), "|")
	}
	rows := []struct{ cmd, resp, want string }{
		{`"ls"`, `"out"`, "ls|out"},
		{`"ls"`, ``, "ls"},
		{``, `{"stdout":"a\ns312-x.md"}`, "a\ns312-x.md"},
		{`null`, `{"a":[{"b":["deep"]}]}`, "deep"},
		{`["s1-x"]`, `null`, ""}, // a command is a string
		{`7`, `false`, ""},
		{`"ls"`, `{"n":1e9999,"stdout":"s312-x.md"}`, "ls|s312-x.md"},
		{`"ls"`, `{"s312-x.md":1}`, "ls"}, // a key is not a string value
		{`"s312-\u0000x.md"`, `"s3\u000012.md"`, "s312-x.md|s312.md"},
		{`"\u0000"`, `""`, ""},
		{`"a s312-x.md\n\n"`, ``, "a s312-x.md\n\n"},
	}
	for _, r := range rows {
		if got := join(r.cmd, r.resp); got != r.want {
			t.Errorf("%s %s: %q, want %q", r.cmd, r.resp, got, r.want)
		}
	}
}

// Recorded once from the system's cksum, fed the path and a newline.
func TestWriteArtpathKey(t *testing.T) {
	for p, want := range map[string]string{
		"docs/" + "reviews/s312-x.md": "1763894557-23",
		"docs/é/" + "s7-a b.md":       "1664573997-18",
		"":                            "3515105045-1",
	} {
		if got := writeArtpathKey(p); got != want {
			t.Errorf("%q: %s, want %s", p, got, want)
		}
	}
	if crc, n := writeArtpathCksum(nil); crc != 4294967295 || n != 0 {
		t.Errorf("no bytes: %d %d", crc, n)
	}
}

func TestWriteArtpathLine(t *testing.T) {
	got := writeArtpathLine("a/it's b/s3-x.md", writeArtpathPlace{Dest: "a/it's b/s3/x.md"})
	want := `- a/it's b/s3-x.md -> a/it's b/s3/x.md    remedy: mkdir -p 'a/it'\''s b/s3' && [ ! -e 'a/it'\''s b/s3/x.md' ] && [ ! -L 'a/it'\''s b/s3/x.md' ] && mv -n 'a/it'\''s b/s3-x.md' 'a/it'\''s b/s3/x.md'` + "\n"
	if got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}
