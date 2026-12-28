package accept

import (
	"fmt"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"// pejla:accept copy; twin; or so":        "{[copy] twin; or so} true",
		"//pejla:accept copy;twin":                 "{[copy] twin} true",
		"/* pejla:accept copy; twin\n of b */":     "{[copy] twin\n of b} true",
		"/*pejla:accept copy*/":                    "{[copy] } true",
		"// pejla:accept copy":                     "{[copy] } true",
		"// pejla:accept copy , file-length; twin": "{[copy file-length] twin} true",
		"// pejla:accept copy twin":                "{[] } false",
		"// pejla:accept; twin":                    "{[] } false",
		"// pejla:accept":                          "{[] } false",
		"// pejla:accept copy,; twin":              "{[] } false",
		"// pejla:accepts copy; twin":              "{[] } false",
		"// see pejla:accept copy; twin":           "{[] } false",
		"//nolint:dupl // pejla:accept copy; twin": "{[] } false",
	} {
		c, ok := Parse(text)
		if got := fmt.Sprint(c, ok); got != want {
			t.Errorf("%s: got %s, want %s", text, got, want)
		}
	}
}
