package state

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
)

// The reasons a file is named and not moved. The last is found only while the moves are made.
const (
	syncPathsAmbiguous  = "sync-paths-ambiguous"
	syncPathsNoArea     = "sync-paths-no-area"
	syncPathsNoSprint   = "sync-paths-story-no-sprint"
	syncPathsCollision  = "sync-paths-collision"
	syncPathsDestExists = "sync-paths-dest-exists"
	syncPathsUnsafeName = "sync-paths-unsafe-name"
	syncPathsRefused    = "sync-paths-still-refused"
	syncPathsNoFile     = "sync-paths-no-file"
	syncPathsNotMoved   = "sync-paths-not-moved"
)

// syncPathsHome is the scan root that holds live singletons and areas, and is no area itself: a file of a
// sprint that sits directly in it goes under syncPathsArchive.
const (
	syncPathsHome    = "_bmad" + "-output"
	syncPathsArchive = syncPathsHome + "/" + "implementation-artifacts"
)

type syncPathsArgs struct {
	Apply   bool
	Grammar string
}

func syncPathsParseArgs(args []string) (a syncPathsArgs, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--apply":
			a.Apply = true
		case "--grammar":
			if i++; i >= len(args) || args[i] == "" {
				return syncPathsArgs{}, false
			}
			a.Grammar = args[i]
		default:
			return syncPathsArgs{}, false
		}
	}
	return a, true
}

// SyncPathsRules is what the grammar and the project declare: Roots is each scan root by itself, NotSprint the names that are no sprint.
type SyncPathsRules struct {
	Roots, Areas, NotSprint []string
	Asked                   []string // what git lists: each scan root line as it is written, and its words
}

// syncPathsWords splits declared scan roots at spaces and tabs, so that a stray blank at a line's end does
// not make a root that matches nothing.
func syncPathsWords(lines []string) []string {
	var out []string
	for _, l := range lines {
		for _, w := range strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '\t' }) {
			out = append(out, w)
		}
	}
	return out
}

// SyncPathsHeader is what a story says about its own sprint.
type SyncPathsHeader struct {
	Unread bool   // the file could not be read, so what it says is unknown
	Spoke  bool   // a **Sprint:** line is among the first 40
	Sprint string // the sprint it names, canonical; "" when no such line gives one
}

var (
	syncPathsHeaderLine  = regexp.MustCompile(`^\*\*Sprint:?\*\*`)
	syncPathsHeaderValue = regexp.MustCompile(`^\*\*Sprint:?\*\*[ \t]*[Ss]?([0-9]+)([ \t]|$)`)
)

// SyncPathsReadHeader reads a story's own header from the first 40 lines: NUL bytes are dropped, and one carriage return at a line's
// end. The first line whose value reads as a number decides.
func SyncPathsReadHeader(data []byte) (h SyncPathsHeader) {
	rest := strings.ReplaceAll(string(data), "\x00", "")
	for n := 0; n < 40 && rest != ""; n++ {
		var line string
		line, rest, _ = strings.Cut(rest, "\n")
		line = strings.TrimSuffix(line, "\r")
		if !syncPathsHeaderLine.MatchString(line) {
			continue
		}
		h.Spoke = true
		if !utf8.ValidString(line) {
			continue // a line that is not text names no sprint
		}
		if m := syncPathsHeaderValue.FindStringSubmatch(line); m != nil {
			h.Sprint = syncPathsCanon(m[1])
			return h
		}
	}
	return h
}

// syncPathsCanon is a sprint number with no leading zero; "" for zero and for more than six digits, which
// is a date or an id.
func syncPathsCanon(digits string) string {
	if len(digits) > 6 {
		return ""
	}
	return strings.TrimLeft(digits, "0")
}

// syncPathsToken finds the first sprint token of a component: component[from:to], without the separators
// around it. What a token is, base.SprintToken says; this only tries the places a separator allows.
func syncPathsToken(component string) (from, to int, ok bool) {
	for to = 1; to <= len(component); to++ {
		if to < len(component) && component[to] != '-' && component[to] != '.' {
			continue
		}
		if !base.SprintToken(component[:to]) {
			continue
		}
		for from = to - 1; from > 0; from-- {
			if component[from-1] == '-' && base.SprintToken(component[from:to]) {
				break
			}
		}
		return from, to, true
	}
	return 0, 0, false
}

// syncPathsStrip takes every token out of a component, one at a time so that two side by side are both
// seen, and tidies the dashes left. A component with no token comes back as it is, found false.
func syncPathsStrip(ids []string, component string) (stripped string, found bool) {
	s, restore := base.ArtifactMask(ids, component)
	for {
		from, to, ok := syncPathsToken(s)
		if !ok {
			break
		}
		s, found = s[:from]+s[to:], true
	}
	if !found {
		return component, false
	}
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.TrimPrefix(s, "-")
	if at := strings.Index(s, "-."); at >= 0 {
		s = s[:at] + s[at+1:]
	} else {
		s = strings.TrimSuffix(s, "-")
	}
	return restore(s), true
}

// syncPathsSprints is every sprint number the components of a path name, as spelled, each once, sorted.
func syncPathsSprints(ids []string, p string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range strings.Split(p, "/") {
		s, _ := base.ArtifactMask(ids, c)
		for {
			from, to, ok := syncPathsToken(s)
			if !ok {
				break
			}
			n := s[strings.LastIndexFunc(s[:to], func(r rune) bool { return r < '0' || r > '9' })+1 : to]
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
			s = s[:from] + s[to:]
		}
	}
	sort.Strings(out)
	return out
}

var syncPathsBareExt = regexp.MustCompile(`^(\.[A-Za-z0-9]*)?$`)

// syncPathsNameless: nothing but an extension is left of a directory's name, so the directory was the sprint.
func syncPathsNameless(stripped string) bool { return syncPathsBareExt.MatchString(stripped) }

// syncPathsNamelessFile: nothing but its extensions is left of a file's name, so the name was the sprint. A name that
// opened with a dot is a dot file's and stays. What opens with two dots is no extension.
func syncPathsNamelessFile(name, stripped string) bool {
	return stripped == "" || stripped[0] == '.' && name[0] != '.' && !strings.HasPrefix(stripped, "..")
}

var (
	syncPathsStoryNumbers = regexp.MustCompile(`^story-([0-9]+)-[0-9]+`)
	syncPathsTypedSubject = regexp.MustCompile(`^(?:story|bug|hotfix|spike|chore|task)-([0-9]+)-`)
	syncPathsBareSubject  = regexp.MustCompile(`^([0-9]+)-`)
)

// syncPathsSubject is the sprint a basename opens with, or "".
func syncPathsSubject(name string) string {
	for _, re := range []*regexp.Regexp{syncPathsTypedSubject, syncPathsBareSubject} {
		if m := re.FindStringSubmatch(name); m != nil {
			return syncPathsCanon(m[1])
		}
	}
	return ""
}

// SyncPathsMove is one move, both paths from the root.
type SyncPathsMove struct {
	Src, Dest string
}

// SyncPathsAnswer is the place of one file: Rule set, it has none and Text says why; Dest set, it belongs there;
// neither, it is where it belongs.
type SyncPathsAnswer struct {
	Rule, Text string
	Dest, Area string
	Inferred   bool   // no declared area holds the file
	Sprint     string // with Channel: the sprint was read from the file or its bare number, not from a token
	Channel    string
	Unread     bool // with Rule: only because the story's own header could not be read
}

// SyncPathsDecide gives a file its place, from its path and what is declared. h is read only where the path is a
// legacy story's. It is the one answer to where a file belongs: the migration and the path hook both ask it.
func SyncPathsDecide(r SyncPathsRules, src string, h SyncPathsHeader) SyncPathsAnswer {
	a := syncPathsDecidePath(r, src, h)
	if (a.Rule != "" || a.Dest != "") && strings.ContainsAny(src, "\t\n") {
		return SyncPathsAnswer{Rule: syncPathsUnsafeName,
			Text: "the path holds a tab or a newline, and planned moves are handed on as lines; rename it without one"}
	}
	for _, c := range strings.Split(a.Dest, "/") {
		if a.Dest != "" && (c == "" || c == "." || c == "..") {
			return SyncPathsAnswer{Rule: syncPathsUnsafeName,
				Text: "with its sprint taken out, a name in the path is empty, `.` or `..`, and a destination is never one the system would resolve to another place; rename it"}
		}
	}
	if a.Rule != "" {
		return a
	}
	if a.Dest == "" {
		if why := syncPathsStillRefused(r, src); why != "" {
			return SyncPathsAnswer{Rule: syncPathsRefused, Text: "there is no other place to move it to, and " + why + "; rename it, or the scan root or area above it"}
		}
	} else if why := syncPathsStillRefused(r, a.Dest); why != "" {
		return SyncPathsAnswer{Rule: syncPathsRefused, Text: "with its sprint taken out it would be " + base.ShownName(a.Dest) + ", where " + why +
			"; rename the file so that what is left of its name reads as no sprint, or declare the area it belongs in"}
	}
	return a
}

// syncPathsStillRefused is why the artifact-path check would not leave a file at p, "" where it would. It
// leaves one it calls a story with no sprint: the check looks for a sprint directory above stories/, and the
// migration may make it below.
func syncPathsStillRefused(r SyncPathsRules, p string) string {
	row := checks.ArtpathClassify(checks.ArtpathInput{Paths: []string{p}, Areas: r.Areas, ScanRoots: r.Roots, NotSprintIDs: r.NotSprint})[0]
	if row.Class == checks.ArtpathConforming || row.Class == checks.ArtpathStoryNoSprint {
		return ""
	}
	return "`" + checks.ArtpathVerb + "` answers " + row.Class + ": " + base.ShownName(row.Detail)
}

func syncPathsDecidePath(r SyncPathsRules, src string, h SyncPathsHeader) (a SyncPathsAnswer) {
	refuse := func(rule, format string, v ...any) SyncPathsAnswer {
		return SyncPathsAnswer{Rule: rule, Text: fmt.Sprintf(format, v...)}
	}
	unread := func() (SyncPathsAnswer, bool) {
		if h.Unread {
			no := refuse(syncPathsNoSprint, "a story under no sprint directory whose file could not be read, so the sprint its own header names is unknown")
			no.Unread = true
			return no, true
		}
		if h.Spoke && h.Sprint == "" {
			return refuse(syncPathsNoSprint, "a story under no sprint directory whose `**Sprint:**` line does not read as a sprint number. "+
				"Its name is not used instead: the number there can be an item's. Write the line as `**Sprint:** <N>`"), true
		}
		return a, false
	}
	dir, name := src[:strings.LastIndex(src, "/")+1], src[strings.LastIndex(src, "/")+1:]
	legacy := checks.ArtpathLegacyStory(src)
	scan := src
	if m := syncPathsStoryNumbers.FindStringSubmatch(name); legacy && m != nil {
		// `story-<A>-<B>`: A is the sprint only where the file's own header names no other.
		if no, bad := unread(); bad {
			return no
		}
		// The number is counted as it is spelled, so that `007` in the name beside `7` elsewhere in the
		// path is two sprints; only a header that names another sprint takes its place.
		canon, n := syncPathsCanon(m[1]), m[1]
		spelled := dir + "story-s" + m[1] + strings.TrimPrefix(name, "story-"+m[1])
		switch {
		case h.Sprint != "" && h.Sprint != canon:
			if hits := syncPathsSprints(r.NotSprint, spelled); canon == "" && len(hits) > 1 {
				return refuse(syncPathsAmbiguous, "the path names %d different sprints (%s), and which one owns it cannot be derived. "+
					"An id that is no sprint is declared under `not-sprint-ids:` in the project's artifact-paths file", len(hits), strings.Join(hits, " "))
			}
			n, a.Sprint, a.Channel = h.Sprint, h.Sprint, "header>name"
		case canon == "":
			return refuse(syncPathsNoSprint, "a story under no sprint directory whose leading number, %s, is no sprint number, and which has no `**Sprint:** <N>` line. Add one", m[1])
		}
		scan = dir + "story-s" + n + strings.TrimPrefix(name, "story-"+m[1])
	}
	hits := syncPathsSprints(r.NotSprint, scan)
	if len(hits) == 0 {
		if !legacy {
			return SyncPathsAnswer{}
		}
		scan = src
		if no, bad := unread(); bad {
			return no
		}
		a.Sprint, a.Channel = h.Sprint, "header"
		if a.Sprint == "" {
			a.Sprint, a.Channel = syncPathsSubject(name), "basename"
		}
		if a.Sprint == "" {
			return refuse(syncPathsNoSprint, "a story under no sprint directory: neither its name nor a `**Sprint:** <N>` line gives a sprint number. Add the line, or rename it `story-<sprint>-<index>-<slug>.md`")
		}
		hits = []string{a.Sprint}
	}
	if len(hits) > 1 {
		return refuse(syncPathsAmbiguous, "the path names %d different sprints (%s), and which one owns it cannot be derived. "+
			"An id that is no sprint is declared under `not-sprint-ids:` in the project's artifact-paths file", len(hits), strings.Join(hits, " "))
	}

	area, prefix := "", ""
	for _, d := range r.Areas {
		if len(d) > len(area) && strings.HasPrefix(src, d+"/") {
			area, prefix = d, d
		}
	}
	if area == "" {
		for _, root := range r.Roots {
			rest, under := strings.CutPrefix(src, root+"/")
			if !under {
				continue
			}
			area, prefix, a.Inferred = root, root, true
			first, _, deeper := strings.Cut(rest, "/")
			if deeper && !strings.Contains(root, "/") {
				// The root holds areas: its next directory is one, less any token of its own.
				kept, _ := syncPathsStrip(r.NotSprint, first)
				if kept == "" {
					return refuse(syncPathsNoArea, "`%s/%s` is a sprint directory directly under a scan root that is no area, so there is no area to put `s<N>/` in. Declare the area it belongs in, or move it under one", root, first)
				}
				area, prefix = root+"/"+kept, root+"/"+first
			}
			break
		}
	}
	if area == "" {
		return refuse(syncPathsNoArea, "it lies under no declared area and under no scan root as written, so there is no area to put `s<N>/` in")
	}
	rel := strings.TrimPrefix(scan, prefix+"/")
	if area == syncPathsHome {
		area, a.Inferred = syncPathsArchive, false
		rel = rel[strings.LastIndex(rel, "/")+1:]
	}

	// A file already in a sprint directory keeps that directory's spelling; a new one has no leading zero.
	n := hits[0]
	if first, _, deeper := strings.Cut(rel, "/"); !deeper || first != "s"+n {
		if n = strings.TrimLeft(n, "0"); n == "" {
			n = "0"
		}
	}
	a.Area = area
	a.Dest = area + "/s" + n + "/" + syncPathsRebuild(r.NotSprint, area[strings.LastIndex(area, "/")+1:], rel)
	if a.Dest == src {
		return SyncPathsAnswer{}
	}
	return a
}

// syncPathsRebuild is a path below its area with every token taken out. A directory that was only the
// sprint goes; a file that was takes the name of what held it, which then is no directory any more.
func syncPathsRebuild(ids []string, holder, rel string) string {
	parts := strings.Split(rel, "/")
	out := ""
	for _, c := range parts[:len(parts)-1] {
		s, found := syncPathsStrip(ids, c)
		if found && syncPathsNameless(s) {
			continue
		}
		out, holder = out+s+"/", s
	}
	last := parts[len(parts)-1]
	s, found := syncPathsStrip(ids, last)
	if found && syncPathsNamelessFile(last, s) {
		s = holder + s
		out = strings.TrimSuffix(out, holder+"/")
	}
	return out + s
}

// syncPathsCollide takes out every move whose destination another move needs too: the same path, or a path
// below it. folds: the volume takes two names that differ in letter case as one.
func syncPathsCollide(moves []SyncPathsMove, folds bool) (kept []SyncPathsMove, refused []base.Finding) {
	key := func(p string) string {
		if folds {
			return syncPathsLower(p)
		}
		return p
	}
	at := map[string][]string{} // destination -> the sources that map to it
	for _, m := range moves {
		at[key(m.Dest)] = append(at[key(m.Dest)], m.Src)
	}
	crossed := map[string][]string{} // destination -> sources whose destination lies above or below it
	for _, m := range moves {
		k := key(m.Dest)
		for up := syncPathsParent(k); up != ""; up = syncPathsParent(up) {
			if len(at[up]) > 0 {
				crossed[k] = append(crossed[k], at[up]...)
				crossed[up] = append(crossed[up], m.Src)
			}
		}
	}
	for _, m := range moves {
		k := key(m.Dest)
		if with := append(append([]string(nil), at[k]...), crossed[k]...); len(with) > 1 {
			refused = append(refused, base.Finding{Rule: syncPathsCollision, Path: base.ShownName(m.Src),
				Text: fmt.Sprintf("its destination %s is wanted by more than one file: %s; decide which is the artifact", base.ShownName(m.Dest), strings.Join(strategyShown(with), " "))})
			continue
		}
		kept = append(kept, m)
	}
	return kept, refused
}

// syncPathsNotAFile is said of a source that is no regular file and has the place dest.
func syncPathsNotAFile(dest string) string {
	return "no regular file is there (a link, a submodule or nothing), and only a file is moved; move it by hand to " + base.ShownName(dest) + ", a link with its target put right"
}

// syncPathsParent is the path above p, "" at the top.
func syncPathsParent(p string) string {
	if at := strings.LastIndex(p, "/"); at >= 0 {
		return p[:at]
	}
	return ""
}

// syncPathsLower lowers the letters A to Z and nothing else.
func syncPathsLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// syncPathsFlip turns the case of every letter A to Z.
func syncPathsFlip(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			b[i] = c ^ 0x20
		}
	}
	return string(b)
}

// syncPathsSpelled picks the listed name a path component leads to: itself, or the one name that differs
// from it in letter case alone.
func syncPathsSpelled(names []string, component string) (string, bool) {
	found := ""
	for _, n := range names {
		if n == component {
			return n, true
		}
		if syncPathsLower(n) == syncPathsLower(component) {
			if found != "" {
				return "", false
			}
			found = n
		}
	}
	return found, found != ""
}

func syncPathsRecords(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

// syncPathsEntry is one file as the index holds it.
type syncPathsEntry struct {
	Mode, Blob string
}

// syncPathsEntries reads `ls-files -s -z`. A path in a merge conflict is left out: it has no one entry.
func syncPathsEntries(out []byte) (map[string]syncPathsEntry, error) {
	got := map[string]syncPathsEntry{}
	for _, rec := range syncPathsRecords(out) {
		meta, p, ok := strings.Cut(rec, "\t")
		f := strings.Split(meta, " ")
		if !ok || len(f) != 3 {
			return nil, fmt.Errorf("the index listing holds a line that is no entry: %q", rec)
		}
		if f[2] == "0" {
			got[p] = syncPathsEntry{Mode: f[0], Blob: f[1]}
		}
	}
	return got, nil
}

// syncPathsMoved is a file that was renamed, with the index entry its source had.
type syncPathsMoved struct {
	SyncPathsMove
	Entry    syncPathsEntry
	CaseOnly bool // both names lead to the one file
}

// syncPathsIndexInfo is the input of `update-index -z --index-info`: each source out, its own entry in
// under the destination. prefix is the root's place inside the work tree.
func syncPathsIndexInfo(prefix string, moved []syncPathsMoved) []byte {
	var b strings.Builder
	for _, m := range moved {
		fmt.Fprintf(&b, "0 %s\t%s%s\x00%s %s 0\t%s%s\x00", strings.Repeat("0", len(m.Entry.Blob)), prefix, m.Src,
			m.Entry.Mode, m.Entry.Blob, prefix, m.Dest)
	}
	return []byte(b.String())
}

// syncPathsStaged: the index holds the move, the source gone and its own entry at the destination.
func syncPathsStaged(index map[string]syncPathsEntry, m syncPathsMoved) bool {
	_, still := index[m.Src]
	at, there := index[m.Dest]
	return !still && there && at == m.Entry
}

// syncPathsPrefix reads `rev-parse --is-inside-work-tree --show-prefix`: the root's place inside the work
// tree, "" at its top.
func syncPathsPrefix(out []byte) (string, bool) {
	rest, ok := strings.CutPrefix(string(out), "true\n")
	return strings.TrimSuffix(rest, "\n"), ok
}
