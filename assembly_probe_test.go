package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDriverAssemblyProbe: -S with the output thrown away is a whole compile
// that writes nothing, which is how Kbuild's cc-option and others ask whether
// an option is taken:
//
//	$(CC) $(CFLAGS) <option> -S -o /dev/null -xc /dev/null
//
// The status is the compile's: an option that gaston refuses, and a source that
// it does not compile, say no. -S with any other output is an error.
func TestDriverAssemblyProbe(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"ok.c":     "int twice(int x) { return 2 * x; }\n",
		"syntax.c": "int f(void) { return 1 +; }\n",
		"check.c":  "int f(void) { return undeclared; }\n",
		// Refused by code generation only: the compile is a whole one.
		"generate.c": "struct big { long a[4]; };\n_Atomic struct big x;\nvoid f(struct big *p) { *p = x; }\n",
	})
	if err := os.Symlink(os.DevNull, filepath.Join(dir, "null")); err != nil {
		t.Fatal(err)
	}
	before := dirListing(t, dir)
	for _, tt := range []struct {
		args string
		ok   bool
		says string // in what gaston prints
		gcc  bool   // gcc gives the same answer
	}{
		// The probe, on nothing and on a file.
		{"-funsigned-char -S -o /dev/null -xc /dev/null", true, "", true},
		{"-std=gnu99 -Wall -Wshadow -S -o /dev/null -xc /dev/null", true, "", true},
		{"-fno-builtin-strlen -fomit-frame-pointer -ffunction-sections -fdata-sections -S -o /dev/null -xc /dev/null", true, "", true},
		{"-S -o /dev/null ok.c", true, "", true},
		{"-o /dev/null -S ok.c", true, "", true},
		{"-S -o null ok.c", true, "", true},
		{"-S -c -o /dev/null ok.c", true, "", true},
		// An option that is not taken fails it.
		{"-frobnicate -S -o /dev/null -xc /dev/null", false, "-frobnicate", true},
		{"-Wfrobnicate -S -o /dev/null -xc /dev/null", false, "-Wfrobnicate", true},
		{"--frobnicate -S -o /dev/null -xc /dev/null", false, "--frobnicate", true},
		{"-fsanitize=address -S -o /dev/null -xc /dev/null", false, "-fsanitize=address", false},
		{"-fsigned-char -S -o /dev/null -xc /dev/null", false, "-fsigned-char", false},
		// So does a source that does not compile, at any stage.
		{"-S -o /dev/null syntax.c", false, "syntax error", true},
		{"-S -o /dev/null check.c", false, "undeclared", true},
		{"-S -o /dev/null generate.c", false, "libatomic", false},
		{"-S -o /dev/null missing.c", false, "missing.c", true},
		{"-S -o /dev/null ok.c check.c", false, "", true},
		// Assembly text is not written.
		{"-S ok.c", false, "-S: not supported", false},
		{"-S -o ok.s ok.c", false, "-S: not supported", false},
		{"-S -o - ok.c", false, "-S: not supported", false},
		{"-S -c -o ok.o ok.c", false, "-S: not supported", false},
	} {
		args := strings.Fields(tt.args)
		got := runIn(t, dir, bin, args...)
		if (got.status == 0) != tt.ok || !strings.Contains(got.stderr, tt.says) {
			t.Errorf("%q: status %d, want ok=%v and %q:\n%s", tt.args, got.status, tt.ok, tt.says, got.stderr)
		}
		if tt.ok && got.stdout+got.stderr != "" {
			t.Errorf("%q: said %q %q", tt.args, got.stdout, got.stderr)
		}
		if after := dirListing(t, dir); after != before {
			t.Fatalf("%q: the directory changed:\n%s\nwas\n%s", tt.args, after, before)
		}
		if checkGcc() && tt.gcc {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status == 0) != tt.ok {
				t.Errorf("%q: gcc status %d: %s", tt.args, gcc.status, gcc.stderr)
			}
		}
	}
	// -E comes first, as with GCC.
	if got := runIn(t, dir, bin, "-S", "-E", "ok.c"); got.status != 0 || !strings.Contains(got.stdout, "twice") {
		t.Errorf("-S -E: status %d: %q %q", got.status, got.stdout, got.stderr)
	}
}

// dirListing names the files of a directory and their sizes.
func dirListing(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(e.Name() + " " + info.Mode().String() + " " + info.ModTime().String() + "\n")
	}
	return b.String()
}
