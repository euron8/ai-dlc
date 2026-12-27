package update

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A `verify: sh` receipt is a command the project wrote. These functions read its text, to say what its exit
// may be taken for; none of them runs it.

// ledgerShPlan is what the text of a receipt says before it runs.
type ledgerShPlan struct {
	DistAsPath bool               // reads the clone's checkout, which stands at no known release
	Tree       bool               // reads the unpacked release
	Upstream   bool               // names the release at all; without it no pull can move the answer
	Control    ledgerControlClass // whether running it against base says anything
	Scripts    []string           // the distribution's scripts it names, from the distribution's root
	Either     []string           // scripts that may be the project's own: they count where the distribution ever had them
	Unsaid     []string           // scripts whose name holds a variable
	Project    []string           // the paths of the project it names, from the project's root
	Subjects   []string           // every path it names, for asking whether upstream ships one of them
}

// ledgerControlClass says whether a receipt can be run again with theirs bound to base.
type ledgerControlClass int

const (
	ledgerControlRuns    ledgerControlClass = iota
	ledgerControlTree                       // reads the unpacked release, which has no twin at base
	ledgerControlBase                       // names base itself
	ledgerControlNeither                    // names no release
)

var (
	// ledgerDistGit are the forms in which a receipt hands the clone to git.
	ledgerDistGit = strings.NewReplacer(
		`cd "${DIST}" && git `, "", `cd "${DIST}"; git `, "", `cd "$DIST" && git `, "", `cd "$DIST"; git `, "",
		`git -C "${DIST}"`, "", `git -C ${DIST}`, "", `git -C "$DIST"`, "", `git -C $DIST`, "")
	ledgerRevPath = regexp.MustCompile(`(^|[^A-Za-z0-9_./$-])(?:\$[A-Za-z_][A-Za-z0-9_]*|\$\{[A-Za-z_][A-Za-z0-9_]*\}|[0-9a-fA-F]{7,40}|HEAD)(?:[~^][0-9]*)*"?:([A-Za-z0-9_./$-]*)`)
	ledgerInTree  = regexp.MustCompile(`\$(?:THEIRS_TREE|\{THEIRS_TREE\})"?/([A-Za-z0-9_./-]+)`)
	ledgerBraced  = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)[^{}]*\}`)
)

func ledgerShRead(text string) ledgerShPlan {
	// What withholds a close asks both texts: the second shows a cut or guarded variable, and hides one that
	// stands in another's default.
	named := ledgerBraced.ReplaceAllString(text, "$$$1")
	either := func(name string) bool { return ledgerNamesVar(text, name) || ledgerNamesVar(named, name) }
	bare := strings.NewReplacer(`"`, "", `'`, "").Replace(named)
	p := ledgerShPlan{
		DistAsPath: ledgerNamesVar(ledgerDistGit.Replace(text), "DIST") || ledgerNamesVar(ledgerDistGit.Replace(named), "DIST"),
		Tree:       strings.Contains(text, "THEIRS_TREE"),
		Upstream:   ledgerNamesVar(text, "THEIRS") || ledgerNamesVar(text, "DIST") || ledgerNamesVar(text, "THEIRS_TREE"),
	}
	switch {
	case either("THEIRS_TREE"):
		p.Control = ledgerControlTree
	case ledgerNamesVar(text, "BASE"):
		p.Control = ledgerControlBase
	case !p.Upstream:
		p.Control = ledgerControlNeither
	}
	for _, m := range ledgerRevPath.FindAllStringSubmatch(text, -1) {
		p.Scripts = ledgerAddScript(p.Scripts, strings.TrimPrefix(m[2], "./"))
	}
	for _, m := range ledgerInTree.FindAllStringSubmatch(text, -1) {
		p.Scripts = ledgerAddScript(p.Scripts, m[1])
	}
	for _, tok := range ledgerPathTokens(text) {
		tok = strings.TrimPrefix(strings.TrimPrefix(tok, "$CONSUMER/"), "./")
		if strings.HasPrefix(tok, "core/") {
			p.Either = ledgerAddScript(p.Either, tok)
		}
		if !strings.Contains(tok, "$") && !strings.HasPrefix(tok, "/") && strings.Contains(tok, "/") {
			p.Subjects = ledgerAdd(p.Subjects, tok)
		}
	}
	if either("THEIRS") || either("DIST") {
		script := slices.ContainsFunc(ledgerPathTokens(bare), ledgerScriptName)
		for _, tok := range ledgerPathTokens(bare) {
			switch tail := ledgerScriptTail(tok); {
			case tail == "":
			case strings.Contains(tail, "$"):
				if script { // "$f" alone may be any file; it is a script only where the command names one
					p.Unsaid = ledgerAdd(p.Unsaid, tail)
				}
			case strings.HasPrefix(tail, "core/"):
				p.Scripts = ledgerAddScript(p.Scripts, tail)
			default:
				p.Either = ledgerAddScript(p.Either, tail)
			}
		}
	}
	for _, from := range []string{text, bare} {
		for _, tok := range ledgerPathTokens(ledgerRevPath.ReplaceAllString(from, "$1")) {
			tok = strings.TrimPrefix(strings.TrimPrefix(tok, "$CONSUMER/"), "./")
			if !strings.Contains(tok, "$") && ledgerProjectPath(tok) {
				p.Project = ledgerAdd(p.Project, tok)
			}
		}
	}
	return p
}

// ledgerNamesVar says whether a text reads a shell variable, by its name or by one that starts with it.
func ledgerNamesVar(text, name string) bool {
	return strings.Contains(text, "$"+name) || strings.Contains(text, "${"+name+"}")
}

// ledgerScriptTail is a path from core/ or scripts/ on, when it starts there, or there after one variable, and
// names a script or may: a script's ending, or a variable in the last part. It is empty for every other path; a
// core/ further down, or below $CONSUMER, is the project's own.
func ledgerScriptTail(tok string) string {
	tok = strings.TrimPrefix(tok, "./")
	if first, rest, ok := strings.Cut(tok, "/"); ok && strings.HasPrefix(first, "$") && first != "$CONSUMER" {
		tok = rest
	}
	top, _, ok := strings.Cut(tok, "/")
	last := tok[strings.LastIndexByte(tok, '/')+1:]
	if ok && (top == "core" || top == "scripts") && (ledgerScriptName(last) || strings.Contains(last, "$")) {
		return tok
	}
	return ""
}

func ledgerScriptName(p string) bool {
	return strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".py")
}

// ledgerPathTokens cuts a command at every byte a path cannot hold.
func ledgerPathTokens(text string) []string {
	var out []string
	for i := 0; i < len(text); {
		if !record.LedgerPathByte(text[i]) {
			i++
			continue
		}
		at := i
		for i < len(text) && record.LedgerPathByte(text[i]) {
			i++
		}
		out = append(out, text[at:i])
	}
	return out
}

// ledgerProjectPath says whether a token starts in one of the directories a project keeps its own files in.
func ledgerProjectPath(tok string) bool {
	for _, top := range []string{"docs/", "_bmad" + "-output/", "scripts/", ".claude/"} {
		if strings.HasPrefix(tok, top) {
			return true
		}
	}
	return strings.HasPrefix(tok, ".git/") && len(tok) > len(".git/")
}

func ledgerAddScript(list []string, p string) []string {
	if strings.Contains(p, "$") || !ledgerScriptName(p) {
		return list
	}
	return ledgerAdd(list, p)
}

func ledgerAdd(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// ledgerShVerdict is what a receipt's exit is taken for.
type ledgerShVerdict int

const (
	ledgerShLive        ledgerShVerdict = iota
	ledgerShClosed                      // the release absorbed it
	ledgerShClosedOlder                 // no longer reproduces, and did not at base either
	ledgerShNotRun                      // a missing command, a signal, or git's own failure
	ledgerShMoved                       // a file of the project it names is not there
)

// ledgerJudgeSh judges a receipt that ran to its end at theirs. missing are the project's files it names that
// are not there. atBase is its exit with theirs bound to base; ran is false when that was not asked.
func ledgerJudgeSh(exit int, missing []string, atBase int, ran bool) ledgerShVerdict {
	switch {
	case exit == 0:
		return ledgerShLive
	case !ledgerShAnswers(exit):
		return ledgerShNotRun
	case len(missing) > 0:
		return ledgerShMoved
	case ran && atBase != 0 && ledgerShAnswers(atBase):
		return ledgerShClosedOlder
	}
	return ledgerShClosed
}

// ledgerShAnswers says whether an exit is the receipt's own answer. 126 and 127 are a command that is not
// there, 128 is git's failure, and a higher one is a signal.
func ledgerShAnswers(exit int) bool { return exit >= 0 && exit < 126 }

// ledgerShipped returns, for the subjects of a receipt that names no release, the files of the distribution
// that install puts there. files are the distribution's paths at theirs. A path that install does not place
// is returned in unplaced, never dropped.
func ledgerShipped(subjects, files []string) (shipped map[string]string, unplaced []string) {
	placed := map[string]string{}
	for _, f := range files {
		if !strings.HasPrefix(f, "core/") {
			continue
		}
		if to, ok := base.MapToInstalled(f); ok {
			placed[to] = f
		} else {
			unplaced = append(unplaced, f)
		}
	}
	shipped = map[string]string{}
	for _, s := range subjects {
		if f, ok := placed[s]; ok {
			shipped[s] = f
		}
	}
	return shipped, unplaced
}
