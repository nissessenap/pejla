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

// percent is how many of the tokens in the longer of two functions must also be in the other one, in the same order.
// See docs/reference/counting-rules.md.
type percent int

// of is how many equal tokens a function with so many tokens needs, to be similar to one that is not longer.
func (p percent) of(tokens int) int { return (int(p)*tokens + 99) / 100 }

// function is one that is long enough to compare.
type function struct {
	format.Function
	at     span // its tokens in the corpus
	tokens []int
	copies []copiedPart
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
func (c *corpus) similar(all []files.File, functions map[string][]format.Function, copied [][]*member) []format.Problem {
	long := c.longFunctions(all, functions)
	rank(long, len(c.ids))
	c.addCopies(long, copied)
	found := matchesIn(long, c.leastSimilar).without(func(a, b int) bool {
		return long[a].contains(long[b]) || long[b].contains(long[a]) || areCopies(long[a], long[b])
	})
	outer := around(long)
	return problemsOf(long, found.without(func(a, b int) bool { return found.inOthers(outer, a, b) }), c.leastSimilar)
}

// longFunctions are in the order of the files, and in each file in the order that they start.
func (c *corpus) longFunctions(all []files.File, functions map[string][]format.Function) []*function {
	var long []*function
	for i, file := range all {
		tokens := c.tokens[c.files[i].start:c.files[i].end]
		first := len(long)
		for _, f := range functions[file.Name] {
			if f.LastLine-f.FirstLine+1 < c.minLines {
				continue
			}
			at := spanOf(tokens, f)
			if at.length() < minTokens {
				continue
			}
			ids := make([]int, 0, at.length())
			for _, t := range tokens[at.start:at.end] {
				ids = append(ids, t.id)
			}
			start := c.files[i].start
			long = append(long, &function{Function: f, at: span{start + at.start, start + at.end}, tokens: ids})
		}
		slices.SortStableFunc(long[first:], func(a, b *function) int {
			return cmp.Or(cmp.Compare(a.FirstLine, b.FirstLine), cmp.Compare(a.Column, b.Column))
		})
	}
	return long
}

// spanOf goes from the start of the function until its last line ends.
func spanOf(tokens []token, f format.Function) span {
	start, _ := slices.BinarySearchFunc(tokens, f, func(t token, f format.Function) int {
		return cmp.Or(cmp.Compare(t.firstLine, f.FirstLine), cmp.Compare(t.column, f.Column))
	})
	end, _ := slices.BinarySearchFunc(tokens, f.LastLine+1, func(t token, line int) int { return cmp.Compare(t.firstLine, line) })
	return span{start, max(start, end)}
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
func (f *function) rarest(least percent) []int {
	return f.ranks[:len(f.ranks)-least.of(len(f.ranks))+1]
}

// matchesIn gives all similar functions.
func matchesIn(all []*function, least percent) matches {
	having := map[int][]int{} // by rank, the functions that have it among their rarest. Shortest first
	for _, i := range inOrderOf(len(all), func(i int) int { return len(all[i].tokens) }) {
		for _, r := range all[i].rarest(least) {
			having[r] = append(having[r], i)
		}
	}
	shorter := make(matches, len(all)) // each pair is only here for one of them
	var work errgroup.Group
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i := range all {
		work.Go(func() error {
			shorter[i] = similarTo(all, i, having, least)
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
func similarTo(all []*function, i int, having map[int][]int, least percent) []match {
	var found []match
	f := all[i]
	need := least.of(len(f.tokens))
	var where map[int][]uint64 // made when it's needed, as most functions are like no other
	for _, j := range candidates(all, i, having, least) {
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
func candidates(all []*function, i int, having map[int][]int, least percent) []int {
	var found []int
	tokens := len(all[i].tokens)
	seen := map[int]bool{}
	for _, r := range all[i].rarest(least) {
		others := having[r]
		first, _ := slices.BinarySearchFunc(others, least.of(tokens), func(j, need int) int { return cmp.Compare(len(all[j].tokens), need) })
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

// copiedPart is the part of a function that is in a place of a copy.
type copiedPart struct {
	tokens []int
	in     *member
}

// addCopies finds the copies that at least half of each function is in.
func (c *corpus) addCopies(all []*function, copied [][]*member) {
	byFile := map[int][]*member{}
	for _, places := range copied {
		for _, m := range places {
			byFile[c.file(m.start)] = append(byFile[c.file(m.start)], m)
		}
	}
	for _, f := range all {
		for _, m := range byFile[c.file(f.at.start)] {
			if f.at.mostlyIn(m.span) {
				first, end := max(f.at.start, m.start)-f.at.start, min(f.at.end, m.end)-f.at.start
				f.copies = append(f.copies, copiedPart{f.tokens[first:end], m})
			}
		}
	}
}

// areCopies says if at least half of each function is the same part of a copy. Then a change anywhere in them must list the copy, so what is
// near it gets larger.
func areCopies(a, b *function) bool {
	half := (max(a.at.length(), b.at.length()) + 1) / 2
	for _, x := range a.copies {
		for _, y := range b.copies {
			if x.in.group == y.in.group && x.in != y.in && haveInCommon(x.tokens, y.tokens, half) {
				x.in.add(a.at)
				y.in.add(b.at)
				return true
			}
		}
	}
	return false
}

// haveInCommon says if so many tokens in a row are the same in both, wherever they start. A place of a copy can have only the end of it, and
// one function can be inside another, so the two don't have to start with the same token.
func haveInCommon(a, b []int, count int) bool {
	for i := count - 1; i < len(a); i += count { // so many in a row always have one of these
		for j := range b {
			if a[i] == b[j] && equalAround(a, b, i, j) >= count {
				return true
			}
		}
	}
	return false
}

// equalAround is how many tokens in a row are equal, with those at i and j among them.
func equalAround(a, b []int, i, j int) int {
	before, after := 0, 0
	for before < min(i, j) && a[i-before-1] == b[j-before-1] {
		before++
	}
	for after < min(len(a)-i, len(b)-j) && a[i+after] == b[j+after] {
		after++
	}
	return before + after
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
func problemsOf(all []*function, similar matches, least percent) []format.Problem {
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
		p := format.Problem{Rule: format.Similar, Value: similar.highest(members), Limit: int(least), Linter: "pejla"}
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
