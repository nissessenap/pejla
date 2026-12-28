// Valid in Go 1.26, but not in 1.25.

package versions

import "iter"

type adder[A adder[A]] interface{ add(A) A }

// want sum: arguments 2, cognitive 3, complexity 3, length 6, nesting 2
func sum[A adder[A]](first A, rest ...A) A {
	for _, a := range rest {
		if a, ok := any(a).(A); ok {
			first = first.add(a)
		}
	}
	return first
}

type list[A any] = []A

// want pointers: arguments 2, cognitive 2, complexity 3, conditional 1, length 4, nesting 1
func pointers(a int, all list[int]) (*int, *bool) {
	if a > 0 {
		return new(a + min(a, 2)), new(len(all) > 1 && a > 2)
	}
	return new(3), new(false)
}

// want numbers: arguments 1, cognitive 5, complexity 3, length 7, nesting 2
func numbers(limit int) iter.Seq2[int, *int] {
	return func(yield func(int, *int) bool) {
		for i := range limit {
			if !yield(i, new(i)) {
				return
			}
		}
	}
}

// want each: arguments 1, cognitive 4, complexity 4, conditional 1, length 7, nesting 2
func each(limit int) (total int) {
	for i, p := range numbers(limit) {
		if i > 0b11 || *p > 1_000 {
			clear(map[int]int{})
			total += *p
		}
	}
	return total
}
