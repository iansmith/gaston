package main

import "testing"

// TestScalarBracesWarning: gcc warns by default about braces around a scalar
// inside an initializer, which gaston took without a word.
func TestScalarBracesWarning(t *testing.T) {
	checkGccWarnings(t, "warn_scalar_braces")
	checkSeverities(t, []sevTest{
		{ok, "int xa[2] = {{1}, 2};", true}, // not one of ISO C's: no error with -pedantic-errors
		{ok, "int xa = {{1}}; (void)xa;", false},
	})
}
