package steer

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A pipe with a transcript's name does not make a directory a corpus; a plain transcript listed after it does.
func TestHoldsTranscriptPipe(t *testing.T) {
	w, _ := world(t)
	plain, dir := t.TempDir(), t.TempDir()
	put(t, filepath.Join(plain, "a.jsonl"), nil)
	basetest.Pipe(t, filepath.Join(dir, "a.jsonl"))
	w, opened := basetest.PlainOnly(w)
	if !HoldsTranscript(w, plain) || HoldsTranscript(w, dir) {
		t.Errorf("a plain file %v, a pipe %v", HoldsTranscript(w, plain), HoldsTranscript(w, dir))
	}
	put(t, filepath.Join(dir, "b.jsonl"), nil)
	if !HoldsTranscript(w, dir) {
		t.Error("a plain transcript after a pipe is missed")
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// A pipe among the members of a directory is a transcript that cannot be read, and the audit does not run. One last
// written before the lower bound is left out and counted, as any member is. A pipe named by --transcript is opened.
func TestAuditPipeMember(t *testing.T) {
	for _, c := range []struct {
		name               string
		pipe, late, single bool
		exit               int
		scanned, excluded  string
	}{
		{name: "a plain file", scanned: "2", excluded: "0"},
		{name: "a pipe", pipe: true, exit: 2},
		{name: "a plain file before the bound", late: true, scanned: "1", excluded: "1"},
		{name: "a pipe before the bound", pipe: true, late: true, scanned: "1", excluded: "1"},
		{name: "a plain file named", single: true, scanned: "1", excluded: "0"},
		{name: "a pipe named", pipe: true, single: true, exit: 2},
	} {
		w, out := world(t)
		dir := t.TempDir()
		first, second := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
		if c.pipe {
			basetest.Pipe(t, first)
			written(t, first, basetest.Start)
		} else {
			put(t, first, jsonl(t, userText(1, "good morning")))
		}
		put(t, second, jsonl(t, userText(1, "good evening")))
		written(t, second, basetest.Start.Add(time.Hour))
		args := []string{"--dir", dir}
		if c.single {
			args = []string{"--transcript", first}
		}
		if c.late {
			args = append(args, "--since", basetest.Start.Add(time.Minute).Format(time.RFC3339))
		}
		w, opened := basetest.PlainOnly(w)
		res := AuditVerb(w, args)
		if res.Exit != c.exit || res.Values["scanned"] != c.scanned || res.Values["excluded"] != c.excluded ||
			c.exit == 2 && !strings.Contains(out.Stderr(), "the transcript "+first+" cannot be read") {
			t.Errorf("%s: exit %d %v\n%s", c.name, res.Exit, res.Values, out.Stderr())
		}
		var want []string
		if c.pipe && c.single {
			want = []string{first}
		}
		if got := opened(); !slices.Equal(got, want) {
			t.Errorf("%s: opened %q, want %q", c.name, got, want)
		}
	}
}

// The time each member was last written is kept for every member taken, a pipe among them: listing the corpus opens none.
func TestCorpusTimesBesideAPipe(t *testing.T) {
	w, _ := world(t)
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	basetest.Pipe(t, first)
	written(t, first, basetest.Start)
	put(t, second, nil)
	written(t, second, basetest.Start.Add(time.Hour))
	w, opened := basetest.PlainOnly(w)
	o, err := Corpus{Dir: dir}.open(w, bound{ms: basetest.Start.Add(time.Minute).UnixMilli(), set: true})
	if err != nil || !slices.Equal(o.files, []string{second}) || o.excluded != 1 || o.mtimes[second] != basetest.Start.Add(time.Hour).UnixMilli() {
		t.Errorf("with a bound: %+v %v", o, err)
	}
	o, err = Corpus{Dir: dir}.open(w, bound{})
	if err != nil || !slices.Equal(o.files, []string{first, second}) || o.excluded != 0 || o.mtimes[first] != basetest.Start.UnixMilli() ||
		o.mtimes[second] != basetest.Start.Add(time.Hour).UnixMilli() {
		t.Errorf("without one: %+v %v", o, err)
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// A pipe last written too early to hold the cited time is not needed for a match beside it. Where it could hold that time, or where the
// whole corpus is asked, it is a transcript that cannot be read. It is never opened.
func TestAuditPipeCite(t *testing.T) {
	for _, c := range []struct {
		name    string
		written time.Time
		quote   string
		exit    int
	}{
		{"an old pipe", t0.Add(-(CiteToleranceSeconds + 60) * time.Second), quote, 0},
		{"a pipe written at the cited time", t0.Add(5 * time.Second), quote, 2},
		{"an old pipe, and words nobody said", t0.Add(-(CiteToleranceSeconds + 60) * time.Second), "never said by anyone at all", 2},
	} {
		w, out := world(t)
		dir := t.TempDir()
		pipe, plain := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
		basetest.Pipe(t, pipe)
		written(t, pipe, c.written)
		put(t, plain, jsonl(t, userText(5, quote)))
		written(t, plain, t0.Add(5*time.Second))
		w, opened := basetest.PlainOnly(w)
		res := CiteVerb(w, []string{"--dir", dir, c.quote, "--authorized-at", at(5)})
		stdout, stderr := CiteMatch+" "+at(5)+"\n", "cite: scanned 1 transcript(s) from "+dir+", of 2\n"
		if c.exit == 2 {
			stdout, stderr = "", "the transcript "+pipe+" cannot be read: "
		}
		if res.Exit != c.exit || out.Stdout() != stdout || !strings.HasPrefix(out.Stderr(), stderr) {
			t.Errorf("%s: exit %d, stdout %q\n%s", c.name, res.Exit, out.Stdout(), out.Stderr())
		}
		if got := opened(); len(got) != 0 {
			t.Errorf("%s: opened %q", c.name, got)
		}
	}
}

// A pipe that the caller names as the one transcript is opened, as any file the caller names is; what the open answers is the error.
func TestAuditPipeTyped(t *testing.T) {
	for _, c := range []struct {
		name string
		verb func(base.World, []string) base.Result
		asks string
	}{
		{"cite", CiteVerb, quote},
		{"timed", TimedVerb, dp},
	} {
		w, out := world(t)
		pipe := filepath.Join(t.TempDir(), "a.jsonl")
		basetest.Pipe(t, pipe)
		w, opened := basetest.PlainOnly(w)
		res := c.verb(w, []string{"--transcript", pipe, c.asks})
		if res.Exit != 2 || out.Stdout() != "" || !strings.Contains(out.Stderr(), "the transcript "+pipe+" cannot be read: the test refused to open "+pipe) {
			t.Errorf("%s: exit %d, stdout %q\n%s", c.name, res.Exit, out.Stdout(), out.Stderr())
		}
		if got := opened(); !slices.Equal(got, []string{pipe}) {
			t.Errorf("%s: opened %q", c.name, got)
		}
	}
}
