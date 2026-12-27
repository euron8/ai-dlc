package update

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The words a drain row opens with.
const (
	LedgerPushRefused   = "PUSH-REFUSED"
	LedgerPushCandidate = "PUSH-CANDIDATE"
)

// LedgerBlock is one block of an extension: a level 2 or 3 heading and the text below it, or the whole body
// where there is no such heading. Digest is what a row of the refusal record names. Status and Path are set
// by the drain.
type LedgerBlock struct {
	Status, Path    string
	Index           int // from 1, in the order of the file
	Digest, Heading string
}

// ledgerExtension is what one extension file says to the drain.
type ledgerExtension struct {
	Candidate bool
	Blocks    []LedgerBlock
	Notes     []string // what the drain says of the file beside its rows
}

const ledgerWholeBody = "(whole body)"

var (
	errLedgerNUL       = errors.New("holds a NUL byte, so it is not read as text")
	errLedgerFrontOpen = errors.New("opens its frontmatter with --- and never closes it, so it cannot be split into blocks")
	errLedgerMark      = errors.New("begins with a byte-order mark, which hides what its first line says; remove the mark")
)

var ledgerMark = []byte("\xef\xbb\xbf")

// ledgerExtensionRead judges one extension file: whether its frontmatter offers it upstream, and its blocks
// when it does. A file that offers nothing is not judged further.
func ledgerExtensionRead(doc []byte) (ledgerExtension, error) {
	var ext ledgerExtension
	value, found := ledgerFrontValue(ledgerTextLines(doc), "push_candidate:")
	if rest, marked := bytes.CutPrefix(doc, ledgerMark); marked && !found {
		if v, ok := ledgerFrontValue(ledgerTextLines(rest), "push_candidate:"); ok && v == "true" {
			return ext, errLedgerMark
		}
	}
	if value != "true" {
		if found && value != "false" {
			ext.Notes = append(ext.Notes, "has push_candidate: "+base.ShownName(value)+", which is neither true nor false; it is not drained")
		}
		return ext, nil
	}
	ext.Candidate = true
	blocks, dropped, err := ledgerBlocks(doc)
	if err != nil {
		return ext, err
	}
	ext.Blocks = blocks
	if len(blocks) == 0 {
		ext.Notes = append(ext.Notes, "is a push candidate with an empty body; it has no block to drain")
	}
	if dropped {
		ext.Notes = append(ext.Notes, "has text above its first heading; that text is in no block and is not drained")
	}
	return ext, nil
}

// ledgerTextLines cuts a text into lines and takes one carriage return off the end of each.
func ledgerTextLines(doc []byte) []string {
	if len(doc) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(string(doc), "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// ledgerFrontRule says whether a line opens or closes a frontmatter.
func ledgerFrontRule(line string) bool {
	rest, ok := strings.CutPrefix(line, "---")
	return ok && base.TrimBlank(rest) == ""
}

// ledgerFrontValue returns the value of the first line of the frontmatter that starts with key.
func ledgerFrontValue(lines []string, key string) (value string, found bool) {
	if len(lines) == 0 || !ledgerFrontRule(lines[0]) {
		return "", false
	}
	for _, l := range lines[1:] {
		if ledgerFrontRule(l) {
			return "", false
		}
		if v, ok := strings.CutPrefix(l, key); ok {
			return base.TrimBlank(v), true
		}
	}
	return "", false
}

// ledgerBlocks cuts a file into its blocks. The frontmatter is in none. A heading with nothing but blank
// lines and headings below it is one block with the next. dropped says that text stands above the first
// heading, where no block holds it.
func ledgerBlocks(doc []byte) (blocks []LedgerBlock, dropped bool, err error) {
	if bytes.IndexByte(doc, 0) >= 0 {
		return nil, false, errLedgerNUL
	}
	lines := ledgerTextLines(doc)
	if len(lines) > 0 && ledgerFrontRule(lines[0]) {
		end := 1
		for end < len(lines) && !ledgerFrontRule(lines[end]) {
			end++
		}
		if end == len(lines) {
			return nil, false, errLedgerFrontOpen
		}
		lines = lines[end+1:]
	}
	type part struct {
		head  string
		text  []string
		holds bool // something but headings and blanks
	}
	var parts []part
	for _, l := range lines {
		if ledgerBlockHeading(l) {
			if n := len(parts); n == 0 || parts[n-1].holds {
				parts = append(parts, part{head: l})
			}
			p := &parts[len(parts)-1]
			p.text = append(p.text, l)
			continue
		}
		holds := base.TrimBlank(l) != ""
		if len(parts) == 0 {
			dropped = dropped || holds
			continue
		}
		p := &parts[len(parts)-1]
		p.text = append(p.text, l)
		p.holds = p.holds || holds
	}
	if len(parts) == 0 {
		dropped = false
		if ledgerCollapse(lines) == "" {
			return nil, false, nil
		}
		parts = []part{{head: ledgerWholeBody, text: lines}}
	}
	for i, p := range parts {
		sum := sha1.Sum([]byte(ledgerCollapse(p.text)))
		blocks = append(blocks, LedgerBlock{
			Index:   i + 1,
			Digest:  hex.EncodeToString(sum[:]),
			Heading: strings.Join(base.FieldsBlank(p.head), " "),
		})
	}
	return blocks, dropped, nil
}

// ledgerBlockHeading says whether a line opens a block: two or three '#' and then a space or a tab.
func ledgerBlockHeading(l string) bool {
	rest, ok := strings.CutPrefix(l, "##")
	if !ok {
		return false
	}
	rest = strings.TrimPrefix(rest, "#")
	return rest != "" && base.IsBlank(rest[0])
}

// ledgerCollapse is the text a digest is taken over: every run of spaces, tabs and line ends is one space,
// and none stands at either end. A recorded digest matches only while this stays as it is.
func ledgerCollapse(lines []string) string {
	return strings.Join(strings.FieldsFunc(strings.Join(lines, "\n"), func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}), " ")
}

// ledgerRefusals reads the record of refused blocks: a digest, an entry id and a reason on each row, a tab
// between them. One row of another shape, or one digest twice, refuses the whole record: a refusal that is
// not read would offer the block again.
func ledgerRefusals(doc []byte) (map[string]bool, error) {
	if bytes.IndexByte(doc, 0) >= 0 {
		return nil, errLedgerNUL
	}
	refused := map[string]bool{}
	for i, l := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(l, "#") || base.TrimBlank(l) == "" {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 3 || !ledgerIsDigest(f[0]) || f[1] == "" || strings.ContainsAny(f[1], " ") ||
			base.TrimBlank(f[2]) == "" || strings.Contains(l, "\r") {
			return nil, fmt.Errorf("line %d is no row: each row is a digest of 40 hex digits, an entry id and a reason, with one tab between them", i+1)
		}
		if refused[f[0]] {
			return nil, fmt.Errorf("line %d holds digest %s a second time", i+1, f[0])
		}
		refused[f[0]] = true
	}
	return refused, nil
}

// ledgerIsDigest says whether s is 40 hex digits in small letters.
func ledgerIsDigest(s string) bool {
	return len(s) == 40 && strings.Trim(s, "0123456789abcdef") == ""
}

// ledgerJudgeBlocks gives each block of the file at path its status.
func ledgerJudgeBlocks(path string, blocks []LedgerBlock, refused map[string]bool) []LedgerBlock {
	out := make([]LedgerBlock, len(blocks))
	for i, b := range blocks {
		b.Path, b.Status = path, LedgerPushCandidate
		if refused[b.Digest] {
			b.Status = LedgerPushRefused
		}
		out[i] = b
	}
	return out
}
