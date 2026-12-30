package round

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The reading of an adversarial findings file: one pass, line by line, over the bytes. The adversarial merge,
// its header and shard checks, the convergence rule and the remediator join all read a file through this one
// function, so they agree on what a finding is, which id it has and which shard file it sits under.

// MergeAdvField is one `key: value` line of the provenance block, in file order. Only the first line of a
// key is kept.
type MergeAdvField struct{ Key, Value string }

// MergeAdvFinding is one finding heading under `## Findings`.
type MergeAdvFinding struct {
	Line      int      // the heading's line, from 1
	Severity  string   // CRITICAL, MAJOR, MINOR or NIT: the word that stands first in the heading
	ID        string   // the id the id rule keys the finding under; "" for a keyless finding
	CiteLines int      // how many citation lines the finding carries
	Cited     string   // the value of its last citation line with every blank removed; "" for none
	Quotes    []string // the value of each `quote:` line, trimmed
}

// MergeAdvShardLine is one unfenced `## Shard: ` line of a merged pass: the shard file every later finding
// is keyed under. File is "?" for a heading the map cannot read.
type MergeAdvShardLine struct {
	Line int
	File string
}

// MergeAdvParsed is what MergeAdvFindings read.
type MergeAdvParsed struct {
	Starts, Ends int // provenance block opening and closing lines seen
	Fields       []MergeAdvField
	Findings     []MergeAdvFinding
	Shards       []MergeAdvShardLine
	WrongAxis    int // line of the first citation line of the other axis inside a finding; 0 none
	IDHeading    int // line of the first unfenced `## <ID>` heading outside the block; 0 none
	NoSeverity   int // line of the first unfenced `### ` heading under `## Findings` with no severity word; 0 none
	OpenFence    int // line that opened the fence still open at the end of the file; 0 none
}

// Field returns the value of a provenance key and whether the block carries it.
func (p MergeAdvParsed) Field(key string) (string, bool) {
	for _, f := range p.Fields {
		if f.Key == key {
			return f.Value, true
		}
	}
	return "", false
}

var (
	mergeAdvKeyRE       = regexp.MustCompile(`^[a-z_]+:`)
	mergeAdvCommentRE   = regexp.MustCompile(`[ \t]+#.*$`)
	mergeAdvFenceEnd    = regexp.MustCompile("^[ \t]*(```+|~~~+)[ \t]*$")
	mergeAdvFenceStart  = regexp.MustCompile("^[ \t]*(```+[^`]*|~~~+.*)$")
	mergeAdvFenceRun    = regexp.MustCompile("^(```+|~~~+)")
	mergeAdvShardCrossG = regexp.MustCompile(`^cross-(story|section|part) group [0-9]+`)
	mergeAdvShardCross  = regexp.MustCompile(`^cross-(story|section|part)[ \t]*$`)
	mergeAdvShardPart   = regexp.MustCompile(`^(story|section|part) [0-9]+`)
	mergeAdvIDHeading   = regexp.MustCompile(`^## [A-Z]+-?[0-9]+([^A-Za-z0-9]|$)`)
	mergeAdvFindings    = regexp.MustCompile(`^## Findings[ \t]*$`)
	mergeAdvHeading     = regexp.MustCompile(`^##+[ \t]`)
	mergeAdvHashes      = regexp.MustCompile(`^#+[ \t]+`)
	mergeAdvWordFinding = regexp.MustCompile(`^[Ff]inding[ \t]+`)
	mergeAdvIDRun       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*`)
)

const (
	mergeAdvBlockOpen  = "SKILL_INVOCATION_" + "PROVENANCE v1"
	mergeAdvBlockClose = "SKILL_INVOCATION_" + "PROVENANCE_END"
)

// mergeAdvLines splits the bytes into lines the way a line reader does: on the newline, a last line with no
// newline is still a line, and a file that ends in a newline has no empty line after it. A carriage return
// stays in its line.
func mergeAdvLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	s := string(data)
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if z := strings.IndexByte(l, 0); z >= 0 {
			lines[i] = l[:z]
		}
	}
	return lines
}

// mergeAdvSeverity returns the severity word that stands first in a heading, or "" when it holds none.
func mergeAdvSeverity(h string) string {
	best, at := "", -1
	for _, w := range []string{"CRITICAL", "MAJOR", "MINOR", "NIT"} {
		if p := strings.Index(h, w); p >= 0 && (at < 0 || p < at) {
			best, at = w, p
		}
	}
	return best
}

// mergeAdvNumber is the digits of a heading read as a number: leading zeros go, and none left is 0.
func mergeAdvNumber(digits string) string {
	n := strings.TrimLeft(digits, "0")
	if n == "" {
		return "0"
	}
	return n
}

// mergeAdvShardFile maps the text after `## Shard: ` to the shard file it names.
func mergeAdvShardFile(h string) string {
	if m := mergeAdvShardCrossG.FindString(h); m != "" {
		return "cross-" + mergeAdvNumber(strings.Split(m, " ")[2]) + ".md"
	}
	if mergeAdvShardCross.MatchString(h) {
		return "cross.md"
	}
	if m := mergeAdvShardPart.FindString(h); m != "" {
		return mergeAdvNumber(strings.Split(m, " ")[1]) + ".md"
	}
	return "?"
}

// MergeFindingID is the id rule: the id a finding heading is keyed under, and whether it has one. The heading
// is a whole line that opens with two or more `#` and a blank. Emphasis marks, backticks and square brackets
// are dropped, a leading word `Finding` is skipped, and the id is the first run of letters, digits, dots and
// hyphens, less any dots and hyphens at its end; a run with no digit is no id.
func MergeFindingID(heading string) (id string, ok bool) {
	if !mergeAdvHeading.MatchString(heading) {
		return "", false
	}
	s := mergeAdvHashes.ReplaceAllString(heading, "")
	s = strings.NewReplacer("*", "", "`", "", "_", "", "[", "", "]", "").Replace(s)
	s = strings.TrimLeft(s, " \t")
	s = mergeAdvWordFinding.ReplaceAllString(s, "")
	t := mergeAdvIDRun.FindString(s)
	t = strings.TrimRight(t, ".-")
	if t == "" || !strings.ContainsAny(t, "0123456789") {
		return "", false
	}
	return t, true
}

// MergeAdvFindings reads a findings file. cite is the citation label of the pass's own axis (`stories` or
// `sections`) and other the label of the other axis, "" for none: a line of a finding that opens with
// `<cite>:` is its citation, one that opens with `<other>:` is a citation of the wrong axis.
func MergeAdvFindings(data []byte, cite, other string) MergeAdvParsed {
	var p MergeAdvParsed
	seen := map[string]bool{}
	var (
		inBlock, fence, inFindings bool
		fenceChar                  byte
		fenceLen, fenceAt          int
		open                       = -1 // index in p.Findings of the finding being read
		headingLine                int  // line of the finding heading just opened; 0 when none is open
	)
	closeFinding := func() { open, headingLine = -1, 0 }
	for i, line := range mergeAdvLines(data) {
		nr := i + 1
		if strings.Contains(line, mergeAdvBlockOpen) {
			p.Starts++
			inBlock = true
			continue
		}
		if strings.Contains(line, mergeAdvBlockClose) {
			p.Ends++
			inBlock = false
			continue
		}
		if inBlock {
			if k := mergeAdvKeyRE.FindString(line); k != "" {
				key := k[:len(k)-1]
				v := line[len(k):]
				if loc := mergeAdvCommentRE.FindStringIndex(v); loc != nil {
					v = v[:loc[0]]
				}
				v = strings.Trim(v, " \t")
				if !seen[key] {
					seen[key] = true
					p.Fields = append(p.Fields, MergeAdvField{Key: key, Value: v})
				}
			}
			continue
		}
		if !fence {
			fenceAt = nr
		}
		if fence && mergeAdvFenceEnd.MatchString(line) {
			run := strings.NewReplacer(" ", "", "\t", "").Replace(line)
			if run[0] == fenceChar && len(run) >= fenceLen {
				fence = false
				continue
			}
		}
		if !fence && mergeAdvFenceStart.MatchString(line) {
			fence = true
			rest := strings.TrimLeft(line, " \t")
			fenceChar = rest[0]
			fenceLen = len(mergeAdvFenceRun.FindString(rest))
			continue
		}
		if fence {
			continue
		}
		if strings.HasPrefix(line, "## Shard: ") {
			p.Shards = append(p.Shards, MergeAdvShardLine{Line: nr, File: mergeAdvShardFile(line[len("## Shard: "):])})
		}
		if p.IDHeading == 0 && mergeAdvIDHeading.MatchString(line) {
			p.IDHeading = nr
		}
		if strings.HasPrefix(line, "## ") {
			closeFinding()
			inFindings = mergeAdvFindings.MatchString(line)
			continue
		}
		if inFindings && strings.HasPrefix(line, "### ") {
			closeFinding()
			sev := mergeAdvSeverity(line)
			if sev == "" {
				if p.NoSeverity == 0 {
					p.NoSeverity = nr
				}
				continue
			}
			f := MergeAdvFinding{Line: nr, Severity: sev}
			f.ID, _ = MergeFindingID(line)
			p.Findings = append(p.Findings, f)
			open, headingLine = len(p.Findings)-1, nr
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if !inFindings || headingLine == 0 {
			continue
		}
		f := &p.Findings[open]
		switch {
		case strings.HasPrefix(line, cite+":"):
			f.CiteLines++
			f.Cited = strings.NewReplacer(" ", "", "\t", "").Replace(line[len(cite)+1:])
		case strings.HasPrefix(line, "quote:"):
			f.Quotes = append(f.Quotes, strings.TrimRight(strings.TrimLeft(line[len("quote:"):], " \t"), " \t\r"))
		case other != "" && strings.HasPrefix(line, other+":"):
			if p.WrongAxis == 0 {
				p.WrongAxis = nr
			}
		}
	}
	if fence {
		p.OpenFence = fenceAt
	}
	return p
}
