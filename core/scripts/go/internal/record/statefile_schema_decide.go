package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// StatefileMalformed is wrapped by the error of a reader whose file is there, could be read, and does not say
// what it must. A file that is missing wraps fs.ErrNotExist; any other error means it could not be read.
var StatefileMalformed = errors.New("malformed")

// StatefileLedger is a file kept inside a state directory that the declaration names on its parent.
type StatefileLedger struct{ Name, Producer, Reason string }

// StatefileEntry is one state path the declaration classifies.
type StatefileEntry struct {
	Name     string // the first name under the state directory; "" for a path outside it
	Path     string // from the project root, with forward slashes; outside the state directory, the ignore pattern
	Tracked  bool   // committed by the project; false: per-run state that is kept out of git
	Inside   bool   // under the state directory
	Ignore   string // the .gitignore pattern; "" exactly when Tracked
	Producer string // a shipped file that builds the path; not always its writer; "" outside the state directory
	Reason   string
	Ledgers  []StatefileLedger
}

// StatefileSchema is the declaration of every state path.
type StatefileSchema struct {
	Root                 string           // the state directory's name
	BlockBegin, BlockEnd string           // the first and last line of the ignore block rendered from it
	Entries              []StatefileEntry // the paths inside the state directory in file order, then those outside
}

// StatefileSchemaParse reads the declaration. Anything that would leave a path unclassified, or the ignore
// block without a marker or a pattern, is an error and never a shorter answer.
func StatefileSchemaParse(data []byte) (StatefileSchema, error) {
	var raw struct {
		Root       string                             `json:"root"`
		BlockBegin string                             `json:"block_begin"`
		BlockEnd   string                             `json:"block_end"`
		OutOfRoot  []struct{ Pattern, Reason string } `json:"out_of_root"`
		Paths      []struct {
			Name      string
			Transient *bool
			Producer  string
			Ignore    string
			Reason    string
			Ledgers   []StatefileLedger
		} `json:"paths"`
	}
	bad := func(format string, args ...any) (StatefileSchema, error) {
		return StatefileSchema{}, fmt.Errorf("%w: %s", StatefileMalformed, fmt.Sprintf(format, args...))
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return bad("%v", err)
	}
	switch {
	case raw.Root == "" || strings.Contains(raw.Root, "/"):
		return bad("root is %q, not one directory name", raw.Root)
	case raw.BlockBegin == "" || raw.BlockEnd == "":
		return bad("an ignore block marker is empty")
	case len(raw.Paths) == 0:
		return bad("it declares no path")
	}
	s := StatefileSchema{Root: raw.Root, BlockBegin: raw.BlockBegin, BlockEnd: raw.BlockEnd}
	seen, untracked := map[string]bool{}, 0
	for i, p := range raw.Paths {
		at := fmt.Sprintf("path %d (%s)", i+1, p.Name)
		switch {
		case p.Name == "" || strings.Contains(p.Name, "/"):
			return bad("%s: the name is not one path component", at)
		case seen[p.Name]:
			return bad("%s: declared twice", at)
		case p.Transient == nil:
			return bad("%s: not classified (no transient field)", at)
		case p.Producer == "" || p.Reason == "":
			return bad("%s: no producer or no reason", at)
		case *p.Transient && !strings.HasPrefix(p.Ignore, raw.Root+"/"):
			return bad("%s: kept out of git with no ignore pattern under %s/", at, raw.Root)
		case !*p.Transient && p.Ignore != "":
			return bad("%s: tracked, with an ignore pattern", at)
		}
		for _, l := range p.Ledgers {
			if l.Name == "" || strings.Contains(l.Name, "/") || l.Producer == "" || l.Reason == "" {
				return bad("%s: ledger %q is not declared whole", at, l.Name)
			}
		}
		seen[p.Name] = true
		if *p.Transient {
			untracked++
		}
		s.Entries = append(s.Entries, StatefileEntry{
			Name: p.Name, Path: raw.Root + "/" + p.Name, Tracked: !*p.Transient, Inside: true,
			Ignore: p.Ignore, Producer: p.Producer, Reason: p.Reason, Ledgers: p.Ledgers,
		})
	}
	if untracked == 0 {
		return bad("it keeps no path out of git")
	}
	for i, o := range raw.OutOfRoot {
		if o.Pattern == "" || o.Reason == "" || strings.HasPrefix(o.Pattern, raw.Root+"/") {
			return bad("out_of_root %d (%s): not a pattern outside %s/ with its reason", i+1, o.Pattern, raw.Root)
		}
		s.Entries = append(s.Entries, StatefileEntry{Path: o.Pattern, Ignore: o.Pattern, Reason: o.Reason})
	}
	return s, nil
}
