package base

import "strings"

// TempMark is in every name this package makes beside another for a moment and takes away again, but for a lock
// breaker's gate. A program that is ended meanwhile leaves one behind, and a project's git ignores it by this mark
// alone, wherever it is: no name a project would choose holds it.
const TempMark = ".ai-dlc-tmp"

// TempIgnore is the .gitignore pattern for those names. After the mark comes a digit or a dash, so a name that
// only begins the same (".ai-dlc-tmpl.md") is not ignored.
const TempIgnore = "*" + TempMark + "[-0-9]*"

// tempFilePattern is what the temporary file of a write to leaf is made from: the system puts digits for the "*".
func tempFilePattern(leaf string) string { return "." + leaf + TempMark + "*" }

// IsTempName says whether a name is one of those TempIgnore is for.
func IsTempName(name string) bool {
	for rest := name; ; {
		_, after, found := strings.Cut(rest, TempMark)
		if !found {
			return false
		}
		if after != "" && (after[0] == '-' || IsDigitC(after[0])) {
			return true
		}
		rest = after
	}
}

// TempFileOf is the name of the file that the temporary file called name is written for; ok is false for a name
// FS.WriteFile does not make.
func TempFileOf(name string) (leaf string, ok bool) {
	at := strings.LastIndex(name, TempMark)
	if at < 1 || name[0] != '.' {
		return "", false
	}
	digits := name[at+len(TempMark):]
	for i := 0; i < len(digits); i++ {
		if !IsDigitC(digits[i]) {
			return "", false
		}
	}
	if digits == "" || at == 1 {
		return "", false
	}
	return name[1:at], true
}
