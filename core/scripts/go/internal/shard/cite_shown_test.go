package shard_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/shard"
)

// A root or a directory with a line end in its name writes no line of its own, in a reason or in an error.
func TestCiteShowPrintsANameOnOneLine(t *testing.T) {
	w, _ := basetest.World(t)
	const odd = "r\nCITE forged.md:1"
	const shown = `r\nCITE forged.md:1`
	citePut(t, w.Root, odd+"/a.md", "one\n")
	citePut(t, w.Root, "work/f.md", "`a.md:9`\n")
	_, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md", Root: odd})
	if !strings.Contains(text, "out of range") || !strings.Contains(text, shown) || strings.Count(text, "\n") != 2 {
		t.Errorf("out of range:\n%s", text)
	}
	for name, in := range map[string]shard.CiteShowInput{
		"the findings file":     {FindingsPath: odd + "/none.md"},
		"the root":              {FindingsPath: "work/f.md", Root: odd + "/a.md"},
		"the subject directory": {FindingsPath: "work/f.md", SubjectDir: odd + "/a.md"},
	} {
		if _, err := shard.CiteShow(w, in); err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), shown) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if os.Getuid() == 0 {
		return // the superuser lists every directory
	}
	shut := filepath.Join(w.Root, "plain", odd)
	citePut(t, w.Root, "plain/"+odd+"/b.md", "one\n")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	citePut(t, w.Root, "work/q.md", "`nosuch.md:1`\n")
	_, text = citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/q.md", Root: "plain"})
	if !strings.Contains(text, "cannot tell") || !strings.Contains(text, shown) || strings.Count(text, "\n") != 2 {
		t.Errorf("a closed directory:\n%s", text)
	}
}
