package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestBriefDeliverableReadsTheFirstLineOnly(t *testing.T) {
	rows := []struct {
		name, text, want string
		ok               bool
	}{
		{"a path", "x\nDeliverable: a/b.md\n", "a/b.md", true},
		{"no blank after the key", "Deliverable:a/b.md", "a/b.md", true},
		{"backticks and closing punctuation", "Deliverable: write `out/r.md`.\n", "out/r.md", true},
		{"an opening bracket", "Deliverable: (see a/b.md)\n", "a/b.md", true},
		{"a dotted name with no slash", "Deliverable: report.json\n", "report.json", true},
		{"a word with a pipe is passed over", "Deliverable: a|b/c d/e.md\n", "d/e.md", true},
		{"the first line decides", "Deliverable: none here\nDeliverable: a/b.md\n", "", false},
		{"a tab between the words", "Deliverable:\tnotes\ta/b.md\n", "a/b.md", true},
		{"cut at a NUL byte", "Deliverable: x\x00 a/b.md\n", "", false},
		{"the key is at the line's start", " Deliverable: a/b.md\n", "", false},
		{"the key's case is its own", "deliverable: a/b.md\n", "", false},
		{"a dot and no extension", "Deliverable: name.\n", "", false},
		{"no line", "nothing\n", "", false},
	}
	for _, r := range rows {
		got, ok := BriefDeliverable([]byte(r.text))
		if got != r.want || ok != r.ok {
			t.Errorf("%s: got %q %v, want %q %v", r.name, got, ok, r.want, r.ok)
		}
	}
}

func TestBriefPromptPathIsTheFirstBriefLine(t *testing.T) {
	rows := []struct {
		prompt, want string
		ok           bool
	}{
		{"role: x\nBrief: a/b.brief\nBrief: c\n", "a/b.brief", true},
		{"Brief:\t`a/b.brief` \n", "a/b.brief", true},
		{"Brief:   \nBrief: later\n", "", false},
		{" Brief: a\n", "", false},
		{"brief: a\n", "", false},
	}
	for _, r := range rows {
		got, ok := BriefPromptPath(r.prompt)
		if got != r.want || ok != r.ok {
			t.Errorf("%q: got %q %v, want %q %v", r.prompt, got, ok, r.want, r.ok)
		}
	}
}

func TestBriefExpandReadsOnlyAPlainFileInTheArea(t *testing.T) {
	w, _ := basetest.World(t)
	put := func(rel, text string) string {
		p := filepath.Join(w.Root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	area := BriefArea + "s1/rounds/r/"
	in := put(area+"a.brief", "Deliverable: x/y.md\n")
	put("elsewhere/a.brief", "Deliverable: x/y.md\n")
	put(area+"big.brief", strings.Repeat("x", BriefLimit+1))
	put(area+"full.brief", strings.Repeat("x", BriefLimit))
	if err := os.Symlink(in, filepath.Join(w.Root, area, "link.brief")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "elsewhere"), filepath.Join(w.Root, area, "out")); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name, prompt string
		ok           bool
	}{
		{"a brief in the area, from the root", "Brief: " + area + "a.brief\n", true},
		{"the same by its whole path", "Brief: " + in + "\n", true},
		{"at the limit", "Brief: " + area + "full.brief\n", true},
		{"over the limit", "Brief: " + area + "big.brief\n", false},
		{"outside the area", "Brief: elsewhere/a.brief\n", false},
		{"a link to a brief", "Brief: " + area + "link.brief\n", false},
		{"a directory link that leaves the area", "Brief: " + area + "out/a.brief\n", false},
		{"dots that leave the area", "Brief: " + area + "../../../../elsewhere/a.brief\n", false},
		{"a slash at the end", "Brief: " + area + "a.brief/\n", true},
		{"slashes at the end of a whole path", "Brief: " + in + "///\n", true},
		{"a link and a slash", "Brief: " + area + "link.brief/\n", false},
		{"slashes alone", "Brief: //\n", false},
		{"a directory", "Brief: " + area + "\n", false},
		{"no such file", "Brief: " + area + "none.brief\n", false},
		{"no such directory", "Brief: " + area + "none/a.brief\n", false},
		{"no brief line", "role: x\n", false},
	}
	for _, r := range rows {
		text, ok, err := BriefExpand(w, r.prompt)
		if err != nil {
			t.Errorf("%s: %v", r.name, err)
		}
		if ok != r.ok {
			t.Errorf("%s: read %v, want %v", r.name, ok, r.ok)
		}
		if !ok && text != nil {
			t.Errorf("%s: bytes of a brief that is not read", r.name)
		}
	}
}

// A brief is read only where the prompt names the area by the area's own names.
func TestBriefExpandJudgesTheNamesThePromptAskedFor(t *testing.T) {
	w, _ := basetest.World(t)
	area := BriefArea + "s1/rounds/r/"
	if err := os.MkdirAll(filepath.Join(w.Root, area), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, area, "a.brief"), []byte("Deliverable: x/y.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	top, rest, _ := strings.Cut(area, "/")
	other := base.UpperASCII(top) + "/" + rest
	if _, err := os.Stat(filepath.Join(w.Root, other)); err != nil {
		t.Skip("a name opens by its stored name alone on this disk")
	}
	if _, ok, _ := BriefExpand(w, "Brief: "+area+"a.brief\n"); !ok {
		t.Errorf("a brief named by the area's own names is not read")
	}
	if _, ok, _ := BriefExpand(w, "Brief: "+other+"a.brief\n"); ok {
		t.Errorf("a brief named by other names than the area's is read")
	}
}

// A brief that is there and cannot be looked at or read is an error, not a prompt that names none.
func TestBriefExpandTellsAFailedReadFromNoBrief(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	w, _ := basetest.World(t)
	area := BriefArea + "s1/rounds/r/"
	dir := filepath.Join(w.Root, area)
	if err := os.MkdirAll(filepath.Join(dir, "shut/in"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.brief", "shut/a.brief", "shut/in/a.brief"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mode := func(p string, m os.FileMode) {
		if err := os.Chmod(filepath.Join(dir, p), m); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []struct{ name, shut, prompt string }{
		{"a file that may not be read", "a.brief", "Brief: " + area + "a.brief\n"},
		{"a directory that may not be searched", "shut", "Brief: " + area + "shut/a.brief\n"},
		{"a directory below one that may not be searched", "shut", "Brief: " + area + "shut/in/a.brief\n"},
	} {
		if _, ok, err := BriefExpand(w, r.prompt); !ok || err != nil {
			t.Errorf("%s, before: read %v, %v", r.name, ok, err)
		}
		mode(r.shut, 0)
		text, ok, err := BriefExpand(w, r.prompt)
		mode(r.shut, 0o755)
		if text != nil || ok || err == nil {
			t.Errorf("%s: read %v, error %v, want an error", r.name, ok, err)
		}
	}
}

// briefSized is a file system in which a file's size, asked before the read, is not the count of bytes the read gives:
// the file changed in between.
type briefSized struct {
	base.FS
	said  int64
	reads int
}

func (f *briefSized) Lstat(p string) (base.Info, error) {
	st, err := f.FS.Lstat(p)
	if st.IsRegular {
		st.Size = f.said
	}
	return st, err
}

func (f *briefSized) ReadFile(p string) ([]byte, error) {
	f.reads++
	return f.FS.ReadFile(p)
}

// The size is held twice: a file too large as it stands is not read, and one that grew before the read is not used.
func TestBriefExpandHoldsTheSizeBeforeAndAfterTheRead(t *testing.T) {
	for _, r := range []struct {
		name        string
		said, holds int
		ok          bool
		reads       int
	}{
		{"at the limit both times", BriefLimit, BriefLimit, true, 1},
		{"too large before the read", BriefLimit + 1, 8, false, 0},
		{"too large at the read", 8, BriefLimit + 1, false, 1},
	} {
		w, _ := basetest.World(t)
		p := filepath.Join(w.Root, BriefArea, "a.brief")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Repeat("x", r.holds)), 0o644); err != nil {
			t.Fatal(err)
		}
		f := &briefSized{FS: w.FS, said: int64(r.said)}
		w.FS = f
		text, ok, err := BriefExpand(w, "Brief: "+BriefArea+"a.brief\n")
		if ok != r.ok || err != nil || (text != nil) != r.ok || f.reads != r.reads {
			t.Errorf("%s: read %v, %d bytes, error %v, %d reads; want %v and %d reads", r.name, ok, len(text), err, f.reads, r.ok, r.reads)
		}
	}
}
