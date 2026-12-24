package main

import (
	"bytes"
	"strings"
	"testing"
)

const sample = "# Constructs\n\ntext\n\n" +
	"| construct | musl | libc-test | first use | C or GCC | gaston | verdict |\n" +
	"|---|---|---|---|---|---|---|\n" +
	"| `volatile` | 3 | 1 | a.c:2 | every access happens | loads and stores are kept | implemented |\n" +
	"| `register in a block` | 0 | 0 |  | no address | no address | implemented |\n" +
	"| `__attribute__((mode(DI)))` | 0 | 0 |  | the type of that width | error | rejected |\n"

func TestTableRoundTrip(t *testing.T) {
	tab, err := parseTable("t.md", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(tab.format()); got != sample {
		t.Errorf("got\n%s\nwant\n%s", got, sample)
	}
	if len(tab.rows) != 3 || tab.rows[2].construct != "__attribute__((mode(DI)))" || tab.rows[2].verdict != rejected {
		t.Errorf("rows %+v", tab.rows)
	}
}

func TestTableErrors(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"| `x` | 1 | 0 | a.c:1 | m | g |\n", "columns"},
		{"| `x` | one | 0 | a.c:1 | m | g | implemented |\n", "invalid syntax"},
		{"| `x` | 1 | 0 | a.c:1 | m | g | fine |\n", "verdict"},
		{"| `volatile` | 1 | 0 | a.c:1 | m | g | implemented |\n", "second row"},
		{"more text\n", "text after the table"},
	} {
		_, err := parseTable("t.md", []byte(sample+tc.line))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v, want one with %q", tc.line, err, tc.want)
		}
	}
}

func TestTableFillAndReport(t *testing.T) {
	tab, err := parseTable("t.md", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	same := map[string]*stat{"volatile": {files: [corpora]int{3, 1}, first: use{"volatile", "a.c", 2}}}
	if tab.fill(same) {
		t.Error("fill reports a change where there is none")
	}
	var out bytes.Buffer
	if n := tab.report(&out, 5); n != 0 {
		t.Errorf("%d problems in a good table:\n%s", n, out.String())
	}

	stats := map[string]*stat{
		"volatile":                  {files: [corpora]int{4, 1}, first: use{"volatile", "a.c", 2}},
		"__attribute__((mode(DI)))": {files: [corpora]int{0, 2}, first: use{"", "t.c", 9}},
		"_Generic":                  {files: [corpora]int{1, 0}, first: use{"_Generic", "g.c", 7}},
	}
	if !tab.fill(stats) {
		t.Error("fill reports no change")
	}
	want := strings.Replace(sample, "| 3 | 1 |", "| 4 | 1 |", 1)
	want = strings.Replace(want, "| 0 | 0 |  | the type", "| 0 | 2 | t.c:9 | the type", 1)
	want += "| `_Generic` | 1 | 0 | g.c:7 |  |  | ? |\n"
	if got := string(tab.format()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	out.Reset()
	if n := tab.report(&out, 5); n != 2 {
		t.Errorf("%d problems, want 2", n)
	}
	for _, line := range []string{
		"__attribute__((mode(DI))) is rejected, and used (musl 0, libc-test 2, first t.c:9)",
		"_Generic is used and has no verdict (musl 1, libc-test 0, first g.c:7)",
		"5 sources, 4 constructs of which 3 used: 2 implemented, 0 ignored, 1 rejected, 0 wrong, 1 undecided",
	} {
		if !strings.Contains(out.String(), line+"\n") {
			t.Errorf("report lacks %q:\n%s", line, out.String())
		}
	}

	tab.rows[0].verdict = wrong
	tab.rows[1].gaston = ""
	out.Reset()
	if n := tab.report(&out, 5); n != 4 {
		t.Errorf("%d problems, want 4:\n%s", n, out.String())
	}
}
