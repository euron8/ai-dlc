package release

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/push"
)

// goGateWidth is how many packages a push tests at a time, unless goGateWidthEnv says another number. It is the push's alone. The
// operator chose it on 2026-12-30; BL-1591 item 5 has the words and the readings of pushes.
const goGateWidth = 12

// goGateWidthEnv is not handed to the tests: they get goTestWhole.
const goGateWidthEnv = "AI_DLC_FIXTURE_JOBS"

// goGateWide is how many packages run at a time by the text of that variable, and where the number comes from.
func goGateWide(text string) (n int, from string) {
	switch n, bad := push.Jobs(text, goGateWidth); {
	case bad || n == 0:
		return goGateWidth, "the default, for " + goGateWidthEnv + " is no number above 0"
	case text == "":
		return n, "the default"
	default:
		return n, "from " + goGateWidthEnv
	}
}

// goGateBox is the box a reading was taken on.
type goGateBox struct {
	Processors int    `json:"processors"`
	MacOS      string `json:"macos"`
	Go         string `json:"go"`
}

// goGateReading is what one package took in one gate, a line of the record. The times are in seconds.
type goGateReading struct {
	Gate      string    `json:"gate"` // when it started, and its pid
	Commit    string    `json:"commit"`
	Width     int       `json:"width"` // how many packages ran at once
	Package   string    `json:"package"`
	Exit      int       `json:"exit"` // of its go test
	Wall      float64   `json:"wall"`
	User      float64   `json:"user"`
	System    float64   `json:"system"`
	Starts    *int      `json:"starts"` // programs that its tests started through a World; null: not known
	GitStarts *int      `json:"git_starts"`
	Box       goGateBox `json:"box"`
}

// goGateShare is what one reading of the box says, in percent of its processors.
type goGateShare struct{ User, System, Idle int }

// goGateTaken is a reading that iostat printed. It is a type beside goGateShare and the error because goGateWatch has three
// answers to tell apart: a reading of the whole ten seconds, one that was cut short, and a failure.
type goGateTaken struct {
	goGateShare
	cut bool // a disk came or went, which ends iostat's wait at once: the shares are of less than ten seconds
}

// goGateLoad is all the readings of one gate. They hold everything that ran on the box, not the tests alone.
type goGateLoad struct {
	Readings int     `json:"readings"`
	Idle     float64 `json:"idle"` // the average, as are User and System
	Lowest   int     `json:"lowest_idle"`
	Full     int     `json:"full"` // how many readings had less than goGateFull idle
	User     float64 `json:"user"`
	System   float64 `json:"system"`
}

// goGateFull is the share of idle time under which a reading counts as a full box.
const goGateFull = 10

// goGateWhole is the line of a gate as a whole, written when all its packages have ended.
type goGateWhole struct {
	Gate     string      `json:"gate"`
	Commit   string      `json:"commit"`
	Width    int         `json:"width"`
	Packages int         `json:"packages"` // how many ran. No line of a package has it, nor the next
	Skipped  int         `json:"skipped"`  // how many did not run, for they passed before
	Wall     float64     `json:"wall"`     // from the first package's start to the last one's end
	User     float64     `json:"user"`     // the packages' sum, as is System
	System   float64     `json:"system"`
	Load     *goGateLoad `json:"load"`                   // null: no reading of the whole ten seconds
	Failed   int         `json:"failed_readings"`        // how many could not be taken, and are not in Load
	Cut      int         `json:"cut_readings,omitempty"` // how many were cut short, and are not in Load either; left out for none
	Ended    bool        `json:"readings_ended_early"`   // none was taken after goGateFails failures in a row, though tests still ran
	Box      goGateBox   `json:"box"`
}

// goGateWholeOf sums up the packages of gate w that ran. None: the sums are 0, and there is no reading of the box.
func goGateWholeOf(w goGateWhole, now []goGateReading, wall time.Duration, read goGateBoxRead) goGateWhole {
	box := read.all
	w.Packages, w.Wall, w.Failed, w.Cut, w.Ended = len(now), wall.Seconds(), read.failed, read.cut, read.ended
	for _, r := range now {
		w.User, w.System = w.User+r.User, w.System+r.System
	}
	if len(box) == 0 {
		return w
	}
	w.Load = &goGateLoad{Readings: len(box), Lowest: box[0].Idle}
	for _, s := range box {
		n := float64(len(box))
		w.Load.Idle, w.Load.User, w.Load.System = w.Load.Idle+float64(s.Idle)/n, w.Load.User+float64(s.User)/n, w.Load.System+float64(s.System)/n
		w.Load.Lowest = min(w.Load.Lowest, s.Idle)
		if s.Idle < goGateFull {
			w.Load.Full++
		}
	}
	return w
}

// goGateBoxRead is the readings of the whole ten seconds, the count of those cut short, and of those that failed the count and the
// first reason.
type goGateBoxRead struct {
	all    []goGateShare
	cut    int
	failed int
	first  error
	ended  bool // goGateFails failed in a row before the tests were over
}

// goGateFails is how many readings in a row may fail before no more are taken: one that fails at once would else be tried without a pause.
const goGateFails = 3

// goGateWatch takes one reading after another until over is closed; the one that runs then is the last. It can
// lie mostly after the tests, so it is left out where there is another. One that was cut short is counted and not weighed, and
// is no failure: failures before and after it are not in a row.
func goGateWatch(over <-chan struct{}, look func() (goGateTaken, error)) (b goGateBoxRead) {
	for row := 0; row < goGateFails; {
		s, err := look()
		switch {
		case err == nil && s.cut:
			b.cut, row = b.cut+1, 0
		case err == nil:
			b.all, row = append(b.all, s.goGateShare), 0
		default:
			b.failed, row = b.failed+1, row+1
			if b.first == nil {
				b.first = err
			}
		}
		select {
		case <-over:
			if err == nil && !s.cut && len(b.all) > 1 {
				b.all = b.all[:len(b.all)-1]
			}
			return b
		default:
		}
	}
	b.ended = true
	return b
}

// goGateReadings reads the record, the oldest line first, and counts the lines that are none of a gate's. The line of a gate as a
// whole and that of the push hook are passed over.
func goGateReadings(text []byte) (all []goGateReading, bad int) {
	for _, l := range strings.Split(string(text), "\n") {
		if l == "" {
			continue
		}
		var r struct {
			goGateReading
			Packages int        `json:"packages"`
			Skipped  int        `json:"skipped"`
			Stages   []struct{} `json:"stages"` // the push hook's own line has it
		}
		err := json.Unmarshal([]byte(l), &r)
		if err == nil && r.Package == "" && (r.Gate != "" && r.Packages+r.Skipped > 0 || len(r.Stages) > 0) {
			continue
		}
		if err != nil || r.Gate == "" || r.Package == "" {
			bad++
			continue
		}
		all = append(all, r.goGateReading)
	}
	return all, bad
}

// goGatePassed is the newest reading of each package that passed.
func goGatePassed(all []goGateReading) map[string]goGateReading {
	last := map[string]goGateReading{}
	for _, r := range all {
		if r.Exit == 0 {
			last[r.Package] = r
		}
	}
	return last
}

// goGateOrder is the packages in the order they start: one that has never passed first, then by the wall time of its last pass, the
// longest first; those that are equal as go listed them.
func goGateOrder(packages []string, all []goGateReading) []string {
	last := goGatePassed(all)
	wall := func(name string) float64 {
		if r, passed := last[name]; passed {
			return r.Wall
		}
		return math.Inf(1)
	}
	order := slices.Clone(packages)
	slices.SortStableFunc(order, func(a, b string) int {
		switch x, y := wall(a), wall(b); {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return 0
	})
	return order
}

// goGateLike is the readings of the last gate in which every one of these packages passed, by package; nil: there is none.
func goGateLike(packages []string, all []goGateReading) map[string]goGateReading {
	var gates []string // the newest first
	passed := map[string]map[string]goGateReading{}
	for _, r := range slices.Backward(all) {
		if passed[r.Gate] == nil {
			gates, passed[r.Gate] = append(gates, r.Gate), map[string]goGateReading{}
		}
		if r.Exit == 0 {
			passed[r.Gate][r.Package] = r
		}
	}
	for _, g := range gates {
		if !slices.ContainsFunc(packages, func(p string) bool { _, there := passed[g][p]; return !there }) {
			return passed[g]
		}
	}
	return nil
}

// goGateSays is the closing lines of a gate: what it took, beside what the gates before it did that ran as many packages at once.
func goGateSays(now, before []goGateReading, whole goGateWhole, box goGateBoxRead) []string {
	width := now[0].Width
	before = slices.DeleteFunc(slices.Clone(before), func(r goGateReading) bool { return r.Width != width })
	user, system, share := whole.User, whole.System, 0.0
	starts, gits, unknown := 0, 0, 0
	var slowest goGateReading
	var passed []string
	for i, r := range now {
		if r.Starts == nil || r.GitStarts == nil {
			unknown++
		} else {
			starts, gits = starts+*r.Starts, gits+*r.GitStarts
		}
		if i == 0 || r.Wall > slowest.Wall {
			slowest = r
		}
		if r.Exit == 0 {
			passed = append(passed, r.Package)
		}
	}
	if user+system > 0 {
		share = 100 * user / (user + system)
	}
	counted := fmt.Sprintf("the tests started %d programs, %d of them git", starts, gits)
	if unknown == len(now) {
		counted = "how many programs the tests started is not known"
	} else if unknown > 0 {
		counted += fmt.Sprintf(", without those of %d package(s), which are not known", unknown)
	}
	slow := fmt.Sprintf("the slowest package was %s with %.1f s", slowest.Package, slowest.Wall)
	if last, there := goGatePassed(before)[slowest.Package]; there {
		slow += fmt.Sprintf(", %+.1f s against the last gate in which it passed", slowest.Wall-last.Wall)
	} else {
		slow += fmt.Sprintf("; no gate before this one at %d at once had it pass", width)
	}
	total := fmt.Sprintf("no gate before this one at %d at once passed the same packages", width)
	if like := goGateLike(passed, before); len(passed) > 0 && like != nil {
		var u, s float64
		for _, r := range now {
			if r.Exit == 0 {
				u, s = u+r.User-like[r.Package].User, s+r.System-like[r.Package].System
			}
		}
		total = fmt.Sprintf("the packages that passed took %+.1f s of user and %+.1f s of system time against the last gate in which the same ones passed", u, s)
	}
	load := fmt.Sprintf("no box reading: %v", box.first)
	if box.failed == 0 {
		load = fmt.Sprintf("no box reading: each of the %d was cut short by a disk that came or went", box.cut)
	}
	if l := whole.Load; l != nil {
		load = fmt.Sprintf("the box during the tests, %d reading(s) of 10 s: %.0f%% idle on average, %d%% at the lowest, %d of them under %d%%; %.0f%% user, %.0f%% system",
			l.Readings, l.Idle, l.Lowest, l.Full, goGateFull, l.User, l.System)
		if box.failed > 0 {
			load += fmt.Sprintf("; %d more failed, the first: %v", box.failed, box.first)
		}
	}
	if box.cut > 0 && (whole.Load != nil || box.failed > 0) {
		load += fmt.Sprintf("; %d more cut short by a disk that came or went", box.cut)
	}
	if whole.Ended {
		load += "; no more were taken after three failures in a row"
	}
	busy := "how many processors the tests kept busy is not known"
	if whole.Wall > 0 {
		busy = fmt.Sprintf("the tests kept %.1f of %d processors busy on average", (user+system)/whole.Wall, whole.Box.Processors)
	}
	return []string{
		fmt.Sprintf("the packages took %.1f s of user time (%.0f%%) and %.1f s of system time (%.0f%%); %s", user, share, system, 100-share, counted),
		load,
		busy,
		slow,
		total,
	}
}

// goGateIostatHead is the two header lines of iostat.
const goGateIostatHead = ` *cpu +load average\n us sy id [ 0-9a-z]+\n`

// The header a second time, whole and directly before the second row, is what iostat prints when a disk came or went. The columns
// of the processors are three wide each, with no space between them where one is 100.
var goGateIostatText = regexp.MustCompile(`^` + goGateIostatHead + `[ 0-9.]+\n(` + goGateIostatHead + `)?([ 0-9]{2}[0-9])([ 0-9]{2}[0-9])([ 0-9]{2}[0-9]) [ 0-9.]+\n$`)

// goGateIostat reads what `iostat -n 0 -w 10 -c 2` prints. Its first row is the average since the box started, its second the ten
// seconds, or what there was of them when the reading was cut short.
func goGateIostat(text []byte) (s goGateTaken, err error) {
	m := goGateIostatText.FindSubmatch(text)
	if m == nil {
		return s, fmt.Errorf("iostat: not understood: %q", text)
	}
	s.cut = len(m[1]) > 0
	for i, to := range []*int{&s.User, &s.System, &s.Idle} {
		if *to, err = strconv.Atoi(strings.TrimLeft(string(m[2+i]), " ")); err != nil {
			return s, fmt.Errorf("iostat: not understood: %q", text)
		}
	}
	return s, nil
}

// goGateOf is the reading of a package that ended.
func goGateOf(e goTestEnd, gate, commit string, width int, box goGateBox) goGateReading {
	return goGateReading{Gate: gate, Commit: commit, Width: width, Package: e.pkg, Exit: e.out.Exit, Box: box,
		Wall: e.wall.Seconds(), User: e.out.User.Seconds(), System: e.out.System.Seconds()}
}
