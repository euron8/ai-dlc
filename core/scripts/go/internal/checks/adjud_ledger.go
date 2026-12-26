package checks

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// adjudLedgerText is a ledger's bytes, none when there is no such file. One that is not UTF-8 text is an error:
// what its other lines say is then not known either. A line with a bare carriage return in it is given as one no
// parser reads, since it may be one row or two.
func adjudLedgerText(w base.World, path string) ([]byte, error) {
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, checksErrorf("the ledger %s is not UTF-8 text, so it cannot be read", path)
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		if l = strings.TrimRight(l, "\r"); strings.IndexByte(l, '\r') >= 0 {
			lines[i] = strings.ReplaceAll(l, "\r", "\x00")
		}
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// spawns is the ledger of dispatches; text is what it was read from.
func (c *adjudCase) spawns() (rows []record.SpawnRow, skipped int, text []byte, err error) {
	if text, err = adjudLedgerText(c.state, record.SpawnLedgerPath(c.state)); err != nil {
		return nil, 0, nil, err
	}
	rows, skipped = record.SpawnParse(text)
	return rows, skipped, text, nil
}

// adjudUnescaped is a line with every escape that JSON has read as the character it stands for. ok is false when one
// of them is cut, is none that JSON has, or is half of a character.
func adjudUnescaped(l string) (text string, ok bool) {
	unit := func(s string) (rune, bool) {
		if len(s) < 6 || s[:2] != `\u` {
			return 0, false
		}
		n, err := strconv.ParseUint(s[2:6], 16, 32)
		return rune(n), err == nil
	}
	var b strings.Builder
	for l != "" {
		if l[0] != '\\' {
			b.WriteByte(l[0])
			l = l[1:]
			continue
		}
		if len(l) > 1 {
			if i := strings.IndexByte(`"\/bfnrt`, l[1]); i >= 0 {
				b.WriteByte("\"\\/\b\f\n\r\t"[i])
				l = l[2:]
				continue
			}
		}
		r, ok := unit(l)
		if !ok {
			return "", false
		}
		l = l[6:]
		if utf16.IsSurrogate(r) {
			low, _ := unit(l)
			if r = utf16.DecodeRune(r, low); r == utf8.RuneError {
				return "", false
			}
			l = l[6:]
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// adjudNamedUnread is the first line, from 1, that holds an id and is none of the rows that were read; 0 for none. A
// line with an escape that cannot be read may hold any id, and counts as one that does.
func adjudNamedUnread(text []byte, rows []record.SpawnRow, id string) int {
	read := map[int]bool{}
	for _, r := range rows {
		read[r.Line] = true
	}
	for i, l := range strings.Split(string(text), "\n") {
		if read[i+1] {
			continue
		}
		if plain, ok := adjudUnescaped(l); !ok || strings.Contains(plain, id) || strings.Contains(l, id) {
			return i + 1
		}
	}
	return 0
}
