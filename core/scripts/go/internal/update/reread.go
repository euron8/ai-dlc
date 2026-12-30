package update

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// RereadVerb prints what a pull asks a project to read again, without the places where only the name of a deleted file of
// ours gave way to the command in its stead.
const RereadVerb = "reread"

func init() {
	base.Register(base.Verb{Name: RereadVerb, Usage: rereadUsage, Run: Reread})
}

// Reread is run before the apply, from the release that is being pulled: the table of old names is compiled in, so
// --theirs has to be the release this program came with. The project is where the caller stands, and the base is its own
// stamp's: a record does not say which base it was proven over, and one proven over another would hide a change.
//
// Without --record nothing is written. With it, a decision whose whole core text changed in names only is recorded, marked
// as a program's, unless something else speaks for asking (rereadHeld). Exit 0 with Values["outcome"] "asked" or "none",
// which is the first line too; 2, with nothing recorded and nothing on standard output, when anything could not be read.
func Reread(w base.World, args []string) base.Result {
	a, why := rereadParse(args)
	if why != "" {
		base.Refuse(w, "%s: %s", RereadVerb, why)
		return base.Usage(w, RereadVerb)
	}
	s, wrote, err := rereadRun(w, a)
	if err != nil {
		return base.Refuse(w, "%s: %v", RereadVerb, err)
	}
	text, err := s.Text()
	if err == nil {
		_, err = io.WriteString(w.Stdout, text)
	}
	if err != nil {
		return base.Refuse(w, "%s: %d decisions were recorded in %s, and the answer could not be written: %v", RereadVerb, wrote, KeyRegisterRel, err)
	}
	return base.Result{Values: map[string]string{"outcome": s.Outcome(), "recorded": fmt.Sprint(wrote), "asked": fmt.Sprint(len(s.Plan.Ask))}}
}

func rereadRun(w base.World, a rereadArgs) (s rereadShown, wrote int, err error) {
	p, err := ProjOpen(w, w.Cwd) // w.Root follows the program, which is not the project's
	if err != nil {
		return s, 0, err
	}
	if _, err := p.OwnGit(); err != nil {
		return s, 0, err
	}
	stamp, present, err := StampRead(p)
	switch {
	case err != nil:
		return s, 0, fmt.Errorf("%s cannot be read as a stamp: %w", StampRel, err)
	case !present || stamp.Commit.Value == "":
		return s, 0, fmt.Errorf("the project has no %s that names a commit, so what changed since cannot be told", StampRel)
	}
	dist := a.Dist
	if dist == "" {
		var there bool
		if dist, there, err = cloneFind(w, p, p.Root()); err != nil {
			return s, 0, err
		}
		if !there {
			return s, 0, fmt.Errorf("the project has no clone of the distribution: name a repository that holds both releases with --dist")
		}
	}
	r, err := classifyOpen(w, nil, p, dist, stamp.Commit.Value, a.Theirs, p.Root())
	if err != nil {
		return s, 0, err
	}
	l := classifyLayerOpen(r, RereadVerb)
	judge := classifyLayersOf(l.gather())
	if err := rereadRefused(l); err != nil {
		return s, 0, err
	}
	register, _, err := p.Read(KeyRegisterRel)
	if err != nil {
		return s, 0, err
	}
	names := rereadNamesOf(base.ReplacedAll(), base.ShippedTestNames())
	s = rereadShown{Plan: rereadPlanOf(judge, names, rereadDates(string(register))), Theirs: r.Theirs, Dist: r.Dist.Dir(), Names: names,
		Core: func(ref, target string) string { return l.in.at(ref, target).Text }}
	if !a.Record || len(s.Plan.Record) == 0 {
		s.Wrote = a.Record
		return s, 0, nil
	}
	version, there, err := r.Dist.Show(r.Theirs, "VERSION")
	if err != nil || !there {
		return s, 0, fmt.Errorf("the release at theirs has no VERSION that can be read: %v", err)
	}
	by := rereadBy(base.TrimSpaceC(string(version)))
	since := "the project's version, " + base.ShownName(stamp.Version.Value) + " (" + classifyLayerShort(r.Base) + ")"
	add, err := rereadWrite(w, l, judge, &s.Plan, by, since)
	if err != nil {
		return s, 0, err
	}
	s.Wrote = true
	if add == "" {
		return s, 0, nil
	}
	return s, len(s.Plan.Record), rereadAppend(p, register, add)
}

func rereadRefused(l *classifyLayerLoader) error {
	return classifyAnswered(l.classifyLooker, []ClassifySubject(nil), l.notes).Err()
}

// rereadWrite makes the lines, and judges the whole layer again with them in the register before one is written. An entry
// with no line that can be quoted goes back to those that are asked.
func rereadWrite(w base.World, l *classifyLayerLoader, before *classifyLayerJudge, plan *rereadPlan, by, since string) (string, error) {
	in, entries := l.in, map[string]classifyLayerEntry{}
	wanted := map[string]bool{}
	known, overrides, extensions := in.Register, in.Overrides, in.Extensions
	for _, a := range plan.Record {
		wanted[a.Entry] = true
		in.Register = append(in.Register, classifyLayerRecord{Entry: a.Entry, Digest: a.Digest, Read: true})
	}
	in.Overrides, in.Extensions = nil, nil
	for _, e := range extensions {
		if wanted[e.Path] {
			entries[e.Path] = e
			in.Extensions = append(in.Extensions, e)
		}
	}
	l.evidence() // the changed lines of their core files, which only a recorded decision needs
	in.Register, in.Overrides, in.Extensions = known, overrides, extensions
	if err := rereadRefused(l); err != nil {
		return "", err
	}
	var out strings.Builder
	var kept []rereadAsk
	now := w.Now().UTC().Format(time.RFC3339)
	for _, a := range plan.Record {
		e := entries[a.Entry]
		core, ok := before.about(a.Status, e, a.Pair.Target)
		read := rereadRead{Entry: rereadQuoted(classifyLayerBody(e.Text)), Core: rereadQuoted(core)}
		if !ok || read.Entry == "" || read.Core == "" {
			a.Why = "no line of it or of its core text can be quoted as evidence"
			plan.Ask = append(plan.Ask, a)
			continue
		}
		line, err := rereadJSON(rereadLine{Clause: a.Clause, Entry: a.Entry, Digest: a.Digest, Verdict: ClassifyKeepVerdict, Recorded: now,
			Reason: rereadReason(a, by, since), Read: read, By: by, Proof: rereadCounted(a.Used)})
		if err != nil {
			return "", err
		}
		out.WriteString(line)
		kept = append(kept, a)
	}
	plan.Record = kept
	plan.sort()
	lines, err := classifyLayerRegister(out.String())
	if err != nil {
		return "", err
	}
	in.Register = append(slices.Clone(known), lines...)
	after := classifyLayersOf(in)
	in.Register = known
	if wrong := rereadAgain(before, after, kept); wrong != "" {
		return "", fmt.Errorf("nothing was recorded: %s", wrong)
	}
	return out.String(), nil
}

// rereadAppend adds lines to the register in one write, and reads it back.
func rereadAppend(p Proj, old []byte, add string) error {
	at, err := p.Path(KeyRegisterRel)
	if err != nil {
		return err
	}
	if len(old) > 0 && old[len(old)-1] != '\n' {
		add = "\n" + add
	}
	if err := p.w.FS.Mkdir(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
		return err
	}
	if err := p.w.FS.Append(at, []byte(add), 0o644); err != nil {
		return fmt.Errorf("%s: part of a line may stand at its end: %w", KeyRegisterRel, err)
	}
	back, _, err := p.Read(KeyRegisterRel)
	if err != nil || string(back) != string(old)+add {
		return fmt.Errorf("%s was written and does not read back as written: look at its last lines", KeyRegisterRel)
	}
	return nil
}

// rereadDates is when each record of the register was made, in the order classifyLayerRegister reads them.
func rereadDates(register string) (out []string) {
	for _, l := range strings.Split(register, "\n") {
		if base.TrimSpaceC(l) == "" {
			continue
		}
		var m map[string]any
		day := ""
		if json.Unmarshal([]byte(l), &m) == nil {
			day, _ = m["recorded_utc"].(string)
		}
		out = append(out, base.ShownName(day))
	}
	return out
}
