package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

var unrouteArgs = []string{"7"}

// back fails unless the snapshot stands at the deploy validation of sprint 7, both views hold their bytes after the close, and
// neither a freeze nor an entry of the sprint is left.
func (x *routeKit) back(label string) {
	x.t.Helper()
	x.stands(label, "7", deployStep)
	if at := x.git("for-each-ref", "--format=%(HEAD)%(refname:short)", "refs/heads"); at != "main\n*sprint" {
		x.t.Errorf("%s: the branches are %q", label, at)
	}
	for _, view := range record.SprintViews {
		if got := x.get(nextView(view)); got != nextClosed(x.evidence()) {
			x.t.Errorf("%s: the %s view is\n%s", label, view, got)
		}
		if x.there(nextFreeze(view)) {
			x.t.Errorf("%s: the freeze of the %s view is still there", label, view)
		}
	}
	if x.entry().found {
		x.t.Errorf("%s: the entry is still there:\n%s", label, x.get(retroAnchorsRel()))
	}
}

// entry is sprint 7's entry in the anchors file.
func (x *routeKit) entry() deployAnchor {
	x.t.Helper()
	schema, err := record.CloseAnchorsLoadSchema(x.w)
	if err != nil {
		x.t.Fatal(err)
	}
	return deployAnchorOf(record.CloseAnchorsParse(x.get(retroAnchorsRel()), schema.Label).Entries, "7")
}

func (x *routeKit) header() string {
	return string(retroCall(x.w, checks.CloseAuditRender).Printed)
}

func TestDeployUnroute(t *testing.T) {
	x := nextNew(t)
	x.must(DeployRoute, nextArgs...)
	x.want("unrouted", 0, "unrouted", DeployUnroute, unrouteArgs, "RECORD: sprint_id: 7\n", "RECORD: current_step_file: "+deployStep+"\n",
		"ROUTE: "+deployLastKey+" is left as it stands", nextView("planning")+": sprint 7, from its freeze", nextFreeze("planning")+": removed", "the entry of sprint 7 removed")
	x.back("unrouted")
	if got := x.get(retroAnchorsRel()); got != x.header() {
		t.Errorf("the anchors file the route made is\n%s", got)
	}
	was := x.files()
	x.want("again", 0, "already", DeployUnroute, unrouteArgs, "nothing was written")
	x.same("again", was)

	// Another merge: everything the second route writes names its squash.
	first := x.squash()
	x.rev = "origin/main"
	if x.squash() == first {
		t.Fatal("the two commits are one")
	}
	x.put(deployMergeRel("7"), x.record())
	x.want("another merge", 0, "routed", DeployRoute, nextArgs)
	x.routed("another merge")
	if got := x.entry(); got.sha != x.squash() || strings.Contains(x.get(retroAnchorsRel())+x.get(nextFreeze("planning")), first) {
		t.Errorf("the entry is %+v, and the first squash was %s", got, first)
	}
	for name, args := range map[string][]string{"no sprint": nil, "a leading zero": {"07"}, "two": {"7", "8"}} {
		x.want(name, 2, "", DeployUnroute, args)
	}
}

// An anchors file that was there before the route has its bytes again, and the sprint can go to its retro after all.
func TestDeployUnrouteToRetro(t *testing.T) {
	x := nextNew(t)
	x.must(RetroAnchor, "6")
	anchors := x.get(retroAnchorsRel()) + "\ntext below\n"
	x.put(retroAnchorsRel(), anchors)
	x.must(DeployRoute, nextArgs...)
	if !x.entry().phased() {
		t.Fatalf("the route left\n%s", x.get(retroAnchorsRel()))
	}
	x.must(DeployUnroute, "7")
	x.back("unrouted")
	if got := x.get(retroAnchorsRel()); got != anchors {
		t.Errorf("the anchors file is\n%s", got)
	}
	x.must(RetroSprintClose, "7", "the retro")
	x.must(RetroAnchor, "7")
	x.must(record.SprintRoll, "--sprint", "8")
	if got := x.entry(); !got.found || got.phased() || !strings.Contains(x.get(nextFreeze("planning")), "the retro") {
		t.Errorf("the entry is %+v, the freeze\n%s", got, x.get(nextFreeze("planning")))
	}
}

// Every stop is gone on from by this verb, and by the route.
func TestDeployUnrouteStops(t *testing.T) {
	area := func(view string) string { return retroStateRel(view + "-artifacts") }
	kept := retroStateRel("kept")
	for _, c := range []struct {
		name, word           string
		shut                 string // a directory that takes no write
		viewBack, freezeGone bool   // of the first view, at the stop
		linked               bool   // the anchors file is a link into shut
	}{
		{"after the snapshot", "views", area("implementation"), false, false, false},
		{"after a view", "views", area("implementation") + "/s7", true, false, false},
		{"after a freeze", "views", area("planning"), true, true, false},
		{"before the entry", "anchor", kept, true, true, true},
	} {
		for how, on := range map[string]func(x *routeKit){
			"unrouted": func(x *routeKit) {
				x.want(c.name+", again", 0, "unrouted", DeployUnroute, unrouteArgs)
				x.back(c.name)
			},
			"routed": func(x *routeKit) {
				x.want(c.name+", routed", 0, "routed", DeployRoute, nextReply)
				x.routed(c.name)
			},
		} {
			t.Run(c.name+", "+how, func(t *testing.T) {
				basetest.Beside(t)
				x := nextBeside(t)
				x.must(DeployRoute, nextReply...)
				if c.linked {
					x.put(kept+"/a", x.get(retroAnchorsRel()))
					if err := os.Remove(filepath.Join(x.w.Root, retroAnchorsRel())); err != nil {
						t.Fatal(err)
					}
					syncTestLink(t, x.w, "kept/a", retroAnchorsRel())
				}
				syncTestChmod(t, x.w, c.shut, 0o555)
				x.want(c.name, 2, c.word, DeployUnroute, unrouteArgs, "ROUTE: HARD_BLOCK "+c.word+" \u2014 ", "run the same command again")
				syncTestChmod(t, x.w, c.shut, 0o755)
				x.stands(c.name, "7", deployStep)
				back := x.get(nextView("implementation")) == nextClosed(x.evidence())
				if gone := !x.there(nextFreeze("implementation")); back != c.viewBack || gone != c.freezeGone || !x.entry().phased() {
					t.Errorf("%s, %s: the view back %v, its freeze gone %v, the entry %+v", c.name, how, back, gone, x.entry())
				}
				on(x)
			})
		}
	}
}

// Only an envelope that nothing was added to is taken back, and only at the place the route leaves. The changed view is the
// second one, and then the first.
func TestDeployUnrouteRefuses(t *testing.T) {
	x := nextNew(t)
	x.must(DeployRoute, nextArgs...)
	snap := retroStateRel(record.SnapshotName)
	eight, envelope, anchors := x.get(snap), x.get(nextView("planning")), x.get(retroAnchorsRel())
	at := func(n, step string) string {
		s := strings.Replace(eight, "sprint_id: 8", "sprint_id: "+n, 1)
		return strings.Replace(s, "current_step_file: stories-test-strategy.md", "current_step_file: "+step, 1)
	}
	reason := func(line string) string {
		i := strings.LastIndex(anchors, "  close_reason: phased\n")
		return anchors[:i] + line
	}
	entry := anchors[strings.LastIndex(anchors, "- sprint: 7\n"):]
	const begun = "sprint 8 has begun"
	for _, c := range []struct {
		name string
		exit int
		word string
		put  map[string]string // "" takes the file away
		says string
	}{
		{"a story entry", 1, "sprint", map[string]string{nextView("planning"): envelope + "  story-8-1:\n    status: planned\n"}, begun},
		{"a story entry in the first view", 1, "sprint", map[string]string{nextView("implementation"): envelope + "  story-8-1:\n    status: planned\n"}, begun},
		{"a planned close and no story", 1, "sprint", map[string]string{nextView("planning"): strings.Replace(envelope, "stories:", "planned_close: 2030-02-01\nstories:", 1)}, begun},
		{"line ends of two bytes", 1, "sprint", map[string]string{nextView("planning"): strings.ReplaceAll(envelope, "\n", "\r\n")}, begun},
		{"a view at another sprint", 1, "sprint", map[string]string{nextView("planning"): "sprint: 9\nstatus: in_progress\n"}, "neither sprint 7 nor sprint 8"},
		{"no freeze", 1, "sprint", map[string]string{nextFreeze("planning"): ""}, "no freeze of sprint 7"},
		{"a freeze of another sprint", 1, "sprint", map[string]string{nextFreeze("planning"): "sprint: 6\nstatus: done\n"}, "is no freeze of a closed sprint 7"},
		{"a planner's file in the slot", 1, "sprint", map[string]string{nextFreeze("planning"): "development_status:\n  a: done\n"}, "no freeze of sprint 7"},
		{"no view", 1, "sprint", map[string]string{nextView("planning"): "", nextView("implementation"): ""}, "no status view"},
		{"the snapshot at another sprint", 1, "sprint", map[string]string{snap: at("9", "implementation.md")}, "\"9\""},
		{"another step of the next sprint", 1, "sprint", map[string]string{snap: at("8", "discovery.md")}, "\"discovery.md\""},
		{"an entry with no reason", 1, "sprint", map[string]string{retroAnchorsRel(): reason("")}, "an entry with no close_reason"},
		{"an entry with another reason", 1, "sprint", map[string]string{retroAnchorsRel(): reason("  close_reason: reset\n")}, "close_reason \"reset\""},
		{"no entry", 1, "sprint", map[string]string{retroAnchorsRel(): strings.TrimSuffix(anchors, entry)}, "no entry"},
		{"no entry, the snapshot back and the views not", 1, "sprint", map[string]string{retroAnchorsRel(): strings.TrimSuffix(anchors, entry), snap: at("7", deployStep)}, "no entry"},
		{"two entries", 1, "anchor", map[string]string{retroAnchorsRel(): anchors + entry}, "more than one entry"},
		{"routed to its retro", 1, "sprint", map[string]string{snap: at("7", "retro.md"), nextView("planning"): nextClosed("x"), nextView("implementation"): nextClosed("x")}, "\"retro.md\""},
		{"still being built", 1, "sprint", map[string]string{snap: at("7", "implementation.md"), nextView("planning"): nextOpen, nextView("implementation"): nextOpen}, "it is not closed"},
		{"a snapshot that is no text", 2, "", map[string]string{snap: eight + "\x00\n"}, ""},
		{"an anchors file that is no text", 2, "", map[string]string{retroAnchorsRel(): anchors + "\x00\n"}, ""},
	} {
		kept := map[string]string{}
		for rel, text := range c.put {
			if kept[rel] = x.get(rel); kept[rel] == text {
				t.Fatalf("%s: %s is not changed", c.name, rel)
			}
			if text != "" {
				x.put(rel, text)
			} else if err := os.Remove(filepath.Join(x.w.Root, rel)); err != nil {
				t.Fatal(err)
			}
		}
		was := x.files()
		x.want(c.name, c.exit, c.word, DeployUnroute, unrouteArgs, c.says)
		x.same(c.name, was)
		for rel, text := range kept {
			x.put(rel, text)
		}
	}
	// The control: the same project, untouched, is taken back. One freeze stands in the old spelling, and goes too.
	old := retroStateRel(retroPlanning, "sprint-status", "sprint-7.yaml")
	x.put(old, x.get(nextFreeze("planning")))
	if err := os.Remove(filepath.Join(x.w.Root, nextFreeze("planning"))); err != nil {
		t.Fatal(err)
	}
	x.want("untouched", 0, "unrouted", DeployUnroute, unrouteArgs)
	x.back("untouched")
	if x.there(old) {
		t.Error("the freeze in the old spelling is still there")
	}
}

// With the views at sprint 7, what a route left beside them goes, and what is not the route's stays.
func TestDeployUnrouteLeavings(t *testing.T) {
	x := nextNew(t)
	x.closeSeven()
	x.anchorSeven()
	x.put(nextFreeze("planning"), nextClosed("other"))
	x.want("a freeze that differs", 0, "unrouted", DeployUnroute, unrouteArgs, nextFreeze("planning")+" differs from the status view and is left")
	if x.get(nextFreeze("planning")) != nextClosed("other") || x.entry().found {
		t.Error("the freeze went, or the entry stayed")
	}
	x.must(checks.CloseAuditClose, retroAnchorsRel(), "7", "reset", x.squash())
	was := x.files()
	x.want("an entry with another reason", 0, "already", DeployUnroute, unrouteArgs)
	x.same("an entry with another reason", was)
}

func TestDeployUnrouteDecide(t *testing.T) {
	basetest.Beside(t)
	phased, plain := deployAnchor{true, "phased", "a"}, deployAnchor{true, "", "a"}
	for _, c := range []struct {
		sprint, step   string
		ahead          bool
		held           deployAnchor
		write, refused bool
	}{
		{"8", "implementation.md", true, phased, true, false},
		{"8", "discovery.md", true, phased, false, true},
		{"8", deployStep, true, phased, false, true},
		{"8", "implementation.md", false, plain, false, true},
		{"7", deployStep, true, phased, false, false},
		{"7", deployStep, true, plain, false, true},
		{"7", deployStep, false, plain, false, false},
		{"7", "implementation.md", false, deployAnchor{}, true, false},
		{"7", "retro.md", false, phased, false, true},
		{"", deployStep, false, phased, false, true},
	} {
		write, why := deployUnrouteDecide("7", c.sprint, c.step, c.ahead, c.held)
		if write != c.write || (why != "") != c.refused {
			t.Errorf("%+v: %v %q", c, write, why)
		}
	}
}
