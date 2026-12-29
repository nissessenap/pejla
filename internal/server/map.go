package server

import (
	"cmp"
	"fmt"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/NissesSenap/pejla/internal/bubbles"
	"github.com/NissesSenap/pejla/internal/score"
)

const (
	mapSize    = 1000 // the width and height that the map is drawn in. The browser makes it fit
	mostOnMap  = 1000 // files. More are too small to see, and make the page slow
	numbered   = 5    // how many of the files to fix first have their number on the map
	labelFrom  = 75   // the radius of the smallest folder or file with its name on the map
	labelWidth = 13   // of one letter, about
	edge       = 20   // above and below the circles, with room for a name
	labelDown  = 8    // from the top of a folder, or the middle of a file
)

// scale is what the colours mean: each number is the lowest for the next colour. They are the same for all repos, so that
// two maps can be compared.
type scale struct {
	By, Name string // By is what the address says
	Says     string // about the colour of a file
	Lowest   []int
	Value    func(spot) int
	Legend   []string // if the numbers don't say enough
}

var scales = []scale{
	{
		By: "commits", Name: "Commits", Says: "how many commits it had in 12 months",
		Lowest: []int{1, 4, 12, 26, 52}, Value: func(s spot) int { return s.Commits }, // 12 is once a month, and 52 once a week
	},
	{
		By: "problems", Name: "Problems", Says: "how many problems it has that nobody accepted",
		Lowest: []int{1, 2, 5, 10, 20}, Value: func(s spot) int { return s.Problems },
	},
	{
		By: byPeople, Name: "People", Says: "how many people changed it in 12 months, and is strongest if only one did",
		Lowest: []int{1, 2, 3, 4}, Value: func(s spot) int { return fewness(s.People) }, Legend: []string{"Nobody", "4 or more", "3", "2", "Only 1"},
	},
}

const byPeople = "people"

// fewness is highest for one person, and 0 for nobody.
func fewness(people int) int {
	if people == 0 {
		return 0
	}
	return max(1, 5-people)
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
	frame
	by      string
	Says    string
	People  bool     // if the report could have names
	Choices []link   // of scales
	Path    []link   // to the folders that this one is in, and itself
	Legend  []string // what each colour means
	Folders []spot
	Files   []spot
	Hidden  int    // how many files there wasn't room for
	Direct  int    // how many of those are in this folder itself
	Others  []link // to the folders that the rest of those are in
}

type link struct{ Name, To string } // To is empty for where we are

type spot struct {
	bubbles.Circle
	Name                     string
	To                       string
	Label                    string // for the large ones
	LabelY                   float64
	Level                    int // of the colour
	Number                   int // among those to fix first, from 1, or 0 for the rest
	Lines, Commits, Problems int // of a file
	People                   int
	Score                    string // of a file
	value                    int    // what the colour shows
}

// view is what the address of a map says, and who changed the files.
type view struct {
	Repo       int64
	Folder, By string
	People     map[string]map[string]int // from store.People
	Names      bool                      // if the report could have any
}

// scales gives those that the report has numbers for.
func (v view) scales() []scale {
	return slices.DeleteFunc(slices.Clone(scales), func(s scale) bool { return s.By == byPeople && !v.Names })
}

// mapOf gives nil if there are no files in the folder.
func mapOf(files []score.Measured, toFix []score.File, v view) *fileMap {
	folder := v.Folder
	files = within(files, folder)
	if len(files) == 0 {
		return nil
	}
	chosen := scales[0]
	for _, s := range v.scales() {
		if s.By == v.By {
			chosen = s
		}
	}
	m := &fileMap{by: chosen.By, Says: chosen.Says, People: v.Names, Path: pathTo(folder, chosen.By), Legend: chosen.legend(), Hidden: max(0, len(files)-mostOnMap)}
	for _, s := range v.scales() {
		choice := link{Name: s.Name}
		if s.By != chosen.By {
			choice.To = mapLink(folder, s.By)
		}
		m.Choices = append(m.Choices, choice)
	}
	m.Files = spotsOf(files, toFix)
	for i := range m.Files {
		f := &m.Files[i]
		f.To, f.People = fileLink(v.Repo, f.Name), len(v.People[f.Name])
		f.value = chosen.Value(*f)
		f.Level = chosen.level(f.value)
	}
	m.hide(folder)
	m.draw()
	return m
}

// hide keeps the files that matter most for this map, if there are too many: those to fix first, and then those with the
// strongest colours. Their folders may not be on the map, so the page links to them.
func (m *fileMap) hide(folder string) {
	if m.Hidden == 0 {
		return
	}
	slices.SortStableFunc(m.Files, func(a, b spot) int { return cmp.Or(first(b)-first(a), b.value-a.value) })
	folders := map[string]bool{}
	for _, f := range m.Files[mostOnMap:] {
		start := 0
		if folder != "" {
			start = len(folder) + 1
		}
		if name, _, inFolder := strings.Cut(f.Name[start:], "/"); inFolder {
			folders[f.Name[:start]+name] = true
		} else {
			m.Direct++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(folders)) {
		m.Others = append(m.Others, link{name, mapLink(name, m.by)})
	}
	m.Files = m.Files[:mostOnMap]
}

func first(s spot) int {
	if s.Number > 0 {
		return 1
	}
	return 0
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

// numberOnMap is for the file in that place in the list of what to fix. Nobody changes some of them, so it isn't there to start.
func numberOnMap(place int, f score.File) int {
	if place >= numbered || f.Commits == 0 {
		return 0
	}
	return place + 1
}

// spotsOf gives the files, without their places on the map.
func spotsOf(files []score.Measured, toFix []score.File) []spot {
	numbers := map[string]int{}
	for i, f := range toFix {
		numbers[f.Name] = numberOnMap(i, f)
	}
	spots := make([]spot, 0, len(files))
	for _, f := range files {
		s := spot{Name: f.Name, Number: numbers[f.Name], Lines: f.Lines, Commits: f.Commits, Problems: f.Problems, Score: text(f.Score, true)}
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
	m.frame = frameOf(root)
	for b := range root.All() {
		if len(b.Inside) == 0 {
			f := byName[b.Path]
			f.Circle = rounded(b.Circle)
			f.label(b.Y, labelWidth)
			if f.Number > 0 {
				f.LabelY = tenth(b.Y + labelDown) // for the number
			}
			continue
		}
		s := spot{Circle: rounded(b.Circle), Name: b.Path, To: mapLink(b.Path, m.by)}
		if len(b.Inside) > 1 { // otherwise the name of the file says enough
			s.label(b.Y-b.R, labelWidth)
		}
		m.Folders = append(m.Folders, s)
	}
}

// frame is the part of the drawing that has something in it. It always has the full width.
type frame struct {
	Width       int
	Top, Height float64
}

func frameOf(root *bubbles.Bubble) frame {
	top, bottom := float64(mapSize), 0.0
	for _, b := range root.Inside {
		top, bottom = min(top, b.Y-b.R), max(bottom, b.Y+b.R)
	}
	return frame{mapSize, tenth(top - edge), tenth(bottom - top + 2*edge)}
}

func (s *spot) label(y float64, letter int) {
	if s.R >= labelFrom {
		s.Label, s.LabelY = shortened(path.Base(s.Name), int(2*s.R)/letter), tenth(y+labelDown)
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
	if s.Legend != nil {
		return s.Legend
	}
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

func fileLink(repo int64, name string) string {
	return fmt.Sprintf("/repos/%d/file?%s", repo, url.Values{"path": {name}}.Encode())
}
