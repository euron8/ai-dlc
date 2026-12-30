package record

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// closeAnchorsHeader is the text the rendered header region holds between its two marker lines.
//
//go:embed close_anchors_header.txt
var closeAnchorsHeader string

// The classes of the schema's pattern language and of the anchors file's own grammar, written for this
// module's matcher: the wide separator set, and a letter, a number or an underscore in any script.
const (
	closeAnchorsSpaceSet = CloseTextSpaceClass
	closeAnchorsWordSet  = CloseTextWordClass
	closeAnchorsSpace    = `[` + closeAnchorsSpaceSet + `]`
	closeAnchorsWord     = `[` + closeAnchorsWordSet + `]`
)

var (
	closeAnchorsEntryRE   = regexp.MustCompile(`^-` + closeAnchorsSpace + `+([A-Za-z_]` + closeAnchorsWord + `*):` + closeAnchorsSpace + `*(.*)$`)
	closeAnchorsFieldRE   = regexp.MustCompile(`^` + closeAnchorsSpace + `+([A-Za-z_]` + closeAnchorsWord + `*):` + closeAnchorsSpace + `*(.*)$`)
	closeAnchorsCommentRE = regexp.MustCompile(closeAnchorsSpace + `+#.*$`)
	closeAnchorsArchiveRE = regexp.MustCompile(`(?m)^-` + closeAnchorsSpace + `+sprint:` + closeAnchorsSpace + `*([0-9]+)` + closeAnchorsSpace + `*$`)
)

// CloseAnchorsField is one field the schema declares for an entry.
type CloseAnchorsField struct {
	Name     string
	Required bool
	Pattern  string   // "" when the schema gives none
	Enum     []string // nil when the schema gives none
	Desc     string
}

// CloseAnchorsSchema is what the anchors schema file says.
type CloseAnchorsSchema struct {
	Label       string              // the generated region's label
	Fields      []CloseAnchorsField // in the schema's own order
	HeaderLines []string            // the header text the schema carries
	// The one commit that may go straight to the trunk. HasBackfill is false when the schema has no usable
	// block: no subject pattern, or no path.
	HasBackfill     bool
	BackfillSubject string
	BackfillExample string
	BackfillPaths   []string
}

// Field returns the declared field of that name.
func (s CloseAnchorsSchema) Field(name string) (CloseAnchorsField, bool) {
	for _, f := range s.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return CloseAnchorsField{}, false
}

// closeAnchorsObject reads a JSON object's members in the order they are written; a name written twice
// keeps its first place and its last value.
func closeAnchorsObject(raw json.RawMessage) (names []string, values map[string]json.RawMessage, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, nil, errors.New("not an object")
	}
	values = map[string]json.RawMessage{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		name, ok := tok.(string)
		if !ok {
			return nil, nil, errors.New("a member name is not text")
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		if _, seen := values[name]; !seen {
			names = append(names, name)
		}
		values[name] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, nil, errors.New("text after the object")
	}
	return names, values, nil
}

// CloseAnchorsParseSchema reads the schema file's bytes. It refuses a file that is not one JSON object,
// one with no label, no field table or no header lines, and a field or backfill member of the wrong kind.
func CloseAnchorsParseSchema(data []byte) (CloseAnchorsSchema, error) {
	var s CloseAnchorsSchema
	if !CloseTextValid(data) {
		return s, errors.New("the schema is not valid UTF-8 text")
	}
	_, top, err := closeAnchorsObject(data)
	if err != nil {
		return s, err
	}
	if err := closeAnchorsStrict(top["region_label"], &s.Label); err != nil || s.Label == "" {
		return s, errors.New("region_label is not a text value")
	}
	if strings.ContainsAny(s.Label, "\r\n") {
		return s, errors.New("region_label holds a line break")
	}
	if err := closeAnchorsStrict(top["header_lines"], &s.HeaderLines); err != nil || s.HeaderLines == nil {
		return s, errors.New("header_lines is not a list of text values")
	}
	if top["fields"] == nil {
		return s, errors.New("no fields")
	}
	names, fields, err := closeAnchorsObject(top["fields"])
	if err != nil {
		return s, fmt.Errorf("fields: %v", err)
	}
	for _, name := range names {
		f := CloseAnchorsField{Name: name}
		_, spec, err := closeAnchorsObject(fields[name])
		if err != nil {
			return s, fmt.Errorf("field %s: %v", name, err)
		}
		if v, ok := spec["required"]; ok {
			if err := closeAnchorsStrict(v, &f.Required); err != nil {
				return s, fmt.Errorf("field %s: required is not true or false", name)
			}
		}
		if v, ok := spec["pattern"]; ok {
			if err := closeAnchorsStrict(v, &f.Pattern); err != nil {
				return s, fmt.Errorf("field %s: pattern is not a text value", name)
			}
		}
		if v, ok := spec["enum"]; ok {
			if err := closeAnchorsStrict(v, &f.Enum); err != nil {
				return s, fmt.Errorf("field %s: enum is not a list of text values", name)
			}
		}
		if v, ok := spec["desc"]; ok {
			if err := closeAnchorsStrict(v, &f.Desc); err != nil {
				return s, fmt.Errorf("field %s: desc is not a text value", name)
			}
		}
		s.Fields = append(s.Fields, f)
	}
	if raw, ok := top["backfill_commit"]; ok {
		_, bc, err := closeAnchorsObject(raw)
		if err != nil {
			return s, fmt.Errorf("backfill_commit: %v", err)
		}
		if err := closeAnchorsStrict(bc["subject_pattern"], &s.BackfillSubject); err != nil {
			return s, errors.New("backfill_commit: subject_pattern is not a text value")
		}
		if err := closeAnchorsStrict(bc["paths"], &s.BackfillPaths); err != nil {
			return s, errors.New("backfill_commit: paths is not a list of text values")
		}
		if v, ok := bc["subject_example"]; ok {
			if err := closeAnchorsStrict(v, &s.BackfillExample); err != nil {
				return s, errors.New("backfill_commit: subject_example is not a text value")
			}
		}
		s.HasBackfill = s.BackfillSubject != "" && len(s.BackfillPaths) > 0
	}
	return s, nil
}

// closeAnchorsStrict decodes one JSON value into dst and refuses an absent value, a null and a value of
// another kind.
func closeAnchorsStrict(raw json.RawMessage, dst any) error {
	if raw == nil || string(bytes.TrimLeft(raw, " \t\r\n")) == "null" {
		return errors.New("absent")
	}
	if list, ok := dst.(*[]string); ok {
		var items []*string
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
		out := make([]string, 0, len(items))
		for _, p := range items {
			if p == nil {
				return errors.New("a null in the list")
			}
			out = append(out, *p)
		}
		*list = out
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// CloseAnchorsPattern is a schema pattern made ready to match.
type CloseAnchorsPattern struct{ re *regexp.Regexp }

// Match reports whether the pattern matches at the start of s. A pattern that must reach the end of the
// value says so itself.
func (p CloseAnchorsPattern) Match(s string) bool { return p.re.MatchString(s) }

// CloseAnchorsCompile makes a schema pattern ready. The schema's pattern language is not this module's:
// its separator, word and digit classes reach every script, so each is rewritten to the class that means
// the same here. A pattern that uses anything whose meaning differs between the two languages, or that
// this module's matcher cannot hold, is refused, never guessed at.
func CloseAnchorsCompile(pat string) (CloseAnchorsPattern, error) {
	var out strings.Builder
	inClass, classOpen := false, 0
	refuse := func(i int, what string) (CloseAnchorsPattern, error) {
		return CloseAnchorsPattern{}, fmt.Errorf("pattern %q: %s at byte %d has no sure meaning here", pat, what, i)
	}
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		switch {
		case c == '\\':
			if i+1 >= len(pat) {
				return refuse(i, "a trailing backslash")
			}
			i++
			e := pat[i]
			if inClass && (e == 's' || e == 'w' || e == 'd') {
				after := i+2 < len(pat) && pat[i+1] == '-' && pat[i+2] != ']'
				before := i-2 > classOpen+1 && pat[i-2] == '-'
				if after || before {
					return refuse(i-1, "a class escape as an end of a range")
				}
			}
			switch e {
			case 's':
				if inClass {
					out.WriteString(closeAnchorsSpaceSet)
				} else {
					out.WriteString(closeAnchorsSpace)
				}
			case 'S':
				if inClass {
					return refuse(i-1, `\S inside a bracket class`)
				}
				out.WriteString(`[^` + closeAnchorsSpaceSet + `]`)
			case 'w':
				if inClass {
					out.WriteString(closeAnchorsWordSet)
				} else {
					out.WriteString(closeAnchorsWord)
				}
			case 'W':
				if inClass {
					return refuse(i-1, `\W inside a bracket class`)
				}
				out.WriteString(`[^` + closeAnchorsWordSet + `]`)
			case 'd':
				out.WriteString(`\p{Nd}`)
			case 'D':
				if inClass {
					return refuse(i-1, `\D inside a bracket class`)
				}
				out.WriteString(`\P{Nd}`)
			case 'n', 'r', 't', 'f', 'v', 'a':
				out.WriteByte('\\')
				out.WriteByte(e)
			case 'x':
				if i+2 >= len(pat) || !closeAnchorsHex(pat[i+1]) || !closeAnchorsHex(pat[i+2]) {
					return refuse(i-1, `\x without two hex digits`)
				}
				out.WriteString(pat[i-1 : i+3])
				i += 2
			default:
				if e >= utf8.RuneSelf || e >= '0' && e <= '9' || e >= 'a' && e <= 'z' || e >= 'A' && e <= 'Z' {
					return refuse(i-1, "the escape "+strconv.Quote(pat[i-1:i+1]))
				}
				out.WriteByte('\\')
				out.WriteByte(e)
			}
		case inClass:
			if c == '[' && i+1 < len(pat) && (pat[i+1] == ':' || pat[i+1] == '.' || pat[i+1] == '=') {
				return refuse(i, "a named class")
			}
			if c == '[' {
				out.WriteString(`\[`)
				continue
			}
			if c == ']' && i > classOpen {
				inClass = false
			}
			out.WriteByte(c)
		case c == '[':
			inClass = true
			out.WriteByte(c)
			if i+1 < len(pat) && pat[i+1] == '^' {
				i++
				out.WriteByte('^')
			}
			if i+1 < len(pat) && pat[i+1] == ']' {
				i++
				out.WriteString(`\]`)
			}
			classOpen = i
		case c == '(' && i+1 < len(pat) && pat[i+1] == '?':
			rest := pat[i+2:]
			if !strings.HasPrefix(rest, ":") && !strings.HasPrefix(rest, "P<") {
				return refuse(i, "a group that opens (?")
			}
			out.WriteByte(c)
		case (c == '^' || c == '$') && i+1 < len(pat) && strings.IndexByte("*+?{", pat[i+1]) >= 0:
			return refuse(i+1, "a repeat of an anchor")
		case c == '{' && i+1 < len(pat) && pat[i+1] == ',':
			return refuse(i, "a repeat with no lower bound")
		default:
			out.WriteByte(c)
		}
	}
	if inClass {
		return refuse(len(pat), "an unclosed bracket class")
	}
	re, err := regexp.Compile(`\A(?:` + out.String() + `)`)
	if err != nil {
		return CloseAnchorsPattern{}, fmt.Errorf("pattern %q: %v", pat, err)
	}
	return CloseAnchorsPattern{re: re}, nil
}

func closeAnchorsHex(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// closeAnchorsMarkers are the fixed pieces of the generated region's two marker lines for a label. The
// opening line is start, the renderer's own name, then tail.
func closeAnchorsMarkers(label string) (start, tail, end string) {
	return "<!-- BEGIN GENERATED: " + label + " — source: schemas/audit-anchors.json; rendered by ",
		"; do not edit by hand -->",
		"<!-- END GENERATED: " + label + " -->"
}

// closeAnchorsShell ends the name of the program that rendered the header before this one.
const closeAnchorsShell = "." + "sh"

// CloseAnchorsRender is the header region this module writes for a label: the opening marker line, the
// header text, the closing marker line, each ended by a newline.
func CloseAnchorsRender(label string) string { return closeAnchorsRendered(label, closeAnchorsHeader) }

// CloseAnchorsRenderUnphased is the header region this module wrote while the reasons were reset and abandoned
// alone. A file still carrying it is whole: its next retro renders the header again.
func CloseAnchorsRenderUnphased(label string) string {
	return closeAnchorsRendered(label, strings.Replace(closeAnchorsHeader, "reset|abandoned|phased", "reset|abandoned", 1))
}

func closeAnchorsRendered(label, header string) string {
	start, tail, end := closeAnchorsMarkers(label)
	begin := start + "scripts/ai-dlc/go/ai-dlc check audit-render" + tail
	return begin + "\n" + strings.TrimRight(header, "\n") + "\n" + end + "\n"
}

// closeAnchorsBeginBefore is the opening marker line the renderer before this one wrote.
func closeAnchorsBeginBefore(label string) string {
	start, tail, _ := closeAnchorsMarkers(label)
	return start + "scripts/ai-dlc/" + "validate-audit-anchors" + closeAnchorsShell + " --" + "render" + tail
}

// CloseAnchorsRenderBefore is the header region as it was rendered from the schema's own header lines
// before this module rendered it. A file still carrying it is whole.
func CloseAnchorsRenderBefore(s CloseAnchorsSchema) string {
	_, _, end := closeAnchorsMarkers(s.Label)
	lines := append([]string{closeAnchorsBeginBefore(s.Label)}, s.HeaderLines...)
	return strings.Join(append(lines, end), "\n") + "\n"
}

// CloseAnchorsEntry is one entry of the anchors file.
type CloseAnchorsEntry struct {
	Line   int               // the line the entry opens on, counted from 1 by newlines
	Keys   []string          // its field names in the order first written
	Fields map[string]string // each field's value, comment and surrounding separators removed; a name written twice keeps its last value
}

// Get returns a field's value, "" when the entry does not carry it.
func (e CloseAnchorsEntry) Get(name string) string { return e.Fields[name] }

// Has reports whether the entry carries the field at all.
func (e CloseAnchorsEntry) Has(name string) bool { _, ok := e.Fields[name]; return ok }

// CloseAnchorsDoc is an anchors file as read.
type CloseAnchorsDoc struct {
	Text string // the file's text, every carriage return and carriage-return-newline pair read as one newline
	// HasRegion says a generated header region was found: an opening marker line for the label, whoever
	// rendered it, and the closing marker after it. Text[RegionStart:RegionEnd] is the region from the
	// first byte of the opening marker through the last byte of the closing marker.
	HasRegion              bool
	RegionStart, RegionEnd int
	// OpensBefore says the earlier renderer's opening marker stands somewhere in the text, whatever follows
	// it on its line. HasBefore says a closing marker follows it; Text[BeforeStart:BeforeEnd] is then the
	// text from that opening marker through the first closing marker after it.
	OpensBefore            bool
	HasBefore              bool
	BeforeStart, BeforeEnd int
	Entries                []CloseAnchorsEntry // the entries after BeforeEnd when HasBefore; of the whole text otherwise
}

// Region is the header region with the newline that ends it, the form the renders have; "" with no region.
func (d CloseAnchorsDoc) Region() string {
	if !d.HasRegion {
		return ""
	}
	return d.Text[d.RegionStart:d.RegionEnd] + "\n"
}

// closeAnchorsRegion finds the generated region in text.
func closeAnchorsRegion(text, label string) (b, e int, ok bool) {
	start, tail, end := closeAnchorsMarkers(label)
	for pos := 0; ; {
		i := strings.Index(text[pos:], start)
		if i < 0 {
			return 0, 0, false
		}
		i += pos
		line := text[i:]
		if n := strings.IndexByte(line, '\n'); n >= 0 {
			line = line[:n]
		}
		if len(line) >= len(start)+len(tail) && strings.HasSuffix(line, tail) {
			j := strings.Index(text[i:], end)
			if j < 0 {
				return 0, 0, false
			}
			return i, i + j + len(end), true
		}
		pos = i + 1
	}
}

// closeAnchorsClean drops a trailing comment (separators, a hash, and the rest) and the separators around
// what is left.
func closeAnchorsClean(v string) string {
	return CloseTextStrip(closeAnchorsCommentRE.ReplaceAllString(v, ""))
}

// closeAnchorsSplit is CloseTextSplitLines with each line's first byte offset beside it.
func closeAnchorsSplit(s string) (lines []string, starts []int) {
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !closeTextLineEnd(r) {
			i += n
			continue
		}
		lines, starts = append(lines, s[start:i]), append(starts, start)
		i += n
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines, starts = append(lines, s[start:]), append(starts, start)
	}
	return lines, starts
}

// CloseAnchorsParse reads an anchors file's text, already valid and with its line ends folded. An entry
// opens on a line that starts with a hyphen, separators, and name-colon; the lines after it that start with
// separators and name-colon are its fields; a blank line or a code-fence line is passed over; any other
// line ends the entry.
func CloseAnchorsParse(text, label string) CloseAnchorsDoc {
	d := CloseAnchorsDoc{Text: text}
	d.RegionStart, d.RegionEnd, d.HasRegion = closeAnchorsRegion(text, label)
	from := 0
	if b := strings.Index(text, closeAnchorsBeginBefore(label)); b >= 0 {
		d.OpensBefore = true
		_, _, end := closeAnchorsMarkers(label)
		if j := strings.Index(text[b:], end); j >= 0 {
			d.HasBefore, d.BeforeStart, d.BeforeEnd = true, b, b+j+len(end)
			from = d.BeforeEnd
		}
	}
	lines, starts := closeAnchorsSplit(text[from:])
	cur := -1
	set := func(name, value string) {
		e := &d.Entries[cur]
		if _, ok := e.Fields[name]; !ok {
			e.Keys = append(e.Keys, name)
		}
		e.Fields[name] = closeAnchorsClean(value)
	}
	for k, line := range lines {
		if m := closeAnchorsEntryRE.FindStringSubmatch(line); m != nil {
			d.Entries = append(d.Entries, CloseAnchorsEntry{
				Line:   1 + strings.Count(text[:from+starts[k]], "\n"),
				Fields: map[string]string{},
			})
			cur = len(d.Entries) - 1
			set(m[1], m[2])
			continue
		}
		if cur < 0 {
			continue
		}
		if m := closeAnchorsFieldRE.FindStringSubmatch(line); m != nil {
			set(m[1], m[2])
			continue
		}
		if s := CloseTextStrip(line); s == "" || s == "```" {
			continue
		}
		cur = -1
	}
	return d
}

// CloseAnchorsText turns a file's bytes into the text the reader works on. Bytes that are not valid text
// are refused.
func CloseAnchorsText(data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", errors.New("not valid UTF-8 text")
	}
	return CloseTextUniversal(string(data)), nil
}

// CloseAnchorsArchiveName is the archive that sits beside an anchors file: its name with a trailing .md
// taken off and -archive.md put on.
func CloseAnchorsArchiveName(path string) string {
	return strings.TrimSuffix(path, ".md") + "-archive" + ".md"
}

// CloseAnchorsArchiveMax is the highest sprint number an archive's text records, false when it records
// none. A number too long to hold counts as the largest one there is.
func CloseAnchorsArchiveMax(text string) (int, bool) {
	best, ok := 0, false
	for _, m := range closeAnchorsArchiveRE.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil { // the pattern took digits alone, so it is too long to hold
			n = math.MaxInt
		}
		if !ok || n > best {
			best, ok = n, true
		}
	}
	return best, ok
}

// CloseAnchorsCloseRecord is the entry written for a sprint that closed without a retro merge.
func CloseAnchorsCloseRecord(sprint, sha, reason string) string {
	return "- sprint: " + sprint + "\n  sha: " + sha + "\n  close_reason: " + reason + "\n"
}

// CloseAnchorsAppendText is what is appended to a file holding existing so the record opens on a line of
// its own.
func CloseAnchorsAppendText(existing []byte, record string) string {
	if n := len(existing); n > 0 && (existing[n-1] == '\n' || existing[n-1] == '\r') {
		return record
	}
	return "\n" + record
}
