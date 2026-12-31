package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// convHFault is the answer of an arm that could not run.
func (r *convRun) convHFault(format string, a ...any) *base.Result {
	res := convCouldNotRun(r.w, r.mode, "%s: %s", ConvergeVerb, fmt.Sprintf(format, a...))
	return &res
}

// convHJoin is a name in a directory.
func convHJoin(dir, name string) string { return strings.TrimSuffix(dir, "/") + "/" + name }

// convHRecords reads the plain files of a directory whose names match, in the order of their names.
func convHRecords(w base.World, dir string, match func(name string) bool) ([]convHRecord, error) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []convHRecord
	for _, n := range names {
		if !match(n) {
			continue
		}
		is, err := mergeAdvPlaceIsFile(w, convHJoin(dir, n))
		if err != nil {
			return nil, err
		}
		if !is {
			continue
		}
		data, err := w.FS.ReadFile(convHJoin(dir, n))
		if err != nil {
			return nil, err
		}
		out = append(out, convHRecord{Name: n, Data: data})
	}
	return out, nil
}

// convTextRecords is the repair records of a directory. lost says which of them is not text: it may carry a repair
// or a second one of the same bytes, so a question that turns on the records has no yes while it stands.
func (r *convRun) convTextRecords(dir string, match func(name string) bool) (records []convHRecord, lost string, err error) {
	records, err = convHRecords(r.w, dir, match)
	for _, rec := range records {
		if why := convHText(rec.Data); why != "" {
			return records, convHJoin(dir, rec.Name) + ": " + why, err
		}
	}
	return records, "", err
}

// convNotText says, once a run, that a repair or deferral record is not text, and answers whether it is not.
func (r *convRun) convNotText(path string, data []byte) bool {
	why := convHText(data)
	if why == "" {
		return false
	}
	why = path + ": " + why
	if !r.core.noted[why] {
		r.convNote(why)
		r.say("NOTE (RECORD): %s, so it repairs, links and defers nothing. Fix: write the line again as plain text.", why)
	}
	return true
}

// convHBinds asks whether a release's rule binds the series.
func (r *convRun) convHBinds(stamp func(string) (string, string), release string) convHDated {
	if stamp == nil {
		return convHDated{Fault: "no reader of the installed version's history is set, so " + release + " cannot be dated"}
	}
	at, state := stamp(release)
	return convHDate(release, r.passes[0].At, at, state)
}

// convArmH holds every pass that was provably repaired to its repair record: a structured record of the exact
// name settles it; a structured record of another name does not, once the exact name is owed; no record, or none
// that is structured, is a finding. A declaration added to a merged pass excuses the record only where it lifts a stop.
func (r *convRun) convArmH() *base.Result {
	for i := 0; i+1 < len(r.passes); i++ {
		p, next := r.passes[i], r.passes[i+1]
		if next.Declared && !convHOwes(p, next) {
			stands, err := r.convLifted(i)
			if err != nil {
				return r.convHFault("%v", err)
			}
			if !stands {
				next.Resolves = ""
			}
		}
		if !convHOwes(p, next) {
			continue
		}
		name, after := convBase(p.File), convBase(next.File)
		if p.Num == "" {
			r.unjudge("H", convWhyAmbiguous, name+" is numbered zero, and no repair record is named for a pass zero")
			continue
		}
		dir, stem := convDir(p.File), convHStem(name)
		owed := convHJoin(dir, convHName(convOr(stem, "<artifact>"), p.Num))
		ownState := "absent"
		if stem != "" {
			is, err := mergeAdvPlaceIsFile(r.w, owed)
			if err != nil {
				return r.convHFault("%s cannot be looked at: %v", owed, err)
			}
			if is {
				data, err := r.w.FS.ReadFile(owed)
				if err != nil {
					return r.convHFault("%s cannot be read: %v", owed, err)
				}
				ownState = "not a structured record"
				if why := convHText(data); why != "" {
					ownState = "no text (" + why + ")"
				} else if len(convHMissing(data)) == 0 {
					continue
				}
			}
		}
		records, err := convHRecords(r.w, dir, func(n string) bool { return convHNamed(n, p.Num) })
		if err != nil {
			return r.convHFault("the repair records in %s cannot be read: %v", dir, err)
		}
		foreign, unstructured := convHPick(records)
		fell := fmt.Sprintf("the findings of %s fell before %s (%sC/%sM to %sC/%sM)", name, after, p.Crit, p.Major, next.Crit, next.Major)
		switch {
		case foreign != nil:
			if r.h.dated == nil {
				d := r.convHBinds(r.h.stamp, convHRelease)
				r.h.dated = &d
			}
			d := *r.h.dated
			if d.Fault != "" {
				return r.convHFault("%s", d.Fault)
			}
			if d.Word != "" {
				r.unjudge("H", d.Word, fmt.Sprintf("the repair of %s is recorded only by %s, not by %s; %s", name, foreign.Name, convBase(owed), d.Why))
				continue
			}
			r.fail("H", p.File, fmt.Sprintf("%s, and the repair record this series owes, %s, is %s; the structured record for pass %s is %s, which is another name; %s, so the exact name is owed. Fix: %s.",
				fell, owed, ownState, p.Num, foreign.Name, d.Why, convHRemedy(stem, foreign.Name, owed)))
		case unstructured != nil:
			if why := convHText(unstructured.Data); why != "" {
				r.fail("H", p.File, fmt.Sprintf("%s, and the repair record %s is no text: %s. Fix: write the line again as plain text.", fell, convHJoin(dir, unstructured.Name), why))
				continue
			}
			missing := convHMissing(unstructured.Data)
			r.fail("H", p.File, fmt.Sprintf("%s, and the repair record %s is not structured: no line opens with `%s:`. Fix: open a line of the record with each missing label, spelled as here with the colon at once after it.",
				fell, convHJoin(dir, unstructured.Name), strings.Join(missing, ":`, `")))
		default:
			r.fail("H", p.File, fmt.Sprintf("%s, and no repair record for pass %s stands in %s. Fix: have a dispatched remediator repair the artifact and write its record at %s.",
				fell, p.Num, dir, owed))
		}
	}
	return nil
}
