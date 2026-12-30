package round

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// The derived set: which parts of its map a pass after the first owes. A part is owed when it changed since
// the pass before, or when that pass left a CRITICAL or a MAJOR open on it. Every record that cannot be read
// as the rule needs it widens the set to the full map, with the reason; none narrows it.

// The three modes a pass is cut in: stories, one document, a sprint's subject files.
const (
	mergeAdvDeriveFiles    = "files"
	mergeAdvDeriveDocument = "document"
	mergeAdvDeriveSubject  = "subject"
)

// mergeAdvDeriveFilesFull is the full-width reason of every files-mode pass after the first.
const mergeAdvDeriveFilesFull = "files (stories) mode reviews the full map on every pass"

// mergeAdvDeriveNeedle stands between the artifact and the pass number in a pass file's name.
const mergeAdvDeriveNeedle = "-adversarial-p"

// mergeAdvDeriveSeps are the characters that may stand between a stem and its sha, or a key and its id.
var mergeAdvDeriveSeps = strings.Trim(shard.PartPairSep, "[]")

// errMergeAdvDeriveCounts is the answer when a pass header's counts cannot be summed: nothing is derived.
var errMergeAdvDeriveCounts = errors.New("the predecessor's finding counts cannot be summed")

// errMergeAdvDeriveParent is the answer when the era is asked for a series named with a step to a parent
// directory: a refusal, nothing is derived.
var errMergeAdvDeriveParent = errors.New("the series is named with a step to a parent directory; name the directory without one")

// mergeAdvDeriveParentStep says whether a name holds a step to a parent directory.
func mergeAdvDeriveParentStep(name string) bool {
	for _, step := range strings.Split(name, "/") {
		if step == ".." {
			return true
		}
	}
	return false
}

// mergeAdvDeriveStory is one row of the current files-mode source: a story file's name and its sha.
type mergeAdvDeriveStory struct{ Name, Sha string }

// mergeAdvDeriveIn is what the derivation is asked about: pass Pass of Artifact, whose map is Map.
type mergeAdvDeriveIn struct {
	Mode      string // mergeAdvDeriveFiles, mergeAdvDeriveDocument or mergeAdvDeriveSubject
	SprintDir string // physical
	Named     string // the sprint directory as the caller names it: the era is asked under this name
	Artifact  string
	Pass      int64
	Map       []string // the current shard ordinal map, one row a line
	PartSha   string   // document and subject: the current part_sha value
	PartRun   string   // document and subject: the current part_run value
	Label     string   // names the holder of the two values in a reason; "" is the current partition
	Stories   []mergeAdvDeriveStory
}

// mergeAdvDeriveOut is the derivation's answer. Pred "" is a first pass: nothing is derived. Full "" with a
// Pred is a narrowed set, Ordinals, which may be empty.
type mergeAdvDeriveOut struct {
	Pred     string   // the path of the pass before this one
	Full     string   // why the full map is owed
	Ordinals []string // the owed ordinals in map order, bare
}

// mergeAdvDeriveNumber is the number a text opens with, 0 for none, as the map's and the lists' ordinals are
// read.
func mergeAdvDeriveNumber(s string) float64 {
	n, _ := strconv.ParseFloat(mergeAdvDeriveLeadRE.FindString(strings.TrimLeft(s, " \t\n\v\f\r")), 64)
	return n
}

var mergeAdvDeriveLeadRE = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?`)

// mergeAdvDeriveBare prints an ordinal without its padding.
func mergeAdvDeriveBare(n float64) string {
	if n == float64(int64(n)) {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'g', 6, 64)
}

// mergeAdvDeriveCells splits a map row; a row always has a first and a second cell.
func mergeAdvDeriveCells(row string) (first, second string) {
	c := strings.SplitN(row, "\t", 3)
	if len(c) < 2 {
		return row, ""
	}
	return c[0], c[1]
}

// mergeAdvDeriveAllOrdinals is every ordinal of a map, bare, in its order.
func mergeAdvDeriveAllOrdinals(rows []string) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		o, _ := mergeAdvDeriveCells(r)
		out = append(out, mergeAdvDeriveBare(mergeAdvDeriveNumber(o)))
	}
	return out
}

// mergeAdvDeriveNameParts reads `<artifact>-adversarial-p<M>.md`: the artifact and the pass number.
func mergeAdvDeriveNameParts(name string) (artifact string, pass int64, ok bool) {
	artifact, num := name, name
	if i := strings.LastIndex(name, mergeAdvDeriveNeedle); i >= 0 {
		artifact, num = name[:i], name[i+len(mergeAdvDeriveNeedle):]
	}
	pass, ok = mergeAdvDerivePassNumber(strings.TrimSuffix(num, ".md"))
	return artifact, pass, ok
}

func mergeAdvDerivePassNumber(s string) (n int64, ok bool) {
	if !convDigits(s) {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		n = n*10 + int64(s[i]-'0')
	}
	return n, true
}

// mergeAdvDerivePass is one pass file of a series: its name and its number.
type mergeAdvDerivePass struct {
	Name string
	K    int64
}

// mergeAdvDeriveSeries picks an artifact's pass files out of a sorted directory listing.
func mergeAdvDeriveSeries(names []string, artifact string) []mergeAdvDerivePass {
	var out []mergeAdvDerivePass
	for _, n := range names {
		if !strings.HasPrefix(n, artifact+mergeAdvDeriveNeedle) || !strings.HasSuffix(n[len(artifact+mergeAdvDeriveNeedle):], ".md") {
			continue
		}
		num := strings.TrimSuffix(n[strings.LastIndex(n, mergeAdvDeriveNeedle)+len(mergeAdvDeriveNeedle):], ".md")
		if k, ok := mergeAdvDerivePassNumber(num); ok {
			out = append(out, mergeAdvDerivePass{n, k})
		}
	}
	return out
}

// mergeAdvDeriveFirst is the series' first pass, the lowest number; "" for a series with none.
func mergeAdvDeriveFirst(series []mergeAdvDerivePass) string {
	name, best := "", int64(-1)
	for _, p := range series {
		if best < 0 || p.K < best {
			name, best = p.Name, p.K
		}
	}
	return name
}

// mergeAdvDerivePredecessor is the pass before pass m: the highest number below m, which need not be m-1; ""
// for none.
func mergeAdvDerivePredecessor(series []mergeAdvDerivePass, m int64) string {
	name, best := "", int64(-1)
	for _, p := range series {
		if p.K < m && p.K > best {
			name, best = p.Name, p.K
		}
	}
	return name
}

// mergeAdvDeriveInvokedAt is the first word of a pass's invoked_at line.
func mergeAdvDeriveInvokedAt(data []byte) string {
	v := ConvBlockField(data, "invoked_at")
	if i := strings.IndexAny(v, " \t"); i >= 0 {
		v = v[:i]
	}
	return v
}

// mergeAdvDeriveHeader is the value of a key in a pass's provenance block, trimmed at both ends, a carriage
// return included; a comment after the value stays. "" when there is none.
func mergeAdvDeriveHeader(data []byte, key string) string {
	return strings.TrimRight(ConvBlockField(data, key), " \t\r")
}

// mergeAdvDerivePredProvisional says whether a pass's own header reads provisional. That its bytes are the
// merge's is not asked here. ok false: its counts cannot be summed.
func mergeAdvDerivePredProvisional(data []byte) (provisional, ok bool) {
	h := func(k string) string { return mergeAdvDeriveHeader(data, k) }
	return ConvProvisionalPass(ConvMajorExitCeiling, ConvPassHeader{
		Merged:      h("shard_tool_use_ids") != "",
		Attestation: convAttested,
		Measure:     h("repair_share_measure"),
		Verdict:     h("verdict"),
		Critical:    h("findings_critical"),
		Major:       h("findings_major"),
		Underived:   h("findings_major_underived"),
		Repair:      h("findings_major_repair_introduced"),
	})
}

var mergeAdvDeriveMapHead = regexp.MustCompile(`^## Shard ordinal map[ \t]*$`)

// mergeAdvDeriveMark is the beginning of a line that opens or closes a fence, or tries to.
var mergeAdvDeriveMark = regexp.MustCompile("^[ \t]*(```|~~~)")

// mergeAdvDeriveMap is the fenced block under a merged pass's `## Shard ordinal map` heading, one row a line;
// nil when it has none or an empty one. A heading in a closed fence is an example. open is the
// line, counted from 1, of the fence that keeps the map from being read, 0 for none: nothing closes it, or it is the
// map's own and another fence line stands in it, so that the line that closed it is lost.
func mergeAdvDeriveMap(data []byte) (rows []string, open int) {
	var (
		fence  record.Fence
		headed bool
		last   int // the last heading's line, in a fence or not
	)
	for i, l := range mergeAdvLines(data) {
		head := mergeAdvDeriveMapHead.MatchString(l)
		if head {
			last = i + 1
		}
		was := fence.In()
		switch in := fence.At(i+1, l); {
		case !in:
			headed = headed || head
		case !headed || !was: // another fence, or the line that opens the map's
		case !fence.In():
			return rows, 0
		case mergeAdvDeriveMark.MatchString(l):
			return nil, fence.Opened()
		default:
			rows = append(rows, l)
		}
	}
	if fence.In() && (headed || last > fence.Opened()) {
		return nil, fence.Opened()
	}
	return nil, 0
}

// mergeAdvDerivePair is one `<stem>=<sha>` (or `<stem>@<sha>`) of an artifact_sha list, the sha lowercased.
type mergeAdvDerivePair struct{ Stem, Sha string }

func mergeAdvDerivePairs(value string) []mergeAdvDerivePair {
	var out []mergeAdvDerivePair
	for _, t := range base.FieldsAwk(value) {
		if i := strings.IndexAny(t, mergeAdvDeriveSeps); i > 0 {
			out = append(out, mergeAdvDerivePair{t[:i], base.LowerASCII(t[i+1:])})
		}
	}
	return out
}

var mergeAdvDeriveSha = regexp.MustCompile(`^[0-9a-f]{64}$`)

// mergeAdvDerivePartShas reads a part_sha value against its map: the sha of each ordinal. why says what is
// wrong with a list that is malformed or does not name the map's ordinals in the map's order.
func mergeAdvDerivePartShas(label, value string, rows []string) (shas map[float64]string, why string) {
	order := make([]float64, len(rows))
	for i, r := range rows {
		o, _ := mergeAdvDeriveCells(r)
		order[i] = mergeAdvDeriveNumber(o)
	}
	shas = map[float64]string{}
	n := 0
	for _, t := range base.FieldsAwk(value) {
		n++
		p := strings.IndexByte(t, '=')
		if p < 1 || !convDigits(t[:p]) || !mergeAdvDeriveSha.MatchString(t[p+1:]) {
			return nil, fmt.Sprintf("the part_sha of %s is malformed: token %s is not <ordinal>=<sha256>", label, t)
		}
		o := mergeAdvDeriveNumber(t[:p])
		if n <= len(order) && o != order[n-1] {
			return nil, fmt.Sprintf("the part_sha of %s lists ordinal %s at position %d, where its shard ordinal map has %s",
				label, t[:p], n, mergeAdvDeriveBare(order[n-1]))
		}
		shas[o] = t[p+1:]
	}
	if n != len(order) {
		return nil, fmt.Sprintf("the part_sha of %s lists %d parts but its shard ordinal map has %d rows", label, n, len(order))
	}
	return shas, ""
}

var mergeAdvDeriveRun = regexp.MustCompile(`^[0-9]+(,[0-9]+)+$`)

// mergeAdvDerivePartRuns reads a part_run value: `-` for none, else runs of two or more ordinals joined by
// `;`, each ordinal of the map and in one run only.
func mergeAdvDerivePartRuns(label, value string, rows []string) (runs [][]float64, why string) {
	if value == "-" {
		return nil, ""
	}
	in, seen := map[float64]bool{}, map[float64]bool{}
	for _, r := range rows {
		o, _ := mergeAdvDeriveCells(r)
		in[mergeAdvDeriveNumber(o)] = true
	}
	for _, r := range strings.Split(value, ";") {
		if !mergeAdvDeriveRun.MatchString(r) {
			return nil, fmt.Sprintf("the part_run of %s is malformed: run %s is not <ordinal>,<ordinal>[,...]", label, r)
		}
		var run []float64
		for _, q := range strings.Split(r, ",") {
			o := mergeAdvDeriveNumber(q)
			if !in[o] {
				return nil, fmt.Sprintf("the part_run of %s names ordinal %s, outside its shard ordinal map", label, q)
			}
			if seen[o] {
				return nil, fmt.Sprintf("the part_run of %s names ordinal %s twice", label, q)
			}
			seen[o] = true
			run = append(run, o)
		}
		runs = append(runs, run)
	}
	return runs, ""
}

// mergeAdvDeriveNarrowWhy is why a document or subject pass is not narrowed in a series on this side of the
// narrowing era; "" when it is.
func mergeAdvDeriveNarrowWhy(mode string, state ConvEraState) string {
	switch state {
	case ConvEraBound:
		return ""
	case ConvEraLegacy:
		return mode + " mode narrows only a series opened after the installed rulebook's '" + ConvNarrowEraToken +
			"' sentence was committed; this series is LEGACY"
	case ConvEraNoToken:
		return "the installed rulebook carries no '" + ConvNarrowEraToken + "' sentence, so " + mode + " mode is not narrowed"
	}
	return "no narrowing sentence is declared, so " + mode + " mode is not narrowed"
}

// mergeAdvDeriveOpen is one CRITICAL or MAJOR of the predecessor: how many citation lines it carries and the
// ordinals the last one names.
type mergeAdvDeriveOpen struct {
	Lines int
	Cited []string
}

// mergeAdvDeriveOpens lists the predecessor's open findings. why: its header does not declare as many as it
// heads, so they cannot be told.
func mergeAdvDeriveOpens(name string, p MergeAdvParsed) (open []mergeAdvDeriveOpen, why string, err error) {
	for _, f := range p.Findings {
		if f.Severity != "CRITICAL" && f.Severity != "MAJOR" {
			continue
		}
		cited := f.Cited
		if cited == "" {
			cited = "-" // an empty citation names no ordinal, and is judged as one that names a wrong one
		}
		open = append(open, mergeAdvDeriveOpen{f.CiteLines, strings.Split(cited, ",")})
	}
	count := func(key string) string {
		if v, _ := p.Field(key); convDigits(v) {
			return v
		}
		return ""
	}
	pc, pm, pq := count("findings_critical"), count("findings_major"), count("findings_critical_paired")
	if pq == "" {
		pq = "0"
	}
	if pc != "" && pm != "" {
		c, ok1 := convTerm(pc)
		m, ok2 := convTerm(pm)
		q, ok3 := convTerm(pq)
		if !ok1 || !ok2 || !ok3 {
			return nil, "", errMergeAdvDeriveCounts
		}
		if int64(len(open)) == c+m+q {
			return open, "", nil
		}
	}
	orUnknown := func(s string) string {
		if s == "" {
			return "?"
		}
		return s
	}
	return nil, fmt.Sprintf("%s declares %s CRITICAL / %s MAJOR but heads %d such findings, so its open findings cannot be read",
		name, orUnknown(pc), orUnknown(pm), len(open)), nil
}

// mergeAdvDeriveRow is one part of a map: its ordinal and the text that says it is the same part elsewhere.
type mergeAdvDeriveRow struct {
	Ordinal float64
	Key     string
}

// mergeAdvDeriveCited walks the parts the open findings cite, as indexes into the predecessor's rows. why: a
// finding with another number of citation lines than one, or a citation outside the predecessor's own map.
func mergeAdvDeriveCited(open []mergeAdvDeriveOpen, pred []mergeAdvDeriveRow, visit func(i int)) (why string) {
	at := map[float64]int{}
	for i, r := range pred {
		at[r.Ordinal] = i
	}
	for _, f := range open {
		if f.Lines != 1 {
			return fmt.Sprintf("a CRITICAL or MAJOR finding of the predecessor carries %d citation lines", f.Lines)
		}
		for _, c := range f.Cited {
			i, in := at[mergeAdvDeriveNumber(c)]
			if !convDigits(c) || !in {
				return "the predecessor cites ordinal " + c + ", outside its own ordinal map"
			}
			visit(i)
		}
	}
	return ""
}

// mergeAdvDeriveRows reads a map into rows keyed by key.
func mergeAdvDeriveRows(rows []string, key func(ordinal float64, second string) string) []mergeAdvDeriveRow {
	out := make([]mergeAdvDeriveRow, len(rows))
	for i, r := range rows {
		o, second := mergeAdvDeriveCells(r)
		n := mergeAdvDeriveNumber(o)
		out[i] = mergeAdvDeriveRow{n, key(n, second)}
	}
	return out
}

// mergeAdvDeriveOwed is the ordinals of the rows owed, in map order.
func mergeAdvDeriveOwed(rows []mergeAdvDeriveRow, owed []bool) []string {
	var out []string
	for i, r := range rows {
		if owed[i] {
			out = append(out, mergeAdvDeriveBare(r.Ordinal))
		}
	}
	return out
}

// mergeAdvDeriveByContent is the owed set of a document or subject pass. A part is unchanged only when its
// content (with its file, for a subject) stands exactly once in the predecessor and once here; every other
// part is owed. An unchanged part that an open finding cites is owed. A run of parts that hold one table is
// owed whole when any of them is.
func mergeAdvDeriveByContent(pred, cur []mergeAdvDeriveRow, runs [][]float64, open []mergeAdvDeriveOpen) (owed []string, why string) {
	inPred, inCur, at, byOrdinal := map[string]int{}, map[string]int{}, map[string]int{}, map[float64]int{}
	for _, r := range pred {
		inPred[r.Key]++
	}
	for i, r := range cur {
		inCur[r.Key]++
		at[r.Key] = i
		byOrdinal[r.Ordinal] = i
	}
	same := func(key string) bool { return inPred[key] == 1 && inCur[key] == 1 }
	ow := make([]bool, len(cur))
	for i, r := range cur {
		ow[i] = !same(r.Key)
	}
	why = mergeAdvDeriveCited(open, pred, func(i int) {
		if same(pred[i].Key) {
			ow[at[pred[i].Key]] = true
		}
	})
	if why != "" {
		return nil, why
	}
	for _, run := range runs {
		hit := false
		for _, o := range run {
			hit = hit || ow[byOrdinal[o]]
		}
		for _, o := range run {
			ow[byOrdinal[o]] = ow[byOrdinal[o]] || hit
		}
	}
	return mergeAdvDeriveOwed(cur, ow), ""
}

// mergeAdvDeriveByStory is the owed set of a files pass: each story whose sha is not the predecessor's, and
// each story an open finding cites, both found by the story's name.
func mergeAdvDeriveByStory(pred, cur []mergeAdvDeriveRow, before []mergeAdvDerivePair, now []mergeAdvDeriveStory, open []mergeAdvDeriveOpen) (owed []string, why string) {
	was, same, at := map[string]string{}, map[string]bool{}, map[string]int{}
	for _, p := range before {
		was[p.Stem] = p.Sha
	}
	for _, s := range now {
		sha, ok := was[strings.TrimSuffix(s.Name, ".md")]
		same[s.Name] = ok && sha == s.Sha
	}
	ow := make([]bool, len(cur))
	for i, r := range cur {
		ow[i] = !same[r.Key]
		at[r.Key] = i
	}
	why = mergeAdvDeriveCited(open, pred, func(i int) {
		if j, ok := at[pred[i].Key]; ok {
			ow[j] = true
		}
	})
	if why != "" {
		return nil, why
	}
	return mergeAdvDeriveOwed(cur, ow), ""
}

// mergeAdvDeriveJoin is the derivation over a predecessor's bytes once the era and the confirming-pass rule
// allow it: the owed ordinals, or why the full map is owed.
func mergeAdvDeriveJoin(in mergeAdvDeriveIn, name string, data []byte) (owed []string, full string, err error) {
	rows, _ := mergeAdvDeriveMap(data)
	cite, other := "sections", "stories"
	if in.Mode == mergeAdvDeriveFiles {
		cite, other = "stories", ""
	}
	p := MergeAdvFindings(data, cite, other)
	if len(rows) == 0 {
		return nil, name + " carries no shard ordinal map", nil
	}
	open, why, err := mergeAdvDeriveOpens(name, p)
	if err != nil || why != "" {
		return nil, why, err
	}
	if in.Mode == mergeAdvDeriveFiles {
		sha, _ := p.Field("artifact_sha")
		before := mergeAdvDerivePairs(sha)
		if len(before) == 0 {
			return nil, name + " notarizes no <stem>=<sha> list", nil
		}
		byName := func(_ float64, second string) string { return second }
		owed, why = mergeAdvDeriveByStory(mergeAdvDeriveRows(rows, byName), mergeAdvDeriveRows(in.Map, byName), before, in.Stories, open)
		return owed, why, nil
	}
	label := in.Label
	if label == "" {
		label = "the current partition"
	}
	ps, _ := p.Field("part_sha")
	if ps == "" {
		return nil, name + " carries no part_sha list (merged by an engine before " + in.Mode + "-mode narrowing)", nil
	}
	was, why := mergeAdvDerivePartShas(name, ps, rows)
	if why != "" {
		return nil, why, nil
	}
	pr, _ := p.Field("part_run")
	if pr == "" {
		return nil, name + " carries no part_run list (merged by an engine before cut-table runs were notarized)", nil
	}
	if _, why = mergeAdvDerivePartRuns(name, pr, rows); why != "" {
		return nil, why, nil
	}
	if in.PartSha == "" {
		return nil, label + " carries no part_sha list of its own, so the set it owed cannot be recomputed", nil
	}
	now, why := mergeAdvDerivePartShas(label, in.PartSha, in.Map)
	if why != "" {
		return nil, why, nil
	}
	if in.PartRun == "" {
		return nil, label + " carries no part_run list of its own, so the set it owed cannot be recomputed", nil
	}
	runs, why := mergeAdvDerivePartRuns(label, in.PartRun, in.Map)
	if why != "" {
		return nil, why, nil
	}
	content := func(shas map[float64]string) func(float64, string) string {
		return func(o float64, second string) string {
			if in.Mode != mergeAdvDeriveSubject {
				second = "-"
			}
			return second + "\x00" + shas[o]
		}
	}
	owed, why = mergeAdvDeriveByContent(mergeAdvDeriveRows(rows, content(was)), mergeAdvDeriveRows(in.Map, content(now)), runs, open)
	return owed, why, nil
}

// mergeAdvDeriveOwnMode is the mode a merged pass was cut in, told from its name and its artifact_sha.
func mergeAdvDeriveOwnMode(artifact, artifactSha string) string {
	switch {
	case artifact == "requirements":
		return mergeAdvDeriveSubject
	case mergeAdvDeriveSha.MatchString(base.LowerASCII(artifactSha)):
		return mergeAdvDeriveDocument
	}
	return mergeAdvDeriveFiles
}

// mergeAdvDeriveOwnStories pairs each story of a pass's own map with the sha the pass notarized for it, `-`
// for none.
func mergeAdvDeriveOwnStories(rows []string, artifactSha string) []mergeAdvDeriveStory {
	have := map[string]string{}
	for _, p := range mergeAdvDerivePairs(artifactSha) {
		have[p.Stem] = p.Sha
	}
	var out []mergeAdvDeriveStory
	for _, r := range rows {
		_, name := mergeAdvDeriveCells(r)
		sha, ok := have[strings.TrimSuffix(name, ".md")]
		if !ok {
			sha = "-"
		}
		out = append(out, mergeAdvDeriveStory{name, sha})
	}
	return out
}

// mergeAdvDeriveDispatchedAll says whether a pass's shard ids name every ordinal of its map and no other.
func mergeAdvDeriveDispatchedAll(ids string, rows []string) bool {
	got, want := map[float64]bool{}, map[float64]bool{}
	for _, t := range base.FieldsAwk(ids) {
		i := strings.IndexAny(t, mergeAdvDeriveSeps)
		if i < 1 || !convDigits(t[:i]) {
			continue
		}
		if rest := t[i+1:]; rest != "" && !strings.ContainsAny(rest[:1], mergeAdvDeriveSeps) {
			got[mergeAdvDeriveNumber(t[:i])] = true
		}
	}
	for _, r := range rows {
		o, _ := mergeAdvDeriveCells(r)
		want[mergeAdvDeriveNumber(o)] = true
	}
	if len(got) != len(want) {
		return false
	}
	for o := range want {
		if !got[o] {
			return false
		}
	}
	return true
}
