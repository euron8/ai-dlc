package record

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// The two kinds of artifact a pass directory's map record is about.
const (
	PartMapDocument = "document"
	PartMapSubject  = "subject"
)

// The four answers a map record holds.
const (
	PartMapSerial   = "serial"   // one part; Reason says why
	PartMapMapped   = "map"      // Rows and Cross
	PartMapUnmapped = "unmapped" // a subject no map was ever made of: it has no manifest, so no base
	PartMapUnread   = "unread"   // the artifact could not be read or mapped; Reason says why
)

// PartMapFile is one file the map was made from. Stem is "" for a document; SHA256 is "" when the file could
// not be read. A document's path is absolute, a subject file's is from the project root.
type PartMapFile struct{ Stem, Path, SHA256 string }

// PartMapRecord is a pass directory's .map: the full, unscoped map of the artifact's bytes when the pass was
// opened. It never says which rows were dispatched.
type PartMapRecord struct {
	Kind   string
	Sprint string
	Pass   int
	Files  []PartMapFile
	Base   string // a subject's only: the commit it is mapped against
	Answer string
	Reason string
	Rows   []string // with PartMapMapped: the rows as the map verb prints them, no newline
	Cross  []string // with PartMapMapped: the cross groups as the cross-groups verb prints them
}

// partMapField keeps a value on its line and in its column.
func partMapField(s string) string {
	s = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
	if s == "" {
		return "-"
	}
	return s
}

func partMapValue(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

// PartMapEncode is the whole file: one tab-separated key a line. The map's own rows stand unchanged after
// their key.
func PartMapEncode(r PartMapRecord) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "map\tv1\nkind\t%s\nsprint\t%s\npass\t%d\n", r.Kind, partMapField(r.Sprint), r.Pass)
	for _, f := range r.Files {
		fmt.Fprintf(&b, "file\t%s\t%s\t%s\n", partMapField(f.Stem), partMapField(f.Path), partMapField(f.SHA256))
	}
	if r.Base != "" {
		fmt.Fprintf(&b, "base\t%s\n", partMapField(r.Base))
	}
	switch r.Answer {
	case PartMapSerial, PartMapUnread:
		fmt.Fprintf(&b, "answer\t%s\t%s\n", r.Answer, partMapField(r.Reason))
	case PartMapMapped:
		fmt.Fprintf(&b, "answer\t%s\t%d\n", r.Answer, len(r.Rows))
		for _, l := range r.Rows {
			b.WriteString("row\t" + l + "\n")
		}
		for _, l := range r.Cross {
			b.WriteString("cross\t" + l + "\n")
		}
	default:
		fmt.Fprintf(&b, "answer\t%s\n", r.Answer)
	}
	return b.Bytes()
}

// PartMapParse reads the file. Anything PartMapEncode does not write is an error: a reader that asks for a
// record fails on a malformed one.
func PartMapParse(data []byte) (r PartMapRecord, err error) {
	lines := partSectionLines(data)
	if len(lines) == 0 || lines[0] != "map\tv1" {
		return r, fmt.Errorf("the first line is not %q", "map\tv1")
	}
	count, seen := 0, map[string]bool{}
	for n, l := range lines[1:] {
		key, rest, _ := strings.Cut(l, "\t")
		f := strings.Split(rest, "\t")
		bad := fmt.Errorf("line %d cannot be read: %q", n+2, l)
		if rest == "" {
			return r, bad
		}
		if key != "file" && key != "row" && key != "cross" {
			if seen[key] || len(f) != 1 && key != "answer" {
				return r, bad
			}
			seen[key] = true
		}
		switch key {
		case "kind":
			r.Kind = rest
		case "sprint":
			r.Sprint = partMapValue(rest)
		case "pass":
			p, e := strconv.Atoi(rest)
			if e != nil || p < 1 || !PartDigits(rest) {
				return r, bad
			}
			r.Pass = p
		case "file":
			if len(f) != 3 {
				return r, bad
			}
			r.Files = append(r.Files, PartMapFile{partMapValue(f[0]), partMapValue(f[1]), partMapValue(f[2])})
		case "base":
			r.Base = rest
		case "answer":
			r.Answer = f[0]
			switch {
			case (r.Answer == PartMapSerial || r.Answer == PartMapUnread) && len(f) == 2:
				r.Reason = partMapValue(f[1])
			case r.Answer == PartMapMapped && len(f) == 2 && PartDigits(f[1]):
				if count, err = strconv.Atoi(f[1]); err != nil {
					return r, bad
				}
			case r.Answer == PartMapUnmapped && len(f) == 1:
			default:
				return r, bad
			}
		case "row":
			r.Rows = append(r.Rows, rest)
		case "cross":
			r.Cross = append(r.Cross, rest)
		default:
			return r, bad
		}
	}
	switch {
	case r.Kind != PartMapDocument && r.Kind != PartMapSubject:
		return r, fmt.Errorf("kind %q is neither %s nor %s", r.Kind, PartMapDocument, PartMapSubject)
	case r.Sprint == "" || r.Pass == 0 || r.Answer == "":
		return r, fmt.Errorf("no sprint, pass or answer line")
	case r.Answer == PartMapMapped && (len(r.Rows) != count || count < 2 || len(r.Cross) == 0):
		return r, fmt.Errorf("the answer says %d rows and the file holds %d, with %d cross groups", count, len(r.Rows), len(r.Cross))
	case r.Answer != PartMapMapped && len(r.Rows)+len(r.Cross) > 0:
		return r, fmt.Errorf("answer %s with map rows", r.Answer)
	}
	return r, nil
}
