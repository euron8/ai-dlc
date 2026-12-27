package record

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// GatePlanPath is the plan of one story's gate at one pass. gate is 1, 2, 3 or close.
func GatePlanPath(w base.World, sprint, story, gate, pass string) string {
	return MergePlanDir(w, sprint) + "/" + story + "-g" + gate + "-p" + pass + mergePlanEnd
}

// GatePlanAsidePath is where a plan is put aside at its nonce.
func GatePlanAsidePath(plan, nonce string) string { return plan + "." + nonce }

// GatePlanWrite puts a plan in place whole, with its directory when that is not there.
func GatePlanWrite(w base.World, path, sprint string, p GatePlan) error {
	data, err := GatePlanEncode(p)
	if err != nil {
		return err
	}
	if err := w.FS.Mkdir(MergePlanDir(w, sprint), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(path, data, 0o644)
}

// GatePlanRead reads a plan or an aside. there is false when there is no such file; one that is there and cannot
// be read, is no plain file or is damaged, is an error.
func GatePlanRead(w base.World, path string) (p GatePlan, there bool, err error) {
	if _, err := w.FS.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return p, false, nil
	}
	data, err := adjudRead(w, path)
	if err != nil {
		return p, true, fmt.Errorf("cannot read %s: %w", base.ShownName(path), err)
	}
	if p, err = GatePlanParse(data); err != nil {
		return p, true, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return p, true, nil
}

// GatePlanAsides is every aside of a sprint, by name. A sprint with no plan directory has none.
func GatePlanAsides(w base.World, sprint string) (out []GatePlanAside, err error) {
	dir := MergePlanDir(w, sprint)
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if a, ok := gatePlanAsideOf(dir, n); ok {
			out = append(out, a)
		}
	}
	return out, nil
}
