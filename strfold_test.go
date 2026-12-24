package main

import (
	"strings"
	"testing"
)

// stringFoldForms are calls of string builtins where a constant is needed.
var stringFoldForms = []struct{ src, want string }{
	{"struct s { int a; }; int f(void) { return (static struct s){3}.a; }", "...."},
	{"constexpr struct s { int a; };", "EEEE"},
	{"constexpr struct s;", "EEEE"},
	{"struct s { constexpr int a; };", "EEEE"},
	{"constexpr int *restrict a = 0;", "EEEE"},
	{"struct s { volatile int a; }; constexpr struct s a = {1};", "EEEE"},
	{"struct s { int *restrict a; }; constexpr struct s a = {0};", "EEEE"},
	{"struct s { struct { _Atomic int a[2]; } b[2]; }; constexpr struct s a = {0};", "EEEE"},
	{"union u { int a; char b; }; struct s { int x; union u u; }; constexpr struct s v = {1}; _Static_assert(v.u.a == 0);", "..EE"},
	{"union u { int a; char b; }; struct s { int x; union u u; }; constexpr struct s v = {1}; _Static_assert(v.u.b == 0);", "EEEE"},
	{"struct s { int x; union { int a; char b; }; }; constexpr struct s v = {1}; _Static_assert(v.a == 0);", "..EE"},
	{"struct s { int x; union { int a; char b; }; }; constexpr struct s v = {1}; _Static_assert(v.b == 0);", "EEEE"},
	{"struct s { _Complex double z; }; constexpr struct s v = {}; _Static_assert((int)__real__ v.z == 0);", "EEEE"},
	{"int f(void) { return ((constexpr struct s { int a; }){1}).a; }", "EEEE"},
	{"int x[__builtin_strlen(\"abc\")];", "...."},
	{"int x[__builtin_strlen(\"abc\" \"de\") + 1];", "...."},
	{"int x[__builtin_strlen(\"a\\0bc\")];", "...."},
	{"int x[strlen(\"abc\")];", "EEEE"},
	{"unsigned long strlen(const char *); int x[strlen(\"abc\")];", "EEEE"},
	{"unsigned long strlen(const char *); static int x = strlen(\"abc\");", "...."},
	{"static int x = __builtin_strlen(\"abc\");", "...."},
	{"static int x = __builtin_strlen(\"abc\" + 1);", "...."},
	{"static int x = __builtin_strlen(&\"abc\"[2]);", "...."},
	{"static int x = __builtin_strlen(\"abc\" + 7);", "EEEE"},
	{"int x[__builtin_strcmp(\"a\", \"b\") < 0 ? 1 : 2];", "...."},
	{"int x[__builtin_strcmp(\"a\", \"a\") + 1];", "...."},
	{"static int x = __builtin_strcmp(\"a\", \"b\");", "...."},
	{"static int x = __builtin_strncmp(\"abc\", \"abd\", 2);", "...."},
	{"static int x = __builtin_memcmp(\"abc\", \"abd\", 2);", "...."},
	{"static int x = __builtin_memcmp(\"abc\", \"abd\", 3);", "...."},
	{"static char *x = __builtin_strchr(\"abc\", 'b');", "...."},
	{"static char *x = __builtin_strrchr(\"abcb\", 'b');", "...."},
	{"static char *x = __builtin_strstr(\"abc\", \"bc\");", "...."},
	{"static char *x = __builtin_strpbrk(\"abc\", \"cb\");", "...."},
	{"static int x = __builtin_strspn(\"abc\", \"ab\");", "...."},
	{"static int x = __builtin_strcspn(\"abc\", \"c\");", "...."},
	{"static int x = __builtin_strnlen(\"abc\", 2);", "EEEE"},
	{"static void *x = __builtin_memchr(\"abc\", 'b', 3);", "...."},
	{"static char *x = __builtin_index(\"abc\", 'b');", "...."},
	{"static int x = __builtin_strcasecmp(\"abc\", \"ABC\");", "EEEE"},
	{"static int x = __builtin_strncasecmp(\"abc\", \"ABd\", 2);", "EEEE"},
	{"const char s[] = \"abc\"; static int x = __builtin_strlen(s);", "...."},
	{"static const char s[] = \"abc\"; int x[__builtin_strlen(s)];", "...."},
	{"static const char *const s = \"abc\"; static int x = __builtin_strlen(s);", "EEEE"},
	{"int f(int c) { switch (c) { case __builtin_strlen(\"ab\"): return 1; } return 0; }", "...."},
	{"_Static_assert(__builtin_strlen(\"ab\") == 2, \"\"); struct s { int b : __builtin_strlen(\"ab\"); };", "...."},
	{"_Static_assert(__builtin_strcmp(\"ab\", \"ab\") == 0, \"\");", "...."},
	{"_Static_assert(__builtin_memcmp(\"ab\", \"ab\", 2) == 0, \"\");", "...."},
	{"void f(void) { static int x = __builtin_strlen(__func__); }", "EEEE"},
	{"int x[__builtin_strlen((char *)L\"ab\")];", "EEEE"},
	{"int x[__builtin_strlen((const char *)\"ab\")];", "...."},
	{"int x[__builtin_strlen(1 ? \"ab\" : \"c\")];", "...."},
	{"int x[__builtin_strlen(\"\")  + 1];", "...."},
	{"int x[sizeof(char[__builtin_strlen(\"abc\")])];", "...."},
	{"int x[__builtin_constant_p(__builtin_strlen(\"abc\")) ? 1 : -1];", "...."},
	{"static const char s[4] = \"abcd\"; static int x = __builtin_strlen(s);", "EEEE"},
	{"int x[__builtin_strcmp(\"a\", \"b\")  + 5];", "...."},
	{"int x[__builtin_strcmp(\"a\", \"z\")  + 5];", "...."},
	{"int x[__builtin_memcmp(\"a\", \"z\", 1)  + 5];", "...."},
	{"int x[__builtin_strcmp(\"\\200\", \"a\")  + 5];", "...."},
	{"int x[__builtin_strncmp(\"a\", \"z\", 0)  + 1];", "...."},
	{"int x[__builtin_strspn(\"abc\", \"ab\")];", "...."},
	{"int x[__builtin_strcspn(\"abc\", \"c\")];", "...."},
	{"_Static_assert(__builtin_strspn(\"abc\", \"ab\") == 2, \"\");", "...."},
	{"_Static_assert(__builtin_strcspn(\"abc\", \"c\") == 2, \"\");", "...."},
	{"enum { A = __builtin_strspn(\"abc\", \"ab\") };", "...."},
	{"int f(int c) { switch (c) { case __builtin_strspn(\"ab\", \"a\"): return 1; } return 0; }", "...."},
	{"_Static_assert(__builtin_strchr(\"ab\", 'b'), \"\");", "EEEE"},
	{"int strcmp(const char *, const char *); static int x = strcmp(\"a\", \"b\");", "...."},
	{"static const char s[] = {'a', 'b', 0}; int x[__builtin_strlen(s)];", "...."},
	{"static const char s[] = {'a', 'b'}; int x[__builtin_strlen(s)];", "EEEE"},
	{"static const char s[8] = \"ab\"; int x[__builtin_strlen(s)]; int y[__builtin_strlen(s + 1)];", "...."},
	{"static char s[] = \"abc\"; int x[__builtin_strlen(s)];", "EEEE"},
	{"extern const char s[]; int x[__builtin_strlen(s)];", "EEEE"},
	{"static const volatile char s[] = \"abc\"; int x[__builtin_strlen((const char *)s)];", "EEEE"},
	{"static const struct { char a[4]; } s = {\"abc\"}; int x[__builtin_strlen(s.a)];", "...."},
	{"static const char s[2][4] = {\"abc\", \"de\"}; int x[__builtin_strlen(s[1])];", "...."},
	{"static const unsigned char s[] = \"abc\"; int x[__builtin_strlen((const char *)s)];", "...."},
	{"void f(void) { static const char s[] = \"abc\"; int x[] = {[__builtin_strlen(s)] = 1}; const char t[] = \"ab\"; int y[] = {[__builtin_strlen(t)] = 1}; }", "EEEE"},
	{"int x[__builtin_memcmp(\"ab\", \"abc\", 3) + 5];", "...."},
	{"int x[__builtin_memcmp(\"ab\", \"abc\", 4) + 5];", "EEEE"},
	{"static void *p = __builtin_memchr(\"ab\", 'z', 9);", "EEEE"},
	{"static void *p = __builtin_memchr(\"ab\", 0, 3);", "...."},
	{"static char *p = __builtin_strchr(\"ab\", 0);", "...."},
	{"static char *p = __builtin_strstr(\"ab\", \"\");", "...."},
	{"static char *p = __builtin_strstr(\"ab\", \"x\");", "...."},
	{"static char *p = __builtin_strpbrk(\"ab\", \"\");", "...."},
	{"static char *p = __builtin_strchr(\"ab\", 'b' + 256);", "...."},
	{"static char *p = __builtin_rindex(\"abb\", 'b');", "...."},
	{"int n; static int x = __builtin_strncmp(\"a\", \"b\", n);", "EEEE"},
	{"int x[__builtin_strlen(0)];", "EEEE"},
	{"int x[__builtin_strlen(\"abc\", 1)];", "EEEE"},
	{"static const char a[] = \"abc\"; static char *p = __builtin_strchr(a, 'b');", "...."},
	{"static int x = __builtin_strcmp(\"a\", \"b\") + (int)__builtin_strlen(\"ab\");", "...."},
	{"int x[__builtin_strlen(\"abc\" + 1)]; int y[__builtin_strlen(&\"abc\"[1])];", "...."},
	{"char x[__builtin_strlen(\"abc\") == 3 ? 1 : -1];", "...."},
	{"static int x = __builtin_bcmp(\"a\", \"b\", 1);", "...."},
	{"static unsigned long x = __builtin_strlcpy;", "EEEE"},
	{"static int v[] = {__builtin_strcmp(\"a\", \"z\"), __builtin_strcmp(\"z\", \"a\"), __builtin_strcmp(\"a\", \"a\"), __builtin_strcmp(\"\\200\", \"a\"),", "EEEE"},
	{"__builtin_strcmp(\"abc\", \"ab\"), __builtin_strncmp(\"abz\", \"abc\", 2), __builtin_strncmp(\"abz\", \"abc\", 3), __builtin_strncmp(\"a\", \"b\", 0),", "EEEE"},
	{"__builtin_strncmp(\"ab\\0x\", \"ab\\0y\", 4), __builtin_memcmp(\"ab\\0x\", \"ab\\0y\", 4), __builtin_memcmp(\"a\", \"\\377\", 1), __builtin_memcmp(\"a\", \"b\", 0)};", "EEEE"},
	{"static unsigned long n[] = {__builtin_strlen(\"a\\0b\"), __builtin_strlen(\"abc\" + 1), __builtin_strspn(\"aabc\", \"ab\"), __builtin_strcspn(\"aabc\", \"xc\"), __builtin_strspn(\"aa\", \"a\"), __builtin_strcspn(\"aa\", \"\")};", "...."},
	{"static char *p[] = {__builtin_strchr(\"abcabc\", 'b'), __builtin_strrchr(\"abcabc\", 'b'), __builtin_strstr(\"abcabc\", \"ca\"), __builtin_strpbrk(\"abcabc\", \"xc\"), __builtin_strchr(\"ab\", 'x'), __builtin_index(\"hello\", 'l'), __builtin_rindex(\"hello\", 'l'), __builtin_strchr(\"ab\", 0), __builtin_strstr(\"ab\", \"\"), __builtin_strchr(\"ab\", 'b' + 256)};", "...."},
	{"static char *m = __builtin_memchr(\"a\\0bc\", 'b', 4);", "...."},
	{"static int k = __builtin_strlen(name) * 10 + __builtin_strlen(name + 2);", "EEEE"},
	{"int size[__builtin_strlen(\"four\")];", "...."},
	{"switch (3) { case __builtin_strlen(\"abc\"): printf(\"three\\n\"); }", "EEEE"},
}

// TestStringFold compiles stringFoldForms, whose results are those of gcc 13.
// testdata/c23/strfold.c has the values.
func TestStringFold(t *testing.T) { checkForms(t, stringFoldForms) }

// TestLibraryCallFold: a call of the library function by its own name
// initializes a static object, but not in ISO C, and not if the program has
// taken the name or asked for no builtins.
func TestLibraryCallFold(t *testing.T) {
	const decl = "unsigned long strlen(const char *); "
	for _, tt := range []struct{ opts, src, want string }{
		{"", decl + "static int x = strlen(\"abc\"); int f(void) { return x; }", ""},
		{"-pedantic", decl + "static int x = strlen(\"abc\"); int f(void) { return x; }", "warning: initializer element is not a constant expression"},
		{"-pedantic-errors", decl + "static int x = strlen(\"abc\");", "refused"},
		{"-fno-builtin", decl + "static int x = strlen(\"abc\");", "refused"},
		{"-ffreestanding", decl + "static int x = strlen(\"abc\");", "refused"},
		{"-fno-builtin-strlen", decl + "static int x = strlen(\"abc\");", "refused"},
		{"", "static unsigned long strlen(const char *s) { return *s; } static int x = strlen(\"abc\");", "refused"},
		{"-fno-builtin", "static int x = __builtin_strlen(\"abc\"); int f(void) { return x; }", ""},
	} {
		compilers := []string{driverBin(t)}
		if checkGcc() {
			compilers = append(compilers, "gcc")
		}
		for _, cc := range compilers {
			dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-c", "-o", "t.o", "t.c")...)
			if (r.status != 0) != (tt.want == "refused") || tt.want != "refused" && (!strings.Contains(r.stderr, tt.want) || tt.want == "" && r.stderr != "") {
				t.Errorf("%s %s: %s\nstatus %d:\n%swant %q", cc, tt.opts, tt.src, r.status, r.stderr, tt.want)
			}
		}
	}
}
