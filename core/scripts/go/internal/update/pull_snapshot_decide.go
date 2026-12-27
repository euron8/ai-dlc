package update

import (
	"fmt"
	"strconv"
	"strings"
)

// What the snapshot of the project's own changes is decided on, and the small records that go with it.

// pullOneID reads a record that is one commit id alone on its line.
func pullOneID(text []byte) (string, error) {
	id, ended := strings.CutSuffix(string(text), "\n")
	if !ended || !pullIsID(id) {
		return "", fmt.Errorf("it is not one whole commit id")
	}
	return id, nil
}

// pullIgnored is what git ignored when the snapshot of the same theirs and run was taken.
type pullIgnored struct {
	Theirs, Run string
	Paths       []string // a whole directory ends in "/"
}

func pullIgnoredRecord(text []byte) (pullIgnored, error) {
	h, lines, err := pullRecordSplit(text, pullIgnoredWord)
	if err != nil {
		return pullIgnored{}, err
	}
	if h.Version != "1" || len(h.Rest) != 2 || !pullIsID(h.Rest[0]) {
		return pullIgnored{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullIgnoredWord)
	}
	r := pullIgnored{Theirs: h.Rest[0], Run: h.Rest[1]}
	for i, l := range lines {
		name, is := strings.CutPrefix(l, "!! ")
		p, err := pullPathIn(name)
		if !is || err != nil {
			return pullIgnored{}, fmt.Errorf("line %d is not an ignored path", i+2)
		}
		r.Paths = append(r.Paths, p)
	}
	return r, nil
}

func pullIgnoredFormat(r pullIgnored) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s %s\n", pullIgnoredWord, r.Theirs, r.Run)
	for _, p := range r.Paths {
		b.WriteString("!! " + pullPathOut(p) + "\n")
	}
	return []byte(b.String())
}

// Why a recorded remedy is not carried over.
const (
	pullHardOtherVersion = "unknown-header"
	pullHardNoHead       = "empty-head"
	pullHardOtherLine    = "not-descendant"
	pullHardOtherWork    = "non-machinery-diff"
	pullHardCannotTell   = "classifier-unavailable"
)

// pullDropped is a recorded remedy that was not carried over, and why.
type pullDropped struct{ Path, Why string }

func pullDroppedParse(text []byte) (theirs string, rows []pullDropped, err error) {
	h, lines, err := pullRecordSplit(text, pullDroppedWord)
	if err != nil {
		return "", nil, err
	}
	if h.Version != "1" || len(h.Rest) != 1 || !pullIsID(h.Rest[0]) {
		return "", nil, fmt.Errorf("the first line of the %s record is not one this program knows", pullDroppedWord)
	}
	for i, l := range lines {
		at := strings.LastIndexByte(l, ' ') // a path may hold a blank, a reason does not
		if at < 0 {
			return "", nil, fmt.Errorf("line %d is not a path and a reason", i+2)
		}
		p, err := pullPathIn(l[:at])
		switch l[at+1:] {
		case pullHardOtherVersion, pullHardNoHead, pullHardOtherLine, pullHardOtherWork, pullHardCannotTell:
		default:
			err = fmt.Errorf("no known reason")
		}
		if err != nil {
			return "", nil, fmt.Errorf("line %d is not a path and a reason: %w", i+2, err)
		}
		rows = append(rows, pullDropped{Path: p, Why: l[at+1:]})
	}
	return h.Rest[0], rows, nil
}

// pullDroppedFormat writes each row once.
func pullDroppedFormat(theirs string, rows []pullDropped) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s\n", pullDroppedWord, theirs)
	seen := map[pullDropped]bool{}
	for _, r := range rows {
		if !seen[r] {
			seen[r] = true
			b.WriteString(pullPathOut(r.Path) + " " + r.Why + "\n")
		}
	}
	return []byte(b.String())
}

// pullSnapStep is what a first apply does about the snapshot.
type pullSnapStep int

const (
	pullSnapKeep  pullSnapStep = iota // none is taken
	pullSnapRetry                     // this theirs's own, kept: the pull may have written in the project already
	pullSnapFresh                     // one is taken
	pullSnapAgain                     // one is taken, and the records of the delivered pull go
)

// pullSnapChoose: branch is the project's branch, "" on none; have is the snapshot's theirs, delivered the theirs of the last
// delivered pull, wrote the theirs of the record of a pull's writes, each "" for none. marked: the mark of an apply to this theirs stands;
// ran: an apply has run since the snapshot. A pull that may have written keeps what it has, also when that is no snapshot: only an earlier
// engine left none. One of another release is not kept off the update branch, as in the shell. Until then every apply takes one: what the project changed between a question and its answer is its own.
func pullSnapChoose(branch, have, delivered, wrote, theirs string, marked, ran bool) pullSnapStep {
	on := strings.HasPrefix(branch, pullBranchPrefix)
	begun := wrote == theirs || marked || have == theirs && ran
	switch {
	case on && begun, marked && have == "":
		return pullSnapKeep
	case have != theirs:
		return pullSnapFresh
	case delivered == theirs:
		return pullSnapAgain
	case begun:
		return pullSnapRetry
	}
	return pullSnapFresh
}

// pullBranchPrefix starts the name of every branch an update is made on.
const pullBranchPrefix = "ai-dlc-update/"

// pullHardFacts is what the remedies' record is judged on, beside itself.
type pullHardFacts struct {
	Run      string // the snapshot's
	Applied  bool   // an apply has run since the snapshot
	Head     string // "" for no commit
	Follows  bool   // Head is the record's commit or comes after it
	Changed  []string
	Upstream func(path string) (core, told bool) // the update's own file, not the project's
}

// pullHardJudge says whether the record still stands for the project as it is. why is "" when the record is simply of another
// run or of a pull that was applied: nothing is lost then, and nothing is said.
func pullHardJudge(r pullHard, f pullHardFacts) (ok bool, why string) {
	switch {
	case f.Run == "":
		return false, ""
	case !r.Known:
		return false, pullHardOtherVersion
	case r.Run != f.Run || f.Applied:
		return false, ""
	case r.Head == "" || f.Head == "":
		return false, pullHardNoHead
	case r.Head == f.Head:
		return true, ""
	case !f.Follows:
		return false, pullHardOtherLine
	}
	for _, p := range f.Changed {
		core, told := f.Upstream(p)
		if !told {
			return false, pullHardCannotTell
		}
		if !core {
			return false, pullHardOtherWork
		}
	}
	return true, ""
}

// pullCarry is the snapshot of a new theirs while remedies written for the old one lie in the project: a recorded path has the
// row it had before, or none, so that the remedy stays the pull's. The old pair numbers are moved past the new ones, so that no
// two renames share one.
func pullCarry(now, before []pullStatusRow, remedies []string) []pullStatusRow {
	is := pullSet(remedies)
	var out []pullStatusRow
	for _, r := range now {
		if !is[r.Path] {
			out = append(out, r)
		}
	}
	for _, r := range before {
		if is[r.Path] {
			r.Pair = pullPairAfter(r.Pair, len(now))
			out = append(out, r)
		}
	}
	return out
}

// pullPairAfter moves a pair's number up by n; "-" stays.
func pullPairAfter(pair string, n int) string {
	number, old := strings.CutSuffix(pair, "o")
	i, err := strconv.Atoi(number)
	if err != nil {
		return pair
	}
	if pair = strconv.Itoa(i + n); old {
		pair += "o"
	}
	return pair
}

// pullUnfinishedOf is the files that another theirs's pull wrote, that no commit holds yet and that still hold what it wrote.
func pullUnfinishedOf(r pullWrites, delivered, theirs string, dirty map[string]bool, held func(string) (string, error)) ([]string, error) {
	if r.Theirs == "" || r.Theirs == theirs || r.Theirs == delivered {
		return nil, nil
	}
	var out []string
	for _, row := range r.Rows {
		if !dirty[row.Path] {
			continue
		}
		now, err := held(row.Path)
		if err != nil {
			return nil, err
		}
		if now == row.Blob {
			out = append(out, row.Path)
		}
	}
	return out, nil
}
