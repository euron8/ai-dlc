package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/seal"
)

// Must-not 13, 14: the ordinals are the places in the sorted listing, and what cannot be read is refused.
func TestMergeAdvSubjFilesMap(t *testing.T) {
	w, _ := basetest.World(t)
	mergeAdvKeysTestPut(t, w, "s/b.md", "b")
	mergeAdvKeysTestPut(t, w, "s/.h.md", "h")
	mergeAdvKeysTestPut(t, w, "s/x.txt", "x")
	if _, refusal, _ := mergeAdvSubjFilesMap(w, "s"); refusal != "s holds 1 story file(s); sharding applies to two or more" {
		t.Errorf("one story: %q", refusal)
	}
	mergeAdvKeysTestPut(t, w, "s/Z.md", "Z")
	units, refusal, _ := mergeAdvSubjFilesMap(w, "s")
	if refusal != "" || len(units) != 2 || units[0] != (mergeAdvSubjUnit{"1", "Z.md"}) || units[1] != (mergeAdvSubjUnit{"2", "b.md"}) {
		t.Errorf("two stories: %v %q", units, refusal)
	}
	if err := w.FS.Mkdir("s/c.md", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, refusal, _ = mergeAdvSubjFilesMap(w, "s"); refusal != "story file s/c.md is unreadable" {
		t.Errorf("a directory named like a story: %q", refusal)
	}
	for _, odd := range []string{"a\tb.md", "a\n.md"} {
		mergeAdvKeysTestPut(t, w, "odd/a.md", "a")
		mergeAdvKeysTestPut(t, w, "odd/b.md", "b")
		if _, refusal, _ = mergeAdvSubjFilesMap(w, "odd"); refusal != "" {
			t.Errorf("two plain stories: %q", refusal)
		}
		mergeAdvKeysTestPut(t, w, "odd/"+odd, "o")
		if units, _, err := mergeAdvSubjFilesMap(w, "odd"); units != nil || err == nil || err.Error() != "story file "+base.ShownName("odd/"+odd)+" has a tab or a line end in its name" {
			t.Errorf("%q: %v %v", odd, units, err)
		}
		if err := w.FS.Remove("odd/" + odd); err != nil {
			t.Fatal(err)
		}
	}
	if u := mergeAdvSubjNumber(make([]string, 10)); u[0].Ordinal != "01" || u[9].Ordinal != "10" {
		t.Errorf("width: %v", u)
	}
}

// Must-not 13: the subject's files come from the manifest's block, and a file that is gone is refused.
func TestMergeAdvSubjStems(t *testing.T) {
	w, _ := basetest.World(t)
	block := func(lines string) string {
		return "x\n<!-- REQUIREMENTS_SUBJECT v1\nsprint: 9\n" + lines + "REQUIREMENTS_SUBJECT_END -->\nfile: late d/late.md\n"
	}
	mergeAdvKeysTestPut(t, w, "d/a.md", "a")
	mergeAdvKeysTestPut(t, w, "d/b c.md", "b")
	manifest := w.Root + "/st/s9/m.md"
	for _, c := range []struct{ text, refusal string }{
		{block("file: a d/a.md\nfile: b d/b c.md \n"), ""},
		{block("file: a d/a.md\n"), manifest + " does not list two subject files"},
		{block("file: a d/a.md\nfile: b d/gone.md\n"), "cannot hash d/gone.md"},
		{block("file: a d/none.md\nfile: b d/a.md\n"), "no directory above " + manifest + " holds d/none.md"},
		{"", "no directory above " + manifest + " holds "},
	} {
		mergeAdvKeysTestPut(t, w, manifest, c.text)
		root, stems, refusal, _ := mergeAdvSubjStems(w, manifest)
		if refusal != c.refusal {
			t.Errorf("%q: %q", c.text, refusal)
		}
		if refusal == "" && (root != w.Root || len(stems) != 2 || stems[0] != (mergeAdvSubjStem{"a", seal.Sha([]byte("a"))}) || stems[1] != (mergeAdvSubjStem{"b", seal.Sha([]byte("b"))})) {
			t.Errorf("%s %v", root, stems)
		}
	}
}

// Must-not 13: each way a subject shard's list can be wrong, and the spellings that are right.
func TestMergeAdvSubjPairs(t *testing.T) {
	a, b := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	stems := []mergeAdvSubjStem{{"spec", a}, {"prd", b}}
	for _, c := range []struct{ list, want string }{
		{"spec=" + a + " prd=" + b, ""},
		{"prd@" + mergeASCIIUpperTest(b) + "\t spec=" + a, ""},
		{"", "declares no artifact_sha"},
		{"spec=" + a, "carries 1 token(s)"},
		{"spec=" + a + " spec=" + a, "carries 2 token(s)"},
		{"spec=" + a + " prd=" + a, "notarizes prd=" + a + " but that file is " + b + " on disk"},
		{"spec=" + a + " x=" + b, "names stem 'x', not a subject stem (spec prd )"},
		{"spec=" + a + " =" + b, "token '=" + b + "' is not <stem>=<sha>"},
		{a, "is not <stem>=<sha> or <stem>@<sha>"},
	} {
		if got := mergeAdvSubjPairs("4.md", c.list, stems); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q: %q", c.list, got)
		}
	}
}

// Must-not 13: a relative artifact is the nearest file above the sprint directory; two records are one when
// they lead to one file.
func TestMergeAdvSubjArtifact(t *testing.T) {
	w, _ := basetest.World(t)
	mergeAdvKeysTestPut(t, w, "d/a.md", "far")
	mergeAdvKeysTestPut(t, w, "st/d/a.md", "near")
	mergeAdvKeysTestPut(t, w, "st/s9/r.md", "r")
	if err := os.Symlink("d", filepath.Join(w.Root, "l")); err != nil {
		t.Fatal(err)
	}
	sprint := w.Root + "/st/s9"
	for value, want := range map[string]string{
		"d/a.md": w.Root + "/st/d/a.md", "l/a.md": w.Root + "/d/a.md", w.Root + "/l/a.md": w.Root + "/d/a.md",
		"d/none.md": "", "d": "", "": "", "/none.md": "",
	} {
		if got, err := mergeAdvSubjArtifact(w, sprint, value); got != want || err != nil {
			t.Errorf("%q: %q, want %q", value, got, want)
		}
	}
	out := sprint + "/p.md"
	if !mergeAdvSubjTestSame(w, "st/s9/r.md", "r.md", out) || !mergeAdvSubjTestSame(w, "l/a.md", w.Root+"/d/a.md", out) {
		t.Error("one record under two names reads as two")
	}
	if mergeAdvSubjTestSame(w, "st/s9/r.md", "q.md", out) || mergeAdvSubjTestSame(w, "d/a.md", "st/d/a.md", out) {
		t.Error("two records read as one")
	}
}

func mergeAdvSubjTestSame(w base.World, a, b, out string) bool {
	same, err := mergeAdvSubjSameRecord(w, a, b, out)
	return same && err == nil
}
