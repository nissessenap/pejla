package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/NissesSenap/pejla/internal/files"
	"github.com/NissesSenap/pejla/internal/format"
)

// numbered has a function in each file, with the name of the file. Every tenth can't be read, and every tenth is generated.
var numbered = Language{
	Parser: "test", Version: "1",
	Generated: func(code []byte) bool { return code[len(code)-1] == '1' },
	Read: func(file files.File) (*File, error) {
		if file.Code[len(file.Code)-1] == '2' {
			return nil, errors.New("broken")
		}
		return &File{Functions: []Function{{Function: format.Function{Name: string(file.Code)}}}}, nil
	},
}

func manyFiles() []files.File {
	var all []files.File
	for i := range 100 {
		all = append(all, files.File{Name: fmt.Sprint(i), Code: []byte(fmt.Sprint(i))})
	}
	return all
}

// The files are read at the same time, but must be in the report in the order that they came.
func TestOrder(t *testing.T) {
	report, broken, err := numbered.Measure(t.Context(), manyFiles(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var functions, skipped []string
	for _, f := range report.Functions {
		functions = append(functions, f.File+" "+f.Name)
	}
	for _, s := range report.Skipped {
		skipped = append(skipped, s.File)
	}
	var wantFunctions, wantSkipped []string
	for i := range 100 {
		switch i % 10 {
		case 1:
			wantSkipped = append(wantSkipped, fmt.Sprint(i))
		case 2: // broken
		default:
			wantFunctions = append(wantFunctions, fmt.Sprintf("%d %d", i, i))
		}
	}
	if !slices.Equal(functions, wantFunctions) {
		t.Errorf("functions: %q", functions)
	}
	if !slices.Equal(skipped, wantSkipped) {
		t.Errorf("skipped: %q", skipped)
	}
	if len(broken) != 10 || broken["12"] == nil {
		t.Errorf("broken: %v", broken)
	}
}

func TestStopped(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, _, err := numbered.Measure(ctx, manyFiles(), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
