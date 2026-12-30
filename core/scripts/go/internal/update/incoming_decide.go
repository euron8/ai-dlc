package update

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// incomingGo is the Go tree's place in a release.
const incomingGo = "core/scripts/go"

// incomingFile is what two copies of a file are compared by. Kind is "file", "program" (it may be run), "link", or
// "other" for what no release holds.
type incomingFile struct{ kind, blob string }

// incomingExtra is what is wrong with a file that the release does not have.
const incomingExtra = "is no file of that release"

// incomingNoX and incomingIsX are what is wrong with a file whose mode alone is not that release's.
const (
	incomingNoX = "has another mode: it is a program, and cannot be started"
	incomingIsX = "has another mode: it can be started, and is no program"
)

// incomingKind is the kind of a file of a release.
func incomingKind(mode string) string {
	switch mode {
	case "100644":
		return "file"
	case "100755":
		return "program"
	case "120000":
		return "link"
	}
	return "other"
}

// incomingWant is the files of a tree below the Go tree's place, by their names in it.
func incomingWant(files []DistFile) map[string]incomingFile {
	want := map[string]incomingFile{}
	for _, f := range files {
		if name, ok := strings.CutPrefix(f.Path, incomingGo+"/"); ok {
			want[name] = incomingFile{incomingKind(f.Mode), f.Blob}
		}
	}
	return want
}

// incomingDiff is every name at which have is not want, and what is wrong there.
func incomingDiff(have, want map[string]incomingFile) (names []string, why map[string]string) {
	why = map[string]string{}
	for name, h := range have {
		switch w, ok := want[name]; {
		case !ok:
			why[name] = incomingExtra
		case h.kind == "other" || h.kind != w.kind && (h.kind == "link" || w.kind == "link"):
			why[name] = "is not a plain file"
		case h.blob != w.blob:
			why[name] = "was edited"
		case h.kind != w.kind:
			if why[name] = incomingIsX; w.kind == "program" {
				why[name] = incomingNoX
			}
		}
	}
	for name := range want {
		if _, ok := have[name]; !ok {
			why[name] = "is missing"
		}
	}
	for name := range why {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, why
}

// incomingBlobs reads what `git cat-file --batch` wrote for these ids, in their order.
func incomingBlobs(out []byte, ids []string) ([][]byte, error) {
	var blobs [][]byte
	for _, id := range ids {
		head, rest, ok := bytes.Cut(out, []byte("\n"))
		size, isBlob := strings.CutPrefix(string(head), id+" blob ")
		n, err := strconv.Atoi(size)
		if !ok || !isBlob || err != nil || n < 0 || len(rest) <= n || rest[n] != '\n' {
			return nil, fmt.Errorf("the object %s could not be read", id)
		}
		blobs = append(blobs, rest[:n])
		out = rest[n+1:]
	}
	if len(out) != 0 {
		return nil, errors.New("git wrote more objects than were asked for")
	}
	return blobs, nil
}

// incomingMarkName is the file by which a process says that it may start a tree's programs.
func incomingMarkName(tree string, pid int) string {
	return incomingUse + tree + "." + strconv.Itoa(pid)
}

// incomingMark reads such a name. Pid 0: the name marks that tree and does not say for which process.
func incomingMark(name string) (tree string, pid int, ok bool) {
	rest, ok := strings.CutPrefix(name, incomingUse)
	tree, digits, _ := strings.Cut(rest, ".")
	if !ok || !distIsID(tree) {
		return "", 0, false
	}
	return tree, incomingPid(digits), true
}

// incomingPid is the process number s spells the way this file writes it; 0 for anything else.
func incomingPid(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || strconv.Itoa(n) != s {
		return 0
	}
	return n
}

// incomingStart is a mark's text: the second its process started; "unknown" where the system would not say.
func incomingStart(started time.Time) string {
	if started.IsZero() {
		return "unknown\n"
	}
	return strconv.FormatInt(started.Unix(), 10) + "\n"
}

// incomingEnded says whether the process that wrote a mark has certainly ended: base's rule for the holder of a lock.
// A mark that says no start, and a start the system does not say, leave it undecided, and it has not.
func incomingEnded(mark string, started time.Time, alive bool) bool {
	recorded, err := strconv.ParseInt(strings.TrimSuffix(mark, "\n"), 10, 64)
	if err != nil {
		recorded = 0
	}
	return !base.SameProcess(alive, recorded, started)
}

// incomingPrograms is the programs a release's Go tree holds, by the names of the directories below cmd.
func incomingPrograms(want map[string]incomingFile) []string {
	seen := map[string]bool{}
	var out []string
	for name := range want {
		if rest, ok := strings.CutPrefix(name, "cmd/"); ok {
			if program, _, inside := strings.Cut(rest, "/"); inside && !seen[program] {
				seen[program] = true
				out = append(out, program)
			}
		}
	}
	sort.Strings(out)
	return out
}

// incomingGoLine is the line by which a go.mod asks for a Go, "" when it has none.
func incomingGoLine(mod string) string {
	for _, line := range strings.Split(mod, "\n") {
		if f := base.FieldsAwk(line); len(f) >= 2 && f[0] == "go" {
			return "go " + f[1] + "\n"
		}
	}
	return ""
}
