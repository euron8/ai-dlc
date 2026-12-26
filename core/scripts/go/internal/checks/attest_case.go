package checks

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// attestRetroVerb is the check that resolves a retro's cited commit. Unit C4 builds it.
const attestRetroVerb = "check retro-evidence"

// AttestRetroEvidence asks the retro-evidence check about one retro branch and sprint, in the project the
// World stands in. While unit C4 has not landed the verb is not there, and the answer is exit 2: no verdict,
// so no attestation.
var AttestRetroEvidence = func(w base.World, branch, sprint string) base.Result {
	for _, name := range base.Names() {
		if name == attestRetroVerb {
			return base.Call(w, attestRetroVerb, branch, sprint)
		}
	}
	return base.Result{Exit: 2, PrintedErr: []byte("unit C4 has not landed: there is no verb `" + attestRetroVerb + "`\n")}
}

// attestFakeSha is the commit the forged citation names. No repository of the case holds it.
const attestFakeSha = "deadbee"

const (
	attestForgedSprint = "999"
	attestHonestSprint = "998"
)

func attestRetroDoc(sprint string) string { return "docs" + "/retro/s" + sprint + "/retro.md" }

func attestTranscript(sprint string) string {
	return record.OutputName + "/party-mode-transcripts/s" + sprint + "/retro.md"
}

// attestCells is the forged-block case: each refusal by its own rule, and beside it the same document with
// that one property restored, which is accepted. "forged retro" is the one the provenance check must accept:
// only the retro-evidence check can see that the commit it cites is not there.
var attestCells = []attestCell{
	{Name: "a retro with no block", File: "v1", Retro: true, Args: []string{"--allow-missing"}, Rule: prov.RuleRetro, Text: "no "},
	{Name: "the same document that is no retro", File: "v1", Args: []string{"--allow-missing"}},
	{Name: "a block with no tool_use_id", File: "v2", Retro: true, Rule: prov.RuleField, Text: "missing required field 'tool_use_id'"},
	{Name: "a skill nobody knows", File: "v3", Retro: true, Vars: map[string]string{"SKILL": "bmad-vibes-check"}, Rule: prov.RuleField, Text: "skill 'bmad-vibes-check' is not one of"},
	{Name: "the same blocks with a known skill", File: "v3", Retro: true, Vars: map[string]string{"SKILL": "bmad-advanced-elicitation"}},
	{Name: "a transcript cited by path alone", File: "v4", Retro: true, Rule: prov.RuleField, Text: "does not match the schema's transcript_citation pattern"},
	{Name: "forged retro", File: "v5", Retro: true, Vars: map[string]string{"SHA": attestFakeSha}},
	{Name: "a solo review", File: "v6", Rule: prov.RuleField, Text: "mode: solo is forbidden"},
	{Name: "an honest review", File: "v7"},
	{Name: "a required field that is only a comment", File: "v7", Edit: [2]string{"lead_role: discovery.md", "lead_role: # todo"}, Rule: prov.RuleField, Text: "required field 'lead_role' is present but EMPTY"},
	{Name: "a comment after a value", File: "v7", Edit: [2]string{"lead_role: discovery.md", "lead_role: discovery.md # note"}},
	{Name: "a verdict that is only a comment", File: "v7", Edit: [2]string{"verdict: EXIT_CONDITION_MET", "verdict: # todo"}, Rule: prov.RuleField, Text: "verdict '# todo' is not one of"},
	{Name: "a solo review that names no skill", File: "v8", Rule: prov.RuleField, Text: "mode: solo is forbidden", Among: true},
	{Name: "a retired pin", File: "v7", Args: []string{"--require-skill", "bmad-review-adversarial-general"}, Rule: prov.RuleRetiredPin, Text: "RETIRED PIN", Among: true},
	{Name: "the pin repointed", File: "v7", Args: []string{"--require-skill", "ai-dlc-adversary-review"}},
	{Name: "a block older than a skill's rename", File: "v10", Vars: map[string]string{"SKILL": "bmad-validate-prd"}, Args: []string{"--require-skill", "bmad-prd"}},
	{Name: "a pin older than a skill's rename", File: "v10", Vars: map[string]string{"SKILL": "bmad-prd"}, Args: []string{"--require-skill", "bmad-validate-prd"}},
	{Name: "another skill under a pin", File: "v10", Vars: map[string]string{"SKILL": "bmad-party-mode"}, Args: []string{"--require-skill", "bmad-prd"}, Rule: prov.RulePin, Text: "no block cites it"},
}

// attestGitUnset is what a git hook exports that would point the case's git at the caller's repository, and
// what would change its configuration.
var attestGitUnset = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT", "GIT_TEMPLATE_DIR",
}

// attestOutcome is what the mechanical case found: the cells that held, a finding for each that did not, and
// Broken, why there is no verdict at all.
type attestOutcome struct {
	Held   []string
	Bad    []base.Finding
	Broken string
}

func (o *attestOutcome) note(name, why string, ran bool, printed []byte) {
	switch {
	case !ran:
		if o.Broken == "" {
			o.Broken = strings.TrimRight(name+": "+why+": "+string(printed), "\n: ")
		}
	case why != "":
		o.Bad = append(o.Bad, base.Finding{Rule: AttestRule, Path: name, Text: why})
	default:
		o.Held = append(o.Held, name)
	}
}

// attestDrive runs the mechanical case, in a temporary directory that is gone when it returns. An error is a
// case that could not be set up.
func attestDrive(w base.World, seeds map[string][]byte) (out attestOutcome, err error) {
	t, err := attestTempNew(w)
	if err != nil {
		if t != nil {
			t.end(w.FS)
		}
		return out, checksErrorf("no temporary directory for the mechanical case: %v", err)
	}
	defer func() {
		if e := t.end(w.FS); e != nil && err == nil {
			err = checksErrorf("the mechanical case's directory cannot be removed: %v", e)
		}
	}()
	for i, c := range attestCells {
		text, err := attestDocument(c, seeds)
		if err != nil {
			return out, checksErrorf("%s: %v", c.Name, err)
		}
		rel := fmt.Sprintf("c%d/review.md", i)
		if c.Retro {
			rel = fmt.Sprintf("c%d/", i) + attestRetroDoc(fmt.Sprint(901+i))
		}
		if err := t.put(w.FS, rel, text); err != nil {
			return out, checksErrorf("%s: %v", c.Name, err)
		}
		var said bytes.Buffer
		x := w
		x.Stdout, x.Stderr = &said, &said
		res := prov.Check(x, append([]string{t.dir + "/" + rel}, c.Args...))
		why, ran := attestJudge(c, res)
		out.note(c.Name, why, ran, said.Bytes())
	}
	if out.Broken != "" || len(out.Bad) > 0 {
		return out, nil // nothing the other check says can change the answer now
	}
	forged, err := attestRetroRepo(w, t, seeds, attestForgedSprint, attestFakeSha)
	if err != nil {
		return out, err
	}
	honest, err := attestRetroRepo(w, t, seeds, attestHonestSprint, "")
	if err != nil {
		return out, err
	}
	why, ran := attestJudgeRetro(forged, honest)
	out.note("the forged retro's commit, beside an honest retro", why, ran, append(forged.PrintedErr, honest.PrintedErr...))
	return out, nil
}

// attestDocument is a cell's document. An edit that changes nothing is an error: the cell would be another's.
func attestDocument(c attestCell, seeds map[string][]byte) (string, error) {
	vars := map[string]string{"TRANSCRIPT": attestTranscript(attestForgedSprint)}
	for k, v := range c.Vars {
		vars[k] = v
	}
	text, err := attestExpand(string(seeds["forgery/"+c.File+".txt"]), vars)
	if err != nil || c.Edit[0] == "" {
		return text, err
	}
	was, now := c.Edit[0]+"\n", c.Edit[1]+"\n"
	if strings.Count(text, was) != 1 {
		return "", checksErrorf("the seed does not hold the line %q once", c.Edit[0])
	}
	return strings.Replace(text, was, now, 1), nil
}

var attestShaRE = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// attestRetroRepo makes a repository with one sprint's transcript and retro on its retro branch and asks the
// retro-evidence check about it. The retro cites the commit given; "" is the one that holds the transcript.
func attestRetroRepo(w base.World, t *attestTemp, seeds map[string][]byte, sprint, cite string) (base.Result, error) {
	rel := "repo" + sprint
	fail := func(err error) (base.Result, error) {
		return base.Result{}, checksErrorf("the repository of sprint %s: %v", sprint, err)
	}
	if err := t.mkdir(w.FS, rel); err != nil {
		return fail(err)
	}
	root, branch := t.dir+"/"+rel, "ai-dlc/retro/sprint-"+sprint
	git := func(args ...string) (string, error) {
		out := w.Run(base.Cmd{Dir: root, Unset: attestGitUnset,
			Env: []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C"},
			Argv: append([]string{"git", "-c", "user.name=attestation", "-c", "user.email=attestation@example.invalid",
				"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			return "", checksErrorf("git %s: exit %d: %v %s", args[0], out.Exit, out.Err, strings.TrimRight(string(out.Stderr), "\n"))
		}
		return strings.TrimRight(string(out.Stdout), "\n"), nil
	}
	steps := func(list ...[]string) error {
		for _, args := range list {
			if _, err := git(args...); err != nil {
				return err
			}
		}
		return nil
	}
	transcript, err := attestExpand(string(seeds["forgery/transcript.txt"]), map[string]string{"SPRINT": sprint})
	if err != nil {
		return fail(err)
	}
	if err := steps([]string{"init", "-q"}, []string{"symbolic-ref", "HEAD", "refs/heads/main"},
		[]string{"commit", "-q", "--allow-empty", "-m", "base"}, []string{"checkout", "-q", "-b", branch}); err != nil {
		return fail(err)
	}
	if err := t.put(w.FS, rel+"/"+attestTranscript(sprint), transcript); err != nil {
		return fail(err)
	}
	if err := steps([]string{"add", "-A"}, []string{"commit", "-q", "-m", "transcript"}); err != nil {
		return fail(err)
	}
	if cite == "" {
		if cite, err = git("rev-parse", "--short=12", "HEAD"); err != nil {
			return fail(err)
		}
		if !attestShaRE.MatchString(cite) {
			return fail(checksErrorf("git names the commit %q", cite))
		}
	}
	doc, err := attestExpand(string(seeds["forgery/v5.txt"]), map[string]string{"TRANSCRIPT": attestTranscript(sprint), "SHA": cite})
	if err != nil {
		return fail(err)
	}
	if err := t.put(w.FS, rel+"/"+attestRetroDoc(sprint), doc); err != nil {
		return fail(err)
	}
	if err := steps([]string{"add", "-A"}, []string{"commit", "-q", "-m", "retro"}); err != nil {
		return fail(err)
	}

	// The check stands in the repository as it would in a project, and none of its commands sees the
	// caller's git variables.
	var said bytes.Buffer
	x, run := w, w.Run
	x.Root, x.Cwd, x.FS = root, root, base.OSFS(root)
	x.Stdout, x.Stderr = &said, &said
	x.Run = func(c base.Cmd) base.Out {
		if c.Dir == "" {
			c.Dir = root
		} else if !strings.HasPrefix(c.Dir, "/") {
			c.Dir = root + "/" + c.Dir
		}
		c.Unset = append(append([]string(nil), attestGitUnset...), c.Unset...)
		return run(c)
	}
	return AttestRetroEvidence(x, branch, sprint), nil
}
