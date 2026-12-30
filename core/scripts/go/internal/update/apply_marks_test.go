package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyMarkLines(t *testing.T) {
	const both = "a\n<<<<<<< ours\nx\n=======\ny\n>>>>>>> theirs\nz"
	for _, c := range []struct {
		name, text, was string
		want            []int
	}{
		{"a conflict", both, "a\n", []int{2, 6}},
		{"its end alone", "a\n>>>>>>> theirs\n", "", []int{2}},
		{"the project's own, committed", both, both, nil},
		{"one more than its own", both + "\n<<<<<<< b\n", both, []int{8}},
		{"a line of a heading", "Title\n=======\n", "", nil},
		{"inside a line, and with no label", " <<<<<<< a\nsee >>>>>>> b\n<<<<<<<\n", "", nil},
	} {
		if got := applyMarkLines([]byte(c.text), []byte(c.was)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// mergeOwedKept is an applied update that left the project's own one.sh to be merged.
var mergeOwedKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	put(k.t, k.w.Root, pullScripts+"one.sh", "one mine\n")
	k.commit()
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	return remote, ""
})

// The marks of a conflict reach no commit of the update, whenever they come into a file that it merged.
func TestConflictMarksAreHeld(t *testing.T) {
	const marks = "<<<<<<< ours\none mine\n=======\none 2\n>>>>>>> theirs\n"
	const one = pullScripts + "one.sh"
	settled := func(k *newerKit, name, text, verb string) {
		k.t.Helper()
		if !strings.Contains(text, "line(s) 1 5 hold the marks") {
			k.t.Errorf("%s: %s", name, text)
		}
		c := k.printed(name, text, []string{verb, k.b, k.th})
		put(k.t, k.w.Root, one, "one 2 and mine\n")
		if verb == PullDeliverVerb {
			k.types("recorded", []string{PullRecordVerb, k.b, k.th, "--", one}, 0)
		}
		k.types(name+", settled", c[0], 0)
	}
	for _, when := range []string{"before the finish", "after it, and recorded"} {
		t.Run(when, func(t *testing.T) {
			basetest.Beside(t)
			k, _, _ := mergeOwedKept.kit(t)
			if when == "before the finish" {
				put(t, k.w.Root, one, marks)
				settled(k, "the finish", rowOf(t, k.rows(k.types("held", []string{PullFinishVerb, k.b, k.th}, 1)), "finish-conflict-marks"), PullFinishVerb)
				k.types("the delivery", []string{PullDeliverVerb, k.b, k.th}, 0)
			} else {
				put(t, k.w.Root, one, "one 2 and mine\n")
				k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
				put(t, k.w.Root, one, marks)
				k.types("recorded", []string{PullRecordVerb, k.b, k.th, "--", one}, 0)
				settled(k, "the delivery", k.types("held", []string{PullDeliverVerb, k.b, k.th}, 1), PullDeliverVerb)
			}
			if got := git(t, k.w, k.w.Root, "show", "HEAD:"+one); got != "one 2 and mine" {
				t.Errorf("the commit holds %q", got)
			}
		})
	}
	for _, stamp := range []string{"a stamp that tells the release", "no stamp"} {
		t.Run("a file made from a template, after the finish and recorded, "+stamp, func(t *testing.T) {
			basetest.Beside(t)
			const prose = "templates/CLAUDE.md.template"
			k := newNewerKit(t)
			k.t = t
			k.at(k.typedRelease(classifyFiles{prose: "one\n"}, classifyFiles{prose: "one 2\n"}), k.b)
			put(t, k.w.Root, "CLAUDE.md", "one\nmine\n")
			known := k.read(filepath.Join(k.w.Root, StampRel))
			if stamp == "no stamp" { // in the last commit; the apply reads the file
				must(t, os.Remove(filepath.Join(k.w.Root, StampRel)))
			}
			k.commit()
			put(t, k.w.Root, StampRel, known)
			k.github()
			k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
			put(t, k.w.Root, "CLAUDE.md", "one 2\nmine\n")
			k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
			put(t, k.w.Root, "CLAUDE.md", marks)
			k.types("recorded", []string{PullRecordVerb, k.b, k.th, "--", "CLAUDE.md"}, 0)
			if text := k.types("held", []string{PullDeliverVerb, k.b, k.th}, 1); !strings.Contains(text, "NOTE deliver-not-whole CLAUDE.md line(s) 1 5 hold the marks") {
				t.Error(text)
			}
			put(t, k.w.Root, "CLAUDE.md", "one 2\nmine\n")
			k.types("recorded again", []string{PullRecordVerb, k.b, k.th, "--", "CLAUDE.md"}, 0)
			k.types("the delivery", []string{PullDeliverVerb, k.b, k.th}, 0)
		})
	}
	t.Run("an override, after its stamp", func(t *testing.T) {
		basetest.Beside(t)
		k := newOverrideKit(t, "steps/a.md#One", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n")
		k.t = t
		k.types("the merge", []string{PullMergeVerb, k.b, k.th, typedOverride}, 1)
		text := applyMergeHead(ClassifyRefs{Base: k.b}, "steps/a.md#One") + "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours and more\n"
		put(t, k.w.Root, typedOverride, text)
		k.types("the stamp", k.stamps(k.short(k.th), "readopt"), 0)
		k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		put(t, k.w.Root, typedOverride, strings.Replace(k.read(filepath.Join(k.w.Root, typedOverride)), "delta, ours and more\n", "<<<<<<< a\ndelta\n=======\nmore\n>>>>>>> b\n", 1))
		if row := rowOf(t, k.rows(k.types("held", []string{PullFinishVerb, k.b, k.th}, 1)), "finish-conflict-marks"); !strings.Contains(row, "it's o.md") {
			t.Error(row)
		}
	})
}
