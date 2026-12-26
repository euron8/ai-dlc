package hooks

import (
	"testing"
	"time"
)

func TestShcmdAdvWaitEnds(t *testing.T) {
	start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	never := time.Duration(-1)
	for _, c := range []struct {
		name     string
		deadline time.Duration // after the start; below 0 for none
		lands    time.Duration // when the call's line is seen; below 0 for never
		overlaps time.Duration // when another call is first seen pending; below 0 for never
		judge    bool
		at       time.Duration // when the wait ends
		seconds  int
	}{
		{"nothing pending", 400 * time.Second, never, never, false, 15 * time.Second, 15},
		{"another call pending", 400 * time.Second, never, 0, false, 300 * time.Second, 300},
		{"another call pending late", 400 * time.Second, never, 14 * time.Second, false, 300 * time.Second, 300},
		{"another call pending too late", 400 * time.Second, never, 16 * time.Second, false, 15 * time.Second, 15},
		{"no deadline", never, never, 0, false, 300 * time.Second, 300},
		{"the row's own wait", 315 * time.Second, never, 0, false, 300 * time.Second, 300},
		{"a nearer deadline", 100 * time.Second, never, 0, false, 85 * time.Second, 85},
		{"a deadline inside the short net", 23500 * time.Millisecond, never, never, false, 8500 * time.Millisecond, 8},
		{"a deadline already too near", 10 * time.Second, never, 0, false, 0, 0},
		{"a deadline passed", 0, never, 0, false, 0, 0},
		{"the line lands", 400 * time.Second, 3 * time.Second, never, true, 3 * time.Second, 0},
		{"the line lands at the net", 400 * time.Second, 15 * time.Second, never, true, 15 * time.Second, 0},
		{"the line is there", 400 * time.Second, 0, never, true, 0, 0},
	} {
		deadline := time.Time{}
		if c.deadline >= 0 {
			deadline = start.Add(c.deadline)
		}
		s, now := shcmdAdvWaitFrom(start, deadline), start
		for i := 0; ; i++ {
			if i > 400 {
				t.Fatalf("%s: the wait does not end", c.name)
			}
			gone := now.Sub(start)
			var act shcmdAdvAction
			s, act = shcmdAdvStep(s, shcmdAdvSight{Settled: c.lands >= 0 && gone >= c.lands, Overlap: c.overlaps >= 0 && gone >= c.overlaps && gone < c.overlaps+2*time.Second}, now)
			if act.Sleep > 0 {
				if act.Judge || act.Expired {
					t.Fatalf("%s: an action that both ends and waits: %+v", c.name, act)
				}
				now = now.Add(act.Sleep)
				continue
			}
			if act.Judge != c.judge || act.Expired == c.judge || gone != c.at || act.Seconds != c.seconds {
				t.Errorf("%s: ended after %s with %+v, want judge %v after %s, %d s", c.name, gone, act, c.judge, c.at, c.seconds)
			}
			break
		}
	}
}
