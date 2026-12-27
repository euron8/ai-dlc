package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// Arm L: the stories of a sprint at full intensity were elicited by one voice a story and one across them.

// convElicRelease is the release from which an elicitation is held to that shape.
const convElicRelease = "0.782.0"

// The states of the version history a stamp is read from.
const (
	convElicStampOK        = "ok"         // the stamp is given
	convElicStampNoHistory = "no-history" // no installed version above the project, or no git to read
	convElicStampNone      = "no-stamp"   // the history was read and records no such release
	convElicStampShallow   = "shallow"    // the history is cut short
)

// The intensities a sprint may have.
const (
	convElicFull   = "full"
	convElicSingle = "carry-over-single"
)

func convElicKnown(intensity string) bool {
	switch intensity {
	case convElicFull, "standard", "lightweight", convElicSingle:
		return true
	}
	return false
}

// convElicSeries says whether a pass file's name is one of a stories series.
func convElicSeries(name string) bool {
	rest, ok := strings.CutPrefix(name, "stories"+mergeAdvDeriveNeedle)
	return ok && rest != "" && base.IsDigitC(rest[0]) && strings.HasSuffix(rest, ".md")
}

// convElicSprint is the digits of a sprint directory's name.
func convElicSprint(dir string) (n string, ok bool) {
	n, ok = strings.CutPrefix(dir, "s")
	return n, ok && convDigits(n)
}

// convElicStoriesAt is where on disk the sprint's stories lie, declared being their directory from the project root
// and dir the sprint's own directory as the series was found in it. What is declared below that directory, or below
// the state directory, is looked for beside the series: that state directory may be a link. "" is for a place outside
// the state directory, which only the project's root leads to.
func convElicStoriesAt(dir, declared string) string {
	area := convDir(record.SprintViewPath("", record.SprintPlanning))[1:]
	if rest, ok := strings.CutPrefix(declared, area+"/"+convBase(dir)+"/"); ok {
		return dir + "/" + rest
	}
	if rest, ok := strings.CutPrefix(declared, record.OutputName+"/"); ok {
		return convDir(convDir(dir)) + "/" + rest
	}
	return ""
}

// convElicSnapshot reads the current sprint, its intensity and its variant from a snapshot's lines: for each
// the first bullet at column 0 that names the key and gives it a value, emphasis, quotes and backticks dropped.
func convElicSnapshot(lines []string) (sprint, intensity, variant string) {
	word := func(s string, keep func(byte) bool) string {
		i := 0
		for i < len(s) && keep(s[i]) {
			i++
		}
		return s[:i]
	}
	set := func(to *string, v string) {
		if *to == "" {
			*to = v
		}
	}
	for _, l := range lines {
		if l == "" || (l[0] != '-' && l[0] != '*') {
			continue
		}
		key, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		key = convKeep(key, func(c byte) bool { return c != '-' && c != '*' && !base.IsSpaceC(c) })
		v = strings.TrimLeft(v, "*`\" \t\n\v\f\r")
		v = word(v, func(c byte) bool {
			return base.IsDigitC(c) || c == '-' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		})
		switch key {
		case "sprint_id":
			set(&sprint, word(v, base.IsDigitC))
		case "validation_intensity":
			set(&intensity, v)
		case "pipeline_variant":
			set(&variant, v)
		}
	}
	return sprint, intensity, variant
}

// convElicBlanks is every blank outside ASCII.
const convElicBlanks = "\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u200b\u2028\u2029\u202f\u205f\u3000\ufeff"

// convElicSpaced is a text with each blank outside ASCII made a space.
func convElicSpaced(s string) string {
	for _, c := range convElicBlanks {
		s = strings.ReplaceAll(s, string(c), " ")
	}
	return s
}

// convElicPlain says whether a text holds nothing but printable ASCII and ASCII blanks.
func convElicPlain(s string) bool {
	for i := range len(s) {
		if c := s[i]; !base.IsSpaceC(c) && (c < ' ' || c > '~') {
			return false
		}
	}
	return true
}

// convElicOdd is the first line of a snapshot that names this sprint, its intensity or its variant with a byte
// outside printable ASCII in the name or in the value: a bullet as convElicSnapshot takes it once such bytes are
// let go, no line above it having given the key a value. "" when there is none, or when the snapshot stands in
// another sprint.
func convElicOdd(lines []string, sprint string) (odd string) {
	seen := map[string]bool{}
	current := ""
	for _, l := range lines {
		if l == "" || (l[0] != '-' && l[0] != '*') {
			continue
		}
		name, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		drop := func(c byte) bool { return c != '-' && c != '*' && !base.IsSpaceC(c) }
		key := convKeep(convElicSpaced(name), drop)
		if (key != "sprint_id" && key != "validation_intensity" && key != "pipeline_variant") || seen[key] {
			continue
		}
		rest := strings.TrimLeft(value, "*`\" \t\n\v\f\r"+convElicBlanks)
		token := convKToken(rest)
		printable := func(c byte) bool { return c > ' ' && c < 0x7f }
		plain := convKeep(token, printable)
		end := 0
		for end < len(plain) && (base.IsDigitC(plain[end]) || key != "sprint_id" && (plain[end] == '-' || plain[end] >= 'A' && plain[end] <= 'Z' || plain[end] >= 'a' && plain[end] <= 'z')) {
			end++
		}
		if end == 0 {
			continue
		}
		seen[key] = true
		if key == "sprint_id" {
			current = plain[:end]
		}
		above := value[:len(value)-len(rest)]
		if odd == "" && (plain != token || convElicSpaced(above) != above || convElicSpaced(name) != name) {
			odd = l
		}
	}
	if current != sprint {
		return ""
	}
	return odd
}

// convElicOddFinding is the text of a snapshot line that convElicOdd gives.
func convElicOddFinding(sprint, line string) string {
	return fmt.Sprintf("s%s: the snapshot's line %+q holds a byte outside printable ASCII in its name or its value, so what the sprint owes cannot be told from it. Fix: write the line again with `- <name>: <value>` in ASCII letters, digits and blanks.", sprint, line)
}

// What a sprint status says of a sprint.
type convElicStatusState int

const (
	convElicStatusOther convElicStatusState = iota // it names no sprint, or another one
	convElicStatusOdd                              // its sprint is no plain number
	convElicStatusMine                             // it is the sprint's
)

// convElicStatusOf reads a sprint status: the intensity it gives a sprint, "" when it gives none. A key is taken
// from the first line that opens with it and gives it a value; a value is what follows the colon, without the
// spaces and tabs around it, its comment and its double quotes. The sprint is the sprint's own when it is spelled
// as the sprint is; words after it stand before the intensity.
func convElicStatusOf(lines []string, sprint string) (intensity string, state convElicStatusState) {
	first := func(key string) string {
		for _, l := range lines {
			if v, ok := strings.CutPrefix(l, key+":"); ok {
				v = strings.ReplaceAll(convElicUncomment(strings.TrimLeft(v, " \t")), `"`, "")
				if v = strings.TrimRight(v, " \t"); v != "" {
					return v
				}
			}
		}
		return ""
	}
	number := first("sprint")
	word, intensity, _ := strings.Cut(number+" "+first("validation_intensity"), " ")
	switch {
	case word == sprint:
		return intensity, convElicStatusMine
	case number == "", convDigits(number) && convBare(number) != convBare(sprint):
		return "", convElicStatusOther
	}
	return "", convElicStatusOdd
}

// convElicUncomment drops a comment, a # after a space or a tab, and the blanks before it.
func convElicUncomment(v string) string {
	for i := 1; i < len(v); i++ {
		if v[i] == '#' && (v[i-1] == ' ' || v[i-1] == '\t') {
			v = v[:i]
			break
		}
	}
	return strings.TrimRight(v, " \t")
}

// convElicRevision judges a current sprint at carry-over-single: what it says about its k stories and its
// variant, a finding each.
func convElicRevision(sprint string, k int, dir, variant string) (texts []string) {
	fix := " Fix: record the intensity the stories owe with `ai-dlc " + record.SnapshotUpdateVerb + " --set validation_intensity <value> '" + record.SnapshotSectionSprint + "'`"
	if k > 2 {
		texts = append(texts, fmt.Sprintf("s%s: validation_intensity is %s with %d story files in %s; that intensity ends past 2 stories.%s (full when 3 or more stories touch service code paths, standard otherwise), or move a .md file that is no story out of that directory.", sprint, convElicSingle, k, dir, fix))
	}
	switch variant {
	case "", "none", "carry-over":
	default:
		texts = append(texts, fmt.Sprintf("s%s: validation_intensity is %s on pipeline_variant %s; only a carry-over variant may have it.%s.", sprint, convElicSingle, variant, fix))
	}
	return texts
}

// convElicFile is one entry of an elicitation directory.
type convElicFile struct {
	Name string
	File bool   // a plain file, links followed
	Data []byte // the bytes of a plain .md file
}

func (f convElicFile) shard() bool { return f.File && strings.HasSuffix(f.Name, ".md") }

func (f convElicFile) cross() bool {
	return f.Name == "cross.md" || (strings.HasPrefix(f.Name, "cross-") && strings.HasSuffix(f.Name, ".md"))
}

// convElicIn is what the shape is judged on.
type convElicIn struct {
	Sprint    string
	Place     string   // how every spelling of the sprint's stories directory ends, as `s9/stories`
	Stories   []string // the names of today's stories without .md, in the order of their ordinals
	Intensity string
	Record    bool           // an elicitation record stands in the sprint directory
	HasDir    bool           // the elicitation's shard directory is there
	Dir       []convElicFile // its entries
	HasDelta  bool           // the delta directory of today's story count is there
	Delta     []convElicFile
}

// The verdicts on a shape.
const (
	convElicPass    = "PASS"
	convElicNotOwed = "NOT-OWED"
	convElicUnknown = "UNKNOWN" // the intensity is none of the four
	convElicMoved   = "MOVED"   // the shape was right for the stories it was made for, and some are gone since
	convElicFail    = "FAIL"
)

type convElicOut struct {
	Verdict string
	Why     string
	Owed    string // with convElicFail: the delta that would complete the elicitation; "" when none would
}

// convElicCross is the names, without .md, of the cross shards over k stories.
func convElicCross(k int) []string {
	groups, err := shard.PartCrossGroups(k)
	if err != nil {
		return nil
	}
	if len(groups) == 1 {
		return []string{"cross"}
	}
	var out []string
	for i := range groups {
		out = append(out, "cross-"+convItoa(i+1))
	}
	return out
}

// convElicKey is the shard a file name stands for: an ordinal without leading zeros, `cross` or `cross-<g>`;
// "" for a name that is no shard's.
func convElicKey(name string) string {
	stem, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return ""
	}
	if stem == "cross" {
		return stem
	}
	g, cross := strings.CutPrefix(stem, "cross-")
	if !convDigits(g) {
		return ""
	}
	if g = convOr(convBare(g), "0"); cross {
		return "cross-" + g
	}
	return g
}

// convElicShape judges the entries of a shard directory against the shards k stories owe: one for each ordinal,
// and either every cross group's or one cross.md alone. "" when it holds exactly those.
func convElicShape(entries []convElicFile, k int) string {
	want, have := map[string]bool{}, map[string]bool{}
	cross := convElicCross(k)
	for i := 1; i <= k; i++ {
		want[convItoa(i)] = true
	}
	for _, c := range cross {
		want[c] = true
	}
	var wrong, stray []string
	for _, e := range entries {
		key := convElicKey(e.Name)
		switch {
		case !e.File:
			wrong = append(wrong, e.Name+" (no plain file)")
			continue
		case key == "":
			wrong = append(wrong, e.Name)
			continue
		case have[key]:
			wrong = append(wrong, e.Name+" (duplicate)")
			continue
		}
		have[key] = true
		if !want[key] {
			if e.cross() {
				stray = append(stray, e.Name)
			} else {
				wrong = append(wrong, e.Name)
			}
		}
	}
	var missing, short, why []string
	for i := 1; i <= k; i++ {
		if !have[convItoa(i)] {
			missing = append(missing, fmt.Sprintf("%0*d.md", len(convItoa(k)), i))
		}
	}
	for _, c := range cross {
		if !have[c] {
			short = append(short, c)
		}
	}
	if len(short) == len(cross) && len(stray) == 1 && stray[0] == "cross.md" && len(cross) > 0 {
		short, stray = nil, nil
	}
	if len(missing) > 0 {
		why = append(why, "ordinals missing: "+strings.Join(missing, " "))
	}
	if len(short) > 0 {
		text := fmt.Sprintf("cross shards short: %d of %d (owed: cross.md, or all of %s)", len(cross)-len(short), len(cross), convElicFiles(cross))
		if len(stray) > 0 {
			text += ", found instead: " + strings.Join(stray, " ")
		}
		why = append(why, text)
	} else {
		wrong = append(wrong, stray...)
	}
	if len(wrong) > 0 {
		why = append(why, "wrong names present: "+strings.Join(wrong, " "))
	}
	return strings.Join(why, "; ")
}

// convElicFiles is a list of shard names as files.
func convElicFiles(names []string) string {
	var out []string
	for _, n := range names {
		out = append(out, n+".md")
	}
	return strings.Join(out, " ")
}

// convElicFence reads a line as a fence mark: its character, how many of them open the line, and what follows.
// n is 0 for a line that is none.
func convElicFence(line string) (mark byte, n int, rest string) {
	t := strings.TrimLeft(line, " \t")
	if t == "" || (t[0] != '`' && t[0] != '~') {
		return 0, 0, ""
	}
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 {
		return 0, 0, ""
	}
	return t[0], n, t[n:]
}

// convElicShardK is the count of stories the first `shard: <i>/<K>` or `shard: cross/<K>` line of a shard file
// records, without leading zeros; "" when it has none. A line inside a fence is not read.
func convElicShardK(data []byte) string {
	var open byte
	var length int
	for _, l := range mergeAdvLines(data) {
		mark, n, rest := convElicFence(l)
		if open != 0 {
			if mark == open && n >= length && strings.Trim(rest, " \t") == "" {
				open = 0
			}
			continue
		}
		if mark == '~' || (mark == '`' && !strings.Contains(rest, "`")) {
			open, length = mark, n
			continue
		}
		v, ok := strings.CutPrefix(l, "shard:")
		if !ok {
			continue
		}
		unit, k, ok := strings.Cut(strings.TrimLeft(v, " \t"), "/")
		if g, cross := strings.CutPrefix(unit, "cross-"); cross {
			ok = ok && convDigits(g)
		} else {
			ok = ok && (unit == "cross" || convDigits(unit))
		}
		if i := strings.IndexAny(k, " \t"); i >= 0 {
			k = k[:i]
		}
		if ok && convDigits(k) {
			return convOr(convBare(k), "0")
		}
	}
	return ""
}

// convElicRecorded is the one story count the shards of a directory record: 0 when none records one, bad when
// they do not agree on one from 1 to 999, or when the name of one that records it holds a blank.
func convElicRecorded(files []convElicFile) (k int, bad string) {
	var all []string
	one, sound := "", true
	for _, f := range files {
		if !f.shard() {
			continue
		}
		v := convElicShardK(f.Data)
		if v == "" {
			continue
		}
		all = append(all, f.Name+"="+v)
		if one == "" {
			one = v
		}
		sound = sound && v == one && v != "0" && len(v) <= 3
		if len(convJ2Words(f.Name)) != 1 {
			return 0, "the name of the shard " + base.ShownName(f.Name) + " holds a blank, so the K it records cannot be told from its name"
		}
	}
	if !sound {
		return 0, "the `shard:` lines do not record one K from 1 to 999: " + strings.Join(all, " ")
	}
	return convAtoi(one), ""
}

// convElicUnder says whether a path is one below a sprint: rel itself, or anything that ends in / and rel.
func convElicUnder(path, rel string) bool {
	return path == rel || strings.HasSuffix(path, "/"+rel)
}

// convElicArtifact is what a shard says it reviewed.
func convElicArtifact(f convElicFile) string {
	return base.TrimRightSpaceC(ConvBlockField(f.Data, "artifact"))
}

// convElicStory is the story of this sprint a shard names as its artifact, without .md; "" for none. place is
// convElicIn.Place.
func convElicStory(f convElicFile, place string) string {
	a := convElicArtifact(f)
	name := convBase(a)
	story, ok := strings.CutSuffix(name, ".md")
	if !ok || !convElicUnder(a, place+"/"+name) {
		return ""
	}
	return story
}

// convElicNamed is every story of this sprint the shards name: as an artifact, or, in a shard over the stories
// directory of this sprint, as a pair of its artifact_sha.
func convElicNamed(files []convElicFile, place string) map[string]bool {
	named := map[string]bool{}
	for _, f := range files {
		if !f.shard() {
			continue
		}
		if s := convElicStory(f, place); s != "" {
			named[s] = true
		}
		if !convElicUnder(convElicArtifact(f), place+"/") {
			continue
		}
		for _, t := range base.FieldsAwk(ConvBlockField(f.Data, "artifact_sha")) {
			if i := strings.IndexAny(t, mergeAdvDeriveSeps); i > 0 {
				named[t[:i]] = true
			}
		}
	}
	return named
}

// convElicOwn is the stories that have a voice of their own: those a shard that is no cross shard names as its
// one artifact.
func convElicOwn(files []convElicFile, place string) map[string]bool {
	own := map[string]bool{}
	for _, f := range files {
		if s := convElicStory(f, place); f.shard() && !f.cross() && s != "" {
			own[s] = true
		}
	}
	return own
}

// convElicOwed is what an elicitation that was complete for its own story count still owes today's stories.
type convElicOwed struct {
	Bad     string // why the elicitation was not complete for its own count; "" when it was
	K       int    // that count
	Stories []string
	Cross   []string // the cross groups that hold one of them
}

func (o convElicOwed) text() string {
	if len(o.Stories) == 0 {
		return "no story and no cross shard"
	}
	return "stories " + convElicFiles(o.Stories) + " and cross.md (or all of " + convElicFiles(o.Cross) + ")"
}

// convElicOwe derives the delta of a shard directory. A story is owed when no shard of its own names it.
func convElicOwe(in convElicIn) (o convElicOwed) {
	if o.K, o.Bad = convElicRecorded(in.Dir); o.Bad != "" {
		return o
	}
	if o.K == 0 {
		for _, f := range in.Dir {
			if stem, ok := strings.CutSuffix(f.Name, ".md"); ok && f.File && convDigits(stem) {
				o.K++
			}
		}
	}
	if o.K == 0 {
		o.Bad = "it holds no ordinal shard"
		return o
	}
	if why := convElicShape(in.Dir, o.K); why != "" {
		o.Bad = why + ", judged as an elicitation of " + convItoa(o.K)
		return o
	}
	own := convElicOwn(in.Dir, in.Place)
	if len(own) == 0 {
		o.Bad = "no ordinal shard in it names one story file under " + in.Place + "/"
		return o
	}
	owed := map[int]bool{}
	for i, s := range in.Stories {
		if !own[s] {
			owed[i+1] = true
			o.Stories = append(o.Stories, s)
		}
	}
	names := convElicCross(len(in.Stories))
	groups, _ := shard.PartCrossGroups(len(in.Stories))
	for i, g := range groups {
		for _, ordinal := range g.Ordinals {
			if owed[ordinal] {
				o.Cross = append(o.Cross, names[i])
				break
			}
		}
	}
	return o
}

// convElicDelta judges a delta directory against what is owed. "" when it holds exactly that.
func convElicDelta(in convElicIn, o convElicOwed) string {
	stories, groups := map[string]bool{}, map[string]bool{}
	for _, s := range o.Stories {
		stories[s] = true
	}
	for _, c := range o.Cross {
		groups[c] = true
	}
	have, haveCross := map[string]bool{}, map[string]bool{}
	var wrong, missing, short, why []string
	for _, f := range in.Delta {
		stem := strings.TrimSuffix(f.Name, ".md")
		switch {
		case !f.shard():
			wrong = append(wrong, f.Name)
		case f.Name == "cross.md" || (f.cross() && groups[stem]):
			haveCross[stem] = true
		case f.cross() || !stories[stem]:
			wrong = append(wrong, f.Name)
		case convElicStory(f, in.Place) != stem:
			wrong = append(wrong, f.Name+" (artifact: "+convOr(convElicArtifact(f), "none")+")")
		default:
			have[stem] = true
		}
	}
	for _, s := range o.Stories {
		if !have[s] {
			missing = append(missing, s)
		}
	}
	for _, c := range o.Cross {
		if !haveCross[c] && !haveCross["cross"] {
			short = append(short, c)
		}
	}
	if len(missing) > 0 {
		why = append(why, "delta stories missing: "+convElicFiles(missing))
	}
	if len(short) > 0 {
		why = append(why, "delta cross shard missing: cross.md (or every owed group's; missing "+convElicFiles(short)+")")
	}
	if len(wrong) > 0 {
		why = append(why, "wrong names present in the delta: "+strings.Join(wrong, " "))
	}
	k, bad := convElicRecorded(in.Delta)
	if bad != "" {
		why = append(why, "in the delta, "+bad)
	} else if k != 0 && k != len(in.Stories) {
		why = append(why, fmt.Sprintf("the delta's `shard:` lines record K=%d, not today's %d", k, len(in.Stories)))
	}
	return strings.Join(why, "; ")
}

// convElicUnvouched says why shards that record more stories than there are today do not vouch for today's: ""
// when they name every one of them.
func convElicUnvouched(in convElicIn) string {
	named := convElicNamed(in.Dir, in.Place)
	if len(named) == 0 {
		return "the shards name no story of this sprint"
	}
	var not []string
	for _, s := range in.Stories {
		if !named[s] {
			not = append(not, s)
		}
	}
	if len(not) == 0 {
		return ""
	}
	return "they never name " + convElicFiles(not)
}

// convElicJudge judges the shape of a sprint's stories elicitation. Shards that record more stories than there
// are today, and name every one of today's, are judged against the count they record; every other directory
// against today's. A delta directory decides when a delta is owed or the directory it completes was not
// complete itself.
func convElicJudge(in convElicIn) convElicOut {
	k, place := len(in.Stories), convBase(in.Place)+"/"
	switch {
	case !convElicKnown(in.Intensity):
		return convElicOut{Verdict: convElicUnknown, Why: fmt.Sprintf("validation_intensity %q is none of the four intensities", in.Intensity)}
	case in.Intensity != convElicFull:
		return convElicOut{Verdict: convElicNotOwed, Why: "validation_intensity " + in.Intensity + " runs no elicitation of the stories"}
	case !in.Record && !in.HasDir:
		return convElicOut{Verdict: convElicFail, Why: "validation_intensity is full and there is no stories-elicitation record and no shards/stories-elicitation/ directory"}
	case !in.HasDir && k == 1:
		return convElicOut{Verdict: convElicNotOwed, Why: "one story is elicited by one voice"}
	case !in.HasDir:
		return convElicOut{Verdict: convElicFail, Why: fmt.Sprintf("a single voice: a stories-elicitation record and no shards/stories-elicitation/ directory over %d stories", k)}
	}
	var why []string
	out := convElicOut{Verdict: convElicFail}
	if k >= 2 {
		owed := convElicOwe(in)
		if in.HasDelta && (owed.Bad != "" || len(owed.Stories) > 0) {
			delta := "shards/stories-elicitation-delta-k" + convItoa(k) + "/"
			if owed.Bad != "" {
				out.Why = delta + " completes a directory that is not a complete elicitation: " + owed.Bad
				return out
			}
			if out.Why = convElicDelta(in, owed); out.Why != "" {
				out.Owed = owed.text()
				return out
			}
			return convElicOut{Verdict: convElicPass, Why: fmt.Sprintf("shards/stories-elicitation/ is complete for its %d stories and %s holds exactly the delta owed: %s", owed.K, delta, owed.text())}
		}
		if owed.Bad == "" && len(owed.Stories) > 0 {
			out.Owed = owed.text()
		}
	}
	recorded, bad := convElicRecorded(in.Dir)
	unvouched := ""
	if recorded > k {
		if unvouched = convElicUnvouched(in); unvouched == "" {
			text := convElicShape(in.Dir, recorded)
			if text == "" {
				return convElicOut{Verdict: convElicMoved, Why: fmt.Sprintf("%s changed since the elicitation: the shards record %d stories and hold exactly the set those owed, and %s holds %d", place, recorded, place, k)}
			}
			out.Why = fmt.Sprintf("%s; judged against the %d stories the shards record (%s holds %d)", text, recorded, place, k)
			return out
		}
	}
	if text := convElicShape(in.Dir, k); text != "" {
		why = append(why, text)
		if recorded > 0 && recorded < k {
			why = append(why, fmt.Sprintf("the shards record %d stories, fewer than the %d %s holds", recorded, k, place))
		}
	}
	if unvouched != "" {
		why = append(why, fmt.Sprintf("the shards record %d stories, but %s", recorded, unvouched))
	}
	if bad != "" {
		why = append(why, bad)
	}
	if len(why) == 0 {
		return convElicOut{Verdict: convElicPass, Why: "shards/stories-elicitation/ holds exactly the owed set"}
	}
	out.Why = strings.Join(why, "; ")
	return out
}

// convElicEarliest is the least, byte by byte, of the invoked_at values that open with an ISO 8601 time to the
// second; "" when none does.
func convElicEarliest(values []string) string {
	first := ""
	for _, v := range values {
		w := base.FieldsAwk(v)
		if len(w) == 0 || len(w[0]) < 19 || !convSeconds.MatchString(w[0][:19]) {
			continue
		}
		if first == "" || w[0] < first {
			first = w[0]
		}
	}
	return first
}

// convElicEra dates an elicitation against the install of convElicRelease, byte by byte: within the second of the
// install, a time with a fraction or without its Z stands before it. word is "" when the rule binds it, else the
// reason it is not judged; ok is false for a state that is none of the four.
func convElicEra(at, from, stamp, state string) (word, why string, ok bool) {
	switch state {
	case convElicStampNoHistory:
		return convWhyNoHistory, "no install history can be read", true
	case convElicStampShallow:
		return convWhyNoHistory, "the install history is cut short (a shallow clone)", true
	case convElicStampNone:
		return convWhyNoStamp, "no commit records an install at " + convElicRelease + " or later", true
	case convElicStampOK:
	default: // convKStampUnread among them: a history that could not be read
		return "", "", false
	}
	switch {
	case stamp == "":
		return "", "", false
	case at == "":
		return convWhyUndated, from + " carries no ISO 8601 UTC invoked_at", true
	case at < stamp:
		return convWhyPreEra, fmt.Sprintf("it is dated %s (%s), before %s was installed (%s)", at, from, convElicRelease, stamp), true
	}
	return "", "", true
}

// convElicFinding is the text of a shape that fails.
func convElicFinding(in convElicIn, out convElicOut, at, from, stamp string) string {
	k := len(in.Stories)
	text := fmt.Sprintf("s%s's stories elicitation over %d stories is not the sharded shape: %s. It is dated %s (%s), after %s was installed (%s).", in.Sprint, k, out.Why, at, from, convElicRelease, stamp)
	dir := "s" + in.Sprint + "/shards/stories-elicitation"
	switch {
	case out.Owed != "":
		return text + fmt.Sprintf(" Fix: elicit only the delta, %s, one adversary a story and one across them, each at `shard: <i>/%d`, into %s-delta-k%d/.", out.Owed, k, dir, k)
	case k == 1:
		return text + fmt.Sprintf(" Fix: elicit the story again with one adversary at `shard: 1/1` that writes %s/01.md.", dir)
	}
	return text + fmt.Sprintf(" Fix: elicit again with one adversary for each story ordinal of 1 to %d and one across all the stories, writing %s/<ordinal>.md and cross.md there (or every cross-<g>.md of `ai-dlc %s %d`).", k, dir, shard.PartCrossGroupsVerb, k)
}
