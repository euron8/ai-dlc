package release

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// repoMD and repoDocs are held apart so that no file of this unit writes a document's whole path.
const (
	repoMD   = ".md"
	repoDocs = "docs" + "/"
)

// The files more than one rule reads.
const (
	repoSkillDir  = "core/skills/ai-dlc"
	repoSkillFile = repoSkillDir + "/SKILL" + repoMD
	repoStepsDir  = repoSkillDir + "/steps"
	repoRolesDir  = "core/team-roles"
	repoGateFile  = repoStepsDir + "/gate-validation" + repoMD
	repoInstall   = "scripts/install" + ".sh"
	repoUninstall = "scripts/uninstall" + ".sh"
	repoSettings  = "templates/settings.json.template"
)

// repoFile is a file with its text.
type repoFile struct{ Path, Text string }

// repoTextOf reads bytes as text: a NUL or bytes that are not UTF-8 are an error, never read as text.
func repoTextOf(name string, b []byte) (string, error) {
	s, name := string(b), base.ShownName(name)
	if i := strings.IndexByte(s, 0); i >= 0 {
		return "", fmt.Errorf("%s holds a NUL on line %d", name, 1+strings.Count(s[:i], "\n"))
	}
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%s is not UTF-8 text", name)
	}
	return s, nil
}

// repoLines cuts a text into lines without their ends; a last line with no end counts.
func repoLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// repoBlank says whether a line holds nothing but the six space bytes of the C locale.
func repoBlank(l string) bool { return base.TrimSpaceC(l) == "" }

// repoHeading is the level of a `#` heading line, one space after its marks, and its words; 0 for no heading.
func repoHeading(l string) (level int, words string) {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n == len(l) || l[n] != ' ' {
		return 0, ""
	}
	return n, l[n+1:]
}

func repoFind(rule, path string, line int, format string, a ...any) base.Finding {
	return base.Finding{Rule: rule, Path: path, Line: line, Text: repoShown(fmt.Sprintf(format, a...))}
}

// repoShown is a message with each character that base.ShownName would not print written as its escape. Every
// finding and every error of these rules goes through it, whatever name or word it took from a file.
func repoShown(s string) string {
	if base.ShownName(s) == s {
		return s
	}
	var b strings.Builder
	for len(s) > 0 {
		_, n := utf8.DecodeRuneInString(s)
		p := s[:n]
		if q := base.ShownName(p); q != p {
			p = q[1 : len(q)-1]
		}
		b.WriteString(p)
		s = s[n:]
	}
	return b.String()
}
