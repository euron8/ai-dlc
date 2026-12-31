package round

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/prov"
)

// mergeAdvDeclaredLess is a pass file without the `resolves_divergence:` line of its first provenance block, every other byte
// as it stands. ok is false unless that block holds exactly one: a second one would answer in place of the merge's own. It is false too for one that is
// not one plain line, for a reader that ends lines elsewhere would find another key in it.
func mergeAdvDeclaredLess(pass []byte) (less []byte, ok bool) {
	scan := prov.BlockScan()
	from, to, blocks := -1, -1, 0
	for at := 0; at < len(pass); {
		n := bytes.IndexByte(pass[at:], '\n')
		if n < 0 {
			break // the line that closes a block may end the file; a declaration never does
		}
		line, next := string(pass[at:at+n]), at+n+1
		switch scan.Next(line) {
		case prov.Opening:
			blocks++
		case prov.Inside:
			if blocks == 1 && strings.HasPrefix(line, "resolves_divergence:") {
				if from >= 0 || !mergeAdvPlainLine(line) {
					return nil, false
				}
				from, to = at, next
			}
		}
		at = next
	}
	if from < 0 {
		return nil, false
	}
	return append(append([]byte(nil), pass[:from]...), pass[to:]...), true
}

// mergeAdvPlainLine says whether a line is UTF-8 text with no control character and no other mark that ends a line.
func mergeAdvPlainLine(line string) bool {
	return utf8.ValidString(line) && !strings.ContainsFunc(line, func(c rune) bool {
		return c < 0x20 || c >= 0x7f && c <= 0x9f || c == '\u2028' || c == '\u2029'
	})
}
