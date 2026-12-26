package round

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The readers of a pass's and a record's text. Letters and blanks are matched byte for byte: a blank is one
// of space, tab, newline, vertical tab, form feed and carriage return; only A to Z have a lower case and only
// a to z an upper one.

// convKeep keeps the bytes of s that keep says to keep.
func convKeep(s string, keep func(byte) bool) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if keep(s[i]) {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// The three verdicts a pass may stamp.
const (
	convVerdictMet       = "EXIT_CONDITION_MET"
	convVerdictNotMet    = convNotMet
	convVerdictDivergent = "DIVERGENT_HARD_BLOCK"
)

// convNormalizeVerdict is a verdict as it is compared: letters raised, every run of other bytes one
// underscore, and no underscore at either end.
func convNormalizeVerdict(raw string) string {
	up := base.UpperASCII(raw)
	b := make([]byte, 0, len(up))
	for i := 0; i < len(up); i++ {
		c := up[i]
		if c >= 'A' && c <= 'Z' {
			b = append(b, c)
		} else if len(b) == 0 || b[len(b)-1] != '_' {
			b = append(b, '_')
		}
	}
	s := strings.TrimPrefix(string(b), "_")
	return strings.TrimSuffix(s, "_")
}

// convFirstToken is the first word of a record's value, lowered: backticks and the blanks before it go, and
// it ends at the first blank, `.`, `,`, `;` or dash (the plain one, the long one or the middle one). wide says that
// a blank and a letter are read as a UTF-8 locale reads them.
func convFirstToken(v string, wide bool) string {
	blank := func(c rune) bool { return c < utf8.RuneSelf && base.IsSpaceC(byte(c)) }
	lower := base.LowerASCII
	if wide {
		blank, lower = base.IsSpaceEither, base.FoldEither
	}
	t := strings.TrimLeftFunc(convKeep(v, func(c byte) bool { return c != '`' }), blank)
	if i := strings.IndexFunc(t, func(c rune) bool { return blank(c) || c == '.' || c == ',' || c == ';' || c == '-' }); i >= 0 {
		t = t[:i]
	}
	for _, dash := range []string{"\u2014", "\u2013"} {
		if i := strings.Index(t, dash); i >= 0 {
			t = t[:i]
		}
	}
	return lower(t)
}

// convShaPair says whether a word is a `<stem>=<sha>` pair: it does not open with the separator, and a
// separator (`=` or `@`) after its first byte is followed by a hex digit.
func convShaPair(t string) bool {
	if t == "" || t[0] == '=' || t[0] == '@' {
		return false
	}
	for j := 1; j+1 < len(t); j++ {
		if (t[j] == '=' || t[j] == '@') && base.IsXDigitC(t[j+1]) {
			return true
		}
	}
	return false
}

// convShaKey is the key an artifact sha value is compared by. A list of `<stem>=<sha>` pairs (the separator
// may be `@`) is its pairs with A to F lowered and `@` read as `=`, sorted and joined by one space, so two
// lists are equal exactly when they hold the same pairs. Anything else is its hex digits alone, as written.
func convShaKey(v string) string {
	hexOnly := func() string { return convKeep(v, base.IsXDigitC) }
	if !strings.ContainsAny(v, "=@") {
		return hexOnly()
	}
	words := base.FieldsAwk(v)
	for _, t := range words {
		if !convShaPair(t) {
			return hexOnly()
		}
	}
	for i, t := range words {
		b := []byte(t)
		for k, c := range b {
			switch {
			case c >= 'A' && c <= 'F':
				b[k] = c + 'a' - 'A'
			case c == '@':
				b[k] = '='
			}
		}
		words[i] = string(b)
	}
	sort.Strings(words)
	return strings.Join(words, " ")
}

// The opening and closing lines of a resolution record's block.
const (
	convRecordOpen  = "ADVERSARIAL_" + "RESOLUTION v1"
	convRecordClose = "ADVERSARIAL_" + "RESOLUTION_END"
)

// convRecordField is the value of the first line of a key inside a resolution record's block, without the
// spaces and tabs after the colon; "" when there is none.
func convRecordField(data []byte, key string) string {
	in := false
	for _, l := range mergeAdvLines(data) {
		if strings.Contains(l, convRecordOpen) {
			in = true
			continue
		}
		if strings.Contains(l, convRecordClose) {
			in = false
		}
		if in && strings.HasPrefix(l, key+":") {
			return strings.TrimLeft(l[len(key)+1:], " \t")
		}
	}
	return ""
}

// convLedgerStream is the sha256 of the merge's newest row per path in a write ledger read as a run of JSON
// values, however they stand on its lines; a value that is no object is passed over. ok is false when the bytes
// are no such run.
func convLedgerStream(data []byte) (rows map[string]string, ok bool) {
	rows = map[string]string{}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	for {
		var one json.RawMessage
		if err := d.Decode(&one); err != nil {
			return rows, err == io.EOF
		}
		var row map[string]json.RawMessage
		if json.Unmarshal(one, &row) != nil {
			continue
		}
		text := func(key string) (s string) {
			_ = json.Unmarshal(row[key], &s)
			return s
		}
		if text("kind") == record.ArtifactKindSeal && text("actor") == seal.ProgramActor+mergeAdvOutProgram {
			rows[text("path")] = text("sha256")
		}
	}
}

// convLedgerLines reads a write ledger that is no run of JSON values line by line: rows is the merge's newest
// row per path over the lines that are such a run, and lost is every other line that is not blank.
func convLedgerLines(data []byte) (rows map[string]string, lost [][]byte) {
	rows = map[string]string{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		one, ok := convLedgerStream(line)
		if !ok {
			lost = append(lost, line)
			continue
		}
		for path, sha := range one {
			rows[path] = sha
		}
	}
	return rows, lost
}

// convLedgerNames says whether a line that could not be read may name a file: the name stands on it after a
// slash or a quote, or the line writes a character behind a backslash (other than a slash), which could spell any
// name.
func convLedgerNames(lost [][]byte, name string) bool {
	for _, line := range lost {
		if bytes.Contains(line, []byte("/"+name)) || bytes.Contains(line, []byte("\""+name)) {
			return true
		}
		for i, c := range line {
			if c == '\\' && (i+1 == len(line) || line[i+1] != '/') {
				return true
			}
		}
	}
	return false
}

// convBadBytes says where a file with one block holds bytes that are not UTF-8 text. head is the first such place
// from the file's first line through the last line that closes the block: the field, on its own line or on one that
// goes on with it, or the line's number where no field is. body is the first line after that. A file with no closing
// line is all head. "" for neither.
func convBadBytes(data []byte, opens, closes string) (head, body string) {
	lines := mergeAdvLines(data)
	end := len(lines) - 1
	for i := end; i >= 0; i-- {
		if strings.Contains(lines[i], closes) {
			end = i
			break
		}
	}
	in, key := false, ""
	for i, l := range lines {
		switch {
		case strings.Contains(l, opens):
			in, key = true, ""
		case strings.Contains(l, closes):
			in, key = false, ""
		}
		if k := strings.IndexByte(l, ':'); in && k > 0 && convKeep(l[:k], convKeyByte) == l[:k] {
			key = l[:k]
		}
		if utf8.ValidString(l) {
			continue
		}
		at := "line " + convItoa(i+1)
		if i > end {
			return "", at
		}
		if key != "" {
			at = "`" + key + "`"
		}
		return at, ""
	}
	return "", ""
}

const convNotUTF8 = " holds bytes that are not UTF-8 text"

// convBadPass says what in a pass's block cannot be read one way, and why: bytes that are not text, or a letter or a
// blank outside ASCII in a value whose reading turns on the locale. body is convBadBytes' second answer.
func convBadPass(data []byte) (head, body string) {
	head, body = convBadBytes(data, mergeAdvBlockOpen, mergeAdvBlockClose)
	if head != "" {
		return head + convNotUTF8, body
	}
	switch {
	case !convASCII(ConvBlockField(data, "verdict")):
		head = "`verdict` holds a character outside ASCII"
	case convShaOdd(ConvBlockField(data, "artifact_sha")):
		head = "`artifact_sha` holds a character outside ASCII"
	case convWideBlank(ConvBlockField(data, "artifact")):
		head = "`artifact` holds a blank that is no plain space"
	}
	return head, body
}

func convASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// convShaOdd says whether an artifact sha value that is no list of pairs holds a character outside ASCII: in some
// locales such a letter is a hex digit. In a list of pairs it is part of a name and compared as written.
func convShaOdd(v string) bool { return !convASCII(v) && !strings.Contains(convShaKey(v), "=") }

// convShaWordOdd says whether a repair record's sha value holds a word outside ASCII long enough to be a sha256,
// with or without its stem. Its readers take whole words, some of them cut at every C
// blank, so a shorter word is no sha in any locale.
func convShaWordOdd(v string) bool {
	return slices.ContainsFunc(convJ2Words(v), func(t string) bool {
		if i := strings.IndexAny(t, "=@"); i >= 0 {
			t = t[i+1:]
		}
		return !convASCII(t) && utf8.RuneCountInString(t) >= 64
	})
}

// convWideBlank says whether a value holds a character outside ASCII that some locale takes for a blank.
func convWideBlank(s string) bool {
	return strings.ContainsFunc(s, func(c rune) bool { return c >= utf8.RuneSelf && base.IsSpaceEither(c) })
}

// convHeader is what the count lines of a pass's block say beyond its two severity counts.
type convHeader struct {
	Underived string // the digits of the first findings_major_underived line; "" when absent or without digits
	Repair    string // the same for findings_major_repair_introduced
	HasRepair bool   // the block carries a findings_major_repair_introduced line
	Merged    bool   // the block carries a shard_tool_use_ids line, which only the merge writes
	Measure   string // the second word of the first repair_share_measure line; "" when there is none
	Paired    string // the digits of the first findings_critical_paired line, leading zeros dropped; "0" when none
}

// convHeaderRead reads the count lines of a pass's block.
func convHeaderRead(data []byte) convHeader {
	h := convHeader{Paired: "0"}
	in := false
	var seenU, seenM, seenP bool
	for _, l := range mergeAdvLines(data) {
		if strings.Contains(l, mergeAdvBlockOpen) {
			in = true
			continue
		}
		if strings.Contains(l, mergeAdvBlockClose) {
			in = false
		}
		if !in {
			continue
		}
		if v, ok := strings.CutPrefix(l, "findings_major_underived:"); ok && !seenU {
			seenU, h.Underived = true, convOnlyDigits(v)
		}
		if v, ok := strings.CutPrefix(l, "findings_major_repair_introduced:"); ok && !h.HasRepair {
			h.HasRepair, h.Repair = true, convOnlyDigits(v)
		}
		if strings.HasPrefix(l, "shard_tool_use_ids:") {
			h.Merged = true
		}
		if strings.HasPrefix(l, "repair_share_measure:") && !seenM {
			seenM = true
			if w := base.FieldsAwk(l); len(w) > 1 {
				h.Measure = w[1]
			}
		}
		if v, ok := strings.CutPrefix(l, "findings_critical_paired:"); ok && !seenP {
			seenP = true
			if d := strings.TrimLeft(convOnlyDigits(v), "0"); d != "" {
				h.Paired = d
			}
		}
	}
	return h
}
