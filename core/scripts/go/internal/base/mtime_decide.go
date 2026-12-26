package base

import (
	"fmt"
	"time"
)

// mtimeLine is one path's answer: the path, the epoch second and the UTC stamp, or the path and MISSING,
// with a tab between.
func mtimeLine(path string, t time.Time, found bool) string {
	if !found {
		return ShownName(path) + "\tMISSING"
	}
	return fmt.Sprintf("%s\t%d\t%s", ShownName(path), t.Unix(), t.UTC().Format("2006-01-02T15:04:05Z"))
}

// mtimeExit is 1 when any path had no time to state.
func mtimeExit(missing int) int {
	if missing > 0 {
		return 1
	}
	return 0
}
