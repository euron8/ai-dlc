package extract

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/hooks"
)

// part is one segment of a command line as a source of printed lines.
type part struct {
	seg   hooks.FrameShellSeg
	reads []string // the files whose lines it can print
	still bool     // beside those it can print no line of an earlier run
	plain bool     // it prints none even where what it prints is seen
	out   string   // the file its output goes to, "" when it is seen or goes into a pipe
	tees  []string // the files that tee writes beside it
	count bool     // it says of the files only how many, which or whether
	shows []string // the same names as reads, with the line's own variables filled in; only showsOwn uses it
	into  string   // the same name as out, likewise
}

var (
	// silent is programs that print no line of a file or of another run.
	silent = map[string]bool{"cd": true, "pushd": true, "popd": true, "mkdir": true, "rm": true, "cp": true, "mv": true, "touch": true, "chmod": true,
		"kill": true, "wait": true, "tee": true, "ls": true, "true": true, "false": true, ":": true, "sleep": true, "set": true, "export": true,
		"test": true, "[": true, "[[": true, "exit": true, "break": true, "continue": true, "date": true, "pwd": true, "basename": true, "dirname": true,
		"stat": true, "wc": true, "mktemp": true, "echo": true, "printf": true}
	gitSilent = map[string]bool{"status": true, "add": true, "commit": true, "push": true, "fetch": true, "branch": true, "rev-parse": true,
		"checkout": true, "switch": true, "ls-files": true, "remote": true, "config": true}
	// whole is the printers that leave a program's last lines in.
	whole   = map[string]bool{"cat": true, "tail": true, "less": true, "nl": true, "tac": true, "tee": true}
	countRE = regexp.MustCompile(`^(?:-[A-Za-z]*[cqlL][A-Za-z]*|--count|--quiet|--files-with-matches)$`)
	rgCount = regexp.MustCompile(`^(?:-[clq]|--count|--quiet|--files-with-matches)$`)
	// fewRE is a tail of three lines at most, or of bytes.
	fewRE   = regexp.MustCompile(` (?:-n ?|-|--lines=)[1-3](?: |$)`)
	bytesRE = regexp.MustCompile(` (?:-[0-9]*c|--bytes)`)
	// exitRE is an echo of an exit, alone or behind one name.
	exitRE = regexp.MustCompile(`^echo (?:[A-Za-z_]+[=:]?)?(?:\$\?|\$\{PIPESTATUS\[[0-9]+\]\})$`)
	bodyRE = regexp.MustCompile(`^(?:-p|-u|--patch|--(?:format|pretty)=.*(?:%[bB]|full|medium|email|raw).*)$`)
	// notStartedRE is how a shell says that it could not start a program.
	notStartedRE = regexp.MustCompile(`[Nn]o such file or directory|[Cc]ommand not found|[Pp]ermission denied|not executable`)
)

// isStill says whether a segment can print no line that an earlier run printed, but for those of the files that it names.
// What is not known to print none can.
func isStill(s hooks.FrameShellSeg, reads []string) bool {
	has := func(match func(string) bool) bool {
		return len(s.Words) > 1 && slices.ContainsFunc(s.Words[1:], func(w hooks.FrameShellWord) bool { return match(w.Text) })
	}
	p := s.Prog()
	switch {
	case p == "": // an assignment, a shell that is fed, or `$(< file)`
		return !inShell(s) && !slices.ContainsFunc(s.Redirs, func(r hooks.FrameShellRedir) bool { return r.Op == "<" })
	case judged(s) || ofEngine(s) || silent[p]:
		return true
	case p == "git":
		sub, _, args, _ := hooks.FrameShellGit(s)
		named := func(names ...string) bool {
			return slices.ContainsFunc(args, func(w hooks.FrameShellWord) bool { return slices.Contains(names, w.Text) })
		}
		body := slices.ContainsFunc(args, func(w hooks.FrameShellWord) bool { return bodyRE.MatchString(w.Text) })
		format := slices.ContainsFunc(args, func(w hooks.FrameShellWord) bool { return strings.HasPrefix(w.Text, "--format=") })
		return gitSilent[sub] || sub == "log" && !body && (format || named("--oneline")) || sub == "diff" && named("--stat", "--name-only", "--name-status", "--quiet", "--shortstat")
	case p == "find":
		return !has(func(w string) bool { return strings.HasPrefix(w, "-exec") || strings.HasPrefix(w, "-ok") })
	case printers[p]:
		return len(reads) > 0 || s.Before == "|" || p == "sed" && has(func(w string) bool { return strings.HasPrefix(w, "-i") })
	}
	return false
}

// ofEngine says whether a segment runs a program that came with the engine.
func ofEngine(s hooks.FrameShellSeg) bool {
	return len(s.Words) > 0 && strings.Contains(s.Words[0].Text, "scripts/ai-dlc/")
}

// foreign says whether a part other than i can print the line of an earlier run. own says of a file that its lines are the
// run's. A program that is not known and stands in the pipe behind i shapes what i printed.
func foreign(parts []part, i int, own func(file string) bool) bool {
	end := i
	for end >= 0 && end+1 < len(parts) && strings.HasPrefix(parts[end].seg.After, "|") && parts[end].seg.After != "||" {
		end++
	}
	for j, p := range parts {
		behind := j > i && j <= end && p.seg.Prog() != "xargs"
		if j != i && (!p.still && !behind || !p.count && slices.ContainsFunc(p.reads, func(n string) bool { return !own(n) })) {
			return true
		}
	}
	return false
}

// isWhole says whether a program behind a run lets through the lines that say why the run failed. A snapshot update and a
// gate's run say so in their last line, the others in one that can stand higher.
func isWhole(s hooks.FrameShellSeg, says *regexp.Regexp) bool {
	if s.Prog() != "tail" {
		return whole[s.Prog()]
	}
	last := says == saysWritten || says == saysArms || says == saysClose
	return !bytesRE.MatchString(s.Raw) && (last || !fewRE.MatchString(s.Raw))
}

// sentTo is where a segment's output and its errors go, "" for what is seen, and whether both stand in one text in order.
func sentTo(s hooks.FrameShellSeg) (out, errs string, merged bool) {
	for _, r := range s.Redirs {
		switch to := r.Target.Text; {
		case r.Op == "&>" || r.Op == "&>>" || r.Op == ">&" && r.Fd == "" && strings.Trim(to, "0123456789-") != "":
			out, errs = to, to
		case r.Op == ">&" && r.Fd == "2" && to == "1":
			errs, merged = out, true
		case r.Fd == "2" && strings.HasPrefix(r.Op, ">"):
			errs = to
		case (r.Fd == "" || r.Fd == "1") && strings.HasPrefix(r.Op, ">") && r.Op != ">&":
			out = to
		}
	}
	return out, errs, merged || s.After == "|&"
}

// shown says whether all that the run i says is seen, its refusals too, and which files hold all that it prints, with its
// errors or while those are seen. What the line does not show to be so is not. inside: its output is taken into a word.
func shown(parts []part, i int, says *regexp.Regexp, inside bool) (seen bool, files []string) {
	s := parts[i].seg
	for j, p := range parts[i:] { // a pipe or a redirection behind a group is the run's too
		if inside || (p.seg.After == "|" || p.seg.After == "|&" || j > 0 && (p.seg.Before == "|" || len(p.seg.Redirs) > 0)) && isGroup(parts, i) {
			return false, nil
		}
	}
	out, errs, _ := sentTo(s)
	if errs != "" && errs != out {
		return false, nil
	}
	j := i
	for ; parts[j].out == "" && j+1 < len(parts) && (parts[j].seg.After == "|" || parts[j].seg.After == "|&"); j++ {
		if !isWhole(parts[j+1].seg, says) {
			return false, files
		}
		files = append(files, parts[j+1].tees...)
	}
	if parts[j].out == "" {
		return true, files
	}
	return false, append(files, parts[j].out)
}

// printsAll says whether every line that the run i prints is seen. Where its errors go does not count.
func printsAll(parts []part, i int, inside bool) bool {
	parts = slices.Clone(parts)
	parts[i].seg.Redirs = slices.DeleteFunc(slices.Clone(parts[i].seg.Redirs), func(r hooks.FrameShellRedir) bool { return r.Fd == "2" })
	for j := i; j+1 < len(parts) && strings.HasPrefix(parts[j].seg.After, "|") && parts[j].seg.After != "||"; j++ {
		if parts[j+1].seg.Prog() == "tail" {
			return false
		}
	}
	seen, _ := shown(parts, i, nil, inside)
	return seen
}

// isGroup says whether the run i stands in a shell of its own, a loop, a branch or a group.
func isGroup(parts []part, i int) bool {
	s := parts[i].seg
	return s.Depth > 0 || s.Loops > 0 || s.Branches > 0 || s.InC || slices.ContainsFunc(parts[:i+1], func(p part) bool { return p.seg.Before == "{" })
}

// own is the test whether a file holds what the run i printed and nothing that another run can have printed.
func (f files) own(i int) func(file string) bool {
	end := i
	for end+1 < len(f.parts) && (f.parts[end].seg.After == "|" || f.parts[end].seg.After == "|&") {
		end++
	}
	return func(n string) bool {
		mine := false
		for j, p := range f.parts {
			if n != p.out && !slices.Contains(p.tees, n) {
				continue
			}
			if j >= i && j <= end {
				mine = true
			} else if !p.plain {
				return false
			}
		}
		return mine
	}
}

// holdsExit says whether the last program of the line writes an exit, alone or behind a name, into a file that the line
// begins anew: nothing else is in it, and no line of any run.
func (f files) holdsExit(file string) bool {
	written := false
	for i, p := range f.parts {
		if _, errs, _ := sentTo(p.seg); errs != "" && errs != "/dev/null" && path.Base(errs) == path.Base(file) {
			return false
		}
		if file != p.out && !slices.Contains(p.tees, file) {
			continue
		}
		var words []string
		for _, w := range p.seg.Words {
			words = append(words, w.Text)
		}
		if i != len(f.parts)-1 || isGroup(f.parts, i) || !exitRE.MatchString(strings.Join(words, " ")) { // of a group, others print into it too
			return false
		}
		written = true
	}
	return written
}

// shownWhole says whether the line itself shows one of the files whole.
func shownWhole(parts []part, own func(file string) bool, files []string, says *regexp.Regexp) bool {
	for i, p := range parts {
		if slices.ContainsFunc(p.reads, func(n string) bool { return own(n) && slices.Contains(files, n) }) && isWhole(p.seg, says) {
			if seen, _ := shown(parts, i, says, p.seg.Depth > 0); seen {
				return true
			}
		}
	}
	return false
}

// near says whether a place is the one where a session began, stands above it or below it; so does one that is not known.
func near(dir, home string) bool {
	return !path.IsAbs(dir) || home == "" || dir == home || strings.HasPrefix(home+"/", strings.TrimSuffix(dir, "/")+"/") || strings.HasPrefix(dir, home+"/")
}

// variableRE is a variable's plain use.
var variableRE = regexp.MustCompile(`\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)

// filled is a text with the line's own variables put in, where each has one value.
func filled(text string, vars map[string][]string) string {
	for range 4 { // a value that names itself ends too
		text = variableRE.ReplaceAllStringFunc(text, func(use string) string {
			if v := vars[strings.Trim(use, "${}")]; len(v) == 1 {
				return v[0]
			}
			return use
		})
	}
	return text
}

// placed is a segment with its paths filled in, for telling which project it is about.
func placed(s hooks.FrameShellSeg, vars map[string][]string) hooks.FrameShellSeg {
	s.Words = slices.Clone(s.Words)
	for i, w := range s.Words {
		if w.Expands && (i > 0 || strings.Contains(w.Text, "/")) { // named splits a whole program
			s.Words[i].Text = filled(w.Text, vars)
		}
	}
	return s
}

// rootOf is the project that an engine's program stands in, "" when its path does not tell.
func rootOf(program string) string {
	if root, _, ok := strings.Cut(program, "/scripts/ai-dlc/"); ok {
		return root
	}
	return ""
}

// word is the text of the word i, "" when there is none.
func word(s hooks.FrameShellSeg, i int) string {
	if i >= len(s.Words) {
		return ""
	}
	return s.Words[i].Text
}
