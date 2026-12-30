package checks

import regexp "ai-dlc/internal/base/lazyre"

// ManifestCheckHead is the grammar of a heading that defines a check: two to four `#`, blanks, an optional
// word `Check`, the id, then a full stop or an em dash. The id is a number with an optional tail of small
// letters and hyphens, or one to three capitals with an optional number. A blank is one of the six ASCII ones or a
// space or line end outside ASCII: a heading set off by any of them defines its check.
const ManifestCheckHead = `^#{2,4}` + manifestBlank + `+(?:Check` + manifestBlank + `+)?([0-9]+[a-z-]*|[A-Z]{1,3}[0-9]*)` + manifestBlank + `*(?:\.|—)`

const manifestBlank = `[ \t\n\v\f\r\x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}]`

var manifestCheckHead = regexp.MustCompile(ManifestCheckHead)

// ManifestCheckHeadID is the id of the check a heading line defines. ok is false for a line that is no such
// heading.
func ManifestCheckHeadID(line string) (id string, ok bool) {
	m := manifestCheckHead.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return m[1], true
}
