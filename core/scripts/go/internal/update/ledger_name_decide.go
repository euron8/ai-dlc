package update

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/record"
)

// A commit of the distribution that names an entry's id is a signal beside the entry's receipt, and never a
// close: a commit names an id to reject it or to split it as well as to discharge it.

// ledgerCommit is one commit whose message holds an id. Files are the paths it changes; for a commit that
// cuts a release, Span holds the paths changed since the release before it.
type ledgerCommit struct {
	ID, Message string
	Files, Span []string
}

// cutsRelease says whether the commit changes the version file.
func (c ledgerCommit) cutsRelease() bool { return slices.Contains(c.Files, "VERSION") }

var (
	ledgerBareSprint = regexp.MustCompile(`^PC-S[0-9]+$`)
	ledgerAfterID    = regexp.MustCompile("^(?:[ \t]+\\([^()]*\\)|(?:\\.+|:|[ \t]*\u2014)(?:[ \t]+\\([^()]*\\))?)$")
	ledgerSprintID   = regexp.MustCompile(`^(PC-S[0-9]+)-`)
)

// ledgerNameID is the id the history is searched for: a label that is an id, or an id and then nothing but
// a remark in parentheses, dots, a colon or a dash. "" for any other label.
func ledgerNameID(label string) string {
	id := record.LedgerEntryID(label)
	switch {
	case id == "" || id == label:
		return id
	case ledgerBareSprint.MatchString(id) || !ledgerAfterID.MatchString(label[len(id):]):
		return ""
	}
	return id
}

// ledgerSprintOf is the sprint part of an id that has more than that, "" for any other label.
func ledgerSprintOf(label string) string {
	if m := ledgerSprintID.FindStringSubmatch(label); m != nil {
		return m[1]
	}
	return ""
}

// ledgerMessageNames says whether a message holds id on a line that is not the exact not-discharged line.
func ledgerMessageNames(message, id string) bool {
	return ledgerMessageHas(message, func(l string) bool { return strings.Contains(l, id) })
}

// ledgerMessageNamesSprint says the same of a sprint's bare id: one that goes on into a longer id does not
// count, and a full stop behind it ends a sentence.
func ledgerMessageNamesSprint(message, sprint string) bool {
	re := regexp.MustCompile(regexp.QuoteMeta(sprint) + `(?:[^0-9A-Za-z_.-]|\.(?:[^0-9A-Za-z_-]|$)|$)`)
	return ledgerMessageHas(message, re.MatchString)
}

func ledgerMessageHas(message string, has func(string) bool) bool {
	return slices.ContainsFunc(strings.Split(message, "\n"), func(l string) bool {
		_, cited := record.ClaimNotDischarged(l)
		return !cited && has(l)
	})
}

// ledgerReaches says whether a commit changes anything a project receives, or cuts a release. distOnly are
// the names of the old tests that stay in the distribution.
func ledgerReaches(c ledgerCommit, distOnly []string) bool {
	return c.cutsRelease() || slices.ContainsFunc(c.Files, func(f string) bool {
		if rest, ok := strings.CutPrefix(f, "core/fixtures/"); ok {
			name, _, _ := strings.Cut(rest, "/")
			return !slices.Contains(distOnly, name)
		}
		return strings.HasPrefix(f, "core/") || strings.HasPrefix(f, "templates/")
	})
}

// ledgerNaming is what the commits that hold an entry's id amount to.
type ledgerNaming struct {
	Status  string // one of the NAMED-UPSTREAM words, "" when no commit holds the id
	Commits []string
}

// ledgerNamed judges the commits whose message holds id, newest first. subjects are the files at theirs the
// entry's receipts read, and known is false when one of them could not be told: then no commit is called
// off the subject.
func ledgerNamed(id string, commits []ledgerCommit, subjects []string, known bool, distOnly []string) ledgerNaming {
	if len(commits) == 0 {
		return ledgerNaming{}
	}
	var naming []ledgerCommit
	for _, c := range commits {
		if ledgerMessageNames(c.Message, id) {
			naming = append(naming, c)
		}
	}
	if len(naming) == 0 {
		return ledgerNaming{LedgerNamedCitedOnly, ledgerCommitIDs(commits)}
	}
	n := ledgerNaming{LedgerNamedUpstream, ledgerCommitIDs(naming)}
	switch {
	case !slices.ContainsFunc(naming, func(c ledgerCommit) bool { return ledgerReaches(c, distOnly) }):
		n.Status = LedgerNamedDocsOnly
	case known && len(subjects) > 0 && !slices.ContainsFunc(naming, func(c ledgerCommit) bool { return ledgerTouches(c, subjects) }):
		n.Status = LedgerNamedOffSubject
	}
	return n
}

// ledgerTouches says whether a commit changes one of the files; a commit that cuts a release answers for
// everything since the release before it.
func ledgerTouches(c ledgerCommit, files []string) bool {
	changed := c.Files
	if c.cutsRelease() {
		changed = c.Span
	}
	return slices.ContainsFunc(changed, func(f string) bool { return slices.Contains(files, f) })
}

func ledgerCommitIDs(commits []ledgerCommit) []string {
	out := make([]string, len(commits))
	for i, c := range commits {
		out[i] = c.ID
	}
	return out
}
