package update

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: ApplyReadoptVerb, Usage: "[--dist <dir>] --theirs <ref> <override>", Run: applyReadoptVerb})
}

// applyReadoptVerb prints the dossier of an override. It changes no file, and it judges nothing: exit 0 says that
// the dossier is whole.
func applyReadoptVerb(w base.World, args []string) base.Result {
	refuse := func(why any) base.Result { return base.Refuse(w, "%s: %v", ApplyReadoptVerb, why) }
	a, refused := applyReadoptArgsOf(args, false)
	if refused == "" && len(a.Words) != 1 {
		refused = "it takes one override"
	}
	if refused != "" {
		return refuse(refused)
	}
	r, err := applyReadoptOpen(w, a)
	if err != nil {
		return refuse(err)
	}
	var diffs []string
	if len(r.Unresolved) == 0 {
		p, err := applyProj(w)
		if err != nil {
			return refuse(err)
		}
		for i := range r.Shadow.Anchors {
			d, err := applyDiff(p, r.AtBase[i], r.AtTheirs[i])
			if err != nil {
				return refuse(err)
			}
			diffs = append(diffs, d)
		}
	}
	for _, l := range applyDossier(r, diffs) {
		if _, err := fmt.Fprintln(w.Stdout, l); err != nil {
			return refuse(err)
		}
	}
	return base.Result{}
}

// applyDiff is what changed from one text to the other, from the first "@@" on; "" when they are the same.
func applyDiff(p Proj, was, now []byte) (string, error) {
	if bytes.Equal(was, now) {
		return "", nil
	}
	var ids [2]string
	for i, text := range [][]byte{was, now} {
		id, err := ovrStore(p, text)
		if err != nil {
			return "", err
		}
		ids[i] = id
	}
	out := p.Git(nil, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--text", "--unified=3", ids[0], ids[1])
	at := bytes.Index(out.Stdout, []byte("\n@@"))
	if out.Err != nil || out.Exit != 0 || at < 0 {
		return "", fmt.Errorf("what changed in a section could not be read%s", distSaid(out))
	}
	return string(out.Stdout[at+1:]), nil
}
