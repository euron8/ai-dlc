package shard

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// PartCrossGroup is the parts one cross reviewer looks across. Every pair of parts lies in some group.
type PartCrossGroup struct {
	Number   int
	Ordinals []int // ascending
}

// Line is the group as printed, `<g>\t<ordinal,ordinal,...>`, with no newline.
func (g PartCrossGroup) Line() string {
	return fmt.Sprintf("%d\t%s", g.Number, strings.TrimPrefix(partDocRunLine(g.Ordinals), "run:"))
}

// partCrossGroups cuts 1..k into four quarters, the first ones larger, and makes one group of each pair of
// quarters that hold anything, in quarter order.
func partCrossGroups(k int) (groups []PartCrossGroup) {
	var quarters [][]int
	next := 1
	for i := 1; i <= 4; i++ {
		size := k / 4
		if i <= k%4 {
			size++
		}
		var q []int
		for ; size > 0; size-- {
			q = append(q, next)
			next++
		}
		if q != nil {
			quarters = append(quarters, q)
		}
	}
	for a := range quarters {
		for b := a + 1; b < len(quarters); b++ {
			groups = append(groups, PartCrossGroup{len(groups) + 1, append(append([]int{}, quarters[a]...), quarters[b]...)})
		}
	}
	return groups
}

// partCrossOwner is the lowest group that holds the two smallest distinct ordinals cited.
func partCrossOwner(k int, cited []int) (int, *PartDocRefusal) {
	low, second := 0, 0
	for _, v := range cited {
		if v < 1 || v > k {
			return 0, partCrossNoOrdinal(strconv.Itoa(v), k)
		}
		switch {
		case low == 0 || v < low:
			low, second = v, low
		case v != low && (second == 0 || v < second):
			second = v
		}
	}
	if second == 0 {
		return 0, partDocUsage("a cross finding cites at least two distinct ordinals")
	}
	for _, g := range partCrossGroups(k) {
		found := 0
		for _, o := range g.Ordinals {
			if o == low || o == second {
				found++
			}
		}
		if found == 2 {
			return g.Number, nil
		}
	}
	return 0, partDocUsage("no group holds ordinals %d and %d", low, second)
}

func partCrossNoOrdinal(s string, k int) *PartDocRefusal {
	return partDocUsage("cited ordinal \"%s\" is not an integer in 1..%d", s, k)
}

// partCrossK reads the number of parts.
func partCrossK(s string) (int, *PartDocRefusal) {
	if !record.PartDigits(s) {
		return 0, partDocUsage("K must be an integer >= 2 (got '%s')", s)
	}
	k, err := strconv.Atoi(s)
	if len(s) > 6 || err != nil || k < 2 {
		return 0, partDocUsage("K must be an integer >= 2 and at most 6 digits (got '%s')", s)
	}
	return k, nil
}

// partCrossCited reads the ordinals a finding cites.
func partCrossCited(s string, k int) (cited []int, bad *PartDocRefusal) {
	if s == "" {
		return nil, partDocUsage("part cross-owner needs the cited ordinals")
	}
	for _, c := range strings.Split(s, ",") {
		c = strings.Trim(c, " \t")
		v, err := strconv.Atoi(c)
		if !record.PartDigits(c) || err != nil || v < 1 || v > k {
			return nil, partCrossNoOrdinal(c, k)
		}
		cited = append(cited, v)
	}
	return cited, nil
}
