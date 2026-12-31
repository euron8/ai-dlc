package update

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const applyOverridesRel = ".claude/skills/ai-dlc/overrides/"

// applyReadopt is one override judged against the release.
type applyReadopt struct {
	Rel, Name  string // the file in the project, and its last part
	Text       []byte
	Override   applyOverride
	Shadow     applyShadow
	Core       string // the shadowed file in the distribution
	Short      string // theirs, as the stamp holds it
	AtBase     [][]byte
	AtTheirs   [][]byte
	Stub       []string // why a shadowed section is only a pointer to the rule
	Unresolved []string // why the sections cannot be compared; empty when they were
	Stale      []string
	Unadopted  []string
	Lost       bool     // base_sha: names no commit of the release
	Given      []string // "--dist" and the repository, when the caller named one
}

// applyReadoptFile is the project-relative name of an override given as a path. Only a plain file under the
// overrides directory is one.
func applyReadoptFile(p Proj, given string) (string, error) {
	rel, err := projFile(p, given)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(rel, applyOverridesRel) || !strings.HasSuffix(rel, ".md") {
		return "", fmt.Errorf("%s is not a file under %s", base.ShownName(rel), applyOverridesRel)
	}
	info, there, err := p.Lstat(rel)
	switch {
	case err != nil:
		return "", err
	case !there:
		return "", fmt.Errorf("%s is not there", base.ShownName(rel))
	case !info.IsRegular:
		return "", fmt.Errorf("%s is not a plain file", base.ShownName(rel))
	}
	return rel, nil
}

// applyReadoptLoad reads an override and compares it. An error means that it could not be judged.
func applyReadoptLoad(d *Dist, p Proj, theirs, given string) (applyReadopt, error) {
	var r applyReadopt
	var err error
	if r.Rel, err = applyReadoptFile(p, given); err != nil {
		return r, err
	}
	r.Name = base.ShownName(path.Base(r.Rel))
	if theirs, err = d.Commit(theirs); err != nil {
		return r, err
	}
	if r.Short, err = applyShortID(d, theirs); err != nil {
		return r, err
	}
	if r.Text, _, err = p.Read(r.Rel); err != nil {
		return r, err
	}
	if r.Override, err = applyOverrideParse(r.Text); err != nil {
		return r, fmt.Errorf("%s: %w", base.ShownName(r.Rel), err)
	}
	if r.Stub, err = applyStubs(d, theirs, r.Short, r.Override); err != nil {
		return r, err
	}
	r.Shadow = applyShadowOf(r.Override.Shadows)
	switch {
	case len(r.Shadow.Files) > 1:
		r.Unresolved = []string{"it shadows sections of several core files (" + base.ShownName(strings.Join(r.Shadow.Files, ", ")) + "), and an entry is compared with one"}
		return r, nil
	case r.Shadow.File == "" || len(r.Shadow.Anchors) == 0:
		r.Unresolved = []string{"its `shadows:` names no heading, so there is no core text to compare it with"}
		return r, nil
	}
	r.Core = applyShadowCore(r.Shadow.File)
	if slices.Contains(r.Shadow.Anchors, "") {
		r.Unresolved = append(r.Unresolved, "a # in its `shadows:` has no heading after it")
	}
	was, err := d.Commit(r.Override.BaseSHA)
	if err != nil {
		// git says 1 for a name that is no commit, and something else when it could not look.
		if out := d.Git(nil, "rev-parse", "-q", "--verify", "--end-of-options", r.Override.BaseSHA+"^{commit}"); out.Err != nil || out.Exit != 1 {
			return r, err
		}
		// The release may have lost that commit. What the override was made from is then unknown, not equal.
		r.Lost = true
		r.Unresolved = []string{"its `base_sha:` " + base.ShownName(r.Override.BaseSHA) + " could not be found in the release"}
		return r, nil
	}
	for _, at := range []struct {
		ref, shown string
		into       *[][]byte
	}{{was, r.Override.BaseSHA, &r.AtBase}, {theirs, r.Short, &r.AtTheirs}} {
		text, _, err := d.Show(at.ref, r.Core)
		if err != nil {
			return r, err
		}
		for _, a := range r.Shadow.Anchors {
			section, ok := SectText(text, a)
			if !ok && a != "" {
				r.Unresolved = append(r.Unresolved, fmt.Sprintf("#%s is no heading in %s at %s", base.ShownLine(a), base.ShownName(r.Core), base.ShownName(at.shown)))
			}
			*at.into = append(*at.into, section)
		}
	}
	if len(r.Unresolved) > 0 {
		return r, nil
	}
	if r.Stale, r.Unadopted, err = applyDrift(r.Override.Body, r.AtBase, r.AtTheirs); err != nil {
		return r, fmt.Errorf("%s or %s could not be compared: %w", base.ShownName(r.Rel), base.ShownName(r.Core), err)
	}
	return r, nil
}

// applyStubs says which shadowed sections hold a pointer to the rule and not the rule.
func applyStubs(d *Dist, theirs, short string, o applyOverride) ([]string, error) {
	var out []string
	own := checks.RepoRuleBodyPointers([]byte(applyFlat(applyShown(o.Body))))
	for _, part := range checks.LayerShadowParts(o.Shadows) {
		if name, ok := strings.CutPrefix(part.File, "rule-bodies/"); ok && slices.Contains(own, name) {
			out = append(out, fmt.Sprintf("#%s (%s): the body sends its reader to its own shadowed file", base.ShownLine(part.Anchor), base.ShownName(part.File)))
		}
		if part.File == "" || part.Anchor == "" {
			continue
		}
		text, _, err := d.Show(theirs, applyShadowCore(part.File))
		if err != nil {
			return nil, err
		}
		section, _ := SectText(text, part.Anchor)
		if names := checks.RepoRuleBodyPointers(section); len(names) > 0 {
			out = append(out, fmt.Sprintf("#%s (%s) at %s only points to rule-bodies/%s", base.ShownLine(part.Anchor), base.ShownName(part.File), short, strings.Join(names, " rule-bodies/")))
		}
	}
	return out, nil
}

// applyReadoptArgs is the release and the override a readopt verb was given.
type applyReadoptArgs struct {
	Dist, Theirs, Note string
	HasNote            bool
	Words              []string
}

func applyReadoptArgsOf(args []string, note bool) (a applyReadoptArgs, refused string) {
	for i := 0; i < len(args); i++ {
		switch w := args[i]; {
		case w == "--dist" || w == "--theirs" || note && w == "--note":
			if i++; i == len(args) || args[i] == "" {
				return a, w + " needs a value"
			}
			switch w {
			case "--dist":
				a.Dist = args[i]
			case "--theirs":
				a.Theirs = args[i]
			default:
				a.Note, a.HasNote = args[i], true
			}
		case strings.HasPrefix(w, "-"):
			return a, "unknown option " + base.ShownName(w)
		case w == "":
			return a, "an argument is empty"
		default:
			a.Words = append(a.Words, w)
		}
	}
	if a.Theirs == "" {
		return a, "--theirs is needed"
	}
	return a, ""
}

// applyDistOf opens the release: the repository given, or the clone the last pull left. had is as projShared takes it.
func applyDistOf(w base.World, had Proj, given string) (*Dist, error) {
	if given != "" {
		at, err := base.PhysicalPath(w.FS, w.Cwd, given)
		if err != nil {
			return nil, err
		}
		return DistOpen(w, at), nil
	}
	at, there, err := cloneFind(w, had, w.Root)
	if err != nil {
		return nil, err
	}
	if !there {
		return nil, errors.New("the project has no clone of the distribution yet; run `" + NextStep("pull resolve") + "`, or give --dist")
	}
	return DistOpen(w, at), nil
}

// ApplyReadoptCheck says whether an override still teaches core text the release has dropped. It writes nothing.
func ApplyReadoptCheck(w base.World, args []string) base.Result {
	a, refused := applyReadoptArgsOf(args, false)
	if refused == "" && len(a.Words) != 1 {
		refused = "it takes one override"
	}
	if refused != "" {
		return base.Refuse(w, "%s: %s", ApplyReadoptCheckVerb, refused)
	}
	r, _, err := applyReadoptOpen(w, a)
	if err != nil {
		return base.Refuse(w, "%s: %v", ApplyReadoptCheckVerb, err)
	}
	outcome, lines := applyReadoptVerdict(r)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	res := base.Result{Values: map[string]string{"outcome": outcome, "stale": fmt.Sprint(len(r.Stale)), "unadopted": fmt.Sprint(len(r.Unadopted))}}
	if outcome != applyReadoptOK {
		res.Exit = 1
	}
	return res
}

// applyReadoptOpen reads the override against the release, and hands on the project it opened for it.
func applyReadoptOpen(w base.World, a applyReadoptArgs) (applyReadopt, Proj, error) {
	p, err := ProjOpen(w, w.Root)
	if err != nil {
		return applyReadopt{}, p, err
	}
	d, err := applyDistOf(w, p, a.Dist)
	if err != nil {
		return applyReadopt{}, p, err
	}
	if p, err = applyProj(w, p); err != nil {
		return applyReadopt{}, p, err
	}
	r, err := applyReadoptLoad(d, p, a.Theirs, a.Words[0])
	if a.Dist != "" {
		r.Given = []string{"--dist", d.Dir()}
	}
	return r, p, err
}

// ApplyReadoptStamp records what became of an override: its base moves to theirs, or the file goes.
func ApplyReadoptStamp(w base.World, args []string) base.Result {
	refuse := func(why any) base.Result { return base.Refuse(w, "%s: %v", ApplyReadoptStampVerb, why) }
	a, refused := applyReadoptArgsOf(args, true)
	if refused != "" {
		return refuse(refused)
	}
	if len(a.Words) != 2 {
		return refuse("it takes one override and one of readopt, reaffirm, retire")
	}
	how := a.Words[1]
	switch how {
	case "readopt", "retire":
		if a.HasNote {
			return refuse("--note goes with reaffirm")
		}
	case "reaffirm":
	default:
		return refuse("not one of readopt, reaffirm, retire: " + base.ShownName(how))
	}
	r, p, err := applyReadoptOpen(w, a)
	if err != nil {
		return refuse(err)
	}
	if lines := applyStampRefusal(r, how, a.Note); len(lines) > 0 {
		for _, l := range lines {
			fmt.Fprintln(w.Stderr, l)
		}
		return base.Result{Exit: 1, Values: map[string]string{"outcome": "refused"}}
	}
	if err := applyReadoptWrite(p, r, how, a.Note); err != nil {
		return refuse(err)
	}
	if how == "retire" {
		fmt.Fprintf(w.Stdout, "RETIRED  %s deleted\n", r.Name)
		return base.Result{Values: map[string]string{"outcome": "retired"}}
	}
	for _, l := range applyUnadoptedLines(r) {
		fmt.Fprintln(w.Stderr, l)
	}
	fmt.Fprintf(w.Stdout, "STAMPED  %s: base_sha %s -> %s (%s)\n", r.Name, base.ShownName(r.Override.BaseSHA), r.Short, how)
	return base.Result{Values: map[string]string{"outcome": "stamped"}}
}

// applyReadoptWrite makes the change of a stamp, and its row in the pull's record.
func applyReadoptWrite(p Proj, r applyReadopt, how, note string) error {
	if how == "retire" {
		_, err := applyOverrideWrite(p, r, OvrRetire, nil)
		return err
	}
	if note != "" {
		note = "RE-AFFIRMED against " + r.Short + ": " + note
	}
	want, err := applyStamped(r.Text, r.Short, note)
	if err != nil {
		return fmt.Errorf("%s: %w", base.ShownName(r.Rel), err)
	}
	if _, err = applyOverrideWrite(p, r, OvrStamp, want); err != nil {
		return err
	}
	_ = pullMergeSettled(p, r.Rel, r.Override.Body) // without it the decisions go by whether the override is an open change
	return nil
}

// applyOverrideWrite puts want in the override's place, or with OvrRetire takes the file away, reads that back and
// records it. Wrote says that the file was changed, or may have been.
func applyOverrideWrite(p Proj, r applyReadopt, kind OvrKind, want []byte) (wrote bool, err error) {
	info, there, err := p.Lstat(r.Rel)
	if err != nil || !there || !info.IsRegular {
		return false, errors.Join(fmt.Errorf("%s changed while it was judged", base.ShownName(r.Rel)), err)
	}
	now, _, err := p.Read(r.Rel)
	if err != nil {
		return false, err
	}
	if string(now) != string(r.Text) {
		return false, fmt.Errorf("%s changed while it was judged; run this again", base.ShownName(r.Rel))
	}
	before, err := OvrBefore(p, r.Rel)
	if err != nil {
		return false, err
	}
	at, err := p.Path(r.Rel)
	if err != nil {
		return false, err
	}
	if kind == OvrRetire {
		wrote, err = true, p.w.FS.Remove(at)
	} else if string(now) != string(want) {
		wrote, err = true, p.w.FS.WriteFile(at, want, info.Mode)
	}
	if err != nil {
		return wrote, err
	}
	got, there, err := p.Read(r.Rel)
	if err != nil {
		return wrote, err
	}
	if there != (kind != OvrRetire) || string(got) != string(want) {
		return wrote, fmt.Errorf("%s does not hold what was written", base.ShownName(r.Rel))
	}
	if err := OvrRecord(p, kind, r.Rel, before); err != nil {
		return wrote, fmt.Errorf("%s was changed, but the pull's record of it was not written: %w", base.ShownName(r.Rel), err)
	}
	return wrote, nil
}

func init() {
	base.Register(base.Verb{Name: ApplyReadoptCheckVerb, Usage: "[--dist <dir>] --theirs <ref> <override>", Run: ApplyReadoptCheck})
	base.Register(base.Verb{Name: ApplyReadoptStampVerb, Usage: "[--dist <dir>] --theirs <ref> <override> readopt|reaffirm|retire [--note <text>]", Run: ApplyReadoptStamp})
}
