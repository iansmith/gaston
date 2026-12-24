package main

import "testing"

// TestReturnLocalAddressWarning: gcc warns by default of a function that
// returns the address of its own variable, parameter or label, which gaston
// did not.
func TestReturnLocalAddressWarning(t *testing.T) {
	checkGccWarnings(t, "warn_local_addr")
	checkWarningClass(t, "return-local-addr", "function returns address of local variable", "int *f(void) { int l; return &l; }")
}
