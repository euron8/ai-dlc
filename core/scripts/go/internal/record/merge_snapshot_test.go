package record

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"ai-dlc/internal/basetest"
)

func mergeSnapshotTestSha(data string) string {
	s := sha256.Sum256([]byte(data))
	return hex.EncodeToString(s[:])
}

// Must-not 16.
func TestMergeSnapshot(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/st/s1"
	const text = "the bytes a pass reviewed\n"
	sha := mergeSnapshotTestSha(text)

	if _, ok, err := MergeSnapshotRead(w, dir, sha); ok || err != nil {
		t.Fatal("read a snapshot nobody published")
	}
	if ig, err := MergeSnapshotPublish(w, dir, sha, []byte("other bytes")); err == nil || ig != nil {
		t.Fatalf("published bytes under a name they do not hash to: %v %v", ig, err)
	}
	if _, err := w.FS.Stat(dir); err == nil {
		t.Fatal("a refused publish made the directory")
	}
	if ig, err := MergeSnapshotPublish(w, dir, sha, []byte(text)); ig != nil || err != nil {
		t.Fatal(ig, err)
	}
	if got, ok, err := MergeSnapshotRead(w, dir, sha); !ok || err != nil || string(got) != text || !MergeSnapshotIs(sha, got) {
		t.Fatalf("read back %q %v", got, ok)
	}
	ignore := dir + "/" + MergeSnapshotDir + "/" + mergeSnapshotIgnore
	if got, err := w.FS.ReadFile(ignore); err != nil || string(got) != "*\n" {
		t.Fatalf("ignore file %q %v", got, err)
	}

	// A changed snapshot is put right; the ignore file somebody edited is left alone.
	p, _ := MergeSnapshotPath(dir, sha)
	for path, b := range map[string]string{p: "changed", ignore: "mine\n"} {
		if err := w.FS.WriteFile(path, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok, err := MergeSnapshotRead(w, dir, sha); ok || err != nil || got != nil {
		t.Fatalf("read bytes that do not hash to the name: %q", got)
	}
	if ig, err := MergeSnapshotPublish(w, dir, sha, []byte(text)); ig != nil || err != nil {
		t.Fatal(ig, err)
	}
	if got, _, _ := MergeSnapshotRead(w, dir, sha); string(got) != text {
		t.Fatalf("still %q", got)
	}
	if got, _ := w.FS.ReadFile(ignore); string(got) != "mine\n" {
		t.Fatalf("the ignore file was replaced: %q", got)
	}
}

func TestMergeSnapshotPath(t *testing.T) {
	for sha, want := range map[string]bool{
		mergeSnapshotTestSha("x"):         true,
		"":                                false,
		"../" + mergeSnapshotTestSha("x"): false,
		mergeSnapshotTestSha("x")[1:]:     false,
		mergeSnapshotTestSha("x") + "\n":  false,
	} {
		if _, ok := MergeSnapshotPath("st", sha); ok != want {
			t.Errorf("%q: %v, want %v", sha, ok, want)
		}
	}
}

// Must-not 16: what cannot be written is said, not hidden.
func TestMergeSnapshotPublishFails(t *testing.T) {
	w, _ := basetest.World(t)
	if err := w.FS.WriteFile(w.Root+"/file", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MergeSnapshotPublish(w, w.Root+"/file", mergeSnapshotTestSha("x"), []byte("x")); err == nil {
		t.Fatal("a publish under a file said nothing")
	}
}
