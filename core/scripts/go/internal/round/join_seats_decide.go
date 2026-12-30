package round

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// A sharded party round's seats. A seat file is `<step>-<seat>-<ordinal>.md` or `<step>-<seat>-cross[-<n>].md`;
// its record is the row the dispatch guard wrote for the spawn, and it closes with one marker line.

// joinSeatParty is the directory of the party rounds under the state directory.
const joinSeatParty = "party-" + "mode"

// joinSeatRowToken is the rulebook's sentence that says what a sharded seat's record is. A rulebook without it
// has rounds that no row is owed for.
const joinSeatRowToken = "record of a sharded party round's seat is the dispatch guard's spawn-ledger row"

// joinSeatWarn opens a refusal of the whole round when it is told to one part.
const joinSeatWarn = "WARN: the join will refuse: "

// joinSeatText is the text with each line ended at its first NUL byte.
func joinSeatText(data []byte) []byte {
	if bytes.IndexByte(data, 0) < 0 {
		return data
	}
	lines := bytes.Split(data, []byte("\n"))
	for i, l := range lines {
		if n := bytes.IndexByte(l, 0); n >= 0 {
			lines[i] = l[:n]
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

// JoinSeatMarked says whether a seat file's bytes end in the marker: the last line that is not blank opens with
// it, holds no carriage return and stands outside an open fence. step is the marker's first word, "" when it has
// none.
func JoinSeatMarked(data []byte) (step string, ok bool) {
	line, ok := record.MergeMarkerLast(joinSeatText(data))
	if !ok {
		return "", false
	}
	m, _ := record.MergeMarkerParse(line)
	return m.Step, true
}

// JoinSeatTail is what a dispatch's mark file names, as `s<N>/<base name>`: the part after `party-mode/` when the
// path ends in `party-mode/s<N>/<base name>`, with one pair of surrounding quotes dropped. "" names no seat file.
func JoinSeatTail(markFile string) string {
	m := markFile
	if n := len(m); n > 1 && m[0] == m[n-1] && (m[0] == '"' || m[0] == '\'') {
		m = m[1 : n-1]
	}
	base := joinBase(m)
	dir, ok := strings.CutSuffix(m[:len(m)-len(base)], "/")
	if !ok || base == "" {
		return ""
	}
	num, ok := strings.CutPrefix(joinBase(dir), "s")
	if !ok || !joinSeatDigits(num) {
		return ""
	}
	if party := joinSeatParty + "/s" + num; dir != party && !strings.HasSuffix(dir, "/"+party) {
		return ""
	}
	return "s" + num + "/" + base
}

// JoinSeatParse reads a sharded seat's file name, with or without its `.md`. ordinal is "cross" for a cross seat,
// numbered or not, and otherwise the number without leading zeros; seat is the last hyphen segment before it and
// step everything before that. ok is false for a name that is no sharded seat's.
func JoinSeatParse(base string) (step, seat, ordinal string, ok bool) {
	s := strings.TrimSuffix(base, ".md")
	i := strings.LastIndexByte(s, '-')
	if i < 0 {
		return "", "", "", false
	}
	head, last := s[:i], s[i+1:]
	switch {
	case last == "cross":
		s, ordinal = head, "cross"
	case !joinSeatDigits(last):
		return "", "", "", false
	case strings.HasSuffix(head, "-cross"):
		s, ordinal = strings.TrimSuffix(head, "-cross"), "cross"
	default:
		s, ordinal = head, joinSeatNumber(last)
	}
	i = strings.LastIndexByte(s, '-')
	if i < 1 || i == len(s)-1 {
		return "", "", "", false
	}
	return s[:i], s[i+1:], ordinal, true
}

// joinSeatDigits: one or more digits and nothing else.
func joinSeatDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return s != ""
}

// joinSeatNumber is a run of digits without its leading zeros.
func joinSeatNumber(s string) string {
	for len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

// joinSeatNumberLess orders two numbers joinSeatNumber gave.
func joinSeatNumberLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// joinSeatFence follows code fences. A fence opens on three or more backticks with no backtick after them, or on
// three or more tildes; it closes on at least as many of the same with nothing but blanks and carriage returns
// after them.
type joinSeatFence struct {
	char byte // 0: none is open
	size int
}

// Skip says whether the line belongs to a fence, its opening and closing lines included.
func (f *joinSeatFence) Skip(line string) bool {
	body := strings.TrimLeft(line, base.Blanks)
	n := 0
	for n < len(body) && body[n] == body[0] {
		n++
	}
	if n < 3 || body[0] != '`' && body[0] != '~' {
		return f.char != 0
	}
	after := body[n:]
	switch {
	case f.char == 0:
		if body[0] == '`' && strings.IndexByte(after, '`') >= 0 {
			return false
		}
		f.char, f.size = body[0], n
	case body[0] == f.char && n >= f.size && joinStrip(after, " \t\r") == "":
		f.char, f.size = 0, 0
	}
	return true
}

var (
	joinSeatSource = regexp.MustCompile("^[ \t\n\v\f\r-]*[*_`]*source[*_`]*:")
	joinSeatCite   = regexp.MustCompile(`[A-Za-z0-9_./-]+\.md#`)
	joinSeatShard  = regexp.MustCompile(`^([0-9]+|cross)/([0-9]+)$`)
	joinSeatStamp  = regexp.MustCompile(`^([0-9]{4})-([0-9]{1,2})-([0-9]{1,2})T([0-9]{1,2}):([0-9]{1,2}):([0-9]{1,2})Z([ \t\n\v\f\r]|$)`)
	joinSeatHex    = regexp.MustCompile(`^[0-9a-f]+$`)
)

// joinSeatCited is the base name of every seat file a `source:` line of the records cites, sorted, each once.
// Fenced lines are not read; a fence left open ends with its record.
func joinSeatCited(records []joinFile) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range records {
		var fence joinSeatFence
		for _, l := range joinLines(joinSeatText(r.Data)) {
			if fence.Skip(l) || !joinSeatSource.MatchString(l) {
				continue
			}
			for _, t := range joinSeatCite.FindAllString(joinAfterColon(l), -1) {
				if b := joinBase(strings.TrimSuffix(t, "#")); !seen[b] {
					seen[b] = true
					out = append(out, b)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// joinSeatFile is one sharded seat file.
type joinSeatFile struct{ Name, Step, Seat, Ord string }

// joinSeatFiles is the sharded seat files, among the names given, of the steps the cited names belong to. A name
// ends at its first tab or line end.
func joinSeatFiles(names, cited []string) []joinSeatFile {
	steps := map[string]bool{}
	for _, c := range cited {
		if step, _, _, ok := JoinSeatParse(c); ok {
			steps[step] = true
		}
	}
	var out []joinSeatFile
	for _, n := range names {
		if i := strings.IndexAny(n, "\t\n"); i >= 0 {
			n = n[:i]
		}
		if step, seat, ord, ok := JoinSeatParse(n); ok && steps[step] {
			out = append(out, joinSeatFile{Name: n, Step: step, Seat: seat, Ord: ord})
		}
	}
	return out
}

// joinSeatRow is one spawn row as the join of rows and seats reads it.
type joinSeatRow struct {
	File  string // the seat file its mark file names; "" for a row that names none
	Role  string
	Ord   string // of a row that names no file: the shard's ordinal, or "cross"
	K     string // of a row that names no file: the shard count
	Bound bool   // the role's contract was cited
	Dated bool   // At could be read
	At    int64
}

// joinSeatEscape writes a value on one line: a tab, line end, carriage return, backslash or NUL becomes two
// characters, so a value that holds one equals no seat's name.
var joinSeatEscape = strings.NewReplacer("\t", `\t`, "\n", `\n`, "\r", `\r`, `\`, `\\`, "\x00", `\0`)

// joinSeatRole is a row's role as text. A role that is not text is its value as the row writes it, and a row
// with no role has the role `null`: such a row is matched against the seats like any other, so the rounds it
// dates are judged.
func joinSeatRole(r record.SpawnRow) string {
	raw := base.TrimBlank(string(r.Fields["role"]))
	switch {
	case raw == "":
		return "null"
	case raw[0] == '"':
		return r.Role
	}
	return raw
}

// joinSeatRows is the spawn rows that speak of a sprint's seats: every row whose mark file names a seat file of
// the sprint, and, of the rows whose mark file names no seat file, those of the sprint that are role-bound and
// carry a shard `<ordinal>/<K>` or `cross/<K>`.
func joinSeatRows(rows []record.SpawnRow, sprint string) []joinSeatRow {
	want, _ := strconv.ParseFloat(sprint, 64)
	var out []joinSeatRow
	for _, r := range rows {
		row := joinSeatRow{Role: joinSeatEscape.Replace(joinSeatRole(r)), Bound: r.RoleContractCited}
		row.At, row.Dated = joinSeatEpoch(r.TS)
		if tail := JoinSeatTail(joinSeatEscape.Replace(r.MarkFile)); tail != "" {
			num, file, _ := strings.Cut(tail[1:], "/")
			if num == sprint {
				row.File = file
				out = append(out, row)
			}
			continue
		}
		got, err := strconv.ParseFloat(string(r.Fields["sprint"]), 64)
		first, _, _ := strings.Cut(r.Shard, " ")
		m := joinSeatShard.FindStringSubmatch(first)
		if err != nil || got != want || !row.Bound || m == nil {
			continue
		}
		row.Ord, row.K = m[1], joinSeatNumber(m[2])
		if row.Ord != "cross" {
			row.Ord = joinSeatNumber(row.Ord)
		}
		out = append(out, row)
	}
	return out
}

// joinSeatEpoch reads a row's UTC stamp as seconds.
func joinSeatEpoch(ts string) (int64, bool) {
	m := joinSeatStamp.FindStringSubmatch(ts)
	if m == nil {
		return 0, false
	}
	var v [6]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	if v[1] < 1 || v[1] > 12 || v[2] > 31 || v[3] > 23 || v[4] > 59 || v[5] > 60 {
		return 0, false
	}
	return time.Date(v[0], time.Month(v[1]), v[2], v[3], v[4], v[5], 0, time.UTC).Unix(), true
}

// joinSeatSpan is one round: a cited step with sharded seat files.
type joinSeatSpan struct {
	Step  string
	Dated bool // some row its seats match has a stamp that could be read
	At    int64
	Files []string
}

// joinSeatFinding is one refusal of the scan: a round whose rows name no common shard count (Ks holds every count
// they name), or a seat file with no row (K is "K" where the round's rows give no one count, and Split says they
// disagree).
type joinSeatFinding struct {
	Step               string
	Ks                 []string
	File, Seat, Ord, K string
	Split              bool
}

// joinSeatScan joins the seat files to the rows. install is when the rulebook's sentence was installed.
//
// A seat file some row names is judged by those rows alone: one of them must be role-bound, carry the seat's role
// and be stamped at or after the install. Any other seat file consumes one row of its role, ordinal and shard
// count, stamped at or after the install. The count is the rows': the smallest that every seat file with a row
// has a row at. A round is dated by the latest row any of its seats matches, whatever the row's count and era.
// A row whose stamp cannot be read names a count, covers no seat and dates nothing.
func joinSeatScan(seats []joinSeatFile, rows []joinSeatRow, install int64) (rounds []joinSeatSpan, found []joinSeatFinding) {
	type key struct{ role, ord string }
	type slot struct {
		key
		k string
	}
	type date struct {
		at int64
		ok bool
	}
	latest := func(d date, r joinSeatRow) date {
		if r.Dated && (!d.ok || r.At > d.at) {
			return date{r.At, true}
		}
		return d
	}
	var (
		dates     = map[key]date{}
		counts    = map[key]map[string]bool{}
		left      = map[slot]int{}
		named     = map[string]bool{}
		nameDates = map[string]date{}
		covered   = map[string]bool{}
	)
	for _, r := range rows {
		since := r.Dated && r.At >= install
		if r.File != "" {
			named[r.File] = true
			nameDates[r.File] = latest(nameDates[r.File], r)
			if _, seat, _, ok := JoinSeatParse(r.File); ok && r.Bound && since && seat == r.Role {
				covered[r.File] = true
			}
			continue
		}
		k := key{r.Role, r.Ord}
		dates[k] = latest(dates[k], r)
		if since {
			left[slot{k, r.K}]++
		}
		if since || !r.Dated {
			if counts[k] == nil {
				counts[k] = map[string]bool{}
			}
			counts[k][r.K] = true
		}
	}

	type state struct {
		at          int // its place in rounds
		all, common map[string]bool
	}
	states := map[string]*state{}
	for _, s := range seats {
		st := states[s.Step]
		if st == nil {
			st = &state{at: len(rounds), all: map[string]bool{}}
			states[s.Step] = st
			rounds = append(rounds, joinSeatSpan{Step: s.Step})
		}
		round, k := &rounds[st.at], key{s.Seat, s.Ord}
		round.Files = append(round.Files, s.Name)
		d := dates[k]
		if named[s.Name] {
			d = nameDates[s.Name]
		} else if have := counts[k]; len(have) > 0 {
			next := map[string]bool{}
			for c := range have {
				st.all[c] = true
				if st.common == nil || st.common[c] {
					next[c] = true
				}
			}
			st.common = next
		}
		if d.ok && (!round.Dated || d.at > round.At) {
			round.Dated, round.At = true, d.at
		}
	}

	told := map[string]bool{}
	for _, s := range seats {
		st := states[s.Step]
		count := "K"
		if common := joinSeatSorted(st.common); len(common) > 0 {
			count = common[0]
		}
		split := len(st.all) > 0 && len(st.common) == 0
		if split && !told[s.Step] {
			told[s.Step] = true
			found = append(found, joinSeatFinding{Step: s.Step, Ks: joinSeatSorted(st.all)})
		}
		miss := joinSeatFinding{Step: s.Step, File: s.Name, Seat: s.Seat, Ord: s.Ord, K: count, Split: split}
		if named[s.Name] {
			if !covered[s.Name] {
				found = append(found, miss)
			}
			continue
		}
		if split {
			continue
		}
		at := slot{key{s.Seat, s.Ord}, count}
		if left[at] > 0 {
			left[at]--
			continue
		}
		found = append(found, miss)
	}
	return rounds, found
}

// joinSeatSorted is a set of shard counts, smallest first.
func joinSeatSorted(set map[string]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return joinSeatNumberLess(out[i], out[j]) })
	return out
}

// joinSeatInstall reads the commits that touched the rulebook's sentence, newest first, one `<sha> <epoch>` a
// line: the oldest is the install.
func joinSeatInstall(log string) (sha string, at int64, ok bool) {
	lines := joinLines([]byte(log))
	if len(lines) == 0 {
		return "", 0, false
	}
	sha, when, _ := strings.Cut(lines[len(lines)-1], " ")
	if !joinSeatHex.MatchString(sha) || !joinSeatDigits(when) {
		return "", 0, false
	}
	at, err := strconv.ParseInt(when, 10, 64)
	return sha, at, err == nil
}

// joinSeatEra is when a round no row dates at or after the install was run.
type joinSeatEra int

const (
	joinSeatUndatable joinSeatEra = iota // a seat file was never committed, or is not as committed
	joinSeatLegacy                       // every seat file was added before the install, or by its own commit
	joinSeatJudged                       // some seat file was added at or after it
)

// joinSeatDate dates a round by its n seat files. clean: the working tree holds them as committed. log is the
// commits that added one, newest first, each `@<epoch> <sha>` and then the names; a file's newest add dates it.
func joinSeatDate(n int, clean bool, log, installSHA string, install int64) joinSeatEra {
	seen := map[string]bool{}
	late := false
	var at int64
	sha := ""
	for _, l := range joinLines([]byte(log)) {
		if head, ok := strings.CutPrefix(l, "@"); ok {
			when, id, _ := strings.Cut(head, " ")
			var err error
			if at, err = strconv.ParseInt(when, 10, 64); err != nil {
				at = install // a time that cannot be read excuses no round
			}
			sha = id
			continue
		}
		if b := joinBase(l); !joinAllBlank(l) && !seen[b] {
			seen[b] = true
			late = late || sha != installSHA && at >= install
		}
	}
	switch {
	case n == 0 || !clean || len(seen) < n:
		return joinSeatUndatable
	case late:
		return joinSeatJudged
	}
	return joinSeatLegacy
}

// joinSeatMark is one file of the seat directory and what its last line says.
type joinSeatMark struct {
	Name   string
	Step   string
	Marked bool
}

// joinSeatUnfinished is one refusal for each cited seat file that is there and does not end in the marker, while
// its step is in the marker era: some file of the directory ends in a marker that names the step.
func joinSeatUnfinished(cited []string, files []joinSeatMark) []string {
	var steps []string
	at := map[string]joinSeatMark{}
	for _, f := range files {
		at[f.Name] = f
		if f.Marked && f.Step != "" && !strings.HasPrefix(f.Name, ".") {
			steps = append(steps, f.Step)
		}
	}
	var out []string
	for _, c := range cited {
		f, ok := at[c]
		if !ok || f.Marked {
			continue
		}
		for _, step := range steps {
			if !strings.HasPrefix(c, step+"-") {
				continue
			}
			var done []string
			for _, o := range files {
				if o.Marked && len(o.Name) >= len(step)+len("-.md") && strings.HasPrefix(o.Name, step+"-") {
					done = append(done, o.Name)
				}
			}
			out = append(out, "seat file "+c+" does not end in its 'seat-complete:' line while its step '"+step+
				"' is in the marker era ("+strings.Join(done, " ")+
				"); that seat had not finished, and a repair applying it applies unfinished findings")
			break
		}
	}
	return out
}

// The lines a check that judges no round, or skips one, answers with.

func joinSeatSkipRulebook(path string) string {
	return "SEAT-ROWS: SKIP -- the installed " + path + " does not carry the sharded seat-record sentence, so sharded party seats are not joined to spawn-ledger rows under this rulebook"
}

func joinSeatSkipInstall(root string, shallow bool) string {
	why := "no commit of " + root + " introduces the seat-record sentence into the tracked installed rulebook"
	if shallow {
		why = root + " is a shallow clone, whose boundary commit git log -S reads as the install"
	}
	return "SEAT-ROWS: SKIP install-date-unreadable -- " + why + ", so no round can be told from a legacy one"
}

func joinSeatSkipLegacy(step string) string { return "SEAT-ROWS: SKIP legacy-round " + step }

func joinSeatSkipUndatable(step string, seats int) string {
	return "SEAT-ROWS: SKIP round-undatable " + step + " " + strconv.Itoa(seats) + " seats -- no spawn-ledger row at or after the install and a seat file never committed or not clean in the working tree, so the round cannot be dated"
}

func joinSeatSkipNone(step, seatDir string) string {
	return "SEAT-ROWS: SKIP no-sharded-seats " + step + " -- " + seatDir + " holds no sharded seat file of that step (an unsharded round has no per-seat spawn row)"
}

func joinSeatRefuseNoLedger(ledger string) string {
	return "the cited steps' sharded seat files have no spawn ledger to be joined to (" + ledger + " is absent); a sharded party seat's record is its role-bound spawn-ledger row"
}

// joinSeatRefusals is the text of each finding of a round that is judged. A seat file a row names and none covers
// is refused whatever its round's date when the round's rows disagree on the shard count.
func joinSeatRefusals(found []joinSeatFinding, skipped map[string]bool, ledger, sprint string) []string {
	var out []string
	for _, f := range found {
		switch {
		case skipped[f.Step] && !(f.Split && f.File != ""):
		case f.File == "":
			out = append(out, "the sharded party round "+f.Step+"'s spawn-ledger rows disagree on K: its seat files match role-bound rows (sprint "+sprint+") at shard counts "+strings.Join(f.Ks, " ")+" with no single K every row-bearing seat shares, so no seat of the round can be joined to its row. Re-dispatch the round as role-bound Agent spawns under one K")
		default:
			shard := f.Ord + "/" + f.K
			out = append(out, "seat file "+f.File+" is a sharded party seat ("+f.Seat+", shard "+shard+") with no role-bound row in "+ledger+" (sprint "+sprint+", role "+f.Seat+", role_contract_cited true, shard "+shard+"); a seat spawned outside the dispatch guard or written by hand has no record, and Check 17 runs no arm on a seat file. Re-dispatch that seat as a role-bound Agent spawn")
		}
	}
	return out
}

// joinSeatStep: a step's name is letters, digits, _ and -.
func joinSeatStep(step string) bool {
	for i := 0; i < len(step); i++ {
		if c := step[i]; !base.IsAlnumC(c) && c != '_' && c != '-' {
			return false
		}
	}
	return step != ""
}

// joinSeatPlace splits a seat directory `<state>/party-mode/s<N>` into its state directory and sprint.
func joinSeatPlace(seatDir string) (state, sprint string, ok bool) {
	name := joinBase(seatDir)
	sprint, ok = strings.CutPrefix(name, "s")
	if !ok || !joinSeatDigits(sprint) {
		return "", "", false
	}
	state, ok = strings.CutSuffix(seatDir, "/"+joinSeatParty+"/"+name)
	return state, sprint, ok
}
