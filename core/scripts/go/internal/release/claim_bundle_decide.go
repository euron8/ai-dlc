package release

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The bundle rule (G): a release that adds two or more `### ` sections to the changelog names its member
// commits, and its two backlog files and its changelog are its base's text with its members' changes in it,
// section by section. It reads the texts afresh: nothing here is shared with the code that builds a release.

// claimLedgers are the texts one commit holds. An absent file is empty.
type claimLedgers struct{ Backlog, Archive, Changelog []byte }

// claimMember is one member commit: its texts, and those of the commit it was made on.
type claimMember struct {
	Short     string
	Parent    int // the index of the member this one was made on, -1 when it was made on none
	Its, Base claimLedgers
}

// claimBundle is what the rule judges.
type claimBundle struct {
	Release, Base claimLedgers
	Version       string // the release's version
	Members       []claimMember
	// Resolves says whether a citation's lines, in the release commit, hold its phrase.
	Resolves func(c BacklogCite) (bool, error)
}

// claimBundleCounts says how much was compared.
type claimBundleCounts struct{ Member, Multi, Base, Filed, Block int }

var (
	claimEntryRe  = regexp.MustCompile(`^## (BL-[0-9]+)`)
	claimLogRe    = regexp.MustCompile(`^## \[([0-9]+\.[0-9]+\.[0-9]+)\]`)
	claimStatusRe = regexp.MustCompile(`^\*\*(LANDED|PARTIAL)`)
	claimEntryKey = regexp.MustCompile(`^BL-[0-9]+$`)
)

// claimLogKey is the key of a changelog release section.
func claimLogKey(version string) string { return "changelog " + version }

// claimPlaceKey is the key of a member's own release section, whose version is not given yet.
func claimPlaceKey() string { return claimLogKey(backlogPlaceholder) }

// claimDoc is one file cut at its `## ` lines. Text is a section less its trailing newlines. A key found
// twice keeps both texts and is counted in Dup.
type claimDoc struct {
	Keys []string
	Text map[string]string
	Dup  map[string]int
}

// claimSections cuts one file. kind is "B" the backlog, "A" its archive, "C" the changelog. A changelog
// line `## ` that names no release belongs to the section above it.
func claimSections(kind string, doc []byte) claimDoc {
	d := claimDoc{Text: map[string]string{}, Dup: map[string]int{}}
	key := "@" + kind + "@prelude"
	seen := map[string]int{}
	var buf []string
	put := func() {
		t := strings.TrimRight(strings.Join(buf, "\n"), "\n")
		if was, ok := d.Text[key]; ok {
			d.Text[key] = was + "\n\x01\n" + t
			d.Dup[key]++
		} else {
			d.Text[key] = t
			d.Keys = append(d.Keys, key)
		}
		buf = nil
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(doc), "\n"), "\n") {
		next := ""
		if kind == "C" {
			if m := claimLogRe.FindStringSubmatch(l); m != nil {
				next = claimLogKey(m[1])
			} else if strings.HasPrefix(l, "## ["+backlogPlaceholder+"]") {
				next = claimPlaceKey()
			}
		} else if m := claimEntryRe.FindStringSubmatch(l); m != nil {
			next = m[1]
		} else if strings.HasPrefix(l, "## ") {
			seen[l]++
			next = fmt.Sprintf("@%s@%s@%d", kind, l, seen[l])
		}
		if next != "" {
			put()
			key = next
		}
		buf = append(buf, l)
	}
	put()
	return d
}

// claimSide is one commit's three files, cut.
type claimSide struct{ B, A, C claimDoc }

func claimSideOf(l claimLedgers) claimSide {
	return claimSide{B: claimSections("B", l.Backlog), A: claimSections("A", l.Archive), C: claimSections("C", l.Changelog)}
}

func (s claimSide) docs() []claimDoc { return []claimDoc{s.B, s.A, s.C} }

// look finds a key's text. An entry is looked for in the backlog and then in the archive, so one a rotation
// moved is the same entry. The other keys name their file.
func (s claimSide) look(key string) (string, bool) {
	for _, d := range s.docs() {
		if t, ok := d.Text[key]; ok {
			return t, true
		}
	}
	return "", false
}

// copies counts how often a key's heading stands, over the three files.
func (s claimSide) copies(key string) int {
	n := 0
	for _, d := range s.docs() {
		if _, ok := d.Text[key]; ok {
			n += 1 + d.Dup[key]
		}
	}
	return n
}

// claimLabel is how a key is named to the reader.
func claimLabel(key string) string {
	if strings.HasPrefix(key, "@") {
		return "section [" + backlogFirst(key[3:], 90) + "]"
	}
	return key
}

// claimStamped sets the release's version on a text's status lines, the one change a release makes to a
// member's line besides moving a citation's line number.
func claimStamped(text, version string) string {
	place := "v" + backlogPlaceholder
	if !strings.Contains(text, place) {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if claimStatusRe.MatchString(l) {
			lines[i] = strings.ReplaceAll(l, place, "v"+version)
		}
	}
	return strings.Join(lines, "\n")
}

// claimTally adds sign to the count of every non-empty line of a text.
func claimTally(count map[string]int, text string, sign int) {
	for _, l := range strings.Split(text, "\n") {
		if l != "" {
			count[l] += sign
		}
	}
}

func claimCut(l string) string {
	if short := backlogFirst(l, 110); short != l {
		return short + "..."
	}
	return l
}

// claimFirstDiff names the first line two texts differ at.
func claimFirstDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := "", ""
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y || i >= len(a) || i >= len(b) {
			return fmt.Sprintf("line %d: expected [%s], the release has [%s]", i+1, claimCut(x), claimCut(y))
		}
	}
	return "no line"
}

// claimEvidence is the evidence lines of an entry's text, by line number from 0.
func claimEvidence(lines []string) map[int]bool {
	out := map[int]bool{}
	for _, i := range BacklogCiteEvidence(lines) {
		out[i] = true
	}
	return out
}

// claimMoved says whether two evidence lines differ only in the line numbers of their citations, each
// citation with a phrase, as wide as before, and holding in the release what it quotes.
func (b *claimBundle) claimMoved(member, release string) (bool, error) {
	if member == release {
		return true, nil
	}
	if BacklogCiteSkeleton(member) != BacklogCiteSkeleton(release) {
		return false, nil
	}
	m, r := BacklogCiteTokens(member), BacklogCiteTokens(release)
	if len(m) == 0 || len(m) != len(r) {
		return false, nil
	}
	for i := range r {
		if r[i].Phrase == "" || m[i].To-m[i].From != r[i].To-r[i].From {
			return false, nil
		}
	}
	for _, c := range r {
		if ok, err := b.Resolves(c); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// claimSame says whether the release's text of an entry is the member's, line for line, moved citations
// aside.
func (b *claimBundle) claimSame(key, member, release string) (bool, error) {
	if member == release {
		return true, nil
	}
	if !claimEntryKey.MatchString(key) {
		return false, nil
	}
	x, y := strings.Split(member, "\n"), strings.Split(release, "\n")
	if len(x) != len(y) {
		return false, nil
	}
	ex, ey := claimEvidence(x), claimEvidence(y)
	for i := range x {
		if x[i] == y[i] {
			continue
		}
		if !ex[i] || !ey[i] {
			return false, nil
		}
		if ok, err := b.claimMoved(x[i], y[i]); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// claimCancel pairs each member line the release lacks with a release line in excess that is the same line
// with its citations moved. Which of two equal pairs is taken changes no count left over.
func (b *claimBundle) claimCancel(want, got map[string]int, wantEv, gotEv map[string]bool) error {
	for _, m := range claimLinesOf(want) {
		if !wantEv[m] {
			continue
		}
		for _, r := range claimLinesOf(got) {
			lack, over := want[m]-got[m], got[r]-want[r]
			if lack <= 0 {
				break
			}
			if m == r || !gotEv[r] || over <= 0 {
				continue
			}
			ok, err := b.claimMoved(m, r)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			n := lack
			if over < n {
				n = over
			}
			want[m] -= n
			got[r] -= n
		}
	}
	return nil
}

func claimLinesOf(count map[string]int) []string {
	out := make([]string, 0, len(count))
	for l := range count {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// claimChange is one member's change of one section: the text before and after, the placeholder of its
// status lines set to the release's version.
type claimChange struct {
	Was, Now   string
	Had, Has   bool
	FromParent bool // the member it was made on changed the section too
}

// claimBundleJudge compares a bundle. The findings carry no path; the caller knows the commit.
func claimBundleJudge(b claimBundle) (finds []string, notes []string, n claimBundleCounts, err error) {
	fail := func(format string, a ...any) { finds = append(finds, fmt.Sprintf(format, a...)) }
	rel, was := claimSideOf(b.Release), claimSideOf(b.Base)
	block := claimLogKey(b.Version)
	place := claimPlaceKey()

	its, its0 := make([]claimSide, len(b.Members)), make([]claimSide, len(b.Members))
	for i, m := range b.Members {
		its[i], its0[i] = claimSideOf(m.Its), claimSideOf(m.Base)
	}
	root := func(i int) int {
		for b.Members[i].Parent >= 0 {
			i = b.Members[i].Parent
		}
		return i
	}
	above := func(i, j int) bool { // member i is under member j
		for j = b.Members[j].Parent; j >= 0; j = b.Members[j].Parent {
			if i == j {
				return true
			}
		}
		return false
	}

	// What each member changed, by the key the release holds it under.
	changed := map[string]map[int]claimChange{}
	keys := map[string]bool{}
	for i, m := range b.Members {
		done := map[string]bool{}
		for _, side := range []claimSide{its[i], its0[i]} {
			for _, d := range side.docs() {
				for _, k := range d.Keys {
					if done[k] {
						continue
					}
					done[k] = true
					now, has := its[i].look(k)
					old, had := its0[i].look(k)
					if has == had && now == old {
						continue
					}
					if d := its[i].C.Dup[place]; k == place && d > 0 {
						fail("the changelog of member %s has %d `## [%s]` sections; a member made on another edits the one it inherits", m.Short, d+1, backlogPlaceholder)
						continue
					}
					key := k
					if k == place {
						key = block
					}
					if changed[key] == nil {
						changed[key] = map[int]claimChange{}
					}
					if _, twice := changed[key][i]; twice {
						fail("member %s changes both `## [%s]` and `## [%s]`; its release text goes under the first alone", m.Short, backlogPlaceholder, b.Version)
						continue
					}
					first, hadFirst := its0[root(i)].look(k)
					changed[key][i] = claimChange{Was: claimStamped(first, b.Version), Now: claimStamped(now, b.Version), Had: hadFirst, Has: has}
					keys[key] = true
				}
			}
		}
	}
	for _, side := range []claimSide{rel, was} {
		for _, d := range side.docs() {
			for _, k := range d.Keys {
				keys[k] = true
			}
		}
	}

	if _, ok := rel.look(place); ok {
		fail("the release still holds a `## [%s]` section; every member line belongs under `## [%s]`", backlogPlaceholder, b.Version)
	}
	delete(keys, place)
	all := make([]string, 0, len(keys))
	for k := range keys {
		all = append(all, k)
	}
	sort.Strings(all)
	for _, k := range all {
		if k[0] != '@' && rel.copies(k) > 1 && was.copies(k) <= 1 {
			fail("%s: its heading stands more than once in the release", k)
		}
	}

	for _, k := range all {
		old, had := was.look(k)
		now, has := rel.look(k)
		var tops []int // the members that changed it and are under no other member that did
		for i := range b.Members {
			if _, ok := changed[k][i]; !ok {
				continue
			}
			under := false
			for j := range changed[k] {
				under = under || above(i, j)
			}
			if !under {
				tops = append(tops, i)
			}
		}

		if k == block && !had {
			want, got := map[string]int{}, map[string]int{}
			for _, i := range tops {
				claimTally(want, changed[k][i].Now, 1)
				claimTally(want, changed[k][i].Was, -1)
			}
			claimTally(got, now, 1)
			for _, l := range claimLinesOf(want) {
				if want[l] > 0 && got[l] < want[l] && !strings.HasPrefix(l, "## [") {
					fail("%s: the release holds [%s] %d time(s), its members add it %d", k, claimCut(l), got[l], want[l])
				}
			}
			n.Block++
			continue
		}

		if len(tops) == 0 {
			switch {
			case had == has && old == now:
				n.Base++
			case !had:
				notes = append(notes, fmt.Sprintf("%s: added by the release, and no member holds it", claimLabel(k)))
				n.Filed++
			case !has:
				fail("%s: in the base, not in the release, and no member took it out", claimLabel(k))
			default:
				fail("%s: no member changed it and the release differs from the base at %s", claimLabel(k), claimFirstDiff(old, now))
			}
			continue
		}

		c := changed[k][tops[0]]
		if len(tops) == 1 && c.Had == had && c.Was == claimStamped(old, b.Version) {
			n.Member++
			short := b.Members[tops[0]].Short
			switch {
			case c.Has && !has:
				fail("%s: member %s holds it and the release does not", claimLabel(k), short)
			case !c.Has && has:
				fail("%s: member %s took it out and the release still holds it", claimLabel(k), short)
			default:
				same, err := b.claimSame(k, c.Now, now)
				if err != nil {
					return nil, nil, n, err
				}
				if !same {
					fail("%s: differs from member %s at %s", claimLabel(k), short, claimFirstDiff(c.Now, now))
				}
			}
			continue
		}

		// More than one member changed it, or its member was made on another text of it: every line stands as
		// often as in the base, plus what each member's change adds or takes away.
		n.Multi++
		want, got := map[string]int{}, map[string]int{}
		wantEv, gotEv := map[string]bool{}, map[string]bool{}
		mark := func(ev map[string]bool, text string) {
			lines := strings.Split(text, "\n")
			for i := range claimEvidence(lines) {
				ev[lines[i]] = true
			}
		}
		claimTally(want, old, 1)
		who := make([]string, len(tops))
		for x, i := range tops {
			who[x] = b.Members[i].Short
			claimTally(want, changed[k][i].Now, 1)
			claimTally(want, changed[k][i].Was, -1)
			mark(wantEv, changed[k][i].Now)
		}
		claimTally(got, now, 1)
		mark(gotEv, now)
		if claimEntryKey.MatchString(k) {
			if err := b.claimCancel(want, got, wantEv, gotEv); err != nil {
				return nil, nil, n, err
			}
		}
		lines := map[string]int{}
		for l := range want {
			lines[l]++
		}
		for l := range got {
			lines[l]++
		}
		for _, l := range claimLinesOf(lines) {
			if want[l] != got[l] {
				fail("%s: changed by %s, and the release holds [%s] %d time(s) where the base and each member's change make %d", claimLabel(k), strings.Join(who, " "), claimCut(l), got[l], want[l])
			}
		}
	}
	return finds, notes, n, nil
}

// claimListed cuts git's NUL-separated names.
func claimListed(out []byte) []string {
	var names []string
	for _, n := range strings.Split(string(out), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

// claimBoth is the names two lists share, less a prefix each carries.
func claimBoth(prefix string, a, b []string) []string {
	out := claimShared(a, b)
	for i := range out {
		out[i] = strings.TrimPrefix(out[i], prefix)
	}
	return out
}
