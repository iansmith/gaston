package main

import (
	"strings"
	"testing"
)

// TestEnumValues: an enumeration constant above LONG_MAX is a value of
// unsigned long, as is the type of its enum, and inside the definition of the
// enum a constant beyond int has the type of its expression. gaston made
// "enum { A = 18446744073709551615u }" an enum of 4 bytes with A == -1, and
// had every constant in int up to the "}".
func TestEnumValues(t *testing.T) {
	checkGccProgram(t, "testdata/enum_values.want", "testdata/enum_values.c")
}

// TestEnumValueLimits: which values GNU C has, and that ISO C has those of
// int only.
func TestEnumValueLimits(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "enum xe { XA = 2147483647, XB = -2147483647 - 1, XC = 5UL, XD = (_Bool)1 };", true},
		{ifPedantic, "enum xe { XA = 2147483648 };", true},
		{ifPedantic, "enum xe { XA = 2147483647, XB };", true},
		{ifPedantic, "enum xe { XA = 18446744073709551615u };", true},
		{ifPedantic, "enum xe { XA = 9223372036854775808u, XB, XC = 0 }; _Static_assert(XB > XA && sizeof(XC) == 8, \"\");", true},
		{ifPedantic, "enum xe { XA = 9223372036854775807, XB }; _Static_assert(XB > XA && XA > 0, \"\");", true},
		{ifPedantic, "enum xe { XA = 9223372036854775807, XB = -1 }; _Static_assert(XB < 0 && sizeof(enum xe) == 8, \"\");", true},
		{ifPedantic, "enum xe { XA = -1, XB = 18446744073709551615u }; _Static_assert(XA < 0 && XB > 0 && sizeof(enum xe) == 16, \"\");", true},
		{ifPedantic, "enum xe { XA = 18446744073709551615u } __attribute__((packed)); _Static_assert(sizeof(enum xe) == 8, \"\");", true},
	})
	// GCC has constants beyond 64 bits; gaston refuses them, where it used to
	// give this one the value 0.
	for _, tt := range []struct{ src, want string }{
		{"enum e { A = 18446744073709551615u, B };", "enumerator value outside the range of 'long unsigned int'"},
	} {
		if got := compileError(t, tt.src); !strings.Contains(got, tt.want) {
			t.Errorf("%s: error %q, want %q", tt.src, got, tt.want)
		}
	}
}
