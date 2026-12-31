package extract

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ExtractVerb is the one command of this package.
const ExtractVerb = "analysis extract"

func init() {
	base.Register(base.Verb{Name: ExtractVerb, Run: Extract,
		Usage: "--transcripts <dir> --project <dir> --sprints <N>[,<N>...] --until <UTC time> --out <empty dir> [--stand-in <model id>]"})
}

type options struct {
	transcripts, project, out, standIn string
	sprints                            []int
	until                              int64
}

// parseOptions reads the arguments; wrong says what is not right with them.
func parseOptions(args []string) (o options, wrong string) {
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		if i+1 == len(args) {
			return o, args[i] + " has no value"
		}
		name, v := args[i], args[i+1]
		if seen[name] {
			return o, name + " is given twice"
		}
		seen[name] = true
		switch name {
		case "--transcripts":
			o.transcripts = v
		case "--project":
			o.project = v
		case "--out":
			o.out = v
		case "--stand-in":
			if m, ok := models[v]; !ok || m.Local || m.Harness {
				return o, "--stand-in " + v + " is no hosted model with a price"
			}
			o.standIn = v
		case "--sprints":
			for _, s := range strings.Split(v, ",") {
				n := sprintNumber(s)
				if n < 2 {
					return o, "--sprints: " + s + " is no sprint number"
				}
				o.sprints = append(o.sprints, n)
			}
			sort.Ints(o.sprints)
			for i := 1; i < len(o.sprints); i++ {
				if o.sprints[i] == o.sprints[i-1] {
					return o, "--sprints names " + itoa(o.sprints[i]) + " twice"
				}
			}
		case "--until":
			t, ok := stamp(v)
			if !ok {
				return o, "--until " + v + " is no time"
			}
			o.until = t
		default:
			return o, "no option " + name
		}
	}
	for _, name := range []string{"--transcripts", "--project", "--sprints", "--until", "--out"} {
		if !seen[name] {
			return o, name + " is missing"
		}
	}
	return o, ""
}

// Extract reads the transcripts and the project's records and writes the tables. Exit 1: the tables are written, and
// some of them are not to be used, which is said. Exit 2: a file could not be read, and nothing is written, or a table
// could not be written.
func Extract(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return base.Refuse(w, "%s: this repository only", ExtractVerb)
	}
	o, wrong := parseOptions(args)
	if wrong != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", ExtractVerb, base.ShownName(wrong))
		return base.Usage(w, ExtractVerb)
	}
	if err := placeOut(w, &o); err != nil {
		return base.Refuse(w, "%s: %v; nothing was read", ExtractVerb, err)
	}
	s, wrongs, err := gather(w, o)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was written", ExtractVerb, err)
	}
	a := s.report()
	a.Wrong = append(wrongs, a.Wrong...)
	var checks strings.Builder
	for _, l := range a.Said {
		checks.WriteString(l + "\n")
	}
	for _, l := range a.Wrong {
		checks.WriteString("WRONG: " + l + "\n")
	}
	a.Files["checks.txt"] = []byte(checks.String())
	for _, name := range sortedKeys(a.Files) {
		if err := w.FS.WriteFile(filepath.Join(o.out, name), a.Files[name], 0o644); err != nil {
			return base.Refuse(w, "%s: %s cannot be written: %v", ExtractVerb, name, err)
		}
	}
	fmt.Fprintf(w.Stdout, "%s%s%d files in %s\n", a.Files["sprints.tsv"], checks.String(), len(a.Files), base.ShownName(o.out))
	if len(a.Wrong) > 0 {
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

// placeOut resolves the three directories and refuses an output directory that is not empty, or that stands in what is
// read or in this repository.
func placeOut(w base.World, o *options) error {
	for _, d := range []*string{&o.transcripts, &o.project, &o.out} {
		in, err := w.FS.Stat(*d)
		if err != nil {
			return err
		}
		if !in.IsDir {
			return fmt.Errorf("%s is no directory", base.ShownName(*d))
		}
	}
	names, err := w.FS.ReadDir(o.out)
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return fmt.Errorf("the output directory %s is not empty", base.ShownName(o.out))
	}
	held, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, o.out)
	if err != nil {
		return err
	}
	for _, d := range []string{o.transcripts, o.project, w.Root} {
		dHeld, dAsked, err := base.PhysicalPathAsked(w.FS, w.Cwd, d)
		if err != nil {
			return err
		}
		for _, out := range []string{held, asked} {
			for _, in := range []string{dHeld, dAsked} {
				if out == in || strings.HasPrefix(out, strings.TrimSuffix(in, "/")+"/") {
					return fmt.Errorf("the output directory %s stands in %s", base.ShownName(o.out), base.ShownName(d))
				}
			}
		}
	}
	return nil
}

const day = int64(24 * 3600 * 1000)

// source reads one file of the project's records; a file that is not there is empty.
func source(w base.World, file string) (data []byte, there bool, err error) {
	data, err = w.FS.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

// projectWorld is the World for package record's functions that name or read a file of the project's. Every path of the
// project's comes from them. The schemas they read are this repository's.
func projectWorld(w base.World, o options) base.World {
	w.Root = o.project
	return w
}

func gather(w base.World, o options) (*study, []string, error) {
	s := &study{StandIn: o.standIn, Until: o.until, Stories: map[int]int{}, Closed: map[int]string{}}
	at := projectWorld(w, o)

	data, there, err := source(w, record.SpawnLedgerPath(at))
	if err != nil {
		return nil, nil, err
	}
	if !there {
		return nil, nil, fmt.Errorf("%s holds no spawn ledger: it is no project of the pipeline's", base.ShownName(o.project))
	}
	skipped := 0
	s.Ledger, skipped = record.SpawnParse(data)
	s.unread(skipped, "lines of the spawn ledger are no record")
	ledger := map[int]ledgerSpan{}
	for _, r := range s.Ledger {
		t, ok := stamp(r.TS)
		if !ok || r.Sprint == nil || t > o.until {
			continue
		}
		n := int(*r.Sprint)
		one, known := ledger[n]
		if !known || t < one.First {
			one.First = t
		}
		one.Last = max(one.Last, t)
		ledger[n] = one
	}

	if data, there, err = source(w, record.GatelogMetricsPath(at)); err != nil {
		return nil, nil, err
	}
	if !there {
		s.Unread = append(s.Unread, "the project holds no gate metrics: no split by gate is compared with anything")
	}
	s.Metrics, skipped = record.GatelogMetricsParse(data)
	s.unread(skipped, "lines of the gate metrics are no record")

	var rows []stepRow
	if data, there, err = source(w, record.StepChangesPath(at)); err != nil {
		return nil, nil, err
	}
	s.Steps = "the calls in the transcripts (the project keeps no record of its step changes)"
	if there {
		changes, skipped := record.StepChangesParse(data)
		none := 0
		rows, none = stepRowsOf(changes)
		s.unread(skipped+none, "lines of the step record are no record")
		if len(rows) > 0 {
			s.Steps = "the calls in the transcripts before " + isoTime(rows[0].T) + ", the project's own record from then on"
		}
	}
	if err := s.closings(w, o); err != nil {
		return nil, nil, err
	}

	raised, err := s.pauseRows(w, o)
	if err != nil {
		return nil, nil, err
	}

	win := window{From: ledger[o.sprints[0]].First - 3*day, To: o.until}
	if before, ok := ledger[o.sprints[0]-1]; ok {
		win.From = min(before.Last, ledger[o.sprints[0]].First) - day
	}
	if win.From < 0 {
		win.From = 0
	}
	leads, err := readLeads(w, o, win)
	if err != nil {
		return nil, nil, err
	}
	unread := counts{}
	metas := map[*transcript]record.TranscriptSubagent{}
	var agents []*transcript
	names := map[string]bool{} // the nonces that the agents' files name
	bad, err := eachAgent(w, o, win, func(t *transcript, meta record.TranscriptSubagent) {
		unread.take(t)
		maps.Copy(names, t.Nonces)
		if len(t.Events) > 0 {
			agents, metas[t] = append(agents, t), meta
		}
	})
	if err != nil {
		return nil, nil, err
	}
	s.unread(bad, "files that say who an agent is cannot be read: its role is unknown")
	s.Notes = append(s.Notes, settleGates(leads, names, s.Metrics)...)
	var facts []fact
	writer, uuid := map[string]int{}, map[string]int{}
	owned := func(i int, t *transcript) {
		for _, e := range t.Events {
			if _, ok := writer[e.Msg]; e.Usage != nil && !ok {
				writer[e.Msg] = i
			}
		}
	}
	for i, l := range leads {
		for _, f := range l.Facts {
			facts = append(facts, f)
		}
		owned(i, l)
		for _, e := range l.Events {
			if _, ok := uuid[e.UUID]; !ok {
				uuid[e.UUID] = i
			}
		}
	}
	facts = onceEach(facts)
	s.Line, s.Rows = buildTimeline(facts, rows), rows
	var wrong []string
	s.Sprints, wrong = edges(o.sprints, facts, rows, ledger, leads, o.until)
	if len(s.Sprints) == 0 {
		return nil, nil, errors.New(strings.Join(append(wrong, "no sprint to report"), "; "))
	}

	if s.Sprints[0].From < win.From {
		wrong = append(wrong, fmt.Sprintf("sprint %d begins at %s, and records were read from %s on: its first hours are missing", s.Sprints[0].N, isoTime(s.Sprints[0].From), isoTime(win.From)))
	}
	for _, l := range leads { // before the agents': a file of an agent's can hold copies of its lead's records
		s.consult("lead", l)
	}

	// What the leads did, and what their calls may have done: a copy of it in an agent's file is not the agent's.
	did, may := map[fact]bool{}, map[doubt]bool{}
	for _, l := range leads {
		for _, f := range l.Facts {
			f.Session = ""
			did[f] = true
		}
		for _, d := range append(l.Settled, l.Unclear...) {
			may[d.key()] = true
		}
	}

	started := startersOf(append(slices.Clone(leads), agents...))
	for at, t := range ordered(agents) { // an agent's file can hold another agent's records too
		i, meta := len(leads)+at, metas[t]
		owned(i, t)
		for _, e := range t.Events {
			if _, ok := uuid[e.UUID]; !ok {
				uuid[e.UUID] = i
			}
		}
		a := workOf(t, s.Sprints, func(id string) bool { return uuid[id] != i }, func(msg string) bool { return writer[msg] != i })
		if a == nil {
			continue
		}
		if sure, unsure := s.moves(t, did, may); sure+unsure > 0 {
			wrong = append(wrong, fmt.Sprintf("agent %s of session %s made %d calls that moved the pipeline and %d that may have: they are in no step, gate or sprint edge", base.ShownName(t.Agent), base.ShownName(t.Session), sure, unsure))
		}
		a.By, a.Role, a.Desc = meta.ToolUseID, meta.CustomAgentType, meta.Description
		if a.By == "" { // a teammate's own file names no call
			var several bool
			if a.By, several = started.of(t.Agent, t.Session); several {
				wrong = append(wrong, fmt.Sprintf("agent %s of session %s is named by several calls as the one they started: it is in no step", base.ShownName(t.Agent), base.ShownName(t.Session)))
			}
		}
		if a.Role == "" {
			a.Role = meta.AgentType
		}
		s.Agents = append(s.Agents, a)
		s.consult(orUnknown(a.Role), t)
	}
	running, back := agentsOf(leads, s.Agents, uuid), 0
	for i, l := range leads {
		unread.take(l)
		if len(l.Events) == 0 {
			continue
		}
		walk := walkLead(l, s.Line, s.Sprints, running[i], raised[l.Session], func(id string) bool { return uuid[id] != i }, func(msg string) bool { return writer[msg] != i })
		if gone := walk.lost(l); gone != 0 {
			wrong = append(wrong, fmt.Sprintf("session %s: %.3f h of its time are in no class", base.ShownName(l.Session), hours(gone)))
		}
		s.Leads = append(s.Leads, walk)
		back += walk.Back
	}
	s.Notes = append(s.Notes, fmt.Sprintf("read %d lead files and %d agent files, records from %s to %s", len(leads), len(s.Agents), isoTime(win.From), isoTime(win.To)))
	s.unread(unread.skipped, "transcript lines are no record")
	s.unread(unread.noTime, "transcript records have no time that can be read: they are in no figure")
	s.unread(unread.partial, "command lines could not be read to their end: a call of the pipeline's in them is not seen")
	s.unread(unread.badAnswer, "answers of an advisor cannot be read: consults.tsv counts them as asked alone")
	s.unread(unread.badUsage, "message lines have a token count that cannot be read whole: what could not be read is in no figure, and their dollars may be too low")
	s.note(back, "records of the leads are more than five minutes older than the record before them: the time around them may be in the wrong class or step")
	s.Doubts = unread.unclear
	return s, append(s.Unread, wrong...), nil
}

// moves counts the calls in an agent's file that moved the pipeline, or may have, in the sprints asked for. The project's
// own record holds the step changes among them from its first row on. did and may are the calls told already.
func (s *study) moves(t *transcript, did map[fact]bool, may map[doubt]bool) (sure, unsure int) {
	for _, f := range t.Facts {
		f.Session = ""
		kept := (f.Kind == factStep || f.Kind == factStart) && len(s.Rows) > 0 && f.T >= s.Rows[0].T
		if sprintAt(s.Sprints, f.T) != 0 && !kept && !did[f] {
			did[f] = true
			sure++
		}
	}
	for _, d := range t.Unclear {
		if sprintAt(s.Sprints, d.T) != 0 && !may[d.key()] {
			may[d.key()] = true
			unsure++
		}
	}
	return sure, unsure
}

var pauseRowRE = regexp.MustCompile(`(?m)^## ([^ \n]+) -- ` + record.OperKindPause + `\n- Session: ([^ \n]+)`)

// pauseHeadRE is the heading of such a row, whatever stands in it.
var pauseHeadRE = regexp.MustCompile(`(?m)^## .*-- ` + record.OperKindPause + `[ \t]*$`)

// pauseRows is when a message of the operator's raised the pause flag, by session: the message hook writes a row then,
// and the transcript holds no call for it.
func (s *study) pauseRows(w base.World, o options) (map[string][]int64, error) {
	data, there, err := source(w, record.HandoffLogPath(projectWorld(w, o)))
	if err != nil {
		return nil, err
	}
	if !there {
		s.Notes = append(s.Notes, "the project holds no handoff log: a pause that a message of the operator's raised is not seen")
	}
	raised, good := map[string][]int64{}, 0
	for _, m := range pauseRowRE.FindAllStringSubmatch(string(data), -1) {
		if t, ok := stamp(m[1]); ok {
			raised[m[2]] = append(raised[m[2]], t)
			good++
		}
	}
	s.unread(len(pauseHeadRE.FindAllString(string(data), -1))-good, "pauses of the handoff log have no time or session that can be read: they are not seen")
	return raised, nil
}

// lost is the time between a lead's first and last record that no class and no reason holds.
func (l *leadWalk) lost(t *transcript) int64 {
	left := t.last() - t.Events[0].T
	for _, p := range l.Pieces {
		left -= p.MS
	}
	for _, by := range l.Free {
		for _, ms := range by {
			left -= ms
		}
	}
	return max(0, left) + max(0, -left)
}

// onceEach drops the copies of a call that a forked session's file repeats.
func onceEach(facts []fact) (out []fact) {
	seen := map[fact]bool{}
	for _, f := range facts {
		key := f
		key.Session = ""
		if !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	return out
}

type counts struct {
	skipped, noTime, partial, badUsage, badAnswer int
	unclear                                       []doubt
}

func (c *counts) take(t *transcript) {
	c.skipped, c.noTime, c.partial, c.badUsage = c.skipped+t.Skipped, c.noTime+t.NoTime, c.partial+t.Partial, c.badUsage+t.BadUsage
	c.badAnswer += t.BadAnswer
	for _, d := range t.Unclear {
		if t.Agent == "" && !slices.ContainsFunc(c.unclear, func(o doubt) bool { return o.key() == d.key() }) { // a forked session's file repeats them
			c.unclear = append(c.unclear, d)
		}
	}
}

func (s *study) unread(n int, what string) {
	if n > 0 {
		s.Unread = append(s.Unread, fmt.Sprintf("%d %s", n, what))
	}
}

func (s *study) note(n int, what string) {
	if n > 0 {
		s.Notes = append(s.Notes, fmt.Sprintf("%d %s", n, what))
	}
}

func (s *study) consult(seat string, t *transcript) {
	for _, c := range t.Consults {
		known := false
		for _, have := range s.Consults {
			known = known || have.ID == c.ID
		}
		if !known {
			s.Consults = append(s.Consults, consultRow{c, seat, t.Session, t.Agent, sprintAt(s.Sprints, c.T)})
		}
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// closings reads how many stories each sprint has and when the audit anchors say it closed.
func (s *study) closings(w base.World, o options) error {
	for _, n := range o.sprints {
		f, _, found, err := record.SprintFrozen(w, o.project, record.SprintImplementation, n)
		if err != nil {
			return err
		}
		if !found { // it is not closed: the file in use may be its own
			if f, found, err = record.SprintRead(w, o.project, record.SprintImplementation); err != nil {
				return err
			}
			found = found && f.HasSprint && f.Unanswered == nil && f.Sprint == n
		}
		if found {
			s.Stories[n] = len(f.Entries)
		}
		if s.Stories[n] == 0 {
			s.Notes = append(s.Notes, "sprint "+itoa(n)+": no story in its status files, so nothing is given per story")
		}
	}
	anchors := record.CloseAnchorsPath(projectWorld(w, o))
	for _, f := range []string{anchors, record.CloseAnchorsArchiveName(anchors)} {
		data, _, err := source(w, f)
		if err != nil {
			return err
		}
		text, err := record.CloseAnchorsText(data)
		if err != nil {
			s.Unread = append(s.Unread, base.ShownName(f)+" cannot be read as text: "+err.Error())
			continue
		}
		for _, e := range record.CloseAnchorsParse(text, "").Entries {
			if n := sprintNumber(e.Get("sprint")); n > 0 && e.Get("closed_at") != "" {
				s.Closed[n] = e.Get("closed_at")
			}
		}
	}
	return nil
}

// readers is how many files are read at a time.
const readers = 4

// reduceAll reads files side by side and hands each to take, in the order given, one after the other.
func reduceAll(w base.World, paths []string, win window, name func(path string) (session, agent string), take func(i int, t *transcript)) error {
	origin, err := record.StatefileOriginRead(w)
	if err != nil {
		return fmt.Errorf("the harness-origin declaration cannot be read: %w", err)
	}
	openings, err := headsOf(origin)
	if err != nil {
		return err
	}
	type done struct {
		t   *transcript
		err error
	}
	slots := make([]chan done, len(paths))
	for i := range slots {
		slots[i] = make(chan done, 1)
	}
	ahead := make(chan struct{}, 2*readers) // files read and not yet taken: what is held at a time
	next := make(chan int)
	var all sync.WaitGroup
	for range readers {
		all.Add(1)
		go func() {
			defer all.Done()
			for i := range next {
				data, err := w.FS.ReadFile(paths[i])
				if err != nil {
					slots[i] <- done{nil, err}
					continue
				}
				session, agent := name(paths[i])
				slots[i] <- done{reduce(session, agent, data, win, openings), nil}
			}
		}()
	}
	all.Add(1)
	go func() {
		defer all.Done()
		defer close(next)
		for i := range paths {
			ahead <- struct{}{}
			next <- i
		}
	}()
	var first error
	for i := range paths {
		d := <-slots[i]
		<-ahead
		if d.err != nil && first == nil {
			first = d.err
		}
		if first == nil {
			take(i, d.t)
		}
	}
	all.Wait()
	return first
}

// young says whether a file was last written inside the window. A file is never older than its last record.
func young(w base.World, path string, win window) (bool, error) {
	in, err := w.FS.Stat(path)
	if err != nil {
		return false, err
	}
	return in.IsRegular && in.ModTime.UnixMilli() >= win.From, nil
}

func readLeads(w base.World, o options, win window) (leads []*transcript, err error) {
	names, err := w.FS.ReadDir(o.transcripts)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, n := range names {
		if !strings.HasSuffix(n, ".jsonl") {
			continue
		}
		p := filepath.Join(o.transcripts, n)
		ok, err := young(w, p, win)
		if err != nil {
			return nil, err
		}
		if ok {
			paths = append(paths, p)
		}
	}
	err = reduceAll(w, paths, win, func(p string) (string, string) { return strings.TrimSuffix(filepath.Base(p), ".jsonl"), "" },
		func(_ int, t *transcript) {
			if len(t.Events) > 0 || t.Skipped+t.NoTime > 0 {
				leads = append(leads, t)
			}
		})
	if err != nil {
		return nil, err
	}
	if len(leads) == 0 {
		return nil, fmt.Errorf("%s holds no session's transcript from the time asked for", base.ShownName(o.transcripts))
	}
	return ordered(leads), nil
}

// eachAgent hands over every agent's transcript written in the window with the file that says who the agent is. bad is how
// many of those files are there and cannot be read.
func eachAgent(w base.World, o options, win window, take func(t *transcript, meta record.TranscriptSubagent)) (bad int, err error) {
	names, err := w.FS.ReadDir(o.transcripts)
	if err != nil {
		return 0, err
	}
	var paths []string
	metas, sessions := map[string]record.TranscriptSubagent{}, map[string]string{}
	add := func(session, dir, f string) error {
		id, isLog := strings.CutSuffix(strings.TrimPrefix(f, "agent-"), ".jsonl")
		if !isLog || !strings.HasPrefix(f, "agent-") {
			return nil
		}
		p := filepath.Join(dir, filepath.Base(record.TranscriptSubagentPath(session, id)))
		if ok, err := young(w, p, win); err != nil || !ok {
			return err
		}
		data, err := base.ReadPlain(w.FS, filepath.Join(dir, filepath.Base(record.TranscriptSubagentMetaPath(session, id))))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		var whole bool
		if metas[p], whole = record.TranscriptSubagentParse(id, data); !whole && err == nil {
			bad++
		}
		sessions[p] = strings.TrimSuffix(filepath.Base(session), ".jsonl")
		paths = append(paths, p)
		return nil
	}
	// A workflow's agents have directories of their own below the session's.
	var walk func(session, dir string, deeper int) error
	walk = func(session, dir string, deeper int) error {
		files, err := w.FS.ReadDir(dir)
		if base.NothingThere(err) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := add(session, dir, f); err != nil {
				return err
			}
			if deeper > 0 && !strings.Contains(f, ".") {
				if err := walk(session, filepath.Join(dir, f), deeper-1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, n := range names {
		session := filepath.Join(o.transcripts, n+".jsonl")
		if strings.HasSuffix(n, ".jsonl") {
			continue
		}
		if err := walk(session, record.TranscriptSubagentDir(session), 4); err != nil {
			return 0, err
		}
	}
	return bad, reduceAll(w, paths, win, func(p string) (string, string) {
		return sessions[p], metas[p].AgentID
	}, func(i int, t *transcript) { take(t, metas[paths[i]]) })
}
