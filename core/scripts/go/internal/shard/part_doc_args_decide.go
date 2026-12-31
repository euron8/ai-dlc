package shard

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The names the refusal lines carry. A line's text is part of what callers record, so it stays as it was.
const (
	partDocProgram  = "partition-document"
	partSubjProgram = "partition-subject"
)

// PartDocRefusal is why nothing was done. Exit is the verb's: 1 when the project's state forbids it, 2 when
// the request or a file or git could not be used. Cause, when set, is a refusal below it, printed first.
type PartDocRefusal struct {
	Program string
	Word    string // "REFUSED", or "USAGE" for arguments that cannot be taken
	Reason  string
	Exit    int
	Cause   *PartDocRefusal
}

// Error is the refusal's lines, with no newline at the end.
func (r *PartDocRefusal) Error() string { return strings.Join(r.lines(), "\n") }

// lines is each refusal of the chain as a text of its own, the lowest first. A reason that would not print on one
// line is quoted.
func (r *PartDocRefusal) lines() []string {
	var out []string
	if r.Cause != nil {
		out = r.Cause.lines()
	}
	return append(out, r.Program+": "+r.Word+" — "+base.ShownName(r.Reason))
}

// partDocState refuses for the project's state, partDocCannot for what could not be used, partDocUsage for
// arguments.
func partDocState(format string, a ...any) *PartDocRefusal {
	return &PartDocRefusal{Program: partDocProgram, Word: "REFUSED", Reason: fmt.Sprintf(format, a...), Exit: 1}
}

func partDocCannot(format string, a ...any) *PartDocRefusal {
	return &PartDocRefusal{Program: partDocProgram, Word: "REFUSED", Reason: fmt.Sprintf(format, a...), Exit: 2}
}

func partDocUsage(format string, a ...any) *PartDocRefusal {
	return &PartDocRefusal{Program: partDocProgram, Word: "USAGE", Reason: fmt.Sprintf(format, a...), Exit: 2}
}

func partSubjState(format string, a ...any) *PartDocRefusal {
	return &PartDocRefusal{Program: partSubjProgram, Word: "REFUSED", Reason: fmt.Sprintf(format, a...), Exit: 1}
}

func partSubjCannot(format string, a ...any) *PartDocRefusal {
	return &PartDocRefusal{Program: partSubjProgram, Word: "REFUSED", Reason: fmt.Sprintf(format, a...), Exit: 2}
}

// partDocSHA is the sha256 of some bytes, in hex.
func partDocSHA(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// partDocArgs is a command line read: the words, the flags' values (a flag with none has ""), and what is
// wrong with it, "" for nothing.
type partDocArgs struct {
	words []string
	flags map[string]string
	bad   string
}

// partDocParse reads a command line with at most max words. takes says of each flag whether it wants a value:
// "" none, otherwise what the refusal calls it when the value is missing; a name ending in "?" lets the value be empty.
func partDocParse(args []string, max int, takes map[string]string) partDocArgs {
	p := partDocArgs{flags: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		want, known := takes[a]
		switch {
		case known && want == "":
			p.flags[a] = ""
		case known:
			name, mayBeEmpty := strings.CutSuffix(want, "?")
			if i+1 >= len(args) || args[i+1] == "" && !mayBeEmpty {
				p.bad = a + " needs " + name
				return p
			}
			i++
			p.flags[a] = args[i]
		case strings.HasPrefix(a, "--"):
			p.bad = "unknown flag " + a
			return p
		case len(p.words) == max:
			p.bad = "unexpected argument " + a
			return p
		default:
			p.words = append(p.words, a)
		}
	}
	return p
}

func (p partDocArgs) has(flag string) bool { _, ok := p.flags[flag]; return ok }

// partDocDirBase cuts a path into its directory, "." for none, and its last name.
func partDocDirBase(p string) (dir, base string) {
	i := strings.LastIndex(p, "/")
	switch {
	case i < 0:
		return ".", p
	case i == 0:
		return "/", p[1:]
	}
	return p[:i], p[i+1:]
}
