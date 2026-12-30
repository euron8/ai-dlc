package seal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const tMerge = "round-merge"

func TestDamagedStream(t *testing.T) {
	row := func(kind, actor, path, sha string) string {
		return `{"kind":"` + kind + `","actor":"` + actor + `","path":"` + path + `","sha256":"` + sha + `"}`
	}
	merge, kind := ProgramActor+tMerge, record.ArtifactKindSeal
	one := row(kind, merge, "a", "1")
	for _, c := range []struct {
		name, text, want string
		ok               bool
	}{
		{"none", "", "", true},
		{"one", one + "\n", "1", true},
		{"the newest", one + "\n5\n" + row(kind, merge, "a", "2"), "2", true},
		{"on one line", "[] null \"x\" {} " + one + " 5", "1", true},
		{"over two lines", strings.Replace(one, ",", ",\n", 1), "1", true},
		{"below a byte order mark", "\xef\xbb\xbf" + one, "1", true},
		{"a row of another program", one + row(kind, ProgramActor+"x", "a", "2"), "1", true},
		{"a row of a tool", one + row(kind, "session", "a", "2"), "1", true},
		{"a row of another kind", one + row("artifact-write", merge, "a", "2"), "1", true},
		{"a row of another path", one + row(kind, merge, "b", "2"), "1", true},
		{"a key in capitals", one + strings.Replace(row(kind, merge, "a", "2"), "path", "PATH", 1), "1", true},
		{"a path that is a number", one + strings.Replace(row(kind, merge, "a", "2"), `"a"`, "7", 1), "1", true},
		{"cut", one + "\n{\"ts\":", "1", false},
		{"a word", "abc\n" + one, "", false},
	} {
		if rows, ok := damagedStream([]byte(c.text), tMerge); ok != c.ok || rows["a"] != c.want {
			t.Errorf("%s: %v %v", c.name, rows, ok)
		}
	}
	if rows, _ := damagedStream([]byte(strings.Replace(one, `,"sha256":"1"`, "", 1)), tMerge); len(rows) != 1 || rows["a"] != "" {
		t.Errorf("a row with no sha256: %v", rows)
	}
}

func TestDamagedRows(t *testing.T) {
	row := func(path, sha string) string {
		return `{"kind":"` + record.ArtifactKindSeal + `","actor":"` + ProgramActor + tMerge + `","path":"` + path + `","sha256":"` + sha + `"}`
	}
	rows, lost := damagedRows([]byte(row("a", "1")+"\n{\"n\":.5}\n\n"+row("b", "2")+" "+row("a", "3")+"\n"+strings.Replace(row("c", "4"), `"4"`, `.5`, 1)+"\n{\"ts\":"), tMerge)
	if len(rows) != 2 || rows["a"] != "3" || rows["b"] != "2" || len(lost) != 3 {
		t.Errorf("rows %v, %d lines lost", rows, len(lost))
	}
	for name, want := range map[string]bool{"c": true, "ts": true, "a": false, "sha256x": false} {
		if damagedNames(lost[1:], name+`"`) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
	// A name JSON writes behind a backslash stands on the line in another spelling; a slash behind one is a slash.
	for line, want := range map[string]bool{`{"path":"x\"y",.5}`: true, `{"path":"x\\y",.5}`: true, `{"path":"s\u0031",.5}`: true, `{"n":.5}\`: true, `{"path":"s\/q",.5}`: false, `{"path":"s\/z",.5}`: true} {
		if damagedNames([][]byte{[]byte(line)}, "z") != want {
			t.Errorf("%s: want %v", line, want)
		}
	}
}

func TestHolds(t *testing.T) {
	text := []byte("a pass\n")
	for _, c := range []struct {
		name, sha string
		want      bool
	}{
		{"the hash of the bytes", Sha(text), true},
		{"the hash of other bytes", Sha([]byte("a pass")), false},
		{"the hash in capitals", strings.ToUpper(Sha(text)), false},
		{"no hash", "", false},
	} {
		if have, same := Holds(record.ArtifactSeal{SHA256: c.sha}, text); same != c.want || have != Sha(text) {
			t.Errorf("%s: %q %v", c.name, have, same)
		}
	}
}

// Of a ledger that ProgramRow refuses, a program's newest row says only that a file's bytes are others: nothing is
// attested, and a line that cannot be read and may name a file stops the answer.
func TestProgramDiffers(t *testing.T) {
	w, _ := basetest.World(t)
	const text = "a pass\n"
	file := tPut(t, tShard(w, "1.md"), text)
	other := tPut(t, tShard(w, "2.md"), text)
	at := record.ArtifactLedgerPath(w)
	row := func(program, path, sha string) string {
		return `{"kind":"` + record.ArtifactKindSeal + `","actor":"` + ProgramActor + program + `","path":"` + tPath(w, path) + `","sha256":"` + sha + `"}` + "\n"
	}
	same, moved := Sha([]byte(text)), strings.Repeat("a", 64)
	for _, c := range []struct {
		name, ledger, want string
		has                bool
	}{
		{"the bytes on disk", row(tMerge, file, same) + "5\n", AttestNone, true},
		{"other bytes", row(tMerge, file, moved) + "5\n", AttestDiffers, true},
		{"the newest row is of other bytes", row(tMerge, file, same) + "5\n" + row(tMerge, file, moved), AttestDiffers, true},
		{"the newest row is of the bytes on disk", row(tMerge, file, moved) + "5\n" + row(tMerge, file, same), AttestNone, true},
		{"another program's row", row("x", file, moved) + "5\n", AttestNone, false},
		{"another file's row", row(tMerge, other, moved) + "5\n", AttestNone, false},
		{"a cut line that names no file", row(tMerge, file, moved) + `{"ts":`, AttestDiffers, true},
		{"a cut line that names the file", row(tMerge, file, same) + `{"path":"s3/1.md`, "", false},
	} {
		tPut(t, at, c.ledger)
		if _, err := ProgramRow(w, tState(w), tMerge, []string{file}); err == nil {
			t.Errorf("%s: ProgramRow reads this ledger", c.name)
		}
		got, err := ProgramDiffers(w, tState(w), tMerge, []string{file}, at, []byte(c.ledger))
		if c.want == "" {
			if err == nil || !strings.Contains(err.Error(), at+" holds a line that cannot be read and names 1.md") {
				t.Errorf("%s: %+v %v", c.name, got, err)
			}
			continue
		}
		if err != nil || len(got) != 1 || got[0].Status != c.want || got[0].HasRow != c.has {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
	link := filepath.Join(t.TempDir(), "in")
	if err := os.Symlink(filepath.Dir(file), link); err != nil {
		t.Fatal(err)
	}
	if got, err := ProgramDiffers(w, tState(w), tMerge, []string{link + "/1.md"}, at, []byte(row(tMerge, file, moved)+"5\n")); err != nil || got[0].Status != AttestDiffers {
		t.Errorf("a file asked for through a link: %+v %v", got, err)
	}
	ledger := []byte(row(tMerge, file, same) + row(tMerge, other, same) + "5\n")
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	got, err := ProgramDiffers(w, tState(w), tMerge, []string{file, other}, at, ledger)
	if err != nil || len(got) != 2 || got[0].Status != AttestNone || got[1].Status != AttestDiffers {
		t.Errorf("a file with a row that is gone: %+v %v", got, err)
	}
	if got, err := ProgramDiffers(w, tState(w), tMerge, []string{filepath.Join(tState(w), "gone", "1.md")}, at, ledger); err == nil {
		t.Errorf("a directory that is gone: %+v", got)
	}
}
