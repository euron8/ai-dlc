package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The forms of the pull that a row's remedy names. They belong to the driver of the pull.
const (
	applyNextApply  = "pull apply"
	applyNextFinish = "pull finish"
	applyNextMerge  = "pull merge"
)

// The layer statuses that give work. Every other one is in the report alone.
const (
	applyLayerMoved      = "HARD-OVERRIDE-DRIFT-SECTION"
	applyLayerSuperseded = "OVERRIDE-SUPERSEDED"
	applyLayerHook       = "EXTENSION-HOOK-DRIFT"
	applyLayerTitle      = "EXTENSION-TITLE-MATCHES-CORE"
)

const applyLayersRel = ".claude/skills/ai-dlc/"

// applyForms is the two commits as the caller named them, for the commands that rows print.
type applyForms struct {
	Base, Theirs string
	Carried      bool   // this pull carries the machinery slice, which its apply and its finish are told by a flag
	Back         string // how the stamp is put back, where it names theirs already and an apply would be refused
}

// applyCarriedHint follows the finish or the apply of a pull where nothing says whether that pull was carried.
const applyCarriedHint = " (with " + pullCarriedFlag + ", if the pull was applied with it)"

// next is a form of the pull, whole.
func (r applyForms) next(form string, more ...string) string {
	if r.Back != "" && form == applyNextApply {
		back := r.Back
		r.Back = ""
		if back[0] != '`' { // no command, so it does not follow a "run"
			return r.next(form, more...) + " (first " + back + ")"
		}
		return back + ", then " + r.next(form, more...)
	}
	args := append([]string{r.Base, r.Theirs}, more...)
	if r.Carried && (form == applyNextApply || form == applyNextFinish) {
		args = append([]string{pullCarriedFlag}, args...)
	}
	return "`" + NextStep(form, args...) + "`"
}

// applyLayerRows is the work that the project's overrides and extensions owe.
func applyLayerRows(layers []ClassifyLayer, refs applyForms) (rows []ApplyRow) {
	say := func(kind, code string, l ClassifyLayer, format string, args ...any) {
		rows = append(rows, ApplyRow{Kind: kind, Code: code, Subject: base.ShownName(l.Entry), Detail: applyOneLine(fmt.Sprintf(format, args...))})
	}
	var moved []string
	for _, l := range layers {
		if l.Status != applyLayerMoved || slices.Contains(moved, l.Entry) {
			continue
		}
		moved = append(moved, l.Entry)
		say(ApplyWorklist, "override-readopt", l, "merge the core section that moved into this override with %s, then %s; where the release's section only points to the rule elsewhere both refuse, and %s takes the override away",
			refs.next(applyNextMerge, l.Entry), applyReadoptStep("readopt", refs.Theirs, l.Entry), applyReadoptStep("retire", refs.Theirs, l.Entry))
	}
	for _, l := range layers {
		if l.Status == applyLayerSuperseded {
			applySupersededRows(say, l, slices.Contains(moved, l.Entry), refs)
		}
	}
	for _, l := range layers {
		if l.Status != applyLayerHook {
			continue
		}
		switch l.Verdict {
		case "":
			say(ApplyWorklist, "extension-reread", l, "its core file changed; read this entry again beside the new core text and record a verdict: %s, contradicts-core or retire", ClassifyKeepVerdict)
		case ClassifyKeepVerdict:
			say(ApplyNote, "extension-adjudicated", l, "its core file changed, and the project has recorded the verdict %s for this entry and that text; nothing is owed until either changes", l.Verdict)
		case "retire":
			say(ApplyNote, "extension-retire", l, "the project has recorded the verdict retire: delete the entry, or cut the retired section from it; no later pull says so again while both texts stand")
		case "contradicts-core":
			say(ApplyNote, "extension-contradicts-core", l, "the project has recorded the verdict contradicts-core: an extension may only add, so make it an override with a base_sha, or change it so that it adds; no later pull says so again while both texts stand")
		default:
			say(ApplyNote, "extension-adjudicated-unrouted", l, "its core file changed, and the recorded verdict %s is none this release knows; it is not taken for %s: check it against the register's schema", base.ShownName(l.Verdict), ClassifyKeepVerdict)
		}
	}
	for _, l := range layers {
		if l.Status == applyLayerTitle {
			say(ApplyWorklist, "extension-title-match", l, "%s", l.Detail)
		}
	}
	return rows
}

// applySupersededRows is the steps that take away what core now provides. Every key is written before the entry
// goes: the other order brings the narrow core rule back over records that break it.
func applySupersededRows(say func(kind, code string, l ClassifyLayer, format string, args ...any), l ClassifyLayer, moved bool, refs applyForms) {
	if l.Verdict == ClassifyKeepVerdict {
		say(ApplyNote, "override-adjudicated", l, "core now provides what a section of this entry was written for, and the project has recorded the verdict %s for exactly this; no step to retire it is given, for it would undo that decision", l.Verdict)
		return
	}
	last := applyReadoptStep("retire", refs.Theirs, l.Entry)
	if l.RetireAnchor != "" {
		last = "remove `" + l.RetireAnchor + "` from the entry's shadows: and leave its other anchors as they are; do not retire the entry, which would delete them too"
	} else if moved {
		say(ApplyNote, "override-readopt-subsumed", l, "the override-readopt row of this entry must not be done: core also provides what the entry was written for, so only the retirement below is owed")
	}
	if l.Verdict != "" {
		last += " (the project recorded the verdict " + base.ShownName(l.Verdict) + ", which this carries out)"
	}
	n := len(l.ReplacesWith)
	for i, key := range l.ReplacesWith {
		say(ApplyWorklist, "override-retire", l, "%d/%d ATOMIC: write %s into the env block of %s, its value as override_supersessions in layer-contract.yaml derives it", i+1, n+1, base.ShownName(key), settingsPath)
	}
	if n > 0 {
		say(ApplyWorklist, "override-retire", l, "%d/%d ATOMIC: %s. In one commit with the other %d step(s) of this sequence, and nothing else", n+1, n+1, last, n)
		return
	}
	say(ApplyWorklist, "override-retire", l, "core now provides this: %s. %s", last, l.Detail)
}

func applyReadoptStep(how, theirs, entry string) string {
	return "`" + NextStep(ApplyReadoptStampVerb, "--theirs", theirs, entry, how) + "`"
}

// applyOneLine is text that a row's detail may hold: every line end and tab a blank, and any other control
// character shown.
func applyOneLine(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\t", " ").Replace(s)
	if applyControl(s) || !strings.Contains(base.ShownName(s), s) {
		return base.ShownName(s)
	}
	return s
}
