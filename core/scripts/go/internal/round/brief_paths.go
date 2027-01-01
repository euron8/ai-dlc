package round

import (
	"bytes"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// briefPlace is where a run stands: the project root with no link in it, and whether the caller stands in
// the root itself.
type briefPlace struct {
	w      base.World
	root   string
	atRoot bool
}

func briefPlaceOf(w base.World) (briefPlace, *briefNo) {
	_, root, err := base.PhysicalPathAsked(w.FS, w.Cwd, w.Root+"/")
	if err != nil {
		return briefPlace{}, briefCannot("cannot resolve the project root %s: %v", base.ShownName(w.Root), err)
	}
	// The caller stands in the root when the two names lead to one directory, as the system answers it.
	same, err := w.FS.SameFile(w.Cwd, w.Root)
	if err != nil {
		return briefPlace{}, briefCannot("cannot tell whether the caller's directory %s is the project root %s: %v", base.ShownName(w.Cwd), base.ShownName(w.Root), err)
	}
	return briefPlace{w: w, root: strings.TrimRight(root, "/"), atRoot: same}, nil
}

// shown is an argument's path as a brief or a printed line names it. An absolute path, and a relative one
// given by a caller who stands in the project root, is shown as given. A relative one given from anywhere
// else is shown from the project root (the place a brief's reader takes it from), or whole when it leaves
// the project. file: the path names a file, so its last name is kept as given.
//
// A path that ends a line is refused, not quoted. Every line this is written into is read back by another
// program, which takes the path by splitting the line on a line end, so a quoted path would print on one line
// and still be broken where it lands.
func (p briefPlace) shown(arg string, file bool) (string, *briefNo) {
	if strings.HasPrefix(arg, "/") || p.atRoot {
		return briefPathOne(arg)
	}
	phys, err := p.asked(arg, file)
	if err != nil {
		return "", briefCannot("cannot resolve %s from %s: %v", base.ShownName(arg), base.ShownName(p.w.Cwd), err)
	}
	if rel, ok := strings.CutPrefix(phys, p.root+"/"); ok {
		return briefPathOne(rel)
	}
	return briefPathOne(phys)
}

// briefPathOne is a path as shown answers with it: one the brief's reader takes back by splitting the line it
// stands on, so a path that ends a line is refused and named. A tab alone ends no line and passes.
func briefPathOne(path string) (string, *briefNo) {
	if waitMarkEndsLine(path) {
		return "", briefCannot("the path %s ends a line, and every program that reads this brief takes a path by splitting the line it stands on, so this one cannot be read back. Rename the directory or file it names, then run this again", base.ShownName(path))
	}
	return path, nil
}

// asked is a path with no link in it and every name as it was asked for, so a path that reaches a place by
// other names than the ones that place was asked for by is not taken for one inside it. Directories that are
// not there yet are kept as given; what the system cannot resolve is an error. file: the last name is not
// followed.
func (p briefPlace) asked(arg string, file bool) (string, error) {
	fsys, cwd := p.w.FS, p.w.Cwd
	resolve := base.PhysicalNew
	if file {
		resolve = base.PhysicalFile
	}
	if _, err := resolve(fsys, cwd, arg); err != nil {
		return "", err
	}
	head, kept := arg, ""
	if !strings.HasPrefix(head, "/") {
		head = cwd + "/" + head
	}
	head = strings.TrimRight(head, "/")
	for whole := false; ; whole = true {
		last := briefBase(head)
		if whole || !file || last == "." || last == ".." {
			_, got, err := base.PhysicalPathAsked(fsys, cwd, head+"/")
			if err == nil {
				return strings.TrimRight(got, "/") + kept, nil
			}
			if !base.NothingThere(err) || head == "" {
				return "", err
			}
		}
		head, kept = strings.TrimRight(strings.TrimSuffix(head, last), "/"), "/"+last+kept
	}
}

// fromRoot is a path a record or a default names from the project root, as the file calls take it.
func (p briefPlace) fromRoot(rel string) string {
	if strings.HasPrefix(rel, "/") {
		return rel
	}
	return p.w.Root + "/" + rel
}

// at is the path the file calls take for a shown path: a relative one shown from the root is taken from
// there when the caller stands elsewhere.
func (p briefPlace) at(shown string) string {
	if p.atRoot {
		return shown
	}
	return p.fromRoot(shown)
}

// area judges an out directory before it is made: spelled inside the brief area, and inside it with every
// link resolved.
func (p briefPlace) area(arg string) (shown string, in bool, no *briefNo) {
	// A path spelled outside the area as it was given is outside it, wherever its links lead.
	if (p.atRoot || strings.HasPrefix(arg, "/")) && !briefAreaSpelled(arg, p.w.Root, p.root) {
		return arg, false, nil
	}
	shown, no = p.shown(arg, false)
	if no != nil {
		return "", false, no
	}
	phys, err := p.asked(arg, false)
	if err != nil {
		return "", false, briefCannot("cannot resolve --out-dir %s: %v", base.ShownName(arg), err)
	}
	return shown, briefAreaSpelled(shown, p.w.Root, p.root) && briefAreaPhysical(phys, p.root), nil
}

// briefAreaNo is the refusal of an out directory outside the brief area.
func briefAreaNo(flag, arg, root string) *briefNo {
	return briefRefuse(BriefRefusedArea, "%s '%s' is outside %s of the project root %s; the dispatch guard reads a brief nowhere else; pass a directory under %s", flag, base.ShownName(arg), briefArea, base.ShownName(root), briefArea)
}

// briefLook asks whether a plain file is at a path, a link to one followed. Nothing there, and something
// there that is no plain file, answer false; a path that cannot be looked at is no answer.
func briefLook(w base.World, path string) (there bool, no *briefNo) {
	st, err := w.FS.Stat(path)
	switch {
	case err == nil:
		return st.IsRegular, nil
	case base.NothingThere(err):
		return false, nil
	}
	return false, briefCannot("cannot tell whether %s is there: %v", base.ShownName(path), err)
}

// briefIsFile: a plain file, a link to one followed.
func briefIsFile(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsRegular
}

func briefIsDir(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsDir
}

// briefReadText reads an input the briefs copy from. A file that is not plain, cannot be read or holds a NUL
// byte cannot be copied.
func briefReadText(w base.World, path, what string) (string, *briefNo) {
	if !briefIsFile(w, path) {
		return "", briefCannot("%s '%s' is not a file", what, base.ShownName(path))
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return "", briefCannot("cannot read %s '%s': %v", what, base.ShownName(path), err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", briefCannot("%s '%s' holds a NUL byte; a brief copies text only", what, base.ShownName(path))
	}
	return string(data), nil
}

// briefReadIfAny reads a file that may be absent or empty: text is "" for either. A file that is there and
// is not plain, or cannot be read, cannot be judged.
func briefReadIfAny(w base.World, path, what string) (text string, no *briefNo) {
	st, err := w.FS.Stat(path)
	if err != nil {
		if _, lerr := w.FS.Lstat(path); lerr != nil && base.NothingThere(lerr) {
			return "", nil
		}
		return "", briefCannot("cannot read %s '%s': %v", what, base.ShownName(path), err)
	}
	if st.IsDir || !st.IsRegular {
		return "", briefCannot("%s '%s' is not a file", what, base.ShownName(path))
	}
	return briefReadText(w, path, what)
}

// briefDefinitionCurrent asks whether a role's rendered agent definition is current, so that a dispatch
// bound to it already carries the role file. Only a plain yes counts: a no, a skip, a check that could not
// run and a check this program does not hold all keep the sentence that sends the reader to the role file.
func briefDefinitionCurrent(w base.World, role string) bool {
	r := base.Call(w, BriefAgentsCheckVerb, "--check", "--role", role)
	return r.Exit == 0 && r.Status == ""
}

// briefRoleSent says whether a run keeps the role-file sentence and the contract line: it drops them only
// for the role's own file under the project root, named as the default names it, with a current definition.
func briefRoleSent(w base.World, p briefPlace, roleFile, role string, given bool) bool {
	if roleFile != briefRolesDir+role+".md" || (given && !p.atRoot) {
		return true
	}
	return !briefDefinitionCurrent(w, role)
}

// briefWrite makes the out directory and writes each file, in order.
func briefWrite(w base.World, dir string, files []briefFile) *briefNo {
	if err := w.FS.Mkdir(dir, 0o777); err != nil {
		return briefCannot("cannot create %s: %v", base.ShownName(dir), err)
	}
	for _, f := range files {
		if err := w.FS.WriteFile(dir+"/"+f.Name, []byte(f.Text), 0o644); err != nil {
			return briefCannot("cannot write %s/%s: %v", base.ShownName(dir), f.Name, err)
		}
	}
	return nil
}

// briefFile is one file a run writes: its name in the out directory and its whole text.
type briefFile struct{ Name, Text string }

// briefStatePath is a path under the state directory, from the project root.
func briefStatePath(rel string) string { return record.OutputName + "/" + rel }
