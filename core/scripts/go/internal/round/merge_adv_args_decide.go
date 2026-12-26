package round

import (
	"fmt"
	"strings"
)

// mergeAdvMainArgs is what the adversarial merge and its map are asked for.
type mergeAdvMainArgs struct {
	Dir         string // the shard directory
	Mode        string // mergeAdvDeriveFiles, mergeAdvDeriveDocument or mergeAdvDeriveSubject
	Document    string
	Subject     string // the sprint number, without its s
	Base        string // the commit the subject is said to be mapped against; "" says nothing
	Elicitation bool
	DryRun      bool
	Derived     bool
	Reruns      []string // each `<shard>.md@<ISO>`, as given
}

// mergeAdvMainParse reads the arguments. usage: they cannot be taken; refusal: a value in them is wrong.
// asMap reads the map verb's arguments, which name no merge.
func mergeAdvMainParse(args []string, asMap bool) (a mergeAdvMainArgs, usage bool, refusal string) {
	var dirs []string
	document, subject, base := false, false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value := func(into *string, seen *bool) bool {
			if i++; i >= len(args) || seen != nil && *seen {
				return false
			}
			*into = args[i]
			if seen != nil {
				*seen = true
			}
			return true
		}
		ok := true
		switch {
		case arg == "--document":
			ok = value(&a.Document, &document)
		case arg == "--subject":
			ok = value(&a.Subject, &subject)
		case arg == "--base":
			ok = value(&a.Base, &base)
		case arg == "--derived" && asMap:
			a.Derived = true
		case arg == "--elicitation" && !asMap:
			a.Elicitation = true
		case arg == "--dry-run" && !asMap:
			a.DryRun = true
		case arg == "--rerun" && !asMap:
			var r string
			ok = value(&r, nil)
			a.Reruns = append(a.Reruns, r)
		case strings.HasPrefix(arg, "--"):
			ok = false
		default:
			dirs = append(dirs, arg)
		}
		if !ok {
			return a, true, ""
		}
	}
	if len(dirs) != 1 || document && subject || !subject && (base || a.Elicitation) {
		return a, true, ""
	}
	a.Dir, a.Mode = dirs[0], mergeAdvDeriveFiles
	switch {
	case document:
		a.Mode = mergeAdvDeriveDocument
	case subject:
		a.Mode = mergeAdvDeriveSubject
		if a.Subject = strings.TrimPrefix(a.Subject, "s"); !convDigits(a.Subject) {
			return a, false, fmt.Sprintf("--subject takes a sprint number (got '%s')", a.Subject)
		}
		if base && a.Base == "" {
			return a, false, "--base needs a value"
		}
	}
	return a, false, ""
}

// Cite is the label a finding cites its parts by, and Other the label that is wrong there, "" for none.
func (a mergeAdvMainArgs) Cite() string {
	if a.Mode == mergeAdvDeriveFiles {
		return "stories"
	}
	return "sections"
}

func (a mergeAdvMainArgs) Other() string {
	if a.Mode == mergeAdvDeriveFiles {
		return ""
	}
	return "stories"
}

// Noun is what one unit of the map is called.
func (a mergeAdvMainArgs) Noun() string {
	return map[string]string{mergeAdvDeriveFiles: "story", mergeAdvDeriveDocument: "section", mergeAdvDeriveSubject: "part"}[a.Mode]
}

// Axis is the axis the shards' headers are checked on.
func (a mergeAdvMainArgs) Axis() string {
	if a.Elicitation {
		return MergeAdvAxisElicitation
	}
	return MergeAdvAxisConvergence
}

// mergeAdvMainRefusal is one refusal: its text, and the key of the shard that has to change, "" for a refusal
// that names no one shard.
type mergeAdvMainRefusal struct{ Owner, Text string }

// mergeAdvMainStop ends a merge: Exit 1 with what is refused, or 2 with what could not be read.
type mergeAdvMainStop struct {
	Exit     int
	Refusals []mergeAdvMainRefusal
}

func mergeAdvMainNo(format string, a ...any) *mergeAdvMainStop {
	return &mergeAdvMainStop{Exit: 1, Refusals: []mergeAdvMainRefusal{{Text: fmt.Sprintf(format, a...)}}}
}

func mergeAdvMainCannot(format string, a ...any) *mergeAdvMainStop {
	return &mergeAdvMainStop{Exit: 2, Refusals: []mergeAdvMainRefusal{{Text: fmt.Sprintf(format, a...)}}}
}

// mergeAdvMainRefused is the stop for a phase that found refusals, nil for one that found none.
func mergeAdvMainRefused(found []mergeAdvMainRefusal) *mergeAdvMainStop {
	if len(found) == 0 {
		return nil
	}
	return &mergeAdvMainStop{Exit: 1, Refusals: found}
}

// Lines is what is printed and what a caller reads: every refusal of the phase when all is set, else the
// first alone. owners holds each shard's key once.
func (s mergeAdvMainStop) Lines(all bool) (lines, owners []string) {
	found := s.Refusals
	if !all {
		found = found[:1]
	}
	seen := map[string]bool{"": true}
	for _, r := range found {
		lines = append(lines, r.Text)
		if !seen[r.Owner] {
			seen[r.Owner] = true
			owners = append(owners, r.Owner)
		}
	}
	return lines, owners
}
