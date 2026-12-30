package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// HeldProgram is the installed program, as the printed commands start it.
var HeldProgram = strings.Join([]string{"scripts", "ai-dlc", "go", "ai-dlc"}, "/")

// HeldDispatchVerb is the verb that dispatches a story: `story dispatch <s<N>-<e>-<i>> <base branch>`.
const HeldDispatchVerb = "story dispatch"

const (
	heldReady = "ready-for-dev"
	heldDraft = "draft"
)

// heldInput is everything the account reads.
type heldInput struct {
	Stories  []heldStory
	Snap     heldSnapshot
	Edges    []record.SprintEdge // empty: no story declares one, and neither edge rule is evaluated
	Now      int64
	MaxHours int64
	On       string // the option that names the snapshot in the printed commands, "" for the project's own
}

// heldAccount is what the snapshot and the stories alone decide. Lines are findings, each opening a line that is
// printed as it stands. The other three wait for what a lead record or git says.
type heldAccount struct {
	Lines    []string
	NoRow    []int // stories the account owes, with no hold and no row
	Missing  []heldMissing
	Content  []heldCandidate
	Awaiting map[string]bool // branches whose own story is not dispatched, as far as the rows say
}

// heldMissing is a declared edge with no hold for it.
type heldMissing struct {
	Story int
	Edge  record.SprintEdge
}

// heldCandidate is a story before dispatch whose every hold is a content hold.
type heldCandidate struct {
	Story    int
	Name     string // the dispatch name, "" when the story's file gives none
	Branches []string
	Closes   []string
}

// heldCloseCommand is the command that closes one hold line of the snapshot. Where no form of the verb removes this
// very line (one that stands twice), the lead may not write the snapshot with a file tool either: the line names what
// the operator removes.
func heldCloseCommand(it heldItem, snapshot []byte, on string) string {
	args := record.HeldCloseArgs(snapshot, it.Line, it.Hold.CloseText(), it.Text)
	if args == nil {
		return fmt.Sprintf("  no command closes this hold: only the operator can mend the snapshot, by removing this line (line %d when this check ran): %s", it.Line+1, heldQuoted(it.Text))
	}
	run := "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + on + " " + args[0]
	for _, a := range args[1:] {
		run += " " + heldQuoted(a)
	}
	return run
}

// heldQuoted is a text as one word of a shell command, on one line and with no control character in it.
func heldQuoted(s string) string {
	if base.ShownName(s) == s {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			b.WriteString(`\\`)
		case c < 0x20 || c >= 0x7F || c == '\'': // an interactive bash 3.2 takes \' as the end of the word
			fmt.Fprintf(&b, `\%03o`, c)
		default:
			b.WriteByte(c)
		}
	}
	return "$'" + b.String() + "'"
}

// heldWord is a branch name as one word of a shell command, quoted only when it has to be.
func heldWord(s string) string {
	if s != "" && strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._/@+-") == "" {
		return s
	}
	return heldQuoted(s)
}

func heldDecide(in heldInput) heldAccount {
	out := heldAccount{Awaiting: map[string]bool{}}
	add := func(format string, a ...any) { out.Lines = append(out.Lines, fmt.Sprintf(format, a...)) }

	before := func(k int) bool {
		st := in.Stories[k].Status
		return st == heldReady || (in.Snap.Impl && st == heldDraft)
	}
	owed := func(k int) bool { return in.Snap.Owed && before(k) }
	// rowed: a row names the story. maybe: some reading of the table does. A story is taken as waiting for its
	// dispatch, which says nothing about the holds on it, only when no reading names it.
	rowed, maybe := make([]bool, len(in.Stories)), make([]bool, len(in.Stories))
	for k := range in.Stories {
		rowed[k] = heldRowNames(in.Snap.Cells, in.Stories, k, false)
		maybe[k] = rowed[k] || heldRowNames(in.Snap.Any, in.Stories, k, true)
	}
	declared := func(key, branch string) bool {
		for _, e := range in.Edges {
			if e.Key == key && e.Branch == branch {
				return true
			}
		}
		return false
	}

	for _, it := range in.Snap.Items {
		if !it.OK || !it.Bulleted {
			add("MALFORMED-HOLD %s", it.Text)
		}
	}

	type held struct {
		content  bool
		branches []string
		closes   []string
	}
	closed := map[string]bool{} // each close is printed once: a second run of it finds no line
	holds := map[int]*held{}
	var order []int
	for _, it := range in.Snap.Items {
		if !it.OK || !it.Bulleted {
			continue
		}
		k := heldResolve(in.Stories, it.Hold.ID)
		if k < 0 {
			add("MALFORMED-HOLD %s", it.Text)
			continue
		}
		s := in.Stories[k]
		if !before(k) {
			add("STALE-HOLD %s", s.label())
			if l := heldCloseCommand(it, in.Snap.Raw, in.On); !closed[l] {
				closed[l] = true
				add("%s", l)
			}
			continue
		}
		h := holds[k]
		if h == nil {
			h = &held{content: true}
			holds[k] = h
			order = append(order, k)
		}
		if age := in.Now - it.Hold.Since; age > in.MaxHours*3600 {
			add("AGED-HOLD %s %dh", s.label(), age/3600)
		}
		branches, ok := HeldContent(it.Hold.Action)
		if !ok {
			h.content = false
			continue
		}
		for _, b := range branches {
			if !heldHas(h.branches, b) {
				h.branches = append(h.branches, b)
			}
			if len(in.Edges) > 0 && !declared(s.Key, b) {
				add("UNDECLARED-HOLD %s %s", s.Key, b)
				if l := heldCloseCommand(it, in.Snap.Raw, in.On); !closed[l] {
					closed[l] = true
					add("%s", l)
				}
			}
		}
		if l := heldCloseCommand(it, in.Snap.Raw, in.On); !closed[l] {
			closed[l] = true
			h.closes = append(h.closes, l)
		}
	}

	for _, k := range order {
		h, s := holds[k], in.Stories[k]
		if !h.content {
			continue
		}
		for _, b := range h.branches {
			for k2 := range in.Stories {
				if name := in.Stories[k2].record(); name != "" && name == heldBranchRecord(b) && before(k2) && !maybe[k2] {
					out.Awaiting[b] = true
				}
			}
		}
		name := s.record()
		if name == "" && s.Stem != "" {
			sprint, _ := heldBranchParts(h.branches[0])
			name = "s" + sprint + "-" + s.dashed()
		}
		out.Content = append(out.Content, heldCandidate{Story: k, Name: name, Branches: h.branches, Closes: h.closes})
	}
	for k, s := range in.Stories {
		if !owed(k) || rowed[k] {
			continue
		}
		for _, e := range in.Edges {
			if e.Key == s.Key && (holds[k] == nil || !heldHas(holds[k].branches, e.Branch)) {
				out.Missing = append(out.Missing, heldMissing{Story: k, Edge: e})
			}
		}
	}
	// A story whose file names no lead record is unaccounted on the snapshot alone.
	for k, s := range in.Stories {
		switch {
		case !owed(k) || holds[k] != nil || rowed[k]:
		case s.record() == "":
			add("UNACCOUNTED %s", s.label())
		default:
			out.NoRow = append(out.NoRow, k)
		}
	}
	return out
}

func heldHas(list []string, v string) bool {
	for _, have := range list {
		if have == v {
			return true
		}
	}
	return false
}
