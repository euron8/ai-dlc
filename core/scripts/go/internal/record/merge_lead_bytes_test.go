package record_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A directory on the way that is a link leading nowhere: the write is an error and nothing is made where it points.
// A link to a directory is followed. Must-not 31
func TestMergeLeadLinkNowhere(t *testing.T) {
	for _, at := range []string{"ai-dlc/stories", "ai-dlc"} {
		for _, there := range []bool{false, true} {
			w, _ := basetest.World(t)
			link, target := filepath.Join(w.Root, at), filepath.Join(w.Root, "elsewhere")
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			if there {
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			err := record.MergeLeadPut(w, filepath.Join(w.Root, "ai-dlc", "stories", "s1-1"), "dispatch", "a")
			_, made := os.Stat(target)
			if (err == nil) != there || (made == nil) != there {
				t.Errorf("%s, its target there %v: %v, target %v", at, there, err, made)
			}
		}
	}
}

// A zero byte in a new key or value is refused, and so is every read and write of a record that holds one, wherever
// it stands; the file stays as it is. The same record without the byte is read and written. Must-not 30, 31
func TestMergeLeadZeroByte(t *testing.T) {
	w, _ := basetest.World(t)
	path := filepath.Join(w.Root, "stories", "s1-1")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const sound = "dispatch: a\nworktree: /w\n"
	put(sound)
	for _, l := range [][2]string{{"k", "a\x00"}, {"k\x00", "a"}} {
		if err := record.MergeLeadPut(w, path, l[0], l[1]); err == nil || !strings.Contains(err.Error(), "holds a zero byte") {
			t.Errorf("%q: %v", l, err)
		}
	}
	if b, _ := os.ReadFile(path); string(b) != sound {
		t.Fatalf("a refused write changed the record: %q", b)
	}
	for _, had := range []string{"\x00" + sound, "dispatch\x00: a\nworktree: /w\n", "dispatch:\x00a\n", "dispatch: a\x00\n", "dispatch: a\nworktree: /\x00w\n", sound + "\x00", sound} {
		put(had)
		refused := had != sound
		_, _, get := record.MergeLeadGet(w, path, "dispatch")
		has, kept, first := record.MergeLeadPutFirst(w, path, "dispatch", "b")
		if b, _ := os.ReadFile(path); string(b) != had {
			t.Errorf("%q: the first dispatch was not kept: %q", had, b)
		}
		many := record.MergeLeadPut(w, path, "last", "y")
		for name, err := range map[string]error{"get": get, "put first": first, "put": many} {
			if errors.Is(err, record.ErrMergeLeadZero) != refused || !refused && err != nil {
				t.Errorf("%q, %s: %v", had, name, err)
			}
		}
		want := had
		if !refused {
			want += "last: y\n"
			if has != "a" || !kept {
				t.Errorf("%q: %q %v", had, has, kept)
			}
		}
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%q: the record is %q", had, b)
		}
	}
}
