package checks

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The decisions of `check mutation-red`: what its arguments say, how a line is replaced, what a test
// runner's output says of the run, and how the capture's lines are written.

// MutateVerb is the verb's name after the program.
const MutateVerb = "check mutation-red"

// MutateUsage is the verb's argument line.
const MutateUsage = "[--syntax-check <cmd>] [--] <target-file> <line-number> <replacement-line> <test-cmd...>"

// mutateProgram is how a capture names the program that replays it.
const mutateProgram = "scripts/ai-dlc/go/ai-dlc"

// MutateEvidenceLines is how many closing lines of a run's output a capture or a refusal shows.
const MutateEvidenceLines = 20

// The outcomes the verb answers in Result.Values["outcome"].
const (
	MutateProven        = "proven"
	MutateUnproven      = "unproven"
	MutateUnevaluable   = "unevaluable"
	MutateRestoreFailed = "restore-failed"
)

// MutateArgs is what the arguments ask for.
type MutateArgs struct {
	Syntax  []string // the words of --syntax-check; nil without the flag
	SyntaxS string   // the flag's value as given
	Target  string
	Line    int
	LineS   string // the line number as given
	Repl    string
	Test    []string
}

// MutateParse reads the arguments. Flags are taken only before the target. problem is "" for arguments
// that can be run, "usage" for too few, and otherwise the sentence that says what is wrong.
func MutateParse(args []string) (a MutateArgs, problem string) {
	i := 0
flags:
	for i < len(args) {
		switch {
		case args[i] == "--syntax-check":
			if i+1 >= len(args) || args[i+1] == "" {
				return a, "--syntax-check needs a command"
			}
			a.SyntaxS = args[i+1]
			i += 2
		case args[i] == "--":
			i++
			break flags
		case strings.HasPrefix(args[i], "--"):
			return a, "unknown flag: " + base.ShownName(args[i])
		default:
			break flags
		}
	}
	rest := args[i:]
	if len(rest) < 4 {
		return a, "usage"
	}
	if a.SyntaxS != "" {
		a.Syntax = mutateWords(a.SyntaxS)
		if len(a.Syntax) == 0 {
			return a, "--syntax-check needs a command, got only whitespace"
		}
	}
	a.Target, a.LineS, a.Repl, a.Test = rest[0], rest[1], rest[2], rest[3:]
	if a.LineS == "" {
		return a, "line-number must be a positive integer, got ''"
	}
	for j := 0; j < len(a.LineS); j++ {
		if a.LineS[j] < '0' || a.LineS[j] > '9' {
			return a, "line-number must be a positive integer, got '" + base.ShownName(a.LineS) + "'"
		}
	}
	n, err := strconv.Atoi(a.LineS)
	if err != nil {
		return a, "line-number is too large, got '" + base.ShownName(a.LineS) + "'"
	}
	if n < 1 {
		return a, "line-number must be >= 1, got '" + base.ShownName(a.LineS) + "'"
	}
	a.Line = n
	return a, ""
}

// mutateWords cuts a command given as one string into its words: the first line only, cut at spaces and
// tabs, with no quoting read.
func mutateWords(s string) []string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	var words []string
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' || s[i] == '\t' {
			if start >= 0 {
				words = append(words, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return words
}

// MutateNeedsSyntax says whether a target is one whose mutant must be parsed before a red run counts, by a
// command the caller hands: a name ending `.py`.
func MutateNeedsSyntax(target string) bool { return strings.HasSuffix(target, ".py") }

// mutateLines cuts a file into its lines: a closing newline ends the last line and opens no further one.
func mutateLines(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] == '\n' {
		data = data[:len(data)-1]
	}
	return bytes.Split(data, []byte{'\n'})
}

// MutateLineCount is how many lines a file holds.
func MutateLineCount(data []byte) int { return len(mutateLines(data)) }

// MutateReplace gives the file with line n (counted from 1) replaced, every line ended by a newline, and the
// line that stood there. ok is false when the file has no such line.
func MutateReplace(data []byte, n int, repl string) (mutant []byte, was string, ok bool) {
	lines := mutateLines(data)
	if n < 1 || n > len(lines) {
		return nil, "", false
	}
	var b bytes.Buffer
	for i, l := range lines {
		if i == n-1 {
			was = string(l)
			b.WriteString(repl)
		} else {
			b.Write(l)
		}
		b.WriteByte('\n')
	}
	return b.Bytes(), was, true
}

// MutateIsPytest says whether a test command is pytest: its first word's last path part is pytest or
// py.test, bare or followed by `-` and a digit, or a word `-mpytest` or the pair `-m pytest` is among its
// words.
func MutateIsPytest(test []string) bool {
	if len(test) == 0 {
		return false
	}
	first := test[0]
	if i := strings.LastIndexByte(first, '/'); i >= 0 {
		first = first[i+1:]
	}
	for _, name := range []string{"pytest", "py.test"} {
		if first == name {
			return true
		}
		if rest, cut := strings.CutPrefix(first, name+"-"); cut && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return true
		}
	}
	prev := ""
	for _, w := range test {
		if w == "-mpytest" || prev == "-m" && w == "pytest" {
			return true
		}
		prev = w
	}
	return false
}

// The four things a pytest run's output can say of whether a test ran.
const (
	MutateSummaryNone   = "none"   // no summary line
	MutateSummaryNoRun  = "norun"  // every counted test was skipped or deselected, or no test ran
	MutateSummaryUnread = "unread" // an output holds a NUL byte
	MutateSummaryRan    = "ran"
)

var (
	mutateColourRE  = regexp.MustCompile("\x1b\\[[0-9;]*m")
	mutateSummaryRE = regexp.MustCompile(`^(=+ )?(no tests ran|[0-9]+ [a-z]+( [a-z]+)*(, [0-9]+ [a-z]+( [a-z]+)*)*) in [0-9]+(\.[0-9]+)?s( \([0-9]+:[0-9]+:[0-9]+\))?( =+)?$`)
	mutateOpenRE    = regexp.MustCompile(`^=+ `)
	mutateCloseRE   = regexp.MustCompile(` =+$`)
	mutateInRE      = regexp.MustCompile(` in [0-9]+(\.[0-9]+)?s.*$`)
	mutateCountRE   = regexp.MustCompile(`^[0-9]+ `)
)

// MutateSummary reads pytest's closing summary line from a run's output: the last line of that form, with
// colour codes and carriage returns taken out and blanks at both ends dropped. A line holding a byte that
// is no text is never the summary.
func MutateSummary(out []byte) string {
	last := ""
	found := false
	for _, raw := range bytes.Split(out, []byte{'\n'}) {
		line := mutateColourRE.ReplaceAll(raw, nil)
		line = bytes.ReplaceAll(line, []byte{'\r'}, nil)
		line = bytes.Trim(line, " \t")
		if mutateSummaryRE.Match(line) {
			last, found = string(line), true
		}
	}
	if !found {
		return MutateSummaryNone
	}
	last = mutateOpenRE.ReplaceAllString(last, "")
	last = mutateCloseRE.ReplaceAllString(last, "")
	last = mutateInRE.ReplaceAllString(last, "")
	if last == "no tests ran" {
		return MutateSummaryNoRun
	}
	ran, idle := false, false
	for _, part := range strings.Split(last, ", ") {
		word := mutateCountRE.ReplaceAllString(part, "")
		switch word {
		case "skipped", "deselected":
			idle = true
		case "warning", "warnings":
		default:
			ran = true
		}
	}
	if !ran && idle {
		return MutateSummaryNoRun
	}
	return MutateSummaryRan
}

// MutateBackupName is the name of the directory a target's backup lies in. The target's path decides it, so a
// later run on the same target finds a backup that was left. Capital ASCII letters count as small ones: a disk
// may take both spellings for one file.
func MutateBackupName(target string) string {
	sum := sha256.Sum256([]byte(base.LowerASCII(target)))
	return "ai-dlc-mutation-red." + hex.EncodeToString(sum[:8])
}

// MutateSummaryOf reads the summary from both outputs of a run. Which of two was printed last is not known, so
// one that says no test ran decides.
func MutateSummaryOf(stdout, stderr []byte) string {
	if bytes.IndexByte(stdout, 0) >= 0 || bytes.IndexByte(stderr, 0) >= 0 {
		return MutateSummaryUnread
	}
	out, errs := MutateSummary(stdout), MutateSummary(stderr)
	if out == MutateSummaryNone || errs == MutateSummaryNoRun {
		return errs
	}
	return out
}

// MutateTail is the closing lines of an output, each behind `  | `, under a line naming what it is.
func MutateTail(label string, out []byte) string {
	var b strings.Builder
	b.WriteString("  --- " + label + " (last " + strconv.Itoa(MutateEvidenceLines) + " lines) ---\n")
	lines := mutateLines(out)
	if len(lines) > MutateEvidenceLines {
		lines = lines[len(lines)-MutateEvidenceLines:]
	}
	for _, l := range lines {
		b.WriteString("  | ")
		b.Write(l)
		b.WriteByte('\n')
	}
	return b.String()
}

// MutateEvidence is the closing lines of a run's two outputs, each under its own label.
func MutateEvidence(label string, stdout, stderr []byte) string {
	return MutateTail(label+", standard output", stdout) + MutateTail(label+", standard error", stderr)
}

// mutateSpecial is every character a replayed word carries a backslash before.
const mutateSpecial = " '\"\\|&;()<>!{}*[?]^$`,"

// MutateQuote writes one word so that a shell reading it gets the word back. The empty word is two single quotes. A word
// holding a byte outside printable ASCII is written in the `$'...'` form, such bytes as escapes. Any other
// word gets a backslash before each character a shell would read as more than itself, before a `#` that
// opens it, and before every `~`.
func MutateQuote(word string) string {
	if word == "" {
		return "''"
	}
	plain := true
	for i := 0; i < len(word); i++ {
		if word[i] < 0x20 || word[i] > 0x7e {
			plain = false
			break
		}
	}
	var b strings.Builder
	if !plain {
		b.WriteString("$'")
		for i := 0; i < len(word); i++ {
			c := word[i]
			switch c {
			case 0x1b:
				b.WriteString(`\E`)
			case '\a':
				b.WriteString(`\a`)
			case '\v':
				b.WriteString(`\v`)
			case '\b':
				b.WriteString(`\b`)
			case '\f':
				b.WriteString(`\f`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			case '\\', '\'':
				b.WriteByte('\\')
				b.WriteByte(c)
			default:
				if c < 0x20 || c > 0x7e {
					b.WriteByte('\\')
					b.WriteByte('0' + (c>>6)&7)
					b.WriteByte('0' + (c>>3)&7)
					b.WriteByte('0' + c&7)
				} else {
					b.WriteByte(c)
				}
			}
		}
		b.WriteByte('\'')
		return b.String()
	}
	for i := 0; i < len(word); i++ {
		c := word[i]
		if strings.IndexByte(mutateSpecial, c) >= 0 || c == '~' || c == '#' && i == 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// MutateWords writes words as a replayed line carries them: each quoted, each behind one space.
func MutateWords(words []string) string {
	var b strings.Builder
	for _, w := range words {
		b.WriteByte(' ')
		b.WriteString(MutateQuote(w))
	}
	return b.String()
}

// MutateCommand is the capture's first line without its `$ `: the program, the verb and the arguments the
// verb was given, as they were given.
func MutateCommand(args []string) string {
	return mutateProgram + " " + MutateVerb + MutateWords(args)
}

// MutateRun is what a capture says below its head.
type MutateRun struct {
	Cwd     string
	Target  string
	LineS   string
	Was     string
	Repl    string
	Test    []string
	Notes   []string // lines such as a check that was not applied, in order
	Mutated string   // what the mutated run came to
}

// MutateBody is the capture's lines below its head, down to the restore line.
func MutateBody(r MutateRun) string {
	var b strings.Builder
	b.WriteString("  cwd:        " + r.Cwd + "\n")
	b.WriteString("  target:     " + r.Target + ":" + r.LineS + "\n")
	b.WriteString("  was:        " + r.Was + "\n")
	b.WriteString("  mutated to: " + r.Repl + "\n")
	b.WriteString("  test:      " + MutateWords(r.Test) + "\n")
	b.WriteString("  baseline:   GREEN (exit 0)\n")
	for _, n := range r.Notes {
		b.WriteString("  " + n + "\n")
	}
	b.WriteString("  mutated:    " + r.Mutated + "\n")
	b.WriteString("  restore:    byte-identical\n")
	return b.String()
}

// MutateDirOf is the directory a target is named in: the text before its last slash, `.` with none, `/`
// for a name directly under the root.
func MutateDirOf(target string) string {
	i := strings.LastIndexByte(target, '/')
	switch {
	case i < 0:
		return "."
	case i == 0:
		return "/"
	}
	return target[:i]
}
