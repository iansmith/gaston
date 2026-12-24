package main

import (
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestWideConversion(t *testing.T) {
	for _, tt := range []struct {
		format, printf, scanf string
	}{
		{"%ls", "%ls", "%ls"},
		{"%lc", "%lc", "%lc"},
		{"%S", "%S", "%S"},
		{"%C", "%C", "%C"},
		{"a %-10.3ls b", "%ls", "%ls"},
		{"%*ls", "%ls", "%ls"},
		{"%.*ls", "%ls", "%ls"},
		{"%2$ls", "%ls", "%ls"},
		{"%d %s %lc", "%lc", "%lc"},
		{"%5l[a-z]", "%l[", "%l["},
		{"%ml[^]x]", "%l[", "%l["},
		{"%%ls", "", ""},
		{"%%%ls", "%ls", "%ls"},
		{"100%% S C ls", "", ""},
		{"%lu %ld %lx %lf %lls %llc %hs %zu %s %c %n %lln", "", ""},
		{"%[%ls]", "%ls", ""},
		{"%[]%ls] %d", "%ls", ""},
		{"%[^]%S]", "%S", ""},
		{"%", "", ""},
		{"%l", "", ""},
		{"%-", "", ""},
		{"%[", "", ""},
	} {
		if got := wideConversion(tt.format, false); got != tt.printf {
			t.Errorf("printf %q: %q, want %q", tt.format, got, tt.printf)
		}
		if got := wideConversion(tt.format, true); got != tt.scanf {
			t.Errorf("scanf %q: %q, want %q", tt.format, got, tt.scanf)
		}
	}
}

// The table of format arguments is the archive's printf and scanf.
func TestFormatFunctionsAreTheArchives(t *testing.T) {
	var archive, table []string
	for name := range archiveFunctions(t) {
		if (strings.HasSuffix(name, "printf") || strings.HasSuffix(name, "scanf")) && !strings.HasPrefix(name, "__") {
			archive = append(archive, name)
		}
	}
	for name := range formatArgument {
		table = append(table, name)
	}
	sort.Strings(archive)
	sort.Strings(table)
	if !slices.Equal(archive, table) {
		t.Errorf("the archive has %v, formatArgument %v", archive, table)
	}
}

func TestWideFormatWarning(t *testing.T) {
	bin := driverBin(t)
	const src = `#include <stdio.h>
#include <stdarg.h>
#include <wchar.h>
static void own(const char *f, va_list ap) { vfprintf(stderr, "%ls" "\n", ap); }
void use(wchar_t *w, char *s, const char *f, va_list ap) {
    printf("%ls\n", w);
    printf(("[" "%" "lc]"), 1);
    fprintf(stdout, "%S", w);
    snprintf(s, 4, "%C", 1);
    sscanf(s, "%ls", w);
    vsnprintf(s, 4, "%5ls", ap);
    printf("%%ls %lu\n", 1UL);
    printf(f, w);
    printf(s[0] ? "%ls" : "x", w);
}
`
	warning := "warning: the default runtime's printf does not convert wide characters ('%ls'); the output is wrong. Use -musl"
	for _, tt := range []struct {
		args          string
		count, status int
	}{
		{"", 7, 0},
		{"-std=c11", 7, 0},
		{"-w", 0, 0},
		{"-Wno-default-runtime-wide-format", 0, 0},
		{"-Werror", 7, 1},
		{"-Werror=default-runtime-wide-format", 7, 1},
		{"-Werror -Wno-error=default-runtime-wide-format", 7, 0},
		{"-ffreestanding", 0, 0},
	} {
		dir := tree(t, map[string]string{"a.c": src})
		got := runIn(t, dir, bin, append(strings.Fields(tt.args), "-c", "a.c")...)
		if n := strings.Count(got.stderr, "does not convert wide characters"); n != tt.count || got.status != tt.status {
			t.Errorf("%q: %d warnings and status %d, want %d and %d:\n%s", tt.args, n, got.status, tt.count, tt.status, got.stderr)
		}
		if tt.args == "" && (!strings.Contains(got.stderr, warning) || !strings.Contains(got.stderr, "scanf does not convert wide characters ('%ls'); the result is wrong")) {
			t.Errorf("the text:\n%s", got.stderr)
		}
	}

	// A program's own printf, and a runtime that has wide characters.
	dir := tree(t, map[string]string{
		"own.c":  "static int printf(const char *f, ...) { return 0; }\nint main(void) { return printf(\"%ls\"); }\n",
		"musl.c": "int printf(const char *, ...);\nint main(void) { return printf(\"%ls\", L\"x\"); }\n",
	})
	for _, args := range []string{"-c own.c", "-musl -nostdlib -c musl.c", "-nostdinc -c musl.c"} {
		if got := runIn(t, dir, bin, strings.Fields(args)...); got.status != 0 || strings.Contains(got.stderr, "wide characters") {
			t.Errorf("%s: status %d: %s", args, got.status, got.stderr)
		}
	}
}
