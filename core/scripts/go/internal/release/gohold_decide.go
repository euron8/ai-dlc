package release

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// goHoldLimit is how much memory, in KiB, the run of one package may hold with every program that is found of it: 8 GiB. It is the limit of
// docs/go-unit-standards.md 8.8, and says nothing about how many runs the box has.
const goHoldLimit = 8388608

// goHoldPs prints the table of all processes. The start time is last, for it is five words.
var goHoldPs = []string{"/bin/ps", "-axo", "pid=,ppid=,pgid=,rss=,lstart="}

// goHoldRow is one process of that table.
type goHoldRow struct {
	goHoldID
	parent, group, kib int
}

// goHoldID is one process for good: its number can be another's later, with another start.
type goHoldID struct {
	pid   int
	start string
}

// goHoldTable reads the table. A line that is not understood makes the whole no reading.
func goHoldTable(text []byte) (rows []goHoldRow, err error) {
	for line := range strings.Lines(string(text)) {
		words := base.FieldsAwk(line)
		if len(words) != 9 {
			return nil, fmt.Errorf("the line of ps is not understood: %q", line)
		}
		var n [4]int
		for i := range n {
			var is bool
			if n[i], is = goMemNumber(words[i]); !is {
				return nil, fmt.Errorf("the line of ps is not understood: %q", line)
			}
		}
		rows = append(rows, goHoldRow{goHoldID{n[0], strings.Join(words[4:], " ")}, n[1], n[2], n[3]})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("ps lists no process")
	}
	return rows, nil
}

// goHoldRoot is what is known of the run of one package. Its go is the process root, and everything else is found from there.
type goHoldRoot struct {
	root   int
	groups []int             // every process group in which a process below root was seen, until nothing is left in it
	known  map[goHoldID]bool // the processes of the last table that were counted

	held        int   // what they held, in KiB
	stop, leave []int // the groups beside go's own that a stop signals now, and those it must leave
}

// goHoldNext takes a new table into what is known of each run. verb is the process of this verb.
//
// The walk goes down by parent from root, which base named, and only where root is a child of this verb, so that a number that came to another
// process is not walked. Each group it meets is recorded, and a recorded group is counted whole, so that a process whose parent ended and which now is a
// child of process 1 stays in the count; a process of 1's that is in no recorded group never comes in. What is not found: a process that
// left its group and lost its parent between two tables, and what such a process, or one that is known by its group alone, starts in a group of its own.
//
// A recorded group is counted and may be signalled only where this table shows that it is the run's: a process below root is in it, or one
// that was counted before, by number and start. In any other its number can have come to a stranger. And a number that stands in the groups
// of two runs is signalled for neither.
func goHoldNext(before []goHoldRoot, rows []goHoldRow, verb int) []goHoldRoot {
	children, in, own := map[int][]goHoldRow{}, map[int][]goHoldRow{}, 0
	for _, r := range rows {
		children[r.parent], in[r.group] = append(children[r.parent], r), append(in[r.group], r)
		if r.pid == verb {
			own = r.group
		}
	}
	after, stands := make([]goHoldRoot, len(before)), map[int]int{}
	for i, was := range before {
		now := goHoldRoot{root: was.root, known: map[goHoldID]bool{}}
		below := map[int]bool{}
		var next []goHoldRow
		for _, r := range children[verb] {
			if r.pid == was.root {
				next = append(next, r)
			}
		}
		groups := slices.Clone(was.groups)
		count := func(r goHoldRow) {
			if !now.known[r.goHoldID] {
				now.known[r.goHoldID] = true
				now.held += r.kib
			}
		}
		for len(next) > 0 {
			r := next[0]
			if next = next[1:]; below[r.pid] {
				continue
			}
			below[r.pid] = true
			count(r)
			next = append(next, children[r.pid]...)
			if r.group > 1 && r.group != own && !slices.Contains(groups, r.group) {
				groups = append(groups, r.group)
			}
		}
		for _, g := range groups {
			if len(in[g]) == 0 {
				continue // it has ended, and its number is no longer this run's
			}
			now.groups = append(now.groups, g)
			stands[g]++
			if !slices.ContainsFunc(in[g], func(r goHoldRow) bool { return below[r.pid] || was.known[r.goHoldID] }) {
				now.leave = append(now.leave, g)
				continue
			}
			for _, r := range in[g] {
				count(r)
			}
			if g != was.root { // base ends go's own
				now.stop = append(now.stop, g)
			}
		}
		after[i] = now
	}
	for i := range after {
		now := &after[i]
		now.stop = slices.DeleteFunc(now.stop, func(g int) bool {
			if stands[g] > 1 {
				now.leave = append(now.leave, g)
			}
			return stands[g] > 1
		})
	}
	return after
}

// goHoldOver says whether a run holds more than it may.
func goHoldOver(kib int) bool { return kib > goHoldLimit }

func goHoldNumbers(groups []int) string {
	var all []string
	for _, g := range groups {
		all = append(all, strconv.Itoa(g))
	}
	return strings.Join(all, ", ")
}

// over is the line for a package that was stopped for the memory it held. It names what was signalled and what was left on purpose, and claims
// nothing of what no table showed.
func (s *goTestSaid) over(pkg string, r goHoldRoot) string {
	line := fmt.Sprintf("MEMORY: %s held %d KiB in the processes found of its run, over the limit of %d KiB; stopped: its go test", pkg, r.held, goHoldLimit)
	if len(r.stop) > 0 {
		line += " and process group(s) " + goHoldNumbers(r.stop)
	}
	if len(r.leave) > 0 {
		line += "; not signalled, for they may be another's by now: process group(s) " + goHoldNumbers(r.leave)
	}
	return line + "; " + s.stood("every test that it started had ended") + "\n"
}

// goHoldSays is what the end of a run says of the readings. most is the highest that one package held.
func goHoldSays(most, read, failed int, bad error) string {
	if read+failed == 0 {
		return "the memory of the tests was not read: each package ended before the first reading"
	}
	line := fmt.Sprintf("the memory of the tests was read %d time(s), and %d reading(s) failed", read, failed)
	if failed > 0 {
		line += fmt.Sprintf(" (the first: %v)", bad)
	}
	if read > 0 {
		line += fmt.Sprintf("; the most that one package held was %d KiB of %d", most, goHoldLimit)
	}
	return line
}
