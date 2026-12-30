package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// HookregVerb holds a project's settings to registering the hook program on every event it answers, and to
// registering nothing else of ours.
const HookregVerb = "check hook-registration"

// hookregMerge is the command of the update program that writes the registrations; only the reader knows the
// release to take them from.
var hookregMerge = base.UpdateCommand("settings merge", "--theirs", "<ref>")

func init() {
	base.Register(base.Verb{Name: HookregVerb, Usage: "[--root <dir>]", Run: HookRegistration})
}

// HookRegistration is the verb. Exit 0 every event is registered and the entry file is there; 0 with SKIP empty
// where there is no settings file, or no hook of ours in either the settings or the hook directory; 1 a finding;
// 2 a settings file or the hook directory could not be read. Values, one name a line: unregistered and
// local_only (events; the second is no finding), dangling (the entry file), stale (what is left of older hooks, each quoted
// when it holds a line end or another control character), disabled (the settings files that turn every hook off).
func HookRegistration(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", HookregVerb, checksLine(format, a...))
	}
	root := w.Root
	for i := 0; i < len(args); i += 2 {
		if args[i] != "--root" || i+1 >= len(args) || args[i+1] == "" {
			return base.Usage(w, HookregVerb)
		}
		var err error
		if root, err = base.PhysicalPath(w.FS, w.Cwd, args[i+1]); err != nil {
			return refuse("--root %s does not resolve: %v", args[i+1], err)
		}
	}
	if st, err := w.FS.Stat(root); err != nil || !st.IsDir {
		return refuse("%s is not a directory", root)
	}
	empty := func(why string) base.Result {
		fmt.Fprintf(w.Stdout, "%s: EXAMINED NOTHING: %s; this is not a pass\n", HookregVerb, why)
		return base.Result{Status: "SKIP", Reason: "empty"}
	}

	var in hookregInput
	there := false
	for _, f := range []struct {
		name string
		to   *hookregSettings
	}{{"settings.json", &in.Main}, {"settings.local.json", &in.Local}} {
		at := root + "/.claude/" + f.name
		data, err := w.FS.ReadFile(at)
		if base.NothingThere(err) {
			if f.to == &in.Main {
				return empty("there is no .claude/settings.json, so AI/DLC is not installed here")
			}
			continue
		}
		if err == nil {
			*f.to, err = hookregRead(data)
		}
		if err != nil {
			return refuse("%s cannot be read, so what is registered is unknown: %v", at, err)
		}
		there = there || f.to == &in.Local
	}

	dir := root + "/.claude/hooks"
	names, err := w.FS.ReadDir(dir)
	if err != nil && !base.NothingThere(err) {
		return refuse("%s cannot be read: %v", dir, err)
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "ai-dlc-") || !strings.HasSuffix(name, "."+"sh") {
			continue
		}
		st, err := w.FS.Stat(dir + "/" + name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return refuse("%s cannot be read: %v", dir+"/"+name, err)
		}
		if err != nil || !st.IsRegular {
			continue
		}
		in.Files = append(in.Files, name)
		if name == base.FrameHookFile {
			in.Entry, in.Runs = true, st.Mode&0o100 != 0
		}
	}

	a := hookregDecide(in)
	if a.Empty {
		return empty("no hook of ours is registered in the settings and none is in .claude/hooks")
	}
	say := func(format string, a ...any) { fmt.Fprintf(w.Stdout, format+"\n", a...) }
	say("%s: %d events, %d not registered, %d registered in settings.local.json alone, %d hook files of ours, %d left from an older release",
		HookregVerb, len(base.FrameEvents), len(a.Unregistered), len(a.LocalOnly), len(in.Files), len(a.Stale))
	if len(a.LocalOnly) > 0 {
		say("NOTE: registered in settings.local.json alone, a file of this machine: nobody else's session runs the hook program on %s", strings.Join(a.LocalOnly, ", "))
	}
	stale := make([]string, len(a.Stale)) // one a line, so a name that holds a line end is quoted
	for i, s := range a.Stale {
		stale[i] = base.ShownName(s)
	}
	res := base.Result{Findings: a.Findings, Values: map[string]string{
		"unregistered": strings.Join(a.Unregistered, "\n"),
		"dangling":     strings.Join(a.Dangling, "\n"),
		"local_only":   strings.Join(a.LocalOnly, "\n"),
		"stale":        strings.Join(stale, "\n"),
		"disabled":     strings.Join(a.Disabled, "\n"),
	}}
	if len(a.Findings) == 0 {
		return res
	}
	res.Exit = 1
	if len(a.Unregistered)+len(a.Dangling) > 0 {
		say("Run `%s`, the update skill's settings merge: it writes our registrations and leaves everything else in the file alone. An entry file that is missing or not executable comes back with the next pull.", hookregMerge)
	}
	if len(a.Disabled) > 0 {
		say("Take disableAllHooks out of the settings.")
	}
	if len(a.Stale) > 0 {
		say("Remove what is left of older hooks: the files by deleting them, the registrations by the same settings merge, `%s`%s.",
			hookregMerge, map[bool]string{true: ", and those in settings.local.json by hand"}[there])
	}
	return res
}
