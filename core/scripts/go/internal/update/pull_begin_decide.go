package update

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// pullPidParse reads the holder of a lock: a pid alone on one line.
func pullPidParse(text []byte) (int, bool) {
	s := strings.TrimSuffix(string(text), "\n")
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0
}

// pullBatch is how many of the rows at `at` go into one git command: at least one, and no more names than a command line holds.
func pullBatch(rows []pullStatusRow, at []int) int {
	const most = 100_000 // bytes; the system's limit is 1 MiB, the environment included
	size := 0
	for n, i := range at {
		if size += len(rows[i].Path) + 1; size > most && n > 0 {
			return n
		}
	}
	return len(at)
}

// pullIgnoredParse is the ignored entries of `git status --porcelain=v1 -z --ignored=matching`.
func pullIgnoredParse(status []byte) ([]string, error) {
	entries, err := pullZeroSplit(status)
	if err != nil {
		return nil, fmt.Errorf("the status: %w", err)
	}
	var out []string
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 || e[2] != ' ' {
			return nil, fmt.Errorf("the status holds a line that is not an entry")
		}
		if strings.ContainsAny(e[:2], "RC") {
			i++ // the old name follows
			continue
		}
		if e[:2] == "!!" {
			out = append(out, e[3:])
		}
	}
	return out, nil
}
