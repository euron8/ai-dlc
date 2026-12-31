package record

import "ai-dlc/internal/base"

// sprintClosingLoad reads the closing statuses a tree declares. No file is no declaration. A file that is there and
// is malformed, and a declared status whose defining file is not there or does not name it, is an error: the
// declaration is never read as if it were empty or shorter.
func sprintClosingLoad(w base.World, tree string) ([]sprintClosing, error) {
	got, err := sprintLook(w, tree+"/"+sprintClosingFile)
	if err != nil {
		return nil, err
	}
	switch got.Kind {
	case sprintAbsent:
		return nil, nil
	case sprintIsAFile:
	default:
		return nil, sprintBroken("%s is not a file that can be read", base.ShownName(got.Path))
	}
	list, err := sprintClosingOf(got.Data)
	if err != nil {
		return nil, sprintBroken("%s is malformed: %v", base.ShownName(got.Path), err)
	}
	for _, c := range list {
		by, err := sprintLook(w, tree+"/"+c.By)
		if err != nil {
			return nil, err
		}
		if by.Kind != sprintIsAFile {
			return nil, sprintBroken("%s: the file %s that it names for `%s` is not a file that can be read", base.ShownName(got.Path), base.ShownName(c.By), c.Status)
		}
		if !sprintClosingNamed(string(by.Data), c.Status) {
			return nil, sprintBroken("%s: the file %s that it names for `%s` is no text that holds that status", base.ShownName(got.Path), base.ShownName(c.By), c.Status)
		}
	}
	return list, nil
}
