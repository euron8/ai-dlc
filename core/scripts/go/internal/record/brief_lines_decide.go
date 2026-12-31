package record

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// A dispatch brief is a file the lead's programs write and a dispatch prompt names on one line. The dispatch
// guard and the in-flight row read these lines of it; the briefs are written to be read by them.

// BriefLimit is the most bytes of a brief file that are read: a larger brief is not read at all.
const BriefLimit = 16384

// BriefArea is the one directory briefs are read from, from the project root, with its closing slash.
const BriefArea = OutputName + "/planning-artifacts/"

// The words that open the lines a brief is written with, and the word that opens a prompt's line naming it.
// A brief's readers take its Deliverable, shard and gate-plan lines; the role line is the one a prompt
// repeats.
const (
	BriefPromptKey      = "Brief:"
	BriefDeliverableKey = "Deliverable:"
	BriefShardKey       = "shard:"
	BriefRoleKey        = "role:"
	BriefGatePlanKey    = "gate-plan:"
	// BriefEngineKey names the engine a teammate runs: the directory EngineDir answers.
	BriefEngineKey = "<lead engine>:"
)

// BriefEngine is the path on the FIRST line that opens with BriefEngineKey: the rest of that line, without the
// blanks and backticks around it. A line that opens with a slash is the path as it stands. A path a writer wrote
// quoted, as a shell word or as a Go string, is read back, and only where that writer would have written that very
// text; any other text is left as it is. ok is false with no such line; the path of a line that names none is "".
func BriefEngine(text string) (path string, ok bool) {
	for _, l := range strings.Split(text, "\n") {
		l = briefLineCut(l)
		if !strings.HasPrefix(l, BriefEngineKey) {
			continue
		}
		p := strings.Trim(l[len(BriefEngineKey):], " \t\r`")
		switch {
		case strings.HasPrefix(p, `"`):
			if name, err := strconv.Unquote(p); err == nil && base.ShownName(name) == p {
				return name, true
			}
		case strings.HasPrefix(p, "'") || strings.HasPrefix(p, "$'"):
			if name, ok := briefShellWord(p); ok && base.ShellWord(name) == p {
				return name, true
			}
		}
		return p, true
	}
	return "", false
}

// briefShellWord reads a quoted word of the two forms base.ShellWord writes: between single quotes, a single quote
// of the word closing them, escaped, and opening them again; or between $' and ', a backslash before a backslash or before three octal digits. The caller
// holds the answer against the writer, so a text that is in neither form needs no care here.
func briefShellWord(p string) (string, bool) {
	ansi := strings.HasPrefix(p, "$")
	if ansi {
		p = p[1:]
	}
	if len(p) < 2 || p[0] != '\'' || p[len(p)-1] != '\'' {
		return "", false
	}
	p = p[1 : len(p)-1]
	if !ansi {
		return strings.ReplaceAll(p, `'\''`, "'"), true
	}
	var out []byte
	for i := 0; i < len(p); i++ {
		if p[i] != '\\' {
			out = append(out, p[i])
			continue
		}
		if i+1 < len(p) && p[i+1] == '\\' {
			out = append(out, '\\')
			i++
			continue
		}
		if i+4 > len(p) {
			return "", false
		}
		n, err := strconv.ParseUint(p[i+1:i+4], 8, 8)
		if err != nil {
			return "", false
		}
		out = append(out, byte(n))
		i += 3
	}
	return string(out), true
}

// briefLineBlank: a space or a tab.
func briefLineBlank(c byte) bool { return c == ' ' || c == '\t' }

// briefLineCut is the line up to its first NUL byte.
func briefLineCut(l string) string {
	if i := strings.IndexByte(l, 0); i >= 0 {
		return l[:i]
	}
	return l
}

// briefLineWords cuts s at each run of spaces and tabs. A run that closes s leaves an empty last word.
func briefLineWords(s string) (out []string) {
	start := 0
	for i := 0; i < len(s); {
		if !briefLineBlank(s[i]) {
			i++
			continue
		}
		out = append(out, s[start:i])
		for i < len(s) && briefLineBlank(s[i]) {
			i++
		}
		start = i
	}
	return append(out, s[start:])
}

// briefLineExt: s closes with a dot and one or more ASCII letters or digits.
func briefLineExt(s string) bool {
	i := len(s)
	for i > 0 {
		c := s[i-1]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			break
		}
		i--
	}
	return i < len(s) && i > 0 && s[i-1] == '.'
}

// BriefDeliverable is the one reading of a brief's or a prompt's deliverable: on the FIRST line that opens
// with BriefDeliverableKey, the first word that, with its backticks, opening brackets and closing
// punctuation dropped, holds a slash or closes with a dotted extension and holds no `|`. ok is false when
// the text has no such line or the line has no such word.
func BriefDeliverable(text []byte) (path string, ok bool) {
	for _, l := range strings.Split(string(text), "\n") {
		l = briefLineCut(l)
		if !strings.HasPrefix(l, BriefDeliverableKey) {
			continue
		}
		l = l[len(BriefDeliverableKey):]
		for l != "" && briefLineBlank(l[0]) {
			l = l[1:]
		}
		for _, t := range briefLineWords(l) {
			t = strings.ReplaceAll(t, "`", "")
			t = strings.TrimLeft(t, "(")
			t = strings.TrimRight(t, ".,;:)")
			if t == "" || strings.IndexByte(t, '|') >= 0 {
				continue
			}
			if strings.IndexByte(t, '/') >= 0 || briefLineExt(t) {
				return t, true
			}
		}
		return "", false
	}
	return "", false
}

// BriefPromptPath is the path a prompt's FIRST line opening with BriefPromptKey names: the rest of that
// line, without its backticks and the spaces and tabs around it. ok is false with no such line or an empty
// path.
func BriefPromptPath(prompt string) (path string, ok bool) {
	for _, l := range strings.Split(prompt, "\n") {
		if !strings.HasPrefix(l, BriefPromptKey) {
			continue
		}
		p := strings.ReplaceAll(l[len(BriefPromptKey):], "`", "")
		p = strings.Trim(p, " \t")
		return p, p != ""
	}
	return "", false
}

// BriefInArea says whether a file's path, with no link in it, lies in the brief area of the project whose
// root, with no link in it, is root.
func BriefInArea(root, file string) bool {
	return strings.HasPrefix(file, strings.TrimRight(root, "/")+"/"+BriefArea)
}
