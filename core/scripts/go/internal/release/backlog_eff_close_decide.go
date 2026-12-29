package release

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Judging the close of an efficiency entry: its outcome paragraph, its verdict, and the evidence the verdict
// rests on. Everything here takes text and returns data; what is in the tree is asked through
// backlogEffTree. Regular expressions that cut text take the longest match at the leftmost place.

// backlogEffTree answers for the tree a close is judged against. An error means the answer could not be had.
type backlogEffTree struct {
	// File returns a tracked file's bytes. state is backlogEffAbsent when nothing is there.
	File func(path string) (data []byte, state backlogEffFile, err error)
	// Holds says whether a phrase is still in a tracked file outside the ledgers, the analyses and the changes.
	Holds func(phrase string) (bool, error)
	// Touched says whether a commit since the merge-base added or removed the phrase under the path.
	Touched func(path, phrase string) (bool, error)
}

type backlogEffFile int

const (
	backlogEffAbsent  backlogEffFile = iota // no file there
	backlogEffStray                         // a file git does not track
	backlogEffTracked                       // a tracked file that is there
)

// backlogEffLower folds the ASCII capitals; every other byte is kept.
func backlogEffLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// backlogEffOdd says whether a text holds a letter the rules cannot fold safely: a word written with one is
// not read as that word, and not as another either.
func backlogEffOdd(s string) bool {
	return strings.Contains(s, "\u0130") || strings.Contains(s, "\u212a")
}

var (
	backlogEffTickRe   = regexp.MustCompile("`[^`]*`")
	backlogEffPathRe   = regexp.MustCompile(`[^ \t\v\f\r]*/[^ \t\v\f\r]*`)
	backlogEffPathWide = regexp.MustCompile(`[^ \t\v\f\r\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]*/[^ \t\v\f\r\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]*`)
	backlogEffSprintRe = regexp.MustCompile(`(^|[^A-Za-z0-9_./])(s|sprint )[0-9]{3}([^0-9]|$)`)
	backlogEffLivesRe  = regexp.MustCompile(`the cost lives in [^ .]`)

	backlogEffSeatRe    = regexp.MustCompilePOSIX(`(^|[^a-z])(lead|subagents|subagent)([^a-z]|$)`)
	backlogEffStopRe    = regexp.MustCompile(`[.;] `)
	backlogEffSprintTok = regexp.MustCompilePOSIX(`(^|[^a-z0-9])(s|sprint )[0-9][0-9][0-9][0-9]*`)
	backlogEffIDTok     = regexp.MustCompilePOSIX(`(^|[^a-z0-9])bl-[0-9][0-9]*`)
	backlogEffNumberRe  = regexp.MustCompile(`^[0-9][0-9.,]*`)
	backlogEffHoursRe   = regexp.MustCompile(`^ ?h([^a-z]|$)`)

	backlogEffTokensRe = regexp.MustCompile(`(^|[^A-Za-z0-9_.])[0-9][0-9.,]*( ?[MKB])? tokens([^A-Za-z]|$)`)
	backlogEffDnfRe    = regexp.MustCompile(`(^|[^A-Za-z])[Dd]id not fall([^A-Za-z]|$)`)

	backlogEffValueRe  = regexp.MustCompilePOSIX(`[A-Za-z0-9_./-]+\.(py|sh):[0-9]+`)
	backlogEffScriptRe = regexp.MustCompilePOSIX(`[A-Za-z0-9_.-]*/[A-Za-z0-9_./-]*\.(py|sh)([^A-Za-z0-9_]|$)`)
	backlogEffDirRe    = regexp.MustCompilePOSIX(`[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*/([^A-Za-z0-9_.-]|$)`)
	backlogEffBareRe   = regexp.MustCompilePOSIX(`(^|[^A-Za-z0-9_./-])[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(py|sh)([^A-Za-z0-9_]|$)`)

	backlogEffBeforeRe = regexp.MustCompile(`(^|[^a-z])before([^a-z]|$)`)
	backlogEffAfterRe  = regexp.MustCompile(`(^|[^a-z])after([^a-z]|$)`)
	backlogEffDateRe   = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	backlogEffPairRe   = regexp.MustCompile(`(^|[^A-Za-z0-9_.])\$?[0-9][0-9.,]*( ?[a-z%]{1,4})? to \$?[0-9]`)
	backlogEffBeforeN  = regexp.MustCompilePOSIX(`(^|[^a-z])before[ 	]*[$]?[0-9][0-9.,]*`)
	backlogEffAfterN   = regexp.MustCompilePOSIX(`(^|[^a-z])after[ 	]*[$]?[0-9][0-9.,]*`)
	backlogEffPairN    = regexp.MustCompilePOSIX(`(^|[^a-z0-9_.])[$]?[0-9][0-9.,]*( ?[a-z%][a-z%]?[a-z%]?[a-z%]?)? to [$]?[0-9][0-9.,]*`)
)

// backlogEffSprint says whether an outcome names a sprint, a standalone `sNNN` or `sprint NNN`: text in
// backticks and every blank-separated token holding a '/' are dropped first. sure is false when the text
// cannot be cut into tokens safely.
func backlogEffSprint(outcome string) (names, sure bool) {
	t := backlogEffTickRe.ReplaceAllString(outcome, "")
	names = backlogEffSprintRe.MatchString(backlogEffPathRe.ReplaceAllString(t, ""))
	return names, names == backlogEffSprintRe.MatchString(backlogEffPathWide.ReplaceAllString(t, ""))
}

// backlogEffNoStepOK says whether an outcome that names no sprint says there is no pipeline step and where
// the cost lives.
func backlogEffNoStepOK(outcome string) bool {
	return strings.Contains(outcome, backlogEffNoStepText) && backlogEffLivesRe.MatchString(outcome)
}

// backlogEffFigure says whether the first number of a text is a figure, `$<n>` or `<n> h`; sprint names and
// entry ids are passed over.
func backlogEffFigure(seg string) bool {
	seg = backlogEffSprintTok.ReplaceAllString(seg, " ")
	seg = backlogEffIDTok.ReplaceAllString(seg, " ")
	p := strings.IndexAny(seg, "0123456789")
	if p < 0 {
		return false
	}
	if p > 0 && seg[p-1] == '$' {
		return true
	}
	r := seg[p:]
	return backlogEffHoursRe.MatchString(r[len(backlogEffNumberRe.FindString(r)):])
}

// backlogEffSeats says whether an outcome gives a figure for the lead and one for the subagents: after each
// seat word, up to the next seat word or the end of the sentence, the first number is a figure.
func backlogEffSeats(outcome string) bool {
	t := " " + backlogEffLower(outcome)
	lead, sub := false, false
	for {
		m := backlogEffSeatRe.FindStringIndex(t)
		if m == nil {
			return lead && sub
		}
		word, end := t[m[0]:m[1]], m[1]
		if last, n := utf8.DecodeLastRuneInString(word); last < 'a' || last > 'z' {
			end -= n
		}
		t = t[end:]
		seg := t
		if n := backlogEffSeatRe.FindStringIndex(seg); n != nil {
			_, first := utf8.DecodeRuneInString(seg[n[0]:])
			seg = seg[:n[0]+first]
		}
		if q := backlogEffStopRe.FindStringIndex(seg); q != nil {
			seg = seg[:q[0]+1]
		}
		if backlogEffFigure(seg) {
			if strings.Contains(word, "lead") {
				lead = true
			} else {
				sub = true
			}
		}
	}
}

// backlogEffShape says whether an outcome carries the three basis words and a figure for each seat.
func backlogEffShape(outcome string) bool {
	return strings.Contains(outcome, "token-equivalent") && strings.Contains(outcome, "API") &&
		strings.Contains(outcome, "gap-inclusive") && !backlogEffOdd(outcome) && backlogEffSeats(outcome)
}

// backlogEffCutLast drops a text's last character when it is not a letter, a digit or '_'.
func backlogEffCutLast(s string) string {
	r, n := utf8.DecodeLastRuneInString(s)
	if r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
		return s
	}
	return s[:len(s)-n]
}

// backlogEffScripts returns the paths an outcome may name its measuring script by: each path to a script,
// and each bare script name under each directory the outcome names. A script with a line number after it is
// a citation, not a script.
func backlogEffScripts(outcome string) []string {
	t := backlogEffValueRe.ReplaceAllString(outcome, "")
	var out, names []string
	for _, m := range backlogEffScriptRe.FindAllString(t, -1) {
		out = append(out, backlogEffCutLast(m))
	}
	for _, m := range backlogEffBareRe.FindAllString(t, -1) {
		if r, n := utf8.DecodeRuneInString(m); !(r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			m = m[n:]
		}
		names = append(names, backlogEffCutLast(m))
	}
	for _, d := range backlogEffDirRe.FindAllString(t, -1) {
		d = d[:strings.LastIndexByte(d, '/')+1]
		for _, n := range names {
			out = append(out, d+n)
		}
	}
	return out
}

// backlogEffFigures says whether an outcome gives a before and an after: both words, or a `<n> to <n>` pair.
func backlogEffFigures(outcome string) bool {
	low := backlogEffLower(outcome)
	if backlogEffBeforeRe.MatchString(low) && backlogEffAfterRe.MatchString(low) {
		return true
	}
	return backlogEffPairRe.MatchString(backlogEffDateRe.ReplaceAllString(outcome, " "))
}

// backlogEffNum reads a figure: its commas dropped, the number up to a second point.
func backlogEffNum(s string) float64 {
	var b strings.Builder
	points := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			if points++; points > 1 {
				break
			}
		}
		if s[i] == '.' || s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	n, _ := strconv.ParseFloat(b.String(), 64) // out of range answers the infinity
	return n
}

// The answers of backlogEffMoved.
const (
	backlogEffUnread = iota // no figures could be read
	backlogEffFalls
	backlogEffHolds // read, and not every one falls
)

// backlogEffMoved reads an outcome's own figures: the first after the word `before` against the first after
// the word `after`, or else every `<n> to <n>` pair, each of which must fall.
func backlogEffMoved(outcome string) int {
	t := backlogEffDateRe.ReplaceAllString(backlogEffLower(outcome), " ")
	b, a := backlogEffBeforeN.FindString(t), backlogEffAfterN.FindString(t)
	if b != "" && a != "" {
		first := func(s, word string) float64 {
			return backlogEffNum(strings.TrimLeft(s[strings.Index(s, word)+len(word):], " \t$"))
		}
		if first(a, "after") < first(b, "before") {
			return backlogEffFalls
		}
		return backlogEffHolds
	}
	ans := backlogEffUnread
	for {
		m := backlogEffPairN.FindStringIndex(t)
		if m == nil {
			return ans
		}
		p := t[m[0]:m[1]]
		t = t[m[1]:]
		left, right := p[:strings.Index(p, " to ")], p[strings.LastIndex(p, " to ")+4:]
		left = left[strings.IndexAny(left, "0123456789"):]
		if backlogEffNum(strings.TrimPrefix(right, "$")) >= backlogEffNum(backlogEffNumberRe.FindString(left)) {
			return backlogEffHolds
		}
		ans = backlogEffFalls
	}
}

// backlogEffFinding is what one close is refused for: a code and, where there is one, what it is about.
type backlogEffFinding struct{ Code, Detail string }

// backlogEffClose judges one close. stepNew: the entry's step was not declared, as it is, at the merge-base.
// full: the entry's removal lines are new or changed, so what they claim is checked against the tree and its
// history and not only read. It returns nil for a close that holds.
func backlogEffClose(label string, f backlogEffFields, v backlogEffSteps, stepNew, full bool, tree backlogEffTree) (*backlogEffFinding, error) {
	no := func(code, detail string) (*backlogEffFinding, error) { return &backlogEffFinding{code, detail}, nil }
	oc := f.Outcome
	if !f.HasOutcome {
		if !f.Dropped {
			return no("NO-OUTCOME", "")
		}
		if f.HasVerdict || len(f.Removal) > 0 {
			return no("DROPPED-CLAIMS", "")
		}
		return nil, nil
	}
	names, sure := backlogEffSprint(oc)
	if !sure {
		return no("NO-SPRINT", "a blank outside ASCII stands beside a path")
	}
	if !names {
		if backlogEffNoStepOK(oc) {
			return nil, nil
		}
		return no("NO-SPRINT", "")
	}
	if !backlogEffShape(oc) {
		return no("SHAPE", "")
	}
	script := false
	for _, p := range backlogEffScripts(oc) {
		_, state, err := tree.File(p)
		if err != nil {
			return nil, err
		}
		if state == backlogEffTracked {
			script = true
			break
		}
	}
	if !script {
		return no("NO-SCRIPT", "")
	}
	if !backlogEffFigures(oc) {
		return no("NO-FIGURES", "")
	}
	if !backlogEffTokensRe.MatchString(oc) {
		return no("NO-TOKENS", "")
	}
	if !v.has(f.Step) {
		return no("NO-STEP-BOUND", f.Step)
	}
	way, group := backlogEffVerdictRead(f, v)
	if way == backlogEffNoWay {
		return no("NO-DIRECTION", "")
	}
	if !backlogEffOnStep(group, f.Step, v) {
		return no("OFF-STEP", strings.Join(group, " plus "))
	}
	if stepNew {
		return no("STEP-AT-CLOSE", f.Step)
	}
	if way == backlogEffFell {
		if backlogEffDnfRe.MatchString(oc) {
			return no("VERDICT-CONFLICT", "")
		}
		switch backlogEffMoved(oc) {
		case backlogEffFalls:
			return nil, nil
		case backlogEffHolds:
			return no("FELL-ROSE", "")
		}
	}
	grade, err := backlogEffValue(oc, tree)
	if err != nil {
		return nil, err
	}
	if way == backlogEffDidNotFall && len(f.Removal) > 0 {
		if grade == backlogEffCatch || grade == backlogEffUnsure {
			return no("REMOVED-CAUGHT", "")
		}
		return backlogEffRemovalClose(label, f.Removal, full, tree)
	}
	switch {
	case grade == backlogEffCatch:
		return nil, nil
	case grade == backlogEffNoCite || way == backlogEffFell:
		return no("NO-VALUE-CITATION", "")
	}
	return no("VALUE-NULL", "")
}

// backlogEffRemovalClose judges a removal: exactly one table citation on each catch-search line, whose table
// holds no catch and whose file names its source, and at least one phrase that is gone.
func backlogEffRemovalClose(label string, rs []backlogEffRemoval, full bool, tree backlogEffTree) (*backlogEffFinding, error) {
	no := func(code, detail string) (*backlogEffFinding, error) { return &backlogEffFinding{code, detail}, nil }
	searches, gone := 0, 0
	for _, r := range rs {
		if !r.Absent {
			searches++
			cites := BacklogCiteTokens(r.Text)
			if strings.Contains(r.Text, "@@") || len(cites) != 1 || cites[0].Phrase == "" || !strings.HasPrefix(cites[0].Path, backlogEffAnalysis) {
				return no("REMOVAL-TABLE", r.Text)
			}
			data, state, err := tree.File(cites[0].Path)
			if err != nil {
				return nil, err
			}
			if state != backlogEffTracked || !backlogEffEmptyTable(data, cites[0].Phrase, label) || !backlogEffSourced(data) {
				return no("REMOVAL-TABLE", r.Text)
			}
			continue
		}
		gone++
		path := strings.TrimLeft(r.Text, " `")
		if i := strings.IndexAny(path, " `\""); i >= 0 {
			path = path[:i]
		}
		parts := strings.SplitN(r.Text, `"`, 3)
		if strings.Contains(r.Text, "@@") || path == "" || len(parts) != 3 || parts[1] == "" {
			return no("REMOVAL-NOT-SEEN", r.Text)
		}
		if !full {
			continue
		}
		there, err := tree.Holds(parts[1])
		if err != nil {
			return nil, err
		}
		if there {
			return no("REMOVAL-PRESENT", parts[1])
		}
		seen, err := tree.Touched(path, parts[1])
		if err != nil {
			return nil, err
		}
		if !seen {
			return no("REMOVAL-NOT-SEEN", r.Text)
		}
	}
	if searches == 0 {
		return no("REMOVAL-TABLE", "no catch search")
	}
	if gone == 0 {
		return no("REMOVAL-NOT-SEEN", "no absent phrase")
	}
	return nil, nil
}

// What a value citation comes to.
const (
	backlogEffNoCite = iota // no citation names a line of a tracked file
	backlogEffNull          // one does, and the line states no catch
	backlogEffUnsure        // one cannot be read safely: it proves nothing, and does not prove there is none
	backlogEffCatch         // one names a single line that states a catch
)

// backlogEffValue grades the value citations of an outcome; the best one counts.
func backlogEffValue(outcome string, tree backlogEffTree) (int, error) {
	best, cur, glued := backlogEffNoCite, 0, false
	for _, c := range BacklogCiteTokens(outcome) {
		loc := c.Path + ":" + c.Span
		start := cur + strings.Index(outcome[cur:], loc)
		// A location that runs on from path text before it is not the path it looks like.
		glued = start > 0 && strings.IndexByte("/.-_", outcome[start-1]) >= 0 || start > 0 && start == cur
		cur = start + len(loc) + len(c.tail)
		if c.Phrase == "" {
			if cur < len(outcome) && outcome[cur] == '/' && best < backlogEffUnsure {
				best = backlogEffUnsure // it runs on into another path
			}
			continue
		}
		data, state, err := tree.File(c.Path)
		if err != nil {
			return best, err
		}
		grade := backlogEffNoCite
		switch {
		case glued || state == backlogEffStray:
			grade = backlogEffUnsure
		case state == backlogEffTracked:
			grade = backlogEffLineGrade(c.Path, data, c.Phrase)
		}
		if grade > best {
			best = grade
		}
	}
	return best, nil
}

var (
	backlogEffRowRe   = regexp.MustCompile(`^[ \t]*\|`)
	backlogEffRuleRe  = regexp.MustCompile(`^[ \t]*\|[ \t:|-]*$`)
	backlogEffCatchRe = regexp.MustCompile(`Failure caught|[Uu]nique|[Cc]atch`)
	backlogEffHexRe   = regexp.MustCompile(`[0-9a-f]{7,40}`)
	backlogEffRangeRe = regexp.MustCompile(`(lines? |:)[0-9]+-[0-9]+`)
)

const backlogEffStepDir = "core/skills/ai-dlc/steps/"

// backlogEffLineGrade grades one citation's phrase against its file: a catch is a phrase on exactly one line
// that does not say `did not fall` and is either a `Failure caught:` line of a step file with a catch after
// it, or a table row under a header with a catch column whose cell states one.
func backlogEffLineGrade(path string, data []byte, phrase string) int {
	hits, catch, odd := 0, false, !backlogText(data)
	header, inTable := "", false
	for _, l := range strings.Split(string(data), "\n") {
		row := backlogEffRowRe.MatchString(l)
		head := row && !inTable
		if head {
			header = l
		}
		inTable = row
		if !strings.Contains(l, phrase) {
			continue
		}
		hits++
		if backlogEffOdd(l) || strings.Contains(l, "\r") || row && backlogEffRuleRe.MatchString(l) {
			odd = true
		}
		if i := strings.LastIndex(l, backlogCiteFailure); i >= 0 && strings.HasPrefix(path, backlogEffStepDir) {
			catch = catch || !backlogEffNullCell(l[i+len(backlogCiteFailure):])
		}
		if row && !head {
			catch = catch || backlogEffRowCatch(header, l)
		}
		if backlogEffDnfRe.MatchString(l) {
			catch = false
		}
	}
	switch {
	case hits == 0 && !odd:
		return backlogEffNoCite
	case odd:
		return backlogEffUnsure
	case hits == 1 && catch:
		return backlogEffCatch
	}
	return backlogEffNull
}

// backlogEffRowCatch says whether a row states a catch in a column its header names for one.
func backlogEffRowCatch(header, row string) bool {
	h, r := strings.Split(header, "|"), strings.Split(row, "|")
	for k := 0; k < len(h) && k < len(r); k++ {
		if backlogEffCatchRe.MatchString(h[k]) && !backlogEffNullCell(r[k]) {
			return true
		}
	}
	return false
}

// backlogEffEmptyTable says whether a phrase is on exactly one line of a file, a row that is not its table's
// header and names the label, in a table with a catch column and no catch in any row. A file with a line that
// cannot be read safely has no such table.
func backlogEffEmptyTable(data []byte, phrase, label string) bool {
	if !backlogText(data) || backlogEffOdd(string(data)) || strings.Contains(string(data), "\r") {
		return false
	}
	labelRe := regexp.MustCompile(regexp.QuoteMeta(label) + `([^0-9]|$)`)
	header, inTable, table := "", false, 0
	hits, hitTable, good := 0, 0, false
	caught := map[int]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		row := backlogEffRowRe.MatchString(l)
		head := row && !inTable
		if head {
			header, table = l, table+1
		}
		inTable = row
		rule := row && backlogEffRuleRe.MatchString(l)
		if row && !head && !rule && backlogEffRowCatch(header, l) {
			caught[table] = true
		}
		if !strings.Contains(l, phrase) {
			continue
		}
		hits++
		hitTable = table
		named := false
		if m := labelRe.FindStringIndex(l); m != nil {
			named = m[0] == 0 || !(l[m[0]-1] == '-' || backlogEffAlnumRe.MatchString(l[m[0]-1:m[0]]))
		}
		good = row && !head && !rule && backlogEffCatchRe.MatchString(header) && named
	}
	return hits == 1 && good && !caught[hitTable]
}

// backlogEffSourced says whether a file has a `Source:` line with a commit and a range of lines.
func backlogEffSourced(data []byte) bool {
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, "Source:") && backlogEffHexRe.MatchString(l) && backlogEffRangeRe.MatchString(l) {
			return true
		}
	}
	return false
}

var (
	backlogEffNoneRe    = regexp.MustCompile("^(none|n/a|-|\u2014|0|no|nothing)$")
	backlogEffScopeRe   = regexp.MustCompile(` (at|in|on|from|during|before|after|by|for) `)
	backlogEffOpenRe    = regexp.MustCompile(`^(none|nothing|n/a)([^a-z0-9_-]|$)`)
	backlogEffOpenCut   = regexp.MustCompilePOSIX(`^(none|nothing|n/a)`)
	backlogEffPlainRe   = regexp.MustCompilePOSIX(`^ (found|caught|raised|recorded|on record|unique|survived|attributed|on the subject|((stopped|prevented|blocked|major|critical)( or |/)?)+)`)
	backlogEffButRe     = regexp.MustCompile(`[^a-z](but|except|besides|save|other than|apart from|until|then|however|though|yet|while|whereas)[^a-z]`)
	backlogEffScopedRe  = regexp.MustCompile(`^ *[a-z0-9]`)
	backlogEffClauseRe  = regexp.MustCompile(`[;:,()]`)
	backlogEffDidNone   = regexp.MustCompilePOSIX(` (found|caught|raised|stopped|prevented|blocked) (nothing|none|no|0) `)
	backlogEffJoinedRe  = regexp.MustCompilePOSIX(` (major|critical|blockers?|stopped|prevented|blocked)( or | nor |/)(major|critical|blockers?|stopped|prevented|blocked)`)
	backlogEffCatchWord = regexp.MustCompilePOSIX(`[^a-z](caught|catch|catches|found|refound|raised|flagged|detected|surfaced|exposed|introduced|blocker|blockers|major|critical|stopped|prevented|blocked)[^a-z]`)
	backlogEffNegated   = regexp.MustCompile(`[^a-z0-9.](no|none|not|nothing|never|nor|neither|without|zero|0)[^a-z0-9.]`)
)

// backlogEffNullCell says whether a catch cell states no catch: it is empty or a null word; or it opens with
// `no` or `0` and no scoped opening is followed by a named catch; or it opens with none, nothing or n/a and
// its detail names none.
func backlogEffNullCell(cell string) bool {
	s := backlogEffLower(strings.TrimRight(strings.TrimLeft(cell, " \t*`"), " \t*`."))
	if s == "" || backlogEffNoneRe.MatchString(s) {
		return true
	}
	if (strings.HasPrefix(s, "no ") || strings.HasPrefix(s, "0 ")) && !backlogEffScopedCatch(s) {
		return true
	}
	return backlogEffNoDetail(s)
}

// backlogEffDashes drops stars and backticks and reads a long dash as a clause's end.
func backlogEffDashes(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(backlogEffStrip(s), "\u2014", ";"), "\u2013", ";")
}

func backlogEffScopedCatch(s string) bool {
	s = strings.ReplaceAll(backlogEffDashes(s), ". ", ";")
	s = strings.Replace(s, " on record", "", 1)
	p := backlogEffClauseRe.Split(s, -1)
	if !backlogEffScopeRe.MatchString(p[0] + " ") {
		return false
	}
	for _, c := range p[1:] {
		if backlogEffNamesCatch(c) {
			return true
		}
	}
	return false
}

func backlogEffNoDetail(s string) bool {
	s = backlogEffDashes(s)
	if !backlogEffOpenRe.MatchString(s) {
		return false
	}
	s = s[len(backlogEffOpenCut.FindString(s)):]
	s = s[len(backlogEffPlainRe.FindString(s)):]
	if backlogEffButRe.MatchString(" " + s + " ") {
		return false
	}
	p := backlogEffClauseRe.Split(strings.ReplaceAll(s, ". ", ";"), -1)
	if len(p) > 1 && backlogEffScopedRe.MatchString(s) {
		return false
	}
	for _, c := range p {
		if backlogEffNamesCatch(c) {
			return false
		}
	}
	return true
}

// backlogEffNamesCatch says whether a clause holds a catch word with no negation between it and the catch
// word before it.
func backlogEffNamesCatch(clause string) bool {
	t := backlogEffDidNone.ReplaceAllString(" "+clause+" ", " no ")
	for {
		m := backlogEffJoinedRe.FindStringIndex(t)
		if m == nil {
			break
		}
		t = t[:m[0]] + " blocked" + t[m[1]:]
	}
	for {
		m := backlogEffCatchWord.FindStringIndex(t)
		if m == nil {
			return false
		}
		_, first := utf8.DecodeRuneInString(t[m[0]:])
		_, last := utf8.DecodeLastRuneInString(t[:m[1]])
		if !backlogEffNegated.MatchString(t[:m[0]+first]) {
			return true
		}
		t = t[m[1]-last:]
	}
}
