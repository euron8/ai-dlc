package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullGathered is what the project holds of this pull now.
type pullGathered struct {
	Theirs    string
	Begun     bool // the snapshot is this theirs's; without one every changed file is the pull's
	Now       []pullStatusRow
	Named     pullNamed
	Overrides pullOverridden
	Selected  pullSelected
	State     []string // nil: not known, and StateWhy says why
	StateWhy  error
	Ledgers   map[string]bool
	Shipped   map[string]bool // changed when the pull began, and now what the release ships: the pull's, whole
}

// pullGather reads it. It writes nothing but objects, and every record it cannot read is an error. more are paths that a
// record of the pull is about to name.
func pullGather(w base.World, p Proj, gitDir string, snap pullSnapshot, pair pullPair, always []string, more ...string) (pullGathered, error) {
	g := pullGathered{Theirs: pair.theirs, Begun: snap.Theirs == pair.theirs}
	fail := func(what string, err error) (pullGathered, error) {
		return pullGathered{}, fmt.Errorf("%s: %w", what, err)
	}
	var err error
	if g.Now, err = pullStatusNow(p, false); err != nil {
		return pullGathered{}, err
	}
	// The project may lack the declaration, or hold one this program cannot read: the state is then not told apart, and that is said.
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		g.StateWhy = err
	} else {
		g.State, g.Ledgers = pullStateOf(schema)
	}
	if !g.Begun {
		g.Named = pullNames(always, nil, nil)
		g.Selected = pullSelect(pullSelectIn{Now: g.Now, Keep: g.Named.Keep, State: g.State, Leftover: ApplyGoSiblings()})
		return g, nil
	}
	lines, err := pullRunLines(w, gitDir, snap.Run)
	if err != nil {
		return pullGathered{}, err
	}
	text, _, err := p.Read(KeyDecisionsRel)
	if err != nil {
		return fail(KeyDecisionsRel, err)
	}
	if _, err := pullDecisionPaths(text); err != nil {
		return fail(KeyDecisionsRel, err)
	}
	named := slices.Clone(more)
	for _, l := range strings.Split(string(text), "\n") {
		d, ok := ApplyDecisionParse(l)
		if !ok || l == ApplyDecisionHead {
			continue
		}
		if d.Verdict == applyKeptWord {
			if stands, err := pullStands(p, applyUnshown(d.Path)); err != nil {
				return pullGathered{}, err
			} else if stands {
				continue
			}
		}
		named = append(named, applyUnshown(d.Path))
	}
	asks, err := KeyLedgerRead(p)
	if err != nil {
		return fail("the questions of this pull", err)
	}
	for _, a := range asks {
		if a.Family == applyDropFamily || a.Family == applyUnknownFamily {
			at := ApplyAsk{Family: a.Family, Path: applyUnshown(a.Path)}.place()
			if stands, err := pullStands(p, at); err != nil {
				return pullGathered{}, err
			} else if stands {
				continue
			}
		}
		named = append(named, applyUnshown(a.Path))
	}
	g.Named = pullNames(always, pullRowsOf(lines), named)
	side, err := pullOverridesRead(w, gitDir, snap)
	if err != nil {
		return pullGathered{}, err
	}
	if g.Overrides, err = pullOverrides(p, snap, side, g.Now); err != nil {
		return pullGathered{}, err
	}
	for path := range g.Overrides.Take {
		g.Named.Keep[path] = true
	}
	if g.Shipped, err = pullShippedNow(w, p, pair, snap.Rows, g.Now); err != nil {
		return pullGathered{}, err
	}
	for path := range g.Shipped {
		g.Named.Keep[path] = true
	}
	ignored, err := pullIgnoredThen(w, gitDir, snap)
	if err != nil {
		return pullGathered{}, err
	}
	g.Selected = pullSelect(pullSelectIn{Before: snap.Rows, Now: g.Now, Keep: g.Named.Keep, Hold: g.Overrides.Hold,
		State: g.State, Ignored: ignored, Leftover: ApplyGoSiblings()})
	return g, nil
}

// pullIgnoredThen is what git ignored when the pull began, none when the record is not of this snapshot.
func pullIgnoredThen(w base.World, gitDir string, snap pullSnapshot) ([]string, error) {
	path := pullRunsFile(gitDir, "dirty-snapshot.ignored")
	text, there, err := pullReadThere(w, path)
	if err != nil || !there {
		return nil, err
	}
	r, err := pullIgnoredRecord(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	if r.Theirs != snap.Theirs || r.Run != snap.Run {
		return nil, nil
	}
	return r.Paths, nil
}

// own is what the questions about the pull's writes are asked of. named are the paths of the record so far.
func (g pullGathered) own(snap pullSnapshot, named []pullWrite) pullOwnIn {
	in := pullOwnIn{Take: g.Selected.Take, Except: map[string]bool{applyMarkerRel: true}, Begun: g.Begun,
		Before: snap.Rows, Named: map[string]bool{}, Keep: g.Named.Keep, State: g.State}
	for p, strong := range g.Named.Strong {
		in.Except[p] = in.Except[p] || strong
	}
	for p := range g.Ledgers {
		in.Except[p] = true
	}
	for _, r := range named {
		in.Named[r.Path] = true
	}
	return in
}

// pullStands says whether a file that the release gives up is still there. The update wrote nothing in it, so none of it is the
// update's to commit; once it is gone, that it went is.
func pullStands(p Proj, at string) (bool, error) {
	_, there, err := p.Lstat(at)
	return there, err
}
