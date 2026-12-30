package update

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// gateLine is the command that runs the gate again over this push's range.
func (p *selfupPush) gateLine() string {
	return NextStep(SelfupGateVerb, "--dist", p.refs.Dist.Dir(), p.refs.Base, p.refs.Theirs, p.refs.Proj.Root())
}

// approved finds the gate record of this range and holds every file it rests on against the project. refusal is ""
// when the record allows the push; what cannot be read is an error. touched is the paths a commit of ours has
// already written.
func (p *selfupPush) approved(plan selfupPlan, touched []string) (refusal string, err error) {
	rec, rel, text, err := p.newest()
	if err != nil {
		return "", err
	}
	if rec == nil {
		return "NO-RECORD no gate record is for this range: run `" + p.gateLine() + "` before anything is written", nil
	}
	if !p.made {
		p.note.Record, p.record = rel, text
	}
	if rec.Verdict != SelfupOK {
		return fmt.Sprintf("NOT-OK the newest gate record for this range, %s, says %s", rel, selfupShellVerdict[rec.Verdict]), nil
	}
	if p.made {
		// The commit carries the record that allowed it. A gate run since then judged the written files, so its OK
		// says nothing; only its refusal, above, counts.
		own, err := selfupRecordParse(p.record)
		if err != nil {
			return "", fmt.Errorf("%s: %w", base.ShownName(p.note.Record), err)
		}
		if own.Verdict != SelfupOK || own.BaseSha != p.refs.Base || own.TheirsSha != p.refs.Theirs {
			return "NOT-OK " + p.note.Record + " does not allow this range", nil
		}
		rec = &own
	}
	if len(rec.Inputs) == 0 {
		return "NO-INPUTS " + p.note.Record + " names no file its verdict rests on", nil
	}
	var required []string
	for _, core := range selfupFixed {
		place, err := selfupPlace(core)
		if err != nil {
			return "", err
		}
		required = append(required, place)
	}
	required = append(required, KeyApplyingRel)
	for _, f := range append(append([]ClassifyFile(nil), plan.Write...), plan.Carried...) {
		place, err := selfupPlace(f.Core)
		if err != nil {
			return "", err
		}
		required = append(required, place)
	}
	for _, t := range plan.Texts {
		required = append(required, t.Place)
	}
	goPlace, err := selfupPlace(incomingGo)
	if err != nil {
		return "", err
	}
	for _, t := range touched {
		if t != StampRel && t != p.note.Record && !strings.HasPrefix(t, goPlace+"/") {
			required = append(required, t)
		}
	}
	if missing := selfupInputsMissing(rec.Inputs, required); len(missing) > 0 {
		return "INPUT-MISSING " + p.note.Record + " says nothing about " + base.ShownName(missing[0]), nil
	}
	skill := ""
	if rec.SkillCommit != selfupNoCommit && rec.SkillCommit != p.refs.Theirs {
		if id, err := p.refs.Dist.Commit(rec.SkillCommit); err == nil {
			skill = id
		} // a commit the clone lacks excuses nothing
	}
	for _, in := range rec.Inputs {
		place := KeyApplyingRel
		if in.Core != selfupNoCore {
			if place, err = selfupPlace(in.Core); err != nil {
				return "", err
			}
		} else if strings.HasPrefix(in.Path, applyAgentsAt) {
			place = in.Path
		}
		if place != in.Path {
			return "", fmt.Errorf("%s is damaged: it names %s as the place of %s", p.note.Record, base.ShownName(in.Path), base.ShownName(in.Core))
		}
		f, err := p.fact(in, skill)
		if err != nil {
			return "", err
		}
		if made, ok := p.texts[in.Path]; ok && made == [2]string{in.Digest, f.Now} {
			continue // the recorded text, with its examples rendered by the commit gone on with
		}
		tag, why := selfupInputJudge(in, f)
		if tag == selfupInputMoved && f.Now != "" && f.Now == f.Theirs {
			if f.Between, err = p.between(in.Core); err != nil {
				return "", err
			}
			tag, why = selfupInputJudge(in, f)
		}
		if tag != "" {
			return tag + " " + base.ShownName(in.Path) + ": " + why, nil
		}
	}
	return "", nil
}

// newest is the newest gate record for this range, by the time in its name; nil for none. A record before it that
// cannot be read is an error, because it may be the one.
func (p *selfupPush) newest() (rec *selfupRecord, rel string, text []byte, err error) {
	dir, err := p.refs.Proj.Path(selfupReports)
	if err != nil {
		return nil, "", nil, err
	}
	names, err := p.w.FS.ReadDir(dir)
	if base.NothingThere(err) {
		return nil, "", nil, nil
	}
	if err != nil {
		return nil, "", nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, n := range names {
		if !SelfupIsGateRecord(n) {
			continue
		}
		rel := selfupReports + "/" + n
		text, present, err := p.refs.Proj.Read(rel)
		if err != nil {
			return nil, "", nil, err
		}
		if !present {
			continue
		}
		from, theirs, known, err := selfupRecordRange(text)
		if err != nil {
			return nil, "", nil, fmt.Errorf("%s: %w", base.ShownName(rel), err)
		}
		if !known || from != p.refs.Base || theirs != p.refs.Theirs {
			continue
		}
		rec, err := selfupRecordParse(text)
		if err != nil {
			return nil, "", nil, fmt.Errorf("%s: %w", base.ShownName(rel), err)
		}
		return &rec, rel, text, nil
	}
	return nil, "", nil, nil
}

// fact is what one input is now.
func (p *selfupPush) fact(in selfupInput, skill string) (f selfupFact, err error) {
	info, present, err := p.refs.Proj.Stat(in.Path)
	if err != nil {
		return f, err
	}
	if f.Present = present; present && info.IsRegular {
		if f.Now, _, err = p.refs.Proj.Hash(in.Path); err != nil {
			return f, err
		}
	}
	if in.Core == selfupNoCore {
		return f, nil
	}
	for _, at := range []struct {
		ref string
		id  *string
	}{{p.refs.Base, &f.Base}, {p.refs.Theirs, &f.Theirs}, {skill, &f.Skill}} {
		if at.ref != "" {
			if *at.id, _, err = p.refs.Dist.Blob(at.ref, in.Core); err != nil {
				return f, err
			}
		}
	}
	f.Between = []string{f.Base, f.Theirs}
	return f, nil
}

// between is every content the path had from base to theirs.
func (p *selfupPush) between(core string) ([]string, error) {
	d := p.refs.Dist
	out := d.Git(nil, "--literal-pathspecs", "rev-list", "--full-history", p.refs.Base+".."+p.refs.Theirs, "--", core)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the history of %s could not be read%s", base.ShownName(core), distSaid(out))
	}
	ids := []string{}
	for _, c := range append(strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n"), p.refs.Base) {
		if c == "" {
			continue
		}
		id, present, err := d.Blob(c, core)
		if err != nil {
			return nil, err
		}
		if present {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
