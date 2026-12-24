package main

import "testing"

// TestTypeofFunctionAttributes: "extern __typeof__(f) g" declares a function,
// and what an attribute there says about a function holds. gaston took g for
// a variable while it parsed the declaration: an alignment was lost, a
// constructor or destructor was ignored with a warning, and "copy(f)",
// the usual attribute of such a declaration, copied nothing: a declaration
// of a different kind.
func TestTypeofFunctionAttributes(t *testing.T) {
	checkGccProgram(t, "testdata/typeof_func_attrs.want", "testdata/typeof_func_attrs.c")
	checkGccWarnings(t, "warn_typeof_func_attrs")
}
