// Valid in Go 1.27, but not in 1.26.

package versions

type box[A any] struct{ value A }

type base struct{ id int }

type item struct {
	base
	name string
}

// A method with type parameters of its own.
// want (*box).convert: arguments 2, cognitive 2, complexity 3, length 8, nesting 1
func (b *box[A]) convert[B any, C ~[]B](to func(A) B, more ...B) C {
	if b == nil {
		return nil
	}
	all := C{to(b.value)}
	for _, m := range more {
		all = append(all, m)
	}
	return all
}

// want (item).pick: arguments 3, cognitive 1, complexity 2, length 4, nesting 1
func (item) pick[T any](first bool, a, b T) T {
	if first {
		return a
	}
	return b
}

// want promoted: arguments 1, cognitive 2, complexity 3, conditional 1, length 4, nesting 1
func promoted(id int) item {
	if id > 0 && id < 10 {
		return item{id: id, name: item{}.pick[string](true, "a", "b")}
	}
	return item{id: id}
}

// want identity: arguments 1, complexity 1
func identity[T any](a T) T { return a }

// want inferred: arguments 1, cognitive 2, complexity 2, length 5, nesting 1
func inferred(double bool) func(int) int {
	all := []func(int) int{identity}
	if double {
		return func(a int) int { return all[0](a) * 2 }
	}
	return (func(int) int)(identity)
}
