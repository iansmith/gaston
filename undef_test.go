package main

import (
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestUndefOption checks -U: it removes a macro, also a predefined one, and
// the -D and -U options apply in their order. The expected texts are what
// "gcc -E -P" prints; GASTON_CHECK_GCC=1 checks that again.
func TestUndefOption(t *testing.T) {
	const src = `#ifdef A
int a = A;
#endif
#ifdef B
int b = B;
#endif
#ifdef C
int c = C;
#endif
#ifdef __GNUC__
int gnuc;
#endif
#ifdef __STDC_HOSTED__
int hosted;
#endif
`
	tests := []struct{ args, want string }{
		{"", "int gnuc; int hosted;"},
		{"-DA -UA", "int gnuc; int hosted;"},
		{"-UA -DA", "int a = 1; int gnuc; int hosted;"},
		{"-DA=1 -UA -DA=2 -DB -U B -D C=3", "int a = 2; int c = 3; int gnuc; int hosted;"},
		{"-U__GNUC__ -U __STDC_HOSTED__ -UNOTDEFINED", ""},
		{"-D__STDC_HOSTED__=0 -U__STDC_HOSTED__ -UC -DC", "int c = 1; int gnuc;"},
		{"-c -UA -o out.o -DA=4 in.c -UB -DB=5", "int a = 4; int b = 5; int gnuc; int hosted;"},
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, tt := range tests {
		filtered, _, _, _ := filterArgs(strings.Fields(tt.args))
		var defines defineFlags
		fs := flag.NewFlagSet("gaston", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Var(&defines, "D", "")
		fs.Var(undefFlags{&defines}, "U", "")
		fs.Bool("c", false, "")
		fs.String("o", "", "")
		if err := fs.Parse(filtered); err != nil {
			t.Errorf("%q: %v", tt.args, err)
			continue
		}
		out, err := newPreprocessor(nil, defines).Preprocess(src, "test.c")
		if err != nil {
			t.Errorf("%q: %v", tt.args, err)
			continue
		}
		if got := oneLine(withoutMarkers(out)); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.args, got, tt.want)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			file := filepath.Join(t.TempDir(), "in.c")
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("gcc", append(macroArgs(defines), "-E", "-P", file)...)
			gcc, err := cmd.Output()
			if err != nil || oneLine(string(gcc)) != tt.want {
				t.Errorf("%q: gcc prints %q (%v), want %q", tt.args, gcc, err, tt.want)
			}
		}
	}
}
