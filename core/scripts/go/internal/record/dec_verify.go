package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// DecSteeringVerb is the verb of a higher package that reads the transcript for a decision's block.
const DecSteeringVerb = "steering timed"

// The outcome words a caller branches on.
const (
	DecReleased     = "released"
	DecRefused      = "refused"
	DecAnswered     = "answered"
	DecUnverifiable = "unverifiable"
	DecActFailed    = "act-failed"
)

const (
	decSessionEnv = "CLAUDE_CODE_SESSION_ID"
	decCannotUndo = "cannot be undone"
	decAuthDir    = "gate-adjudication"
	decAuthSuffix = ".authorization.md"
	decWeek       = 7 * 86400
)

// White space in the two is the shell program's own class, so the Go counts the records it counts.
var decScopeCiteRe = regexp.MustCompile("scope_confirmed_cite[*_`]*[[:space:]]*:[*_`]*[[:space:]]*[*_`]*(DP-[0-9]+-[0-9]+)([^0-9]|$)")
var decAuthRe = regexp.MustCompile(`^[[:space:]]*timed_decision:[[:space:]]*(DP-[0-9]+-[0-9]+)([^0-9]|$)`)

// DecPendingPaths are the two escalation files a decision is read from when the caller names none.
func DecPendingPaths(w base.World) []string {
	dir := filepath.Join(w.Root, "docs", "escalations")
	return []string{filepath.Join(dir, "pending"+".md"), filepath.Join(dir, "pending-archive"+".md")}
}

// DecEntriesRead reads escalation files as entries, in the order given. A file that is not there holds
// none; one that is there and cannot be read is an error naming it.
func DecEntriesRead(w base.World, files []string) ([]DecEntry, error) {
	entries, _, err := decEntriesLoad(w, files)
	return entries, err
}

func decEntriesLoad(w base.World, files []string) ([]DecEntry, map[string][]byte, error) {
	var out []DecEntry
	raw := map[string][]byte{}
	for _, f := range files {
		if f == "" {
			continue
		}
		st, err := w.FS.Stat(f)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, nil, fmt.Errorf("%s could not be read", base.ShownName(f))
		}
		if st.IsDir {
			continue
		}
		b, err := w.FS.ReadFile(f)
		if err != nil {
			return nil, nil, fmt.Errorf("%s could not be read", base.ShownName(f))
		}
		raw[f] = b
		out = append(out, DecEntriesParse(f, b)...)
	}
	return out, raw, nil
}

// decAnswer is what a check of one decision says.
type decAnswer struct {
	Outcome string
	Exit    int
	Line    string   // the first line
	More    []string // the lines printed after it
	Heading string   // answered: the history heading of the reply
	Reply   []string // answered: the operator's own lines
	Before  string   // answered: when a call of this decision's act came, where one came before the reply
	Late    []string // released: the late-operator-record lines
	After   string   // answered by a scope's confirmation that names no id: what the operator typed after the check of it
}

func (a decAnswer) values() map[string]string {
	v := map[string]string{"outcome": a.Outcome, "token": decFirstWord(a.Line), "line": a.Line}
	if a.Outcome == DecAnswered {
		v["heading"], v["reply"] = a.Heading, strings.Join(a.Reply, "\n")
		if a.Before != "" {
			v["before"] = a.Before
		}
		if a.After != "" {
			v["after"] = a.After
		}
	}
	if a.Outcome == DecReleased || a.Outcome == DecActFailed {
		f := base.FieldsAwk(a.Line)
		if len(f) >= 3 {
			v["shown"], v["stated"] = f[1], f[2]
		}
		if len(f) >= 4 {
			v["act"] = f[len(f)-1]
		}
		v["late"] = strings.Join(a.Late, "\n")
	}
	return v
}

func (a decAnswer) print(w base.World) {
	fmt.Fprintln(w.Stdout, a.Line)
	for _, l := range a.More {
		fmt.Fprintln(w.Stdout, l)
	}
}

func (a decAnswer) result(w base.World) base.Result {
	a.print(w)
	return base.Result{Exit: a.Exit, Values: a.values()}
}

// decRun is one check of one decision.
type decRun struct {
	w       base.World
	id      string
	closed  bool
	pend    []string
	quoting []string // the projects of the escalation files, for the steering check's quote marks (DecQuotingProjects)
	entries []DecEntry
	raw     map[string][]byte
	e       DecEntry
	undo    bool     // false: the act cannot be undone
	lits    []string // the literals the (Recommended) line must carry, badged
	also    []string
	rel     []string // the words of --release, as the call gave them
	plain   string   // bound plainly, one a line: a review's pass, and the act that cannot be undone
	cflag   string   // "--transcript", "--dir" or "" for this session's
	cval    string
	common  string // the directory the project's worktrees share, "" until git has named it: nothing in a check moves it

	hists   decHists
	histsOK bool
	acted   []string
	want    string
	matched bool
	l1      string
	late    string
	why     string
	blocks  []string          // of the last question that named the acts: each time the block was put up, the newest first, and the first act after it
	failed  []string          // of the same question: each act that failed, and when its result came
	checked map[string]string // a confirmation's time -> when it was first checked: see firstCheck
	after   string            // what was typed after the check of the confirmation in hists.Confirmed
}

func decRefuse(line string, more ...string) decAnswer {
	return decAnswer{Outcome: DecRefused, Exit: 1, Line: line, More: more}
}

// unver: the question could not be asked. Read closed, that refuses; read open, the caller may hold its
// work pending.
func (r *decRun) unver(reason string) decAnswer {
	reason = base.ShownName(reason)
	if r.closed {
		return decAnswer{Outcome: DecUnverifiable, Exit: 1,
			Line: "TIMED-UNVERIFIABLE " + reason + " (closed: only the operator's own words release this)"}
	}
	return decAnswer{Outcome: DecUnverifiable, Exit: 2, Line: "TIMED-UNVERIFIABLE " + reason}
}

// load finds the decision's one entry and reads its class. ok is false with the refusal.
func (r *decRun) load() (decAnswer, bool) {
	e, n := decOne(r.entries, r.id)
	if n != 1 {
		return decRefuse(fmt.Sprintf("TIMED-NO-ENTRY %d entries of the escalation files under %s carry a **Veto window:** line naming %s; exactly one must", n, base.ShownName(r.w.Root), r.id)), false
	}
	e.Act = strings.ReplaceAll(e.Act, "`", "")
	r.e = e
	r.undo = !DecEntryCannotUndo(e)
	if !r.undo {
		r.closed = true
	}
	switch {
	case e.Reversed != "":
		return decRefuse("TIMED-REVERSED " + r.id + " was reversed and releases nothing again; only the operator's own words do"), false
	case e.FiledStep == "":
		return decRefuse("TIMED-INCOMPLETE the entry of " + r.id + " carries no **Filed at step:** line, so its class cannot be read; add the snapshot's current_step_file as it was when the entry was filed"), false
	case !r.undo && e.Act == "":
		return decRefuse("TIMED-INCOMPLETE " + r.id + " was filed at deploy validation and names neither **Irreversible act:** nor **Reversible:** <the undo command>"), false
	}
	return decAnswer{}, true
}

// DecScopeCites: a line of the snapshot names the decision as the one that confirmed the sprint's scope.
func DecScopeCites(lines []string, id string) bool {
	for _, l := range lines {
		for _, m := range decScopeCiteRe.FindAllStringSubmatch(l, -1) {
			if m[1] == id {
				return true
			}
		}
	}
	return false
}

// recordsNaming lists the records that name the decision as what releases them: the entries, the authorization files, and
// the snapshot's scope confirmation. An error is one that is there and cannot be read.
func (r *decRun) recordsNaming() (named []string, err error) {
	for _, e := range r.entries {
		if e.Names == r.id {
			named = append(named, "entry "+e.Key)
		}
	}
	dir := OutputPath(r.w, decAuthDir)
	names, err := r.w.FS.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("the authorization files in " + base.ShownName(dir) + " could not be listed")
	}
	for _, name := range names {
		if !strings.HasSuffix(name, decAuthSuffix) {
			continue
		}
		f := filepath.Join(dir, name)
		b, err := base.ReadPlain(r.w.FS, f)
		if err != nil {
			return nil, errors.New(base.ShownName(f) + " could not be read")
		}
		for _, l := range splitLines(b) {
			if m := decAuthRe.FindStringSubmatch(l); m != nil && m[1] == r.id {
				named = append(named, base.ShownName(filepath.Base(f)))
				break
			}
		}
	}
	snap, err := decHistOptional(r.w, SnapshotPath(r.w))
	if err != nil {
		return nil, err
	}
	if snap != nil && DecScopeCites(SnapshotParse(snap).Lines, r.id) {
		named = append(named, "scope_confirmed_cite")
	}
	return named, nil
}

// oneRecord: one decision releases one record.
func (r *decRun) oneRecord() (decAnswer, bool) {
	named, err := r.recordsNaming()
	if err != nil {
		return r.unver(err.Error()), false
	}
	if len(named) > 1 {
		return decRefuse(fmt.Sprintf("TIMED-REUSED %s is named by %d records and one decision releases one; %s", r.id, len(named), strings.Join(named, "; "))), false
	}
	return decAnswer{}, true
}

// bind sets the literals from --release. usage is a message for a call that cannot be taken.
func (r *decRun) bind(rel []string, literal bool) (refusal decAnswer, usage string, ok bool) {
	b := decBind(rel[0], rel[1:], literal, r.id, r.entries)
	switch {
	case b.Usage != "":
		return decAnswer{}, b.Usage, false
	case b.Refusal != "":
		return decRefuse(b.Refusal), "", false
	}
	r.lits, r.plain = b.Lits, b.Plain
	return decAnswer{}, "", true
}

// cannotUndoBinds: an entry whose act cannot be undone is bound to its act and to the warning the operator
// reads.
func (r *decRun) cannotUndoBinds() {
	r.plain = strings.TrimPrefix(r.plain+"\n"+r.e.Act, "\n")
	r.lits = append(r.lits, decCannotUndo)
}

func (r *decRun) loadHists() error {
	if r.histsOK {
		return nil
	}
	req, err := decHistOptional(r.w, HistoryRequestsPath(r.w))
	if err != nil {
		return err
	}
	ans, err := decHistOptional(r.w, HistoryAnswersPath(r.w))
	if err != nil {
		return err
	}
	r.hists = decHistsOf(req, ans)
	r.hists.Confirmed, r.after = r.confirmed()
	r.histsOK = true
	return nil
}

// confirmed is the scope's confirmation that is this decision's answer by its words, and what was typed after it was first
// checked. A later message that may take it back does so up to that check: from then on the lead has acted on the
// confirmation, and has closed the window, and the operator's ordinary messages carry no line for this decision.
func (r *decRun) confirmed() (key, after string) {
	var known []string
	for _, e := range r.entries {
		known = append(known, OperWindowIDs(e)...)
	}
	key, at, loose := decConfirmation(r.hists, r.id, known)
	if len(loose) == 0 {
		return key, ""
	}
	doubt, after := decLoose(loose, r.id, r.firstCheck(at))
	if doubt {
		return "", ""
	}
	return key, after
}

// firstCheck is when `decision proceed` or `decision verify` was first called on this decision after the time, as the
// transcript has it; "" when it was not, or when that could not be asked.
func (r *decRun) firstCheck(at string) string {
	if t, ok := r.checked[at]; ok {
		return t
	}
	first := ""
	if flag, val, err := r.corpus("dir"); err == nil {
		args := []string{flag, val, r.id}
		for _, a := range append(decActedTexts("proceed", r.id), decActedTexts("verify", r.id)...) {
			args = append(args, "--acted-path", a)
		}
		res := base.Call(r.w, DecSteeringVerb, args...)
		first = decFirstCheck(at, splitLines([]byte(res.Values["blocks"])), splitLines([]byte(res.Values["failed"])))
	}
	r.checked = map[string]string{at: first}
	return first
}

// DecOursTranscriptDir: the transcript directory is named for this project: for its root as given, the
// root's real path, or the main checkout the root is a linked worktree of. A session of another project
// releases nothing here.
func DecOursTranscriptDir(w base.World, dir string) bool {
	return decOursTranscriptDir(w, dir, new(string))
}

// decOursTranscriptDir is DecOursTranscriptDir for a caller that asks more than once: common holds the directory the
// project's worktrees share, "" until git has named it.
func decOursTranscriptDir(w base.World, dir string, common *string) bool {
	slug := decTranscriptName(w, dir)
	if slug == "" {
		return false
	}
	dirs := []string{strings.TrimRight(w.Root, "/")}
	if real, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, w.Root); err == nil && held {
		dirs = append(dirs, real)
	}
	if *common == "" {
		if got, err := GitCommonDir(w, w.Root); err == nil {
			*common = got
		}
	}
	if main := strings.TrimSuffix(*common, "/.git"); main != *common {
		dirs = append(dirs, main)
	}
	for _, d := range dirs {
		if d != "" && slug == TranscriptSlug(d) {
			return true
		}
	}
	return false
}

// decTranscriptName is the name of the directory a transcript directory's path leads to: the last name of
// the path with no link and no ".." in it. "" for a path that does not resolve, and for one that asks for that
// name by another than the stored one.
func decTranscriptName(w base.World, dir string) string {
	phys, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, dir)
	if err != nil {
		return ""
	}
	name := phys[strings.LastIndex(phys, "/")+1:]
	if asked[strings.LastIndex(asked, "/")+1:] != name {
		return ""
	}
	return name
}

// corpus picks what the steering check reads: the corpus the caller named, or this session's transcript
// (the file, or its directory).
func (r *decRun) corpus(want string) (flag, val string, err error) {
	w, err := base.OwnGitWorld(r.w, r.w.Root)
	if err != nil {
		return "", "", err
	}
	if r.cflag == "" {
		file, err := TranscriptLocateAgain(w, w.Env(decSessionEnv), &r.common)
		if err != nil {
			return "", "", err
		}
		if want == "file" {
			return "--transcript", file, nil
		}
		return "--dir", filepath.Dir(file), nil
	}
	dir := r.cval
	if r.cflag != "--dir" {
		dir = dirAsNamed(r.cval)
	}
	unreadable := fmt.Errorf("the transcript %s is not readable", base.ShownName(r.cval))
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return "", "", unreadable
	}
	if r.cflag == "--dir" {
		if _, err := w.FS.ReadDir(r.cval); err != nil {
			return "", "", unreadable
		}
	} else if _, err := w.FS.ReadTail(r.cval, 0); err != nil {
		return "", "", unreadable
	}
	if !decOursTranscriptDir(w, dir, &r.common) {
		name := decTranscriptName(w, dir)
		if name == "" {
			name = dir
		}
		return "", "", fmt.Errorf("the transcript directory %s is another project's, not %s's", base.ShownName(name), base.ShownName(w.Root))
	}
	return r.cflag, r.cval, nil
}

// ask puts the question to the steering check. acted is the text of the call that dates the act, in each
// spelling; want is "dir" or "file"; bound false asks with no binding at all. It answers false, with the
// reason in r.why, when the question could not be asked.
func (r *decRun) ask(acted []string, want string, bound bool) bool {
	r.matched, r.l1, r.late, r.acted, r.want = false, "", "", acted, want
	if len(acted) > 0 {
		r.blocks, r.failed = nil, nil
	}
	if err := r.loadHists(); err != nil {
		r.why = err.Error()
		return false
	}
	flag, val, err := r.corpus(want)
	if err != nil {
		r.why = err.Error()
		return false
	}
	args := []string{flag, val, r.id}
	// The bound only spares old transcripts and must never hide the id's first block, so it is the filing
	// time in the entry's header less a week. A header with no time gives none.
	if want == "dir" {
		if sec, ok := decEpoch(DecEntryFiledAt(r.e)); ok {
			args = append(args, "--since", decISO(sec-decWeek))
		}
	}
	if bound {
		for _, l := range strings.Split(r.plain, "\n") {
			if l != "" {
				args = append(args, "--binds", l)
			}
		}
		for _, l := range append(append([]string{}, r.lits...), r.also...) {
			if l != "" {
				args = append(args, "--binds-badged", l)
			}
		}
	}
	for _, a := range acted {
		args = append(args, "--acted-path", a)
	}
	for _, f := range r.pend {
		if _, ok := r.raw[f]; ok {
			args = append(args, "--pending", f)
		}
	}
	for _, p := range r.quoting {
		args = append(args, "--quoting", p)
	}
	res := base.Call(r.w, DecSteeringVerb, args...)
	r.l1, r.late = res.Values["answer"], res.Values["late"]
	if len(acted) > 0 {
		r.blocks, r.failed = splitLines([]byte(res.Values["blocks"])), splitLines([]byte(res.Values["failed"]))
	}
	// The operator may have replied while the question was out: what is decided next is decided on the
	// histories as they stand now.
	r.histsOK = false
	if err := r.loadHists(); err != nil {
		r.why = err.Error()
		return false
	}
	switch {
	case strings.HasPrefix(r.l1, "NOMATCH-TRANSCRIPT-PRUNED"), strings.HasPrefix(r.l1, "NOMATCH-NO-RECORDS"):
		r.why = r.l1
		return false
	case res.Exit == 0 && strings.HasPrefix(r.l1, "MATCH "):
		r.matched = true
		return true
	case res.Exit == 1 && strings.HasPrefix(r.l1, "NOMATCH"):
		return true
	}
	said := r.l1
	if said == "" {
		said = base.TrimSpaceC(string(res.PrintedErr))
	}
	if said == "" {
		said = "no answer"
	}
	r.why = fmt.Sprintf("the steering check exited %d: %s", res.Exit, said)
	return false
}

// decAnsweredBy is a reply as the answer. One that names no decision, written while several were open, is a refusal that
// prints its words: only a reader can say which decision they fit, so no program is given them.
func decAnsweredBy(rep decReply) decAnswer {
	more := make([]string, len(rep.Body))
	for i, l := range rep.Body {
		more[i] = "BODY " + l
	}
	if rep.Astray {
		return decRefuse("TIMED-UNNAMED-REPLY "+rep.Heading+" -- the operator wrote this while this decision alone was open, and names another. A reply that names this one is taken as its answer. Where these words fit it act on them, and where they do not put it again under a new DP id. Then set the window of this entry to closed", more...)
	}
	if rep.Shared {
		return decRefuse("TIMED-UNNAMED-REPLY "+rep.Heading+" -- the operator wrote this while several decisions were open, and does not name this one. Also open: "+strings.Join(rep.Among, " ")+". Act on the words for each decision they fit, and put any other again under a new DP id. Then set the window of each of these entries to closed", more...)
	}
	return decAnswer{Outcome: DecAnswered, Exit: 1, Line: "TIMED-ANSWERED " + rep.Heading, More: more,
		Heading: rep.Heading, Reply: rep.Body}
}

// spoke: the steering check refused because the operator spoke. A reply the hooks recorded for this
// decision is the answer.
func (r *decRun) spoke() (decAnswer, bool) {
	from := ""
	if f := base.FieldsAwk(r.l1); len(f) >= 2 {
		if sec, ok := decEpoch(f[1]); ok {
			from = decISO(sec - 300)
		}
	}
	if got := decHistory(r.hists, r.id, from, "", true); len(got) == 1 {
		return r.answeredBy(got[0]), true
	}
	return decAnswer{}, false
}

// answeredBy is the reply as the answer. Where a call of this decision's act came before it, a line after the reply says
// so, also where that reply is one of the decision's own beside words that name none: a reply that wants the opposite does not undo what was done. A later message that names no decision is printed too:
// it does not take the reply's place, and the operator may have changed it. Beside a message that names no decision every
// reply of the decision's own is printed, whenever it came, and every other message that names none: each may be about
// another decision. There the call that the steering check refused as too early is named as well when it came after them all.
func (r *decRun) answeredBy(rep decReply) decAnswer {
	a := decAnsweredBy(rep)
	from, says := decFirstWord(rep.Heading), "LATER-UNNAMED-REPLY "
	last := from // the newest reply that an act is held against
	if rep.Shared {
		from, says = "", "OWN-REPLY "
	}
	for _, l := range decHistory(r.hists, r.id, from, "", false) {
		kind := says
		if l.Shared == rep.Shared {
			if !rep.Shared || l.entry == rep.entry {
				continue
			}
			kind = "OTHER-UNNAMED-REPLY "
		}
		a.More = append(a.More, kind+l.Heading)
		if at := decFirstWord(l.Heading); rep.Shared && decCut(at, 19) > decCut(last, 19) {
			last = at
		}
		for _, s := range l.Body {
			a.More = append(a.More, "SAID "+s)
		}
	}
	early := "" // the act that the steering check refused as too early
	if f := base.FieldsAwk(r.l1); rep.Shared && len(f) > 1 && f[0] == "NOMATCH-ACTED-EARLY" {
		early = f[1]
	}
	if r.after != "" && rep.entry == r.hists.Confirmed {
		a.After = r.after
		a.More = append(a.More, "LATER-MESSAGES "+r.after)
	}
	for _, b := range r.blocks {
		_, act, _ := strings.Cut(b, " ")
		if early != "" && act == early && decCut(act, 19) > decCut(last, 19) {
			early = ""
			a.More = append(a.More, "ACT-AFTER-REPLY "+act+" a call that proceeds on "+r.id+" came too early, after these words: where something was done on it that they do not want, undo it")
		}
		if act != "" && act != "-" && decCut(act, 19) <= decCut(last, 19) {
			a.Before = act
			which := "this reply"
			if decCut(act, 19) > decCut(decFirstWord(rep.Heading), 19) {
				which = "the reply of " + last
			}
			a.More = append(a.More, "ACT-BEFORE-REPLY "+act+" a call that proceeds on "+r.id+" came before "+which+": where something was done on it that the reply does not want, undo it")
			break
		}
	}
	return a
}

// before: the operator answered this decision before the act (or at any time, with no act). The reply given is answeredIn's.
func (r *decRun) before(act string) (decAnswer, bool) { return r.answeredIn("", act) }

// answeredIn: a reply dated from `from` up to `to` answers the decision, and the newest reply of all is given. Where the
// one in that span was found only with its NULs dropped, it is given itself, with no words: it holds the decision, and
// does not make the words of a later reply the answer. So is one that does not name the decision: a reply of the
// decision's own that came after an act does not reach back over it. One that names only other decisions gives way to it: this
// decision alone was open, so the later reply is about it.
func (r *decRun) answeredIn(from, to string) (decAnswer, bool) {
	in := decHistory(r.hists, r.id, from, to, true)
	if len(in) != 1 {
		return decAnswer{}, false
	}
	if in[0].nulless || in[0].Shared && !in[0].Astray {
		return r.answeredBy(in[0]), true
	}
	if got := decHistory(r.hists, r.id, from, "", true); len(got) == 1 {
		return r.answeredBy(got[0]), true
	}
	return decAnswer{}, false
}

// early: the steering check refused on a time, before it looked at what the operator said. A reply recorded for this
// decision after its block and before any act of the lead's is the answer, whatever the time, and the newest reply is
// the one that is given: the operator may have changed the first. answeredIn states the exceptions. One that does not
// name the decision gives way to a reply of the decision's own to an earlier showing of the block. An act that came before every reply was taken without
// the operator's word: the refusal stands, and names the reply.
func (r *decRun) early() (decAnswer, bool) {
	if !strings.HasPrefix(r.l1, "NOMATCH-EARLY") && !strings.HasPrefix(r.l1, "NOMATCH-ACTED-EARLY") {
		return decAnswer{}, false
	}
	again, over := "", ""
	var words []string
	var shared *decAnswer
	for _, b := range r.blocks {
		shown, act, _ := strings.Cut(b, " ")
		until := again
		if act != "" && act != "-" {
			if got := decHistory(r.hists, r.id, act, again, true); over == "" && len(got) == 1 {
				over = r.l1 + " -- an act of this decision at " + act + " came before the operator's reply (" + got[0].Heading +
					"), so the reply does not release it: quote the reply, or put the decision again under a new DP id"
				if got[0].Shared {
					a := r.answeredBy(got[0])
					over, words = r.l1+" -- an act of this decision at "+act+" came before a message of the operator's that may answer it", append([]string{a.Line}, a.More...)
				}
			}
			until = act
		}
		if shown != "" {
			if a, ok := r.answeredIn(shown, until); ok && a.Outcome == DecAnswered {
				return a, true
			} else if ok && shared == nil {
				shared = &a
			}
		}
		again = shown
	}
	if shared != nil {
		return *shared, true
	}
	return decRefuse(over, words...), over != ""
}

// nomatch turns the steering check's refusal into the answer.
func (r *decRun) nomatch() decAnswer {
	const spoke, unbound = "NOMATCH-OPERATOR-SPOKE", "NOMATCH-UNBOUND"
	if a, ok := r.early(); ok {
		return a
	}
	if strings.HasPrefix(r.l1, unbound) {
		// The reply may name an option the badge is not on. Asked without the binding, only a reply
		// counts: no match does.
		first := r.l1
		if !r.ask(r.acted, r.want, false) {
			r.l1 = ""
		}
		if strings.HasPrefix(r.l1, spoke) {
			if a, ok := r.spoke(); ok {
				return a
			}
		}
		if a, ok := r.early(); ok {
			return a
		}
		r.l1, r.late, r.matched = first, "", false
	}
	switch {
	case strings.HasPrefix(r.l1, spoke):
		if a, ok := r.spoke(); ok {
			return a
		}
		return decRefuse(r.l1 + " -- the operator spoke inside the window. If it answers this decision quote it, and a new proposal takes a new DP id. Any reply that is not about another decision ends this id, a question too: put the decision again under a new DP id")
	case strings.HasPrefix(r.l1, "NOMATCH-NO-HEADING"):
		return decRefuse(r.l1 + " -- no block for " + r.id + " is in the transcript this check can read")
	case strings.HasPrefix(r.l1, unbound):
		named := ""
		if r.plain != "" {
			named = ", and its message must name: " + strings.ReplaceAll(r.plain, "\n", " ; ")
		}
		return decRefuse(r.l1 + " -- the block's (Recommended) line must carry: " + strings.Join(append(append([]string{}, r.lits...), r.also...), " ; ") + named)
	}
	return decRefuse(r.l1)
}

// decActedTexts is the call that dates an act, as the transcript may hold it: the old program's spelling
// and this program's.
func decActedTexts(verb, id string) []string {
	return []string{"timed-decision" + ".sh " + verb + " " + id, "ai-dlc decision " + verb + " " + id}
}

// actVerb is the verb that this decision's act is run with.
func (r *decRun) actVerb() string {
	if !r.undo && r.e.Performer != "operator" {
		return "pre-act"
	}
	return "proceed"
}

// replied answers whether the operator replied, for a decision that no record need name yet: ok false says that no reply
// is recorded and that the window has passed in silence. It never releases.
func (r *decRun) replied() (decAnswer, bool) {
	if !r.ask(decActedTexts(r.actVerb(), r.id), "dir", false) {
		return r.unver(r.why), true
	}
	if !r.matched {
		return r.nomatch(), true
	}
	return r.before("")
}

// releaseWords is what follows --release in a call that dates the act. ENTRY is taken at verify alone, proceed takes the literal
// itself, so for that form, as for none, the words are for the reader to give.
func (r *decRun) releaseWords() string {
	if len(r.rel) == 0 || r.rel[0] == "ENTRY" {
		return "<KIND> <target>..."
	}
	words := make([]string, len(r.rel))
	for i, w := range r.rel {
		words[i] = base.ShellWord(w)
	}
	return strings.Join(words, " ")
}

// verifyCore answers for a loaded, bound decision. The act must be dated from the transcript, by a call
// made before this check started.
func (r *decRun) verifyCore() decAnswer {
	verb := r.actVerb()
	if !r.undo {
		r.cannotUndoBinds()
	}
	started := r.w.Now().UTC().Format("20060102150405")
	if !r.ask(decActedTexts(verb, r.id), "dir", true) {
		return r.unver(r.why)
	}
	if !r.matched {
		return r.nomatch()
	}
	f := base.FieldsAwk(r.l1)
	act := f[len(f)-1]
	if len(f) < 4 || !decActBefore(act, started) {
		run := base.Command(DecPreActVerb, r.id)
		if verb != "pre-act" {
			run = base.Command(DecProceedVerb, r.id, "--release", r.releaseWords())
		}
		return decRefuse("TIMED-NOT-PROCEEDED no successful `decision " + verb + " " + r.id + "` call is in the transcript; the window has passed, so run `" + run + "` now")
	}
	if a, ok := r.before(act); ok {
		return a
	}
	var notes []string
	// A message after the act that names no decision refuses nothing: decAdvise says that it came. It does not see one that
	// names another decision, so that one refuses.
	after := slices.DeleteFunc(decHistory(r.hists, r.id, act, "", false), func(l decReply) bool { return l.Shared && !l.Astray })
	if !r.undo {
		// An act already performed that cannot be undone stands. The reply is shown; its remedy is a
		// decision of its own.
		for _, rep := range after {
			notes = append(notes, "LATE-OPERATOR-RECORD "+decToSpace(rep.Heading)+" "+rep.Heading)
			for _, l := range rep.Body {
				notes = append(notes, "BODY "+l)
			}
		}
	} else if rep, open := decLateOpen(after, r.e, r.id, r.lits); open {
		return decRefuse("TIMED-LATE-ANSWER "+decToSpace(rep.Heading)+" the operator answered "+r.id+" after it proceeded ("+rep.Heading+"). When the reply is the recommended literal itself write **Late answer:** with that heading in its entry; when it agrees in other words quote it as **Operator authorization:** in place of the timed line; when it disagrees write **Reversed:** and undo the change", decAnsweredBy(rep).More...)
	}
	if n := decAdvise(r.hists, r.late); n != "" {
		notes = append(notes, n)
	}
	return decAnswer{Outcome: DecReleased, Line: r.l1, More: notes, Late: notes}
}

// decMoved: after a crossing edit the entry no longer says what the decision was made on. The verb then
// writes nothing and is run again.
func decMoved(was, now DecEntry) error {
	for _, f := range []struct{ name, a, b string }{
		{"Irreversible act", was.Act, now.Act}, {"Act performer", was.Performer, now.Performer},
		{"Proceeds at", was.ProceedsAt, now.ProceedsAt}, {"Filed at step", was.FiledStep, now.FiledStep},
		{"Reversible", was.Reversible, now.Reversible}, {"Ships value", was.Ships, now.Ships},
		{"its header", was.Key, now.Key}, {"Veto window", decWindowLines(was), decWindowLines(now)},
	} {
		if f.a != f.b {
			return fmt.Errorf("%s of the entry changed while the decision was being checked; run it again", f.name)
		}
	}
	if was.WindowOpen != now.WindowOpen || was.Decided != now.Decided || was.Recommended != now.Recommended || was.NotTakenSet != now.NotTakenSet {
		return errors.New("the entry changed while the decision was being checked; run it again")
	}
	return nil
}

// decWindowLines is every Veto window line of an entry.
func decWindowLines(e DecEntry) string {
	var out []string
	for _, l := range e.Text {
		if strings.HasPrefix(l, decWindowLine) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// asRead is the decision's entry as the bytes decided on have it.
func (r *decRun) asRead() DecEntry {
	e, _ := decOne(DecEntriesParse(r.e.File, r.raw[r.e.File]), r.id)
	return e
}

// ErrDecCrossed: another writer changed the file at every attempt, so nothing was written.
var ErrDecCrossed = errors.New("the file changed under every attempt to write it")

// DecEntryWrite adds lines to the entry that is decision id, in file. decided is the file's bytes the
// caller decided on. There is no lock: the file is read again immediately before the write, and written
// only when it still holds the bytes the lines were placed in; three attempts, each placing the lines in
// what was just read, after may has agreed that the entry as it now stands still takes them (nil: always). An edit that lands between that last read and the rename is lost. It returns the
// bytes written.
func DecEntryWrite(w base.World, file, id string, decided []byte, may func(e DecEntry) error, lines ...string) ([]byte, error) {
	mode := uint32(0o644)
	if st, err := w.FS.Stat(file); err == nil && st.Mode&0o777 != 0 {
		mode = st.Mode & 0o777
	}
	on := decided
	for attempt := 0; attempt < 3; attempt++ {
		out, ok := DecEntryInsert(on, id, lines...)
		if !ok {
			return nil, fmt.Errorf("no entry of %s is decision %s", base.ShownName(file), id)
		}
		now, err := w.FS.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(now, on) {
			// The write is a rename: made at the path the file really is, so a linked file stays a link. The
			// path is resolved as the reads resolve it, by the system, so the file written is the file read.
			target, err := base.PhysicalPath(w.FS, w.Cwd, file)
			if err != nil {
				return nil, err
			}
			if err := w.FS.WriteFile(target, out, mode); err != nil {
				return nil, err
			}
			return out, nil
		}
		on = now
		// Another writer got in. What it wrote may have settled the decision: decide again on its bytes.
		e, n := decOne(DecEntriesParse(file, on), id)
		if n != 1 {
			return nil, fmt.Errorf("%d entries of %s are decision %s", n, base.ShownName(file), id)
		}
		if may != nil {
			if err := may(e); err != nil {
				return nil, err
			}
		}
	}
	return nil, ErrDecCrossed
}

// write adds lines to the decision's own entry and keeps the bytes written as the bytes decided on.
func (r *decRun) write(may func(e DecEntry) error, lines ...string) error {
	out, err := DecEntryWrite(r.w, r.e.File, r.id, r.raw[r.e.File], may, lines...)
	if err != nil {
		return err
	}
	r.raw[r.e.File] = out
	return nil
}

func decNowISO(w base.World) string { return w.Now().UTC().Format("2006-01-02T15:04:05Z") }
