package update

import (
	"errors"
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
)

// LatestVerb asks whether the project holds the newest release.
const LatestVerb = "latest"

const (
	latestURL     = "https://raw.githubusercontent.com/euron8/ai-dlc/main/VERSION"
	latestChanges = "https://github.com/euron8/ai-dlc/blob/main/CHANGELOG.md"
	latestSeconds = 30
	latestBytes   = 4096
)

func init() {
	base.Register(base.Verb{Name: LatestVerb, Usage: "[<root>]", Run: Latest})
}

// Latest compares the stamp of the project at root, or in the directory it is called from, with upstream's version. Values["outcome"] is "current" or "ahead" (exit 0),
// "behind" (1), or why it could not tell (2): "no-stamp", "bad-stamp", "no-curl", "no-answer".
func Latest(w base.World, args []string) base.Result {
	if len(args) > 1 {
		return base.Usage(w, LatestVerb)
	}
	root := w.Cwd // w.Root follows the program, which may stand in a checkout of ai-dlc and not in the project
	if len(args) == 1 {
		root = args[0]
	}
	p, err := ProjOpen(w, root)
	if err != nil {
		return base.Refuse(w, "%s: the project cannot be read: %v", LatestVerb, err)
	}
	values := map[string]string{}
	end := func(outcome string, exit int) base.Result {
		values["outcome"] = outcome
		return base.Result{Exit: exit, Values: values}
	}
	stop := func(outcome, format string, a ...any) base.Result {
		base.Refuse(w, LatestVerb+": "+format, a...)
		return end(outcome, 2)
	}
	s, present, err := StampRead(p)
	switch {
	case err != nil:
		return stop("bad-stamp", "%s cannot be read as a stamp: %v", StampRel, err)
	case !present:
		return stop("no-stamp", "%s has no %s: it was not installed by install.sh, or before there was a stamp. Run install.sh from an up-to-date checkout to write one", base.ShownName(p.Root()), StampRel)
	case !stampVersion(s.Version.Value):
		return stop("bad-stamp", "%s says the version is %q, which is not three numbers", StampRel, s.Version.Value)
	}
	values["installed"], values["commit"], values["skill"] = s.Version.Value, s.Commit.Value, s.SkillVersion.Value

	out := w.Run(base.Cmd{Dir: p.Root(), Argv: []string{"curl", "-fsSL", "--proto", "=https", "--proto-redir", "=https",
		"--max-time", strconv.Itoa(latestSeconds), "--max-filesize", strconv.Itoa(latestBytes), latestURL}, Timeout: 2 * latestSeconds * 1e9})
	switch {
	case errors.Is(out.Err, base.ErrTimeout):
		return stop("no-answer", "%s did not answer", latestURL)
	case out.Err != nil:
		return stop("no-curl", "curl is needed to ask for the newest version: %v", out.Err)
	case out.Exit != 0:
		return stop("no-answer", "%s could not be fetched%s", latestURL, distSaid(out))
	}
	upstream := base.TrimSpaceC(string(out.Stdout))
	if len(out.Stdout) > latestBytes || !stampVersion(upstream) {
		return stop("no-answer", "%s answered with something other than a version", latestURL)
	}
	values["upstream"] = upstream

	or := func(f StampField, what string) string {
		if f.Value == "" {
			return what
		}
		return f.Value
	}
	fmt.Fprintf(w.Stdout, "Local rulebook: %s (%s, installed %s)\n", s.Version.Value, s.Commit.Value, or(s.InstalledAt, "at a time the stamp does not say"))
	fmt.Fprintf(w.Stdout, "Local skill:    %s (ai-dlc-update)\n", or(s.SkillVersion, "not said by the stamp"))
	fmt.Fprintf(w.Stdout, "Upstream:       %s (main)\n\n", upstream)
	switch latestCompare(s.Version.Value, upstream) {
	case 0:
		fmt.Fprintln(w.Stdout, "Up to date.")
		return end("current", 0)
	case 1:
		fmt.Fprintf(w.Stdout, "Ahead of upstream's main: %s is newer than %s.\n", s.Version.Value, upstream)
		return end("ahead", 0)
	}
	fmt.Fprintf(w.Stdout, "Behind: %s is installed and %s is out.\n\nSee changes:\n  %s\n\nUpgrade:\n  run /ai-dlc-update in the project\n", s.Version.Value, upstream, latestChanges)
	return end("behind", 1)
}
