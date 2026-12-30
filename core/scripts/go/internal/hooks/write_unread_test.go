package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// writeUnreadFS answers an error for the paths that end in one name, each call by its own switch.
type writeUnreadFS struct {
	base.FS
	end                     string
	stat, lstat, read, same bool
	err                     error
}

func (f writeUnreadFS) hit(on bool, p string) bool { return on && strings.HasSuffix(p, f.end) }

func (f writeUnreadFS) Stat(p string) (base.Info, error) {
	if f.hit(f.stat, p) {
		return base.Info{}, f.err
	}
	return f.FS.Stat(p)
}

func (f writeUnreadFS) Lstat(p string) (base.Info, error) {
	if f.hit(f.lstat, p) {
		return base.Info{}, f.err
	}
	return f.FS.Lstat(p)
}

func (f writeUnreadFS) ReadFile(p string) ([]byte, error) {
	if f.hit(f.read, p) {
		return nil, f.err
	}
	return f.FS.ReadFile(p)
}

func (f writeUnreadFS) SameFile(a, b string) (bool, error) {
	if f.hit(f.same, a) {
		return false, f.err
	}
	return f.FS.SameFile(a, b)
}

// writeUnreadSpoil makes one name of a world unreadable (denied) or, in the neighbour, not there.
func writeUnreadSpoil(w *base.World, f writeUnreadFS, denied bool) {
	f.FS, f.err = w.FS, error(syscall.EACCES)
	if !denied {
		f.err = os.ErrNotExist
	}
	w.FS = f
}

// writeUnreadOnce fails the first read of a path that ends in one name.
type writeUnreadOnce struct {
	base.FS
	end    string
	failed bool
}

func (f *writeUnreadOnce) ReadFile(p string) ([]byte, error) {
	if !f.failed && strings.HasSuffix(p, f.end) {
		f.failed = true
		return nil, syscall.EIO
	}
	return f.FS.ReadFile(p)
}

// Each thing the core guard reads: unreadable refuses, with the thing named; not there answers as before.
func TestWriteCoreUnread(t *testing.T) {
	const dev = ".claude/team-roles/dev.md"
	fill := map[string]any{"file_path": dev, "old_string": "- src/"}
	plain := map[string]any{"file_path": "src/a.go", "old_string": "a"}
	for _, c := range []struct {
		name  string
		fault writeUnreadFS
		input map[string]any
	}{
		{"the stamp", writeUnreadFS{end: "/" + writeCoreStamp, stat: true}, plain},
		{"a layer", writeUnreadFS{end: "/overrides", stat: true}, plain},
		{"the other layer", writeUnreadFS{end: "/extensions", stat: true}, plain},
		{"the sites file, looked at", writeUnreadFS{end: "/" + writeCoreSetup, stat: true}, map[string]any{"file_path": dev, "old_string": "rule"}},
		{"the sites file, read", writeUnreadFS{end: "/" + writeCoreSetup, read: true}, map[string]any{"file_path": dev, "old_string": "rule"}},
		{"the file, looked at", writeUnreadFS{end: "/" + dev, stat: true}, fill},
		{"the file, read", writeUnreadFS{end: "/" + dev, read: true}, fill},
		{"a name of the path", writeUnreadFS{end: "/src", lstat: true}, plain},
	} {
		for _, denied := range []bool{true, false} {
			w := writeCoreProject(t)
			writeUnreadSpoil(&w, c.fault, denied)
			a := writeCoreCall(t, w, "Edit", c.input)
			if !denied {
				if !writeCoreQuiet(a) {
					t.Errorf("%s not there: %+v", c.name, a)
				}
				continue
			}
			if !strings.Contains(a.Deny, "it cannot be told whether this edit of "+c.input["file_path"].(string)) ||
				!strings.Contains(a.Deny, "permission denied") || !strings.Contains(a.Context, "hook=ai-dlc-core-guard") {
				t.Errorf("%s: %+v", c.name, a)
			}
		}
	}
	// The setup fill itself passes when everything reads.
	if a := writeCoreCall(t, writeCoreProject(t), "Edit", fill); !writeCoreQuiet(a) {
		t.Errorf("the control: %+v", a)
	}
	// A core file is refused by its route whatever else could not be read.
	w := writeCoreProject(t)
	writeUnreadSpoil(&w, writeUnreadFS{end: "/" + writeCoreStamp, stat: true}, true)
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": dev}); a.Deny == "" || strings.Contains(a.Deny, "cannot be told") {
		t.Errorf("a core file: %+v", a)
	}
	// A file outside the project is not the guard's, unless its own path does not resolve.
	out := filepath.Join(t.TempDir(), "sub", "x.md")
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": out}); !writeCoreQuiet(a) {
		t.Errorf("outside the project: %+v", a)
	}
	w = writeCoreProject(t)
	os.Symlink("round", w.Root+"/round")
	away := t.TempDir()
	os.Symlink("round", away+"/round")
	for path, denied := range map[string]bool{"round/x.go": true, "round": true, away + "/round/x.go": true, away + "/none/x.go": false, "new/dir/x.go": false, "src/a.go/x": false} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != denied {
			t.Errorf("%s: %+v", path, a)
		}
	}
}

func TestWriteArtpathWriteUnread(t *testing.T) {
	const bad, good = "area/reviews/s312-x.md", "area/reviews/x.md"
	grammar := "/.claude/skills/ai-dlc/artifact-path-grammar.md"
	for _, c := range []struct {
		name  string
		fault writeUnreadFS
		quiet bool // the answer when the thing is not there
	}{
		{"the stamp", writeUnreadFS{end: "/.claude/.ai-dlc-version", stat: true}, true},
		{"the grammar", writeUnreadFS{end: grammar, stat: true, read: true}, true},
	} {
		for _, denied := range []bool{true, false} {
			w := writeArtpathWorld(t)
			writeUnreadSpoil(&w, c.fault, denied)
			if a := writeArtpathTry(t, w, bad); (a.Deny == "") != (!denied && c.quiet) {
				t.Errorf("%s, denied %v: %q", c.name, denied, a.Deny)
			}
			if a := writeArtpathTry(t, w, good); a.Deny != "" {
				t.Errorf("%s: a name with no sprint: %q", c.name, a.Deny)
			}
		}
	}
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, grammar[1:], "# g\n")
	if a := writeArtpathTry(t, w, bad); !strings.Contains(a.Deny, "it cannot be told whether "+bad) {
		t.Errorf("a grammar with no scan roots: %q", a.Deny)
	}
	w = writeArtpathWorld(t)
	os.Symlink("round", w.Root+"/round")
	for path, denied := range map[string]bool{"round/s312-x.md": true, "round/x.md": false, "none/s312-x.md": false, t.TempDir() + "/s312-x.md": false} {
		if a := writeArtpathTry(t, w, path); (a.Deny != "") != denied {
			t.Errorf("%s: %q", path, a.Deny)
		}
	}
	// The root under another name, with a directory on the way that cannot be compared.
	outside := t.TempDir() + "/s312-x.md"
	writeUnreadSpoil(&w, writeUnreadFS{end: filepath.Dir(outside), same: true}, true)
	if a := writeArtpathTry(t, w, outside); a.Deny == "" {
		t.Error("a directory that cannot be compared with the root: no refusal")
	}
}

// A check that could not be made is said, each time.
func TestWriteArtpathBashUnchecked(t *testing.T) {
	const a, b = "area/reviews/s312-a.md", "area/reviews/s312-b.md"
	says := func(label, got, why string) {
		t.Helper()
		if !strings.Contains(got, "NOT checked") || !strings.Contains(got, why) {
			t.Errorf("%s: %q, want NOT checked and %q", label, got, why)
		}
	}
	for name, c := range map[string]struct {
		fault writeUnreadFS
	}{
		"the stamp":     {writeUnreadFS{end: "/.claude/.ai-dlc-version", stat: true}},
		"the grammar":   {writeUnreadFS{end: "/artifact-path-grammar.md", read: true}},
		"a listed file": {writeUnreadFS{end: "/" + b, stat: true}},
	} {
		w := writeArtpathWorld(t)
		writeArtpathPut(t, w, b, "x")
		writeUnreadSpoil(&w, c.fault, true)
		for range 2 {
			says(name, writeArtpathRun(t, w, b, nil), "(")
		}
		if got := writeArtpathRun(t, w, "ls", nil); got != "" {
			t.Errorf("%s: a call that names no such file: %q", name, got)
		}
	}
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, a, "x")
	if writeArtpathRun(t, w, a, nil) == "" {
		t.Fatal("not reported")
	}
	writeArtpathPut(t, w, b, "x")
	real := w.Run
	fail := func(word string, out base.Out) {
		w.Run = func(c base.Cmd) base.Out {
			if c.Argv[1] == word {
				return out
			}
			return real(c)
		}
	}
	for name, out := range map[string]base.Out{"exit 128": {Exit: 128}, "not exist": {Err: os.ErrNotExist}, "timed out": {Err: base.ErrTimeout, Stdout: []byte(b + "\x00")}} {
		for _, word := range []string{"ls-files", "rev-parse"} {
			fail(word, out)
			for range 2 {
				says(word+" "+name, writeArtpathRun(t, w, b, nil), "git "+word)
			}
			if len(writeArtpathMarks(t, w)) != 1 {
				t.Errorf("%s %s: markers %v", word, name, writeArtpathMarks(t, w))
			}
		}
	}
	// A listing with a complaint: what it holds is reported, and that it is not whole is said.
	fail("ls-files", base.Out{Stdout: []byte(b + "\x00"), Stderr: []byte("warning: could not open directory\n")})
	got := writeArtpathRun(t, w, b, nil)
	says("a partial listing", got, "could not open directory")
	if !strings.Contains(got, "put the sprint in the BASENAME:\n") {
		t.Errorf("a partial listing hid the file it holds: %q", got)
	}
	// A marker that cannot be written: nothing is reported as found, and that is said.
	w.Run = real
	marks := w.Root + "/.git/ai-dlc-artifact-path-reported"
	os.RemoveAll(marks)
	os.WriteFile(marks, nil, 0o644)
	got = writeArtpathRun(t, w, b, nil)
	says("no marker", got, "the marker of a report")
	if strings.Contains(got, "put the sprint in the BASENAME:\n") {
		t.Errorf("reported with no marker: %q", got)
	}
}

func TestWriteDerivUnchecked(t *testing.T) {
	sound := writeDerivFenced("$ grep -c . data.txt", "2")
	bench := func() writeDerivBench {
		b := writeDerivNew(t)
		b.put("data.txt", "a\nb\n")
		b.put("n.md", sound)
		return b
	}
	in := func(b writeDerivBench) Payload {
		return writeDerivPayload(t, "Write", map[string]any{"file_path": b.path("n.md"), "content": sound})
	}
	b := bench()
	writeDerivQuiet(t, "the control", b.check(in(b)))
	for name, f := range map[string]writeUnreadFS{
		"looked at": {end: "/n.md", stat: true}, "read": {end: "/n.md", read: true}, "resolved": {end: "/n.md", lstat: true},
	} {
		b := bench()
		writeUnreadSpoil(&b.w, f, true)
		for range 2 {
			writeDerivSays(t, name, b.check(in(b)), "in n.md\nwere NOT checked (", "permission denied")
		}
	}
	for name, f := range map[string]writeUnreadFS{"looked at": {end: "/n.md", stat: true}, "read": {end: "/n.md", read: true}} {
		b := bench()
		writeUnreadSpoil(&b.w, f, false)
		writeDerivQuiet(t, "gone when "+name, b.check(in(b)))
	}
	// A git that did not finish; one that answers "no checkout here" leaves the check as it is.
	for _, c := range []struct {
		out  base.Out
		says bool
	}{{base.Out{Err: base.ErrTimeout}, true}, {base.Out{Err: os.ErrNotExist}, true}, {base.Out{Exit: 128}, false}} {
		b := bench()
		run := b.w.Run
		b.w.Run = func(x base.Cmd) base.Out {
			if x.Argv[0] == "git" {
				return c.out
			}
			return run(x)
		}
		if a := b.check(in(b)); c.says {
			writeDerivSays(t, "git", a, "NOT checked (git rev-parse did not finish: ")
		} else {
			writeDerivQuiet(t, "no checkout", a)
		}
	}
	// No place for the working copy.
	b = bench()
	b.c.SetEnv("TMPDIR", b.path("no/such/dir"))
	writeDerivSays(t, "no temporary directory", b.check(in(b)), "NOT checked (the temporary directory")
	if _, err := os.Lstat(b.path("no")); err == nil {
		t.Error("the temporary directory was made")
	}
	flat := t.TempDir() + "/flat"
	b.put(flat, "x\n")
	b.c.SetEnv("TMPDIR", flat)
	writeDerivSays(t, "a file for a temporary directory", b.check(in(b)), "is not a directory")
	// The file is changed between the reading of it and the check.
	for label, change := range map[string]func(b writeDerivBench){
		"other commands": func(b writeDerivBench) { b.put("n.md", "\n"+writeDerivFenced("$ grep -c . data.txt", "3")) },
		"gone":           func(b writeDerivBench) { os.Remove(b.path("n.md")) },
	} {
		b := bench()
		b.w.AtExit = func(func(base.World)) { change(b) }
		writeDerivSays(t, label, b.check(in(b)), "NOT checked (the check refused to run: ")
	}
	for label, why := range map[string]string{"no start": "no such file or directory: /t/m.md", "no source": "the supersession source /r/n.md does not carry the commands of /t/m.md"} {
		f := writeDerivAnswer(derive.Report{Outcome: derive.OutcomeUnrun, Refused: why}, "/t/m.md", "n.md")
		if !strings.Contains(f, "NOT checked") || strings.Contains(f, "/t/m.md") {
			t.Errorf("%s: %q", label, f)
		}
	}
	// A long word of a command is no path that could not be read, in a part of a split too.
	b = bench()
	part := b.split("") + "/2.md"
	writeDerivQuiet(t, "a long word in a part", b.write(part, writeDerivFenced("$ grep -c "+strings.Repeat("ab", 400)+" other.md", "0")))
	b = bench()
	long := writeDerivFenced("$ grep -c "+strings.Repeat("ab", 400)+" data.txt", "0")
	p := writeDerivPayload(t, "Write", map[string]any{"file_path": b.path("n.md"), "content": long})
	p.Deadline = basetest.Start.Add(time.Hour)
	b.put("n.md", long)
	if a := b.check(p); strings.Contains(a.Feedback, "NOT checked") {
		t.Errorf("a long word: %+v", a)
	}
}

// The manifest of a split is there and cannot be read: what the split means for the pairs is not known.
func TestWriteDerivManifestUnread(t *testing.T) {
	b := writeDerivNew(t)
	b.put("plan/r1/sections/.manifest", "x\n")
	for name, f := range map[string]writeUnreadFS{"looked at": {end: "/.manifest", stat: true}, "read": {end: "/.manifest", read: true}} {
		w := b.w
		writeUnreadSpoil(&w, f, true)
		if _, _, _, _, err := writeDerivManifest(w, b.path("plan/r1/sections"), "1"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	part := b.split("") + "/2.md"
	b.put(part, writeDerivFenced("$ grep -c . other.md", "2"))
	in := writeDerivPayload(t, "Write", map[string]any{"file_path": b.path(part), "content": writeDerivFenced("$ grep -c . other.md", "2")})
	writeDerivQuiet(t, "the control", b.check(in))
	bad := b
	writeUnreadSpoil(&bad.w, writeUnreadFS{end: "/.manifest", read: true}, true)
	writeDerivSays(t, "a part", bad.check(in), "in "+part+"\nwere NOT checked (")
	if _, _, there, _, err := writeDerivManifest(b.w, b.path("plan/r1/none"), "1"); there || err != nil {
		t.Errorf("no manifest: %v %v", there, err)
	}
}

// A write that could not be recorded is said, each time; one with nothing to record is not.
func TestWriteSealUnrecorded(t *testing.T) {
	call := func(w base.World, file string) Answer {
		return writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
			"tool_input": map[string]any{"file_path": file}}))
	}
	ledger := func(w base.World) string { return record.ArtifactLedgerPath(w) }
	for name, spoil := range map[string]func(w *base.World, file string){
		"the state directory": func(w *base.World, _ string) {
			writeUnreadSpoil(w, writeUnreadFS{end: "/" + record.OutputName, stat: true}, true)
		},
		"the file, read": func(w *base.World, file string) {
			writeUnreadSpoil(w, writeUnreadFS{end: filepath.Base(file), read: true}, true)
		},
		"a directory on the way": func(w *base.World, file string) {
			writeUnreadSpoil(w, writeUnreadFS{end: "/shards", lstat: true}, true)
		},
		"the ledger": func(w *base.World, _ string) {
			if err := os.MkdirAll(ledger(*w), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		w, ctl := writeWorld(t)
		file := writeSealShard(t, w, "a.md", "a\n")
		if a := call(w, file); a.Feedback != "" || writeSealRows(t, w) != 1 {
			t.Fatalf("%s, before: %+v", name, a)
		}
		os.Remove(ledger(w))
		spoil(&w, file)
		for range 2 {
			a := call(w, file)
			if !strings.Contains(a.Feedback, "this write of "+file+" was NOT recorded (") || a.Deny != "" || a.Context != "" {
				t.Errorf("%s: %+v", name, a)
			}
		}
		if ctl.Stdout() != "" || ctl.Stderr() != "" {
			t.Errorf("%s: printed %q %q", name, ctl.Stdout(), ctl.Stderr())
		}
	}
	// A review shard is recorded in the checkout git names for it: with no answer from git there is no row. A file
	// beside it that is no shard, and a shard that is gone, have nothing to record.
	w, _ := writeWorld(t)
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	reviews := "docs" + "/reviews/"
	for name, said := range map[string]bool{"s3/shards/1-code-review-p1/a.md": true, "s3/shards/2-qa-validation-p1/a.md": true, "s3/shards/3-notes/a.md": false} {
		writeCorePut(t, w.Root, reviews+name, "a\n")
		if a := call(w, w.Root+"/"+reviews+name); strings.Contains(a.Feedback, "NOT recorded (") != said || (a.Feedback != "") != said {
			t.Errorf("%s: %+v", name, a)
		}
	}
	if a := call(w, w.Root+"/"+reviews+"s3/shards/1-code-review-p1/gone.md"); a.Feedback != "" {
		t.Errorf("a shard that is gone: %+v", a)
	}

	// The same names below another directory of the checkout are no shard there.
	w, _ = writeWorld(t)
	writeCorePut(t, w.Root, "sample/"+reviews+"s3/shards/1-code-review-p1/a.md", "a\n")
	if a := call(w, "sample/"+reviews+"s3/shards/1-code-review-p1/a.md"); a.Feedback != "" || writeSealRows(t, w) != 0 {
		t.Errorf("a review tree that is not the checkout's: %+v", a)
	}

	// A failure that happens once leaves no row either, and is said.
	w, _ = writeWorld(t)
	writeCorePut(t, w.Root, reviews+"s3/shards/1-code-review-p1/a.md", "a\n")
	run, failures := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if failures++; failures == 1 {
			return base.Out{Err: base.ErrTimeout}
		}
		return run(c)
	}
	for i, said := range []bool{true, false} {
		if a := call(w, reviews+"s3/shards/1-code-review-p1/a.md"); (a.Feedback != "") != said || writeSealRows(t, w) != i {
			t.Errorf("git fails once, write %d: %+v, %d rows", i+1, a, writeSealRows(t, w))
		}
	}
	w, _ = writeWorld(t)
	file := writeSealShard(t, w, "a.md", "a\n")
	w.FS = &writeUnreadOnce{FS: w.FS, end: "/a.md"}
	for i, said := range []bool{true, false} {
		if a := call(w, file); (a.Feedback != "") != said || writeSealRows(t, w) != i {
			t.Errorf("the read fails once, write %d: %+v, %d rows", i+1, a, writeSealRows(t, w))
		}
	}

	// A file that is not under seal has nothing to record, whatever else is broken.
	for name, spoil := range map[string]func(w *base.World){
		"the state directory cannot be read": func(w *base.World) {
			writeUnreadSpoil(w, writeUnreadFS{end: "/" + record.OutputName, stat: true}, true)
		},
		"the state directory is a file": func(w *base.World) { writeCorePut(t, w.Root, record.OutputName, "x\n") },
		"the file cannot be read": func(w *base.World) {
			writeUnreadSpoil(w, writeUnreadFS{end: "/src/a.go", read: true}, true)
		},
	} {
		w, _ := writeWorld(t)
		writeCorePut(t, w.Root, "src/a.go", "a\n")
		spoil(&w)
		if a := call(w, "src/a.go"); a.Feedback != "" {
			t.Errorf("%s: %+v", name, a)
		}
	}
	// A path given from the root is found there.
	w, _ = writeWorld(t)
	os.Symlink("round", w.Root+"/round")
	w.Cwd = t.TempDir()
	writeCorePut(t, w.Root, "plain", "x\n")
	for file, said := range map[string]bool{"round/a.md": true, "plain/a.md": false} {
		if a := call(w, file); strings.Contains(a.Feedback, "NOT recorded (") != said {
			t.Errorf("a path from the root, %s: %+v", file, a)
		}
	}
	// Below a state directory only the place from that directory counts, not a later one of its name.
	for _, tree := range []string{"", "other/"} {
		inner := tree + record.OutputName + "/archive/" + record.OutputName + "/planning-artifacts/s1/shards/arch-p1/b.md"
		writeCorePut(t, w.Root, inner, "b\n")
		if a := call(w, inner); a.Feedback != "" || writeSealRows(t, w) != 0 {
			t.Errorf("a file not under seal in an inner directory, %q: %+v", tree, a)
		}
	}
}

// A file whose checkout cannot be told is not checked in the project instead: its own data differs.
func TestWriteDerivCheckoutUnchecked(t *testing.T) {
	two := writeDerivFenced("$ grep -c . data.txt", "2")
	b, second := writeDerivCheckouts(t, "/app")
	entry, err := os.ReadFile(second + "/.git")
	if err != nil {
		t.Fatal(err)
	}
	whole := func(name string) {
		t.Helper()
		b.put(second+"/.git", string(entry))
		writeDerivSays(t, name, b.write(second+"/app/n.md", two), "actual: 3")
	}
	whole("before")
	for name, spoil := range map[string]func(b *writeDerivBench, second string){
		"a .git that leads nowhere": func(b *writeDerivBench, second string) { b.put(second+"/.git", "gitdir: /no/such/place\n") },
		"a .git that is no pointer": func(b *writeDerivBench, second string) { b.put(second+"/.git", "x\n") },
		"the project's root": func(b *writeDerivBench, _ string) {
			writeUnreadSpoil(&b.w, writeUnreadFS{end: b.w.Root, lstat: true}, true)
		},
		"the other checkout's directory": func(b *writeDerivBench, second string) {
			writeUnreadSpoil(&b.w, writeUnreadFS{end: second + "/app", stat: true}, true)
		},
		"a .git that cannot be looked at": func(b *writeDerivBench, second string) {
			b.put(second+"/.git", "x\n")
			writeUnreadSpoil(&b.w, writeUnreadFS{end: second + "/.git", lstat: true}, true)
		},
	} {
		x := b // each row spoils a World of its own, over the entry as git wrote it
		x.put(second+"/.git", string(entry))
		spoil(&x, second)
		writeDerivSays(t, name, x.write(second+"/app/n.md", two), "NOT checked (")
	}
	whole("after")
	// Where no .git stands there is no checkout, and the project is where the commands run.
	b = writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	alone := t.TempDir() + "/n.md"
	writeDerivQuiet(t, "a file in no checkout", b.write(alone, two))
	// A project whose own checkout is broken is still where its own files' commands run.
	b.put(".git/HEAD", "")
	writeDerivQuiet(t, "the project's own file", b.write("n.md", two))
	writeDerivQuiet(t, "a file in no checkout, beside it", b.write(alone, two))
	writeDerivSays(t, "the project's own file, stale", b.write("n.md", writeDerivFenced("$ grep -c . data.txt", "3")), "actual: 2")
}

func TestWriteDerivNulInFile(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	for name, text := range map[string]string{
		"after the fence's word":   writeDerivFence + "derived\x00\n$ grep -c . data.txt\n3\n" + writeDerivFence + "\n",
		"in the fence":             "`\x00``derived\n$ grep -c . data.txt\n3\n" + writeDerivFence + "\n",
		"in the word that follows": writeDerivFence + "derived\x00zz\n$ grep -c . data.txt\n3\n" + writeDerivFence + "\n",
		"far from it":              "x\x00\n" + writeDerivFenced("$ grep -c . data.txt", "3"),
	} {
		writeDerivSays(t, name, b.write("n.md", text), "NOT checked (the file holds a NUL byte")
	}
	writeDerivQuiet(t, "no derived block", b.write("n.md", "x\x00\n$ grep -c . data.txt\n3\n"))
}

func TestWriteNotInstalled(t *testing.T) {
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	stale := writeDerivFenced("$ grep -c . data.txt", "3")
	writeDerivSays(t, "the control", b.write("n.md", stale), "actual: 2")
	if err := os.Remove(b.path(".claude/skills/ai-dlc")); err != nil {
		t.Fatal(err)
	}
	writeDerivQuiet(t, "neither the skill nor the stamp", b.write("n.md", stale))
	file := writeSealShard(t, b.w, "a.md", "a\n")
	in := writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write", "tool_input": map[string]any{"file_path": file}})
	if a := writeSeal(b.w, in); a.Feedback != "" || writeSealRows(t, b.w) != 0 {
		t.Errorf("a row with nothing installed: %+v", a)
	}
	b.put(".claude/.ai-dlc-version", "1\n")
	writeDerivSays(t, "the stamp alone", b.write("n.md", stale), "actual: 2")
	writeUnreadSpoil(&b.w, writeUnreadFS{end: "/.ai-dlc-version", lstat: true}, true)
	writeDerivSays(t, "a stamp that cannot be looked at", b.write("n.md", stale), "actual: 2")
}

// A manifest with a byte its readers do not read alike does not say what is core.
func TestWriteCoreManifestBytes(t *testing.T) {
	for name, stray := range map[string]string{"a NUL": "\x00", "a byte that is no character": "\xff", "a carriage return": "\r"} {
		w := writeCoreProject(t)
		writeCorePut(t, w.Root, writeCoreManifest, strings.Replace(writeCoreTestManifest, "hooks/ai-dlc-*", "hooks/ai-dlc-*"+stray, 1))
		for _, path := range []string{".claude/hooks/ai-dlc-x", "src/a.go"} {
			if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); !strings.Contains(a.Deny, "it cannot be told whether "+path+" is an upstream-owned CORE file") {
				t.Errorf("%s, %s: %+v", name, path, a)
			}
		}
	}
	// With no manifest the setup sites and the fixture list beside them say what is core.
	const list = ".claude/skills/ai-dlc-update/fixture-manifest.md"
	for name, c := range map[string]struct {
		text   string
		denied bool
	}{"plain": {"", false}, "a NUL": {"\x00", true}, "a carriage return": {"\r", true}} {
		w := writeCoreProject(t)
		if err := os.Remove(w.Root + "/" + writeCoreManifest); err != nil {
			t.Fatal(err)
		}
		writeCorePut(t, w.Root, writeCoreSetup, "core_manifest:\n  - team-roles/*.md\n\n"+writeCoreTestSites)
		writeCorePut(t, w.Root, list, "core_manifest:\n  - fixtures/x/*"+c.text+"\n")
		for path, denied := range map[string]bool{"tests/fixtures/x/run": true, "src/a.go": c.denied} {
			if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != denied {
				t.Errorf("the fixture list, %s, %s: %+v", name, path, a)
			}
		}
	}
	w := writeCoreProject(t)
	writeCorePut(t, w.Root, writeCoreSetup, "core_manifest:\n  - team-roles/*.md\n\n"+writeCoreTestSites)
	writeUnreadSpoil(&w, writeUnreadFS{end: "/" + writeCoreManifest, read: true}, true)
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": "src/a.go"}); a.Deny == "" {
		t.Error("a manifest that cannot be read, beside a setup-sites file: no refusal")
	}
	w = writeCoreProject(t)
	writeCorePut(t, w.Root, writeCoreManifest, "caf\u00e9\n"+writeCoreTestManifest)
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": "src/a.go"}); !writeCoreQuiet(a) {
		t.Errorf("a letter outside ASCII: %+v", a)
	}
}

// The path as a tool folds it is followed through its links, and an error of any reading refuses.
func TestWriteFoldedLinks(t *testing.T) {
	w := writeCoreProject(t)
	os.Symlink(".claude/team-roles", w.Root+"/alias")
	for path, denied := range map[string]bool{"alias/dev.md": true, "none/../alias/dev.md": true, w.Root + "/none/../alias/dev.md": true, "none/../src/new.go": false} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != denied {
			t.Errorf("core, %s: %+v", path, a)
		}
	}
	outside := t.TempDir() + "/x.md"
	bad := w
	writeUnreadSpoil(&bad, writeUnreadFS{end: w.Root, lstat: true}, true)
	if a := writeCoreCall(t, bad, "Write", map[string]any{"file_path": outside}); a.Deny == "" {
		t.Error("core: the root does not resolve: no refusal")
	}

	w = writeArtpathWorld(t)
	os.MkdirAll(w.Root+"/area/reviews", 0o755)
	os.Symlink("area/reviews", w.Root+"/alias")
	away := t.TempDir()
	os.Symlink("round", away+"/round")
	for path, denied := range map[string]bool{
		"alias/s312-x.md": true, "none/../alias/s312-x.md": true, "none/../alias/x.md": false, "none/../other/s312-x.md": false,
		"./" + away + "/round/s312-x.md": true, "./" + away + "/none/s312-x.md": false,
	} {
		if a := writeArtpathTry(t, w, path); (a.Deny != "") != denied {
			t.Errorf("path, %s: %q", path, a.Deny)
		}
	}
	bad = w
	writeUnreadSpoil(&bad, writeUnreadFS{end: w.Root, lstat: true}, true)
	if a := writeArtpathTry(t, bad, away+"/s312-x.md"); a.Deny == "" {
		t.Error("path: the root does not resolve: no refusal")
	}
	// In no checkout nothing is untracked.
	writeArtpathPut(t, w, "area/reviews/s312-x.md", "x")
	if err := os.Rename(w.Root+"/.git", away+"/kept"); err != nil {
		t.Fatal(err)
	}
	if got := writeArtpathRun(t, w, "s312-x.md", nil); got != "" {
		t.Errorf("a project in no checkout: %q", got)
	}
	writeArtpathPut(t, w, ".git", "gitdir: /no/such/place\n")
	if got := writeArtpathRun(t, w, "s312-x.md", nil); !strings.Contains(got, "NOT checked") {
		t.Errorf("a checkout git cannot read: %q", got)
	}
}

// A target that ends in a slash is judged by the name before it, and refused when what is there cannot be told.
func TestWriteSlashAfterNothing(t *testing.T) {
	w := writeCoreProject(t)
	os.Symlink(".claude/hooks", w.Root+"/alias")
	for target, denied := range map[string]bool{
		"src/new": false, "src/new/": false, "src/a.go/": false, "alias/own/": false,
		".claude/hooks/ai-dlc-new/": true, ".claude/hooks/ai-dlc-x/": true, "alias/ai-dlc-new/": true,
	} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": target, "content": "x"}); (a.Deny != "") != denied {
			t.Errorf("core, %s: %+v", target, a)
		}
	}
	writeUnreadSpoil(&w, writeUnreadFS{end: "/src/new", stat: true}, true)
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": "src/new/", "content": "x"}); a.Deny == "" {
		t.Error("core, a name that cannot be looked at: no refusal")
	}
	w = writeArtpathWorld(t)
	for target, denied := range map[string]bool{"other/s312-x.md": false, "other/s312-x.md/": false, "area/reviews/s312-x.md/": true} {
		if a := writeArtpathTry(t, w, target); (a.Deny != "") != denied {
			t.Errorf("path, %s: %+v", target, a)
		}
	}
}

// A name on the way that cannot be looked at is a fault, also when a later one is missing.
func TestWriteUnseenBeforeMissing(t *testing.T) {
	// The name stands in the path itself, or in the target of a link of the path.
	for _, end := range []string{"/x", "/mid"} {
		w := writeCoreProject(t)
		if err := os.Mkdir(w.Root+"/far", 0o755); err != nil {
			t.Fatal(err)
		}
		os.Symlink("far", w.Root+"/mid")
		os.Symlink("mid", w.Root+"/x")
		if a := writeCoreCall(t, w, "Edit", map[string]any{"file_path": "x/new/y.go", "old_string": "a"}); a.Deny != "" {
			t.Fatalf("core, nothing wrong: %+v", a)
		}
		writeUnreadSpoil(&w, writeUnreadFS{end: end, lstat: true}, true)
		if a := writeCoreCall(t, w, "Edit", map[string]any{"file_path": "x/new/y.go", "old_string": "a"}); a.Deny == "" {
			t.Errorf("core, %s: no refusal", end)
		}
		w = writeArtpathWorld(t)
		os.Symlink("area/reviews", w.Root+"/mid")
		os.Symlink("mid", w.Root+"/x")
		writeUnreadSpoil(&w, writeUnreadFS{end: end, lstat: true}, true)
		if a := writeArtpathTry(t, w, "x/new/s312-x.md"); a.Deny == "" {
			t.Errorf("path, %s: no refusal", end)
		}
	}
}

// writeUnreadNth fails the at-th look at the files, and no other.
type writeUnreadNth struct {
	base.FS
	at, n int
}

func (f *writeUnreadNth) fails() bool {
	f.n++
	return f.n == f.at
}

func (f *writeUnreadNth) Stat(p string) (base.Info, error) {
	if f.fails() {
		return base.Info{}, syscall.EACCES
	}
	return f.FS.Stat(p)
}

func (f *writeUnreadNth) Lstat(p string) (base.Info, error) {
	if f.fails() {
		return base.Info{}, syscall.EACCES
	}
	return f.FS.Lstat(p)
}

func (f *writeUnreadNth) Readlink(p string) (string, error) {
	if f.fails() {
		return "", syscall.EACCES
	}
	return f.FS.Readlink(p)
}

func (f *writeUnreadNth) ReadFile(p string) ([]byte, error) {
	if f.fails() {
		return nil, syscall.EACCES
	}
	return f.FS.ReadFile(p)
}

// A refused call stays refused whichever single look at the files fails, also when a second look goes well.
func TestWriteUnreadEachOnce(t *testing.T) {
	core := writeCoreProject(t)
	out := t.TempDir()
	os.Symlink(core.Root, out+"/proj")
	os.Symlink(".claude/team-roles", core.Root+"/alias")
	path := writeArtpathWorld(t)
	os.Symlink("area/reviews", path.Root+"/x")
	for name, run := range map[string]func(fs base.FS) Answer{
		"core": func(fs base.FS) Answer {
			w := core
			w.FS = fs
			return writeCoreCall(t, w, "Write", map[string]any{"file_path": out + "/proj/alias/new/dev.md", "content": "x"})
		},
		"path": func(fs base.FS) Answer {
			w := path
			w.FS = fs
			return writeArtpathTry(t, w, "x/new/s312-x.md")
		},
	} {
		real := core.FS
		if name == "path" {
			real = path.FS
		}
		all := &writeUnreadNth{FS: real}
		if run(all).Deny == "" || all.n < 20 {
			t.Fatalf("%s: not refused with nothing failing, or few looks: %d", name, all.n)
		}
		for at := 1; at <= all.n; at++ {
			if run(&writeUnreadNth{FS: real, at: at}).Deny == "" {
				t.Errorf("%s: let through when look %d of %d fails", name, at, all.n)
			}
		}
	}
}

// A file is under seal by the names the disk holds or by those it was asked for: a write with no row is said for both.
func TestWriteSealEitherName(t *testing.T) {
	call := func(w base.World, file string) Answer {
		return writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
			"tool_input": map[string]any{"file_path": file}}))
	}
	w, _ := writeWorld(t)
	file := writeSealShard(t, w, "a.md", "a\n")
	rel := strings.TrimPrefix(file, w.Root+"/")
	dir := rel[:strings.Index(rel, "/shards/")] + "/shards"
	other := strings.Replace(rel, "/shards/", "/SHARDS/", 1)
	if !writeSameLetters(t, w, rel, other) {
		t.Skip("the disk tells letters apart")
	}
	// Under seal as the disk holds it, asked for in other letters: the recorder takes no row by those.
	if a := call(w, other); !strings.Contains(a.Feedback, "NOT recorded (") || writeSealRows(t, w) != 0 {
		t.Errorf("by the stored name alone: %+v, %d rows", a, writeSealRows(t, w))
	}
	// Under seal as asked for alone: recorded, and said when it could not be.
	writeRestore(t, w, dir, strings.TrimSuffix(dir, "shards")+"SHARDS")
	if a := call(w, rel); a.Feedback != "" || writeSealRows(t, w) != 1 {
		t.Errorf("by the asked name alone: %+v, %d rows", a, writeSealRows(t, w))
	}
	ledger := record.ArtifactLedgerPath(w)
	os.Remove(ledger)
	if err := os.MkdirAll(ledger, 0o755); err != nil {
		t.Fatal(err)
	}
	if a := call(w, rel); !strings.Contains(a.Feedback, "NOT recorded (") {
		t.Errorf("by the asked name alone, with no ledger: %+v", a)
	}
	if a := call(w, "src/a.go"); a.Feedback != "" {
		t.Errorf("a file not under seal: %+v", a)
	}
}

// Whichever single look fails, a file's names are an error or the right ones, never the stored ones for the asked.
func TestWriteFileNamedEachOnce(t *testing.T) {
	w := writeCoreProject(t)
	writeRestore(t, w, ".claude/hooks", ".claude/HOOKS")
	if !writeSameLetters(t, w, ".claude/hooks", ".claude/HOOKS") {
		t.Skip("the disk tells letters apart")
	}
	real := w.FS
	all := &writeUnreadNth{FS: real}
	w.FS = all
	stored, asked, err := writeFileNamed(w, ".claude/hooks/new/x")
	if err != nil || !strings.HasSuffix(stored, "/HOOKS/new/x") || !strings.HasSuffix(asked, "/hooks/new/x") || all.n < 6 {
		t.Fatalf("nothing failing: %q %q %v, %d looks", stored, asked, err, all.n)
	}
	failed := 0
	for at := 1; at <= all.n; at++ {
		w.FS = &writeUnreadNth{FS: real, at: at}
		s, a, err := writeFileNamed(w, ".claude/hooks/new/x")
		if err != nil {
			failed++
		} else if s != stored || a != asked {
			t.Errorf("look %d of %d fails: %q %q", at, all.n, s, a)
		}
	}
	if failed == 0 {
		t.Error("no look that fails is an error")
	}
}

// A review shard is one by the names it was asked for too: a write with no row is said.
func TestWriteSealReviewAskedName(t *testing.T) {
	w, _ := writeWorld(t)
	dir := "docs" + "/reviews/s312/"
	writeCorePut(t, w.Root, dir+"SHARDS/1-code-review-abc/a.md", "a\n")
	rel := dir + "shards/1-code-review-abc/a.md"
	if !writeSameLetters(t, w, dir+"SHARDS/1-code-review-abc/a.md", rel) {
		t.Skip("the disk tells letters apart")
	}
	os.Symlink(dir+"shards", w.Root+"/alias")
	run := func(file string) Answer {
		return writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
			"tool_input": map[string]any{"file_path": file}}))
	}
	if a := run(rel); a.Feedback != "" || writeSealRows(t, w) != 1 {
		t.Fatalf("the control: %+v, %d rows", a, writeSealRows(t, w))
	}
	writeUnreadSpoil(&w, writeUnreadFS{end: "/a.md", read: true}, true)
	for _, file := range []string{rel, w.Root + "/" + rel, "alias/1-code-review-abc/a.md"} {
		if a := run(file); !strings.Contains(a.Feedback, "NOT recorded (") {
			t.Errorf("%s: %+v", file, a)
		}
	}
	if a := run(dir + "SHARDS/1-code-review-abc/a.md"); a.Feedback != "" {
		t.Errorf("no shard by either of its names: %+v", a)
	}
}
