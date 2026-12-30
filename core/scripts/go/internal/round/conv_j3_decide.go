package round

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// The decisions of arm J3: every MAJOR the closing pass leaves is repaired or deferred on a record.

// convJ3Release is the release the arm is dated against.
const convJ3Release = "0.949.0"

// convJ3Succession is where a series' findings can be carried forward: the step the series belongs to, the
// step after it, and the context digest that step writes before it drafts.
type convJ3Succession struct{ Stem, Step, Successor, Context string }

// convJ3Successors holds every series that has such a step. A series of any other name closes its MAJORs by a
// repair alone.
var convJ3Successors = []convJ3Succession{
	{"coe", "carry-over-evaluation", "requirements", "requirements-context" + ".md"},
	{"carry-over-evaluation", "carry-over-evaluation", "requirements", "requirements-context" + ".md"},
	{"requirements", "requirements", "architecture", "architecture-context" + ".md"},
	{"research-requirements", "research-requirements", "architecture", "architecture-context" + ".md"},
}

// convJ3Next is the step after a series' own; "" when it declares none.
func convJ3Next(stem string) (step, context string) {
	for _, s := range convJ3Successors {
		if s.Stem == stem {
			return s.Successor, s.Context
		}
	}
	return "", ""
}

// convJ3ContextOf is the context digest of a step findings are deferred to; "" for a step that is none.
func convJ3ContextOf(step string) string {
	for _, s := range convJ3Successors {
		if s.Successor == step {
			return s.Context
		}
	}
	return ""
}

// convJ3Subject is a series read off a pass file's name `<stem>-adversarial-p<M>.md`.
type convJ3Subject struct{ Stem, Pass string }

// ShardDir is the name of the pass's own shard directory.
func (s convJ3Subject) ShardDir() string { return s.Stem + "-p" + s.Pass }

func convJ3SubjectOf(name string) (s convJ3Subject, ok bool) {
	s.Stem, s.Pass = mergeAdvKeysSeries(name)
	return s, s.Stem != "" && convDigits(s.Pass)
}

// convJ3Text is a file's bytes with every line ended at its first NUL.
func convJ3Text(data []byte) []byte {
	return []byte(strings.Join(mergeAdvLines(data), "\n"))
}

// convJ3Count is a count as a number: 0 when it is none, and no more than a bound no file reaches.
func convJ3Count(s string) int {
	if !convDigits(s) {
		return 0
	}
	n := 0
	for _, c := range []byte(convBare(s)) {
		if n = n*10 + int(c-'0'); n > 1000000000 {
			return 1000000000
		}
	}
	return n
}

// convJ3Keys reads the keys `<shard file>#<id>` of a pass's MAJOR findings, and of its CRITICAL ones when
// critical is set, each key once, and how many such findings the pass heads. A finding without an id, or under a
// shard heading that names no shard file, has no key. Above the first shard heading every `## ` heading that
// opens with `Findings` opens a findings section; below it only `## Findings` itself does.
func convJ3Keys(name string, data []byte, critical bool) (keys []string, heads int) {
	const open = "## Findings"
	p := MergeAdvFindings(data, "", "")
	lines := strings.Split(string(data), "\n")
	upto, changed := len(lines), false
	if len(p.Shards) > 0 {
		upto = p.Shards[0].Line - 1
	}
	for i, l := range lines[:upto] {
		if l != open && strings.HasPrefix(l, open) && !strings.Contains(l, prov.Marker) && !strings.Contains(l, prov.MarkerEnd) {
			lines[i], changed = open, true
		}
	}
	if changed {
		p = MergeAdvFindings([]byte(strings.Join(lines, "\n")), "", "")
	}
	seen := map[string]bool{}
	for _, f := range p.Findings {
		if f.Severity != "MAJOR" && !(critical && f.Severity == "CRITICAL") {
			continue
		}
		heads++
		key := mergeAdvRepairKey(name, p, f)
		if f.ID == "" || strings.HasPrefix(key, "?#") || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys, heads
}

// convJ3Unkeyed is how many findings of a pass no key names: those its header declares, or those its body heads,
// beyond the keys.
func convJ3Unkeyed(declared, heads, keys int) int { return max(declared, heads, keys) - keys }

var convJ3Sha = regexp.MustCompile(`^[0-9a-f]{64}$`)

// convJ3Shas reads the sha256 values of a list: words that are one sha each, or `<stem>=<sha>` pairs, whose
// separator may be `@`. A word that is neither is left out.
func convJ3Shas(words []string) []string {
	var out []string
	for _, t := range words {
		if i := strings.IndexAny(t, "=@"); i >= 0 {
			t = t[i+1:]
		}
		if t = base.LowerASCII(t); convJ3Sha.MatchString(t) {
			out = append(out, t)
		}
	}
	return out
}

// convJ3Notarized is the set of shas the values of a pass's block name.
func convJ3Notarized(values ...string) map[string]bool {
	set := map[string]bool{}
	for _, v := range values {
		for _, s := range convJ3Shas(base.FieldsAwk(v)) {
			set[s] = true
		}
	}
	return set
}

// convJ3Bytes says what a repair triple did to its file.
type convJ3Bytes struct {
	Before, After []string
	Moved         bool // it names a sha before and a sha after, and they are not the same shas
	Kept          bool // it names the same shas before and after
}

// convJ3BytesOf reads a triple. One without a sha on either side, or with a tab in a sha list, did nothing.
func convJ3BytesOf(t record.ConvRepairTriple) (b convJ3Bytes) {
	if strings.Contains(t.Before+t.After, "\t") {
		return b
	}
	words := func(v string) []string {
		c := []byte(v)
		for i := range c {
			if base.IsSpaceC(c[i]) {
				c[i] = ' '
			}
		}
		return base.FieldsAwk(string(c))
	}
	b.Before, b.After = convJ3Shas(words(t.Before)), convJ3Shas(words(t.After))
	if len(b.Before) == 0 || len(b.After) == 0 {
		return b
	}
	flat := func(shas []string) string {
		s := append([]string(nil), shas...)
		sort.Strings(s)
		return strings.Join(s, " ")
	}
	b.Kept = flat(b.Before) == flat(b.After)
	b.Moved = !b.Kept
	return b
}

// convJ3Structured says whether a repair record carries the three labels of an entry.
func convJ3Structured(text []byte) bool {
	return ConvRepairField("disposition", text) && ConvRepairField("edit", text) && ConvRepairField("derivation", text)
}

// convJ3Repaired lists the source tokens of a record's repaired entries that stand under a link: a triple that
// moved its file from a sha the pass notarized.
func convJ3Repaired(rec record.ConvRepairRecord, notarized map[string]bool) []string {
	linked := map[int]bool{}
	for i, t := range rec.Triples {
		b := convJ3BytesOf(t)
		for _, s := range b.Before {
			if b.Moved && notarized[s] {
				linked[i+1] = true
			}
		}
	}
	return convJ3Sources(rec, "repaired", func(e record.ConvRepairEntry) bool { return linked[e.Triple] })
}

// convJ3Sources lists the source tokens of the entries of one disposition that keep takes.
func convJ3Sources(rec record.ConvRepairRecord, disposition string, keep func(record.ConvRepairEntry) bool) []string {
	var out []string
	for _, e := range rec.Entries {
		if base.LowerASCII(e.Disposition) == disposition && keep(e) {
			out = append(out, record.ConvRepairTokens(e.Source)...)
		}
	}
	return out
}

// convJ3ShardName is a shard file's own name with its ordinal read as a number: `01.md` is `1.md` and `cross-01.md`
// is `cross-1.md`.
func convJ3ShardName(name string) string {
	if strings.HasSuffix(name, ".draft") {
		return name
	}
	return mergeAdvKeysOwn(name)
}

// convJ3Token is the key a record's token names in a pass. A token may be qualified by the pass's own shard
// directory, alone or as a path to it under this sprint; one qualified by any other directory names nothing here
// and is left as it is.
func convJ3Token(token, shardDir, sprint string) string {
	file, id, ok := strings.Cut(token, "#")
	if !ok {
		return token
	}
	parts := strings.Split(file, "/")
	if n := len(parts); n > 1 {
		if parts[n-2] != shardDir || !convJ3Here(parts[:n-2], shardDir, sprint) {
			return token
		}
		file = parts[n-1]
	}
	return convJ3ShardName(file) + "#" + id
}

// convJ3Here says whether the directories written before a shard directory lead to this sprint's.
func convJ3Here(above []string, shardDir, sprint string) bool {
	for _, d := range above {
		if d == shardDir {
			return false
		}
	}
	n := len(above)
	switch {
	case n == 0 || n == 1 && above[0] == ".":
		return true
	case above[n-1] != "shards":
		return false
	case n == 1 || n == 2 && above[0] == ".":
		return true
	}
	return sprint != "" && above[n-2] == sprint
}

// convJ3Sprint is the name of the directory a series is in; "" when the path does not end in one.
func convJ3Sprint(dir string) string {
	if name := convBase(dir); name != "." && name != ".." {
		return name
	}
	return ""
}

// convJ3KeySet is the set of keys a list of tokens names in a pass.
func convJ3KeySet(tokens []string, shardDir, sprint string) map[string]bool {
	set := map[string]bool{}
	for _, t := range tokens {
		set[convJ3Token(t, shardDir, sprint)] = true
	}
	return set
}

// convJ3Deferral is one finding a deferral record puts off to a step.
type convJ3Deferral struct{ Token, Step string }

// convJ3Deferrals reads a deferral record: each `deferred-to:` line takes the tokens of the `source:` line above
// it, and its step is the first word of its value.
func convJ3Deferrals(text []byte) []convJ3Deferral {
	var out []convJ3Deferral
	source := ""
	for _, line := range record.ConvRepairLines(text) {
		if rest, ok := record.ConvRepairLabel(line, "source"); ok {
			source = record.ConvRepairText(rest)
			continue
		}
		rest, ok := record.ConvRepairLabel(line, "deferred-to")
		if !ok {
			continue
		}
		step := convKToken(record.ConvRepairText(rest))
		for _, t := range record.ConvRepairTokens(source) {
			out = append(out, convJ3Deferral{t, step})
		}
		source = ""
	}
	return out
}

// convJ3Labels is a deferral record with each blank outside ASCII before a line's first colon made a space, so a
// label is read whatever blanks stand before it. What follows the colon is left as it is.
func convJ3Labels(text []byte) []byte {
	lines := strings.Split(string(text), "\n")
	for i, l := range lines {
		if name, value, ok := strings.Cut(l, ":"); ok {
			lines[i] = convElicSpaced(name) + ":" + value
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// convJ3OddSteps lists the deferrals of a record whose step holds a byte outside printable ASCII.
func convJ3OddSteps(text []byte) (out []string) {
	for _, d := range convJ3Deferrals(text) {
		if !convElicPlain(d.Step) {
			out = append(out, fmt.Sprintf("%s is deferred to %+q", d.Token, d.Step))
		}
	}
	return out
}

// convJ3Odd lists the deferrals of a record that a byte outside printable ASCII leaves in doubt: those whose step
// holds one, and the keys deferred to step that are read only once a blank outside ASCII is taken for a space. A
// step in printable ASCII is never listed, whatever it says.
func convJ3Odd(text []byte, step string) []string {
	out := convJ3OddSteps(text)
	seen := map[string]bool{}
	for _, d := range convJ3Deferrals(text) {
		seen[d.Token] = true
	}
	for _, d := range convJ3Deferrals([]byte(convElicSpaced(string(text)))) {
		if d.Step == step && !seen[d.Token] {
			out = append(out, d.Token+" stands in a source that holds a blank outside ASCII")
		}
	}
	return out
}

// convJ3In is what the arm judges a closing pass on.
type convJ3In struct {
	Keys       []string
	Repaired   map[string]bool
	Deferred   map[string][]string // by key, every step it is deferred to
	Introduced map[string]bool     // the keys the merge counted as written by the repair before this pass
	Pass       string
	Successor  string
}

// convJ3NoName is why a key that holds a blank outside ASCII stays open, and what closes it.
const convJ3NoName = " holds a blank that is no plain space, so no record can name it: name the files of the series without that blank"

// convJ3Judge says, per key left open, why it is. A deferral closes a key only when every one of them names the
// step after this one, and never a key a repair introduced.
func convJ3Judge(in convJ3In) (open []string) {
	for _, k := range in.Keys {
		steps := in.Deferred[k]
		other, away := "", false
		for _, s := range steps {
			if s != in.Successor {
				other, away = s, true
			}
		}
		switch {
		case convWideBlank(k):
			open = append(open, k+convJ3NoName)
		case in.Repaired[k]:
		case len(steps) == 0:
			open = append(open, k+" is repaired on no linked record of pass "+in.Pass+" and deferred by none")
		case in.Introduced[k]:
			open = append(open, k+" was introduced by the last repair, so only its own repair closes it, and it is deferred to '"+steps[len(steps)-1]+"'")
		case in.Successor == "":
			open = append(open, k+" is deferred to '"+steps[len(steps)-1]+"', and this step has no successor that carries a finding forward")
		case away:
			open = append(open, k+" is deferred to '"+other+"', not to "+in.Successor+", the step after this one")
		}
	}
	return open
}

// convJ3Named says whether a text names a key: the key stands in it whole, with no letter, digit, `.`, `_`, `/`
// or `-` right before it and no letter, digit, `.` or `-` right after it.
func convJ3Named(text []byte, key string) bool {
	s := string(convJ3Text(text))
	word := func(c byte) bool {
		return base.IsDigitC(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.' || c == '-'
	}
	for at := 0; key != ""; at++ {
		i := strings.Index(s[at:], key)
		if i < 0 {
			break
		}
		at += i
		end := at + len(key)
		before := at > 0 && (word(s[at-1]) || s[at-1] == '_' || s[at-1] == '/')
		if !before && (end == len(s) || !word(s[end])) {
			return true
		}
	}
	return false
}

// convJ3DeferralName says whether a file name is a deferral record's.
func convJ3DeferralName(name string) bool {
	const mid = "-deferral-p"
	i := strings.Index(name, mid)
	return i >= 0 && name[0] != '.' && strings.HasSuffix(name[i+len(mid):], ".md")
}

// convJ3Loose is the key a token names in a pass when whatever stands before the pass's shard directory is let
// go. It is read only where a match keeps a finding open.
func convJ3Loose(token, shardDir string) string {
	if rest, ok := strings.CutPrefix(token, shardDir+"/"); ok {
		token = rest
	} else if _, rest, ok := strings.Cut(token, "/"+shardDir+"/"); ok {
		token = rest
	}
	file, id, ok := strings.Cut(token, "#")
	if !ok || strings.Contains(file, "/") {
		return token
	}
	return convJ3ShardName(file) + "#" + id
}

// convJ3IntroducedKeys is the set of keys a pass's repair_introduced_keys value names.
func convJ3IntroducedKeys(value, shardDir, sprint string) map[string]bool {
	tokens := append(record.ConvRepairTokens(value), record.ConvRepairTokens(convHWide(value))...)
	set := convJ3KeySet(tokens, shardDir, sprint)
	for _, t := range tokens {
		set[convJ3Loose(t, shardDir)] = true
	}
	return set
}

// convJ3DeferredKeys lists, by key, the steps a pass's deferral record puts it off to. A token qualified by
// another directory defers nothing here to the successor; one that puts the key off to any other step counts.
func convJ3DeferredKeys(deferrals []convJ3Deferral, shardDir, sprint, successor string) map[string][]string {
	steps := map[string][]string{}
	for _, d := range deferrals {
		key := convJ3Token(d.Token, shardDir, sprint)
		steps[key] = append(steps[key], d.Step)
		if loose := convJ3Loose(d.Token, shardDir); loose != key && d.Step != successor {
			steps[loose] = append(steps[loose], d.Step)
		}
	}
	return steps
}
