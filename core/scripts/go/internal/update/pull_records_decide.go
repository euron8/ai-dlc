package update

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The records one `pull` command leaves for the next, under `<git dir>/ai-dlc-pull/`. Their lines are those the
// shell engine wrote, because the first Go pull reads what a shell pull left. A path that holds a tab
// or a line end is written as "/" and its quoted form, which no path from the project's root can be; the shell split
// such a path in two. A link's target may start with "/", so a quoted target has a mark of its own, "LQ:".
// A record that does not parse is an error, never an absent record.

const (
	pullSnapshotWord   = "ai-dlc-dirty-snapshot"
	pullIgnoredWord    = "ai-dlc-dirty-ignored"
	pullOverridesWord  = "ai-dlc-dirty-overrides"
	pullWritesWord     = "ai-dlc-pull-writes"
	pullRerecordedWord = "ai-dlc-pull-rerecorded"
	pullHardWord       = "ai-dlc-hard-remedies"
	pullDroppedWord    = "ai-dlc-hard-remedies-dropped"
	pullRestartedWord  = "ai-dlc-report-restarted"
	pullBmadWord       = "ai-dlc-bmad-manifest"
)

// pullHead is a record's first line: its word, its version, and the words after them.
type pullHead struct {
	Word    string
	Version string
	Rest    []string
}

// pullRecordSplit takes a record apart. The first line must open with word; every line must end.
func pullRecordSplit(text []byte, word string) (pullHead, []string, error) {
	s := string(text)
	if s == "" {
		return pullHead{}, nil, fmt.Errorf("the record is empty")
	}
	if strings.IndexByte(s, 0) >= 0 {
		return pullHead{}, nil, fmt.Errorf("the record holds a NUL byte")
	}
	if !strings.HasSuffix(s, "\n") {
		return pullHead{}, nil, fmt.Errorf("the record's last line is cut short")
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	words := strings.Split(lines[0], " ")
	if words[0] != word || len(words) < 2 {
		return pullHead{}, nil, fmt.Errorf("the first line is not a %s line", word)
	}
	for _, w := range words {
		if w == "" || strings.ContainsAny(w, "\t\r") {
			return pullHead{}, nil, fmt.Errorf("the first line of the %s record is damaged", word)
		}
	}
	return pullHead{Word: words[0], Version: words[1], Rest: words[2:]}, lines[1:], nil
}

// pullPathOut writes a path for a record line; pullPathIn reads it back.
func pullPathOut(p string) string {
	if strings.ContainsAny(p, "\t\n") {
		return "/" + strconv.Quote(p)
	}
	return p
}

func pullPathIn(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("a line names no path")
	}
	if !strings.HasPrefix(s, "/") {
		return s, nil
	}
	p, err := strconv.Unquote(s[1:])
	if err != nil || !strings.HasPrefix(s, "/\"") || !strings.ContainsAny(p, "\t\n") {
		return "", fmt.Errorf("a line names a path outside the project")
	}
	return p, nil
}

// pullIsID: s is a whole object id.
func pullIsID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return true
}

// pullIsPair: s is "-", "<n>" or "<n>o".
func pullIsPair(s string) bool {
	if s == "-" {
		return true
	}
	n := strings.TrimSuffix(s, "o")
	for i := 0; i < len(n); i++ {
		if !base.IsDigitC(n[i]) {
			return false
		}
	}
	return n != ""
}

// pullBlobOut writes what a file held for a record line; pullBlobIn reads it back.
func pullBlobOut(b string) string {
	if t, link := strings.CutPrefix(b, "L:"); link && strings.ContainsAny(t, "\t\n") {
		return "LQ:" + strconv.Quote(t)
	}
	return b
}

func pullBlobIn(s string) (string, error) {
	if q, ok := strings.CutPrefix(s, "LQ:"); ok {
		if t, err := strconv.Unquote(q); err == nil && strings.HasPrefix(q, "\"") && strings.ContainsAny(t, "\t\n") {
			return "L:" + t, nil
		}
		return "", fmt.Errorf("a quoted link target does not read back")
	}
	t, link := strings.CutPrefix(s, "L:")
	if pullIsID(s) || s == "-" || s == "?" || (link && t != "" && !strings.Contains(t, "\t")) {
		return s, nil
	}
	return "", fmt.Errorf("a line does not say what its file held")
}

// pullStatusRow is one changed path: the two status letters, the blob in the index, the blob in the work tree (each
// "-" for none), the path, and Pair: "-", or for a rename or copy "<n>" on the new path and "<n>o" on the old one.
type pullStatusRow struct{ XY, Index, Work, Path, Pair string }

// pullSnapshot is the project's changed paths before the pull's first write.
type pullSnapshot struct {
	Version string // "1": no work tree blobs were stored; "2"
	Theirs  string
	Run     string
	Rows    []pullStatusRow
}

func pullSnapshotParse(text []byte) (pullSnapshot, error) {
	h, lines, err := pullRecordSplit(text, pullSnapshotWord)
	if err != nil {
		return pullSnapshot{}, err
	}
	s := pullSnapshot{Version: h.Version}
	switch {
	case h.Version == "1" && (len(h.Rest) == 1 || len(h.Rest) == 2), h.Version == "2" && len(h.Rest) == 2:
		s.Theirs = h.Rest[0]
		if !pullIsID(s.Theirs) {
			return pullSnapshot{}, fmt.Errorf("the first line names no whole commit id")
		}
		if len(h.Rest) == 2 {
			s.Run = h.Rest[1]
		}
	default:
		return pullSnapshot{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullSnapshotWord)
	}
	for i, l := range lines {
		f := strings.Split(l, "\t")
		if len(f) != 5 || len(f[0]) != 2 || !pullIsPair(f[4]) ||
			(f[1] != "-" && !pullIsID(f[1])) || (f[2] != "-" && !pullIsID(f[2])) {
			return pullSnapshot{}, fmt.Errorf("line %d is not a snapshot row", i+2)
		}
		p, err := pullPathIn(f[3])
		if err != nil {
			return pullSnapshot{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		s.Rows = append(s.Rows, pullStatusRow{XY: f[0], Index: f[1], Work: f[2], Path: p, Pair: f[4]})
	}
	return s, nil
}

func pullSnapshotFormat(s pullSnapshot) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 2 %s %s\n", pullSnapshotWord, s.Theirs, s.Run)
	for _, r := range s.Rows {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n", r.XY, r.Index, r.Work, pullPathOut(r.Path), r.Pair)
	}
	return []byte(b.String())
}

// pullWrite is a file the pull wrote and what it held then: a raw blob id, "-" for no file, "?" for something that
// is neither a file nor a link, or "L:" and the target of a link.
type pullWrite struct{ Path, Blob string }

// pullWrites is what the pull's last step left in its files.
type pullWrites struct {
	Theirs string
	Rows   []pullWrite
}

func pullWritesParse(text []byte) (pullWrites, error) {
	h, lines, err := pullRecordSplit(text, pullWritesWord)
	if err != nil {
		return pullWrites{}, err
	}
	if h.Version != "1" || len(h.Rest) != 1 || !pullIsID(h.Rest[0]) {
		return pullWrites{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullWritesWord)
	}
	w := pullWrites{Theirs: h.Rest[0]}
	for i, l := range lines {
		name, blob, ok := strings.Cut(l, "\t")
		p, err := pullPathIn(name)
		if !ok || err != nil {
			return pullWrites{}, fmt.Errorf("line %d is not a path and its content", i+2)
		}
		if blob, err = pullBlobIn(blob); err != nil {
			return pullWrites{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		w.Rows = append(w.Rows, pullWrite{Path: p, Blob: blob})
	}
	return w, nil
}

func pullWritesFormat(w pullWrites) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s\n", pullWritesWord, w.Theirs)
	for _, r := range w.Rows {
		fmt.Fprintf(&b, "%s\t%s\n", pullPathOut(r.Path), pullBlobOut(r.Blob))
	}
	return []byte(b.String())
}

// pullHard is the files that the remedies of the HARD rows write, recorded before the pull's first apply.
type pullHard struct {
	Known bool // false: a first line of another version; the caller drops the record and says so
	Run   string
	Head  string // "" when the project had no commit
	Paths []string
}

func pullHardParse(text []byte) (pullHard, error) {
	// The shell wrote the line with a closing blank when there was no commit.
	first, rest, _ := strings.Cut(string(text), "\n")
	h, lines, err := pullRecordSplit([]byte(strings.TrimSuffix(first, " ")+"\n"+rest), pullHardWord)
	if err != nil {
		return pullHard{}, err
	}
	r := pullHard{Known: h.Version == "2"}
	if r.Known {
		if len(h.Rest) < 1 || len(h.Rest) > 2 {
			return pullHard{}, fmt.Errorf("the first line of the %s record is damaged", pullHardWord)
		}
		r.Run = h.Rest[0]
		if len(h.Rest) == 2 {
			r.Head = h.Rest[1]
			if !pullIsID(r.Head) {
				return pullHard{}, fmt.Errorf("the first line names no whole commit id")
			}
		}
	}
	for i, l := range lines {
		p, err := pullPathIn(l)
		if err != nil {
			return pullHard{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		r.Paths = append(r.Paths, p)
	}
	return r, nil
}

func pullHardFormat(r pullHard) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 2 %s %s\n", pullHardWord, r.Run, r.Head)
	seen := map[string]bool{}
	for _, p := range r.Paths {
		if p != "" && !seen[p] {
			seen[p] = true
			b.WriteString(pullPathOut(p) + "\n")
		}
	}
	return []byte(b.String())
}

// pullRerecorded is a file whose new content a later step took as the pull's own. Step "" is `pull record`.
type pullRerecorded struct{ Path, Step string }

func pullRerecordedParse(text []byte) (theirs string, rows []pullRerecorded, err error) {
	h, lines, err := pullRecordSplit(text, pullRerecordedWord)
	if err != nil {
		return "", nil, err
	}
	if h.Version != "1" || len(h.Rest) != 1 || !pullIsID(h.Rest[0]) {
		return "", nil, fmt.Errorf("the first line of the %s record is not one this program knows", pullRerecordedWord)
	}
	for i, l := range lines {
		name, step, cut := strings.Cut(l, "\t")
		p, err := pullPathIn(name)
		if err != nil || (cut && step != "apply" && step != "finish" && step != "merge") {
			return "", nil, fmt.Errorf("line %d is not a path and the step that took it", i+2)
		}
		rows = append(rows, pullRerecorded{Path: p, Step: step})
	}
	return h.Rest[0], rows, nil
}

// pullRerecordedFormat writes each row once, in the order given.
func pullRerecordedFormat(theirs string, rows []pullRerecorded) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s\n", pullRerecordedWord, theirs)
	seen := map[pullRerecorded]bool{}
	for _, r := range rows {
		if seen[r] {
			continue
		}
		seen[r] = true
		b.WriteString(pullPathOut(r.Path))
		if r.Step != "" {
			b.WriteString("\t" + r.Step)
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}
