package record

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// snapshotSay opens every line the snapshot writer prints about itself.
const snapshotSay = "snapshot update: "

// snapshotOp is one operation of a call, as the arguments gave it.
type snapshotOp struct {
	Name    string   // the operation's name without its dashes; "set-in" is a --set that named a section
	A, B, C string   // its arguments, in order
	File    []string // the lines of the file an operation names (open-item-file, set-block)
}

// Why an operation is refused: what it was looking for did not match, matched twice, and so on.
const (
	snapshotNoMatch   = 3
	snapshotManyMatch = 4
	snapshotCellCount = 5
	snapshotNoSection = 6
	snapshotShape     = 7
)

// snapshotRefusal is an operation that was not applied. Detail is the line that says what was wrong ("" for
// none); Word is the one word a caller decides on ("" for none).
type snapshotRefusal struct {
	Code   int
	Detail string
	Word   string
}

func (r *snapshotRefusal) Error() string { return fmt.Sprintf("refused (%d): %s", r.Code, r.Detail) }

// snapshotOpResult is what applying one operation gives.
type snapshotOpResult struct {
	Lines []string // the snapshot's lines after the operation
	Moved string   // the block the operation sends to the history; "" for none
	Note  string   // a line for standard error that is no refusal; "" for none
}

// snapshotSkeletonBody is the body of a new snapshot below its title: the seven sections, each with the
// keys it starts with. %[1]s is the step file, %[2]s the sprint id.
const snapshotSkeletonBody = "## " + SnapshotSectionPosition + `
- ` + snapshotPosKey + `: %[1]s
- pipeline_variant: none
- first_step_file: none
- last_completed_step_file: none
- ` + snapshotGateKey + `: none
- ` + snapshotBranchKey + `: none
- user_request_verbatim: |
    none
- user_request_cite: none
- bug_signal_present: none
- carryover_or_sprint_signal_present: none
- clarification_asked: none
- scope_confirmed: none
- scope_confirmed_cite: none
- scope_deferred_items: none

## ` + SnapshotSectionSprint + `
- ` + snapshotSprintKey + `: %[2]s
- sprint_name: none
- validation_intensity: none
- scope: none

## ` + SnapshotSectionActivity + `

## ` + SnapshotSectionOpenItems + `

## ` + SnapshotSectionLocked + `

## ` + SnapshotSectionInflight + `
` + InflightHeader + `

## ` + SnapshotSectionReminders + `
- context_reminders_sent: none
- last_yellow_fire_tokens: null
- last_yellow_fire_turns: null
- last_red_fire_tokens: null
- last_red_fire_turns: null`

// snapshotSkeleton is the lines of a new snapshot.
func snapshotSkeleton(stepFile, sprintID string) []string {
	return strings.Split("# Pipeline Snapshot\n\n"+fmt.Sprintf(snapshotSkeletonBody, stepFile, sprintID), "\n")
}

// snapshotCreateExtra are the keys a step file or a project's own skeleton tells the lead to record in
// Pipeline Position or Sprint Context that the skeleton does not carry.
var snapshotCreateExtra = []string{
	"is_ui_epic", "stories_completed_this_sprint", "stories_in_progress", "stories_not_started",
	"resume_instruction", "inputs", "stories", snapshotSubKey,
}

var snapshotSkeletonKeyRE = regexp.MustCompile(`^- ([A-Za-z0-9_]+):`)

// snapshotCreateAllowed is every key --set may create in Pipeline Position or Sprint Context: the keys the
// skeleton writes there, and the extra list.
func snapshotCreateAllowed() map[string]bool {
	allow := map[string]bool{}
	sec := ""
	for _, l := range snapshotSkeleton("x", "0") {
		if snapshotIsHeading(l) {
			sec = l[3:]
			continue
		}
		if sec != SnapshotSectionPosition && sec != SnapshotSectionSprint {
			continue
		}
		if m := snapshotSkeletonKeyRE.FindStringSubmatch(l); m != nil {
			allow[m[1]] = true
		}
	}
	for _, k := range snapshotCreateExtra {
		allow[k] = true
	}
	return allow
}

// snapshotExtraSections reads the declared extra section names: a comma list, each name trimmed.
func snapshotExtraSections(env string) []string {
	var out []string
	for _, p := range strings.Split(env, ",") {
		if t := snapshotTrim(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// snapshotLinesOf cuts a file's bytes into lines as the writer reads them: a last line with no newline is a
// line, and an empty file has none.
func snapshotLinesOf(b []byte) []string { return splitLines(b) }

// snapshotText puts lines back as file bytes: every line ends with a newline.
func snapshotText(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// snapshotEdit is one operation being applied to one reading of the lines.
type snapshotEdit struct {
	op     snapshotOp
	L      []string
	sect   []string // the heading text each line sits under
	cont   []bool
	fb     bool // Pipeline Position holds no counted position bullet
	hs, he int  // the section the operation works in: its heading, and the first line after it
	del    map[int]bool
	ins    map[int][]string
	pre    string
	hasPre bool
	extra  []string
	allow  map[string]bool
	okp    bool
	oks    bool
	res    snapshotOpResult
}

func (e *snapshotEdit) die(code int, format string, a ...any) {
	panic(&snapshotRefusal{Code: code, Detail: fmt.Sprintf(format, a...)})
}

func (e *snapshotEdit) insAfter(i int, text string) { e.ins[i] = append(e.ins[i], text) }

// guard refuses an added line a reader could take for a heading, the position or the sprint id, and a sprint id
// line whose value --init would refuse.
func (e *snapshotEdit) guard(line string, okPos, okSprint bool) {
	if strings.HasPrefix(line, "#") {
		e.die(snapshotShape, "refused: an added line begins with # and could be read as a section heading: %s", line)
	}
	if snapshotReadsAsPos(line) && !okPos {
		e.die(snapshotShape, "refused: an added line reads as a Pipeline Position bullet outside --set/--init of that section: %s", line)
	}
	if e.fb && snapshotNamesPos(base.LowerASCII(line)) && !okPos {
		e.die(snapshotShape, "refused: Pipeline Position holds no position bullet, so the readers take the first line naming the position key anywhere; write the position first with --set %s <file> \"Pipeline Position\": %s", snapshotPosKey, line)
	}
	if snapshotReadsAsSprint(line) && !okSprint {
		e.die(snapshotShape, "refused: an added line reads as a %s line outside --set/--init of Sprint Context: %s", snapshotSprintKey, line)
	}
	if snapshotReadsAsSprint(line) {
		value, plain := strings.CutPrefix(line, "- "+snapshotSprintKey+": ")
		if _, ok := snapshotDigits(value); !plain || !ok {
			e.die(snapshotShape, "refused: %s is the sprint's number, in digits only, on a line at the left margin (%s): %s", snapshotSprintKey, SnapshotSetSprint, line)
		}
	}
}

// secFind sets the working section to the one heading whose text begins with want.
func (e *snapshotEdit) secFind(want string) {
	e.hs, e.he = -1, len(e.L)
	for i, l := range e.L {
		if !snapshotIsHeading(l) {
			continue
		}
		if e.hs >= 0 && e.he == len(e.L) {
			e.he = i
		}
		if strings.HasPrefix(snapshotHeadText(l), want) {
			if e.hs >= 0 {
				e.die(snapshotManyMatch, "two sections named %s", want)
			}
			e.hs, e.he = i, len(e.L)
		}
	}
	if e.hs < 0 {
		e.die(snapshotNoSection, "no section named %s", want)
	}
}

// bottom is the last line of the working section that is not blank; the heading when it has none.
func (e *snapshotEdit) bottom() int {
	b := e.hs
	for i := e.hs + 1; i < e.he; i++ {
		if !snapshotBlank(e.L[i]) {
			b = i
		}
	}
	return b
}

// keyFind counts the lines in [lo, hi) that are the bullet of key, and gives the last.
func (e *snapshotEdit) keyFind(key string, lo, hi int) (count, hit int) {
	hit = -1
	for i := lo; i < hi; i++ {
		if e.cont[i] {
			continue
		}
		if _, _, ok := snapshotKeyHit(e.L[i], key); ok {
			count++
			hit = i
		}
	}
	return count, hit
}

var snapshotBlockMarkRE = regexp.MustCompile(`^[|>][-+]?$`)

// isBlock says whether a key line opens a block scalar or carries continuation lines.
func (e *snapshotEdit) isBlock(i int, value string) bool {
	return snapshotBlockMarkRE.MatchString(value) || snapshotBlockEnd(e.L, i) > i
}

func (e *snapshotEdit) inSection(i int, name string) bool { return strings.HasPrefix(e.sect[i], name) }

func (e *snapshotEdit) secFlags(i int) {
	e.okp, e.oks = e.inSection(i, SnapshotSectionPosition), e.inSection(i, SnapshotSectionSprint)
}

// dropSub deletes the sub-step key when the position line moved: its value belongs to the step it was set in.
func (e *snapshotEdit) dropSub(h int, was string, lo, hi int) {
	if !e.okp || !snapshotReadsAsPos(e.L[h]) || e.L[h] == was {
		return
	}
	if n, hit := e.keyFind(snapshotSubKey, lo, hi); n == 1 {
		e.del[hit] = true
	}
}

// itemEnd is the last line of the target a line opens: a bullet takes its continuation lines with it.
func (e *snapshotEdit) itemEnd(h int) int {
	if snapshotBulletRE.MatchString(e.L[h]) {
		return snapshotBlockEnd(e.L, h)
	}
	return h
}

// oneLine finds the one line of a section that holds a match, and the end of its item.
func (e *snapshotEdit) oneLine(section, match, what string) (h, end int) {
	e.secFind(section)
	m := 0
	for i := e.hs + 1; i < e.he; i++ {
		if !e.cont[i] && strings.Contains(e.L[i], match) {
			m++
			h = i
		}
	}
	if m == 0 {
		panic(&snapshotRefusal{Code: snapshotNoMatch})
	}
	if m > 1 {
		panic(&snapshotRefusal{Code: snapshotManyMatch})
	}
	if (e.inSection(h, SnapshotSectionPosition) || e.inSection(h, SnapshotSectionSprint)) && (snapshotReadsAsPos(e.L[h]) || snapshotReadsAsSprint(e.L[h])) {
		e.die(snapshotShape, "refused: the %s target is the position or sprint line; rewrite it with --set", what)
	}
	return h, e.itemEnd(h)
}

var (
	snapshotAnyBulletRE = regexp.MustCompile(`^[ \t]*[-*+][ \t]+`)
	snapshotKeyNameRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_ .()\[\]-]*$`)
)

// snapshotKeyShaped says whether a line is a key line: a bullet of any kind, a name that begins with a
// letter or an underscore, a colon. A dated line is not one.
func snapshotKeyShaped(s string) bool {
	loc := snapshotAnyBulletRE.FindStringIndex(s)
	if loc == nil {
		return false
	}
	t := strings.TrimPrefix(s[loc[1]:], "**")
	p := strings.Index(t, ":")
	if p < 1 {
		return false
	}
	return snapshotKeyNameRE.MatchString(strings.TrimRight(t[:p], "*"))
}

// noKey refuses a key line written by a free-text operation into Pipeline Position or Sprint Context.
func (e *snapshotEdit) noKey(section, s string) {
	if (strings.HasPrefix(section, SnapshotSectionPosition) || strings.HasPrefix(section, SnapshotSectionSprint)) && snapshotKeyShaped(s) {
		e.die(snapshotShape, "refused: a key line in %s is written with --set <key> <value> %s (the create allowlist), never by --%s: %s", section, section, e.op.Name, s)
	}
}

// snapshotCore says which of the seven a heading text is, counted from 1, by its start; 0 for none.
func snapshotCore(text string) int {
	for j, name := range SnapshotSections() {
		if strings.HasPrefix(text, name) {
			return j + 1
		}
	}
	return 0
}

// isExtra says which declared extra section a heading text is, counted from 1: the name itself, or the name
// followed by a blank and more; 0 for none.
func (e *snapshotEdit) isExtra(h string) int {
	for j, x := range e.extra {
		if h == x || strings.HasPrefix(h, x+" ") {
			return j + 1
		}
	}
	return 0
}

const snapshotStatusWords = SnapshotStatusInFlight + ", " + SnapshotStatusDelivered + " or " + SnapshotStatusStopped

var snapshotRuleCellRE = regexp.MustCompile(`^:?---+:?$`)

// m1bCells cuts one table line into its cells, trimmed of blanks and tabs, as the update does: the bar that
// opens the line and the bar that closes it, with only blanks and tabs outside them, are not cells.
func m1bCells(line string) (cells []string, piped bool) {
	body, piped := strings.CutPrefix(strings.TrimLeft(line, base.Blanks), "|")
	if !piped {
		body = line
	}
	if in, closed := strings.CutSuffix(strings.TrimRight(body, base.Blanks), "|"); closed {
		body = in
	}
	if body == "" {
		return nil, piped
	}
	for _, c := range strings.Split(body, "|") {
		cells = append(cells, base.TrimBlank(c))
	}
	return cells, piped
}

// m1bTable is the In-Flight table of the working section as the update's operations see it. It differs from
// InflightParse in two places: the section is the one secFind found, and a table line whose cells have two
// readings is refused in either reading, but for the lines from to, which the operation replaces and so can
// write over. The status column is the one a new row's status word is judged in.
func (e *snapshotEdit) m1bTable(from, to int) InflightTable {
	t := InflightTable{Found: true, SectionLine: e.hs, SectionEnd: e.he, HeaderLine: -1, StatusColumn: -1}
	width, named := 0, false
	for i := e.hs + 1; i < e.he; i++ {
		if !strings.Contains(e.L[i], "|") {
			continue
		}
		cells, piped := m1bCells(e.L[i])
		if strings.Contains(e.L[i], "\r") && (i < from || i > to) {
			e.die(snapshotShape, "refused: a line of the In-Flight Teammates table holds a carriage return: %q", e.L[i])
		}
		has := inflightHasCell(cells, InflightDispatchedCell) >= 0
		if has || base.LowerASCII(inflightLast(cells)) == InflightStatusCell {
			width = len(cells)
			if t.HeaderLine < 0 || has && !named {
				t.HeaderLine, t.HeaderPiped, t.Header, t.Columns = i, piped, cells, len(cells)
				t.StatusColumn = -1
				for j, c := range cells {
					if base.LowerASCII(c) == InflightStatusCell {
						t.StatusColumn = j
					}
				}
			}
			named = named || has
			continue
		}
		if !piped && len(cells) != width {
			continue // prose that holds a bar
		}
		t.Rows = append(t.Rows, InflightRow{Line: i, Piped: piped, Cells: cells, AfterHead: named,
			Separator: strings.Trim(e.L[i], "-:|"+base.Blanks) == ""})
	}
	return t
}

// inflightStatusCheck holds a table row written as free text into In-Flight Teammates to what the row ops
// require: the header's cell count, a status word, and no agent id another row of the table carries.
// A text that is no table row, a rule of dashes, and any text that replaces the header line are not judged;
// neither is a table whose header names no status cell. target and targetEnd are the lines the text replaces
// (-1 for an added line). For a judged row, after is the line an added row goes under: the table's last row,
// so that the table reader and the row ops see it; -1 when the text is not judged.
func (e *snapshotEdit) inflightStatusCheck(text string, target, targetEnd int) (after int) {
	if !strings.Contains(text, "|") {
		return -1
	}
	cells, _ := m1bCells(text)
	rule := true
	for _, c := range cells {
		if !snapshotRuleCellRE.MatchString(c) {
			rule = false
		}
	}
	if rule {
		return -1
	}
	t := e.m1bTable(target, targetEnd)
	if t.HeaderLine < 0 || t.StatusColumn < 0 || target == t.HeaderLine {
		return -1
	}
	if len(cells) != t.Columns {
		e.die(snapshotShape, "refused: the row has %d cells, the header %d; a table row has one cell per header column", len(cells), t.Columns)
	}
	if v := cells[t.StatusColumn]; !SnapshotStatusOK(v) {
		e.die(snapshotShape, "refused: the status cell '%s' is not %s", v, snapshotStatusWords)
	}
	// The rows compared are the ones the row ops compare: the table reader's rows below the header.
	mine := snapshotIDTokens(cells[0])
	for _, r := range t.Rows {
		if r.Line <= t.HeaderLine || (r.Line >= target && r.Line <= targetEnd) || r.Separator || len(r.Cells) == 0 {
			continue
		}
		if id, clash := snapshotShare(mine, snapshotIDTokens(r.Cells[0])); clash {
			e.die(snapshotShape, "refused: the agent cell carries %s, which another row already carries; rewrite that row with --row-replace <agent> <row>, or with --line-replace matching its text: %s", id, e.L[r.Line])
		}
	}
	after = t.HeaderLine
	for _, r := range t.Rows {
		if r.Line > after && r.Line < e.he {
			after = r.Line
		}
	}
	return after
}

var snapshotIDSplitRE = regexp.MustCompile(`[^A-Za-z0-9_@.-]+`)

// snapshotIDTokens are the words of an agent cell that identify a teammate: a tool-use id, or a word of
// eight or more characters with a digit in it.
func snapshotIDTokens(cell string) []string {
	var out []string
	for _, w := range base.FieldsAwk(snapshotIDSplitRE.ReplaceAllString(cell, " ")) {
		if strings.HasPrefix(w, "toolu_") || (len(w) >= 8 && strings.ContainsAny(w, "0123456789")) {
			out = append(out, w)
		}
	}
	return out
}

func snapshotShare(a, b []string) (string, bool) {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return x, true
			}
		}
	}
	return "", false
}

// snapshotApply applies one operation to the snapshot's lines. now is the UTC stamp a moved block carries;
// extra is the declared extra sections.
func snapshotApply(lines []string, op snapshotOp, now string, extra []string) (res snapshotOpResult, refusal *snapshotRefusal) {
	defer func() {
		if p := recover(); p != nil {
			r, ok := p.(*snapshotRefusal)
			if !ok {
				panic(p)
			}
			refusal = r
		}
	}()
	if op.Name == "init" {
		if len(lines) > 0 {
			panic(&snapshotRefusal{Code: snapshotShape, Detail: "refused: --init: the snapshot is not empty; an existing file is archived first, never overwritten"})
		}
		return snapshotOpResult{Lines: snapshotSkeleton(op.A, op.B)}, nil
	}
	e := &snapshotEdit{op: op, L: lines, del: map[int]bool{}, ins: map[int][]string{}, extra: extra, hs: -1, he: len(lines)}
	e.prepare()
	e.run(now)
	var out []string
	if e.hasPre {
		out = append(out, strings.Split(e.pre, "\n")...)
	}
	for i, l := range e.L {
		if !e.del[i] {
			out = append(out, l)
		}
		for _, t := range e.ins[i] {
			out = append(out, strings.Split(t, "\n")...)
		}
	}
	e.res.Lines = out
	return e.res, nil
}

// prepare reads what every operation needs: the section of each line, the continuation lines, and whether
// Pipeline Position holds a counted position bullet.
func (e *snapshotEdit) prepare() {
	e.sect = make([]string, len(e.L))
	cur := ""
	for i, l := range e.L {
		if snapshotIsHeading(l) {
			cur = snapshotHeadText(l)
		}
		e.sect[i] = cur
	}
	e.fb = true
	for i, l := range e.L {
		if e.inSection(i, SnapshotSectionPosition) && snapshotCountedPos(l, base.Blanks) {
			e.fb = false
			break
		}
	}
	e.cont = snapshotContinuations(e.L)
	e.allow = snapshotCreateAllowed()
}

func snapshotBullet(text string) string {
	if strings.HasPrefix(text, "- ") {
		return text
	}
	return "- " + text
}

func (e *snapshotEdit) run(now string) {
	op := e.op
	A, B, C := op.A, op.B, op.C
	want := ""
	switch {
	case op.Name == "activity":
		want = SnapshotSectionActivity
	case strings.HasSuffix(op.Name, "item") || op.Name == "open-item-file":
		want = SnapshotSectionOpenItems
	case strings.HasPrefix(op.Name, "row-"):
		want = SnapshotSectionInflight
	}
	switch op.Name {
	case "line-add", "line-replace", "line-delete", "move-to-history", "set-in", "key-delete", "set-block":
		want = A
	}
	if want != "" {
		e.secFind(want)
	}
	moved := ""
	switch op.Name {
	case "activity", "open-item":
		txt := snapshotBullet(A)
		e.guard(txt, false, false)
		e.insAfter(e.hs, txt)
	case "open-item-file":
		if len(op.File) == 0 {
			e.die(snapshotShape, "refused: could not read any line of %s", A)
		}
		for _, ln := range op.File {
			txt := snapshotBullet(ln)
			e.guard(txt, false, false)
			e.insAfter(e.hs, txt)
		}
	case "close-item":
		m, h := 0, 0
		for i := e.hs + 1; i < e.he; i++ {
			if !e.cont[i] && strings.Contains(e.L[i], A) {
				m++
				h = i
			}
		}
		if m == 0 {
			panic(&snapshotRefusal{Code: snapshotNoMatch})
		}
		if m > 1 {
			panic(&snapshotRefusal{Code: snapshotManyMatch})
		}
		for i := h; i <= e.itemEnd(h); i++ {
			e.del[i] = true
		}
	case "line-add":
		e.guard(B, false, false)
		e.noKey(e.sect[e.hs], B)
		at := e.hs
		if C == "1" {
			at = e.bottom()
		}
		if e.inSection(e.hs, SnapshotSectionInflight) {
			if row := e.inflightStatusCheck(B, -1, -1); row >= 0 {
				at = row // a table row goes under the table's last row, with or without --bottom
			}
		}
		e.insAfter(at, B)
	case "line-replace":
		h, end := e.oneLine(A, B, "line-replace")
		if e.inSection(e.hs, SnapshotSectionOpenItems) && strings.HasPrefix(C, "held: ") {
			C = "- " + C
		}
		e.guard(C, false, false)
		e.noKey(e.sect[e.hs], C)
		if e.inSection(e.hs, SnapshotSectionInflight) {
			e.inflightStatusCheck(C, h, end)
		}
		e.L[h] = C
		for i := h + 1; i <= end; i++ {
			e.del[i] = true
		}
	case "line-delete":
		h, end := e.oneLine(A, B, "line-delete")
		for i := h; i <= end; i++ {
			e.del[i] = true
		}
	case "move-to-history":
		h, end := e.oneLine(A, B, "move-to-history")
		for i := h; i <= end; i++ {
			e.del[i] = true
		}
		moved = strings.Join(e.L[h:end+1], "\n")
	case "section-add":
		e.sectionAdd(A)
	case "section-move-to-history":
		moved = e.sectionMove(A)
	case "set":
		e.set(A, B)
	case "set-in":
		e.setIn(A, B, C)
	case "key-delete":
		if B == snapshotPosKey || B == snapshotSprintKey || snapshotReadsAsPos("- "+B+":") || snapshotReadsAsSprint("- "+B+":") {
			e.die(snapshotShape, "refused: %s is read by the continue, recover and dispatch-guard hooks and is never deleted", B)
		}
		m, hit := e.keyFind(B, e.hs+1, e.he)
		if m == 0 {
			panic(&snapshotRefusal{Code: snapshotNoMatch})
		}
		if m > 1 {
			panic(&snapshotRefusal{Code: snapshotManyMatch})
		}
		for i := hit; i <= snapshotBlockEnd(e.L, hit); i++ {
			e.del[i] = true
		}
	case "set-block":
		e.setBlock(A, B, C, op.File)
	default:
		e.row(A, B, C)
	}
	if moved != "" || op.Name == "move-to-history" || op.Name == "section-move-to-history" {
		e.res.Moved = snapshotMovedHead(now, A+" via snapshot-update --"+op.Name) + "\n\n" + moved + "\n\n"
	}
}

// snapshotMovedHead is the heading a block moved to the history carries.
func snapshotMovedHead(now, what string) string {
	return "## [MOVED " + now + " from " + SnapshotName + " -- " + what + "]"
}

func (e *snapshotEdit) sectionAdd(A string) {
	seven := SnapshotSections()
	j := 0
	for k, name := range seven {
		if A == name {
			j = k + 1
		}
	}
	if j == 0 && e.isExtra(A) == 0 {
		e.die(snapshotShape, "refused: %s is not one of the seven sections and not declared in AI_DLC_SNAPSHOT_EXTRA_SECTIONS", A)
	}
	if j == 0 && snapshotCore(A) != 0 {
		e.die(snapshotShape, "refused: %s begins with the name of one of the seven sections, so every prefix reader would take it for that section; declare a name that does not", A)
	}
	for _, l := range e.L {
		if !snapshotIsHeading(l) {
			continue
		}
		h := snapshotHeadText(l)
		if (j != 0 && strings.HasPrefix(h, A)) || (j == 0 && e.isExtra(h) == e.isExtra(A)) {
			e.die(snapshotShape, "refused: the section already exists: %s", l)
		}
	}
	reminders := snapshotCore(SnapshotSectionReminders)
	at := -1
	for i, l := range e.L {
		if !snapshotIsHeading(l) {
			continue
		}
		t := snapshotCore(snapshotHeadText(l))
		if (j != 0 && t > j) || (j == 0 && t == reminders) {
			at = i
			break
		}
	}
	blk := "## " + A
	if A == SnapshotSectionInflight {
		blk += "\n" + InflightHeader
	}
	if at >= 0 {
		if at > 0 && !snapshotBlank(e.L[at-1]) {
			blk = "\n" + blk
		}
		if at == 0 {
			e.pre, e.hasPre = blk+"\n", true
		} else {
			e.insAfter(at-1, blk+"\n")
		}
		return
	}
	// At the end. When the last section is In-Flight Teammates and lines that are no table row follow its
	// last row, Context Reminders goes directly under that row, so those lines are its body again.
	ls := -1
	for i, l := range e.L {
		if snapshotIsHeading(l) {
			ls = i
		}
	}
	lr := -1
	if A == SnapshotSectionReminders && ls >= 0 && snapshotCore(snapshotHeadText(e.L[ls])) == snapshotCore(SnapshotSectionInflight) {
		for i := ls + 1; i < len(e.L); i++ {
			if strings.Contains(e.L[i], "|") {
				lr = i
			}
		}
	}
	if lr >= 0 {
		e.insAfter(lr, "\n"+blk)
		return
	}
	b := len(e.L) - 1
	for b >= 0 && snapshotBlank(e.L[b]) {
		b--
	}
	if b >= 0 {
		e.insAfter(b, "\n"+blk)
	} else {
		e.pre, e.hasPre = blk+"\n", true
	}
}

// sectionMove takes one section out for the history. One of the seven is never moved, unless its heading
// occurs more than once: then the last copy is the one moved.
func (e *snapshotEdit) sectionMove(A string) string {
	m, k1 := 0, 0
	e.hs = -1
	for i, l := range e.L {
		if !snapshotIsHeading(l) || !strings.HasPrefix(snapshotHeadText(l), A) {
			continue
		}
		m++
		t := snapshotCore(snapshotHeadText(l))
		if m == 1 {
			k1 = t
		} else if t != k1 {
			k1 = 0
		}
		e.hs = i
	}
	if m == 0 {
		e.die(snapshotNoSection, "no section named %s", A)
	}
	if m > 1 && k1 == 0 {
		e.die(snapshotManyMatch, "two sections named %s", A)
	}
	e.he = len(e.L)
	for i := e.hs + 1; i < len(e.L); i++ {
		if snapshotIsHeading(e.L[i]) {
			e.he = i
			break
		}
	}
	if head := snapshotHeadText(e.L[e.hs]); m == 1 && snapshotCore(head) != 0 {
		e.die(snapshotShape, "refused: %s is one of the seven sections and is never moved; --section-move-to-history moves a section outside them, or the last copy of a duplicated one", head)
	}
	for i := e.hs; i < e.he; i++ {
		e.del[i] = true
	}
	return strings.Join(e.L[e.hs:e.he], "\n")
}

// SnapshotAddSprint is the arguments that add the section SnapshotSetSprint writes to.
const SnapshotAddSprint = "--section-add '" + SnapshotSectionSprint + "'"

// SnapshotSprintLine is the line that names a snapshot's sprint.
const SnapshotSprintLine = "- " + snapshotSprintKey + ": <N>"

// SnapshotSetSprint is the arguments of SnapshotUpdateVerb that write the sprint a snapshot names.
const SnapshotSetSprint = "--set " + snapshotSprintKey + " <N> '" + SnapshotSectionSprint + "'"

func (e *snapshotEdit) set(key, value string) {
	m, hit := e.keyFind(key, 0, len(e.L))
	if m == 0 {
		panic(&snapshotRefusal{Code: snapshotNoMatch})
	}
	if m > 1 {
		panic(&snapshotRefusal{Code: snapshotManyMatch})
	}
	kv, kind, _ := snapshotKeyHit(e.L[hit], key)
	if e.isBlock(hit, kv) {
		e.die(snapshotShape, "refused: %s is a block scalar; --set would orphan its continuation lines. Use --set-block.", key)
	}
	e.secFlags(hit)
	was := e.L[hit]
	e.L[hit] = was[:kind] + "- " + key + ": " + value
	e.guard(e.L[hit], e.okp, e.oks)
	if e.okp && snapshotReadsAsPos(e.L[hit]) && snapshotTrim(value) == "" {
		e.die(snapshotShape, "refused: an empty value for %s", key)
	}
	s0 := hit
	for s0 > 0 && !snapshotIsHeading(e.L[s0]) {
		s0--
	}
	e0 := len(e.L)
	for i := hit + 1; i < len(e.L); i++ {
		if snapshotIsHeading(e.L[i]) {
			e0 = i
			break
		}
	}
	e.dropSub(hit, was, s0+1, e0)
}

func (e *snapshotEdit) setIn(section, key, value string) {
	m, hit := e.keyFind(key, e.hs+1, e.he)
	if m > 1 {
		panic(&snapshotRefusal{Code: snapshotManyMatch})
	}
	if m == 0 {
		line := "- " + key + ": " + value
		if e.inSection(e.hs, SnapshotSectionPosition) || e.inSection(e.hs, SnapshotSectionSprint) {
			if !e.allow[key] {
				e.die(snapshotShape, "refused: %s is not in %s and not in the create allowlist (the keys a new snapshot carries there and the extra list)", key, e.sect[e.hs])
			}
			// A position or sprint id line is created only in its own section and only when the file
			// holds none, so the readers never meet two.
			e.secFlags(e.hs)
			e.guard(line, e.okp, e.oks)
			for _, l := range e.L {
				if (snapshotReadsAsPos(line) && snapshotReadsAsPos(l)) || (snapshotReadsAsSprint(line) && snapshotReadsAsSprint(l)) {
					e.die(snapshotShape, "refused: the file already holds a line the readers take for %s: %s", key, l)
				}
			}
		} else {
			e.guard(line, false, false)
		}
		e.insAfter(e.bottom(), line)
		return
	}
	kv, kind, _ := snapshotKeyHit(e.L[hit], key)
	if e.isBlock(hit, kv) {
		e.die(snapshotShape, "refused: %s is a block scalar; --set would orphan its continuation lines. Use --set-block.", key)
	}
	e.secFlags(hit)
	if key == snapshotSprintKey && kind > 0 {
		// An indented sprint id is not read. Its line goes, and the new one stands at the section's end, where no
		// line below it becomes a part of it.
		line := "- " + key + ": " + value
		e.guard(line, e.okp, e.oks)
		e.del[hit] = true
		e.insAfter(e.bottom(), line)
		return
	}
	was := e.L[hit]
	e.L[hit] = was[:kind] + "- " + key + ": " + value
	e.guard(e.L[hit], e.okp, e.oks)
	e.dropSub(hit, was, e.hs+1, e.he)
}

func (e *snapshotEdit) setBlock(section, key, file string, content []string) {
	for _, ln := range content {
		if strings.HasPrefix(snapshotTrim(ln), "#") {
			e.die(snapshotShape, "refused: a --set-block content line begins with #: %s", ln)
		}
		if e.fb && snapshotNamesPos(base.LowerASCII(ln)) {
			e.die(snapshotShape, "refused: Pipeline Position holds no position bullet, so the readers take the first line naming the position key anywhere, and this --set-block content line names it; write the position first with --set %s <file> \"Pipeline Position\": %s", snapshotPosKey, ln)
		}
		if snapshotReadsAsPos(ln) || snapshotReadsAsSprint(ln) {
			e.die(snapshotShape, "refused: a --set-block content line reads as a position or %s bullet: %s", snapshotSprintKey, ln)
		}
	}
	if len(content) == 0 {
		e.die(snapshotShape, "refused: could not read any line of %s", file)
	}
	if key == snapshotPosKey || key == snapshotSprintKey || snapshotReadsAsPos("- "+key+":") || snapshotReadsAsSprint("- "+key+":") {
		e.die(snapshotShape, "refused: %s is single-valued and is written with --set", key)
	}
	m, hit := e.keyFind(key, e.hs+1, e.he)
	if m > 1 {
		panic(&snapshotRefusal{Code: snapshotManyMatch})
	}
	kind, at := 0, e.bottom()
	if m == 0 {
		if (e.inSection(e.hs, SnapshotSectionPosition) || e.inSection(e.hs, SnapshotSectionSprint)) && !e.allow[key] {
			e.die(snapshotShape, "refused: %s is not in %s and not in the create allowlist (the keys a new snapshot carries there and the extra list)", key, e.sect[e.hs])
		}
	} else {
		_, kind, _ = snapshotKeyHit(e.L[hit], key)
		at = hit
		for i := hit + 1; i <= snapshotBlockEnd(e.L, hit); i++ {
			e.del[i] = true
		}
	}
	keyLine := strings.Repeat(" ", kind) + "- " + key + ": |"
	if m == 1 {
		e.L[hit] = keyLine
	} else {
		e.insAfter(at, keyLine)
	}
	pad := strings.Repeat(" ", kind+4)
	for _, ln := range content {
		cl := ""
		if !snapshotBlank(ln) {
			cl = pad + ln
		}
		e.insAfter(at, cl)
	}
}

func snapshotRowText(cells []string, piped bool) (joined, text string) {
	joined = strings.Join(cells, " | ")
	if piped {
		return joined, "| " + joined + " |"
	}
	return joined, joined
}

// row applies the In-Flight table operations. The table reader gives every position: the header, its
// columns, the rows.
func (e *snapshotEdit) row(A, B, C string) {
	op := e.op.Name
	t := e.m1bTable(-1, -1)
	hdr, nc, sc, piped := t.HeaderLine, t.Columns, t.StatusColumn, t.HeaderPiped
	headerNew := false
	last := hdr
	if hdr < 0 {
		if op != "row-add" {
			e.die(snapshotNoSection, "no In-Flight Teammates header row; the section exists, so write the header with --line-add '%s' '%s'", SnapshotSectionInflight, InflightHeader)
		}
		head, _ := m1bCells(InflightHeader)
		nc, sc, piped, headerNew = len(head), len(head)-1, false, true
		last = e.bottom()
		e.insAfter(last, InflightHeader)
	}
	var data []InflightRow
	for _, r := range t.Rows {
		if hdr >= 0 && r.Line > hdr {
			last = r.Line
			if !r.Separator {
				data = append(data, r)
			}
		}
	}
	// The new row of --row-add and of --row-replace: the header's cell count, a status word, guarded text.
	var joined, rowText string
	var newCells []string
	if op == "row-add" || op == "row-replace" {
		src := A
		if op == "row-replace" {
			src = B
		}
		newCells, _ = m1bCells(src)
		if len(newCells) != nc {
			panic(&snapshotRefusal{Code: snapshotCellCount, Detail: fmt.Sprintf("the row has %d cells, the header %d", len(newCells), nc)})
		}
		joined, rowText = snapshotRowText(newCells, piped)
		e.guard(rowText, false, false)
		if sc >= 0 && !SnapshotStatusOK(newCells[sc]) {
			e.die(snapshotShape, "refused: the status cell '%s' is not %s", newCells[sc], snapshotStatusWords)
		}
	}
	if op == "row-add" {
		if !headerNew {
			mine := snapshotIDTokens(newCells[0])
			for _, r := range data {
				if len(r.Cells) == 0 {
					continue
				}
				if _, clash := snapshotShare(mine, snapshotIDTokens(r.Cells[0])); !clash {
					continue
				}
				if have, _ := snapshotRowText(r.Cells, false); have != joined {
					panic(&snapshotRefusal{Code: snapshotShape, Word: SnapshotRefusedRowExists,
						Detail: "refused: an existing row already carries this agent id with different cells; rewrite it with --row-replace <agent> <row>: " + e.L[r.Line]})
				}
				e.res.Note = snapshotSay + "--row-add: an existing row already carries this agent id; nothing added"
				return
			}
		}
		e.insAfter(last, rowText)
		return
	}
	m, hit := 0, InflightRow{}
	for _, r := range data {
		if len(r.Cells) == 0 {
			continue
		}
		if w := base.FieldsBlank(r.Cells[0]); len(w) > 0 && w[0] == A {
			m++
			hit = r
		}
	}
	if m == 0 {
		panic(&snapshotRefusal{Code: snapshotNoMatch})
	}
	if m > 1 {
		panic(&snapshotRefusal{Code: snapshotManyMatch})
	}
	switch op {
	case "row-delete":
		e.del[hit.Line] = true
	case "row-replace":
		mine := snapshotIDTokens(newCells[0])
		for _, r := range data {
			if r.Line == hit.Line || len(r.Cells) == 0 {
				continue
			}
			if id, clash := snapshotShare(mine, snapshotIDTokens(r.Cells[0])); clash {
				e.die(snapshotShape, "refused: the new agent cell carries %s, which another row already carries: %s", id, e.L[r.Line])
			}
		}
		e.L[hit.Line] = rowText
	default:
		col, value := InflightStatusCell, B
		if op == "row-set" {
			col, value = B, C
		}
		at := -1
		for j, c := range t.Header {
			if c == col {
				at = j
			}
		}
		if at < 0 {
			e.die(snapshotShape, "refused: the header names no column %s", col)
		}
		if col == InflightStatusCell && !SnapshotStatusOK(value) {
			e.die(snapshotShape, "refused: %s is not %s", value, snapshotStatusWords)
		}
		if len(hit.Cells) != nc {
			panic(&snapshotRefusal{Code: snapshotCellCount, Detail: fmt.Sprintf("the row has %d cells, the header %d", len(hit.Cells), nc)})
		}
		cells := append([]string(nil), hit.Cells...)
		cells[at] = snapshotTrim(value)
		_, e.L[hit.Line] = snapshotRowText(cells, piped)
		e.guard(e.L[hit.Line], false, false)
	}
}
