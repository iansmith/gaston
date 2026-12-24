package main

import (
	"os"
	"strings"
	"testing"
)

// c23HeaderNames are the macros that the headers have in C2X only, and
// before it only.
var c23HeaderNames = []struct{ header, added, gone string }{
	{"limits.h", "CHAR_WIDTH SCHAR_WIDTH UCHAR_WIDTH SHRT_WIDTH USHRT_WIDTH INT_WIDTH UINT_WIDTH LONG_WIDTH ULONG_WIDTH LLONG_WIDTH ULLONG_WIDTH BOOL_WIDTH BOOL_MAX __STDC_VERSION_LIMITS_H__", ""},
	{"stdint.h", "INT8_WIDTH UINT16_WIDTH INT_LEAST32_WIDTH UINT_LEAST64_WIDTH INT_FAST8_WIDTH INT_FAST16_WIDTH UINT_FAST32_WIDTH INT_FAST64_WIDTH INTPTR_WIDTH UINTPTR_WIDTH INTMAX_WIDTH UINTMAX_WIDTH PTRDIFF_WIDTH SIZE_WIDTH SIG_ATOMIC_WIDTH WCHAR_WIDTH WINT_WIDTH", ""},
	{"float.h", "FLT_NORM_MAX DBL_NORM_MAX LDBL_NORM_MAX FLT_IS_IEC_60559 DBL_IS_IEC_60559 LDBL_IS_IEC_60559 INFINITY NAN FLT_SNAN DBL_SNAN LDBL_SNAN __STDC_VERSION_FLOAT_H__", ""},
	{"stdarg.h", "__STDC_VERSION_STDARG_H__", ""},
	{"stddef.h", "unreachable __STDC_VERSION_STDDEF_H__", ""},
	{"stdatomic.h", "ATOMIC_CHAR8_T_LOCK_FREE __STDC_VERSION_STDATOMIC_H__ __CHAR8_TYPE__", "ATOMIC_VAR_INIT"},
	{"assert.h", "", "static_assert"},
	{"stdalign.h", "", "alignas alignof __alignas_is_defined __alignof_is_defined"},
	{"stdbool.h", "", "bool true false"},
}

// TestC23HeaderMacros: what the standard headers define with -std=c2x and with
// -std=gnu17, as in gcc 13. gaston's had none of the new names, and made
// macros of static_assert, alignas and alignof in C2X, which are keywords.
func TestC23HeaderMacros(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, h := range c23HeaderNames {
		src := "#include <" + h.header + ">\n"
		check := func(names string, version string) {
			for _, name := range strings.Fields(names) {
				src += "#if defined " + name + " != (__STDC_VERSION__ " + version + ")\n#error " + name + "\n#endif\n"
			}
		}
		check(h.added, "> 201710L")
		check(h.gone, "<= 201710L")
		dir := tree(t, map[string]string{"a.c": src + "int x;\n"})
		for _, cc := range compilers {
			for _, std := range []string{"gnu17", "c11", "c2x", "gnu2x"} {
				if r := runIn(t, dir, cc, "-std="+std, "-c", "-o", os.DevNull, "a.c"); r.status != 0 {
					t.Errorf("%s -std=%s <%s>: %s", cc, std, h.header, r.stderr)
				}
			}
		}
	}
	// Technical specification 18661-1 has the widths too.
	dir := tree(t, map[string]string{"a.c": "#define __STDC_WANT_IEC_60559_BFP_EXT__ 1\n#include <limits.h>\n#include <stdint.h>\nint a[INT_WIDTH == 32 && INT_FAST16_WIDTH == 64 ? 1 : -1];\n#ifdef BOOL_WIDTH\n#error\n#endif\n"})
	for _, cc := range compilers {
		if r := runIn(t, dir, cc, "-std=c11", "-c", "-o", os.DevNull, "a.c"); r.status != 0 {
			t.Errorf("%s: %s", cc, r.stderr)
		}
	}
}

// TestU8Strings: the characters of u8"" are unsigned in C2X. Two different
// prefixes do not go together in any mode; gaston took u8 and L, and L and U.
func TestU8Strings(t *testing.T) {
	checkForms(t, []struct{ src, want string }{
		{`_Static_assert(_Generic(u8"a", unsigned char *: 1, char *: 2) == 1, "");`, "..EE"},
		{`_Static_assert(_Generic(u8"a", unsigned char *: 1, char *: 2) == 2, "");`, "EE.."},
		{`_Static_assert(_Generic("a" u8"b" "c", unsigned char *: 1, char *: 2) == 1, "");`, "..EE"},
		{`_Static_assert(_Generic(&u8"a", unsigned char (*)[2]: 1, char (*)[2]: 2) == 1, "");`, "..EE"},
		{`_Static_assert(sizeof u8"abc" == 4 && sizeof u8"\u00e9" == 3, "");`, "...."},
		{`_Static_assert(__builtin_strlen((char *)u8"abc") == 3, "");`, "...."},
		{`char a[] = u8"ab"; unsigned char b[] = u8"ab" "c"; signed char c[4] = u8"ab"; struct { unsigned char d[3]; } s = { u8"ab" };`, "...."},
		{`static int i = u8"\xff"[0] == 255;`, "...."},
		{`void f(void) { (void)(L"a" u8"b"); }`, "EEEE"},
		{`void f(void) { (void)(u8"a" "" L"b"); }`, "EEEE"},
		{`void f(void) { (void)(L"a" U"b"); }`, "EEEE"},
		{`void f(void) { (void)(u"a" U"b"); }`, "EEEE"},
		{`void f(void) { (void)("a" L"b" "c" L"d"); (void)(u8"a" "b" u8"c"); }`, "...."},
	})
}
