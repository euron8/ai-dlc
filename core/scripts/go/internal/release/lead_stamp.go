package release

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// LeadStampVerb is the stamp's name.
const LeadStampVerb = "release stamp"

// leadStampAsk is what a stamp is made of.
type leadStampAsk struct {
	Version, Branch string
	Subject         string   // "" takes the first member's
	Candidates      []string // whole lines of the message
	Members         []string
	Again           string // the release this one stamps again, "" for a new one
}

// leadStampWords reads the stamp's arguments. subjectFile is a path, read by the caller.
func leadStampWords(args []string) (ask leadStampAsk, subjectFile string, err error) {
	given := map[string]bool{}
	ids := map[string]bool{}
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i += 2 {
		o := args[i]
		switch o {
		case "--version", "--branch", "--subject-file", "--consumer-candidate", "--not-discharged":
		default:
			return ask, "", fmt.Errorf("unknown argument %s", o)
		}
		if i+1 >= len(args) || args[i+1] == "" || args[i+1][0] == '-' {
			return ask, "", fmt.Errorf("%s needs a value", o)
		}
		v := args[i+1]
		if o == "--consumer-candidate" || o == "--not-discharged" {
			if !record.ClaimCandidateID(v) {
				return ask, "", fmt.Errorf("%s '%s' is no candidate id: PC-S<n> or PC-S<n>-<SLUG>", o, v)
			}
			if ids[v] {
				return ask, "", fmt.Errorf("%s is given twice", v)
			}
			ids[v] = true
			line := record.ClaimNotDischargedLine(v)
			if o == "--consumer-candidate" {
				line = "Consumer candidate: " + v
			}
			ask.Candidates = append(ask.Candidates, line)
			continue
		}
		if given[o] {
			return ask, "", fmt.Errorf("%s is given twice", o)
		}
		given[o] = true
		switch o {
		case "--version":
			ask.Version = v
		case "--branch":
			ask.Branch = v
		default:
			subjectFile = v
		}
	}
	ask.Members = args[i:]
	if ask.Branch == "" || len(ask.Members) == 0 {
		return ask, "", fmt.Errorf("a stamp needs --branch and at least one member")
	}
	if ask.Version != "" && !leadVersionRe.MatchString(ask.Version) {
		return ask, "", fmt.Errorf("'%s' is not a version", ask.Version)
	}
	return ask, subjectFile, nil
}

// LeadStamp makes one commit on origin's main of the members named, in a worktree of its own, reads it back,
// and records it as the stamp of a release. Nothing outside the release home, and no branch, is changed.
//
// Exit 0: stamped (Values "stamp", "tree", "base", "worktree"). Exit 1, Values "outcome": S1 a member that
// cannot be taken; S2 a member that does not apply; S3 a path that is not its member's; S4 a changelog
// section that is not the text it must be; S5 a version not above the base's, or a stamp without its version;
// S6 release text and version do not go together; S7, S8 the backlog is not the base plus the members' own
// changes, or (S7) a receipt fails, or the release is not one commit on its base; S9 two members change one
// entry; S10 a file that cannot be cut into its parts; S11 the release's claim is refused; S12 the name holds a
// stamp; S13 a candidate id the message does not name; W1 another step is stamping that name, or stays at the
// window's record for two minutes when this one would be recorded. Exit 2: it could not run. A stamp that is refused or stopped records
// nothing; the next one of that name clears what it left.
func LeadStamp(w base.World, args []string) base.Result {
	return leadStep(w, LeadStampVerb, func(d *leadDesk) (map[string]string, error) {
		ask, file, err := leadStampWords(args)
		if err != nil {
			return nil, err
		}
		if err := d.branchName(ask.Branch); err != nil {
			return nil, err
		}
		if file != "" {
			f, err := d.read(file)
			if err != nil {
				return nil, err
			}
			ask.Subject, _, _ = strings.Cut(string(f.Data), "\n")
			if !f.Has || ask.Subject == "" {
				return nil, fmt.Errorf("the subject file %s is not there or its first line is empty", file)
			}
		}
		r, err := d.stamp(ask)
		if err != nil {
			return nil, err
		}
		return map[string]string{"stamp": r.Stamp, "tree": r.Object, "base": r.Base, "worktree": r.Tree.Dir}, nil
	})
}

// branchName refuses a name git does not take for a branch, or that cannot name a release's directory.
func (d *leadDesk) branchName(b string) error {
	if why := leadBranchWrong(b); why != "" {
		return fmt.Errorf("%s", why)
	}
	out := d.Main.git("check-ref-format", "refs/heads/"+b)
	if out.Err != nil {
		return fmt.Errorf("git cannot be asked about the name %s: %v", b, out.Err)
	}
	if out.Exit != 0 {
		return fmt.Errorf("'%s' is not a branch name", b)
	}
	return nil
}

// leadMember is one member of a stamp.
type leadMember struct {
	SHA, Short, Parent, Subject, Body string
	Version, Was                      leadFile                  // the version file in the member and in its parent
	Its                               map[string]leadSideChange // the paths it changes
	Held                              map[string]bool           // the paths its parent holds
}

// leadNamed is the member that is that commit, -1 when none is.
func leadNamed(members []leadMember, sha string) int {
	for i, m := range members {
		if m.SHA == sha {
			return i
		}
	}
	return -1
}

// leadBeside is the first of the members whose parent is that commit, -1 when there is none. What was read of a
// parent is handed on from there: it is a commit, so its files are what they were.
func leadBeside(members []leadMember, parent string) int {
	for i, m := range members {
		if m.Parent == parent {
			return i
		}
	}
	return -1
}

// stamp makes the release. Two stamps of one name would build in one directory, so the second is refused at once.
func (d *leadDesk) stamp(ask leadStampAsk) (*leadRelease, error) {
	unlock, err := d.W.Lock(base.LockSpec{Dir: d.Home + "/.stamp-" + ask.Branch + ".lock"})
	if err != nil {
		return nil, leadRefuse("W1", "another step is stamping "+ask.Branch, err.Error(), "wait for it, then see "+LeadStatusVerb)
	}
	defer unlock()
	all, err := d.held()
	if err != nil {
		return nil, err
	}
	if h, err := d.taken(all, ask.Branch, ""); err != nil {
		return nil, err
	} else if h != nil {
		return nil, leadRefuse("S12", ask.Branch+" already holds a stamp", "stamp "+h.Stamp+" in "+d.Home+"/"+h.Name, LeadVoidVerb+" --release "+h.Name)
	}
	r := &leadRelease{Dir: d.Home + "/" + ask.Branch, Branch: ask.Branch, Version: ask.Version}
	r.Tree = leadRepo{d.W, r.Dir + "/tree"}
	origin, err := d.remote(ask.Branch)
	if err != nil {
		return nil, err
	}
	if err := d.fetchMain(origin.Main); err != nil {
		return nil, err
	}
	r.Base = origin.Main
	var version leadFile
	d.ahead(r.Base)
	if version.Data, version.Has, err = d.Main.at(r.Base, leadVersionPath); err != nil {
		return nil, err
	}
	if ask.Version != "" {
		if err := d.versionAbove(r.Base, version, ask); err != nil {
			return nil, err
		}
	}
	members, err := d.members(r.Base, version, ask.Members)
	if err != nil {
		return nil, err
	}
	if err := d.W.FS.Mkdir(r.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("%s cannot be made: %v", r.Dir, err)
	}
	if err := d.dropUnfinished(r.Dir); err != nil {
		return nil, err
	}
	list, lines := "", ""
	for _, m := range members {
		list += m.SHA + "\n"
	}
	for _, c := range ask.Candidates {
		lines += c + "\n"
	}
	if err := d.write(r.Dir+"/members", list); err != nil {
		return nil, err
	}
	if err := d.write(r.Dir+"/candidates", lines); err != nil {
		return nil, err
	}
	err = d.build(r, ask, version, members)
	if err == nil {
		err = d.record(r)
	}
	if err != nil {
		// What a refused stamp built is of no use to anyone; what could not be cleared the next one clears.
		if cerr := d.dropUnfinished(r.Dir); cerr != nil {
			fmt.Fprintf(d.W.Stderr, "%s: %s\n", d.Verb, base.ShownName(cerr.Error()))
		}
		return nil, err
	}
	named := r.Version
	if named == "" {
		named = "none"
	}
	d.say("stamped %s: %s", r.Branch, r.Stamp)
	d.say("  tree %s parent %s version %s", r.Object, r.Base, named)
	d.say("  worktree %s", r.Tree.Dir)
	return r, nil
}

// record writes a built stamp's state, the stamp last: a directory without one holds no release. It is done under the lock
// a restack holds while it renames a release, and the name is looked for again there.
func (d *leadDesk) record(r *leadRelease) error {
	return d.underWindowLockWithin(leadRecordWait, func() error {
		all, err := d.held()
		if err != nil {
			return err
		}
		if h, err := d.taken(all, r.Branch, ""); err != nil {
			return err
		} else if h != nil {
			return leadRefuse("S12", "another step gave a release the name "+r.Branch+" meanwhile", "stamp "+h.Stamp+" in "+d.Home+"/"+h.Name, "choose another name")
		}
		for _, f := range []struct{ name, text string }{{"branch", r.Branch}, {"base", r.Base}, {"version", r.Version}} {
			if err := d.write(r.Dir+"/"+f.name, f.text+"\n"); err != nil {
				return err
			}
		}
		// The precheck names, "on" and "accept-absent" are files that earlier releases of this program, or its shell
		// forerunner, left in a directory of this name; nothing writes them now.
		if err := d.remove(r.Dir, "on", "accept-absent", "precheck.log", "precheck.rc", "precheck.start", "precheck.end", leadPushLog, leadPushRC); err != nil {
			return err
		}
		return d.write(r.Dir+"/"+leadStampFile, r.Stamp+"\n")
	})
}

// versionAbove refuses a version that is not above the base's, which held is the file of.
func (d *leadDesk) versionAbove(from string, held leadFile, ask leadStampAsk) error {
	now, _, _ := strings.Cut(string(held.Data), "\n")
	if !held.Has || !leadVersionRe.MatchString(now) {
		return fmt.Errorf("the version file of the base %s reads %q, which is no version", from, backlogFirst(now, 40))
	}
	if !backlogVersionAbove(ask.Version, now) {
		fix := "stamp with the next version"
		if ask.Again != "" {
			fix = LeadRestackVerb + " --release " + ask.Again + " --branch " + ask.Branch + " --version <the next version>"
		}
		return leadRefuse("S5", "version "+ask.Version+" is not above the base's", leadVersionPath+" of the base "+leadShort(from)+" reads "+now, fix)
	}
	return nil
}

// members reads the members and refuses one that is no single change on the base, on one of its ancestors
// or on a member given before it. version is the base's version file.
func (d *leadDesk) members(from string, version leadFile, names []string) ([]leadMember, error) {
	var out []leadMember
	seen := map[string]bool{}
	for _, name := range names {
		sha, ok, err := d.Main.commit(name)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, leadRefuse("S1", "member "+name+" does not name a commit here", "the base is "+from, "fetch it, or ask its owner for the sha")
		}
		ps, message, err := d.said(sha)
		if err != nil {
			return nil, err
		}
		if len(ps) != 1 {
			return nil, leadRefuse("S1", "member "+name+" does not have exactly one parent", "parents: "+strings.Join(ps, " "), "its owner sends one commit")
		}
		if seen[sha] {
			return nil, leadRefuse("S1", "member "+name+" is given twice", "it is "+sha, "")
		}
		p := ps[0]
		beside := leadBeside(out, p)
		if p != from && !seen[p] && beside < 0 {
			mb, err := d.Main.mergeBase(p, from)
			if err != nil {
				return nil, err
			}
			if mb != p {
				return nil, leadRefuse("S1", "the parent of member "+name+" is not the base, an ancestor of the base, or an earlier member", "parent "+p+", base "+from,
					"git rebase --onto "+from+" "+p+"   (run by the owner of "+name+"; when "+p+" is itself a member, give it first)")
			}
		}
		m := leadMember{SHA: sha, Short: leadShort(sha), Parent: p}
		d.ahead(sha)
		if m.Version.Data, m.Version.Has, err = d.Main.at(sha, leadVersionPath); err != nil {
			return nil, err
		}
		switch {
		case p == from:
			m.Was = version
		case beside >= 0:
			m.Was = out[beside].Was
		case seen[p]:
			m.Was = out[leadNamed(out, p)].Version
		default:
			d.ahead(p)
			if m.Was.Data, m.Was.Has, err = d.Main.at(p, leadVersionPath); err != nil {
				return nil, err
			}
		}
		if !leadSame(m.Version, m.Was) {
			return nil, leadRefuse("S1", "member "+name+" changes "+leadVersionPath, "it reads "+strconv.Quote(backlogFirst(string(m.Was.Data), 40))+" in its parent and "+strconv.Quote(backlogFirst(string(m.Version.Data), 40))+" in the member",
				"its owner takes "+leadVersionPath+" out of the commit")
		}
		if m.Subject, m.Body, err = leadCommitWords(message, sha); err != nil {
			return nil, err
		}
		seen[sha] = true
		out = append(out, m)
	}
	return out, nil
}

// said is a commit's parents, first parent first, and its message as git prints it, both from one answer. The message
// is not judged: leadCommitWords does that where it is wanted.
func (d *leadDesk) said(sha string) (parents []string, message []byte, err error) {
	b, err := d.Main.want("-c", "log.showSignature=false", "log", "-1", "--no-color", "--no-notes", "--encoding=UTF-8", "--no-patch", "--format=%P%x00%s%x00%b", sha)
	if err != nil {
		return nil, nil, err
	}
	return leadSaidCut(b, sha)
}

// words is a commit's subject and the rest of its message.
func (d *leadDesk) words(sha string) (subject, body string, err error) {
	_, message, err := d.said(sha)
	if err != nil {
		return "", "", err
	}
	return leadCommitWords(message, sha)
}

// ahead asks for the version file and the ledgers of a commit in one listing, before the first of them is read. Its
// error is dropped: a failure is not kept, so the reads that follow ask again and answer it where they always did.
func (d *leadDesk) ahead(rev string) {
	_, _ = d.Main.all(rev, leadVersionPath, leadChangelogPath, leadBacklogPath, leadArchivePath)
}

// ledgers reads the three files a release rebuilds, as a commit holds them.
func (d *leadDesk) ledgers(rev string) (l leadLedgers, err error) {
	all, err := d.Main.all(rev, leadChangelogPath, leadBacklogPath, leadArchivePath)
	if err != nil {
		return l, err
	}
	for i, to := range []*leadFile{&l.Changelog, &l.Backlog, &l.Archive} {
		*to = leadFile{all[i].data, all[i].there}
	}
	return l, nil
}

// build makes the release's commit in its worktree and judges it; the release's Stamp and Object are set
// only when every check passed. version is the base's version file.
func (d *leadDesk) build(r *leadRelease, ask leadStampAsk, version leadFile, members []leadMember) error {
	if _, err := d.Main.want("worktree", "add", "-q", "--detach", r.Tree.Dir, r.Base); err != nil {
		return fmt.Errorf("the release's worktree cannot be made: %v", err)
	}
	from, err := d.ledgers(r.Base)
	if err != nil {
		return err
	}
	texts := make([]leadMemberText, len(members))
	for i, m := range members {
		texts[i] = leadMemberText{SHA: m.SHA, Short: m.Short, Parent: m.Parent}
		if texts[i].Its, err = d.ledgers(m.SHA); err != nil {
			return err
		}
		beside, on := leadBeside(members[:i], m.Parent), leadNamed(members[:i], m.Parent)
		switch {
		case m.Parent == r.Base:
			texts[i].Was = from
		case beside >= 0:
			texts[i].Was = texts[beside].Was
		case on >= 0:
			texts[i].Was = texts[on].Its
		default:
			if texts[i].Was, err = d.ledgers(m.Parent); err != nil {
				return err
			}
		}
	}
	r.Ways = map[string]string{}
	var changed []string
	for i := range members {
		m := &members[i]
		if m.Its, err = d.Main.raw(m.Parent, m.SHA); err != nil {
			return err
		}
		for p := range m.Its {
			if !leadIsLedger(p) {
				changed = append(changed, p)
			}
		}
	}
	keeps := map[string]bool{leadChangelogPath: from.Changelog.Has, leadBacklogPath: from.Backlog.Has, leadArchivePath: from.Archive.Has, leadVersionPath: version.Has}
	for i := range members {
		m := &members[i]
		if beside := leadBeside(members[:i], m.Parent); beside >= 0 {
			m.Held = members[beside].Held
		} else {
			names, err := d.Main.names("ls-tree", "-r", "-z", "--name-only", m.Parent)
			if err != nil {
				return err
			}
			m.Held = map[string]bool{}
			for _, n := range names {
				m.Held[n] = true
			}
		}
		if err := d.pick(r, *m, len(members), changed, keeps); err != nil {
			return err
		}
	}
	built, err := leadBuild(from, texts, r.Version, d.W.Now().Format("2006-01-02"), d.merger(r), d.note)
	if err != nil {
		return err
	}
	if err := d.lay(r, built); err != nil {
		return err
	}
	if r.Version != "" {
		if err := d.rotate(r); err != nil {
			return err
		}
	}
	diff, err := r.Tree.want("diff", "--cached", "-U0", "--text", "--no-textconv", "--no-color", "--no-ext-diff", "--no-renames", r.Base, "--", leadChangelogPath)
	if err != nil {
		return err
	}
	// Counted in the index and used after the commit: the message is made from this count, so the claim is judged by it too.
	// A commit hook that stages another heading would end it, and is not guarded against: this repository has none.
	added := claimSectionsAdded("REL x\n" + string(diff))["x"]
	said := make([]leadMemberMessage, len(members))
	for i, m := range members {
		said[i] = leadMemberMessage{m.SHA, m.Subject, m.Body}
	}
	subject, body, err := leadMessage(r.Version, ask.Subject, said, ask.Candidates, added)
	if err != nil {
		return err
	}
	message := subject + "\n\n" + body
	if strings.Contains(message, "\x00") || !utf8.ValidString(message) {
		return fmt.Errorf("the release's message holds a NUL byte or is not UTF-8")
	}
	for _, f := range []struct{ name, text string }{{"subject", subject + "\n"}, {"body", body}, {"message", message}} {
		if err := d.write(r.Dir+"/"+f.name, f.text); err != nil {
			return err
		}
	}
	d.note(fmt.Sprintf("message: %d lines, %d naming %s", strings.Count(message, "\n"), leadNaming(message), backlogPlaceholder))
	paths, err := r.Tree.names("diff", "--cached", "--name-only", "-z", "--no-renames", r.Base)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return leadRefuse("S3", "the release changes no path", "0 paths differ from the base "+r.Base, "")
	}
	if _, err := r.Tree.want("commit", "-q", "--cleanup=verbatim", "-F", r.Dir+"/message"); err != nil {
		return fmt.Errorf("the commit cannot be made: %v", err)
	}
	stamp, ok, err := r.Tree.commit("HEAD")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the commit made in %s cannot be read", r.Tree.Dir)
	}
	raw, err := r.Tree.want("cat-file", "commit", stamp)
	if err != nil {
		return err
	}
	if _, held, ok := strings.Cut(string(raw), "\n\n"); !ok || held != message {
		return fmt.Errorf("the commit does not carry the text of %s/message", r.Dir)
	}
	// The receipts of the entries that close ran in this worktree since it was made at the base, and may have moved it.
	ps, err := d.Main.parents(stamp)
	if err != nil {
		return err
	}
	if len(ps) != 1 || ps[0] != r.Base {
		return leadRefuse("S7", "the release is not one commit on its base: something that ran while it was built moved HEAD of its worktree", "parents "+strings.Join(ps, " ")+", base "+r.Base,
			"a `verify:` line of an entry this release closes makes a commit or moves HEAD; its owner makes it leave the tree as it is")
	}
	if err := d.judge(r, members, texts, from, stamp, message, added); err != nil {
		return err
	}
	if why, err := r.Tree.unclean(); err != nil {
		return err
	} else if why != "" {
		return fmt.Errorf("%s", why)
	}
	if r.Object, err = r.Tree.line("rev-parse", "--verify", stamp+"^{tree}"); err != nil {
		return err
	}
	r.Stamp = stamp
	return nil
}

// leadNaming counts the lines of a text that hold the version placeholder.
func leadNaming(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, backlogPlaceholder) {
			n++
		}
	}
	return n
}

// pick puts one member's change on the worktree, and the files a release builds itself back to the base's.
//
// The merge attribute of each path this pick can merge is read first: git merges by the attributes that are there
// before the pick, and this member or a later one may take them away. Those are the paths the member changes and,
// because the pick follows renames, the ones of changed (every member's paths) that its parent does not hold: such a
// path can be the name another member gave a file this one edits. Following renames is what makes a file that one
// member renames and another renames or removes a conflict. The pick does not renormalize, which would go by the
// attributes the member brings. keeps says of each file a release builds itself whether the base has it.
func (d *leadDesk) pick(r *leadRelease, m leadMember, all int, changed []string, keeps map[string]bool) error {
	var paths []string
	for _, p := range changed {
		if _, own := m.Its[p]; own || !m.Held[p] {
			paths = append(paths, p)
		}
	}
	if err := r.ways(paths); err != nil {
		return err
	}
	out := r.Tree.git("-c", "rerere.enabled=false", "-c", "merge.default=text", "-c", "merge.renames=true", "-c", "merge.directoryRenames=conflict",
		"-c", "merge.renameLimit=7000", "-c", "merge.renormalize=false", "cherry-pick", "-n", m.SHA)
	if out.Err != nil {
		return fmt.Errorf("git cherry-pick of %s: %v", m.Short, out.Err)
	}
	stages, err := r.Tree.names("ls-files", "-u", "-z")
	if err != nil {
		return err
	}
	var left []string
	seen := map[string]bool{}
	for _, s := range stages {
		_, path, ok := strings.Cut(s, "\t")
		if !ok {
			return fmt.Errorf("the index of %s holds a record that cannot be read: %q", r.Tree.Dir, s)
		}
		if !leadIsLedger(path) && !seen[path] {
			seen[path] = true
			left = append(left, path)
		}
	}
	if len(left) > 0 {
		return leadRefuse("S2", fmt.Sprintf("member %s does not apply: %s is left unmerged (all such files are listed above)", m.Short, left[0]),
			fmt.Sprintf("%d member(s), base %s", all, leadShort(r.Base)), "the owner of "+m.Short+" rebases it on the member or the base it meets", left...)
	}
	if out.Exit != 0 && len(stages) == 0 {
		return leadRefuse("S2", "member "+m.Short+" could not be picked; git's own words are above", fmt.Sprintf("exit %d, no unmerged file", out.Exit), "",
			strings.Split(strings.TrimSuffix(string(out.Stderr), "\n"), "\n")...)
	}
	var kept, gone []string
	for _, p := range []string{leadChangelogPath, leadBacklogPath, leadArchivePath, leadVersionPath} {
		if keeps[p] {
			kept = append(kept, p)
		} else {
			gone = append(gone, p)
		}
	}
	// Neither command is started with no path: a checkout of the base with none would move HEAD to it.
	if len(kept) > 0 {
		if _, err := r.Tree.want(append([]string{"checkout", "-q", r.Base, "--"}, kept...)...); err != nil {
			return err
		}
	}
	if len(gone) > 0 {
		if _, err := r.Tree.want(append([]string{"rm", "-q", "--cached", "--ignore-unmatch", "--"}, gone...)...); err != nil {
			return err
		}
		if err := d.remove(r.Tree.Dir, gone...); err != nil {
			return err
		}
	}
	return nil
}

// ways notes in Ways the paths whose merge attribute, as the worktree has it now, names another way of merging than
// the plain one. Such a way can join two sides that conflict.
func (r *leadRelease) ways(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	b, err := r.Tree.wantIn([]byte(strings.Join(paths, "\x00")+"\x00"), "check-attr", "-z", "--stdin", "merge")
	if err != nil {
		return err
	}
	said := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	if len(said) != 3*len(paths) {
		return fmt.Errorf("git check-attr did not say how each of %d path(s) is merged", len(paths))
	}
	for i, p := range paths {
		f := said[3*i : 3*i+3]
		if f[0] != p || f[1] != "merge" {
			return fmt.Errorf("git check-attr did not say how %s is merged", p)
		}
		if f[2] != "unspecified" && f[2] != "set" {
			r.Ways[p] = f[2]
		}
	}
	return nil
}

// merger is git's three-way merge of three texts, through files beside the worktree that are gone when it
// answered.
func (d *leadDesk) merger(r *leadRelease) leadMerge {
	names := []string{"merge.ours", "merge.base", "merge.theirs"}
	return func(ours, from, theirs string) (string, bool, error) {
		args := []string{"merge-file", "-p"}
		for i, text := range []string{ours, from, theirs} {
			if err := d.write(r.Dir+"/"+names[i], text); err != nil {
				return "", false, err
			}
			args = append(args, r.Dir+"/"+names[i])
		}
		out := r.Tree.git(args...)
		if err := d.remove(r.Dir, names...); err != nil {
			return "", false, err
		}
		if out.Err != nil || out.Exit > 127 {
			return "", false, fmt.Errorf("git merge-file: %s", leadWhy(out))
		}
		return string(out.Stdout), out.Exit == 0, nil
	}
}

// lay writes the files the release builds itself into its worktree and its index.
func (d *leadDesk) lay(r *leadRelease, l leadLedgers) error {
	if err := d.W.FS.Mkdir(r.Tree.Dir+"/"+backlogDocs, 0o755); err != nil {
		return fmt.Errorf("%s cannot be made: %v", r.Tree.Dir+"/"+backlogDocs, err)
	}
	version := leadFile{[]byte(r.Version + "\n"), r.Version != ""}
	for _, f := range []struct {
		path string
		file leadFile
	}{{leadChangelogPath, l.Changelog}, {leadBacklogPath, l.Backlog}, {leadArchivePath, l.Archive}, {leadVersionPath, version}} {
		if !f.file.Has {
			continue
		}
		if err := d.write(r.Tree.Dir+"/"+f.path, string(f.file.Data)); err != nil {
			return err
		}
		if _, err := r.Tree.want("add", "--", f.path); err != nil {
			return err
		}
	}
	return nil
}

// rotate moves the entries the release closes to the archive: a report first, and the move when the live
// backlog holds a landed line.
func (d *leadDesk) rotate(r *leadRelease) error {
	live, err := d.read(r.Tree.Dir + "/" + leadBacklogPath)
	if err != nil || !live.Has {
		return err
	}
	run := func(word, keep string) error {
		var said bytes.Buffer
		w := d.W
		w.Root, w.Cwd, w.Stdout, w.Stderr = r.Tree.Dir, r.Tree.Dir, &said, &said
		res := BacklogRotate(w, []string{word})
		if err := d.write(r.Dir+"/"+keep, said.String()); err != nil {
			return err
		}
		lines := strings.Split(strings.TrimSuffix(said.String(), "\n"), "\n")
		switch res.Exit {
		case 0:
			return nil
		case 1:
			return leadRefuse("S7", VerbBacklogRotate+" refused; its output is above", "output kept in "+r.Dir+"/"+keep, "the owner of the entry it names repairs it", lines...)
		}
		return fmt.Errorf("%s %s could not run: %s", VerbBacklogRotate, word, strings.Join(lines, "; "))
	}
	if err := run("report", "rotate.report"); err != nil {
		return err
	}
	landed := 0
	for _, l := range record.LedgerSplit(live.Data) {
		if backlogLandedRe.MatchString(l) {
			landed++
		}
	}
	d.note(fmt.Sprintf("rotate: %d landed line(s) in %s; report: %s/rotate.report", landed, leadBacklogPath, r.Dir))
	if landed == 0 {
		return nil
	}
	if err := run("apply", "rotate.apply"); err != nil {
		return err
	}
	for _, p := range []string{leadBacklogPath, leadArchivePath} {
		if has, err := d.there(r.Tree.Dir + "/" + p); err != nil {
			return err
		} else if has {
			if _, err := r.Tree.want("add", "--", p); err != nil {
				return err
			}
		}
	}
	return nil
}

// raw is the paths that differ between two commits.
func (r leadRepo) raw(a, b string) (map[string]leadSideChange, error) {
	out, err := r.want("diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--no-ext-diff", a, b)
	if err != nil {
		return nil, err
	}
	return leadRaw(out)
}

// judge reads the commit back from git and refuses a release that is not its base plus its members.
func (d *leadDesk) judge(r *leadRelease, members []leadMember, texts []leadMemberText, from leadLedgers, stamp, message string, added int) error {
	if err := d.judgeCode(r, members, stamp); err != nil {
		return err
	}
	is, err := d.ledgers(stamp)
	if err != nil {
		return err
	}
	if err := d.judgeLedgers(r, texts, from, is); err != nil {
		return err
	}
	diff, err := d.Main.want("diff", "-U0", "--text", "--no-textconv", "--no-color", "--no-ext-diff", "--no-renames", r.Base, stamp, "--", leadChangelogPath, leadBacklogPath, leadArchivePath)
	if err != nil {
		return err
	}
	missing, all := leadUnnamed(string(diff), message)
	if len(missing) > 0 {
		var detail []string
		for _, id := range missing {
			detail = append(detail, id+":", "    --consumer-candidate "+id+"    when this release discharges it", "    --not-discharged "+id+"    when it only names it")
		}
		return leadRefuse("S13", "the text this release adds names a consumer candidate its message does not (listed above)", fmt.Sprintf("%d candidate id(s) in the added lines", all),
			"stamp again with one of the two options above for each id; a token that is no candidate id is rewritten by its member's owner in a shape that is not one", detail...)
	}
	d.note(fmt.Sprintf("candidates: %d consumer candidate id(s) in the added lines, each named in the message", all))
	return d.judgeClaim(r, "S11", r.Base+".."+stamp, added)
}

// judgeClaim asks the release claim about a range of the release's worktree.
func (d *leadDesk) judgeClaim(r *leadRelease, row, rng string, added int) error {
	var said bytes.Buffer
	w := d.W
	w.Root, w.Cwd, w.Stdout, w.Stderr = r.Tree.Dir, r.Tree.Dir, &said, &said
	res, err := claimRun(leadRepo{w, r.Tree.Dir}, rng, "")
	if err != nil {
		return fmt.Errorf("the release's claim cannot be judged: %v", err)
	}
	if res.Exit != 0 {
		var lines []string
		for _, f := range res.Findings {
			lines = append(lines, fmt.Sprintf("%s: %s: %s", f.Rule, f.Path, f.Text))
		}
		return leadRefuse(row, ClaimVerb+" refuses the release; its findings are above", "range "+rng,
			"each finding names its own remedy; when a member has landed on its own, stamp again without it", lines...)
	}
	if added >= 2 && res.Values["arm_g"] != claimJudged {
		return leadRefuse(row, fmt.Sprintf("the release adds %d `### ` lines and the claim compared no member", added), "its bundle arm says "+res.Values["arm_g"], "the message needs its Members paragraph")
	}
	d.note(fmt.Sprintf("claim: %d `### ` line(s) added", added))
	for _, l := range strings.Split(strings.TrimSuffix(said.String(), "\n"), "\n") {
		d.note(l)
	}
	return nil
}

// judgeCode judges the paths outside the ledgers (S3).
func (d *leadDesk) judgeCode(r *leadRelease, members []leadMember, stamp string) error {
	release, err := d.Main.raw(r.Base, stamp)
	if err != nil {
		return err
	}
	sides := make([]leadMemberPaths, len(members))
	for i, m := range members {
		sides[i].Short, sides[i].Its = m.Short, m.Its
		if beside := leadBeside(members[:i], m.Parent); beside >= 0 {
			sides[i].Behind = sides[beside].Behind
		} else if sides[i].Behind, err = d.Main.raw(m.Parent, r.Base); err != nil {
			return err
		}
	}
	wrong, several, judged := leadCode(release, sides)
	if len(wrong) > 0 {
		return leadRefuse("S3", "a path outside the ledgers is not its member's (listed above)", fmt.Sprintf("%d paths differ from the base, %d judged against one member", len(release), judged),
			"when another member edits a file this one renames, one owner builds on the other's commit", wrong...)
	}
	for _, p := range leadSorted(several) {
		d.note("several sides: " + p + ": " + several[p])
		if way, ok := r.Ways[p]; ok {
			wrong = append(wrong, p+" is merged by the attribute merge="+way)
		}
		text, has, err := d.Main.at(stamp, p)
		if err != nil {
			return err
		}
		if !has {
			continue
		}
		if leadConflicted(text) {
			wrong = append(wrong, p+" holds a conflict marker")
		}
		if leadIsShell(p, text) {
			out := d.W.Run(base.Cmd{Dir: r.Tree.Dir, Argv: []string{"bash", "-n"}, Stdin: text, Unset: append([]string{"BASH_ENV", "ENV"}, leadUnset...), Env: []string{"LC_ALL=C"}})
			if out.Err != nil {
				return fmt.Errorf("the syntax of %s cannot be read: %v", p, out.Err)
			}
			if out.Exit != 0 {
				wrong = append(wrong, p+" does not parse: "+leadWhy(out))
			}
		}
	}
	if len(wrong) > 0 {
		return leadRefuse("S3", "a path with more than one side is broken (listed above)", fmt.Sprintf("%d path(s) have more than one side", len(several)), "one of its members builds on the other's commit", wrong...)
	}
	d.note(fmt.Sprintf("code: %d paths differ from the base; %d outside the ledgers have one side, each its member's", len(release), judged))
	return nil
}

// judgeLedgers judges the changelog (S4, S5) and the two backlog files (S8, S7).
func (d *leadDesk) judgeLedgers(r *leadRelease, texts []leadMemberText, from, is leadLedgers) error {
	cut := func(kind string, f leadFile, name string) ([]leadPart, error) {
		parts, bad := leadCut(kind, f.Data, name)
		if bad != nil {
			return nil, bad
		}
		return parts, nil
	}
	again := "stamp again; a repeat goes to the owner of this program"
	was, err := cut(leadCutChangelog, from.Changelog, leadChangelogPath+" of the base")
	if err != nil {
		return err
	}
	now, err := cut(leadCutChangelog, is.Changelog, leadChangelogPath+" of the release")
	if err != nil {
		return err
	}
	var deltas [][]leadChange
	for i := range texts {
		m := &texts[i]
		if leadSame(m.Was.Changelog, m.Its.Changelog) {
			continue
		}
		a, err := cut(leadCutChangelog, m.Was.Changelog, leadChangelogPath+" of the parent of "+m.Short)
		if err != nil {
			return err
		}
		b, err := cut(leadCutChangelog, m.Its.Changelog, leadChangelogPath+" of "+m.Short)
		if err != nil {
			return err
		}
		deltas = append(deltas, leadDelta(a, b))
	}
	wrong, several, n := leadJudgeChangelog(was, now, deltas, r.Version)
	if len(wrong) > 0 {
		return leadRefuse("S4", "a section of "+leadChangelogPath+" is not the text it must be (listed above)", fmt.Sprintf("%d sections compared", n), again, wrong...)
	}
	for _, s := range several {
		d.note("several sides: " + leadChangelogPath + " " + s)
	}
	d.note(fmt.Sprintf("changelog: %d parts of %s hold the base's or their member's text", n, leadChangelogPath))
	if r.Version != "" {
		if bad := leadJudgeStamped(r.Version, is); bad != nil {
			return bad
		}
	}
	live, _ := leadWithoutMarker(is.Backlog.Data, from.Backlog.Data)
	files := []leadBacklogFile{{Name: "B"}, {Name: "A"}}
	for i := range files {
		f := &files[i]
		path, of := leadBacklogPath, func(l leadLedgers) leadFile { return l.Backlog }
		now := leadFile{live, is.Backlog.Has}
		if f.Name == "A" {
			path, of, now = leadArchivePath, func(l leadLedgers) leadFile { return l.Archive }, is.Archive
		}
		if f.Base, err = cut(leadCutBacklog, of(from), path+" of the base"); err != nil {
			return err
		}
		if f.Release, err = cut(leadCutBacklog, now, path+" of the release"); err != nil {
			return err
		}
		for j := range texts {
			m := &texts[j]
			if leadSame(of(m.Was), of(m.Its)) {
				continue
			}
			var p leadMemberParts
			if p.Was, err = cut(leadCutBacklog, of(m.Was), path+" of the parent of "+m.Short); err != nil {
				return err
			}
			if p.Its, err = cut(leadCutBacklog, of(m.Its), path+" of "+m.Short); err != nil {
				return err
			}
			f.Members = append(f.Members, p)
		}
	}
	lost, misplaced, summary := leadJudgeBacklog(files, r.Version)
	if len(lost) > 0 {
		return leadRefuse("S8", "a backlog entry did not gain the lines its member added under it (listed above)", summary, again, lost...)
	}
	if len(misplaced) > 0 {
		return leadRefuse("S7", "the backlog is not the base plus the members' own changes (listed above)", summary, again, misplaced...)
	}
	if from.Backlog.Has {
		ends, err := cut(leadCutBacklog, is.Backlog, leadBacklogPath+" of the release")
		if err != nil {
			return err
		}
		if a, b := leadTail(files[0].Base), leadTail(ends); a != b {
			return leadRefuse("S7", fmt.Sprintf("%s ends in %d empty line(s), the base's in %d", leadBacklogPath, b, a), summary, again)
		}
	}
	d.note("backlog: " + summary)
	return nil
}
