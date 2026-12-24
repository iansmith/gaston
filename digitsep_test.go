package main

import "testing"

// TestJoinDigits has gcc 13's message for every place that a separator may be
// wrong in.
func TestJoinDigits(t *testing.T) {
	const (
		adjacent = "adjacent digit separators"
		base     = "digit separator after base indicator"
		point    = "digit separator adjacent to decimal point"
		exponent = "digit separator adjacent to exponent"
		outside  = "digit separator outside digit sequence"
	)
	for _, tt := range []struct{ number, joined, msg string }{
		{"10", "10", ""}, {"1'0", "10", ""}, {"0'17", "017", ""}, {"0xf'f", "0xff", ""}, {"0b1'0", "0b10", ""},
		{"1'000.000'5e-1'0L", "1000.0005e-10L", ""}, {"0x1.8'0p1'0", "0x1.80p10", ""},
		{"1''0", "10", adjacent}, {"0x'1", "0x1", base}, {"0b'1", "0b1", base}, {"1.'5", "1.5", point},
		{"1e'5", "1e5", exponent}, {"1'e5", "1e5", exponent}, {"1e+'1", "1e+1", exponent},
		{"0x1'p3", "0x1p3", exponent}, {"0x1p'3", "0x1p3", exponent},
		{"1'u", "1u", outside}, {"1'0'u", "10u", outside}, {"1.0'f", "1.0f", outside}, {"1'_0", "1_0", outside},
	} {
		if joined, msg := joinDigits(tt.number); joined != tt.joined || msg != tt.msg {
			t.Errorf("%s: %s, %q", tt.number, joined, msg)
		}
	}
}
