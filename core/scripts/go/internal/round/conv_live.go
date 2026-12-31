package round

import (
	"errors"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ConvLiveSeries answers which adversarial series is live in the sprint the project declares, among the pass
// files directly in that sprint's directory under planningDir. A sprint id that cannot be read answers
// unresolved, or damaged when a NUL byte is why: no other sprint's series is ever picked in its place.
func ConvLiveSeries(w base.World, planningDir string) ConvLive {
	sprint := ""
	tree, err := record.SprintTree(w, w.Root)
	n := -1
	if err == nil {
		n, err = record.SprintNextNulAsText(w, tree)
	}
	if err != nil {
		return convLiveUnread(err)
	}
	if n >= 0 {
		sprint = strconv.Itoa(n)
	}
	return convLiveRead(w, planningDir, sprint)
}

// convLiveUnread is the answer when something that decides it could not be read.
func convLiveUnread(err error) ConvLive {
	scope := ConvLiveScopeUnresolved
	var se *record.SprintError
	if errors.As(err, &se) && se.Outcome == record.SprintOutcomeNulAtSprint {
		scope = ConvLiveScopeDamaged
	}
	return ConvLive{Scope: scope, Unread: base.ShownName(err.Error())}
}

// convLiveRead reads the two directories for a sprint id already answered and decides.
func convLiveRead(w base.World, planningDir, sprint string) ConvLive {
	if !convLiveDigits(sprint) {
		return ConvLive{Scope: ConvLiveScopeUnresolved}
	}
	live := ConvLive{Sprint: sprint, Dir: planningDir + "/s" + sprint}
	hasDir, err := mergeAdvPlaceIsDir(w, live.Dir)
	if err != nil {
		return convLiveUnread(err)
	}
	var sprintDirs []string
	var files []ConvLiveFile
	if hasDir {
		names, err := w.FS.ReadDir(live.Dir)
		if err != nil {
			return convLiveUnread(err)
		}
		for _, n := range names {
			if _, ok := convLivePrefix(n); !ok {
				continue
			}
			fi, there, err := mergeStat(w, live.Dir+"/"+n)
			if err != nil {
				return convLiveUnread(err)
			}
			if there && !fi.IsDir {
				files = append(files, ConvLiveFile{Name: n, ModTime: fi.ModTime})
			}
		}
	} else {
		names, err := w.FS.ReadDir(planningDir)
		if err != nil && !mergePathGone(err) {
			return convLiveUnread(err)
		}
		for _, n := range names {
			if !convLiveSprintDir(n) {
				continue
			}
			is, err := mergeAdvPlaceIsDir(w, planningDir+"/"+n)
			if err != nil {
				return convLiveUnread(err)
			}
			if is {
				sprintDirs = append(sprintDirs, n)
			}
		}
	}
	scope, prefix := ConvLivePick(sprint, hasDir, sprintDirs, files)
	live.Scope = scope
	if scope == ConvLiveScopeSeries {
		live.Series = live.Dir + "/" + prefix
	}
	return live
}
