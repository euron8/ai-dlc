package round

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
	"ai-dlc/internal/steer"
)

// What a resolution record says and whether it resolves the pass it names. Every reason below ends in the one
// instruction that lifts it.

const (
	convPending       = "PENDING" // the one unfilled value of an after field
	convCutSpanFloor  = 20        // the least length, in bytes, of a quoted span that shows a cut
	convFixOneRecord  = "Fix: name the record written for this pass, or write one"
	convFixAuthorized = "Fix: write `operator_authorization: <ISO 8601 UTC time> | \"<the operator's words, at least 12 characters>\"`, or `timed_decision: DP-<sprint>-<n>` when the decision proceeded on its timer"
)

// convRecordFacts is a record's fields as its block writes them.
type convRecordFacts struct {
	Resolves, Kind, Delta, Auth, Archive, Artifact string
	Timed                                          string // the decision id, blanks and backticks dropped
	ShaBefore, ShaAfter                            string // the keys of the two artifact shas
	RawBefore                                      string // the before sha as written
	RawAfter, RawBytesAfter                        string // the two after fields without the blanks they end in
	RawArtifact                                    string // the artifact field as written
	BytesBefore, BytesAfter                        string // their digits
	Options, Recommended                           string
}

func convTimedID(data []byte) string {
	return convKeep(convRecordField(data, "timed_decision"), func(c byte) bool { return c != '`' && !base.IsSpaceC(c) })
}

// convTimedSeen is the decision id another record carries, as a second citer is looked for: every byte outside
// printable ASCII is dropped with the blanks and backticks, so no such byte hides a second use of one decision.
func convTimedSeen(data []byte) string {
	return convKeep(convRecordField(data, "timed_decision"), func(c byte) bool { return c > ' ' && c < 0x7f && c != '`' })
}

func convRecordFactsOf(data []byte) convRecordFacts {
	get := func(key string) string { return convRecordField(data, key) }
	f := convRecordFacts{
		Resolves: get("resolves"), Kind: get("resolution"), Delta: get("scope_delta"), Auth: get("operator_authorization"),
		Archive: get("archive"), Artifact: convFirstWord(get("artifact")), Timed: convTimedID(data),
		RawAfter: base.TrimRightSpaceC(get("artifact_sha_after")), RawBytesAfter: base.TrimRightSpaceC(get("artifact_bytes_after")),
		BytesBefore: convOnlyDigits(get("artifact_bytes_before")),
		Options:     get("options_presented"), Recommended: get("recommended_option"),
	}
	f.RawBefore, f.RawArtifact = get("artifact_sha_before"), get("artifact")
	f.ShaBefore, f.ShaAfter = convShaKey(f.RawBefore), convShaKey(f.RawAfter)
	f.BytesAfter = convOnlyDigits(f.RawBytesAfter)
	return f
}

// convFirstWord is a value up to its first blank.
func convFirstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if base.IsSpaceC(s[i]) {
			return s[:i]
		}
	}
	return s
}

func convKindKnown(kind string) bool {
	for _, k := range convKinds {
		if k == kind {
			return true
		}
	}
	return false
}

func (f convRecordFacts) shaPending() bool   { return strings.HasPrefix(f.RawAfter, convPending) }
func (f convRecordFacts) bytesPending() bool { return strings.HasPrefix(f.RawBytesAfter, convPending) }

// moved says whether the record names other bytes after than before; an unfilled after names none of them.
func (f convRecordFacts) moved() bool {
	return f.shaPending() || (f.ShaAfter != "" && f.ShaAfter != f.ShaBefore)
}

// convResolvesName is the name of the pass a `resolves:` value gives, whatever slashes it ends in.
func convResolvesName(v string) string { return convBase(strings.TrimRight(v, "/")) }

// convRecordOdd says which value of a record is read one way in one locale and another way in another; "" for none.
func convRecordOdd(f convRecordFacts) string {
	bad := ""
	switch {
	case convShaOdd(f.RawBefore):
		bad = "`artifact_sha_before` holds a character outside ASCII"
	case convShaOdd(f.RawAfter):
		bad = "`artifact_sha_after` holds a character outside ASCII"
	case !convASCII(f.Timed):
		bad = "`timed_decision` holds a character outside ASCII"
	case convWideBlank(f.RawArtifact):
		bad = "`artifact` holds a blank that is no plain space"
	default:
		return ""
	}
	return "its " + bad + ". Fix: write the line again as plain text."
}

// convKindPattern says whether a kind that is none of the kinds, read as a pattern or as the options of a search,
// may match one.
func convKindPattern(kind string) bool {
	if strings.HasPrefix(kind, "-") || strings.ContainsAny(kind, `[\`) {
		return true
	}
	if !strings.ContainsAny(kind, ".*^$") {
		return false
	}
	p, err := regexp.Compile("^(?:" + kind + ")$")
	for _, k := range convKinds {
		if err != nil || p.MatchString(k) {
			return true
		}
	}
	return false
}

func convKindRefused(kind string) string {
	why := "which is not a resolution kind"
	if kind == "FREEZE_"+"SCOPE" {
		why = "and freezing text already reviewed leaves its CRITICALs in it"
	}
	return fmt.Sprintf("it declares `resolution: %s`, %s. Fix: resolve it as one of %s.", convOr(kind, "<none>"), why, strings.Join(convKinds, " "))
}

// convRecordBound says why a record is not one for pass idx: it resolves another pass, its kind is none of the
// kinds, or it starts from bytes that pass did not review. "" when it is.
func convRecordBound(f convRecordFacts, passes []convPass, idx int) string {
	div := convBase(passes[idx].File)
	switch {
	case f.Resolves == "" || convResolvesName(f.Resolves) != div:
		return fmt.Sprintf("it resolves '%s', not %s. %s.", convOr(f.Resolves, "<none>"), div, convFixOneRecord)
	case !convKindKnown(f.Kind) && !convKindPattern(f.Kind):
		return convKindRefused(f.Kind)
	case passes[idx].Sha != "" && f.ShaBefore != passes[idx].Sha:
		return fmt.Sprintf("it declares artifact_sha_before=%s, and %s reviewed %s. Fix: write the sha that pass notarized as artifact_sha_before, or resolve the pass that reviewed the bytes the record starts from.", convOr(f.ShaBefore, "<none>"), div, passes[idx].Sha)
	}
	return ""
}

// convSpanOwed says whether a CUT_SCOPE record must show its cut by a quoted span: its byte counts do not show
// a fall. While the after count is unfilled only an absent before count asks for the span.
func convSpanOwed(f convRecordFacts) bool {
	if f.Kind != "CUT_SCOPE" {
		return false
	}
	if f.BytesBefore == "" {
		return true
	}
	return !f.bytesPending() && (f.BytesAfter == "" || !convNumLess(f.BytesAfter, f.BytesBefore))
}

var convSpecMoves = regexp.MustCompile(`CAP-[0-9]+|FR-S[0-9]+-[0-9]+`)

// convRecordKind says why a record does not show what its kind claims; "" when it does. cut is "" or why no
// removed span was shown, read only when convSpanOwed; archived says the archive directory exists.
func convRecordKind(f convRecordFacts, passes []convPass, idx int, cut string, archived bool) string {
	noDelta := f.Delta == ""
	shas := fmt.Sprintf("(artifact_sha_before=%s, artifact_sha_after=%s)", convOr(f.ShaBefore, "<none>"), convOr(f.ShaAfter, "<none>"))
	switch f.Kind {
	case "CUT_SCOPE":
		if convSpanOwed(f) && cut != "" {
			return convCutRefused(f, cut)
		}
		if noDelta {
			return "it declares CUT_SCOPE with no `scope_delta:`. Fix: name there what was removed."
		}
	case "REVERT_REPAIR":
		if f.shaPending() || convReviewedBefore(passes, idx, f.ShaAfter) {
			return ""
		}
		fix := "restore the bytes an earlier pass reviewed and write that pass's artifact_sha"
		if idx == len(passes)-1 {
			fix = convMadeRevert
		}
		return fmt.Sprintf("it declares REVERT_REPAIR and artifact_sha_after=%s is the sha of no pass before %s. Fix: %s.", convOr(f.ShaAfter, "<none>"), convBase(passes[idx].File), fix)
	case "CHANGE_APPROACH", "RESTART_CYCLE":
		switch {
		case !f.moved():
			return fmt.Sprintf("it declares %s and the artifact did not change %s. Fix: change what is under review, then write the new sha.", f.Kind, shas)
		case noDelta:
			return fmt.Sprintf("it declares %s with no `scope_delta:`. Fix: say there what changed.", f.Kind)
		case f.Auth == "" && f.Timed == "":
			return fmt.Sprintf("it declares %s with no authorization. %s.", f.Kind, convFixAuthorized)
		case f.Kind == "RESTART_CYCLE" && (f.Archive == "" || !archived):
			return fmt.Sprintf("it declares RESTART_CYCLE and its archive directory (%s) does not exist. Fix: move the abandoned passes to a directory and name it in `archive:`.", convOr(f.Archive, "<none>"))
		}
	case "REOPEN_AFTER_MET":
		switch {
		case !f.moved():
			return fmt.Sprintf("it declares REOPEN_AFTER_MET and the artifact did not change %s. Fix: write the sha of the amended bytes, or drop the record when nothing was amended.", shas)
		case noDelta:
			return "it declares REOPEN_AFTER_MET with no `scope_delta:`. Fix: name there what moved."
		case convBase(f.Artifact) == "SPEC"+".md" && !convSpecMoves.MatchString(f.Delta):
			return fmt.Sprintf("it re-opens the spec and its scope_delta names no CAP-<n> and no FR-S<N>-<n> ('%s'). Fix: name there the capability or requirement that moved.", f.Delta)
		}
	}
	return ""
}

// convCutUncounted says whether a cut's bytes cannot be compared because one of the two counts is too large.
func convCutUncounted(f convRecordFacts) bool {
	return f.BytesBefore != "" && f.BytesAfter != "" && (convNumHuge(f.BytesBefore) || convNumHuge(f.BytesAfter))
}

func convCutRefused(f convRecordFacts, cut string) string {
	return fmt.Sprintf("it declares CUT_SCOPE and the artifact did not shrink (before=%s bytes, after=%s), and %s. Fix: remove scope so that the bytes fall, or quote in `scope_delta:` at least %d bytes of the text that was removed.", convOr(f.BytesBefore, "<none>"), convOr(f.BytesAfter, "<none>"), cut, convCutSpanFloor)
}

// convDeltaBlank says why a delta that a record's kind needs says nothing, though it is not empty; "" when it does.
func convDeltaBlank(f convRecordFacts) string {
	if f.Kind == "REVERT_REPAIR" || f.Delta == "" || strings.TrimLeftFunc(f.Delta, base.IsSpaceEither) != "" {
		return ""
	}
	return "its `scope_delta:` holds nothing but blanks. Fix: say there what changed."
}

// convReviewedBefore says whether a pass before idx reviewed the bytes of a sha key.
func convReviewedBefore(passes []convPass, idx int, sha string) bool {
	for i := 0; i < idx; i++ {
		if sha != "" && passes[i].Sha == sha {
			return true
		}
	}
	return false
}

// convQuoteShort says why a quote is too short to verify; "" when it is long enough.
func convQuoteShort(quote string) string {
	q := steer.QuoteNormal(quote)
	if n := steer.QuoteLength(q); n < steer.CiteFloor {
		return fmt.Sprintf("its operator_authorization quotes '%s' (%d characters once white space is collapsed), under the floor of %d. Fix: quote a longer span of the operator's message.", q, n, steer.CiteFloor)
	}
	return ""
}

// convQuotable says whether a record can quote some span of a message: one long enough, with no letter that convQuoteOdd
// refuses.
func convQuotable(words string) bool {
	spans := strings.FieldsFunc(words, func(c rune) bool { return convQuoteOdd(string(c)) != "" })
	return slices.ContainsFunc(spans, func(s string) bool { return convQuoteShort(s) == "" })
}

// convQuoteOdd says why a quote cannot be compared letter for letter; "" when it can: a letter outside a to z is
// compared as it stands, so a quote holds none that the comparison would change.
func convQuoteOdd(quote string) string {
	for _, c := range quote {
		alone := "x" + string(c) + "x"
		if got := steer.QuoteNormal(alone); c >= utf8.RuneSelf && got != alone && got != "x x" {
			return fmt.Sprintf("its operator_authorization quotes the letter %q, which is compared only as it is typed. Fix: quote the operator's words exactly as typed, a span without that letter.", c)
		}
	}
	return ""
}

// convMenu says why a record does not show that a choice was put to the operator; "" when it does: two options
// or more, and one of them recommended.
func convMenu(f convRecordFacts) string {
	if !convOptionsTwo(f.Options) {
		return fmt.Sprintf("it declares options_presented=%s; a choice needs two or more. Fix: put at least two worked-out options to the operator and record how many.", convOr(base.TrimRightSpaceC(f.Options), "<none>"))
	}
	if convNoOption(f.Recommended) {
		return fmt.Sprintf("it presents options and names no recommended one (recommended_option=%s). Fix: mark one option (Recommended) and name it in `recommended_option:`.", convOr(base.TrimRightSpaceC(f.Recommended), "<none>"))
	}
	return ""
}

// convMenuLoose says whether a record convMenu refuses would show a choice read loosely: every digit of its options
// taken as one number, and a recommendation that is `none` only when parentheses and plain quote marks are all that
// stands around the word. Such a record lifts nothing and counts as a release.
func convMenuLoose(f convRecordFacts) bool {
	v := convKeep(f.Recommended, func(c byte) bool { return !strings.ContainsRune(`()"'`, rune(c)) })
	word := convFirstToken(v, false)
	return convNumAtLeast(convOnlyDigits(f.Options), 2) && word != "[]" && !convNoWord(word)
}

// convOptionsTwo says whether a value holds a number that is two or more.
func convOptionsTwo(v string) bool {
	for i := 0; i < len(v); {
		j := i
		for j < len(v) && base.IsDigitC(v[j]) {
			j++
		}
		if convNumAtLeast(v[i:j], 2) {
			return true
		}
		i = j + 1
	}
	return false
}

// convNoOption says whether a recommendation names no option: it is empty, or its first word is one that means
// none. Brackets, quote marks and emphasis are not part of the word.
func convNoOption(v string) bool {
	for _, q := range []string{"\u201c", "\u201d", "\u2018", "\u2019", "(", ")", "[", "]", `"`, "'", "*", "_"} {
		v = strings.ReplaceAll(v, q, "")
	}
	return convNoWord(convFirstToken(v, true)) // each such word is ASCII, so the plain reading finds no more
}

// convNoWord says whether a recommendation's first word means none.
func convNoWord(word string) bool {
	switch word {
	case "", "none", "no", "nothing", "null", "nil", "unbadged", "tbd", "0", "n/a", "-":
		return true
	}
	return false
}

// convAfterIn is what the after-state of a sound record is judged on.
type convAfterIn struct {
	Full     bool
	F        convRecordFacts
	Resolved string // the name of the pass the record resolves
	Last     bool   // that pass is the last of the series
	Next     string // the pass after it, when it declares this record and carries an artifact sha; else ""
	NextDir  string
	NextSha  string
	Read     convMadeNext // what that pass read
}

// convAfterJudge says what is wrong with a record's after fields and the one instruction that lifts it; both ""
// when nothing is. The word PENDING stands for a repair not made yet: on CHANGE_APPROACH, CUT_SCOPE and
// REVERT_REPAIR, for the last pass, and never at the gate.
func convAfterJudge(in convAfterIn) (bad, fix string) {
	f := in.F
	var bads, fixes []string
	marker, now := false, in.NextSha
	if f.Kind == "REVERT_REPAIR" && in.Read.Back != "" {
		now = in.Read.Back // the form convRecordKind takes
	}
	for _, one := range []struct{ name, value, want string }{
		{"artifact_sha_after", f.RawAfter, convOr(now, "the sha256 of the repaired artifact on disk (shasum -a 256)")},
		{"artifact_bytes_after", f.RawBytesAfter, "the byte count of the repaired artifact on disk (wc -c)"},
	} {
		open := convTakesPending(f.Kind)
		switch {
		case !strings.HasPrefix(one.value, convPending):
			continue
		case one.value != convPending:
			marker = true
			bads = append(bads, fmt.Sprintf("%s reads '%s', and the only unfilled value is the word PENDING alone, on CHANGE_APPROACH, CUT_SCOPE and REVERT_REPAIR", one.name, one.value))
		case !open:
			bads = append(bads, fmt.Sprintf("%s reads PENDING, which %s does not take", one.name, f.Kind))
		case !in.Full && in.Last:
			continue
		default:
			bads = append(bads, one.name+" still reads PENDING")
		}
		fixes = append(fixes, "write "+one.name+": "+one.want)
	}
	// Unchanged bytes that the record writes in another form than that pass are no change.
	if len(bads) == 0 && in.Next != "" && (!in.Read.After || in.Read.Before && f.ShaAfter != in.NextSha) {
		bads = append(bads, fmt.Sprintf("artifact_sha_after is %s, and %s declares this record and reviewed %s", convOr(f.ShaAfter, "<none>"), in.Next, in.NextSha))
		fixes = append(fixes, "write artifact_sha_after: "+now)
	}
	if len(bads) == 0 {
		return "", ""
	}
	bad, fix = strings.Join(bads, "; "), strings.Join(fixes, "; ")
	const revert = "restore the bytes of the earlier pass being reverted to, write that pass's artifact_sha as artifact_sha_after and the byte count (wc -c) as artifact_bytes_after"
	switch {
	case in.Next != "":
		// A value copied from a pass that did not read the repaired bytes is never the fix: that pass goes aside.
		aside := "move " + in.Next + " out of " + in.NextDir + "/ into a subdirectory"
		again := "dispatch the verification pass under the next free pass number (`" + mergeCommand(shard.PartDirVerb, "<artifact>", "<M>") + "` names it)"
		restore := "restore the bytes of the pass whose sha artifact_sha_after names"
		if f.shaPending() {
			restore = revert
		}
		switch {
		case in.Read.Before:
			bad = fmt.Sprintf("%s declares this record and reviewed %s, which is its artifact_sha_before: that pass read the unrepaired bytes", in.Next, in.NextSha)
			fix = aside + ", repair the artifact, fill the after fields from disk, then " + again
			if f.Kind == "REVERT_REPAIR" {
				fix = aside + ", " + restore + ", then " + again
			}
		case f.Kind == "REVERT_REPAIR" && in.Read.Back == "":
			bad = fmt.Sprintf("%s declares this record and reviewed %s, which no pass before %s reviewed: that pass did not read the reverted bytes", in.Next, in.NextSha, in.Resolved)
			fix = aside + ", " + restore + ", then " + again
		}
	case f.Kind == "REVERT_REPAIR" && in.Last && !in.Full:
		fix = convMadeRevert
	case f.Kind == "REVERT_REPAIR":
		fix = revert
	case !in.Last:
	case f.Kind == "RESTART_CYCLE":
		fix = "move this series' pass files into the directory the record names in `archive:`, which ends the stop, and fill the after fields once the restarted artifact exists"
	case f.Kind == "REOPEN_AFTER_MET":
		fix = "write the sha256 (shasum -a 256) of the artifact on disk as artifact_sha_after and its byte count (wc -c) as artifact_bytes_after"
	case marker:
		fix = "write PENDING alone in both after fields when the repair has not run, or the sha256 (shasum -a 256) and the byte count (wc -c) of the artifact on disk when it has"
	}
	if in.Last {
		fix += "; do not write a second record"
	}
	return bad, fix
}

// convCollapse makes every run of blanks one space.
func convCollapse(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if !base.IsSpaceC(s[i]) {
			b = append(b, s[i])
		} else if len(b) == 0 || b[len(b)-1] != ' ' {
			b = append(b, ' ')
		}
	}
	return string(b)
}

// convDeltaText is a record's scope_delta as one line: from its key to the next key, however many lines.
func convDeltaText(data []byte) string {
	var b strings.Builder
	in, on := false, false
	for _, l := range mergeAdvLines(data) {
		if strings.Contains(l, convRecordOpen) {
			in = true
			continue
		}
		if strings.Contains(l, convRecordClose) {
			in = false
		}
		if !in {
			continue
		}
		if i := strings.IndexByte(l, ':'); i > 0 && convKeep(l[:i], convKeyByte) == l[:i] {
			on = l[:i] == "scope_delta"
			l = l[i+1:]
		}
		if on {
			b.WriteString(l + "\n")
		}
	}
	return convCollapse(b.String())
}

func convKeyByte(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') }

// convCutSpans are the spans a delta names as removed: each text between two double quotes or two backticks,
// at least convCutSpanFloor bytes long.
func convCutSpans(delta string) []string {
	s := strings.NewReplacer("\u201c", `"`, "\u201d", `"`).Replace(delta)
	var out []string
	for {
		i := strings.IndexAny(s, "`\"")
		if i < 0 {
			return out
		}
		q := s[i]
		s = s[i+1:]
		p := strings.IndexByte(s, q)
		if p < 0 {
			continue
		}
		v := strings.TrimSuffix(strings.TrimPrefix(s[:p], " "), " ")
		s = s[p+1:]
		if len(v) >= convCutSpanFloor {
			out = append(out, v)
		}
	}
}

// convCutPairs reads an artifact sha value as the files it names: each `<stem>=<sha256>` (or `@`), a bare
// sha256 as the stem `-`. The stem keeps its letters: it is a file's name. A word that names no sha256 is left out.
func convCutPairs(value string) []mergeAdvDerivePair {
	var out []mergeAdvDerivePair
	for _, t := range strings.Split(convCollapse(value), " ") {
		p := mergeAdvDerivePair{Stem: "-", Sha: base.LowerASCII(t)}
		if i := strings.IndexAny(t, "=@"); i > 0 {
			p = mergeAdvDerivePair{Stem: t[:i], Sha: base.LowerASCII(t[i+1:])}
		}
		if _, ok := record.MergeSnapshotPath("", p.Sha); ok {
			out = append(out, p)
		}
	}
	return out
}

// convSpanGone says whether one of the spans stands in one of the texts before and in none after.
func convSpanGone(spans, before, after []string) bool {
	holds := func(texts []string, span string) bool {
		for _, t := range texts {
			if strings.Contains(t, span) {
				return true
			}
		}
		return false
	}
	for _, s := range spans {
		if holds(before, s) && !holds(after, s) {
			return true
		}
	}
	return false
}

// convOneLine is a text with every control byte a space, so it can stand in one field of one line.
func convOneLine(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c < ' ' || c == 0x7f {
			b[i] = ' '
		}
	}
	return string(b)
}

// convSiblingRecord says whether a file name in a pass's directory is a resolution record's.
func convSiblingRecord(name string) bool {
	i := strings.Index(name, "-resolution-p")
	return i >= 0 && !strings.HasPrefix(name, ".") && strings.HasSuffix(name[i+len("-resolution-p"):], ".md")
}

func convHoldsBlank(s string) bool { return strings.ContainsAny(s, " \t\n") }

// convRecordUnusable says why a record found in a pass's directory resolves nothing whatever it holds: its path
// has a blank in it, or its name a pattern character. "" for neither.
func convRecordUnusable(path string) string {
	dir, name := convDir(path), convBase(path)
	switch {
	case convHoldsBlank(dir):
		return fmt.Sprintf("a record path may hold no blank, and its directory %s holds one. Fix: move the series out of %s to a path with no blank, or cite the record under such a path.", dir, dir)
	case convHoldsBlank(name):
		return "a record path may hold no blank. Fix: rename the record so its path holds no blank and cite it again."
	case strings.ContainsAny(name, "*?["):
		return "a record name may hold no pattern character. Fix: rename the record so its name holds none of * ? [ and cite it again."
	}
	return ""
}

// convReleaseList is the records of a directory as the releases are counted: one with a blank in its path is not
// counted, and one whose name is a pattern stands for the records the pattern matches, for itself when it matches
// none. So a record can be counted twice.
func convReleaseList(recs []string) []string {
	var out []string
	for _, rec := range recs {
		if convHoldsBlank(rec) {
			continue
		}
		found := false
		if strings.ContainsAny(convBase(rec), "*?[") {
			for _, other := range recs {
				if convNameMatches(convBase(rec), convBase(other)) {
					out, found = append(out, other), true
				}
			}
		}
		if !found {
			out = append(out, rec)
		}
	}
	return out
}

// convNameMatches says whether a name read as a pattern matches another. A `[` that opens no set is itself.
func convNameMatches(pattern, name string) bool {
	set := strings.ReplaceAll(pattern, "[!", "[^")
	ok, err := path.Match(set, name)
	if err != nil {
		ok, _ = path.Match(strings.ReplaceAll(pattern, "[", `\[`), name)
	}
	return ok
}

// convManifestFile is the path a subject manifest's first `file:` line for a stem gives, wherever that line
// stands; "" for none.
func convManifestFile(data []byte, stem string) string {
	for _, l := range mergeAdvLines(data) {
		var words []string
		for _, w := range strings.Split(strings.ReplaceAll(l, "\t", " "), " ") {
			if w != "" {
				words = append(words, w)
			}
		}
		if len(words) > 1 && words[0] == "file:" && words[1] == stem {
			return strings.Join(words[2:min(len(words), 3)], "")
		}
	}
	return ""
}

// convPassNamed is the index of the pass a record's `resolves:` names, -1 for none.
func convPassNamed(passes []convPass, resolves string) int {
	target := convResolvesName(resolves)
	for i, p := range passes {
		if target != "" && convBase(p.File) == target {
			return i
		}
	}
	return -1
}

// convPlain is a path that opens at the root with its `.` and `..` read as text: a link is not followed.
func convPlain(p string) string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, s)
		}
	}
	return "/" + strings.Join(out, "/")
}
