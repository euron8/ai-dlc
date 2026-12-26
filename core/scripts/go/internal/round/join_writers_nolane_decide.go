package round

import (
	"fmt"
	"slices"
)

// joinWrNoLane judges a round whose window holds no write of its files. It is taken for a round that owed no
// edit only when no part cites a file or states an edit, every part's own record has a row in the ledger, and
// no agent that wrote a part record wrote one of the round's files at any time. edits is the values of the
// edit fields that are not "no edit". subject narrows the files to the split's own. line is what the record
// says of such a round; why is not "" when a row it reads names no one file or agent.
func joinWrNoLane(all []joinWrRow, s joinWrScope, parts []joinWrPartCites, edits map[string][]string, subject *joinWrSubjectSet) (line string, refusals []string, why string) {
	for _, p := range parts {
		if len(p.Tokens) > 0 || len(edits[p.Part]) > 0 {
			return "", []string{fmt.Sprintf("the ledger records no dispatched write under %s in [%s, %s]; disjointness is unproven", s.Path, s.Since, s.Until)}, ""
		}
	}
	rows, lanes := map[string]bool{}, map[string]bool{}
	var writes []joinWrRow
	for _, r := range all {
		part, isRecord := s.Record(r.Path)
		if r.badPath || !isRecord && (!s.Holds(r.Path) || subject != nil && !subject.names(r.Path)) {
			continue
		}
		if why = joinWrReadable(r); why != "" {
			return "", nil, why
		}
		if isRecord {
			rows[part], lanes[r.Agent] = true, true
		} else {
			writes = append(writes, r)
		}
	}
	for _, p := range parts {
		if !rows[p.Part] {
			refusals = append(refusals, fmt.Sprintf("no lane wrote under %s in the window and no part cites a file, but %s has no ledger row, so its writer is unknown and cannot be shown to have written nothing; re-dispatch that lane writing its part record through Edit, Write or MultiEdit", s.Path, s.Records+p.Part))
		}
	}
	for _, r := range writes {
		if lanes[r.Agent] {
			at := r.TS
			if at == "" {
				at = "-"
			}
			refusals = append(refusals, fmt.Sprintf("no lane wrote under %s in [%s, %s], but lane agent %s wrote %s at %s, outside that window and cited by no part: take --since from the first lane dispatch and --until from `date -u` after the last lane reports, and cite the edit in that lane's part", s.Path, s.Since, s.Until, r.Agent, r.Path, at))
		}
	}
	return fmt.Sprintf("no lane wrote the subject: 0 ledger rows under %s in [%s, %s], and every part cites no edited file (%d lane agent(s), none with a subject row at any time)", s.Path, s.Since, s.Until, len(lanes)), refusals, ""
}

// names: the path is one of the split's files, of any of its three kinds.
func (s joinWrSubjectSet) names(p string) bool {
	return slices.Contains(s.Set, p) || slices.Contains(s.Sectioned, p) || slices.Contains(s.Outside, p)
}
