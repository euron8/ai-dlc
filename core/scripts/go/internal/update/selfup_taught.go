package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/state"
)

// The texts of the rulebook show examples rendered from two schemas. The schemas are the self-update's to write and
// the texts are not, and the project's pre-push file holds one against the other. So the self-update renders the
// examples in the project's own texts, and leaves every other line of them to the apply. An agent definition holds a
// copy of its role's text, examples included, and the same file holds the two against each other: it is rendered too.

// selfupText is one such text of the project, with its examples as the incoming schemas render them. Core is
// selfupNoCore for an agent definition.
type selfupText struct {
	Core, Place string
	Text        []byte
}

// taughtShows says whether the check of the examples reads the text at this place in a project.
func taughtShows(place string) bool {
	return strings.HasSuffix(place, ".md") && slices.ContainsFunc(state.TaughtDirs, func(dir string) bool { return strings.HasPrefix(place, ".claude/"+dir+"/") })
}

// taughtTexts is every text both releases have that the check of the examples reads, by its place in a project, and
// the place of each role's agent definition.
func (d *selfupDesk) taughtTexts() (map[string]string, error) {
	files, err := d.refs.Dist.Files(d.refs.Base)
	if err != nil {
		return nil, err
	}
	at := map[string]string{}
	for _, f := range files {
		place, ok := base.MapToInstalled(f.Path)
		if !ok || !taughtShows(place) {
			continue
		}
		if stays, err := d.refs.Dist.Has(d.refs.Theirs, f.Path); err != nil {
			return nil, err
		} else if stays {
			at[place] = f.Path
			if role, ok := strings.CutPrefix(place, ".claude/team-roles/"); ok {
				at[applyAgentsAt+role] = selfupNoCore
			}
		}
	}
	return at, nil
}

// taughtRender is the rendering by one release's schemas; nil when this program cannot read them. That release's own
// programs may: the pre-push file, which runs them, then judges the texts as they are.
func taughtRender(d *Dist, ref string) (func([]byte) []byte, error) {
	var text [2][]byte
	for i, core := range state.TaughtSchemas {
		var present bool
		var err error
		if text[i], present, err = d.Show(ref, core); err != nil {
			return nil, err
		} else if !present {
			return nil, nil
		}
	}
	render, err := state.TaughtRender(text[0], text[1])
	if err != nil {
		return nil, nil
	}
	return render, nil
}

// taught renders the project's texts. It answers none when the plan writes no schema, and none when the project
// would not then hold both schemas as the release has them.
func (d *selfupDesk) taught(plan selfupPlan) ([]selfupText, error) {
	written, planned := map[string]bool{}, map[string]bool{}
	for _, f := range plan.Write {
		written[f.Core], planned[f.Core] = true, true
	}
	for _, f := range plan.Carried {
		planned[f.Core] = true
	}
	if !written[state.TaughtSchemas[0]] && !written[state.TaughtSchemas[1]] {
		return nil, nil
	}
	for _, core := range state.TaughtSchemas {
		if written[core] {
			continue
		}
		place, err := selfupPlace(core)
		if err != nil {
			return nil, err
		}
		have, _, err := d.refs.Proj.Hash(place)
		if err != nil {
			return nil, err
		}
		want, _, err := d.refs.Dist.Blob(d.refs.Theirs, core)
		if err != nil {
			return nil, err
		}
		if have != want {
			return nil, nil
		}
	}
	render, err := taughtRender(d.refs.Dist, d.refs.Theirs)
	if err != nil || render == nil {
		return nil, err
	}
	at, err := d.taughtTexts()
	if err != nil {
		return nil, err
	}
	var out []selfupText
	for place, core := range at {
		if planned[core] {
			continue
		}
		info, present, err := d.refs.Proj.Lstat(place)
		if err != nil {
			return nil, err
		}
		if !present || !info.IsRegular {
			continue
		}
		text, _, err := d.refs.Proj.Read(place)
		if err != nil {
			return nil, err
		}
		next := render(text)
		if next == nil {
			continue
		}
		// What the project does not keep in git no commit of the self-update can put right.
		if _, tracked, err := d.refs.Proj.Head(place); err != nil {
			return nil, err
		} else if tracked {
			out = append(out, selfupText{core, place, next})
		}
	}
	slices.SortFunc(out, func(a, b selfupText) int { return strings.Compare(a.Place, b.Place) })
	return out, nil
}

// taughtEntries puts the rendered texts into the project's object store, each with the mode the project has.
func (p *selfupPush) taughtEntries(texts []selfupText) ([]selfupEntry, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	have, err := selfupListed(p.refs.Proj.Run, p.from.commit)
	if err != nil {
		return nil, err
	}
	var out []selfupEntry
	for _, t := range texts {
		was, tracked := have[t.Place]
		if !tracked {
			return nil, fmt.Errorf("%s is not in the project's last commit", base.ShownName(t.Place))
		}
		id, err := p.keep(t.Text)
		if err != nil {
			return nil, err
		}
		out = append(out, selfupEntry{t.Place, was.Mode, id})
	}
	return out, nil
}

// taughtMade answers, of the paths a commit of the self-update changed, the texts that are its parent's with their
// examples rendered: by place, the id before and the id after.
func (p *selfupPush) taughtMade(paths []string, parent string, have map[string]selfupEntry) (map[string][2]string, error) {
	at, err := p.taughtTexts()
	if err != nil {
		return nil, err
	}
	paths = slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return at[path] == "" })
	if len(paths) == 0 {
		return nil, nil
	}
	render, err := taughtRender(p.refs.Dist, p.refs.Theirs)
	if err != nil || render == nil {
		return nil, err
	}
	run := p.refs.Proj.Run
	before, err := selfupListed(run, parent)
	if err != nil {
		return nil, err
	}
	made := map[string][2]string{}
	for _, path := range paths {
		was, there := before[path]
		if !there || was.Mode != have[path].Mode {
			continue
		}
		text, err := selfupGit(run, base.Cmd{}, "cat-file", "blob", was.Blob)
		if err != nil {
			return nil, err
		}
		if next := render([]byte(text)); next != nil && projBlobID(next) == have[path].Blob {
			made[path] = [2]string{was.Blob, have[path].Blob}
		}
	}
	return made, nil
}
