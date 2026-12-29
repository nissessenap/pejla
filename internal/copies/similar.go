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

// pair is two similar functions, as indexes. The first is less than the second.
type pair [2]int

func newPair(a, b int) pair { return pair{min(a, b), max(a, b)} }

// similar gives a problem for each group of functions that are similar to one of them. Those that are copies of each other
// already have a problem, so they are left out. The functions are by the name of their file.
func (c *corpus) similar(all []files.File, functions map[string][]format.Function, copied []format.Problem) []format.Problem {
	long := c.longFunctions(all, functions)
	rank(long, len(c.ids))
	found := pairsIn(long)
	same := newCopied(copied)
	for p := range found {
		a, b := long[p[0]], long[p[1]]
		if a.contains(b) || b.contains(a) || same.both(a, b) {
			delete(found, p)
		}
	}
	return problemsOf(long, withoutInner(long, found))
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

// pairsIn gives all similar functions, with how similar they are in percent.
func pairsIn(all []*function) map[pair]int {
	having := map[int][]int{} // by rank, the functions that have it among their rarest. Shortest first
	for _, i := range inOrderOf(len(all), func(i int) int { return len(all[i].tokens) }) {
		for _, r := range all[i].rarest() {
			having[r] = append(having[r], i)
		}
	}
	found := make([]map[int]int, len(all)) // for each function, those that are not longer
	var work errgroup.Group
	work.SetLimit(runtime.GOMAXPROCS(0))
	for i := range all {
		work.Go(func() error {
			found[i] = similarTo(all, i, having)
			return nil
		})
	}
	_ = work.Wait() // there are no errors
	pairs := map[pair]int{}
	for i, others := range found {
		for j, percent := range others {
			pairs[newPair(i, j)] = percent
		}
	}
	return pairs
}

// similarTo gives the functions that are similar to one, and not longer than it.
func similarTo(all []*function, i int, having map[int][]int) map[int]int {
	f, found := all[i], map[int]int{}
	need := enough(len(f.tokens))
	var where map[int][]uint64 // made when it's needed, as most functions are like no other
	tried := map[int]bool{i: true}
	for _, r := range f.rarest() {
		others := having[r]
		first, _ := slices.BinarySearchFunc(others, need, func(j, need int) int { return cmp.Compare(len(all[j].tokens), need) })
		for _, j := range others[first:] {
			if len(all[j].tokens) > len(f.tokens) {
				break
			}
			if tried[j] {
				continue
			}
			tried[j] = true
			if !shares(f.ranks, all[j].ranks, need) {
				continue
			}
			if where == nil {
				where = positions(f.tokens)
			}
			if n := inOrder(where, len(f.tokens), all[j].tokens); n >= need {
				found[j] = 100 * n / len(f.tokens)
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

// copied knows which copies are in a file.
type copied map[string][]copiedLines

type copiedLines struct{ problem, first, last int }

func newCopied(problems []format.Problem) copied {
	c := copied{}
	for i, p := range problems {
		for _, at := range p.Places {
			c[at.File] = append(c[at.File], copiedLines{i, at.FirstLine, at.LastLine})
		}
	}
	return c
}

// both says if at least half of each function is in the same copy.
func (c copied) both(a, b *function) bool {
	mostOf := func(f *function, l copiedLines) bool {
		return 2*(min(f.LastLine, l.last)-max(f.FirstLine, l.first)+1) >= f.LastLine-f.FirstLine+1
	}
	for _, in := range c[a.File] {
		if mostOf(a, in) && slices.ContainsFunc(c[b.File], func(l copiedLines) bool { return l.problem == in.problem && mostOf(b, l) }) {
			return true
		}
	}
	return false
}

// withoutInner leaves out functions inside two others that are similar too, as they are a part of the same problem.
func withoutInner(all []*function, pairs map[pair]int) map[pair]int {
	isInner := func(p pair) bool {
		firsts, seconds := around(all, p[0]), around(all, p[1])
		return slices.ContainsFunc(firsts, func(a int) bool {
			return slices.ContainsFunc(seconds, func(b int) bool {
				other := newPair(a, b)
				return other != p && pairs[other] > 0
			})
		})
	}
	outer := map[pair]int{}
	for p, percent := range pairs {
		if !isInner(p) {
			outer[p] = percent
		}
	}
	return outer
}

// around gives the function and those that it is inside. The functions are in order, so those are before it.
func around(all []*function, i int) []int {
	in := []int{i}
	for j := i - 1; j >= 0 && all[j].File == all[i].File; j-- {
		if all[j].contains(all[i]) {
			in = append(in, j)
		}
	}
	return in
}

// problemsOf starts with the function that is similar to most others, and makes a problem of it and all of those. Then it goes on with
// those that have no problem yet. So each function is in at least one problem, together with others that it is similar to, and a long
// row of functions, where the first and the last have nothing in common, is not one problem.
func problemsOf(all []*function, pairs map[pair]int) []format.Problem {
	similar := make([][]int, len(all))
	for p := range pairs {
		similar[p[0]] = append(similar[p[0]], p[1])
		similar[p[1]] = append(similar[p[1]], p[0])
	}
	order := inOrderOf(len(all), func(i int) int { return -len(similar[i]) })
	var problems []format.Problem
	listed := make([]bool, len(all))
	for _, i := range order {
		if listed[i] || len(similar[i]) == 0 {
			continue
		}
		p := format.Problem{Rule: format.Similar, Limit: leastSimilar, Linter: "pejla"}
		members := append([]int{i}, similar[i]...)
		slices.Sort(members)
		for _, j := range members {
			listed[j] = true
			p.Value = max(p.Value, pairs[newPair(i, j)]) // 0 for the first with itself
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
