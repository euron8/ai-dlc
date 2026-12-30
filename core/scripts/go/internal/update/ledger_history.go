package update

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What re-verification asks the distribution's history. A question git does not answer ends the run: it is
// never read as "no commit".

// ledgerHistory is the clone with the two releases the ledger is held against, as full commit ids.
type ledgerHistory struct {
	d            *Dist
	base, theirs string
	version      string     // of theirs, as an annotation names it
	files        []string   // every file at theirs
	tree         []DistFile // the same, with what is needed to lay them down
	distOnly     []string   // old tests that stay in the distribution
	spans        map[string][]string
	cuts         []string // the commits from base to theirs that cut a release, newest first
	cutsRead     bool
}

func (h *ledgerHistory) lines(stdin []byte, args ...string) ([]string, error) {
	out := h.d.Git(stdin, append([]string{"-c", "core.quotePath=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("git %s failed on the clone%s", args[0], distSaid(out))
	}
	text := strings.TrimSuffix(string(out.Stdout), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

// open reads what every entry needs of theirs. named is what the caller called theirs, for a release that
// holds no version.
func (h *ledgerHistory) open(named string) error {
	text, had, err := h.d.Show(h.theirs, "VERSION")
	if err != nil {
		return err
	}
	if h.version = base.TrimSpaceC(string(text)); !had || h.version == "" {
		h.version = base.ShownName(named)
	}
	if h.tree, err = h.d.Files(h.theirs); err != nil {
		return err
	}
	for _, f := range h.tree {
		h.files = append(h.files, f.Path)
		if name, ok := strings.CutPrefix(f.Path, "core/fixtures/"); ok {
			if name, ok = strings.CutSuffix(name, "/.dist-only"); ok && !strings.Contains(name, "/") {
				h.distOnly = append(h.distOnly, name)
			}
		}
	}
	h.spans = map[string][]string{}
	return nil
}

// commits is every commit up to theirs whose message holds one of the words, newest first, with the files it
// changes against any of its parents.
func (h *ledgerHistory) commits(words []string) ([]ledgerCommit, error) {
	if len(words) == 0 {
		return nil, nil
	}
	args := []string{"-c", "i18n.logOutputEncoding=UTF-8", "log", "--no-show-signature", "-z", "-F", "--format=%H%n%B"}
	for _, w := range words {
		args = append(args, "--grep="+w)
	}
	out := h.d.Git(nil, append(args, h.theirs, "--")...)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the clone's history could not be searched for the entries' ids%s", distSaid(out))
	}
	var all []ledgerCommit
	var ids []string
	for _, rec := range strings.Split(string(out.Stdout), "\x00") {
		if rec == "" {
			continue
		}
		id, message, _ := strings.Cut(rec, "\n")
		if !ledgerCommitLine.MatchString(id) {
			return nil, errors.New("git log answered in a form this program does not know")
		}
		all, ids = append(all, ledgerCommit{ID: id, Message: message}), append(ids, id)
	}
	changed, err := h.changed(ids)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i].Files = changed[all[i].ID]
	}
	return all, nil
}

// changed is the files each of the commits changes against any of its parents.
func (h *ledgerHistory) changed(ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	lines, err := h.lines([]byte(strings.Join(ids, "\n")+"\n"), "diff-tree", "--stdin", "-m", "-r", "--root", "--no-renames", "--name-only")
	if err != nil {
		return nil, err
	}
	asked := map[string]bool{}
	for _, id := range ids {
		asked[id] = true
	}
	now := ""
	for _, l := range lines {
		if asked[l] {
			now = l
		} else {
			out[now] = append(out[now], l)
		}
	}
	return out, nil
}

// span is the commits a naming commit answers for: itself, and for one that cuts a release all since the
// release before it.
func (h *ledgerHistory) span(c ledgerCommit) ([]string, error) {
	if ids, ok := h.spans[c.ID]; ok {
		return ids, nil
	}
	ids := []string{c.ID}
	if c.cutsRelease() {
		parents, err := h.lines(nil, "rev-list", "--parents", "-n", "1", c.ID)
		if err != nil {
			return nil, err
		}
		if len(parents) == 1 && strings.Contains(parents[0], " ") {
			before, err := h.lines(nil, "rev-list", "-n", "1", c.ID+"^", "--", "VERSION")
			if err != nil {
				return nil, err
			}
			since := c.ID
			if len(before) == 1 {
				since = before[0] + ".." + c.ID
			}
			if ids, err = h.lines(nil, "rev-list", since); err != nil {
				return nil, err
			}
		}
	}
	h.spans[c.ID] = ids
	return ids, nil
}

// spanFiles fills in what a release changed since the one before it.
func (h *ledgerHistory) spanFiles(c *ledgerCommit) error {
	ids, err := h.span(*c)
	if err != nil {
		return err
	}
	changed, err := h.changed(ids)
	if err != nil {
		return err
	}
	c.Span = nil
	for _, id := range ids {
		c.Span = append(c.Span, changed[id]...)
	}
	return nil
}

// diff is the changes a naming commit, or the release it cuts, makes to paths.
func (h *ledgerHistory) diff(c ledgerCommit, paths []string) ([]byte, error) {
	ids, err := h.span(c)
	if err != nil {
		return nil, err
	}
	out := h.d.Git([]byte(strings.Join(ids, "\n")+"\n"), append([]string{"-c", "core.quotePath=false", "--literal-pathspecs", "diff-tree",
		"--stdin", "-m", "-r", "-p", "-U0", "--no-renames", "--root", "--no-color", "--no-ext-diff", "--no-textconv", "--text",
		"--src-prefix=a/", "--dst-prefix=b/", "--"}, paths...)...)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the changes of commit %s could not be read%s", c.ID, distSaid(out))
	}
	return out.Stdout, nil
}

// absorbedAt is the version of the release, after base, from which on every release up to theirs reads as closed
// in the file. A release is a commit on the way from base to theirs that changes VERSION.
func (h *ledgerHistory) absorbedAt(file string, closed func(text string) bool) (string, error) {
	if !h.cutsRead {
		cuts, err := h.lines(nil, "rev-list", "--first-parent", h.base+".."+h.theirs, "--", "VERSION")
		if err != nil {
			return "", err
		}
		h.cuts, h.cutsRead = cuts, true
	}
	if len(h.cuts) == 0 {
		return h.version, nil
	}
	var ask strings.Builder
	for _, c := range h.cuts {
		ask.WriteString(c + ":" + file + "\n" + c + ":VERSION\n")
	}
	at, err := h.lines([]byte(ask.String()), "cat-file", "--batch-check=%(objecttype) %(objectname)")
	if err != nil {
		return "", err
	}
	if len(at) != 2*len(h.cuts) {
		return "", errors.New("git cat-file answered in a form this program does not know")
	}
	var ids []string
	for i, l := range at {
		id, blob := strings.CutPrefix(l, "blob ")
		if at[i] = ""; blob {
			at[i], ids = id, ledgerAdd(ids, id)
		}
	}
	out := h.d.Git([]byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("the releases' files could not be read%s", distSaid(out))
	}
	blobs, err := record.GitBatchBlobs(out.Stdout, ids)
	if err != nil {
		return "", err
	}
	text := map[string]string{} // a file that is not there reads as empty, as at base and at theirs
	for i, id := range ids {
		text[id] = string(blobs[i])
	}
	version := h.version
	for i := range h.cuts { // newest first
		if !closed(text[at[2*i]]) {
			break
		}
		if v := base.TrimSpaceC(text[at[2*i+1]]); v != "" {
			version = v
		}
	}
	return version, nil
}

// ledgerTreeName opens the name of a release laid down under the temporary directory; the process's number ends it.
const ledgerTreeName = "ai-dlc-ledger-theirs-"

// ledgerSweep removes the releases that processes now gone left behind. What it cannot list or remove stays:
// nothing here reads another process's tree.
func ledgerSweep(w base.World, tmp string) {
	names, err := w.FS.ReadDir(tmp)
	if err != nil {
		return
	}
	for _, n := range names {
		digits, mine := strings.CutPrefix(n, ledgerTreeName)
		pid := incomingPid(digits)
		if !mine || pid == 0 || pid == w.Pid {
			continue
		}
		if _, alive := w.Alive(pid); !alive {
			_ = distRemoveTree(w, tmp+"/"+n)
		}
	}
}

// ledgerNotLaid says why the temporary directory did not take the release, by the system's own cause: the error's text
// names a path that is another one in the next run, and a row must not change with it.
func ledgerNotLaid(err error) error {
	why := err
	for next := errors.Unwrap(why); next != nil; next = errors.Unwrap(why) {
		why = next
	}
	if strings.Contains(why.Error(), "/") {
		return errors.New("the temporary directory did not take it")
	}
	return fmt.Errorf("the temporary directory did not take it: %w", why)
}

// lay writes theirs, whole, into a new directory that goes when the program ends. A release that holds
// anything but plain files is not laid down: a receipt would read a tree that is not the release's.
func (h *ledgerHistory) lay(w base.World) (dir string, err error) {
	tmp := w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	if tmp, err = base.PhysicalPath(w.FS, w.Cwd, tmp); err != nil {
		return "", ledgerNotLaid(err)
	}
	ids := make([]string, len(h.tree))
	for i, f := range h.tree {
		if k := incomingKind(f.Mode); k != "file" && k != "program" {
			return "", fmt.Errorf("%s is not a plain file in the release", base.ShownName(f.Path))
		}
		ids[i] = f.Blob
	}
	out := h.d.Git([]byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("its files could not be read%s", distSaid(out))
	}
	blobs, err := record.GitBatchBlobs(out.Stdout, ids)
	if err != nil {
		return "", err
	}
	ledgerSweep(w, tmp)
	dir = tmp + "/" + ledgerTreeName + strconv.Itoa(w.Pid)
	if err := distRemoveTree(w, dir); err != nil {
		return "", ledgerNotLaid(err)
	}
	laid := dir // dir is the result, and a failure below empties it
	w.AtExit(func(w base.World) { _ = distRemoveTree(w, laid) })
	made := map[string]bool{}
	for i, f := range h.tree {
		at := dir + "/" + f.Path
		if d := path.Dir(at); !made[d] {
			if err := w.FS.Mkdir(d, 0o755); err != nil {
				return "", ledgerNotLaid(err)
			}
			made[d] = true
		}
		mode := uint32(0o644)
		if incomingKind(f.Mode) == "program" {
			mode = 0o755
		}
		if err := w.FS.WriteFile(at, blobs[i], mode); err != nil {
			return "", ledgerNotLaid(err)
		}
	}
	return dir, nil
}

func (h *ledgerHistory) has(p string) bool { return slices.Contains(h.files, p) }
