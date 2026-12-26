package release

import (
	"crypto/md5"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// What the release steps decide from what they read. Nothing here reads or writes.

// leadShown is a text as it is printed: a control character, or a byte that is no UTF-8, is written as an
// escape, so that no name of a file or a commit writes a line of its own.
func leadShown(s string) string {
	out := ""
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case c == utf8.RuneError && n == 1 || c < 0x20 || c == 0x7f:
			out += fmt.Sprintf("\\x%02x", s[i])
		case c >= 0x80 && c < 0xa0 || c == 0x2028 || c == 0x2029:
			out += fmt.Sprintf("\\u%04x", c)
		default:
			out += s[i : i+n]
		}
		i += n
	}
	return out
}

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

// leadQuote is a word a shell reads back as it is.
func leadQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// leadPushLine is the one line that pushes a stamp from its own worktree and keeps the push's words and its
// exit.
func leadPushLine(tree, stamp, branch, log, rc string) string {
	return fmt.Sprintf(`rm -f %s; git -C %s push origin %s > %s 2>&1; printf '%%s\n' "$?" > %s`,
		leadQuote(rc), leadQuote(tree), leadQuote(stamp+":refs/heads/"+branch), leadQuote(log), leadQuote(rc))
}

// leadHookLine is what git gives the pre-push hook for that push of a branch origin does not hold: the
// local name is the object name as it was typed.
func leadHookLine(stamp, branch string) string {
	return stamp + " " + stamp + " refs/heads/" + branch + " " + strings.Repeat("0", len(stamp)) + "\n"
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
