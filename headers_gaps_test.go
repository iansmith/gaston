package main

// What the default runtime does not have of C11 and of wide characters, so that
// none of it changes unnoticed. Each is a matter of libgastonc.a's sources: a
// header alone would declare what does not link.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The archive has no threads. It says so, as C11 6.10.8.3 has it, and has no
// <threads.h>.
func TestDefaultRuntimeHasNoThreads(t *testing.T) {
	defined := archiveFunctions(t)
	for _, name := range []string{"thrd_create", "mtx_init", "cnd_init", "tss_create", "call_once", "pthread_create"} {
		if defined[name] {
			t.Errorf("the archive has %s now: <threads.h> and __STDC_NO_THREADS__ need another look", name)
		}
	}
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"says.c":    "#ifndef __STDC_NO_THREADS__\n#error not said\n#endif\n",
		"silent.c":  "#ifdef __STDC_NO_THREADS__\n#error said\n#endif\n",
		"include.c": "#include <threads.h>\n",
	})
	for _, tt := range []struct {
		args string
		ok   bool
	}{
		{"-c says.c", true},
		{"-std=c11 -c says.c", true},
		{"-U__STDC_NO_THREADS__ -c silent.c", true},
		// Another C library than the archive's: nothing is said of it.
		{"-nostdinc -c silent.c", true},
		{"-musl -nostdlib -c silent.c", true},
		{"-c include.c", false},
	} {
		got := runIn(t, dir, bin, strings.Fields(tt.args)...)
		if (got.status == 0) != tt.ok {
			t.Errorf("%s: status %d, %s", tt.args, got.status, got.stderr)
		}
	}
}

// u"" and U"" compile, but the archive has no conversion for char16_t or
// char32_t, so there is no <uchar.h>.
func TestDefaultRuntimeHasNoUchar(t *testing.T) {
	defined := archiveFunctions(t)
	for _, name := range strings.Fields(standardFunctions["uchar.h"]) {
		if defined[name] {
			t.Errorf("the archive has %s now: add <uchar.h>", name)
		}
	}
	// Nor does the patch give picolibc's headers one, which would declare
	// what does not link. The installed headers lose theirs when the archive
	// is next installed.
	patch, err := os.ReadFile("third-party/picolibc/gaston-picolibc.patch")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(patch), "include/uchar.h") {
		t.Error("gaston-picolibc.patch adds <uchar.h>")
	}
	bin := driverBin(t)
	dir := tree(t, map[string]string{"include.c": "#include <uchar.h>\n"})
	if got := runIn(t, dir, bin, "-c", "include.c"); got.status == 0 || !strings.Contains(got.stderr, "uchar.h") {
		t.Errorf("status %d, %s", got.status, got.stderr)
	}
}

// The wide streams are not in the archive, and setlocale knows no UTF-8.
func TestDefaultRuntimeHasNoWideStreams(t *testing.T) {
	defined := archiveFunctions(t)
	for _, name := range []string{"wprintf", "fwprintf", "swprintf", "vswprintf", "wscanf", "swscanf", "fgetwc", "fputwc", "fgetws", "fputws"} {
		if defined[name] {
			t.Errorf("the archive has %s now: <wchar.h> and third-party/picolibc/README.md say it has not", name)
		}
	}
}

// The archive's printf does not know the l of %ls and %lc: it takes the bytes
// of a wide string for a narrow one and stops at the first zero byte, and knows
// neither %S nor %C, and its scanf stores bytes where wide characters belong.
// want is what gcc prints, as musl does; third-party/picolibc/README.md says it
// all.
func TestDefaultRuntimeWidePrintf(t *testing.T) {
	requireInterop(t)
	const src = `#include <stdio.h>
#include <wchar.h>
#include <locale.h>
int main(void) {
    wchar_t w[8] = {0}, c[2] = {0};
    char b[8];
    int n;
    printf("[%ls] [%6ls] [%.2ls] [%lc]\n", L"wide", L"wide", L"wide", (wint_t)L'x');
    printf("%S %C\n", L"wide", (wint_t)L'y');
    n = sscanf("abc z", "%ls %lc", w, c);
    printf("%d %x %x %x %x\n", n, (unsigned)w[0], (unsigned)w[1], (unsigned)w[2], (unsigned)c[0]);
    printf("%d\n", sprintf(b, "%lc", (wint_t)0x20ac));
    printf("%s\n", setlocale(LC_ALL, "C.UTF-8") ? "utf8" : "no utf8");
    return 0;
}
`
	const (
		want = "[wide] [  wide] [wi] [x]\nwide y\n2 61 62 63 7a\n-1\nutf8\n"
		has  = "[w] [     w] [w] [x]\n%S %C\n2 636261 0 0 7a\n1\nno utf8\n"
	)
	archive, err := filepath.Abs(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": src})

	// The C library of the host formats these as musl does.
	if got := runIn(t, dir, "gcc", "-w", "-static", "-o", "ref", "a.c"); got.status != 0 {
		t.Fatal(got.stderr)
	}
	if got := runIn(t, dir, filepath.Join(dir, "ref")); got.stdout != want {
		t.Errorf("gcc's build printed %q, want %q", got.stdout, want)
	}

	if got := runIn(t, dir, bin, "-o", "a", "a.c", archive); got.status != 0 {
		t.Fatal(got.stderr)
	}
	switch got := runIn(t, dir, filepath.Join(dir, "a")); got.stdout {
	case has:
	case want:
		t.Errorf("printf formats wide strings now: expect that in this test")
	default:
		t.Errorf("printed %q, want the known %q", got.stdout, has)
	}
}
