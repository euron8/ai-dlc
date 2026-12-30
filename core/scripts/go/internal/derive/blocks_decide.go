package derive

import (
	"strings"
	"unicode"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// The one grammar of a derived block. Check, List, the supersession pass and the capture hook's reader all
// read this walk, so a `$ ` line is a command only where the walk says so: not in a `text` fence, not in
// prose, not as an output line indented deeper than its fence.

// opener is the info string a derived block opens with, alone on its line but for blanks.
const opener = "```derived"

// A Block is one derived block of a text. Lines count from 1.
type Block struct {
	Open   int    // the opener's line
	Indent string // the opener's leading blanks, which each line of the block sheds
	Pairs  []Pair // the `$ ` lines the check judges, in order
	Close  int    // the closer's line; 0 when the block is never closed (a grammar finding)
	CRLF   bool   // the opener ends in a carriage return (a grammar finding; no pair is read)
}

// A Pair is one command of a block and the output recorded under it. A `$ ` line with nothing after it is
// not a pair, and the lines under it belong to none. The last `$ ` line of a block that is never closed is
// not one either: its recorded output has no end, so it is never run.
type Pair struct {
	Line           int    // the `$ ` line
	Command        string // its text after `$ `, with the indent shed
	OutFrom, OutTo int    // first and last line of its recorded output; both 0 when it records none
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

// leadBlanks is a line's leading spaces and tabs.
func leadBlanks(line string) string {
	i := 0
	for i < len(line) && isBlank(line[i]) {
		i++
	}
	return line[:i]
}

// shed is a line of a block with the block's indent shed: exactly the opener's indent when the line carries
// it, else whatever leading blanks it has. Not all leading blanks: the output of `wc -l` opens with spaces,
// and an unindented block must keep them.
func shed(indent, line string) string {
	if strings.HasPrefix(line, indent) {
		return line[len(indent):]
	}
	return line[len(leadBlanks(line)):]
}

// textLines splits a text into its lines; a last line with no newline counts.
func textLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Blocks returns every derived block of the text, in file order.
func Blocks(text []byte) []Block {
	blocks, _ := walkBlocks(string(text))
	return blocks
}

// walkBlocks is Blocks, and the text's lines for a caller that reads a pair's recorded output.
func walkBlocks(text string) ([]Block, []string) {
	lines := textLines(text)
	var blocks []Block
	var cur *Block
	open := false // a pair is open: the lines that follow are its output
	closePair := func(last int) {
		if !open {
			return
		}
		p := &cur.Pairs[len(cur.Pairs)-1]
		if last > p.Line {
			p.OutFrom, p.OutTo = p.Line+1, last
		}
		open = false
	}
	for i, line := range lines {
		n := i + 1
		if cur == nil {
			indent := leadBlanks(line)
			body := strings.TrimRight(line[len(indent):], " \t")
			if body == opener {
				blocks = append(blocks, Block{Open: n, Indent: indent})
				cur = &blocks[len(blocks)-1]
				open = false
				continue
			}
			// The opener but for a carriage return: a file with CRLF line ends. It opens nothing.
			if strings.HasSuffix(body, "\r") && strings.TrimRight(body[:len(body)-1], " \t") == opener {
				blocks = append(blocks, Block{Open: n, Indent: indent, CRLF: true})
			}
			continue
		}
		body := shed(cur.Indent, line)
		if strings.HasPrefix(body, "```") {
			closePair(n - 1)
			cur.Close = n
			cur = nil
			continue
		}
		if strings.HasPrefix(body, "$ ") {
			closePair(n - 1)
			if c := body[2:]; c != "" {
				cur.Pairs = append(cur.Pairs, Pair{Line: n, Command: c})
				open = true
			}
			continue
		}
	}
	if cur != nil {
		// Never closed. A command that was still waiting for its output's end is not a pair.
		if open {
			cur.Pairs = cur.Pairs[:len(cur.Pairs)-1]
		}
	}
	return blocks, lines
}

// recorded is a pair's recorded output: its lines, the block's indent shed.
func recorded(lines []string, indent string, p Pair) []string {
	if p.OutFrom == 0 {
		return nil
	}
	out := make([]string, 0, p.OutTo-p.OutFrom+1)
	for i := p.OutFrom; i <= p.OutTo && i <= len(lines); i++ {
		out = append(out, shed(indent, lines[i-1]))
	}
	return out
}

// normLines is how both sides of a comparison are read: each line with its trailing white space dropped,
// and no empty line. Trailing white space in a fenced block is invisible to its author and is never the
// defect being hunted; everything else compares byte for byte. White space is what the run's character set
// calls white space, as the shell's trim reads it: where the run reads UTF-8 (chars), every space character,
// the no-break space among them, but not U+0085, which the shell's trim keeps; where it reads bytes, the six
// ASCII ones.
func normLines(lines []string, chars bool) []string {
	var out []string
	for _, l := range lines {
		if chars {
			l = strings.TrimRightFunc(l, func(r rune) bool { return r != 0x85 && unicode.IsSpace(r) })
		} else {
			l = strings.TrimRight(l, " \t\n\v\f\r")
		}
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// readable says whether the comparison can be made on the lines: a run that reads UTF-8 cannot trim a line that is
// not UTF-8, so nothing is compared and there is no verdict. A run that reads bytes reads every line.
func readable(lines []string, chars bool) bool {
	if chars {
		for _, l := range lines {
			if !utf8.ValidString(l) {
				return false
			}
		}
	}
	return true
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Render160 is one line of at most 160 columns: the rendering a stale derivation prints and an owed row
// stores. The normalised lines are joined with a slash; a column is a character where the run reads UTF-8
// and a byte where it does not. A byte that is no character counts as one column.
func Render160(norm []string, chars bool) string {
	s := strings.Join(norm, "/")
	if !chars {
		if len(s) > 160 {
			s = s[:160]
		}
		return s
	}
	cols := 0
	for i := 0; i < len(s); cols++ {
		if cols == 160 {
			return s[:i]
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s
}

// A frozen record of a sprint slot: a review or repair record core writes once and no repair may edit.
var (
	slotDir     = regexp.MustCompile(`^s[0-9]+$`)
	recordNames = regexp.MustCompile(`-adversarial-p[0-9]+\.md$|-repair-p[0-9]+\.md$`)
)

// isRecord says whether a file, by its parent directory's name and its own, is a frozen record.
func isRecord(parent, name string) bool {
	if !slotDir.MatchString(parent) {
		return false
	}
	return recordNames.MatchString(name) || name == "requirements-party-repair.md" ||
		name == "requirements-elicitation-repair.md" || name == "requirements-elicitation.md"
}

// superseded maps a command line of a record to the later line that re-derives the same command; only the
// last copy runs. later is where the later copies are read from: the pairs of the same file, or of the real
// file a masked argument stands for.
func superseded(pairs, later []Pair) map[int]int {
	last := map[string]int{}
	for _, p := range later {
		last[p.Command] = p.Line
	}
	out := map[int]int{}
	for _, p := range pairs {
		if l, ok := last[p.Command]; ok && l != p.Line {
			out[p.Line] = l
		}
	}
	return out
}

// carries says whether every pair of a masked text is a pair of the real file, same line, same bytes.
func carries(real, masked []Pair) bool {
	have := map[Pair]bool{}
	for _, p := range real {
		have[Pair{Line: p.Line, Command: p.Command}] = true
	}
	for _, p := range masked {
		if !have[Pair{Line: p.Line, Command: p.Command}] {
			return false
		}
	}
	return true
}

// allPairs is every pair of every block, in file order.
func allPairs(blocks []Block) []Pair {
	var out []Pair
	for _, b := range blocks {
		out = append(out, b.Pairs...)
	}
	return out
}
