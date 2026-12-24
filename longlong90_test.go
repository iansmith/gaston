package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLongLongC90: gcc 13 says that "long long" and "1LL" are C99's when its
// class -Wlong-long is on: with -pedantic in C90, as pedwarns, and when the
// option is given, as plain warnings from C99 on. Each "long long" in
// specifiers gets one message, where its second "long" is written, a use of a
// typedef none, and __extension__ silences them.
func TestLongLongC90(t *testing.T) {
	const (
		typ = "ISO C90 does not support 'long long'"
		num = "use of C99 long long integer constant"
	)
	src := `long long a;
unsigned long long b; long int long n;
typedef long long ll; ll c;
long d = 1LL; unsigned long e = 2ull;
int g = sizeof(long long); struct s { long long m; };
__extension__ long long h; long i = __extension__ 3LL;
#define LL long long
LL q;
#define C 5LL
long r = C;
long
long p;
long j = 9223372036854775807; long k = 2147483648L;
#if 4LL > 3
void f(void) { (void)(long long)0; }
#endif
`
	all := []string{
		"1: " + typ, "2: " + typ, "2: " + typ, "3: " + typ, "4: " + num, "4: " + num, "5: " + typ, "5: " + typ,
		"7: " + typ, "8: note: in expansion of macro 'LL'", "9: " + num, "10: note: in expansion of macro 'C'",
		"12: " + typ, "14: " + num, "15: " + typ,
	}
	slices.Sort(all)
	dir := tree(t, map[string]string{
		"t.c":       src,
		"inc/sys.h": "typedef long long sys_t;\n#define SYS_MAX 9223372036854775807LL\n#if 1LL\n#endif\n",
		"own.h":     "#pragma GCC system_header\ntypedef unsigned long long own_t;\n#define OWN(x) ((long long)(x) + 1LL)\n",
		"u.c":       "#include <sys.h>\n#include \"own.h\"\nsys_t v = SYS_MAX; own_t w;\nlong f(int x) { return OWN(x); }\n",
	})
	for _, cc := range cppCompilers(t) {
		for _, tt := range []struct {
			opts  string
			said  bool
			fails bool
		}{
			{"", false, false},
			{"-std=c99 -pedantic -Wall -Wextra", false, false},
			{"-std=c89", false, false},
			{"-std=c89 -pedantic", true, false},
			{"-std=gnu89 -Wpedantic", true, false},
			{"-std=c89 -pedantic -w", false, false},
			{"-std=gnu89 -pedantic-errors -Wno-long-long", false, false},
			{"-Wlong-long", true, false},
			{"-std=c89 -Wlong-long", true, false},
			{"-Wlong-long -pedantic-errors", true, false}, // no pedwarn in C99
			{"-std=gnu89 -Wpedantic -Wno-error=long-long -Werror", true, false},
			{"-std=c89 -pedantic-errors", true, true},
			{"-std=c99 -Werror=long-long", true, true},
			{"-std=gnu89 -pedantic -Werror", true, true},
		} {
			status, got := inlineSaid(t, dir, cc, "t.c", strings.Fields(tt.opts)...)
			switch {
			case (status != 0) != tt.fails:
				t.Errorf("%s %s: status %d", filepath.Base(cc), tt.opts, status)
			case tt.fails:
				// The error of the #if stops gaston before the compiler's.
				if !slices.Contains(got, "14: "+num) {
					t.Errorf("%s %s: said %q", filepath.Base(cc), tt.opts, got)
				}
			case tt.said && !slices.Equal(got, all), !tt.said && got != nil:
				t.Errorf("%s %s: said\n\t%s", filepath.Base(cc), tt.opts, strings.Join(got, "\n\t"))
			}
		}
		// The headers of a C library have "long long" in C90 too.
		for _, opts := range []string{"-std=c89 -pedantic-errors", "-std=gnu89 -pedantic -Wlong-long -Werror"} {
			args := append(strings.Fields(opts), "-isystem", "inc", "-c", "-o", "/dev/null", "u.c")
			if r := runIn(t, dir, cc, args...); r.status != 0 || r.stderr != "" {
				t.Errorf("%s %s: system headers: status %d\n%s", filepath.Base(cc), opts, r.status, r.stderr)
			}
		}
	}
}
