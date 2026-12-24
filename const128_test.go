package main

import "testing"

// TestInit128Convert: a static object of 128 bits is initialized with its
// initializer's value converted from the initializer's own type, all 128 bits
// of it. gcc wrote the .want.
func TestInit128Convert(t *testing.T) {
	checkGccProgram(t, "testdata/init128_convert.want", "testdata/complex/io.c", "testdata/init128_convert.c")
}
