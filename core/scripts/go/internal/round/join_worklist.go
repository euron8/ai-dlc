package round

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: JoinWorklistVerb, Usage: "<repair-dir> [--record F] [--keep]", Run: joinWlVerb})
}

// joinWlVerb prints the serial worklist of a joined repair. Exit 0: every file was assessed. Exit 1: at least
// one was not, and Values["unassessable"] counts them. Exit 2: usage, or something that could not be read. The
// pre-repair copies are taken away once the worklist is written out, unless --keep is given.
func joinWlVerb(w base.World, args []string) base.Result {
	dir, rec, keep := "", "", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--record" && i+1 < len(args):
			i++
			rec = args[i]
		case a == "--keep":
			keep = true
		case a == "-h", a == "--help", a == "--record", a == "", dir != "" && a[0] != '-':
			return base.Usage(w, JoinWorklistVerb)
		case a[0] == '-':
			fmt.Fprintln(w.Stderr, joinTold("ERROR: unknown option "+a))
			return base.Usage(w, JoinWorklistVerb)
		default:
			dir = a
		}
	}
	if dir == "" {
		return base.Usage(w, JoinWorklistVerb)
	}
	res, spent, err := joinWlMake(w, dir, rec)
	if err != nil {
		return joinRefuse(w, "ERROR: %v", err)
	}
	if _, err := io.WriteString(w.Stdout, strings.Join(res.Lines, "\n")+"\n"); err != nil {
		return joinRefuse(w, "ERROR: cannot write the worklist: %v", err)
	}
	out := base.Result{Values: map[string]string{
		"files":        strconv.Itoa(res.Files),
		"replaced":     strconv.Itoa(len(res.Replaced)),
		"hits":         strconv.Itoa(res.Hits),
		"moved":        strconv.Itoa(len(res.Moved)),
		"unassessable": strconv.Itoa(len(res.Unassessable)),
	}}
	if len(res.Unassessable) > 0 {
		out.Exit = 1
	}
	if !keep {
		if err := joinWlConsume(w, spent); err != nil {
			fmt.Fprintln(w.Stderr, joinTold("ERROR: "+err.Error()))
			out.Exit = 2
		}
	}
	return out
}

// JoinWorklist is the serial worklist of a joined repair: what the repair replaced and where that text still
// stands, and which cites into a repaired file no longer hold. A relative dir or record is taken from the
// project root; an empty record names none. A file that cannot be assessed is a row of the answer. An error is a
// worklist that could not be made; no copy is taken away then. Unless keep is set, the pre-repair copies
// the worklist was made from are taken away; an error with an answer beside it is a copy that would not go.
func JoinWorklist(w base.World, dir, record string, keep bool) (JoinWorklistResult, error) {
	res, spent, err := joinWlMake(w, dir, record)
	if err != nil {
		return JoinWorklistResult{}, err
	}
	if !keep {
		err = joinWlConsume(w, spent)
	}
	return res, err
}

// joinWlSpent is the pre-repair copies a run resolved, by their paths under the repair directory.
type joinWlSpent struct {
	dir    string // with no link in it
	copies []string
}

// joinWlRooted is a path a caller names, taken from the project root.
func joinWlRooted(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return strings.TrimRight(w.Root, "/") + "/" + p
}

// joinWlNamer gives the function that says how a file is printed: from the project root, however the root is
// spelled.
func joinWlNamer(w base.World) (func(p string) string, error) {
	real, asked, err := base.PhysicalPathAsked(w.FS, w.Root, w.Root)
	if err != nil {
		return nil, err
	}
	return func(p string) string {
		for _, root := range []string{w.Root, real, asked} {
			if rest, ok := strings.CutPrefix(p, strings.TrimRight(root, "/")+"/"); ok {
				return rest
			}
		}
		return p
	}, nil
}

// joinWlPair is an assembled file, its pre-repair copy and the parts that repaired it.
type joinWlPair struct {
	now, before string
	parts       []joinWlPart
}

// joinWlPairs reads the split a repair directory holds. ok is false when it holds none.
func joinWlPairs(w base.World, dir string, name func(string) string) (pairs []joinWlPair, copies []string, ok bool, err error) {
	subject, manifest := dir+"/.subject", dir+"/sections/.manifest"
	is, err := joinIsFile(w, subject)
	if err != nil {
		return nil, nil, false, err
	}
	if is {
		data, err := w.FS.ReadFile(subject)
		if err != nil {
			return nil, nil, false, err
		}
		split, err := record.PartSubjectSplitParse(data)
		if err != nil {
			return nil, nil, false, fmt.Errorf("%s: %w", base.ShownName(subject), err)
		}
		if len(split.Parts) == 0 {
			return nil, nil, false, fmt.Errorf("%s names no part", base.ShownName(subject))
		}
		at := map[string]int{}
		for _, p := range split.Parts {
			kept := p.Stem + "/sections/.before"
			if p.Section == "-" {
				kept = ".before/" + p.Stem
			}
			copies = append(copies, kept)
			now := joinWlRooted(w, p.File)
			n, seen := at[now]
			if !seen {
				n = len(pairs)
				at[now] = n
				pairs = append(pairs, joinWlPair{now: now, before: dir + "/" + kept})
			}
			pairs[n].parts = append(pairs[n].parts, joinWlPart{p.First, p.Last, p.Section})
		}
		return pairs, copies, true, nil
	}
	if is, err = joinIsFile(w, manifest); err != nil || !is {
		return nil, nil, false, err
	}
	data, err := w.FS.ReadFile(manifest)
	if err != nil {
		return nil, nil, false, err
	}
	m, err := record.PartSectionManifestParse(data)
	if err != nil {
		return nil, nil, false, fmt.Errorf("%s: %w", base.ShownName(manifest), err)
	}
	if m.Document == "" {
		return nil, nil, false, fmt.Errorf("%s names no document", base.ShownName(manifest))
	}
	one := joinWlPair{now: joinWlRooted(w, m.Document), before: dir + "/sections/.before"}
	for _, p := range m.Parts() {
		one.parts = append(one.parts, joinWlPart{p.First, p.Last, name(dir) + "/sections/" + p.Ordinal + ".md"})
	}
	return []joinWlPair{one}, []string{"sections/.before"}, true, nil
}

// joinWlMake reads the round and makes the worklist. It changes nothing.
func joinWlMake(w base.World, dir, rec string) (res JoinWorklistResult, spent joinWlSpent, err error) {
	if dir == "" {
		return res, spent, errors.New("no repair dir was named")
	}
	if dir = strings.TrimRight(joinWlRooted(w, dir), "/"); dir == "" {
		return res, spent, errors.New("the repair dir resolved to an empty path")
	}
	if is, err := joinIsDir(w, dir); err != nil {
		return res, spent, errors.New(joinUnlooked(base.ShownName(dir), err))
	} else if !is {
		return res, spent, fmt.Errorf("no repair dir at %s", base.ShownName(dir))
	}
	if spent.dir, err = base.PhysicalPath(w.FS, w.Root, dir); err != nil {
		return res, spent, err
	}
	name, err := joinWlNamer(w)
	if err != nil {
		return res, spent, err
	}
	var round joinWlRound
	if rec != "" {
		rec = joinWlRooted(w, rec)
		if is, err := joinIsFile(w, rec); err != nil {
			return res, spent, errors.New(joinUnlooked(base.ShownName(rec), err))
		} else if !is {
			return res, spent, fmt.Errorf("no record at %s", base.ShownName(rec))
		}
		data, err := w.FS.ReadFile(rec)
		if err != nil {
			return res, spent, err
		}
		round.Citations = joinWlCitations(base.ShownName(joinBase(rec)), data)
	}
	pairs, copies, ok, err := joinWlPairs(w, dir, name)
	if err != nil {
		return res, spent, err
	}
	if !ok {
		round.Unassessable = []JoinWorklistUnassessable{{dir, "no `.subject` and no `sections/.manifest` -- a files-mode repair keeps no " +
			"pre-repair copy, so its replaced text and moved cites cannot be derived here"}}
		return joinWlDecide(round), spent, nil
	}
	for _, p := range pairs {
		text := joinWlText{Name: name(p.now)}
		is, err := joinIsFile(w, p.now)
		if err != nil {
			return res, spent, err
		}
		if !is {
			round.Unassessable = append(round.Unassessable, JoinWorklistUnassessable{text.Name, "the repaired file is gone"})
			continue
		}
		data, err := w.FS.ReadFile(p.now)
		if err != nil {
			return res, spent, err
		}
		text.Lines = joinWlLines(data)
		if is, err = joinIsFile(w, p.before); err != nil {
			return res, spent, err
		}
		if !is {
			round.Others = append(round.Others, text)
			round.Unassessable = append(round.Unassessable, JoinWorklistUnassessable{text.Name,
				fmt.Sprintf("no pre-repair copy at %s (split before the copy was kept, or removed)", base.ShownName(p.before))})
			continue
		}
		if data, err = w.FS.ReadFile(p.before); err != nil {
			return res, spent, err
		}
		round.Files = append(round.Files, joinWlFile{text, joinWlLines(data), p.parts})
	}
	spent.copies = copies
	return joinWlDecide(round), spent, nil
}

// joinWlConsume takes the pre-repair copies away: each a plain file at exactly its own path under the repair
// directory, reached through no link. The directory that held whole-file copies goes when nothing is left in it.
func joinWlConsume(w base.World, s joinWlSpent) error {
	var failed []error
	for _, c := range s.copies {
		at := s.dir + "/" + c
		real, err := base.PhysicalPath(w.FS, w.Root, at)
		if err == nil && real != at || err != nil && record.JoinNotThere(w, at, err) {
			continue
		}
		var st base.Info
		if err == nil {
			st, _, err = record.JoinLstat(w, at)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("the pre-repair copy %s cannot be looked at: %w", base.ShownName(at), err))
			continue
		}
		if !st.IsRegular {
			continue
		}
		if err := w.FS.Remove(at); err != nil {
			failed = append(failed, fmt.Errorf("cannot remove the pre-repair copy %s: %w", base.ShownName(at), err))
		}
	}
	held := s.dir + "/.before"
	if len(s.copies) == 0 {
		return errors.Join(failed...)
	}
	st, there, err := record.JoinLstat(w, held)
	if err == nil && there && st.IsDir {
		var left []string
		if left, err = w.FS.ReadDir(held); err == nil && len(left) == 0 {
			err = w.FS.Remove(held)
		}
	}
	if err != nil {
		failed = append(failed, fmt.Errorf("cannot remove %s: %w", base.ShownName(held), err))
	}
	return errors.Join(failed...)
}
