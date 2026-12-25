package steer

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/basetest"
)

// A corpus named with a ".." after a link is the one the system resolves: where the link leads, never the
// directory beside the link. Its members, the directory beside a transcript and the paths reported are
// built on the caller's spelling with nothing cleaned out of it.
func TestCorpusThroughALink(t *testing.T) {
	w, _ := basetest.World(t)
	tmp := t.TempDir()
	for _, d := range []string{"far/deep", "aside"} {
		if err := os.MkdirAll(filepath.Join(tmp, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(rel string) {
		if err := os.WriteFile(filepath.Join(tmp, rel), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("far/real" + transcriptSuffix)
	put("aside/decoy" + transcriptSuffix)
	if err := os.Symlink(filepath.Join(tmp, "far", "deep"), filepath.Join(tmp, "aside", "ln")); err != nil {
		t.Fatal(err)
	}
	dir := tmp + "/aside/ln/.."

	if !HoldsTranscript(w, dir) || HoldsTranscript(w, tmp+"/aside/ln") {
		t.Errorf("HoldsTranscript: %v where the link leads, %v in the empty directory", HoldsTranscript(w, dir), HoldsTranscript(w, tmp+"/aside/ln"))
	}
	o, err := Corpus{Dir: dir}.open(w, bound{})
	if err != nil || len(o.files) != 1 || o.files[0] != dir+"/real"+transcriptSuffix || o.id != dir {
		t.Fatalf("the directory corpus: %v %+v", err, o)
	}
	if _, err := w.FS.ReadFile(o.files[0]); err != nil {
		t.Errorf("the member cannot be read: %v", err)
	}
	if on := o.onDisk(w); !on("real") || on("decoy") {
		t.Errorf("beside the directory corpus: real %v, decoy %v", on("real"), on("decoy"))
	}
	o, err = Corpus{Transcript: dir + "/real" + transcriptSuffix}.open(w, bound{})
	if err != nil || o.beside != dir || o.id != dir+"/real"+transcriptSuffix {
		t.Fatalf("the file corpus: %v %+v", err, o)
	}
	if on := o.onDisk(w); !on("real") || on("decoy") {
		t.Errorf("beside the file corpus: real %v, decoy %v", on("real"), on("decoy"))
	}
	// The nearest plain spellings keep their answers.
	for file, want := range map[string]string{"x.jsonl": ".", "/x.jsonl": "/", "a/x.jsonl": "a", "/a//x.jsonl": "/a/"} {
		if got := besideOf(file); got != want {
			t.Errorf("besideOf(%q) = %q, want %q", file, got, want)
		}
	}
	if under("/", "x") != "/x" || under("a/", "x") != "a/x" || absolute(w, "rel/../x") != w.Cwd+"/rel/../x" || absolute(w, "/abs/../x") != "/abs/../x" {
		t.Error("under or absolute changed a plain spelling")
	}
}
