package extract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A file that says who an agent is and is a pipe is refused as one that cannot be read; a plain one gives the role.
func TestPlainListedAgentFile(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	at := filepath.Join(k.transcripts, "s1", "subagents", "agent-a2.meta.json")
	text, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	basetest.Pipe(t, at)
	var opened func() []string
	k.w, opened = basetest.PlainOnly(k.w)

	if got := k.run(t); got != 2 || !strings.Contains(k.c.Stderr(), ExtractVerb+": ") || !strings.Contains(k.c.Stderr(), at) || !strings.Contains(k.c.Stderr(), "; nothing was written") {
		t.Errorf("a pipe: exit %d\n%s", got, k.c.Stderr())
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	k.put(t, at, string(text))
	same(t, "a plain file: exit", k.run(t), 0)
	same(t, "a plain file: the agent's step", k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "requirements", "dev"), "1")
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}
