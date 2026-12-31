package state

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// The architecture verbs that need nothing of a later package.
const (
	ArchCloseVerb = "architecture close"
	ArchIndexVerb = "architecture index"
)

func init() {
	base.Register(base.Verb{Name: ArchCloseVerb, Usage: "--sprint <N> [--doc P] [--index P] [--no-commit]", Run: ArchClose})
	base.Register(base.Verb{Name: ArchIndexVerb, Usage: "[--doc P] [--out P]", Run: ArchIndex})
}

// archArgs reads flags that each take a value, once each, and the flags of bare, which take none.
func archArgs(args []string, takes, bare []string) (map[string]string, bool) {
	got := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if _, twice := got[a]; twice {
			return nil, false
		}
		switch {
		case retroHas(bare, a):
			got[a] = "yes"
		case retroHas(takes, a) && i+1 < len(args) && args[i+1] != "" && retroOneLine(args[i+1]):
			i++
			got[a] = args[i]
		default:
			return nil, false
		}
	}
	return got, true
}

// archFile is a file argument as a path from the root when it lies there: the name that is printed and handed
// to git. A relative one is under the directory the caller stands in.
func archFile(w base.World, given, name string) string {
	if given == "" {
		return "docs/" + name + ".md"
	}
	return strings.TrimPrefix(retroAbs(w, given), w.Root+"/")
}

func archAt(w base.World, name string) string {
	if strings.HasPrefix(name, "/") {
		return name
	}
	return retroAt(w, name)
}

// archRender reads the document and renders its index; found is false when there is no document.
func archRender(w base.World, doc, out string) (index, said string, found bool, err error) {
	text, found, err := retroRead(w, archAt(w, doc))
	if err != nil || !found {
		return "", "", found, err
	}
	if there, err := retroOnDisk(w, archAt(w, out)); err != nil {
		return "", "", true, err
	} else if there {
		if same, err := w.FS.SameFile(archAt(w, doc), archAt(w, out)); err != nil {
			return "", "", true, err
		} else if same {
			return "", "", true, errors.New("the index would be written over the document " + base.ShownName(doc))
		}
	}
	index, sections, lines := archIndex(doc, string(text))
	return index, fmt.Sprintf("wrote %s: %d sections from %d-line %s", base.ShownName(out), sections, lines, base.ShownName(doc)), true, nil
}

// ArchIndex writes the index of the architecture document.
func ArchIndex(w base.World, args []string) base.Result {
	a, ok := archArgs(args, []string{"--doc", "--out"}, nil)
	if !ok {
		return base.Usage(w, ArchIndexVerb)
	}
	doc, out := archFile(w, a["--doc"], "architecture"), archFile(w, a["--out"], "architecture-index")
	index, said, found, err := archRender(w, doc, out)
	switch {
	case err != nil:
		return retroCannot(w, ArchIndexVerb, err)
	case !found:
		fmt.Fprintf(w.Stderr, "architecture doc not found: %s\n", base.ShownName(doc))
		return retroAnswer(1, "no-doc")
	}
	if err := retroWrite(w, archAt(w, out), []byte(index)); err != nil {
		return retroCannot(w, ArchIndexVerb, err)
	}
	fmt.Fprintln(w.Stderr, said)
	return retroAnswer(0, "written")
}

// ArchClose ends the architecture step: the changelog gets the inventory of the step's records once, the index
// is rendered again, and the changelog, the index and the document are committed together, nothing else.
func ArchClose(w base.World, args []string) base.Result {
	a, ok := archArgs(args, []string{"--sprint", "--doc", "--index"}, []string{"--no-commit"})
	if !ok || !retroSprintOK(a["--sprint"]) {
		return base.Usage(w, ArchCloseVerb)
	}
	if a["--no-commit"] == "" {
		if _, no := retroOwn(w, ArchCloseVerb); no != nil {
			return *no
		}
	}
	w = retroWorld(w)
	n := a["--sprint"]
	say := func(format string, v ...any) { fmt.Fprintf(w.Stdout, "architecture close: "+format+"\n", v...) }
	fail := func(err error) base.Result { return retroCannot(w, ArchCloseVerb, err) }
	refuse := func(outcome, format string, v ...any) base.Result {
		fmt.Fprintf(w.Stderr, "architecture close: "+format+"\n", v...)
		return retroAnswer(1, outcome)
	}
	slot := retroStateRel(retroPlanning, "s"+n)
	if there, err := retroIsDir(w, retroAt(w, slot)); err != nil {
		return fail(err)
	} else if !there {
		return refuse("no-slot", "no sprint slot %s", slot)
	}
	inventory, records, err := archInventory(w, slot)
	if err != nil {
		return fail(err)
	}
	if records == 0 {
		return refuse("no-records", "no adversarial or repair record of the architecture step in %s: nothing to inventory", slot)
	}
	doc, out := archFile(w, a["--doc"], "architecture"), archFile(w, a["--index"], "architecture-index")
	index, _, found, err := archRender(w, doc, out)
	if err != nil {
		return fail(err)
	}
	if !found {
		return refuse("no-doc", "the architecture doc %s does not exist", base.ShownName(doc))
	}

	log := slot + "/changelog-architecture" + ".md"
	text, haveLog, err := retroReadText(w, retroAt(w, log))
	if err != nil {
		return fail(err)
	}
	if archHasRecords(string(text)) {
		say("the changelog already carries its records section; left alone (%d records found)", records)
	} else {
		if !haveLog {
			text = []byte("# Changelog -- architecture step, sprint " + n + "\n\n")
		}
		if err := retroWrite(w, retroAt(w, log), retroAppend(text, []byte("\n"+archRecordsHeading+"\n\n"+inventory))); err != nil {
			return fail(err)
		}
		say("%d records inventoried into %s", records, log)
	}
	if err := retroWrite(w, archAt(w, out), []byte(index)); err != nil {
		return fail(err)
	}
	say("index regenerated at %s", base.ShownName(out))
	if a["--no-commit"] != "" {
		return retroAnswer(0, "written")
	}
	paths := []string{"--", log, out, doc}
	if _, err := retroGit(w, append([]string{"--literal-pathspecs", "add"}, paths...)...); err != nil {
		return fail(err)
	}
	same, err := retroGitAsk(w, append([]string{"--literal-pathspecs", "diff", "--cached", "--quiet"}, paths...)...)
	if err != nil {
		return fail(err)
	}
	if same {
		say("nothing to commit")
		return retroAnswer(0, "nothing")
	}
	if _, err := retroGit(w, append([]string{"--literal-pathspecs", "commit", "-q", "-m",
		"chore(s" + n + "): architecture validation cycle closed -- changelog records, index"}, paths...)...); err != nil {
		return fail(err)
	}
	head, err := retroGitLine(w, "rev-parse", "--short", "HEAD")
	if err != nil {
		return fail(err)
	}
	say("committed %s", head)
	return retroAnswer(0, "committed")
}

// archInventory lists the records of the architecture step in a sprint's directory.
func archInventory(w base.World, slot string) (text string, records int, err error) {
	names, err := w.FS.ReadDir(retroAt(w, slot))
	if err != nil {
		return "", 0, err
	}
	sort.Strings(names)
	for _, name := range names {
		kind, path := archRecordOf(name), retroAt(w, slot+"/"+name)
		if kind == archNoRecord {
			continue
		}
		if isDir, err := retroIsDir(w, path); err == nil && isDir {
			continue
		}
		data, found, err := retroReadText(w, path)
		if err == nil && !found {
			err = errors.New("it went away while it was read")
		}
		if err != nil {
			return "", 0, fmt.Errorf("%s/%s: %w", slot, base.ShownName(name), err)
		}
		text += archInventoryLine(base.ShownName(name), string(data), kind)
		records++
	}
	return text, records, nil
}
