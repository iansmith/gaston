package main

import (
	"os"
	"testing"
)

// TestVolatileAccess: an expression that names a volatile object reads it,
// also where nothing uses the value ("v;"), and each assignment writes it.
// The program counts the accesses by making them trap; access.want is what
// gcc's program prints, the same at every optimization level.
func TestVolatileAccess(t *testing.T) {
	requireProgRunner(t)
	want, err := os.ReadFile("testdata/musl_volatile/access.want")
	if err != nil {
		t.Fatal(err)
	}
	got := runOutput(t, linkMusl(t, compileForMusl(t, "testdata/musl_volatile/access.c")))
	if got != string(want) {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}
