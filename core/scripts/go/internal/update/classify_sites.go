package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// ClassifySites compares every file that carries a filled value with theirs outside those values. A row with Failing
// set is one the pull does not pass; a file as it should be has a row too, so the rows name every file and site.
func ClassifySites(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifySite] {
	return classifySites(w, r, ClassifySited(), r.Theirs, nil)
}

// ClassifySiteFile compares one such file with ref's copy. A path that carries no site is a refusal.
func ClassifySiteFile(w base.World, r ClassifyRefs, core, ref string) ClassifyAnswer[ClassifySite] {
	return classifySites(w, r, []string{core}, ref, nil)
}

// ClassifySiteText is ClassifySiteFile with ours in place of the project's copy.
func ClassifySiteText(w base.World, r ClassifyRefs, core, ref string, ours []byte) ClassifyAnswer[ClassifySite] {
	return classifySites(w, r, []string{core}, ref, &ours)
}

func classifySites(w base.World, r ClassifyRefs, files []string, ref string, given *[]byte) (a ClassifyAnswer[ClassifySite]) {
	refuse := func(cause string, format string, args ...any) {
		a.State = ClassifyPartial
		a.Refusals = append(a.Refusals, ClassifyRefusal{classifySitesDetector, cause, fmt.Sprintf(format, args...), classifyNext(classifySitesDetector, r)})
	}
	sites, compared, read := 0, 0, 0
	for _, core := range files {
		var ids []string
		for _, s := range classifySiteTable {
			if s.file == core {
				ids = append(ids, s.id)
			}
		}
		if sites += len(ids); len(ids) == 0 {
			refuse("not-sited", "%s carries no value filled in at setup, so there is nothing to compare it by", base.ShownName(core))
			continue
		}
		installed, ok := base.MapToInstalled(core)
		if !ok {
			refuse("not-placed", "%s has no place in a project", core)
			continue
		}
		say := func(s ClassifySite) {
			if s.Site == "" && s.Line == 0 && s.Status != ClassifySiteDrift {
				s.Site = strings.Join(ids, ",") // a row about the whole file names every site in it
			}
			s.Core, s.Project = core, installed
			a.Rows = append(a.Rows, s)
		}
		theirs, present, err := r.Dist.Show(ref, core)
		if err != nil {
			refuse("release-unreadable", "%v", err)
			continue
		}
		if !present {
			say(ClassifySite{Status: ClassifySiteUnreadable, Failing: true, Detail: base.ShownName(ref) + " has no such file, and it carries values filled in at setup"})
			continue
		}
		var ours []byte
		if given != nil {
			ours = *given
		} else {
			o, err := classifyOursAt(r.Proj, installed)
			if err != nil {
				refuse("project-unreadable", "%v", err)
				continue
			}
			if o == (classifyOurs{}) {
				say(ClassifySite{Status: ClassifySiteAbsent, Detail: "the project has no such file: the pull has not placed it"})
				continue
			}
			if o.Blob == "" {
				what := "a link to nothing"
				if o.Dir {
					what = "a directory"
				}
				say(ClassifySite{Status: ClassifySiteUnreadable, Failing: true, Detail: "the project has " + what + " in its place"})
				continue
			}
			there := false
			if ours, there, err = r.Proj.Read(installed); err != nil || !there {
				refuse("project-unreadable", "%s could not be read: %v", installed, err)
				continue
			}
		}
		compared, read = compared+1, read+len(sectLines(theirs))
		places, lost := classifySitePlaces(core, theirs)
		for _, s := range lost {
			say(s)
		}
		if bytes.IndexByte(theirs, 0) >= 0 {
			continue
		}
		if bytes.Equal(theirs, ours) {
			if len(lost) == 0 {
				say(ClassifySite{Status: ClassifySiteOK, Detail: "the same bytes as the release's; no value is filled in"})
			}
			continue
		}
		if bytes.IndexByte(ours, 0) >= 0 {
			say(ClassifySite{Status: ClassifySiteUnreadable, Failing: true, Detail: "it holds a NUL, so its lines cannot be compared"})
			continue
		}
		blocks, err := ClassifyBlocks(w, theirs, ours)
		if err != nil {
			refuse("not-compared", "%s: %v", installed, err)
			continue
		}
		from, _, err := r.Dist.Show(r.Base, core)
		if err != nil {
			refuse("release-unreadable", "%v", err)
			continue
		}
		var drifts []ClassifySite
		if !classifySiteFilled(core, from, theirs, blocks) {
			drifts = classifySiteDrifts(places, classifySiteText(theirs), blocks)
		}
		for _, s := range drifts {
			say(s)
		}
		if len(lost)+len(drifts) == 0 {
			say(ClassifySite{Status: ClassifySiteOK, Detail: "differs only where setup fills values in"})
		}
	}
	a.Notes = append(a.Notes, fmt.Sprintf("%d declared site(s) across %d file(s), %d line(s) of the release compared", sites, compared, read))
	if compared == 0 {
		refuse("none-compared", "no file was compared, so nothing here is about the project")
	}
	if len(a.Refusals) == 0 {
		a.State = ClassifyRan
	}
	return a
}

// ClassifySiteSpans is one value for the text of core's sites at ref, to compare with another ref's. found is
// false when a site is not there; such a value equals nothing.
func ClassifySiteSpans(w base.World, r ClassifyRefs, core, ref string) (digest string, found bool, err error) {
	text, present, err := r.Dist.Show(ref, core)
	if err != nil {
		return "", false, err
	}
	if !slices.Contains(ClassifySited(), core) {
		return "", false, fmt.Errorf("%s carries no value filled in at setup", base.ShownName(core))
	}
	places, lost := classifySitePlaces(core, text)
	if !present || len(lost) > 0 {
		return "", false, nil
	}
	return classifySiteDigest(places, text), true, nil
}
