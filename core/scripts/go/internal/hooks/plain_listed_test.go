package hooks

import (
	"os"
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

// A marker whose path file is a pipe is read as empty, and the marker after it is still read; a plain path file gives
// its path.
func TestPlainListedArtpathMark(t *testing.T) {
	w, _ := writeTestWorld(t, basetest.Installed())
	pipe := w.Root + "/marks/1-1/path"
	basetest.Pipe(t, pipe)
	writeArtpathPut(t, w, "marks/2-2/path", "area/b.md\n")
	watched, opened := basetest.PlainOnly(w)

	if got, want := writeArtpathMarked(watched, w.Root+"/marks"), map[string]string{"1-1": "", "2-2": "area/b.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a pipe: %q, want %q", got, want)
	}
	if err := os.Remove(pipe); err != nil {
		t.Fatal(err)
	}
	writeArtpathPut(t, w, "marks/1-1/path", "area/a.md\n")
	if got, want := writeArtpathMarked(watched, w.Root+"/marks"), map[string]string{"1-1": "area/a.md", "2-2": "area/b.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a plain file: %q, want %q", got, want)
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}
