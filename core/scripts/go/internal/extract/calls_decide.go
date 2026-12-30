package extract

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/gate"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

// deed is what one simple command of a command line sets out to do to the pipeline's position. Whether it did is
// judged from what the call printed.
type deed struct {
	Kind   factKind
	Step   string
	Gate   string
	Nonce  string
	Sprint int
	Old    bool
	// Says is the line the program prints when it did it, and only then. Its group, when it has one, is the step, the
	// gate's nonce or the sprint. nil: the program prints nothing, and the call's success is all there is to go by.
	Says *regexp.Regexp
	// Maybe: the program does this only sometimes, so a call that worked and does not say it did not do it.
	Maybe bool
	// Plain: the call's exit is this program's own.
	Plain bool
	// Run is the place in the command line of the program's run. Said is that run's line, matched, and Mixed says that
	// the lines printed cannot be told apart by run.
	Run   int
	Said  []string
	Mixed bool
	// Looped: it can run more than once, or not at all: Times is how often, 0 when that is not known. Chain is the same for
	// runs of which each starts only when all before it worked.
	Looped       bool
	Times, Chain int
	// Silent: what it prints goes to a file. Quiet: it goes nowhere. Hidden: its errors go nowhere either. Merged: its errors stand in order with
	// what it prints.
	Silent, Quiet, Hidden, Merged bool
	// Stray: the line prints another file too, Again: one that it writes itself. Loose: it runs beside the others, or what it
	// prints is taken in. Ran: it ran for certain when the call worked.
	Stray, Again, Loose, Ran, Lost bool
	// Beside: something else in the line may have printed the line that is read as its own. Sound: it worked when the call did.
	// Away: it ran in another place than the project. Home: where the lead's session began.
	// Near: the line may print an earlier run's line, which is taken for its own only when its failure would be seen.
	// Seen: all that it says is seen. Kept: the files that hold all of it. File: the snapshot it names.
	// Lines: every line that it prints is seen, its errors aside.
	Beside, Sound, Away, Near, Seen, Lines bool
	Kept                                   []string
	Home, File                             string
	Exit                                   *regexp.Regexp // how the command line prints the run's exit, nil when it does not
	// Refused: the program's one run in the command says that it did not.
	Refused bool
	Subject string                 // a commit's
	Shown   *regexp.Regexp         // other lines that only a run that did it can have left, nil for none
	Known   []*regexp.Regexp       // of a lost deed: the lines that the other deeds of its command print
	Room    map[*regexp.Regexp]int // and how many of each they can print
}

const (
	engineProgram = "ai-dlc"
	stepKey       = "current_step_file"
	pauseFlag     = "pipeline-paused.flag"
	snapshotFile  = "pipeline-snapshot.md"
	unread        = "?" // a word whose value the command line does not tell
)

var (
	saysWritten  = regexp.MustCompile(`(?m)op\(s\) written to (.*?)(?: \(stamp|$)`) // its group is the snapshot's file
	saysPosition = regexp.MustCompile(`RECORD: ` + stepKey + `: ([A-Za-z0-9_./-]+)`)
	saysPaused   = regexp.MustCompile(`pause flag set`)
	saysCleared  = regexp.MustCompile(`the pause flag is absent`)
	saysArms     = regexp.MustCompile(record.LookGateRun + `[^ ]+ arms (?:PASS|ADJUDICATE) nonce=([A-Za-z0-9_-]+)`)
	saysOwed     = regexp.MustCompile(`lead rows owed at ([A-Za-z0-9_-]+):`)
	saysClose    = regexp.MustCompile(record.LookGateRun + `[^ ]+ close PASS nonce=([A-Za-z0-9_-]+)`)
	saysNoGate   = regexp.MustCompile(`no gate is open at `)
	saysFinished = regexp.MustCompile(`sprint ([0-9]+) closed and pushed`)

	// refusals is how the program of each line above says, at the start of a line of its own, that it did not.
	refusals = map[*regexp.Regexp]*regexp.Regexp{
		saysWritten:   regexp.MustCompile(`(?m)^snapshot(?: update|-update(?:\.sh)?): (?:REFUSED|refused|LOCK TIMEOUT|nothing written|move superseded)`),
		saysPosition:  regexp.MustCompile(`(?m)^(?:ROUTED?|RECORD): HARD_BLOCK`),
		saysPaused:    regexp.MustCompile(`(?m)^(?:session handoff-finish|handoff-run\.sh finish): REFUSED`),
		saysArms:      regexp.MustCompile(`(?m)^(?:gate-run: |` + record.LookGateRun + `[^ \n]+ arms FAIL|REMEDY |GATE-RESULT [^ \n]+ FAIL )`),
		saysOwed:      regexp.MustCompile(`(?m)^gate transition: (?:REFUSED|COULD NOT RUN)`),
		saysClose:     regexp.MustCompile(`(?m)^(?:gate-run: |` + record.LookGateRun + `[^ \n]+ close FAIL|REMEDY |GATE-RESULT [^ \n]+ FAIL )`),
		saysFinished:  regexp.MustCompile(`(?m)^FINISH: (?:HARD_BLOCK|REPUSH)`),
		oldSaysOpened: regexp.MustCompile(`(?m)^gate-checkpoint: FAIL`),
		oldSaysClosed: regexp.MustCompile(`(?m)^gate-checkpoint: FAIL`),
		oldSaysPlan:   regexp.MustCompile(`(?m)^gate-transition: (?:REFUSED|[0-9]+ refusal)`),
		oldSaysCommit: regexp.MustCompile(`(?m)^(?:nothing|no changes) added to commit|^nothing to commit`),
	}
)

// deedsOf reads a command line. program is the first program it runs, an engine command with its two words, for the table
// of tools. partial says that part of the line could not be read, so there may be more deeds.
func deedsOf(command string) (deeds []deed, program string, partial bool) {
	line := hooks.FrameShell(command)
	vars, f := valuesOf(line), filesOf(command, "/")
	var scripts []int
	runs, script := false, false // something other than a reader of files, and a shell whose commands are not in the line
	for i, s := range line.Segs {
		s = named(s, vars)
		if program == "" {
			program = shownProgram(s)
		}
		var some []deed
		switch s.Prog() {
		case "":
			if inShell(s) && !quoted(s) {
				script, scripts = true, append(scripts, i)
			}
			continue
		case engineProgram:
			some = engineDeeds(s)
		case "touch":
			for _, w := range s.Words[1:] {
				if path.Base(w.Text) == pauseFlag {
					some = []deed{{Kind: factPause}}
				}
			}
		default:
			if some = oldDeeds(s); some == nil && s.Words[0].Expands { // it may be the engine: the line does not say
				as := s
				as.Words = append([]hooks.FrameShellWord{{Text: engineProgram}}, s.Words[1:]...)
				some = engineDeeds(as)
			}
		}
		if !judged(s) {
			if script = script || inShell(s); inShell(s) && !reads(s) && !ofEngine(s) {
				scripts = append(scripts, i)
			}
			runs = runs || !reads(s)
		}
		for _, d := range some {
			d.place(line, i)
			for _, p := range f.parts[i+1:] {
				if p.seg.Prog() == "echo" { // in a file of its own, the exit of an older run can stand
					if p.out != "" && p.out != f.parts[i].out {
						d.Exit = nil
					}
					break
				}
			}
			d.Stray, d.Again = slices.ContainsFunc(f.reads, func(n string) bool { return holdsLines(n) || slices.Contains(f.adds, n) }), f.again
			if own := f.outs[i]; d.Silent && !(own != "" && f.again) { // nothing that is printed can be its line
				d.Quiet, d.Hidden = true, d.Hidden || d.Lost
			}
			d.Loose = s.Bg || s.Depth > 0 && strings.ContainsAny(command, "`") || s.Depth > 0 && strings.Contains(command, "$(")
			d.stand(f)
			d.Shown = commitShown(line.Segs, f, d)
			d.Plain, d.Sound = d.Plain && (!d.Loose || s.Bg), d.Sound && !d.Loose && !d.Maybe // the exit can be that of the program around it
			deeds = append(deeds, d)
		}
	}
	trapped := slices.ContainsFunc(line.Segs, func(s hooks.FrameShellSeg) bool { return s.Prog() == "trap" }) // it can change the exit
	for i := range deeds {
		deeds[i].Beside = deeds[i].Beside || len(scripts) > 0
		deeds[i].Plain, deeds[i].Sound = deeds[i].Plain && !trapped, deeds[i].Sound && !trapped
	}
	if program == "" {
		program = "other"
	}
	// Beside a call that is read, only a shell of its own can hide another. The lines that the read ones print are theirs.
	var known []*regexp.Regexp
	idle := true
	room := map[*regexp.Regexp]int{}
	for i, d := range deeds {
		if once := d.Says == saysWritten || d.Says == saysArms || d.Says == saysClose; once && !d.Quiet && (i == 0 || deeds[i-1].Run != d.Run) {
			room[d.Says] += max(d.Times, 1)
			if d.Again || d.Looped && d.Times == 0 {
				room[d.Says] += many
			}
		}
		if !d.Quiet {
			known = append(known, d.Says)
		}
		if d.Says == oldSaysPlan && !d.Quiet {
			known = append(known, saysOwed)
		}
		idle = idle && (d.Kind == factNone && d.Says != saysWritten)
	}
	if script || idle && runs && pipelineRE.MatchString(command) {
		deeds = append(deeds, deed{Kind: factLost, Known: known, Room: room})
	}
	return deeds, program, line.Unread
}

// stand sets what the files and the other parts of the line tell of the deed's run.
func (d *deed) stand(f files) {
	own := f.own(d.Run)
	d.Seen, d.Kept = shown(f.parts, d.Run, d.Says, d.Loose)
	d.Lines = printsAll(f.parts, d.Run, d.Loose)
	d.Near = foreign(f.parts, d.Run, own)
	d.Beside = d.Near && !d.Seen && !shownWhole(f.parts, own, d.Kept, d.Says)
}

// judged says whether a segment runs a program that is judged here, with a verb that the line tells: when it gives no
// deed, it does none.
func judged(s hooks.FrameShellSeg) bool {
	if s.Prog() == engineProgram {
		return !slices.ContainsFunc(s.Words, func(w hooks.FrameShellWord) bool { return w.Text == unread })
	}
	return oldProgramRE.MatchString(s.Prog())
}

// oldProgramRE is the old programs that are read, and two that print the snapshot's line for a change that is no step.
var oldProgramRE = regexp.MustCompile(`^(?:` + oldPrograms + `|round-run\.sh|dispatch-story\.sh)$`)

// quoted says whether a shell is given its commands in the line, which are segments of their own.
func quoted(s hooks.FrameShellSeg) bool {
	return slices.ContainsFunc(s.Wrap, func(w string) bool {
		return strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.Contains(w, "c")
	})
}

// pipelineRE is a command text that may run one of the programs judged here.
var pipelineRE = regexp.MustCompile(stepKey + `|` + strings.ReplaceAll(strings.Join([]string{record.SnapshotUpdateVerb, state.StoryTransitionVerb, gate.ArmsVerb,
	gate.TransitionVerb, gate.CloseVerb, state.RetroFinishVerb, state.DeployEnterVerb, state.DeployRouteVerb, state.DeployUnrouteVerb, round.MergeReviewVerb}, `|`), ` `, `\s+`) + `|` + oldPrograms)

// onlyReads is the programs that print what is written elsewhere: a success line in their output is a copy.
var onlyReads = map[string]bool{"cat": true, "head": true, "tail": true, "grep": true, "egrep": true, "rg": true, "sed": true, "awk": true, "jq": true, "ls": true,
	"find": true, "cut": true, "tr": true, "uniq": true, "nl": true, "column": true, "less": true, "tac": true, "read": true, "true": true, ":": true,
	"sleep": true, "set": true, "export": true, "[[": true, "date": true, "pwd": true, "exit": true, "basename": true, "dirname": true, "stat": true,
	"comm": true, "paste": true, "wc": true, "sort": true, "git": true, "diff": true, "cd": true, "echo": true, "printf": true, "test": true, "[": true}

// reads says whether a segment only prints what is written elsewhere.
func reads(s hooks.FrameShellSeg) bool {
	if s.Prog() != "xargs" {
		return onlyReads[s.Prog()]
	}
	for i := 1; i < len(s.Words); i++ { // the program that it starts is the first word that is no option and no option's value
		w := s.Words[i].Text
		if len(w) == 2 && w[0] == '-' && strings.Contains("IJdEnPLsRS", w[1:]) {
			i++
		} else if !strings.HasPrefix(w, "-") {
			return onlyReads[path.Base(w)]
		}
	}
	return true
}

func inShell(s hooks.FrameShellSeg) bool {
	return slices.ContainsFunc(s.Wrap, func(w string) bool { return w == "bash" || w == "sh" || w == "zsh" })
}

// many is more lines of a kind than any output holds.
const many = 1 << 30

// lost says whether an output holds a line that one of the programs prints when it did something, those in known left out.
func lost(text string, known []*regexp.Regexp) bool {
	for _, says := range []*regexp.Regexp{saysWritten, saysPosition, saysArms, saysOwed, saysClose, saysFinished, oldSaysOpened, oldSaysClosed, oldSaysPlan} {
		if !slices.Contains(known, says) && says.MatchString(text) {
			return true
		}
	}
	return false
}

// shownProgram is the segment's program, "" for one that only prepares the next.
func shownProgram(s hooks.FrameShellSeg) string {
	switch p := s.Prog(); p {
	case "cd", "export", "set", "source", ".", "[", "test", "echo", "true":
		return ""
	case engineProgram:
		for _, w := range s.Words[1:min(3, len(s.Words))] {
			p += " " + w.Text
		}
		return p
	default:
		return p
	}
}

// named is the segment with each word that is one variable replaced by its value, when the command line gives the
// variable one value. Of a word that still holds an expansion the last part of its path is kept when that is plain text;
// any other such argument is unread, and such a program's name is left as it was written.
func named(s hooks.FrameShellSeg, vars map[string][]string) hooks.FrameShellSeg {
	if of := inOne(s, vars); of != nil {
		return *of
	}
	words := append([]hooks.FrameShellWord(nil), s.Words...)
	for i, w := range words {
		if !w.Expands {
			continue
		}
		name, _ := strings.CutPrefix(w.Text, "$")
		if in, ok := strings.CutPrefix(name, "{"); ok {
			name = strings.TrimSuffix(in, "}")
		}
		text := w.Text
		v := vars[name]
		if len(v) == 1 {
			text = v[0]
		}
		last := strings.LastIndexByte(text, '/')
		if strings.Contains(unsubstituted(text), " ") { // more than a path
			last = -1
		}
		switch {
		case !strings.ContainsAny(text, "$`"):
			words[i].Text, words[i].Expands = text, false
		case last >= 0 && last+1 < len(text) && !strings.ContainsAny(text[last:], "$`)}") && (len(v) != 1 || !strings.Contains(text, " ")):
			words[i].Text, words[i].Expands = unread+text[last:], false
		case i > 0 && words[i-1].Text == "--set" && noStep(vars[name]):
			words[i].Text = vars[name][0]
		case i > 0:
			words[i].Text = unread
		}
	}
	s.Words = words
	return s
}

// substitutedRE is a command whose output stands in a word.
var substitutedRE = regexp.MustCompile("\\$\\([^()]*\\)|`[^`]*`")

// unsubstituted is a text without the commands whose output stands in it.
func unsubstituted(text string) string {
	for {
		less := substitutedRE.ReplaceAllString(text, "")
		if less == text {
			return text
		}
		text = less
	}
}

// inOne is the segment when one variable holds its program and the first words after it, nil when none does.
func inOne(s hooks.FrameShellSeg, vars map[string][]string) *hooks.FrameShellSeg {
	if len(s.Words) == 0 || s.Words[0].Quoted || !strings.HasPrefix(s.Words[0].Text, "$") {
		return nil
	}
	name := strings.Trim(s.Words[0].Text[1:], "{}")
	if len(vars[name]) != 1 || !strings.Contains(vars[name][0], " ") {
		return nil
	}
	line := hooks.FrameShell(substitutedRE.ReplaceAllString(vars[name][0], "$${_}"))
	if len(line.Segs) != 1 {
		return nil
	}
	in := line.Segs[0]
	s.Wrap, s.Assign = append(slices.Clone(s.Wrap), in.Wrap...), append(slices.Clone(s.Assign), in.Assign...)
	rest := maps.Clone(vars)
	delete(rest, name) // a value that names itself
	s.Words = append(slices.Clone(in.Words), named(hooks.FrameShellSeg{Words: append([]hooks.FrameShellWord{{Text: "x"}}, s.Words[1:]...)}, vars).Words[1:]...)
	s = named(s, rest)
	return &s
}

func engineDeeds(s hooks.FrameShellSeg) []deed {
	runs := func(verb string) ([]string, bool) {
		rest, ok := hooks.FrameShellRuns(s, engineProgram, strings.Split(verb, " ")...)
		if !ok {
			return nil, false
		}
		var args []string
		for _, w := range rest {
			args = append(args, w.Text)
		}
		return args, true
	}
	either := func(verbs ...string) bool {
		for _, v := range verbs {
			if _, ok := runs(v); ok {
				return true
			}
		}
		return false
	}
	if args, ok := runs(record.SnapshotUpdateVerb); ok {
		words, _ := hooks.FrameShellRuns(s, engineProgram, strings.Split(record.SnapshotUpdateVerb, " ")...)
		return append(stepDeeds(args), maybeStep(words)...)
	}
	if args, ok := runs(state.StoryTransitionVerb); ok {
		return stepDeeds(args)
	}
	if args, ok := runs(gate.ArmsVerb); ok {
		return []deed{{Kind: factOpen, Gate: option(args, "--gate"), Step: stepName(option(args, "--step")), Says: saysArms}}
	}
	if args, ok := runs(gate.TransitionVerb); ok {
		return gateThreeOf(args)
	}
	if args, ok := runs(gate.CloseVerb); ok {
		return []deed{{Kind: factClose, Gate: option(args, "--gate"), Nonce: option(args, "--nonce"), Step: stepName(option(args, "--step")), Says: saysClose}}
	}
	if args, ok := runs(record.CheckpointCloseVerb); ok {
		return []deed{{Kind: factDropGate, Nonce: option(args, "--nonce"), Says: saysNoGate}}
	}
	if args, ok := runs(state.RetroFinishVerb); ok {
		n := 0
		if len(args) > 0 {
			n = sprintNumber(args[0])
		}
		return []deed{{Kind: factEnd, Sprint: n, Says: saysFinished}, {Kind: factStep, Step: retroStep, Says: saysFinished}, {Kind: factPause, Says: saysPaused, Maybe: true}}
	}
	switch {
	case either(state.DeployEnterVerb):
		return []deed{{Kind: factStep, Step: "deploy-validate", Says: saysPosition}}
	case either(state.DeployRouteVerb, state.DeployUnrouteVerb):
		return []deed{{Kind: factStep, Says: saysPosition, Maybe: true}}
	case either(round.MergeNextGate3Verb):
		return []deed{gateThree(true)}
	// These two take a review and, when they are given the transcripts and the story is ready, start its gate 3 themselves.
	case either(round.MergeReviewVerb, round.MergeCheckSerialVerb):
		if slices.ContainsFunc(s.Words, func(w hooks.FrameShellWord) bool { return w.Text == "--transcript-dir" || w.Text == unread }) {
			return []deed{gateThree(true)}
		}
	case either(state.RetroBlockedVerb, state.SessionHandoffBlockedVerb):
		return []deed{{Kind: factPause, Says: saysPaused, Maybe: true}}
	case either(state.SessionHandoffFinishVerb):
		return []deed{{Kind: factPause, Says: saysPaused}}
	case either(state.SessionClearPauseVerb):
		return []deed{{Kind: factUnpause, Says: saysCleared}}
	}
	return nil
}

const retroStep = "retro"

func gateThree(maybe bool) deed {
	return deed{Kind: factOpen, Gate: gate.GateImplementation3, Step: "implementation", Says: saysOwed, Maybe: maybe}
}

// gateThreeOf reads the arguments of the program that opens a story's gates: gates 1 and 2 never start gate 3.
func gateThreeOf(args []string) []deed {
	if len(args) > 1 && (args[1] == "1" || args[1] == "2") {
		return nil
	}
	return []deed{gateThree(len(args) < 2 || args[1] != "3")}
}

// stepDeeds reads the arguments of the program that writes the snapshot.
func stepDeeds(args []string) (deeds []deed) {
	if file := option(args, "--snapshot"); file != "" && file != unread && path.Base(file) != snapshotFile { // a copy
		return []deed{{Kind: factNone, Says: saysWritten}}
	}
	for i := 0; i < len(args); i++ {
		field := args[i] == "--set" && i+2 < len(args)
		switch {
		case field && args[i+1] == stepKey:
			deeds = append(deeds, deed{Kind: factStep, Step: stepSet(args[i+2]), Says: saysWritten})
			i += 2
		case field && args[i+1] == unread: // it may be the step
			deeds = append(deeds, deed{Kind: factStep, Step: unread, Says: saysWritten})
			i += 2
		case args[i] == "--gate-passed" && !stand(args[i+1:], 4) || args[i] == "--init" && !stand(args[i+1:], 2):
			deeds = append(deeds, deed{Kind: factStep, Step: unread, Says: saysWritten})
		case args[i] == "--gate-passed": // the gate, its nonce, the time, the step
			deeds = append(deeds, deed{Kind: factStep, Step: stepSet(args[i+4]), Says: saysWritten})
			i += 4
		case args[i] == "--init":
			deeds = append(deeds, deed{Kind: factStart, Sprint: sprintNumber(args[i+2]), Says: saysWritten},
				deed{Kind: factStep, Step: stepSet(args[i+1]), Says: saysWritten})
			i += 2
		}
	}
	if deeds == nil {
		deeds = []deed{{Kind: factNone, Says: saysWritten}}
	}
	for i := range deeds {
		deeds[i].File = option(args, "--snapshot")
	}
	return deeds
}

// stand says whether an option's n words stand there one by one: none is the next option, or holds several.
func stand(args []string, n int) bool {
	return len(args) >= n && !slices.ContainsFunc(args[:n], func(w string) bool { return strings.HasPrefix(w, "--") || strings.Contains(w, " ") })
}

// loose says whether the word i of a snapshot update can stand for several words, and so for a field and its value, or for
// the name of a field.
func loose(words []hooks.FrameShellWord, i int) bool {
	w := words[i]
	if several := !w.Quoted && strings.HasPrefix(w.Raw, "$") && strings.Contains(w.Text, " "); w.Text != unread && !several {
		return false
	}
	before := func(n int) string {
		if i < n {
			return ""
		}
		return words[i-n].Text
	}
	for n := 1; n <= 4; n++ {
		if before(n) == "--gate-passed" { // stepDeeds reads its four words
			return false
		}
	}
	if before(1) == "--set" || w.Quoted && listRE.MatchString(w.Raw) {
		return true
	}
	return !w.Quoted && !strings.HasPrefix(before(1), "--") && before(2) != "--set"
}

// maybeStep is a step that the unread words of a snapshot update may set.
func maybeStep(words []hooks.FrameShellWord) []deed {
	for i := range words {
		field := i > 0 && words[i-1].Text == "--set"
		if field && (words[i].Text == unread && i+1 < len(words) || words[i].Text != unread && !strings.Contains(words[i].Text, stepKey)) { // read as a field, or no step
			continue
		}
		if loose(words, i) {
			return []deed{{Kind: factStep, Step: unread, Says: saysWritten}}
		}
	}
	return nil
}

func option(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// stepName is the step that a value names, read as the snapshot's own reader does: what stands behind the file's name is
// left out. "" when it names none.
func stepName(v string) string {
	return strings.TrimSuffix(stepFile(v), ".md")
}

func stepFile(v string) string {
	line, _, _ := strings.Cut(v, "\n")
	d := record.SnapshotParse([]byte("## " + record.SnapshotSectionPosition + "\n- " + stepKey + ": " + line + "\n"))
	return base.TrimRightSpaceC(record.SnapshotStepFile(d).Name)
}

// listRE is an expansion that gives several words though it stands in quotes, in bash or in zsh.
var listRE = regexp.MustCompile(`\$@|\$\{!?@|\$\{\([^)]*@|\[@\]`)

var stepNameRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// stepSet is the step that a value written into the snapshot names, unread for words that do not begin with a file's name.
func stepSet(v string) string {
	step := stepName(v)
	if step != "" && !stepNameRE.MatchString(step) || len(base.FieldsAwk(v)) > 1 && !strings.HasSuffix(stepFile(v), ".md") {
		return unread
	}
	return step
}

func sprintNumber(v string) int {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// outcome is how a call ended, as far as the transcript tells.
type outcome struct {
	Began, Ended int64
	Known        bool // it ended, and its exit is known
	OK           bool // that exit was 0
	Text         string
}

// failsWhole is the programs of which a failure says that the deed was not done.
var failsWhole = map[*regexp.Regexp]bool{saysWritten: true, saysArms: true, saysClose: true, saysOwed: true, oldSaysPlan: true}

// judge says what a deed did, given how its call ended. The program's own line decides, not the exit: behind a pipe
// or `|| true` the exit is another program's. unclear: it cannot be told.
func judge(d deed, o outcome) (f fact, did, unclear bool) {
	f = fact{T: o.Ended, Began: o.Began, Kind: d.Kind, Step: d.Step, Gate: d.Gate, Nonce: d.Nonce, Sprint: d.Sprint, Source: "call"}
	if d.Old {
		f.Source = "old call"
	}
	said := d.Said
	if d.Near && notStartedRE.MatchString(o.Text) {
		d.Beside = true
	}
	if d.Beside && (said != nil || d.Refused) && !(said != nil && d.Sound && o.Known && o.OK) {
		if d.Plain && d.Ran && o.Known && !o.OK && failsWhole[d.Says] {
			return f, false, false
		}
		said, d.Mixed, d.Refused = nil, true, false
	}
	switch {
	case d.Kind == factNone:
		return f, false, false
	case d.Kind == factLost:
		more := false
		for says, n := range d.Room {
			more = more || len(says.FindAllString(o.Text, -1)) > n
		}
		return f, false, more || lost(o.Text, d.Known)
	case said != nil:
	case d.Shown != nil && d.Shown.MatchString(o.Text):
	case d.Exit != nil && !d.Maybe && len(d.Exit.FindAllString(o.Text, -1)) == 1:
		if d.Exit.FindStringSubmatch(o.Text)[1] != "0" {
			return f, false, !failsWhole[d.Says]
		}
	case d.Mixed:
		return f, false, true
	case d.Says == nil:
		if !o.Known || !o.OK || !d.Ran {
			return f, false, !o.Known || !d.Plain || o.OK
		}
	case d.Refused:
		return f, false, false
	// Only an output seen whole shows that it did nothing; for a step, its own failure too. A pause is set before a failure,
	// and a retro that finished set none.
	case d.Maybe && d.Kind == factStep:
		return f, false, !(d.Plain && o.Known && (!o.OK || o.Text != "" && !d.Silent))
	case d.Maybe && d.Kind == factPause:
		return f, false, !(d.Plain && !d.Silent && o.Known && o.Text != "") && !saysFinished.MatchString(o.Text)
	case d.Maybe: // only all its lines show that it opened none
		return f, false, !(o.Known && o.Text != "" && !d.Silent && d.Lines)
	case o.Known && !o.OK && d.Plain:
		return f, false, d.Kind == factPause && !(d.Lines && o.Text != "") // one is set before a failure, and says so
	case o.Known && o.OK && d.Plain && d.Ran && o.Text == "":
		// Its own exit says that it worked.
	default:
		return f, false, true
	}
	if d.Away || path.IsAbs(d.File) && !near(path.Dir(path.Dir(d.File)), d.Home) || d.Says == saysWritten && len(said) > 1 && path.IsAbs(said[1]) && !near(path.Dir(path.Dir(said[1])), d.Home) {
		return f, false, true
	}
	if len(said) > 1 {
		switch d.Kind {
		case factStep:
			if d.Step == "" && d.Says != saysWritten {
				f.Step = stepName(said[1])
			}
		case factOpen, factClose:
			for _, nonce := range said[1:] {
				if nonce != "" {
					f.Nonce = nonce
				}
			}
		case factEnd:
			f.Sprint = sprintNumber(said[1])
		}
	}
	for _, v := range []*string{&f.Gate, &f.Nonce} {
		if *v == unread {
			*v = ""
		}
	}
	switch d.Kind {
	case factStep:
		unclear = f.Step == "" || f.Step == unread
	case factOpen:
		unclear = f.Nonce == "" && said == nil && !d.Old
	case factStart, factEnd:
		unclear = f.Sprint == 0
	}
	if (d.Kind == factOpen || d.Kind == factClose) && f.Step == unread {
		f.Step = ""
	}
	return f, !unclear, unclear
}

var nonceTimeRE = regexp.MustCompile(`-([0-9]{4})([0-9]{2})([0-9]{2})T([0-9]{2})([0-9]{2})([0-9]{2})Z$`)

// nonceTime is the second a gate's nonce was minted at, which is the time its metrics rows carry.
func nonceTime(nonce string) (ms int64, ok bool) {
	m := nonceTimeRE.FindStringSubmatch(nonce)
	if m == nil {
		return 0, false
	}
	return stamp(m[1] + "-" + m[2] + "-" + m[3] + "T" + m[4] + ":" + m[5] + ":" + m[6] + "Z")
}
