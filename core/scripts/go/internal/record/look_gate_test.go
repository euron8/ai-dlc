package record_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const lookTestNonce = "story-20300102T030405Z"

func TestLookWorklistPath(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"ours": nil, "installed": {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		got, err := record.LookWorklistPath(w, lookTestNonce)
		if want := filepath.Join(record.OutputDir(w), "gate-adjudication", lookTestNonce+".worklist"); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", name, got, err, want)
		}
		for _, bad := range []string{"", ".", "..", "../x", "a/b", ".x", "a b", "a\n", "a\x00", "\u00e9"} {
			if got, err := record.LookWorklistPath(w, bad); err == nil || got != "" {
				t.Errorf("%s: nonce %q gave %q", name, bad, got)
			}
			if _, there, err := record.LookWorklistRead(w, bad); err == nil || there {
				t.Errorf("%s: nonce %q was read", name, bad)
			}
			if path, err := record.LookWorklistWrite(w, bad, []record.LookWorklistRow{{Check: "7"}}); err == nil || path != "" {
				t.Errorf("%s: nonce %q was written at %q", name, bad, path)
			}
		}
	}
}

// Must-not 1, 15: no worklist, one that cannot be read, another nonce's.
func TestLookWorklistReadAndWrite(t *testing.T) {
	w, _ := basetest.World(t)
	if rows, there, err := record.LookWorklistRead(w, lookTestNonce); rows != nil || there || err != nil {
		t.Errorf("no directory: %v %v %v", rows, there, err)
	}
	want := []record.LookWorklistRow{{Check: "7", Offset: 2, Limit: 9}, {Check: "x", Entry: "e.md"}}
	path, err := record.LookWorklistWrite(w, lookTestNonce, want)
	if err != nil {
		t.Fatal(err)
	}
	if at, _ := record.LookWorklistPath(w, lookTestNonce); at != path {
		t.Errorf("written at %q, read from %q", path, at)
	}
	if rows, there, err := record.LookWorklistRead(w, lookTestNonce); !slices.Equal(rows, want) || !there || err != nil {
		t.Errorf("%v %v %v", rows, there, err)
	}
	if rows, there, err := record.LookWorklistRead(w, lookTestNonce+"1"); rows != nil || there || err != nil {
		t.Errorf("another nonce: %v %v %v", rows, there, err)
	}
	// A refused write leaves the list as it was.
	if path, err := record.LookWorklistWrite(w, lookTestNonce, nil); err == nil || path != "" {
		t.Errorf("an empty list was written at %q", path)
	}
	if rows, _, err := record.LookWorklistRead(w, lookTestNonce); !slices.Equal(rows, want) || err != nil {
		t.Errorf("after a refused write: %v %v", rows, err)
	}

	broken := func(name string, make func() error) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := make(); err != nil {
			t.Fatal(err)
		}
		if rows, there, err := record.LookWorklistRead(w, lookTestNonce); rows != nil || !there || err == nil {
			t.Errorf("%s: %v %v %v", name, rows, there, err)
		}
	}
	broken("an empty file", func() error { return os.WriteFile(path, nil, 0o644) })
	broken("a cut file", func() error { return os.WriteFile(path, []byte("7\t-\t-\nx\t-"), 0o644) })
	broken("a directory", func() error { return os.Mkdir(path, 0o755) })
	broken("a link to nothing", func() error { return os.Symlink("gone", path) })
	broken("a link to itself", func() error { return os.Symlink(filepath.Base(path), path) })
	if os.Getuid() != 0 {
		broken("no permission", func() error { return os.WriteFile(path, []byte("7\t-\t-\n"), 0o000) })
	}
}
