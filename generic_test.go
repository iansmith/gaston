package main

import "testing"

// TestGenericBitField: _Generic selects for a bit-field by the type gcc gives
// it, one of its own width. The expected output is gcc's.
func TestGenericBitField(t *testing.T) {
	checkGccProgram(t, "testdata/generic_bitfield.want", "testdata/generic_bitfield.c")
	// gcc: '_Generic' selector of type 'long int:40' is not compatible with
	// any association.
	checkRejected(t, []rejectedProgram{
		{"struct s { long g : 40; } v; int f(void) { return _Generic(v.g, long: 1, int: 2); }", "not compatible with any association"},
		{"struct s { unsigned a : 3; } v; int f(void) { return _Generic(v.a, unsigned: 1, int: 2); }", "not compatible with any association"},
	})
	checkAccepted(t, []string{
		"struct s { unsigned a : 3; long long l : 32; } v; int f(void) { return _Generic(v.a, default: 1) + _Generic(v.l, int: 2) + _Generic(v.a + 0, int: 3); }",
	})
}
