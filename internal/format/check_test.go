package format

import (
	"encoding/json"
	"strings"
	"testing"
)

// valid has one of each thing in docs/format.md.
const valid = `{
  "commit": "0123456789012345678901234567890123456789", "time": "2026-12-27T20:43:51Z",
  "report": {
    "format": 7,
    "linters": [{"name": "revive", "version": "1.18.0"}],
    "functions": [
      {"file": "a.go", "name": "(*Server).Start", "parameters": ["string"], "first_line": 10, "column": 1, "last_line": 95,
       "values": {"complexity": 23, "cognitive": 31, "nesting": 4, "arguments": 1, "length": 84, "conditional": 0}, "commits": 7},
      {"file": "a.go", "name": "", "parameters": [], "first_line": 10, "column": 20, "last_line": 12, "values": {}}
    ],
    "problems": [
      {"rule": "nesting", "value": 4, "limit": 4, "linter": "revive",
       "places": [{"file": "a.go", "function": "(*Server).Start", "first_line": 10, "column": 1, "last_line": 95, "line": 61}]},
      {"rule": "file-length", "value": 1240, "limit": 1000, "linter": "revive",
       "places": [{"file": "b.go", "first_line": 1, "column": 1, "last_line": 1240, "accepted": {"reason": "<b>why</b>", "general": false}}]},
      {"rule": "copy", "value": 19, "limit": 10, "linter": "pejla",
       "places": [{"file": "a.go", "first_line": 3, "column": 9, "last_line": 21}, {"file": "c/d.go", "first_line": 40, "column": 9, "last_line": 58}]},
      {"rule": "arguments", "value": 5, "limit": 5, "linter": "pejla",
       "places": [{"file": "a.go", "function": "", "first_line": 10, "column": 20, "last_line": 12}]}
    ],
    "skipped": [{"file": "api.pb.go", "reason": "generated"}],
    "limits": [
      {"rule": "length", "language": "Go", "value": 100, "default": 80},
      {"rule": "length", "language": "Python", "value": 100, "default": 70},
      {"rule": "copy", "value": 20, "default": 10}
    ]
  },
  "people": [{"file": "a.go", "commits": {"Ada": 3}}, {"file": "c/d.go", "commits": {"Bo": 1}}],
  "together": [{"files": ["a.go", "b.go"], "commits": 4}, {"files": ["a.go", "c/d.go"], "commits": 3}],
  "churn": [{"file": "a.go", "commits": {"2026-11": 9, "2026-12": 4}}, {"file": "c/d.go", "commits": {"2026-12": 1}}]
}`

func TestParse(t *testing.T) {
	document, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Report.Problems) != 4 || document.Churn[0].Commits["2026-11"] != 9 {
		t.Errorf("got %+v", document)
	}
	text, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte(string(text))); err != nil {
		t.Errorf("can't read what it wrote: %v", err)
	}
}

// A function without a name is not the same as no function.
func TestFunctionWithoutName(t *testing.T) {
	for function, want := range map[*string]string{nil: `{"file":""`, new(""): `{"file":"","function":""`} {
		text, err := json.Marshal(Place{Function: function})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(text), want+`,"first_line"`) {
			t.Errorf("got %s, want %s", text, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, c := range []struct{ old, new, want string }{
		{valid, "", ""},
		{valid, valid + valid, "after top-level value"},
		{valid, "null", "null is not allowed"},
		{valid, "{}", "commit"},
		{`"parameters": []`, `"parameters": null`, "null is not allowed"},
		{`["string"]`, `["string"` + strings.Repeat(`,""`, maxTokens) + `]`, "too many"},
		{`"api.pb.go"`, `"` + strings.Repeat("a", maxPath+1) + `"`, "is longer than"},
		{`"2026-11": 9`, `"2026-11": 3000000000`, `"2026-11"`},
		{`"commit"`, `"code": "x", "commit"`, `unknown field "code"`},
		{`"rule": "copy"`, `"message": "x", "rule": "copy"`, `unknown field "message"`},
		{`"format": 7`, `"format": 8, "new": 1`, "Use the same version"},
		{`"format": 7`, `"format": 6`, "Use the same version"},
		{`"0123`, `"X123`, "ID of a commit"},
		{`"0123456789`, `"`, "ID of a commit"},
		{`"time": "2026-12-27T20:43:51Z",`, "", "time is missing"},
		{`"churn": [`, `"churn": null, "x": [`, "null is not allowed"},
		{`["a.go", "b.go"]`, `["b.go", "a.go"]`, "not two files in order"},
		{`["a.go", "b.go"]`, `["a.go", "a.go"]`, "not two files in order"},
		{`["a.go", "b.go"]`, `["a.go"]`, "not two files in order"},
		{`["a.go", "b.go"]`, `["a.go", "c/d.go"]`, "twice"},
		{`["a.go", "b.go"]`, `["a.go", "x.go"]`, "not in the report"},
		{`"commits": 7}`, `"commits": -1}`, "-1 commits"},
		{`"commits": 4}`, `"commits": 2}`, "2 commits"},
		{`"commits": 4}`, `"commits": 4}` + strings.Repeat(`, {"files": ["a.go", "b.go"], "commits": 4}`, MostTogether), "at most 1000"},
		{`"linters": [{"name": "revive", "version": "1.18.0"}],`, "", "is missing"},
		{`"skipped": [{"file": "api.pb.go", "reason": "generated"}]`, `"skipped": null`, "null is not allowed"},
		{`"reason": "generated"`, `"reason": "broken"`, "not complete"},
		{`"reason": "generated"`, `"reason": "why not"`, "unknown reason"},
		{`"api.pb.go"`, `"../api.pb.go"`, "not a path"},
		{`"api.pb.go"`, `"/api.pb.go"`, "not a path"},
		{`"api.pb.go"`, `""`, "not a path"},
		{`"api.pb.go"`, `"a\u0000.go"`, "zero byte"},
		{`<b>why</b>`, `\u0000`, "zero byte"},
		{`"version": "1.18.0"`, `"version": "\u0000"`, "not a linter"},
		{`"name": "revive"`, `"name": "func main() {}"`, "not a linter"},
		{`"linter": "pejla"`, `"linter": "x := 1"`, "not a linter"},
		{`"linter": "pejla"`, `"linter": ""`, "not a linter"},
		{valid, `{"report":{"functions":[` + strings.Repeat("{},", maxObjects) + `{}]}}`, "too many"},
		{`["string"]`, `["\u0000"]`, "zero byte"},
		{`"parameters": [], `, "", "has no parameters or values"},
		{`, "values": {}}`, "}", "has no parameters or values"},
		{`"conditional": 0`, `"conditional": -1`, "below 0"},
		{`"conditional": 0`, `"copy": 0`, "unknown value"},
		{`"column": 20`, `"column": 1`, "two functions"},
		{`"column": 20`, `"column": 0`, "wrong lines"},
		{`"last_line": 12`, `"last_line": 9`, "wrong lines"},
		{`"rule": "copy"`, `"rule": "ugly"`, "unknown rule"},
		{`"rule": "copy"`, `"rule": "length"`, "2 places"},
		{`"rule": "nesting"`, `"rule": "copy"`, "1 places"},
		{`"rule": "nesting"`, `"rule": "similar"`, "1 places"},
		{`"value": 4,`, `"value": 3,`, "value 3 and limit 4"},
		{`"value": 4, "limit": 4`, `"value": 4, "limit": 0`, "limit 0"},
		{`"line": 61`, `"line": 96`, "outside the place"},
		{`"function": "(*Server).Start"`, `"function": "other"`, "not in the list"},
		{`"file": "a.go", "function"`, `"file": "b.go", "function"`, "not in the list"},
		{`"function": "", "first_line": 10, "column": 20`, `"function": "", "first_line": 10, "column": 21`, "not in the list"},
		{`{"file": "c/d.go", "commits"`, `{"file": "a.go", "commits"`, "twice"},
		{`{"file": "c/d.go", "commits"`, `{"file": "api.pb.go", "commits"`, "not in the report"},
		{`{"file": "c/d.go", "commits": {"Bo"`, `{"file": "a.go", "commits": {"Bo"`, "people has"},
		{`{"file": "c/d.go", "commits": {"Bo"`, `{"file": "api.pb.go", "commits": {"Bo"`, "not in the report"},
		{`"Ada": 3`, `"": 3`, "0 bytes"},
		{`"Ada": 3`, `"` + strings.Repeat("a", 201) + `": 3`, "201 bytes"},
		{`"Ada": 3`, `"Ada ada@example.com": 3`, "email address"},
		{`"Ada": 3`, `"Ada": 0`, "0 commits"},
		{`"Ada": 3`, `"A\u0000": 3`, "zero byte"},
		{`"2026-11": 9`, `"2026-13": 9`, `"2026-13"`},
		{`"2026-11": 9`, `"2026-11": 0`, `"2026-11"`},
	} {
		text := strings.Replace(valid, c.old, c.new, 1)
		if text == valid {
			t.Fatalf("%q is not in the text", c.old)
		}
		if document, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s -> %s: got %v, want %q (%v)", c.old[:min(len(c.old), 60)], c.new[:min(len(c.new), 60)], err, c.want, document != nil)
		}
	}
	document, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	document.Churn = nil
	if document.Check() == nil {
		t.Error("no error without churn")
	}
}

func TestParseLimitErrors(t *testing.T) {
	for _, c := range []struct{ old, new, want string }{
		{`"value": 100, "default": 80}`, `"value": 0, "default": 80}`, "is 0, and the default 80"},
		{`"value": 100, "default": 80}`, `"value": 100}`, "the default 0"},
		{`"rule": "length", "language": "Go"`, `"rule": "x := 1", "language": "Go"`, "unknown rule"},
		{`"rule": "length", "language": "Go"`, `"rule": "length"`, "can't be for the language"},
		{`"rule": "length", "language": "Go"`, `"rule": "length", "language": "Pascal"`, "can't be for the language"},
		{`"rule": "length", "language": "Go"`, `"rule": "length", "language": "Python"`, "length twice"},
		{`{"rule": "copy", "value": 20`, `{"rule": "copy", "language": "Go", "value": 20`, "can't be for the language"},
	} {
		text := strings.Replace(valid, c.old, c.new, 1)
		if _, err := Parse([]byte(text)); text == valid || err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.new, err, c.want)
		}
	}
	document, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	document.Report.Limits = nil
	if err := document.Check(); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Errorf("no limits: got %v", err)
	}
}
