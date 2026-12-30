package prov

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// Block is one provenance block found in a text.
type Block struct {
	Body       string // what stands between the opening and the closing, not parsed
	Start, End int    // byte offsets of the whole block in the text, opening and closing included
	Line       int    // the 1-based line its opening is on
	Closed     bool   // false only for a loose block the text never closed
}

// Blocks is the strict reading, the one the check and the stamp use: a block is the schema's whole opening
// text, a line end, the body, a line end, the schema's whole closing text. The opening is found anywhere in
// the text, not only at the start of a line, and nothing is skipped: an envelope quoted inside a code fence
// is a block. Text is taken as Text returns it.
func Blocks(s Schema, text string) []Block {
	var out []Block
	for _, m := range s.block.FindAllStringSubmatchIndex(text, -1) {
		out = append(out, Block{Body: text[m[2]:m[3]], Start: m[0], End: m[1], Line: lineOf(text, m[0]), Closed: true})
	}
	return out
}

// HasMarker reports whether the text holds the envelope's marker at all: with no strict block beside it,
// that is a block nothing can read.
func HasMarker(s Schema, text string) bool { return strings.Contains(text, s.Marker) }

// closeWord is the first word of the envelope's closing text: what ends a loose block.
func closeWord(s Schema) string { return base.FieldsAwk(s.Close)[0] }

// LooseBlocks is the loose reading, the one the hand readers of pass files use: a block opens on any line
// that holds the marker and closes on the next line that holds the first word of the closing text; its
// body is the lines between. A block the text never closes runs to the end. A line is asked for the
// marker before it is asked for the closing word, as the stray scan asks.
func LooseBlocks(s Schema, text string) []Block {
	var out []Block
	scan := Scan{Open: s.Marker, Close: closeWord(s)}
	open := -1
	var body []string
	for i, line := range lines(text) {
		switch scan.Next(line) {
		case Opening:
			if open >= 0 {
				out = append(out, Block{Body: strings.Join(body, "\n"), Line: open + 1})
			}
			open, body = i, nil
		case Closing:
			if open >= 0 {
				out = append(out, Block{Body: strings.Join(body, "\n"), Line: open + 1, Closed: true})
			}
			open, body = -1, nil
		case Inside:
			body = append(body, line)
		}
	}
	if open >= 0 {
		out = append(out, Block{Body: strings.Join(body, "\n"), Line: open + 1})
	}
	return out
}

// FieldSet is a block's fields in the order their keys first appear.
type FieldSet struct {
	Keys   []string
	Values map[string]string
}

// Get returns a field's value, "" when the block has none.
func (f FieldSet) Get(name string) string { return f.Values[name] }

// Has reports whether the block names the field at all, even with nothing after the colon.
func (f FieldSet) Has(name string) bool { _, ok := f.Values[name]; return ok }

var keyLine = regexp.MustCompile(`^([a-z_]+):`)

// Fields reads a block's body: flat "key: value" lines; an indented line continues the key above it; an
// empty line and a line that opens with "#" are skipped; a field the schema does not know is kept. A "#"
// with whitespace before it starts a comment, and in a field the schema requires a "#" that opens the value
// does too. A key given twice keeps its last value. bad is the first line that is none of these, and with
// it ok is false.
func Fields(s Schema, body string) (f FieldSet, bad string, ok bool) {
	all, bad, ok := fieldLines(s, body)
	if !ok {
		return FieldSet{}, bad, false
	}
	f.Values = map[string]string{}
	for _, l := range all {
		if !f.Has(l.key) {
			f.Keys = append(f.Keys, l.key)
		}
		f.Values[l.key] = l.value
	}
	return f, "", true
}

// FieldAll is the value of every line of a block that gives a key, in order, each read as Fields reads it, but that
// a comment on an indented line is left out too. A line that is no field is passed over.
func FieldAll(s Schema, body, key string) []string {
	var out []string
	all, _, _ := fieldLines(s, body)
	for _, l := range all {
		if l.key == key {
			out = append(out, l.bare)
		}
	}
	return out
}

// fieldLine is one field: value as Fields gives it, bare without the comments of its indented lines.
type fieldLine struct{ key, value, bare string }

// fieldLines reads a body by the rules of Fields and gives each field where it stands. bad is the first line that
// is no field; the lines after it are read all the same.
func fieldLines(s Schema, body string) (out []fieldLine, bad string, ok bool) {
	ok = true
	going := false // whether an indented line goes on with the last field
	for _, raw := range lines(body) {
		stripped := trim(raw)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if startsWithSpace(raw) && going {
			last := &out[len(out)-1]
			last.value = trim(last.value + " " + stripped)
			last.bare = trim(last.bare + " " + cutComment(stripped, true))
			continue
		}
		m := keyLine.FindStringSubmatch(raw)
		if going = m != nil; !going {
			if ok {
				bad, ok = stripped, false
			}
			continue
		}
		spec, _ := s.Field(m[1])
		value := trim(cutComment(trim(raw[len(m[0]):]), spec.Required))
		out = append(out, fieldLine{m[1], value, value})
	}
	return out, bad, ok
}

// stripBlocks removes every whole envelope from a text: from each opening text to the first closing text
// after it. An opening with no closing after it stays.
func stripBlocks(s Schema, text string) string {
	var b strings.Builder
	for {
		i := strings.Index(text, s.Open)
		if i < 0 {
			break
		}
		j := strings.Index(text[i+len(s.Open):], s.Close)
		if j < 0 {
			break
		}
		b.WriteString(text[:i])
		text = text[i+len(s.Open)+j+len(s.Close):]
	}
	b.WriteString(text)
	return b.String()
}

// storyBody is a story without its blocks, ending in exactly one newline.
func storyBody(s Schema, text string) string { return trimRight(stripBlocks(s, text)) + "\n" }

// BodySha is the hash a stamp writes as artifact_sha: sha256 of the story's text with every block removed
// and the whitespace at its end replaced by one newline. Text is taken as Text returns it, so a file with
// carriage returns hashes as the same file without them.
func BodySha(s Schema, text string) string {
	sum := sha256.Sum256([]byte(storyBody(s, text)))
	return hex.EncodeToString(sum[:])
}

// StampedBodySha is the artifact_sha a stamp would write for data, and whether data is a story exactly as a
// stamp leaves one: its body, an empty line, one block and a newline, each line of the block a field the schema
// declares, none twice. Bytes that Text would change are not that.
func StampedBodySha(s Schema, data []byte) (sha string, ok bool) {
	text, valid := Text(data)
	if !valid || text != string(data) {
		return "", false
	}
	blocks := Blocks(s, text)
	if len(blocks) != 1 || text != storyBody(s, text)+"\n"+text[blocks[0].Start:blocks[0].End]+"\n" {
		return "", false
	}
	seen := map[string]bool{}
	for _, l := range lines(blocks[0].Body) {
		m := keyLine.FindStringSubmatch(l)
		if m == nil || seen[m[1]] {
			return "", false
		}
		if _, declared := s.Field(m[1]); !declared {
			return "", false
		}
		seen[m[1]] = true
	}
	return BodySha(s, text), true
}
