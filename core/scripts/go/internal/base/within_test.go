package base

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Where a name leads, of names in a tree and beside it. A tree of plain files in the test's own directory (standards 5.10, degree 1): no
// row changes it.
func TestWithin(t *testing.T) {
	t.Parallel()
	at, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"tree/sub/deep", "beside", "tree/closed", "shut"} {
		if err := os.MkdirAll(filepath.Join(at, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"tree/f", "tree/sub/g", "beside/h"} {
		if err := os.WriteFile(filepath.Join(at, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"in": "tree/sub", "tree/out": "../beside/h", "tree/way": "sub", "tree/gone": "sub/none", "top": at + "/tree", "loop": "loop", "tree/loop": "loop", "nowhere": "x/y"} {
		if err := os.Symlink(to, filepath.Join(at, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"tree/closed", "shut"} {
		if err := os.Chmod(filepath.Join(at, d), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(at, d), 0o755) })
	}
	in := NewWithin(OSFS(""), at+"/top") // the top is named by a link
	for name, want := range map[string]string{
		"tree":                      "in <> there",
		"tree/":                     "in <> there",
		"tree/f":                    "in <f> there",
		"top/sub/../f":              "in <f> there",
		"beside/../tree/f":          "in <f> there",
		"in/g":                      "in <sub/g> there",
		"in/../f":                   "in <f> there", // from where the link leads
		"tree/way/g":                "in <sub/g> there [way]",
		"tree/way/../way/g":         "in <sub/g> there [way way]",
		"tree/none":                 "in <none> gone, near tree",
		"tree/none/a/../b":          "in <none/b> gone, near tree",
		"tree/f/x":                  "in <f/x> gone, near tree/f",
		"tree/gone":                 "in <sub/none> gone, near tree/sub [gone]",
		"tree/out":                  "out there [out]",
		"tree/..":                   "out there",
		"beside/h":                  "out there",
		"beside/none":               "out gone",
		"gone/a/../../tree/f":       "in <f> there",
		"loop":                      "out gone",
		"nowhere":                   "out gone",
		"shut/x":                    "out gone",
		strings.Repeat("long", 400): "out gone",
		"tree/closed":               "in <closed> there",
		"tree/closed/x":             "error",
		"tree/loop":                 "error",
	} {
		got := "error"
		if p, err := in.Find(at + "/" + name); err == nil {
			got = "out"
			if p.Inside {
				got = "in <" + p.Rel + ">"
			}
			if p.There {
				got += " there"
			} else {
				got += " gone"
				if p.Inside {
					got += ", near " + strings.TrimPrefix(p.Near, at+"/")
				}
			}
			if len(p.Links) > 0 {
				got += " [" + strings.Join(p.Links, " ") + "]"
			}
		}
		if got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if _, err := in.Find("tree"); err == nil {
		t.Error("a relative name has an answer")
	}
	// A name asked for in other letters is the stored one, on a disk where both open one file.
	if _, err := os.Stat(at + "/tree/SUB/G"); err == nil {
		if p, err := in.Find(at + "/TREE/SUB/G"); err != nil || p.Rel != "sub/g" {
			t.Errorf("in other letters: %+v %v", p, err)
		}
	}
	// A tree that is not there holds nothing, and that is an error.
	if p, err := NewWithin(OSFS(""), at+"/no").Find(at + "/beside"); err == nil {
		t.Errorf("a tree that is not there: %+v", p)
	}
}

// ChangeTime moves when content or mode change, and setting the other times back does not hide it.
func TestInfoChangeTime(t *testing.T) {
	t.Parallel()
	fsys, at := OSFS(""), filepath.Join(t.TempDir(), "f")
	look := func() Info {
		t.Helper()
		st, err := fsys.Lstat(at)
		if err != nil || st.ChangeTime.IsZero() {
			t.Fatalf("%+v %v", st, err)
		}
		return st
	}
	if err := os.WriteFile(at, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	was := look()
	if err := os.WriteFile(at, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(at, was.AccessTime, was.ModTime); err != nil {
		t.Fatal(err)
	}
	if now := look(); !now.ChangeTime.After(was.ChangeTime) || !now.ModTime.Equal(was.ModTime) {
		t.Errorf("changed at %v, before at %v", now.ChangeTime, was.ChangeTime)
	}
}
