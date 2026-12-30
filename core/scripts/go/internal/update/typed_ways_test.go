package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/state"
)

const (
	typedSections = "core/skills/ai-dlc/steps/a.md"
	typedOverride = applyOverridesRel + "it's o.md"
)

// typedRelease commits a base release and theirs, each with these files beside the kit's own, and makes them the kit's pair. files is
// the base release's. A file with no text in theirs is one that theirs deletes.
func (k *newerKit) typedRelease(from, theirs classifyFiles) (files classifyFiles) {
	k.t.Helper()
	dist := k.r.Dist.dir
	files = classifyFiles{}
	for name, text := range k.now {
		files[name] = text
	}
	for i, side := range []classifyFiles{from, theirs} {
		for name, text := range side {
			if text == "" {
				must(k.t, os.Remove(filepath.Join(dist, name)))
				continue
			}
			put(k.t, dist, name, text)
			if strings.HasSuffix(name, "/"+base.FrameHookFile) {
				must(k.t, os.Chmod(filepath.Join(dist, name), 0o755))
			}
			if i == 0 {
				files[name] = text
			}
		}
		put(k.t, dist, "core/scripts/one.sh", files["core/scripts/one.sh"])
		git(k.t, k.w, dist, "add", "-A")
		git(k.t, k.w, dist, "commit", "-qm", "release")
		if i == 0 {
			k.b = git(k.t, k.w, dist, "rev-parse", "HEAD")
		}
	}
	k.th = git(k.t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(k.t, err)
	return files
}

// newOverrideKit is a project with one override of a section that theirs changes, or of one that points elsewhere.
func newOverrideKit(t *testing.T, shadows, body string) *newerKit {
	t.Helper()
	k := newNewerKit(t)
	k.overridden(shadows, body)
	return k
}

func (k *newerKit) overridden(shadows, body string) {
	k.t.Helper()
	const stub = "## Rule\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n"
	files := k.typedRelease(classifyFiles{typedSections: applyMergeCore[0], "core/skills/ai-dlc/s.md": stub},
		classifyFiles{typedSections: applyMergeCore[1], "core/skills/ai-dlc/s.md": stub + "more\n"})
	k.at(files, k.b)
	put(k.t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: k.b}, shadows)+body)
	k.commit()
}

func (k *newerKit) clone() string { return pullCloneOf(k.t, k) }

func (k *newerKit) short(id string) string {
	k.t.Helper()
	return git(k.t, k.w, k.clone(), "rev-parse", "--short", id)
}

// finished is the rows of the last finish, which one that goes through keeps and does not print.
func (k *newerKit) finished() string {
	k.t.Helper()
	runs, err := filepath.Glob(filepath.Join(k.w.Root, ".git/ai-dlc-pull/run-*/finish.out"))
	must(k.t, err)
	if len(runs) == 0 {
		k.t.Fatal("no finish has kept its rows")
	}
	return k.read(slices.Max(runs))
}

// stamps is a command of the override's stamp.
func (k *newerKit) stamps(theirs, how string, more ...string) []string {
	return append([]string{ApplyReadoptStampVerb, "--theirs", theirs, typedOverride, how}, more...)
}

// A detector asked in a project that has no clone of the releases names the command that makes one, and then answers.
func TestClassifyWithoutACloneIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	must(t, os.RemoveAll(pullCloneOf(t, k)))
	ask := []string{ClassifyVerb, "--only", "buckets", "--base", k.b, "--theirs", k.th}
	c := k.printed("no clone", k.types("no clone", ask, 2), []string{"pull resolve"})
	gates := []string{ApplyGatesVerb, "--base", k.b, "--theirs", k.th}
	k.printed("no clone for the gates", k.types("no clone for the gates", gates, 2), []string{"pull resolve"}, []string{"pull resolve"}, []string{typedBare, ApplyTokensVerb},
		[]string{typedBare, checks.HookregVerb}, []string{typedBare, state.SyncTaughtSchemaVerb}) // each gate opens its words with its own verb
	k.types("the clone is made", c[0], 0)
	if out := k.types("asked again", ask, 0); !strings.Contains(out, "DETECTOR\tbuckets\tran\t") {
		t.Error(out)
	}
	if out := k.types("the gates asked again", gates, 2); !strings.Contains(out, "POST-WRITE-GATES") {
		t.Error(out)
	}
}

// overriddenKept is a project whose override changes the section that theirs changes, not merged. It says the ids of its pair.
var overriddenKept = settled(func(k *newerKit) (remote, said string) {
	k.overridden(carriedShadows, carriedClean)
	return "", k.b + " " + k.th + " "
})

// The ways on for an override whose core section moved. Until one is followed the apply is refused; after it the apply goes through.
// Degree 4: no prepared copy has the state that a row begins from, and the row commits it; two rows begin from one kept copy.
func TestOverrideWaysAreFollowed(t *testing.T) {
	at := func(k *newerKit) string { return filepath.Join(k.w.Root, typedOverride) }
	apply := func(k *newerKit, name string, exit int) {
		k.t.Helper()
		k.types(name, []string{PullApplyVerb, k.b, k.th}, exit)
	}
	// row is the apply's row about the override, with its three commands.
	row := func(k *newerKit) [][]string {
		k.t.Helper()
		r, err := ClassifyOpen(k.w, k.clone(), k.b, k.th, k.w.Root)
		must(k.t, err)
		layers := ClassifyLayers(k.w, r)
		must(k.t, layers.Err())
		for _, x := range applyLayerRows(layers.Rows, applyForms{Base: k.b, Theirs: k.th}) {
			if x.Code == "override-readopt" {
				return k.printed("the row", x.Detail, []string{"pull merge", k.b, k.th, typedOverride}, k.stamps(k.th, "readopt"), k.stamps(k.th, "retire"))
			}
		}
		k.t.Fatalf("no row: %+v", layers.Rows)
		return nil
	}
	// held is the entries of the layers' blocking rows: an apply stops while there is one.
	held := func(k *newerKit) (entries []string) {
		k.t.Helper()
		r, err := ClassifyOpen(k.w, k.clone(), k.b, k.th, k.w.Root)
		must(k.t, err)
		layers := ClassifyLayers(k.w, r)
		must(k.t, layers.Err())
		for _, x := range layers.Rows {
			if x.Hard {
				entries = append(entries, x.Entry)
			}
		}
		return entries
	}
	t.Run("merged, then stamped", func(t *testing.T) {
		basetest.Beside(t)
		k, _ := carriedKit(t, overriddenKept)
		apply(k, "refused", 1)
		c := row(k)
		k.types("the merge", c[0], 0)
		apply(k, "merged and not stamped", 1)
		k.types("the stamp", c[1], 0)
		if got := k.read(at(k)); !strings.Contains(got, "alpha, ours\nbeta\ngamma\ndelta, now more\n") {
			t.Error(got)
		}
		apply(k, "stamped", 0)
	})
	t.Run("a conflict", func(t *testing.T) {
		basetest.Beside(t)
		k := newOverrideKit(t, "steps/a.md#One", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n")
		k.t = t
		c := row(k)
		k.types("the merge", c[0], 1)
		c = k.printed("the merge again", k.types("the merge again", c[0], 1), k.stamps(k.short(k.th), "readopt"))
		k.types("not settled", c[0], 1)
		put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: k.b}, "steps/a.md#One")+"\n## One\n\nalpha\nbeta\ngamma\ndelta, ours and more\n")
		k.types("the stamp", c[0], 0)
		apply(k, "stamped", 0)
		if said := k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0); !strings.Contains(said, "DECIDE conflict-hunk "+typedOverride+" ") || strings.Contains(said, "ASK ") {
			t.Error(said)
		}
	})
	t.Run("a change the merge leaves out is shown", func(t *testing.T) {
		basetest.Beside(t)
		k := newOverrideKit(t, "steps/a.md#Two, steps/a.md#One", "## Two\n\nsame\n")
		k.t = t
		text := k.types("the merge", row(k)[0], 0)
		c := k.printed("the merge", text, []string{ApplyReadoptVerb, "--theirs", k.short(k.th), typedOverride})
		if out := k.types("compare", c[0], 0); !strings.Contains(out, "+delta, now more\n") {
			t.Errorf("the change is not shown:\n%s", out)
		}
	})
	t.Run("a pointer is retired", func(t *testing.T) {
		basetest.Beside(t)
		k := newOverrideKit(t, "s.md#Rule", "x\n")
		k.t = t
		c := row(k)
		text := k.types("the merge", c[0], 1)
		k.types("no stamp", c[1], 1)
		retire := k.printed("the merge", text, k.stamps(k.short(k.th), "retire"))[0]
		k.printed("the check", k.types("the check", []string{ApplyReadoptCheckVerb, "--theirs", k.th, typedOverride}, 1), retire)
		k.printed("the detector", k.types("the detector", []string{ClassifyVerb, "--only", "layers", "--base", k.b, "--theirs", k.th}, 0),
			[]string{ApplyReadoptVerb, "--theirs", k.th, typedOverride, "--dist", k.clone()}, append(k.stamps(k.th, "retire"), "--dist", k.clone()))
		k.types("retired", retire, 0)
		if _, err := os.Lstat(at(k)); !os.IsNotExist(err) {
			t.Error(err)
		}
		apply(k, "retired", 0)
	})
	t.Run("kept with a reason", func(t *testing.T) {
		basetest.Beside(t)
		k := newOverrideKit(t, "steps/a.md#One, steps/a.md#Two", "ours\n")
		k.t = t
		if got := held(k); !slices.Contains(got, typedOverride) {
			t.Fatalf("before the stamp nothing holds the apply about the override: %q", got)
		}
		keep := k.printed("the merge", k.types("the merge", row(k)[0], 1), k.stamps(k.short(k.th), "reaffirm", "--note", applyReadoptWhy))[0]
		k.types("the reason is not filled in", keep, 1)
		keep[len(keep)-1] = "it's ours"
		k.types("the stamp", keep, 0)
		if !strings.Contains(k.read(at(k)), "it's ours") {
			t.Error(k.read(at(k)))
		}
		if got := held(k); len(got) != 0 {
			t.Errorf("stamped, and the apply is still held: %q", got)
		}
	})
	t.Run("the dossier", func(t *testing.T) {
		basetest.Beside(t)
		k, _ := carriedKit(t, overriddenKept)
		if got := held(k); !slices.Contains(got, typedOverride) {
			t.Fatalf("before the stamp nothing holds the apply about the override: %q", got)
		}
		see := k.printed("the detector", k.types("the detector", []string{ClassifyVerb, "--only", "layers", "--base", k.b, "--theirs", k.th}, 0),
			[]string{ApplyReadoptVerb, "--theirs", k.th, typedOverride, "--dist", k.clone()})[0]
		stamp := func(how string, more ...string) []string {
			return append([]string{ApplyReadoptStampVerb, "--dist", k.clone(), "--theirs", k.short(k.th), typedOverride, how}, more...)
		}
		c := k.printed("the dossier", k.types("the dossier", see, 0), stamp("retire"), stamp("readopt"), stamp("reaffirm", "--note", applyReadoptWhy))
		k.types("the stamp", c[1], 0)
		if got := held(k); len(got) != 0 {
			t.Errorf("stamped, and the apply is still held: %q", got)
		}
	})
}

// An edit that no layer file can hold is moved as told, and the command that the refusal prints then says what to write.
func TestRegisterIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newOverrideKit(t, "steps/a.md#Two", "## Two\n\nsame\n")
	at, _ := strings.CutPrefix(typedSections, "core/skills/")
	at = ".claude/skills/" + at
	put(t, k.w.Root, at, "mine\n"+applyMergeCore[0])
	ask := []string{PullRegisterDriftVerb, k.b, k.th, typedSections}
	text := k.types("refused", ask, 1)
	c := k.printed("refused", text, ask)
	if strings.Contains(text, "What is left to do") || !strings.Contains(text, "under a heading") {
		t.Error(text)
	}
	moved := strings.Replace(applyMergeCore[0], "same\n", "same\nmine\n", 1)
	put(t, k.w.Root, at, moved)
	k.types("moved under a heading", c[0], 0)
	const layer = applyOverridesRel + "steps__a__consumer-drift.md"
	if got := k.read(filepath.Join(k.w.Root, layer)); !strings.Contains(got, "same\nmine\n") {
		t.Error(got)
	}
	// Something of the user's stands where the override would go: each of the two ways ends the question.
	put(t, k.w.Root, at, moved)
	at = filepath.Join(k.w.Root, at)
	const one, two = "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta\n", "\n## Two\n\nsame\nmine\n"
	r := ClassifyRefs{Base: k.b}
	put(t, k.w.Root, layer, applyMergeHead(r, "steps/a.md#One")+one)
	text = k.types("a layer file is there", c[0], 1)
	k.printed("a layer file is there", text, ask)
	if !strings.Contains(text, "name that section in shadows: there, and give that section the base release's text again in .claude/skills/ai-dlc/steps/a.md") {
		t.Error(text)
	}
	edited := k.read(at)
	layers := []string{ClassifyVerb, "--only", "layers", "--base", k.b, "--theirs", k.th}
	put(t, k.w.Root, layer, applyMergeHead(r, "steps/a.md#One")+one+two)
	if out := k.types("the section is not named", layers, 0); !strings.Contains(out, classifyLayerBodyUnclaimed) {
		t.Error(out)
	}
	put(t, k.w.Root, layer, applyMergeHead(r, "steps/a.md#One, steps/a.md#Two")+one+two)
	if out := k.types("as told", layers, 0); strings.Contains(out, classifyLayerBodyUnclaimed) || !strings.Contains(out, layer) {
		t.Error(out)
	}
	must(t, os.WriteFile(at, []byte(applyMergeCore[0]), 0o644))
	if out := k.types("the edit is in it and out of core's file", c[0], 1); strings.Contains(out, "is there already") || strings.Contains(out, "ask again") {
		t.Error(out)
	}
	must(t, os.WriteFile(at, []byte(edited), 0o644))
	must(t, os.Remove(filepath.Join(k.w.Root, layer)))
	k.types("moved away", c[0], 0)
}

// retiredKept is a project with one test of core's and one of its own under a release that has core's, and two releases after it: one that
// deletes the test, and one that marks it as not shipped. It says the ids of the three.
var retiredKept = settled(func(k *newerKit) (remote, said string) {
	const run, mark = classifyTestsCore + "it's m[a]rk/run.sh", classifyTestsCore + "it's m[a]rk/.dist-only"
	files := k.typedRelease(classifyFiles{run: "one\n"}, classifyFiles{run: ""})
	deleted, dist := k.th, k.r.Dist.dir
	put(k.t, dist, run, "one\n")
	put(k.t, dist, mark, "not shipped\n")
	git(k.t, k.w, dist, "add", "-A")
	git(k.t, k.w, dist, "commit", "-qm", "release")
	marked := git(k.t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(k.t, err)
	k.at(files, k.b)
	put(k.t, k.w.Root, "tests/fixtures/it's mark/run.sh", "another\n")
	k.commit()
	return "", k.b + " " + deleted + " " + marked
})

// A test that core no longer ships is taken away by the printed line, and an edit of the user's in it that is not committed stops it.
// Degree 4: a copy of a kept project that the user's edits and the printed line then change.
func TestRetiredTestIsFollowed(t *testing.T) {
	for _, how := range []string{"deleted", "marked"} {
		t.Run(how, func(t *testing.T) {
			basetest.Beside(t)
			k, marked := carriedKit(t, retiredKept)
			if how == "marked" {
				k.th = marked
			}
			at := "tests/fixtures/it's m[a]rk"
			ask := []string{ClassifyVerb, "--only", "retired-tests", "--base", k.b, "--theirs", k.th}
			text := k.types("the detector", ask, 0)
			line := lineOf(t, text, "git ")
			put(t, k.w.Root, at+"/run.sh", "mine\n")
			p := typedProject{t: t, w: k.w}
			if out := p.line(line); out.Exit == 0 {
				t.Errorf("%s: an edit that is not committed does not stop it", line)
			}
			if got := k.read(filepath.Join(k.w.Root, at, "run.sh")); got != "mine\n" {
				t.Errorf("the edit is lost: %q", got)
			}
			k.commit()
			put(t, k.w.Root, at+"/log", "mine\n")
			k.line("the detector", text, line, at+"/run.sh", "index:"+at+"/run.sh")
			if left := git(t, k.w, k.w.Root, "--literal-pathspecs", "ls-files", "--", at); left != "" || k.read(filepath.Join(k.w.Root, at, "run.sh")) != "" {
				t.Errorf("%s: the test stands: %q", line, left)
			}
			if out := k.types("a file of the user's is in it", ask, 0); !strings.Contains(out, "m[a]rk") || k.read(filepath.Join(k.w.Root, at, "log")) != "mine\n" || !strings.Contains(text, "git does not track stay") {
				t.Error(out)
			}
			must(t, os.RemoveAll(filepath.Join(k.w.Root, at)))
			if out := k.types("asked again", ask, 0); strings.Contains(out, "m[a]rk") {
				t.Error(out)
			}
		})
	}
}

// A clone of another repository is pointed at the stamp's upstream by the printed line, and the pull is then resolved.
func TestCloneOriginIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	git(t, k.w, k.clone(), "config", "remote.origin.url", "/elsewhere/it's x")
	text := k.types("another origin", []string{"pull resolve"}, 2)
	k.line("another origin", text, lineOf(t, text, "git "), "git:ai-dlc-dist/config")
	if out := k.types("resolve", []string{"pull resolve"}, 0); !strings.Contains(out, "RESOLVE base="+k.b) {
		t.Error(out)
	}
}

// ignoredKept is a project whose .gitignore hides two patterns, and whose git does not list the files that it does not track.
var ignoredKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	put(k.t, k.w.Root, ".gitignore", "*.ig\nhid/\n")
	k.commit()
	git(k.t, k.w, k.w.Root, "config", "status.showUntrackedFiles", "no")
	return "", ""
})

// The two lines about a file that git ignores: the file is committed by them, whatever its name, and no other file is.
// Degree 4: a copy of a kept project, in which the printed lines then stage a file.
func TestIgnoredFileIsFollowed(t *testing.T) {
	for _, rel := range []string{"docs/it's x.ig", ":(top)x.ig", "docs/a*b.ig", "hid/a*b"} {
		t.Run(rel, func(t *testing.T) {
			basetest.Beside(t)
			k, _, _ := ignoredKept.kit(t)
			put(t, k.w.Root, rel, "x\n")
			put(t, k.w.Root, "docs/axb.ig", "mine\n")
			put(t, k.w.Root, "hid/axb", "mine\n")
			state, rule, err := ignoreState(k.w, rel)
			must(t, err)
			text := ignoreRemedy(rel, rule)
			if unknown := strings.Contains(rel, "*"); unknown != (state == ignoreUnchecked) || !unknown && state != ignoreHidden {
				t.Fatalf("state %v", state)
			} else if unknown {
				text = ignoreUnknown(rel, rule)
				if out := k.line("unknown", text, lineOf(t, text, "git --literal-pathspecs status")); out != "!! "+rel+"\n" {
					t.Errorf("it does not say that the file is ignored: %q", out)
				}
			}
			_, text, _ = strings.Cut(text, "ommit ")
			k.line("the remedy", text, lineOf(t, text, "git "), "index:"+rel)
		})
	}
}

// An extension that defines a check gets its gates by the printed command, for one extension and for one of several.
func TestAdoptIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const ext = ".claude/skills/ai-dlc/extensions/"
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, ".claude/skills/ai-dlc/"+applyAdoptStep, adoptGate)
	put(t, k.w.Root, ext+"it's x.md", adoptHead+"### 40. Mine\ntext\n")
	k.commit()
	owed := func(name, types string) []string {
		return []string{ApplyAdoptVerb, "--entry", "extensions/" + name, "--gate-types", types, "--write"}
	}
	c := k.printed("owed", k.types("owed", []string{ApplyAdoptVerb}, 1), owed("it's x.md", "<list>"))[0]
	k.types("no gate is chosen", c, 2)
	c = k.printed("chosen", k.types("chosen", []string{ApplyAdoptVerb, "--gate-types", "story"}, 1), owed("it's x.md", "story"))[0]
	put(t, k.w.Root, ext+"y.md", adoptHead+"### 41. Yours\n")
	each := k.printed("one answer for two", k.types("one answer for two", []string{ApplyAdoptVerb, "--gate-types", "story", "--write"}, 2),
		[]string{ApplyAdoptVerb, "--entry", "<path>", "--gate-types", "<list>", "--write"}, []string{typedBare, ApplyAdoptVerb})[0]
	k.types("one of two", c, 1)
	each[2], each[4] = "extensions/y.md", "universal"
	k.types("the other", each, 0)
	if out := k.types("asked again", []string{ApplyAdoptVerb}, 0); !strings.Contains(out, "nothing to adopt") {
		t.Error(out)
	}
}

// A heading with a number of core's is labelled by the command that the finish and the verb itself print.
func TestRelabelIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const ext = ".claude/skills/ai-dlc/extensions/it's x.md"
	k := newAppliedKit(t)
	put(t, k.w.Root, ext, "---\nid: my\nkind: check\nhooks: steps/new.md\n---\n## 7. Mine\n")
	label := []string{ApplyRelabelVerb, "--theirs", k.th, "--write"}
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	k.printed("the finish", rowOf(t, k.finished(), "finish-label-owed"), label)
	given := k.printed("the verb", k.types("the verb", []string{ApplyRelabelVerb, "--dist", k.clone(), "--theirs", k.th}, 1),
		[]string{ApplyRelabelVerb, "--dist", k.clone(), "--theirs", k.th, "--write"})[0]
	was := k.read(filepath.Join(k.w.Root, ext))
	for name, c := range map[string][]string{"the finish's": label, "its own": given} {
		put(t, k.w.Root, ext, was)
		k.types(name, c, 0)
		if out := k.types(name+", asked again", label[:3], 0); !strings.Contains(out, "without its label") || k.read(filepath.Join(k.w.Root, ext)) == was {
			t.Errorf("%s: %s", name, out)
		}
	}
}

// A finish given another base than the stamp's names the one that goes through.
func TestFinishBaseIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newAppliedKit(t)
	row := rowOf(t, k.rows(k.types("another base", []string{PullFinishVerb, k.side, k.th}, 1)), "finish-base-unverified")
	k.types("the finish", k.printed("another base", row, []string{PullFinishVerb, k.b, k.th})[0], 0)
	k.delivers("then", []string{k.b, k.th})
}

// A role file that setup fills in is written again by the printed line, and the command beside it finds the token left in it.
func TestRestoredTokensAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const role = ".claude/team-roles/dev.md"
	k := newNewerKit(t)
	text := "# Dev\n## Ownership\n- {source_dir}\n## Responsibilities\n"
	files := k.typedRelease(classifyFiles{"core/team-roles/dev.md": text}, classifyFiles{"VERSION": "1.2.0\n"})
	k.at(files, k.b)
	put(t, k.w.Root, role, strings.Replace(text, "{source_dir}", "src/", 1))
	k.commit()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	must(t, os.Remove(filepath.Join(k.w.Root, role)))
	row := rowOf(t, k.rows(k.types("held", []string{PullFinishVerb, k.b, k.th}, 1)), "finish-declared-missing")
	c := k.printed("held", row, []string{ApplyTokensVerb}, []string{PullFinishVerb, k.b, k.th})
	k.line("held", row, lineOf(t, row, "mkdir -p -- "), role)
	if out := k.types("a token is left", c[0], 1); !strings.Contains(out, "source_dir") {
		t.Error(out)
	}
	put(t, k.w.Root, role, strings.Replace(k.read(filepath.Join(k.w.Root, role)), "{source_dir}", "src/", 1))
	k.types("filled in", c[0], 0)
	k.types("the finish", c[1], 0)
}

// Each way on of the checks after a pull is typed on a finished one; the pull is then told of the change, and delivered with it.
// Degree 4: git and the program write the project between the runs.
func TestAfterWriteWaysAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const entry, unshipped = applyHooksDir + base.FrameHookFile, applyHooksDir + "ai-dlc-it's old.sh"
	var hooks []string
	for _, e := range base.FrameEvents {
		hooks = append(hooks, `"`+e+`":[{"hooks":[{"type":"command","command":"`+base.FrameHookCommand(e)+`"}]}]`)
	}
	settings := `{"hooks":{` + strings.Join(hooks, ",") + "}}\n"
	made := func(t *testing.T) *newerKit {
		k := newNewerKit(t)
		at := "core/hooks/" + base.FrameHookFile
		files := k.typedRelease(classifyFiles{at: "#!/bin/sh\n", settingsTemplatePath: settings}, classifyFiles{at: "#!/bin/sh\n# 2\n"})
		k.at(files, k.b)
		put(t, k.w.Root, settingsPath, settings)
		schemas := "../../../../schemas"
		names, err := os.ReadDir(schemas)
		must(t, err)
		for _, n := range names {
			if "core/schemas/"+n.Name() == applySkillSchema {
				continue // the kit has its own
			}
			data, err := os.ReadFile(filepath.Join(schemas, n.Name()))
			must(t, err)
			put(t, k.w.Root, ".claude/schemas/"+n.Name(), string(data))
		}
		must(t, os.Chmod(filepath.Join(k.w.Root, entry), 0o755))
		k.commit()
		return k
	}
	// ignoreCut takes the last pattern out of the block, which ends the file, and the line that closes the block as well when closed is false.
	ignoreEnd := "" // only the row whose block is not closed writes and reads it
	ignoreCut := func(t *testing.T, k *newerKit, closed bool) {
		lines := strings.Split(strings.TrimSuffix(k.read(filepath.Join(k.w.Root, applyIgnoreAt)), "\n"), "\n")
		n := len(lines)
		text := strings.Join(lines[:n-2], "\n") + "\n"
		if closed {
			text += lines[n-1] + "\n"
		} else {
			ignoreEnd = lines[n-1]
		}
		put(t, k.w.Root, applyIgnoreAt, text)
	}
	k := made(t)
	k.types("the ignore block", []string{state.SyncIgnoreVerb}, 0)
	k.commit()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	for _, c := range []struct {
		name, code string
		harm       func(t *testing.T, k *newerKit)
		follow     func(t *testing.T, k *newerKit, row string)
		record     string // the file that the pull is told of
		clean      bool   // git has nothing to commit once the way on is followed
		delivers   bool
	}{
		{"an event that is not registered", "settings-merge", func(t *testing.T, k *newerKit) {
			put(t, k.w.Root, settingsPath, strings.Replace(settings, `"`+base.FrameEvents[0]+`":`, `"Other":`, 1))
		}, func(t *testing.T, k *newerKit, row string) {
			refs := []string{"--dist", k.clone(), "--base", k.b, "--theirs", k.th}
			c := k.printed("the row", typedNoPaths(t, row), append([]string{SettingsCheckVerb}, refs...), append([]string{SettingsMergeVerb}, refs...), []string{"pull record", k.b, k.th}, []string{checks.HookregVerb})
			if out := k.types("the check", c[0], 0); !strings.Contains(out, "model_window_needed=") {
				t.Error(out)
			}
			k.types("the merge", c[1], 0)
		}, settingsPath, false, true},
		{"no entry file", "hook-entry", func(t *testing.T, k *newerKit) { must(t, os.Remove(filepath.Join(k.w.Root, entry))) },
			func(t *testing.T, k *newerKit, row string) {
				k.line("the row", row, lineOf(t, row, "mkdir -p "), entry)
			}, entry, true, true},
		{"an old hook file", "hook-unshipped", func(t *testing.T, k *newerKit) { put(t, k.w.Root, unshipped, "x") },
			func(t *testing.T, k *newerKit, row string) { k.line("the row", row, lineOf(t, row, "rm "), unshipped) }, "", true, false},
		{"no ignore block", "transient-ignore", func(t *testing.T, k *newerKit) { must(t, os.Remove(filepath.Join(k.w.Root, applyIgnoreAt))) },
			func(t *testing.T, k *newerKit, row string) {
				k.types("the block", k.printed("the row", typedNoPaths(t, row), []string{state.SyncIgnoreVerb}, []string{"pull record", k.b, k.th},
					[]string{state.SyncIgnoreVerb})[2], 0) // the finding behind the row prints it once more
			}, applyIgnoreAt, true, false},
		{"an ignore block of another release", "transient-ignore", func(t *testing.T, k *newerKit) { ignoreCut(t, k, true) },
			func(t *testing.T, k *newerKit, row string) {
				k.types("the block", k.printed("the row", typedNoPaths(t, row), []string{state.SyncIgnoreVerb}, []string{"pull record", k.b, k.th},
					[]string{state.SyncIgnoreVerb})[2], 0)
			}, applyIgnoreAt, true, false},
		{"an ignore block that is not closed", "transient-ignore", func(t *testing.T, k *newerKit) { ignoreCut(t, k, false) },
			func(t *testing.T, k *newerKit, row string) {
				c := k.printed("the row", typedNoPaths(t, row), []string{state.SyncIgnoreVerb}, []string{"pull record", k.b, k.th}, []string{state.SyncIgnoreVerb})[2]
				if !strings.Contains(row, "close or remove it by hand, then run") {
					t.Error(row)
				}
				at := filepath.Join(k.w.Root, applyIgnoreAt)
				put(t, k.w.Root, applyIgnoreAt, k.read(at)+ignoreEnd+"\n") // closed by hand; a pattern is still missing
				k.types("the block", c, 0)
			}, applyIgnoreAt, true, false},
		{"state that git tracks", "transient-ignore-tracked", func(t *testing.T, k *newerKit) {
			const at = "_bmad-output/.driver/x"
			put(t, k.w.Root, at, "one\n")
			git(t, k.w, k.w.Root, "add", "-f", "--", at)
			git(t, k.w, k.w.Root, "commit", "-qm", "state", "--", at)
			put(t, k.w.Root, at, "two\n")
			git(t, k.w, k.w.Root, "add", "-f", "--", at)
			put(t, k.w.Root, at, "three\n")
		}, func(t *testing.T, k *newerKit, row string) {
			k.line("the row", row, lineOf(t, row, "git rm "), "index:_bmad-output/.driver/x")
			if got := k.read(filepath.Join(k.w.Root, "_bmad-output/.driver/x")); got != "three\n" {
				t.Errorf("the file holds %q", got)
			}
		}, "", false, true},
	} {
		// One row after another in the one project. No row needs an earlier one: a clean row compares the paths git has to commit
		// with those before its harm, which are the update's own where no earlier row delivered it.
		going := t.Run(c.name, func(t *testing.T) {
			k.t = t
			ask := func() string {
				r, _, _ := k.run(func(w base.World) base.Result {
					return base.Call(w, ApplyAfterVerb, "--dist", k.clone(), "--base", k.b, "--theirs", k.th)
				})
				return string(r.Printed)
			}
			if out := ask(); strings.Contains(out, "\t"+c.code+"\t") {
				t.Fatalf("before it: %s", out)
			}
			was := ""
			if c.clean {
				was = git(t, k.w, k.w.Root, "status", "--porcelain")
			}
			c.harm(t, k)
			row := rowOf(t, ask(), c.code)
			c.follow(t, k, row)
			if out := ask(); strings.Contains(out, "\t"+c.code+"\t") {
				t.Errorf("the row still stands: %s", out)
			}
			if c.record != "" {
				line := lineOf(t, row, typedProgram+" pull record ")
				words, said := typedProject{t: t, w: k.w}.received(strings.Replace(line, "<path>...", nextQuote(c.record), 1))
				if want := []string{"pull", "record", k.b, k.th, "--", c.record}; said != "" || !slices.Equal(words, want) {
					t.Fatalf("%s: %q %s", line, words, said)
				}
				k.types("the record", append([]string{"pull record"}, words[2:]...), 0)
			}
			if c.clean {
				if left := git(t, k.w, k.w.Root, "status", "--porcelain"); left != was {
					t.Errorf("there is something more to commit: %q, where %q stood before", left, was)
				}
			}
			if c.delivers {
				k.delivers("then", []string{k.b, k.th})
			}
		})
		if !going {
			return
		}
	}
}

// The comparison of the recorded derivations is asked again as printed: it names what the pull broke, and nothing once that is put
// right. The other command says what is still open.
func TestDerivationWaysAreFollowed(t *testing.T) {
	basetest.Beside(t)
	manifest, err := os.ReadFile("../../../../skills/ai-dlc/core-manifest.md")
	must(t, err)
	p := newClassifyPulled(t, classifyFiles{".claude/skills/ai-dlc/core-manifest.md": string(manifest)})
	pt := typedProject{t: t, w: p.w}
	judge := func(o ClassifyDiffOptions, theirs string) (string, applyDeriveAsk) {
		t.Helper()
		r := p.r
		if theirs != "" {
			r.Base, r.Theirs = r.Theirs, theirs
		}
		joined, err := ClassifyJoin(p.w, r)
		must(t, err)
		rep, err := ClassifyDifferential(p.w, r, o)
		exit := map[string]int{ClassifyDiffNone: 0, ClassifyDiffBroken: 1, ClassifyDiffRefused: 2}[rep.Outcome]
		if (err != nil) != (exit == 2) {
			t.Fatalf("%s: %v", rep.Outcome, err)
		}
		ask := applyDeriveAsk{Dist: r.Dist.Dir(), Root: r.Proj.Root(), Base: r.Base, Theirs: r.Theirs, Log: "L.md"}
		rows, _ := applyDeriveJudge(ask, joined, applyDeriveSaid{Exit: exit, Stdout: []byte(strings.Join(rep.printed(), "\n") + "\n")}, nil)
		var text string
		for _, x := range rows {
			if x.Kind != ApplyNote {
				text += x.Detail + "\n"
			}
		}
		return text, ask
	}
	words := func(ask applyDeriveAsk, more ...string) []string {
		return append(append([]string{ClassifyDiffVerb}, applyDeriveWords(ask)...), more...)
	}
	text, ask := judge(ClassifyDiffOptions{Record: true, LogName: "L.md"}, "")
	again := words(ask)
	if faults := pt.typed(text, again, []string{"ai-dlc " + derive.OwedVerb}, again); len(faults) > 0 {
		t.Fatalf("%s\n%s", strings.Join(faults, "\n"), text)
	}
	if open := base.Call(p.w, derive.OwedVerb); open.Exit != 1 || !strings.Contains(string(open.Printed)+string(open.PrintedErr), "a.md:") {
		t.Errorf("what is open: exit %d\n%s%s", open.Exit, open.Printed, open.PrintedErr)
	}
	if res, out, said := classifyCall(t, p.w, p.c, again[0], again[1:]...); res.Exit != 1 || !strings.Contains(out, "a.md") {
		t.Errorf("asked again: exit %d\n%s%s", res.Exit, out, said)
	}
	put(t, p.w.Root, classifyOut+"a.md", classifyFence("grep -c beta "+classifyRulePath, "1\n"))
	must(t, os.Remove(filepath.Join(p.w.Root, classifyOut+"b.md")))
	if res, out, said := classifyCall(t, p.w, p.c, again[0], again[1:]...); res.Exit != 0 {
		t.Errorf("put right: exit %d\n%s%s", res.Exit, out, said)
	}
	before := filepath.Join(t.TempDir(), "it's before")
	basetest.MadeByGit(t, p.w, p.w.Root, basetest.OtherMake("--base-root takes a work tree of this test's project as committed before the pull, which no prepared copy has"), "clone", "-q", p.w.Root, before)
	rooted := words(ask, "--base-root", before)
	if res, out, said := classifyCall(t, p.w, p.c, rooted[0], rooted[1:]...); res.Exit != 0 {
		t.Errorf("given the tree: exit %d\n%s%s", res.Exit, out, said)
	}
	text, ask = judge(ClassifyDiffOptions{Record: true, LogName: "L.md"}, p.r.Base)
	if faults := pt.typed(text, words(ask, "--base-root", "<dir>"), words(ask)); len(faults) > 0 {
		t.Errorf("%s\n%s", strings.Join(faults, "\n"), text)
	}
}

// The commands beside a copy of core's file that is only old, or that holds what core has since taken in: the change is shown, and
// theirs takes its place.
func TestCoreDriftIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const old, taken = "core/skills/ai-dlc/steps/it's old.md", "core/skills/ai-dlc/steps/it's taken.md"
	at := func(core string) string { return ".claude/skills/" + strings.TrimPrefix(core, "core/skills/") }
	lines := func(head string, n int) (s string) {
		for i := range n {
			s += head + " line " + string(rune('a'+i)) + " of the file\n"
		}
		return s
	}
	k := newNewerKit(t)
	k.typedRelease(classifyFiles{old: lines("first", 9)}, classifyFiles{old: lines("second", 9)})
	files := k.typedRelease(classifyFiles{old: lines("second", 9), taken: lines("core", 5)},
		classifyFiles{old: lines("third", 9), taken: lines("core", 5) + classifyMany(0, 6)})
	k.at(files, k.b)
	put(t, k.w.Root, at(old), lines("first", 9)+"my own line\n")
	put(t, k.w.Root, at(taken), lines("core", 5)+classifyMany(0, 6)+"kept\n")
	k.commit()
	ask := []string{ClassifyVerb, "--only", "core-drift", "--base", k.b, "--theirs", k.th}
	text := k.types("the detector", ask, 0)
	row := func(code string) string {
		t.Helper()
		for _, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(l, code+"\t") {
				return l
			}
		}
		t.Fatalf("no %s in %s", code, text)
		return ""
	}
	behind := row(ClassifyCoreBehind)
	_, read, _ := strings.Cut(behind, "read it first")
	show := lineOf(t, read, "git -C ")
	if out := (typedProject{t: t, w: k.w}).line(show); out.Exit != 1 || string(out.Stdout) != "9a10\n> my own line\n" {
		t.Errorf("%s: exit %d\n%s%s", show, out.Exit, out.Stdout, out.Stderr)
	}
	k.line("behind", behind, lineOf(t, behind, "git -C "), at(old))
	absorbed := row(ClassifyCoreAbsorbed)
	k.line("absorbed", absorbed, lineOf(t, absorbed, "git -C "), at(taken))
	if got := k.read(filepath.Join(k.w.Root, at(old))); got != lines("third", 9) {
		t.Errorf("not theirs: %q", got)
	}
	if out := k.types("asked again", ask, 0); strings.Contains(out, "HARD-") {
		t.Error(out)
	}
}

// A list of blockers that a detector left short names the command that asks this one alone.
func TestBlockersAskAloneIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const plain = ".claude/skills/ai-dlc/steps/plain.md"
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, plain, "mine\n")
	k.commit()
	must(t, os.Chmod(filepath.Join(k.w.Root, plain), 0))
	_, out, errOut := k.run(func(w base.World) base.Result {
		refs, err := ClassifyOpen(w, k.clone(), k.b, k.th, k.w.Root)
		must(t, err)
		fmt.Fprint(w.Stdout, ClassifyBlockersText(ClassifyBlockers(w, refs, ClassifyBlockersInput{})))
		return base.Result{}
	})
	text := out + errOut
	i := strings.Index(text, "core-drift could not finish")
	if i < 0 {
		t.Fatal(text)
	}
	text, _, _ = strings.Cut(text[i:], "\n")
	c := k.printed("refused", text, []string{ClassifyVerb, "--only", "core-drift", "--base", k.b, "--theirs", k.th, "--dist", k.clone()})[0]
	if out := k.types("alone", c, 2); !strings.Contains(out, "plain.md") {
		t.Error(out)
	}
	must(t, os.Chmod(filepath.Join(k.w.Root, plain), 0o644))
	if out := k.types("readable", c, 0); !strings.Contains(out, "DETECTOR\tcore-drift\tran\t") {
		t.Error(out)
	}
}

// What a report that does not hold says to do: the detector that could not finish is asked, and the dry run writes a report that holds.
func TestReportWaysAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const report, plain = "_bmad-output/ai-dlc-update/reconcile-report.md", ".claude/skills/ai-dlc/steps/plain.md"
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, report, "# r\n")
	k.commit()
	must(t, os.RemoveAll(k.clone()))
	render := []string{ReportRenderVerb, k.b, k.th}
	k.types("the clone", k.printed("no clone", k.types("no clone", render, 2), []string{"pull resolve"}, []string{typedBare, ReportRenderVerb})[0], 0)
	if out := k.types("rendered", render, 2); !strings.Contains(out, "BEGIN GENERATED") { // the kit registers no hooks, which one detector refuses
		t.Error(out)
	}
	dry := []string{"pull dry-run", k.b, k.th}
	verify := []string{ReportVerifyVerb, filepath.Join(k.w.Root, report), k.b, k.th}
	k.types("the dry run", k.printed("no region", k.types("no region", verify, 1), dry, []string{typedBare, ReportVerifyVerb})[0], 0)
	k.types("it writes one that holds", verify, 0)
	must(t, os.Chmod(filepath.Join(k.w.Root, plain), 0))
	c := k.printed("not classified", k.types("not classified", verify, 2),
		[]string{ClassifyVerb, "--only", reportBuckets, "--base", k.b, "--theirs", k.th, "--dist", k.clone()}, dry, []string{typedBare, ReportVerifyVerb})
	if out := k.types("the detector", c[0], 2); !strings.Contains(out, "plain.md") {
		t.Error(out)
	}
	must(t, os.Chmod(filepath.Join(k.w.Root, plain), 0o644))
	k.types("the detector again", c[0], 0)
	k.types("the dry run again", c[1], 0)
	k.types("verified", verify, 0)
}

// The check that a merge of the settings points at finds the releases that were named from another directory.
func TestSettingsCheckIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	files := k.typedRelease(classifyFiles{settingsTemplatePath: "{}\n"}, classifyFiles{settingsTemplatePath: `{"aiDlcModels": {"A": "1"}}` + "\n"})
	k.at(files, k.b)
	put(t, k.w.Root, "sub/x", "x\n")
	put(t, k.w.Root, settingsPath, "{}\n")
	k.commit()
	dist, err := filepath.Rel(filepath.Join(k.w.Root, "sub"), k.clone())
	must(t, err)
	r, out, errOut := k.run(func(w base.World) base.Result {
		w.Cwd = filepath.Join(w.Root, "sub")
		return settingsMergeRun(w, []string{"--base", k.b, "--theirs", k.th, "--dist", dist})
	})
	if r.Exit != 0 {
		t.Fatalf("exit %d\n%s%s", r.Exit, out, errOut)
	}
	c := k.printed("merged", out, []string{SettingsCheckVerb, "--base", k.b, "--theirs", k.th, "--dist", k.w.Root + "/sub/" + dist})
	if out := k.types("the check", c[0], 0); !strings.Contains(out, "model_window_needed=yes") {
		t.Error(out)
	}
}

// A self-update that was cut short goes on by the command that the gate prints, in a project with a blank and a quote in its path.
func TestSelfupAgainIsFollowed(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	root := filepath.Join(filepath.Dir(x.w.Root), "it's a b")
	must(t, os.Rename(x.w.Root, root))
	run := x.w
	x.w.Root, x.w.Cwd = root, root
	x.run = func(c base.Cmd) base.Out {
		c.Dir, c.Unset = root, append(DistGitVars(), c.Unset...)
		return run.Run(c)
	}
	x.ready()
	x.stopped(func() { x.put(x.place(selfupTool), "1.2.0\n") })
	p := typedProject{t: t, w: x.w}
	want := []string{SelfupPushVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], root, "origin"}
	if faults := p.typed(selfupShown(x.gate()), want, []string{typedBare, SelfupPushVerb}); len(faults) > 0 {
		t.Fatal(faults)
	}
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Errorf("%+v\n%s", r, out)
	}
	if a := x.gate(); a.Outcome != SelfupOK {
		t.Errorf("the gate after: %s\n%s", a.Outcome, selfupShown(a))
	}
}

// When the compiler's words were not kept, the printed line shows them.
func TestIncomingBuildIsFollowed(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	dir := filepath.Join(filepath.Dir(w.Root), "it's a dist")
	id := releases(t, w, dir, goTree("broken", "x", "launch", "#!/bin/bash\n[ \"$1\" != --build ] || exit 1\necho \"$# $1: f.go:1: no such thing\" >&2\nexit 1\n"))
	_, err := IncomingBuild(w, DistOpen(w, dir), id[0])
	if err == nil {
		t.Fatal("it builds")
	}
	out := typedProject{t: t, w: w}.shell(w.Root, lineOf(t, err.Error(), "'/"))
	if string(out.Stderr) != "1 ai-dlc-update: f.go:1: no such thing\n" {
		t.Errorf("%s\n%d %s", err, out.Exit, out.Stderr)
	}
}

const typedNamer = ".claude/skills/ai-dlc/extensions/it's x.md"

// What the project's own files still call by its old name is answered with the verbs that took its place; one that needs the two releases says so.
func TestRetiredNamesAreFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, typedNamer, "bash .claude/skills/ai-dlc-update/reconcile/post-write-gates."+"sh\n")
	put(t, k.w.Root, ".claude/team-roles/dev.md", "a role\n")
	k.commit()
	ask := []string{ClassifyVerb, "--only", "retired-names", "--base", k.b, "--theirs", k.th}
	text := k.types("the detector", ask, 0)
	line, _, _ := strings.Cut(text, "\n")
	c := k.printed("the row", line, []string{ApplyGatesVerb}, []string{ApplyTokensVerb})
	if out := k.types("the gates", c[0], 2); !strings.Contains(out, "--base and --theirs are both needed") || strings.Contains(line, "run `") {
		t.Errorf("%s\n%s", line, out)
	}
	if out := k.types("the gates of a pull", append(c[0], ask[3:]...), 2); !strings.Contains(out, "POST-WRITE-GATES") {
		t.Error(out)
	}
	k.types("the tokens", c[1], 0)
	put(t, k.w.Root, typedNamer, c[0][0]+"\n")
	if out := k.types("asked again", ask, 0); strings.Contains(out, "is gone from the release") {
		t.Error(out)
	}
}

// The line beside a file that both sides changed shows the two of them whole.
func TestReportFullIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const both = "core/skills/ai-dlc/steps/it's both.md"
	k := newNewerKit(t)
	files := k.typedRelease(classifyFiles{both: "a\nb\nc\nd\n"}, classifyFiles{both: "a\nb\nc\nd 2\n"})
	k.at(files, k.b)
	put(t, k.w.Root, ".claude/skills/ai-dlc/steps/it's both.md", "a, mine\nb\nc\nd\n")
	k.commit()
	_, line, _ := strings.Cut(k.types("rendered", []string{ReportRenderVerb, k.b, k.th}, 2), " full: ")
	line, _, _ = strings.Cut(line, "\n")
	if out := (typedProject{t: t, w: k.w}).line(line); string(out.Stdout) != "1c1\n< a\n---\n> a, mine\n4c4\n< d 2\n---\n> d\n" {
		t.Errorf("%s: exit %d\n%s%s", line, out.Exit, out.Stdout, out.Stderr)
	}
}

// Text of core's in an override that core has since dropped: the check and the refused stamp name the command that keeps it.
func TestStaleOverrideIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const was = "## One\n\nThe first rule everyone here obeys.\n"
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{typedSections: was}, classifyFiles{typedSections: "## One\n\nThe first rule nobody here obeys now.\n"}), k.b)
	put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: k.b}, "steps/a.md#One")+"\n"+was)
	k.commit()
	keep := k.stamps(k.short(k.th), "reaffirm", "--note", applyReadoptWhy)
	k.printed("the check", k.types("the check", []string{ApplyReadoptCheckVerb, "--theirs", k.th, typedOverride}, 1), keep)
	k.printed("no stamp", k.types("no stamp", k.stamps(k.th, "readopt"), 1), keep)
	k.types("the reason is not filled in", keep, 1)
	keep[len(keep)-1] = "it's ours"
	k.types("the stamp", keep, 0)
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
}

// typedMarkFS does not take the pull's mark away.
type typedMarkFS struct{ base.FS }

func (f typedMarkFS) Remove(at string) error {
	if strings.HasSuffix(at, "/"+applyMarkerRel) {
		return os.ErrPermission
	}
	return f.FS.Remove(at)
}

// A finish that moved the stamp and could not take the mark away names the line that does.
func TestMarkThatStaysIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newAppliedKit(t)
	whole := k.w.FS
	k.w.FS = typedMarkFS{whole}
	text := k.types("the mark stays", []string{PullFinishVerb, k.b, k.th}, 2)
	k.w.FS = whole
	k.line("the mark stays", text, lineOf(t, text, "rm -- "), applyMarkerRel)
	k.delivers("then", []string{k.b, k.th})
}

// A project whose Go tree is gone from the disk gets it back by the printed line, and the apply goes on.
func TestGoTreeGoneIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	at := filepath.Join(k.w.Root, applyGoTreeRel)
	files, err := os.ReadDir(at)
	must(t, err)
	var may []string
	for _, f := range files {
		may = append(may, applyGoTreeRel+"/"+f.Name(), "index:"+applyGoTreeRel+"/"+f.Name())
	}
	apply := []string{PullApplyVerb, k.b, k.th}

	put(t, k.w.Root, applyGoTreeRel+"/a.go", "mine\n")
	git(t, k.w, k.w.Root, "add", "--", applyGoTreeRel)
	must(t, os.RemoveAll(at))
	text := k.types("an edit is staged", apply, 1)
	k.line("an edit is staged", text, lineOf(t, text, "git stash push "), append(may, typedStashed)...)
	if got := git(t, k.w, k.w.Root, "show", "stash^2:"+applyGoTreeRel+"/a.go"); got != "mine" {
		t.Errorf("what was staged is lost: %q", got)
	}
	// The project is what was committed again: the apply at the end starts from here.
	if left := git(t, k.w, k.w.Root, "status", "--porcelain", "--", applyGoTreeRel); left != "" {
		t.Errorf("after the stash: %s", left)
	}

	git(t, k.w, k.w.Root, "rm", "-rq", "--", applyGoTreeRel)
	must(t, os.RemoveAll(at))
	text = k.types("it is gone from the index as well", apply, 1)
	k.line("it is gone from the index as well", text, lineOf(t, text, "git checkout "), may...)
	k.types("the apply", apply, 0)
}

// A heading with a number of core's is listed by the command that the row about its entry prints.
func TestCollisionsAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const ext = ".claude/skills/ai-dlc/extensions/it's x.md"
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, ext, "---\nid: my\nkind: check\nhooks: steps/new.md\n---\n## 7. Mine\n")
	k.commit()
	refs := []string{"--base", k.b, "--theirs", k.th}
	text := k.types("the detector", append([]string{ClassifyVerb, "--only", "layers"}, refs...), 0)
	c := k.printed("the detector", text, append(append([]string{ClassifyVerb, "--only", "collisions"}, refs...), "--dist", k.clone()))[0]
	if out := k.types("the collisions", c, 0); !strings.Contains(out, "it's x.md") || !strings.Contains(out, "[ext:my]") {
		t.Error(out)
	}
}

// The rows about the taught examples, the rendered agents and a check that could not run: the first command of
// each runs, after the edit by hand where the row asks for one, and the row is gone. The others are held to their words here.
func TestAfterWriteSyncsAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const role = ".claude/team-roles/dev.md"
	const begin = "<!-- BEGIN GENERATED: provenance-block/retro-party-mode — source: .claude/schemas/provenance-block.json; do not edit by hand -->"
	const end = "<!-- END GENERATED: provenance-block -->"
	w, c, r := applyTree(t)
	p := typedProject{t: t, w: w}
	refs := []string{"--dist", r.Dist.Dir(), "--base", r.Base, "--theirs", r.Theirs}
	gates, record := append([]string{ApplyGatesVerb}, refs...), []string{"pull record", r.Base, r.Theirs}
	settings, err := os.ReadFile(filepath.Join(w.Root, settingsPath))
	must(t, err)
	hooks := strings.TrimSuffix(strings.TrimSpace(string(settings)), "}")
	for _, x := range []struct {
		name, code, file, text string
		want                   [][]string
		mend                   string // the text that a hand gives the file first
	}{
		{"a stale example", "taught-schema", role, "a role\n" + begin + "\nold\n" + end + "\n", [][]string{{state.SyncTaughtSchemaVerb}, gates, record}, ""},
		{"a region that is not closed", "taught-schema-region", role, "a role\n" + begin + "\nold\n", [][]string{{state.SyncTaughtSchemaVerb, "--check"}, gates, record}, "a role\n"},
		{"agents to render", "agent-definitions", settingsPath, hooks + `,"aiDlcModels":{"m":"x"},"aiDlcRoles":{"dev":{"model":"m","effort":"high"}}}`, [][]string{{state.SyncAgentsVerb}, record}, ""},
		{"settings that cannot be read", "agent-definitions-unreadable", settingsPath, "{", [][]string{{state.SyncAgentsVerb, "--check"}, {typedBare, state.SyncAgentsVerb}}, string(settings)},
	} {
		put(t, w.Root, x.file, x.text)
		ask := func() string { return string(base.Call(w, ApplyAfterVerb, refs...).Printed) }
		row := rowOf(t, ask(), x.code)
		if x.code != "agent-definitions-unreadable" {
			row = typedNoPaths(t, row)
		}
		if faults := p.typed(row, x.want...); len(faults) > 0 {
			t.Fatalf("%s: %s\n%s", x.name, strings.Join(faults, "\n"), row)
		}
		if x.mend != "" {
			put(t, w.Root, x.file, x.mend)
		}
		if res, out, said := classifyCall(t, w, c, x.want[0][0], x.want[0][1:]...); res.Exit != 0 {
			t.Errorf("%s: exit %d\n%s%s", x.name, res.Exit, out, said)
		}
		if out := ask(); strings.Contains(out, "\t"+x.code+"\t") {
			t.Errorf("%s: the row still stands: %s", x.name, out)
		}
	}
}

// A file that git was told not to look at, in both ways, is seen again after the printed line; the push then goes through.
func TestSelfupHiddenIsFollowed(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.bystanders()
	at := x.place(selfupTool)
	x.git("update-index", "--assume-unchanged", at)
	x.git("update-index", "--skip-worktree", at)
	x.put(at, "1.2.0\n")                               // the release's content, which no commit holds
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC) // git tells an edit by the time, too, and the file is only just made
	must(t, os.Chtimes(filepath.Join(x.w.Root, at), old, old))
	x.gate()
	r, out := x.push()
	if r.Exit != 2 {
		t.Fatalf("%+v\n%s", r, out)
	}
	gate := "`" + lineOf(t, out, NextProgram+" "+SelfupGateVerb) + "`"
	for _, fault := range (typedProject{t: t, w: x.w}).typed(gate, []string{SelfupGateVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root}) {
		t.Error(fault)
	}
	for _, flag := range []string{"--no-assume-unchanged", "--no-skip-worktree"} {
		line := lineOf(t, out, "git update-index "+flag)
		if got := (typedProject{t: t, w: x.w}).line(line, "index:"+at); got.Exit != 0 {
			t.Fatalf("%s: exit %d %s", line, got.Exit, got.Stderr)
		}
	}
	if got := x.git("status", "--porcelain", "--", at); got != " M "+at {
		t.Fatalf("git still does not look at it: %q", got)
	}
	x.git("checkout", "--", at)
	x.ready()
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Errorf("%+v\n%s", r, out)
	}
}

// A ledger that cannot be read names the command that shows why.
func TestReportLedgerIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, LedgerFile, "# Ledger\n")
	k.commit()
	must(t, os.Chmod(filepath.Join(k.w.Root, LedgerFile), 0))
	text := k.types("rendered", []string{ReportRenderVerb, k.b, k.th}, 2)
	i := strings.Index(text, "`"+NextProgram+" "+LedgerReverifyVerb)
	if i < 0 {
		t.Fatal(text)
	}
	line, _, _ := strings.Cut(text[i:], "\n")
	c := k.printed("rendered", line, []string{LedgerReverifyVerb, k.th, "--base", k.b, "--dist", k.clone()})[0]
	if out := k.types("why", c, 2); !strings.Contains(out, "push-candidate-ledger") {
		t.Error(out)
	}
	must(t, os.Chmod(filepath.Join(k.w.Root, LedgerFile), 0o644))
	k.types("readable", c, 0)
}

// An override that core has since taken in goes by the command of the detector and by the one of the apply's row.
// Degree 4: no prepared copy has the state, and the test commits it.
func TestSupersededOverrideIsFollowed(t *testing.T) {
	basetest.Beside(t)
	contract, err := os.ReadFile("../../../../skills/ai-dlc/layer-contract.yaml")
	must(t, err)
	const register = "core/schemas/layer-adjudication-register.json"
	verdicts, err := os.ReadFile("../../../../schemas/layer-adjudication-register.json")
	must(t, err)
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{typedSections: applyMergeCore[0]}, classifyFiles{register: string(verdicts), classifyLayerContractRel: strings.Replace(string(contract),
		"\noverride_supersessions:\n", "\noverride_supersessions:\n  - shadows: steps/a.md#One\n    since_core_version: \"2.0.0\"\n", 1)}), k.b)
	override := applyMergeHead(ClassifyRefs{Base: k.b}, "steps/a.md#One") + "\n## One\n\nalpha, ours\n"
	put(t, k.w.Root, typedOverride, override)
	k.commit()
	// Both commands are read while the override is there, and it is put back between them.
	ask := []string{ClassifyVerb, "--only", "layers", "--base", k.b, "--theirs", k.th}
	detector := k.printed("the detector", k.types("the detector", ask, 0), append(k.stamps(k.th, "retire"), "--dist", k.clone()))[0]
	r, err := ClassifyOpen(k.w, k.clone(), k.b, k.th, k.w.Root)
	must(t, err)
	var row []string
	for _, x := range applyLayerRows(ClassifyLayers(k.w, r).Rows, applyForms{Base: k.b, Theirs: k.th}) {
		if x.Code == "override-retire" {
			row = k.printed("the row", x.Detail, k.stamps(k.th, "retire"), append(k.stamps(k.th, "retire"), "--dist", k.clone()))[0]
		}
	}
	if row == nil {
		t.Fatal("the row: no command")
	}
	for i, c := range [][]string{detector, row} {
		if i > 0 {
			put(t, k.w.Root, typedOverride, override)
		}
		k.types("the stamp", c, 0)
		if k.read(filepath.Join(k.w.Root, typedOverride)) != "" {
			t.Errorf("%q: the override stands", c)
		}
	}
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
}

// The rows of an apply about a file of core's that is gone and one with another mode: their lines put both right.
func TestApplyPlacedIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const gone, mode = ".claude/hooks/ai-dlc-g.sh", ".claude/hooks/ai-dlc-h.sh"
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{"core/hooks/ai-dlc-g.sh": "hook g\n"}, classifyFiles{"VERSION": "1.2.0\n"}), k.b)
	must(t, os.Remove(filepath.Join(k.w.Root, gone)))
	must(t, os.Chmod(filepath.Join(k.w.Root, mode), 0o755))
	k.commit()
	finish := []string{PullFinishVerb, k.b, k.th}
	rows := k.rows(k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0))
	for _, x := range []struct{ code, line, at string }{{"declared-missing", "mkdir -p -- ", gone}, {"extra-executable", "chmod -x ", mode}} {
		row := rowOf(t, rows, x.code)
		if early := k.types(x.code+": too early", finish, 1); !strings.Contains(early, x.at) {
			t.Errorf("%s: the finish does not wait for %s:\n%s", x.code, x.at, early)
		}
		k.line(x.code, row, lineOf(t, row, x.line), x.at)
	}
	k.types("the finish", finish, 0)
	k.delivers("then", finish[1:])
}

// leftLaidKept is a project with an edit of its own in one.sh, after its apply.
var leftLaidKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	put(k.t, k.w.Root, pullScripts+"one.sh", "one mine\n")
	k.commit()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	return "", ""
})

// What an apply leaves to be done by hand, and what it did not get to: each row's commands end it, after the step that it names.
// Degree 4: a copy of a kept project that the program and git then write between two runs of it.
func TestLeftOpenIsFollowed(t *testing.T) {
	const own = "one 2 and mine\n"
	laid := func(t *testing.T) (k *newerKit, finish []string) {
		k, _, _ = leftLaidKept.kit(t)
		return k, []string{PullFinishVerb, k.b, k.th}
	}
	t.Run("a merge that is not made", func(t *testing.T) {
		basetest.Beside(t)
		k, finish := laid(t)
		c := k.printed("not made", rowOf(t, k.rows(k.types("not made", finish, 1)), "finish-classify-unmerged"), finish)[0]
		must(t, os.Remove(k.one))
		must(t, os.Symlink("nowhere", k.one))
		k.printed("a link in the file's place", rowOf(t, k.rows(k.types("a link", c, 1)), "finish-classify-unverified"), finish)
		must(t, os.Remove(k.one))
		put(t, k.w.Root, pullScripts+"one.sh", own)
		k.types("the finish", c, 0)
		k.delivers("then", finish[1:])
	})
	t.Run("an apply that was stopped", func(t *testing.T) {
		basetest.Beside(t)
		k, finish := laid(t)
		put(t, k.w.Root, pullScripts+"one.sh", own)
		apply := []string{PullApplyVerb, k.b, k.th}
		const stopped, unmeasured = "finish-apply-stopped", "finish-derivations-unmeasured"
		k.opens(applyOpenApply)
		c := k.printed(stopped, rowOf(t, k.rows(k.types(stopped, finish, 1)), stopped), apply, finish)
		k.types("the apply again", c[0], 0)
		k.opens(applyOpenDerive)
		text := k.types(unmeasured, c[1], 1)
		if n := strings.Count(text, "DECIDE "); n != 1 {
			t.Errorf("%d rows hold the finish, want the one:\n%s", n, text)
		}
		rows := k.rows(text)
		if strings.Contains(rows, "\t"+stopped+"\t") {
			t.Errorf("the apply again did not end what was stopped: %s", rows)
		}
		c = k.printed(unmeasured, rowOf(t, rows, unmeasured), apply, finish)
		k.types("the apply once more", c[0], 0)
		k.types("the finish", c[1], 0)
		k.delivers("then", finish[1:])
	})
	t.Run("a template's prose, and the settings", func(t *testing.T) {
		basetest.Beside(t)
		const prose, was = "templates/CLAUDE.md.template", `{"aiDlcModels": {"A": "1"}}` + "\n"
		k := newNewerKit(t)
		k.at(k.typedRelease(classifyFiles{prose: "one\n", settingsTemplatePath: was},
			classifyFiles{prose: "one\ntwo\n", settingsTemplatePath: `{"aiDlcModels": {"A": "1", "B": "2"}}` + "\n"}), k.b)
		put(t, k.w.Root, "CLAUDE.md", "one\nmine\n")
		put(t, k.w.Root, settingsPath, was)
		k.commit()
		finish := []string{PullFinishVerb, k.b, k.th}
		rows := k.rows(k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0))
		c := k.printed("prose", rowOf(t, rows, "template-prose-merge"), finish)[0]
		both := k.printed("settings", rowOf(t, rows, "template-json-merge"), []string{SettingsMergeVerb, "--base", k.b, "--theirs", k.th}, finish)
		early := k.types("both too early", c, 1)
		put(t, k.w.Root, "CLAUDE.md", "one\ntwo\nmine\n")
		alone := k.types("the settings too early", both[1], 1)
		if !strings.Contains(early, "CLAUDE.md") || strings.Contains(alone, "CLAUDE.md") {
			t.Errorf("the prose holds the finish until it is merged, and no longer:\n%s\nthen:\n%s", early, alone)
		}
		k.types("the settings' merge", both[0], 0)
		k.types("the finish", both[1], 0)
		k.delivers("then", finish[1:])
	})
}

// opens writes into the pull's mark that this was left open.
func (k *newerKit) opens(word string) {
	k.t.Helper()
	at := filepath.Join(k.w.Root, applyMarkerRel)
	must(k.t, os.WriteFile(at, []byte(k.read(at)+applyMarkerOpens+word+"\n"), 0o644))
}

// A record that cannot be read holds the answer about the derivations: the printed apply, once it can be read, gives it.
func TestUnreadRecordIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const code = "artifact-derivations-unscoped"
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, classifyOut+"a.md", "no block\n")
	k.commit()
	at := filepath.Join(k.w.Root, classifyOut+"a.md")
	must(t, os.Chmod(at, 0))
	apply := []string{PullApplyVerb, k.b, k.th}
	r, err := ClassifyOpen(k.w, k.clone(), k.b, k.th, k.w.Root)
	must(t, err)
	joined, err := ClassifyJoin(k.w, r)
	must(t, err)
	rows, _ := applyDeriveJudge(applyDeriveAsk{Dist: k.clone(), Root: k.w.Root, Base: k.b, Theirs: k.th, Log: "L.md"}, joined, applyDeriveSaid{Exit: 2, Stdout: []byte("REFUSED\tjoin\ts\n")}, nil)
	i := slices.IndexFunc(rows, func(x ApplyRow) bool { return x.Code == code })
	if i < 0 {
		t.Fatalf("%+v", rows)
	}
	c := k.printed("not read", rows[i].Detail, []string{"ai-dlc sprint id"}, apply)[1]
	must(t, os.Chmod(at, 0o644))
	if text := k.rows(k.types("the apply", c, 0)); strings.Contains(text, code) {
		t.Error(text)
	}
}

// A file that holds no value of setup's cannot be compared: the refusal names the detector's own command, and that reaches the detector,
// which here has no file to compare and says so.
func TestSitesAskAloneIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	r, err := ClassifyOpen(k.w, k.clone(), k.b, k.th, k.w.Root)
	must(t, err)
	a := ClassifySiteFile(k.w, r, "core/team-roles/tea.md", k.b)
	if len(a.Refusals) == 0 {
		t.Fatalf("%+v", a)
	}
	c := k.printed("refused", "`"+a.Refusals[0].Next+"`", []string{ClassifyVerb, "--only", classifySitesDetector, "--base", k.b, "--theirs", k.th, "--dist", k.clone()})[0]
	if out := k.types("asked alone", c, 2); !strings.Contains(out, "DETECTOR\t"+classifySitesDetector+"\t") || !strings.Contains(out, "none-compared") {
		t.Error(out)
	}
}

// The line said before git moves the project, for a program that no longer starts, gives the whole Go tree back.
func TestSelfupWholeIsFollowed(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.bystanders()
	x.ready()
	at := x.place(incomingGo)
	x.stopped(func() {
		x.put(at+"/a/f.go", "package a // n")
		must(t, os.Remove(filepath.Join(x.w.Root, at, "a/gone.go")))
	})
	note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
	must(t, err)
	line := lineOf(t, x.c.Stderr(), "git restore ")
	var may []string
	for _, name := range strings.Fields(x.git("diff", "--name-only", "--no-renames", x.head, note.Commit, "--", at) + "\n" + at + "/a/f.go " + at + "/a/gone.go") {
		may = append(may, name, "index:"+name)
	}
	if got := (typedProject{t: t, w: x.w}).line(line, may...); got.Exit != 0 {
		t.Fatalf("%s: exit %d %s", line, got.Exit, got.Stderr)
	}
	if got := x.git("diff", "--name-only", note.Commit, "--", at) + x.git("ls-files", "--others", "--", at); got != "" {
		t.Errorf("the Go tree is not the release's: %s", got)
	}
}

// bystanders gives the project the files of a user's that the kit watches, in a commit of their own.
func (x *selfupPushWorld) bystanders() {
	x.t.Helper()
	typedBystanders(x.t, x.w.Root)
	x.git("add", "--", typedBy)
	x.git("commit", "-qm", "others")
	x.head = x.git("rev-parse", "HEAD")
}

// A mark that a pull from another base than the stamp's left: the finish names the apply that tells the merges between the two.
func TestFinishOfAnotherBaseIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.th)
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.b, k.drops })
	pair := []string{k.th, k.drops}
	text := k.types("held", append([]string{PullFinishVerb}, pair...), 1)
	if !strings.Contains(text, "restamp-base-mismatch") {
		t.Fatal(text)
	}
	k.types("the apply", k.printed("held", text, append([]string{PullApplyVerb}, pair...))[0], 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	k.delivers("then", pair)
}

// typedNoPaths takes the place kept for the files off the one `pull record` that text prints; without that place the command is wrong.
func typedNoPaths(t *testing.T, text string) string {
	t.Helper()
	const place = " -- <path>...`"
	if strings.Count(text, place) != 1 {
		t.Fatalf("no place for the files, or more than one: %s", text)
	}
	return strings.Replace(text, place, "`", 1)
}

// The two commands that `pull apply` never gets to print, because its own check answers first, each end the question.
func TestFlightIsFollowed(t *testing.T) {
	basetest.Beside(t)
	run := func(k *newerKit, base string) (ApplyReport, error) {
		return ApplyRun(k.w, ApplyRequest{Dist: DistOpen(k.w, k.clone()), Base: base, Theirs: k.drops})
	}
	t.Run("another base than the stamp's", func(t *testing.T) {
		k := newNewerKit(t)
		k.at(k.now, k.th)
		_, err := run(k, k.b)
		if err == nil || !strings.Contains(err.Error(), "this pull starts at") {
			t.Fatal(err)
		}
		k.types("the apply", k.printed("refused", err.Error(), []string{PullApplyVerb, k.th, k.drops})[0], 0)
		k.types("the finish", []string{PullFinishVerb, k.th, k.drops}, 0)
	})
	t.Run("a mark that still stands", func(t *testing.T) {
		k := newNewerKit(t)
		k.at(k.now, k.drops)
		must(t, os.Remove(k.one))
		k.commit()
		k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.th, k.drops })
		rep, err := run(k, k.th)
		if err != nil || rep.Outcome != ApplyAlreadyApplied {
			t.Fatalf("%+v %v", rep, err)
		}
		k.types("the finish", k.printed("arrived", rep.Cause, []string{PullFinishVerb, k.th, k.drops})[0], 0)
		if k.read(filepath.Join(k.w.Root, applyMarkerRel)) != "" {
			t.Error("the mark stands after it")
		}
	})
}

// The gate of the self-update, asked in a project that has no clone of the releases, names the command that makes one. After it the
// gate reads the release, and says what the one of this kit lacks.
func TestSelfupWithoutACloneIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	must(t, os.RemoveAll(pullCloneOf(t, k)))
	const none = "no clone of the releases"
	gate := []string{SelfupGateVerb, k.b, k.th, k.w.Root}
	text := k.types("no clone", gate, 2)
	if !strings.Contains(text, none) {
		t.Fatal(text)
	}
	printed := k.printed("no clone", text, []string{PullResolveVerb}, gate) // the clone, then the gate again
	k.types("the clone is made", printed[0], 0)
	if out := k.types("asked again", printed[1], 2); strings.Contains(out, none) || !strings.Contains(out, "the incoming release has no ") {
		t.Error(out)
	}
}

// releasedAgain commits a release newer than theirs that holds these files, fetches it into the project's clone, and gives its id.
func (k *newerKit) releasedAgain(files classifyFiles) string {
	k.t.Helper()
	dist := k.r.Dist.dir
	for name, text := range files {
		put(k.t, dist, name, text)
	}
	git(k.t, k.w, dist, "commit", "-qam", "a newer release")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(k.t, err)
	return git(k.t, k.w, dist, "rev-parse", "HEAD")
}

// movedRelease is a newer release by its number, and by core's section where section is not "".
func movedRelease(section string) classifyFiles {
	files := classifyFiles{"VERSION": "9.0.0\n"}
	if section != "" {
		files[typedSections] = section
	}
	return files
}

// finishRows asks of the rows about the override what a finish for theirs asks of them. It is for a clean merge that has its row after
// the apply: with no row it would say nothing.
func (k *newerKit) finishRows(theirs string) {
	k.t.Helper()
	if rows := k.overrideRows(); !strings.Contains(rows, "override-drift") {
		k.t.Fatalf("no row of a clean merge after the apply: %q", rows)
	}
	must(k.t, pullDecisionsCarried(k.r.Proj, theirs))
}

// movedKept is a project whose override of the section was merged for theirs and not stamped, with a release newer than theirs, whose
// section is as releasedAgain has it. It says the ids of its three releases.
func movedKept(body, section string, exit int) *settledKept {
	return settled(func(k *newerKit) (remote, said string) {
		k.overridden(carriedShadows, body)
		newer := k.releasedAgain(movedRelease(section))
		k.types("the merge", []string{PullMergeVerb, k.b, k.th, typedOverride}, exit)
		return "", k.b + " " + k.th + " " + newer
	})
}

var (
	movedMarked = movedKept(carriedBoth, "", 1)                // the conflict marks still stand
	movedMerged = movedKept(carriedClean, "", 0)               // a clean merge
	movedBack   = movedKept(carriedBoth, applyMergeCore[0], 1) // the newer release has not the change
)

// What became of an override that was merged before the apply is in the decisions, whichever release the update ends at. An
// update that was delivered, or a merge that was put back, leaves no row to the next one.
// Degree 4: each row's project is changed by git and by the program before the apply.
func TestOverrideDecisionOutlastsAMove(t *testing.T) {
	const hard = ".claude/skills/ai-dlc/steps/both.md"
	held := func(k *newerKit, theirs string) {
		k.t.Helper()
		k.types("the apply is held", []string{PullApplyVerb, k.b, theirs}, 1)
	}
	back := func(k *newerKit) {
		git(k.t, k.w, k.w.Root, "checkout", "--", typedOverride)
	}
	commit := func(k *newerKit) {
		git(k.t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
	}
	for _, x := range []struct {
		name, row         string
		moves             bool         // on to a newer release
		from              *settledKept // nil: the row's own clean merge, with a newer release without the change
		applied, noFinish bool         // the state has had the apply; the finish's question about the rows is asked in its place
		between           func(k *newerKit, a, b string, settle func(theirs string))
	}{
		{"one release, a conflict", "conflict-hunk", false, carriedSetApplied, true, false, nil},
		{"one release, a clean merge", "override-drift", false, carriedApplied, true, true, nil},
		{"a clean merge, then a newer one", "override-drift", true, carriedMerged, false, false, nil},
		{"settled, then a newer one", "conflict-hunk", true, carriedSettled, false, false, nil},
		{"settled, the apply held, then a newer one", "conflict-hunk", true, carriedSettled, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			at := filepath.Join(k.w.Root, hard)
			was := k.read(at)
			put(k.t, k.w.Root, hard, was+"mine\n")
			git(k.t, k.w, k.w.Root, "commit", "-qm", "mine", "--", hard)
			held(k, a)
			put(k.t, k.w.Root, hard, was)
		}},
		{"settled for the newer one", "conflict-hunk", true, movedMarked, false, false, func(_ *newerKit, _, b string, settle func(string)) { settle(b) }},
		{"settled after the newer one's apply is held", "conflict-hunk", true, movedMarked, false, false, func(k *newerKit, _, b string, settle func(string)) {
			held(k, b)
			settle(b)
		}},
		{"a clean merge taken back", "", true, movedMerged, false, false, func(k *newerKit, _, b string, _ func(string)) {
			back(k)
			k.types("the stamp", k.stamps(b, "readopt"), 0)
			commit(k)
		}},
		{"a conflict put back, and a newer one without the change", "", true, movedBack, false, false, func(k *newerKit, _, _ string, _ func(string)) { back(k) }},
		{"a clean merge put back, and a newer one without the change", "", true, nil, false, false, func(k *newerKit, _, _ string, _ func(string)) { back(k) }},
		{"a conflict, the apply held, put back, and a newer one without the change", "", true, movedBack, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			held(k, a)
			back(k)
		}},
		{"settled and committed by hand", "conflict-hunk", false, carriedSettled, false, false, func(k *newerKit, _, _ string, _ func(string)) { commit(k) }},
		{"settled, committed by hand, stamped again", "conflict-hunk", false, carriedSettled, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			commit(k)
			k.types("the same stamp", k.stamps(a, "readopt"), 0)
		}},
		{"the apply held, settled and committed by hand", "conflict-hunk", false, movedMarked, false, false, func(k *newerKit, a, _ string, settle func(string)) {
			held(k, a)
			settle(a)
			commit(k)
		}},
		{"one release, a conflict taken back and stamped, as if settled with the own side", "conflict-hunk", false, movedMarked, false, false, func(k *newerKit, a, _ string, _ func(string)) { k.takenBack(a) }},
		{"one release, the apply held, a clean merge taken back and stamped", "", false, movedMerged, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			held(k, a)
			k.takenBack(a)
		}},
		{"one release, the apply held, a clean merge, then retired", "", false, movedMerged, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			held(k, a)
			k.types("the way out", k.stamps(a, "retire"), 0)
		}},
		{"delivered, then a newer one", "", true, carriedSetApplied, false, false, func(k *newerKit, a, _ string, _ func(string)) {
			k.types("its finish", []string{PullFinishVerb, k.b, a}, 0)
			k.commit()
			put(k.t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", a+"\n")
			k.b = a
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			var k *newerKit
			var b string
			if x.from != nil {
				k, b = carriedKit(t, x.from)
			} else {
				k = newOverrideKit(t, carriedShadows, carriedClean)
				b = k.releasedAgain(movedRelease(applyMergeCore[0]))
				k.types("the merge", []string{PullMergeVerb, k.b, k.th, typedOverride}, 0)
			}
			a, from := k.th, k.b
			if x.between != nil {
				x.between(k, a, b, func(theirs string) {
					put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: from}, carriedShadows)+"\n## One\n\nalpha\nbeta\ngamma\n"+carriedLine+"\n")
					k.types("the stamp", k.stamps(theirs, "readopt"), 0)
				})
			}
			if x.moves {
				a = b
			}
			if !x.applied {
				k.types("the apply", []string{PullApplyVerb, k.b, a}, 0)
			}
			// The finish drops a clean merge's row that the apply should not have left, and would hide it.
			if got := k.overrideRows(); x.row == "" && got != "" {
				t.Errorf("after the apply the rows about the override are %q", got)
			}
			if x.noFinish {
				k.finishRows(a)
			} else {
				k.types("the finish", []string{PullFinishVerb, k.b, a}, 0)
			}
			if got := k.overrideRows(); got != x.row {
				t.Errorf("the rows about the override are %q, not %q", got, x.row)
			}
		})
	}
}

// changedAgain is a newer release that changes the section once more.
var changedAgain = classifyFiles{typedSections: strings.Replace(applyMergeCore[1], "delta, now more", "delta, now more again", 1)}

// changedKept is a project whose override of the section was merged and stamped for theirs, with a release newer than theirs that
// changes the section again; where finished is true the update to theirs is applied and finished. It says the ids of its three releases.
func changedKept(body, line string, finished bool) *settledKept {
	return settled(func(k *newerKit) (remote, said string) {
		k.overridden(carriedShadows, body)
		newer := k.releasedAgain(changedAgain)
		k.overrideMerged(k.th, line)
		if finished {
			k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
			k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
		}
		return "", k.b + " " + k.th + " " + newer
	})
}

var (
	changedMerged   = changedKept(carriedClean, "", false)
	changedSettled  = changedKept(carriedBoth, carriedLine, false)
	changedFinished = changedKept(carriedClean, "", true)
)

// An override that is merged for one release and again for the next has the rows of the merges that are not committed yet, and no
// other: not those of an update that was committed, nor of a merge that was taken back or whose override is gone.
// Degree 4: each row's project is changed by git and by the program between runs of the program.
func TestOverrideMergedTwice(t *testing.T) {
	const both, clean = "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n", "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta\n"
	const hunk, drift = "conflict-hunk", "override-drift"
	for _, x := range []struct {
		name, body, way, rows string
		from                  *settledKept // nil: the row makes its project
		noFinish              bool         // the finish's question about the rows is asked in its place
	}{
		{"merged, committed, merged", clean, "committed", drift, changedFinished, false},
		{"settled, committed, settled", both, "committed", hunk, changedSettled, false},
		{"merged, committed, edited, settled", clean, "edited", hunk, changedFinished, false},
		{"merged twice, nothing committed", clean, "open", drift + " " + drift, changedMerged, false},
		{"settled twice, nothing committed", both, "open", hunk + " " + hunk, changedSettled, false},
		{"merged and committed by hand, twice", clean, "open, by hand", drift + " " + drift, changedMerged, true},
		{"settled and committed by hand, twice", both, "open, by hand", hunk + " " + hunk, changedSettled, false},
		{"merged, put back, merged", clean, "put back", drift, carriedMerged, true},
		{"merged, then retired", clean, "retired", "", carriedMerged, false},
		{"the apply held, merged, then retired and committed by hand", clean, "retired, by hand", "", carriedHeld, false},
		{"settled, put back, edited, settled", both, "put back, edited", hunk, carriedSettled, false},
		{"the apply held, then merged", clean, "held", drift, carriedHeld, true},
		{"the apply held, then merged and committed by hand", clean, "held, by hand", drift, carriedHeld, true},
		{"never committed, merged", clean, "own", "", overriddenKept, false},
		{"never committed, the apply held, merged", clean, "own, held", "", overriddenKept, false},
		{"the override of a registered edit, merged", clean, "registered", drift, overriddenKept, false},
		{"retired, with a row of the session's own", clean, "noted", drift, overriddenKept, false},
		{"the marks committed, then settled", both, "marks", hunk, nil, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			var k *newerKit
			var b string
			if x.from != nil {
				k, b = carriedKit(t, x.from)
			} else {
				k = newOverrideKit(t, carriedShadows, x.body)
				b = k.releasedAgain(changedAgain)
			}
			a, first, at := k.th, k.b, filepath.Join(k.w.Root, typedOverride)
			merge := func(from, theirs, line string) {
				t.Helper()
				r, _, _ := k.run(k.verb([]string{PullMergeVerb, from, theirs, typedOverride}))
				if marks := len(applyMarkLines([]byte(k.read(at)), nil)) > 0; marks != (r.Exit == 1) || r.Exit > 1 {
					t.Fatalf("the merge: exit %d, marks %v", r.Exit, marks)
				} else if marks && line != "" {
					put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: first}, "steps/a.md#One")+"\n## One\n\nalpha\nbeta\ngamma\n"+line+"\n")
				}
				if line != "" {
					k.types("the stamp", k.stamps(theirs, "readopt"), 0)
				}
			}
			ends := func(from, theirs string) {
				t.Helper()
				k.types("the apply", []string{PullApplyVerb, from, theirs}, 0)
				if x.noFinish {
					k.finishRows(theirs)
				} else {
					k.types("the finish", []string{PullFinishVerb, from, theirs}, 0)
				}
			}
			switch x.way {
			case "marks":
				merge(first, a, "")
				git(t, k.w, k.w.Root, "commit", "-qm", "marks", "--", typedOverride)
				k.types("the apply is held", []string{PullApplyVerb, first, b}, 1)
				put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: first}, "steps/a.md#One")+"\n## One\n\nalpha\nbeta\ngamma\ndelta, ours and more\n")
				k.types("the stamp", k.stamps(b, "readopt"), 0)
				ends(first, b)
			case "retired", "retired, by hand":
				k.types("the way out", k.stamps(a, "retire"), 0)
				if x.way != "retired" {
					git(t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
				}
				ends(first, a)
			case "held", "held, by hand":
				if x.way != "held" {
					git(t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
				}
				ends(first, a)
			case "registered":
				const core = ".claude/skills/ai-dlc/steps/a.md"
				must(t, os.Remove(at))
				put(t, k.w.Root, core, strings.Replace(applyMergeCore[0], "alpha", "alpha, ours", 1))
				k.commit()
				k.types("the edit holds the apply", []string{PullApplyVerb, first, a}, 1)
				k.types("the registration", []string{PullRegisterDriftVerb, first, a, "skills/ai-dlc/steps/a.md"}, 0)
				k.types("its override holds the apply", []string{PullApplyVerb, first, a}, 1)
				made, err := filepath.Glob(filepath.Join(k.w.Root, applyOverridesRel, "*.md"))
				must(t, err)
				if len(made) != 1 {
					t.Fatalf("the overrides: %q", made)
				}
				x := applyOverridesRel + filepath.Base(made[0])
				k.types("the merge", []string{PullMergeVerb, first, a, x}, 0)
				k.types("the stamp", []string{ApplyReadoptStampVerb, "--theirs", a, x, "readopt"}, 0)
				ends(first, a)
			case "noted":
				k.types("the apply is held", []string{PullApplyVerb, first, a}, 1)
				k.types("the way out", k.stamps(a, "retire"), 0)
				line, err := ApplyDecisionLine(ApplyDecision{Kind: drift, Path: typedOverride, Digest: "-", Decider: "model", Verdict: "retired", Evidence: "core says it now"})
				must(t, err)
				rows := ApplyDecisionHead + "\n" + line + "\n"
				put(t, k.w.Root, KeyDecisionsRel, rows)
				ends(first, a)
			case "own", "own, held":
				git(t, k.w, k.w.Root, "rm", "-q", "--cached", "--", typedOverride)
				git(t, k.w, k.w.Root, "commit", "-qm", "not committed yet")
				if x.way != "own" {
					k.types("the apply is held", []string{PullApplyVerb, first, a}, 1)
				}
				merge(first, a, "delta, ours and more")
				ends(first, a)
			case "put back", "put back, edited":
				git(t, k.w, k.w.Root, "checkout", "--", typedOverride)
				if x.way != "put back" {
					put(t, k.w.Root, typedOverride, strings.Replace(k.read(at), "delta, ours", "delta, ours anew", 1))
					k.commit()
				}
				merge(first, a, "delta, ours and more")
				ends(first, a)
			case "open", "open, by hand":
				if x.way != "open" {
					git(t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
				}
				merge(first, b, "delta, ours and more again")
				if x.way != "open" {
					git(t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
				}
				ends(first, b)
			default: // the merge for theirs is in the kept project
				if x.from != changedFinished {
					ends(first, a)
				}
				if x.way == "edited" {
					put(t, k.w.Root, typedOverride, strings.Replace(k.read(at), "delta, now more", "delta, mine", 1))
				}
				k.commit()
				put(t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", a+"\n")
				merge(a, b, "delta, ours and more again")
				ends(a, b)
			}
			if got := k.overrideRows(); got != x.rows {
				t.Errorf("the rows about the override are %q, not %q", got, x.rows)
			}
		})
	}
}

// takenBack puts the override back as it was, and keeps it so by a stamp and a commit.
func (k *newerKit) takenBack(theirs string) {
	k.t.Helper()
	git(k.t, k.w, k.w.Root, "checkout", "--", typedOverride)
	k.types("the stamp", k.stamps(theirs, "reaffirm", "--note", "it stands"), 0)
	git(k.t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride)
}

// overrideRows is the kinds of the decisions about an override, in their order.
func (k *newerKit) overrideRows() string {
	k.t.Helper()
	var rows []string
	for _, l := range strings.Split(k.read(filepath.Join(k.w.Root, KeyDecisionsRel)), "\n") {
		if d, ok := ApplyDecisionParse(l); ok && (d.Kind == "override-drift" || d.Kind == "conflict-hunk") {
			rows = append(rows, d.Kind)
		}
	}
	return strings.Join(rows, " ")
}

// finishedBareKept is a project with the update applied and finished, and no remote. It says the mark that the finish took away.
var finishedBareKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	said = k.read(filepath.Join(k.w.Root, applyMarkerRel))
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	return "", said
})

// A finish was stopped after it had stamped, so the mark stands, and something of the update is not done. Every command that is printed
// names the base of the mark, a row that names an apply says how the stamp comes back first, and the way on ends with the update whole.
// Degree 4: a copy of a kept project that git and the program change between runs of the program.
func TestFinishStampedAndMarkedIsFollowed(t *testing.T) {
	const plain, goFile = ".claude/skills/ai-dlc/steps/plain.md", "scripts/ai-dlc/go/a.go"
	for _, c := range []struct{ name, code, file, old, now string }{
		{"not committed", "finish-unapplied", plain, "plain 1\n", "plain 2\n"},
		{"committed", "finish-go-tree", goFile, "package a\n", "package a // two\n"},
		{"in no commit", "finish-template-unscanned", plain, "plain 2\n", "plain 2\n"},
		{"another stamp in the commit", "finish-go-tree", goFile, "package a\n", "package a // two\n"},
		{"stopped before its end", "finish-apply-stopped", plain, "plain 2\n", "plain 2\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			k, _, mark := finishedBareKept.kit(t)
			dist := k.r.Dist.dir
			pair := []string{k.b, k.th}
			apply, finish := append([]string{PullApplyVerb}, pair...), append([]string{PullFinishVerb}, pair...)
			back := "git checkout HEAD -- " + StampRel
			switch c.name {
			case "committed":
				k.commit()
				was := git(t, k.w, k.w.Root, "rev-parse", "HEAD") + "^:" + StampRel
				back = "git cat-file -e " + was + " && git show " + was + " > " + StampRel
			case "stopped before its end":
				mark += applyMarkerOpens + applyOpenApply + "\n"
			case "another stamp in the commit":
				now := k.read(filepath.Join(k.w.Root, StampRel))
				put(t, k.w.Root, StampRel, "version: 1.0.0\ncommit: "+k.side+"\nupstream: "+dist+"\n")
				git(t, k.w, k.w.Root, "commit", "-qm", "another stamp", "--", StampRel)
				put(t, k.w.Root, StampRel, now)
				back = ""
			case "in no commit":
				git(t, k.w, k.w.Root, "checkout", "-q", "--orphan", "anew")
				k.commit()
				back = ""
				_, rest, ok := strings.Cut(mark, "template-hashes: ")
				line, _, _ := strings.Cut(rest, "\n")
				if !ok {
					t.Fatal(mark)
				}
				mark = strings.Replace(mark, "template-hashes: "+line+"\n", "template-hashes: "+applyMarkerNoScan+"\n", 1)
			}
			put(t, k.w.Root, applyMarkerRel, mark)
			put(t, k.w.Root, c.file, c.old)

			k.printed("the apply is refused", k.types("the apply is refused", apply, 1), finish)
			same := k.rows(k.types("the stamp's release as the base", []string{PullFinishVerb, k.th, k.th}, 1))
			k.printed("the base", rowOf(t, same, "finish-base-unverified"), finish)
			row := rowOf(t, k.rows(k.types("held", finish, 1)), c.code)
			k.printed("held", row, apply, finish)
			if back != "" {
				k.line("held", row, back, StampRel, "index:"+StampRel)
			} else {
				if !strings.Contains(row, "` (first put "+k.b+" back into the `commit:` line of "+StampRel+")") {
					t.Fatal(row)
				}
				lines := strings.Split(k.read(filepath.Join(k.w.Root, StampRel)), "\n")
				for i, l := range lines {
					if strings.HasPrefix(l, "commit: ") {
						lines[i] = "commit: " + k.b
					}
				}
				put(t, k.w.Root, StampRel, strings.Join(lines, "\n"))
			}
			k.types("the apply again", apply, 0)
			k.types("the finish again", finish, 0)
			if got := k.read(filepath.Join(k.w.Root, c.file)); got != c.now || k.read(filepath.Join(k.w.Root, applyMarkerRel)) != "" {
				t.Errorf("%s is %q, want %q", c.file, got, c.now)
			}
		})
	}
}

// The next release's apply does not go over such a mark, and the finish that it names ends it. A base that the clone does not give is no pass.
func TestLaterApplyKeepsAStoppedFinish(t *testing.T) {
	basetest.Beside(t)
	const plain = ".claude/skills/ai-dlc/steps/plain.md"
	k := newNewerKit(t) // it commits to the release
	k.at(k.from, k.b)
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	finish, later := []string{PullFinishVerb, k.b, k.th}, []string{PullApplyVerb, k.th, k.drops}
	mark := k.read(filepath.Join(k.w.Root, applyMarkerRel))
	k.types("the finish", finish, 0)
	put(t, k.w.Root, applyMarkerRel, strings.Replace(mark, k.b, strings.Repeat("1", 40), 1))
	if out := k.types("a base that is not known", finish, 2); !strings.Contains(out, "this clone does not give") {
		t.Error(out)
	}
	put(t, k.w.Root, applyMarkerRel, mark)
	put(t, k.w.Root, plain, "plain 1\n")
	// One release changes core's files, the other none that a pull writes.
	dist := k.r.Dist.dir
	git(t, k.w, dist, "checkout", "-q", "--detach", k.th)
	put(t, dist, "docs/only.md", "outside core\n")
	git(t, k.w, dist, "add", "-A")
	git(t, k.w, dist, "commit", "-qm", "outside core")
	outside := git(t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist, Refs: []string{outside}})
	must(t, err)
	for _, theirs := range []string{k.drops, outside} {
		text := k.types("the next apply", []string{PullApplyVerb, k.th, theirs}, 1)
		if !strings.Contains(text, "REFUSED apply-pull-unfinished rc=1") || k.read(filepath.Join(k.w.Root, applyMarkerRel)) != mark {
			t.Errorf("to %s: %s", theirs, text)
		}
		_, told, _ := strings.Cut(text, "so whether all of it was written is not known")
		k.printed("the next apply", told, finish)
	}
	over := k.rows(k.types("the next finish", []string{PullFinishVerb, k.th, outside}, 1))
	past := k.printed("the next finish", rowOf(t, over, "finish-base-unverified"), []string{PullFinishVerb, k.b, outside})[0]
	k.types("a file is not the release's", finish, 1)
	put(t, k.w.Root, plain, "plain 2\n")
	// The report is the first release's, so the later one's finish asks for its apply, and that one names the finish that ends the first.
	gone := rowOf(t, k.rows(k.types("the finish to the later release", past, 1)), "finish-report-gone")
	stamp := k.read(filepath.Join(k.w.Root, StampRel))
	k.line("the finish to the later release", gone, "git checkout HEAD -- "+StampRel, StampRel, "index:"+StampRel)
	text := k.types("the apply to the later release", k.printed("the finish to the later release", gone, []string{PullApplyVerb, k.b, outside}, past)[0], 1)
	if !strings.Contains(text, "REFUSED apply-pull-unfinished rc=1") {
		t.Error(text)
	}
	_, told, _ := strings.Cut(text, "End it (")
	told, _, _ = strings.Cut(told, "), or ")
	k.printed("the apply to the later release", told, finish, append([]string{PullDeliverVerb}, finish[1:]...))
	put(t, k.w.Root, StampRel, stamp)
	k.types("the finish as it was named", finish, 0)
	k.delivers("the delivery", finish[1:])
	git(t, k.w, k.w.Root, "checkout", "-q", "-b", "work") // the refusal's other way: the branch the work goes to, with the update in it
	k.types("the next apply", later, 0)
}
