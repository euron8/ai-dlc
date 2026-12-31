package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The projects whose install history is cut short: each is a project with its commits, and in its directory "shallow" a clone that holds the newest
// one alone.
var (
	// The later install is the newer release. The place "bare" is a clone with no work tree.
	convShallowNewer = convShallowMade([][3]string{
		{convKDay1, convKVersionFile, "version: 0.960.0\n"},
		{convKDay3, convKVersionFile, "version: 0.970.0\n"},
	}, func(m *basetest.Making) error {
		_, err := mergeMadeGit(m.World, "", "clone", "-q", "--bare", m.World.Root, m.Place("bare"))
		return err
	})
	// The later install is the older release, so the clone hides the newer one. The rulebook, there from the first commit on, holds the sentences that date a round.
	convShallowOlder = convShallowMade([][3]string{
		{convKDay1, convEraRulebook, "rule: " + ConvEraToken + " caps.\nThe " + joinSeatRowToken + ".\n"},
		{convKDay1, convKVersionFile, "version: 0.700.0\n"},
		{convKDay3, convKVersionFile, "version: 0.600.0\n"},
	}, nil)
)

func convShallowMade(commits [][3]string, more func(m *basetest.Making) error) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		root := m.World.Root
		for _, c := range commits {
			if err := convMadeCommit(m.World, root, c[0], c[1], c[2]); err != nil {
				return err
			}
		}
		if _, err := mergeMadeGit(m.World, "", "clone", "-q", "--depth", "1", "file://"+root, root+"/shallow"); err != nil {
			return err
		}
		if more != nil {
			return more(m)
		}
		return nil
	}, basetest.Installed())
}

// convMadeCommit commits one file of the repository at root, at a time.
func convMadeCommit(w base.World, root, at, rel, text string) error {
	if err := mergeMadePut(root+"/"+rel, text); err != nil {
		return err
	}
	if _, err := mergeMadeGit(w, root, "add", "-f", rel); err != nil {
		return err
	}
	_, err := mergeMadeGitAt(w, root, at, "commit", "-q", "-m", "x")
	return err
}

// convKTestShallow gives a scene in the project of a shallow state and one in its clone.
func convKTestShallow(t *testing.T, made *basetest.Prepared) (whole, clone *convKScene, places basetest.Places) {
	t.Helper()
	w, _, places := made.Copy(t)
	in := w
	in.Root, in.Cwd = w.Root+"/shallow", w.Root+"/shallow"
	return &convKScene{t, w}, &convKScene{t, in}, places
}

// convJoinedProjects holds, below its project, five projects by what each installed: "bound" the release in March, "early" an older one alone, "late" the
// older one and the release in June, "none" and "spare" nothing.
var convJoinedProjects = basetest.Prepare(func(m *basetest.Making) error {
	const old, now = "version: 0.600.0\n", "version: 0.960.0\n"
	for name, installs := range map[string][][2]string{
		"bound": {{convKDay3, now}}, "early": {{convKDay1, old}}, "late": {{convKDay1, old}, {"2026-06-01T00:00:00Z", now}}, "none": nil, "spare": nil,
	} {
		root := m.World.Root + "/" + name
		if err := mergeMadePut(root+"/x", "x\n"); err != nil {
			return err
		}
		if _, err := mergeMadeGit(m.World, root, "init", "-q"); err != nil {
			return err
		}
		for _, v := range installs {
			if err := convMadeCommit(m.World, root, v[0], convKVersionFile, v[1]); err != nil {
				return err
			}
		}
	}
	return nil
}, basetest.Installed())

// convRuledMade is a project whose rulebook, holding the sentence that dates a round, was committed at 2026-05-01T00:30:00Z.
var convRuledMade = basetest.Prepare(func(m *basetest.Making) error {
	return convMadeCommit(m.World, m.World.Root, "2026-05-01T00:30:00Z", convEraRulebook, "rule: "+ConvEraToken+" caps.\n")
})

// convSceneRuled is convSceneNew in a copy of convRuledMade.
func convSceneRuled(t *testing.T) *convScene {
	t.Helper()
	w, c, _ := convRuledMade.Copy(t)
	return convSceneOver(t, w, c)
}

// convSceneRuledToChange is convSceneRuled for a test that then changes the repository with git.
func convSceneRuledToChange(t *testing.T, why basetest.WhyChange) *convScene {
	t.Helper()
	w, c, _ := convRuledMade.CopyToChange(t, why)
	return convSceneOver(t, w, c)
}

// convPreparedCommit writes one file of the project and commits it at a time, under the names and the settings convTestGit commits with.
func convPreparedCommit(w base.World, at, rel, text, message string) error {
	path := w.Root + "/" + rel
	if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
		return err
	}
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "-f", rel}, {"-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", message}} {
		out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"GIT_COMMITTER_DATE=" + at, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z"},
			Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
}
