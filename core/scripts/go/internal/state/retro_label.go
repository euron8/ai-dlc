package state

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// RetroLabelSourcesVerb asks of held, deferred and operator-labelled items whether their source can be found.
const RetroLabelSourcesVerb = "retro label-sources"

func init() {
	base.Register(base.Verb{Name: RetroLabelSourcesVerb, Usage: "--items ID[,ID...] [--sprint N]", Run: RetroLabelSources})
}

// RetroLabelSources never blocks: what it finds is Exit 0, printed as one decision for the operator.
func RetroLabelSources(w base.World, args []string) base.Result {
	list, sprint := "", "<sprint>"
	for i := 0; i < len(args); i += 2 {
		if i+1 == len(args) {
			return base.Usage(w, RetroLabelSourcesVerb)
		}
		switch v := args[i+1]; {
		case args[i] == "--items" && list == "":
			list = v
		case args[i] == "--sprint" && retroSprintOK(v):
			sprint = v
		default:
			return base.Usage(w, RetroLabelSourcesVerb)
		}
	}
	if len(retroLabelItems(list)) == 0 || !retroOneLine(list) {
		return base.Usage(w, RetroLabelSourcesVerb)
	}
	w = retroWorld(w)
	f, haveBacklog, err := retroLabelRead(w)
	if err != nil {
		return retroCannot(w, RetroLabelSourcesVerb, err)
	}
	r := retroLabelCheck(f, list)
	if r.rows == 0 {
		why := "no item with a Status line in " + retroBacklogRel() + " and no labelled snapshot line"
		if !haveBacklog && !f.haveSnapshot {
			why = "no backlog at " + retroBacklogRel() + " and no snapshot"
		}
		fmt.Fprintf(w.Stdout, "LABEL-SOURCE: SKIPPED -- %s;%s\n", why, r.missing())
		return base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"outcome": "nothing"}}
	}
	fmt.Fprintln(w.Stdout, r.summary())
	for _, l := range r.lines {
		fmt.Fprintln(w.Stdout, l)
	}
	res := retroAnswer(0, "clean")
	if r.stale+r.unbacked > 0 {
		fmt.Fprint(w.Stdout, r.decision(sprint))
		res.Values["outcome"] = "surface"
	}
	res.Values["stale"], res.Values["unbacked"] = strconv.Itoa(r.stale), strconv.Itoa(r.unbacked)
	return res
}

func retroLabelRead(w base.World) (f retroLabelFiles, haveBacklog bool, err error) {
	if f.backlog, haveBacklog, err = retroReadText(w, retroAt(w, retroBacklogRel())); err != nil {
		return
	}
	if f.snapshot, f.haveSnapshot, err = retroReadText(w, record.SnapshotPath(w)); err != nil {
		return
	}
	f.histories = map[string]record.DecHistPlaces{}
	for name, path := range map[string]string{record.HistoryRequestsName: record.HistoryRequestsPath(w), record.HistoryAnswersName: record.HistoryAnswersPath(w)} {
		data, found, rerr := retroRead(w, path)
		if rerr != nil {
			return f, haveBacklog, rerr
		}
		if found {
			f.histories[name] = record.DecHistPlacesOf(data)
		}
	}
	dir := retroAt(w, "docs/escalations")
	if there, derr := retroIsDir(w, dir); derr != nil || !there {
		return f, haveBacklog, derr
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".md") {
			continue
		}
		if isDir, derr := retroIsDir(w, dir+"/"+n); derr == nil && isDir {
			continue
		}
		data, _, rerr := retroReadText(w, dir+"/"+n)
		if rerr != nil {
			return f, haveBacklog, rerr
		}
		f.escalations = append(f.escalations, append([]byte{}, data...))
	}
	return
}
