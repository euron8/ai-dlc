package release

import (
	"crypto/md5"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// What the release steps decide from what they read. Nothing here reads or writes.

// leadAbsentBranch is a branch origin never has: a remote that answers for it answers for anything, and
// its silence about another branch says nothing.
const leadAbsentBranch = "lead-release-absent-control"

var (
	leadVersionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	leadDigitsRe  = regexp.MustCompile(`^[0-9]+$`)
	leadHookRe    = regexp.MustCompile(`(^|/)(\.githooks|git-hooks)/pre-push$`)
)

// leadBranchWrong says why a branch name cannot name a release's directory, "" when it can. Whether it is a
// branch name at all is git's to say.
func leadBranchWrong(b string) string {
	switch {
	case b == "":
		return "no branch name is given"
	case b == "main", strings.Contains(b, "/"), b[0] == '.', b[0] == '-', strings.Contains(b, leadVoidMark):
		return "'" + b + "' cannot name a release here"
	}
	return ""
}

const leadVoidMark = ".void-"

// leadExit reads an exit file: its number, or "absent" or "malformed".
func leadExit(f leadFile) string {
	if !f.Has {
		return "absent"
	}
	s := strings.TrimSuffix(string(f.Data), "\n")
	if !leadDigitsRe.MatchString(s) {
		return "malformed"
	}
	return s
}

// leadRemote is what origin holds: main, and one branch ("" when it is not there).
type leadRemote struct{ Main, Branch string }

// leadRemoteRefs reads `git ls-remote origin` for main, the branch and the branch that is never there.
func leadRemoteRefs(out []byte, branch string) (leadRemote, error) {
	var r leadRemote
	for _, l := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if l == "" {
			continue
		}
		sha, ref, ok := strings.Cut(l, "\t")
		if !ok || !claimObjectNameRe.MatchString(sha) {
			return r, fmt.Errorf("origin answered a line that is no ref: %q", backlogFirst(l, 120))
		}
		if ref == "refs/heads/"+leadAbsentBranch {
			return r, fmt.Errorf("origin answers for %s, a branch that is not there, so its answer about %s says nothing", leadAbsentBranch, branch)
		}
		if ref == claimLocalMain {
			r.Main = sha
		}
		if ref == "refs/heads/"+branch {
			r.Branch = sha
		}
	}
	if r.Main == "" {
		return r, fmt.Errorf("origin holds no %s", claimLocalMain)
	}
	return r, nil
}

// leadPull is a pull request of the stamp, by its number; Number "" is none.
type leadPull struct {
	Number string
	Merged bool
}

// leadPulls reads gh's list, `<number> <state> <head sha>` a line, and picks the stamp's: a merged one
// before an open one. others names those of the same branch at another commit.
func leadPulls(out []byte, stamp string) (p leadPull, others []string, err error) {
	for _, l := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if l == "" {
			continue
		}
		f := strings.Split(l, " ")
		if len(f) != 3 || !leadDigitsRe.MatchString(f[0]) || !claimObjectNameRe.MatchString(f[2]) {
			return leadPull{}, nil, fmt.Errorf("gh answered a line that is no pull request: %q", backlogFirst(l, 120))
		}
		if f[2] != stamp {
			others = append(others, fmt.Sprintf("#%s (%s) holds %s, not the stamp", f[0], f[1], f[2]))
			continue
		}
		switch f[1] {
		case "MERGED":
			p = leadPull{f[0], true}
		case "OPEN":
			if !p.Merged {
				p = leadPull{f[0], false}
			}
		}
	}
	return p, others, nil
}

// leadQuote is a word a shell reads back as it is, on one line.
func leadQuote(s string) string {
	if base.ShownName(s) != s {
		return checks.ShellControlWord(s)
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// leadPushHeld is the exit file's number for a push that the push line did not start, because the hook it would have run
// was not the stamp's own. git push does not end with it.
const leadPushHeld = "3"

// leadPushLine is the one line that pushes a stamp from its own worktree and keeps the push's words and its
// exit. The words get a second name, <log>.<UTC time>.<pid of the shell>: the next attempt, a restack and a new
// stamp take the log's own name away and leave that one.
//
// Directly before the push the line asks git which hook the push would run. Only when that file is executable and its
// bytes are the blob hook, the stamp's own hook by its full name, does it push; otherwise it says so in the log, the exit
// file holds leadPushHeld, and the line ends its shell with that number: it is run as a script of its own. A line that
// pushes leaves the variables and the directory of its shell as they were. The push is a statement of its own and stands in
// no compound command, so that whoever reads the line sees it. A hook that changes in the short time between this look and
// the moment the hook has written its gate marker is not seen: from then on a window's opening or close is refused (W3).
func leadPushLine(tree, stamp, hook, branch, log, rc string) string {
	return fmt.Sprintf(`rm -f %[1]s %[2]s; : > %[2]s; ln %[2]s %[2]s."$(date -u +%%Y%%m%%dT%%H%%M%%SZ).$$"; `+
		`[ "$(h=$(git -C %[3]s rev-parse --path-format=absolute --git-path hooks/pre-push 2>> %[2]s) && [ -x "$h" ] && git -C %[3]s hash-object --no-filters -- "$h" 2>> %[2]s)" = %[5]s ] `+
		`|| { printf '%%s\n' %[6]s >> %[2]s; printf '%%s\n' %[7]s > %[1]s; exit %[7]s; }; `+
		`git -C %[3]s push origin %[4]s >> %[2]s 2>&1; printf '%%s\n' "$?" > %[1]s`,
		leadQuote(rc), leadQuote(log), leadQuote(tree), leadQuote(stamp+":refs/heads/"+branch), leadQuote(hook), leadQuote(leadPushHeldWords), leadPushHeld)
}

const leadPushHeldWords = "The push did not start: the hook it would have run is not the hook of the stamp, as an executable file."

// leadStanding is a member of a stamped release as origin's main leaves it.
type leadStanding struct {
	SHA, Parent, Subject string
	Landed               bool // main holds its change already
}

// leadWithoutLanded is what a lead is told of a release of which some members landed on their own: these members, what the
// others need, and the way on. A member that stands on a landed one cannot be stamped as it is, and neither can one above it:
// each is moved by its owner first, in the release's order, and the command holds a place for its new name. subject is the
// release's recorded one, without its version; it is told when it is one of the release's own, not the first member's.
func leadWithoutLanded(branch, version, subject, main string, all []leadStanding, candidates []string) (detail []string, fix string) {
	landed, moves := map[string]bool{}, map[string]bool{}
	var left, steps []string
	first := "" // the subject that a stamp of the others takes by itself
	for _, m := range all {
		short := leadShort(m.SHA)
		if m.Landed {
			landed[m.SHA] = true
			detail = append(detail, short+" "+m.Subject)
			continue
		}
		if len(left) == 0 {
			first = leadPlainSubject(m.Subject, version)
		}
		onto := main
		if moves[m.Parent] {
			onto = leadNewSHA(m.Parent)
		} else if !landed[m.Parent] {
			left = append(left, m.SHA)
			continue
		}
		moves[m.SHA] = true
		left = append(left, leadNewSHA(m.SHA))
		steps = append(steps, "  git rebase --onto "+onto+" "+m.Parent+" "+m.SHA+"   (run by the owner of "+short+")")
	}
	fix = LeadVoidVerb + " --release " + branch
	if len(left) == 0 {
		return detail, fix
	}
	if len(steps) > 0 {
		detail = append(append(detail, "a remaining member stands on one that landed, so these move first, in this order; the void waits until the new shas are there:"), steps...)
		fix = "after the new shas are there: " + fix
	}
	if subject != "" && subject != first && subject != leadPlainSubject(all[0].Subject, version) {
		detail = append(detail, "--subject-file gives that stamp the recorded subject again; without it the first remaining member's is taken. The recorded one: "+subject)
	}
	fix += ", then " + LeadStampVerb
	if version != "" {
		fix += " --version " + version
	}
	return append(detail, leadCandidatesAgain(candidates)...), fix + " --branch <new name> " + strings.Join(left, " ")
}

// leadNewSHA stands in a command for the name that a member gets when its owner moves it.
func leadNewSHA(sha string) string { return "<new sha of " + leadShort(sha) + ">" }

// leadCandidatesAgain tells of the candidate lines a release records: each as the option of a stamp that writes it.
// Which of them were for a member that landed is not known, so none is put into the command.
func leadCandidatesAgain(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := []string{"the release records candidates; give each one that still holds for the remaining members to that stamp again, before the members:"}
	for _, l := range lines {
		if id, ok := record.ClaimNotDischarged(l); ok {
			l = "--not-discharged " + id
		} else if id, ok := strings.CutPrefix(l, "Consumer candidate: "); ok && record.ClaimCandidateID(id) {
			l = "--consumer-candidate " + id
		} else {
			l = "no option writes this recorded line: " + l
		}
		out = append(out, "  "+l)
	}
	return out
}

// leadWindow is the record of a held window.
type leadWindow struct{ Branch, Stamp, Restore, Opened, Confirmed string }

func (l leadWindow) text() string {
	return fmt.Sprintf("branch %s\nstamp %s\nrestore %s\nopened %s\nconfirmed %s\n", l.Branch, l.Stamp, l.Restore, l.Opened, l.Confirmed)
}

// leadWindowOf reads that record. One that names no branch, no stamp or no commit to go back to is an
// error: nothing can be decided from it.
func leadWindowOf(text []byte) (leadWindow, error) {
	var w leadWindow
	to := map[string]*string{"branch": &w.Branch, "stamp": &w.Stamp, "restore": &w.Restore, "opened": &w.Opened, "confirmed": &w.Confirmed}
	for _, l := range record.LedgerSplit(text) {
		k, v, _ := strings.Cut(l, " ")
		if p := to[k]; p != nil && *p == "" {
			*p = v
		}
	}
	if w.Branch == "" || !claimObjectNameRe.MatchString(w.Stamp) || !claimObjectNameRe.MatchString(w.Restore) {
		return w, fmt.Errorf("it does not name a branch, a stamp and a commit to restore")
	}
	return w, nil
}

// leadGateLive says whether a push gate's marker, `<pid> <start>`, stands for a process that is there now.
// alive answers for a pid as World.Alive does. The start was written by ps in the writer's own zone or in
// UTC; a marker with no start, and a start that cannot be read on either side, is taken for live.
func leadGateLive(text []byte, zone *time.Location, alive func(pid int) (time.Time, bool)) bool {
	line, _, _ := strings.Cut(string(text), "\n")
	word, start, _ := strings.Cut(strings.TrimLeft(line, " \t"), " ")
	if !leadDigitsRe.MatchString(word) {
		return false
	}
	pid, err := strconv.Atoi(word)
	if err != nil || pid <= 0 {
		return false
	}
	now, ok := alive(pid)
	if !ok {
		return false
	}
	start = strings.Trim(start, " \t")
	if start == "" || now.IsZero() {
		return true
	}
	// Compared as clock readings: when an hour is repeated, one reading stands for two instants.
	const form = "Mon Jan _2 15:04:05 2006"
	at, err := time.Parse(form, start)
	if err != nil {
		return true
	}
	start = at.Format(form)
	return start == now.UTC().Format(form) || start == now.In(zone).Format(form)
}

// leadLanding is what a landing is told by.
type leadLanding struct {
	Commit, Parent, Tree, Stamp string
	Pull                        string
	Version                     string // the release's own, "" for none
	File                        string // the version file's, as the commit holds it
	Subject                     string
	Moved                       []string
	Ledgers                     leadLedgers
	NextID                      int // the lead's own floor for the next free id
}

func leadShort(sha string) string {
	if len(sha) > 9 {
		return sha[:9]
	}
	return sha
}

// leadSection is a changelog section as other sessions check it: its heading's name, its count of lines and
// the md5 of those lines, each with its newline.
type leadSection struct {
	Name, Sum string
	Lines     int
}

// leadSections are the first n sections of a changelog.
func leadSections(changelog []byte, n int) []leadSection {
	var out []leadSection
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		name := cur[0][len("## "):]
		if i := strings.IndexAny(name, " \t"); i >= 0 {
			name = name[:i]
		}
		out = append(out, leadSection{name, fmt.Sprintf("%x", md5.Sum([]byte(strings.Join(cur, "\n")+"\n"))), len(cur)})
		cur = nil
	}
	for _, l := range record.LedgerSplit(changelog) {
		if strings.HasPrefix(l, "## [") {
			flush()
			if len(out) == n {
				return out
			}
			cur = []string{l}
		} else if len(cur) > 0 {
			cur = append(cur, l)
		}
	}
	flush()
	return out
}

// leadRecord is a landing told for the lead and for the other sessions.
type leadRecord struct {
	Name    string   // what its files are named by
	Values  string   // the record, one value a line
	Pushed  string   // the phrases of the LANDED line that are git's
	Seam    string   //
	MovedAs string   //
	Rebase  string   //
	Hooks   string   // the push hooks the landing changes, or "none"
	Next    string   // the next free id
	Needs   []string // the values that read empty: with one, nothing is written
}

// leadRecordOf derives every value of a landing.
func leadRecordOf(l leadLanding) (leadRecord, error) {
	r := leadRecord{Name: l.Version}
	if r.Name == "" {
		r.Name = leadShort(l.Commit)
	}
	for _, v := range []struct{ name, value string }{{"commit", l.Commit}, {"parent", l.Parent}, {"tree", l.Tree}, {"stamp", l.Stamp},
		{"pull request", l.Pull}, {"version file", l.File}, {"subject", l.Subject}} {
		if v.value == "" || strings.Contains(v.value, "\n") {
			r.Needs = append(r.Needs, v.name)
		}
	}
	if len(l.Moved) == 0 {
		r.Needs = append(r.Needs, "list of moved files")
	}
	if len(r.Needs) > 0 {
		return r, fmt.Errorf("the landing's %s reads empty or is not one line", strings.Join(r.Needs, ", "))
	}
	if !leadVersionRe.MatchString(l.File) {
		return r, fmt.Errorf("the version file of %s reads %q, which is no version", l.Commit, backlogFirst(l.File, 40))
	}
	sections := leadSections(l.Ledgers.Changelog.Data, 3)
	if len(sections) == 0 {
		return r, fmt.Errorf("%s of %s holds no section", leadChangelogPath, l.Commit)
	}
	var hooks []string
	for _, m := range l.Moved {
		if leadHookRe.MatchString(m) {
			hooks = append(hooks, m)
		}
	}
	r.Hooks = "none"
	if len(hooks) > 0 {
		r.Hooks = strings.Join(hooks, ", ")
	}
	version := l.Version
	if version == "" {
		version = "none, VERSION reads " + l.File
	}
	var b strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	say("origin/main: %s (PR #%s, tree %s, pushed commit %s, version %s)", l.Commit, l.Pull, l.Tree, l.Stamp, version)
	say("subject: %s", l.Subject)
	say("push hooks changed: %s", r.Hooks)
	for _, s := range sections {
		say("section %s: %d lines md5 %s", s.Name, s.Lines, s.Sum)
	}
	free := 0
	for _, f := range []struct {
		path string
		doc  leadFile
	}{{leadBacklogPath, l.Ledgers.Backlog}, {leadArchivePath, l.Ledgers.Archive}} {
		entries := 0
		for _, line := range record.LedgerSplit(f.doc.Data) {
			m := leadEntryNameRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			entries++
			n, err := strconv.Atoi(m[1][len("BL-"):])
			if err != nil {
				return r, fmt.Errorf("%s holds the id %s, whose number cannot be read", f.path, backlogFirst(m[1], 40))
			}
			if n > free {
				free = n
			}
		}
		say("%s: %d entries, %d verify lines", f.path, entries, leadVerifyLines(string(f.doc.Data)))
	}
	if free++; l.NextID > free {
		free = l.NextID
	}
	say("moved files: %d", len(l.Moved))
	f := strings.Split(l.File, ".")
	minor, err := strconv.Atoi(f[1])
	if err != nil {
		return r, fmt.Errorf("the version %s cannot be counted on from: %v", l.File, err)
	}
	say("next version: %s.%d.0", f[0], minor+1)
	r.Next = fmt.Sprintf("Next free id BL-%d", free)
	say("next free id: BL-%d", free)
	r.Values = b.String()
	r.Pushed = fmt.Sprintf("(PR #%s, tree %s, the stamp %s as pushed)", l.Pull, leadShort(l.Tree), leadShort(l.Stamp))
	r.Seam = fmt.Sprintf("Seam: section %s %d lines md5 %s.", sections[0].Name, sections[0].Lines, sections[0].Sum)
	r.MovedAs = fmt.Sprintf("Moved files: moved-by-%s.txt (%d).", r.Name, len(l.Moved))
	r.Rebase = fmt.Sprintf("git rebase --onto %s %s.", l.Commit, l.Parent)
	return r, nil
}

// leadLandedMark is what the LANDED line of a commit holds and no other line does.
func leadLandedMark(commit string) string { return "is origin/main " + commit + " " }

// leadLandedLine is the line the other sessions read. detached is where the main checkout stands now, "" when
// it was not moved; roster is the lead's own words.
func leadLandedLine(r leadRecord, l leadLanding, now, detached, roster string) string {
	version := l.Version
	if version == "" {
		version = "an unversioned release"
	}
	s := fmt.Sprintf("LANDED %s:%s %s%s", now, version, leadLandedMark(l.Commit), r.Pushed)
	if detached != "" {
		s += "; the main checkout is detached at " + leadShort(detached)
	} else {
		s += "; the main checkout was not moved"
	}
	if r.Hooks == "none" {
		s += "; no push hook changed."
	} else {
		s += "; push hooks changed: " + r.Hooks + "."
	}
	s += " " + r.Seam + " " + r.MovedAs + " A unit on " + leadShort(l.Parent) + " moves once: " + r.Rebase
	if roster != "" {
		s += " " + roster
	}
	return s + " " + r.Next + "."
}

// leadLandedLineIn finds that commit's LANDED line in the updates file, "" when it has none.
func leadLandedLineIn(updates []byte, commit string) string {
	for _, l := range record.LedgerSplit(updates) {
		if strings.HasPrefix(l, "LANDED ") && strings.Contains(l, leadLandedMark(commit)) {
			return l
		}
	}
	return ""
}

// leadLineLacks is the values a LANDED line does not hold.
func leadLineLacks(line string, r leadRecord) []string {
	var out []string
	for _, v := range []string{r.Pushed, r.Seam, r.MovedAs, r.Rebase} {
		if !strings.Contains(line, v) {
			out = append(out, v)
		}
	}
	return out
}
