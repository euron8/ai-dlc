package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// artifactBudgetSlack is how many seconds ahead of the clock a stamp may stand: a lead rounding up, and two
// machines whose clocks differ.
const artifactBudgetSlack = 600

// artifactBudgetFragment is the length of the shortest full stamp. A shorter piece of a line says nothing
// about which line it came from.
const artifactBudgetFragment = 17

const (
	artifactBudgetDay  = 86400
	artifactBudgetHalf = 43200
)

// artifactBudgetEpoch is a date and a time of day, each number as written, in seconds since 1970. A number out
// of its range counts on, as the day after the last one does.
func artifactBudgetEpoch(y, mo, d, h, mi, s int64) int64 {
	yy, mm := y, mo-3
	if mo <= 2 {
		yy, mm = y-1, mo+9
	}
	return (365*yy+yy/4-yy/100+yy/400+(153*mm+2)/5+d-1-719468)*artifactBudgetDay + h*3600 + mi*60 + s
}

func artifactBudgetInt(s string) int64 {
	n := int64(0)
	for i := 0; i < len(s); i++ {
		n = n*10 + int64(s[i]-'0')
	}
	return n
}

// artifactBudgetStampAt is a full stamp's time. The seconds are 0 where the stamp has none.
func artifactBudgetStampAt(t string) int64 {
	s := int64(0)
	if t[16] == ':' {
		s = artifactBudgetInt(t[17:19])
	}
	return artifactBudgetEpoch(artifactBudgetInt(t[0:4]), artifactBudgetInt(t[5:7]), artifactBudgetInt(t[8:10]),
		artifactBudgetInt(t[11:13]), artifactBudgetInt(t[14:16]), s)
}

const artifactBudgetStampForm = `[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2})?Z`

var (
	artifactBudgetStampRE = regexp.MustCompile(artifactBudgetStampForm)
	artifactBudgetLeadRE  = regexp.MustCompile(`^` + artifactBudgetStampForm)
	// Longest match: "**2030-..." opens with bold, not with a star bullet and a stray star.
	artifactBudgetMarkRE = func() *regexp.Regexp {
		re := regexp.MustCompile(`^[\t-\r ]*([-*+]|[0-9]+\.)?[\t-\r ]*(\*\*)?`)
		re.Longest()
		return re
	}()
	artifactBudgetTriedRE = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:`)
	artifactBudgetAboutRE = regexp.MustCompile(`~[0-9]{2}:[0-9]{2}(:[0-9]{2})?Z`)
	artifactBudgetOwnRE   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[T ]$`)
	artifactBudgetDateRE  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	artifactBudgetFlatRE  = regexp.MustCompile(`^[0-9]{8}T$`)
	artifactBudgetGoalRE  = regexp.MustCompile(`^(to|until|till|by|before|eta|due|closes|ceiling|deadline|window|expected|planned)$`)
)

// artifactBudgetWideDash says whether s opens with an en dash or an arrow.
func artifactBudgetWideDash(s string) bool {
	return strings.HasPrefix(s, "\u2013") || strings.HasPrefix(s, "\u2192")
}

// artifactBudgetRange says whether what follows a stamp makes it the start of a range: a dash, a digit, an en
// dash or an arrow at once, or after one space a dash, an en dash, an arrow or `to` with a digit behind it.
// Without that digit the text is a description of the one stamp.
func artifactBudgetRange(after string) bool {
	if after != "" && (after[0] == '-' || base.IsDigitC(after[0])) || artifactBudgetWideDash(after) {
		return true
	}
	rest, ok := strings.CutPrefix(after, " ")
	if !ok {
		return false
	}
	for _, sep := range []string{"-", "\u2013", "\u2192", "to"} {
		if tail, ok := strings.CutPrefix(rest, sep); ok {
			tail = strings.TrimPrefix(tail, " ")
			return tail != "" && base.IsDigitC(tail[0])
		}
	}
	return false
}

// artifactBudgetAhead lists the single stamps of a text that stand more than the slack ahead of now, each with
// its whole minutes ahead. A range, and a stamp behind a tilde, a dash, an en dash or an arrow, is not one.
func artifactBudgetAhead(text string, now int64) (stamps []string, minutes []int64) {
	for _, m := range artifactBudgetStampRE.FindAllStringIndex(text, -1) {
		before := text[:m[0]]
		if strings.HasSuffix(before, "-") || strings.HasSuffix(before, "~") ||
			strings.HasSuffix(before, "\u2013") || strings.HasSuffix(before, "\u2192") || artifactBudgetRange(text[m[1]:]) {
			continue
		}
		t := text[m[0]:m[1]]
		if ahead := artifactBudgetStampAt(t) - now; ahead > artifactBudgetSlack {
			stamps, minutes = append(stamps, t), append(minutes, ahead/60)
		}
	}
	return stamps, minutes
}

// artifactBudgetFuture lists the stamps later than the clock: of an activity line, the one it leads with, or
// every one when it leads with none; of an In-Flight row, those of the column its header calls dispatched-at.
// keep says which lines are judged, by index; nil judges all.
func artifactBudgetFuture(d record.SnapshotDoc, rel string, now int64, keep map[int]bool) []string {
	var out []string
	heads := artifactBudgetHeads(d)
	activity, inflight, col, width := false, false, -1, 0
	for i, l := range d.Lines {
		if name, ok := heads[i]; ok {
			activity = strings.HasPrefix(name, record.SnapshotSectionActivity)
			inflight, col, width = artifactBudgetIsInflight(name), -1, 0
			continue
		}
		text, where := l, record.SnapshotSectionActivity
		switch {
		case activity:
			lead := l[len(artifactBudgetMarkRE.FindString(l)):]
			if t := artifactBudgetLeadRE.FindString(lead); t != "" {
				text = lead[:min(len(lead), len(t)+8)] // enough to see a range's end
			}
		case inflight && strings.Contains(l, "|"):
			cells, piped := artifactBudgetSpaceBytes.cells(l)
			if at := artifactBudgetColumn(cells, "dispatched-at"); at >= 0 {
				col, width = at, len(cells)
				continue
			}
			if col < 0 || col >= len(cells) || !piped && len(cells) != width {
				continue
			}
			text, where = cells[col], record.SnapshotSectionInflight+" dispatched-at"
		default:
			continue
		}
		if keep != nil && !keep[i] {
			continue
		}
		stamps, minutes := artifactBudgetAhead(text, now)
		for k, t := range stamps {
			out = append(out, fmt.Sprintf("FUTURE  %s line %d: %s is %d min ahead of now (%s)", rel, i+1, t, minutes[k], where))
		}
	}
	return out
}

// artifactBudgetColumn is the index of the first cell that reads as name, or -1.
func artifactBudgetColumn(cells []string, name string) int {
	for i, c := range cells {
		if artifactBudgetSpaceBytes.text(c) == name {
			return i
		}
	}
	return -1
}

// artifactBudgetMalformed lists the stamps of the kept lines that were begun and not written out: a date and an
// hour with something else than two digits for the minutes. One behind a tilde says itself it is not exact.
func artifactBudgetMalformed(d record.SnapshotDoc, rel string, keep map[int]bool) []string {
	var out []string
	for i, l := range d.Lines {
		if !keep[i] {
			continue
		}
		for _, m := range artifactBudgetTriedRE.FindAllStringIndex(l, -1) {
			rest := l[m[1]:]
			if len(rest) >= 2 && base.IsDigitC(rest[0]) && base.IsDigitC(rest[1]) || strings.HasSuffix(l[:m[0]], "~") {
				continue
			}
			out = append(out, fmt.Sprintf("MALFORMED  %s line %d: %s is not a stamp", rel, i+1, artifactBudgetCut(l[m[0]:], 17)))
		}
	}
	return out
}

// artifactBudgetEstimated lists, as warnings, the bare `~HH:MMZ` of the kept lines that stand more than the
// slack ahead of the clock. One that a word or an arrow makes a goal or an end is none.
func artifactBudgetEstimated(d record.SnapshotDoc, rel string, now int64, keep map[int]bool) []string {
	var out []string
	for i, l := range d.Lines {
		if !keep[i] || strings.Contains(l, "CLOCK CORRECTION") {
			continue
		}
		for _, m := range artifactBudgetAboutRE.FindAllStringIndex(l, -1) {
			if artifactBudgetRange(l[m[1]:]) || artifactBudgetIsGoal(l[:m[0]]) {
				continue
			}
			t := l[m[0]+1 : m[1]]
			h, mi, s := artifactBudgetInt(t[0:2]), artifactBudgetInt(t[3:5]), int64(0)
			if len(t) > 6 {
				s = artifactBudgetInt(t[6:8])
			}
			date, own := artifactBudgetDateBefore(l[:m[0]])
			at := now - now%artifactBudgetDay + h*3600 + mi*60 + s
			if date != "" {
				at = artifactBudgetEpoch(artifactBudgetInt(date[0:4]), artifactBudgetInt(date[5:7]), artifactBudgetInt(date[8:10]), h, mi, s)
			}
			if at-now > artifactBudgetHalf {
				at -= artifactBudgetDay
			} else if !own && now-at > artifactBudgetHalf {
				at += artifactBudgetDay
			}
			if at-now > artifactBudgetSlack {
				out = append(out, fmt.Sprintf("WARN ESTIMATED %s:%d: ~%s is %ds ahead of date -u; rewrite it from `date -u`, never an estimate", rel, i+1, t, at-now))
			}
		}
	}
	return out
}

// artifactBudgetIsGoal says whether the text before an approximate time makes it a goal or a range's end: an
// arrow, or one of the words, an opening bracket and spaces between them left out.
func artifactBudgetIsGoal(before string) bool {
	s := strings.TrimRight(strings.TrimSuffix(before, "("), " ")
	if strings.HasSuffix(s, "->") || strings.HasSuffix(s, "\u2013") || strings.HasSuffix(s, "\u2192") {
		return true
	}
	k := len(s)
	for k > 0 && (base.IsAlnumC(s[k-1]) || s[k-1] == ':' || s[k-1] == ',') {
		k--
	}
	w := base.LowerASCII(s[k:])
	if w != "" && (w[len(w)-1] == ':' || w[len(w)-1] == ',') {
		w = w[:len(w)-1]
	}
	return artifactBudgetGoalRE.MatchString(w)
}

// artifactBudgetDateBefore is the date an approximate time belongs to: the one joined to it (own), else the
// nearest one before it on the line, else "".
func artifactBudgetDateBefore(before string) (date string, own bool) {
	n := len(before)
	if n >= 11 && artifactBudgetOwnRE.MatchString(before[n-11:]) {
		return before[n-11 : n-1], true
	}
	for i := n - 8; i >= 0; i-- {
		if i+10 <= n && artifactBudgetDateRE.MatchString(before[i:i+10]) {
			return before[i : i+10], false
		}
		if i+9 <= n && artifactBudgetFlatRE.MatchString(before[i:i+9]) {
			return before[i:i+4] + "-" + before[i+4:i+6] + "-" + before[i+6:i+8], false
		}
	}
	return "", false
}

// artifactBudgetDispatchRow is a row in flight.
type artifactBudgetDispatchRow struct {
	Line  int
	Agent string // the first cell
	Word  string // the first word of that cell as it stands, where no other row's cell opens with it and it is safe to type; else ""
	Role  string // the leading word of the role cell, lowered; "" when the table or the cell has none
	Cell  string // the dispatched-at cell
	Stamp string // the first full stamp in it; "" when it holds none
}

var artifactBudgetRoleRE = regexp.MustCompile(`[A-Za-z][A-Za-z-]*`)

// artifactBudgetDispatchRows lists the rows whose status opens with in-flight, under a header that names the columns
// dispatched-at and status. A row whose dispatched-at cell holds no full stamp is listed too, with no Stamp. A row
// that was delivered or stopped decides nothing by its time any more.
func artifactBudgetDispatchRows(d record.SnapshotDoc, keep map[int]bool) []artifactBudgetDispatchRow {
	var out []artifactBudgetDispatchRow
	heads := artifactBudgetHeads(d)
	in, at, role, status := false, -1, -1, -1
	words := map[string]int{}
	for i, l := range d.Lines {
		if name, ok := heads[i]; ok {
			in, at, role, status = artifactBudgetIsInflight(name), -1, -1, -1
			continue
		}
		if !in || !strings.Contains(l, "|") {
			continue
		}
		cells, _ := artifactBudgetSpaceBytes.cells(l)
		word := ""
		if len(cells) > 0 {
			if w := base.FieldsBlank(cells[0]); len(w) > 0 {
				word = w[0]
				words[word]++
			}
		}
		for k, c := range cells {
			cells[k] = artifactBudgetSpaceBytes.text(c)
		}
		if k := artifactBudgetColumn(cells, "dispatched-at"); k >= 0 {
			at, role, status = k, -1, -1
			for j, c := range cells {
				switch c {
				case "role":
					role = j
				case "status", "state":
					status = j
				}
			}
			continue
		}
		if keep != nil && !keep[i] || at < 0 || status < 0 || at >= len(cells) || status >= len(cells) ||
			!strings.HasPrefix(base.LowerASCII(cells[status]), record.SnapshotStatusInFlight) {
			continue
		}
		r := artifactBudgetDispatchRow{Line: i + 1, Agent: cells[0], Word: word, Cell: cells[at], Stamp: artifactBudgetStampRE.FindString(cells[at])}
		if role >= 0 && role < len(cells) {
			r.Role = base.LowerASCII(artifactBudgetRoleRE.FindString(cells[role]))
		}
		out = append(out, r)
	}
	for i, r := range out {
		if words[r.Word] != 1 || !artifactBudgetWordRE.MatchString(r.Word) {
			out[i].Word = ""
		}
	}
	return out
}

// artifactBudgetDispatched is one dispatch of the ledger, its words lowered.
type artifactBudgetDispatched struct {
	At         int64
	Role, Name string
}

// The time of a ledger row, read as widely as the date reader it replaces does: one white space for the first digit
// of the day, day 0 (the day before the first), and anything behind the Z once a white space or a NUL opens it.
var artifactBudgetLedgerRE = regexp.MustCompile(`^([0-9]{4})-([0-9]{1,2})-([\t-\r ][0-9]|[0-9]{1,2})T([0-9]{1,2}):([0-9]{1,2}):([0-9]{1,2})Z(?:[\x00\t-\r ](?s:.*))?$`)

// artifactBudgetLedger is the ledger's dispatches in file order. unread is how many of its lines gave none: a
// line that is no row, a row whose time cannot be read or is none, one whose role or name is no text, or one that
// holds half of a surrogate pair.
func artifactBudgetLedger(data []byte) (rows []artifactBudgetDispatched, unread int) {
	all, unread := record.SpawnParse(data)
	lines := strings.Split(string(data), "\n")
	for _, r := range all {
		m := artifactBudgetLedgerRE.FindStringSubmatch(r.TS)
		if m == nil {
			unread++
			continue
		}
		var n [6]int64
		for i := range n {
			n[i] = artifactBudgetInt(base.TrimSpaceC(m[i+1]))
		}
		if n[1] < 1 || n[1] > 12 || n[2] > 31 || n[3] > 23 || n[4] > 59 || n[5] > 60 || artifactBudgetHalfPair(lines[r.Line-1]) ||
			!artifactBudgetIsText(r, "role") || !artifactBudgetIsText(r, "name") {
			unread++
			continue
		}
		rows = append(rows, artifactBudgetDispatched{At: artifactBudgetEpoch(n[0], n[1], n[2], n[3], n[4], n[5]),
			Role: base.LowerASCII(r.Role), Name: base.LowerASCII(r.Name)})
	}
	return rows, unread
}

var (
	artifactBudgetPairRE = regexp.MustCompile(`\\\\|\\u[dD][89abAB][0-9a-fA-F]{2}\\u[dD][c-fC-F][0-9a-fA-F]{2}`)
	artifactBudgetHalfRE = regexp.MustCompile(`\\u[dD][89abAB][0-9a-fA-F]{2}`)
)

// artifactBudgetHalfPair says whether a line of the ledger, as written, holds the first half of a surrogate pair with
// no second half behind it, in a key or a value, one that a later field of the same name replaces included.
func artifactBudgetHalfPair(line string) bool {
	return artifactBudgetHalfRE.MatchString(artifactBudgetPairRE.ReplaceAllString(line, ""))
}

// artifactBudgetIsText says whether a field of a row is a text or is not set: absent, null or false.
func artifactBudgetIsText(r record.SpawnRow, key string) bool {
	v := base.TrimSpaceC(string(r.Fields[key]))
	return v == "" || v == "null" || v == "false" || v[0] == '"'
}

// artifactBudgetBackdated lists the rows stamped before the dispatch they most plausibly record. The caller hands it no
// row whose cell is its own dispatch's time: that row is not back-dated, whatever stands nearer. A row is held
// against the dispatches of its agent's name, or, when no dispatch has that name, of its role, as the ledger's
// role or name. It is back-dated when the next dispatch after its stamp is nearer than the last one before it.
// tolerance is in seconds, doubled for a stamp without seconds.
func artifactBudgetBackdated(rows []artifactBudgetDispatchRow, ledger []artifactBudgetDispatched, tolerance int64, rel string) []string {
	var out []string
	for _, r := range rows {
		if r.Role == "" || r.Stamp == "" {
			continue
		}
		t, w := artifactBudgetStampAt(r.Stamp), tolerance
		if len(r.Stamp) != len("2030-01-02T03:04:05Z") {
			w *= 2
		}
		agent, named := base.LowerASCII(r.Agent), false
		for _, d := range ledger {
			named = named || d.Name == agent
		}
		var before, after int64
		hasBefore, hasAfter := false, false
		for _, d := range ledger {
			if named && d.Name != agent || !named && d.Role != r.Role && d.Name != r.Role {
				continue
			}
			if d.At <= t+w {
				if !hasBefore || d.At > before {
					before, hasBefore = d.At, true
				}
			} else if !hasAfter || d.At < after {
				after, hasAfter = d.At, true
			}
		}
		if hasAfter && (!hasBefore || after-t < t-before) {
			out = append(out, fmt.Sprintf("BACKDATED  %s line %d: %s dispatched-at %s is %d s before its dispatch in the spawn ledger", rel, r.Line, r.Role, r.Stamp, after-t))
		}
	}
	return out
}

var artifactBudgetIDRE = regexp.MustCompile(`[A-Za-z0-9_@.-]+`)

// artifactBudgetCandidates are the words of an agent cell that may be a dispatch id, each once.
func artifactBudgetCandidates(agent string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range artifactBudgetIDRE.FindAllString(agent, -1) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// What an in-flight row's agent cell came to.
const (
	artifactBudgetHonest      = iota // a record tells one time for the row's dispatch, and the cell is that text
	artifactBudgetIsLate             // the cell is another text than its dispatch's time
	artifactBudgetIsUnsettled        // the dispatch's time is not known, and what would tell it is damaged or unreadable
	artifactBudgetIsDamaged          // the cell is the time that a damaged transcript still holds whole for the dispatch
	artifactBudgetIsSkipped          // nothing there tells the dispatch's time, or it tells more than one
)

// artifactBudgetNothing says, by the resolver's cause word, that nothing it could read tells the time: the agent id
// of another session's teammate, as in the old rows of a lead that resumed, or a cell or a session that names none.
// Any other cause is damage, and so is one not known here.
func artifactBudgetNothing(a round.WaitDispatch) bool {
	switch a.Cause {
	case round.WaitDispatchCauseID, round.WaitDispatchCauseNoRow, round.WaitDispatchCauseManyRows, round.WaitDispatchCauseNoAgent,
		round.WaitDispatchCauseNoToolUse, round.WaitDispatchCauseNoSession, round.WaitDispatchCauseNamed:
		return true
	}
	return false
}

func artifactBudgetAbsent(answers []round.WaitDispatch) bool {
	for _, a := range answers {
		if !artifactBudgetNothing(a) {
			return false
		}
	}
	return true
}

const (
	artifactBudgetUnjudgedKey = "unjudged" // the Values name for how many rows were not judged
	artifactBudgetUnjudgedTag = "UNJUDGED  "
)

// artifactBudgetUnsettled is the line for a row whose dispatch time is not known.
func artifactBudgetUnsettled(r artifactBudgetDispatchRow, rel, why string) string {
	return fmt.Sprintf(artifactBudgetUnjudgedTag+"%s line %d: when the teammate of agent cell %q was dispatched is not known: %s",
		rel, r.Line, artifactBudgetCut(r.Agent, 60), artifactBudgetOneLine(why))
}

// artifactBudgetNewRows parts the skipped rows of a write in those it adds, as their lines, and those that were in
// flight before it with the same agent cell and the same dispatched-at. now are the in-flight rows with the write
// done, had those before it; where now holds more of one kind than had, none of the kind counts as old.
func artifactBudgetNewRows(skipped []artifactBudgetSkipped, now, had []artifactBudgetDispatchRow) (added []string, old []artifactBudgetSkipped) {
	more := map[[2]string]int{}
	for _, r := range now {
		more[[2]string{r.Agent, r.Cell}]++
	}
	for _, r := range had {
		more[[2]string{r.Agent, r.Cell}]--
	}
	for _, s := range skipped {
		if more[[2]string{s.Row.Agent, s.Row.Cell}] > 0 {
			added = append(added, s.Line)
		} else {
			old = append(old, s)
		}
	}
	return added, old
}

// artifactBudgetWhys says why no answer gave a time: each reason once, with the first word it was given for, damage
// first and with what the resolver says to do about it. unread is how many ledger lines gave no dispatch.
func artifactBudgetWhys(answers []round.WaitDispatch, unread int) string {
	const most = 3
	var out []string
	seen := map[string]bool{}
	for _, damage := range []bool{true, false} {
		for _, a := range answers {
			if artifactBudgetNothing(a) == damage || seen[a.Why] {
				continue
			}
			seen[a.Why] = true
			line := strconv.Quote(artifactBudgetCut(a.ID, 60)) + ": " + a.Why
			if (damage || a.Cause == round.WaitDispatchCauseNamed) && a.Remedy != "" {
				line += " (" + strings.TrimSuffix(a.Remedy, ".") + ")"
			}
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, "it holds no word that can be an id")
	}
	if n := len(out) - most; n > 0 {
		out = append(out[:most], fmt.Sprintf("and %d more reason(s)", n))
	}
	if unread > 0 {
		out = append(out, fmt.Sprintf("%d line(s) of the spawn ledger gave no dispatch", unread))
	}
	return strings.Join(out, "; ")
}

// artifactBudgetDamagedTime is the time, and its line, that a damaged transcript of the lead still holds for a row's
// dispatch. ok is false unless every word of the row that something damaged was asked for gives that same one.
func artifactBudgetDamagedTime(answers []round.WaitDispatch) (ts string, line int, ok bool) {
	for _, a := range answers {
		if artifactBudgetNothing(a) {
			continue
		}
		if a.DamagedTS == "" || ok && (a.DamagedTS != ts || a.DamagedLine != line) {
			return "", 0, false
		}
		ts, line, ok = a.DamagedTS, a.DamagedLine, true
	}
	return ts, line, ok
}

var artifactBudgetWordRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_@.-]*$`)

// artifactBudgetRowTime says how a time is written into a row's dispatched-at cell: by the command, where that can name
// the row.
func artifactBudgetRowTime(r artifactBudgetDispatchRow, ts string) string {
	if r.Word == "" {
		return "No command is printed for it: the first word of its agent cell is not plain, or another row's cell opens with it too"
	}
	return artifactBudgetByLine + "`" + artifactBudgetRowOp + "--row-set " + r.Word + " dispatched-at " + ts + "`"
}

// artifactBudgetLateRow judges one row by the answers for its candidates, in cell order. line is the finding, or
// for a row that is not settled the line that says why, or for one judged by a damaged record the line that says so.
// A row with no Stamp that nothing tells a time for is skipped, whatever kept the time from being told.
func artifactBudgetLateRow(r artifactBudgetDispatchRow, answers []round.WaitDispatch, unread int, rel string) (verdict int, line string) {
	var first round.WaitDispatch
	found, times := 0, map[string]bool{}
	for _, a := range answers {
		if !a.Found || a.TS == "" {
			continue
		}
		if found == 0 {
			first = a
		}
		found++
		times[a.TS] = true
	}
	switch {
	case found == 0 && artifactBudgetAbsent(answers):
		return artifactBudgetIsSkipped, artifactBudgetUnsettled(r, rel, artifactBudgetWhys(answers, unread))
	case found == 0:
		if ts, at, ok := artifactBudgetDamagedTime(answers); ok && r.Cell == ts {
			return artifactBudgetIsDamaged, fmt.Sprintf("WARN  %s line %d: the dispatched-at of agent cell %q is judged by line %d of the lead's transcript alone, which is damaged there or elsewhere; the time on that line is whole, and the cell is that time",
				rel, r.Line, artifactBudgetCut(r.Agent, 60), at)
		} else if ok {
			return artifactBudgetIsUnsettled, artifactBudgetUnsettled(r, rel, fmt.Sprintf("only line %d of the lead's transcript tells it, which is damaged there or elsewhere. "+
				"The time on that line is whole, and the dispatched-at cell is not that time: write %s into it. %s", at, ts, artifactBudgetRowTime(r, ts)))
		}
		if r.Stamp == "" {
			return artifactBudgetIsSkipped, artifactBudgetUnsettled(r, rel, artifactBudgetWhys(answers, unread))
		}
		return artifactBudgetIsUnsettled, artifactBudgetUnsettled(r, rel, artifactBudgetWhys(answers, unread))
	case len(times) > 1:
		return artifactBudgetIsSkipped, artifactBudgetUnsettled(r, rel, fmt.Sprintf("%d of its words name dispatches, of %d different times", found, len(times)))
	case r.Cell != first.TS && r.Stamp == "":
		return artifactBudgetIsLate, fmt.Sprintf("LATE  %s line %d: %s dispatched-at %q is not its dispatch's ledger ts %s. %s",
			rel, r.Line, first.ID, artifactBudgetCut(r.Cell, 60), first.TS, artifactBudgetRowTime(r, first.TS))
	case r.Cell != first.TS:
		return artifactBudgetIsLate, fmt.Sprintf("LATE  %s line %d: %s dispatched-at %s is not its dispatch's ledger ts %s", rel, r.Line, first.ID, r.Cell, first.TS)
	}
	return artifactBudgetHonest, ""
}

// artifactBudgetAdded says which lines of a candidate a write added, by index. A payload line is a line of the
// candidate, and every copy of it counts. One that is no whole line of it is a piece of one, and marks the
// lines that hold it when it is long enough to tell them apart. missing is a payload line the candidate does
// not hold at all: the two files are then not of one write.
func artifactBudgetAdded(candidate, payload []string) (keep map[int]bool, missing string) {
	keep = map[int]bool{}
	at := map[string][]int{}
	for i, l := range candidate {
		at[l] = append(at[l], i)
	}
	for _, p := range payload {
		if p == "" {
			continue
		}
		if whole := at[p]; len(whole) > 0 {
			for _, i := range whole {
				keep[i] = true
			}
			continue
		}
		held := false
		for i, l := range candidate {
			if strings.Contains(l, p) {
				held = true
				if len(p) >= artifactBudgetFragment {
					keep[i] = true
				}
			}
		}
		if !held && missing == "" {
			missing = p
		}
	}
	return keep, missing
}
