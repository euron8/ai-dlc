package state

// The rows of round merge record-run that need the box's suite queue, which it reaches through record.SuiteQueued.
// Package round cannot hold them: this package imports it.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// seamFrozen is a project with a linked worktree beside it.
var seamFrozen = basetest.Prepare(func(m *basetest.Making) error {
	return errors.Join(sessionTestFirst(m), sessionTestGits(m.World, []string{"worktree", "add", "-q", "--detach", m.Place("dev")}))
})

// seamRec is a lead checkout, the frozen worktree and the two forms of the recorder's first argument.
type seamRec struct {
	*seam
	tree, sha, shards, serial string
	inv                       []base.Cmd // each start of the canonical command
}

func newSeamRec(t *testing.T) *seamRec {
	t.Helper()
	sessionTestHome(t)
	w, c, places := seamFrozen.Copy(t)
	w = sessionTestNamed(w)
	dir := t.TempDir()
	s := &seam{t: t, w: w, c: c, state: t.TempDir(), asked: filepath.Join(dir, "asked"), answer: filepath.Join(dir, "answer"), out: filepath.Join(dir, "out"), tmp: t.TempDir()}
	for k, v := range map[string]string{record.SuiteAdmittedEnv: "", "AI_DLC_SUITE_ADMISSION_DIR": s.state, "AI_DLC_SUITE_ADMISSION_SLICE": "0",
		"AI_DLC_SUITE_ADMISSION_POLL": "", "TMPDIR": s.tmp,
		record.SuiteProbeEnv: "echo asked >> '" + s.asked + "'; exit $(cat '" + s.answer + "')"} {
		c.SetEnv(k, v)
	}
	s.probe(0)
	r := &seamRec{seam: s, tree: places["dev"], sha: sessionTestGit(t, w, "rev-parse", "HEAD")}
	r.shards = r.tree + "/docs/" + "reviews/s7/shards/1-1-qa-validation-" + r.sha[:12]
	r.serial = r.tree + "/docs/" + "reviews/s7/1-1-qa-validation.md"
	r.manifest(r.tree, r.sha)
	r.command("3 passed", 0)
	run := s.w.Run
	s.w.Run = func(c base.Cmd) base.Out {
		if strings.HasSuffix(c.Argv[0], "/pytest") {
			r.inv = append(r.inv, c)
		}
		return run(c)
	}
	return r
}

// command makes the canonical command of the frozen worktree and of its directory sub: it writes down where it runs, the
// mark, the probe and its arguments, says one line and exits. The kit's variables do not reach it, so they stand in it.
func (r *seamRec) command(says string, exit int) {
	r.t.Helper()
	text := "#!/bin/sh\n{ pwd; echo \"$AI_DLC_SUITE_ADMITTED|$AI_DLC_SUITE_ADMISSION_PROBE\"; printf '<%s>' \"$@\"; } >> '" + r.out + "'\necho '" + says + "'\nexit " + strconv.Itoa(exit) + "\n"
	if err := errors.Join(os.MkdirAll(r.tree+"/sub", 0o755), os.WriteFile(r.tree+"/pytest", []byte(text), 0o755), os.WriteFile(r.tree+"/sub/pytest", []byte(text), 0o755)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *seamRec) manifest(tree, sha string) {
	r.t.Helper()
	text := "worktree\t" + tree + "\nbase\t" + r.sha + "\nsha\t" + sha + "\n"
	if err := errors.Join(os.MkdirAll(r.shards, 0o755), os.WriteFile(record.PartDiffManifestPath(r.shards), []byte(text), 0o644)); err != nil {
		r.t.Fatal(err)
	}
}

// record is the story's lead record, "" when there is none.
func (r *seamRec) record() string { return r.read(r.w.Root + "/.git/ai-dlc/stories/s7-1-1") }

// bare calls the recorder as a seat that did not go through the queue, and answers what it printed.
func (r *seamRec) bare(args ...string) (base.Result, string) {
	at := len(r.c.Stdout())
	res := round.MergeRecordRun(r.w, args)
	return res, r.c.Stdout()[at:]
}

// words is a printed command as bash cuts it into words.
func (r *seamRec) words(line string) []string {
	r.t.Helper()
	out := r.w.Run(base.Cmd{Dir: r.w.Cwd, Argv: []string{"bash", "-c", "set -- " + line + "\nprintf '%s\\0' \"$@\""}})
	if out.Err != nil || out.Exit != 0 || len(out.Stderr) != 0 {
		r.t.Fatalf("bash does not read %q: %+v %s", line, out, out.Stderr)
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00")
}

// verb is the registered verb that the words of a command name after the engine's program, and its arguments.
func (r *seamRec) verb(words []string) (name string, args []string) {
	r.t.Helper()
	if words[0] != record.EngineDir(r.w)+"/go/ai-dlc" || !strings.HasPrefix(words[0], "/") {
		r.t.Fatalf("the program is %q", words[0])
	}
	for n := 1; n < len(words); n++ {
		if at := strings.Join(words[1:n+1], " "); slices.Contains(base.Names(), at) {
			name, args = at, words[n+1:]
		}
	}
	if name == "" {
		r.t.Fatalf("no verb is named by %q", words)
	}
	return name, args
}

// typed runs the words as a shell would: the verb they name in this process, and the program it starts as a second
// process of the same program, with the environment it was given.
func (r *seamRec) typed(words []string) base.Result {
	r.t.Helper()
	name, args := r.verb(words)
	if name != SessionAdmitVerb {
		r.t.Fatalf("the command runs %q", name)
	}
	outer, inner := r.w, 0
	run := r.w.Run
	outer.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) < 5 || c.Argv[2] != `"$@"` || c.Argv[4] != words[0] {
			return run(c)
		}
		inner++
		w := r.w
		w.Stdout, w.Stderr = c.Stdout, c.Stderr
		w.Env = func(name string) string {
			for _, kv := range slices.Backward(c.Env) {
				if v, ok := strings.CutPrefix(kv, name+"="); ok {
					return v
				}
			}
			if slices.Contains(c.Unset, name) {
				return ""
			}
			return r.w.Env(name)
		}
		w.Run = func(k base.Cmd) base.Out { // a child has its parent's environment under its own
			k.Env = append(slices.Clone(c.Env), k.Env...)
			return run(k)
		}
		name, args := r.verb(c.Argv[4:])
		if name != round.MergeRecordRunVerb {
			r.t.Errorf("the queue runs %q", name)
			return base.Out{Exit: 2}
		}
		return base.Out{Exit: round.MergeRecordRun(w, args).Exit}
	}
	res := SessionAdmit(outer, args)
	if inner != 1 {
		r.t.Errorf("the recorder was started %d times", inner)
	}
	return res
}

// A refused recorder prints, alone on its line, the command that runs it through the queue: bash reads it back as the same
// arguments, and it records the run with one look at the probe.
func TestSuiteSeamRecordTyped(t *testing.T) {
	for _, c := range []struct {
		label, says string
		exit        int
		args        func(r *seamRec) []string
		dir, key    string
	}{
		{"a shard directory", "3 passed", 0, func(r *seamRec) []string { return []string{r.shards} }, "", "1-1-qa-validation-"},
		{"a serial file, and a run that fails", "1 failed", 1, func(r *seamRec) []string {
			return []string{r.serial, "--frozen", r.sha, "--dir", "sub"}
		}, "/sub", "1-1-qa-validation.md"},
	} {
		t.Run(c.label, func(t *testing.T) {
			r := newSeamRec(t)
			r.command(c.says, c.exit)
			r.probe(3)
			res, said := r.bare(append(c.args(r), "--", "./pytest", "-q", "--color=it's no\n")...)
			lines := strings.Split(strings.TrimSuffix(said, "\n"), "\n")
			if res.Exit != 1 || r.record() != "" || r.read(r.out) != "" || len(lines) != 2 || !strings.HasPrefix(lines[0], "REFUSED: ") || r.read(r.asked) != "asked\n" {
				t.Fatalf("refused: %+v, record %q, ran %q, asked %q\n%s", res, r.record(), r.read(r.out), r.read(r.asked), said)
			}
			sessionTestHas(t, "the refusal", lines[0], "the admission probe refuses", "nothing was recorded")
			if got := sessionTestDirs(t, r.tmp); got != "" {
				t.Errorf("a refusal left %s", got)
			}

			r.probe(0)
			at := len(r.c.Stdout())
			res = r.typed(r.words(lines[1]))
			said = r.c.Stdout()[at:]
			if res.Exit != 0 || r.read(r.asked) != "asked\nasked\n" {
				t.Fatalf("admitted: %+v, asked %q\n%s%s", res, r.read(r.asked), said, r.c.Stderr())
			}
			sessionTestHas(t, "what is printed", said, "RECORDED-RESULT: "+c.says+"\n", "RECORDED-RUN: ./pytest -q ", "RECORDED-CAPTURE: ", "(exit "+strconv.Itoa(c.exit)+", ", "SUITE-ADMISSION: SUITE-EXIT 0\n")
			sessionTestHas(t, "the record", r.record(), "run."+c.key, ".sha: "+r.sha+"\n", ".exit: "+strconv.Itoa(c.exit)+"\n", ".dir: "+r.tree+c.dir+"\n",
				`.invocation: ./pytest -q '--color=it'\''s no '`+"\n", ".result: "+c.says+"\n")
			if got, want := r.read(r.out), r.tree+c.dir+"\n1|\n<-q><--color=it's no\n>"; got != want {
				t.Errorf("the command had %q, want %q", got, want)
			}
			// The queue's own call holds the lock, so the recorder's start is the one of a run with no lock to hold.
			if n := len(r.inv); n != 1 || r.inv[0].Group != base.GroupShared || r.inv[0].Outlast || !slices.Contains(r.inv[0].Unset, record.SuiteProbeEnv) {
				t.Errorf("the command's start: %+v", r.inv)
			}
			r.hold()()
		})
	}
}

// A call that takes the lock itself marks the command and holds the lock until it has ended; with no probe declared
// the command starts as it always did.
func TestSuiteSeamRecordStart(t *testing.T) {
	r := newSeamRec(t)
	run, pid := r.w.Run, ""
	r.w.Run = func(c base.Cmd) base.Out {
		if strings.HasSuffix(c.Argv[0], "/pytest") {
			pid = r.read(r.state + "/lock/pid")
		}
		return run(c)
	}
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 0 || pid == "" || r.read(r.out) != r.tree+"\n1|\n<>" {
		t.Fatalf("admitted: %+v, lock %q, ran %q\n%s", res, pid, r.read(r.out), said)
	}
	r.hold()() // it is free again
	r.c.SetEnv(record.SuiteProbeEnv, "")
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 0 || pid != "" || !strings.HasSuffix(r.read(r.out), "\n|\n<>") || r.read(r.asked) != "asked\n" {
		t.Fatalf("no probe: %+v, lock %q, ran %q\n%s", res, pid, r.read(r.out), said)
	}
	if len(r.inv) != 2 {
		t.Fatalf("%d starts", len(r.inv))
	}
	marked := func(c base.Cmd) []bool {
		return []bool{slices.Contains(c.Env, record.SuiteAdmittedEnv+"=1"), slices.Contains(c.Unset, record.SuiteProbeEnv), c.Outlast, c.Group == base.GroupSharedINT}
	}
	if got := marked(r.inv[0]); slices.Contains(got, false) {
		t.Errorf("with the lock: %v", got)
	}
	if got := marked(r.inv[1]); slices.Contains(got, true) || r.inv[1].Group != base.GroupShared {
		t.Errorf("with no probe: %v, group %d", got, r.inv[1].Group)
	}
}

// seamUnread is a disk on which nobody can tell where the program is installed.
type seamUnread struct{ base.FS }

func (f seamUnread) Stat(path string) (base.Info, error) {
	if strings.Contains(path, "/skills/ai-dlc") {
		return base.Info{}, errors.New("no look here")
	}
	return f.FS.Stat(path)
}

// What cannot be asked is exit 2 and offers no command, which would fail in the same way; a held lock offers it.
func TestSuiteSeamRecordCannot(t *testing.T) {
	r := newSeamRec(t)
	unlock := r.hold()
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 1 || !strings.Contains(said, "lock is not free") || !strings.Contains(said, "\n"+record.EngineDir(r.w)+"/go/ai-dlc "+SessionAdmitVerb+" --sprint 7 -- ") {
		t.Errorf("a held lock: %+v\n%s", res, said)
	}
	unlock()
	r.probe(1)
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 2 || !strings.Contains(said, "PROBE-ERROR rc=1") || strings.Contains(said, SessionAdmitVerb) {
		t.Errorf("a probe error: %+v\n%s", res, said)
	}
	// Where the program's own place cannot be read, no command is printed either, and the failed read is named.
	r.probe(3)
	r.w.FS = seamUnread{r.w.FS}
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 2 || !strings.Contains(said, "the admission probe refuses") || !strings.Contains(said, "no look here") || strings.Contains(said, SessionAdmitVerb) {
		t.Errorf("a place that cannot be read: %+v\n%s", res, said)
	}
	if r.record() != "" || len(r.inv) != 0 || sessionTestDirs(t, r.tmp) != "" {
		t.Errorf("record %q, %d starts, left %q", r.record(), len(r.inv), sessionTestDirs(t, r.tmp))
	}
}

// Under the lock the place of the run is asked again, and the second answer is the one that runs.
func TestSuiteSeamRecordAsksAgain(t *testing.T) {
	r := newSeamRec(t)
	link := filepath.Join(r.tmp, "by-link")
	if err := os.Symlink(r.tree, link); err != nil {
		t.Fatal(err)
	}
	run, tree, sha := r.w.Run, link, r.sha
	r.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) == 3 && strings.HasPrefix(c.Argv[2], "echo asked") { // the probe: the manifest changes meanwhile
			r.manifest(tree, sha)
		}
		return run(c)
	}
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 0 || len(r.inv) != 1 || r.inv[0].Dir != link || !strings.Contains(r.record(), ".dir: "+link+"\n") {
		t.Fatalf("another way to the worktree: %+v, %+v, record %q\n%s", res, r.inv, r.record(), said)
	}
	before, left := r.record(), sessionTestDirs(t, r.tmp)
	sha = strings.Repeat("0", len(r.sha))
	if res, said := r.bare(r.shards, "--", "./pytest"); res.Exit != 1 || !strings.HasPrefix(said, "REFUSED: ") || len(r.inv) != 1 || r.record() != before {
		t.Errorf("another sha: %+v, %d starts\n%s", res, len(r.inv), said)
	}
	if got := sessionTestDirs(t, r.tmp); got != left {
		t.Errorf("a refusal under the lock left %q, had %q", got, left)
	}
	r.hold()()
}
