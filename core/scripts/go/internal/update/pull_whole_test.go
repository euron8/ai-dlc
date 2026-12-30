package update

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullWholeWorld is a project with an update applied and finished, whose records are there.
type pullWholeWorld struct {
	*newerKit
	pair    []string
	remote  string
	deliver []string
}

const (
	wholePlain = ".claude/skills/ai-dlc/steps/plain.md"
	wholeNew   = ".claude/skills/ai-dlc/steps/new.md"
	wholeBoth  = ".claude/skills/ai-dlc/steps/both.md"
	wholeHook  = ".claude/hooks/ai-dlc-h.sh"
)

// pullWholeBegin is the project before the update.
func pullWholeBegin(t *testing.T) *pullWholeWorld {
	basetest.Beside(t)
	k := &pullWholeWorld{newerKit: newNewerKit(t)}
	k.at(k.from, k.b)
	k.remote, k.pair = k.github(), []string{k.b, k.th}
	k.deliver = append([]string{PullDeliverVerb}, k.pair...)
	return k
}

func pullWholeMake(t *testing.T) *pullWholeWorld {
	basetest.Beside(t)
	kit, remote := newFinishedKit(t)
	pair := []string{kit.b, kit.th}
	return &pullWholeWorld{newerKit: kit, pair: pair, remote: remote, deliver: append([]string{PullDeliverVerb}, pair...)}
}

// wholeDelivered is the finished project after its delivery, in which nothing is called unverified, and its remote.
var wholeDelivered = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	pair := []string{k.b, k.th}
	d := &pullWholeWorld{newerKit: k, pair: pair, remote: k.github(), deliver: append([]string{PullDeliverVerb}, pair...)}
	d.does(PullApplyVerb, 0)
	d.does(PullFinishVerb, 0)
	if text := d.delivered(d.deliver); strings.Contains(text, "deliver-files-unverified") {
		k.t.Error(text)
	}
	return d.remote, ""
})

func pullWholeAfter(t *testing.T) *pullWholeWorld {
	basetest.Beside(t)
	kit, remote, _ := wholeDelivered.kit(t)
	pair := []string{kit.b, kit.th}
	return &pullWholeWorld{newerKit: kit, pair: pair, remote: remote, deliver: append([]string{PullDeliverVerb}, pair...)}
}

func (k *pullWholeWorld) does(verb string, exit int, more ...string) string {
	k.t.Helper()
	return k.types(verb, append(append([]string{verb}, k.pair...), more...), exit)
}

func (k *pullWholeWorld) g(args ...string) string { return git(k.t, k.w, k.w.Root, args...) }

// refused runs the delivery, which writes nothing and pushes nothing.
func (k *pullWholeWorld) refused(what string) string {
	k.t.Helper()
	state := func() string {
		return k.g("rev-parse", "HEAD") + k.g("status", "--porcelain", "-uall") + git(k.t, k.w, k.remote, "for-each-ref")
	}
	was := state()
	text := k.types("the delivery", k.deliver, 1)
	if !strings.Contains(text, "REFUSED "+what+" rc=1") || state() != was {
		k.t.Fatalf("want %s and nothing written: %s", what, text)
	}
	return text
}

// delivered runs the delivery: the release's text of each changed file is in the pushed commit.
func (k *pullWholeWorld) delivered(command []string) string {
	k.t.Helper()
	text := k.types("the delivery", command, 0)
	if strings.Contains(text, "deliver-not-whole") || k.g("show", "HEAD:"+wholePlain) != "plain 2" || !strings.HasPrefix(k.g("show", "HEAD:"+wholeNew), "new") {
		k.t.Errorf("the commit does not hold the update: %s", text)
	}
	if !strings.Contains(git(k.t, k.w, k.remote, "for-each-ref"), k.g("rev-parse", "HEAD")) {
		k.t.Error("it is not pushed")
	}
	return text
}

// With records too a delivery looks whether the update is still there: a finish that said no, a `pull record` or an abort can come
// between. Each road of the loss is refused, and the printed way ends in a whole delivery.
func TestDeliverLooksAgain(t *testing.T) {
	lose := func(k *pullWholeWorld) {
		put(k.t, k.w.Root, wholePlain, "plain 1\n")
		must(k.t, os.Remove(filepath.Join(k.w.Root, wholeNew)))
		must(k.t, os.Remove(filepath.Join(k.w.Root, wholeHook))) // of both releases
	}
	mended := func(k *pullWholeWorld, lost ...string) {
		k.t.Helper()
		text := k.refused("deliver-not-whole")
		for _, path := range lost {
			row := regexp.MustCompile("(?m)^NOTE deliver-not-whole " + regexp.QuoteMeta(path) + " .*`(mkdir -p [^`]*)`").FindStringSubmatch(text)
			if row == nil {
				k.t.Fatalf("%s is not named with its way: %s", path, text)
			}
			k.line("not whole", text, row[1], path)
		}
		if n := strings.Count(text, "NOTE deliver-not-whole "); n != len(lost) {
			k.t.Errorf("%d files are named: %s", n, text)
		}
		again := k.printed("not whole", text, k.deliver)[0]
		if r, out, errOut := k.try(again); r == 1 { // the records are of the files as they were lost
			again = append(append([]string{PullRecordVerb}, k.pair...), "--")
			for _, path := range lost {
				if strings.Contains(out+errOut, "pull-writes-moved "+path+" ") {
					again = append(again, path)
				}
			}
			k.types("the record", k.printed("moved", out+errOut, k.deliver, again, k.deliver, []string{typedBare, PullApplyVerb}, []string{typedBare, PullFinishVerb}, []string{typedBare, PullMergeVerb}, []string{typedBare, PullRecordVerb})[1], 0)
		}
		k.delivered(k.deliver)
	}
	t.Run("files put back, after a record", func(t *testing.T) {
		k := pullWholeMake(t)
		lose(k)
		k.does(PullRecordVerb, 0, "--", wholePlain, wholeNew, wholeHook)
		mended(k, wholePlain, wholeNew, wholeHook)
	})
	t.Run("files put back, after a finish that said no", func(t *testing.T) {
		k := pullWholeMake(t)
		lose(k)
		k.does(PullFinishVerb, 1)
		mended(k, wholePlain, wholeNew, wholeHook)
	})
	for _, between := range []string{PullRecordVerb, PullFinishVerb} {
		t.Run("the whole update taken back, after "+between, func(t *testing.T) {
			k := pullWholeMake(t)
			at := k.g("rev-parse", "HEAD")
			k.g("add", "-A")
			k.g("commit", "-qm", "the first commit of a series, with the update in it")
			k.g("reset", "-q", "--hard", at) // as an abort of the series does
			if between == PullRecordVerb {
				k.does(between, 0, "--", wholePlain, wholeNew, wholeBoth, pullScripts+"one.sh", applyGoTreeRel+"/a.go")
			} else {
				k.try(append([]string{between}, k.pair...))
			}
			text := k.refused("deliver-taken-back")
			for _, c := range k.printed("taken back", text, append([]string{PullApplyVerb}, k.pair...), append([]string{PullFinishVerb}, k.pair...), append([]string{PullDeliverVerb}, k.pair...))[:2] {
				k.types("the way on", c, 0)
			}
			k.delivered(k.deliver)
		})
	}
	t.Run("the stamp alone put back", func(t *testing.T) {
		k := pullWholeMake(t)
		k.g("checkout", "HEAD", "--", StampRel)
		text := k.refused("deliver-taken-back")
		for _, c := range k.printed("taken back", text, append([]string{PullApplyVerb}, k.pair...), append([]string{PullFinishVerb}, k.pair...), append([]string{PullDeliverVerb}, k.pair...))[:2] {
			k.types("the way on", c, 0)
		}
		k.delivered(k.deliver)
		if !strings.Contains(k.g("show", "HEAD:"+StampRel), k.th[:7]) {
			t.Error("the commit has the old stamp")
		}
	})
	t.Run("no commit that its base does not hold", func(t *testing.T) {
		k := pullWholeAfter(t)
		branch := k.g("branch", "--show-current")
		k.g("checkout", "-q", "main")
		k.g("merge", "-q", "--ff-only", branch)
		k.g("checkout", "-q", "-b", branch+"-2")
		k.refused("deliver-no-commit")
	})
}

// A delivery that is right goes out by every road, and nothing of it is called lost.
func TestDeliverIsNotHeld(t *testing.T) {
	for _, row := range []struct {
		name string
		from func(t *testing.T) *pullWholeWorld
		do   func(k *pullWholeWorld)
	}{
		{"after a second finish", pullWholeMake, func(k *pullWholeWorld) { k.try(append([]string{PullFinishVerb}, k.pair...)) }},
		{"after a record of the project's own text in a core file", pullWholeMake, func(k *pullWholeWorld) {
			put(k.t, k.w.Root, wholeBoth, "mine\nb\nc\nd\ne\nf\ng 2\n")
			k.does(PullRecordVerb, 0, "--", wholeBoth)
		}},
		{"a second time", pullWholeAfter, func(k *pullWholeWorld) {}},
		{"a second update, on the first one delivered and not merged", pullWholeAfter, func(k *pullWholeWorld) {
			k.pair = []string{k.th, k.drops}
			k.does(PullApplyVerb, 0)
			k.does(PullFinishVerb, 0)
			k.deliver = append([]string{PullDeliverVerb}, k.pair...)
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			k := row.from(t)
			row.do(k)
			if text := k.delivered(k.deliver); strings.Contains(text, "deliver-files-unverified") {
				t.Error(text)
			}
		})
	}
	t.Run("after a second apply", func(t *testing.T) {
		k := pullWholeBegin(t)
		k.does(PullApplyVerb, 0)
		k.does(PullApplyVerb, 0)
		k.does(PullFinishVerb, 0)
		k.delivered(k.deliver)
	})
	t.Run("with --whole", func(t *testing.T) {
		k := pullWholeMake(t)
		put(t, k.w.Root, "own.md", "mine\n")
		k.delivered(append([]string{PullDeliverVerb, "--whole", "own.md"}, k.pair...))
		if k.g("show", "HEAD:own.md") != "mine" {
			t.Error("the file given whole is not in it")
		}
	})
	t.Run("a mode that was changed is told", func(t *testing.T) {
		k := pullWholeMake(t)
		must(t, os.Chmod(filepath.Join(k.w.Root, wholePlain), 0o755))
		k.does(PullRecordVerb, 0, "--", wholePlain)
		if text := k.delivered(k.deliver); strings.Count(text, "NOTE deliver-mode "+wholePlain+": ") != 1 {
			t.Error(text)
		}
	})
	for _, looks := range []string{"true", "false"} { // does git look at the disk's mode
		t.Run("a hook without the bit that the release gives it is told, core.fileMode "+looks, func(t *testing.T) {
			k := &pullWholeWorld{newerKit: newNewerKit(t)}
			dist := k.r.Dist.dir
			must(t, os.Chmod(filepath.Join(dist, "core/hooks/ai-dlc-h.sh"), 0o755))
			git(t, k.w, dist, "commit", "-qam", "a hook that runs")
			k.b, k.th = k.th, git(t, k.w, dist, "rev-parse", "HEAD")
			_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
			must(t, err)
			k.at(k.now, k.b)
			k.remote, k.pair = k.github(), []string{k.b, k.th}
			k.deliver = append([]string{PullDeliverVerb}, k.pair...)
			k.g("config", "core.fileMode", looks)
			k.does(PullApplyVerb, 0)
			k.does(PullFinishVerb, 0)
			must(t, os.Chmod(filepath.Join(k.w.Root, wholeHook), 0o644))
			text := k.delivered(k.deliver)
			if strings.Count(text, "NOTE deliver-mode "+wholeHook+": its mode is not the release's") != 1 {
				t.Error(text)
			}
			again := k.printed("the note", text, k.deliver)[0]
			k.line("the note", text, "chmod +x "+wholeHook+" && git update-index --chmod=+x -- "+wholeHook, wholeHook, "index:"+wholeHook)
			if k.delivered(again); !strings.HasPrefix(k.g("ls-tree", "HEAD", "--", wholeHook), "100755 ") {
				t.Error("the commit has it without the bit")
			}
		})
	}
	t.Run("a file that the project gave up before", func(t *testing.T) {
		k := pullWholeBegin(t)
		must(t, os.Remove(k.one))
		k.commit()
		k.does(PullApplyVerb, 0)
		k.does(PullFinishVerb, 0)
		k.delivered(k.deliver)
	})
	t.Run("a file that the release takes away and the project keeps", func(t *testing.T) {
		k := &pullWholeWorld{newerKit: newNewerKit(t)}
		k.at(k.now, k.th)
		put(t, k.w.Root, pullScripts+"one.sh", "one mine\n")
		k.commit()
		k.remote, k.pair = k.github(), []string{k.th, k.drops}
		k.deliver = append([]string{PullDeliverVerb}, k.pair...)
		k.does(PullApplyVerb, 0)
		k.does(PullFinishVerb, 0)
		k.delivered(k.deliver)
		if k.read(k.one) != "one mine\n" {
			t.Error("the kept file changed")
		}
	})

	t.Run("a release whose list of core files cannot be read is not told whole", func(t *testing.T) {
		g := newPullDeliverRig(t)
		g.run = func(x base.Cmd) (base.Out, bool) {
			return base.Out{Exit: 128}, slices.Contains(x.Argv, "ls-tree") && slices.Contains(x.Argv, g.ships)
		}
		g.refuses("unread", 2, "REFUSED deliver-not-whole rc=2")
	})
	t.Run("with another base than the project came from", func(t *testing.T) {
		k := pullWholeMake(t)
		text := k.delivered([]string{PullDeliverVerb, k.side, k.th})
		if strings.Count(text, "NOTE deliver-files-unverified the project was at "+k.b+" before this update, and this command names "+k.side) != 1 {
			t.Error(text)
		}
	})
}

// try runs a command that may be refused.
func (k *pullWholeWorld) try(command []string) (exit int, out, errOut string) {
	k.t.Helper()
	r, out, errOut := k.run(k.verb(command))
	return r.Exit, out, errOut
}
