package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A push of the update's own program that was stopped comes first: the apply writes nothing, and names what ends the push.
func TestPullApplyAfterAStoppedPush(t *testing.T) {
	basetest.Beside(t)
	t.Run("before its files are written", func(t *testing.T) {
		pullApplyAfterStop(t, func(x *selfupPushWorld) { x.stopped(func() {}) })
	})
	// A quit key or a hangup ends the push here with no record of how it went.
	t.Run("while git sends the commit", func(t *testing.T) {
		pullApplyAfterStop(t, func(x *selfupPushWorld) {
			whole, sent := x.w, false
			x.w.Run = func(c base.Cmd) base.Out {
				if c.Argv[0] == "git" && c.Argv[1] == "push" {
					sent = true
					panic(selfupKilled{})
				}
				return whole.Run(c)
			}
			func() {
				defer func() {
					if e := recover(); e != nil && e != any(selfupKilled{}) {
						panic(e)
					}
				}()
				x.push()
			}()
			if x.w = whole; !sent {
				t.Fatal("git never came to send it")
			}
			if on := x.git("rev-parse", "--abbrev-ref", "HEAD"); !strings.HasPrefix(on, "ai-dlc-update/self-update-") || x.git("status", "--porcelain", "-uno") != "" {
				t.Fatalf("the project is on %s\n%s", on, x.git("status", "--porcelain"))
			}
			must(t, os.RemoveAll(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName)))
		})
	})
}

func pullApplyAfterStop(t *testing.T, stop func(*selfupPushWorld)) {
	x := selfupPushWorldMake(t)
	_, err := CloneFetch(x.w, CloneSpec{Project: x.w.Root, Upstream: x.dist.w.Root})
	must(t, err)
	x.ready()
	stop(x)
	state := func() string {
		files, err := filepath.Glob(filepath.Join(x.w.Root, ".git/ai-dlc-pull/*"))
		must(t, err)
		return strings.Join(files, "\n") + x.git("status", "--porcelain", "-uall") + x.git("diff", "HEAD") + x.git("for-each-ref") + x.read(".git/HEAD")
	}
	apply := func(name string, exit int, says ...string) {
		t.Helper()
		was, out, errOut := state(), len(x.c.Stdout()), len(x.c.Stderr())
		r := pullApply(x.w, []string{x.v[0], x.v[1]}, SelfupArtifacts)
		said := x.c.Stdout()[out:] + x.c.Stderr()[errOut:]
		if r.Exit != exit || state() != was {
			t.Errorf("%s: %+v\n%s\nwas %s\nnow %s", name, r, said, was, state())
		}
		for _, s := range says {
			if !strings.Contains(said, s) {
				t.Errorf("%s: %q is not in\n%s", name, s, said)
			}
		}
	}
	from := len(x.c.Stderr())
	apply("stopped", 1, "REFUSED apply-self-update-unfinished rc=1")
	for _, fault := range (typedProject{t: t, w: x.w}).typed(x.c.Stderr()[from:],
		[]string{SelfupPushVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root, "origin"}, []string{PullApplyVerb, x.v[0], x.v[1]}) {
		t.Error(fault)
	}
	x.put(".git/ai-dlc-pull/"+selfupNoteName, "not a note\n")
	apply("a note that cannot be read", 2, "REFUSED apply self-update-push rc=2")
}

// pullKillFS stands for a run that ends at the write of the file at.
type pullKillFS struct {
	base.FS
	at     string
	killed func()
}

func (f pullKillFS) WriteFile(at string, data []byte, mode uint32) error {
	if strings.HasSuffix(at, f.at) {
		f.killed()
		return errors.New("killed")
	}
	return f.FS.WriteFile(at, data, mode)
}

// againLay is a project with its schema and a file of its own.
func againLay(k *newerKit) {
	k.at(k.from, k.b) // it empties .claude first
	put(k.t, k.w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
	put(k.t, k.w.Root, "clean.txt", "0\n")
	k.commit()
}

var (
	againBegun = settled(func(k *newerKit) (remote, said string) { againLay(k); return "", "" })
	// againKept has the update applied, too. It says what the apply said.
	againKept = settled(func(k *newerKit) (remote, said string) {
		againLay(k)
		return "", k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	})
)

// An apply that is run again: what the project changed in between is its own as long as the pull has written nothing, and is named from
// then on; and no file of the release is taken for the project's.
func TestPullApplyAgain(t *testing.T) {
	const drifted = ".claude/skills/ai-dlc/steps/both.md" // edited here and not registered, an apply stops at it before it writes
	const tree = applyGoTreeRel + "/a.go"
	plain := ".claude/skills/ai-dlc/steps/" + "plain.md"
	steps := func(t *testing.T, k pullKit) (_ pullKit, apply func(exit int) string, writes func() []string) {
		apply = func(exit int) string {
			t.Helper()
			r, out, errOut := k.run(func(w base.World) base.Result {
				return pullApply(w, []string{k.r.Base, k.r.Theirs}, SelfupArtifacts)
			})
			if r.Exit != exit {
				t.Fatalf("%+v\n%s%s", r, out, errOut)
			}
			return out
		}
		writes = func() (paths []string) {
			t.Helper()
			wrote, err := pullWritesParse([]byte(k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes"))))
			if err != nil || wrote.Theirs != k.r.Theirs {
				t.Fatalf("%+v %v", wrote, err)
			}
			for _, r := range wrote.Rows {
				paths = append(paths, r.Path)
			}
			return paths
		}
		return k, apply, writes
	}
	begun := func(t *testing.T) (pullKit, func(int) string, func() []string) {
		basetest.Beside(t)
		k, _, _ := againBegun.kit(t)
		return steps(t, k.pullKit)
	}
	applied := func(t *testing.T) (pullKit, func(int) string, func() []string) {
		basetest.Beside(t)
		k, _, said := againKept.kit(t)
		if strings.Contains(said, pullUnrecordedNote) {
			t.Error("the first apply:", said)
		}
		return steps(t, k.pullKit)
	}
	edit := func(k pullKit) {
		put(t, k.w.Root, "clean.txt", "later\n")
		put(t, k.w.Root, "new.txt", "later\n")
	}

	t.Run("after an apply that a HARD row stopped", func(t *testing.T) {
		k, apply, writes := begun(t)
		put(t, k.w.Root, drifted, "a mine\nb\nc\nd\ne\nf\ng\n")
		apply(1)
		edit(k)
		git(t, k.w, k.w.Root, "checkout", "-q", "--", drifted)
		apply(0)
		if got := writes(); slices.Contains(got, "clean.txt") || slices.Contains(got, "new.txt") || !slices.Contains(got, plain) {
			t.Errorf("the writes are %q", got)
		}
	})

	for _, from := range []string{"the update branch", "main"} {
		t.Run("killed, from "+from, func(t *testing.T) {
			k, apply, writes := begun(t)
			// The kill comes at the write of plain.md: no way out runs, so the record stays as it was at that moment.
			was, record := k.w.FS, "none"
			k.w.FS = pullKillFS{was, "steps/plain.md", func() { record = k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")) }}
			apply(2)
			k.w.FS = was
			put(t, k.gitDir, "ai-dlc-pull/pull-writes", record)
			edit(k)
			if from == "main" {
				git(t, k.w, k.w.Root, "checkout", "-q", "main")
				if out := apply(1); strings.Count(out, "NOTE pull-writes-moved ") != 1 || !strings.Contains(out, "NOTE pull-writes-moved clean.txt ") {
					t.Error(out)
				}
				return
			}
			if out := apply(0); strings.Count(out, "NOTE pull-writes-absorbed ") != 2 || !strings.Contains(out, "absorbed clean.txt ") || !strings.Contains(out, "absorbed new.txt ") {
				t.Error(out)
			}
			if got := writes(); !slices.Contains(got, plain) {
				t.Errorf("the writes are %q", got)
			}
		})
	}

	t.Run("begun with no record at all", func(t *testing.T) {
		k, apply, writes := applied(t)
		for _, name := range []string{"dirty-snapshot", "pull-writes"} {
			must(t, os.Remove(filepath.Join(k.gitDir, "ai-dlc-pull", name)))
		}
		if out := apply(0); strings.Count(out, pullUnrecordedNote) != 1 {
			t.Error(out)
		}
		if got := writes(); !slices.Contains(got, plain) || !slices.Contains(got, tree) {
			t.Errorf("the writes are %q", got)
		}
	})

	for _, from := range []string{"the update branch", "main"} {
		t.Run("begun, the record of the writes gone, from "+from, func(t *testing.T) {
			k, apply, _ := applied(t)
			must(t, os.Remove(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")))
			if from == "main" {
				git(t, k.w, k.w.Root, "checkout", "-q", "main")
			}
			if out := apply(0); strings.Count(out, pullUnrecordedNote) != 1 {
				t.Error(out)
			}
		})
	}

	t.Run("given up, and applied again off the branch", func(t *testing.T) {
		k, apply, writes := applied(t)
		git(t, k.w, k.w.Root, "checkout", "-q", "--", ".")
		git(t, k.w, k.w.Root, "clean", "-qfd")
		must(t, os.RemoveAll(filepath.Join(k.w.Root, KeyApplyingRel)))
		git(t, k.w, k.w.Root, "checkout", "-q", "main")
		if out := apply(0); strings.Count(out, "NOTE pull-writes-") != 1 || !strings.Contains(out, "NOTE pull-writes-put-back ") || !strings.Contains(out, plain) {
			t.Error(out)
		}
		if got := writes(); !slices.Contains(got, plain) {
			t.Errorf("the writes are %q", got)
		}
	})

	t.Run("a new release file taken away, and applied again", func(t *testing.T) {
		k, apply, _ := applied(t)
		made := strings.Split(git(t, k.w, k.w.Root, "ls-files", "-o", "--exclude-standard", "--", pullScripts, ".claude/skills"), "\n")[0]
		must(t, os.Remove(filepath.Join(k.w.Root, made)))
		if out := apply(0); strings.Count(out, "NOTE pull-writes-put-back git shows no change any more in 1 file(s) ") != 1 || !strings.Contains(out, "anew: "+made+" (full list: ") {
			t.Errorf("%q: %s", made, out)
		}
	})

	t.Run("a finish after the delivery", func(t *testing.T) {
		k, _, _ := applied(t)
		records := func() string {
			return k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")) + k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes.delivered"))
		}
		put(t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", k.r.Theirs+"\n")
		mark := k.read(filepath.Join(k.w.Root, KeyApplyingRel))
		must(t, os.RemoveAll(filepath.Join(k.w.Root, KeyApplyingRel)))
		edit(k)
		was := records()
		finish := func(w base.World) base.Result { return pullFinish(w, []string{k.r.Base, k.r.Theirs}, SelfupArtifacts) }
		if _, out, _ := k.run(finish); records() != was || strings.Contains(out, "pull-writes-absorbed") {
			t.Errorf("%s\n%s", records(), out)
		}
		// An update that is still in flight goes on.
		put(t, k.w.Root, KeyApplyingRel, mark)
		if _, out, _ := k.run(finish); records() == was || !strings.Contains(out, "pull-writes-absorbed clean.txt ") {
			t.Errorf("%s\n%s", records(), out)
		}
	})

	t.Run("how a pull is ended", func(t *testing.T) {
		k, _, _ := applied(t)
		p, _, err := pullProject(k.w)
		must(t, err)
		finish, deliver := applyRun(PullFinishVerb, k.r.Base, k.r.Theirs)+applyCarriedHint, applyRun(PullDeliverVerb, k.r.Base, k.r.Theirs)
		if got := pullFinishThat(p, k.r.Theirs); got != finish+", then "+deliver {
			t.Error("applied:", got)
		}
		pullStamp(t, k.w.Root, "commit: "+k.r.Theirs)
		if got := pullFinishThat(p, k.r.Theirs); got != finish+", then "+deliver {
			t.Error("the mark stands:", got)
		}
		must(t, os.RemoveAll(filepath.Join(k.w.Root, KeyApplyingRel)))
		if got := pullFinishThat(p, k.r.Theirs); got != deliver {
			t.Error("finished:", got)
		}
		git(t, k.w, k.w.Root, "checkout", "-q", "main")
		if got := pullFinishThat(p, k.r.Theirs); got != "on the ai-dlc-update/* branch it was made on: "+deliver {
			t.Error("off its branch:", got)
		}
	})

	// The next release changes no core file, so the mark of the first counts as its own.
	t.Run("the next release while the first is not delivered, off its branch", func(t *testing.T) {
		basetest.Beside(t)
		own := newPullKit(t) // it writes a release, and the kept projects have theirs in common
		own.lay(t, own.from)
		put(t, own.w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
		put(t, own.w.Root, "clean.txt", "0\n")
		git(t, own.w, own.w.Root, "add", "-A")
		git(t, own.w, own.w.Root, "commit", "-qm", "project")
		k, apply, _ := steps(t, own)
		edit(k)
		apply(0)
		record := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes"))
		dist := k.r.Dist.dir
		put(t, dist, "VERSION", "9.9.9\n")
		git(t, k.w, dist, "commit", "-qam", "version only")
		_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
		must(t, err)
		git(t, k.w, k.w.Root, "checkout", "-q", "main")
		next := git(t, k.w, dist, "rev-parse", "HEAD")
		for _, snapshot := range []string{"there", "gone"} {
			if snapshot == "gone" {
				must(t, os.Remove(filepath.Join(k.gitDir, "ai-dlc-pull/dirty-snapshot")))
			}
			r, out, errOut := k.run(func(w base.World) base.Result { return pullApply(w, []string{k.r.Base, next}, SelfupArtifacts) })
			if r.Values["refused"] != "apply-pull-unfinished" || !strings.Contains(out, "NOTE pull-writes-unfinished "+plain+" ") || k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")) != record {
				t.Errorf("the snapshot is %s: %+v\n%s%s", snapshot, r, out, errOut)
			}
		}
	})

	t.Run("an edited Go file put back", func(t *testing.T) {
		k, apply, writes := begun(t)
		put(t, k.w.Root, tree, "package a // mine\n")
		apply(1)
		git(t, k.w, k.w.Root, "checkout", "--", tree)
		apply(0)
		if got := writes(); !slices.Contains(got, tree) {
			t.Errorf("the writes are %q", got)
		}
	})

	t.Run("edits stashed over an apply", func(t *testing.T) {
		k, apply, writes := begun(t)
		edit(k)
		apply(0)
		git(t, k.w, k.w.Root, "stash", "push", "-q", "-u", "--", "clean.txt", "new.txt")
		apply(0)
		git(t, k.w, k.w.Root, "stash", "pop", "-q")
		if r, out, errOut := k.run(func(w base.World) base.Result { return pullFinish(w, []string{k.r.Base, k.r.Theirs}, SelfupArtifacts) }); r.Exit == 2 {
			t.Fatal(out + errOut)
		}
		if got := writes(); slices.Contains(got, "clean.txt") || slices.Contains(got, "new.txt") {
			t.Errorf("the writes are %q", got)
		}
	})

	for name, step := range map[string]func(base.World, string, string) base.Result{
		"finish": func(w base.World, from, theirs string) base.Result {
			return pullFinish(w, []string{from, theirs}, SelfupArtifacts)
		},
		"merge": func(w base.World, from, theirs string) base.Result {
			return pullMergeStep(w, []string{from, theirs, applyMergeAt}, SelfupArtifacts)
		},
	} {
		t.Run("a "+name+" after an apply that a HARD row stopped", func(t *testing.T) {
			k, apply, writes := begun(t)
			text, err := applyMarkerPrint(applyMarker{Base: k.r.Base, Theirs: k.r.Base})
			must(t, err)
			put(t, k.w.Root, KeyApplyingRel, string(text))
			put(t, k.w.Root, applyMergeAt, "no heading\n")
			put(t, k.w.Root, drifted, "a mine\nb\nc\nd\ne\nf\ng\n")
			apply(1)
			edit(k)
			k.run(func(w base.World) base.Result { return step(w, k.r.Base, k.r.Theirs) })
			if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")); got != "" {
				t.Errorf("the step recorded %q", got)
			}
			// The release delivered before this one: its record is not this step's to write.
			delivered := string(pullWritesFormat(pullWrites{Theirs: k.r.Base}))
			put(t, k.gitDir, "ai-dlc-pull/pull-writes", delivered)
			put(t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", k.r.Base+"\n")
			for _, mark := range []string{string(text), ""} {
				if mark == "" {
					must(t, os.RemoveAll(filepath.Join(k.w.Root, KeyApplyingRel)))
				}
				k.run(func(w base.World) base.Result { return step(w, k.r.Base, k.r.Base) })
				if r, out, _ := k.run(func(w base.World) base.Result { return pullRecord(w, []string{k.r.Base, k.r.Base}, SelfupArtifacts) }); r.Exit != 1 {
					t.Errorf("mark %q: record: %+v %s", mark, r, out)
				}
				if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")); got != delivered || k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes.delivered")) == "" {
					t.Errorf("mark %q: the step changed the delivered release's record: %q", mark, got)
				}
			}
			git(t, k.w, k.w.Root, "checkout", "-q", "--", drifted)
			apply(0)
			if got := writes(); slices.Contains(got, "clean.txt") || slices.Contains(got, "new.txt") {
				t.Errorf("the writes are %q", got)
			}
			// Now this release is not delivered: a step named for the other one, whose mark stands, leaves its record.
			put(t, k.w.Root, KeyApplyingRel, string(text))
			mine := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes"))
			k.run(func(w base.World) base.Result { return step(w, k.r.Base, k.r.Base) })
			if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")); got != mine {
				t.Errorf("the step changed the record of the release that is not delivered: %q", got)
			}
			must(t, os.RemoveAll(filepath.Join(k.w.Root, KeyApplyingRel)))
			if r, _, _ := k.run(func(w base.World) base.Result { return pullRecord(w, []string{k.r.Base, k.r.Base}, SelfupArtifacts) }); r.Values["refused"] != "record-no-record" {
				t.Errorf("record: %+v", r)
			}
			if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")); got != mine {
				t.Errorf("record changed it: %q", got)
			}
		})
	}

	t.Run("a merge after the finish of a pull that an earlier engine began without a snapshot", func(t *testing.T) {
		k, _, writes := begun(t)
		put(t, k.w.Root, applyMergeAt, "no heading\n")
		edit(k)
		for name, beside := range map[string][2]string{
			"not delivered": {},
			"delivered":     {"pull-writes.delivered", k.r.Theirs + "\n"},
			"not delivered, beside the snapshot of another release": {"dirty-snapshot", string(pullSnapshotFormat(pullSnapshot{Theirs: k.r.Base, Run: "run-1-1"}))},
		} {
			must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			put(t, k.gitDir, "ai-dlc-pull/pull-writes", string(pullWritesFormat(pullWrites{Theirs: k.r.Theirs})))
			if beside[0] != "" {
				put(t, k.gitDir, "ai-dlc-pull/"+beside[0], beside[1])
			}
			k.run(func(w base.World) base.Result {
				return pullMergeStep(w, []string{k.r.Base, k.r.Theirs, applyMergeAt}, SelfupArtifacts)
			})
			if got := writes(); !slices.Contains(got, "clean.txt") {
				t.Errorf("%s: the writes are %q", name, got)
			}
		}
	})

	t.Run("a finish of a pull that an earlier engine began without a snapshot", func(t *testing.T) {
		k, _, writes := begun(t)
		text, err := applyMarkerPrint(applyMarker{Base: k.r.Base, Theirs: k.r.Theirs})
		must(t, err)
		put(t, k.w.Root, KeyApplyingRel, string(text))
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		edit(k)
		k.run(func(w base.World) base.Result { return pullFinish(w, []string{k.r.Base, k.r.Theirs}, SelfupArtifacts) })
		if got := writes(); !slices.Contains(got, "clean.txt") {
			t.Errorf("the writes are %q", got)
		}
	})

	t.Run("the mark of a finished release", func(t *testing.T) {
		k, apply, writes := begun(t)
		edit(k)
		text, err := applyMarkerPrint(applyMarker{Base: k.r.Base, Theirs: k.r.Base})
		must(t, err)
		put(t, k.w.Root, KeyApplyingRel, string(text))
		apply(0)
		if got := writes(); slices.Contains(got, "clean.txt") || slices.Contains(got, "new.txt") {
			t.Errorf("the writes are %q", got)
		}
	})
}
