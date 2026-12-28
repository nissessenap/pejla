package server

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/NissesSenap/pejla/internal/bubbles"
	"github.com/NissesSenap/pejla/internal/score"
)

const (
	mapSize    = 1000 // the width and height that the map is drawn in. The browser makes it fit
	mostOnMap  = 1000 // files. More are too small to see, and make the page slow
	outlined   = 5    // how many of the files to fix first stand out on the map
	labelFrom  = 75   // the radius of the smallest folder or file with its name on the map
	labelWidth = 13   // of one letter, about
	labelDown  = 8    // from the top of a folder, or the middle of a file
)

// scale is what the colours mean: each number is the lowest for the next colour. They are the same for all repos, so that
// two maps can be compared.
type scale struct {
	By, Name string // By is what the address says
	Lowest   []int
}

var scales = []scale{
	{"commits", "Commits", []int{1, 4, 12, 26, 52}}, // 12 is once a month, and 52 once a week
	{"problems", "Problems", []int{1, 2, 5, 10, 20}},
}

func (s scale) level(n int) int {
	level := 0
	for level < len(s.Lowest) && n >= s.Lowest[level] {
		level++
	}
	return level
}

// fileMap shows the files of a repo, or of one of its folders, as circles.
type fileMap struct {
	Size    int
	By      string
	Choices []link   // of scales
	Path    []link   // to the folders that this one is in, and itself
	Legend  []string // what each colour means
	Folders []spot
	Files   []spot
	Hidden  int // how many files there wasn't room for
}

type link struct{ Name, To string } // To is empty for where we are

type spot struct {
	bubbles.Circle
	Name                     string
	To                       string
	Label                    string // for the large ones
	LabelY                   float64
	Level                    int  // of the colour
	First                    bool // one of those to fix first
	Lines, Commits, Problems int
}

// mapOf gives nil if there are no files in the folder.
func mapOf(files []score.Measured, toFix []file, folder, by string) *fileMap {
	files = within(files, folder)
	if len(files) == 0 {
		return nil
	}
	chosen := scales[0]
	for _, s := range scales {
		if s.By == by {
			chosen = s
		}
	}
	m := &fileMap{Size: mapSize, By: chosen.By, Path: pathTo(folder, chosen.By), Legend: chosen.legend(), Hidden: max(0, len(files)-mostOnMap)}
	for _, s := range scales {
		choice := link{Name: s.Name}
		if s.By != chosen.By {
			choice.To = mapLink(folder, s.By)
		}
		m.Choices = append(m.Choices, choice)
	}
	files = files[:len(files)-m.Hidden]
	m.Files = spotsOf(files, toFix, chosen)
	m.draw()
	return m
}

func within(files []score.Measured, folder string) []score.Measured {
	if folder == "" {
		return files
	}
	var in []score.Measured
	for _, f := range files {
		if strings.HasPrefix(f.Name, folder+"/") {
			in = append(in, f)
		}
	}
	return in
}

// spotsOf gives the files, without their places on the map.
func spotsOf(files []score.Measured, toFix []file, colours scale) []spot {
	place := map[string]int{}
	for i, f := range toFix {
		place[f.Name] = i
	}
	spots := make([]spot, 0, len(files))
	for _, f := range files {
		s := spot{Name: f.Name, Lines: f.Lines, Commits: f.Commits}
		if i, ok := place[f.Name]; ok {
			s.To, s.Problems, s.First = "#"+toFix[i].ID, toFix[i].Problems, i < outlined && f.Commits > 0
		}
		s.Level = colours.level(s.Commits)
		if colours.By == "problems" {
			s.Level = colours.level(s.Problems)
		}
		spots = append(spots, s)
	}
	return spots
}

func (m *fileMap) draw() {
	files := make([]bubbles.File, len(m.Files))
	byName := map[string]*spot{}
	for i := range m.Files {
		f := &m.Files[i]
		files[i], byName[f.Name] = bubbles.File{Path: f.Name, Size: f.Lines}, f
	}
	root := bubbles.Draw(files, mapSize/2)
	var walk func(folder *bubbles.Bubble)
	walk = func(folder *bubbles.Bubble) {
		for _, b := range folder.Inside {
			if f := byName[b.Path]; f != nil {
				f.Circle = rounded(b.Circle)
				f.label(b.Y)
				continue
			}
			s := spot{Circle: rounded(b.Circle), Name: b.Path, To: mapLink(b.Path, m.By)}
			if len(b.Inside) > 1 { // otherwise the name of the file says enough
				s.label(b.Y - b.R)
			}
			m.Folders = append(m.Folders, s)
			walk(b)
		}
	}
	walk(root)
}

func (s *spot) label(y float64) {
	if s.R >= labelFrom {
		s.Label, s.LabelY = shortened(path.Base(s.Name), int(2*s.R/labelWidth)), tenth(y+labelDown)
	}
}

func rounded(c bubbles.Circle) bubbles.Circle {
	return bubbles.Circle{X: tenth(c.X), Y: tenth(c.Y), R: tenth(c.R)}
}

func shortened(name string, most int) string {
	letters := []rune(name)
	if len(letters) <= most {
		return name
	}
	return string(letters[:most-1]) + "…"
}

func (s scale) legend() []string {
	legend := []string{"0"}
	for i, from := range s.Lowest {
		switch {
		case i == len(s.Lowest)-1:
			legend = append(legend, fmt.Sprintf("%d or more", from))
		case s.Lowest[i+1] == from+1:
			legend = append(legend, fmt.Sprint(from))
		default:
			legend = append(legend, fmt.Sprintf("%d–%d", from, s.Lowest[i+1]-1))
		}
	}
	return legend
}

func pathTo(folder, by string) []link {
	if folder == "" {
		return nil
	}
	links := []link{{"All files", mapLink("", by)}}
	parts := strings.Split(folder, "/")
	for i, name := range parts {
		links = append(links, link{name, mapLink(strings.Join(parts[:i+1], "/"), by)})
	}
	links[len(links)-1].To = ""
	return links
}

func mapLink(folder, by string) string {
	return "?" + url.Values{"in": {folder}, "by": {by}}.Encode() + "#map"
}
