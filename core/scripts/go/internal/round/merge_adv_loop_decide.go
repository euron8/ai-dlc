package round

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/shard"
)

// mergeAdvLoopShard is one shard as the merge reads it, in merge order: the parts, then the cross shards.
type mergeAdvLoopShard struct {
	Key, Path string
	Data      []byte
	Parsed    MergeAdvParsed
	ModTime   time.Time
	Marked    bool
	MarkerN   string       // the count its completion marker declares
	Twice     []prov.Clash // the keys its header gives with two values
	ID        string       // the dispatch that wrote it, "" when no row says
}

// mergeAdvLoopSum is what the shards add up to.
type mergeAdvLoopSum struct {
	Critical, Prior, Major, Underived, Minor int64

	Divergent   bool   // a shard declares the divergence itself
	Earliest    string // the first start, as its shard spells it
	earliestKey string
	IDs         string // ` <key>=<id>` for each shard
	ids         []string
	Role        map[string]string // skill, mode and lead_role
	Resolves    string
	ResolvesSet bool
	CrossID     string // of the first cross shard
	Artifact    string // as the first cross shard names it
	ShaList     string // files: ` <stem>@<sha>` for each story
	WallList    string // document: ` <key>=<invoked_at>/<when it was last written>` for each shard
	Body        strings.Builder
	Bounds      []mergeAdvBoundShard
}

// mergeAdvLoopMarks refuses a set of which some shards are finished and some are not.
func mergeAdvLoopMarks(shards []mergeAdvLoopShard, dir string) (marked []string, stop *mergeAdvMainStop) {
	var open *mergeAdvLoopShard
	for i := range shards {
		if shards[i].Marked {
			marked = append(marked, shards[i].Path)
		} else if open == nil {
			open = &shards[i]
		}
	}
	if len(marked) == 0 || open == nil {
		return marked, nil
	}
	return nil, mergeAdvMainRefused([]mergeAdvMainRefusal{{open.Key, open.Path + " does not end in '" + mergeAdvHdrMarker + "' while another shard in " + dir + " does; that shard is unfinished (its last non-blank line must be '" + mergeAdvHdrMarker + "<step> <adversary> <shard>')"}})
}

// mergeAdvLoopHeader takes a shard's header: its counts, its start, its dispatch and what it ran as. A
// refusal ends the shard.
func mergeAdvLoopHeader(sum *mergeAdvLoopSum, s mergeAdvLoopShard, axis, writes string) (v mergeAdvHdrValues, refusal string) {
	if v, refusal = mergeAdvHdrCore(s.Parsed, s.Path, axis); refusal != "" {
		return v, refusal
	}
	if refusal = mergeAdvHdrTwice(s.Path, s.Twice); refusal != "" {
		return v, refusal
	}
	sum.Divergent = sum.Divergent || v.Divergent
	if key := ConvAtKey(v.InvokedAt); sum.Earliest == "" || key < sum.earliestKey {
		sum.Earliest, sum.earliestKey = v.InvokedAt, key
	}
	if s.ID == "" {
		return v, s.Path + " has no row in " + writes + "; a shard written with Bash (or by the lead) has no harness record of its writer, so its dispatch id cannot be derived -- the adversary writes its shard with Write or Edit"
	}
	if self, _ := s.Parsed.Field("tool_use_id"); mergeAdvLoopID.MatchString(self) && self != s.ID {
		return v, fmt.Sprintf("%s self-reports tool_use_id %s, but the harness records derive %s for the dispatch that wrote it; the shard's id was written by someone else", s.Path, self, s.ID)
	}
	if slices.Contains(sum.ids, s.ID) {
		return v, s.Path + " repeats tool_use_id " + s.ID + " of another shard; one dispatch delivered twice"
	}
	sum.ids = append(sum.ids, s.ID)
	sum.IDs += " " + s.Key + "=" + s.ID
	sum.Bounds = append(sum.Bounds, mergeAdvBoundShard{s.Key, s.Path, v.InvokedAt, s.ID})
	for _, key := range mergeAdvHdrRoleKeys {
		value, refusal := mergeAdvHdrRole(s.Parsed, s.Path, key, axis)
		if refusal != "" {
			return v, refusal
		}
		if have := sum.Role[key]; have != "" && have != value {
			return v, fmt.Sprintf("%s declares %s '%s' where another shard declares '%s'", s.Path, key, value, have)
		}
		if sum.Role == nil {
			sum.Role = map[string]string{}
		}
		sum.Role[key] = value
	}
	return v, mergeAdvHdrUnfilled(s.Parsed, s.Path)
}

var mergeAdvLoopID = regexp.MustCompile(ConvDispatchIDPattern)

// mergeAdvLoopResolves keeps the first record of a divergence a shard names. ask: another record was named,
// and same must say whether the two are one.
func mergeAdvLoopResolves(sum *mergeAdvLoopSum, s mergeAdvLoopShard) (value string, ask bool) {
	value, _ = s.Parsed.Field("resolves_divergence")
	if value == "" || sum.ResolvesSet {
		return value, value != "" && value != sum.Resolves
	}
	sum.Resolves, sum.ResolvesSet = value, true
	return value, false
}

func mergeAdvLoopResolvesText(s mergeAdvLoopShard) string {
	return s.Path + " resolves_divergence disagrees with another shard"
}

// mergeAdvLoopDocument holds a document's shard to the document's bytes and name. at is the file its artifact
// resolves to, "" for none.
func mergeAdvLoopDocument(s mergeAdvLoopShard, document, sha, at string) string {
	have, _ := s.Parsed.Field("artifact_sha")
	artifact, _ := s.Parsed.Field("artifact")
	switch {
	case have != sha:
		return fmt.Sprintf("%s notarizes %s but %s is %s on disk; the shard reviewed other bytes", s.Path, mergeAdvHdrOr(have, "<none>"), document, sha)
	case artifact == "":
		return s.Path + " declares no artifact; a section shard names the document it reviewed"
	case at != document:
		return fmt.Sprintf("%s names artifact '%s', which resolves to %s, not --document %s; the shard reviewed another file", s.Path, artifact, mergeAdvHdrOr(at, "nothing"), document)
	}
	return ""
}

// mergeAdvLoopArtifact takes what a shard said it reviewed, once that has been found true. first is the key of
// the first cross shard, whose dispatch and artifact the pass carries.
func mergeAdvLoopArtifact(sum *mergeAdvLoopSum, m mergeAdvMapped, s mergeAdvLoopShard, first, invokedAt string, got mergeAdvSubjFound) string {
	if s.Key == first {
		sum.CrossID, sum.Artifact = s.ID, got.Artifact
	}
	switch {
	case m.Mode == mergeAdvDeriveDocument:
		sum.WallList += " " + s.Key + "=" + invokedAt + "/" + s.ModTime.UTC().Format("2006-01-02T15:04:05Z")
	case m.Mode == mergeAdvDeriveSubject:
	case !mergeAdvSetIsCross(s.Key):
		sum.ShaList += mergeAdvLoopPair(got.Story, got.SHA256)
	case got.Artifact != sum.Artifact:
		return fmt.Sprintf("%s (cross-story) names artifact '%s' where %s names '%s'", s.Path, got.Artifact, first, sum.Artifact)
	}
	return ""
}

// mergeAdvLoopPair is a story in the artifact_sha list.
func mergeAdvLoopPair(name, sha string) string {
	return " " + strings.TrimSuffix(name, ".md") + mergeAdvMapPair + sha
}

var mergeAdvLoopCited = regexp.MustCompile(`^[0-9]+(,[0-9]+)*$`)

// mergeAdvLoopCites is the ordinals a finding cites, each once, as the map spells them.
func mergeAdvLoopCites(m mergeAdvMapped, path string, f MergeAdvFinding) (cited []string, refusal string) {
	if refusal = mergeAdvSubjCite(path, f, m.Cite()); refusal != "" {
		return nil, refusal
	}
	if !mergeAdvLoopCited.MatchString(f.Cited) {
		return nil, fmt.Sprintf("%s:%d %s: '%s' is not <ordinal>[, <ordinal>...]", path, f.Line, m.Cite(), mergeAdvHdrOr(f.Cited, "-"))
	}
	for _, c := range strings.Split(f.Cited, ",") {
		o := m.Ordinal(c)
		if o == "" {
			return nil, fmt.Sprintf("%s:%d cites ordinal %s, outside 1..%d", path, f.Line, c, len(m.Rows))
		}
		cited = mergeAdvJoinAdd(cited, o)
	}
	return cited, ""
}

// mergeAdvLoopFinding holds one finding to the shard that may report it: a part's shard cites its own ordinal
// alone, a cross shard two or more. A cross finding is refused only when the shard of the group that owns it
// carries a finding over the same ordinals: the one finding would be counted twice.
func mergeAdvLoopFinding(m mergeAdvMapped, s mergeAdvLoopShard, f MergeAdvFinding, set mergeAdvSetFound, data func(key string) []byte) string {
	cited, refusal := mergeAdvLoopCites(m, s.Path, f)
	if refusal != "" {
		return refusal
	}
	text := strings.Join(cited, " ")
	at := fmt.Sprintf("%s:%d", s.Path, f.Line)
	if !mergeAdvSetIsCross(s.Key) {
		if len(cited) != 1 || cited[0] != s.Key {
			return fmt.Sprintf("%s (shard %s) cites %s; a per-ordinal shard reports only findings citing its own ordinal alone", at, s.Key, text)
		}
		return ""
	}
	if len(cited) < 2 {
		n := m.Noun()
		return fmt.Sprintf("%s (cross-%s shard) cites only %s; a cross-%s finding cites two or more ordinals, a single-%s one belongs to that %s shard", at, n, text, n, n, n)
	}
	var numbers []int
	for _, c := range cited {
		n, _ := strconv.Atoi(c) // the map's own spelling
		numbers = append(numbers, n)
	}
	command := mergeCommand(shard.PartCrossOwnerVerb, strconv.Itoa(len(m.Rows)))
	group, err := shard.PartCrossOwner(len(m.Rows), numbers)
	if err != nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		return command + " on " + text + " failed: " + first
	}
	owner := mergeAdvSetCross
	if set.Cross[0] != mergeAdvSetCross {
		owner = fmt.Sprintf("%s-%d", mergeAdvSetCross, group)
	}
	if owner != s.Key && mergeAdvLoopSameSet(data(owner), m.Cite(), numbers) {
		return fmt.Sprintf("%s (%s) cites %s, a finding owned by %s (%s), whose shard carries the identical set; one finding is reported once, or the summed counts depend on the cover", at, s.Key, text, owner, mergeCommand(shard.PartCrossOwnerVerb))
	}
	return ""
}

// mergeAdvLoopSameSet: a citation line under a shard's findings names exactly these ordinals. Order, padding,
// repeats and any word that is no number are not read.
func mergeAdvLoopSameSet(data []byte, cite string, want []int) bool {
	var spelled []string
	for _, n := range want {
		spelled = append(spelled, strconv.Itoa(n))
	}
	fence, in := "", false
	for _, line := range mergeAdvLines(data) {
		bare := strings.TrimLeft(line, " \t")
		if fence != "" {
			run := strings.TrimRight(bare, " \t")
			if mergeAdvFenceEnd.MatchString(line) && run[0] == fence[0] && len(run) >= len(fence) {
				fence = ""
			}
			continue
		}
		if mergeAdvFenceStart.MatchString(line) {
			fence = mergeAdvFenceRun.FindString(bare)
			continue
		}
		if strings.HasPrefix(line, "## ") {
			in = mergeAdvFindings.MatchString(line)
			continue
		}
		value, isCite := strings.CutPrefix(line, cite+":")
		if !in || !isCite {
			continue
		}
		var got []string
		for _, word := range strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
			if convDigits(word) {
				got = mergeAdvJoinAdd(got, mergeAdvNumber(word))
			}
		}
		if len(got) == len(spelled) && !slices.ContainsFunc(got, func(g string) bool { return !slices.Contains(spelled, g) }) {
			return true
		}
	}
	return false
}

// mergeAdvLoopClose is what a shard's own numbers and ids are refused for, once its findings are placed.
func mergeAdvLoopClose(s mergeAdvLoopShard, v mergeAdvHdrValues, axis string) (refusals []string) {
	for _, r := range []string{
		mergeAdvHdrCounts(s.Parsed, s.Path, v),
		mergeAdvKeysReserved(s.Parsed, s.Path),
		mergeAdvKeysIDs(s.Parsed, s.Path, axis),
		mergeAdvHdrMarkerCount(s.Parsed, s.Path, s.MarkerN),
	} {
		if r != "" {
			refusals = append(refusals, r)
		}
	}
	return refusals
}

// mergeAdvLoopAdd adds a shard's counts and its text.
func mergeAdvLoopAdd(sum *mergeAdvLoopSum, m mergeAdvMapped, s mergeAdvLoopShard, v mergeAdvHdrValues, groups []shard.PartCrossGroup) (refusal string) {
	if !v.Minor.Fits || sum.Minor > math.MaxInt64-v.Minor.N {
		refusal = fmt.Sprintf("%s declares findings_minor=%s, more than can be summed", s.Path, v.Minor.Text)
	}
	sum.Critical += v.Critical.N
	sum.Prior += v.PriorScope.N
	sum.Major += v.Major.N
	sum.Underived += v.Underived.N
	sum.Minor += v.Minor.N
	fmt.Fprintf(&sum.Body, "\n## Shard: %s\n\n", mergeAdvLoopHeading(m.Noun(), s.Key, groups))
	scan := prov.BlockScan()
	for _, line := range mergeAdvLines(s.Data) {
		if scan.Next(line) == prov.Outside && !strings.HasPrefix(line, mergeAdvHdrMarker) {
			sum.Body.WriteString(line + "\n")
		}
	}
	return refusal
}

// mergeAdvLoopHeading names a shard over its text: `story 01`, `cross-story`, or `cross-story group 2 (1,3)`.
func mergeAdvLoopHeading(noun, key string, groups []shard.PartCrossGroup) string {
	if !mergeAdvSetIsCross(key) {
		return noun + " " + key
	}
	head := mergeAdvSetCross + "-" + noun
	for _, g := range groups {
		if key == fmt.Sprintf("%s-%d", mergeAdvSetCross, g.Number) {
			_, ordinals, _ := strings.Cut(g.Line(), "\t")
			head += fmt.Sprintf(" group %d (%s)", g.Number, ordinals)
		}
	}
	return head
}
