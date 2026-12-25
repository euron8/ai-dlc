package record

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func partDiffSample() PartDiffManifest {
	return PartDiffManifest{
		Worktree: "/w t", Base: strings.Repeat("a", 40), Sha: strings.Repeat("b", 40), MinFiles: 8, MaxParts: 4,
		Parts: []PartDiffRow{{"1", "a/,b,c", []string{"a/x", "b,c"}}, {"2", "*", []string{"*"}}},
	}
}

func TestPartDiffManifestText(t *testing.T) {
	m := partDiffSample()
	a, b := m.Base, m.Sha
	want := "worktree\t/w t\nbase\t" + a + "\nsha\t" + b + "\nmin-files\t8\nmax-parts\t4\npart\t1\ta/,b,c\ta/x\tb,c\npart\t2\t*\t*\n"
	if got := string(PartDiffManifestEncode(m)); got != want {
		t.Errorf("%q", got)
	}
	m.NarrowFrom = "r/p"
	data := PartDiffManifestEncode(m)
	if !strings.Contains(string(data), "max-parts\t4\nnarrow-from\tr/p\npart\t1") {
		t.Errorf("%q", data)
	}
	back, err := PartDiffManifestParse(data).Manifest()
	if err != nil || !reflect.DeepEqual(back, m) {
		t.Errorf("%+v, %v", back, err)
	}

	text := PartDiffManifestParse([]byte("sha\tone\nsha\ttwo\nshadow\tx\nbase\n"))
	if v, n := text.Field("sha"); v != "one" || n != 2 {
		t.Errorf("sha: %q, %d", v, n)
	}
	if v, n := text.Field("base"); v != "" || n != 1 {
		t.Errorf("base: %q, %d", v, n)
	}
	if _, n := text.Field("worktree"); n != 0 {
		t.Errorf("worktree: %d", n)
	}
}

func TestPartDiffManifestRefusals(t *testing.T) {
	good := string(PartDiffManifestEncode(partDiffSample()))
	sha := strings.Repeat("b", 40)
	for _, c := range []struct{ from, to, want string }{
		{"min-files\t8\n", "", "carries 0 'min-files' line(s)"},
		{"max-parts\t4\n", "max-parts\t4\nmax-parts\t4\n", "carries 2 'max-parts' line(s)"},
		{"max-parts\t4\n", "max-parts\t4\nnarrow-from\ta\nnarrow-from\ta\n", "at most 1"},
		{"max-parts\t4\n", "max-parts\t4\nnarrow-from\t\n", "empty 'narrow-from'"},
		{"max-parts\t4\n", "max-parts\t+4\n", "not a non-negative integer"},
		{sha, sha[:39], "not a FULL object name"},
		{sha, strings.ToUpper(sha), "not a FULL object name"},
		{"part\t2\t*\t*", "part\t2\t*", "not a map line"},
		{"part\t2\t*\t*", "part\tx\t*\t*", "not a map line"},
	} {
		if !strings.Contains(good, c.from) {
			t.Fatalf("%q is not in the sample", c.from)
		}
		if _, err := PartDiffManifestParse([]byte(strings.Replace(good, c.from, c.to, 1))).Manifest(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q to %q: %v", c.from, c.to, err)
		}
	}
	head, _, _ := strings.Cut(good, "part\t")
	if _, err := PartDiffManifestParse([]byte(head)).Manifest(); err == nil || err.Error() != "lists no part" {
		t.Errorf("no part: %v", err)
	}
	if _, err := PartDiffManifestParse(nil).Manifest(); err == nil {
		t.Error("an empty file reads as a manifest")
	}
}

func TestPartDiffManifestDecide(t *testing.T) {
	x, y := []byte("x"), []byte("y")
	if PartDiffManifestDecide(false, nil, x) != PartDiffManifestWrites ||
		PartDiffManifestDecide(true, x, x) != PartDiffManifestKeeps ||
		PartDiffManifestDecide(true, y, x) != PartDiffManifestRefuses ||
		PartDiffManifestDecide(true, nil, x) != PartDiffManifestRefuses {
		t.Error("the manifest's three states are mixed up")
	}
}

func TestPartDiffManifestOnDisk(t *testing.T) {
	w, _ := basetest.World(t)
	m := partDiffSample()
	if _, err := PartDiffManifestRead(w, "s/d"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("none: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := PartDiffManifestWrite(w, "s/d", m); err != nil {
			t.Fatal(err)
		}
	}
	other := m
	other.MaxParts = 5
	if err := PartDiffManifestWrite(w, "s/d", other); !errors.Is(err, ErrPartDiffManifestDiffers) {
		t.Errorf("another: %v", err)
	}
	text, err := PartDiffManifestRead(w, "s/d")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := text.Manifest(); err != nil || !reflect.DeepEqual(got, m) {
		t.Errorf("%+v, %v", got, err)
	}
	// An empty file is a manifest of something else, not a missing one.
	if err := os.WriteFile(w.Root+"/s/d/"+PartDiffManifestName, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PartDiffManifestWrite(w, "s/d", m); !errors.Is(err, ErrPartDiffManifestDiffers) {
		t.Errorf("empty: %v", err)
	}
	names, err := os.ReadDir(w.Root + "/s/d")
	if err != nil || len(names) != 1 {
		t.Errorf("left behind: %v, %v", names, err)
	}
}
