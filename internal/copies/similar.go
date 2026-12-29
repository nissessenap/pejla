package copies

import (
	"cmp"
	"math/bits"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// leastSimilar is how many percent of the tokens in the longer of two functions must also be in the other one, in the same
// order. See docs/reference/counting-rules.md.
const leastSimilar = 75

// enough is how many equal tokens a function with so many tokens needs, to be similar to one that is not longer.
func enough(tokens int) int { return (leastSimilar*tokens + 99) / 100 }

// function is one that is long enough to compare.
type function struct {
	format.Function
	tokens []int
	// ranks are the same tokens, but with the rarest in the repo first. One that is there twice has two different ranks.
	ranks []int
}

// contains is for a function inside this one, or the same.
func (f *function) contains(other *function) bool {
	if f.File != other.File {
		return false
	}
	start := cmp.Or(cmp.Compare(f.FirstLine, other.FirstLine), cmp.Compare(f.Column, other.Column))
	return start <= 0 && other.LastLine <= f.LastLine
}

// match says how similar a function is to another one, in percent. They are small, as code that repeats itself can have millions.
type match struct{ other, percent int32 }

// matches has those of each function, in the order of the others. If a is there for b, then b is there for a.
type matches [][]match

// percent is 0 for two that are not similar.
func (m matches) percent(a, b int) int {
	i, found := slices.BinarySearchFunc(m[a], int32(b), func(m match, b int32) int { return cmp.Compare(m.other, b) })
	if !found {
		return 0
	}
	return int(m[a][i].percent)
}

// without leaves out some of the pairs.
func (m matches) without(leaveOut func(a, b int) bool) matches {
	kept := make(matches, len(m))
	for a, all := range m {
		for _, one := range all {
			if !leaveOut(a, int(one.other)) {
				kept[a] = append(kept[a], one)
			}
		}
	}
	return kept
}

// similar gives a problem for each group of functions that are similar to one of them. Those that are copies of each other
// already have a problem, so they are left out, and a change in them counts as a change in the copy. The functions are by the name of their file.
func (c *corpus) similar(all []files.File, functions map[string][]format.Function, copied []format.Problem) []format.Problem {
	long := c.longFunctions(all, functions)
	rank(long, len(c.ids))
	same := newPlaces(copied)
	found := matchesIn(long).without(func(a, b int) bool {
		return long[a].contains(long[b]) || long[b].contains(long[a]) || same.have(long[a], long[b])
	})
	outer := around(long)
	return problemsOf(long, found.without(func(a, b int) bool { return found.inOthers(outer, a, b) }))
}

// longFunctions are in the order of the files, and in each file in the order that they start.
func (c *corpus) longFunctions(all []files.File, functions map[string][]format.Function) []*function {
	var long []*function
	for i, file := range all {
		tokens := c.tokens[c.files[i].start:c.files[i].end]
		first := len(long)
		for _, f := range functions[file.Name] {
			if f.LastLine-f.FirstLine+1 < MinLines {
				continue
			}
			if ids := idsIn(tokens, f); len(ids) >= minTokens {
				long = append(long, &function{Function: f, tokens: ids})
			}
		}
		slices.SortStableFunc(long[first:], func(a, b *function) int {
			return cmp.Or(cmp.Compare(a.FirstLine, b.FirstLine), cmp.Compare(a.Column, b.Column))
		})
	}
	return long
}

// idsIn gives the tokens from the start of the function until its last line ends.
func idsIn(tokens []token, f format.Function) []int {
	start, _ := slices.BinarySearchFunc(tokens, f, func(t token, f format.Function) int {
		return cmp.Or(cmp.Compare(t.firstLine, f.FirstLine), cmp.Compare(t.column, f.Column))
	})
	var ids []int
	for _, t := range tokens[start:] {
		if t.firstLine > f.LastLine {
			break
		}
		ids = append(ids, t.id)
	}
	return ids
}

// rank sets the ranks of all functions. ids is how many different tokens there are.
func rank(all []*function, ids int) {
	numbers := make([][]int, ids) // for each token, those of the first in a function, the second and so on
	var times []int               // how many functions have each number
	for _, f := range all {
		seen := map[int]int{}
		f.ranks = make([]int, len(f.tokens))
		for i, id := range f.tokens {
			if seen[id] == len(numbers[id]) {
				numbers[id] = append(numbers[id], len(times))
				times = append(times, 0)
			}
			f.ranks[i] = numbers[id][seen[id]]
			times[f.ranks[i]]++
			seen[id]++
		}
	}
	ranks := rarestFirst(times)
	for _, f := range all {
		for i, number := range f.ranks {
			f.ranks[i] = ranks[number]
		}
		slices.Sort(f.ranks)
	}
}

// rarestFirst gives the rank of each number.
func rarestFirst(times []int) []int {
	order := inOrderOf(len(times), func(number int) int { return times[number] })
	ranks := make([]int, len(times))
	for r, number := range order {
		ranks[number] = r
	}
	return ranks
}

// inOrderOf gives the numbers from 0 up to but not including n, with the lowest value first.
func inOrderOf(n int, value func(int) int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(value(a), value(b)) })
	return order
}

// rarest are so many of the ranks that a similar function has at least one of them: without all of these, too few are left.
func (f *function) rarest() []int { return f.ranks[:len(f.ranks)-enough(len(f.ranks))+1] }

// matchesIn gives all similar functions.
func matchesIn(all []*function) matches {
	having := map[int][]int{} // by rank, the functions that have it among their rarest. Shortest first
	for _, i := range inOrderOf(len(all), func(i int) int { return len(all[i].tokens) }) {
		for _, r := range all[i].rarest() {
			having[r] = append(having[r], i)
		}
	}
	shorter := make(matches, len(all)) // each pair is only here for one of them
	var work errgroup.Group
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i := range all {
		work.Go(func() error {
			shorter[i] = similarTo(all, i, having)
			return nil
		})
	}
	_ = work.Wait() // there are no errors
	both := make(matches, len(all))
	for i, others := range shorter {
		for _, m := range others {
			both[i] = append(both[i], m)
			both[m.other] = append(both[m.other], match{int32(i), m.percent})
		}
	}
	for _, m := range both {
		slices.SortFunc(m, func(a, b match) int { return cmp.Compare(a.other, b.other) })
	}
	return both
}

// similarTo gives the functions that are similar to one, and shorter than it, or as long and before it.
func similarTo(all []*function, i int, having map[int][]int) []match {
	var found []match
	f := all[i]
	need := enough(len(f.tokens))
	var where map[int][]uint64 // made when it's needed, as most functions are like no other
	for _, j := range candidates(all, i, having) {
		if !shares(f.ranks, all[j].ranks, need) {
			continue
		}
		if where == nil {
			where = positions(f.tokens)
		}
		if n := inOrder(where, len(f.tokens), all[j].tokens); n >= need {
			found = append(found, match{int32(j), int32(100 * n / len(f.tokens))})
		}
	}
	return found
}

// candidates gives those that similarTo has to look at: they are long enough, and have one of the rarest ranks.
func candidates(all []*function, i int, having map[int][]int) []int {
	var found []int
	tokens := len(all[i].tokens)
	seen := map[int]bool{}
	for _, r := range all[i].rarest() {
		others := having[r]
		first, _ := slices.BinarySearchFunc(others, enough(tokens), func(j, need int) int { return cmp.Compare(len(all[j].tokens), need) })
		for _, j := range others[first:] {
			if j == i || len(all[j].tokens) > tokens { // from i on, they are longer, or as long and after it
				break
			}
			if !seen[j] {
				seen[j] = true
				found = append(found, j)
			}
		}
	}
	return found
}

// shares says if the two have at least so many ranks in common. It is much faster than to look at their order too.
func shares(a, b []int, need int) bool {
	common := 0
	for len(a) > 0 && len(b) > 0 {
		if common+min(len(a), len(b)) < need {
			return false
		}
		switch c := cmp.Compare(a[0], b[0]); {
		case c < 0:
			a = a[1:]
		case c > 0:
			b = b[1:]
		default:
			common++
			a, b = a[1:], b[1:]
		}
	}
	return common >= need
}

// positions gives, for each token, one bit for every place where it is.
func positions(tokens []int) map[int][]uint64 {
	where := map[int][]uint64{}
	for i, id := range tokens {
		if where[id] == nil {
			where[id] = make([]uint64, (len(tokens)+63)/64)
		}
		where[id][i/64] |= 1 << (i % 64)
	}
	return where
}

// inOrder gives the length of the longest common subsequence: the most tokens that both have in the same order, whatever is between them.
// The first function has so many tokens, and is in where. This is Hyyrö's way, "Bit-parallel LCS-length computation revisited" (2004), which takes 64 of its
// tokens at a time. A bit that is 0 at the end is one more token in common.
func inOrder(where map[int][]uint64, length int, tokens []int) int {
	row := make([]uint64, (length+63)/64)
	for i := range row {
		row[i] = ^uint64(0)
	}
	for _, id := range tokens {
		var carry uint64
		for i, at := range where[id] { // none if the first function doesn't have it, and then nothing changes
			matches := row[i] & at
			var sum uint64
			sum, carry = bits.Add64(row[i], matches, carry)
			row[i] = sum | (row[i] - matches)
		}
	}
	common := 64 * len(row)
	for _, word := range row { // the bits after the last token always stay 1
		common -= bits.OnesCount64(word)
	}
	return common
}

// places knows which copies are in a file.
type places map[string][]copyPlace

type copyPlace struct {
	problem int
	*format.Place
}

func newPlaces(copied []format.Problem) places {
	all := places{}
	for i, p := range copied {
		for j := range p.Places {
			at := &p.Places[j]
			all[at.File] = append(all[at.File], copyPlace{i, at})
		}
	}
	return all
}

// have says if at least half of each function is the same part of a copy. Then a change anywhere in them must list the copy, so what is near it gets
// larger.
func (p places) have(a, b *function) bool {
	for _, x := range p[a.File] {
		for _, y := range p[b.File] {
			if x.problem != y.problem || x.Place == y.Place || !samePart(a, b, x, y) {
				continue
			}
			x.NearFirst, x.NearLast = min(x.NearFirst, a.FirstLine), max(x.NearLast, a.LastLine)
			y.NearFirst, y.NearLast = min(y.NearFirst, b.FirstLine), max(y.NearLast, b.LastLine)
			return true
		}
	}
	return false
}

func samePart(a, b *function, inA, inB copyPlace) bool {
	first := max(a.FirstLine-inA.FirstLine, b.FirstLine-inB.FirstLine, 0) // counted from the start of the copy
	last := min(min(a.LastLine, inA.LastLine)-inA.FirstLine, min(b.LastLine, inB.LastLine)-inB.FirstLine)
	return 2*(last-first+1) >= max(a.LastLine-a.FirstLine, b.LastLine-b.FirstLine)+1
}

// nested has, for each function, the closest one around it, or less than 0 if there is none.
type nested []int

// around needs the functions in order, so that those around one are before it.
func around(all []*function) nested {
	outer := make(nested, len(all))
	for i, f := range all {
		outer[i] = i - 1
		for outer[i] >= 0 && !all[outer[i]].contains(f) {
			outer[i] = outer[outer[i]]
		}
	}
	return outer
}

// of gives the function and all around it.
func (n nested) of(i int) []int {
	var all []int
	for ; i >= 0; i = n[i] {
		all = append(all, i)
	}
	return all
}

// inOthers says if the two are inside two others that are similar too, as they are then a part of the same problem.
func (m matches) inOthers(outer nested, a, b int) bool {
	aroundB := outer.of(b)
	return slices.ContainsFunc(outer.of(a), func(x int) bool {
		return slices.ContainsFunc(aroundB, func(y int) bool { return (x != a || y != b) && m.percent(x, y) > 0 })
	})
}

// problemsOf starts with the function that is similar to most others, and makes a problem of it and all of those. Then it goes on with
// those that have no problem yet. So each function is in at least one problem, together with others that it is similar to, and a long
// row of functions, where the first and the last have nothing in common, is not one problem.
func problemsOf(all []*function, similar matches) []format.Problem {
	var problems []format.Problem
	listed := make([]bool, len(all))
	for _, i := range inOrderOf(len(all), func(i int) int { return -len(similar[i]) }) {
		if listed[i] || len(similar[i]) == 0 {
			continue
		}
		members := []int{i}
		for _, m := range similar[i] {
			members = append(members, int(m.other))
		}
		slices.Sort(members)
		p := format.Problem{Rule: format.Similar, Value: similar.highest(members), Limit: leastSimilar, Linter: "pejla"}
		for _, j := range members {
			listed[j] = true
			f := all[j]
			p.Places = append(p.Places, format.Place{
				File: f.File, Function: &f.Name, FirstLine: f.FirstLine, Column: f.Column, LastLine: f.LastLine,
				NearFirst: f.DocLine, NearLast: f.LastLine,
			})
		}
		problems = append(problems, p)
	}
	return problems
}

// highest is for the two members that are most similar.
func (m matches) highest(members []int) int {
	highest := 0
	for _, a := range members {
		for _, one := range m[a] {
			if _, found := slices.BinarySearch(members, int(one.other)); found {
				highest = max(highest, int(one.percent))
			}
		}
	}
	return highest
}
