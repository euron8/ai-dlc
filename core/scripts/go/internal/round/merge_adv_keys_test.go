package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func mergeAdvKeysTestPut(t *testing.T, w base.World, path, text string) {
	t.Helper()
	dir, _ := mergeAdvPlaceSplit(path)
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Must-not 4, 13: a sound pass, a keyless and a repeated finding, a merged pass and one of an older series.
func TestMergeCheckKeys(t *testing.T) {
	basetest.Beside(t)
	sound := mergeAdvHdrTestShard(t)
	keyless := mergeAdvHdrTestShard(t, "### F-1 — MAJOR", "### MAJOR")
	repeated := mergeAdvHdrTestShard(t, "\n## Notes", "\n### F-1 — NIT\n## Notes")
	reserved := mergeAdvHdrTestShard(t, "\n## Notes", "\n### Probes\n## Notes")
	merged := func(line string) string { return keyless + line + "\n" }
	era := base.EraToken + "\n"
	const first = "s9/shards/coe-p1/.era"
	pass := "s9/coe-adversarial-p"
	for _, c := range []struct {
		name  string
		files []string // path, text; the last one is the pass asked about
		exit  int
		keys  string
		out   string // how the line opens
	}{
		{"sound", []string{first, era, pass + "2.md", sound}, 0, "ok", "KEYS-OK: s9/coe-adversarial-p2.md\n"},
		{"keyless", []string{first, era, pass + "2.md", keyless}, 1, "", "REFUSED: s9/coe-adversarial-p2.md:17 is a MAJOR finding heading"},
		{"repeated", []string{first, era, pass + "2.md", repeated}, 1, "", "REFUSED: s9/coe-adversarial-p2.md:21 repeats finding id F-1"},
		{"reserved", []string{first, era, pass + "2.md", reserved}, 1, "", "REFUSED: s9/coe-adversarial-p2.md:21 is a `### ` heading"},
		{"merged", []string{first, era, pass + "2.md", merged("shard_tool_use_ids: 1=a cross=b")}, 0, "skip-merged", "KEYS-SKIP: s9/coe-adversarial-p2.md is a merged pass"},
		{"the merge's field with no id on its line", []string{first, era, pass + "2.md", merged("shard_tool_use_ids:\n1=a")}, 1, "", "REFUSED: "},
		{"an older series", []string{first, "old\n", pass + "2.md", keyless}, 0, "skip-pre-era", "KEYS-SKIP: s9/coe-adversarial-p2.md pre-era"},
		{"an older series, the token in the pass alone", []string{first, "old\n", pass + "2.md", era + keyless}, 0, "skip-pre-era", "KEYS-SKIP: "},
		{"no first pass, the token in the pass", []string{pass + "2.md", era + keyless}, 1, "", "REFUSED: "},
		{"a first pass that is only a file", []string{pass + "1.md", era + "x\n", pass + "2.md", keyless}, 1, "", "REFUSED: "},
		{"a file of no series, with the token", []string{"s9/notes.md", era + keyless}, 1, "", "REFUSED: "},
		{"a file of no series, without", []string{"s9/notes.md", keyless}, 0, "skip-pre-era", "KEYS-SKIP: "},
		{"the token is a whole line", []string{"s9/notes.md", base.EraToken + "\r\n" + keyless}, 0, "skip-pre-era", "KEYS-SKIP: "},
	} {
		for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
			w, ctl := basetest.World(t, opts...)
			for i := 0; i < len(c.files); i += 2 {
				mergeAdvKeysTestPut(t, w, c.files[i], c.files[i+1])
			}
			r := MergeCheckKeys(w, []string{c.files[len(c.files)-2]})
			if r.Exit != c.exit || r.Values["keys"] != c.keys || !strings.HasPrefix(ctl.Stdout(), c.out) {
				t.Errorf("%s: %+v %q", c.name, r, ctl.Stdout())
			}
			if c.exit == 1 && "REFUSED: "+r.Values["refused"]+"\n" != ctl.Stdout() {
				t.Errorf("%s: Values and the line differ: %+v", c.name, r)
			}
		}
	}
}

// Must-not 13: a file that cannot be read is never an answer about its findings.
func TestMergeCheckKeysCannot(t *testing.T) {
	w, c := basetest.World(t)
	for _, args := range [][]string{nil, {"a", "b"}, {"none.md"}, {"."}, {""}} {
		if r := MergeCheckKeys(w, args); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	if c.Stdout() != "" || !strings.Contains(c.Stderr(), "none.md is not a readable file") {
		t.Errorf("%q %q", c.Stdout(), c.Stderr())
	}
}
