package round

import (
	"errors"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinTree is one state directory and the spellings of what lies around it.
type joinTree struct {
	State          string     // the state directory, absolute, no slash at its end
	Name           string     // its own name
	Parent         string     // the directory it lies in, with a slash at its end
	ParentPhysical string     // the same with no link in it
	Planning       string     // <State>/planning-artifacts
	Ledger         string     // the write ledger
	W              base.World // the World whose project holds this state directory
	Err            error      // why the state directory cannot be taken; nothing is read in it then
}

// joinTreeOf describes the state directory at state ("" for the project's own). A state directory that is not
// there is described as named: nothing can be read in it.
func joinTreeOf(w base.World, state string) joinTree {
	if state == "" {
		state = record.OutputDir(w)
	}
	for len(state) > 1 && joinHasSuffix(state, "/") {
		state = state[:len(state)-1]
	}
	t := joinTree{State: state, Name: joinBase(state), Planning: state + "/planning-artifacts", W: w}
	t.Parent = state[:len(state)-len(t.Name)]
	t.ParentPhysical = t.Parent
	if real, err := joinPhysical(w, state); err != nil {
		t.Err = err
	} else {
		t.ParentPhysical = real[:len(real)-len(joinBase(real))]
		if joinOdd(state) || joinOdd(real) {
			t.Err = errors.New("its path " + real + " is one no line can hold")
		}
	}
	if len(t.Parent) > 1 {
		t.W.Root = t.Parent[:len(t.Parent)-1]
	} else {
		t.W.Root = t.Parent
	}
	t.Ledger = record.ArtifactLedgerPath(t.W)
	return t
}

// SeatDir is the directory a sprint's party seats lie in.
func (t joinTree) SeatDir(sprint string) string { return t.State + "/party-mode/s" + sprint }

// Place is how a path a part cites is turned into the write ledger's spelling.
func (t joinTree) Place() joinCitePlace {
	return joinCitePlace{Parent: t.Parent, ParentPhysical: t.ParentPhysical, StateName: t.Name}
}

// Unresolved is what is said of a state directory that cannot be taken.
func (t joinTree) Unresolved() string {
	return "the state directory " + t.State + " cannot be used: " + t.Err.Error()
}

// joinTreeSeats reads every seat file of a seat directory, in name order. A name that opens with a dot is no seat
// file. Where a `.md` name of the directory is not a plain file, the directory holds no seat file at all, so
// every source read against it is refused.
func joinTreeSeats(w base.World, seatDir string) ([]joinFile, string) {
	names, fault := joinSeatNames(w, seatDir)
	if fault != "" {
		return nil, fault
	}
	if len(names) > 0 {
		all, err := w.FS.ReadDir(seatDir)
		if err != nil {
			return nil, joinSeatUnread("seat directory "+seatDir, err)
		}
		plain := map[string]bool{}
		for _, n := range names {
			plain[n] = true
		}
		for _, n := range joinSeatShown(all) {
			if joinHasSuffix(n, ".md") && !plain[n] {
				return nil, ""
			}
		}
	}
	var out []joinFile
	for _, n := range joinSeatShown(names) {
		data, there, err := joinSeatRead(w, seatDir+"/"+n)
		if err != nil {
			return nil, joinSeatUnread(seatDir+"/"+n, err)
		}
		if there {
			out = append(out, joinFile{Name: n, Path: seatDir + "/" + n, Data: data})
		}
	}
	return out, ""
}

// joinTreeWritten is every path the ledger's rows record as written by a dispatched agent, each once, in file
// order.
func joinTreeWritten(rows []record.ArtifactRow) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Kind != "artifact-write" {
			continue
		}
		agent := string(r.Fields["agent_id"])
		if agent == "" || agent == "null" || agent == "false" || agent == `""` {
			continue
		}
		p, isText := joinJSONText(string(r.Fields["path"]))
		if !isText || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
