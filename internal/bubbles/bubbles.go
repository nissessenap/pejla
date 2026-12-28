// Package bubbles draws files as circles inside the circles of their folders.
package bubbles

import (
	"cmp"
	"iter"
	"math"
	"slices"
	"strings"
)

const (
	directions = 200   // how many ways out from the middle each circle tries
	steps      = 200   // for finding a small circle around others. More gives a smaller one
	gap        = 0.003 // of the width of a square with the area of all files
)

// Circle has its middle at X and Y.
type Circle struct{ X, Y, R float64 }

// File is one to draw. Its area is Size, which must be above 0.
type File struct {
	Path string
	Size int
}

// Bubble is a folder, or a file if it has nothing inside.
type Bubble struct {
	Circle
	Path   string // empty for the root
	Inside []*Bubble
}

// Draw puts the files in a circle with the given radius, and its middle there too. It gives the outermost folder that has more than one thing in it.
// Folders with only one folder in them are left out, as they would only be a ring around it.
func Draw(files []File, radius float64) *Bubble {
	root := &Bubble{}
	area := 0.0
	folders := map[string]*Bubble{"": root}
	for _, f := range files {
		parent := folderOf(folders, f.Path)
		parent.Inside = append(parent.Inside, &Bubble{Path: f.Path, Circle: Circle{R: math.Sqrt(float64(f.Size))}})
		area += float64(f.Size)
	}
	root = root.shorten()
	root.arrange(gap * math.Sqrt(area))
	root.place(radius, radius, radius/root.R)
	return root
}

// All gives everything inside, each folder before what is in it.
func (b *Bubble) All() iter.Seq[*Bubble] {
	return func(yield func(*Bubble) bool) { b.each(yield) }
}

func (b *Bubble) each(yield func(*Bubble) bool) bool {
	for _, in := range b.Inside {
		if !yield(in) || !in.each(yield) {
			return false
		}
	}
	return true
}

// folderOf gives the folder that the path is in, and adds those that are missing.
func folderOf(folders map[string]*Bubble, path string) *Bubble {
	name := path[:max(0, strings.LastIndex(path, "/"))]
	if folders[name] == nil {
		folders[name] = &Bubble{Path: name}
		parent := folderOf(folders, name)
		parent.Inside = append(parent.Inside, folders[name])
	}
	return folders[name]
}

func (b *Bubble) shorten() *Bubble {
	for len(b.Inside) == 1 && len(b.Inside[0].Inside) > 0 {
		b = b.Inside[0]
	}
	for i, in := range b.Inside {
		b.Inside[i] = in.shorten()
	}
	return b
}

// arrange gives a folder its size, and all in it a place that counts from the middle of the folder.
func (b *Bubble) arrange(gap float64) {
	if len(b.Inside) == 0 {
		return
	}
	for _, in := range b.Inside {
		in.arrange(gap)
	}
	slices.SortFunc(b.Inside, func(a, b *Bubble) int { return cmp.Or(cmp.Compare(b.R, a.R), strings.Compare(a.Path, b.Path)) })
	circles := make([]Circle, len(b.Inside))
	for i, in := range b.Inside {
		circles[i].R = in.R + gap
	}
	pack(circles)
	around := enclose(circles)
	for i, in := range b.Inside {
		in.X, in.Y = circles[i].X-around.X, circles[i].Y-around.Y
	}
	b.R = around.R + gap
}

// place turns that into places on the whole drawing.
func (b *Bubble) place(x, y, scale float64) {
	b.X, b.Y, b.R = x, y, b.R*scale
	for _, in := range b.Inside {
		in.place(x+in.X*scale, y+in.Y*scale, scale)
	}
}

// pack moves each circle as close to the middle as it can be without touching those before it. It looks for that in some
// directions only, which is simple and tight enough. The largest should come first.
func pack(circles []Circle) {
	for i := range circles {
		c := &circles[i]
		nearest := math.Inf(1)
		for d := range directions {
			var to direction
			to.y, to.x = math.Sincos(2 * math.Pi * float64(d) / directions)
			if out := wayOut(circles[:i], c.R, to, nearest); out < nearest {
				nearest, c.X, c.Y = out, out*to.x, out*to.y
			}
		}
	}
}

// direction is one step from the middle.
type direction struct{ x, y float64 }

// wayOut is how far from the middle a circle must be in one direction, to be outside all of the others. It stops looking when
// that is at least as far as enough. The last of the others are the farthest out, so it starts with them.
func wayOut(others []Circle, r float64, to direction, enough float64) float64 {
	out := 0.0
	for i := len(others) - 1; i >= 0 && out < enough; i-- {
		o := others[i]
		along, beside, apart := o.X*to.x+o.Y*to.y, o.Y*to.x-o.X*to.y, o.R+r
		if math.Abs(beside) < apart {
			out = max(out, along+math.Sqrt(apart*apart-beside*beside))
		}
	}
	return out
}

// enclose gives a circle around all of the others. It is not always the smallest, but close to it: the middle moves towards
// what is farthest away, by less each time.
func enclose(circles []Circle) Circle {
	best := Circle{R: math.Inf(1)}
	x, y := circles[0].X, circles[0].Y
	for step := range steps {
		var farthest Circle
		reach := -1.0
		for _, c := range circles {
			if r := math.Hypot(c.X-x, c.Y-y) + c.R; r > reach {
				farthest, reach = c, r
			}
		}
		if reach < best.R {
			best = Circle{x, y, reach}
		}
		move := (1 - farthest.R/reach) / float64(step+2)
		x, y = x+(farthest.X-x)*move, y+(farthest.Y-y)*move
	}
	return best
}
