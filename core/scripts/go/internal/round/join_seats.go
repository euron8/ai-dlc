package round

import (
	"bytes"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinSeatRulebook is the installed rulebook that carries the seat-record sentence, from the project root.
const joinSeatRulebook = ".claude" + "/skills/ai-dlc/steps/" + "_gate-procedures" + ".md"

// JoinSeatAnswer is what the check of one sharded party round answers.
type JoinSeatAnswer struct {
	Refusals []string // each without the word a verb prints before it
	Skips    []string // whole `SEAT-ROWS: SKIP ...` lines, for standard output
	Line     string   // the `SEAT-ROUND:` line; "" beside a refusal, a skip or a fault
	Fault    string   // why the check could not run; nothing else is answered beside it
}

// joinSeatReport is what the check of the seats a set of records cites answers. Told to one part, the refusals of
// the round are Warnings and Refusals is empty.
type joinSeatReport struct {
	Refusals []string // for standard error, each without the word a verb prints before it
	Skips    []string // whole lines for standard output, before the warnings
	Warnings []string // whole `WARN: ...` lines for standard output
	Fault    string   // why the check could not run; nothing else is answered beside it
}

// JoinSeatRound joins every sharded seat file of one step's round to its spawn row. stateDir is the state
// directory, taken from the project root when relative; "" is the project's own. A step with no sharded seat file
// is a skip, never judged.
func JoinSeatRound(w base.World, step string, sprint int, stateDir string) JoinSeatAnswer {
	if !joinSeatStep(step) {
		return JoinSeatAnswer{Fault: "a step name is letters, digits, _ and - (got '" + step + "')"}
	}
	if sprint < 0 {
		return JoinSeatAnswer{Fault: "a sprint is a number (got '" + strconv.Itoa(sprint) + "')"}
	}
	state := stateDir
	switch {
	case state == "":
		state = record.OutputDir(w)
	case state[0] != '/':
		state = w.Root + "/" + state
	}
	num := strconv.Itoa(sprint)
	state = strings.TrimSuffix(state, "/")
	seatDir := state + "/" + joinSeatParty + "/s" + num
	names, fault := joinSeatNames(w, seatDir)
	if fault != "" {
		return JoinSeatAnswer{Fault: fault}
	}
	seats := joinSeatFiles(joinSeatShown(names), []string{step + "-x-1.md"})
	if len(seats) == 0 {
		return JoinSeatAnswer{Skips: []string{joinSeatSkipNone(step, seatDir)}}
	}
	skips, refusals, fault := joinSeatRowCheck(w, seatDir, state, num, seats)
	if fault != "" {
		return JoinSeatAnswer{Fault: fault}
	}
	a := JoinSeatAnswer{Refusals: refusals, Skips: skips}
	if len(skips) == 0 && len(refusals) == 0 {
		a.Line = "SEAT-ROUND: " + step + " " + strconv.Itoa(len(seats)) + " seat(s) joined to rows"
	}
	return a
}

// joinSeatCheck judges the seats the records' `source:` lines cite: every sharded seat file of a cited step has
// its spawn row, then every cited seat file of a step in the marker era ends in the marker. seatDir is
// `<state>/party-mode/s<N>`. inPart: the records are one part, which owns none of this, so a refusal comes back
// as a warning and a skip line opens with `NOTE: `.
func joinSeatCheck(w base.World, seatDir string, records []joinFile, inPart bool) joinSeatReport {
	cited := joinSeatCited(records)
	if len(cited) == 0 {
		return joinSeatReport{}
	}
	state, sprint, ok := joinSeatPlace(seatDir)
	if !ok {
		return joinSeatReport{Fault: seatDir + " is not a sprint's " + joinSeatParty + " directory"}
	}
	names, fault := joinSeatNames(w, seatDir)
	if fault != "" {
		return joinSeatReport{Fault: fault}
	}
	skips, refusals, fault := joinSeatRowCheck(w, seatDir, state, sprint, joinSeatFiles(joinSeatShown(names), cited))
	if fault != "" {
		return joinSeatReport{Fault: fault}
	}
	var marks []joinSeatMark
	for _, n := range names {
		data, err := w.FS.ReadFile(seatDir + "/" + n)
		if err != nil {
			return joinSeatReport{Fault: joinSeatUnread("seat file "+seatDir+"/"+n, err)}
		}
		step, marked := JoinSeatMarked(data)
		marks = append(marks, joinSeatMark{Name: n, Step: step, Marked: marked})
	}
	refusals = append(refusals, joinSeatUnfinished(cited, marks)...)
	if !inPart {
		return joinSeatReport{Refusals: refusals, Skips: skips}
	}
	var r joinSeatReport
	for _, s := range skips {
		r.Skips = append(r.Skips, "NOTE: "+s)
	}
	for _, s := range refusals {
		r.Warnings = append(r.Warnings, joinSeatWarn+s)
	}
	return r
}

// joinSeatRowCheck joins the seat files to the spawn ledger's rows, under a rulebook that says a row is owed.
// A round every seat of which was added before that rulebook was installed is skipped by name, and so is one that
// cannot be dated.
func joinSeatRowCheck(w base.World, seatDir, state, sprint string, seats []joinSeatFile) (skips, refusals []string, fault string) {
	rulebook := w.Root + "/" + joinSeatRulebook
	text, there, err := joinSeatRead(w, rulebook)
	if err != nil {
		return nil, nil, joinSeatUnread("rulebook "+rulebook, err)
	}
	if !there || !bytes.Contains(text, []byte(joinSeatRowToken)) {
		return []string{joinSeatSkipRulebook(rulebook)}, nil, ""
	}
	if len(seats) == 0 {
		return nil, nil, ""
	}
	w, since, fault := joinSeatSince(w, joinSeatRowToken)
	if fault != "" {
		return nil, nil, fault
	}
	if !since.History || !since.Dated {
		return []string{joinSeatSkipInstall(w.Root, since.Shallow)}, nil, ""
	}
	installSHA, install := since.SHA, since.At
	ledger := state + "/spawn-ledger" + ".jsonl"
	data, there, err := joinSeatRead(w, ledger)
	if err != nil {
		return nil, nil, joinSeatUnread("spawn ledger "+ledger, err)
	}
	spawned, damaged := record.SpawnParse(data)
	if damaged > 0 {
		return nil, nil, "the spawn ledger " + ledger + " holds " + strconv.Itoa(damaged) + " line(s) that are not a JSON object"
	}
	rounds, found := joinSeatScan(seats, joinSeatRows(spawned, sprint), install)
	skipped := map[string]bool{}
	for _, r := range rounds {
		if r.Dated && r.At >= install {
			continue
		}
		era, fault := joinSeatRoundEra(w, seatDir, r.Files, installSHA, install, "--diff-filter=A")
		if fault != "" {
			return nil, nil, fault
		}
		switch era {
		case joinSeatLegacy:
			skips = append(skips, joinSeatSkipLegacy(r.Step))
		case joinSeatUndatable:
			skips = append(skips, joinSeatSkipUndatable(r.Step, len(r.Files)))
		default:
			continue
		}
		skipped[r.Step] = true
	}
	if !there {
		if len(skipped) < len(rounds) {
			refusals = []string{joinSeatRefuseNoLedger(ledger)}
		}
		return skips, refusals, ""
	}
	return skips, joinSeatRefusals(found, skipped, ledger, sprint), ""
}

// joinSeatRoundEra dates a round by its seat files: git's word on whether they stand as committed, and the
// commits that added them, or with no filter in only every commit that changed them.
func joinSeatRoundEra(w base.World, seatDir string, files []string, installSHA string, install int64, only ...string) (joinSeatEra, string) {
	var paths []string
	for _, f := range files {
		paths = append(paths, seatDir+"/"+f)
	}
	if len(paths) == 0 {
		return joinSeatUndatable, "" // with no path git would answer for the whole tree
	}
	status, fault := joinGitAsk(w, append([]string{"--literal-pathspecs", "status", "--porcelain", "--"}, paths...)...)
	if fault != "" {
		if out, why := joinSeatOutside(w, seatDir); out || why != "" {
			fault = why
		}
		return joinSeatUndatable, fault
	}
	ask := append([]string{"--literal-pathspecs", "log"}, only...)
	log, fault := joinGitAsk(w, append(append(ask, "--format=@%ct %H", "--name-only", "--"), paths...)...)
	if fault != "" {
		return joinSeatUndatable, fault
	}
	return joinSeatDate(len(files), status == "", log, installSHA, install), ""
}

// joinSeatOutside: neither the seat directory nor any directory on the way to it lies in the repository of the
// project root, so git holds none of its files. A way that enters the repository and leaves it by a link is not
// outside: git can be asked through it. The stored names are compared: paths equal as asked for are equal by them.
func joinSeatOutside(w base.World, seatDir string) (out bool, fault string) {
	said, fault := joinGitAsk(w, "rev-parse", "--show-toplevel")
	if fault != "" {
		return false, fault
	}
	top, err := base.PhysicalPath(w.FS, w.Cwd, joinTrimEnd(said))
	if err != nil {
		return false, "the top git names for " + w.Root + " cannot be resolved: " + err.Error()
	}
	way := []string{seatDir}
	for p := joinPartNamed(w.Cwd, seatDir); p != ""; p = p[:joinLastIndex(p, "/")] {
		way = append(way, p)
	}
	for _, p := range way {
		at, err := base.PhysicalPath(w.FS, w.Cwd, p)
		if err != nil {
			return false, "the seat directory " + seatDir + " cannot be resolved: " + err.Error()
		}
		if joinHasPrefix(joinDropSlash(at)+"/", joinDropSlash(top)+"/") {
			return false, ""
		}
	}
	return true, ""
}

// joinSeatRead reads a plain file; there is false when none stands at the path.
func joinSeatRead(w base.World, path string) (data []byte, there bool, err error) {
	st, there, err := record.JoinStat(w, path)
	if err != nil || !there || !st.IsRegular {
		return nil, false, err
	}
	data, err = w.FS.ReadFile(path)
	return data, true, err
}

// joinSeatNames is the plain `.md` files of the seat directory, sorted; none for a directory that is not there.
func joinSeatNames(w base.World, seatDir string) (names []string, fault string) {
	st, there, err := record.JoinStat(w, seatDir)
	if err != nil {
		return nil, joinSeatUnread("seat directory "+seatDir, err)
	}
	if !there || !st.IsDir {
		return nil, ""
	}
	all, err := w.FS.ReadDir(seatDir)
	if err != nil {
		return nil, joinSeatUnread("seat directory "+seatDir, err)
	}
	for _, n := range all {
		if !strings.HasSuffix(n, ".md") {
			continue
		}
		if joinOdd(n) {
			return nil, "the seat file " + seatDir + "/" + n + " has a name no line can hold"
		}
		st, there, err := record.JoinStat(w, seatDir+"/"+n)
		if err != nil {
			return nil, joinSeatUnread("seat file "+seatDir+"/"+n, err)
		}
		if there && st.IsRegular {
			names = append(names, n)
		}
	}
	return names, ""
}

// joinSeatShown is the names that do not open with a dot.
func joinSeatShown(names []string) []string {
	var out []string
	for _, n := range names {
		if !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	return out
}

func joinSeatUnread(what string, err error) string {
	return "the " + what + " cannot be read: " + err.Error()
}

// joinSeatInstalled is when a sentence was committed to the installed rulebook. History says the project has a
// commit to ask about; Dated that SHA and At name the install, which a shallow clone's boundary commit does not.
type joinSeatInstalled struct {
	History, Dated, Shallow bool
	SHA                     string
	At                      int64
}

// joinSeatSince asks git when token was installed into the rulebook, and returns the World git is asked through.
func joinSeatSince(w base.World, token string) (base.World, joinSeatInstalled, string) {
	var s joinSeatInstalled
	own, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return w, s, err.Error()
	}
	w = own
	has, fault := joinGitHistory(w, w.Root, w.Env("GIT_DIR") != "", func(args ...string) base.Out { return base.Git(w, w.Root, args...) })
	if fault != "" || !has {
		return w, s, fault
	}
	s.History = true
	log, fault := joinGitAsk(w, "log", "-S"+token, "--format=%H %ct", "--", joinSeatRulebook)
	if fault != "" {
		return w, s, fault
	}
	shallow, fault := joinGitAsk(w, "rev-parse", "--is-shallow-repository")
	if fault != "" {
		return w, s, fault
	}
	s.Shallow = strings.TrimRight(shallow, "\n") == "true"
	sha, at, ok := joinSeatInstall(log)
	if ok && !s.Shallow {
		s.Dated, s.SHA, s.At = true, sha, at
	}
	return w, s, ""
}
