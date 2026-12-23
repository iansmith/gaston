package main

import (
	"os"
	"strings"
	"testing"
)

// TestComplexIsRejected: a complex type is never taken for the real one, whose
// size and calling convention are others.
func TestComplexIsRejected(t *testing.T) {
	for _, src := range []string{
		"int a = sizeof(float _Complex);",
		"_Complex double z;",
		"double __complex__ z;",
		"typedef float _Complex C;",
		"double f(double _Complex z);",
		"double f(double *p) { return __real__ *p; }",
		"double f(double *p) { return __imag__ *p; }",
		"int a = sizeof 1.0fi;",
		"int a = sizeof 1.0if;",
		"int a = sizeof 1.0i;",
		"int a = sizeof 2j;",
		"int a = sizeof 2iL;",
	} {
		if msg := compileError(t, src); !strings.Contains(msg, "is not supported") {
			t.Errorf("%s\n\tgot %q", src, msg)
		}
	}
	for _, name := range []string{"complex_qualifier", "complex_macro_alias"} {
		src, err := os.ReadFile("testdata/" + name + ".c")
		if err != nil {
			t.Fatal(err)
		}
		text, err := newPreprocessor(nil, nil).Preprocess(string(src), name+".c")
		if err != nil {
			t.Fatal(err)
		}
		if msg := compileError(t, text); !strings.Contains(msg, "_Complex is not supported") {
			t.Errorf("%s: got %q", name, msg)
		}
	}
}
