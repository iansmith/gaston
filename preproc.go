package main

import (
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ── data types ───────────────────────────────────────────────────────────────

// macroDef stores a preprocessor macro definition.
type macroDef struct {
	params   []string // nil = object-like; non-nil (possibly empty) = function-like
	variadic bool     // the last parameter takes all remaining arguments
	system   bool     // a variadic macro of a system header, see variadicMacro
	body     []bodyTok
	written  []ppTok                               // the replacement list as written, see sameDefinition
	dynamic  func(p *preprocessor, at ppTok) ppTok // set for __LINE__ and the like
	disabled bool                                  // its expansion is being rescanned
}

// condFrame tracks one level of #if / #ifdef / #ifndef nesting.
type condFrame struct {
	active  bool   // current branch is being compiled
	done    bool   // a true branch has been seen (so #else becomes inactive)
	sawElse bool   // the #else has been seen
	dir     string // the directive that opened it, and its line
	line    int
}

// ppKind classifies preprocessing tokens (C11 6.4).
type ppKind uint8

const (
	ppEOF ppKind = iota
	ppIdent
	ppNumber
	ppString
	ppChar
	ppPunct
	ppHeader      // <name> or "name" after #include
	ppOther       // any other character, or a quote that the line does not close
	ppPlacemarker // empty operand of ##
	ppComment     // with -C; nextRaw takes them out
	ppPragma      // a pragma for the compiler (pragmapack.go)
	ppPragmaOp    // one that _Pragma made, in the output of -E
)

// ppTok is a preprocessing token.
type ppTok struct {
	kind     ppKind
	text     string // as spelled in the source
	ws       string // white space in front of it; comments and line ends count as one space
	line     int    // the value __LINE__ has here
	outLine  int    // the line of the output it belongs on
	pos      srcPos // where it is spelled
	noExpand bool   // names a macro but was found while expanding that macro (C11 6.10.3.4p2)
}

func (t ppTok) is(punct string) bool { return t.kind == ppPunct && t.text == punct }

// bodyTok is a token of a macro's replacement list.
type bodyTok struct {
	ppTok
	param     int       // index of the parameter it names, or -1
	stringify bool      // the parameter is the operand of #
	paste     bool      // ## stands between this token and the next
	opt       []bodyTok // not nil: this is "__VA_OPT__(...)" with these tokens in it, see vaopt.go
}

// ppContext is a list of tokens that is read before the rest of the source.
type ppContext struct {
	toks  []ppTok
	pos   int
	macro *macroDef // the macro whose expansion this is, disabled until its end
	stop  bool      // reading stops at the end instead of going on with what follows
}

// Values of ppFile.pathDir other than an index of an include path.
const (
	besideFile = -1 // found next to the file that includes it
	noSearch   = -2 // not searched for: the main file, an absolute path, a built-in header
)

// ppFile is a source file being read. Files that include each other are stacked.
type ppFile struct {
	name     string // for diagnostics and __FILE__; #line can change it
	path     string // the file on disk; empty for text from elsewhere
	pathDir  int    // the include path it was found in, besideFile or noSearch
	system   bool   // a system header
	src      string // text with line splices removed
	splices  []int  // offsets in src where a backslash-newline was removed
	spaced   []bool // for each of splices: white space came between the two
	slashes  bool   // its "//" comments have been reported, see lineCommentAt
	pos      int    // offset of the next line in src
	line     int    // its line number
	conds    []condFrame
	lookedAt []ppTok // a directive line read too early, see baseToken
}

// includeFlags is a flag.Value that accumulates -I paths.
type includeFlags []string

func (f *includeFlags) String() string     { return strings.Join(*f, ":") }
func (f *includeFlags) Set(v string) error { *f = append(*f, v); return nil }

// defineFlags is a flag.Value that accumulates -D NAME[=value] defines.
type defineFlags []string

func (f *defineFlags) String() string     { return strings.Join(*f, " ") }
func (f *defineFlags) Set(v string) error { *f = append(*f, v); return nil }

// libPathFlags is a flag.Value that accumulates -L <dir> library search paths.
type libPathFlags []string

func (f *libPathFlags) String() string     { return strings.Join(*f, ":") }
func (f *libPathFlags) Set(v string) error { *f = append(*f, v); return nil }

// libFlags is a flag.Value that accumulates -l <name> library names.
type libFlags []string

func (f *libFlags) String() string     { return strings.Join(*f, " ") }
func (f *libFlags) Set(v string) error { *f = append(*f, v); return nil }

// fenvHeader is also installed as the <fenv.h> of the picolibc headers.
//
//go:embed libc/fenv.h
var fenvHeader string

// The headers that are both in libc/ and built in have one text, so that they
// declare the same from every build. <float.h> is the exception: its two forms
// differ on long double.
//
//go:embed libc/stdarg.h
var stdargHeader string

//go:embed libc/stddef.h
var stddefHeader string

//go:embed libc/stdint.h
var stdintHeader string

//go:embed libc/limits.h
var limitsHeader string

//go:embed libc/stdio.h
var stdioHeader string

//go:embed libc/wchar.h
var wcharHeader string

//go:embed libc/wctype.h
var wctypeHeader string

// stdatomicHeader is the compiler's own <stdatomic.h>. A program for musl,
// compiled with -nostdinc, finds the same file on its include path
// (muslsrc.UserIncludeDirs).
//
//go:embed third-party/musl/overlay/compiler/stdatomic.h
var stdatomicHeader string

// builtinHeaders provides virtual content for standard headers that gaston
// implements internally rather than relying on a host system libc.
var builtinHeaders = map[string]string{
	"stdarg.h":   stdargHeader,
	"stddef.h":   stddefHeader,
	"stdint.h":   stdintHeader,
	"arm_neon.h": armNeonHeader,
	"arm_fp16.h": armFP16Header,
	"arm_bf16.h": armBF16Header,
	"arm_acle.h": armACLEHeader,
	"limits.h":   limitsHeader,
	"float.h": `
/* gaston built-in <float.h> */
#ifndef _FLOAT_H
#define _FLOAT_H
/* double */
#define DBL_MANT_DIG    53
#define DBL_DIG         15
#define DBL_MIN_EXP     (-1021)
#define DBL_MAX_EXP     1024
#define DBL_MIN_10_EXP  (-307)
#define DBL_MAX_10_EXP  308
#define DBL_MAX         1.7976931348623157e+308
#define DBL_MIN         2.2250738585072014e-308
#define DBL_EPSILON     2.2204460492503131e-16
#define DBL_DECIMAL_DIG 17
/* float */
#define FLT_MANT_DIG    24
#define FLT_DIG         6
#define FLT_MIN_EXP     (-125)
#define FLT_MAX_EXP     128
#define FLT_MIN_10_EXP  (-37)
#define FLT_MAX_10_EXP  38
#define FLT_MAX         3.4028235e+38F
#define FLT_MIN         1.1754944e-38F
#define FLT_EPSILON     1.1920929e-07F
#define FLT_DECIMAL_DIG 9
/* long double has double's precision, in 16 bytes */
#define LDBL_MANT_DIG    53
#define LDBL_DIG         15
#define LDBL_MIN_EXP     (-1021)
#define LDBL_MAX_EXP     1024
#define LDBL_MIN_10_EXP  (-307)
#define LDBL_MAX_10_EXP  308
#define LDBL_MAX         1.7976931348623157e+308L
#define LDBL_MIN         2.2250738585072014e-308L
#define LDBL_EPSILON     2.2204460492503131e-16L
#define LDBL_DECIMAL_DIG 17
/* radix and rounding */
#define FLT_RADIX        2
#define FLT_ROUNDS       1
#define FLT_EVAL_METHOD  0
#define DECIMAL_DIG      17
#define FLT_HAS_SUBNORM  1
#define DBL_HAS_SUBNORM  1
#define LDBL_HAS_SUBNORM 1
#define FLT_TRUE_MIN     1.40129846e-45F
#define DBL_TRUE_MIN     4.9406564584124654e-324
#define LDBL_TRUE_MIN    4.9406564584124654e-324L
#if defined __STDC_VERSION__ && __STDC_VERSION__ > 201710L
#define FLT_NORM_MAX     __FLT_NORM_MAX__
#define DBL_NORM_MAX     __DBL_NORM_MAX__
#define LDBL_NORM_MAX    __LDBL_NORM_MAX__
#define FLT_IS_IEC_60559  1
#define DBL_IS_IEC_60559  1
#define LDBL_IS_IEC_60559 1
#undef INFINITY
#define INFINITY         (__builtin_inff())
#undef NAN
#define NAN              (__builtin_nanf(""))
#define FLT_SNAN         (__builtin_nansf(""))
#define DBL_SNAN         (__builtin_nans(""))
#define LDBL_SNAN        (__builtin_nansl(""))
#define __STDC_VERSION_FLOAT_H__ 202311L
#endif
#endif /* _FLOAT_H */
`,
	"inttypes.h": `
/* gaston built-in <inttypes.h> */
#ifndef _INTTYPES_H
#define _INTTYPES_H
#include "stdint.h"
typedef struct { intmax_t quot; intmax_t rem; } imaxdiv_t;
intmax_t  imaxabs(intmax_t j);
imaxdiv_t imaxdiv(intmax_t numer, intmax_t denom);
intmax_t  strtoimax(const char *s, char **end, int base);
uintmax_t strtoumax(const char *s, char **end, int base);
typedef unsigned int wchar_t;
intmax_t  wcstoimax(const wchar_t *s, wchar_t **end, int base);
uintmax_t wcstoumax(const wchar_t *s, wchar_t **end, int base);
#define PRId8 "hhd"
#define PRId16 "hd"
#define PRId32 "d"
#define PRId64 "ld"
#define PRIdLEAST8 "hhd"
#define PRIdLEAST16 "hd"
#define PRIdLEAST32 "d"
#define PRIdLEAST64 "ld"
#define PRIdFAST8 "hhd"
#define PRIdFAST16 "ld"
#define PRIdFAST32 "ld"
#define PRIdFAST64 "ld"
#define PRIdMAX "ld"
#define PRIdPTR "ld"
#define PRIi8 "hhi"
#define PRIi16 "hi"
#define PRIi32 "i"
#define PRIi64 "li"
#define PRIiLEAST8 "hhi"
#define PRIiLEAST16 "hi"
#define PRIiLEAST32 "i"
#define PRIiLEAST64 "li"
#define PRIiFAST8 "hhi"
#define PRIiFAST16 "li"
#define PRIiFAST32 "li"
#define PRIiFAST64 "li"
#define PRIiMAX "li"
#define PRIiPTR "li"
#define PRIo8 "hho"
#define PRIo16 "ho"
#define PRIo32 "o"
#define PRIo64 "lo"
#define PRIoLEAST8 "hho"
#define PRIoLEAST16 "ho"
#define PRIoLEAST32 "o"
#define PRIoLEAST64 "lo"
#define PRIoFAST8 "hho"
#define PRIoFAST16 "lo"
#define PRIoFAST32 "lo"
#define PRIoFAST64 "lo"
#define PRIoMAX "lo"
#define PRIoPTR "lo"
#define PRIu8 "hhu"
#define PRIu16 "hu"
#define PRIu32 "u"
#define PRIu64 "lu"
#define PRIuLEAST8 "hhu"
#define PRIuLEAST16 "hu"
#define PRIuLEAST32 "u"
#define PRIuLEAST64 "lu"
#define PRIuFAST8 "hhu"
#define PRIuFAST16 "lu"
#define PRIuFAST32 "lu"
#define PRIuFAST64 "lu"
#define PRIuMAX "lu"
#define PRIuPTR "lu"
#define PRIx8 "hhx"
#define PRIx16 "hx"
#define PRIx32 "x"
#define PRIx64 "lx"
#define PRIxLEAST8 "hhx"
#define PRIxLEAST16 "hx"
#define PRIxLEAST32 "x"
#define PRIxLEAST64 "lx"
#define PRIxFAST8 "hhx"
#define PRIxFAST16 "lx"
#define PRIxFAST32 "lx"
#define PRIxFAST64 "lx"
#define PRIxMAX "lx"
#define PRIxPTR "lx"
#define PRIX8 "hhX"
#define PRIX16 "hX"
#define PRIX32 "X"
#define PRIX64 "lX"
#define PRIXLEAST8 "hhX"
#define PRIXLEAST16 "hX"
#define PRIXLEAST32 "X"
#define PRIXLEAST64 "lX"
#define PRIXFAST8 "hhX"
#define PRIXFAST16 "lX"
#define PRIXFAST32 "lX"
#define PRIXFAST64 "lX"
#define PRIXMAX "lX"
#define PRIXPTR "lX"
#define SCNd8 "hhd"
#define SCNd16 "hd"
#define SCNd32 "d"
#define SCNd64 "ld"
#define SCNdLEAST8 "hhd"
#define SCNdLEAST16 "hd"
#define SCNdLEAST32 "d"
#define SCNdLEAST64 "ld"
#define SCNdFAST8 "hhd"
#define SCNdFAST16 "ld"
#define SCNdFAST32 "ld"
#define SCNdFAST64 "ld"
#define SCNdMAX "ld"
#define SCNdPTR "ld"
#define SCNi8 "hhi"
#define SCNi16 "hi"
#define SCNi32 "i"
#define SCNi64 "li"
#define SCNiLEAST8 "hhi"
#define SCNiLEAST16 "hi"
#define SCNiLEAST32 "i"
#define SCNiLEAST64 "li"
#define SCNiFAST8 "hhi"
#define SCNiFAST16 "li"
#define SCNiFAST32 "li"
#define SCNiFAST64 "li"
#define SCNiMAX "li"
#define SCNiPTR "li"
#define SCNo8 "hho"
#define SCNo16 "ho"
#define SCNo32 "o"
#define SCNo64 "lo"
#define SCNoLEAST8 "hho"
#define SCNoLEAST16 "ho"
#define SCNoLEAST32 "o"
#define SCNoLEAST64 "lo"
#define SCNoFAST8 "hho"
#define SCNoFAST16 "lo"
#define SCNoFAST32 "lo"
#define SCNoFAST64 "lo"
#define SCNoMAX "lo"
#define SCNoPTR "lo"
#define SCNu8 "hhu"
#define SCNu16 "hu"
#define SCNu32 "u"
#define SCNu64 "lu"
#define SCNuLEAST8 "hhu"
#define SCNuLEAST16 "hu"
#define SCNuLEAST32 "u"
#define SCNuLEAST64 "lu"
#define SCNuFAST8 "hhu"
#define SCNuFAST16 "lu"
#define SCNuFAST32 "lu"
#define SCNuFAST64 "lu"
#define SCNuMAX "lu"
#define SCNuPTR "lu"
#define SCNx8 "hhx"
#define SCNx16 "hx"
#define SCNx32 "x"
#define SCNx64 "lx"
#define SCNxLEAST8 "hhx"
#define SCNxLEAST16 "hx"
#define SCNxLEAST32 "x"
#define SCNxLEAST64 "lx"
#define SCNxFAST8 "hhx"
#define SCNxFAST16 "lx"
#define SCNxFAST32 "lx"
#define SCNxFAST64 "lx"
#define SCNxMAX "lx"
#define SCNxPTR "lx"
#endif
`,
	"iso646.h": `
/* gaston built-in <iso646.h> */
#ifndef _ISO646_H
#define _ISO646_H
#define and    &&
#define and_eq &=
#define bitand &
#define bitor  |
#define compl  ~
#define not    !
#define not_eq !=
#define or     ||
#define or_eq  |=
#define xor    ^
#define xor_eq ^=
#endif
`,
	"locale.h": `
/* gaston built-in <locale.h> */
#ifndef _LOCALE_H
#define _LOCALE_H
` + gastonFeatures + `#define NULL 0
struct lconv {
    char *decimal_point;
    char *thousands_sep;
    char *grouping;
    char *int_curr_symbol;
    char *currency_symbol;
    char *mon_decimal_point;
    char *mon_thousands_sep;
    char *mon_grouping;
    char *positive_sign;
    char *negative_sign;
    char int_frac_digits;
    char frac_digits;
    char p_cs_precedes;
    char p_sep_by_space;
    char n_cs_precedes;
    char n_sep_by_space;
    char p_sign_posn;
    char n_sign_posn;
    char int_n_cs_precedes;
    char int_n_sep_by_space;
    char int_n_sign_posn;
    char int_p_cs_precedes;
    char int_p_sep_by_space;
    char int_p_sign_posn;
};
#define LC_ALL      0
#define LC_COLLATE  1
#define LC_CTYPE    2
#define LC_MONETARY 3
#define LC_NUMERIC  4
#define LC_TIME     5
#define LC_MESSAGES 6
char *setlocale(int category, const char *locale);
struct lconv *localeconv(void);
#ifdef _GASTON_POSIX
typedef struct __locale_t *locale_t;
/* The masks and numbers are those of the library's own header. */
#define LC_COLLATE_MASK  (1 << LC_COLLATE)
#define LC_CTYPE_MASK    (1 << LC_CTYPE)
#define LC_MONETARY_MASK (1 << LC_MONETARY)
#define LC_NUMERIC_MASK  (1 << LC_NUMERIC)
#define LC_TIME_MASK     (1 << LC_TIME)
#define LC_MESSAGES_MASK (1 << LC_MESSAGES)
#define LC_ALL_MASK      (LC_COLLATE_MASK | LC_CTYPE_MASK | LC_MONETARY_MASK | \
                          LC_NUMERIC_MASK | LC_TIME_MASK | LC_MESSAGES_MASK)
#define LC_GLOBAL_LOCALE ((locale_t)-1)
locale_t duplocale(locale_t loc);
void freelocale(locale_t loc);
locale_t newlocale(int mask, const char *name, locale_t base);
locale_t uselocale(locale_t loc);
#endif
#endif
`,
	"complex.h": `
/* gaston built-in <complex.h>: the macros, which belong to the compiler, and
   the functions of the default C library. */
#ifndef _COMPLEX_H
#define _COMPLEX_H
#define complex    _Complex
#define _Complex_I 1.0fi
#define I          _Complex_I
#define CMPLX(x, y)  __builtin_complex((double)(x), (double)(y))
#define CMPLXF(x, y) __builtin_complex((float)(x), (float)(y))
#define CMPLXL(x, y) __builtin_complex((long double)(x), (long double)(y))
double _Complex cacos(double _Complex z);
double _Complex casin(double _Complex z);
double _Complex catan(double _Complex z);
double _Complex ccos(double _Complex z);
double _Complex csin(double _Complex z);
double _Complex ctan(double _Complex z);
double _Complex cacosh(double _Complex z);
double _Complex casinh(double _Complex z);
double _Complex catanh(double _Complex z);
double _Complex ccosh(double _Complex z);
double _Complex csinh(double _Complex z);
double _Complex ctanh(double _Complex z);
double _Complex cexp(double _Complex z);
double _Complex clog(double _Complex z);
double _Complex csqrt(double _Complex z);
double _Complex conj(double _Complex z);
double _Complex cproj(double _Complex z);
double _Complex cpow(double _Complex x, double _Complex y);
double cabs(double _Complex z);
double carg(double _Complex z);
double cimag(double _Complex z);
double creal(double _Complex z);
float _Complex cacosf(float _Complex z);
float _Complex casinf(float _Complex z);
float _Complex catanf(float _Complex z);
float _Complex ccosf(float _Complex z);
float _Complex csinf(float _Complex z);
float _Complex ctanf(float _Complex z);
float _Complex cacoshf(float _Complex z);
float _Complex casinhf(float _Complex z);
float _Complex catanhf(float _Complex z);
float _Complex ccoshf(float _Complex z);
float _Complex csinhf(float _Complex z);
float _Complex ctanhf(float _Complex z);
float _Complex cexpf(float _Complex z);
float _Complex clogf(float _Complex z);
float _Complex csqrtf(float _Complex z);
float _Complex conjf(float _Complex z);
float _Complex cprojf(float _Complex z);
float _Complex cpowf(float _Complex x, float _Complex y);
float cabsf(float _Complex z);
float cargf(float _Complex z);
float cimagf(float _Complex z);
float crealf(float _Complex z);
long double _Complex cacosl(long double _Complex z);
long double _Complex casinl(long double _Complex z);
long double _Complex catanl(long double _Complex z);
long double _Complex ccosl(long double _Complex z);
long double _Complex csinl(long double _Complex z);
long double _Complex ctanl(long double _Complex z);
long double _Complex cacoshl(long double _Complex z);
long double _Complex casinhl(long double _Complex z);
long double _Complex catanhl(long double _Complex z);
long double _Complex ccoshl(long double _Complex z);
long double _Complex csinhl(long double _Complex z);
long double _Complex ctanhl(long double _Complex z);
long double _Complex cexpl(long double _Complex z);
long double _Complex clogl(long double _Complex z);
long double _Complex csqrtl(long double _Complex z);
long double _Complex conjl(long double _Complex z);
long double _Complex cprojl(long double _Complex z);
long double _Complex cpowl(long double _Complex x, long double _Complex y);
long double cabsl(long double _Complex z);
long double cargl(long double _Complex z);
long double cimagl(long double _Complex z);
long double creall(long double _Complex z);
#ifdef _GNU_SOURCE
double _Complex clog10(double _Complex z);
float _Complex clog10f(float _Complex z);
long double _Complex clog10l(long double _Complex z);
#endif
#endif /* _COMPLEX_H */
`,
	"stdalign.h": `
/* gaston built-in <stdalign.h> */
#ifndef _STDALIGN_H
#define _STDALIGN_H
#if !defined __STDC_VERSION__ || __STDC_VERSION__ <= 201710L
#define alignas _Alignas
#define alignof _Alignof
#define __alignas_is_defined 1
#define __alignof_is_defined 1
#endif
#endif
`,
	"stdbool.h": `
/* gaston built-in <stdbool.h> */
#ifndef _STDBOOL_H
#define _STDBOOL_H
#if !defined __STDC_VERSION__ || __STDC_VERSION__ <= 201710L
#define bool  _Bool
#define true  1
#define false 0
#endif
#define __bool_true_false_are_defined 1
#endif
`,
	"stdatomic.h": stdatomicHeader,
	"assert.h": `
/* gaston built-in <assert.h> */
#undef assert
#ifdef NDEBUG
# define assert(expr) ((void)0)
#else
# define assert(expr) ((expr) ? (void)0 : __builtin_abort())
#endif
/* A keyword in C23; before C11 a program's own name, as with glibc and musl. */
#if __STDC_VERSION__ >= 201112L && __STDC_VERSION__ <= 201710L
#define static_assert _Static_assert
#endif
`,
	"string.h": `
/* gaston built-in <string.h> */
#ifndef _STRING_H
#define _STRING_H
` + gastonFeatures + `typedef unsigned long size_t;
void *memcpy(void *dst, const void *src, size_t n);
void *memmove(void *dst, const void *src, size_t n);
void *memset(void *s, int c, size_t n);
int   memcmp(const void *s1, const void *s2, size_t n);
void *memchr(const void *s, int c, size_t n);
size_t strlen(const char *s);
char  *strcpy(char *dst, const char *src);
char  *strncpy(char *dst, const char *src, size_t n);
char  *strcat(char *dst, const char *src);
char  *strncat(char *dst, const char *src, size_t n);
int    strcmp(const char *s1, const char *s2);
int    strncmp(const char *s1, const char *s2, size_t n);
char  *strchr(const char *s, int c);
char  *strrchr(const char *s, int c);
char  *strstr(const char *haystack, const char *needle);
char  *strtok(char *str, const char *delim);
char  *strtok_r(char *str, const char *delim, char **saveptr);
size_t strspn(const char *s, const char *accept);
size_t strcspn(const char *s, const char *reject);
char  *strerror(int errnum);
size_t strnlen(const char *s, size_t maxlen);
#define NULL 0
int    strcoll(const char *s1, const char *s2);
size_t strxfrm(char *dst, const char *src, size_t n);
char  *strpbrk(const char *s, const char *accept);
#ifdef _GASTON_POSIX
typedef struct __locale_t *locale_t;
char *stpcpy(char *dst, const char *src);
char *stpncpy(char *dst, const char *src, size_t n);
char *strdup(const char *s);
char *strndup(const char *s, size_t n);
char *strsignal(int sig);
char *strerror_l(int errnum, locale_t loc);
int strcoll_l(const char *s1, const char *s2, locale_t loc);
size_t strxfrm_l(char *dst, const char *src, size_t n, locale_t loc);
void *memmem(const void *haystack, size_t haystacklen, const void *needle, size_t needlelen);
#endif
#ifdef _GASTON_XOPEN
void *memccpy(void *dst, const void *src, int c, size_t n);
#endif
#ifdef _GASTON_BSD
#include <strings.h> /* as musl's <string.h> does */
char *strsep(char **stringp, const char *delim);
size_t strlcat(char *dst, const char *src, size_t size);
size_t strlcpy(char *dst, const char *src, size_t size);
void explicit_bzero(void *s, size_t n);
#endif
#ifdef _GNU_SOURCE
int strverscmp(const char *s1, const char *s2);
char *strchrnul(const char *s, int c);
char *strcasestr(const char *haystack, const char *needle);
void *memrchr(const void *s, int c, size_t n);
void *mempcpy(void *dst, const void *src, size_t n);
#endif
#endif
`,
	"stdio.h":  stdioHeader,
	"wchar.h":  wcharHeader,
	"wctype.h": wctypeHeader,
	"stdlib.h": `
/* gaston built-in <stdlib.h> */
#ifndef _STDLIB_H
#define _STDLIB_H
` + gastonFeatures + `typedef unsigned long size_t;
void *malloc(size_t size);
void *calloc(size_t nmemb, size_t size);
void *realloc(void *ptr, size_t size);
void  free(void *ptr);
void  exit(int status);
void  abort(void);
int   abs(int x);
long  labs(long x);
long  strtol(const char *s, char **end, int base);
unsigned long strtoul(const char *s, char **end, int base);
double strtod(const char *s, char **end);
int   atoi(const char *s);
long  atol(const char *s);
double atof(const char *s);
int   rand(void);
void  srand(unsigned int seed);
void *bsearch(const void *key, const void *base, size_t nmemb, size_t size,
              int (*cmp)(const void *, const void *));
void  qsort(void *base, size_t nmemb, size_t size,
            int (*cmp)(const void *, const void *));
#define alloca(n) __builtin_alloca(n)
#define RAND_MAX 2147483647
#define EXIT_SUCCESS 0
#define EXIT_FAILURE 1
typedef unsigned int wchar_t;
typedef struct { int quot; int rem; } div_t;
typedef struct { long quot; long rem; } ldiv_t;
typedef struct { long long quot; long long rem; } lldiv_t;
#define NULL 0
size_t __locale_mb_cur_max(void);
#define MB_CUR_MAX __locale_mb_cur_max()
long long atoll(const char *s);
float strtof(const char *s, char **end);
long double strtold(const char *s, char **end);
long long strtoll(const char *s, char **end, int base);
unsigned long long strtoull(const char *s, char **end, int base);
void *aligned_alloc(size_t alignment, size_t size);
int   atexit(void (*fn)(void));
int   at_quick_exit(void (*fn)(void));
void  _Exit(int status);
char *getenv(const char *name);
void  quick_exit(int status);
int   system(const char *command);
long long llabs(long long x);
div_t   div(int numer, int denom);
ldiv_t  ldiv(long numer, long denom);
lldiv_t lldiv(long long numer, long long denom);
int    mblen(const char *s, size_t n);
int    mbtowc(wchar_t *pwc, const char *s, size_t n);
int    wctomb(char *s, wchar_t wc);
size_t mbstowcs(wchar_t *dst, const char *src, size_t n);
size_t wcstombs(char *dst, const wchar_t *src, size_t n);
#ifdef _GASTON_POSIX
int setenv(const char *name, const char *value, int overwrite);
int unsetenv(const char *name);
int mkstemp(char *tmpl);
int getsubopt(char **optionp, char *const *tokens, char **valuep);
int rand_r(unsigned int *seed);
#endif
#ifdef _GASTON_XOPEN
long random(void);
void srandom(unsigned int seed);
int putenv(char *string);
char *l64a(long value);
long a64l(const char *s);
double drand48(void);
double erand48(unsigned short xsubi[3]);
long lrand48(void);
long nrand48(unsigned short xsubi[3]);
long mrand48(void);
long jrand48(unsigned short xsubi[3]);
void srand48(long seed);
unsigned short *seed48(unsigned short seed16v[3]);
void lcong48(unsigned short param[7]);
#endif
#ifdef _GASTON_BSD
int clearenv(void);
char *mktemp(char *tmpl);
int mkstemps(char *tmpl, int suffixlen);
int mkostemps(char *tmpl, int suffixlen, int flags);
void *valloc(size_t size);
void *memalign(size_t alignment, size_t size);
void *reallocarray(void *ptr, size_t nmemb, size_t size);
void qsort_r(void *base, size_t nmemb, size_t size,
             int (*cmp)(const void *, const void *, void *), void *arg);
#endif
#ifdef _GNU_SOURCE
struct __locale_t;
char *ecvt(double value, int ndigit, int *decpt, int *sign);
char *fcvt(double value, int ndigit, int *decpt, int *sign);
char *gcvt(double value, int ndigit, char *buf);
float strtof_l(const char *s, char **end, struct __locale_t *loc);
double strtod_l(const char *s, char **end, struct __locale_t *loc);
long double strtold_l(const char *s, char **end, struct __locale_t *loc);
#endif
#endif
`,
	"alloca.h": `
/* gaston built-in <alloca.h> */
#ifndef _ALLOCA_H
#define _ALLOCA_H
#define alloca(n) __builtin_alloca(n)
#endif
`,
	"unistd.h": `
/* gaston built-in <unistd.h> */
#ifndef _UNISTD_H
#define _UNISTD_H
` + gastonFeatures + `typedef long off_t;
typedef long ssize_t;
typedef unsigned long size_t;
typedef int  pid_t;
typedef unsigned int uid_t;
typedef unsigned int gid_t;
typedef long intptr_t;
typedef unsigned useconds_t;
/* musl's <unistd.h> declares neither. */
int open(const char *path, int flags, ...);
int rename(const char *oldpath, const char *newpath);
long sysconf(int name);
#define STDIN_FILENO  0
#define STDOUT_FILENO 1
#define STDERR_FILENO 2

#define SEEK_SET 0
#define SEEK_CUR 1
#define SEEK_END 2
#define SEEK_DATA 3
#define SEEK_HOLE 4

#define NULL ((void*)0)

int pipe(int [2]);
int pipe2(int [2], int);
int close(int);
int dup(int);
int dup2(int, int);
int dup3(int, int, int);
off_t lseek(int, off_t, int);
int fsync(int);
int fdatasync(int);

ssize_t read(int, void *, size_t);
ssize_t write(int, const void *, size_t);
ssize_t pread(int, void *, size_t, off_t);
ssize_t pwrite(int, const void *, size_t, off_t);

int chown(const char *, uid_t, gid_t);
int fchown(int, uid_t, gid_t);
int lchown(const char *, uid_t, gid_t);
int fchownat(int, const char *, uid_t, gid_t, int);

int link(const char *, const char *);
int linkat(int, const char *, int, const char *, int);
int symlink(const char *, const char *);
int symlinkat(const char *, int, const char *);
ssize_t readlink(const char *__restrict, char *__restrict, size_t);
ssize_t readlinkat(int, const char *__restrict, char *__restrict, size_t);
int unlink(const char *);
int unlinkat(int, const char *, int);
int rmdir(const char *);
int truncate(const char *, off_t);
int ftruncate(int, off_t);

#define F_OK 0
#define R_OK 4
#define W_OK 2
#define X_OK 1

int access(const char *, int);
int faccessat(int, const char *, int, int);

int chdir(const char *);
int fchdir(int);
char *getcwd(char *, size_t);

unsigned alarm(unsigned);
unsigned sleep(unsigned);
int pause(void);

_Noreturn void _exit(int);

pid_t getpid(void);
pid_t getppid(void);
pid_t getpgrp(void);
pid_t getpgid(pid_t);
int setpgid(pid_t, pid_t);
pid_t setsid(void);
pid_t getsid(pid_t);
int isatty(int);

uid_t getuid(void);
uid_t geteuid(void);
gid_t getgid(void);
gid_t getegid(void);

int gethostname(char *, size_t);

int getopt(int, char * const [], const char *);
extern char *optarg;
extern int optind, opterr, optopt;

long sysconf(int);

#if defined(_GASTON_XOPEN)
#define F_ULOCK 0
#define F_LOCK  1
#define F_TLOCK 2
#define F_TEST  3
void sync(void);
void swab(const void *__restrict, void *__restrict, ssize_t);
#endif

#if defined(_GASTON_BSD) \
 || (defined(_XOPEN_SOURCE) && _XOPEN_SOURCE+0 < 700)
int usleep(unsigned);
#endif

#if defined(_GASTON_BSD)
#define L_SET 0
#define L_INCR 1
#define L_XTND 2
void *sbrk(intptr_t);
extern int optreset;
#endif

#ifdef _GNU_SOURCE
extern char **environ;
#endif

#if defined(_LARGEFILE64_SOURCE)
#define lseek64 lseek
#define pread64 pread
#define pwrite64 pwrite
#define truncate64 truncate
#define ftruncate64 ftruncate
#define lockf64 lockf
#define off64_t off_t
#endif

#define POSIX_CLOSE_RESTART     0

#define _XOPEN_VERSION          700
#define _XOPEN_UNIX             1
#define _XOPEN_ENH_I18N         1

#define _POSIX_VERSION          200809L
#define _POSIX2_VERSION         _POSIX_VERSION

#define _POSIX_ADVISORY_INFO    _POSIX_VERSION
#define _POSIX_CHOWN_RESTRICTED 1
#define _POSIX_IPV6             _POSIX_VERSION
#define _POSIX_JOB_CONTROL      1
#define _POSIX_MAPPED_FILES     _POSIX_VERSION
#define _POSIX_MEMLOCK          _POSIX_VERSION
#define _POSIX_MEMLOCK_RANGE    _POSIX_VERSION
#define _POSIX_MEMORY_PROTECTION _POSIX_VERSION
#define _POSIX_MESSAGE_PASSING  _POSIX_VERSION
#define _POSIX_FSYNC            _POSIX_VERSION
#define _POSIX_NO_TRUNC         1
#define _POSIX_RAW_SOCKETS      _POSIX_VERSION
#define _POSIX_REALTIME_SIGNALS _POSIX_VERSION
#define _POSIX_REGEXP           1
#define _POSIX_SAVED_IDS        1
#define _POSIX_SHELL            1
#define _POSIX_SPAWN            _POSIX_VERSION
#define _POSIX_VDISABLE         0

#define _POSIX_THREADS          _POSIX_VERSION
#define _POSIX_THREAD_PROCESS_SHARED _POSIX_VERSION
#define _POSIX_THREAD_SAFE_FUNCTIONS _POSIX_VERSION
#define _POSIX_THREAD_ATTR_STACKADDR _POSIX_VERSION
#define _POSIX_THREAD_ATTR_STACKSIZE _POSIX_VERSION
#define _POSIX_THREAD_PRIORITY_SCHEDULING _POSIX_VERSION
#define _POSIX_THREAD_CPUTIME   _POSIX_VERSION
#define _POSIX_TIMERS           _POSIX_VERSION
#define _POSIX_TIMEOUTS         _POSIX_VERSION
#define _POSIX_MONOTONIC_CLOCK  _POSIX_VERSION
#define _POSIX_CPUTIME          _POSIX_VERSION
#define _POSIX_CLOCK_SELECTION  _POSIX_VERSION
#define _POSIX_BARRIERS         _POSIX_VERSION
#define _POSIX_SPIN_LOCKS       _POSIX_VERSION
#define _POSIX_READER_WRITER_LOCKS _POSIX_VERSION
#define _POSIX_ASYNCHRONOUS_IO  _POSIX_VERSION
#define _POSIX_SEMAPHORES       _POSIX_VERSION
#define _POSIX_SHARED_MEMORY_OBJECTS _POSIX_VERSION

#define _POSIX2_C_BIND          _POSIX_VERSION

#define _POSIX_V6_LP64_OFF64  1
#define _POSIX_V7_LP64_OFF64  1

#define _PC_LINK_MAX	0
#define _PC_MAX_CANON	1
#define _PC_MAX_INPUT	2
#define _PC_NAME_MAX	3
#define _PC_PATH_MAX	4
#define _PC_PIPE_BUF	5
#define _PC_CHOWN_RESTRICTED	6
#define _PC_NO_TRUNC	7
#define _PC_VDISABLE	8
#define _PC_SYNC_IO	9
#define _PC_ASYNC_IO	10
#define _PC_PRIO_IO	11
#define _PC_SOCK_MAXBUF	12
#define _PC_FILESIZEBITS	13
#define _PC_REC_INCR_XFER_SIZE	14
#define _PC_REC_MAX_XFER_SIZE	15
#define _PC_REC_MIN_XFER_SIZE	16
#define _PC_REC_XFER_ALIGN	17
#define _PC_ALLOC_SIZE_MIN	18
#define _PC_SYMLINK_MAX	19
#define _PC_2_SYMLINKS	20

#define _SC_ARG_MAX	0
#define _SC_CHILD_MAX	1
#define _SC_CLK_TCK	2
#define _SC_NGROUPS_MAX	3
#define _SC_OPEN_MAX	4
#define _SC_STREAM_MAX	5
#define _SC_TZNAME_MAX	6
#define _SC_JOB_CONTROL	7
#define _SC_SAVED_IDS	8
#define _SC_REALTIME_SIGNALS	9
#define _SC_PRIORITY_SCHEDULING	10
#define _SC_TIMERS	11
#define _SC_ASYNCHRONOUS_IO	12
#define _SC_PRIORITIZED_IO	13
#define _SC_SYNCHRONIZED_IO	14
#define _SC_FSYNC	15
#define _SC_MAPPED_FILES	16
#define _SC_MEMLOCK	17
#define _SC_MEMLOCK_RANGE	18
#define _SC_MEMORY_PROTECTION	19
#define _SC_MESSAGE_PASSING	20
#define _SC_SEMAPHORES	21
#define _SC_SHARED_MEMORY_OBJECTS	22
#define _SC_AIO_LISTIO_MAX	23
#define _SC_AIO_MAX	24
#define _SC_AIO_PRIO_DELTA_MAX	25
#define _SC_DELAYTIMER_MAX	26
#define _SC_MQ_OPEN_MAX	27
#define _SC_MQ_PRIO_MAX	28
#define _SC_VERSION	29
#define _SC_PAGE_SIZE	30
#define _SC_PAGESIZE	30 /* !! */
#define _SC_RTSIG_MAX	31
#define _SC_SEM_NSEMS_MAX	32
#define _SC_SEM_VALUE_MAX	33
#define _SC_SIGQUEUE_MAX	34
#define _SC_TIMER_MAX	35
#define _SC_BC_BASE_MAX	36
#define _SC_BC_DIM_MAX	37
#define _SC_BC_SCALE_MAX	38
#define _SC_BC_STRING_MAX	39
#define _SC_COLL_WEIGHTS_MAX	40
#define _SC_EXPR_NEST_MAX	42
#define _SC_LINE_MAX	43
#define _SC_RE_DUP_MAX	44
#define _SC_2_VERSION	46
#define _SC_2_C_BIND	47
#define _SC_2_C_DEV	48
#define _SC_2_FORT_DEV	49
#define _SC_2_FORT_RUN	50
#define _SC_2_SW_DEV	51
#define _SC_2_LOCALEDEF	52
#define _SC_UIO_MAXIOV	60 /* !! */
#define _SC_IOV_MAX	60
#define _SC_THREADS	67
#define _SC_THREAD_SAFE_FUNCTIONS	68
#define _SC_GETGR_R_SIZE_MAX	69
#define _SC_GETPW_R_SIZE_MAX	70
#define _SC_LOGIN_NAME_MAX	71
#define _SC_TTY_NAME_MAX	72
#define _SC_THREAD_DESTRUCTOR_ITERATIONS	73
#define _SC_THREAD_KEYS_MAX	74
#define _SC_THREAD_STACK_MIN	75
#define _SC_THREAD_THREADS_MAX	76
#define _SC_THREAD_ATTR_STACKADDR	77
#define _SC_THREAD_ATTR_STACKSIZE	78
#define _SC_THREAD_PRIORITY_SCHEDULING	79
#define _SC_THREAD_PRIO_INHERIT	80
#define _SC_THREAD_PRIO_PROTECT	81
#define _SC_THREAD_PROCESS_SHARED	82
#define _SC_NPROCESSORS_CONF	83
#define _SC_NPROCESSORS_ONLN	84
#define _SC_PHYS_PAGES	85
#define _SC_AVPHYS_PAGES	86
#define _SC_ATEXIT_MAX	87
#define _SC_PASS_MAX	88
#define _SC_XOPEN_VERSION	89
#define _SC_XOPEN_XCU_VERSION	90
#define _SC_XOPEN_UNIX	91
#define _SC_XOPEN_CRYPT	92
#define _SC_XOPEN_ENH_I18N	93
#define _SC_XOPEN_SHM	94
#define _SC_2_CHAR_TERM	95
#define _SC_2_UPE	97
#define _SC_XOPEN_XPG2	98
#define _SC_XOPEN_XPG3	99
#define _SC_XOPEN_XPG4	100
#define _SC_NZERO	109
#define _SC_XBS5_ILP32_OFF32	125
#define _SC_XBS5_ILP32_OFFBIG	126
#define _SC_XBS5_LP64_OFF64	127
#define _SC_XBS5_LPBIG_OFFBIG	128
#define _SC_XOPEN_LEGACY	129
#define _SC_XOPEN_REALTIME	130
#define _SC_XOPEN_REALTIME_THREADS	131
#define _SC_ADVISORY_INFO	132
#define _SC_BARRIERS	133
#define _SC_CLOCK_SELECTION	137
#define _SC_CPUTIME	138
#define _SC_THREAD_CPUTIME	139
#define _SC_MONOTONIC_CLOCK	149
#define _SC_READER_WRITER_LOCKS	153
#define _SC_SPIN_LOCKS	154
#define _SC_REGEXP	155
#define _SC_SHELL	157
#define _SC_SPAWN	159
#define _SC_SPORADIC_SERVER	160
#define _SC_THREAD_SPORADIC_SERVER	161
#define _SC_TIMEOUTS	164
#define _SC_TYPED_MEMORY_OBJECTS	165
#define _SC_2_PBS	168
#define _SC_2_PBS_ACCOUNTING	169
#define _SC_2_PBS_LOCATE	170
#define _SC_2_PBS_MESSAGE	171
#define _SC_2_PBS_TRACK	172
#define _SC_SYMLOOP_MAX	173
#define _SC_STREAMS	174
#define _SC_2_PBS_CHECKPOINT	175
#define _SC_V6_ILP32_OFF32	176
#define _SC_V6_ILP32_OFFBIG	177
#define _SC_V6_LP64_OFF64	178
#define _SC_V6_LPBIG_OFFBIG	179
#define _SC_HOST_NAME_MAX	180
#define _SC_TRACE	181
#define _SC_TRACE_EVENT_FILTER	182
#define _SC_TRACE_INHERIT	183
#define _SC_TRACE_LOG	184

#define _SC_IPV6	235
#define _SC_RAW_SOCKETS	236
#define _SC_V7_ILP32_OFF32	237
#define _SC_V7_ILP32_OFFBIG	238
#define _SC_V7_LP64_OFF64	239
#define _SC_V7_LPBIG_OFFBIG	240
#define _SC_SS_REPL_MAX	241
#define _SC_TRACE_EVENT_NAME_MAX	242
#define _SC_TRACE_NAME_MAX	243
#define _SC_TRACE_SYS_MAX	244
#define _SC_TRACE_USER_EVENT_MAX	245
#define _SC_XOPEN_STREAMS	246
#define _SC_THREAD_ROBUST_PRIO_INHERIT	247
#define _SC_THREAD_ROBUST_PRIO_PROTECT	248
#define _SC_MINSIGSTKSZ	249
#define _SC_SIGSTKSZ	250

#define _CS_PATH	0
#define _CS_POSIX_V6_WIDTH_RESTRICTED_ENVS	1
#define _CS_GNU_LIBC_VERSION	2
#define _CS_GNU_LIBPTHREAD_VERSION	3
#define _CS_POSIX_V5_WIDTH_RESTRICTED_ENVS	4
#define _CS_POSIX_V7_WIDTH_RESTRICTED_ENVS	5

#define _CS_POSIX_V6_ILP32_OFF32_CFLAGS	1116
#define _CS_POSIX_V6_ILP32_OFF32_LDFLAGS	1117
#define _CS_POSIX_V6_ILP32_OFF32_LIBS	1118
#define _CS_POSIX_V6_ILP32_OFF32_LINTFLAGS	1119
#define _CS_POSIX_V6_ILP32_OFFBIG_CFLAGS	1120
#define _CS_POSIX_V6_ILP32_OFFBIG_LDFLAGS	1121
#define _CS_POSIX_V6_ILP32_OFFBIG_LIBS	1122
#define _CS_POSIX_V6_ILP32_OFFBIG_LINTFLAGS	1123
#define _CS_POSIX_V6_LP64_OFF64_CFLAGS	1124
#define _CS_POSIX_V6_LP64_OFF64_LDFLAGS	1125
#define _CS_POSIX_V6_LP64_OFF64_LIBS	1126
#define _CS_POSIX_V6_LP64_OFF64_LINTFLAGS	1127
#define _CS_POSIX_V6_LPBIG_OFFBIG_CFLAGS	1128
#define _CS_POSIX_V6_LPBIG_OFFBIG_LDFLAGS	1129
#define _CS_POSIX_V6_LPBIG_OFFBIG_LIBS	1130
#define _CS_POSIX_V6_LPBIG_OFFBIG_LINTFLAGS	1131
#define _CS_POSIX_V7_ILP32_OFF32_CFLAGS	1132
#define _CS_POSIX_V7_ILP32_OFF32_LDFLAGS	1133
#define _CS_POSIX_V7_ILP32_OFF32_LIBS	1134
#define _CS_POSIX_V7_ILP32_OFF32_LINTFLAGS	1135
#define _CS_POSIX_V7_ILP32_OFFBIG_CFLAGS	1136
#define _CS_POSIX_V7_ILP32_OFFBIG_LDFLAGS	1137
#define _CS_POSIX_V7_ILP32_OFFBIG_LIBS	1138
#define _CS_POSIX_V7_ILP32_OFFBIG_LINTFLAGS	1139
#define _CS_POSIX_V7_LP64_OFF64_CFLAGS	1140
#define _CS_POSIX_V7_LP64_OFF64_LDFLAGS	1141
#define _CS_POSIX_V7_LP64_OFF64_LIBS	1142
#define _CS_POSIX_V7_LP64_OFF64_LINTFLAGS	1143
#define _CS_POSIX_V7_LPBIG_OFFBIG_CFLAGS	1144
#define _CS_POSIX_V7_LPBIG_OFFBIG_LDFLAGS	1145
#define _CS_POSIX_V7_LPBIG_OFFBIG_LIBS	1146
#define _CS_POSIX_V7_LPBIG_OFFBIG_LINTFLAGS	1147
#define _CS_V6_ENV	1148
#define _CS_V7_ENV	1149
#define _CS_POSIX_V7_THREADS_CFLAGS	1150
#define _CS_POSIX_V7_THREADS_LDFLAGS	1151
#endif
`,
	"sched.h": `
/* gaston built-in <sched.h> */
#ifndef _SCHED_H
#define _SCHED_H
int sched_yield(void);
#endif
`,
	"errno.h": `
/* gaston built-in <errno.h> */
#ifndef _ERRNO_H
#define _ERRNO_H
extern int errno;
#define EPERM 1
#define ENOENT 2
#define ESRCH 3
#define EINTR 4
#define EIO 5
#define ENXIO 6
#define E2BIG 7
#define ENOEXEC 8
#define EBADF 9
#define ECHILD 10
#define EAGAIN 11
#define ENOMEM 12
#define EACCES 13
#define EFAULT 14
#define ENOTBLK 15
#define EBUSY 16
#define EEXIST 17
#define EXDEV 18
#define ENODEV 19
#define ENOTDIR 20
#define EISDIR 21
#define EINVAL 22
#define ENFILE 23
#define EMFILE 24
#define ENOTTY 25
#define ETXTBSY 26
#define EFBIG 27
#define ENOSPC 28
#define ESPIPE 29
#define EROFS 30
#define EMLINK 31
#define EPIPE 32
#define EDOM 33
#define ERANGE 34
#define EDEADLK 35
#define ENAMETOOLONG 36
#define ENOLCK 37
#define ENOSYS 38
#define ENOTEMPTY 39
#define ELOOP 40
#define ENOMSG 42
#define EIDRM 43
#define ECHRNG 44
#define EL2NSYNC 45
#define EL3HLT 46
#define EL3RST 47
#define ELNRNG 48
#define EUNATCH 49
#define ENOCSI 50
#define EL2HLT 51
#define EBADE 52
#define EBADR 53
#define EXFULL 54
#define ENOANO 55
#define EBADRQC 56
#define EBADSLT 57
#define EBFONT 59
#define ENOSTR 60
#define ENODATA 61
#define ETIME 62
#define ENOSR 63
#define ENONET 64
#define ENOPKG 65
#define EREMOTE 66
#define ENOLINK 67
#define EADV 68
#define ESRMNT 69
#define ECOMM 70
#define EPROTO 71
#define EMULTIHOP 72
#define EDOTDOT 73
#define EBADMSG 74
#define EOVERFLOW 75
#define ENOTUNIQ 76
#define EBADFD 77
#define EREMCHG 78
#define ELIBACC 79
#define ELIBBAD 80
#define ELIBSCN 81
#define ELIBMAX 82
#define ELIBEXEC 83
#define EILSEQ 84
#define ERESTART 85
#define ESTRPIPE 86
#define EUSERS 87
#define ENOTSOCK 88
#define EDESTADDRREQ 89
#define EMSGSIZE 90
#define EPROTOTYPE 91
#define ENOPROTOOPT 92
#define EPROTONOSUPPORT 93
#define ESOCKTNOSUPPORT 94
#define EOPNOTSUPP 95
#define EPFNOSUPPORT 96
#define EAFNOSUPPORT 97
#define EADDRINUSE 98
#define EADDRNOTAVAIL 99
#define ENETDOWN 100
#define ENETUNREACH 101
#define ENETRESET 102
#define ECONNABORTED 103
#define ECONNRESET 104
#define ENOBUFS 105
#define EISCONN 106
#define ENOTCONN 107
#define ESHUTDOWN 108
#define ETOOMANYREFS 109
#define ETIMEDOUT 110
#define ECONNREFUSED 111
#define EHOSTDOWN 112
#define EHOSTUNREACH 113
#define EALREADY 114
#define EINPROGRESS 115
#define ESTALE 116
#define EUCLEAN 117
#define ENOTNAM 118
#define ENAVAIL 119
#define EISNAM 120
#define EREMOTEIO 121
#define EDQUOT 122
#define ENOMEDIUM 123
#define EMEDIUMTYPE 124
#define ECANCELED 125
#define ENOKEY 126
#define EKEYEXPIRED 127
#define EKEYREVOKED 128
#define EKEYREJECTED 129
#define EOWNERDEAD 130
#define ENOTRECOVERABLE 131
#define ERFKILL 132
#define EHWPOISON 133
#define EDEADLOCK EDEADLK
#define ENOTSUP EOPNOTSUPP
#define EWOULDBLOCK EAGAIN
#endif
`,
	"setjmp.h": `
/* gaston built-in <setjmp.h> */
#ifndef _SETJMP_H
#define _SETJMP_H
typedef long jmp_buf[22];
int  setjmp(jmp_buf env);
void longjmp(jmp_buf env, int val);
#endif
`,
	"sys/stat.h": `
/* gaston built-in <sys/stat.h> */
#ifndef _SYS_STAT_H
#define _SYS_STAT_H
` + gastonFeatures + `typedef unsigned long dev_t;
typedef unsigned long ino_t;
typedef unsigned int mode_t;
typedef unsigned int nlink_t;
typedef unsigned int uid_t;
typedef unsigned int gid_t;
typedef long off_t;
typedef long time_t;
typedef int blksize_t;
typedef long blkcnt_t;
#ifndef _STRUCT_TIMESPEC
#define _STRUCT_TIMESPEC
struct timespec { time_t tv_sec; long tv_nsec; };
#endif
struct stat {
	dev_t st_dev;
	ino_t st_ino;
	mode_t st_mode;
	nlink_t st_nlink;
	uid_t st_uid;
	gid_t st_gid;
	dev_t st_rdev;
	unsigned long __pad;
	off_t st_size;
	blksize_t st_blksize;
	int __pad2;
	blkcnt_t st_blocks;
	struct timespec st_atim;
	struct timespec st_mtim;
	struct timespec st_ctim;
	unsigned __unused[2];
};

#define st_atime st_atim.tv_sec
#define st_mtime st_mtim.tv_sec
#define st_ctime st_ctim.tv_sec

#define S_IFMT  0170000

#define S_IFDIR 0040000
#define S_IFCHR 0020000
#define S_IFBLK 0060000
#define S_IFREG 0100000
#define S_IFIFO 0010000
#define S_IFLNK 0120000
#define S_IFSOCK 0140000

#define S_TYPEISMQ(buf)  0
#define S_TYPEISSEM(buf) 0
#define S_TYPEISSHM(buf) 0
#define S_TYPEISTMO(buf) 0

#define S_ISDIR(mode)  (((mode) & S_IFMT) == S_IFDIR)
#define S_ISCHR(mode)  (((mode) & S_IFMT) == S_IFCHR)
#define S_ISBLK(mode)  (((mode) & S_IFMT) == S_IFBLK)
#define S_ISREG(mode)  (((mode) & S_IFMT) == S_IFREG)
#define S_ISFIFO(mode) (((mode) & S_IFMT) == S_IFIFO)
#define S_ISLNK(mode)  (((mode) & S_IFMT) == S_IFLNK)
#define S_ISSOCK(mode) (((mode) & S_IFMT) == S_IFSOCK)

#ifndef S_IRUSR
#define S_ISUID 04000
#define S_ISGID 02000
#define S_ISVTX 01000
#define S_IRUSR 0400
#define S_IWUSR 0200
#define S_IXUSR 0100
#define S_IRWXU 0700
#define S_IRGRP 0040
#define S_IWGRP 0020
#define S_IXGRP 0010
#define S_IRWXG 0070
#define S_IROTH 0004
#define S_IWOTH 0002
#define S_IXOTH 0001
#define S_IRWXO 0007
#endif

#define UTIME_NOW  0x3fffffff
#define UTIME_OMIT 0x3ffffffe

int stat(const char *__restrict, struct stat *__restrict);
int fstat(int, struct stat *);
int lstat(const char *__restrict, struct stat *__restrict);
int fstatat(int, const char *__restrict, struct stat *__restrict, int);
int chmod(const char *, mode_t);
int fchmod(int, mode_t);
mode_t umask(mode_t);
int mkdir(const char *, mode_t);
int mkfifo(const char *, mode_t);
int mkdirat(int, const char *, mode_t);
int mkfifoat(int, const char *, mode_t);

#if defined(_GASTON_XOPEN)
int mknod(const char *, mode_t, dev_t);
int mknodat(int, const char *, mode_t, dev_t);
#endif

int futimens(int, const struct timespec [2]);
int utimensat(int, const char *, const struct timespec [2], int);

#if defined(_GASTON_BSD)
#define S_IREAD S_IRUSR
#define S_IWRITE S_IWUSR
#define S_IEXEC S_IXUSR
#endif

#if defined(_GNU_SOURCE)
#define STATX_TYPE 1U
#define STATX_MODE 2U
#define STATX_NLINK 4U
#define STATX_UID 8U
#define STATX_GID 0x10U
#define STATX_ATIME 0x20U
#define STATX_MTIME 0x40U
#define STATX_CTIME 0x80U
#define STATX_INO 0x100U
#define STATX_SIZE 0x200U
#define STATX_BLOCKS 0x400U
#define STATX_BASIC_STATS 0x7ffU
#define STATX_BTIME 0x800U
#define STATX_ALL 0xfffU

struct statx_timestamp {
	long tv_sec;
	unsigned int tv_nsec, __pad;
};

struct statx {
	unsigned int stx_mask;
	unsigned int stx_blksize;
	unsigned long stx_attributes;
	unsigned int stx_nlink;
	unsigned int stx_uid;
	unsigned int stx_gid;
	unsigned short stx_mode;
	unsigned short __pad0[1];
	unsigned long stx_ino;
	unsigned long stx_size;
	unsigned long stx_blocks;
	unsigned long stx_attributes_mask;
	struct statx_timestamp stx_atime;
	struct statx_timestamp stx_btime;
	struct statx_timestamp stx_ctime;
	struct statx_timestamp stx_mtime;
	unsigned int stx_rdev_major;
	unsigned int stx_rdev_minor;
	unsigned int stx_dev_major;
	unsigned int stx_dev_minor;
	unsigned long __pad1[14];
};

#endif

#if defined(_LARGEFILE64_SOURCE)
#define stat64 stat
#define fstat64 fstat
#define lstat64 lstat
#define fstatat64 fstatat
#define blkcnt64_t blkcnt_t
#define fsblkcnt64_t fsblkcnt_t
#define fsfilcnt64_t fsfilcnt_t
#define ino64_t ino_t
#define off64_t off_t
#endif

#endif
`,
	"fcntl.h": `
/* gaston built-in <fcntl.h> */
#ifndef _FCNTL_H
#define _FCNTL_H
` + gastonFeatures + `typedef long off_t;
typedef int pid_t;
typedef unsigned int mode_t;
#ifdef _GNU_SOURCE
typedef unsigned long size_t;
typedef long ssize_t;
#endif

struct flock {
    short l_type;
    short l_whence;
    off_t l_start;
    off_t l_len;
    pid_t l_pid;
};

int creat(const char *path, mode_t mode);
int fcntl(int fd, int cmd, ...);
int open(const char *path, int flags, ...);
int openat(int dirfd, const char *path, int flags, ...);

/* aarch64's values */
#define O_CREAT        0100
#define O_EXCL         0200
#define O_NOCTTY       0400
#define O_TRUNC       01000
#define O_APPEND      02000
#define O_NONBLOCK    04000
#define O_DSYNC      010000
#define O_SYNC     04010000
#define O_RSYNC    04010000
#define O_DIRECTORY  040000
#define O_NOFOLLOW  0100000
#define O_CLOEXEC  02000000

#define O_ASYNC      020000
#define O_DIRECT    0200000
#define O_LARGEFILE 0400000
#define O_NOATIME  01000000
#define O_PATH    010000000
#define O_TMPFILE 020040000
#define O_NDELAY O_NONBLOCK

#define F_DUPFD  0
#define F_GETFD  1
#define F_SETFD  2
#define F_GETFL  3
#define F_SETFL  4
#define F_GETLK  5
#define F_SETLK  6
#define F_SETLKW 7
#define F_SETOWN 8
#define F_GETOWN 9
#define F_SETSIG 10
#define F_GETSIG 11

#define F_SETOWN_EX 15
#define F_GETOWN_EX 16

#define F_GETOWNER_UIDS 17

#define O_SEARCH   O_PATH
#define O_EXEC     O_PATH
#define O_TTY_INIT 0

#define O_ACCMODE (03|O_SEARCH)
#define O_RDONLY  00
#define O_WRONLY  01
#define O_RDWR    02

#define F_OFD_GETLK 36
#define F_OFD_SETLK 37
#define F_OFD_SETLKW 38

#define F_DUPFD_CLOEXEC 1030

#define F_RDLCK 0
#define F_WRLCK 1
#define F_UNLCK 2

#define FD_CLOEXEC 1

#define AT_FDCWD (-100)
#define AT_SYMLINK_NOFOLLOW 0x100
#define AT_REMOVEDIR 0x200
#define AT_SYMLINK_FOLLOW 0x400
#define AT_EACCESS 0x200

#define POSIX_FADV_NORMAL     0
#define POSIX_FADV_RANDOM     1
#define POSIX_FADV_SEQUENTIAL 2
#define POSIX_FADV_WILLNEED   3
#ifndef POSIX_FADV_DONTNEED
#define POSIX_FADV_DONTNEED   4
#define POSIX_FADV_NOREUSE    5
#endif

#undef SEEK_SET
#undef SEEK_CUR
#undef SEEK_END
#define SEEK_SET 0
#define SEEK_CUR 1
#define SEEK_END 2

#ifndef S_IRUSR
#define S_ISUID 04000
#define S_ISGID 02000
#define S_ISVTX 01000
#define S_IRUSR 0400
#define S_IWUSR 0200
#define S_IXUSR 0100
#define S_IRWXU 0700
#define S_IRGRP 0040
#define S_IWGRP 0020
#define S_IXGRP 0010
#define S_IRWXG 0070
#define S_IROTH 0004
#define S_IWOTH 0002
#define S_IXOTH 0001
#define S_IRWXO 0007
#endif

#ifdef _GASTON_BSD
#define AT_NO_AUTOMOUNT 0x800
#define AT_EMPTY_PATH 0x1000
#define AT_STATX_SYNC_TYPE 0x6000
#define AT_STATX_SYNC_AS_STAT 0x0000
#define AT_STATX_FORCE_SYNC 0x2000
#define AT_STATX_DONT_SYNC 0x4000
#define AT_RECURSIVE 0x8000

#define FAPPEND O_APPEND
#define FFSYNC O_SYNC
#define FASYNC O_ASYNC
#define FNONBLOCK O_NONBLOCK
#define FNDELAY O_NDELAY

#define F_OK 0
#define R_OK 4
#define W_OK 2
#define X_OK 1
#define F_ULOCK 0
#define F_LOCK  1
#define F_TLOCK 2
#define F_TEST  3

#define F_SETLEASE	1024
#define F_GETLEASE	1025
#define F_NOTIFY	1026
#define F_CANCELLK	1029
#define F_SETPIPE_SZ	1031
#define F_GETPIPE_SZ	1032
#define F_ADD_SEALS	1033
#define F_GET_SEALS	1034

#define F_SEAL_SEAL	0x0001
#define F_SEAL_SHRINK	0x0002
#define F_SEAL_GROW	0x0004
#define F_SEAL_WRITE	0x0008
#define F_SEAL_FUTURE_WRITE	0x0010

#define F_GET_RW_HINT		1035
#define F_SET_RW_HINT		1036
#define F_GET_FILE_RW_HINT	1037
#define F_SET_FILE_RW_HINT	1038

#define RWF_WRITE_LIFE_NOT_SET	0
#define RWH_WRITE_LIFE_NONE	1
#define RWH_WRITE_LIFE_SHORT	2
#define RWH_WRITE_LIFE_MEDIUM	3
#define RWH_WRITE_LIFE_LONG	4
#define RWH_WRITE_LIFE_EXTREME	5

#define DN_ACCESS	0x00000001
#define DN_MODIFY	0x00000002
#define DN_CREATE	0x00000004
#define DN_DELETE	0x00000008
#define DN_RENAME	0x00000010
#define DN_ATTRIB	0x00000020
#define DN_MULTISHOT	0x80000000

#endif

#if defined(_GNU_SOURCE)
#define F_OWNER_TID 0
#define F_OWNER_PID 1
#define F_OWNER_PGRP 2
#define F_OWNER_GID 2
struct file_handle {
	unsigned handle_bytes;
	int handle_type;
	unsigned char f_handle[];
};
struct f_owner_ex {
	int type;
	pid_t pid;
};
#define FALLOC_FL_KEEP_SIZE 1
#define FALLOC_FL_PUNCH_HOLE 2
#define MAX_HANDLE_SZ 128
#define SYNC_FILE_RANGE_WAIT_BEFORE 1
#define SYNC_FILE_RANGE_WRITE 2
#define SYNC_FILE_RANGE_WAIT_AFTER 4
#define SPLICE_F_MOVE 1
#define SPLICE_F_NONBLOCK 2
#define SPLICE_F_MORE 4
#define SPLICE_F_GIFT 8
#define loff_t off_t
#endif

#if defined(_LARGEFILE64_SOURCE)
#define F_GETLK64 F_GETLK
#define F_SETLK64 F_SETLK
#define F_SETLKW64 F_SETLKW
#define flock64 flock
#define open64 open
#define openat64 openat
#define creat64 creat
#define lockf64 lockf
#define posix_fadvise64 posix_fadvise
#define posix_fallocate64 posix_fallocate
#define off64_t off_t
#if defined(_GNU_SOURCE)
#define fallocate64 fallocate
#endif
#endif

#endif
`,
	"math.h": `
/* gaston built-in <math.h> */
#ifndef _MATH_H
#define _MATH_H
typedef float float_t;
typedef double double_t;
double acos(double x);
double asin(double x);
double atan(double x);
double cos(double x);
double sin(double x);
double tan(double x);
double acosh(double x);
double asinh(double x);
double atanh(double x);
double cosh(double x);
double sinh(double x);
double tanh(double x);
double exp(double x);
double exp2(double x);
double expm1(double x);
double log(double x);
double log10(double x);
double log1p(double x);
double log2(double x);
double logb(double x);
double cbrt(double x);
double fabs(double x);
double sqrt(double x);
double erf(double x);
double erfc(double x);
double lgamma(double x);
double tgamma(double x);
double ceil(double x);
double floor(double x);
double nearbyint(double x);
double rint(double x);
double round(double x);
double trunc(double x);
double atan2(double x, double y);
double hypot(double x, double y);
double pow(double x, double y);
double fmod(double x, double y);
double remainder(double x, double y);
double copysign(double x, double y);
double nextafter(double x, double y);
double nexttoward(double x, long double y);
float nexttowardf(float x, long double y);
long double nexttowardl(long double x, long double y);
double fdim(double x, double y);
double fmax(double x, double y);
double fmin(double x, double y);
double fma(double x, double y, double z);
double frexp(double x, int *exp);
double ldexp(double x, int exp);
double modf(double x, double *iptr);
double scalbn(double x, int n);
double scalbln(double x, long n);
int ilogb(double x);
long lrint(double x);
long long llrint(double x);
long lround(double x);
long long llround(double x);
double remquo(double x, double y, int *quo);
double nan(const char *tag);
float acosf(float x);
float asinf(float x);
float atanf(float x);
float cosf(float x);
float sinf(float x);
float tanf(float x);
float acoshf(float x);
float asinhf(float x);
float atanhf(float x);
float coshf(float x);
float sinhf(float x);
float tanhf(float x);
float expf(float x);
float exp2f(float x);
float expm1f(float x);
float logf(float x);
float log10f(float x);
float log1pf(float x);
float log2f(float x);
float logbf(float x);
float cbrtf(float x);
float fabsf(float x);
float sqrtf(float x);
float erff(float x);
float erfcf(float x);
float lgammaf(float x);
float tgammaf(float x);
float ceilf(float x);
float floorf(float x);
float nearbyintf(float x);
float rintf(float x);
float roundf(float x);
float truncf(float x);
float atan2f(float x, float y);
float hypotf(float x, float y);
float powf(float x, float y);
float fmodf(float x, float y);
float remainderf(float x, float y);
float copysignf(float x, float y);
float nextafterf(float x, float y);
float fdimf(float x, float y);
float fmaxf(float x, float y);
float fminf(float x, float y);
float fmaf(float x, float y, float z);
float frexpf(float x, int *exp);
float ldexpf(float x, int exp);
float modff(float x, float *iptr);
float scalbnf(float x, int n);
float scalblnf(float x, long n);
int ilogbf(float x);
long lrintf(float x);
long long llrintf(float x);
long lroundf(float x);
long long llroundf(float x);
float remquof(float x, float y, int *quo);
float nanf(const char *tag);
long double acosl(long double x);
long double asinl(long double x);
long double atanl(long double x);
long double cosl(long double x);
long double sinl(long double x);
long double tanl(long double x);
long double acoshl(long double x);
long double asinhl(long double x);
long double atanhl(long double x);
long double coshl(long double x);
long double sinhl(long double x);
long double tanhl(long double x);
long double expl(long double x);
long double exp2l(long double x);
long double expm1l(long double x);
long double logl(long double x);
long double log10l(long double x);
long double log1pl(long double x);
long double log2l(long double x);
long double logbl(long double x);
long double cbrtl(long double x);
long double fabsl(long double x);
long double sqrtl(long double x);
long double erfl(long double x);
long double erfcl(long double x);
long double lgammal(long double x);
long double tgammal(long double x);
long double ceill(long double x);
long double floorl(long double x);
long double nearbyintl(long double x);
long double rintl(long double x);
long double roundl(long double x);
long double truncl(long double x);
long double atan2l(long double x, long double y);
long double hypotl(long double x, long double y);
long double powl(long double x, long double y);
long double fmodl(long double x, long double y);
long double remainderl(long double x, long double y);
long double copysignl(long double x, long double y);
long double nextafterl(long double x, long double y);
long double fdiml(long double x, long double y);
long double fmaxl(long double x, long double y);
long double fminl(long double x, long double y);
long double fmal(long double x, long double y, long double z);
long double frexpl(long double x, int *exp);
long double ldexpl(long double x, int exp);
long double modfl(long double x, long double *iptr);
long double scalbnl(long double x, int n);
long double scalblnl(long double x, long n);
int ilogbl(long double x);
long lrintl(long double x);
long long llrintl(long double x);
long lroundl(long double x);
long long llroundl(long double x);
long double remquol(long double x, long double y, int *quo);
long double nanl(const char *tag);
#define HUGE_VAL  __builtin_huge_val()
#define HUGE_VALF __builtin_huge_valf()
#define HUGE_VALL __builtin_huge_vall()
#define NAN       __builtin_nanf("")
#define INFINITY  __builtin_inff()
/* The numbers are glibc's and picolibc's, which agree. */
#define FP_NAN       0
#define FP_INFINITE  1
#define FP_ZERO      2
#define FP_SUBNORMAL 3
#define FP_NORMAL    4
#define FP_ILOGB0    (-2147483647)
#define FP_ILOGBNAN  2147483647
#define FP_FAST_FMA  1
#define FP_FAST_FMAF 1
#define MATH_ERRNO     1
#define MATH_ERREXCEPT 2
#define math_errhandling (MATH_ERRNO | MATH_ERREXCEPT)
#define fpclassify(x) __builtin_fpclassify(FP_NAN, FP_INFINITE, FP_NORMAL, FP_SUBNORMAL, FP_ZERO, x)
#define isfinite(x)   __builtin_isfinite(x)
#define isinf(x)      __builtin_isinf_sign(x)
#define isnan(x)      __builtin_isnan(x)
#define isnormal(x)   __builtin_isnormal(x)
#define signbit(x)    __builtin_signbit(x)
#define isgreater(x, y)      __builtin_isgreater(x, y)
#define isgreaterequal(x, y) __builtin_isgreaterequal(x, y)
#define isless(x, y)         __builtin_isless(x, y)
#define islessequal(x, y)    __builtin_islessequal(x, y)
#define islessgreater(x, y)  __builtin_islessgreater(x, y)
#define isunordered(x, y)    __builtin_isunordered(x, y)
#define M_E        2.71828182845904523536
#define M_LOG2E    1.44269504088896340736
#define M_LOG10E   0.434294481903251827651
#define M_LN2      0.693147180559945309417
#define M_LN10     2.30258509299404568402
#define M_PI       3.14159265358979323846
#define M_PI_2     1.57079632679489661923
#define M_PI_4     0.785398163397448309616
#define M_1_PI     0.318309886183790671538
#define M_2_PI     0.636619772367581343076
#define M_2_SQRTPI 1.12837916709551257390
#define M_SQRT2    1.41421356237309504880
#define M_SQRT1_2  0.707106781186547524401
/* The functions beyond ISO C that the default runtime's library has, each when
 * musl's <math.h> declares it: the XSI and BSD ones also with no feature macro
 * outside -std=cNN. */
#if defined(_GNU_SOURCE) || defined(_BSD_SOURCE) || defined(_DEFAULT_SOURCE) || \
    (!defined(__STRICT_ANSI__) && !defined(_POSIX_SOURCE) && !defined(_POSIX_C_SOURCE) && !defined(_XOPEN_SOURCE))
#define _GASTON_MATH_BSD 1
#endif
#if defined(_GASTON_MATH_BSD) || defined(_XOPEN_SOURCE)
extern int signgam;
double j0(double x);
double j1(double x);
double jn(int n, double x);
double y0(double x);
double y1(double x);
double yn(int n, double x);
#endif
#ifdef _GASTON_MATH_BSD
double drem(double x, double y);
float dremf(float x, float y);
int finite(double x);
int finitef(float x);
double scalb(double x, double n);
float scalbf(float x, float n);
double significand(double x);
float significandf(float x);
double lgamma_r(double x, int *sign);
float lgammaf_r(float x, int *sign);
float j0f(float x);
float j1f(float x);
float jnf(int n, float x);
float y0f(float x);
float y1f(float x);
float ynf(int n, float x);
#endif
#ifdef _GNU_SOURCE
void sincos(double x, double *sin, double *cos);
void sincosf(float x, float *sin, float *cos);
void sincosl(long double x, long double *sin, long double *cos);
long double lgammal_r(long double x, int *sign);
double exp10(double x);
float exp10f(float x);
long double exp10l(long double x);
double pow10(double x);
float pow10f(float x);
long double pow10l(long double x);
#endif
#endif
`,
	"tgmath.h": `
/* gaston built-in <tgmath.h>. Each macro calls the function that C11 7.25
   names for the types of its arguments, as gcc's does with glibc's header:
   the long double one if an argument that counts is long double, the double
   one if one is double or of an integer type, else the float one, and the
   complex one if one is complex. The result has the type of that function.
   An argument is evaluated once: _Generic does not evaluate what it selects
   by. */
#ifndef _TGMATH_H
#define _TGMATH_H
#include <math.h>
#include <complex.h>

/* A value of the type that x stands for: its own if it is a floating one,
   double or double _Complex if it is an integer one. */
#define __tg_type(x) _Generic((x), float: 0.0f, long double: 0.0L, \
	float _Complex: 0.0fi, long double _Complex: 0.0Li, default: (x) + 0.0)
/* What a macro of real functions only selects for a complex argument: the
   call is an error that names it. */
void __tgmath_real_function_with_complex_argument(void);
#define __tg_real(t, fn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	default: __tgmath_real_function_with_complex_argument)
#define __tg_cplx(t, fn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	float _Complex: fn##f, double _Complex: fn, long double _Complex: fn##l)
#define __tg_both(t, fn, cfn) _Generic((t), float: fn##f, double: fn, long double: fn##l, \
	float _Complex: cfn##f, double _Complex: cfn, long double _Complex: cfn##l)
#define __tg_1(x)       __tg_type(x)
#define __tg_2(x, y)    (__tg_type(x) + __tg_type(y))
#define __tg_3(x, y, z) (__tg_type(x) + __tg_type(y) + __tg_type(z))
#define acos(x) __tg_both(__tg_1(x), acos, cacos)(x)
#define asin(x) __tg_both(__tg_1(x), asin, casin)(x)
#define atan(x) __tg_both(__tg_1(x), atan, catan)(x)
#define acosh(x) __tg_both(__tg_1(x), acosh, cacosh)(x)
#define asinh(x) __tg_both(__tg_1(x), asinh, casinh)(x)
#define atanh(x) __tg_both(__tg_1(x), atanh, catanh)(x)
#define cos(x) __tg_both(__tg_1(x), cos, ccos)(x)
#define sin(x) __tg_both(__tg_1(x), sin, csin)(x)
#define tan(x) __tg_both(__tg_1(x), tan, ctan)(x)
#define cosh(x) __tg_both(__tg_1(x), cosh, ccosh)(x)
#define sinh(x) __tg_both(__tg_1(x), sinh, csinh)(x)
#define tanh(x) __tg_both(__tg_1(x), tanh, ctanh)(x)
#define exp(x) __tg_both(__tg_1(x), exp, cexp)(x)
#define log(x) __tg_both(__tg_1(x), log, clog)(x)
#define sqrt(x) __tg_both(__tg_1(x), sqrt, csqrt)(x)
#define fabs(x) __tg_both(__tg_1(x), fabs, cabs)(x)
#define pow(x, y) __tg_both(__tg_2(x, y), pow, cpow)(x, y)
#define carg(x) __tg_cplx(__tg_1(x), carg)(x)
#define cimag(x) __tg_cplx(__tg_1(x), cimag)(x)
#define conj(x) __tg_cplx(__tg_1(x), conj)(x)
#define cproj(x) __tg_cplx(__tg_1(x), cproj)(x)
#define creal(x) __tg_cplx(__tg_1(x), creal)(x)
#define cbrt(x) __tg_real(__tg_1(x), cbrt)(x)
#define ceil(x) __tg_real(__tg_1(x), ceil)(x)
#define erf(x) __tg_real(__tg_1(x), erf)(x)
#define erfc(x) __tg_real(__tg_1(x), erfc)(x)
#define exp2(x) __tg_real(__tg_1(x), exp2)(x)
#define expm1(x) __tg_real(__tg_1(x), expm1)(x)
#define floor(x) __tg_real(__tg_1(x), floor)(x)
#define ilogb(x) __tg_real(__tg_1(x), ilogb)(x)
#define lgamma(x) __tg_real(__tg_1(x), lgamma)(x)
#define llrint(x) __tg_real(__tg_1(x), llrint)(x)
#define llround(x) __tg_real(__tg_1(x), llround)(x)
#define log10(x) __tg_real(__tg_1(x), log10)(x)
#define log1p(x) __tg_real(__tg_1(x), log1p)(x)
#define log2(x) __tg_real(__tg_1(x), log2)(x)
#define logb(x) __tg_real(__tg_1(x), logb)(x)
#define lrint(x) __tg_real(__tg_1(x), lrint)(x)
#define lround(x) __tg_real(__tg_1(x), lround)(x)
#define nearbyint(x) __tg_real(__tg_1(x), nearbyint)(x)
#define rint(x) __tg_real(__tg_1(x), rint)(x)
#define round(x) __tg_real(__tg_1(x), round)(x)
#define tgamma(x) __tg_real(__tg_1(x), tgamma)(x)
#define trunc(x) __tg_real(__tg_1(x), trunc)(x)
#define atan2(x, y) __tg_real(__tg_2(x, y), atan2)(x, y)
#define copysign(x, y) __tg_real(__tg_2(x, y), copysign)(x, y)
#define fdim(x, y) __tg_real(__tg_2(x, y), fdim)(x, y)
#define fmax(x, y) __tg_real(__tg_2(x, y), fmax)(x, y)
#define fmin(x, y) __tg_real(__tg_2(x, y), fmin)(x, y)
#define fmod(x, y) __tg_real(__tg_2(x, y), fmod)(x, y)
#define hypot(x, y) __tg_real(__tg_2(x, y), hypot)(x, y)
#define nextafter(x, y) __tg_real(__tg_2(x, y), nextafter)(x, y)
#define remainder(x, y) __tg_real(__tg_2(x, y), remainder)(x, y)
#define frexp(x, y) __tg_real(__tg_1(x), frexp)(x, y)
#define ldexp(x, y) __tg_real(__tg_1(x), ldexp)(x, y)
#define nexttoward(x, y) __tg_real(__tg_1(x), nexttoward)(x, y)
#define scalbn(x, y) __tg_real(__tg_1(x), scalbn)(x, y)
#define scalbln(x, y) __tg_real(__tg_1(x), scalbln)(x, y)
#define fma(x, y, z) __tg_real(__tg_3(x, y, z), fma)(x, y, z)
#define remquo(x, y, q) __tg_real(__tg_2(x, y), remquo)(x, y, q)
#endif /* _TGMATH_H */
`,
	"time.h": `
/* gaston built-in <time.h> */
#ifndef _TIME_H
#define _TIME_H
` + gastonFeatures + `typedef unsigned long size_t;
typedef long time_t;
typedef long clock_t;
typedef long suseconds_t;
#ifndef _STRUCT_TIMESPEC
#define _STRUCT_TIMESPEC
struct timespec { time_t tv_sec; long tv_nsec; };
#endif
struct timeval { time_t tv_sec; suseconds_t tv_usec; };
struct tm {
    int tm_sec; int tm_min; int tm_hour;
    int tm_mday; int tm_mon; int tm_year;
    int tm_wday; int tm_yday; int tm_isdst;
};
time_t time(time_t *t);
clock_t clock(void);
double difftime(time_t t1, time_t t0);
struct tm *localtime(const time_t *t);
struct tm *gmtime(const time_t *t);
time_t mktime(struct tm *tm);
int gettimeofday(struct timeval *tv, void *tz);
int clock_gettime(int clk_id, struct timespec *tp);
int nanosleep(const struct timespec *req, struct timespec *rem);
size_t strftime(char *s, size_t max, const char *fmt, const struct tm *tm);
#define CLOCK_REALTIME  0
#define CLOCK_MONOTONIC 1
#define NULL 0
#define CLOCKS_PER_SEC 1000000L
char *asctime(const struct tm *tm);
char *ctime(const time_t *t);
#ifdef _GASTON_POSIX
typedef struct __locale_t *locale_t;
size_t strftime_l(char *s, size_t max, const char *fmt, const struct tm *tm, locale_t loc);
struct tm *gmtime_r(const time_t *timep, struct tm *result);
struct tm *localtime_r(const time_t *timep, struct tm *result);
char *asctime_r(const struct tm *tm, char *buf);
char *ctime_r(const time_t *timep, char *buf);
void tzset(void);
#endif
#ifdef _GASTON_XOPEN
char *strptime(const char *s, const char *format, struct tm *tm);
#endif
#ifdef _GASTON_BSD
time_t timegm(struct tm *tm);
#endif
#endif
`,
	"sys/mman.h": `
/* gaston built-in <sys/mman.h> */
#ifndef _SYS_MMAN_H
#define _SYS_MMAN_H
typedef unsigned long size_t;
typedef long off_t;
#define PROT_NONE  0x0
#define PROT_READ  0x1
#define PROT_WRITE 0x2
#define PROT_EXEC  0x4
#define MAP_SHARED    0x01
#define MAP_PRIVATE   0x02
#define MAP_ANONYMOUS 0x20
#define MAP_FIXED     0x10
#define MAP_FAILED    ((void *)-1)
void *mmap(void *addr, size_t len, int prot, int flags, int fd, off_t offset);
int munmap(void *addr, size_t len);
#endif
`,
	"ctype.h": `
/* gaston built-in <ctype.h> */
#ifndef _CTYPE_H
#define _CTYPE_H
` + gastonFeatures + `int isalpha(int c);
int isdigit(int c);
int isalnum(int c);
int isspace(int c);
int isupper(int c);
int islower(int c);
int isprint(int c);
int ispunct(int c);
int iscntrl(int c);
int isxdigit(int c);
int toupper(int c);
int tolower(int c);
int isblank(int c);
int isgraph(int c);
#ifdef _GASTON_POSIX
typedef struct __locale_t *locale_t;
int isalnum_l(int c, locale_t loc);
int isalpha_l(int c, locale_t loc);
int isblank_l(int c, locale_t loc);
int iscntrl_l(int c, locale_t loc);
int isdigit_l(int c, locale_t loc);
int isgraph_l(int c, locale_t loc);
int islower_l(int c, locale_t loc);
int isprint_l(int c, locale_t loc);
int ispunct_l(int c, locale_t loc);
int isspace_l(int c, locale_t loc);
int isupper_l(int c, locale_t loc);
int isxdigit_l(int c, locale_t loc);
int tolower_l(int c, locale_t loc);
int toupper_l(int c, locale_t loc);
int isascii(int c);
int toascii(int c);
#endif
#endif
`,
	"stdnoreturn.h": `
/* gaston built-in <stdnoreturn.h> */
#ifndef _STDNORETURN_H
#define _STDNORETURN_H
#define noreturn _Noreturn
#endif
`,
	"fenv.h": fenvHeader,
	"signal.h": `
/* gaston built-in <signal.h> */
#ifndef _SIGNAL_H
#define _SIGNAL_H
` + gastonFeatures + `typedef int sig_atomic_t;
typedef void (*sighandler_t)(int);
typedef unsigned long sigset_t;
struct sigaction {
    void (*sa_handler)(int);
    void (*sa_sigaction)(int, void *, void *);
    sigset_t sa_mask;
    int sa_flags;
    void (*sa_restorer)(void);
};
#define SIG_DFL ((sighandler_t)0)
#define SIG_IGN ((sighandler_t)1)
#define SIG_ERR ((sighandler_t)-1)
#define SIGHUP   1
#define SIGINT   2
#define SIGQUIT  3
#define SIGILL   4
#define SIGTRAP  5
#define SIGABRT  6
#define SIGBUS   7
#define SIGFPE   8
#define SIGKILL  9
#define SIGUSR1 10
#define SIGSEGV 11
#define SIGUSR2 12
#define SIGPIPE 13
#define SIGALRM 14
#define SIGTERM 15
#define SA_SIGINFO 4
int sigaction(int signum, const struct sigaction *act, struct sigaction *oldact);
int sigemptyset(sigset_t *set);
int sigfillset(sigset_t *set);
int sigaddset(sigset_t *set, int signum);
sighandler_t signal(int signum, sighandler_t handler);
int raise(int sig);
#ifdef _GASTON_POSIX
typedef int pid_t;
int kill(pid_t pid, int sig);
void psignal(int sig, const char *message);
#endif
#endif
`,
	"poll.h": `
/* gaston built-in <poll.h> */
#ifndef _POLL_H
#define _POLL_H
#define POLLIN   0x001
#define POLLOUT  0x004
#define POLLERR  0x008
#define POLLHUP  0x010
#define POLLNVAL 0x020
struct pollfd { int fd; short events; short revents; };
int poll(struct pollfd *fds, unsigned long nfds, int timeout);
#endif
`,
	"dirent.h": `
/* gaston built-in <dirent.h> */
#ifndef _DIRENT_H
#define _DIRENT_H
struct dirent {
    unsigned long d_ino;
    unsigned char d_type;
    char d_name[256];
};
typedef struct _DIR DIR;
DIR *opendir(const char *name);
struct dirent *readdir(DIR *dirp);
int closedir(DIR *dirp);
#define DT_UNKNOWN 0
#define DT_DIR     4
#define DT_REG     8
#endif
`,
	"sys/statvfs.h": `
/* gaston built-in <sys/statvfs.h> */
#ifndef _SYS_STATVFS_H
#define _SYS_STATVFS_H
typedef unsigned long fsblkcnt_t;
typedef unsigned long fsfilcnt_t;
struct statvfs {
    unsigned long f_bsize;
    unsigned long f_frsize;
    fsblkcnt_t f_blocks;
    fsblkcnt_t f_bfree;
    fsblkcnt_t f_bavail;
    fsfilcnt_t f_files;
    fsfilcnt_t f_ffree;
    fsfilcnt_t f_favail;
    unsigned long f_fsid;
    unsigned long f_flag;
    unsigned long f_namemax;
};
int statvfs(const char *path, struct statvfs *buf);
#endif
`,
	"sys/time.h": `
/* gaston built-in <sys/time.h> */
#ifndef _SYS_TIME_H
#define _SYS_TIME_H
#include "time.h"
#endif
`,
	"regex.h": `
/* gaston built-in <regex.h>.  The layouts and values are the archive's, which
 * is BSD's engine: REG_NEWLINE and REG_NOSUB are not musl's numbers. */
#ifndef _REGEX_H
#define _REGEX_H
typedef unsigned long size_t;
typedef long regoff_t;
typedef struct {
    int re_magic;
    size_t re_nsub;
    const char *re_endp;
    struct re_guts *re_g;
} regex_t;
typedef struct {
    regoff_t rm_so;
    regoff_t rm_eo;
} regmatch_t;
#define REG_EXTENDED 1
#define REG_ICASE    2
#define REG_NOSUB    4
#define REG_NEWLINE  8
#define REG_NOTBOL   1
#define REG_NOTEOL   2
#define REG_STARTEND 4
#define REG_OK        0
#define REG_NOMATCH   1
#define REG_BADPAT    2
#define REG_ECOLLATE  3
#define REG_ECTYPE    4
#define REG_EESCAPE   5
#define REG_ESUBREG   6
#define REG_EBRACK    7
#define REG_EPAREN    8
#define REG_EBRACE    9
#define REG_BADBR    10
#define REG_ERANGE   11
#define REG_ESPACE   12
#define REG_BADRPT   13
#define REG_ENOSYS   -1
int regcomp(regex_t *preg, const char *pattern, int cflags);
int regexec(const regex_t *preg, const char *string, size_t nmatch, regmatch_t pmatch[], int eflags);
void regfree(regex_t *preg);
size_t regerror(int code, const regex_t *preg, char *buf, size_t size);
#endif
`,
	"search.h": `
/* gaston built-in <search.h> */
#ifndef _SEARCH_H
#define _SEARCH_H
` + gastonFeatures + `typedef unsigned long size_t;
typedef enum { FIND, ENTER } ACTION;
typedef enum { preorder, postorder, endorder, leaf } VISIT;
typedef struct entry {
    char *key;
    void *data;
} ENTRY;
int hcreate(size_t n);
void hdestroy(void);
ENTRY *hsearch(ENTRY item, ACTION action);
#ifdef _GNU_SOURCE
struct hsearch_data {
    struct internal_head *htable;
    size_t htablesize;
};
int hcreate_r(size_t n, struct hsearch_data *table);
void hdestroy_r(struct hsearch_data *table);
int hsearch_r(ENTRY item, ACTION action, ENTRY **found, struct hsearch_data *table);
#endif
void insque(void *element, void *after);
void remque(void *element);
void *lsearch(const void *key, void *base, size_t *n, size_t width, int (*compare)(const void *, const void *));
void *lfind(const void *key, const void *base, size_t *n, size_t width, int (*compare)(const void *, const void *));
void *tdelete(const void *key, void **root, int (*compare)(const void *, const void *));
void *tfind(const void *key, void *const *root, int (*compare)(const void *, const void *));
void *tsearch(const void *key, void **root, int (*compare)(const void *, const void *));
void twalk(const void *root, void (*action)(const void *, VISIT, int));
#ifdef _GNU_SOURCE
struct qelem {
    struct qelem *q_forw, *q_back;
    char q_data[1];
};
void tdestroy(void *root, void (*release)(void *));
#endif
#endif
`,
	"getopt.h": `
/* gaston built-in <getopt.h> */
#ifndef _GETOPT_H
#define _GETOPT_H
struct option {
    const char *name;
    int has_arg;
    int *flag;
    int val;
};
#define no_argument       0
#define required_argument 1
#define optional_argument 2
extern char *optarg;
extern int optind, opterr, optopt, optreset;
int getopt(int argc, char *const argv[], const char *optstring);
int getopt_long(int argc, char *const *argv, const char *optstring, const struct option *longopts, int *longindex);
int getopt_long_only(int argc, char *const *argv, const char *optstring, const struct option *longopts, int *longindex);
#endif
`,
	"strings.h": `
/* gaston built-in <strings.h> */
#ifndef _STRINGS_H
#define _STRINGS_H
` + gastonFeatures + `typedef unsigned long size_t;
typedef struct __locale_t *locale_t;
#if defined(_GASTON_BSD) || defined(_POSIX_SOURCE) \
 || (defined(_POSIX_C_SOURCE) && _POSIX_C_SOURCE+0 < 200809L) \
 || (defined(_XOPEN_SOURCE) && _XOPEN_SOURCE+0 < 700)
int bcmp(const void *a, const void *b, size_t n);
void bcopy(const void *from, void *to, size_t n);
void bzero(void *to, size_t n);
char *index(const char *s, int c);
char *rindex(const char *s, int c);
#endif
#ifdef _GASTON_XOPEN
int ffs(int i);
int ffsl(long i);
int ffsll(long long i);
#endif
int strcasecmp(const char *a, const char *b);
int strncasecmp(const char *a, const char *b, size_t n);
int strcasecmp_l(const char *a, const char *b, locale_t loc);
int strncasecmp_l(const char *a, const char *b, size_t n, locale_t loc);
#endif
`,
	"sys/types.h": `
/* gaston built-in <sys/types.h> */
#ifndef _SYS_TYPES_H
#define _SYS_TYPES_H
typedef long ssize_t;
typedef unsigned long size_t;
typedef long off_t;
typedef int  pid_t;
typedef unsigned int uid_t;
typedef unsigned int gid_t;
typedef unsigned int mode_t;
#endif
`,
}

// ── preprocessor ─────────────────────────────────────────────────────────────

// preprocessor is a C preprocessor. Tokens are read one by one through next:
// from the macro expansions in progress first, then from the innermost file.
type preprocessor struct {
	inDirective  bool // the operand of a directive is being expanded
	dollarSeen   bool // the file has had a "$" in a name, see identopts.go
	defines      map[string]*macroDef
	pushed       map[string][]*macroDef // #pragma push_macro; nil: was not defined
	pack         packState              // #pragma pack
	msStruct     bool                   // #pragma ms_struct on, for macOS
	vis          visState               // #pragma GCC visibility
	target       targetState            // #pragma GCC target
	macrosOf     armTarget              // the one that the predefined macros are of
	once         []os.FileInfo          // files with #pragma once
	poisoned     map[string]bool        // the identifiers of #pragma GCC poison
	counter      int                    // the next value of __COUNTER__
	class        *string                // the class of the warning being reported, if its text does not tell
	asserted     map[string][][]ppTok   // the answers of the predicates of #assert
	started      time.Time              // for __DATE__ and __TIME__
	includePaths []string
	quoteDirs    int       // includePaths that are for quoted names only, at its start
	systemFrom   int       // includePaths from here on are system directories
	afterDirs    int       // includePaths that come after the built-in headers, at its end
	forced       int       // #include lines of -include still to come in the main file
	deps         []depFile // the files that #include read, for -M

	gccLayout    bool        // Preprocess is to write the text of -E
	cpp          bool        // writing the text of -E, see ppoutput.go
	noMarkers    bool        // -P
	keepComments bool        // -C
	pendingOut   []ppPending // markers and comments not yet written
	noStdInc     bool        // -nostdinc: only caller-supplied include paths
	errors       int
	aborted      bool // an error that ends preprocessing was reported
	lineMarkers  bool // emit # LINE "FILE" markers, by which the lexer names files and lines
	assembler    bool // -x assembler-with-cpp, see asmcpp.go

	baseName    string          // name of the outermost file
	files       []*ppFile       // the files being read, innermost last
	base        []ppTok         // rest of the current line of the innermost file
	contexts    []ppContext     // token lists to read before base, innermost last
	emptyWS     string          // white space left by expansions without tokens
	collecting  bool            // reading a macro call: names are not expanded
	seekParen   bool            // looking for the '(' of a macro call
	inCondition bool            // expanding the expression of #if, which answers the __has_ operators itself
	operand     bool            // reading the operand of a __has_ operator: it ends with the file
	undefined   map[string]bool // the __has_ operators with a value that #undef took away
	lines       int             // number of source lines read so far
	end         srcPos          // of the file read last
}

// gastonFeatures makes of the feature macros what musl's <features.h> does, for
// the headers that declare by them. libc/ has its text where it needs it.
const gastonFeatures = `
#ifndef _GASTON_FEATURES
#define _GASTON_FEATURES 1
#if !defined(_GNU_SOURCE) && !defined(_BSD_SOURCE) && !defined(_DEFAULT_SOURCE) && !defined(_XOPEN_SOURCE) && \
    !defined(_POSIX_SOURCE) && !defined(_POSIX_C_SOURCE) && !defined(__STRICT_ANSI__)
#define _GASTON_BARE 1
#endif
#if defined(_GNU_SOURCE) || defined(_BSD_SOURCE) || defined(_DEFAULT_SOURCE) || defined(_GASTON_BARE)
#define _GASTON_BSD 1
#endif
#if defined(_GASTON_BSD) || defined(_XOPEN_SOURCE)
#define _GASTON_XOPEN 1
#endif
#if defined(_GASTON_XOPEN) || defined(_POSIX_SOURCE) || defined(_POSIX_C_SOURCE)
#define _GASTON_POSIX 1
#endif
#endif
`

// defaultLibcDir is the gaston standard library header directory, always
// searched last (after any caller-supplied paths) before the virtual fallback,
// "" for none. The command finds it from its executable (runtime.go); "libc"
// is what it is for code that runs at the root of the repository, as the tests
// of the compiler do.
var defaultLibcDir = "libc"

// maxIncludeDepth is the deepest nesting of #include, the same as GCC's.
const maxIncludeDepth = 200

// newPreprocessor creates a preprocessor with the given include search paths
// and extra command-line -D defines (each element is "NAME" or "NAME=value").
// The gaston libc directory ("libc") is always appended as the final search
// directory so that #include <stdarg.h>, <stddef.h>, etc. resolve to the
// real header files (runtime.go).
func newPreprocessor(includePaths []string, extraDefines []string) *preprocessor {
	return newPreprocessorStdInc(includePaths, extraDefines, false)
}

// newPreprocessorStdInc is newPreprocessor with the -nostdinc switch: when
// noStdInc is set, headers come only from includePaths. Neither the libc
// directory nor the built-in virtual headers are available, so a header the
// caller's tree lacks is an error instead of a gaston stub.
func newPreprocessorStdInc(includePaths []string, extraDefines []string, noStdInc bool) *preprocessor {
	paths := make([]string, len(includePaths), len(includePaths)+1)
	copy(paths, includePaths)
	// Append libc/ only if not already present.
	hasLibc := false
	for _, p := range paths {
		if p == defaultLibcDir {
			hasLibc = true
			break
		}
	}
	if !hasLibc && !noStdInc && defaultLibcDir != "" {
		paths = append(paths, defaultLibcDir)
	}
	pp := &preprocessor{
		defines:      make(map[string]*macroDef),
		undefined:    make(map[string]bool),
		pushed:       make(map[string][]*macroDef),
		started:      startTime(),
		includePaths: paths,
		systemFrom:   len(paths),
		noStdInc:     noStdInc,
	}

	// Install predefined macros matching clang -target aarch64-linux-gnu built-ins.
	// Sections marked [gaston] differ intentionally from clang. What another
	// target changes comes after these (target.go).
	builtinSrc := `
/* ── compiler identity ──────────────────────────────────────────────── */
#define __GASTON__              1
#define __GNUC__                13
#define __GNUC_MINOR__          3
#define __GNUC_PATCHLEVEL__     0
#define __GNUC_STDC_INLINE__    1
#define __GXX_ABI_VERSION       1018
#define __VERSION__             "13.3.0 compatible gaston"

/* ── standard C ─────────────────────────────────────────────────────── */
#define __STDC__                1
#define __STDC_HOSTED__         1
#define __STDC_UTF_16__         1
#define __STDC_UTF_32__         1
#define __NO_INLINE__           1

/* ── target: AArch64 / Linux ─────────────────────────────────────────── */
#define __aarch64__             1
#define __AARCH64EL__           1
#define __ARM_64BIT_STATE       1
/* Loads and stores need no alignment; -mstrict-align takes this away. */
#define __ARM_FEATURE_UNALIGNED 1
#define __ARM_ARCH_8A           1
#define __ARM_FEATURE_CLZ       1
#define __ARM_FEATURE_IDIV      1
#define __ARM_ARCH_ISA_A64      1
#define __ARM_PCS_AAPCS64       1
#define __ARM_SIZEOF_WCHAR_T    4
#define __ARM_SIZEOF_MINIMAL_ENUM 4
/* The largest alignments that are kept, as powers of two. */
#define __ARM_ALIGN_MAX_PWR     28
#define __ARM_ALIGN_MAX_STACK_PWR 16
#define __linux__               1
#define __linux                 1
#define linux                   1
#define __unix__                1
#define __unix                  1
#define unix                    1
#define __gnu_linux__           1
#define __ELF__                 1

/* ── ABI / data model (LP64) ─────────────────────────────────────────── */
#define __LP64__                1
#define _LP64                   1
#define __POINTER_WIDTH__       64
#define __BIGGEST_ALIGNMENT__   16
#define __CHAR_BIT__            8
#define __CHAR_UNSIGNED__       1

/* ── sizeof constants ────────────────────────────────────────────────── */
#define __SIZEOF_POINTER__      8
#define __SIZEOF_PTRDIFF_T__    8
#define __SIZEOF_SIZE_T__       8
#define __SIZEOF_LONG__         8
#define __SIZEOF_INT__          4
#define __SIZEOF_SHORT__        2
#define __SIZEOF_LONG_LONG__    8
#define __SIZEOF_FLOAT__        4
#define __SIZEOF_DOUBLE__       8
#define __SIZEOF_LONG_DOUBLE__  16
#define __SIZEOF_WCHAR_T__      4
#define __SIZEOF_WINT_T__       4
#define __SIZEOF_INT128__       16
#define __INT128_TYPE__         __int128
#define __UINT128_TYPE__        unsigned __int128

/* ── integer type names ──────────────────────────────────────────────── */
#define __INT8_TYPE__           signed char
#define __INT16_TYPE__          short int
#define __INT32_TYPE__          int
#define __INT64_TYPE__          long int
#define __UINT8_TYPE__          unsigned char
#define __UINT16_TYPE__         short unsigned int
#define __UINT32_TYPE__         unsigned int
#define __UINT64_TYPE__         long unsigned int
#define __INT_FAST8_TYPE__      signed char
#define __INT_FAST16_TYPE__     long int
#define __INT_FAST32_TYPE__     long int
#define __INT_FAST64_TYPE__     long int
#define __INT_LEAST8_TYPE__     signed char
#define __INT_LEAST16_TYPE__    short int
#define __INT_LEAST32_TYPE__    int
#define __INT_LEAST64_TYPE__    long int
#define __UINT_FAST8_TYPE__     unsigned char
#define __UINT_FAST16_TYPE__    long unsigned int
#define __UINT_FAST32_TYPE__    long unsigned int
#define __UINT_FAST64_TYPE__    long unsigned int
#define __UINT_LEAST8_TYPE__    unsigned char
#define __UINT_LEAST16_TYPE__   short unsigned int
#define __UINT_LEAST32_TYPE__   unsigned int
#define __UINT_LEAST64_TYPE__   long unsigned int
#define __INTMAX_TYPE__         long int
#define __UINTMAX_TYPE__        long unsigned int
#define __INTPTR_TYPE__         long int
#define __UINTPTR_TYPE__        long unsigned int
#define __PTRDIFF_TYPE__        long int
#define __SIZE_TYPE__           long unsigned int
#define __WCHAR_TYPE__          unsigned int
#define __WINT_TYPE__           unsigned int
#define __SIG_ATOMIC_TYPE__     int
#define __CHAR16_TYPE__         short unsigned int
#define __CHAR32_TYPE__         unsigned int

/* ── integer limits ──────────────────────────────────────────────────── */
#define __SCHAR_MAX__           0x7f
#define __SHRT_MAX__            0x7fff
#define __INT_MAX__             0x7fffffff
#define __LONG_MAX__            0x7fffffffffffffffL
#define __LONG_LONG_MAX__       0x7fffffffffffffffLL
#define __WCHAR_MAX__           0xffffffffU
#define __WINT_MAX__            0xffffffffU
#define __WINT_MIN__            0U
#define __WCHAR_MIN__           0U
#define __SIG_ATOMIC_MIN__      (-__SIG_ATOMIC_MAX__ - 1)
#define __SIZE_MAX__            0xffffffffffffffffUL
#define __PTRDIFF_MAX__         0x7fffffffffffffffL
#define __INTMAX_MAX__          0x7fffffffffffffffL
#define __UINTMAX_MAX__         0xffffffffffffffffUL
#define __INTPTR_MAX__          0x7fffffffffffffffL
#define __UINTPTR_MAX__         0xffffffffffffffffUL
#define __INT8_MAX__            0x7f
#define __INT16_MAX__           0x7fff
#define __INT32_MAX__           0x7fffffff
#define __INT64_MAX__           0x7fffffffffffffffL
#define __UINT8_MAX__           0xff
#define __UINT16_MAX__          0xffff
#define __UINT32_MAX__          0xffffffffU
#define __UINT64_MAX__          0xffffffffffffffffUL
#define __INT_FAST8_MAX__       0x7f
#define __INT_FAST16_MAX__      0x7fffffffffffffffL
#define __INT_FAST32_MAX__      0x7fffffffffffffffL
#define __INT_FAST64_MAX__      0x7fffffffffffffffL
#define __INT_LEAST8_MAX__      0x7f
#define __INT_LEAST16_MAX__     0x7fff
#define __INT_LEAST32_MAX__     0x7fffffff
#define __INT_LEAST64_MAX__     0x7fffffffffffffffL
#define __UINT_FAST8_MAX__      0xff
#define __UINT_FAST16_MAX__     0xffffffffffffffffUL
#define __UINT_FAST32_MAX__     0xffffffffffffffffUL
#define __UINT_FAST64_MAX__     0xffffffffffffffffUL
#define __UINT_LEAST8_MAX__     0xff
#define __UINT_LEAST16_MAX__    0xffff
#define __UINT_LEAST32_MAX__    0xffffffffU
#define __UINT_LEAST64_MAX__    0xffffffffffffffffUL
#define __SIG_ATOMIC_MAX__      0x7fffffff
#define __INT_WIDTH__           32
#define __LONG_WIDTH__          64
#define __LLONG_WIDTH__         64
#define __LONG_LONG_WIDTH__     64
#define __SCHAR_WIDTH__         8
#define __SHRT_WIDTH__          16
#define __BOOL_WIDTH__          1
#define __WCHAR_WIDTH__         32
#define __WINT_WIDTH__          32
#define __SIZE_WIDTH__          64
#define __PTRDIFF_WIDTH__       64
#define __INTMAX_WIDTH__        64
#define __UINTMAX_WIDTH__       64
#define __INTPTR_WIDTH__        64
#define __UINTPTR_WIDTH__       64
#define __INT_FAST8_WIDTH__     8
#define __INT_FAST16_WIDTH__    64
#define __INT_FAST32_WIDTH__    64
#define __INT_FAST64_WIDTH__    64
#define __INT_LEAST8_WIDTH__    8
#define __INT_LEAST16_WIDTH__   16
#define __INT_LEAST32_WIDTH__   32
#define __INT_LEAST64_WIDTH__   64
#define __SIG_ATOMIC_WIDTH__    32

/* ── integer format strings (inttypes.h) ─────────────────────────────── */
#define __INT8_FMTd__           "hhd"
#define __INT8_FMTi__           "hhi"
#define __INT16_FMTd__          "hd"
#define __INT16_FMTi__          "hi"
#define __INT32_FMTd__          "d"
#define __INT32_FMTi__          "i"
#define __INT64_FMTd__          "ld"
#define __INT64_FMTi__          "li"
#define __UINT8_FMTo__          "hho"
#define __UINT8_FMTu__          "hhu"
#define __UINT8_FMTx__          "hhx"
#define __UINT8_FMTX__          "hhX"
#define __UINT16_FMTo__         "ho"
#define __UINT16_FMTu__         "hu"
#define __UINT16_FMTx__         "hx"
#define __UINT16_FMTX__         "hX"
#define __UINT32_FMTo__         "o"
#define __UINT32_FMTu__         "u"
#define __UINT32_FMTx__         "x"
#define __UINT32_FMTX__         "X"
#define __UINT64_FMTo__         "lo"
#define __UINT64_FMTu__         "lu"
#define __UINT64_FMTx__         "lx"
#define __UINT64_FMTX__         "lX"
#define __INT_FAST8_FMTd__      "hhd"
#define __INT_FAST8_FMTi__      "hhi"
#define __INT_FAST16_FMTd__     "hd"
#define __INT_FAST16_FMTi__     "hi"
#define __INT_FAST32_FMTd__     "d"
#define __INT_FAST32_FMTi__     "i"
#define __INT_FAST64_FMTd__     "ld"
#define __INT_FAST64_FMTi__     "li"
#define __INT_LEAST8_FMTd__     "hhd"
#define __INT_LEAST8_FMTi__     "hhi"
#define __INT_LEAST16_FMTd__    "hd"
#define __INT_LEAST16_FMTi__    "hi"
#define __INT_LEAST32_FMTd__    "d"
#define __INT_LEAST32_FMTi__    "i"
#define __INT_LEAST64_FMTd__    "ld"
#define __INT_LEAST64_FMTi__    "li"
#define __UINT_FAST8_FMTo__     "hho"
#define __UINT_FAST8_FMTu__     "hhu"
#define __UINT_FAST8_FMTx__     "hhx"
#define __UINT_FAST8_FMTX__     "hhX"
#define __UINT_FAST16_FMTo__    "ho"
#define __UINT_FAST16_FMTu__    "hu"
#define __UINT_FAST16_FMTx__    "hx"
#define __UINT_FAST16_FMTX__    "hX"
#define __UINT_FAST32_FMTo__    "o"
#define __UINT_FAST32_FMTu__    "u"
#define __UINT_FAST32_FMTx__    "x"
#define __UINT_FAST32_FMTX__    "X"
#define __UINT_FAST64_FMTo__    "lo"
#define __UINT_FAST64_FMTu__    "lu"
#define __UINT_FAST64_FMTx__    "lx"
#define __UINT_FAST64_FMTX__    "lX"
#define __UINT_LEAST8_FMTo__    "hho"
#define __UINT_LEAST8_FMTu__    "hhu"
#define __UINT_LEAST8_FMTx__    "hhx"
#define __UINT_LEAST8_FMTX__    "hhX"
#define __UINT_LEAST16_FMTo__   "ho"
#define __UINT_LEAST16_FMTu__   "hu"
#define __UINT_LEAST16_FMTx__   "hx"
#define __UINT_LEAST16_FMTX__   "hX"
#define __UINT_LEAST32_FMTo__   "o"
#define __UINT_LEAST32_FMTu__   "u"
#define __UINT_LEAST32_FMTx__   "x"
#define __UINT_LEAST32_FMTX__   "X"
#define __UINT_LEAST64_FMTo__   "lo"
#define __UINT_LEAST64_FMTu__   "lu"
#define __UINT_LEAST64_FMTx__   "lx"
#define __UINT_LEAST64_FMTX__   "lX"
#define __INTMAX_FMTd__         "ld"
#define __INTMAX_FMTi__         "li"
#define __UINTMAX_FMTo__        "lo"
#define __UINTMAX_FMTu__        "lu"
#define __UINTMAX_FMTx__        "lx"
#define __UINTMAX_FMTX__        "lX"
#define __INTPTR_FMTd__         "ld"
#define __INTPTR_FMTi__         "li"
#define __UINTPTR_FMTo__        "lo"
#define __UINTPTR_FMTu__        "lu"
#define __UINTPTR_FMTx__        "lx"
#define __UINTPTR_FMTX__        "lX"
#define __PTRDIFF_FMTd__        "ld"
#define __PTRDIFF_FMTi__        "li"
#define __SIZE_FMTo__           "lo"
#define __SIZE_FMTu__           "lu"
#define __SIZE_FMTx__           "lx"
#define __SIZE_FMTX__           "lX"
#define __INTMAX_C_SUFFIX__     L
#define __UINTMAX_C_SUFFIX__    UL
#define __INT64_C_SUFFIX__      L
#define __UINT32_C_SUFFIX__     U
#define __UINT64_C_SUFFIX__     UL

/* ── integer literal constructor macros ──────────────────────────────── */
#define __INT8_C(c)     c
#define __INT16_C(c)    c
#define __INT32_C(c)    c
#define __INT64_C(c)    c##L
#define __UINT8_C(c)    c
#define __UINT16_C(c)   c
#define __UINT32_C(c)   c##U
#define __UINT64_C(c)   c##UL
#define __INTMAX_C(c)   c##L
#define __UINTMAX_C(c)  c##UL

/* ── float constants ─────────────────────────────────────────────────── */
#define __FLT_RADIX__           2
#define __FLT_MANT_DIG__        24
#define __FLT_DIG__             6
#define __FLT_MIN_EXP__         (-125)
#define __FLT_MAX_EXP__         128
#define __FLT_MIN_10_EXP__      (-37)
#define __FLT_MAX_10_EXP__      38
#define __FLT_MAX__             3.40282346638528859811704183484516925e+38F
#define __FLT_MIN__             1.17549435082228750796873653722224568e-38F
#define __FLT_EPSILON__         1.19209289550781250000000000000000000e-7F
#define __FLT_DENORM_MIN__      1.40129846432481707092372958328991613e-45F
#define __FLT_HAS_DENORM__      1
#define __FLT_HAS_INFINITY__    1
#define __FLT_HAS_QUIET_NAN__   1
#define __FLT_DECIMAL_DIG__     9
#define __FLT_NORM_MAX__        3.40282346638528859811704183484516925e+38F
#define __FLT_IS_IEC_60559__    1
#define __DBL_MANT_DIG__        53
#define __DBL_DIG__             15
#define __DBL_MIN_EXP__         (-1021)
#define __DBL_MAX_EXP__         1024
#define __DBL_MIN_10_EXP__      (-307)
#define __DBL_MAX_10_EXP__      308
#define __DBL_MAX__             1.7976931348623157e+308
#define __DBL_MIN__             2.2250738585072014e-308
#define __DBL_EPSILON__         2.2204460492503131e-16
#define __DBL_DENORM_MIN__      4.9406564584124654e-324
#define __DBL_HAS_DENORM__      1
#define __DBL_HAS_INFINITY__    1
#define __DBL_HAS_QUIET_NAN__   1
#define __DBL_DECIMAL_DIG__     17
#define __DBL_NORM_MAX__        1.7976931348623157e+308
#define __DBL_IS_IEC_60559__    1
/* long double has double's precision, in 16 bytes (8 with -mlong-double-64) */
#define __LDBL_MANT_DIG__       53
#define __LDBL_DIG__            15
#define __LDBL_MIN_EXP__        (-1021)
#define __LDBL_MAX_EXP__        1024
#define __LDBL_MIN_10_EXP__     (-307)
#define __LDBL_MAX_10_EXP__     308
#define __LDBL_MAX__            1.7976931348623157e+308L
#define __LDBL_MIN__            2.2250738585072014e-308L
#define __LDBL_EPSILON__        2.2204460492503131e-16L
#define __LDBL_DENORM_MIN__     4.9406564584124654e-324L
#define __LDBL_HAS_DENORM__     1
#define __LDBL_HAS_INFINITY__   1
#define __LDBL_HAS_QUIET_NAN__  1
#define __LDBL_DECIMAL_DIG__    17
#define __LDBL_NORM_MAX__       1.7976931348623157e+308L
#define __LDBL_IS_IEC_60559__   1
#define __DECIMAL_DIG__         17
#define __FP_FAST_FMA           1
#define __FP_FAST_FMAF          1
#define __FINITE_MATH_ONLY__    0
/* float and double arithmetic is IEC 60559's, in their own precision. */
#define __GCC_IEC_559           2
#define __GCC_IEC_559_COMPLEX   2

/* ── endianness ──────────────────────────────────────────────────────── */
#define __ORDER_LITTLE_ENDIAN__ 1234
#define __ORDER_BIG_ENDIAN__    4321
#define __ORDER_PDP_ENDIAN__    3412
#define __BYTE_ORDER__          __ORDER_LITTLE_ENDIAN__
#define __FLOAT_WORD_ORDER__    __ORDER_LITTLE_ENDIAN__
#define __LITTLE_ENDIAN__       1

/* ── GCC atomic lock-free guarantees ────────────────────────────────── */
#define __GCC_ATOMIC_BOOL_LOCK_FREE      2
#define __GCC_ATOMIC_CHAR_LOCK_FREE      2
#define __GCC_ATOMIC_CHAR16_T_LOCK_FREE  2
#define __GCC_ATOMIC_CHAR32_T_LOCK_FREE  2
#define __GCC_ATOMIC_SHORT_LOCK_FREE     2
#define __GCC_ATOMIC_INT_LOCK_FREE       2
#define __GCC_ATOMIC_LONG_LOCK_FREE      2
#define __GCC_ATOMIC_LLONG_LOCK_FREE     2
#define __GCC_ATOMIC_POINTER_LOCK_FREE   2
#define __GCC_ATOMIC_WCHAR_T_LOCK_FREE   2
#define __GCC_ATOMIC_TEST_AND_SET_TRUEVAL 1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_1  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_2  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_4  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_8  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16 1
#define __ATOMIC_RELAXED        0
#define __ATOMIC_CONSUME        1
#define __ATOMIC_ACQUIRE        2
#define __ATOMIC_RELEASE        3
#define __ATOMIC_ACQ_REL        4
#define __ATOMIC_SEQ_CST        5

#define __USER_LABEL_PREFIX__
#define __REGISTER_PREFIX__
#define __PRAGMA_REDEFINE_EXTNAME 1

/* ── Neutralise GCC-specific declaration attributes / extensions ─────── */
/* __attribute__((...)) is parsed directly by the lexer; only the         */
/* lesser-known single-underscore variant needs a macro fallback.         */
#define _ATTRIBUTE(x)

/* ── long double builtins: arithmetic uses double path (low 64 bits) ── */
#define __builtin_copysignl(x,y)  __builtin_copysign((double)(x),(double)(y))
#define __builtin_issignalingl(x) 0


/* ── picolibc legacy naming compatibility ────────────────────────────── */
/* Both _HAVE_* (original picolibc) and __HAVE_* (patched rename) forms   */
#define _HAVE_LONG_DOUBLE_MATH          1
#define __HAVE_LONG_DOUBLE_MATH /* empty, as picolibc defines it */
#define _HAVE_BUILTIN_COPYSIGNL         1
#define __HAVE_BUILTIN_COPYSIGNL        1
#define _HAVE_FAST_FMA                  1
#define __HAVE_FAST_FMA                 1
#define _HAVE_ATTRIBUTE_NOINLINE        1
#define __HAVE_ATTRIBUTE_NOINLINE       1
#define _HAVE_BUILTIN_EXPECT            1
#define __HAVE_BUILTIN_EXPECT           1
#define __PICOLIBC_FALLTHROUGH          /* fallthrough */
#define __GNUCLIKE_PRAGMA_DIAGNOSTIC    1
`
	pp.defines["__LINE__"] = &macroDef{dynamic: func(_ *preprocessor, at ppTok) ppTok {
		return ppTok{kind: ppNumber, text: strconv.Itoa(at.line)}
	}}
	number := func(value func(p *preprocessor) int) *macroDef {
		return &macroDef{dynamic: func(p *preprocessor, _ ppTok) ppTok {
			return ppTok{kind: ppNumber, text: strconv.Itoa(value(p))}
		}}
	}
	text := func(value func(p *preprocessor) string) *macroDef {
		return &macroDef{dynamic: func(p *preprocessor, _ ppTok) ppTok {
			return ppTok{kind: ppString, text: `"` + escapeString(value(p)) + `"`}
		}}
	}
	pp.defines["__FILE__"] = text(func(p *preprocessor) string { return p.shownFile(p.files[len(p.files)-1].name) })
	pp.defines["__BASE_FILE__"] = text(func(p *preprocessor) string { return p.shownFile(p.baseName) })
	pp.defines["__DATE__"] = text(func(p *preprocessor) string { return p.started.Format("Jan _2 2006") })
	pp.defines["__TIME__"] = text(func(p *preprocessor) string { return p.started.Format("15:04:05") })
	pp.defines["__INCLUDE_LEVEL__"] = number(func(p *preprocessor) int { return len(p.files) - 1 })
	pp.defines["__COUNTER__"] = number(func(p *preprocessor) int { p.counter++; return p.counter - 1 })
	pp.defines["__FILE_NAME__"], pp.defines["__TIMESTAMP__"] = text(fileName), text(fileTimestamp)
	pp.process(longDoubleMacros(builtinSrc), predefined)
	if delta := targetSystem.macros(); delta != "" {
		pp.process(delta, predefined)
	}
	pp.process(cStd.macros()+hostedMacros()+floatingMacros()+alignMacros()+commandTarget.macros()+halfMacros, predefined)
	pp.macrosOf = commandTarget

	// Apply the -D and -U options of the command line, in their order.
	for _, d := range extraDefines {
		pp.process(macroDirective(d), "<cmdline>")
	}

	return pp
}

// startTime returns the time that __DATE__ and __TIME__ tell. As with GCC the
// environment can fix it, for reproducible builds.
func startTime() time.Time {
	if sec, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil && sec >= 0 {
		return time.Unix(sec, 0).UTC()
	}
	return time.Now()
}

// Preprocess runs the preprocessor on src (source file name file) and returns
// the expanded text, ready for lexing.
func (p *preprocessor) Preprocess(src, file string) (string, error) {
	process := p.process
	if p.gccLayout {
		process = p.processCpp
	}
	out := process(src, file)
	if p.errors > 0 {
		return "", fmt.Errorf("preprocessor: %d error(s)", p.errors)
	}
	return out, nil
}

// dumpMacros returns the defined macros as #define directives, sorted by name.
// Like GCC it leaves out those whose value changes, such as __LINE__.
func (p *preprocessor) dumpMacros() string {
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(p.defines)) {
		def := p.defines[name]
		if def.dynamic != nil {
			continue
		}
		out.WriteString("#define " + name)
		if def.params != nil {
			params := slices.Clone(def.params)
			if def.variadic {
				last := &params[len(params)-1]
				if *last == "__VA_ARGS__" {
					*last = ""
				}
				*last += "..."
			}
			out.WriteString("(" + strings.Join(params, ",") + ")")
		}
		out.WriteString(" ")
		for i, tok := range def.body {
			if i > 0 && !def.body[i-1].paste {
				out.WriteString(tok.ws)
			}
			if tok.opt != nil {
				out.WriteString(def.vaOptText(tok))
			} else if tok.stringify {
				out.WriteString("#" + def.params[tok.param])
			} else {
				out.WriteString(tok.text)
			}
			if tok.paste {
				out.WriteString(" ## ")
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (p *preprocessor) errorf(file string, line int, format string, args ...any) {
	p.report(file, line, format, args...)
	p.errors++
}

// report prints a diagnostic.
func (p *preprocessor) report(file string, line int, format string, args ...any) {
	if line > 0 {
		fmt.Fprintf(os.Stderr, "%s:%d: %s\n", file, line, fmt.Sprintf(format, args...))
	} else {
		fmt.Fprintf(os.Stderr, "%s: %s\n", file, fmt.Sprintf(format, args...))
	}
}

// errorAt reports an error at a line of the file being read.
func (p *preprocessor) errorAt(line int, format string, args ...any) {
	p.errorf(p.files[len(p.files)-1].name, line, format, args...)
}

// warnAt prints a warning about a line of the file being read.
func (p *preprocessor) warnAt(line int, format string, args ...any) {
	name := p.files[len(p.files)-1].name
	msg := fmt.Sprintf(format, args...)
	file, class := name, p.classOf(msg)
	if class == "cpp" {
		file = "" // GCC shows #warning in a system header too
	}
	text, isError := warnOpts.diagnostic(class, file, fmt.Sprintf("%s:%d: ", name, line), msg, "")
	if text != "" {
		fmt.Fprintln(os.Stderr, text)
	}
	if isError {
		p.errors++
	}
}

// ── output ───────────────────────────────────────────────────────────────────

// process expands one source text and everything it includes. Tokens keep the
// line they had in the source, as the lexer counts newlines to number lines.
func (p *preprocessor) process(src, file string) string {
	p.lines = 0
	p.pushFile(src, file, file, noSearch)
	p.baseName = file
	var out strings.Builder
	written := 0
	var prev ppTok
	advance := func(line int) {
		for ; written < line; written++ {
			out.WriteByte('\n')
			prev = ppTok{}
		}
	}
	var at srcPos // what the lexer takes for the position of the next token
	if p.lineMarkers {
		advance = func(int) {}
	}
	mark := func(pos srcPos) {
		if !p.lineMarkers || pos == at {
			return
		}
		if n := pos.line - at.line; pos.file == at.file && pos.call == at.call && n > 0 && n < 8 {
			out.WriteString(strings.Repeat("\n", n))
		} else {
			out.WriteString("\n" + pos.marker())
		}
		at, prev = pos, ppTok{}
	}
	for {
		t := p.next()
		if t.kind == ppEOF {
			break
		}
		advance(t.outLine)
		mark(t.pos)
		out.WriteString(t.ws)
		if t.ws == "" && needSpace(prev, t) {
			out.WriteByte(' ')
		}
		if plain, ok := digraphs[t.text]; ok {
			t.text = plain
		}
		out.WriteString(t.text)
		prev = t
	}
	advance(p.lines)
	mark(p.end)
	return out.String()
}

// digraphs maps the alternative punctuators (C11 6.4.6p3) to the usual ones,
// the only spelling the lexer knows.
var digraphs = map[string]string{
	"<:": "[", ":>": "]", "<%": "{", "%>": "}", "%:": "#", "%:%:": "##",
}

// needSpace reports whether two tokens written next to each other would be read
// back as something else.
func needSpace(a, b ppTok) bool {
	if a.kind == ppEOF {
		return false
	}
	if a.is("/") && (b.text[0] == '/' || b.text[0] == '*') || a.is(".") && b.text[0] == '.' {
		return true // a comment, or part of "..."
	}
	_, end := scanPPToken(a.text+b.text, 0)
	return end != len(a.text)
}

// ── files and lines (translation phases 1 to 3) ──────────────────────────────

// pushFile starts reading a file. The current one goes on at its end. path and
// pathDir say where it was found, see ppFile.
func (p *preprocessor) pushFile(src, name, path string, pathDir int) {
	f := &ppFile{name: name, path: path, pathDir: pathDir, line: 1, conds: []condFrame{{active: true}}}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	complete := strings.HasSuffix(src, "\n")
	if len(src) > 0 && !complete {
		src += "\n"
	}
	src = p.replaceTrigraphs(f, src)
	// Remove line splices. GCC allows white space after the backslash.
	var text strings.Builder
	for {
		nl := strings.IndexByte(src, '\n')
		if nl < 0 {
			break
		}
		line := strings.TrimRight(src[:nl], " \t\f\v")
		if strings.HasSuffix(line, "\\") {
			text.WriteString(line[:len(line)-1])
			f.splices = append(f.splices, text.Len())
			f.spaced = append(f.spaced, len(line) < nl)
		} else {
			text.WriteString(src[:nl+1])
		}
		src = src[nl+1:]
	}
	f.src = text.String()
	p.files = append(p.files, f)
	p.endsInSplice(f, complete)
}

// popFile leaves a file at its end.
func (p *preprocessor) popFile() {
	f := p.files[len(p.files)-1]
	for i := len(f.conds) - 1; i > 0 && !p.aborted; i-- {
		p.errorf(f.name, f.conds[i].line, "unterminated #%s", f.conds[i].dir)
	}
	p.files = p.files[:len(p.files)-1]
	p.end = srcPos{file: f.name, line: f.line}
	if p.cpp && len(p.files) > 0 {
		parent := p.files[len(p.files)-1]
		p.marker(parent, parent.line, " 2")
	}
}

// entered queues the marker of the file that #include has just opened.
func (p *preprocessor) entered() {
	if p.cpp {
		p.marker(p.files[len(p.files)-1], 1, " 1")
	}
}

func (p *preprocessor) marker(f *ppFile, line int, flags string) {
	if f.system {
		flags += " 3"
	}
	p.pendingOut = append(p.pendingOut, ppPending{pos: srcPos{file: f.name, line: line}, flags: flags})
}

// readLine returns the tokens of the next logical line of f: line splices are
// gone and a comment is white space, even if it spans lines.
func (p *preprocessor) readLine(f *ppFile) []ppTok {
	var toks []ppTok
	src, i := f.src, f.pos
	first := f.line
	ws := i // start of the white space before the next token
	comment := false
	countSplices := func() {
		for len(f.splices) > 0 && f.splices[0] <= i {
			p.spliced(f)
			f.splices = f.splices[1:]
			f.line++
		}
	}
	for i < len(src) && src[i] != '\n' {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\f' || c == '\v' || c == '\r':
			i++
			continue
		case strings.HasPrefix(src[i:], "//") && p.lineCommentAt(f, toks, i):
			end := i + strings.IndexByte(src[i:], '\n')
			countSplices()
			p.lineComment(f, i, end)
			if p.keepComments {
				toks = append(toks, p.commentToken(f, src[i:end], f.line, first))
				ws = end
			}
			i = end
			continue
		case strings.HasPrefix(src[i:], "/*"):
			comment = true
			countSplices()
			start := f.line
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				p.errorf(f.name, start, "unterminated comment")
				end = len(src) - i - 3 // keep the last newline
				f.line += strings.Count(src[i:i+2+end], "\n")
				i += 2 + end
				continue
			}
			end += i + 4
			p.blockComment(f, i, end)
			f.line += strings.Count(src[i:end], "\n")
			if p.keepComments {
				toks = append(toks, p.commentToken(f, src[i:end], start, first))
				ws, comment = end, false
			}
			i = end
			continue
		}
		countSplices()
		kind, end := ppOther, 0
		directive := toks
		if p.keepComments {
			directive = withoutDirectiveComments(slices.Clone(toks))
		}
		if headerNameNext(directive) {
			end = scanHeaderName(src, i)
		}
		if end > 0 {
			kind = ppHeader
		} else {
			kind, end = scanPPToken(src, i)
		}
		t := ppTok{kind: kind, text: src[i:end], ws: src[ws:i], line: f.line, outLine: p.lines + f.line - first,
			pos: srcPos{file: f.name, line: f.line}}
		if kind == ppIdent {
			t.text = identSpelling(t.text) // "\u00e9" and the character are one identifier
		}
		if comment {
			t.ws = " "
		}
		toks = append(toks, t)
		i, ws, comment = end, end, false
	}
	countSplices()
	if p.keepComments {
		toks = withoutDirectiveComments(toks)
	}
	if i < len(src) {
		i++
	}
	f.line++
	f.pos = i
	p.lines += f.line - first
	p.variableNames(f, toks)
	p.dollars(f, toks)
	p.nullsInLiterals(f, toks)
	return toks
}

// commentToken is a comment that -C keeps. It starts on line.
func (p *preprocessor) commentToken(f *ppFile, text string, line, first int) ppTok {
	return ppTok{kind: ppComment, text: text, line: line, outLine: p.lines + line - first,
		pos: srcPos{file: f.name, line: line}}
}

// withoutDirectiveComments drops the comments of a directive's line.
func withoutDirectiveComments(toks []ppTok) []ppTok {
	isComment := func(t ppTok) bool { return t.kind == ppComment }
	i := slices.IndexFunc(toks, func(t ppTok) bool { return !isComment(t) })
	if i < 0 || !isHash(toks[i]) {
		return toks
	}
	return slices.DeleteFunc(toks, isComment)
}

// headerNameNext reports whether a header name (C11 6.4.7) can follow toks at
// the start of a line.
func headerNameNext(toks []ppTok) bool {
	n := len(toks)
	if n < 2 || !isHash(toks[0]) {
		return false
	}
	switch toks[1].text {
	case "include", "include_next":
		return n == 2
	case "if", "elif":
		return toks[n-1].is("(") && hasOperators[toks[n-2].text].include
	}
	return false
}

func isHash(t ppTok) bool { return t.is("#") || t.is("%:") }

// scanHeaderName returns the end of the header name at s[i:], or 0 if none is
// there. A backslash has no special meaning in it.
func scanHeaderName(s string, i int) int {
	closer := byte('"')
	if s[i] == '<' {
		closer = '>'
	} else if s[i] != '"' {
		return 0
	}
	for j := i + 1; j < len(s) && s[j] != '\n'; j++ {
		if s[j] == closer {
			return j + 1
		}
	}
	return 0
}

// punctuators lists the punctuators of more than one character, longest first.
var punctuators = []string{
	"%:%:", "...", "<<=", ">>=",
	"->", "++", "--", "<<", ">>", "<=", ">=", "==", "!=", "&&", "||",
	"*=", "/=", "%=", "+=", "-=", "&=", "^=", "|=", "##",
	"<:", ":>", "<%", "%>", "%:",
}

// scanPPToken returns the kind and end of the preprocessing token at s[i:],
// which must not start with white space or a comment.
func scanPPToken(s string, i int) (ppKind, int) {
	c := s[i]
	next := func(j int) byte {
		if j < len(s) {
			return s[j]
		}
		return 0
	}
	// A string literal or character constant, with its encoding prefix.
	q := i + prefixLen(s, i)
	if quote := s[q]; quote == '"' || quote == '\'' {
		for j := q + 1; j < len(s) && s[j] != '\n'; j++ {
			if s[j] == '\\' {
				j++
			} else if s[j] == quote {
				if quote == '"' {
					return ppString, j + 1
				}
				return ppChar, j + 1
			}
		}
		// Not closed: like GCC, leave the rest of the line alone.
		if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
			return ppOther, i + nl
		}
		return ppOther, len(s)
	}

	j := i + 1
	switch {
	case isDigit(c) || c == '.' && isDigit(next(i+1)):
		return ppNumber, ppNumberEnd(s, i)
	case identCharLen(s, i) > 0:
		// With universal character names (ucn.go).
		for j = i; j < len(s) && identCharLen(s, j) > 0; j += identCharLen(s, j) {
		}
		return ppIdent, j
	}
	for _, op := range punctuators {
		if strings.HasPrefix(s[i:], op) && !noDigraph(op) {
			return ppPunct, i + len(op)
		}
	}
	if strings.IndexByte("[](){}.&*+-~!/%<>^|?:;=,#", c) >= 0 {
		return ppPunct, j
	}
	for c >= 0xc0 && j < len(s) && s[j]&0xc0 == 0x80 {
		j++ // of a character that is no letter
	}
	return ppOther, j
}

// ── token stream (translation phase 4) ───────────────────────────────────────

// next returns the next token after macro expansion.
func (p *preprocessor) next() ppTok {
	for {
		t := p.nextRaw()
		if t.kind == ppEOF {
			return t
		}
		t.ws = p.emptyWS + t.ws
		p.emptyWS = ""
		if t.kind != ppIdent || t.noExpand {
			return t
		}
		if t.text == "_Pragma" && !p.collecting {
			p.pragmaOperator(t)
			continue
		}
		def := p.defines[t.text]
		if def == nil && hasOperators[t.text].value && !p.collecting && !p.inCondition && !p.undefined[t.text] {
			p.hasOperator(t)
			continue
		}
		if def == nil {
			return t
		}
		if def.disabled {
			t.noExpand = true
			return t
		}
		if p.collecting || !p.expand(def, t) {
			return t
		}
	}
}

// nextRaw returns the next token without expanding it.
func (p *preprocessor) nextRaw() ppTok {
	for len(p.contexts) > 0 {
		c := &p.contexts[len(p.contexts)-1]
		if c.pos < len(c.toks) {
			c.pos++
			return c.toks[c.pos-1]
		}
		if c.stop {
			return ppTok{kind: ppEOF}
		}
		if c.macro != nil {
			c.macro.disabled = false
		}
		p.contexts = p.contexts[:len(p.contexts)-1]
	}
	for {
		t := p.baseToken()
		if t.kind != ppComment {
			return t
		}
		p.pendingOut = append(p.pendingOut, ppPending{comment: t.text, pos: t.pos})
	}
}

// baseToken returns the next token of the source files, and executes the
// directives in between.
func (p *preprocessor) baseToken() ppTok {
	for {
		if len(p.base) > 0 {
			t := p.base[0]
			p.base = p.base[1:]
			return t
		}
		if p.aborted {
			p.files = nil
		}
		if len(p.files) == 0 {
			return ppTok{kind: ppEOF}
		}
		f := p.files[len(p.files)-1]
		toks := f.lookedAt
		f.lookedAt = nil
		if toks == nil {
			if f.pos >= len(f.src) {
				if p.collecting || p.operand {
					return ppTok{kind: ppEOF} // no macro call goes past the end of a file
				}
				p.popFile()
				continue
			}
			toks = p.readLine(f)
		}
		if len(toks) == 0 {
			continue
		}
		if isHash(toks[0]) && !p.assemblerText(toks) {
			// A directive after a macro name shows that no argument list
			// follows. It must take effect after the name.
			if p.seekParen {
				f.lookedAt = toks
				return ppTok{kind: ppEOF}
			}
			p.usesPoisoned(f, toks[1:], true)
			p.directive(f, toks[1:], toks[0].line)
			continue
		}
		if !f.conds[len(f.conds)-1].active {
			continue
		}
		p.usesPoisoned(f, toks, false)
		if toks[0].ws == "" && p.collecting {
			toks[0].ws = " " // the line end
		}
		p.base = toks
	}
}

// pushTokens makes toks the next tokens to be read.
func (p *preprocessor) pushTokens(toks []ppTok, macro *macroDef) {
	if macro != nil {
		macro.disabled = true
	}
	p.contexts = append(p.contexts, ppContext{toks: toks, macro: macro})
}

// expandOperand is expandList for the operand of a directive.
func (p *preprocessor) expandOperand(toks []ppTok) []ppTok {
	p.inDirective = true
	defer func() { p.inDirective = false }()
	return p.expandList(toks)
}

// shownFile is what __FILE__ says for the file name. -fmacro-prefix-map does
// not change it in a directive, where it is the name of a file to open.
func (p *preprocessor) shownFile(name string) string {
	if p.inDirective {
		return name
	}
	return remapPath(macroPrefixes, name)
}

// expandList returns the complete macro expansion of a list of tokens on its own.
func (p *preprocessor) expandList(toks []ppTok) []ppTok {
	saved := p.emptyWS
	collecting, seekParen := p.collecting, p.seekParen
	p.emptyWS, p.collecting, p.seekParen = "", false, false
	p.contexts = append(p.contexts, ppContext{toks: toks, stop: true})
	var out []ppTok
	for {
		t := p.next()
		if t.kind == ppEOF {
			break
		}
		out = append(out, t)
	}
	p.contexts = p.contexts[:len(p.contexts)-1]
	p.emptyWS, p.collecting, p.seekParen = saved, collecting, seekParen
	return out
}

// expand replaces the macro call that starts with name. It returns false if
// name is not a call: a function-like macro that no '(' follows.
func (p *preprocessor) expand(def *macroDef, name ppTok) bool {
	if def.dynamic != nil {
		t := def.dynamic(p, name)
		t.ws, t.line, t.outLine, t.pos = name.ws, name.line, name.outLine, name.pos
		p.pushTokens([]ppTok{t}, nil)
		return true
	}
	var args [][]ppTok
	if def.params != nil {
		p.collecting, p.seekParen = true, true
		t := p.next()
		p.seekParen = false
		if !t.is("(") {
			p.collecting = false
			if t.kind != ppEOF {
				p.pushTokens([]ppTok{t}, nil)
			}
			return false
		}
		var ok bool
		args, ok = p.collectArgs(def, name)
		p.collecting = false
		if !ok {
			return false
		}
	}
	toks := p.substitute(def, name, args)
	if len(toks) == 0 {
		p.emptyWS += name.ws
		return true
	}
	toks[0].ws = name.ws
	p.pushTokens(toks, def)
	return true
}

// collectArgs reads the arguments of a call of def up to the closing ')'.
// Missing variable arguments are a nil element.
func (p *preprocessor) collectArgs(def *macroDef, name ppTok) ([][]ppTok, bool) {
	args := [][]ppTok{{}}
	for depth := 0; ; {
		t := p.next()
		last := len(args) - 1
		switch {
		case t.kind == ppEOF:
			if !p.aborted {
				p.errorAt(name.line, "unterminated argument list invoking macro %q", name.text)
			}
			return nil, false
		case t.is("("):
			depth++
		case t.is(")"):
			if depth == 0 {
				p.callEnds(def, name, args, t)
				return p.checkArgs(def, name, args)
			}
			depth--
		case t.is(",") && depth == 0 && !(def.variadic && len(args) == len(def.params)):
			args = append(args, []ppTok{})
			continue
		}
		args[last] = append(args[last], t)
	}
}

// checkArgs compares the number of arguments with the number of parameters.
func (p *preprocessor) checkArgs(def *macroDef, name ppTok, args [][]ppTok) ([][]ppTok, bool) {
	want := len(def.params)
	noTokens := len(args) == 1 && len(args[0]) == 0
	switch {
	case len(args) == want:
		// GCC extension: in M() the only parameter, "...", counts as missing.
		// The standard says that it is empty.
		if def.variadic && noTokens && !cStd.strict {
			args[0] = nil
		}
		return args, true
	case want == 0 && noTokens:
		return nil, true
	case len(args) == want-1 && def.variadic:
		return append(args, nil), true
	case len(args) < want:
		p.errorAt(name.line, "macro %q requires %d arguments, but only %d given", name.text, want, len(args))
	default:
		p.errorAt(name.line, "macro %q passed %d arguments, but takes just %d", name.text, len(args), want)
	}
	return nil, false
}

// substitute returns the replacement list of def with the arguments put in and
// the # and ## operators executed.
func (p *preprocessor) substitute(def *macroDef, name ppTok, args [][]ppTok) []ppTok {
	return p.substituteWith(def, name, args, make([][]ppTok, len(args)))
}

// substituteWith is substitute with the expanded arguments that are known:
// expanded has an element for each argument, filled when first needed.
func (p *preprocessor) substituteWith(def *macroDef, name ppTok, args, expanded [][]ppTok) []ppTok {
	var out []ppTok
	pasting := false // the next token is the right operand of ##
	call := name.pos.call
	if call == nil {
		call = &macroCall{name.text, name.pos}
	}
	bodyPos := func(b bodyTok) srcPos {
		if b.pos.file == "" {
			return name.pos // a macro from the command line or the compiler
		}
		return srcPos{b.pos.file, b.pos.line, call}
	}
	for _, b := range def.body {
		var seg []ppTok
		switch {
		case b.opt != nil:
			seg = p.vaOptTokens(def, name, args, expanded, b, bodyPos(b))
		case b.param < 0:
			t := b.ppTok
			t.line, t.outLine, t.pos = name.line, name.outLine, bodyPos(b)
			seg = []ppTok{t}
		case b.stringify:
			t := ppTok{kind: ppString, text: stringify(args[b.param]), line: name.line, outLine: name.outLine, pos: bodyPos(b)}
			seg = []ppTok{t}
		case b.paste || pasting: // operands of ## are not expanded
			arg := args[b.param]
			if pasting && out[len(out)-1].is(",") && def.variadic && b.param == len(def.params)-1 {
				// GCC extension: in ", ## __VA_ARGS__" the ## drops the comma
				// if the arguments are missing and otherwise does nothing.
				if arg == nil {
					out[len(out)-1] = ppTok{kind: ppPlacemarker, ws: out[len(out)-1].ws}
				}
				pasting = false
			}
			seg = append(seg, arg...)
		default:
			if expanded[b.param] == nil {
				expanded[b.param] = p.expandList(args[b.param])
			}
			seg = append(seg, expanded[b.param]...)
		}
		if len(seg) == 0 {
			seg = []ppTok{{kind: ppPlacemarker}}
		}
		seg[0].ws = b.ws
		if pasting {
			last := len(out) - 1
			joined := p.paste(out[last], seg[0], name)
			out = append(out[:last], joined...)
			seg = seg[1:]
		}
		out = append(out, seg...)
		pasting = b.paste
	}

	// Drop the placemarkers; the space before one stays.
	n, ws := 0, ""
	for _, t := range out {
		if t.kind == ppPlacemarker {
			ws += t.ws
			continue
		}
		t.ws = ws + t.ws
		ws = ""
		out[n] = t
		n++
	}
	return out[:n]
}

// paste joins the operands of a ## operator (C11 6.10.3.3).
func (p *preprocessor) paste(a, b, name ppTok) []ppTok {
	if a.kind == ppPlacemarker {
		b.ws = a.ws
		return []ppTok{b}
	}
	if b.kind == ppPlacemarker {
		return []ppTok{a}
	}
	kind, end := scanPPToken(a.text+b.text, 0)
	if end != len(a.text)+len(b.text) && p.assembler {
		b.ws = ""
		return []ppTok{a, b}
	}
	if end != len(a.text)+len(b.text) {
		p.errorAt(name.line, "pasting %q and %q does not give a valid preprocessing token", a.text, b.text)
		return []ppTok{a, b}
	}
	a.kind, a.text, a.noExpand = kind, a.text+b.text, false
	return []ppTok{a}
}

// stringify returns the string literal that # makes of an argument (C11 6.10.3.2).
func stringify(arg []ppTok) string {
	var out strings.Builder
	out.WriteByte('"')
	for i, t := range arg {
		if i > 0 && t.ws != "" {
			out.WriteByte(' ')
		}
		if t.kind == ppString || t.kind == ppChar {
			out.WriteString(escapeString(t.text))
		} else {
			out.WriteString(t.text)
		}
	}
	out.WriteByte('"')
	return out.String()
}

// escapeString puts a backslash before each backslash and double quote.
func escapeString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// unescapeString undoes escapeString.
func unescapeString(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(s)
}

// spell returns the source text of a list of tokens.
func spell(toks []ppTok) string {
	var out strings.Builder
	for i, t := range toks {
		if i > 0 && t.ws == "" && needSpace(toks[i-1], t) {
			out.WriteByte(' ')
		}
		if i > 0 {
			out.WriteString(t.ws)
		}
		out.WriteString(t.text)
	}
	return out.String()
}

// ── directives ───────────────────────────────────────────────────────────────

// directive executes the directive whose tokens after the # are toks.
func (p *preprocessor) directive(f *ppFile, toks []ppTok, line int) {
	if len(toks) == 0 {
		return // null directive
	}
	top := &f.conds[len(f.conds)-1]
	active := top.active
	dir, rest := toks[0].text, toks[1:]

	// The directives that also count in a group that is skipped.
	switch dir {
	case "if", "ifdef", "ifndef":
		entering := active && p.condition(dir, rest, line)
		f.conds = append(f.conds, condFrame{active: entering, done: entering, dir: dir, line: line})
		return

	case "elif", "elifdef", "elifndef":
		switch {
		case len(f.conds) == 1:
			p.errorAt(line, "#%s without #if", dir)
		case top.sawElse:
			p.errorAt(line, "#%s after #else", dir)
		case f.conds[len(f.conds)-2].active && !top.done:
			top.active = p.condition(dir, rest, line)
			top.done = top.active
		default:
			top.active = false
		}
		return

	case "else":
		p.endifLabel(f, dir, rest, line)
		switch {
		case len(f.conds) == 1:
			p.errorAt(line, "#else without #if")
		case top.sawElse:
			p.errorAt(line, "#else after #else")
		default:
			top.sawElse = true
			top.active = f.conds[len(f.conds)-2].active && !top.done
		}
		return

	case "endif":
		p.endifLabel(f, dir, rest, line)
		if len(f.conds) == 1 {
			p.errorAt(line, "#endif without #if")
		} else {
			f.conds = f.conds[:len(f.conds)-1]
		}
		return
	}
	if !active {
		return
	}

	switch dir {
	case "define":
		p.define(rest, line)

	case "undef":
		if name, ok := p.macroName(dir, rest, line); ok {
			p.extraTokens(dir, len(rest) > 1, line)
			p.undefining(name, line)
			delete(p.defines, name)
			if hasOperators[name].value {
				p.undefined[name] = true
			}
		}

	case "include", "include_next", "import":
		p.includeForm(dir, line)
		p.include(dir, rest, line)

	case "line":
		p.lineDirective(f, dir, p.expandOperand(rest), line)

	case "error":
		p.errorAt(line, "#error %s", spell(rest))

	case "warning":
		// A header of the SDK of macOS that says it is out of date says so
		// to those who work on the system, as a compiler's warnings in the
		// headers of a system are not shown.
		if !(targetSystem.macos && f.system) {
			p.warnAt(line, "#warning %s", spell(rest))
		}

	case "pragma":
		p.base = append(p.base, p.pragma(rest, line)...) // the line is at its end

	case "ident", "sccs": // a comment for the object file
		p.ident(dir, rest, line)

	case "assert", "unassert":
		p.assertion(dir, rest, line)

	default:
		if toks[0].kind == ppNumber {
			p.lineDirective(f, "", toks, line) // # 12 "file.c", as preprocessors write it
			return
		}
		p.errorAt(line, "invalid preprocessing directive #%s", dir)
	}
}

// condition evaluates the condition of a directive that starts a group.
func (p *preprocessor) condition(dir string, toks []ppTok, line int) bool {
	if dir == "if" || dir == "elif" {
		return p.evalIf(dir, toks, line)
	}
	name, ok := p.macroName(dir, toks, line)
	p.extraTokens(dir, ok && len(toks) > 1, line)
	return ok && p.isDefined(name) == strings.HasSuffix(dir, "ifdef")
}

// macroName returns the macro name that is the operand of a directive.
func (p *preprocessor) macroName(dir string, toks []ppTok, line int) (string, bool) {
	switch {
	case len(toks) == 0:
		p.errorAt(line, "no macro name given in #%s directive", dir)
	case toks[0].kind != ppIdent:
		p.errorAt(line, "#%s: macro names must be identifiers", dir)
	case toks[0].text == "defined":
		p.errorAt(line, "#%s: cannot use %q as a macro name", dir, toks[0].text)
	default:
		return toks[0].text, true
	}
	return "", false
}

// lineDirective executes "#line N", "#line N "file"" and the line markers of
// preprocessed text (dir is empty): they set the number of the next line and
// the name of the file.
func (p *preprocessor) lineDirective(f *ppFile, dir string, toks []ppTok, line int) {
	if len(toks) == 0 {
		p.errorAt(line, "unexpected end of file after #line")
		return
	}
	digits := toks[0].text
	n, err := strconv.ParseUint(digits, 10, 32)
	if err != nil || toks[0].kind != ppNumber {
		p.errorAt(line, "%q after #%s is not a positive integer", digits, dir)
		return
	}
	name := f.name
	if len(toks) > 1 {
		text := toks[1].text
		if toks[1].kind != ppString || text[0] != '"' {
			p.errorAt(line, "invalid filename %q in line directive", text)
			return
		}
		name = unescapeString(text[1 : len(text)-1])
	}
	p.extraTokens(dir, dir == "line" && len(toks) > 2, line)
	f.line, f.name = int(n), name
}

// pragmaOperator executes _Pragma("..."), of which the first token was read.
func (p *preprocessor) pragmaOperator(op ppTok) {
	// The operand is read with its macros expanded, as GCC reads it:
	// _Pragma(STR(omp parallel)) is of a macro that makes the string.
	p.collecting = true
	open, str, end := p.next(), ppTok{}, ppTok{}
	if open.is("(") {
		p.collecting = false
		str = p.next()
		p.collecting = true
		end = p.next()
	}
	p.collecting = false
	first := strings.IndexByte(str.text, '"')
	if str.kind != ppString || !end.is(")") {
		p.errorAt(op.line, "_Pragma takes a parenthesized string literal")
		return
	}
	p.emptyWS += op.ws
	lines := p.lines
	src := unescapeString(str.text[first+1:len(str.text)-1]) + "\n"
	toks := p.readLine(&ppFile{src: src, line: op.line})
	p.lines = lines
	for i := range toks {
		toks[i].outLine, toks[i].pos = op.outLine, op.pos // where the operator stands
	}
	out := p.pragma(toks, op.line)
	for i := range out {
		if out[i].kind == ppPragma && p.cpp {
			out[i].kind = ppPragmaOp
		}
	}
	p.pushTokens(out, nil)
}

// pragma executes #pragma. The pragmas for later phases are dropped, except that
// those which change what a correct program does are errors or, as tokens that
// pragma returns, go on to the compiler.
func (p *preprocessor) pragma(toks []ppTok, line int) (out []ppTok) {
	if p.unknownPragma(toks, line) {
		return p.pragmaWritten(toks)
	}
	f := p.files[len(p.files)-1]
	p.compilerPragma(toks)
	switch name := toks[0].text; name {
	case "once":
		p.onceInMain(line)
		if info, err := os.Stat(f.path); err == nil {
			p.once = append(p.once, info)
		}

	case "push_macro", "pop_macro":
		if len(toks) != 4 || !toks[1].is("(") || toks[2].kind != ppString || !toks[3].is(")") {
			p.warnAt(line, "invalid #pragma %s directive", name)
			return
		}
		macro := strings.Trim(toks[2].text, `"`)
		saved := p.pushed[macro]
		switch {
		case name == "push_macro":
			p.pushed[macro] = append(saved, p.defines[macro])
			return
		case len(saved) == 0:
			return
		case saved[len(saved)-1] == nil:
			delete(p.defines, macro)
		default:
			p.defines[macro] = saved[len(saved)-1]
		}
		p.pushed[macro] = saved[:len(saved)-1]

	case "GCC":
		if len(toks) > 1 && p.pragmaGCC(f, toks[1].text, toks[2:], line) {
			return nil
		}
		if len(toks) > 1 && toks[1].text == "visibility" {
			return p.pragmaVisibility(toks[1], toks[2:], line)
		}
		if len(toks) > 1 && slices.Contains([]string{"target", "push_options", "pop_options", "reset_options"}, toks[1].text) {
			return p.pragmaTarget(toks[1], toks[2:], line)
		}

	case "pack":
		return p.pragmaPack(toks[0], toks[1:], line)

	case "ms_struct":
		return p.pragmaMSStruct(toks[0], toks[1:], line)

	case "weak", "redefine_extname":
		return p.pragmaSymbol(toks[0], toks[1:], line)

	case "message":
		return p.pragmaMessage(toks[0], toks[1:], line)

	case "scalar_storage_order":
		p.errorAt(line, "#pragma %s is not supported", name)
	}
	return p.pragmaWritten(toks)
}

// define executes #define; toks is the rest of its line.
func (p *preprocessor) define(toks []ppTok, line int) {
	name, ok := p.macroName("define", toks, line)
	if !ok {
		return
	}
	toks = toks[1:]
	def := &macroDef{}

	// It is function-like only if no white space stands before the '('.
	if len(toks) > 0 && toks[0].is("(") && toks[0].ws == "" {
		if toks, ok = p.defineParams(def, name, toks[1:], line); !ok {
			return
		}
	} else {
		p.macroSpace(toks, line)
	}

	def.written = toks
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.is("##") || t.is("%:%:") {
			if len(def.body) == 0 || i == len(toks)-1 {
				p.errorAt(line, "#define %s: '##' cannot appear at either end of a macro expansion", name)
				return
			}
			def.body[len(def.body)-1].paste = true
			continue
		}
		if n, ok := p.vaOpt(def, name, toks[i:], line); n > 0 {
			if !ok {
				return
			}
			i += n - 1
			continue
		}
		b := bodyTok{ppTok: t, param: -1}
		if def.params != nil && isHash(t) {
			if i+1 < len(toks) {
				b.param = def.paramIndex(toks[i+1])
			}
			if b.param < 0 && p.assembler {
				def.body = append(def.body, b)
				continue
			}
			if b.param < 0 {
				p.errorAt(line, "#define %s: '#' is not followed by a macro parameter", name)
				return
			}
			b.stringify = true
			i++
		} else {
			b.param = def.paramIndex(t)
		}
		def.body = append(def.body, b)
	}
	p.redefining(name, def, line)
	p.defines[name] = def
}

// defineParams parses a parameter list after its '(' and returns the tokens
// that follow it.
func (p *preprocessor) defineParams(def *macroDef, name string, toks []ppTok, line int) ([]ppTok, bool) {
	bad := func(format string, args ...any) ([]ppTok, bool) {
		p.errorAt(line, "#define %s: %s", name, fmt.Sprintf(format, args...))
		return nil, false
	}
	def.params = []string{} // non-nil marks this as function-like
	if len(toks) > 0 && toks[0].is(")") {
		return toks[1:], true
	}
	for i := 0; i < len(toks); i++ {
		param := toks[i].text
		switch {
		case toks[i].is("..."):
			param = "__VA_ARGS__"
			def.variadic = true
			p.variadicMacro(def, line, false)
		case toks[i].kind != ppIdent:
			return bad("expected parameter name, found %q", param)
		case i+1 < len(toks) && toks[i+1].is("..."): // GCC extension: named variable arguments
			def.variadic = true
			i++
			p.variadicMacro(def, line, true)
		}
		if def.paramIndex(ppTok{kind: ppIdent, text: param}) >= 0 {
			return bad("duplicate macro parameter %q", param)
		}
		def.params = append(def.params, param)
		i++
		switch {
		case i == len(toks):
			return bad("missing ')' in parameter list")
		case toks[i].is(")"):
			return toks[i+1:], true
		case def.variadic:
			return bad("expected ')' after \"...\"")
		case !toks[i].is(","):
			return bad("expected ',' or ')', found %q", toks[i].text)
		}
	}
	return bad("missing ')' in parameter list")
}

// paramIndex returns the index of the parameter t names, or -1.
func (def *macroDef) paramIndex(t ppTok) int {
	if t.kind == ppIdent {
		for i, param := range def.params {
			if t.text == param {
				return i
			}
		}
	}
	return -1
}

// unsupportedHeaders are the headers that gcc supplies from its own directory,
// that no C library has, and that gaston cannot honour, with what each would
// need. Including one is an error that says so; __has_include is false for it.
var unsupportedHeaders = map[string]string{
	"arm_sve.h":             "SVE intrinsics are not supported",
	"omp.h":                 "OpenMP is not supported",
	"openacc.h":             "OpenACC is not supported",
	"acc_prof.h":            "OpenACC is not supported",
	"unwind.h":              "there is no unwinder (libgcc)",
	"stdfix.h":              "fixed-point types are not supported",
	"varargs.h":             "use <stdarg.h>",
	"backtrace.h":           "there is no libbacktrace",
	"backtrace-supported.h": "there is no libbacktrace",
	"gcov.h":                "there is no coverage runtime",
}

// foundFile is a header that #include found.
type foundFile struct {
	name    string // the path, or <name> if it is built in
	dir     int    // see ppFile.pathDir
	builtin string // its text if it is built in
	info    os.FileInfo
	system  bool // a system header: built in, or from or beside a system directory
}

// include executes #include, #include_next and #import; toks is the rest of
// its line.
func (p *preprocessor) include(dir string, toks []ppTok, line int) {
	// A file may include itself, directly or through others, as long as its
	// guards end the recursion. Without this limit's abort, a file that includes
	// itself twice would report 2^200 errors.
	if len(p.files) >= maxIncludeDepth {
		p.errorAt(line, "#include nested depth %d exceeds maximum of %d", len(p.files), maxIncludeDepth)
		p.aborted = true
		return
	}
	arg := spell(toks)
	if len(toks) == 0 || toks[0].kind != ppHeader {
		arg = spell(p.expandOperand(toks))
	}
	name, quoted, err := headerName(arg)
	if err != nil {
		p.errorAt(line, "#%s: %v", dir, err)
		return
	}
	p.extraTokens(dir, p.afterHeader(toks, arg[len(name)+2:]), line)
	// A file of -include is looked for in the working directory, not beside the
	// source, and then as any quoted name.
	forced := p.forced > 0 && len(p.files) == 1
	if forced {
		p.forced--
	}
	found, ok := p.findHeader(name, quoted, dir == "include_next", forced)
	if !ok {
		if what, ok := unsupportedHeaders[name]; ok && !quoted {
			p.errorAt(line, "#%s <%s>: gaston does not have this compiler header: %s", dir, name, what)
			return
		}
		if runtimeHint != "" {
			p.errorAt(line, "#%s %q: file not found (%s)", dir, name, runtimeHint)
			return
		}
		if hint := macHeaders.noSDKHint(); hint != "" && !quoted {
			p.errorAt(line, "#%s %q: file not found (%s)", dir, name, hint)
			return
		}
		p.errorAt(line, "#%s %q: file not found", dir, name)
		return
	}
	if found.system {
		systemHeaders.add(found.name, 0)
	}
	if found.info != nil {
		p.deps = append(p.deps, depFile{found.name, found.system})
	}
	if found.info == nil {
		from := noSearch
		if targetSystem.macos {
			from = found.dir // so that #include_next goes on behind it
		}
		p.pushFile(found.builtin, found.name, "", from)
		p.files[len(p.files)-1].system = true
		p.entered()
		return
	}
	for _, info := range p.once {
		if os.SameFile(info, found.info) {
			return
		}
	}
	data, err := os.ReadFile(found.name)
	if err != nil {
		p.errorAt(line, "#%s: %v", dir, err)
		return
	}
	if dir == "import" {
		p.once = append(p.once, found.info)
	}
	p.pushFile(string(data), found.name, found.name, found.dir)
	p.files[len(p.files)-1].system = found.system
	p.entered()
}

// headerName splits the operand of #include, "name" or <name>.
func headerName(arg string) (name string, quoted bool, err error) {
	if arg == "" || arg[0] != '"' && arg[0] != '<' {
		return "", false, fmt.Errorf("expected \"FILENAME\" or <FILENAME>, found %q", arg)
	}
	closing := byte('>')
	if quoted = arg[0] == '"'; quoted {
		closing = '"'
	}
	end := strings.IndexByte(arg[1:], closing)
	switch {
	case end < 0:
		return "", quoted, fmt.Errorf("missing terminating %c character", closing)
	case end == 0:
		return "", quoted, fmt.Errorf("empty filename")
	}
	return arg[1 : end+1], quoted, nil
}

// findHeader looks for a header: next to the current file if its name is
// quoted, then in the include paths, then among the built-in headers. With next
// set (#include_next) it goes on after the include path that has the current file.
func (p *preprocessor) findHeader(name string, quoted, next, fromCwd bool) (foundFile, bool) {
	try := func(path string, dir int) (foundFile, bool) {
		info, err := os.Stat(path)
		return foundFile{name: path, dir: dir, info: info}, err == nil && !info.IsDir()
	}
	if filepath.IsAbs(name) {
		return try(name, noSearch)
	}
	f := p.files[len(p.files)-1]
	first := 0
	switch {
	case next && f.pathDir != noSearch:
		first = f.pathDir + 1
	case quoted:
		// As in GCC the name is not cleaned: __FILE__ shows it.
		beside := f.path[:strings.LastIndexByte(f.path, '/')+1]
		if fromCwd {
			beside = ""
		}
		if found, ok := try(beside+name, besideFile); ok {
			found.system = f.system
			return found, true
		}
	default:
		first = p.quoteDirs
	}
	search := func(from, to int) (foundFile, bool) {
		for i := max(from, 0); i < to; i++ {
			dir := p.includePaths[i]
			if !strings.HasSuffix(dir, "/") {
				dir += "/"
			}
			if found, ok := try(dir+name, i); ok {
				found.system = i >= p.systemFrom
				return found, true
			}
		}
		return foundFile{}, false
	}
	after := len(p.includePaths) - p.afterDirs
	if found, ok := search(first, after); ok {
		return found, true
	}
	// #include_next in a built-in header does not find the header again.
	fromBuiltin := next && f.pathDir != noSearch && f.path == ""
	if text, ok := p.builtinHeader(name); ok && first <= after && !fromBuiltin {
		found := foundFile{name: "<" + name + ">", builtin: text, system: true}
		if targetSystem.macos {
			// #include_next in it goes on with what is behind the built-in
			// headers: <stdint.h> of the SDK behind gaston's.
			found.dir = after - 1
		}
		return found, true
	}
	if found, ok := search(max(first, after), len(p.includePaths)); ok {
		return found, true
	}
	if targetSystem.macos {
		// <Name/header.h> of a framework.
		if path, ok := frameworkHeader(macHeaders.frameworkDirs(), name); ok {
			found, ok := try(path, noSearch)
			found.system = true
			return found, ok
		}
	}
	return foundFile{name: "<" + name + ">"}, false
}

// ── #if / #elif expression evaluator ─────────────────────────────────────────

// ifValue is a value in a #if expression: all types act like intmax_t or
// uintmax_t (C11 6.10.1p4).
type ifValue struct {
	bits     uint64
	unsigned bool
}

func ifBool(b bool) ifValue {
	if b {
		return ifValue{bits: 1}
	}
	return ifValue{}
}

// ifEval parses and evaluates one #if expression.
type ifEval struct {
	toks   []ppTok
	err    error    // the first error; it makes the condition false
	warned []string // warnings of its constants
	gnu    []string // and what a pedantic GCC rejects in them, see gnuc.go
	base2  []srcPos // where its binary constants are written, see binconst.go
}

// evalIf evaluates the condition of a #if or #elif.
func (p *preprocessor) evalIf(dir string, toks []ppTok, line int) bool {
	if len(toks) == 0 {
		p.errorAt(line, "#%s with no expression", dir)
		return false
	}
	toks, err := p.expandCondition(toks)
	if err != nil {
		p.errorAt(line, "#%s: %v", dir, err)
		return false
	}
	e := &ifEval{toks: toks}
	v := e.conditional(true)
	for _, msg := range e.gnu {
		p.pedwarnAt(line, "%s", msg)
	}
	for _, msg := range e.warned {
		p.warnAt(line, "%s", msg)
	}
	p.binaryConstants(e.base2, line)
	if t := e.peek(); t.kind != ppEOF {
		switch {
		case t.is(")"):
			e.fail("missing '(' in expression")
		case t.is(":"):
			e.fail("':' without preceding '?'")
		case t.kind == ppPunct && ifPrecedence[t.text] == 0 && !t.is("(") && !isHash(t):
			e.fail("token %q is not valid in preprocessor expressions", t.text)
		default:
			e.fail("missing binary operator before token %q", t.text)
		}
	}
	if e.err != nil {
		p.errorAt(line, "#%s: %v", dir, e.err)
		return false
	}
	return v.bits != 0
}

// hasOperators are the operators that look like a macro call. The ones for
// #include are operators of #if. The ones with a value are answered wherever
// macros are expanded (hasop.go), and are a name like any other after an
// #undef of them. The last two, which gcc 13 does not have, answer 0 in #if.
// #ifdef finds those that GCC has.
var hasOperators = map[string]struct{ include, defined, value bool }{
	"__has_include":       {true, true, false},
	"__has_include_next":  {true, true, false},
	"__has_attribute":     {false, true, true},
	"__has_c_attribute":   {false, true, true},
	"__has_cpp_attribute": {false, true, true},
	"__has_builtin":       {false, true, true},
	"__has_feature":       {false, false, false},
	"__has_extension":     {false, false, false},
}

// isDefined reports whether #ifdef takes name for a macro.
func (p *preprocessor) isDefined(name string) bool {
	return p.defines[name] != nil || (hasOperators[name].defined || macosOperator(name)) && !p.undefined[name]
}

// macosOperator reports whether name is one of the two operators of clang
// that GCC does not have, for macOS, where #ifdef finds them.
//
// The headers of macOS are written for clang. What they have for another
// compiler is behind "defined(__has_feature)", and it is not kept up: macros
// that the branch for clang defines are missing in the other
// (API_DEPRECATED_END). And a header that defines __has_feature for itself,
// as many do, moves all that is read after it to the branch for clang, with
// half of the macros from the other. So for macOS gaston has the operators
// from the start. It has none of the features: each answer is 0, and the
// branch for clang is then the one of a clang without them, which asks for
// attributes only.
func macosOperator(name string) bool {
	return targetSystem.macos && (name == "__has_feature" || name == "__has_extension")
}

// expandCondition expands the macros in a #if expression and replaces the
// operators "defined" and "__has_..." by their values.
func (p *preprocessor) expandCondition(toks []ppTok) ([]ppTok, error) {
	saved, inCondition := p.collecting, p.inCondition
	p.collecting, p.inCondition = false, true
	p.contexts = append(p.contexts, ppContext{toks: toks, stop: true})
	defer func() {
		p.inCondition = inCondition
		// An error can leave the expansions of this expression behind.
		for !p.contexts[len(p.contexts)-1].stop {
			if m := p.contexts[len(p.contexts)-1].macro; m != nil {
				m.disabled = false
			}
			p.contexts = p.contexts[:len(p.contexts)-1]
		}
		p.contexts = p.contexts[:len(p.contexts)-1]
		p.collecting, p.emptyWS = saved, ""
	}()

	var out []ppTok
	for {
		t := p.next()
		if t.kind == ppEOF {
			return out, nil
		}
		var val bool
		op, isHas := hasOperators[t.text]
		isHas = isHas && !p.undefined[t.text]
		switch {
		case isHash(t): // the test of an assertion
			var err error
			if val, err = p.assertionTest(t.line); err != nil {
				return out, err
			}

		case t.kind != ppIdent || t.text != "defined" && !isHas:
			out = append(out, t)
			continue

		case t.text == "defined":
			p.collecting = true
			name := p.next()
			paren := name.is("(")
			if paren {
				name = p.next()
			}
			if name.kind != ppIdent {
				return out, fmt.Errorf("operator \"defined\" requires an identifier")
			}
			if paren && !p.next().is(")") {
				return out, fmt.Errorf("missing ')' after \"defined\"")
			}
			p.collecting = false
			val = p.isDefined(name.text)

		case op.value:
			arg, err := p.hasOperand(t)
			if err != nil {
				return out, err
			}
			n, err := hasOperatorValue(t.text, arg)
			if err != nil {
				return out, err
			}
			t.kind, t.text = ppNumber, strconv.Itoa(n)
			out = append(out, t)
			continue

		default:
			// The operand of an #include operator is expanded, if it is not
			// a header name already. The other operators here are not gcc's:
			// their operand is skipped and the answer is 0.
			p.collecting = !op.include
			if !p.next().is("(") {
				return out, fmt.Errorf("missing '(' after %q", t.text)
			}
			var arg []ppTok
			for depth := 0; ; {
				a := p.next()
				if a.kind == ppEOF {
					return out, fmt.Errorf("missing ')' after %q operand", t.text)
				}
				if a.is(")") && depth == 0 {
					break
				} else if a.is(")") {
					depth--
				} else if a.is("(") {
					depth++
				}
				arg = append(arg, a)
			}
			p.collecting = false
			if op.include {
				name, quoted, err := headerName(strings.TrimSpace(spell(arg)))
				if err != nil {
					return out, fmt.Errorf("operator %q: %v", t.text, err)
				}
				_, val = p.findHeader(name, quoted, t.text == "__has_include_next", false)
			}
		}
		t.kind, t.text = ppNumber, strconv.FormatUint(ifBool(val).bits, 10)
		out = append(out, t)
	}
}

func (e *ifEval) fail(format string, args ...any) {
	if e.err == nil {
		e.err = fmt.Errorf(format, args...)
	}
	e.toks = nil
}

func (e *ifEval) peek() ppTok {
	if len(e.toks) == 0 {
		return ppTok{kind: ppEOF}
	}
	return e.toks[0]
}

func (e *ifEval) take() { e.toks = e.toks[1:] }

// ifPrecedence orders the binary operators; a higher number binds tighter.
var ifPrecedence = map[string]int{
	",": 1, "?": 2, ":": 2,
	"||": 3, "&&": 4, "|": 5, "^": 6, "&": 7,
	"==": 8, "!=": 8, "<": 9, ">": 9, "<=": 9, ">=": 9,
	"<<": 10, ">>": 10, "+": 11, "-": 11, "*": 12, "/": 12, "%": 12,
}

// conditional parses an expression with ?: and the comma operator. With live
// unset the value is not used, so undefined operations in it are allowed.
func (e *ifEval) conditional(live bool) ifValue {
	v := e.ternary(live)
	for e.peek().is(",") {
		e.take()
		v = e.ternary(live)
	}
	return v
}

func (e *ifEval) ternary(live bool) ifValue {
	cond := e.binary(3, live)
	if !e.peek().is("?") {
		return cond
	}
	e.take()
	if e.peek().is(":") {
		e.fail("operator '?' has no right operand")
	}
	yes := e.conditional(live && cond.bits != 0)
	if !e.peek().is(":") {
		e.fail("'?' without following ':'")
		return yes
	}
	e.take()
	no := e.ternary(live && cond.bits == 0)
	unsigned := yes.unsigned || no.unsigned
	if cond.bits == 0 {
		yes = no
	}
	yes.unsigned = unsigned
	return yes
}

// binary parses operators of at least precedence min.
func (e *ifEval) binary(min int, live bool) ifValue {
	a := e.unary(live)
	for {
		op := e.peek()
		prec := ifPrecedence[op.text]
		if op.kind != ppPunct || prec < min {
			return a
		}
		e.take()
		if t := e.peek(); t.kind == ppEOF || t.is(")") {
			e.fail("operator '%s' has no right operand", op.text)
			return a
		}
		used := live && !(op.text == "&&" && a.bits == 0) && !(op.text == "||" && a.bits != 0)
		a = e.apply(op.text, a, e.binary(prec+1, used), live)
	}
}

func (e *ifEval) unary(live bool) ifValue {
	t := e.peek()
	if t.kind == ppPunct && strings.Contains("+-~!", t.text) {
		e.take()
		if e.peek().kind == ppEOF {
			e.fail("operator '%s' has no right operand", t.text)
		}
		v := e.unary(live)
		switch t.text {
		case "-":
			v.bits = -v.bits
		case "~":
			v.bits = ^v.bits
		case "!":
			return ifBool(v.bits == 0)
		}
		return v
	}
	if t.kind == ppEOF {
		e.fail("missing operand")
		return ifValue{}
	}
	e.take()
	switch {
	case t.is("("):
		if e.peek().is(")") {
			e.fail("missing expression between '(' and ')'")
		}
		v := e.conditional(live)
		if !e.peek().is(")") {
			if e.err == nil && e.peek().kind != ppEOF {
				e.fail("missing binary operator before token %q", e.peek().text)
			}
			e.fail("missing ')' in expression")
			return v
		}
		e.take()
		return v
	case t.kind == ppNumber:
		return e.binaryConstant(t, e.number(t.text))
	case t.kind == ppChar:
		return e.char(t.text)
	case t.kind == ppIdent:
		return ifBool(t.text == "true" && cStd.reserves("true")) // else no macro
	}
	e.fail("token %q is not valid in preprocessor expressions", t.text)
	return ifValue{}
}

func (e *ifEval) apply(op string, a, b ifValue, live bool) ifValue {
	if op == "&&" {
		return ifBool(a.bits != 0 && b.bits != 0)
	} else if op == "||" {
		return ifBool(a.bits != 0 || b.bits != 0)
	}

	// Shifts have the type of the left operand; like in GCC, a negative count
	// shifts the other way and a large one shifts everything out.
	if op == "<<" || op == ">>" {
		n, left := b.bits, op == "<<"
		if !b.unsigned && int64(n) < 0 {
			n, left = -n, !left
		}
		switch {
		case left:
			a.bits <<= n
		case a.unsigned:
			a.bits >>= n
		default:
			a.bits = uint64(int64(a.bits) >> n)
		}
		return a
	}

	unsigned := a.unsigned || b.unsigned
	less := func(x, y uint64) bool {
		if unsigned {
			return x < y
		}
		return int64(x) < int64(y)
	}
	v := ifValue{unsigned: unsigned}
	switch op {
	case "==":
		return ifBool(a.bits == b.bits)
	case "!=":
		return ifBool(a.bits != b.bits)
	case "<":
		return ifBool(less(a.bits, b.bits))
	case ">":
		return ifBool(less(b.bits, a.bits))
	case "<=":
		return ifBool(!less(b.bits, a.bits))
	case ">=":
		return ifBool(!less(a.bits, b.bits))
	case "|":
		v.bits = a.bits | b.bits
	case "^":
		v.bits = a.bits ^ b.bits
	case "&":
		v.bits = a.bits & b.bits
	case "+":
		v.bits = a.bits + b.bits
	case "-":
		v.bits = a.bits - b.bits
	case "*":
		v.bits = a.bits * b.bits
	case "/", "%":
		if b.bits == 0 {
			if live {
				e.fail("division by zero")
			}
			return v
		}
		switch {
		case unsigned && op == "/":
			v.bits = a.bits / b.bits
		case unsigned:
			v.bits = a.bits % b.bits
		case op == "/":
			v.bits = uint64(int64(a.bits) / int64(b.bits))
		default:
			v.bits = uint64(int64(a.bits) % int64(b.bits))
		}
	}
	return v
}

// number evaluates an integer constant.
func (e *ifEval) number(text string) ifValue {
	text, msg := joinDigits(text)
	if msg != "" {
		e.fail("%s", msg)
		return ifValue{}
	}
	digits, base := text, uint64(10)
	switch lower := strings.ToLower(text); {
	case strings.HasPrefix(lower, "0x") && len(text) > 2 && isHexDigit(text[2]):
		digits, base = text[2:], 16
	case binaryPrefix(text):
		if _, wrong := binaryDigits(text); wrong != "" {
			e.fail("%s", wrong)
			return ifValue{}
		}
		digits, base = text[2:], 2
	case text[0] == '0':
		base = 8
	}
	var v ifValue
	i, fits := 0, true
	for ; i < len(digits) && (isDigit(digits[i]) || base == 16 && isHexDigit(digits[i])); i++ {
		d := uint64(hexDigitValue(digits[i]))
		if d >= base && !strings.ContainsAny(digits, ".eE") {
			e.fail("invalid digit \"%d\" in constant %s", d, text)
			return v
		}
		fits = fits && holdsDigit(v.bits, base, d) // GCC only warns about a constant beyond 64 bits
		v.bits = v.bits*base + d
	}
	suffix := digits[i:]
	e.longLongSuffix(suffix)
	switch strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(suffix, "LL", "l"), "ll", "l"), "L", "l") {
	case "", "l":
		v.unsigned = fits && int64(v.bits) < 0
		e.largeConstant(v.bits, fits, base == 10, false)
	case "u", "U", "ul", "Ul", "lu", "lU":
		v.unsigned = true
		e.largeConstant(v.bits, fits, base == 10, true)
	default:
		if base != 2 && strings.IndexByte(".eEpP", suffix[0]) >= 0 {
			e.fail("floating constant %s in preprocessor expression", text)
		} else {
			e.fail("invalid suffix %q on integer constant", suffix)
		}
	}
	return v
}

func hexDigitValue(c byte) int {
	switch {
	case c >= 'a':
		return int(c-'a') + 10
	case c >= 'A':
		return int(c-'A') + 10
	}
	return int(c - '0')
}

// char evaluates a character constant like GCC. On Linux for AArch64 char and
// wchar_t are unsigned: a constant of one character is unsigned, one of more
// characters is an int with 8 bits per character. Where the two are signed, as
// on macOS, the constant has their sign.
func (e *ifEval) char(text string) ifValue {
	quote := strings.IndexByte(text, '\'')
	prefix, s := text[:quote], text[quote+1:len(text)-1]
	if s == "" {
		e.fail("empty character constant")
		return ifValue{}
	}
	var chars []uint32
	for len(s) > 0 {
		if s[0] != '\\' {
			if prefix == "" {
				chars = append(chars, uint32(s[0]))
				s = s[1:]
			} else {
				r, size := utf8.DecodeRuneInString(s)
				chars = append(chars, charElements(prefix, uint32(r))...)
				s = s[size:]
			}
			continue
		}
		c := s[1]
		s = s[2:]
		e.escape(c)
		var v uint32
		if i := strings.IndexByte(`abtnvfreE`, c); i >= 0 {
			v = uint32("\a\b\t\n\v\f\r\x1b\x1b"[i])
		} else if c >= '0' && c <= '7' || c == 'x' {
			v, s = e.numeric(prefix, string(c)+s)
		} else if c == 'u' || c == 'U' {
			// A universal character name: the elements of its encoding.
			name := "\\" + string(c) + s
			var msg string
			if v, name, msg = ucnChecked(name); msg != "" {
				e.fail("%s", msg)
				return ifValue{}
			}
			s = s[len(name)-2:]
			if !extendedIdentifiers() {
				e.warned = append(e.warned, ucnNotC90)
			}
			if v > utf8.MaxRune {
				e.gnu = append(e.gnu, name+" is outside the UCS codespace")
				if prefix == "u" {
					e.fail("converting UCN to execution character set")
					return ifValue{}
				}
			}
			chars = append(chars, charElements(prefix, v)...)
			continue
		} else {
			v = uint32(c) // \\ \' \" \? and, with a warning in GCC, any other
		}
		chars = append(chars, v)
	}
	if msg := charConstantWarning(prefix != "", len(chars)); msg != "" && prefix == "u8" {
		e.fail("%s", msg) // C2X's u8'a' is one byte
		return ifValue{}
	} else if msg != "" {
		e.warned = append(e.warned, msg)
	}
	last := chars[len(chars)-1]
	switch {
	case prefix == "u":
		return ifValue{uint64(last & 0xffff), true}
	case prefix == "u8":
		return ifValue{uint64(last & 0xff), true}
	case prefix == "L" && !isUnsignedType(targetSystem.wchar):
		return ifValue{bits: uint64(int64(int32(last)))}
	case prefix != "":
		return ifValue{uint64(last), true}
	case len(chars) == 1 && targetSystem.charSigned:
		return ifValue{bits: uint64(int64(int8(last)))}
	case len(chars) == 1:
		return ifValue{uint64(last & 0xff), true}
	}
	var v uint32
	for _, c := range chars {
		v = v<<8 | c&0xff
	}
	return ifValue{bits: uint64(int64(int32(v)))}
}

// guardHeader keeps a second inclusion of a built-in header from declaring its
// contents again. <assert.h> is made to be included again: it defines assert
// anew each time, as NDEBUG then says. <stddef.h> gives wint_t to whoever asks,
// also after the first time.
func guardHeader(name, content string) string {
	if name == "assert.h" || content == "" {
		return content
	}
	again := ""
	if i := strings.Index(content, "#ifdef __need_wint_t"); i >= 0 {
		content, again = content[:i], content[i:]
	}
	guard := "_GASTON_BUILTIN_" + strings.ToUpper(strings.NewReplacer("/", "_", ".", "_").Replace(name))
	return "#ifndef " + guard + "\n#define " + guard + "\n" + content + "\n#endif\n" + again
}

// builtinHeader returns the virtual content of a standard header, unless
// -nostdinc removed the built-in headers.
func (p *preprocessor) builtinHeader(filename string) (string, bool) {
	if targetSystem.macos {
		// The compiler's own headers for macOS, and no library's (sdk.go).
		content, ok := macosHeaders[filename]
		if !macHeaders.own {
			ok = false
		}
		return guardHeader(filename, longDoubleMacros(content)), ok
	}
	if p.noStdInc {
		return "", false
	}
	content, ok := builtinHeaders[filename]
	return guardHeader(filename, longDoubleMacros(content)), ok
}

// quadMacros are the values that the macros which describe long double have
// where it is binary128, by the end of their names: those of gcc 13. An empty
// one is a macro that the compiler does without then.
var quadMacros = map[string]string{
	"LDBL_MANT_DIG": "113", "LDBL_DIG": "33", "LDBL_DECIMAL_DIG": "36", "DECIMAL_DIG": "36",
	"LDBL_MIN_EXP": "(-16381)", "LDBL_MAX_EXP": "16384", "LDBL_MIN_10_EXP": "(-4931)", "LDBL_MAX_10_EXP": "4932",
	"LDBL_MAX": "1.18973149535723176508575932662800702e+4932L", "LDBL_NORM_MAX": "1.18973149535723176508575932662800702e+4932L",
	"LDBL_MIN": "3.36210314311209350626267781732175260e-4932L", "LDBL_EPSILON": "1.92592994438723585305597794258492732e-34L",
	"LDBL_DENORM_MIN": "6.47517511943802511092443895822764655e-4966L", "LDBL_TRUE_MIN": "6.47517511943802511092443895822764655e-4966L",
	"__builtin_copysignl(x,y)": "", "__builtin_issignalingl(x)": "",
}

// quadMacroLines gives the macros of src that quadMacros names their values
// there. One defined as another macro follows it.
func quadMacroLines(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] != "#define" {
			continue
		}
		v, ok := quadMacros[strings.TrimSuffix(strings.TrimPrefix(f[1], "__"), "__")]
		if !ok {
			v, ok = quadMacros[f[1]]
		}
		switch {
		case !ok || strings.HasPrefix(f[2], "__LDBL_"):
		case v == "":
			lines[i] = ""
		default:
			lines[i] = "#define " + f[1] + " " + v
		}
	}
	return strings.Join(lines, "\n")
}

// longDoubleMacros adapts the macros that describe long double in a built-in
// header to binary128, or to -mlong-double-64: they get the values of those for
// double then.
func longDoubleMacros(src string) string {
	if longDoubleCType().Kind == TypeQuad {
		return quadMacroLines(src)
	}
	if !useLongDouble64 {
		return src
	}
	double := make(map[string]string)
	lines := strings.Split(src, "\n")
	for _, line := range lines {
		if f := strings.Fields(line); len(f) > 2 && f[0] == "#define" {
			double[f[1]] = f[2]
		}
	}
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] != "#define" {
			continue
		}
		name := strings.Replace(f[1], "LDBL_", "DBL_", 1)
		if f[1] == "__SIZEOF_LONG_DOUBLE__" {
			name = "__SIZEOF_DOUBLE__"
		}
		if v, ok := double[name]; ok && name != f[1] {
			// The value is double's; the type stays long double.
			if strings.HasSuffix(f[2], "L") && !strings.HasSuffix(v, "L") {
				v += "L"
			}
			lines[i] = "#define " + f[1] + " " + v
		}
	}
	return strings.Join(lines, "\n")
}
