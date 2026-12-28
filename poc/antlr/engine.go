package main

// The shared part: it knows nothing about any language. An adapter for each language says what each node means.

type node struct {
	fn    *function // starts a function of its own
	adds  int       // to complexity
	level bool      // what is inside is one level deeper
	flat  bool      // as deep as the block it is in, such as the condition of an if
	reset bool      // nesting starts from 0 again
	logic bool      // && or ||
	apart bool      // not a part of the expression around it
	joins bool      // a function that also counts in the one around it, as in ruff
	in    []*node
}

type function struct {
	Name                string
	First, Column, Last int
	Arguments, Length   int // -1 if not measured
	Complexity          int
	Nesting             int
	Conditional         int
}

func measureAll(root *node) (all []*function) {
	if f := root.fn; f != nil {
		f.Complexity = 1 + complexity(root)
		f.Nesting = nesting(root, 0)
		f.Conditional = conditional(root)
		all = append(all, f)
	}
	for _, c := range root.in {
		all = append(all, measureAll(c)...)
	}
	return all
}

func own(n *node, visit func(*node)) {
	for _, c := range n.in {
		if c.fn == nil || c.joins {
			visit(c)
		}
	}
}

func complexity(n *node) (sum int) {
	own(n, func(c *node) { sum += c.adds + complexity(c) })
	return sum
}

func nesting(n *node, depth int) (deepest int) {
	deepest = depth
	own(n, func(c *node) {
		at := depth
		if n.level && c.flat {
			at--
		}
		if c.reset {
			at = 0
		}
		if c.level {
			at++
		}
		deepest = max(deepest, nesting(c, at))
	})
	return deepest
}

func conditional(n *node) (most int) {
	own(n, func(c *node) {
		if c.logic {
			most = max(most, signs(c))
		}
		most = max(most, conditional(c))
	})
	return most
}

func signs(n *node) (sum int) {
	if n.logic {
		sum = 1
	}
	own(n, func(c *node) {
		if !c.apart {
			sum += signs(c)
		}
	})
	return sum
}
