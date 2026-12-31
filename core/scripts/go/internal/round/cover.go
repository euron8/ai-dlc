package round

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// coverStorySteps is the step word whose round leaves folded bug-fix stories out of what it reviews.
const coverStorySteps = "stories"

// The names of a sprint's per-bug one-shots, `bug-fix-oneshot-<slug>.md`: one declares a folded story.
const (
	coverOneShotPrefix = "bug-fix-oneshot-"
	coverOneShotSuffix = ".md"
)

// coverRound is the round a cover record is written for.
type coverRound struct {
	state, sprint, word string
	seats               []string
}

// coverPlan is what a writer does about the record: write text at path, or keep what stands.
type coverPlan struct {
	dir, path string
	text      []byte
	write     bool
}

// coverPlanned lists the story files of storiesDir and says what a writer does about the record of the round. A
// record that stands is kept while a finished seat file of the step word stands: the round it was written at the
// start of is the one still being run. Otherwise it is replaced. It is asked before the caller writes a seat file.
func coverPlanned(w base.World, r coverRound, storiesDir string) (coverPlan, error) {
	seatDir := r.state + "/" + joinSeatParty + "/s" + r.sprint
	p := coverPlan{dir: seatDir, path: seatDir + "/" + coverFileName(r.word)}
	names, err := coverStories(w, r, storiesDir)
	if err != nil {
		return p, err
	}
	p.text = coverText(names)
	_, there, err := joinSeatRead(w, p.path)
	if err != nil {
		return p, fmt.Errorf("the cover record %s cannot be read: %v", p.path, err)
	}
	p.write = !there
	if there {
		finished, err := coverFinished(w, seatDir, r)
		if err != nil {
			return p, err
		}
		p.write = !finished
	}
	return p, nil
}

// put writes the record where the plan says to.
func (p coverPlan) put(w base.World) error {
	if !p.write {
		return nil
	}
	if err := w.FS.Mkdir(p.dir, 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(p.path, p.text, 0o644)
}

// coverStories is the story files of a directory as a round's record names them: plain `.md` files that do not
// open with a dot, without the folded stories at the story validation step.
func coverStories(w base.World, r coverRound, dir string) ([]string, error) {
	entries, _, err := (&convRun{w: w}).convElicRead(dir, false)
	if err != nil {
		return nil, fmt.Errorf("the stories directory %s cannot be read: %v", dir, err)
	}
	var names []string
	for _, f := range entries {
		if !f.shard() {
			continue
		}
		if bad := coverNameBad(f.Name); bad != "" {
			return nil, fmt.Errorf("the stories directory %s holds %s: %q; rename it", dir, bad, f.Name)
		}
		names = append(names, f.Name)
	}
	if r.word != coverStorySteps {
		return names, nil
	}
	folded, err := coverFoldedStories(w, r.state+"/planning-artifacts/s"+r.sprint)
	if err != nil {
		return nil, err
	}
	return coverWithoutFolded(names, folded), nil
}

// coverFoldedStories is the base names of the stories the per-bug one-shots of a sprint directory declare folded: the
// `artifact:` field of each one-shot's first provenance block. A one-shot that cannot be read or holds no such block
// declares none.
func coverFoldedStories(w base.World, sprintDir string) ([]string, error) {
	all, err := mergeAdvPlaceNames(w, sprintDir)
	if err != nil {
		return nil, fmt.Errorf("the sprint directory %s cannot be listed: %v", sprintDir, err)
	}
	var out []string
	var schema *prov.Schema
	for _, n := range all {
		slug, ok := strings.CutPrefix(n, coverOneShotPrefix)
		if slug, md := strings.CutSuffix(slug, coverOneShotSuffix); !ok || !md || slug == "" {
			continue
		}
		data, err := w.FS.ReadFile(sprintDir + "/" + n)
		if err != nil {
			continue
		}
		text, ok := prov.Text(data)
		if !ok {
			continue
		}
		if schema == nil {
			s, err := prov.LoadSchema(w)
			if err != nil {
				return nil, errors.New("the folded stories cannot be told: " + err.Error())
			}
			schema = &s
		}
		blocks := prov.Blocks(*schema, text)
		if len(blocks) == 0 {
			continue
		}
		f, _, ok := prov.Fields(*schema, blocks[0].Body)
		if story := f.Get("artifact"); ok && story != "" {
			out = append(out, story[strings.LastIndexByte(story, '/')+1:])
		}
	}
	return out, nil
}

// coverFinished says whether a finished seat file of the round's step word stands in the seat directory.
func coverFinished(w base.World, seatDir string, r coverRound) (bool, error) {
	names, fault := joinSeatNames(w, seatDir)
	if fault != "" {
		return false, errors.New(fault)
	}
	whole, parts := owedPresent(OwedStep{Word: r.word, Seats: r.seats}, joinSeatShown(names))
	for _, n := range append(whole, parts...) {
		data, err := w.FS.ReadFile(seatDir + "/" + n)
		if err != nil {
			return false, errors.New(joinSeatUnread("seat file "+seatDir+"/"+n, err))
		}
		if WaitSeatFinished(data) {
			return true, nil
		}
	}
	return false, nil
}

// coverSeats is the seats of a step word: the given ones and those of the files-axis step of that word.
func coverSeats(word string, given []string) []string {
	out := slices.Clone(given)
	for _, s := range OwedSteps() {
		if s.Word == word && s.Axis == OwedFiles {
			out = append(out, s.Seats...)
		}
	}
	return out
}

// coverOfMark is what a mark does about the cover record of its round: nothing for any but an unsharded party seat
// of a files-axis step. The stories are read from the tree the marked file is in.
func coverOfMark(w base.World, path, fields string) (coverPlan, error) {
	r, tree, ok := coverMarkRound(path, record.OutputName, fields)
	if !ok {
		return coverPlan{}, nil
	}
	place, err := record.StoriesDeclared(w)
	if err != nil {
		return coverPlan{}, fmt.Errorf("the declared stories directory: %v", err)
	}
	return coverPlanned(w, r, tree+"/"+place.Dir(r.sprint))
}
