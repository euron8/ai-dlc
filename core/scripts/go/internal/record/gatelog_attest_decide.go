package record

import (
	"bytes"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// GatelogAttestState is what the log says of one sprint's attestation at one digest.
type GatelogAttestState string

const (
	GatelogAttested      GatelogAttestState = "PASS"    // Span is the accepted line's
	GatelogAttestRevoked GatelogAttestState = "REVOKED" // Line withdraws what Granted gave
	GatelogAttestChanged GatelogAttestState = "CHANGED" // attested, at another digest
	GatelogAttestLocated GatelogAttestState = "LOCATE"  // Line holds a span that Why refuses
	GatelogAttestNone    GatelogAttestState = "NONE"
)

// GatelogAttestation is the answer, with lines counted from 1.
type GatelogAttestation struct {
	State         GatelogAttestState
	Span          string
	Line, Granted int
	Why           string
}

const (
	gatelogSpanHead  = `H2_ATTESTED v1 sprint=`
	gatelogSpanTail  = `(?: at=[0-9A-Za-z:-]+)?(?: items=[0-9,]+)?(?: mechanical=check-17-bypass:PASS)?`
	gatelogLead      = "[ \t]*(?:- )?[ \t]*(?:\\*\\*)?`?"
	gatelogTail      = "`?(?:\\*\\*)?\\.?[ \t]*"
	gatelogDecorated = " \t*_`"
)

var (
	gatelogFenceRE     = regexp.MustCompile("^(?:   |  | )?(```|~~~)")
	gatelogIndentRE    = regexp.MustCompile("^(?:    |\t| \t|  \t|   \t)")
	gatelogTableRE     = regexp.MustCompile(`^ *\|`)
	gatelogColumnRE    = regexp.MustCompile(`^(?:result|verdict|status|outcome)$`)
	gatelogPassStartRE = regexp.MustCompile(`^PASS(?:ED)?(?:[^0-9A-Za-z_]|$)`)
	gatelogPassWholeRE = regexp.MustCompile(`^PASS(?:ED)?(?: \([^()]*\))?\.?$`)
	gatelogRevokeRE    = regexp.MustCompile(`VOID|REVOKE|RETRACT|SUPERSEDE|INVALID`)
	gatelogVoidedRE    = regexp.MustCompile(`ATTESTATION (?:ABOVE |LINE )?(?:IS|WAS) (?:NOW )?(?:VOID|REVOKED|RETRACTED|WITHDRAWN|INVALID)`)
)

// GatelogAttest reads the attestation of one sprint at one digest out of the log. The line is pasted into the
// log by hand, so a span counts only where it stands alone: on its own line, or in a table cell of a row whose
// every result column says PASS, under both ways a table line can be cut into cells. A span in a code block or
// a comment, or among other words, is found and refused with the reason, never granted. The last word stands:
// a later line that voids the span withdraws it, and a later accepted span gives it again.
func GatelogAttest(data []byte, sprint int, digest string) GatelogAttestation {
	head := gatelogSpanHead + strconv.Itoa(sprint) + " digest="
	this := gatelogSpanJudge(head + regexp.QuoteMeta(digest) + gatelogSpanTail)
	other := gatelogSpanJudge(head + "[0-9a-f]+" + gatelogSpanTail)
	located := regexp.MustCompile(`(?:^|[^0-9A-Za-z])(?:` + head + "[0-9a-f]+)")

	var got GatelogAttestation
	var pass, revoked, changed, found bool
	var header, prev string
	var prevTable bool
	rows, fence, comment := 0, "", false
	for i, l := range splitLines(bytes.ReplaceAll(data, []byte{0}, []byte{0x1a})) {
		n := i + 1
		l = strings.TrimSuffix(l, "\r")
		span := located.MatchString(l)

		blocked := ""
		switch {
		case fence != "":
			blocked = "inside a fenced code block"
			if m := gatelogFenceRE.FindStringSubmatch(l); m != nil && m[1] == fence {
				fence = ""
			}
		case gatelogFenceRE.MatchString(l):
			fence, blocked = gatelogFenceRE.FindStringSubmatch(l)[1], "on a code fence line"
		case comment:
			blocked, comment = "inside an HTML comment block", !strings.Contains(l, "-->")
		case strings.HasPrefix(strings.TrimLeft(l, " \t"), "<!--") && !strings.Contains(strings.TrimLeft(l, " \t")[4:], "-->"):
			blocked, comment = "inside an HTML comment block", true
		case gatelogIndentRE.MatchString(l):
			blocked = "inside an indented code block"
		}
		if blocked != "" {
			prevTable, rows, header, prev = false, 0, "", ""
			if span && !pass && !revoked {
				got.Line, got.Why = n, blocked
			}
			found = found || span
			continue
		}

		table := gatelogTableRE.MatchString(l)
		switch {
		case !table:
			rows, header = 0, ""
		case gatelogRuleRE.MatchString(l):
			if prevTable && rows == 1 && header == "" {
				header = prev
			}
			prevTable, prev = true, l
			continue
		default:
			if !prevTable {
				rows, header = 0, ""
			}
			rows++
		}
		prevTable, prev = table, l

		if span && this.span.MatchString(l) {
			if cite, why := this.judge(l, table, header); why == "" {
				pass, revoked = true, false
				got = GatelogAttestation{Span: cite, Line: n, Granted: n}
				continue
			}
		}
		if pass && gatelogRevokes(l, this.span) {
			pass, revoked = false, true
			got = GatelogAttestation{Line: n, Granted: got.Granted}
			continue
		}
		if !span {
			continue
		}
		_, why := other.judge(l, table, header)
		if why == "" {
			changed = true
			continue
		}
		found = true
		if !pass && !revoked {
			got.Line, got.Why = n, why
		}
	}
	switch {
	case pass:
		got.State = GatelogAttested
	case revoked:
		got.State = GatelogAttestRevoked
	case changed:
		got = GatelogAttestation{State: GatelogAttestChanged}
	case found:
		got.State = GatelogAttestLocated
	default:
		got.State = GatelogAttestNone
	}
	return got
}

// gatelogRevokes says whether a line withdraws the attestation given: it carries the span and a word that
// voids, or it says that the attestation is void and names no digest.
// A voiding word withdraws in either reading.
func gatelogRevokes(l string, span *regexp.Regexp) bool {
	u := strings.ToUpper(strings.ToLower(l))
	if span.MatchString(l) {
		return gatelogRevokeRE.MatchString(u)
	}
	return !strings.Contains(l, "digest=") && gatelogVoidedRE.MatchString(u)
}

type gatelogSpan struct{ span, alone *regexp.Regexp }

func gatelogSpanJudge(expr string) gatelogSpan {
	return gatelogSpan{regexp.MustCompile(expr), regexp.MustCompile("^" + gatelogLead + "(?:" + expr + ")" + gatelogTail + "$")}
}

// judge gives the accepted span, or why this line's is refused. A table line is cut both ways, and both must
// accept it: one stray bar moves every later cell, so either way alone can be led to a false PASS.
func (j gatelogSpan) judge(l string, table bool, header string) (cite, why string) {
	if !table {
		if !j.alone.MatchString(l) {
			return "", "inside other text"
		}
		return j.span.FindString(l), ""
	}
	cite, why = j.judgeRow(l, header, false)
	if why != "" {
		return "", why
	}
	if _, why = j.judgeRow(l, header, true); why != "" {
		return "", why + " (reading every pipe as a cell border, as GitHub renders it)"
	}
	return cite, ""
}

func (j gatelogSpan) judgeRow(l, header string, everyBar bool) (cite, why string) {
	cells := gatelogCells(l, everyBar)
	at := -1
	for i, c := range cells {
		if j.alone.MatchString(c) {
			at = i
			break
		}
	}
	if at < 0 {
		return "", "inside other text"
	}
	if header == "" {
		return "", "in a table row with no header row above its separator"
	}
	named := false
	for i, h := range gatelogCells(header, everyBar) {
		h = strings.NewReplacer(" ", "", "*", "", "_", "", "`", "").Replace(h)
		// The cell under a column that is a result column in either reading is judged.
		plain := gatelogColumnRE.MatchString(base.LowerASCII(h))
		if !plain && !gatelogColumnRE.MatchString(strings.ToLower(strings.ToUpper(h))) {
			continue
		}
		named = named || plain
		v := ""
		if i < len(cells) {
			v = strings.Trim(cells[i], gatelogDecorated)
		}
		u := strings.ToUpper(strings.ToLower(v))
		switch {
		case !gatelogPassStartRE.MatchString(v):
			return "", "in a row whose " + h + " cell does not begin PASS"
		case !gatelogPassWholeRE.MatchString(v):
			return "", "in a row whose " + h + " cell carries more than PASS and one parenthetical"
		case gatelogRevokeRE.MatchString(u) || strings.Contains(u, "FAIL"):
			return "", "in a row whose " + h + " cell carries a failure word after PASS"
		}
	}
	if !named {
		return "", "in a table whose header names no Result, Verdict, Status or Outcome column"
	}
	return j.span.FindString(cells[at]), ""
}

// gatelogCells cuts a table line into its cells. `\|` never ends a cell. With everyBar each other bar does, as
// GitHub renders a table; without it a bar inside a code span is part of its cell, a span being closed by the
// next run of exactly as many backquotes as opened it.
func gatelogCells(l string, everyBar bool) []string {
	l = strings.TrimPrefix(strings.TrimLeft(l, " "), "|")
	if t := strings.TrimRight(l, " "); strings.HasSuffix(t, "|") {
		l = t[:len(t)-1]
	}
	var out []string
	start := 0
	for i := 0; i < len(l); {
		switch {
		case strings.HasPrefix(l[i:], `\|`):
			i += 2
		case l[i] == '`' && !everyBar:
			run := gatelogRun(l, i)
			next := i + run
			for p := next; p < len(l); {
				r := gatelogRun(l, p)
				if r == run {
					next = p + r
					break
				}
				p += max(r, 1)
			}
			i = next
		case l[i] == '|':
			out = append(out, l[start:i])
			i++
			start = i
		default:
			i++
		}
	}
	return append(out, l[start:])
}

// gatelogRun is how many backquotes stand at p.
func gatelogRun(l string, p int) int {
	n := 0
	for p+n < len(l) && l[p+n] == '`' {
		n++
	}
	return n
}
