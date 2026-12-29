// Package copies finds copied code and similar functions by comparing words, signs and strings. It knows nearly no grammar, so a new language
// only needs its own rules for comments, strings and which words start a function, and to say where its functions are.
package copies

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
	"github.com/NissesSenap/pejla/internal/limits"
)

// minTokens is how many a copy has at least, whatever the limit for its lines is. See docs/reference/counting-rules.md.
const minTokens = 75

// fewTokens is about how much two unrelated functions can have in common at the start, such as func (s *Server).
const fewTokens = 6

// Find gives one problem for each group of copies in the files, which are all in the same language. A copy has the
// same tokens in the same order. Comments, spaces and where the lines break make no difference. No place is accepted
// yet, as that is up to each language. A file with a string or comment that never ends is not compared with the others, but
// in broken, with the reason.
//
// After them come the functions that are similar, but not copies. functions has all in each file, by its name. chosen is limits.Copies, with what the repo
// has changed.
func Find(language Language, all []files.File, functions map[string][]format.Function, chosen []limits.Limit) (problems []format.Problem, broken map[string]error) {
	c := &corpus{ids: map[string]int{}, minLines: limits.Of(chosen, format.Copy), leastSimilar: percent(limits.Of(chosen, format.Similar))}
	broken = map[string]error{}
	var added []files.File
	for some := range slices.Chunk(all, readAtOnce) {
		for i, r := range language.readAll(some) {
			if r.err != nil {
				broken[some[i].Name] = fmt.Errorf("%s:%w", some[i].Name, r.err)
				continue
			}
			c.add(language, some[i], r.pieces)
			added = append(added, some[i])
		}
	}
	// addTo can leave out the only place that had enough lines.
	groups := slices.DeleteFunc(c.group(c.repeats()), func(places []*member) bool { return c.longest(places) < c.minLines || len(places) < 2 })
	similar := c.similar(added, functions, groups) // first, as it can make what is near the copies larger
	for _, places := range groups {
		problems = append(problems, c.problem(added, places))
	}
	return append(problems, similar...), broken
}

// span is the tokens from start up to but not including end.
type span struct{ start, end int }

func (s span) length() int { return s.end - s.start }

// shared is the number of tokens that are in both, or less than 0 if they are apart.
func (s span) shared(other span) int { return min(s.end, other.end) - max(s.start, other.start) }

// mostlyIn says if at least half of it is in the other one.
func (s span) mostlyIn(other span) bool { return 2*s.shared(other) >= s.length() }

// repeat is a number of equal tokens that begin at each of the starts, which are in order. At least two of the places
// don't overlap.
type repeat struct {
	starts        []int
	length        int
	before, after int // how many equal tokens there are around it, that were left out though they can be a part of it
}

// repeats gives all code that is in two or more places and has enough tokens and lines. Some are a part of others.
func (c *corpus) repeats() []repeat {
	var found []repeat
	windows := c.windows()
	for len(windows) > 0 {
		n := 1
		for n < len(windows) && windows[n].hash == windows[0].hash {
			n++
		}
		var starts []int
		for _, w := range windows[:n] {
			starts = append(starts, w.start)
		}
		windows = windows[n:]
		// If the token before is the same everywhere, this is in the repeat that starts there.
		if starts[0] == 0 || !c.sameAt(starts, -1) {
			found = c.extend(found, starts, 0)
		}
	}
	return found
}

// window is the shortest code that can be a copy: minTokens tokens. Different ones can have the same hash, so extend
// compares the tokens too.
type window struct {
	hash  uint64
	start int
}

// windows gives those that start at every token, with equal ones next to each other.
func (c *corpus) windows() []window {
	const base = 0x9E3779B97F4A7C15 // any large odd number
	leaving := uint64(1)            // what the first token of a window is multiplied with
	for range minTokens - 1 {
		leaving *= base
	}
	windows := make([]window, 0, len(c.tokens))
	for _, file := range c.files {
		var hash uint64
		for at := file.start; at < file.end; at++ {
			if start := at - minTokens; start >= file.start {
				hash -= uint64(c.tokens[start].id+1) * leaving
			}
			hash = hash*base + uint64(c.tokens[at].id+1)
			if start := at + 1 - minTokens; start >= file.start {
				windows = append(windows, window{hash, start})
			}
		}
	}
	slices.SortFunc(windows, func(a, b window) int { return cmp.Or(cmp.Compare(a.hash, b.hash), a.start-b.start) })
	return windows
}

// many is when extend starts to take shortcuts. Without them, a table with thousands of equal lines takes forever, as
// it's a copy of itself from each line.
const many = 100

// extend adds the longest repeat with all the starts, which have at least length tokens in common. Then it does the
// same for those of them that have more in common.
func (c *corpus) extend(found []repeat, starts []int, length int) []repeat {
	if len(starts) > many {
		starts = thin(starts, length)
	}
	if len(starts) < 2 {
		return found
	}
	// Stop also where one place reaches the next, as they are copies up to there, though what follows is equal too.
	stop := nextGap(starts, length)
	for length < stop && c.sameAt(starts, length) {
		length++
	}
	if r, ok := c.withoutEnds(repeat{starts: thin(starts, length), length: length}); ok {
		found = append(found, r)
	}
	next := map[int][]int{}
	for _, start := range starts {
		id := c.tokens[start+length].id
		next[id] = append(next[id], start)
	}
	for _, same := range next {
		found = c.extend(found, same, length+1)
	}
	return found
}

// sameAt says if the token at the offset is the same for all starts.
func (c *corpus) sameAt(starts []int, offset int) bool {
	id := c.tokens[starts[0]+offset].id
	return !slices.ContainsFunc(starts[1:], func(start int) bool { return c.tokens[start+offset].id != id })
}

// apart leaves out the starts that are inside the place before them, as when equal lines follow each other.
func apart(starts []int, length int) []int {
	var kept []int
	for _, start := range starts {
		if len(kept) == 0 || kept[len(kept)-1]+length <= start {
			kept = append(kept, start)
		}
	}
	return kept
}

// thin leaves out most of the starts where the places overlap. The last one in a row of them stays, as what comes
// after equal lines can be a copy too.
func thin(starts []int, length int) []int {
	kept := starts[:1:1]
	for i, start := range starts[1:] {
		last := i+2 == len(starts) || start+length <= starts[i+2]
		if last || kept[len(kept)-1]+length <= start {
			kept = append(kept, start)
		}
	}
	return kept
}

// nextGap is the shortest distance from one start to the next that is at least length.
func nextGap(starts []int, length int) int {
	next := math.MaxInt
	for i, start := range starts[1:] {
		if gap := start - starts[i]; gap >= length {
			next = min(next, gap)
		}
	}
	return next
}

// withoutEnds leaves out the end of the declaration before and the start of the one after, if they are too short to be
// copies. Or else a copied function reaches into the next one, as that also starts with func. If too little is left,
// only a few tokens are left out, as the ends can be a big part of the copy. It is not ok if that is too little too.
func (c *corpus) withoutEnds(r repeat) (cut repeat, ok bool) {
	for _, most := range []int{minTokens - 1, fewTokens} {
		if cut = c.cutEnds(r, most); c.bigEnough(cut) {
			return cut, true
		}
	}
	return cut, false
}

// cutEnds leaves out at most so many tokens at each end.
func (c *corpus) cutEnds(r repeat, most int) (cut repeat) {
	start, end := r.starts[0], r.starts[0]+r.length
	declares := func(t token) bool { return t.declares }
	if i := slices.IndexFunc(c.tokens[start:end], declares); 0 < i && i <= most {
		start += i
	}
	goesOn := func(s int) bool { return !c.tokens[s+r.length].declares }
	if slices.ContainsFunc(r.starts, goesOn) { // the last declaration, after the end of the place
		if last := c.lastDeclaration(start, end); last > start && end-last <= most {
			end = last
		}
	}
	var starts []int
	for _, s := range r.starts {
		starts = append(starts, s+start-r.starts[0])
	}
	cut = repeat{starts: starts, length: end - start}
	cut.before = c.maybeInside(start, start-r.starts[0])
	cut.after = c.maybeInside(end, r.starts[0]+r.length-end)
	return cut
}

// maybeInside gives how much of what was left out next to a declaration can belong together with it. In the first
// column nothing is inside something else, but a def further in can be a local one, in the middle of a copy.
func (c *corpus) maybeInside(declaration, tokens int) int {
	if c.tokens[declaration].column <= 1 || tokens <= fewTokens {
		return 0
	}
	return tokens
}

// lastDeclaration gives where the last one after start begins, or start if there is none.
func (c *corpus) lastDeclaration(start, end int) int {
	last := end - 1
	for last > start && !c.tokens[last].declares {
		last--
	}
	return last
}

func (c *corpus) bigEnough(r repeat) bool {
	if r.length < minTokens || len(apart(r.starts, r.length)) < 2 {
		return false
	}
	return slices.ContainsFunc(r.starts, func(start int) bool { return c.lines(span{start, start + r.length}) >= c.minLines })
}

// lines counts all lines from the first to the last, also blank ones and comments.
func (c *corpus) lines(s span) int {
	return c.tokens[s.end-1].lastLine - c.tokens[s.start].firstLine + 1
}

// grouping puts repeats together that are about the same code.
type grouping struct {
	groups [][]*member
	byFile map[int][]*member // the same places, to find them fast
}

// member is a place in a problem.
type member struct {
	span
	group int
	near  span // the place, what was left out next to it, and shorter copies and similar functions that have most of their code in it. They are not listed
}

// add makes near bigger.
func (m *member) add(place span) {
	m.near = span{min(m.near.start, place.start), max(m.near.end, place.end)}
}

// group makes the problems. When most of what is in a third place is a part of a long copy, that place belongs to the
// long copy. If it's a part of several long copies, it goes with the one that has it most times. That way the same
// lines aren't listed again and again, and what two long copies share doesn't make them one problem.
func (c *corpus) group(repeats []repeat) [][]*member {
	slices.SortFunc(repeats, func(a, b repeat) int { // longest first, and always in the same order
		return cmp.Or(b.length-a.length, slices.Compare(a.starts, b.starts))
	})
	g := grouping{byFile: map[int][]*member{}}
	for _, r := range repeats {
		var others []member                 // not in a longer copy
		times := make([]int, len(g.groups)) // how many of the places each group has
		for _, start := range r.starts {
			place := span{start, start + r.length}
			near := span{place.start - r.before, place.end + r.after}
			if m := g.find(c.file(start), place); m != nil {
				m.add(near)
				times[m.group]++
			} else {
				others = append(others, member{span: place, near: near})
			}
		}
		c.addTo(&g, g.most(times), others)
	}
	return g.groups
}

// most gives the group with the highest number, or a new one if all are 0.
func (g *grouping) most(times []int) int {
	best, highest := len(g.groups), 0
	for group, n := range times {
		if n > highest {
			best, highest = group, n
		}
	}
	if best == len(g.groups) {
		g.groups = append(g.groups, nil)
	}
	return best
}

// find gives a longer place that has most of this one in it, or nil. What is left must be too short to be a copy.
func (g *grouping) find(file int, place span) *member {
	members := g.byFile[file]
	i := slices.IndexFunc(members, func(m *member) bool { return place.mostlyIn(m.span) && place.length()-place.shared(m.span) < minTokens })
	if i < 0 {
		return nil
	}
	return members[i]
}

// addTo leaves out places when the group already has a place with more than half of it. That happens in code that repeats itself.
func (c *corpus) addTo(g *grouping, group int, places []member) {
	for _, place := range places {
		has := func(m *member) bool { return 2*place.shared(m.span) > place.length() }
		if i := slices.IndexFunc(g.groups[group], has); i >= 0 {
			g.groups[group][i].add(place.near)
			continue
		}
		m := &member{span: place.span, group: group, near: place.near}
		g.groups[group] = append(g.groups[group], m)
		file := c.file(place.start)
		g.byFile[file] = append(g.byFile[file], m)
	}
}

// file gives the index of the file that a token is in.
func (c *corpus) file(at int) int {
	i, _ := slices.BinarySearchFunc(c.files, at, func(file span, at int) int { return cmp.Compare(file.end, at) })
	return i
}

// longest gives the lines of the longest place.
func (c *corpus) longest(places []*member) int {
	longest := 0
	for _, place := range places {
		longest = max(longest, c.lines(place.span))
	}
	return longest
}

func (c *corpus) problem(all []files.File, places []*member) format.Problem {
	slices.SortFunc(places, func(a, b *member) int { return cmp.Compare(a.start, b.start) })
	p := format.Problem{Rule: format.Copy, Value: c.longest(places), Limit: c.minLines, Linter: "pejla"}
	for _, place := range places {
		first, last := c.tokens[place.start], c.tokens[place.end-1]
		p.Places = append(p.Places, format.Place{
			File: all[c.file(place.start)].Name, FirstLine: first.firstLine, Column: first.column, LastLine: last.lastLine,
			NearFirst: c.tokens[place.near.start].firstLine, NearLast: c.tokens[place.near.end-1].lastLine,
		})
	}
	return p
}
