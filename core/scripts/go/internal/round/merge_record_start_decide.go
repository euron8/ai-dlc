package round

import "strings"

// mergeRecordRunPWD is a directory's path as PWD holds it: the names as spelled, without the empty ones and the "."
// ones, which never change the directory. plain is false for a path that is not from the root or holds a "..".
func mergeRecordRunPWD(dir string) (pwd string, plain bool) {
	for _, n := range strings.Split(dir, "/") {
		switch n {
		case "..":
			return "", false
		case "", ".":
		default:
			pwd += "/" + n
		}
	}
	return mergePathOr(pwd, "/"), strings.HasPrefix(dir, "/")
}
