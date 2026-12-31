package record

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// JoinPartitionName is the route file's name in a repair directory: the findings the lead gives to the serial
// writers instead of to a part.
const JoinPartitionName = "." + "findings-partition"

// JoinPartitionHeader is the file's first line.
const JoinPartitionHeader = "# findings-partition v1"

// JoinPartitionSerial is the only word a row's first field may hold.
const JoinPartitionSerial = "serial"

// JoinPartitionNoFiles is the files field of a finding whose files are not known.
const JoinPartitionNoFiles = "-"

// JoinPartitionRow is one routed finding. Key is `<shard file>.md#<id>`; Files is the field as written:
// project-relative paths with one space between them, or JoinPartitionNoFiles.
type JoinPartitionRow struct{ Key, Files string }

// Line is the row as written, with no newline.
func (r JoinPartitionRow) Line() string {
	return JoinPartitionSerial + "\t" + r.Key + "\t" + r.Files
}

// FileList is the row's files; none for JoinPartitionNoFiles.
func (r JoinPartitionRow) FileList() (out []string) {
	if r.Files == JoinPartitionNoFiles {
		return nil
	}
	for _, f := range strings.Split(r.Files, " ") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// JoinPartition is the route file as it reads. Header is false when the first line is another one; the file
// then has no rows.
type JoinPartition struct {
	Header bool
	Rows   []JoinPartitionRow
}

// JoinPartitionParse reads the file and passes over a line that is not a row. JoinPartitionValidate is the
// reading a join deals from.
func JoinPartitionParse(data []byte) (p JoinPartition) {
	for i, l := range partSectionLines(data) {
		if i == 0 {
			if l != JoinPartitionHeader {
				return p
			}
			p.Header = true
			continue
		}
		if f, ok := joinPartitionFields(l); ok && f[0] == JoinPartitionSerial {
			p.Rows = append(p.Rows, JoinPartitionRow{f[1], f[2]})
		}
	}
	return p
}

// What is wrong with a route file.
const (
	JoinPartitionBadHeader = "header"
	JoinPartitionBadFields = "fields" // not three fields
	JoinPartitionBadWord   = "word"   // the first field
	JoinPartitionBadDir    = "dir"    // the key's directory
	JoinPartitionBadKey    = "key"
	JoinPartitionBadFiles  = "files"
	JoinPartitionRepeated  = "repeated" // a key an earlier line holds
	JoinPartitionBadRow    = "row"      // a row to append that is not one line
)

// JoinPartitionFault is one refusal. Line counts from 1. Text is the whole refusal, the file's path first.
type JoinPartitionFault struct {
	Kind string
	Line int
	Key  string
	Text string
}

// JoinPartitionValidate answers the rows of a sound file, or every fault: one a line, and with a wrong header
// that one alone. path is what the texts name. A file with a fault is never dealt from.
func JoinPartitionValidate(path string, data []byte) (rows []JoinPartitionRow, faults []JoinPartitionFault) {
	lines := partSectionLines(data)
	if len(lines) == 0 || lines[0] != JoinPartitionHeader {
		return nil, []JoinPartitionFault{{Kind: JoinPartitionBadHeader, Line: 1,
			Text: base.ShownName(path) + ": line 1 is not exactly '" + JoinPartitionHeader + "'; a malformed route file is never dealt from: fix it, or delete it and brief those findings to the writer by hand"}}
	}
	seen := map[string]bool{}
	for i, l := range lines[1:] {
		n := i + 2
		at := fmt.Sprintf("%s:%d: ", base.ShownName(path), n)
		f, ok := joinPartitionFields(l)
		if !ok {
			faults = append(faults, JoinPartitionFault{JoinPartitionBadFields, n, "", at + "a route line is exactly three TAB-separated fields: serial, key, files"})
			continue
		}
		kind, text := joinPartitionRowFault(f[0], f[1], f[2])
		if kind == "" {
			norm := JoinPartitionKeyNorm(f[1])
			if seen[norm] {
				kind, text = JoinPartitionRepeated, "the key '"+f[1]+"' repeats an earlier line (ordinals compare numerically)"
			}
			seen[norm] = true
		}
		if kind != "" {
			faults = append(faults, JoinPartitionFault{kind, n, f[1], at + text})
			continue
		}
		rows = append(rows, JoinPartitionRow{f[1], f[2]})
	}
	if len(faults) > 0 {
		return nil, faults
	}
	return rows, nil
}

// joinPartitionRowFault judges one line's three fields. Of several faults the last one looked for is named.
func joinPartitionRowFault(word, key, files string) (kind, text string) {
	if word != JoinPartitionSerial {
		kind, text = JoinPartitionBadWord, "the first field is not '"+JoinPartitionSerial+"'"
	}
	file, id, hash := strings.Cut(key, "#")
	dir, name := file, file
	if at := strings.LastIndex(file, "/"); at >= 0 {
		dir, name = file[:at], file[at+1:]
	}
	if !joinPartitionOnly(dir, "._/-") || strings.Contains(dir, "..") {
		kind, text = JoinPartitionBadDir, "the key '"+base.ShownName(key)+"' has a directory part outside [A-Za-z0-9._/-] or holding '..'"
	}
	stem, md := strings.CutSuffix(name, ".md")
	if !md || !hash || !joinPartitionWord(stem, "_-") || !joinPartitionWord(id, "._-") {
		kind, text = JoinPartitionBadKey, "the key '"+base.ShownName(key)+"' is not <shard file>.md#<id>"
	}
	switch {
	case files == "":
		kind, text = JoinPartitionBadFiles, "the files field is empty (write - when the files are unknown)"
	case files == JoinPartitionNoFiles:
	case strings.HasPrefix(files, "/") || strings.Contains(files, " /") || strings.Contains(files, ".."):
		kind, text = JoinPartitionBadFiles, "the files field '"+base.ShownName(files)+"' holds an absolute path or a '..'"
	case strings.Contains(" "+files+" ", "  ") || strings.Contains(" "+files+" ", " - "):
		kind, text = JoinPartitionBadFiles, "the files field '"+base.ShownName(files)+"' has an empty or '-' member"
	}
	if kind == "" && base.ShownName(files) != files {
		kind, text = JoinPartitionBadFiles, "the files field "+base.ShownName(files)+" holds a character that does not print on one line"
	}
	return kind, text
}

// JoinPartitionKeyNorm is the form two spellings of one finding share: the shard's ordinal without its leading
// zeros, a leading `./` dropped, any other directory kept.
func JoinPartitionKeyNorm(key string) string {
	file, id, _ := strings.Cut(key, "#")
	file = strings.TrimPrefix(file, "./")
	dir, name := "", file
	if at := strings.LastIndex(file, "/"); at >= 0 {
		dir, name = file[:at+1], file[at+1:]
	}
	if stem := strings.TrimSuffix(name, ".md"); PartDigits(stem) {
		for len(stem) > 1 && stem[0] == '0' {
			stem = stem[1:]
		}
		name = stem + ".md"
	}
	return dir + name + "#" + id
}

// JoinPartitionAdd is the text to put at the end of a route file so that it holds rows too: with no file yet,
// the header first. The faults are those of the file as it would then be.
func JoinPartitionAdd(path string, there bool, old []byte, rows []JoinPartitionRow) (add []byte, faults []JoinPartitionFault) {
	var b strings.Builder
	if !there {
		b.WriteString(JoinPartitionHeader + "\n")
	} else if len(old) > 0 && old[len(old)-1] != '\n' {
		b.WriteString("\n")
	}
	for _, r := range rows {
		if strings.ContainsAny(r.Key+r.Files, "\t\n\x00") {
			faults = append(faults, JoinPartitionFault{Kind: JoinPartitionBadRow, Key: r.Key,
				Text: fmt.Sprintf("%s: the row for %q is not one line of three fields", base.ShownName(path), r.Key)})
		}
		b.WriteString(r.Line() + "\n")
	}
	if len(faults) > 0 {
		return nil, faults
	}
	whole := append(append([]byte{}, old...), b.String()...)
	if _, faults = JoinPartitionValidate(path, whole); len(faults) > 0 {
		return nil, faults
	}
	return []byte(b.String()), nil
}

// joinPartitionFields is a line cut at its tabs; false unless it is three fields and holds no NUL byte.
func joinPartitionFields(l string) (f []string, ok bool) {
	f = strings.Split(l, "\t")
	return f, len(f) == 3 && strings.IndexByte(l, 0) < 0
}

// joinPartitionOnly: every byte of s is an ASCII letter, a digit or in extra.
func joinPartitionOnly(s, extra string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte(extra, c) >= 0) {
			return false
		}
	}
	return true
}

// joinPartitionWord: s opens with an ASCII letter or digit and holds only those and extra.
func joinPartitionWord(s, extra string) bool {
	return s != "" && joinPartitionOnly(s[:1], "") && joinPartitionOnly(s, extra)
}
