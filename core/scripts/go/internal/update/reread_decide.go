package update

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const rereadUsage = "--theirs <commit> [--dist <repository>] [--record]"

// rereadArgs is a call of `reread`, read.
type rereadArgs struct {
	Dist, Theirs string
	Record       bool
}

func rereadParse(args []string) (a rereadArgs, why string) {
	for i := 0; i < len(args); i++ {
		to := &a.Dist
		switch args[i] {
		case "--record":
			if a.Record {
				return a, "--record is given twice"
			}
			a.Record = true
			continue
		case "--theirs":
			to = &a.Theirs
		case "--dist":
		default:
			return a, fmt.Sprintf("%q is none of its arguments", args[i])
		}
		if *to != "" {
			return a, args[i] + " is given twice"
		}
		if i++; i == len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
			return a, args[i-1] + " needs a value"
		}
		*to = args[i]
	}
	if a.Theirs == "" {
		return a, "--theirs <commit> is missing"
	}
	return a, ""
}

// rereadSpan is a run of lines, both ends in it. A whole file has no span.
type rereadSpan struct{ First, Last int }

func rereadIn(spans []rereadSpan, line int) bool {
	return len(spans) == 0 || slices.ContainsFunc(spans, func(s rereadSpan) bool { return s.First <= line && line <= s.Last })
}

// rereadPair is one core file at the commit an entry is compared from, and at theirs.
type rereadPair struct{ Ref, Target string }

// rereadAsk is one decision of the pull about one layer entry.
type rereadAsk struct {
	Entry, Status, Clause, Digest string // no Clause for an override: its decision is no line of the register
	Pair                          rereadPair
	Sections                      []string // as the entry names them; none: the whole file
	From, To                      []rereadSpan
	Used                          []rereadRename
	Proven                        bool
	Moved                         bool   // a section of it stands under another heading than before
	Why                           string // why a proven one is asked all the same
	Earlier                       string // when the entry's last decision was recorded; "" for none
}

// rereadPlan is every decision of the pull. Record is those a program may write, Ask the rest.
type rereadPlan struct{ Record, Ask []rereadAsk }

// rereadSections finds the sections an entry names on both sides. ok is false when one is missing on a side.
func rereadSections(from, to string, names []string) (a, b []rereadSpan, ok bool) {
	for _, name := range names {
		words := classifyLayerSought(name)
		f1, l1, ok1 := SectSpan([]byte(from), words)
		f2, l2, ok2 := SectSpan([]byte(to), words)
		if !ok1 || !ok2 {
			return nil, nil, false
		}
		a, b = append(a, rereadSpan{f1, l1}), append(b, rereadSpan{f2, l2})
	}
	return a, b, true
}

func rereadWithin(pieces []rereadPiece, span rereadSpan) []rereadPiece {
	return slices.DeleteFunc(slices.Clone(pieces), func(p rereadPiece) bool { return !rereadIn([]rereadSpan{span}, p.Line) })
}

// rereadPlanOf reads a judged layer. The installed engine finds a recorded decision by its digest alone, whatever clause
// it was written for: so an entry is recorded only when every decision its digest stands for is open and proven.
func rereadPlanOf(j *classifyLayerJudge, names rereadNames, dates []string) (plan rereadPlan) {
	in := j.in
	entries := map[string]classifyLayerEntry{}
	for _, e := range slices.Concat(in.Overrides, in.Extensions) {
		entries[e.Path] = e
	}
	open := map[string][]classifyLayerReading{} // by entry and digest
	for _, r := range j.read {
		if r.Verdict == "" {
			open[r.Entry+"\t"+r.Digest] = append(open[r.Entry+"\t"+r.Digest], r)
		}
	}
	for _, r := range j.read {
		if r.Verdict != "" || !in.Known.level(r.Status, classifyLayerAsked) {
			continue
		}
		e := entries[r.Entry]
		a := rereadAsk{Entry: r.Entry, Status: r.Status, Clause: in.Known.clause(r.Status), Digest: r.Digest, Pair: rereadPair{in.Base, r.Target}}
		switch r.Status {
		case classifyLayerAnchorDrift:
			a.Sections = classifyLayerExtends(e.Text, r.Target)
		case classifyLayerSuperseded:
			a.Pair.Ref = in.Bases[checks.LayerField(e.Text, "base_sha")].Release
			for _, p := range classifyLayerParts(checks.LayerField(e.Text, "shadows")) {
				if p.File == r.Target && p.Anchor != "" {
					a.Sections = append(a.Sections, p.Anchor)
				}
			}
		}
		rereadProve(&a, in, names)
		a.Why, a.Earlier = rereadHeld(in, e, r, names, open[r.Entry+"\t"+r.Digest], dates)
		if a.Proven && a.Why == "" {
			plan.Record = append(plan.Record, a)
		} else {
			plan.Ask = append(plan.Ask, a)
		}
	}
	for _, l := range j.rows {
		if l.Status != classifyLayerSectionDrift {
			continue
		}
		e := entries[l.Entry]
		ref := in.Bases[checks.LayerField(e.Text, "base_sha")].Release
		at := map[string]int{}
		for _, p := range classifyLayerParts(checks.LayerField(e.Text, "shadows")) {
			if p.Anchor == "" || !in.at(in.Theirs, p.File).There {
				continue
			}
			i, had := at[p.File]
			if !had {
				i, at[p.File] = len(plan.Ask), len(plan.Ask)
				plan.Ask = append(plan.Ask, rereadAsk{Entry: l.Entry, Status: l.Status, Pair: rereadPair{ref, p.File}})
			}
			plan.Ask[i].Sections = append(plan.Ask[i].Sections, p.Anchor)
		}
		for _, i := range at {
			rereadProve(&plan.Ask[i], in, names)
			plan.Ask[i].Why = "an override is always asked"
		}
	}
	// Two entries with the same text share their digest, and one record would answer both.
	plan.Record = slices.DeleteFunc(plan.Record, func(a rereadAsk) bool {
		shared := slices.ContainsFunc(plan.Ask, func(o rereadAsk) bool { return o.Digest == a.Digest && o.Entry != a.Entry })
		if shared {
			a.Why = "another entry with the same text is asked, and one record would answer both"
			plan.Ask = append(plan.Ask, a)
		}
		return shared
	})
	plan.sort()
	return plan
}

// rereadProve fills in where the core text of a decision lies, and whether names are all that changed in it.
func rereadProve(a *rereadAsk, in *classifyLayerInput, names rereadNames) {
	from, to := in.at(a.Pair.Ref, a.Pair.Target), in.at(in.Theirs, a.Pair.Target)
	if !from.There || !to.There {
		return
	}
	was, now := names.pieces(from.Text, false), names.pieces(to.Text, false)
	if len(a.Sections) == 0 {
		if a.Status == classifyLayerHookDrift {
			a.Used, a.Proven = names.proven(was, now)
			a.Proven = a.Proven && names.lined(strings.Split(from.Text, "\n"), strings.Split(to.Text, "\n"))
		}
		return
	}
	var ok bool
	if a.From, a.To, ok = rereadSections(from.Text, to.Text, a.Sections); !ok {
		return
	}
	for i := range a.From {
		if !slices.Equal(rereadParents(from.Text, a.From[i].First), rereadParents(to.Text, a.To[i].First)) {
			a.Moved = true
		}
	}
	if a.Status != classifyLayerAnchorDrift {
		return
	}
	for i := range a.From {
		x, y := rereadWithin(was, a.From[i]), rereadWithin(now, a.To[i])
		lined := names.lined(strings.Split(from.Text, "\n")[a.From[i].First-1:a.From[i].Last], strings.Split(to.Text, "\n")[a.To[i].First-1:a.To[i].Last])
		used, ok := names.proven(x, y)
		if !lined || !ok && !slices.EqualFunc(x, y, rereadPiece.same) {
			a.Used, a.Proven = nil, false
			return
		}
		a.Used = append(a.Used, used...)
	}
	a.Proven = len(a.Used) > 0 && !a.Moved
}

// rereadHeld says why an entry is asked although only names changed in its core text; "" when nothing holds it.
func rereadHeld(in *classifyLayerInput, e classifyLayerEntry, r classifyLayerReading, names rereadNames, open []classifyLayerReading, dates []string) (why, earlier string) {
	old := ""
	if was := in.at(in.Base, r.Target); was.There {
		old = classifyLayerDigest(e.Blob, was.Blob)
	}
	last, decided := "", false
	for i, rec := range in.Register {
		if at := base.LowerASCII(strings.ReplaceAll(rec.Entry, "//", "/")); at == base.LowerASCII(e.Path) || strings.HasSuffix(at, "/"+base.LowerASCII(e.Path)) {
			last, decided = rec.Verdict, true
		}
		if rec.Digest == old && rec.Verdict == ClassifyKeepVerdict && rec.Read { // the engine takes none without its two lines
			if earlier = "an unknown day"; i < len(dates) && dates[i] != "" {
				earlier = dates[i]
			}
		}
		if (rec.Digest == r.Digest || rec.Digest == old) && rec.Verdict != ClassifyKeepVerdict {
			why = "a decision recorded on it says " + base.ShownName(rec.Verdict)
		}
	}
	for _, o := range open {
		if o.Status != r.Status {
			why = cmp.Or(why, "it is asked about "+o.Status+" too, and one record would answer both")
		}
	}
	switch hits := names.finder.Find(e.Text); {
	case r.Digest == classifyLayerUnkeyable:
		return "there is no digest to record a decision under", earlier
	case last != "" && last != ClassifyKeepVerdict:
		return "the last decision recorded on it says " + base.ShownName(last), earlier
	case why != "":
		return why, earlier
	case decided && earlier == "":
		return "the decision recorded on it was made on another text of it or of its core, or does not say what was read", earlier
	case rereadSecond(e.Text, r.Target) != "":
		return "its front matter names " + base.ShownName(rereadSecond(e.Text, r.Target)) + " too, which was not compared", earlier
	case len(hits) > 0:
		return fmt.Sprintf("it names %s itself, at line %d", hits[0].Old, hits[0].Line), earlier
	}
	if signs := names.signs.find(e.Text); len(signs) > 0 {
		return fmt.Sprintf("it holds %s, which may mean a deleted file or how one was called, at line %d", base.ShownName(signs[0].Text), signs[0].Line), earlier
	}
	now := oldSignLong.FindAllString(in.at(in.Theirs, r.Target).Text, -1)
	for _, f := range oldSignLong.FindAllString(in.at(in.Base, r.Target).Text, -1) {
		if !slices.Contains(now, f) && slices.Contains(oldSignLong.FindAllString(e.Text, -1), f) {
			return "it holds " + f + ", which its core text no longer has", earlier
		}
	}
	return "", earlier
}

var rereadFile = regexp.MustCompile(`[^\s,;:'"#\[\]]+\.([mM][dD]|ya?ml|json)`)

// rereadCorePath is a core file as an entry names it, less what stands in front of its place in the skill.
func rereadCorePath(p string) string {
	for _, front := range []string{"./", "core/", ".claude/", "skills/ai-dlc/"} {
		p = strings.TrimPrefix(p, front)
	}
	return p
}

// rereadSecond is a file besides the target that the front matter of an entry names; the engine reads only the first.
func rereadSecond(text, target string) string {
	for i, l := range strings.Split(text, "\n") {
		if i > 0 && strings.HasPrefix(l, "---") {
			break
		}
		for _, f := range rereadFile.FindAllString(l, -1) {
			if rereadCorePath(f) != rereadCorePath(target) {
				return f
			}
		}
	}
	return ""
}

// rereadLine is one line of the register that a program wrote.
type rereadLine struct {
	Clause   string        `json:"clause"`
	Entry    string        `json:"entry"`
	Digest   string        `json:"subject_digest"`
	Verdict  string        `json:"verdict"`
	Recorded string        `json:"recorded_utc"`
	Reason   string        `json:"reason"`
	Read     rereadRead    `json:"read"`
	By       string        `json:"recorded_by,omitempty"`
	Proof    []rereadProof `json:"proof,omitempty"`
}

type rereadRead struct {
	Entry string `json:"entry_line"`
	Core  string `json:"core_line"`
}

type rereadProof struct {
	Old     string `json:"old"`
	Form    string `json:"form,omitempty"`
	Command string `json:"command"`
	Places  int    `json:"places"`
}

func rereadCounted(used []rereadRename) (out []rereadProof) {
	for _, u := range used {
		i := slices.IndexFunc(out, func(p rereadProof) bool { return p.Old == u.Old && p.Form == u.Form && p.Command == u.Command })
		if i < 0 {
			i, out = len(out), append(out, rereadProof{Old: u.Old, Form: u.Form, Command: u.Command})
		}
		out[i].Places++
	}
	return out
}

func rereadJSON(l rereadLine) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(l)
	return b.String(), err
}

// rereadQuoted is the first line of a text that the engine takes as evidence in every locale.
func rereadQuoted(text string) string {
	for _, l := range strings.Split(text, "\n") {
		l = classifyLayerTrim(l)
		if strings.IndexFunc(l, func(r rune) bool { return r < ' ' || r > '~' }) < 0 && classifyLayerQuotes(l, text) {
			return l
		}
	}
	return ""
}

// rereadBy names the program that wrote a record.
func rereadBy(version string) string { return "ai-dlc-update " + RereadVerb + ", release " + version }

func rereadReason(a rereadAsk, by, since string) string {
	last := "no earlier decision existed"
	if a.Earlier != "" {
		last = "the earlier decision of " + a.Earlier + " is carried"
	}
	return "Written by " + by + ". Only names changed in this core text since " + since + ": each is in proof. Nobody read the entry; " + last + "."
}

// rereadAgain says what is wrong with a judgement made with the new records in it: they answer the decisions they were
// written for, and no other.
func rereadAgain(before, after *classifyLayerJudge, wrote []rereadAsk) string {
	key := func(entry, digest string) string { return entry + "\t" + digest }
	mine := map[string]bool{}
	for _, a := range wrote {
		mine[key(a.Entry, a.Digest)] = true
	}
	was := map[string]bool{}
	for _, r := range before.read {
		if r.Verdict == "" {
			was[key(r.Entry, r.Digest)+"\t"+r.Status] = true
		}
	}
	for _, r := range after.read {
		k := key(r.Entry, r.Digest)
		switch open := r.Verdict == ""; {
		case mine[k] && open:
			return "the record for " + base.ShownName(r.Entry) + " does not answer " + r.Status
		case !mine[k] && was[k+"\t"+r.Status] != open:
			return "a record would answer " + r.Status + " on " + base.ShownName(r.Entry) + ", which it was not written for"
		}
	}
	return ""
}

// rereadShown is what `reread` prints.
type rereadShown struct {
	Plan   rereadPlan
	Wrote  bool
	Base   string
	Theirs string
	Dist   string
	Core   func(ref, target string) string
	Names  rereadNames
}

func rereadLines(lines []int) string {
	var out []string
	for _, l := range slices.Compact(slices.Sorted(slices.Values(lines))) {
		out = append(out, strconv.Itoa(l))
	}
	return strings.Join(out, ", ")
}

func (s rereadShown) Outcome() string {
	if len(s.Plan.Ask) == 0 {
		return "none"
	}
	return "asked"
}

// Text is the outcome on the first line, the decisions a program took or can take, and then, core file by core file, what
// is left to read and who asks for it.
func (s rereadShown) Text() (string, error) {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("%s", s.Outcome())
	first, carried := 0, 0
	for _, a := range s.Plan.Record {
		if a.Earlier == "" {
			first++
		} else {
			carried++
		}
	}
	for _, group := range []struct {
		n     int
		bare  bool
		wrote string
	}{{carried, false, "recorded without a reading, the earlier decision carried"}, {first, true, "recorded without a reading, no earlier decision"}} {
		word := group.wrote
		if !s.Wrote {
			word = "not recorded yet, --record writes it: " + strings.TrimPrefix(word, "recorded ")
		}
		p("\n%s: %d", word, group.n)
		for _, a := range s.Plan.Record {
			if (a.Earlier == "") != group.bare {
				continue
			}
			p("- %s, %s on %s%s", base.ShownName(a.Entry), a.Clause, a.Pair.Target, rereadNamed(a.Sections))
			for _, u := range rereadCounted(a.Used) {
				p("  %s", rereadRow(u))
			}
		}
	}
	p("\nstill asked: %d", len(s.Plan.Ask))
	for i := 0; i < len(s.Plan.Ask); {
		end := i
		for end < len(s.Plan.Ask) && s.Plan.Ask[end].Pair == s.Plan.Ask[i].Pair {
			end++
		}
		if err := s.file(p, s.Plan.Ask[i:end]); err != nil {
			return "", err
		}
		i = end
	}
	return b.String(), nil
}

func rereadNamed(sections []string) string {
	if len(sections) == 0 {
		return ", the whole file"
	}
	var out []string
	for _, s := range sections {
		out = append(out, "'"+base.ShownName(s)+"'")
	}
	return ", " + strings.Join(out, ", ")
}

func rereadRow(u rereadProof) string {
	return strings.TrimSuffix(u.Old[strings.LastIndex(u.Old, "/")+1:]+" "+u.Form, " ") + " -> " + u.Command
}

// seen is what one decision has to read. A section is compared with its own old text and not with the file's: what left it
// for another place is gone from it.
func (s rereadShown) seen(a rereadAsk, was, now []rereadPiece) (passages []rereadPassage, left []rereadLeft) {
	if len(a.From) == 0 {
		return s.Names.compare(was, now)
	}
	for i := range a.From {
		x, l := s.Names.compare(rereadWithin(was, a.From[i]), rereadWithin(now, a.To[i]))
		passages, left = append(passages, x...), append(left, l...)
	}
	return passages, left
}

// at is where a passage stands, the new text first; it tells two passages of one file apart, with what they hold.
func (x rereadPassage) at() (first int, key string) {
	for _, p := range slices.Concat(x.To, x.From) {
		if first == 0 {
			first = p.Line
		}
		key += strconv.Itoa(p.Line) + " " + p.Text + "\n"
	}
	return first, strconv.Itoa(len(x.To)) + "\n" + key
}

// file prints one core file: the passages of the sections that are asked about, once, and each entry with its own.
func (s rereadShown) file(p func(string, ...any), asks []rereadAsk) error {
	at := asks[0].Pair
	was, now := s.Core(at.Ref, at.Target), s.Core(s.Theirs, at.Target)
	x, y := s.Names.pieces(was, true), s.Names.pieces(now, true)
	var passages []rereadPassage
	var left []rereadLeft
	mine := map[string][]int{} // the asks that need a passage, by its key
	for i, a := range asks {
		part, names := s.seen(a, x, y)
		for _, one := range part {
			_, key := one.at()
			if mine[key] == nil {
				passages = append(passages, one)
			}
			mine[key] = append(mine[key], i)
		}
		for _, one := range names {
			if !slices.ContainsFunc(left, func(l rereadLeft) bool { return l.From == one.From && l.To == one.To }) {
				left = append(left, one)
			}
		}
	}
	slices.SortStableFunc(passages, func(a, b rereadPassage) int {
		p, _ := a.at()
		q, _ := b.at()
		return cmp.Compare(p, q)
	})
	p("\n== %s, %s..%s", classifyLayerCorePath(at.Target), classifyLayerShort(at.Ref), classifyLayerShort(s.Theirs))
	for k, a := range asks {
		var own []int
		for i, x := range passages {
			if _, key := x.at(); slices.Contains(mine[key], k) {
				own = append(own, i+1)
			}
		}
		read := "passages " + rereadLines(own)
		switch {
		case len(own) == 0:
			read = "no passage: nothing but names, line breaks or blanks at the end of a line changed"
		case len(own) == len(passages):
			read = "every passage below"
		}
		if a.Moved {
			read += "; the section stands under another heading than before"
		}
		if a.Proven {
			read += "; asked because " + a.Why
		}
		p("- %s%s: %s", base.ShownName(a.Entry), rereadNamed(a.Sections), read)
		if a.Clause == "" {
			p("  %s: settle it, from the project's root, with\n    %s", a.Status, NextStep(ApplyReadoptVerb, "--dist", s.Dist, "--theirs", s.Theirs, a.Entry))
			continue
		}
		line, err := rereadJSON(rereadLine{Clause: a.Clause, Entry: a.Entry, Digest: a.Digest})
		if err != nil {
			return err
		}
		p("  %s", strings.TrimSuffix(line, "\n"))
	}
	type row struct {
		rereadProof
		lines []int
	}
	var rows []row
	for _, l := range left {
		for _, u := range rereadCounted(l.Used) {
			i := slices.IndexFunc(rows, func(r row) bool { return r.Old == u.Old && r.Form == u.Form && r.Command == u.Command })
			if i < 0 {
				i, rows = len(rows), append(rows, row{rereadProof: rereadProof{Old: u.Old, Form: u.Form, Command: u.Command}})
			}
			rows[i].Places += u.Places
			rows[i].lines = append(rows[i].lines, l.To)
		}
	}
	if len(rows) > 0 {
		p("left out, only a name changed at these lines:")
		for _, r := range rows {
			p("  %s: %s", rereadRow(r.rereadProof), rereadLines(r.lines))
		}
	}
	where := ""
	for i, x := range passages {
		text, first := now, x.To
		if len(first) == 0 {
			text, first = was, x.From
		}
		if at := rereadWhere(text, first[0].Line); at != where {
			where = at
			p("%s", classifyLayerLine(where))
		}
		open := ""
		if first[0].Open != "" {
			open = " " + classifyLayerLine(first[0].Open)
		}
		p("[%d]%s", i+1, open)
		for _, q := range x.From {
			p("  -%d %s", q.Line, classifyLayerLine(q.Text))
		}
		for _, q := range x.To {
			p("  +%d %s", q.Line, classifyLayerLine(q.Text))
		}
	}
	return nil
}

func (p *rereadPlan) sort() {
	order := func(a, b rereadAsk) int {
		return cmp.Or(cmp.Compare(a.Pair.Target, b.Pair.Target), cmp.Compare(a.Pair.Ref, b.Pair.Ref), cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Status, b.Status))
	}
	slices.SortStableFunc(p.Record, order)
	slices.SortStableFunc(p.Ask, order)
}
