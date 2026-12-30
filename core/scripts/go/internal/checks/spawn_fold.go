package checks

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// SpawnFoldVerb is the rule on a bug fix folded into a sprint that has an architecture step: an architect,
// dispatched after the fix's one-shot review, disposed of the folded story.
const SpawnFoldVerb = "check fold-architect"

// The words Values["outcome"] takes for the fold rule, beside pass and findings.
const (
	SpawnOutcomeNotOwed     = "not-owed"
	SpawnOutcomePreAdoption = "pre-adoption"
)

func init() {
	base.Register(base.Verb{
		Name:  SpawnFoldVerb,
		Usage: "<residue> <one-shot> [--ledger f] [--snapshot f] [--route f] [--sprint-status f] [--variant v]",
		Run:   SpawnFold,
	})
}

const spawnRouteStep = "core/skills/ai-dlc/steps/route-fresh-start.md"

// SpawnFold is the verb. Exit 0 with outcome pass, or not-owed when the sprint's variant runs no
// architecture step; 0 with SKIP pre-adoption when the ledger is from before its rows carried ids; 1 a
// finding; 2 it could not be decided. The residue is opened only once the fold is owed and the ledger can
// answer.
func SpawnFold(w base.World, args []string) base.Result {
	refuse := func(err error) base.Result { return checksRefuse(w, "%s: %v", SpawnFoldVerb, err) }
	vals, words, err := spawnArgs(args, "--ledger", "--snapshot", "--route", "--sprint-status", "--variant")
	if err != nil {
		return refuse(err)
	}
	if len(words) != 2 || words[0] == "" || words[1] == "" {
		return base.Usage(w, SpawnFoldVerb)
	}
	variant, from, err := spawnFoldVariant(w, vals)
	if err != nil {
		res := refuse(err)
		var differ *spawnVariantsDiffer
		if errors.As(err, &differ) && differ.files {
			// Each line is printed by itself: one text with line ends in it would be printed quoted, as one line.
			if _, text, err := spawnRouteText(w, vals["--route"]); err != nil {
				checksSay(w.Stderr, "%s: no command is given: %v", SpawnFoldVerb, err)
			} else {
				for _, line := range spawnVariantWay(string(text), differ.snapshot, differ.status) {
					checksSay(w.Stderr, "%s", line)
				}
			}
		}
		return res
	}
	if variant != "" {
		route, text, err := spawnRouteText(w, vals["--route"])
		if err != nil {
			return refuse(err)
		}
		runs, known, err := spawnRouteArchitecture(string(text), variant)
		if err != nil {
			return refuse(checksErrorf("%s: %v", route, err))
		}
		if !known {
			return refuse(checksErrorf("variant %s (from %s) is not a row of the variant table in %s", spawnShown(variant), from, route))
		}
		if !runs {
			checksSay(w.Stdout, "NOT-OWED: variant %s (from %s) runs no architecture step, so no fold architect is owed.\n", variant, from)
			return base.Result{Values: map[string]string{"outcome": SpawnOutcomeNotOwed, "variant": variant}}
		}
	}
	return spawnFoldJudge(w, words[0], words[1], vals["--ledger"], variant, refuse)
}

// spawnRouteText reads the route step that holds the variant table: the file named, else the layout's own.
func spawnRouteText(w base.World, named string) (route string, text []byte, err error) {
	route = named
	if route == "" {
		rel, ok := base.InLayout(w.Layout, spawnRouteStep)
		if !ok {
			return "", nil, errors.New("the layout places no route step; give --route")
		}
		route = w.Root + "/" + rel
	}
	text, err = spawnMust(w, route, "the route step")
	return route, text, err
}

// spawnVariantsDiffer is the refusal of a sprint status that names another variant than the record read before it.
type spawnVariantsDiffer struct {
	error
	snapshot, status string // the two variants
	files            bool   // no flag named either, so both are from the files a call reads by itself
}

// spawnMust reads a file that has to be there.
func spawnMust(w base.World, p, what string) ([]byte, error) {
	data, there, err := spawnInput(w, p)
	if err == nil && !there {
		err = checksErrorf("%s is not there", p)
	}
	if err != nil {
		return nil, checksErrorf("%s: %v", what, err)
	}
	return data, nil
}

// spawnStatusFS shows one named file in the place where a view of the sprint status is read, and keeps why it could not
// be read.
type spawnStatusFS struct {
	base.FS
	view, at string
	unread   *error
}

func (s spawnStatusFS) to(p string) string {
	if p == s.view {
		return s.at
	}
	return p
}
func (s spawnStatusFS) ReadFile(p string) ([]byte, error) {
	data, err := s.FS.ReadFile(s.to(p))
	if p == s.view {
		*s.unread = err
	}
	return data, err
}
func (s spawnStatusFS) Stat(p string) (base.Info, error)  { return s.FS.Stat(s.to(p)) }
func (s spawnStatusFS) Lstat(p string) (base.Info, error) { return s.FS.Lstat(s.to(p)) }

// spawnStatusLook says whether a sprint status is there, and does not read it. A path that holds anything but a file is
// an error.
func spawnStatusLook(w base.World, p string) (bool, error) {
	st, err := w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) || err == nil && st.IsDir {
		if _, err = w.FS.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, checksErrorf("%s cannot be looked at: %v", p, err)
		}
		return false, checksErrorf("%s is no file that can be read", p)
	}
	if err == nil && !st.IsRegular {
		err = errors.New("it is not a plain file")
	}
	if err != nil {
		return false, checksErrorf("%s cannot be read: %v", p, err)
	}
	return true, nil
}

// spawnFoldVariant is the sprint's variant and where it was read: --variant, else the snapshot, else the
// sprint status. "" is a sprint that names none, and its fold is owed. The first two must agree with the
// sprint status when that names one.
func spawnFoldVariant(w base.World, vals map[string]string) (variant, from string, err error) {
	variant, from = vals["--variant"], "--variant"
	if variant == "" {
		at, named := vals["--snapshot"], vals["--snapshot"] != ""
		if !named {
			at = record.SnapshotPath(w)
		}
		data, there, err := spawnInput(w, at)
		if err == nil && !there && named {
			err = checksErrorf("%s is not there", at)
		}
		if err != nil {
			return "", "", checksErrorf("the snapshot: %v", err)
		}
		variant, from = spawnSnapshotVariant(string(data)), at
	}
	view := record.SprintViewPath(w.Root, record.SprintImplementation)
	at, named := vals["--sprint-status"], vals["--sprint-status"] != ""
	if !named {
		at = view
	}
	there, err := spawnStatusLook(w, at)
	if err == nil && !there && named {
		err = checksErrorf("%s is not there", at)
	}
	if err != nil {
		return "", "", checksErrorf("the sprint status: %v", err)
	}
	if !there {
		return variant, from, nil
	}
	var unread error
	w.FS = spawnStatusFS{FS: w.FS, view: view, at: at, unread: &unread}
	f, found, err := record.SprintRead(w, w.Root, record.SprintImplementation)
	var answers *record.SprintError
	switch {
	case unread != nil:
		return "", "", checksErrorf("the sprint status: %s cannot be read: %v", at, unread)
	case errors.As(err, &answers) && answers.Unanswered != nil:
		// record names the default view; the file asked about is at.
		return "", "", checksErrorf("the sprint status: %s: %v", at, answers.Unanswered)
	case !utf8.Valid(f.Raw):
		return "", "", checksErrorf("the sprint status: %s is not UTF-8 text", at)
	}
	if err == nil && !found {
		err = errors.New("it is no file")
	}
	if err == nil {
		err = spawnStatusVariant(f.Raw, f.Variant)
	}
	switch {
	case err != nil:
		return "", "", checksErrorf("the sprint status %s %v", at, err)
	case f.Variant == "":
		return variant, from, nil
	case variant == "":
		return f.Variant, at, nil
	case variant != f.Variant:
		return "", "", &spawnVariantsDiffer{
			error:    checksErrorf("%s says variant %s and %s says %s: make the two records agree", from, spawnShown(variant), at, spawnShown(f.Variant)),
			snapshot: variant, status: f.Variant,
			files: vals["--variant"] == "" && vals["--snapshot"] == "" && vals["--sprint-status"] == "",
		}
	}
	return variant, from, nil
}

// spawnFoldBlocks reads a file's provenance blocks.
func spawnFoldBlocks(w base.World, s prov.Schema, p, what string) ([]prov.Block, error) {
	data, err := spawnMust(w, p, what)
	if err != nil {
		return nil, err
	}
	text, err := prov.PlainText(data)
	if err != nil {
		return nil, checksErrorf("%s: %s %v", what, p, err)
	}
	blocks, err := prov.PlainBlocks(s, text)
	if err != nil {
		return nil, checksErrorf("%s: %s: %v", what, p, err)
	}
	return blocks, nil
}

// spawnFoldFields reads fields of a file's first block, each "" when there is no block or no such field.
func spawnFoldFields(blocks []prov.Block, p string, keys ...string) ([]string, error) {
	out := make([]string, len(keys))
	if len(blocks) == 0 {
		return out, nil
	}
	if !blocks[0].Closed && len(blocks) > 1 {
		return nil, checksErrorf("%s opens a provenance block inside its first one", p)
	}
	for i, k := range keys {
		v, clash := prov.PlainField(blocks[0].Body, k)
		if clash {
			return nil, checksErrorf("%s gives two different values for %s in its provenance block", p, k)
		}
		out[i] = v
	}
	return out, nil
}

func spawnFoldJudge(w base.World, residue, oneShot, ledger, variant string, refuse func(error) base.Result) base.Result {
	dir, name := spawnDir(oneShot), spawnBase(oneShot)
	values := map[string]string{"outcome": SpawnOutcomeFindings, "variant": variant}
	var findings []base.Finding
	add := func(rule, path, text string) {
		findings = append(findings, base.Finding{Rule: rule, Path: path, Text: text})
	}
	fail := func() base.Result { return base.Result{Exit: 1, Findings: findings, Values: values} }
	skip := func(why string) base.Result {
		checksSay(w.Stdout, "SKIP-PRE-ADOPTION: %s. Not a pass: nothing was compared.\n", why)
		values["outcome"] = SpawnOutcomePreAdoption
		return base.Result{Status: "SKIP", Reason: "pre-adoption", Values: values}
	}

	schema, err := prov.LoadSchema(w)
	if err != nil {
		return refuse(err)
	}
	oneBlocks, err := spawnFoldBlocks(w, schema, oneShot, "the one-shot")
	if err != nil {
		return refuse(err)
	}
	sprint, ok := spawnFoldSprint(spawnBase(dir))
	if !ok {
		return refuse(checksErrorf("%s does not stand in an s<N> directory, so its sprint is not known", oneShot))
	}
	if ledger == "" {
		ledger = record.SpawnLedgerPath(w)
	}
	rows, absent, err := spawnLedger(w, ledger)
	if err == nil && absent {
		err = checksErrorf("the ledger %s is not there, which is not a sprint from before the ledger", ledger)
	}
	if err == nil {
		err = spawnSprintNear(rows, sprint)
	}
	if err != nil {
		return refuse(err)
	}
	if with, _ := spawnFoldHasIDs(rows, sprint); with == 0 {
		return skip(fmt.Sprintf("no S%d row of the ledger carries a tool_use_id", sprint))
	}
	if name == spawnOneShotLegacy {
		add(SpawnRuleFoldName, oneShot, "this name declares no folded story: rename it to "+spawnOneShotPrefix+"<slug>.md")
		return fail()
	}
	slug, why := spawnFoldSlug(name)
	if why != "" {
		return refuse(errors.New(why))
	}
	one, err := spawnFoldFields(oneBlocks, oneShot, "tool_use_id", "artifact", "skill")
	if err != nil {
		return refuse(err)
	}
	oneID, story, skill := one[0], one[1], one[2]
	if story == "" {
		return refuse(checksErrorf("%s names no artifact, so it declares no folded story", oneShot))
	}
	if want := spawnResiduePrefix + slug + ".md"; spawnBase(residue) != want {
		return refuse(checksErrorf("the residue %s does not pair with %s: expected %s", residue, name, want))
	}
	anchor := spawnFoldOneShot(rows, sprint, oneID)
	if anchor.Skip != "" {
		return skip(anchor.Skip)
	}
	if anchor.Finding != "" {
		add(SpawnRuleFoldOneShot, oneShot, anchor.Finding)
		return fail()
	}

	_, there, err := spawnInput(w, residue)
	if err != nil {
		return refuse(checksErrorf("the residue: %v", err))
	}
	if !there {
		add(SpawnRuleFoldResidue, residue, "there is no residue: no architect disposed of the folded story "+spawnShown(story))
		return fail()
	}
	resBlocks, err := spawnFoldBlocks(w, schema, residue, "the residue")
	if err != nil {
		return refuse(err)
	}
	res, err := spawnFoldFields(resBlocks, residue, "tool_use_id", "artifact")
	if err != nil {
		return refuse(err)
	}
	id := res[0]
	if strings.TrimPrefix(res[1], "./") != strings.TrimPrefix(story, "./") {
		add(SpawnRuleFoldResidue, residue, fmt.Sprintf("its artifact %s is not the story the one-shot names, %s", spawnShown(res[1]), spawnShown(story)))
	}
	if why := spawnFoldArchitect(rows, sprint, id, anchor); why != "" {
		add(SpawnRuleFoldArchitect, residue, why)
	}
	twice, err := spawnFoldTwice(w, schema, dir, residue, id)
	if err != nil {
		return refuse(err)
	}
	for _, other := range twice {
		add(SpawnRuleFoldTwice, other, "it cites the architect dispatch "+spawnShown(id)+", which one other residue cites: one dispatch disposes of one story")
	}
	if len(findings) > 0 {
		return fail()
	}

	if skill == "" {
		skill = spawnReviewSkill
	}
	at := story
	if !strings.HasPrefix(at, "/") {
		at = w.Root + "/" + at // a block names its artifact from the project's root
	}
	_, there, err = spawnInput(w, at)
	if err != nil {
		return refuse(checksErrorf("the story: %v", err))
	}
	if !there {
		add(SpawnRuleFoldStamp, story, "the story the one-shot names is not there, so it carries no stamp")
		return fail()
	}
	storyBlocks, err := spawnFoldBlocks(w, schema, at, "the story")
	if err != nil {
		return refuse(err)
	}
	if why := spawnFoldStamp(storyBlocks, skill, prov.AcceptedSkills(schema, skill), oneID); why != "" {
		add(SpawnRuleFoldStamp, story, why)
		return fail()
	}
	quiet := w
	quiet.Stdout = io.Discard
	shape := prov.Check(quiet, []string{residue, "--require-skill", spawnReviewSkill})
	if shape.Exit != 0 {
		values["outcome"] = SpawnOutcomeFindings
		if shape.Exit != 1 {
			return base.Result{Exit: 2}
		}
		findings = shape.Findings
		return fail()
	}
	values["outcome"] = SpawnOutcomePass
	checksSay(w.Stdout, "PASS: %s: architect dispatch %s in S%d, at or after the one-shot's own (%s), cited by no other residue, over story %s, whose stamp carries the one-shot's id.\n", residue, id, sprint, anchor.TS, story)
	return base.Result{Values: values}
}

// spawnFoldTwice is every other residue in the one-shot's directory that cites the same dispatch.
func spawnFoldTwice(w base.World, schema prov.Schema, dir, residue, id string) ([]string, error) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, checksErrorf("the residues in %s cannot be listed: %v", dir, err)
	}
	var out []string
	for _, n := range names {
		if !strings.HasPrefix(n, spawnResiduePrefix) || !strings.HasSuffix(n, ".md") {
			continue
		}
		p := dir + "/" + n
		if n == spawnBase(residue) {
			if same, err := w.FS.SameFile(p, residue); err != nil {
				return nil, checksErrorf("%s: %v", p, err)
			} else if same {
				continue
			}
		}
		if _, there, err := spawnFile(w, p); err != nil {
			return nil, err
		} else if !there {
			continue
		}
		blocks, err := spawnFoldBlocks(w, schema, p, "another residue")
		if err != nil {
			return nil, err
		}
		for _, b := range blocks {
			if v, clash := prov.PlainField(b.Body, "tool_use_id"); id != "" && (v == id || clash) {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}
