package syntax

// Counting is what a language must say, so that branches and conditions are counted in the same way for all of them. How to count
// is described in docs/reference/counting-rules.md.
type Counting struct {
	Own      func(*Node) []*Node // the parts that don't belong to another function
	IsBranch func(*Node) bool
	IsLogic  func(*Node) bool // for a whole a && b
	IsCode   func(*Node) bool // for what Go would have in a function or a statement of its own, so not a part of the expression around it
}

// Branches gives how many there are in n, and n itself if it is one.
func (c Counting) Branches(n *Node) int {
	total := 0
	if c.IsBranch(n) {
		total++
	}
	for _, part := range c.Own(n) {
		total += c.Branches(part)
	}
	return total
}

// Conditional gives the most && and || in one expression, also in the arguments of a call, and the first line that has that many.
func (c Counting) Conditional(n *Node) (longest, line int) {
	_, longest, line = c.logicIn(n)
	return longest, line
}

// logicIn gives the signs in the expression that n is a part of, and the most in any expression inside n.
func (c Counting) logicIn(n *Node) (signs, longest, line int) {
	for _, part := range c.Own(n) {
		inside, most, at := c.logicIn(part)
		if !c.IsCode(part) {
			signs += inside
		}
		if most > longest {
			longest, line = most, at
		}
	}
	if c.IsLogic(n) {
		signs++
		if signs >= longest {
			longest, line = signs, n.FirstLine
		}
	}
	return signs, longest, line
}
