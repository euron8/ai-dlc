package checks

import (
	"fmt"
	"strings"
)

// ShellControlWord is a text written as bash's $'...': on one line, with no control character in it, and read back by bash 3.2 as the
// same bytes. A byte that is a control, DEL, above ASCII or a single quote is three octal digits (an interactive bash 3.2 takes \' as
// the end of the word), a backslash is doubled, and every other byte stands as it is. It holds no \u and no \x, which bash 3.2 lacks or
// ends late. heldQuoted writes it for a text that base.ShownName does not print as it is.
func ShellControlWord(w string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(w); i++ {
		switch c := w[i]; {
		case c == '\\':
			b.WriteString(`\\`)
		case c < 0x20 || c >= 0x7F || c == '\'':
			fmt.Fprintf(&b, `\%03o`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
