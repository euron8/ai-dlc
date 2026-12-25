package base

import "strings"

// versionFrom reads the version out of the file that carries it: the whole of VERSION in the distribution,
// the `version:` line of the installed stamp in a project. ok is false when the text holds none.
func versionFrom(l Layout, text string) (version string, ok bool) {
	if l == Distribution {
		version = strings.TrimSpace(text)
	} else {
		for _, line := range strings.Split(text, "\n") {
			if rest, found := strings.CutPrefix(line, "version:"); found {
				version = strings.TrimSpace(rest)
				break
			}
		}
	}
	if version == "" || strings.ContainsAny(version, " \t\n") {
		return "", false
	}
	return version, true
}
