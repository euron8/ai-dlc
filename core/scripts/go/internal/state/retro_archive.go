package state

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The verbs that move closed entries to their archive.
const (
	RetroArchiveBacklogVerb     = "retro archive-backlog"
	RetroArchiveEscalationsVerb = "retro archive-escalations"
)

func init() {
	base.Register(base.Verb{Name: RetroArchiveBacklogVerb, Usage: "<ids-file>", Run: RetroArchiveBacklog})
	base.Register(base.Verb{Name: RetroArchiveEscalationsVerb, Usage: "<ids-file>", Run: RetroArchiveEscalations})
}

// retroBacklogRel is the carry-over backlog, from the root.
func retroBacklogRel() string { return retroStateRel(retroPlanning, "carry-over-backlog"+".md") }

// RetroArchiveBacklog moves the listed items of the carry-over backlog to its archive.
func RetroArchiveBacklog(w base.World, args []string) base.Result {
	return retroArchive(w, RetroArchiveBacklogVerb, args, retroArchiveRule{label: "backlog",
		live: retroBacklogRel(), archive: retroStateRel(retroPlanning, "carry-over-backlog-archive"+".md"),
		min: 2, max: 3, head: "CO-"})
}

// RetroArchiveEscalations moves the listed entries of the escalation file to its archive. It refuses a list that
// names a SUPPRESSED entry, in force or not.
func RetroArchiveEscalations(w base.World, args []string) base.Result {
	paths := record.DecPendingPaths(w)
	return retroArchive(w, RetroArchiveEscalationsVerb, args, retroArchiveRule{label: "escalations",
		live: strings.TrimPrefix(paths[0], w.Root+"/"), archive: strings.TrimPrefix(paths[1], w.Root+"/"), min: 2, max: 2, stays: "SUPPRESSED"})
}

func retroLineCount(b []byte) int {
	n := bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// retroArchive writes the archive first and the live file after it, so that a move cut short leaves its entries
// in both files and never in neither; the same call then takes them out of the live file.
func retroArchive(w base.World, verb string, args []string, r retroArchiveRule) base.Result {
	if len(args) != 1 || args[0] == "" {
		return base.Usage(w, verb)
	}
	w = retroWorld(w)
	say := func(format string, a ...any) { fmt.Fprintf(w.Stdout, "ARCHIVE: "+format+"\n", a...) }
	fail := func(err error) base.Result { return retroCannot(w, verb, err) }
	list, found, err := retroReadText(w, retroAbs(w, args[0]))
	switch {
	case err != nil:
		return fail(err)
	case !found:
		say("HARD_BLOCK %s — ids file %s is absent", r.label, base.ShownName(args[0]))
		return retroAnswer(1, "no-ids-file")
	}
	ids := retroIDList(list)
	if len(ids) == 0 {
		say("%s — empty id list, nothing moved", r.label)
		return retroAnswer(0, "nothing")
	}
	livePath, archPath := retroAt(w, r.live), retroAt(w, r.archive)
	live, haveLive, err := retroReadText(w, livePath)
	if err != nil {
		return fail(err)
	}
	archive, haveArchive, err := retroReadText(w, archPath)
	if err != nil {
		return fail(err)
	}
	p := retroArchiveDecide(live, archive, r, ids)
	if len(p.unknown) > 0 {
		say("HARD_BLOCK %s — listed id(s) match no heading in %s or %s: %s; nothing written", r.label, r.live, r.archive, strings.Join(p.unknown, " "))
		return retroAnswer(1, "unknown-id")
	}
	held, cut, err := retroStaying(live, r, ids)
	if err != nil {
		return fail(fmt.Errorf("%s: %w; nothing moved", r.live, err))
	}
	if len(held) > 0 {
		say("HARD_BLOCK %s — listed id(s) name a %s entry, which stays in %s: %s; nothing written", r.label, r.stays, r.live, strings.Join(held, ", "))
		return retroAnswer(1, "suppressed")
	}
	if len(cut) > 0 {
		say("HARD_BLOCK %s — listed id(s) name an entry with a status line below a `# ` heading, which ends the entry: %s; nothing written", r.label, strings.Join(cut, ", "))
		return retroAnswer(1, "cut-entry")
	}
	if len(p.both) > 0 {
		say("HARD_BLOCK %s — listed id(s) head an entry in both %s and %s, and the two differ: %s; nothing written", r.label, r.live, r.archive, strings.Join(p.both, " "))
		return retroAnswer(1, "in-both")
	}
	if len(p.done) > 0 {
		say("%s — already archived in %s: %s", r.label, r.archive, strings.Join(p.done, " "))
	}
	switch {
	case !haveLive:
		say("%s — %s is absent, nothing moved", r.label, r.live)
		return retroAnswer(0, "nothing")
	case len(p.gone) == 0:
		say("%s — every listed id is already archived, nothing moved", r.label)
		return retroAnswer(0, "nothing")
	}
	if len(p.moved) > 0 {
		if haveArchive {
			err = record.RetroRewrite(w, archPath, archive, func(now []byte) ([]byte, error) {
				if q := retroArchiveDecide(live, now, r, ids); len(q.both) > 0 || !bytes.Equal(q.moved, p.moved) {
					return nil, errors.New(r.archive + " got one of these entries from another writer; run it again")
				}
				return retroAppend(now, p.moved), nil
			})
		} else {
			err = retroWrite(w, archPath, retroAppend(nil, p.moved))
		}
		if err != nil {
			return fail(fmt.Errorf("%s: %w; nothing moved", r.archive, err))
		}
	}
	err = record.RetroRewrite(w, livePath, live, func(now []byte) ([]byte, error) { return retroArchiveRest(now, r, ids, p.gone) })
	if err != nil {
		return fail(fmt.Errorf("%s: %w; the entries stand in both files", r.live, err))
	}
	if len(p.dropped) > 0 {
		say("%s — %d line(s) that %s already held were taken out of %s", r.label, retroLineCount(p.dropped), r.archive, r.live)
	}
	if len(p.moved) > 0 {
		say("%s — moved %d line(s) to %s", r.label, retroLineCount(p.moved), r.archive)
	}
	return retroAnswer(0, "moved")
}
