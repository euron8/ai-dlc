package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// convKVersionFile is the installed version's file, below a project root.
var convKVersionFile = strings.Join([]string{".claude", ".ai-dlc" + "-version"}, "/")

// convKRoot is the nearest directory above a pass that carries an installed version, "" when none does. The
// directories are those of the path as it is spelled, its links kept.
func convKRoot(w base.World, pass string) (string, error) {
	dir, err := convKSpelled(w, convDir(pass))
	if err != nil {
		return "", err
	}
	return convKAbove(w, dir)
}

// convKAbove is the nearest of a directory and those above it, by its path as given, that carries an installed
// version, "" when none does.
func convKAbove(w base.World, dir string) (string, error) {
	for d := strings.TrimSuffix(dir, "/"); d != ""; d = d[:strings.LastIndexByte(d, '/')] {
		if is, err := mergeAdvPlaceIsFile(w, d+"/"+convKVersionFile); is || err != nil {
			return d, err
		}
	}
	return "", nil
}

// convKSpelled is a directory's path from the root with its links kept: a ".." takes off the name before it. A
// path that leads to no directory when it is read so is the one the system finds, with no link in it; "" when it
// finds none.
func convKSpelled(w base.World, dir string) (string, error) {
	at := ""
	for _, name := range strings.Split(convAbs(w, dir), "/") {
		switch name {
		case "", ".":
			continue
		case "..":
			if at != "" {
				at = at[:strings.LastIndexByte(at, '/')]
			}
			continue
		}
		at += "/" + name
		is, err := mergeAdvPlaceIsDir(w, at)
		if err != nil {
			return "", err
		}
		if !is {
			phys, err := base.PhysicalPath(w.FS, w.Cwd, dir)
			if mergePathGone(err) {
				return "", nil
			}
			return phys, err
		}
	}
	return at, nil
}

// convKHistoryRead reads the install history of the project at root.
func convKHistoryRead(w base.World, root string) convKHistory {
	if root == "" {
		return convKHistory{State: convKStampNoHistory, Why: "no directory above the series carries " + convKVersionFile}
	}
	h := convKHistory{State: convKStampOK}
	tree := mergeGit(w, root, "rev-parse", "--is-inside-work-tree", "--is-shallow-repository")
	said := base.FieldsAwk(string(tree.Stdout))
	unread := convKHistory{State: convKStampUnread, Why: convKUnreadWhy(root)}
	switch {
	case tree.Err != nil, tree.Exit != 0 && convEraHasGit(w, root), tree.Exit == 0 && len(said) != 2:
		return unread
	case tree.Exit != 0, said[0] != "true":
		return convKHistory{State: convKStampNoHistory, Why: "git reads no work tree at " + root}
	}
	if said[1] == "true" {
		h.State, h.Why = convKStampShallow, root+" is a shallow clone, whose history is cut short"
	}
	log := mergeGit(w, root, "log", "--no-color", "--no-ext-diff", "--no-textconv", "-p", "--format=C %ct", "--", convKVersionFile)
	if log.Err != nil || log.Exit != 0 {
		// Git answers 1 here on a branch with no commit yet: there is no history to ask, which is an answer.
		if head := mergeGit(w, root, "rev-parse", "--verify", "--quiet", "HEAD"); log.Err != nil || head.Err != nil || head.Exit != 1 {
			return unread
		}
		return convKHistory{State: convKStampNoHistory, Why: "no commit stands on the branch at " + root}
	}
	h.Rows = convKLogParse(string(log.Stdout))
	return h
}

func convKUnreadWhy(root string) string {
	return "git cannot read the history of " + convKVersionFile + " in " + root
}

// convKHistoryAt is the install history of the project at root, read once a run. One that git could not read is not
// kept: the next arm asks again.
func (r *convRun) convKHistoryAt(root string) convKHistory {
	h, read := r.k.histories[root]
	if !read {
		h = convKHistoryRead(r.w, root)
		if h.State == convKStampUnread {
			return h
		}
		if r.k.histories == nil {
			r.k.histories = map[string]convKHistory{}
		}
		r.k.histories[root] = h
	}
	return h
}

// convKStampAt is when a release or a later one was first installed in the project at root, UTC, and the state
// of that answer: `ok`; `shallow`, with the first install the clone shows, "" when it shows none; `no-history`
// when root is "", or is in no work tree; `no-stamp` when no commit installed one; `unread` when git did not answer.
func (r *convRun) convKStampAt(root, release string) (stamp, state string) {
	return convKLookup(r.convKHistoryAt(root), release)
}

// convKProject is the project above the series' first pass, "" for none.
func (r *convRun) convKProject() string {
	if r.k.root == nil {
		root, err := convKRoot(r.w, r.passes[0].File)
		r.k.root, r.k.unread = &root, err
	}
	return *r.k.root
}

// convKSeriesStamp is convKStampAt for the project above the series.
func (r *convRun) convKSeriesStamp(release string) (stamp, state string) {
	root := r.convKProject()
	if r.k.unread != nil {
		return "", convKStampUnread
	}
	return r.convKStampAt(root, release)
}

// convKStamp is convKStampAt for the project above the series, as arms K, K2 and K3 date by it: state is "" with
// a stamp, the first install a shallow clone shows included; else convWhyNoHistory when git reads no history,
// convWhyNoStamp, or convKStampUnread, after which the gate cannot run.
func (r *convRun) convKStamp(release string) (stamp, state string) {
	stamp, state = r.convKSeriesStamp(release)
	switch {
	case state == convKStampUnread:
		why := "the project above " + r.passes[0].File + " cannot be looked for"
		if r.k.unread == nil {
			why = convKUnreadWhy(r.convKProject())
		}
		if r.k.fault == nil {
			r.k.fault = r.convHFault("%s, so %s cannot be dated", why, release)
		}
		return "", state
	case stamp != "":
		return stamp, ""
	case r.convKProject() != "" && state == convKStampNoHistory:
		return "", convWhyNoHistory
	}
	return "", convWhyNoStamp
}

// convKDate dates the series' first pass against a release: "" when the release binds the series, else the
// reason word and the sentence that says why it does not.
func (r *convRun) convKDate(release string) (stamp, word, why string) {
	first := r.passes[0]
	stamp, word, why = r.convKDateAt(release, first)
	switch word {
	case convWhyUndated:
		why = "the first pass " + why
	case convWhyLegacy:
		why = "the series opened (" + convBase(first.File) + ", " + first.At + ") before " + release + " was installed (" + stamp + ")"
	}
	return stamp, word, why
}

// convKDateAt dates one pass against a release, by that pass's own time: word is "" when the release binds it. why is "" for a pass
// invoked before the release was installed, and for a history that could not be read.
func (r *convRun) convKDateAt(release string, p convPass) (stamp, word, why string) {
	stamp, word = r.convKStamp(release)
	if word == convKStampUnread {
		return "", word, "" // convKStamp has set the gate's answer
	}
	if word != "" {
		root := r.convKProject()
		if why = r.convKHistoryAt(root).Why; why == "" || word == convWhyNoStamp && root != "" {
			why = "no commit in " + root + " installed " + release + " or later"
		}
		return "", word, why
	}
	if word = convKOpened(p.At, stamp); word == convWhyUndated {
		why = convBase(p.File) + " has no ISO 8601 UTC invoked_at ('" + p.At + "') to date against " + stamp
	}
	return stamp, word, why
}

// convKBinds dates the series for a finding of an arm. When the release does not bind the series the arm is
// recorded as not judged, with what it saw, and ok is false.
func (r *convRun) convKBinds(arm, release, saw string) (stamp string, ok bool) {
	stamp, word, why := r.convKDate(release)
	if word == convKStampUnread {
		return "", false // convKStamp has set the gate's answer
	}
	if word != "" {
		r.unjudge(arm, word, saw+"; "+why+".")
		return "", false
	}
	return stamp, true
}
