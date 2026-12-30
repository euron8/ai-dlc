package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

// mergeReviewReadable reads a file the caller may read. A directory in the file's place is there and has no
// text. The error is a file that is there, or may be, and could not be asked for or read.
func mergeReviewReadable(w base.World, path string) (data []byte, there bool, err error) {
	info, err := w.FS.Stat(path)
	if mergePathGone(err) {
		return nil, false, nil
	}
	if err == nil && info.IsDir {
		return nil, true, nil
	}
	if err == nil {
		data, err = base.ReadPlain(w.FS, path)
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	return data, true, nil
}

// mergeReviewPlaces is the two paths a file of ours can have under a tree: the installed one, then the
// distribution's.
func mergeReviewPlaces(distPath string) []string {
	installed, ok := base.MapToInstalled(distPath)
	if !ok {
		return []string{distPath}
	}
	return []string{installed, distPath}
}

// mergeReviewInstalled reads a file of ours under the project root, the installed place first. One that is in
// neither place, or cannot be read, is the refusal, which owner is the owner of.
func mergeReviewInstalled(w base.World, distPath, owner string) (path string, data []byte, r *mergeReviewRefusal) {
	for _, p := range mergeReviewPlaces(distPath) {
		path = w.Root + "/" + p
		data, there, err := mergeReviewReadable(w, path)
		if err != nil {
			return "", nil, mergeReviewCannot(owner, err.Error())
		}
		if there {
			return path, data, nil
		}
	}
	return "", nil, mergeReviewNotInstalled(distPath, w.Root, owner)
}

// mergeReviewLoadVerdict reads the rules a verdict is read by: Check 1's pattern and the gate's verdict set.
// owner is the owner of a refusal.
func mergeReviewLoadVerdict(w base.World, gate, owner string) (l mergeReviewLifts, r *mergeReviewRefusal) {
	g, ok := mergeReviewGateOf(gate)
	if !ok {
		return l, mergeReviewNoGate(gate, owner)
	}
	l.Gate = g
	var step []byte
	if l.GatePath, step, r = mergeReviewInstalled(w, mergeReviewGateFile, owner); r != nil {
		return l, r
	}
	if l.RolePath, l.Role, r = mergeReviewInstalled(w, mergeReviewRoleDir+g.RoleName, owner); r != nil {
		return l, r
	}
	if l.Pattern, r = mergeReviewPatternLift(step, l.GatePath, owner); r != nil {
		return l, r
	}
	return l, mergeReviewVerdictCheck(g, l.Role, owner)
}

// mergeReviewLoad reads every rule of a gate. The caller prints l.Legacy, when there is one, before any other
// line.
func mergeReviewLoad(w base.World, gate, owner string) (l mergeReviewLifts, r *mergeReviewRefusal) {
	if l, r = mergeReviewLoadVerdict(w, gate, owner); r != nil {
		return l, r
	}
	r = mergeReviewContainers(&l, owner)
	return l, r
}
