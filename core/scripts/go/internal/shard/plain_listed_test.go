package shard

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A pipe where a subject file is named is never opened. As the only spec it cannot be read; beside a good one it counts, so
// there are two; and a manifest that names it is no way round. A plain file there is mapped.
func TestPartSubjectPipe(t *testing.T) {
	w, _ := partSubjWorld(t, "two")
	w, opened := basetest.PlainOnly(w)
	const specs = record.OutputName + "/specs/s3/"
	kernel, early := w.Root+"/"+specs+"kernel/SPEC.md", w.Root+"/"+specs+"early/SPEC.md"
	gone := func(path string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	want := func(label string, exit int, text string, args ...string) {
		t.Helper()
		r, out, errb := partDocVerb(w, PartSubjectMapVerb, append([]string{"3"}, args...)...)
		if r.Exit != exit || !strings.Contains(out+errb, text) {
			t.Errorf("%s: exit %d, want %d and %q:\n%s%s", label, r.Exit, exit, text, out, errb)
		}
		if at := opened(); len(at) != 0 {
			t.Errorf("%s: opened %q", label, at)
		}
	}
	unread := "cannot read the subject file " + specs + "kernel/SPEC.md"

	basetest.Pipe(t, early)
	want("a pipe beside the spec", 1, "/*/SPEC.md matches 2 file(s)")
	gone(early)
	gone(kernel)
	basetest.Pipe(t, kernel)
	want("a pipe as the spec", 2, unread)
	gone(kernel)
	partDocWrite(t, kernel, partDocText(t, "testdata/part_subject/two/spec.now.txt"))
	want("a plain file as the spec", 0, "SPEC (whole file)")

	manifest := w.Root + "/" + record.OutputName + "/planning-artifacts/s3/" + partSubjManifestName
	want("a manifest that names a plain file", 0, "SPEC (whole file)", "--manifest", manifest)
	gone(kernel)
	basetest.Pipe(t, kernel)
	want("a manifest that names a pipe", 2, unread, "--manifest", manifest)
}
