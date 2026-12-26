package release

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The first word PlanRotate takes.
const (
	planReport = "report"
	planApply  = "apply"
)

// planRotateWait is how long an apply waits for another one to end.
const planRotateWait = 30 * time.Second

// PlanRotate moves the spent sections and old batch records of a plan over its byte ceiling to its archive.
// The first word of args is `report`, which writes nothing, or `apply`; the rest is
// `<plan> [--ceiling <n>] [--archive <p>]`. A refusal is Exit 1 with Values["outcome"].
func PlanRotate(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return base.Refuse(w, "%s: rotates the plans of the distribution and this root is not it", planVerbRotate)
	}
	if len(args) == 0 || args[0] != planReport && args[0] != planApply {
		return base.Refuse(w, "%s: the first word is neither %s nor %s", planVerbRotate, planReport, planApply)
	}
	r := planRotation{w: w, verb: planVerbRotate, apply: args[0] == planApply}
	if r.apply {
		r.verb = planVerbApply
	}
	ceiling, archive := "", ""
	for args = args[1:]; len(args) > 0; args = args[1:] {
		switch a := args[0]; {
		case a == "--ceiling" || a == "--archive":
			if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "--") {
				return base.Refuse(w, "%s: %s has no value", r.verb, a)
			}
			if args = args[1:]; a == "--ceiling" {
				ceiling = args[0]
			} else {
				archive = args[0]
			}
		case a == "" || strings.HasPrefix(a, "-") || r.arg != "":
			return base.Usage(w, r.verb)
		default:
			r.arg = a
		}
	}
	if r.arg == "" {
		return base.Usage(w, r.verb)
	}
	var ok bool
	if ceiling == "" {
		r.ceiling, ok = planEnvCeiling(w)
	} else {
		r.ceiling, ok = planCeiling(ceiling)
	}
	if !ok {
		return base.Refuse(w, "%s: the ceiling is not a byte count", r.verb)
	}
	if r.apply {
		dir, err := planLockDir(w)
		if err != nil {
			return base.Refuse(w, "%s: %v", r.verb, err)
		}
		unlock, err := w.Lock(base.LockSpec{Dir: dir, Wait: planRotateWait})
		if err != nil {
			return base.Refuse(w, "%s: %v", r.verb, err)
		}
		defer unlock()
	}
	return r.run(archive)
}

// planLockDir is the one lock of every worktree's plan rotation.
func planLockDir(w base.World) (string, error) {
	out := base.Git(w, w.Root, "rev-parse", "--git-common-dir")
	if out.Err != nil {
		return "", out.Err
	}
	dir := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Exit != 0 || dir == "" {
		return "", fmt.Errorf("git rev-parse --git-common-dir: exit %d: %s", out.Exit, strings.Trim(string(out.Stderr), "\n"))
	}
	if !strings.HasPrefix(dir, "/") {
		dir = w.Root + "/" + dir
	}
	return dir + "/ai-dlc-plan-rotate.lock", nil
}

type planRotation struct {
	w       base.World
	verb    string
	arg     string
	apply   bool
	ceiling int64
}

func (r planRotation) fail(err error) base.Result { return base.Refuse(r.w, "%s: %v", r.verb, err) }

func (r planRotation) refused(ref *planRefusal) base.Result {
	fmt.Fprintf(r.w.Stderr, "%s: %s: refused (%s): %s; nothing was written\n", r.verb, base.ShownName(r.arg), ref.outcome, base.ShownName(ref.text))
	return base.Result{Exit: 1, Values: map[string]string{"outcome": ref.outcome}}
}

func (r planRotation) run(archiveArg string) base.Result {
	fsys := r.w.FS
	st, err := fsys.Stat(r.arg)
	if err != nil {
		return r.fail(err)
	}
	if !st.IsRegular {
		return r.fail(fmt.Errorf("%s: not a file", r.arg))
	}
	// The plan as named, for its archive's place and name; and the file itself, which is what is written.
	named, err := base.PhysicalFile(fsys, r.w.Cwd, r.arg)
	if err != nil {
		return r.fail(err)
	}
	plan, err := base.PhysicalPath(fsys, r.w.Cwd, r.arg)
	if err != nil {
		return r.fail(err)
	}
	root, err := base.PhysicalPath(fsys, r.w.Cwd, r.w.Root)
	if err != nil {
		return r.fail(err)
	}
	name := planBase(named)
	if archiveArg == "" {
		archiveArg = named[:len(named)-len(name)] + "archive/" + name
	}
	archive, err := base.PhysicalPath(fsys, r.w.Cwd, archiveArg)
	if errors.Is(err, fs.ErrNotExist) { // its directory is still to be made
		archive, err = base.PhysicalFile(fsys, r.w.Cwd, archiveArg)
	}
	if err != nil {
		return r.fail(err)
	}
	var old []byte
	mode := uint32(0o644)
	switch ast, err := fsys.Stat(archive); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return r.fail(err)
	case !ast.IsRegular:
		return r.fail(fmt.Errorf("%s: not a file", archiveArg))
	default:
		if same, err := fsys.SameFile(plan, archive); err != nil {
			return r.fail(err)
		} else if same {
			return r.refused(planRefuse(PlanRefusedArchive, "%s is the plan itself", archiveArg))
		}
		if old, err = fsys.ReadFile(archive); err != nil {
			return r.fail(err)
		}
		mode = ast.Mode & 0o777
	}
	if archive == plan {
		return r.refused(planRefuse(PlanRefusedArchive, "%s is the plan itself", archiveArg))
	}

	doc, err := fsys.ReadFile(plan)
	if err != nil {
		return r.fail(err)
	}
	if int64(len(doc)) <= r.ceiling {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	rel := func(p string) string { return strings.TrimPrefix(p, strings.TrimSuffix(root, "/")+"/") }
	cut, ref := planSplit(doc, r.ceiling, rel(archive), name)
	if ref != nil {
		return r.refused(ref)
	}
	text, write, ref := planArchiveText(old, doc, rel(plan), strings.TrimSuffix(name, ".md"), cut)
	if ref != nil {
		return r.refused(ref)
	}

	fmt.Fprintf(r.w.Stdout, "%s: %s: %d bytes over a ceiling of %d; %d span(s) move to %s and leave %d bytes\n",
		r.verb, base.ShownName(rel(plan)), len(doc), r.ceiling, len(cut.spans), base.ShownName(rel(archive)), len(cut.plan))
	for _, s := range cut.spans {
		what := "spent sections or paragraphs"
		if s.record {
			what = "batch record " + s.num
		}
		fmt.Fprintf(r.w.Stdout, "  lines %d..%d  %d bytes  %s\n", s.first, s.last, s.size, what)
	}
	if !write {
		fmt.Fprintf(r.w.Stdout, "  %s already ends with them: an earlier run stopped before it wrote the plan\n", base.ShownName(rel(archive)))
	}
	res := base.Result{Values: map[string]string{
		"ranges": cut.ranges, "spans": strconv.Itoa(len(cut.spans)), "bytes": strconv.Itoa(len(cut.plan)),
	}}
	if !r.apply {
		return res
	}
	if write {
		if err := fsys.Mkdir(archive[:strings.LastIndex(archive, "/")+1], 0o755); err != nil {
			return r.fail(err)
		}
		if err := fsys.WriteFile(archive, text, mode); err != nil {
			return r.fail(err)
		}
	}
	if err := fsys.WriteFile(plan, cut.plan, st.Mode&0o777); err != nil {
		return r.fail(fmt.Errorf("the archive is written and the plan is not, run this again: %w", err))
	}
	return res
}
