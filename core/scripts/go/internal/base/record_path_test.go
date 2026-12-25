package base_test

import (
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestResolveRecord(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	pass := w.Root + "/s7/p1.md"
	artifactPut(t, w.Root, "sub/here.md", "x")
	artifactPut(t, w.Root, "s7/here.md", "x")
	artifactPut(t, w.Root, "rootonly.md", "x")
	artifactPut(t, w.Root, "sub/dir/x", "x")
	for record, want := range map[string]string{
		"here.md":     "here.md", // where the caller stands wins over beside the pass
		"rootonly.md": w.Root + "/s7/rootonly.md",
		"dir":         w.Root + "/s7/dir", // a directory is not a record
		"/gone.md":    "/gone.md",
	} {
		if got := base.ResolveRecord(w, record, pass); got != want {
			t.Errorf("%q: got %q, want %q", record, got, want)
		}
	}
}
