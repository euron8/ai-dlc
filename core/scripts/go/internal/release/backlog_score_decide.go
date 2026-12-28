package release

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the runs of an open entry's shell receipt say about the receipt itself: whether a comment alone could
// turn it green, whether it can be scored, whether it answers the same twice, and whether it measured
// anything. Everything here takes text and returns data.

// The classes of an open shell receipt.
const (
	backlogScoreProse      = "PROSE-CLOSABLE"    // a comment holding its own search words turns it green
	backlogScoreBound      = "BOUND"             // the same comment leaves it red
	backlogScoreFormat     = "FORMAT-SENSITIVE"  // any added line turns it green: the file's format broke
	backlogScorePassing    = "ALREADY-PASSING"   // it exits 0 as the tree stands
	backlogScoreScript     = "DRIVER"            // it only runs tracked scripts
	backlogScoreUnscorable = "UNSCORABLE"        // it holds no search word or names no file to put one in
	backlogScoreUnseeded   = "UNSEEDED"          // a file it names could not be added to
	backlogScoreUnseedable = "UNSEEDABLE"        // it names a file no fresh checkout holds, or one outside it
	backlogScoreOutside    = "OUT-OF-POPULATION" // its exit is neither 0 nor 1, or it measured nothing
	backlogScoreUnstable   = "UNSTABLE"          // two runs at one commit gave two exits
)

// backlogScoreRow is the reading of one open shell receipt.
type backlogScoreRow struct {
	Class  string
	Label  string
	Line   int // the entry's heading, counted from 1
	Detail string
	Cannot string // with OUT-OF-POPULATION: why the receipt measured nothing; "" when it measured
}

// backlogScoreWord is one word of a one-liner. kind says how it was written: 's' all in single quotes, 'd' all
// in double quotes, 'b' bare, 'm' a mixture.
type backlogScoreWord struct {
	text string
	kind byte
}

// backlogScoreWords cuts a one-liner into its words. The inside of a `$( )` is read as code, quoted or not.
func backlogScoreWords(line string) []backlogScoreWord {
	var (
		out   []backlogScoreWord
		tok   []byte
		kind  byte
		inDq  bool
		saved []bool // the quote state outside each open $( )
	)
	add := func(k byte) {
		if kind == 0 {
			kind = k
		} else if kind != k {
			kind = 'm'
		}
	}
	here := func() byte {
		if inDq {
			return 'd'
		}
		return 'b'
	}
	flush := func() {
		if len(tok) > 0 || kind != 0 {
			out = append(out, backlogScoreWord{string(tok), kind})
		}
		tok, kind = nil, 0
	}
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == '\\':
			if i+1 < len(line) {
				tok = append(tok, line[i+1])
			}
			add(here())
			i += 2
		case c == '\'' && !inDq:
			j := strings.IndexByte(line[i+1:], '\'')
			if j < 0 {
				add('m')
				i = len(line)
				continue
			}
			tok = append(tok, line[i+1:i+1+j]...)
			add('s')
			i += j + 2
		case c == '"':
			inDq = !inDq
			i++
		case c == '$' && i+1 < len(line) && line[i+1] == '(':
			flush()
			saved = append(saved, inDq)
			inDq = false
			i += 2
		case c == ')' && !inDq && len(saved) > 0:
			flush()
			inDq = saved[len(saved)-1]
			saved = saved[:len(saved)-1]
			i++
		case !inDq && strings.IndexByte(" \t;|&(){}", c) >= 0:
			flush()
			i++
		default:
			tok = append(tok, c)
			add(here())
			i++
		}
	}
	flush()
	return out
}

// backlogScoreIsFlag says whether a word is a dash, letters, and then last: a cluster of short options that
// ends with that one.
func backlogScoreIsFlag(w string, last byte) bool {
	if len(w) < 2 || w[0] != '-' || w[len(w)-1] != last {
		return false
	}
	for i := 1; i < len(w); i++ {
		if !(w[i] >= 'a' && w[i] <= 'z' || w[i] >= 'A' && w[i] <= 'Z') {
			return false
		}
	}
	return true
}

// backlogScoreTokens returns the words a one-liner searches for, each once, in order: the pattern of every
// grep, when it is written wholly in one kind of quotes and the shell would not rewrite it. One leading '^'
// and one trailing '$' are taken off.
func backlogScoreTokens(line string) []string {
	words := backlogScoreWords(line)
	var out []string
	seen := map[string]bool{}
	take := func(w backlogScoreWord) {
		if w.kind != 's' && (w.kind != 'd' || strings.ContainsAny(w.text, "$`")) {
			return
		}
		s := strings.TrimSuffix(strings.TrimPrefix(w.text, "^"), "$")
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for p, w := range words {
		if w.kind != 'b' {
			continue
		}
		switch {
		case w.text == "grep", w.text == "egrep", w.text == "fgrep",
			strings.HasSuffix(w.text, "/grep"), strings.HasSuffix(w.text, "/egrep"):
		default:
			continue
		}
	args:
		for q := p + 1; q < len(words); q++ {
			a := words[q]
			switch {
			case a.kind != 'b':
				take(a)
				break args
			case a.text == "--":
			case backlogScoreIsFlag(a.text, 'f'): // the patterns are in a file
				break args
			case backlogScoreIsFlag(a.text, 'e'):
				if q+1 < len(words) {
					take(words[q+1])
				}
				break args
			case strings.HasPrefix(a.text, "-"):
			default:
				break args
			}
		}
	}
	return out
}

// backlogScorePaths returns the path-shaped words of a one-liner, sorted, each once: a run of path bytes that
// holds a slash, does not start with one, and holds no '$'.
func backlogScorePaths(line string) []string {
	seen := map[string]bool{}
	var out []string
	for i := 0; i < len(line); {
		j := i
		for j < len(line) && record.LedgerPathByte(line[j]) {
			j++
		}
		if p := line[i:j]; strings.Contains(p, "/") && p[0] != '/' && !strings.Contains(p, "$") && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
		i = j + 1
	}
	sort.Strings(out)
	return out
}

// backlogScoreStructured says whether a file is of a format an added line can break.
func backlogScoreStructured(p string) bool {
	return strings.HasSuffix(p, ".json") || strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")
}

const backlogScoreScriptExt = "." + "sh"

var (
	backlogScoreDriverRe   = regexp.MustCompile(`^bash[ \t]+([A-Za-z0-9_./-]+\` + backlogScoreScriptExt + `)([ \t]+[A-Za-z0-9_.=/,:+-]+)*$`)
	backlogScoreLongFlag   = regexp.MustCompile(`^--[a-z][a-z-]*$`)
	backlogScoreShortFlag  = regexp.MustCompile(`^-[A-Za-z]+$`)
	backlogScoreOperandRe  = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./-]*$`)
	backlogScorePlainArgRe = regexp.MustCompile(`^[A-Za-z0-9_.=/,:+-]+$`)
)

// backlogScoreScripts returns the scripts of a one-liner that does nothing but run scripts of the tree:
// `bash <path> [plain arguments]`, joined by `&&`. nil for any other one-liner.
func backlogScoreScripts(line string) []string {
	var out []string
	for _, seg := range strings.Split(line, "&&") {
		m := backlogScoreDriverRe.FindStringSubmatch(strings.Trim(seg, " \t"))
		if m == nil || m[1][0] == '/' || backlogDotDot(m[1]) {
			return nil
		}
		out = append(out, m[1])
	}
	return out
}

// backlogScoreDriver is the script one `bash` of a one-liner is given; Opt: an option stands before it.
type backlogScoreDriver struct {
	Opt  bool
	Path string
}

// backlogScoreDriverOps returns the script of each `bash [options] <path> [plain arguments]` of a chain joined
// by `&&`, in order, up to the first segment of any other shape.
func backlogScoreDriverOps(line string) []backlogScoreDriver {
	var out []backlogScoreDriver
	for _, seg := range strings.Split(line, "&&") {
		w := strings.FieldsFunc(seg, func(c rune) bool { return c == ' ' || c == '\t' })
		if len(w) < 2 || w[0] != "bash" {
			return out
		}
		opt, i := false, 1
		for i < len(w) && w[i][0] == '-' {
			switch {
			case w[i] == "-o", w[i] == "-O", w[i] == "--rcfile", w[i] == "--init-file":
				i += 2
			case backlogScoreLongFlag.MatchString(w[i]), backlogScoreShortFlag.MatchString(w[i]):
				i++
			default:
				return out
			}
			opt = true
		}
		if i >= len(w) || !backlogScoreOperandRe.MatchString(w[i]) || w[i][0] == '/' {
			return out
		}
		for _, a := range w[i+1:] {
			if !backlogScorePlainArgRe.MatchString(a) {
				return out
			}
		}
		out = append(out, backlogScoreDriver{Opt: opt, Path: w[i]})
	}
	return out
}

// backlogScoreMissing says whether the shell reported that the script it was given is not there: one whole
// line of what was written, the last one with or without its newline.
func backlogScoreMissing(path string, stderr []byte) bool {
	want := "bash: " + path + ": No such file or directory"
	for _, l := range strings.Split(string(stderr), "\n") {
		if l == want {
			return true
		}
	}
	return false
}

// backlogScoreTreePath writes a relative path as git names it: no empty and no "." part. ok is false for a
// path with a ".." part or with nothing left.
func backlogScoreTreePath(p string) (string, bool) {
	var parts []string
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
		case "..":
			return "", false
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/"), len(parts) > 0
}

// backlogScoreNoAnswer names the exits that are no answer to the receipt's question, "" for one that is:
// "exit-9" is the receipt's own word for it, "exit-126" a file that cannot be run, "exit-<n>" from 128 a signal
// or git's refusal, and "own-shell" an exit of 1, 2 or 127 when the receipt's own shell reported that it could
// not run it.
func backlogScoreNoAnswer(exit int, stderr []byte) string {
	switch {
	case exit == 9, exit == 126, exit < 0, exit >= 128:
		return "exit-" + strconv.Itoa(exit)
	case BacklogCantMeasure(exit, stderr, backlogReceiptName) != "":
		return "own-shell"
	}
	return ""
}

// backlogScoreSay puts an answer of backlogScoreReason in words.
func backlogScoreSay(member string, exit int, stderr []byte) string {
	switch member {
	case "":
		return ""
	case "exit-9":
		return "its own word for being unable to measure"
	case "exit-126":
		return "it was to run a file that cannot be run"
	case "own-shell":
		return BacklogCantMeasure(exit, stderr, backlogReceiptName)
	case backlogScoreRemoved:
		return "the script it runs is gone, and the base still has it"
	case backlogScoreNoBase:
		return "the script it runs is not there, and the base cannot be asked about it"
	case backlogScoreNeverBuilt:
		return "the script it runs is in neither the pushed commit nor the base"
	}
	return "a signal, or a refusal by git"
}

// backlogScoreWide says whether any line between entry i's heading and the next entry's opens like a close
// line, in a fence or below a section heading too.
func backlogScoreWide(d backlogDoc, i int) bool {
	end := len(d.Lines)
	if i+1 < len(d.Entries) {
		end = d.Entries[i+1].Start
	}
	for _, l := range d.Lines[d.Entries[i].Start+1 : end] {
		if backlogLandedAny.MatchString(l) {
			return true
		}
	}
	return false
}

// backlogScoreShut says whether an entry is closed, its release out or not.
func backlogScoreShut(e backlogEntry) bool {
	return e.State == backlogClosed || e.State == backlogPending
}

// backlogScoreOpen is the open half of a ledger, sorted by what each entry's receipt asks for.
type backlogScoreOpen struct {
	Live     int // entries that are not closed
	Manual   int
	Anchored int            // has and lacks
	Empty    bool           // the ledger is declared empty
	Shell    []backlogEntry // entries with a shell receipt, an empty one-liner included
	Findings []base.Finding // entries whose close or whose receipt cannot be read
}

// backlogScoreSort sorts a ledger's open entries.
func backlogScoreSort(path string, d backlogDoc, declaredEmpty bool) backlogScoreOpen {
	o := backlogScoreOpen{Empty: declaredEmpty}
	for i, e := range d.Entries {
		if backlogScoreShut(e) {
			continue
		}
		bad := func(text string) {
			o.Findings = append(o.Findings, base.Finding{Rule: "R2", Path: path, Line: e.Start + 1, Text: e.Label + ": " + text})
		}
		if backlogScoreWide(d, i) {
			bad("a line opening `**LANDED (v` stands in a fence, below a section heading, or names no version, so whether the entry is closed cannot be read; reword it or move it")
			continue
		}
		o.Live++
		if e.HasReceipt && !e.ReceiptShadowed && (e.Receipt == "sh" || e.Receipt == "sh ") {
			o.Shell = append(o.Shell, e)
			continue
		}
		switch plan := backlogReceiptRead(e); {
		case plan.Kind == backlogReceiptShell:
			o.Shell = append(o.Shell, e)
		case plan.Kind == backlogReceiptHas, plan.Kind == backlogReceiptLacks:
			o.Anchored++
		case plan.Row.Class == BacklogHandReview:
			o.Manual++
		default:
			bad(plan.Row.Detail)
		}
	}
	return o
}

// backlogScoreJudge holds the rows of the open shell receipts to the ceilings.
func backlogScoreJudge(path string, o backlogScoreOpen, rows []backlogScoreRow, lim backlogLimits) (findings []base.Finding, notes []string) {
	findings = append(findings, o.Findings...)
	n := map[string]int{}
	cannot := 0
	for _, r := range rows {
		n[r.Class]++
		if r.Cannot != "" {
			cannot++
		}
	}
	whole := func(rule, format string, a ...any) {
		findings = append(findings, base.Finding{Rule: rule, Path: path, Text: fmt.Sprintf(format, a...)})
	}
	each := func(rule string, count, max int, in func(backlogScoreRow) bool, what string) {
		if count <= max {
			return
		}
		for _, r := range rows {
			if in(r) {
				findings = append(findings, base.Finding{Rule: rule, Path: path, Line: r.Line,
					Text: fmt.Sprintf("%s: %s (%s); %d such receipt(s) against a ceiling of %d", r.Label, what, r.Detail, count, max)})
			}
		}
	}
	class := func(names ...string) func(backlogScoreRow) bool {
		return func(r backlogScoreRow) bool {
			for _, c := range names {
				if r.Class == c {
					return true
				}
			}
			return false
		}
	}

	min := lim.MinEntries
	if min < 1 {
		min = 1
	}
	scored := n[backlogScoreProse] + n[backlogScoreBound] + n[backlogScoreFormat]
	read := n[backlogScoreScript] + n[backlogScorePassing]
	switch {
	case o.Live < min && !(o.Live == 0 && o.Empty):
		whole("R2", "the ledger holds %d open entr(y|ies), fewer than %d, and is not declared empty: nothing was observed, and that is not a clean ledger; rotate what is closed, or repair the ledger", o.Live, min)
	case len(rows) > 0 && scored == 0 && (read == 0 || read+n[backlogScoreOutside] != len(rows)):
		whole("R2", "none of the %d open shell receipt(s) could be scored, and they are not all accounted for by a script that ran or a receipt that passes: nothing was observed", len(rows))
	}
	each("R2", n[backlogScoreProse], lim.ProseClosable, class(backlogScoreProse),
		"a comment holding the receipt's own search words turns it green, so it cannot tell a fix from words about a fix; make it run its subject, and assert the refused case still refuses")
	each("R3", n[backlogScoreUnscorable]+n[backlogScoreUnseeded], lim.Unscorable, class(backlogScoreUnscorable, backlogScoreUnseeded),
		"the receipt cannot be scored; write its search words out, or make it run its subject")
	each("R3", n[backlogScoreUnseedable], 0, class(backlogScoreUnseedable),
		"the receipt names a file that cannot be put to the test")
	each("R4", n[backlogScoreOutside], lim.OutOfPopulation, class(backlogScoreOutside),
		"the receipt answers about its own preconditions, not about the fix")
	each("R6", n[backlogScoreUnstable], lim.Unstable, class(backlogScoreUnstable),
		"two runs of the receipt at one commit gave two exits; make each guard read what it needs once")
	each("R7", cannot, lim.CannotMeasure, func(r backlogScoreRow) bool { return r.Cannot != "" },
		"the open receipt cannot measure its subject; repair it so that it reaches its question")

	notes = append(notes, fmt.Sprintf("open receipts: %d shell, %d manual, %d has/lacks over %d open entr(y|ies); prose-closable %d/%d, unscorable %d/%d, outside the population %d/%d, unstable %d/%d, cannot measure %d/%d, bound %d, format-sensitive %d, passing %d, scripts %d",
		len(rows), o.Manual, o.Anchored, o.Live,
		n[backlogScoreProse], lim.ProseClosable, n[backlogScoreUnscorable]+n[backlogScoreUnseeded], lim.Unscorable,
		n[backlogScoreOutside], lim.OutOfPopulation, n[backlogScoreUnstable], lim.Unstable, cannot, lim.CannotMeasure,
		n[backlogScoreBound], n[backlogScoreFormat], n[backlogScorePassing], n[backlogScoreScript]))
	if len(rows) == 0 {
		notes = append(notes, "open receipts: no shell receipt is open, so no receipt was run and none was judged")
	}
	for _, r := range rows {
		notes = append(notes, "open receipt "+r.Label+": "+r.Class+" ("+r.Detail+")")
	}
	return findings, notes
}

// backlogScoreMember is one entry this branch closed.
type backlogScoreMember struct {
	Entry backlogEntry
	Path  string // the file it stands in
	Kind  string // how it was closed
}

// backlogScoreEntryText is an entry's lines.
func backlogScoreEntryText(d backlogDoc, e backlogEntry) string {
	return strings.Join(d.Lines[e.Start:e.End], "\n")
}

// backlogScoreAdded returns the entries of head that in counts and base does not: those of a label counted
// more often in head than in base, less the ones whose text base already had under that label.
func backlogScoreAdded(head, was backlogDoc, in func(backlogDoc, int) bool) []int {
	before := map[string]int{}
	text := map[string]bool{}
	for i, e := range was.Entries {
		if in(was, i) {
			before[e.Label]++
			text[e.Label+"\n"+backlogScoreEntryText(was, e)] = true
		}
	}
	now := map[string]int{}
	for i, e := range head.Entries {
		if in(head, i) {
			now[e.Label]++
		}
	}
	var out []int
	for i, e := range head.Entries {
		if in(head, i) && now[e.Label] > before[e.Label] && !text[e.Label+"\n"+backlogScoreEntryText(head, e)] {
			out = append(out, i)
		}
	}
	return out
}

// backlogScoreMembers returns the entries closed between two commits: those the ledger closes at the later one
// and not at the earlier, and those the archive holds at the later one and not at the earlier. An entry in
// both with one receipt is answered for once.
func backlogScoreMembers(ledger, ledgerWas, archive, archiveWas backlogDoc, ledgerPath, archivePath string) []backlogScoreMember {
	take := map[int]bool{}
	for _, i := range backlogScoreAdded(ledger, ledgerWas, backlogScoreWide) {
		take[i] = true
	}
	for _, i := range backlogScoreAdded(ledger, ledgerWas, func(d backlogDoc, i int) bool { return backlogScoreShut(d.Entries[i]) }) {
		take[i] = true
	}
	var out []backlogScoreMember
	seen := map[string]bool{}
	add := func(e backlogEntry, path, kind string) {
		key := fmt.Sprintf("%s\n%t %t\n%s", e.Label, e.HasReceipt, e.ReceiptShadowed, e.Receipt)
		if !seen[key] {
			seen[key] = true
			out = append(out, backlogScoreMember{Entry: e, Path: path, Kind: kind})
		}
	}
	for i, e := range ledger.Entries {
		if take[i] {
			add(e, ledgerPath, "closed in the ledger on this branch")
		}
	}
	for _, i := range backlogScoreAdded(archive, archiveWas, func(backlogDoc, int) bool { return true }) {
		add(archive.Entries[i], archivePath, "moved to the archive on this branch")
	}
	return out
}

// backlogConfigHeld is the part of a repository's settings, as `git config --list --null` prints them, that has to
// hold still while receipts run. Left out are the settings of a single branch (`branch.<name>.<key>`) that is not
// the one checked out: git writes them when any session makes or deletes a branch, and they say how that branch is
// pulled, pushed and merged. No code of this package asks that of a branch. A setting of all branches (`branch.autosetupmerge`) has no name in it and
// is kept.
func backlogConfigHeld(list, checkedOut string) string {
	var held strings.Builder
	for _, setting := range strings.SplitAfter(list, "\x00") {
		key, _, _ := strings.Cut(setting, "\n") // git ends the key with a newline; a name holds none
		if rest, ok := strings.CutPrefix(key, "branch."); ok {
			if dot := strings.LastIndexByte(rest, '.'); dot >= 0 && rest[:dot] != checkedOut {
				continue
			}
		}
		held.WriteString(setting)
	}
	return held.String()
}
