package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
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
	if !utf8.Valid(data) {
		return bad("it is not UTF-8")
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return bad("%v", err)
	}
	var whole any
	if err := json.Unmarshal(data, &whole); err != nil {
		return bad("%v", err)
	}
	if key := statefileMiscased(whole); key != "" {
		return bad("the key %q is a declared one in other letters", key)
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
	declared := maps.Clone(seen)
	for _, e := range s.Entries {
		for _, l := range e.Ledgers {
			declared[l.Name] = true
		}
	}
	for i, o := range raw.OutOfRoot {
		if o.Pattern == "" || o.Reason == "" {
			return bad("out_of_root %d (%s): no pattern or no reason", i+1, o.Pattern)
		}
		if why := statefileUnderRoot(raw.Root, o.Pattern, declared); why != "" {
			return bad("out_of_root %d (%s): it is under %s/, %s: declare it in paths", i+1, o.Pattern, raw.Root, why)
		}
		s.Entries = append(s.Entries, StatefileEntry{Path: o.Pattern, Ignore: o.Pattern, Reason: o.Reason})
	}
	return s, nil
}

// statefileUnderRoot says why an out_of_root pattern belongs in paths, or "". A pattern outside the state directory
// does not, and neither does the one form under it that no entry of paths can spell, an entry being one name at the
// top: "<root>/**/*<ending>", a name at any depth known only by how it ends. The ending begins with a dot and is
// plain text, so it is neither every name nor one name, and no declared name has it, a ledger's included: what paths
// classifies is never also ignored from here. A blank or a control character is not plain text: git drops a space at the
// end of a line, and would read another pattern. A slash before the root changes nothing for git, and nothing here.
// Not seen: another spelling that reaches the directory, such as "**/<root>/x" or a pattern character in the root.
func statefileUnderRoot(root, pattern string, declared map[string]bool) string {
	p := strings.TrimLeft(pattern, "/")
	if p != root && !strings.HasPrefix(p, root+"/") {
		return ""
	}
	ending, is := strings.CutPrefix(p, root+"/**/*")
	if !is {
		return "and it is no name at any depth known by its ending (" + root + "/**/*<ending>)"
	}
	if len(ending) < 2 || ending[0] != '.' || strings.ContainsAny(ending, "/*?[\\") ||
		slices.ContainsFunc([]byte(ending), func(c byte) bool { return base.IsBlank(c) || base.IsCntrlC(c) }) {
		return "and its ending is not a dot and plain text"
	}
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		if strings.HasSuffix(base.LowerASCII(name), base.LowerASCII(ending)) { // a git may ignore letter case
			return "and it takes in the declared name " + name
		}
	}
	return ""
}

var statefileKeys = []string{"root", "block_begin", "block_end", "out_of_root", "pattern", "paths", "name", "transient",
	"producer", "ignore", "reason", "ledgers"}

// statefileMiscased is a key anywhere in the document that differs from a declared one in letter case alone, or "".
// The decoder takes such a key for the declared one, and every other reader of the file does not.
func statefileMiscased(node any) string {
	switch n := node.(type) {
	case map[string]any:
		for k, v := range n {
			low := strings.Map(func(r rune) rune {
				switch {
				case r >= 'A' && r <= 'Z':
					return r + 'a' - 'A'
				case r == '\u212a': // the two letters outside ASCII the decoder folds into it
					return 'k'
				case r == '\u017f':
					return 's'
				}
				return r
			}, k)
			if low != k && slices.Contains(statefileKeys, low) {
				return k
			}
			if in := statefileMiscased(v); in != "" {
				return in
			}
		}
	case []any:
		for _, v := range n {
			if in := statefileMiscased(v); in != "" {
				return in
			}
		}
	}
	return ""
}
