package checks

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The eight retro checks as decisions over plain data. Each answers one closeMandCheck; the verb reads what
// they are given and prints what they answer.

// The three states of a check. A check that could not read its input is a FAIL that is also Broken: it is
// never a skip and never a pass.
const (
	closeMandPass = "PASS"
	closeMandFail = "FAIL"
	closeMandSkip = "SKIP"
)

// closeMandWhy is one reason a check failed.
type closeMandWhy struct {
	Path string
	Line int
	Text string
}

// closeMandCheck is one check's answer.
type closeMandCheck struct {
	N      int
	Title  string // the check line's text after its number
	Rule   string // the finding rule of its failures
	State  string
	Note   string // why it was skipped, or what a pass or a failure rests on
	Whys   []closeMandWhy
	Broken bool // an input that is there could not be read, or a command could not be run
}

func (c closeMandCheck) pass(note string) closeMandCheck {
	c.State, c.Note = closeMandPass, note
	return c
}

func (c closeMandCheck) skip(note string) closeMandCheck {
	c.State, c.Note = closeMandSkip, note
	return c
}

func (c closeMandCheck) fail(note string, whys ...closeMandWhy) closeMandCheck {
	c.State, c.Note, c.Whys = closeMandFail, note, whys
	return c
}

func (c closeMandCheck) broken(path, text string) closeMandCheck {
	c = c.fail("could not be judged", closeMandWhy{Path: path, Text: text})
	c.Broken = true
	return c
}

// closeMandLines is what a check prints: its own line, then its verdict line.
func closeMandLines(c closeMandCheck) []string {
	verdict := "  CHECK " + strconv.Itoa(c.N) + ": " + c.State
	switch {
	case c.Note == "":
	case c.State == closeMandSkip:
		verdict += " (" + c.Note + ")"
	default:
		verdict += " — " + c.Note
	}
	return []string{"[Check " + strconv.Itoa(c.N) + "] " + c.Title + "...", verdict}
}

// closeMandSum is the answer over every check.
type closeMandSum struct {
	Exit     int
	Examined string // how many checks were printed, the skipped ones included
	Skipped  string // the numbers of the skipped ones, ascending, one blank between two
	Lines    []string
}

// closeMandTotal sums the checks up. A failure is exit 1; exit 2 is a series whose only failures are inputs
// that could not be read.
func closeMandTotal(sprint string, checks []closeMandCheck) closeMandSum {
	var skipped, failed []string
	exit := 0
	for _, c := range checks {
		n := strconv.Itoa(c.N)
		switch {
		case c.State == closeMandSkip:
			skipped = append(skipped, n)
		case c.State == closeMandPass:
		case c.Broken:
			failed = append(failed, n)
			if exit == 0 {
				exit = 2
			}
		default:
			failed = append(failed, n)
			exit = 1
		}
	}
	all, list := strconv.Itoa(len(checks)), strings.Join(skipped, " ")
	s := closeMandSum{Exit: exit, Examined: all, Skipped: list}
	verified := strconv.Itoa(len(checks) - len(skipped))
	const head = "VALIDATE-MANDATORY-RULES: "
	switch {
	case len(checks) == 0:
		s.Exit = 2
		s.Lines = []string{head + "FAIL", "  Sprint " + sprint + ": no check ran"}
	case len(failed) > 0:
		s.Lines = []string{head + "FAIL", "  Sprint " + sprint + ": " + strconv.Itoa(len(failed)) + " check(s) failed (check " + strings.Join(failed, " ") + ")"}
		if list != "" {
			s.Lines = append(s.Lines, "  "+strconv.Itoa(len(skipped))+" SKIPPED (check "+list+").")
		}
	case list == "":
		s.Lines = []string{head + "PASS", "  Sprint " + sprint + ": all " + all + " checks passed"}
	default:
		s.Lines = []string{
			head + "PASS WITH SKIPS",
			"  Sprint " + sprint + ": " + verified + " of " + all + " checks verified; " + strconv.Itoa(len(skipped)) + " SKIPPED (check " + list + ").",
			"  A skipped check is not a passed one. Each skip is legitimate on its own terms,",
			"  but the verified floor here is " + verified + ", not " + all + " -- read the CHECK lines above.",
		}
	}
	return s
}

// closeMandSprint reads the sprint argument: a positive number written with ASCII digits and no leading zero.
func closeMandSprint(args []string) (n int, ok bool) {
	if len(args) != 1 || !record.CloseTextAllDigits(args[0]) || args[0][0] == '0' {
		return 0, false
	}
	n, err := strconv.Atoi(args[0])
	return n, err == nil
}

// The three things a path can be to a check: a file (links followed), nothing a file reader takes, or a
// place that could not be looked at.
const (
	closeMandAbsent = iota
	closeMandFile
	closeMandUnreadable
)

// closeMandText is a file as a check gets it.
type closeMandText struct {
	Path string // as a message names it
	Kind int
	Data string
	Err  string // why it could not be read
}

// closeMandCallee is what a check that asks another program got back.
type closeMandCallee struct {
	Exit    int
	Err     string // it could not be started, or was stopped
	Status  string
	Outcome string
	Sha     string
	Found   []string // its findings, each with its code, in its own order
	Out     []string // what it printed, line by line
}

func (c closeMandCallee) passed() bool { return c.Exit == 0 && c.Err == "" && c.Status == "" }

// says is how a callee that did not pass is described: by every finding it returned, or by the given lines of
// what it printed when it returned none.
func (c closeMandCallee) says(lines []string) string {
	s := "exited " + strconv.Itoa(c.Exit)
	if c.Err != "" {
		s = "could not be run (" + c.Err + ")"
	}
	if c.Outcome != "" {
		s += " (" + c.Outcome + ")"
	}
	if c.Status != "" {
		s += " with status " + c.Status
	}
	if len(c.Found) > 0 {
		return s + ". Findings: " + strings.Join(c.Found, " | ")
	}
	if len(lines) > 0 {
		s += ". Output: " + strings.Join(lines, " | ")
	}
	return s
}

func closeMandHead(lines []string, n int) []string {
	if len(lines) > n {
		return lines[:n]
	}
	return lines
}

func closeMandTail(lines []string, n int) []string {
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}

// closeMandEvidence is check 1.
func closeMandEvidence(branch string, got closeMandCallee) closeMandCheck {
	c := closeMandCheck{N: 1, Title: "Party mode transcript + SHA citation", Rule: "Check1_PARTY_MODE"}
	if got.passed() {
		return c.pass("")
	}
	return c.fail("", closeMandWhy{Path: branch, Text: CloseRetroEvidenceVerb + " " + got.says(closeMandHead(got.Out, 5))})
}

// closeMandCycles is check 2. The cycle log is what says a project records its cycles there: without it
// there is nothing to count.
func closeMandCycles(log closeMandText, branch string, got closeMandCallee) closeMandCheck {
	c := closeMandCheck{N: 2, Title: "Review cycles committed for the retro", Rule: "Check2_CYCLE_COMMITS"}
	switch {
	case log.Kind == closeMandAbsent:
		return c.skip("no " + log.Path + " — per-artifact-changelog model")
	case log.Kind == closeMandUnreadable:
		return c.broken(log.Path, "cannot be read: "+log.Err)
	case got.passed():
		return c.pass("")
	}
	return c.fail("", closeMandWhy{Path: branch, Text: CloseCycleCommitsVerb + " " + got.says(closeMandTail(got.Out, 3))})
}

// closeMandStatus is a sprint status file as check 3 gets it: the reader's own answer, and the bytes.
type closeMandStatus struct {
	Path  string
	Found bool
	Err   string
	File  record.SprintFile
}

// closeMandGap says whether a byte parts a key's colon from its value: any white space of ASCII.
func closeMandGap(b byte) bool { return b == ' ' || b >= '\t' && b <= '\r' }

// closeMandWritten is a key's value exactly as each line that may be the one carrying it writes it, only
// the blanks before it taken off and, for a key that does not open its line, double quotes taken out. A
// line carries the key for certain when white space of ASCII follows the key's colon; a line where another separator follows it may be read as carrying
// it. The values are those of every such line from the first, up to and with the first that carries it for
// certain; where none does for certain, the last value is "". margin says the key opens its line, and the
// value is what follows it there; otherwise the key may stand anywhere in a line, and the value is what
// follows the last one on it, which may be nothing.
func closeMandWritten(lines []string, key string, margin bool) (values []string) {
	key += ":"
	for _, l := range lines {
		if !closeMandCarries(l, key, margin, true) {
			continue
		}
		v := l[len(key):]
		if !margin {
			v = l[strings.LastIndex(l, key)+len(key):]
		}
		for v != "" && base.IsBlank(v[0]) {
			v = v[1:]
		}
		if !margin {
			v = strings.ReplaceAll(v, `"`, "")
		}
		values = append(values, v)
		if closeMandCarries(l, key, margin, false) {
			return values
		}
	}
	return append(values, "")
}

// closeMandNot is the first of the values that is not want; ok is true when every one is.
func closeMandNot(values []string, want string) (first string, ok bool) {
	for _, v := range values {
		if v != want {
			return v, false
		}
	}
	return want, true
}

// closeMandCarries says whether a line holds the key, its colon included, with white space after it: at the
// line's start for margin, anywhere otherwise.
func closeMandCarries(l, key string, margin, wide bool) bool {
	for at := strings.Index(l, key); at >= 0; {
		end := at + len(key)
		gap := end < len(l) && closeMandGap(l[end])
		if r, _ := utf8.DecodeRuneInString(l[end:]); wide && end < len(l) {
			gap = record.CloseTextIsSpace(r)
		}
		if gap && (at == 0 || !margin) {
			return true
		}
		next := strings.Index(l[end:], key)
		if next < 0 {
			return false
		}
		at = end + next
	}
	return false
}

// closeMandBlock is the lines under the first line that opens with the key at the margin, up to the next
// line that opens with a small letter. ok is false when no line opens with it.
func closeMandBlock(lines []string, key string) (block []string, ok bool) {
	for _, l := range lines {
		switch {
		case !ok:
			ok = strings.HasPrefix(l, key+":")
		case l != "" && l[0] >= 'a' && l[0] <= 'z':
			return block, true
		default:
			block = append(block, l)
		}
	}
	return block, ok
}

// closeMandEnvelope is check 3. The sprint is closed when the status reader says so AND the file writes it
// plainly: `done` and nothing beside it on the line.
func closeMandEnvelope(n int, st closeMandStatus) closeMandCheck {
	c := closeMandCheck{N: 3, Title: "Sprint envelope status in " + closeMandStatusName, Rule: "Check3_ENVELOPE"}
	if st.Err != "" {
		return c.broken(st.Path, "cannot be read: "+st.Err)
	}
	if !st.Found {
		return c.fail("", closeMandWhy{Path: st.Path, Text: "not found"})
	}
	var whys []closeMandWhy
	add := func(line int, text string) { whys = append(whys, closeMandWhy{Path: st.Path, Line: line, Text: text}) }
	if !record.CloseTextValid(st.File.Raw) || strings.IndexByte(string(st.File.Raw), 0) >= 0 {
		return c.broken(st.Path, "is not text: it holds a NUL byte or bytes that are not UTF-8")
	}
	lines := record.CloseTextLines(string(st.File.Raw))
	// Every line that may be the one carrying a key must say the same; the message shows the first that
	// does not, or what the status reader read.
	if top, ok := closeMandNot(closeMandWritten(lines, "status", true), "done"); st.File.Status != "done" || !ok {
		if ok {
			top = st.File.Status
		}
		add(0, "top-level 'status:' is '"+top+"', expected 'done'")
	}
	key := "sprint_" + strconv.Itoa(n) + "_housekeeping"
	var house *record.SprintHousekeeping
	for i := range st.File.Housekeeping {
		if st.File.Housekeeping[i].Sprint == n {
			house = &st.File.Housekeeping[i]
			break
		}
	}
	block, ok := closeMandBlock(lines, key)
	if house == nil || !ok {
		add(0, "missing '"+key+":' block")
	} else {
		if envelope, ok := closeMandNot(closeMandWritten(block, "envelope_status", false), "done"); house.Fields["envelope_status"] != "done" || !ok {
			if ok {
				envelope = house.Fields["envelope_status"]
			}
			add(house.Line, key+".envelope_status is '"+envelope+"', expected 'done'")
		}
		empty := base.TrimBlank(house.Fields["closure_evidence"]) == ""
		for _, v := range closeMandWritten(block, "closure_evidence", false) {
			empty = empty || record.CloseTextStrip(v) == ""
		}
		if empty {
			add(house.Line, key+".closure_evidence is empty")
		}
	}
	if len(whys) > 0 {
		return c.fail("", whys...)
	}
	return c.pass("")
}

// closeMandPrereq is check 4: the project's own check of its deploy actions, where it ships one.
func closeMandPrereq(file closeMandText, got closeMandCallee) closeMandCheck {
	c := closeMandCheck{N: 4, Title: "Deploy-validate operator actions", Rule: "Check4_DEPLOY_VALIDATE"}
	switch {
	case file.Kind == closeMandAbsent:
		return c.skip("no " + file.Path + " — consumer-provided")
	case file.Kind == closeMandUnreadable:
		return c.broken(file.Path, "cannot be looked at: "+file.Err)
	case got.passed():
		return c.pass("")
	}
	return c.fail("", closeMandWhy{Path: file.Path, Text: got.says(closeMandTail(got.Out, 5))})
}

// closeMandBase is the commit check 5 measures from: the anchor of the sprint before. why says what stood in
// the way when there is none.
func closeMandBase(anchors closeMandText, got closeMandCallee) (sha, why string) {
	switch {
	case anchors.Kind == closeMandAbsent:
		return "", anchors.Path + " not found"
	case got.passed() && closeMandIsSha(got.Sha):
		return got.Sha, ""
	case got.passed():
		return "", ClosePriorAnchorVerb + " gave no commit"
	case len(got.Out) > 0:
		return "", strings.Join(closeMandHead(got.Out, 3), " ")
	}
	return "", ClosePriorAnchorVerb + " " + got.says(nil) + " without a message"
}

func closeMandIsSha(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !(s[i] >= '0' && s[i] <= '9' || s[i] >= 'a' && s[i] <= 'f') {
			return false
		}
	}
	return true
}

var closeMandTestRE = regexp.MustCompile(`\.(test|spec)\.`)

// closeMandSource is the changed files that are not tests by their own name. A directory's name never makes
// a file a test.
func closeMandSource(files []string) []string {
	var out []string
	for _, f := range files {
		if !closeMandTestRE.MatchString(f[strings.LastIndex(f, "/")+1:]) {
			out = append(out, f)
		}
	}
	return out
}

// closeMandNames splits a list of names that each end in a zero byte.
func closeMandNames(out []byte) []string {
	var names []string
	for _, n := range strings.Split(string(out), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

// closeMandSeen says whether a sprint's part of the gate log holds evidence that a person or a browser saw
// the change: the operator's confirmation, or one line naming playwright and its trace file.
func closeMandSeen(section []string) bool {
	for _, l := range section {
		l = base.LowerASCII(l)
		if strings.Contains(l, "user-confirmed") || strings.Contains(l, "playwright") && strings.Contains(l, ".zip") {
			return true
		}
	}
	return false
}

// closeMandWeb is what check 5 is given.
type closeMandWeb struct {
	Sprint   int
	Base     string // the commit measured from; "" when there is none
	NoBase   string // why there is none
	BaseDark bool   // it could not be asked for
	Files    []string
	DiffErr  string // the changed files could not be listed
	Log      closeMandText
	NotText  bool     // the gate log is not UTF-8 text or holds a NUL byte
	Unclear  bool     // a header of this sprint is followed by a separator outside ASCII
	Section  []string // the sprint's own part of the gate log
}

// closeMandUnclearHeader says whether a line opens as the sprint's header does and goes on with a separator
// outside ASCII, which one locale takes for the end of the number and another does not.
func closeMandUnclearHeader(log string, n int) bool {
	for _, l := range record.CloseTextLines(log) {
		if rest, ok := strings.CutPrefix(l, "## Gate Log: Sprint "+strconv.Itoa(n)); ok {
			if r, _ := utf8.DecodeRuneInString(rest); r >= utf8.RuneSelf && record.CloseTextIsSpace(r) {
				return true
			}
		}
	}
	return false
}

// closeMandVisual is check 5.
func closeMandVisual(in closeMandWeb) closeMandCheck {
	c := closeMandCheck{N: 5, Title: "Visual UI verification (web/** sprints only)", Rule: "Check5_VISUAL_UI"}
	n := strconv.Itoa(in.Sprint)
	span := in.Base + "..HEAD for Sprint " + n
	switch {
	case in.BaseDark:
		return c.broken("", "the diff base could not be asked for: "+in.NoBase)
	case in.Base == "":
		return c.skip("cannot resolve diff base: " + in.NoBase)
	case in.DiffErr != "":
		return c.broken("web", "the files changed in "+span+" could not be listed: "+in.DiffErr)
	case len(in.Files) == 0:
		return c.skip("no web/** file changes in " + span)
	case len(closeMandSource(in.Files)) == 0:
		return c.skip("test-only web/** diff: all " + strconv.Itoa(len(in.Files)) + " changed web/** file(s) match *.test.* or *.spec.* by filename, so no source and no rendering changed in " + span)
	case in.Log.Kind == closeMandAbsent:
		return c.fail("no gate log", closeMandWhy{Path: in.Log.Path, Text: "not found (required for web/** sprint " + n + ")"})
	case in.Log.Kind == closeMandUnreadable:
		return c.broken(in.Log.Path, "cannot be read: "+in.Log.Err)
	case in.NotText:
		return c.broken(in.Log.Path, "is not text, so what it says of Sprint "+n+" cannot be told")
	case len(in.Section) == 0 && in.Unclear:
		return c.broken(in.Log.Path, "has a header of Sprint "+n+" with a separator outside ASCII after the number, so its section cannot be told")
	case len(in.Section) == 0:
		return c.skip("could not isolate a '## Gate Log: Sprint " + n + "' section in the gate log — this check needs that exact header, which steps/gate-validation.md step 12 specifies; entries under a different heading shape are not read, so visual-UI evidence for this sprint is NOT machine-verified")
	case closeMandSeen(in.Section):
		return c.pass("")
	}
	return c.fail("", closeMandWhy{Path: in.Log.Path, Text: "Sprint " + n + " has web/** file changes but its gate log section contains neither 'USER-CONFIRMED' nor playwright trace evidence in Deploy Status Report (a could-not-run playwright row is not evidence)"})
}

// closeMandRef is what check 7 is given.
type closeMandRef struct {
	Trunk     string
	HasRemote bool
	Fetched   bool
	RefGone   bool   // no commit under the trunk's remote name in this checkout
	RefErr    string // whether there is one could not be asked
	Behind    string // the count as git gave it
	BehindErr string
}

// closeMandFresh is check 7. A fetch that failed never fails the check: the ref this checkout has is judged,
// and the line says that it may be stale.
func closeMandFresh(in closeMandRef) closeMandCheck {
	ref := "origin/" + in.Trunk
	c := closeMandCheck{N: 7, Title: "Retro branch not behind " + ref, Rule: "Check7_BRANCH_BEHIND_MAIN"}
	how := ref + " not refreshed: no remote named origin"
	switch {
	case in.HasRemote && in.Fetched:
		how = ref + " refreshed"
	case in.HasRemote:
		how = ref + " NOT refreshed: fetch failed, so the local ref may be stale"
	}
	switch {
	case in.RefErr != "":
		return c.broken(ref, "whether it resolves could not be asked: "+in.RefErr)
	case in.RefGone:
		return c.skip("no " + ref + " ref resolves in this checkout -- branch freshness cannot be measured here; " + how)
	case in.BehindErr != "":
		return c.broken(ref, "how far HEAD is behind it could not be counted: "+in.BehindErr)
	case !record.CloseTextAllDigits(in.Behind):
		return c.fail("behind-count undeterminable ("+how+")", closeMandWhy{Path: ref, Text: "counting HEAD.." + ref + " produced no count (got: '" + in.Behind + "'). The branch's relation to " + ref + " is undeterminable, which is not a fresh branch."})
	case in.Behind == "0":
		return c.pass("HEAD contains " + ref + " (" + how + ")")
	}
	return c.fail("HEAD is "+in.Behind+" commit(s) behind "+ref+" ("+how+")", closeMandWhy{Path: ref, Text: "HEAD is " + in.Behind + " commit(s) behind " + ref + ". The retro branch was not cut from the merged trunk (retro.md Step 1), so its PR will re-include every commit " + ref + " has that this branch lacks. Remedy, cheapest first: re-cut the branch from the fast-forwarded " + in.Trunk + " and cherry-pick this branch's own retro commits onto it; or merge " + ref + " into this branch, resolving in its favour for every file the retro did not touch. Then re-run this check."})
}

// closeMandPositionText is the snapshot cut down to its Pipeline Position sections, so that the position
// reader, which takes the first line anywhere when no bullet counts, never answers from another section.
func closeMandPositionText(d record.SnapshotDoc) []byte {
	head := "## " + record.SnapshotSectionPosition
	text := head + "\n"
	for _, s := range d.Sections {
		if strings.HasPrefix(d.Lines[s.Line], head) {
			for _, l := range d.Lines[s.Line+1 : s.End] {
				text += l + "\n"
			}
		}
	}
	return []byte(text)
}

// closeMandReading is what the readers of one locale take from the position text: the step file the position
// names, "" when none is given; or every name, and no step file, when its bullets give more than one.
type closeMandReading struct {
	At    string
	Names []string
}

// state is what check 8 answers for a reading: only one step file's name can pass or fail it.
func (n closeMandReading) state(want string) string {
	switch {
	case !strings.HasSuffix(n.At, ".md"):
		return closeMandSkip
	case n.At == want:
		return closeMandPass
	}
	return closeMandFail
}

// closeMandReadings reads the position text as the script does in the C locale and in a UTF-8 one, which differ in
// what is a space. Each line is asked of the one reader alone, and the value of each is handed back to it once,
// as a bullet; the last step, a value's file name, is the script's own. With no bullet the first line that names
// the position is read, labelled or not.
func closeMandReadings(text []byte) (c, u closeMandReading) {
	head, rest, _ := strings.Cut(string(text), "\n")
	one := func(l string) record.SnapshotPositionReading {
		return record.SnapshotPosition(record.SnapshotParse([]byte(head + "\n" + l + "\n")))
	}
	type list struct {
		bullets, names []string
	}
	var inC, inU, top list
	add := func(l *list, name string) {
		l.bullets = append(l.bullets, name)
		if name != "" && !slices.Contains(l.names, name) {
			l.names = append(l.names, name)
		}
	}
	for _, l := range strings.Split(rest, "\n") {
		r := one(l)
		if !r.FromBullet && !r.Loose {
			continue
		}
		value := l
		if _, after, ok := strings.Cut(l, ":"); ok {
			value = after
		}
		v := one("- current_step_file: " + value)
		nameC, nameU := strings.Join(v.Names, " "), closeMandFileName(v.StepFile)
		if r.Bullets > 0 {
			add(&inC, nameC)
		}
		if r.FromBullet {
			add(&inU, nameU)
		}
		if len(top.bullets) == 0 {
			top.bullets = []string{nameC, nameU}
		}
	}
	pick := func(l list, first int) closeMandReading {
		switch {
		case len(l.names) > 1:
			return closeMandReading{Names: l.names}
		case len(l.bullets) > 0:
			return closeMandReading{At: l.bullets[0]}
		case len(top.bullets) > 0:
			return closeMandReading{At: top.bullets[first]}
		}
		return closeMandReading{}
	}
	return pick(inC, 0), pick(inU, 1)
}

// closeMandFileName is the file name in a position's value: its first word, less what may close a word, less its
// directories.
func closeMandFileName(value string) string {
	words := base.FieldsAwk(value)
	if len(words) == 0 {
		return ""
	}
	name := strings.TrimRight(words[0], "`*,.;:)")
	return name[strings.LastIndex(name, "/")+1:]
}

// closeMandPosition is check 8.
func closeMandPosition(snap closeMandText) closeMandCheck {
	c := closeMandCheck{N: 8, Title: "Pipeline snapshot position is at retro", Rule: "Check8_SNAPSHOT_POSITION"}
	const want = "retro.md"
	switch snap.Kind {
	case closeMandAbsent:
		return c.skip("no " + snap.Path + " — no snapshot to read a pipeline position from")
	case closeMandUnreadable:
		return c.broken(snap.Path, "cannot be read: "+snap.Err)
	}
	doc := record.SnapshotParse([]byte(snap.Data))
	text := closeMandPositionText(doc)
	r, other := closeMandReadings(text) // in the C locale and in a UTF-8 one
	state, at := r.state(want), other.At
	differ := state != other.state(want)
	if record.SnapshotPosition(doc).NotText && state != closeMandFail { // asked of the whole file, not of its position alone
		return c.broken(snap.Path, "is not text: it holds a NUL byte or bytes that are not UTF-8, so the position read from it is not sure")
	}
	if differ {
		return c.broken(snap.Path, "holds a blank outside ASCII before a position line, or before, in or after the name it gives, and what this check answers depends on the locale; write a plain space there")
	}
	if r = other; len(r.Names) > 1 {
		return c.skip(snap.Path + " '## Pipeline Position' carries " + strconv.Itoa(len(r.Names)) + " live position bullets naming different step files — " + strings.Join(r.Names, " ") + " — so which one 'the position' is depends on line order; two live position bullets means a superseded position was left live instead of being overwritten in place or recorded under a labelled key, and this check cannot adjudicate it")
	}
	switch {
	case at == "":
		return c.skip(snap.Path + " carries no pipeline-position field under a '## Pipeline Position' section — an older snapshot format is 'cannot check', not 'wrong'")
	case state == closeMandPass:
		return c.pass("pipeline position is at " + want)
	case state == closeMandFail:
		return c.fail("pipeline position is at "+at+", not "+want, closeMandWhy{Path: snap.Path, Text: "'## Pipeline Position' names " + at + " but this retro is in flight, so the position should already name '" + want + "'. gate-validation.md Check 14 writes these fields at a GATE, and the last gate a sprint runs is sprint-review — deploy-validate.md runs none, so it must refresh the position itself when it routes to retro (deploy-validate.md §7 Post-Validation Routing). Left as it is, the snapshot that outlives this sprint tells a later session a shipped sprint is still pending " + at + " work. Fix the snapshot's Pipeline Position (current_step_file: " + want + ", last_completed_step_file: deploy-validate.md, last_gate_passed unchanged) and re-run."})
	}
	return c.skip(snap.Path + " position reads '" + at + "', which names no step file — a terminal or free-text position cannot be compared to " + want)
}
