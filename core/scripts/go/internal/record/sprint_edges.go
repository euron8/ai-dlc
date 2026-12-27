package record

import (
	"fmt"

	"ai-dlc/internal/base"
)

// SprintEdgesVerb prints the declared edges between the sprint's stories.
const SprintEdgesVerb = "sprint edges"

// sprintPrimary reads the implementation view for the list readers. A view that is not there, cannot be
// read, or holds a stories block that yields no entry gives no answer: an error, never an empty list.
func sprintPrimary(w base.World, s *SprintSchema, tree string) (SprintFile, error) {
	rel := sprintViewRel(SprintImplementation)
	f, found, err := sprintReadView(w, s, tree, SprintImplementation)
	if err != nil {
		return f, err
	}
	if !found {
		return f, sprintRefused("", "no %s view at %s", SprintImplementation, rel)
	}
	if f.StoriesState == SprintNoEntries {
		return f, sprintRefused("", "%s `stories:` block yields no entry key (a LIST form, or misindented)", rel)
	}
	return f, nil
}

// SprintStories lists the implementation view's entries in file order. With resolved, each entry's story
// file is resolved in the working tree; that needs the view's sprint number. A story file or directory that
// cannot be looked at or listed is an error, never an entry with no file.
func SprintStories(w base.World, tree string, resolved bool) ([]SprintStory, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return nil, err
	}
	f, err := sprintPrimary(w, s, tree)
	if err != nil {
		return nil, err
	}
	if resolved && !f.HasSprint {
		return nil, sprintRefused("", "%s carries no `sprint:`, so there is no sprint to resolve under", sprintViewRel(SprintImplementation))
	}
	var out []SprintStory
	for _, e := range f.Entries {
		st := SprintStory{Key: e.Key, Status: e.Fields["status"], File: e.Fields["file"], Line: e.Line}
		if resolved {
			if st.Resolved, _, err = sprintResolveOn(w, s, tree, SprintImplementation, e, f.Sprint); err != nil {
				return nil, err
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// SprintEdges reads the declared edges of the implementation view; see sprintEdgesDecide. A story file that
// cannot be looked for or read is an error: its edges are not known, which is not "none".
func SprintEdges(w base.World, tree string) ([]SprintEdge, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return nil, err
	}
	place, err := s.StoriesPlace()
	if err != nil {
		return nil, err
	}
	f, err := sprintPrimary(w, s, tree)
	if err != nil {
		return nil, err
	}
	var entries []sprintEdgeEntry
	for _, e := range f.Entries {
		ee := sprintEdgeEntry{Key: e.Key, Declared: e.Fields["file"]}
		if f.HasSprint {
			if ee.Resolved, _, err = sprintResolveOn(w, s, tree, SprintImplementation, e, f.Sprint); err != nil {
				return nil, err
			}
		}
		if ee.Resolved != "" {
			text, err := sprintReadText(w, sprintUnder(tree, ee.Resolved))
			if err != nil {
				return nil, err
			}
			ee.Text = sprintFold(text)
		}
		entries = append(entries, ee)
	}
	edges, refusal := sprintEdgesDecide(entries, place)
	if refusal != "" {
		return nil, sprintRefused("", "%s", refusal)
	}
	return edges, nil
}

// SprintEdgesRun is the verb: one line per edge, `<key><TAB><predecessor key><TAB><branch>`; with --holds, in
// the same order, the command that records the hold, its time the World's.
func SprintEdgesRun(w base.World, args []string) base.Result {
	vals, ok := sprintArgs(args, map[string]bool{"--holds": false, "--root": true})
	if !ok {
		return base.Usage(w, SprintEdgesVerb)
	}
	tree, err := SprintTree(w, vals["--root"])
	var edges []SprintEdge
	if err == nil {
		edges, err = SprintEdges(w, tree)
	}
	if err != nil {
		return sprintResult(w, SprintEdgesVerb, err)
	}
	now := w.Now().Unix()
	for _, e := range edges {
		if vals["--holds"] != "" {
			fmt.Fprintln(w.Stdout, sprintHoldLine(e, now))
		} else {
			fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", e.Key, e.Pred, e.Branch)
		}
	}
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: SprintEdgesVerb, Usage: "[--holds] [--root <dir>]", Run: SprintEdgesRun})
}
