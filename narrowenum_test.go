package main

import "testing"

// TestNarrowEnumBitFieldWarning: gcc warns by default of a bit-field that has
// fewer bits than a constant of its enumerated type needs. No option turns
// that off but -w. gaston did not warn.
func TestNarrowEnumBitFieldWarning(t *testing.T) {
	checkGccWarnings(t, "warn_narrow_enum")
}
