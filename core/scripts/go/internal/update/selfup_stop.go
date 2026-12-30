package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The safe stop: the newest release before the incoming one whose own self-update would pass and would bring
// machinery. Going there first puts the newer engine in place before the rest is classified.

// safeStop answers "" when there is none. It walks from the newest back and stops at the first that passes: the
// same release as judging every one and keeping the latest. With none found and a release it could not read, the
// answer is an error.
func (d *selfupDesk) safeStop() (string, error) {
	r := d.refs
	out := r.Dist.Git(nil, "rev-list", r.Base+".."+r.Theirs, "--", "VERSION")
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("the releases between the two could not be listed: %s", distSaid(out))
	}
	var unread error
	for _, c := range strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n") {
		if c == "" || c == r.Theirs {
			continue
		}
		at := *d
		at.refs.Theirs = c
		moves, err := at.movesMachinery()
		if err != nil {
			unread = fmt.Errorf("%s: %w", c, err)
		}
		if err != nil || !moves {
			continue // nothing shows that stopping there would bring an engine
		}
		rows := at.judge(true).rows
		switch selfupVerdict(rows) {
		case SelfupOK:
			return c, nil
		case SelfupUndecided:
			for _, r := range rows {
				if r.Word == selfupRowUndecided {
					unread = fmt.Errorf("%s: %s: %s", c, r.Subject, r.Text)
				}
			}
		}
	}
	return "", unread
}

func (d *selfupDesk) movesMachinery() (bool, error) {
	machinery, err := d.ask.machinery(d.refs.Dist, d.refs.Base, d.refs.Theirs)
	if err != nil {
		return false, err
	}
	in := map[string]bool{}
	for _, m := range machinery {
		in[m] = true
	}
	changed, err := d.refs.Dist.Changes(d.refs.Base, d.refs.Theirs)
	if err != nil {
		return false, err
	}
	for _, c := range changed {
		if in[c.Path] {
			return true, nil
		}
	}
	return false, nil
}

// advise is the safe-stop row beside a DEFER. The machinery counts as landed already only when the project is
// known to have edited none of it and no apply was left unfinished.
func (d *selfupDesk) advise(carry string) (string, []SelfupRow) {
	row := func(subject, format string, a ...any) []SelfupRow {
		return []SelfupRow{{selfupRowSafeStop, subject, fmt.Sprintf(format, a...)}}
	}
	stop, err := d.safeStop()
	if err != nil {
		return "", row("-", "whether an earlier release would self-update cleanly is not known: %v.", err)
	}
	if stop == "" {
		return "", row("-", "no release between the two both self-updates cleanly and brings machinery. Leave the machinery to the apply; the pull is then classified by the engine that is here now.")
	}
	name := stop
	if v, present, err := d.refs.Dist.Show(stop, "VERSION"); err == nil && present && len(base.FieldsAwk(string(v))) == 1 {
		name = base.FieldsAwk(string(v))[0]
	}
	past, err := d.refs.Dist.IsAncestor(stop, d.skill)
	if err != nil || !past || carry != "clean" {
		return stop, row(stop, "pull to %s FIRST: its self-update is clean, so the newer engine lands; then pull again for the rest.", name)
	}
	_, applying, err := d.refs.Proj.Lstat(KeyApplyingRel)
	if err != nil || applying {
		that := applyForms{Base: "<base>", Theirs: "<theirs>"}
		looked := d.w // the mark of the project that was looked at
		looked.Root = d.refs.Proj.Root()
		if m, marked, err := applyMarkerRead(looked); err == nil && marked {
			that = applyForms{Base: m.Base, Theirs: m.Theirs}
		}
		return stop, row(stop, "pull to %s FIRST. The stamp says its machinery is here already (%s), but an apply was left unfinished, so the tree may be partial: finish that apply (run %s, do what it hands back, then run %s), then run the gate again.", name, d.skill, that.next(applyNextApply)+applyCarriedHint, that.next(applyNextFinish)+applyCarriedHint)
	}
	return "", row(stop, "SPLIT BUYS NOTHING HERE: the project's machinery is at or past %s already (%s). Leave the machinery to the apply.", name, d.skill)
}
