package bubbles

import (
	"fmt"
	"math"
	"testing"
)

// check looks for circles that leave their folder, or that are on top of each other.
func check(t *testing.T, b *Bubble) {
	t.Helper()
	const little = 1e-6
	for i, in := range b.Inside {
		if math.Hypot(in.X-b.X, in.Y-b.Y)+in.R > b.R+little {
			t.Errorf("%s is not inside %q", in.Path, b.Path)
		}
		for _, other := range b.Inside[:i] {
			if math.Hypot(in.X-other.X, in.Y-other.Y) < in.R+other.R-little {
				t.Errorf("%s is on top of %s", in.Path, other.Path)
			}
		}
		check(t, in)
	}
}

func paths(b *Bubble) string {
	text := b.Path
	if len(b.Inside) > 0 {
		text += "("
		for _, in := range b.Inside {
			text += paths(in) + " "
		}
		text = text[:len(text)-1] + ")"
	}
	return text
}

func TestDraw(t *testing.T) {
	root := Draw([]File{{"a.go", 400}, {"cmd/x/main.go", 100}, {"cmd/x/y/deep.go", 1}, {"lib/lib.go", 50}}, 500)
	check(t, root)
	if got, want := paths(root), "(a.go cmd/x(cmd/x/main.go cmd/x/y(cmd/x/y/deep.go)) lib(lib/lib.go))"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if root.Circle != (Circle{500, 500, 500}) {
		t.Errorf("the root is %+v", root.Circle)
	}
	large, small := root.Inside[0], root.Inside[1].Inside[0]
	if ratio := large.R / small.R; math.Abs(ratio-2) > 1e-9 {
		t.Errorf("four times the lines should be twice as wide, not %v", ratio)
	}
}

func TestDrawFewFiles(t *testing.T) {
	for want, files := range map[string][]File{
		"(a.go)":           {{"a.go", 1}},
		"x/y(x/y/a.go)":    {{"x/y/a.go", 7}},
		"x(x/a.go x/b.go)": {{"x/b.go", 7}, {"x/a.go", 7}},
	} {
		root := Draw(files, 500)
		check(t, root)
		if got := paths(root); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// Many files in one folder must be quick to draw, and use most of the circle.
func TestDrawManyFiles(t *testing.T) {
	var files []File
	for i := range 1000 {
		files = append(files, File{fmt.Sprintf("d%d/%d.go", i%3, i), 1 + i*i%997})
	}
	root := Draw(files, 500)
	check(t, root)
	filled := 0.0
	for _, folder := range root.Inside {
		for _, f := range folder.Inside {
			filled += f.R * f.R
		}
	}
	if share := filled / (500 * 500); share < 0.35 {
		t.Errorf("the files only fill %.2f", share)
	}
}
