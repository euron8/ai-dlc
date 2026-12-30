package extract

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/hooks"
)

// said is one line of a program's: what it printed when it did its work, or its refusal.
type said struct {
	at int
	m  []string // nil for a refusal
}

// tellApart gives each deed what its own run printed. What does not show whose line a line is leaves every run of that
// program untold: a run can fail with words that are not known here, or its line can be cut away.
func tellApart(deeds []deed, text string) []deed {
	out := append([]deed(nil), deeds...)
	done := map[*regexp.Regexp]bool{nil: true}
	for i := range out {
		if says := out[i].Says; !done[says] {
			done[says] = true
			lineUp(out, says, text)
		}
	}
	return out
}

func lineUp(deeds []deed, says *regexp.Regexp, text string) {
	yes, answers, refused := linesOf(says, text)
	if len(answers) == 0 {
		return
	}
	var runs, shown []deed                                                                      // one deed of each run, and of those that print here, a loop's as often as it runs
	apart, chain, merged, told, heard, other, beside := true, true, true, true, 0, false, false // heard: how many lines that say it did can be seen
	for _, d := range deeds {
		if d.Says != says || len(runs) > 0 && runs[len(runs)-1].Run == d.Run {
			continue
		}
		runs = append(runs, d)
		apart = apart && (d.Hidden || !d.Silent) && (!d.Looped || d.Times > 0)
		chain = chain && !d.Hidden && !d.Looped && d.Chain == runs[0].Chain
		merged = merged && (d.Merged || says == oldSaysCommit) // git prints both to its output
		told = told && (d.Quiet || !d.Silent) && (!d.Looped || d.Times > 0)
		other, beside = other || d.Stray, beside || d.Loose || d.Again
		if !d.Quiet {
			heard += max(d.Times, 1)
		}
		for n := 0; !d.Hidden && n < max(d.Times, 1); n++ {
			shown = append(shown, d)
		}
	}
	give := func(run deed, l said, sure bool) {
		for i := range deeds {
			d := &deeds[i]
			if d.Says != says || d.Run != run.Run {
				continue
			}
			sure := sure && !d.otherGate(l) && !(d.Looped && len(runs) > 1) // one deed stands for all turns of a loop
			if d.Mixed = !sure; sure {
				d.Said, d.Refused = l.m, l.m == nil
			}
		}
	}
	switch {
	case other || len(runs) > 1 && beside: // a file's lines may stand among them, or in another order
		for _, r := range runs {
			give(r, said{}, false)
		}
	case len(runs) == 1:
		var mine []said
		for _, l := range yes {
			if !runs[0].otherGate(l) && !slices.ContainsFunc(mine, func(o said) bool { return slices.Equal(o.m, l.m) }) {
				mine = append(mine, l)
			}
		}
		gate := runs[0].Kind == factOpen || runs[0].Kind == factClose
		switch {
		case runs[0].Quiet && len(mine) > 0, runs[0].Hidden && refused: // it cannot be its own
			give(runs[0], said{}, false)
		case len(mine) == 0:
			give(runs[0], said{}, refused)
		case refused || gate && len(mine) > 1: // the line of an earlier run stands beside it, or it ran more than once
			give(runs[0], said{}, false)
		default:
			give(runs[0], mine[len(mine)-1], true)
		}
	case told && !refused && len(yes) == heard: // each prints one such line at most, so each did
		at := 0
		for _, r := range runs {
			for n := 0; n < max(r.Times, 1); n++ {
				if r.Quiet {
					give(r, said{}, false)
				} else {
					give(r, yes[at], true)
					at++
				}
			}
		}
	case apart && chain && len(yes) < len(runs): // the first that fails is the last that runs
		for i, r := range runs {
			if i < len(yes) {
				give(r, yes[i], true)
			} else {
				give(r, said{}, refused)
			}
		}
	case apart && merged && len(answers) == len(shown): // each gives one answer at most, in the order they ran
		for i, r := range shown {
			give(r, answers[i], true)
		}
	default:
		for _, r := range runs {
			give(r, said{}, false)
		}
	}
}

// otherGate says whether a line is about a gate that is not the deed's.
func (d deed) otherGate(l said) bool {
	return (d.Kind == factOpen || d.Kind == factClose) && d.Nonce != "" && d.Nonce != unread && len(l.m) > 1 && !slices.Contains(l.m[1:], d.Nonce)
}

// linesOf is a program's lines in a text: those that say it did, and all its answers in order, with refusals that follow
// each other as one, since a refusal is one line or several.
func linesOf(says *regexp.Regexp, text string) (yes, answers []said, refused bool) {
	for _, m := range says.FindAllStringSubmatchIndex(text, -1) {
		l := said{at: m[0]}
		for g := 0; g+1 < len(m); g += 2 {
			group := ""
			if m[g] >= 0 {
				group = text[m[g]:m[g+1]]
			}
			l.m = append(l.m, group)
		}
		yes = append(yes, l)
	}
	each := slices.Clone(yes)
	if not := refusals[says]; not != nil {
		for _, m := range not.FindAllStringIndex(text, -1) {
			each, refused = append(each, said{at: m[0]}), true
		}
	}
	slices.SortStableFunc(each, func(a, b said) int { return a.at - b.at })
	for i, l := range each {
		if l.m != nil || i == 0 || each[i-1].m != nil {
			answers = append(answers, l)
		}
	}
	return yes, answers, refused
}

// place sets what the command line tells of where the deed's run stands: its segment is i.
func (d *deed) place(line hooks.FrameShellCmd, i int) {
	s := line.Segs[i]
	d.Ran = !s.Bg && !slices.ContainsFunc(line.Segs[:i], func(o hooks.FrameShellSeg) bool { // it may have ended there, and well
		return o.Prog() == "exit" && (len(o.Words) < 2 || strings.Trim(o.Words[1].Text, "123456789") != "")
	})
	if i > 0 && line.Segs[i-1].After == "&&" { // it ran for certain when all that follows worked too, by the call's own exit
		for _, o := range line.Segs[i : len(line.Segs)-1] {
			d.Ran = d.Ran && o.After == "&&"
		}
	}
	d.Run, d.Plain, d.Looped, d.Times, d.Exit = i, i == len(line.Segs)-1, s.Loops > 0, timesOf(line, i), exitShown(line.Segs, i)
	if s.Branches > s.Loops { // a branch, or the body of a function
		d.Looped, d.Times = true, 0
	}
	sure := s.Before != "!" && s.Before != "||"
	for _, o := range line.Segs[:i] {
		if o.After != "&&" {
			d.Chain, sure = d.Chain+1, s.Before != "!" && o.After != "||"
		}
		sure = sure && o.Before != "!"
	}
	if !sure { // it is in no such chain
		d.Chain, d.Ran = -1-i, false
	}
	d.Ran = d.Ran && !d.Looped
	d.Sound = d.Ran && !slices.ContainsFunc(line.Segs[i:len(line.Segs)-1], func(o hooks.FrameShellSeg) bool { return o.After != "&&" })
	out, errs, merged := sentTo(s)
	d.Merged = merged
	d.Silent, d.Quiet, d.Hidden, d.Lost = out != "", out == "/dev/null", out == "/dev/null" && errs == "/dev/null", errs != ""
}

// exitShown is how the command line prints the exit of its segment i in an echo that follows at once: the number is the
// group. nil when it does not, or when the number can be another's.
func exitShown(segs []hooks.FrameShellSeg, i int) *regexp.Regexp {
	always := func(s hooks.FrameShellSeg) bool { return s.Branches == 0 && s.Loops == 0 && s.Depth == 0 && !s.InC }
	j, mark := i, "$?"
	if b := segs[i].Before; b == "||" || b == "!" || !always(segs[i]) {
		return nil
	}
	for ; j < len(segs) && (segs[j].After == "|" || segs[j].After == "|&"); j++ {
		if segs[i].Before == "|" { // it is not the first of its pipe
			return nil
		}
		mark = "${PIPESTATUS[0]}"
	}
	if j+1 >= len(segs) || segs[j].After != ";" && segs[j].After != "\n" || segs[j+1].Prog() != "echo" || !always(segs[j+1]) {
		return nil
	}
	head := func(s hooks.FrameShellSeg, mark string) string {
		var words []string
		for _, w := range s.Words[1:] {
			words = append(words, w.Text)
		}
		before, _, ok := strings.Cut(strings.Join(words, " "), mark)
		if !ok {
			return ""
		}
		return before
	}
	before := head(segs[j+1], mark)
	for k, s := range segs {
		if p := s.Prog(); before == "" || k != j+1 && (p == "echo" || p == "printf") && (head(s, "$?") == before || head(s, "${PIPESTATUS[0]}") == before) {
			return nil
		}
	}
	return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(before) + `([0-9]+)\b`)
}

// files is the files that a command line names, each by its full path, or as unread when the line does not tell it.
type files struct {
	writes  []string       // what it prints goes there
	adds    []string       // those of them that can hold more than it printed
	reads   []string       // it prints what stands there, and that can be what another call printed
	touches []string       // another program is given the name, and may write it
	outs    map[int]string // by segment, the file its own output goes to
	again   bool           // it prints a file that it writes itself
	at      [][]string     // by segment, the places that decide which project it is about, as far as the line tells
	parts   []part
}

// texts are the files that hold no program's printed lines.
var texts = map[string]bool{".md": true, ".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".go": true, ".sh": true}

// holdsLines says whether a file can hold lines that a program printed.
func holdsLines(file string) bool { return !texts[path.Ext(file)] }

// printers print what the files hold that they are given; for the searchers among them the first word is no file.
var (
	searchers = map[string]bool{"grep": true, "egrep": true, "rg": true, "sed": true, "awk": true, "jq": true}
	printers  = map[string]bool{"cat": true, "head": true, "tail": true, "grep": true, "egrep": true, "rg": true, "sed": true, "awk": true, "jq": true,
		"sort": true, "uniq": true, "cut": true, "nl": true, "tac": true, "less": true}
)

func filesOf(command, dir string) (f files) {
	line := hooks.FrameShell(command)
	vars := valuesOf(line)
	known := maps.Clone(vars) // with the variables in their values put in
	for name, values := range vars {
		if len(values) == 1 {
			known[name] = []string{filled(values[0], vars)}
		}
	}
	f.outs = map[int]string{}
	var fresh []string  // begun anew by the line itself
	sub, depth := "", 0 // where a shell of its own went, and how deep that one is
	name := func(w hooks.FrameShellWord) string {
		text := named(hooks.FrameShellSeg{Words: []hooks.FrameShellWord{{Text: "x"}, w}}, vars).Words[1].Text
		switch {
		case strings.Contains(text, unread):
			if v, ok := strings.CutPrefix(strings.Trim(w.Raw, `"`), "$"); ok && len(vars[v]) == 1 { // the same file each time the line names it
				return unread + v
			}
			return unread
		case path.IsAbs(text):
			return path.Join(text)
		case dir == "":
			return unread
		}
		return path.Join(dir, text)
	}
	inLine := func(w hooks.FrameShellWord) string {
		n := name(w)
		if full := filled(w.Text, known); n == unread && path.IsAbs(full) && !strings.ContainsAny(full, "$`") {
			return path.Join(full)
		}
		return n
	}
	for i, s := range line.Segs {
		place := dir
		if depth > 0 && s.Depth >= depth {
			place = sub
		} else {
			depth = 0
		}
		of := placed(s, vars)
		ran := named(of, known)
		at := []string{place, rootOf(word(ran, 0))}
		at = append(at, known["AI_DLC_PROJECT_ROOT"]...)
		for _, a := range ran.Assign { // one that a variable holds beside its program
			if a.Name == "AI_DLC_PROJECT_ROOT" {
				at = append(at, a.Value.Text)
			}
		}
		if s.Prog() == "cd" || s.Prog() == "pushd" || s.Prog() == "popd" {
			f.at, f.parts = append(f.at, nil), append(f.parts, part{seg: s, still: true})
			if s.Depth > 0 && s.Branches == 0 && len(s.Words) == 2 {
				sub, depth = name(of.Words[1]), s.Depth
			}
			if len(s.Words) != 2 || s.Depth > 0 || s.Branches > 0 {
				dir = ""
			} else if dir = name(of.Words[1]); !path.IsAbs(dir) {
				dir = ""
			}
			continue
		}
		had := len(f.reads)
		var shows []string
		for _, r := range s.Redirs {
			n := name(r.Target)
			switch {
			case n == "/dev/null" || strings.HasPrefix(r.Op, "<<"):
			case r.Op == "<" && printers[s.Prog()]:
				f.reads, shows = append(f.reads, n), append(shows, inLine(r.Target))
			case r.Op == ">&" && strings.Trim(r.Target.Text, "0123456789-") == "":
			case strings.Contains(r.Op, ">"):
				if f.writes = append(f.writes, n); r.Fd != "2" {
					f.outs[i] = n
				}
				if strings.HasSuffix(r.Op, ">>") {
					f.adds = append(f.adds, n)
				} else {
					fresh = append(fresh, n)
				}
			}
		}
		flag := func(name string) bool {
			return slices.ContainsFunc(s.Words, func(w hooks.FrameShellWord) bool { return strings.HasPrefix(w.Text, name) })
		}
		var tees []string
		prints, pattern := printers[s.Prog()], searchers[s.Prog()]
		for i, w := range s.Words {
			if i == 0 || strings.HasPrefix(w.Text, "-") || strings.Trim(w.Text, "+0123456789") == "" || judged(s) && s.Prog() != "" {
				continue
			}
			switch n := name(w); {
			case s.Prog() == "tee":
				f.writes, tees = append(f.writes, n), append(tees, n)
				if flag("-a") {
					f.adds = append(f.adds, n)
				}
			case prints && pattern:
				pattern = false
			case prints && !(s.Prog() == "sed" && flag("-i")):
				f.reads, shows = append(f.reads, n), append(shows, inLine(w))
			case !reads(s) && !oldWaits(ran) && path.IsAbs(n):
				f.touches = append(f.touches, n)
			}
		}
		p := part{seg: s, reads: slices.Clone(f.reads[had:]), tees: tees, shows: shows}
		for _, r := range s.Redirs {
			if r.Op == "&>" || r.Op == "&>>" || strings.HasPrefix(r.Op, ">") && (r.Fd == "" || r.Fd == "1") && (r.Op != ">&" || strings.Trim(r.Target.Text, "0123456789-") != "") {
				p.out, p.into = name(r.Target), inLine(r.Target)
			}
		}
		p.count = slices.ContainsFunc(s.Words, func(w hooks.FrameShellWord) bool {
			return s.Prog() == "rg" && rgCount.MatchString(w.Text) || strings.HasSuffix(s.Prog(), "grep") && countRE.MatchString(w.Text)
		})
		p.plain = p.count || isStill(s, p.reads)
		p.still = p.plain || p.out == "/dev/null" || p.out != "" && !strings.HasPrefix(p.out, "/dev/")
		f.at, f.parts = append(f.at, at), append(f.parts, p)
	}
	f.adds = slices.DeleteFunc(f.adds, func(n string) bool { return slices.Contains(fresh, n) })
	f.reads = slices.DeleteFunc(f.reads, func(n string) bool {
		own := n != unread && slices.Contains(f.writes, n)
		f.again = f.again || own
		return own && !slices.Contains(f.adds, n) // what stood there before is printed too
	})
	return f
}

// valuesOf is every value the command line gives each variable, by assignment or in the head of a loop.
func valuesOf(line hooks.FrameShellCmd) map[string][]string {
	vars := hooks.FrameShellVars(line)
	for _, f := range line.Fors {
		for _, w := range f.Words {
			vars[f.Name] = append(vars[f.Name], w.Text)
		}
	}
	return vars
}

// noStep says whether a variable's values are all plain and none is the name of the step's key.
func noStep(values []string) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(v string) bool { return v == stepKey || strings.ContainsAny(v, "$`*?{") })
}

// timesOf is how often the loop around the segment i runs, 0 when the line does not tell.
func timesOf(line hooks.FrameShellCmd, i int) int {
	other := slices.ContainsFunc(line.Segs, func(s hooks.FrameShellSeg) bool { return s.Before == "while" || s.Before == "until" })
	if other || line.Segs[i].Loops != 1 || len(line.Fors) != 1 || !noStep(valuesOf(line)[line.Fors[0].Name]) {
		return 0
	}
	return len(line.Fors[0].Words)
}
