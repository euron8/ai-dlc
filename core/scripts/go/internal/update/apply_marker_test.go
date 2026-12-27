package update

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

var (
	markerBlob = strings.Repeat("0a", 20)
	markerHead = "base: b0\ntheirs: t0\n"
	markerA    = "classify: " + markerBlob + " 644\ta.md\n"
	markerZ    = "classify: " + markerBlob + " 755\tdir/z b.sh\n"
)

func TestApplyMarkerParse(t *testing.T) {
	basetest.Beside(t)
	a := applyMarkerFile{markerBlob, "644", "a.md"}
	z := applyMarkerFile{markerBlob, "755", "dir/z b.sh"}
	none := applyMarkerSet{}
	refused := applyMarkerSet{State: applyMarkerRefused}
	files := func(f ...applyMarkerFile) applyMarkerSet { return applyMarkerSet{applyMarkerRecorded, f} }
	row := func(l string) string { return markerHead + "classify-hashes: 1\n" + l }
	for _, c := range []struct {
		name, text         string
		classify, template applyMarkerSet
		fault              string // "" when the marker is taken
	}{
		{"no count line", markerHead, none, none, ""},
		{"0 files", markerHead + "classify-hashes: 0\ntemplate-hashes: 0\n", files(), files(), ""},
		{"a template scan that was refused", markerHead + "classify-hashes: 0\ntemplate-hashes: refused\n", files(), refused, ""},
		{"files", markerHead + "classify-hashes: 2\n" + markerA + markerZ + "template-hashes: 1\ntemplate: -\ta.md\n", files(a, z), files(applyMarkerFile{"-", "", "a.md"}), ""},
		{"files in another locale's order", markerHead + "classify-hashes: 2\n" + markerZ + markerA, files(z, a), none, ""},
		{"a template count alone", markerHead + "template-hashes: 0\n", none, files(), ""},
		{"a path that is not UTF-8", row("classify: - 644\tx\xff\n"), files(applyMarkerFile{"-", "644", "x\xff"}), none, ""},
		{"a path that ends in a blank", row("classify: - 644\ta \n"), files(applyMarkerFile{"-", "644", "a "}), none, ""},
		{"a blob id of 64 digits", row("classify: " + strings.Repeat("0", 64) + " 644\ta\n"), files(applyMarkerFile{strings.Repeat("0", 64), "644", "a"}), none, ""},

		{"empty", "", none, none, "it is empty"},
		{"cut short", strings.TrimSuffix(row(markerA), "\n"), none, none, "no line end"},
		{"too few", markerHead + "classify-hashes: 2\n" + markerA, none, none, "states 2 and the number of `classify:` lines after it is 1: put back"},
		{"too many", row(markerA + markerZ), none, none, "states 1 and the number of `classify:` lines after it is 2, more than"},
		{"files and no count line", markerHead + markerA, none, none, "line 3 is not one the engine writes there"},
		{"one path twice", markerHead + "classify-hashes: 2\n" + markerA + markerA, none, none, "line 5 names a.md a second time"},
		{"a classify record that was refused", markerHead + "classify-hashes: refused\n", none, none, "holds no count"},
		{"a count in words", markerHead + "classify-hashes: one\n", none, none, "holds no count"},
		{"a count with a sign", markerHead + "classify-hashes: +0\n", none, none, "holds no count"},
		{"a count below 0", markerHead + "classify-hashes: -1\n", none, none, "holds no count"},
		{"the records in the other order", markerHead + "template-hashes: 0\nclassify-hashes: 0\n", none, none, "line 4 is not one"},
		{"a line of its own", markerHead + "note: x\n", none, none, "line 3 is not one"},
		{"an empty line", markerHead + "\n", none, none, "line 3 is not one"},
		{"no base", "theirs: t0\n", none, none, "line 1 is not its `base:` line"},
		{"no theirs", "base: b0\n", none, none, "line 2 is not its `theirs:` line"},
		{"a tab after the label", "base:\tb0\ntheirs: t0\n", none, none, "line 1 is not its `base:` line"},
		{"a byte order mark", "\ufeff" + markerHead, none, none, "line 1 is not its `base:` line"},
		{"an empty ref", "base: \ntheirs: t0\n", none, none, "names no ref"},
		{"a ref after a no-break space", "base: \u00a0b0\ntheirs: t0\n", none, none, "names no ref"},
		{"a ref before a wide space", "base: b0\u3000\ntheirs: t0\n", none, none, "names no ref"},
		{"a ref that is not UTF-8", "base: b\xff0\ntheirs: t0\n", none, none, "names no ref"},
		{"CR at the line ends", strings.ReplaceAll(markerHead, "\n", "\r\n"), none, none, "names no ref"},
		{"a blank where the tab goes", row("classify: - 644 a\n"), none, none, "no tab before a path"},
		{"another mode", row("classify: - 640\ta\n"), none, none, "not 644 or 755"},
		{"a mode after a no-break space", row("classify: -\u00a0644\ta\n"), none, none, "neither a blob id"},
		{"a short blob id", row("classify: abc 644\ta\n"), none, none, "neither a blob id"},
		{"a blob id in capitals", row("classify: " + strings.Repeat("0A", 20) + " 644\ta\n"), none, none, "neither a blob id"},
		{"a path that climbs", row("classify: - 644\t../a\n"), none, none, "not a path below"},
		{"a path that climbs on the way", row("classify: - 644\ta/../b\n"), none, none, "not a path below"},
		{"a path from the disk's root", row("classify: - 644\t/a\n"), none, none, "not a path below"},
		{"a doubled slash", row("classify: - 644\ta//b\n"), none, none, "not a path below"},
		{"a slash at the end", row("classify: - 644\ta/\n"), none, none, "not a path below"},
		{"a dot on the way", row("classify: - 644\t./a\n"), none, none, "not a path below"},
		{"no path", row("classify: - 644\t\n"), none, none, "not a path below"},
		{"a NUL in a path", row("classify: - 644\ta\x00b\n"), none, none, "control character"},
		{"a tab in a path", row("classify: - 644\ta\tb\n"), none, none, "control character"},
	} {
		m, err := applyMarkerParse([]byte(c.text))
		if c.fault != "" {
			if err == nil || !strings.Contains(err.Error(), c.fault) || !reflect.DeepEqual(m, applyMarker{}) {
				t.Errorf("%s: %+v, %v, want an error with %q", c.name, m, err, c.fault)
			}
			continue
		}
		same := func(got, want applyMarkerSet) bool {
			return got.State == want.State && len(got.Files) == len(want.Files) && (len(want.Files) == 0 || reflect.DeepEqual(got.Files, want.Files))
		}
		if err != nil || m.Base != "b0" || m.Theirs != "t0" || !same(m.Classify, c.classify) || !same(m.Template, c.template) {
			t.Errorf("%s: %+v, %v", c.name, m, err)
			continue
		}
		if back, err := applyMarkerPrint(m); err != nil || string(back) != c.text {
			t.Errorf("%s: printed as %q, %v", c.name, back, err)
		}
	}
}

func TestApplyMarkerPrintRefuses(t *testing.T) {
	basetest.Beside(t)
	file := []applyMarkerFile{{"-", "644", "a"}}
	for _, c := range []struct {
		name string
		m    applyMarker
	}{
		{"files in a record that is not made", applyMarker{Base: "b", Theirs: "t", Classify: applyMarkerSet{applyMarkerUnrecorded, file}}},
		{"files in a record that was refused", applyMarker{Base: "b", Theirs: "t", Template: applyMarkerSet{applyMarkerRefused, file}}},
		{"a classify record that was refused", applyMarker{Base: "b", Theirs: "t", Classify: applyMarkerSet{State: applyMarkerRefused}}},
		{"no base", applyMarker{Theirs: "t"}},
		{"a line end in a path", applyMarker{Base: "b", Theirs: "t", Classify: applyMarkerSet{applyMarkerRecorded, []applyMarkerFile{{"-", "644", "a\nb"}}}}},
	} {
		if out, err := applyMarkerPrint(c.m); err == nil || out != nil {
			t.Errorf("%s: printed %q", c.name, out)
		}
	}
}

func TestApplyMarkerFiles(t *testing.T) {
	basetest.Beside(t)
	got := applyMarkerFiles([]applyMarkerFile{{"old", "644", "b"}}, []applyMarkerFile{{"new", "755", "b"}, {"new", "644", "a"}, {"new", "644", "Z"}})
	if want := []applyMarkerFile{{"new", "644", "Z"}, {"new", "644", "a"}, {"old", "644", "b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// applyFailedWrites is a file system no file can be written on.
type applyFailedWrites struct{ base.FS }

func (applyFailedWrites) WriteFile(string, []byte, uint32) error { return os.ErrPermission }

func TestApplyMarkerOnDisk(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	at := record.StatefileApplyingPath(w)
	m := applyMarker{Base: "b0", Theirs: "t0", Classify: applyMarkerSet{applyMarkerRecorded, []applyMarkerFile{{markerBlob, "644", "a.md"}}}, Template: applyMarkerSet{State: applyMarkerRefused}}

	if _, there, err := applyMarkerRead(w); there || err != nil {
		t.Fatalf("no marker: %v, %v", there, err)
	}
	must(t, os.Remove(filepath.Dir(at))) // the write makes the directory
	must(t, applyMarkerWrite(w, m))
	if got, there, err := applyMarkerRead(w); err != nil || !there || !reflect.DeepEqual(got, m) {
		t.Fatalf("read back: %+v, %v, %v", got, there, err)
	}
	before, err := os.ReadFile(at)
	must(t, err)

	lost, failed := w, w
	lost.FS, failed.FS = applyLostWrites{w.FS}, applyFailedWrites{w.FS}
	other := m
	other.Theirs = "t1"
	for name, c := range map[string]struct {
		w     base.World
		m     applyMarker
		fault string
	}{
		"a write that was lost":         {lost, other, "does not read back"},
		"a write that failed":           {failed, other, "was not written"},
		"a marker that cannot be taken": {w, applyMarker{}, "was not written"},
	} {
		if err := applyMarkerWrite(c.w, c.m); err == nil || !strings.Contains(err.Error(), c.fault) {
			t.Errorf("%s: %v", name, err)
		}
		if now, _ := os.ReadFile(at); string(now) != string(before) {
			t.Errorf("%s: the marker is now %q", name, now)
		}
	}

	must(t, os.WriteFile(at, before[:len(before)-1], 0o644))
	if _, there, err := applyMarkerRead(w); there || err == nil || !strings.Contains(err.Error(), "cannot be taken") {
		t.Errorf("a marker cut short: %v, %v", there, err)
	}
	// What is no plain file is neither read nor written over.
	aim := filepath.Join(w.Root, "aim")
	must(t, os.WriteFile(aim, before, 0o644))
	for name, lay := range map[string]func() error{
		"a directory":       func() error { return os.Mkdir(at, 0o755) },
		"a link to a file":  func() error { return os.Symlink(aim, at) },
		"a link to nothing": func() error { return os.Symlink(aim+"-not", at) },
	} {
		must(t, os.Remove(at))
		must(t, lay())
		if _, there, err := applyMarkerRead(w); there || err == nil || !strings.Contains(err.Error(), "not a plain file") {
			t.Errorf("%s: read %v, %v", name, there, err)
		}
		if err := applyMarkerWrite(w, other); err == nil || !strings.Contains(err.Error(), "not a plain file") {
			t.Errorf("%s: written: %v", name, err)
		}
		if st, err := os.Lstat(at); err != nil || st.Mode().IsRegular() {
			t.Errorf("%s: gone: %v", name, err)
		}
		if now, _ := os.ReadFile(aim); string(now) != string(before) {
			t.Errorf("%s: the file it leads to was written", name)
		}
	}
	if os.Geteuid() != 0 {
		must(t, os.Remove(at))
		must(t, os.WriteFile(at, before, 0o000))
		if _, there, err := applyMarkerRead(w); there || err == nil {
			t.Errorf("a marker that may not be read: %v, %v", there, err)
		}
	}
}
