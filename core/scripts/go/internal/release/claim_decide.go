package release

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The one claim a release makes in three places: the commit's subject, the version file and the changelog's
// top heading name one version, and a range of commits carries one release. Everything here takes text and
// returns data; every class is ASCII, read byte by byte.

// claimSubjectMax is the most bytes a commit's subject may have.
const claimSubjectMax = 800

// The names of the rules, one letter each; claimRule makes the finding's rule of one.
const claimRulePrefix = "release-version-"

func claimRule(arm string) string { return claimRulePrefix + arm }

var (
	claimSubjectTokenRe = regexp.MustCompile(`v([0-9]+\.[0-9]+\.[0-9]+)`)
	claimSubjectBareRe  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+`)
	claimHeadingRe      = regexp.MustCompile(`(?m)^## \[([0-9]+\.[0-9]+\.[0-9]+)\]`)
	claimSectionLineRe  = regexp.MustCompile(`^\+### `)
	claimMembersRe      = regexp.MustCompile(`^Members([ ,:]|$)`)
	claimHexRe          = regexp.MustCompile(`[0-9a-f]+`)
	claimObjectNameRe   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	claimBundleRe       = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+:? .*bundle`)
)

// claimCommit is one commit as the claim reads it.
type claimCommit struct {
	SHA, Short string
	Subject    string // git's subject: the message's first paragraph on one line
	Message    string // the message as written
	Version    []byte // the version file, meaningful when HasVersion
	HasVersion bool
	Changelog  []byte // the changelog; empty when the commit holds none
}

// claimSubjectVersion is the version a subject claims: its first `v<x.y.z>`, else an `<x.y.z>` at its very
// start; "" when it claims none. A bare version in mid-subject is a mention.
func claimSubjectVersion(subject string) string {
	if m := claimSubjectTokenRe.FindStringSubmatch(subject); m != nil {
		return m[1]
	}
	return claimSubjectBareRe.FindString(subject)
}

// claimVersionText is a version file's text with every space byte taken out.
func claimVersionText(file []byte) string {
	var b strings.Builder
	for _, c := range file {
		if !base.IsSpaceC(c) {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// claimTopHeading is the version of the first release heading of a changelog, "" when it has none.
func claimTopHeading(changelog []byte) string {
	if m := claimHeadingRe.FindSubmatch(changelog); m != nil {
		return string(m[1])
	}
	return ""
}

// claimHeadings is the set of versions a changelog has a release heading for.
func claimHeadings(changelog []byte) map[string]bool {
	out := map[string]bool{}
	for _, m := range claimHeadingRe.FindAllSubmatch(changelog, -1) {
		out[string(m[1])] = true
	}
	return out
}

// claimNames judges one commit: a version the subject states is the version file's (A), the version file's
// is the changelog's top heading (B), and the subject keeps under the ceiling (H).
func claimNames(c claimCommit) []base.Finding {
	var out []base.Finding
	say := func(arm, format string, a ...any) {
		out = append(out, base.Finding{Rule: claimRule(arm), Path: c.Short, Text: fmt.Sprintf(format, a...)})
	}
	version := claimVersionText(c.Version)
	if !c.HasVersion || version == "" {
		say("B", "the version file is missing or empty at this commit; put the release's version in it and amend the commit")
	} else {
		if sv := claimSubjectVersion(c.Subject); sv != "" && sv != version {
			say("A", "the subject says %s and the version file says %s; make them one version and amend the commit", sv, backlogFirst(version, 40))
		}
		switch top := claimTopHeading(c.Changelog); {
		case top == "":
			say("B", "the changelog has no `## [X.Y.Z]` heading; add this release's and amend the commit")
		case top != version:
			say("B", "the version file says %s and the changelog's top heading says %s; make them one version and amend the commit", backlogFirst(version, 40), top)
		}
	}
	if n := len(c.Subject); n > claimSubjectMax {
		say("H", "the subject is %d bytes long, over the ceiling of %d; cut it to one short line, put the detail in the body after a blank line, and amend the commit", n, claimSubjectMax)
	}
	return out
}

// claimCitations judges one message (F): the line that names an id the release does not discharge is in its
// exact form and in the body, and no line holds the byte 1, which the reader of messages uses to divide them.
func claimCitations(short, message string) []base.Finding {
	var out []base.Finding
	say := func(line int, format string, a ...any) {
		out = append(out, base.Finding{Rule: claimRule("F"), Path: short, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	for i, l := range strings.Split(strings.TrimRight(message, "\n"), "\n") {
		_, exact := record.ClaimNotDischarged(l)
		near := record.ClaimNotDischargedNearMiss(l)
		switch {
		case strings.IndexByte(l, 1) >= 0:
			say(i+1, "this message line holds the byte 1, which divides one message from the next; take it out")
		case i == 0 && (exact || near):
			say(i+1, "the subject opens as a not-discharged citation; the citation is a line of the body: `%s`", record.ClaimNotDischargedLine("PC-S<n>"))
		case near:
			say(i+1, "a misspelled not-discharged citation reads as a plain mention of the id: `%s`; write exactly `%s`, at the start of the line with nothing after the id", backlogFirst(l, 120), record.ClaimNotDischargedLine("PC-S<n>[-<SLUG>]"))
		}
	}
	return out
}

// claimRange compares the release headings of a range's two ends (C). gone is those present at the base and
// absent at the tip; added is those of the tip the base lacks. Both sorted, lowest version first.
func claimRange(baseLog, tipLog []byte) (gone, added []string) {
	was, is := claimHeadings(baseLog), claimHeadings(tipLog)
	for v := range was {
		if !is[v] {
			gone = append(gone, v)
		}
	}
	for v := range is {
		if !was[v] {
			added = append(added, v)
		}
	}
	claimSortVersions(gone)
	claimSortVersions(added)
	return gone, added
}

func claimSortVersions(v []string) {
	sort.Slice(v, func(i, j int) bool {
		if backlogVersionAbove(v[j], v[i]) {
			return true
		}
		return !backlogVersionAbove(v[i], v[j]) && v[i] < v[j]
	})
}

// claimMayBeRestored says whether an added heading can be an old one put back: it is at or below the top
// heading of the range's base. A base with no heading restores nothing.
func claimMayBeRestored(version, baseTop string) bool {
	return baseTop != "" && !backlogVersionAbove(version, baseTop)
}

// claimShared is the members of a that are in b, in a's order.
func claimShared(a, b []string) []string {
	in := map[string]bool{}
	for _, s := range b {
		in[s] = true
	}
	var out []string
	for _, s := range a {
		if in[s] {
			out = append(out, s)
		}
	}
	return out
}

// claimSectionsAdded counts the `### ` lines each commit adds to the changelog, from git's log of that one
// file: a line `REL <sha>` opens a commit, and the rest is its diff.
func claimSectionsAdded(log string) map[string]int {
	out := map[string]int{}
	sha := ""
	for _, l := range strings.Split(log, "\n") {
		if s, ok := strings.CutPrefix(l, "REL "); ok {
			sha = s
			continue
		}
		if sha != "" && claimSectionLineRe.MatchString(l) {
			out[sha]++
		}
	}
	return out
}

// claimIsBundle says whether a subject names a bundle release: a leading version and the word bundle.
func claimIsBundle(subject string) bool { return claimBundleRe.MatchString(base.LowerASCII(subject)) }

// claimMembers reads a message's `Members` paragraphs: the first object name, 7 to 64 hex digits standing
// alone, on each line that opens `- `. The paragraph ends at a line of spaces.
func claimMembers(message string) []string {
	var out []string
	in := false
	for _, l := range strings.Split(message, "\n") {
		switch {
		case claimMembersRe.MatchString(l):
			in = true
		case base.TrimSpaceC(l) == "":
			in = false
		case in && strings.HasPrefix(l, "- "):
			for _, m := range claimHexRe.FindAllStringIndex(l, -1) {
				n := m[1] - m[0]
				if n < 7 || n > 64 || (m[0] > 0 && base.IsAlnumC(l[m[0]-1])) || (m[1] < len(l) && base.IsAlnumC(l[m[1]])) {
					continue
				}
				out = append(out, l[m[0]:m[1]])
				break
			}
		}
	}
	return out
}

// claimPushRef is one line git hands a pre-push hook.
type claimPushRef struct{ LocalRef, LocalSHA, RemoteRef, RemoteSHA string }

// claimPushRefs reads those lines: the local name, its object, the remote ref, its object. The local name is
// what the pusher typed and may hold a space, so a line is read from its end. A line that does not fit is
// an error.
func claimPushRefs(in []byte) ([]claimPushRef, error) {
	if len(in) == 0 {
		return nil, nil
	}
	var out []claimPushRef
	for i, l := range strings.Split(strings.TrimSuffix(string(in), "\n"), "\n") {
		f := strings.Split(l, " ")
		n := len(f)
		if n < 4 || f[0] == "" || f[n-2] == "" || !claimObjectNameRe.MatchString(f[n-3]) || !claimObjectNameRe.MatchString(f[n-1]) {
			return nil, fmt.Errorf("line %d of standard input is not a line git gives a pre-push hook: %q", i+1, backlogFirst(l, 120))
		}
		out = append(out, claimPushRef{strings.Join(f[:n-3], " "), f[n-3], f[n-2], f[n-1]})
	}
	return out, nil
}

// claimZeroSHA says whether an object name is all zeros: no object.
func claimZeroSHA(s string) bool { return s != "" && strings.Trim(s, "0") == "" }
