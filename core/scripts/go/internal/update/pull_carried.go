package update

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const pullMergeRecord = "override-merges"

// pullMergeRecordEdit rewrites the record of the merges of overrides. With no change nothing is written.
func pullMergeRecordEdit(p Proj, edit func([]pullMergeRow) []pullMergeRow) error {
	unlock, err := keyHold(p, pullMergeRecord)
	if err != nil {
		return err
	}
	defer unlock()
	at, text, err := keyRead(p, pullMergeRecord)
	if err != nil {
		return err
	}
	rows, err := pullMergeRowsParse(at, text)
	if err != nil {
		return err
	}
	out, err := pullMergeRowsText(edit(rows))
	if err != nil || out == string(text) {
		return err
	}
	return p.w.FS.WriteFile(at, []byte(out), 0o644)
}

// pullMergeSettled notes the text that a conflict was settled with, which is the one that is stamped: its body, under the head that the
// override had before the merge, for a merge changes the body alone.
func pullMergeSettled(p Proj, rel string, body []byte) error {
	if _, held, err := keyRead(p, pullMergeRecord); err != nil || len(held) == 0 {
		return err
	}
	var failed error
	err := pullMergeRecordEdit(p, func(rows []pullMergeRow) []pullMergeRow {
		i := pullMergeOpen(rows, rel)
		if i < 0 {
			return rows
		}
		was, err := ovrBlob(p, rows[i].Before)
		if err != nil {
			failed = err
			return rows
		}
		o, err := applyOverrideParse(was)
		if err != nil {
			failed = err
			return rows
		}
		if after, err := ovrStore(p, append(bytes.Clone(o.Head), body...)); err != nil {
			failed = err
		} else {
			rows[i].After = after
		}
		return rows
	})
	return errors.Join(err, failed)
}

// pullMergesForget drops the merges for a release that was delivered.
func pullMergesForget(p Proj, theirs string) error {
	return pullMergeRecordEdit(p, func(rows []pullMergeRow) (out []pullMergeRow) {
		for _, r := range rows {
			if r.Theirs != theirs {
				out = append(out, r)
			}
		}
		return out
	})
}

// pullMerges answers which merges of overrides this update carries, from the texts and not from the record alone. Whatever cannot be read
// makes an answer unknown; it stops no step.
type pullMerges struct {
	p      Proj
	rows   []pullMergeRow
	before string // the commit that the last update ended with
}

// pullMergesOf reads the record. theirs is the release that this update goes to.
func pullMergesOf(p Proj, theirs string) pullMerges {
	at, text, err := keyRead(p, pullMergeRecord)
	if err != nil || len(text) == 0 {
		return pullMerges{}
	}
	m := pullMerges{p: p}
	if m.rows, err = pullMergeRowsParse(at, text); err != nil {
		return pullMerges{}
	}
	if m.before = pullLastEnd(p, theirs); m.before == "" {
		return pullMerges{}
	}
	return m
}

// pullLastEnd is the commit that last moved the stamp to a release, other than this update's own; "" for none that can be told.
func pullLastEnd(p Proj, theirs string) string {
	head, err := pullHeadStamp(p)
	if err != nil || head.Commit.Value == "" {
		return ""
	}
	if out := p.Git(nil, "rev-parse", "--is-shallow-repository"); out.Err != nil || out.Exit != 0 || strings.TrimSuffix(string(out.Stdout), "\n") != "false" {
		return "" // where the history is cut, the first commit seems to have moved it
	}
	ends := 1
	if head.names(theirs) {
		ends = 2
	}
	// Not --skip: it counts commits that change another line of the stamp too.
	out := p.Git(nil, "log", fmt.Sprintf("-%d", ends), "--format=%H", "--no-ext-diff", "--no-textconv", "-G^commit:", "--", StampRel)
	ids := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if out.Err != nil || out.Exit != 0 || len(ids) != ends || !pullIsID(ids[ends-1]) {
		return ""
	}
	return ids[ends-1]
}

// had says whether the project had the merge i before this update. One that was made after the last update ended is this one's, whatever the
// override held then.
func (m pullMerges) had(i int) pullCarriage {
	if r := m.rows[i]; r.Head != "-" {
		if out := m.p.Git(nil, "merge-base", "--is-ancestor", m.before, r.Head); out.Err == nil && out.Exit == 0 {
			return pullCarryNo
		}
	}
	was, there, err := m.p.in(m.before, m.rows[i].Path)
	if err != nil {
		return pullCarryUnknown
	}
	if !there {
		return pullCarryNo
	}
	return m.has(was, i)
}

// holds says whether a text has a merge in it: with the merge's change taken out, it is another text.
func (m pullMerges) holds(text string, r pullMergeRow) pullCarriage {
	if r.After == "-" || r.After == r.Before {
		return pullCarryUnknown
	}
	without, conflict, err := OvrMerge3(m.p, text, r.After, r.Before)
	switch {
	case err != nil || conflict:
		return pullCarryUnknown
	case without == text:
		return pullCarryNo
	}
	return pullCarryYes
}

// has says whether a text has the merge i in it. A later merge that it has was made on a text that is asked in its place, for the two may have
// changed the same lines.
func (m pullMerges) has(text string, i int) pullCarriage {
	for j := len(m.rows) - 1; j > i; j-- {
		if m.rows[j].Path == m.rows[i].Path && m.holds(text, m.rows[j]) == pullCarryYes {
			text = m.rows[j].Before
		}
	}
	return m.holds(text, m.rows[i])
}

// carries says whether the update carries the merge of a decision, and the file that has it: another one where the override was renamed.
func (m pullMerges) carries(path, digest string) (carriage pullCarriage, at string) {
	for i, r := range m.rows {
		// The digest of a conflict is of its file too, so it finds the merge also from a row that names the override as it was called since.
		if r.Digest != digest || r.Path != path && !keyIsDigest(digest) {
			continue
		}
		at = path
		now, there, err := m.p.Read(at)
		if err == nil && !there { // it may have its first name again
			at = r.Path
			now, there, err = m.p.Read(at)
		}
		if err != nil {
			return pullCarryUnknown, path
		}
		if !there {
			found := pullCarryUnknown
			if at, now, found = m.renamed(i); found != pullCarryYes {
				return found, path
			}
		}
		blob, err := ovrStore(m.p, now)
		if err != nil {
			return pullCarryUnknown, path
		}
		return pullCarryOf(m.has(blob, i), m.had(i)), at
	}
	return pullCarryUnknown, path
}

// renamed is the one override that replaces the same text of core, has the merge i in it and had no merge of its own. For none and for
// several the answer is no; where a file could not be judged, it is not known.
func (m pullMerges) renamed(i int) (at string, text []byte, found pullCarriage) {
	was, err := ovrBlob(m.p, m.rows[i].Before)
	if err != nil {
		return "", nil, pullCarryUnknown
	}
	old, err := applyOverrideParse(was)
	if err != nil {
		return "", nil, pullCarryUnknown
	}
	files, _, err := m.p.Walk(strings.TrimSuffix(applyOverridesRel, "/"))
	if err != nil {
		return "", nil, pullCarryUnknown
	}
	found = pullCarryNo
	for _, f := range files {
		if !strings.HasSuffix(f, ".md") || strings.HasSuffix(f, "/README.md") || m.merged(f) { // every project has that one, and it is no override
			continue
		}
		now, there, err := m.p.Read(f)
		if err != nil || !there {
			return "", nil, pullCarryUnknown
		}
		o, err := applyOverrideParse(now)
		if err != nil {
			return "", nil, pullCarryUnknown
		}
		if o.Shadows != old.Shadows {
			continue
		}
		blob, err := ovrStore(m.p, now)
		if err != nil {
			return "", nil, pullCarryUnknown
		}
		switch m.has(blob, i) {
		case pullCarryUnknown:
			return "", nil, pullCarryUnknown
		case pullCarryYes:
			if at != "" {
				return "", nil, pullCarryNo
			}
			at, text, found = f, now, pullCarryYes
		}
	}
	return at, text, found
}

func (m pullMerges) merged(path string) bool {
	for _, r := range m.rows {
		if r.Path == path {
			return true
		}
	}
	return false
}

// pullMergeRowsOf is the decisions with those about merges of overrides as the finished update has them: none of a clean merge that is
// not in it any more, and the name that a renamed override has now. A decision of the session's on a clean merge stands.
func pullMergeRowsOf(m pullMerges, d ApplyDecision) (now ApplyDecision, stays bool) {
	clean := d.Kind == "override-drift" && d.Decider == "script"
	if !clean && d.Kind != keyConflictHunk {
		return d, true
	}
	path := applyUnshown(d.Path)
	v, at := m.carries(path, d.Digest)
	if at != path && v != pullCarryNo {
		d.Path = base.ShownName(at)
		return d, clean // the finish wrote a conflict's row anew, under the new name
	}
	return d, !clean || v != pullCarryNo
}

// pullDecisionsCarried brings the decisions about merges of overrides in line with what the finished update has.
func pullDecisionsCarried(p Proj, theirs string) error {
	m := pullMergesOf(p, theirs)
	text, _, err := p.Read(KeyDecisionsRel)
	if err != nil || len(m.rows) == 0 {
		return err
	}
	if _, err := pullDecisionPaths(text); err != nil {
		return nil // a line that is no decision is told of where the finish adds its own
	}
	return pullDecisionsEach(p, false, func(d ApplyDecision) (ApplyDecision, bool) { return pullMergeRowsOf(m, d) })
}
