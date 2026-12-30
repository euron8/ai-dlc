package release

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// goTestAsk divides the words of `release go-test`: the flags, handed to every `go test`, and the packages.
func goTestAsk(args []string) (flags, packages []string, err error) {
	for _, a := range args {
		switch {
		case a == "":
			return nil, nil, fmt.Errorf("an argument is empty")
		case a == "-args" || a == "--args":
			return nil, nil, fmt.Errorf("%s is not taken: no test of this module reads a word of its own", a)
		case a[0] == '-':
			flags = append(flags, a)
		default:
			packages = append(packages, a)
		}
	}
	if len(packages) == 0 {
		return nil, nil, fmt.Errorf("no package is named, for example ./internal/base")
	}
	return flags, packages, nil
}

// goTestFlags is GOFLAGS for a go started here: the caller's, then -trimpath. Without it the directory of a package is in the key of its
// compiled form, so each worktree would compile the module again and keep all of it in the shared cache. .githooks/pre-push gives its go
// the same. Both set the variable, so a value kept by `go env -w GOFLAGS` is overridden here and there.
func goTestFlags(caller string) string {
	there := false
	for _, f := range base.FieldsAwk(caller) {
		if f = strings.TrimLeft(f, "-"); f == "trimpath" || strings.HasPrefix(f, "trimpath=") {
			there = f == "trimpath" // the last one counts
		}
	}
	switch {
	case caller == "":
		return "-trimpath"
	case there && !strings.ContainsAny(caller, `'"`): // inside quotes it may be part of another flag's value
		return caller
	}
	return caller + " -trimpath"
}

// goTestProc is one process as ps lists it.
type goTestProc struct {
	Pid, Parent, Group int
	Start, Command     string
}

// goTestPS lists every process: pid, parent, group, the five words of its start, and its command.
var goTestPS = []string{"ps", "-axww", "-o", "pid=,ppid=,pgid=,lstart=,command="}

// goTestProcs reads what goTestPS printed. A line it cannot read is an error: a process that is not seen is not waited for.
func goTestProcs(text []byte) ([]goTestProc, error) {
	var all []goTestProc
	for _, l := range strings.Split(string(text), "\n") {
		f := base.FieldsBlank(l)
		if len(f) == 0 {
			continue
		}
		if len(f) < 8 {
			return nil, fmt.Errorf("ps printed a line with no start time: %q", l)
		}
		var n [3]int
		for i := range n {
			var err error
			if n[i], err = strconv.Atoi(f[i]); err != nil {
				return nil, fmt.Errorf("ps printed a line with no process number: %q", l)
			}
		}
		all = append(all, goTestProc{n[0], n[1], n[2], strings.Join(f[3:8], " "), strings.Join(f[8:], " ")})
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("ps listed no process")
	}
	return all, nil
}

// goTestStop is the runs being stopped for a gate: the groups that were sent TERM, and every process seen under them, then or later.
type goTestStop struct {
	Groups map[int]bool
	Listed map[int]string // pid: its start, which tells it from a later process of that number
}

// goTestWords begin every go test the verb starts, after the program itself, which may be another that starts go.
var goTestWords = []string{"test", "-count=1", "-p", "1"}

// add records what is under the runs of process me, and gives the groups that have had no TERM yet: with runs, those of the runs that
// are not recorded, and in any case those of what is under a recorded one. A run is a child that leads a group of its own and holds
// goTestWords: another child, the ps that made the list among them, is none. A test's command has a group of its own as a rule, which
// the TERM to its run does not reach. The groups of the runs come first, so that a test starts as little as may be after its command got
// the TERM. A group is given unless me is in it, or a process that is not under a run leads it.
func (s *goTestStop) add(procs []goTestProc, me int, runs bool) (groups []int) {
	under, leads, mine := map[int]bool{}, map[int]bool{}, 0
	for _, p := range procs {
		leads[p.Pid] = p.Group == p.Pid
		if p.Pid == me {
			mine = p.Group
		}
		run := runs && p.Parent == me && p.Group == p.Pid && strings.Contains(p.Command, " "+strings.Join(goTestWords, " ")+" ")
		if start, listed := s.Listed[p.Pid]; run || listed && start == p.Start {
			under[p.Pid] = true
			s.Listed[p.Pid] = p.Start
		}
		if run && !s.Groups[p.Pid] {
			groups = append(groups, p.Pid)
			s.Groups[p.Pid] = true
		}
	}
	for more := true; more; {
		more = false
		for _, p := range procs {
			if under[p.Parent] && !under[p.Pid] {
				under[p.Pid], more = true, true
				s.Listed[p.Pid] = p.Start
			}
		}
	}
	for _, p := range procs {
		if g := p.Group; under[p.Pid] && g > 1 && g != mine && !s.Groups[g] && (under[g] || !leads[g]) {
			groups = append(groups, g)
			s.Groups[g] = true
		}
	}
	return groups
}

// left is the recorded processes that are still there, and whatever is in a recorded group.
func (s *goTestStop) left(procs []goTestProc) (pids []int) {
	for _, p := range procs {
		if start, listed := s.Listed[p.Pid]; listed && start == p.Start || s.Groups[p.Group] {
			pids = append(pids, p.Pid)
		}
	}
	slices.Sort(pids)
	return pids
}
