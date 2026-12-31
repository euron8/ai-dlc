package derive

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The walk of one pipeline segment's words, as bash built them. A command is on the allowlist; each of its
// option words is read against the table (tables_options.go); anything the table does not carry is refused,
// never guessed at.

// The kinds of a segment's refusal.
const (
	kindBad       = "BAD"       // the command is not on the allowlist
	kindBadGit    = "BADGIT"    // not a read-only git subcommand, or a -C the walk will not skip
	kindBadGitDir = "BADGITDIR" // an absolute -C directory outside this repository
	kindBadOpt    = "BADOPT"    // an option, a program or a script that writes or runs
	kindUnlisted  = "UNLISTED"  // an option the table does not carry
	kindParse     = "PARSE"     // bash could not split the segment into words
)

// A wordNote is what the walk read one word as.
type wordNote struct {
	Class string // operand, opt, val, end, num, never, unlisted
	Token string // the option token, "" for an operand
	Word  string // the word itself; for a val, the value
}

// A segWalk is the walk's reading of one segment.
type segWalk struct {
	Seg   string
	Argv  []string
	Kind  string // the FIRST refusal's kind, "" when admitted
	Why   string
	Cmd   string
	Sub   string
	Opts  []string // the admitted option tokens, in order
	Vals  []string // each taken value as token+value
	Nops  int      // how many operands
	Notes []wordNote
}

var (
	gitDirAbs = regexp.MustCompile(`^/[A-Za-z0-9_./-]*$`)
	gitDirRel = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`)
)

func hasSpace(s string) bool { return strings.ContainsAny(s, " \t\n\v\f\r") }

// join is `cmd`, `cmd sub`, then the rest: the command as a refusal names it.
func cmdName(first, sub string) string {
	if sub != "" {
		return first + " " + sub
	}
	return first
}

// walkSegment walks one segment's words. With all false it stops at the first refusal, as a verdict needs;
// with all true it classifies every word whatever an earlier one decided. sameRepo answers whether a
// `git -C <dir>` directory is this repository's own (the root, or a linked worktree of it).
func walkSegment(seg string, argv []string, all bool, sameRepo func(dir string) bool) segWalk {
	r := segWalk{Seg: seg, Argv: argv}
	n := len(argv)
	if n == 0 {
		return r
	}
	first := argv[0]
	if first == "" || hasSpace(first) || !inList(allowedCmds, first) {
		r.Kind, r.Why = kindBad, first
		return r
	}
	arg := func(k int) string {
		if k < n {
			return argv[k]
		}
		return ""
	}
	sub := ""
	i := 1
	if first == "git" {
		// Exactly one leading `-C <dir>` is skipped, and only to a directory of this same repository. A
		// second -C resolves against the first, so it is refused. `-C=dir`, a bare -C, -c, --git-dir and
		// --work-tree are never skipped: they land in the subcommand slot and fail the list there.
		sub, i = arg(1), 2
		if sub == "-C" {
			gdir := arg(2)
			sub, i = arg(3), 4
			if sub == "-C" {
				r.Kind, r.Why = kindBadGit, "-C "+gdir+" -C"
				return r
			}
			abs := strings.HasPrefix(gdir, "/")
			if (abs && !gitDirAbs.MatchString(gdir)) || (!abs && !gitDirRel.MatchString(gdir)) {
				r.Kind, r.Why = kindBadGit, "-C "+gdir
				return r
			}
			if !sameRepo(gdir) {
				r.Kind, r.Why = kindBadGit, "-C "+gdir
				if abs {
					r.Kind = kindBadGitDir
				}
				return r
			}
		}
		if sub == "" || hasSpace(sub) || !inList(allowedGitSub, sub) {
			r.Kind, r.Why = kindBadGit, sub
			return r
		}
	}
	// refuse records the first refusal; it answers whether the walk stops.
	refuse := func(kind, why string) bool {
		if r.Kind == "" {
			r.Kind, r.Why = kind, why
		}
		return !all
	}
	note := func(class, token, word string) { r.Notes = append(r.Notes, wordNote{class, token, word}) }
	var scripts []string
	take := func(token, value string) {
		note("val", token, value)
		r.Vals = append(r.Vals, token+value)
		if first == "sed" && token == "-e" {
			scripts = append(scripts, value)
		}
	}
	// check reads one option token against the table: its arity ("" when refused), and whether to stop.
	check := func(token, word string) (string, bool) {
		if tables().optNever(first, sub, token) != "" {
			note("never", token, word)
			return "", refuse(kindBadOpt, cmdName(first, sub)+" "+token)
		}
		ar := tables().optArity(first, sub, token)
		if ar == "" {
			note("unlisted", token, word)
			return "", refuse(kindUnlisted, cmdName(first, sub)+" "+token)
		}
		note("opt", token, word)
		r.Opts = append(r.Opts, token)
		return ar, false
	}
	wordMode := first == "find" || first == "test"
	endsOpts := tables().optEnds(first, sub)
	pend, endop := "", false
	prog, progSet, progAt := "", false, -1
	sedOp, sedOpSet := "", false
	for i < n {
		w := argv[i]
		i++
		if pend != "" {
			take(pend, w)
			pend = ""
			continue
		}
		dash := len(w) >= 2 && w[0] == '-'
		// sed and uniq stop reading options at their first operand, so a dash word after it is an operand
		// to the tool and an option to this walk. The two readings disagree on what runs: refused.
		if r.Nops > 0 && !endop && (first == "sed" || first == "uniq") && dash {
			note("unlisted", w, w)
			if refuse(kindUnlisted, first+" "+w+" after its first operand (sed and uniq stop reading options at their first operand, so the tool reads this word as an operand)") {
				return r
			}
			continue
		}
		if w == "--" && !endop {
			endop = true
			note("end", "--", w)
			continue
		}
		// A dash word after -- is an operand only on an end-of-options command.
		if !dash || (endop && endsOpts) {
			r.Nops++
			note("operand", "", w)
			if first == "awk" && !progSet {
				prog, progSet, progAt = w, true, i-1
			} else if first == "sed" && !sedOpSet {
				sedOp, sedOpSet = w, true
			}
			if first == "uniq" && r.Nops > 1 {
				if refuse(kindBadOpt, "uniq "+w+", a second operand, which uniq WRITES as its output file") {
					return r
				}
			}
			continue
		}
		if endop {
			note("unlisted", w, w)
			if refuse(kindUnlisted, cmdName(first, sub)+" -- "+w+" (a dash word after a standalone --)") {
				return r
			}
			continue
		}
		if wordMode || strings.HasPrefix(w, "--") {
			nm, val, hasVal := w, "", false
			if !wordMode {
				if k := strings.IndexByte(w, '='); k >= 0 {
					nm, val, hasVal = w[:k], w[k+1:], true
				}
			}
			ar, stop := check(nm, w)
			if stop {
				return r
			}
			switch ar {
			case "required":
				if hasVal {
					take(nm, val)
				} else {
					pend = nm
				}
			case "optional":
				if hasVal {
					take(nm, val)
				}
			case "none", "num":
				if hasVal {
					if refuse(kindUnlisted, cmdName(first, sub)+" "+w+" (it takes no value)") {
						return r
					}
				}
			}
			continue
		}
		// -<digits> is one number option where the command has a -NUM row.
		if strings.Trim(w[1:], "0123456789") == "" && tables().optArity(first, sub, "-NUM") == "num" {
			note("num", "-NUM", w)
			continue
		}
		// A cluster of short options, letter by letter; a letter that takes a value takes the rest.
		for j := 1; j < len(w); {
			_, size := utf8.DecodeRuneInString(w[j:])
			ch := w[j : j+size]
			ar, stop := check("-"+ch, w)
			if stop {
				return r
			}
			rest := w[j+size:]
			if ar == "required" {
				if rest != "" {
					take("-"+ch, rest)
				} else {
					pend = "-" + ch
				}
				break
			}
			if ar == "optional" {
				if rest != "" {
					take("-"+ch, rest)
				}
				break
			}
			j += size
		}
	}
	if pend != "" {
		if refuse(kindUnlisted, cmdName(first, sub)+" "+pend+" (it takes a value and none follows)") {
			return r
		}
	}
	if first == "awk" {
		if progSet {
			if why := awkProgramRefusal(prog); why != "" {
				if refuse(kindBadOpt, why) {
					return r
				}
			}
		}
		// A > writes a file only after print or printf, so in the program word it is refused when it
		// follows the first `print`; in any other word of the segment it is refused. A bar anywhere in an
		// awk segment is refused, in its text and in every word bash built from it (the words bash
		// built can differ from the typed text): a pipe cannot be told from an alternation without awk's own
		// grammar.
		for j := 1; j < n; j++ {
			w := argv[j]
			if j == progAt {
				k := strings.Index(w, "print")
				if k < 0 || !strings.Contains(w[k+len("print"):], ">") {
					continue
				}
			}
			if strings.Contains(w, ">") {
				if refuse(kindBadOpt, "awk program containing a >") {
					return r
				}
				break
			}
		}
		bar := strings.Contains(seg, "|")
		for _, w := range argv[1:] {
			bar = bar || strings.Contains(w, "|")
		}
		if bar {
			if refuse(kindBadOpt, "awk program containing a pipe") {
				return r
			}
		}
	}
	if first == "sed" {
		// The scripts come from the walk: every -e value, or with none the first operand.
		if len(scripts) == 0 && sedOpSet {
			scripts = []string{sedOp}
		}
		if why := sedScriptsRefusal(scripts); why != "" {
			if refuse(kindBadOpt, "sed -- "+why) {
				return r
			}
		}
	}
	r.Cmd, r.Sub = first, sub
	return r
}

// segRefusal is the sentence for a segment's refusal.
func segRefusal(kind, why string) string {
	why = base.ShownName(why) // a word of the command, which can name a file
	switch kind {
	case kindBad:
		return "'" + why + "' is not on the read-only allowlist (" + strings.Join(allowedCmds, " ") + ")"
	case kindBadGit:
		return "'git " + why + "' is not a read-only git subcommand (" + strings.Join(allowedGitSub, " ") + ")"
	case kindBadGitDir:
		return "'git " + why + "' names a directory that is not a worktree of this repository -- an absolute -C directory is admitted only where git reports the root's own common dir (a linked worktree of it, or the root itself), never a foreign or bare repository"
	case kindBadOpt:
		return "'" + why + "' writes a file or runs a command -- the allowlist admits read-only PROGRAMS, not every option they carry, and this block is re-run automatically at write time"
	case kindUnlisted:
		return "'" + why + "' is not an option this checker admits -- each allowed command carries an exact list of the options it may use, read from both man pages, and a form not on that list is refused rather than guessed at"
	}
	return "bash could not split it into words (`set -- <segment>` failed), so what it would run is unknown"
}
