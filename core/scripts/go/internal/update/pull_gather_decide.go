package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What names a file as the pull's: its own rows, its decisions, and what the operator was asked about.

// pullNamed is the files this pull's records name. Strong ones are committed whole, whoever changed them.
type pullNamed struct{ Keep, Strong map[string]bool }

// pullNames: always is pullAlways's answer; rows are those of the pull's runs; named are the paths of its decisions and its
// asks. A record may name a file as the release does, so the file it is installed as is taken too.
func pullNames(always []string, rows []ApplyRow, named []string) pullNamed {
	n := pullNamed{Keep: map[string]bool{}, Strong: map[string]bool{}}
	add := func(p string, strong bool) {
		both := []string{p}
		if to, ok := base.MapToInstalled("core/" + strings.TrimPrefix(p, "core/")); ok {
			both = append(both, to)
		}
		for _, x := range both {
			if x != "" && x != "-" {
				n.Keep[x] = true
				n.Strong[x] = n.Strong[x] || strong
			}
		}
	}
	for _, p := range always {
		add(p, true)
	}
	for _, r := range rows {
		switch {
		case r.Kind == "NOTE" && r.Code == "reconcile-log-name":
			add(r.Subject, true)
		case r.Code == applyKeptCode: // it stays as it is
		case r.Kind == "RESOLVED" || r.Kind == "DECISION" || r.Kind == "WORKLIST":
			add(r.Subject, false)
		}
	}
	for _, p := range named {
		add(p, false)
	}
	return n
}

// pullDecisionPaths is the path of each row of the decisions file.
func pullDecisionPaths(text []byte) ([]string, error) {
	if len(text) == 0 {
		return nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	if lines[0] != ApplyDecisionHead {
		return nil, fmt.Errorf("line 1 is not the header")
	}
	var out []string
	for i, l := range lines[1:] {
		if l == "" {
			continue
		}
		d, ok := ApplyDecisionParse(l)
		if !ok {
			return nil, fmt.Errorf("line %d is not a decision", i+2)
		}
		out = append(out, d.Path)
	}
	return out, nil
}

// pullRepairs are the state directories whose files a row of a pull can send the session to repair. A new name in the
// declaration is the pipeline's until it is added here.
var pullRepairs = pullSet([]string{"ai-dlc-update", "implementation-artifacts", "planning-artifacts", "party-mode", "party-mode-transcripts", "specs"})

// pullStateOf is the pipeline's own state paths, and the ledgers of every state path, a repairable one's too.
func pullStateOf(s record.StatefileSchema) (state []string, ledgers map[string]bool) {
	ledgers = map[string]bool{}
	for _, e := range s.Entries {
		if !e.Inside {
			continue
		}
		if !pullRepairs[e.Name] {
			state = append(state, e.Path)
		}
		for _, l := range e.Ledgers {
			ledgers[e.Path+"/"+l.Name] = true
		}
	}
	return state, ledgers
}
