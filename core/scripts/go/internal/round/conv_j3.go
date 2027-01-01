package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Arm J3 runs for the gate's verdict alone. Its first half holds the closing pass to its own MAJORs, its second
// the step's context digest to the findings other steps deferred to this one.

// convJ3Stop is the answer of an arm of this file, or of the opening-pass join, that could not run.
func (r *convRun) convJ3Stop(arm string, err error) *base.Result {
	res := convCouldNotRun(r.w, r.mode, "%s: arm %s cannot judge the series: %v", ConvergeVerb, arm, err)
	return &res
}

// convJ3Dir is the directory of a series, ready to be put before a name, and its sprint name.
func (r *convRun) convJ3Dir(file string) (dir, sprint string) {
	dir = convDir(file)
	return strings.TrimSuffix(dir, "/") + "/", convJ3Sprint(convAbs(r.w, dir))
}

// convJ3Record is one repair record of a pass, as it was read.
type convJ3Record struct {
	Name string
	Text []byte
	Rec  record.ConvRepairRecord
}

// convJ3Records reads the two repair records a pass of a series may have.
func (r *convRun) convJ3Records(dir string, s convJ3Subject) (out []convJ3Record, err error) {
	for _, mid := range []string{"-repair-p", "-serial-repair-p"} {
		name := s.Stem + mid + s.Pass + ".md"
		f, err := r.convFile(dir + name)
		if err != nil {
			return nil, err
		}
		if f.There && !r.convNotText(dir+name, f.Data) {
			text := convJ3Text(f.Data)
			out = append(out, convJ3Record{Name: name, Text: text, Rec: record.ConvRepairParse(text)})
		}
	}
	return out, nil
}

// convArmJ3: every MAJOR of a pass that closes the series is repaired on a record of that pass, or deferred to
// the step after this one. The answer is non-nil only when the arm could not run.
func (r *convRun) convArmJ3() *base.Result {
	p := r.passes[r.convLast()]
	declared := convJ3Count(p.Major)
	if p.Verdict != convVerdictMet || declared == 0 {
		return nil
	}
	name := convBase(p.File)
	saw := name + " closes the series with findings_major " + p.Major
	s, ok := convJ3SubjectOf(name)
	if !ok {
		r.unjudge("J3", convWhyUnreadable, saw+", and its name is not <stem>-adversarial-p<M>.md, so no repair or deferral record can be found for it.")
		return nil
	}
	dir, sprint := r.convJ3Dir(p.File)
	records, err := r.convJ3Records(dir, s)
	if err != nil {
		return r.convJ3Stop("J3", err)
	}
	notarized := convJ3Notarized(ConvBlockField(p.Data, "artifact_sha"))
	var tokens, read []string
	for _, rec := range records {
		if convJ3Structured(rec.Text) {
			read = append(read, rec.Name)
			tokens = append(tokens, convJ3Repaired(rec.Rec, notarized)...)
		}
	}
	deferral := dir + s.Stem + "-deferral-p" + s.Pass + ".md"
	f, err := r.convFile(deferral)
	if err != nil {
		return r.convJ3Stop("J3", err)
	}
	if r.convNotText(deferral, f.Data) {
		f.Data = nil
	}
	keys, heads := convJ3Keys(name, p.Data, false)
	next, context := convJ3Next(s.Stem)
	in := convJ3In{
		Keys:       keys,
		Repaired:   convJ3KeySet(tokens, s.ShardDir(), sprint),
		Deferred:   convJ3DeferredKeys(convJ3Deferrals(convJ3Text(f.Data)), s.ShardDir(), sprint, next),
		Introduced: convJ3IntroducedKeys(ConvBlockField(p.Data, "repair_introduced_keys"), s.ShardDir(), sprint),
		Pass:       s.Pass,
		Successor:  next,
	}
	// What arm R derived is as much the last repair's as what the pass declares: a pass that declares less closes no more.
	for _, k := range r.rr.derived[p.File] {
		in.Introduced[k] = true
	}
	open := convJ3Judge(in)
	if n := convJ3Unkeyed(declared, heads, len(keys)); n > 0 {
		open = append(open, fmt.Sprintf("%d MAJOR(s) have no key: under `## Findings` no `### F-<n> — MAJOR — <title>` heading with an id of its own names them", n))
	}
	if len(open) == 0 {
		return nil
	}
	saw += ", and MAJORs are left open: " + strings.Join(open, "; ")
	if _, ok := r.convKBinds("J3", convJ3Release, saw); !ok {
		return nil
	}
	have := "none"
	if len(read) > 0 {
		have = strings.Join(read, ", ")
	}
	fix := "have a remediator repair each one in " + s.Stem + "-repair-p" + s.Pass + ".md, as an entry whose `source:` is its key <shard-file>#<id>, with `disposition: repaired` under an `artifact_sha_before:` this pass notarized"
	if next != "" {
		fix += "; or defer it in " + deferral + " with a `- source: <key>` line and a `- deferred-to: " + next + "` line, and restate the key in " + context
	}
	r.fail("J3", p.File, saw+" (repair records read: "+have+"). Fix: "+fix+"; or run another pass of this series.")
	return nil
}

// convArmJ3Deferral: every finding a deferral record in the sprint puts off to this series' step is named in the
// step's context digest. It asks whatever the last pass stamps. The answer is non-nil only when the arm could
// not run.
func (r *convRun) convArmJ3Deferral() *base.Result {
	last := r.passes[r.convLast()].File
	s, ok := convJ3SubjectOf(convBase(last))
	if !ok {
		return nil
	}
	context := convJ3ContextOf(s.Stem)
	if context == "" {
		return nil
	}
	dir, _ := r.convJ3Dir(last)
	names, err := r.w.FS.ReadDir(convDir(last))
	if err != nil {
		return r.convJ3Stop("J3-DEFERRAL", fmt.Errorf("the deferral records beside %s cannot be listed: %w", base.ShownName(last), err))
	}
	type owed struct{ Token, Record string }
	var in []owed
	var odd []string
	for _, n := range names {
		if !convJ3DeferralName(n) {
			continue
		}
		f, err := r.convFile(dir + n)
		if err != nil {
			return r.convJ3Stop("J3-DEFERRAL", err)
		}
		// A label behind a blank outside ASCII is one in some locales and none in others, and a finding owed in
		// either reading is owed.
		plain := convJ3Text(f.Data)
		wide := convJ3Labels(plain)
		for _, d := range append(convJ3Deferrals(plain), convJ3Deferrals(wide)...) {
			if o := (owed{d.Token, n}); d.Step == s.Stem && !slices.Contains(in, o) {
				in = append(in, o)
			}
		}
		for _, why := range append(convJ3OddSteps(plain), convJ3Odd(wide, s.Stem)...) {
			if why += " (" + n + ")"; !slices.Contains(odd, why) {
				odd = append(odd, why)
			}
		}
		if why := convHBytes(f.Data); why != "" {
			odd = append(odd, why+" ("+n+")")
		}
	}
	if len(odd) > 0 {
		saw := "deferrals beside " + last + " hold a byte outside printable ASCII: " + strings.Join(odd, "; ")
		if _, ok := r.convKBinds("J3-DEFERRAL", convJ3Release, saw); ok {
			r.fail("J3-DEFERRAL", last, saw+". Fix: write each record's `source:` and `deferred-to:` lines again in ASCII, the second with the name of the one step that answers the finding.")
		}
	}
	if len(in) == 0 {
		return nil
	}
	f, err := r.convFile(dir + context)
	if err != nil {
		return r.convJ3Stop("J3-DEFERRAL", err)
	}
	var missing []string
	for _, o := range in {
		if !convJ3Named(f.Data, o.Token) {
			missing = append(missing, o.Token+" ("+o.Record+")")
		}
	}
	if len(missing) == 0 {
		return nil
	}
	saw := "findings deferred to " + s.Stem + " are not named in " + dir + context
	if !f.There {
		saw += ", which is not on disk"
	}
	saw += ": " + strings.Join(missing, "; ")
	if _, ok := r.convKBinds("J3-DEFERRAL", convJ3Release, saw); ok {
		r.fail("J3-DEFERRAL", dir+context, saw+". Fix: restate each key verbatim in "+dir+context+" as an input this step answers.")
	}
	return nil
}
