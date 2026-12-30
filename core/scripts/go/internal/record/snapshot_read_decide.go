package record

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// SnapshotSectionSpan is one second-level section of a snapshot: where its heading is and where it ends.
type SnapshotSectionSpan struct {
	Name string // the heading's text after the marks
	Line int    // index of the heading's line in Lines, from 0
	End  int    // index of the first line after the section: the next heading, or the line count
}

// SnapshotDoc is a snapshot read once. Lines is every line of the file in file order, each with its text as
// written (only the line terminator removed), lines inside a fence included; no line is dropped or merged.
type SnapshotDoc struct {
	Lines    []string
	Sections []SnapshotSectionSpan
}

// The words the position readers key on, and the labels that take a bullet out of the count.
var (
	snapshotPosWords  = []string{"current_step", "current step", "current_phase", "current phase"}
	snapshotPosLabels = []string{"prior", "superseded", "retained history"}
)

const (
	snapshotPosKey    = "current_step_file"
	snapshotSprintKey = "sprint_id"
	snapshotSubKey    = "sub_step"
	snapshotGateKey   = "last_gate_passed"
	snapshotBranchKey = "branch"
)

func snapshotIsHeading(line string) bool { return strings.HasPrefix(line, "## ") }

// snapshotHeadText is a heading line's text: the line less its marks and the blanks after them.
func snapshotHeadText(line string) string {
	return strings.TrimLeft(strings.TrimPrefix(line, "##"), " \t")
}

// SnapshotParse reads a snapshot's bytes into its lines and its sections.
func SnapshotParse(text []byte) SnapshotDoc {
	return snapshotDocOf(splitLines(text))
}

func snapshotDocOf(lines []string) SnapshotDoc {
	d := SnapshotDoc{Lines: lines}
	for i, l := range lines {
		if !snapshotIsHeading(l) {
			continue
		}
		if n := len(d.Sections); n > 0 {
			d.Sections[n-1].End = i
		}
		d.Sections = append(d.Sections, SnapshotSectionSpan{Name: snapshotHeadText(l), Line: i, End: len(lines)})
	}
	return d
}

// Section finds the sections whose heading text begins with name. ok is true for exactly one; n says how many.
func (d SnapshotDoc) Section(name string) (span SnapshotSectionSpan, n int) {
	for _, s := range d.Sections {
		if strings.HasPrefix(s.Name, name) {
			n++
			if n == 1 {
				span = s
			}
		}
	}
	return span, n
}

func snapshotTrim(s string) string { return strings.Trim(s, " \t") }

func snapshotBlank(s string) bool { return snapshotTrim(s) == "" }

// snapshotIndent is how many blanks and tabs open a line.
func snapshotIndent(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

// snapshotKeyHit says whether a line is the bullet of a key: a dash, the key (optionally bold), a colon.
// value is what follows the colon, trimmed; indent is the line's.
func snapshotKeyHit(line, key string) (value string, indent int, ok bool) {
	rest := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(rest, "-") {
		return "", 0, false
	}
	after := strings.TrimLeft(rest[1:], " \t")
	if len(after) == len(rest[1:]) {
		return "", 0, false // no blank after the dash
	}
	s := strings.TrimPrefix(after, "**")
	if !strings.HasPrefix(s, key) {
		return "", 0, false
	}
	s = strings.TrimPrefix(s[len(key):], "**")
	if !strings.HasPrefix(s, ":") {
		return "", 0, false
	}
	s = strings.TrimPrefix(s[1:], "**")
	return snapshotTrim(s), snapshotIndent(line), true
}

// snapshotBlockEnd is the index of the last line of the block a line opens: every later line that is more
// indented, blank lines between them stepped over.
func snapshotBlockEnd(lines []string, i int) int {
	ind, e := snapshotIndent(lines[i]), i
	for k := i + 1; k < len(lines); k++ {
		if snapshotBlank(lines[k]) {
			continue
		}
		if snapshotIndent(lines[k]) <= ind {
			break
		}
		e = k
	}
	return e
}

var snapshotBulletRE = regexp.MustCompile(`^[ \t]*-[ \t]`)

// snapshotContinuations marks every line that continues a dash bullet above it (a wrapped item or a block
// scalar). A key or a match is never looked for on such a line.
func snapshotContinuations(lines []string) []bool {
	cont := make([]bool, len(lines))
	for i := 0; i < len(lines); i++ {
		if !snapshotBulletRE.MatchString(lines[i]) {
			continue
		}
		if e := snapshotBlockEnd(lines, i); e > i {
			for k := i + 1; k <= e; k++ {
				cont[k] = true
			}
			i = e
		}
	}
	return cont
}

// SnapshotKey reads a key's value in a section named by the start of its heading. ok is false when the
// section is not there exactly once or the key is not there exactly once.
func SnapshotKey(d SnapshotDoc, section, key string) (value string, ok bool) {
	span, n := d.Section(section)
	if n != 1 {
		return "", false
	}
	cont := snapshotContinuations(d.Lines)
	hits := 0
	for i := span.Line + 1; i < span.End; i++ {
		if cont[i] {
			continue
		}
		if v, _, hit := snapshotKeyHit(d.Lines[i], key); hit {
			hits++
			value = v
		}
	}
	return value, hits == 1
}

// snapshotNamesPos says whether lower-cased text names the position key in any of its spellings.
func snapshotNamesPos(lower string) bool {
	for _, w := range snapshotPosWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// snapshotReadsAsPos says whether a line reads as a position line to any reader arm: the key is named
// before the line's first colon, with any bullet character or none.
func snapshotReadsAsPos(line string) bool {
	t := base.LowerASCII(line)
	i := strings.Index(t, ":")
	return i >= 0 && snapshotNamesPos(t[:i])
}

// snapshotCountedPos says whether a line is a position bullet the readers count: a dash bullet naming the key
// before its first colon, with no label word before that colon. lead is as snapshotCountedBy takes it.
func snapshotCountedPos(line, lead string) bool {
	return snapshotCountedBy(line, lead, snapshotNamesPos)
}

// snapshotCountedBy says whether a line is a dash bullet whose text before its first colon names a key (as
// names judges it, on lower-cased text) and carries no label word. lead is the bytes that may stand before the
// dash: the readers of the file take base.SpacesC there, and the update, when it asks whether the file holds a
// position bullet, only base.Blanks. snapshotLeadEither stands for the spaces of either locale.
const snapshotLeadEither = "\x00either"

func snapshotCountedBy(line, lead string, names func(lower string) bool) bool {
	t := base.LowerASCII(line)
	i := strings.Index(t, ":")
	if i < 0 {
		return false
	}
	pre := t[:i]
	led := strings.TrimLeft(pre, lead)
	if lead == snapshotLeadEither {
		led = strings.TrimLeftFunc(pre, base.IsSpaceEither)
	}
	if !strings.HasPrefix(led, "-") || !names(pre) {
		return false
	}
	for _, l := range snapshotPosLabels {
		if strings.Contains(pre, l) {
			return false
		}
	}
	return true
}

var snapshotSprintLineRE = regexp.MustCompile(`^[ \t]*- *[*]*` + snapshotSprintKey + `:`)

// snapshotReadsAsSprint says whether a line reads as the sprint id line.
func snapshotReadsAsSprint(line string) bool { return snapshotSprintLineRE.MatchString(line) }

// SnapshotPositionReading is what the position readers take from a snapshot.
type SnapshotPositionReading struct {
	StepFile   string   // the step file read; "" when ambiguous or when nothing names it
	Bullets    int      // how many position bullets of Pipeline Position count (labelled ones do not)
	Names      []string // every distinct file name the counted bullets give, in order
	Ambiguous  bool     // two or more counted bullets naming different files
	FromBullet bool     // StepFile came from a bullet of Pipeline Position, by the spaces of either locale
	Loose      bool     // StepFile came from the first line anywhere naming the key (no such bullet)
	NotText    bool     // the snapshot is not UTF-8 text or holds a NUL byte: the shell may read another file, or none
}

var (
	snapshotPosTickRE = regexp.MustCompile("^`([^`]+)`.*$")
	snapshotPosDashRE = regexp.MustCompile(`^([^[:space:]]+)[[:space:]]+—.*$`)
)

// snapshotPosValue is the step file a counted bullet names: the text after the first colon, less bullet
// marks, a quoted name taken alone, a trailing remark after a long dash dropped.
func snapshotPosValue(line string) string {
	s := line
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimLeft(s, "-* \t\n\v\f\r")
	s = strings.TrimRight(s, " \t\n\v\f\r")
	s = snapshotPosTickRE.ReplaceAllString(s, "$1")
	s = snapshotPosDashRE.ReplaceAllString(s, "$1")
	return strings.Trim(s, "`*")
}

var snapshotPosDashEitherRE = regexp.MustCompile(`^([^` + base.SpaceEitherClass[1:] + `+)` + base.SpaceEitherClass + `+—.*$`)

// snapshotPosValueEither is snapshotPosValue with the spaces of either locale.
func snapshotPosValueEither(line string) string {
	s := line
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimLeftFunc(s, func(r rune) bool { return r == 0x2D || r == 0x2A || base.IsSpaceEither(r) })
	s = strings.TrimRightFunc(s, base.IsSpaceEither)
	s = snapshotPosTickRE.ReplaceAllString(s, "$1")
	s = snapshotPosDashEitherRE.ReplaceAllString(s, "$1")
	return strings.Trim(s, "`*")
}

// snapshotPosBase is a position value's file name: its first word, trailing punctuation and directories gone.
func snapshotPosBase(value string) string {
	f := base.FieldsAwk(value)
	if len(f) == 0 {
		return ""
	}
	s := strings.TrimRight(f[0], "`*,.;:)")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// SnapshotPosition reads the position as the stop guard does: the counted bullets of the
// Pipeline Position section. Two that name different files, read with the spaces of the C locale or with
// those of either locale, are ambiguous; one bullet is one file, by the spaces of either. With none
// counted, a bullet that only the spaces of either locale make one is read, and then the first line anywhere
// that names the key. NotText is set for a snapshot the shell may read otherwise; the caller takes the
// side that refuses.
func SnapshotPosition(d SnapshotDoc) SnapshotPositionReading {
	r := SnapshotPositionReading{NotText: !snapshotIsText(d)}
	var bullets []string
	for _, l := range snapshotSectionLines(d, SnapshotSectionPosition) {
		if snapshotCountedPos(l, base.SpacesC) {
			bullets = append(bullets, l)
		}
	}
	r.Bullets = len(bullets)
	r.Names = snapshotPosNames(bullets, snapshotPosValue)
	var either []string
	for _, l := range snapshotSectionLines(d, SnapshotSectionPosition) {
		if snapshotCountedPos(l, snapshotLeadEither) {
			either = append(either, l)
		}
	}
	all := snapshotNamesUnion(r.Names, snapshotPosNames(either, snapshotPosValue))
	two := len(all) >= 2 || len(snapshotPosNames(either, snapshotPosValueEither)) >= 2
	switch {
	case two:
		r.Ambiguous = true
	case len(bullets) >= 1:
		r.StepFile, r.FromBullet = snapshotPosValueEither(bullets[0]), true
	case len(either) >= 1:
		r.StepFile, r.FromBullet = snapshotPosValueEither(either[0]), true
	default:
		for _, l := range d.Lines {
			if !snapshotNamesPos(base.LowerASCII(l)) {
				continue
			}
			s := l
			if i := strings.Index(s, ":"); i >= 0 {
				s = s[i+1:]
			}
			r.StepFile, r.Loose = strings.Trim(s, "-* "), true
			break
		}
	}
	return r
}

// snapshotSectionLines is the lines under every heading that opens with a section's name, the headings
// themselves left out, in file order.
func snapshotSectionLines(d SnapshotDoc, section string) []string {
	var out []string
	in := false
	for _, l := range d.Lines {
		if strings.HasPrefix(l, "## "+section) {
			in = true
			continue
		}
		if snapshotIsHeading(l) {
			in = false
		}
		if in {
			out = append(out, l)
		}
	}
	return out
}

// m1bStepValue is the text of a step file bullet as the resume preflight takes it: as snapshotPosValue, but the
// end of the line is left as it stands, so a carriage return there stays in the name.
func m1bStepValue(line string) string {
	s := line
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimLeft(s, "-*"+base.SpacesC)
	s = snapshotPosTickRE.ReplaceAllString(s, "$1")
	return strings.TrimLeft(s, "`*")
}

// snapshotNamesUnion is a and then every name of b that a does not hold.
func snapshotNamesUnion(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, n := range b {
		seen := false
		for _, have := range out {
			seen = seen || have == n
		}
		if !seen {
			out = append(out, n)
		}
	}
	return out
}

// snapshotPosNames is the distinct file names a list of counted bullets gives, in order, value reading the
// text of each; a bullet that gives none adds none.
func snapshotPosNames(bullets []string, value func(line string) string) []string {
	var names []string
	for _, b := range bullets {
		name := snapshotPosBase(value(b))
		if name == "" {
			continue
		}
		seen := false
		for _, have := range names {
			if have == name {
				seen = true
			}
		}
		if !seen {
			names = append(names, name)
		}
	}
	return names
}

// snapshotNamesStepFile says whether lower-cased text, a line's part before its first colon, names the step
// file key and no shorter one.
func snapshotNamesStepFile(lower string) bool {
	words := []string{"current", "step", "file"}
	for at := 0; at < len(lower); at++ {
		i, hit := at, true
		for n, w := range words {
			if n > 0 {
				i++ // the one byte between two words
			}
			if i > len(lower) || !strings.HasPrefix(lower[i:], w) {
				hit = false
				break
			}
			i += len(w)
		}
		if hit {
			return true
		}
	}
	return false
}

var snapshotStepColonRE = regexp.MustCompile(`^` + base.SpaceEitherClass + `*-[^:]*current(?s:.)step(?s:.)file[^:]*:`)

// snapshotStepColon says whether a line is a step file bullet when the key is read on the whole line; the
// label words are read as snapshotCountedBy reads them.
func snapshotStepColon(line string) bool {
	t := base.LowerASCII(line)
	if !snapshotStepColonRE.MatchString(t) {
		return false
	}
	pre, _, _ := strings.Cut(t, ":")
	for _, l := range snapshotPosLabels {
		if strings.Contains(pre, l) {
			return false
		}
	}
	return true
}

// SnapshotStepFileReading is the step file as the resume preflight reads it.
type SnapshotStepFileReading struct {
	Name      string   // the one file name the counted bullets give; "" with none, and with two or more
	Bullets   int      // how many step file bullets of Pipeline Position count (labelled ones do not)
	Names     []string // every distinct file name they give, in order
	Ambiguous bool     // two or more different names
}

// SnapshotStepFile reads the step file from the bullets of Pipeline Position that name the step file key
// itself. It is narrower than SnapshotPosition, which also counts a bullet naming the step or the phase: a
// snapshot that holds a phase bullet beside its step file bullet reads here as one name, and there as two.
// A second name given by a bullet that only the reading of either locale counts makes the file ambiguous.
// A snapshot that is not UTF-8 text, or holds a NUL byte, gives no name.
func SnapshotStepFile(d SnapshotDoc) SnapshotStepFileReading {
	var r SnapshotStepFileReading
	var bullets []string
	for _, l := range snapshotSectionLines(d, SnapshotSectionPosition) {
		if snapshotCountedBy(l, base.SpacesC, snapshotNamesStepFile) {
			bullets = append(bullets, l)
		}
	}
	r.Bullets = len(bullets)
	r.Names = snapshotPosNames(bullets, m1bStepValue)
	var either []string
	for _, l := range snapshotSectionLines(d, SnapshotSectionPosition) {
		if snapshotStepColon(l) {
			either = append(either, l)
		}
	}
	value := func(l string) string {
		v := l
		if i := strings.Index(v, ":"); i >= 0 {
			v = v[i+1:]
		}
		return m1bStepValue(":" + strings.TrimLeftFunc(v, func(r rune) bool { return r == 0x2D || r == 0x2A || base.IsSpaceEither(r) }))
	}
	if all := snapshotNamesUnion(r.Names, snapshotPosNames(either, value)); len(all) >= 2 {
		r.Names, r.Ambiguous = all, true
		return r
	}
	switch len(r.Names) {
	case 0:
	case 1:
		if snapshotIsText(d) {
			r.Name = r.Names[0]
		}
	default:
		r.Ambiguous = true
	}
	return r
}

// snapshotIsText says whether every line of a snapshot is UTF-8 text with no NUL byte in it.
func snapshotIsText(d SnapshotDoc) bool {
	for _, l := range d.Lines {
		if !utf8.ValidString(l) || strings.IndexByte(l, 0) >= 0 {
			return false
		}
	}
	return true
}

var snapshotSprintValueRE = regexp.MustCompile(`^- *[*]*` + snapshotSprintKey + `:[*]* *([0-9][0-9]*)`)

// SnapshotSprintID is the sprint the snapshot records: the digits of the first sprint id line at the left
// margin, anywhere in the file. ok is false when no line carries one.
func SnapshotSprintID(d SnapshotDoc) (id string, ok bool) {
	for _, l := range d.Lines {
		if m := snapshotSprintValueRE.FindStringSubmatch(l); m != nil {
			return m[1], true
		}
	}
	return "", false
}

var snapshotBranchLineRE = regexp.MustCompile("^[[:space:]]*[-*]*[[:space:]]*[*`]*(current_|git_|finalized_)?" + snapshotBranchKey + "[*`]*[[:space:]]*:")

// SnapshotBranchLine says whether a line reads as the recorded branch, in any letter case.
func SnapshotBranchLine(line string) bool {
	return snapshotBranchLineRE.MatchString(base.LowerASCII(line))
}

// snapshotBranchCut is the characters that open and end a recorded branch's value.
const snapshotBranchCut = " \t\n\v\f\r*`"

// SnapshotBranchValue is the branch a line records: the text after the line's first colon, less the blanks,
// stars and ticks before it, up to the next one of those. "" for a line that does not read as the recorded
// branch, and for one that records nothing.
func SnapshotBranchValue(line string) string {
	if !SnapshotBranchLine(line) {
		return ""
	}
	s := strings.TrimLeft(line[strings.Index(line, ":")+1:], snapshotBranchCut)
	if i := strings.IndexAny(s, snapshotBranchCut); i >= 0 {
		s = s[:i]
	}
	return s
}

var snapshotBranchEitherRE = regexp.MustCompile("^" + base.SpaceEitherClass + "*[-*]*" + base.SpaceEitherClass + "*[*`]*(current_|git_|finalized_)?" + snapshotBranchKey + "[*`]*" + base.SpaceEitherClass + "*:")

// snapshotBranchEitherValue is the branch a line records when its spaces are those of either locale; ""
// for a line that does not read as the recorded branch so.
func snapshotBranchEitherValue(line string) string {
	if !snapshotBranchEitherRE.MatchString(base.LowerASCII(line)) {
		return ""
	}
	cut := func(r rune) bool { return r == 0x2A || r == 0x60 || base.IsSpaceEither(r) }
	s := strings.TrimLeftFunc(line[strings.Index(line, ":")+1:], cut)
	if i := strings.IndexFunc(s, cut); i >= 0 {
		s = s[:i]
	}
	return s
}

// SnapshotBranchConflict says whether the snapshot records a branch that SnapshotBranch does not give: the
// first line that reads as the recorded branch with the spaces of either locale records another value, or
// one where SnapshotBranch finds none. A caller that checks the branch refuses on it.
func SnapshotBranchConflict(d SnapshotDoc) bool {
	plain, _ := SnapshotBranch(d)
	for _, section := range []string{SnapshotSectionPosition, SnapshotSectionActivity} {
		for _, l := range snapshotSectionLines(d, section) {
			if snapshotBranchEitherRE.MatchString(base.LowerASCII(l)) {
				return snapshotBranchEitherValue(l) != plain
			}
		}
	}
	return false
}

// SnapshotBranch is the branch the snapshot records, as the resume preflight reads it: the value of the
// first line that reads as the recorded branch, looking through Pipeline Position and then through Recent
// Activity. ok is false when no line there reads as one, and when that first line records nothing.
func SnapshotBranch(d SnapshotDoc) (branch string, ok bool) {
	for _, section := range []string{SnapshotSectionPosition, SnapshotSectionActivity} {
		for _, l := range snapshotSectionLines(d, section) {
			if SnapshotBranchLine(l) {
				branch = SnapshotBranchValue(l)
				return branch, branch != ""
			}
		}
	}
	return "", false
}

// snapshotGateLines are the two lines the gate op writes for one passed gate: the field under Pipeline
// Position and the entry under Recent Activity. utc is YYYY-MM-DDTHH:MM:SSZ.
func snapshotGateLines(label, utc, nonce string) (field, entry string) {
	minute := utc
	if len(utc) >= 4 {
		minute = utc[:len(utc)-4]
	}
	return "- " + snapshotGateKey + ": " + label + " (" + utc + ")", "- " + minute + "Z gate " + label + " passed (nonce " + nonce + ")"
}

// SnapshotGateRecorded says whether the snapshot already holds a whole line the gate op wrote for this gate:
// the field in Pipeline Position or the entry in Recent Activity. Either alone is enough; an indented copy,
// a line that only quotes the text, and a line in another section do not count.
func SnapshotGateRecorded(d SnapshotDoc, label, utc, nonce string) bool {
	field, entry := snapshotGateLines(label, utc, nonce)
	want := ""
	for _, l := range d.Lines {
		if snapshotIsHeading(l) {
			want = ""
			switch t := base.TrimSpaceC(l[3:]); {
			case strings.HasPrefix(t, SnapshotSectionPosition):
				want = field
			case strings.HasPrefix(t, SnapshotSectionActivity):
				want = entry
			}
			continue
		}
		if want != "" && l == want {
			return true
		}
	}
	return false
}

var (
	snapshotStampRE = regexp.MustCompile(`^- ([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2})?)Z`)
	snapshotDateRE  = regexp.MustCompile(`^- ([0-9]{4}-[0-9]{2}-[0-9]{2}) `)
)

// SnapshotStampKey is the key of a stamped activity entry's first line: its UTC stamp to the second, or a
// date-only stamp taken at midnight; "" for a line that carries neither form.
func SnapshotStampKey(line string) string {
	if m := snapshotStampRE.FindStringSubmatch(line); m != nil {
		if len(m[1]) == 16 {
			return m[1] + ":00"
		}
		return m[1]
	}
	if m := snapshotDateRE.FindStringSubmatch(line); m != nil {
		return m[1] + "T00:00:00"
	}
	return ""
}
