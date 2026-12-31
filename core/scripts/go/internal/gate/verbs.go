package gate

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The verbs of the gate runner.
const (
	ArmsVerb       = "gate arms"
	CloseVerb      = "gate close"
	TransitionVerb = "gate transition"
	RotateVerb     = "gate rotate-adjudication"
	VerdictVerb    = "gate verdict"
	CheckTableVerb = "gate check-table"
)

// gateProgram is how a command this package prints names its program: from the project's root, in both layouts.
const gateProgram = base.ProgramPath

// Command is the whole line that runs a verb with these words, as a step file spells it. The words are
// printed as given: one that a shell would cut goes through ShellWord first.
func Command(verb string, words ...string) string {
	return base.Command(verb, words...)
}

// ShellWord is s as one word of a shell command: itself when it holds plain characters only, else in single
// quotes.
func ShellWord(s string) string {
	plain := s != ""
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./:=@%+,-", c) >= 0) {
			plain = false
		}
	}
	if plain {
		return s
	}
	return quoteShell(s)
}

// quoteShell is s in single quotes, or in the shell's $'...' when it holds a control character: a command is one
// line.
func quoteShell(s string) string {
	if oneLine(s) == s {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	out := "$'"
	for _, c := range []byte(s) {
		switch {
		case c < ' ' || c == 0x7f:
			out += fmt.Sprintf(`\%03o`, c)
		case c == '\'' || c == '\\':
			out += `\` + string(rune(c))
		default:
			out += string([]byte{c})
		}
	}
	return out + "'"
}

// verbTable is what the package registers.
func verbTable() []base.Verb {
	return []base.Verb{
		{Name: ArmsVerb, Usage: armsUsage, Run: Arms},
		{Name: CloseVerb, Usage: closeUsage, Run: Close},
		{Name: TransitionVerb, Usage: transitionUsage, Run: Transition},
		{Name: RotateVerb, Usage: rotateUsage, Run: Rotate},
		{Name: VerdictVerb, Usage: "<rule> [arguments...]", Run: Verdict},
		{Name: CheckTableVerb, Usage: "[<gate-validation.md>]", Run: CheckTable},
	}
}

func init() {
	for _, v := range verbTable() {
		base.Register(v)
	}
}

const (
	armsUsage = "--gate <id> --sprint <N> --step <step file>.md [--story <file>]... [--base <sha>] [--sha <sha>] " +
		"[--transcript <file>] [--transcript-dir <dir>] [--series <prefix>]... [--worktree <dir>] " +
		"[--review <file>|none|multi-index] [--root <dir>] [--repaired <check id>]..."
	closeUsage = "--gate <id> --nonce <nonce> --sprint <N> --step <step file>.md [--verdict <file>] " +
		"[--transcript <file>] [--transcript-dir <dir>] [--root <dir>]"
	transitionUsage = "<story-index> 1|2|3|close [--pass <M>] -C <worktree> --base <sha> --sprint <N> " +
		"--story-file <path> [--transcript-dir <dir>] [--repaired <check id>]..."
	rotateUsage = "(--sprint s<N> [--series <exact id>] | --legacy-through <nonce>) [--apply] [--state-dir <dir>]"
)
