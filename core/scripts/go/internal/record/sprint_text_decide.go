package record

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The four states of a file's stories block.
const (
	SprintNoBlock   = "no-block"   // no stories key: a sprint before its stories exist
	SprintEmpty     = "empty"      // a stories key over nothing but comments: what roll writes
	SprintOK        = "ok"         // a mapping with at least one entry
	SprintNoEntries = "no-entries" // content that yields no entry key: the list form, or a misindent
)

// SprintEntry is one story entry of a status file.
type SprintEntry struct {
	Key    string
	Fields map[string]string // each field at the entry's field indent, its value with quotes or comment off
	Line   int               // the key's line, from 1
	// DeferredMisindent is set when a deferred_acs line sits at an indent that is not the entry's field
	// indent: the reason, for the reader. Such a field is refused, never dropped.
	DeferredMisindent string
}

// SprintHousekeeping is one close block. A block whose number cannot be read is no sprint's: its Sprint is -1, and
// the file is read all the same.
type SprintHousekeeping struct {
	Sprint int               // -1 when the key's number cannot be read
	Line   int               // the key's line, from 1
	Fields map[string]string // envelope_status, closure_evidence, closed_at, retro_doc: unquoted
}

// SprintFile is one status file, read.
type SprintFile struct {
	Raw          []byte // the bytes on disk
	Text         string // the same with every line ending folded to a line feed, for reading only
	HasSprint    bool   // the key is there, its number read or not
	Sprint       int    // of no meaning when Unanswered is set
	Unanswered   error  // why the file answers nothing: a NUL byte in it, else a `sprint:` number that cannot be held
	NulLine      int    // the line, from 1, of the NUL byte that leaves the sprint unread; 0 for none
	HasStatus    bool
	Status       string
	Top          map[string]string // every column-0 `key: value` scalar, first occurrence, unquoted
	Name         string
	Variant      string
	Intensity    string // validation_intensity
	PlannedClose string
	Housekeeping []SprintHousekeeping
	StoriesState string
	Entries      []SprintEntry
}

// sprintIsSpace is the white space the schema's language strips.
func sprintIsSpace(r rune) bool {
	return r >= 0x1c && r <= 0x1f || unicode.IsSpace(r)
}

func sprintStrip(s string) string  { return strings.TrimFunc(s, sprintIsSpace) }
func sprintLStrip(s string) string { return strings.TrimLeftFunc(s, sprintIsSpace) }

// sprintIndent is how many characters of white space open the line.
func sprintIndent(ln string) int {
	return utf8.RuneCountInString(ln) - utf8.RuneCountInString(sprintLStrip(ln))
}

// sprintFold turns every line ending into a line feed. Files are read with it and never written from it.
func sprintFold(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// sprintSplit cuts raw text into lines and each line's own ending ("\n", "\r\n", "\r", or "" for the last).
// The texts are exactly strings.Split(sprintFold(raw), "\n"); texts[i]+ends[i], joined, is raw.
func sprintSplit(raw string) (texts, ends []string) {
	start := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\n':
			texts, ends = append(texts, raw[start:i]), append(ends, "\n")
			start = i + 1
		case '\r':
			end := "\r"
			if i+1 < len(raw) && raw[i+1] == '\n' {
				end = "\r\n"
			}
			texts, ends = append(texts, raw[start:i]), append(ends, end)
			i += len(end) - 1
			start = i + 1
		}
	}
	return append(texts, raw[start:]), append(ends, "")
}

// sprintJoin is the inverse of sprintSplit.
func sprintJoin(texts, ends []string) string {
	var b strings.Builder
	for i, t := range texts {
		b.WriteString(t)
		b.WriteString(ends[i])
	}
	return b.String()
}

// sprintRestoreEnds gives new text (line feeds only) the line endings of the file it was made from: every
// line the edit left alone, counted from the top and from the bottom, keeps its own ending; a line the edit
// wrote takes the ending the file's first line has. The file's last-newline state is kept too.
func sprintRestoreEnds(raw, edited string) string {
	oldT, oldE := sprintSplit(raw)
	if !strings.HasSuffix(sprintFold(raw), "\n") && raw != "" {
		edited = strings.TrimSuffix(edited, "\n")
	}
	newT := strings.Split(edited, "\n")
	style := "\n"
	if oldE[0] != "" {
		style = oldE[0]
	}
	newE := make([]string, len(newT))
	for i := range newE {
		newE[i] = style
	}
	newE[len(newE)-1] = ""
	top := 0
	for top < len(oldT)-1 && top < len(newT)-1 && oldT[top] == newT[top] {
		newE[top] = oldE[top]
		top++
	}
	for o, n := len(oldT)-2, len(newT)-2; o >= top && n >= top && oldT[o] == newT[n] && oldT[len(oldT)-1] == newT[len(newT)-1]; o, n = o-1, n-1 {
		newE[n] = oldE[o]
	}
	return sprintJoin(newT, newE)
}

// sprintStripValue is one scalar as the line reader sees it: quotes off, or an inline comment off. The comment
// of an unquoted value opens at the first `#` after a space or a tab, as sprintCommentRE has it.
func sprintStripValue(v string) string {
	v = sprintStrip(v)
	if v != "" && (v[0] == '\'' || v[0] == '"') {
		if end := strings.IndexByte(v[1:], v[0]); end != -1 {
			return v[1 : 1+end]
		}
		return v[1:]
	}
	for i := 1; i < len(v); i++ {
		if v[i] == '#' && base.IsBlank(v[i-1]) {
			v = v[:i]
			break
		}
	}
	return sprintStrip(v)
}

// sprintUnquote reads a scalar this package wrote: inside double quotes a backslash escapes the next
// character. Anything else reads as sprintStripValue reads it.
func sprintUnquote(v string) string {
	v = sprintStrip(v)
	if v == "" || v[0] != '"' {
		return sprintStripValue(v)
	}
	var b strings.Builder
	for i := 1; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v):
			i++
			b.WriteByte(v[i])
		case v[i] == '"':
			return b.String()
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// sprintQuote writes text between double quotes so that sprintUnquote reads it back.
func sprintQuote(v string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), `"`, `\"`) + `"`
}

// sprintNumber reads digits as a sprint number or a count. One that does not fit, or that has no next number,
// is an error: read as the largest number it would stand for another.
func sprintNumber(digits string) (int, error) {
	n, err := strconv.Atoi(digits)
	if err != nil || n == math.MaxInt {
		return 0, fmt.Errorf("the number %s is too large to read", digits)
	}
	return n, nil
}

// sprintTop reads the sprint number and the status from the top-level keys. A housekeeping key and an
// indented status never match: the schema's patterns are anchored at column 0. A sprint key whose number
// cannot be read is there all the same, and is an error.
func sprintTop(s *SprintSchema, text string) (sprint int, hasSprint bool, status string, hasStatus bool, err error) {
	if m := s.SprintRE.FindStringSubmatch(text); m != nil {
		hasSprint = true
		if sprint, err = sprintNumber(m[1]); err != nil {
			err = fmt.Errorf("`sprint:`: %w", err)
		}
	}
	if m := s.StatusRE.FindStringSubmatch(text); m != nil {
		status, hasStatus = m[1], true
	}
	return
}

var (
	sprintTopScalarRE = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*):[ \t]*(.*?)[ \t]*$`)
	sprintHouseField  = regexp.MustCompile(`^[ \t]+([A-Za-z_][A-Za-z0-9_]*):[ \t]*(.*?)[ \t]*$`)
)

// sprintParsed reads one status file's bytes for a reader that answers from them: a file that answers
// nothing is a refusal naming it.
func sprintParsed(s *SprintSchema, raw []byte, at string) (SprintFile, error) {
	return sprintOrRefuse(sprintParseFile(s, raw), at)
}

// sprintReader reads the bytes of a view.
type sprintReader func(s *SprintSchema, raw []byte, at string) (SprintFile, error)

// sprintParsedNulAsText is sprintParsed with a NUL byte read as text: for a commit already in history, and for the two
// readers of SprintNextNulAsText.
func sprintParsedNulAsText(s *SprintSchema, raw []byte, at string) (SprintFile, error) {
	return sprintOrRefuse(sprintParseBytes(s, raw), at)
}

// sprintParsedFrozen is sprintParsed for the frozen or handoff commit: the refusal of a NUL byte says the way out, on
// the one line a caller may print of it.
func sprintParsedFrozen(s *SprintSchema, raw []byte, at string) (SprintFile, error) {
	f, err := sprintParsed(s, raw, at)
	var se *SprintError
	if bytes.IndexByte(raw, 0) >= 0 && errors.As(err, &se) {
		se.Msg += "; mend the file, commit it, and run again at the new commit"
	}
	return f, err
}

func sprintOrRefuse(f SprintFile, at string) (SprintFile, error) {
	if f.Unanswered != nil {
		err := sprintBroken("%s: %v", base.ShownName(at), f.Unanswered)
		err.Unanswered, err.NulLine = f.Unanswered, f.NulLine
		return SprintFile{}, err
	}
	return f, nil
}

// sprintParseFile reads one status file's bytes. The caller looks at Unanswered before anything else.
func sprintParseFile(s *SprintSchema, raw []byte) SprintFile {
	f := sprintParseBytes(s, raw)
	if i := bytes.IndexByte(raw, 0); i >= 0 {
		f.Unanswered = fmt.Errorf("it holds a NUL byte at line %d", strings.Count(sprintFold(string(raw[:i])), "\n")+1)
	}
	return f
}

// sprintParseBytes is sprintParseFile without the look for a NUL byte.
func sprintParseBytes(s *SprintSchema, raw []byte) SprintFile {
	f := SprintFile{Raw: raw, Text: sprintFold(string(raw)), Top: map[string]string{}}
	f.Sprint, f.HasSprint, f.Status, f.HasStatus, f.Unanswered = sprintTop(s, f.Text)
	lines := strings.Split(f.Text, "\n")
	f.NulLine = sprintNulLine(s, lines)
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if m := s.HouseRE.FindStringSubmatch(ln); m != nil {
			h := SprintHousekeeping{Line: i + 1, Fields: map[string]string{}}
			var err error
			if h.Sprint, err = sprintNumber(m[1]); err != nil {
				h.Sprint = -1
			}
			// The block is the key line and every blank or indented line under it.
			for i+1 < len(lines) && (lines[i+1] == "" || lines[i+1][0] == ' ' || lines[i+1][0] == '\t') {
				i++
				if fm := sprintHouseField.FindStringSubmatch(lines[i]); fm != nil {
					if _, dup := h.Fields[fm[1]]; !dup {
						h.Fields[fm[1]] = sprintUnquote(fm[2])
					}
				}
			}
			f.Housekeeping = append(f.Housekeeping, h)
			continue
		}
		if m := sprintTopScalarRE.FindStringSubmatch(ln); m != nil && m[2] != "" {
			if _, dup := f.Top[m[1]]; !dup {
				f.Top[m[1]] = sprintUnquote(m[2])
			}
		}
	}
	f.Name, f.Variant = f.Top["name"], f.Top["variant"]
	f.Intensity, f.PlannedClose = f.Top["validation_intensity"], f.Top["planned_close"]
	f.StoriesState, f.Entries = sprintParseEntries(s, f.Text)
	return f
}

// sprintNulLine is the line, from 1, of the NUL byte that leaves the sprint unread; 0 for none. It is a line that holds
// one, begins with `sprint:` once its NUL bytes are taken out, and stands before the first line the schema reads, or,
// when the schema reads no line, the first NUL byte of the file. A NUL byte beside a `sprint:` line that is read leaves
// the number as it is.
//
// A NUL byte that stands in the place of a letter of the key is not seen here: without it the line begins with another
// word.
func sprintNulLine(s *SprintSchema, lines []string) int {
	first := 0
	for i, ln := range lines {
		if s.SprintRE.MatchString(ln) {
			return 0
		}
		if strings.IndexByte(ln, 0) < 0 {
			continue
		}
		if strings.HasPrefix(decNulless(ln), "sprint:") {
			return i + 1
		}
		if first == 0 {
			first = i + 1
		}
	}
	return first
}

// sprintParseEntries reads the stories mapping. Indent is relative: entry keys sit at the indent of the first
// bare key under the stories key, fields at the first deeper indent inside an entry, and anything deeper
// still (a block scalar, wrapped prose) is neither.
func sprintParseEntries(s *SprintSchema, text string) (state string, entries []SprintEntry) {
	lines := strings.Split(text, "\n")
	start := -1
	for i, ln := range lines {
		if s.StoriesRE.MatchString(ln) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return SprintNoBlock, nil
	}
	entryIndent, fieldIndent := -1, -1
	cur := -1 // the entry being filled
	content := false
	for off, ln := range lines[start:] {
		if sprintStrip(ln) == "" || strings.HasPrefix(sprintLStrip(ln), "#") {
			continue
		}
		indent := sprintIndent(ln)
		if indent == 0 {
			break // the block ended
		}
		content = true
		km := s.StoryKeyRE.FindStringSubmatch(ln)
		if entryIndent < 0 {
			if km == nil {
				continue // not a bare key: keep looking for one
			}
			entryIndent = indent
		}
		// A deferred_acs line is never dropped for its indent. Inside an entry, one at any indent other than
		// the entry's field indent is recorded as misindented. Two exemptions, both the grammar's own: a bare
		// key at the entry indent is an entry key, and an entry's first field still sets the field indent.
		if cur >= 0 && !(indent == entryIndent && km != nil) && !(fieldIndent < 0 && indent > entryIndent) {
			if dm := s.StoryFieldRE.FindStringSubmatch(ln); dm != nil && dm[2] == "deferred_acs" && indent != fieldIndent {
				kind := "spaces"
				if strings.Contains(dm[1], "\t") {
					kind = "tab"
				}
				want := "(none yet)"
				if fieldIndent >= 0 {
					want = strconv.Itoa(fieldIndent)
				}
				entries[cur].DeferredMisindent = fmt.Sprintf(
					"`deferred_acs` on line %d sits at indent %d (%s), not this entry's field indent %s: a misindented or tab-indented field is refused, never dropped",
					start+off+1, indent, kind, want)
				continue
			}
		}
		switch {
		case indent == entryIndent:
			if km == nil {
				continue
			}
			entries = append(entries, SprintEntry{Key: sprintStrip(km[2]), Fields: map[string]string{}, Line: start + off + 1})
			cur = len(entries) - 1
			fieldIndent = -1
		case cur >= 0 && indent > entryIndent:
			fm := s.StoryFieldRE.FindStringSubmatch(ln)
			if fm == nil {
				continue
			}
			if fieldIndent < 0 {
				fieldIndent = indent
			}
			if indent == fieldIndent {
				entries[cur].Fields[fm[2]] = sprintStripValue(fm[3])
			}
		}
	}
	if len(entries) > 0 {
		return SprintOK, entries
	}
	if content {
		return SprintNoEntries, nil
	}
	return SprintEmpty, nil
}

// The three states of an entry's deferred_acs.
const (
	sprintDeferAbsent    = "absent"    // no such field: every file written before the field existed
	sprintDeferOK        = "ok"        // one single-line list; `[]` gives no ids
	sprintDeferMalformed = "malformed" // anything else, with the reason; never read as empty
)

// sprintDeferred reads one entry's deferred_acs. The empty value is malformed: a block list and a bare null
// both reach here as the empty string, and reading that as "none deferred" would close a sprint over an
// owed AC.
func sprintDeferred(s *SprintSchema, e SprintEntry) (state string, ids []string, why string) {
	if e.DeferredMisindent != "" {
		return sprintDeferMalformed, nil, e.DeferredMisindent
	}
	v, has := e.Fields["deferred_acs"]
	if !has {
		return sprintDeferAbsent, nil, ""
	}
	if v == "" {
		return sprintDeferMalformed, nil, "empty value: a block list or a bare null, not one inline `[..]` list"
	}
	if !(strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]")) || len(v) < 2 {
		return sprintDeferMalformed, nil, fmt.Sprintf("`%s` is not one single-line `[..]` list (an unclosed `[` is a flow list wrapped onto a second line)", v)
	}
	inner := sprintStrip(v[1 : len(v)-1])
	if inner == "" {
		return sprintDeferOK, nil, ""
	}
	var bad []string
	for _, t := range strings.Split(inner, ",") {
		t = sprintStrip(t)
		ids = append(ids, t)
		if !s.DeferredIDRE.MatchString(t) {
			bad = append(bad, "`"+t+"`")
		}
	}
	if bad != nil {
		return sprintDeferMalformed, nil, fmt.Sprintf("`%s` carries a token that is not an AC id: %s", v, strings.Join(bad, ", "))
	}
	return sprintDeferOK, ids, ""
}

// sprintFrontmatter returns a story file's frontmatter block. state: "none" (the file opens with no block),
// "open" (a block that never closes), "ok".
func sprintFrontmatter(text string) (block string, state string) {
	if !(strings.HasPrefix(text, "---\n") || strings.HasPrefix(text, "---\r\n")) {
		return "", "none"
	}
	end := strings.Index(text[3:], "\n---")
	if end == -1 {
		return "", "open"
	}
	if end < 1 {
		return "", "ok" // an empty block: `---` directly under `---`
	}
	return text[4 : 3+end], "ok"
}

// StoryFileStatus reads a story file's status from its text: the frontmatter first; the bold body header only
// for a file with no frontmatter block, cut at its first sentence break. ok is false when the file states
// none, and how then says why; otherwise how names the grammar that answered.
func (s *SprintSchema) StoryFileStatus(text string) (status, how string, ok bool) {
	if fm, st := sprintFrontmatter(text); st == "ok" {
		if m := s.FMStatusRE.FindStringSubmatch(fm); m != nil {
			return sprintStripValue(m[1]), "frontmatter", true
		}
		return "", "frontmatter block carries no `status:`", false
	}
	if m := s.HdrStatusRE.FindStringSubmatch(text); m != nil {
		v := sprintStrip(m[1])
		if cut := s.HdrCutRE.FindStringIndex(v); cut != nil {
			v = v[:cut[0]]
		}
		return sprintStrip(strings.Trim(sprintStrip(v), "`*")), "`**" + "Status" + ":**` header", true
	}
	return "", "no `status:` frontmatter and no `**" + "Status" + ":**` header", false
}

// sprintStoryField reads one declared field from a story file's text. The status keeps both grammars; every
// other field is frontmatter only.
func sprintStoryField(s *SprintSchema, text, field string) (value, how string, ok bool) {
	if field == "status" {
		return s.StoryFileStatus(text)
	}
	fm, st := sprintFrontmatter(text)
	switch st {
	case "none":
		return "", "carries no frontmatter block", false
	case "open":
		return "", "frontmatter block is unterminated", false
	}
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(field) + `:[ \t]*(.*?)[ \t]*$`)
	m := re.FindStringSubmatch(fm)
	if m == nil {
		return "", "frontmatter carries no `" + field + ":`", false
	}
	return sprintStripValue(m[1]), "frontmatter", true
}

var (
	sprintLayeredRE     = regexp.MustCompile(`^layered_ac_count:[ \t]*(.*?)[ \t]*$`)
	sprintLayeredFlowRE = regexp.MustCompile(`([A-Za-z_]+)[ \t]*:[ \t]*([0-9]+)`)
	sprintLayeredSubRE  = regexp.MustCompile(`^[ \t]+([A-Za-z_]+):[ \t]*([0-9]+)[ \t]*(?:#.*)?$`)
)

// sprintLayeredOwed is live_ops plus manual_operator from a story file's layered_ac_count, block or inline.
// ok is false when the file carries no such count: this feeds a report and must not invent a number. A count of
// the two that cannot be read, or a sum that does not fit, is an error.
func sprintLayeredOwed(text string) (n int, ok bool, err error) {
	fm, st := sprintFrontmatter(text)
	if st != "ok" {
		return 0, false, nil
	}
	lines := strings.Split(fm, "\n")
	for i, ln := range lines {
		m := sprintLayeredRE.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		found := map[string]string{}
		if strings.HasPrefix(m[1], "{") {
			for _, kv := range sprintLayeredFlowRE.FindAllStringSubmatch(m[1], -1) {
				found[kv[1]] = kv[2]
			}
		} else {
			for _, sub := range lines[i+1:] {
				if sprintStrip(sub) == "" || strings.HasPrefix(sprintLStrip(sub), "#") {
					continue
				}
				if sub[0] != ' ' && sub[0] != '\t' {
					break
				}
				if sm := sprintLayeredSubRE.FindStringSubmatch(sub); sm != nil {
					found[sm[1]] = sm[2]
				}
			}
		}
		for _, key := range []string{"live_ops", "manual_operator"} {
			digits, there := found[key]
			if !there {
				continue
			}
			count, err := sprintNumber(digits)
			if err != nil {
				return 0, false, fmt.Errorf("layered_ac_count, %s: %w", key, err)
			}
			if count > math.MaxInt-n {
				return 0, false, errors.New("layered_ac_count: the sum of live_ops and manual_operator is too large to read")
			}
			n, ok = n+count, true
		}
		return n, ok, nil
	}
	return 0, false, nil
}

var (
	sprintNeedsTipRE   = regexp.MustCompile(`^needs_tip:[ \t]*(.*?)[ \t]*$`)
	sprintNeedsTipName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

// sprintNeedsTip reads a story file's needs_tip: one single-line list of bare story names. A block sequence,
// a bare value or a wrapped list is malformed, never read as no edge. state is absent, ok or malformed.
func sprintNeedsTip(text, fileName string) (state string, names []string, why string) {
	fm, st := sprintFrontmatter(text)
	if st != "ok" {
		return sprintDeferAbsent, nil, ""
	}
	for _, ln := range strings.Split(fm, "\n") {
		m := sprintNeedsTipRE.FindStringSubmatch(strings.TrimRight(ln, "\r"))
		if m == nil {
			continue
		}
		v := m[1]
		if !(strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]")) || len(v) < 2 {
			if v == "" {
				v = "(empty value)"
			}
			return sprintDeferMalformed, nil, fmt.Sprintf("needs_tip in %s is not one single-line `[..]` list (a block sequence is refused, never read as no edge): `%s`", fileName, v)
		}
		inner := sprintStrip(v[1 : len(v)-1])
		if inner == "" {
			return sprintDeferOK, nil, ""
		}
		var bad []string
		for _, t := range strings.Split(inner, ",") {
			t = sprintStrip(t)
			names = append(names, t)
			if !sprintNeedsTipName.MatchString(t) {
				bad = append(bad, "`"+t+"`")
			}
		}
		if bad != nil {
			return sprintDeferMalformed, nil, fmt.Sprintf("needs_tip in %s carries a token that is not a bare story name: %s", fileName, strings.Join(bad, ", "))
		}
		return sprintDeferOK, names, ""
	}
	return sprintDeferAbsent, nil, ""
}

// sprintIsNumbered reports whether a file is one sprint's, asked for by its digits: leading zeros count for nothing. The
// digits asked for may be more than a number can hold. A file that names no sprint is nobody's, sprint 0's neither.
func sprintIsNumbered(f SprintFile, digits string) bool {
	return f.HasSprint && digits != "" && strings.TrimLeft(strconv.Itoa(f.Sprint), "0") == strings.TrimLeft(digits, "0")
}

// sprintIsSlot reports whether one `-` component of an entry key spells the sprint: 3, S3, 03.
func sprintIsSlot(part string, sprint int) bool {
	p := part
	if p != "" && (p[0] == 's' || p[0] == 'S') {
		p = p[1:]
	}
	p = strings.TrimLeft(p, "0")
	want := strconv.Itoa(sprint)
	if sprint == 0 {
		// "0" strips to nothing; one zero at least must have been there.
		return p == "" && strings.HasSuffix(part, "0")
	}
	return p == want
}

// sprintKeyStem is the entry key without the declared sprint: what the story file's name carries. A key that
// does not name the sprint comes back unchanged; a key naming another sprint keeps that number and fails to
// resolve, which is a finding and is meant to be.
func sprintKeyStem(key string, sprint int) string {
	var out []string
	for _, p := range strings.Split(key, "-") {
		if !sprintIsSlot(p, sprint) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return key
	}
	return strings.Join(out, "-")
}

// sprintKeyIndexStem is the stem an entry key's index is read from: only the component right after `story-`
// is the sprint slot. Every later component is the index, so `story-3-3` in sprint 3 names index 3.
func sprintKeyIndexStem(key string, sprint int) string {
	parts := strings.Split(key, "-")
	if len(parts) < 2 || parts[0] != "story" {
		return key
	}
	if sprintIsSlot(parts[1], sprint) {
		return strings.Join(append([]string{parts[0]}, parts[2:]...), "-")
	}
	return key
}

// SprintStemNames returns each key whose index stem under the sprint is `story-<idx>`, in input order.
func SprintStemNames(sprint int, keys []string, idx string) []string {
	var out []string
	for _, k := range keys {
		if k != "" && sprintKeyIndexStem(k, sprint) == "story-"+idx {
			out = append(out, k)
		}
	}
	return out
}

// sprintEnvelope is the file roll writes for a new sprint. The comment-only stories block reads back as
// SprintEmpty: a freshly rolled sprint, not a finding.
func sprintEnvelope(n int, name, variant, intensity string) string {
	lines := []string{fmt.Sprintf("sprint: %d", n)}
	if name != "" {
		lines = append(lines, "name: "+sprintQuote(name))
	}
	if variant != "" {
		lines = append(lines, "variant: "+variant)
	}
	lines = append(lines, "status: in_progress")
	if intensity != "" {
		lines = append(lines, "validation_intensity: "+intensity)
	}
	lines = append(lines, "stories:",
		"  # populated at stories-test-strategy. A MAPPING keyed by story id",
		fmt.Sprintf("  # (story-%d-<M>:), never a list: a list form matches no reader.", n))
	return strings.Join(lines, "\n") + "\n"
}

// sprintSetDone flips the top-level status to done: the first line the schema's status pattern matches.
func sprintSetDone(s *SprintSchema, text string) (string, bool) {
	loc := s.StatusRE.FindStringIndex(text)
	if loc == nil {
		return text, false
	}
	return text[:loc[0]] + "status: done" + text[loc[1]:], true
}

// sprintUpsertHousekeeping inserts or replaces one sprint's close block. A second call with the same inputs
// builds the same bytes.
func sprintUpsertHousekeeping(text string, n int, evidence, closedAt, retroDoc string) string {
	block := []string{
		fmt.Sprintf("sprint_%d_housekeeping:", n),
		"  envelope_status: done",
		"  closure_evidence: " + sprintQuote(evidence),
	}
	if closedAt != "" {
		block = append(block, "  closed_at: "+closedAt)
	}
	if retroDoc != "" {
		block = append(block, "  retro_doc: "+retroDoc)
	}
	key := regexp.MustCompile(fmt.Sprintf(`^sprint_%d_housekeeping:[ \t]*(?:#.*)?$`, n))
	lines := strings.Split(text, "\n")
	var out []string
	replaced := false
	for i := 0; i < len(lines); {
		if key.MatchString(lines[i]) {
			i++
			for i < len(lines) && (lines[i] == "" || lines[i][0] == ' ' || lines[i][0] == '\t') {
				i++
			}
			out = append(out, block...)
			replaced = true
			continue
		}
		out = append(out, lines[i])
		i++
	}
	if !replaced {
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
		out = append(out, block...)
	}
	res := strings.Join(out, "\n")
	if !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}

// sprintYAMLLead: a plain scalar may not start with any of these.
const sprintYAMLLead = "-?:,[]{}#&*!|>'\"%@`"

// sprintYAMLScalar writes a value the file can be re-read from: bare when that is safe, else double-quoted.
// The empty string is quoted too: a bare empty value is a null, which is a different value.
func sprintYAMLScalar(v string) string {
	if v == "" || strings.ContainsRune(sprintYAMLLead, rune(v[0])) || strings.Contains(v, ": ") ||
		strings.Contains(v, " #") || strings.Contains(v, "\t#") || strings.HasSuffix(v, ":") || v != sprintStrip(v) {
		return sprintQuote(v)
	}
	return v
}

var (
	sprintFieldLineRE = regexp.MustCompile(`^([ \t]*[A-Za-z_][A-Za-z0-9_]*:)([ \t]*)(.*)$`)
	sprintCommentRE   = regexp.MustCompile(`^(.*?)([ \t]+#.*)$`)
)

// sprintRewriteValue replaces only the value token of `<indent><key>:<sep><value><comment>`. The comment
// stays with the white space before it. A line with no value to see comes back unchanged.
func sprintRewriteValue(line, value string) string {
	m := sprintFieldLineRE.FindStringSubmatch(line)
	if m == nil {
		return line
	}
	head, sep, rest := m[1], m[2], m[3]
	tail := ""
	if rest == "" || (rest[0] != '\'' && rest[0] != '"') {
		if cm := sprintCommentRE.FindStringSubmatch(rest); cm != nil {
			tail = cm[2]
		}
	}
	if sep == "" {
		sep = " "
	}
	return head + sep + sprintYAMLScalar(value) + tail
}

var sprintFieldNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// The four states of a project's declared story fields.
const (
	sprintDeclNone      = "no-declaration" // no declaration, or the file it names is not there
	sprintDeclLiteral   = "none"           // the literal none: a complete answer
	sprintDeclOK        = "ok"
	sprintDeclMalformed = "malformed" // content that yields no field list; never read as empty
)

// sprintDeclaredFields reads the field list from the text of the file the project declares: one
// `field: <name>` line per field inside a fenced block, or the literal none.
func sprintDeclaredFields(text string) (state string, names, bad []string) {
	inside := false
	var body []string
	for _, ln := range strings.Split(text, "\n") {
		if strings.HasPrefix(ln, "```") {
			inside = !inside
			continue
		}
		if !inside {
			continue
		}
		s := sprintStrip(ln)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		body = append(body, s)
	}
	if len(body) == 0 {
		return sprintDeclNone, nil, nil
	}
	if len(body) == 1 && body[0] == "none" {
		return sprintDeclLiteral, nil, nil
	}
	seen := map[string]bool{}
	for _, s := range body {
		v, isField := strings.CutPrefix(s, "field:")
		v = sprintStrip(v)
		if !isField || !sprintFieldNameRE.MatchString(v) {
			bad = append(bad, s)
			continue
		}
		if !seen[v] {
			seen[v] = true
			names = append(names, v)
		}
	}
	if bad != nil || len(names) == 0 {
		return sprintDeclMalformed, nil, bad
	}
	return sprintDeclOK, names, nil
}

// sprintFieldsFileOf reads which file a layer contract's text names for the declared story fields; "" for none.
func sprintFieldsFileOf(contract string) string {
	for _, ln := range strings.Split(contract, "\n") {
		if v, ok := strings.CutPrefix(ln, "consumer_story_fields_file:"); ok {
			return strings.TrimRight(strings.TrimLeft(v, " \t\r\f\v"), " \t\r\f\v")
		}
	}
	return ""
}

// plural picks the word ending for a count.
func sprintPlural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
