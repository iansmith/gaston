package main

import (
	"fmt"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// standardFunctions are the functions that the library clause of C11 puts in
// each header, and after them those of POSIX and GNU that gaston's headers
// declared when the table was made. Picolibc 1.8.6 declares each in the same
// header. The test takes of them what libgastonc.a defines, so a name that the
// archive has not yet does no harm here.
var standardFunctions = map[string]string{
	"complex.h":  complexNames(),
	"ctype.h":    "isalnum isalpha isblank iscntrl isdigit isgraph islower isprint ispunct isspace isupper isxdigit tolower toupper",
	"fenv.h":     "feclearexcept fegetexceptflag feraiseexcept fesetexceptflag fetestexcept fegetround fesetround fegetenv feholdexcept fesetenv feupdateenv fedisableexcept",
	"inttypes.h": "imaxabs imaxdiv strtoimax strtoumax wcstoimax wcstoumax",
	"locale.h":   "setlocale localeconv",
	"math.h":     mathNames(),
	"signal.h":   "signal raise",
	"stdio.h": "remove rename tmpfile tmpnam fclose fflush fopen freopen setbuf setvbuf fprintf fscanf printf scanf snprintf sprintf sscanf " +
		"vfprintf vfscanf vprintf vscanf vsnprintf vsprintf vsscanf fgetc fgets fputc fputs getc getchar putc putchar puts ungetc " +
		"fread fwrite fgetpos fseek fsetpos ftell rewind clearerr feof ferror perror",
	"stdlib.h": "atof atoi atol atoll strtod strtof strtold strtol strtoll strtoul strtoull rand srand aligned_alloc calloc free malloc realloc " +
		"abort atexit at_quick_exit exit _Exit getenv quick_exit system bsearch qsort abs labs llabs div ldiv lldiv " +
		"mblen mbtowc wctomb mbstowcs wcstombs",
	"string.h": "memcpy memmove strcpy strncpy strcat strncat memcmp strcmp strcoll strncmp strxfrm memchr strchr strcspn strpbrk strrchr " +
		"strspn strstr strtok memset strerror strlen strtok_r strnlen",
	"time.h":  "clock difftime mktime time timespec_get asctime ctime gmtime localtime strftime",
	"uchar.h": "mbrtoc16 c16rtomb mbrtoc32 c32rtomb",
	"wchar.h": "fwprintf fwscanf swprintf swscanf vfwprintf vfwscanf vswprintf vswscanf vwprintf vwscanf wprintf wscanf fgetwc fputwc " +
		"fputws fwide getwc getwchar putwc putwchar ungetwc wcstod wcstof wcstold wcstol wcstoll wcstoul wcstoull wcscpy wcsncpy " +
		"wmemcpy wmemmove wcscat wcsncat wcscmp wcscoll wcsncmp wcsxfrm wmemcmp wcschr wcscspn wcspbrk wcsrchr wcsspn wcsstr wcstok " +
		"wmemchr wcslen wmemset wcsftime btowc wctob mbsinit mbrlen mbrtowc wcrtomb mbsrtowcs wcsrtombs " +
		"mbsnrtowcs wcsnrtombs wcpcpy wcpncpy wcsdup wcsnlen wcscasecmp wcsncasecmp wcscasecmp_l wcsncasecmp_l wcscoll_l wcsxfrm_l " +
		"wcwidth wcswidth wcslcat wcslcpy wmempcpy wcsftime_l wcstod_l wcstof_l wcstol_l wcstoll_l wcstoul_l wcstoull_l",
	"wctype.h": "iswalnum iswalpha iswblank iswcntrl iswdigit iswgraph iswlower iswprint iswpunct iswspace iswupper iswxdigit iswctype wctype " +
		"towlower towupper towctrans wctrans",
}

func mathNames() string {
	var names []string
	for _, n := range strings.Fields("acos asin atan atan2 cos sin tan acosh asinh atanh cosh sinh tanh exp exp2 expm1 frexp ilogb ldexp " +
		"log log10 log1p log2 logb modf scalbn scalbln cbrt fabs hypot pow sqrt erf erfc lgamma tgamma ceil floor nearbyint rint " +
		"lrint llrint round lround llround trunc fmod remainder remquo copysign nan nextafter nexttoward fdim fmax fmin fma") {
		names = append(names, n, n+"f", n+"l")
	}
	return strings.Join(names, " ")
}

func complexNames() string {
	var names []string
	for _, n := range strings.Fields("cacos casin catan ccos csin ctan cacosh casinh catanh ccosh csinh ctanh cexp clog cabs cpow csqrt carg cimag conj cproj creal") {
		names = append(names, n, n+"f", n+"l")
	}
	return strings.Join(names, " ")
}

// trackedArchive is the libgastonc.a that the tests link.
const trackedArchive = "third-party/picolibc/output/lib/libgastonc.a"

func archiveFunctions(t *testing.T) map[string]bool {
	t.Helper()
	_, symbols, err := archiveRead(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	defined := map[string]bool{}
	for name := range symbols {
		defined[name] = true
	}
	return defined
}

var unknownName = regexp.MustCompile(`'(\w+)'`)

// TestDefaultHeadersDeclareTheArchive checks that every standard function that
// libgastonc.a defines is declared by its default header.
func TestDefaultHeadersDeclareTheArchive(t *testing.T) {
	bin := driverBin(t)
	defined := archiveFunctions(t)
	var headers []string
	for h := range standardFunctions {
		headers = append(headers, h)
	}
	slices.Sort(headers)
	for _, header := range headers {
		var names []string
		for _, n := range strings.Fields(standardFunctions[header]) {
			if defined[n] {
				names = append(names, n)
			}
		}
		var missing []string
		// gaston may stop at the first names it does not know.
		for len(names) > 0 {
			// Everything that a program can ask for.
			src := "#define _GNU_SOURCE 1\n#include <" + header + ">\nvoid use(void) {\n"
			for _, n := range names {
				src += "    (void)&" + n + ";\n"
			}
			dir := tree(t, map[string]string{"a.c": src + "}\n"})
			got := runIn(t, dir, bin, "-c", "a.c")
			if got.status == 0 {
				break
			}
			before := len(missing)
			for _, m := range unknownName.FindAllStringSubmatch(got.stderr, -1) {
				if i := slices.Index(names, m[1]); i >= 0 {
					missing = append(missing, m[1])
					names = slices.Delete(names, i, i+1)
				}
			}
			if len(missing) == before {
				t.Errorf("<%s>: %s", header, got.stderr)
				break
			}
		}
		if len(missing) > 0 {
			t.Errorf("<%s> does not declare %d functions of the archive: %s", header, len(missing), strings.Join(missing, " "))
		}
	}
}

// undeclaredList names the functions of the archive that no default header
// declares, whatever a program defines, in sections by why.
const undeclaredList = "third-party/picolibc/undeclared.txt"

// The table above has only the names somebody thought of. This one takes every
// function of the archive whose name is not reserved, so that one which no
// header declares is either on the list or a failure.
func TestArchiveFunctionsAreDeclared(t *testing.T) {
	bin := driverBin(t)
	var names []string
	for n := range archiveFunctions(t) {
		if token.IsIdentifier(n) && !strings.HasPrefix(n, "_") {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	headers := slices.Collect(maps.Keys(allBuiltinHeaders()))
	onDisk, err := filepath.Glob("libc/*.h")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range onDisk {
		headers = append(headers, filepath.Base(h))
	}
	slices.Sort(headers)
	src := "#define _GNU_SOURCE 1\n#define _BSD_SOURCE 1\n"
	for _, h := range slices.Compact(headers) {
		// Of the compiler's extensions, not of the library.
		if strings.HasPrefix(h, "arm_") || slices.Contains(strings.Fields(
			"acc_prof.h backtrace.h gcov.h omp.h openacc.h stdfix.h tgmath.h unwind.h varargs.h"), h) {
			continue
		}
		src += "#include <" + h + ">\n"
	}
	var undeclared []string
	// gaston may stop at the first names it does not know.
	for len(names) > 0 {
		var use strings.Builder
		for _, n := range names {
			use.WriteString("    (void)&" + n + ";\n")
		}
		dir := tree(t, map[string]string{"a.c": src + "void use(void) {\n" + use.String() + "}\n"})
		got := runIn(t, dir, bin, "-c", "a.c")
		if got.status == 0 {
			break
		}
		before := len(undeclared)
		for _, m := range unknownName.FindAllStringSubmatch(got.stderr, -1) {
			if i := slices.Index(names, m[1]); i >= 0 {
				undeclared = append(undeclared, m[1])
				names = slices.Delete(names, i, i+1)
			}
		}
		if len(undeclared) == before {
			t.Fatal(got.stderr)
		}
	}
	slices.Sort(undeclared)
	text, err := os.ReadFile(undeclaredList)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, line := range strings.Split(string(text), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			listed = append(listed, line)
		}
	}
	for _, n := range undeclared {
		if !slices.Contains(listed, n) {
			t.Errorf("the archive defines %s, and no default header declares it", n)
		}
	}
	for _, n := range listed {
		if !slices.Contains(undeclared, n) {
			t.Errorf("%s is declared or gone: take it out of %s", n, undeclaredList)
		}
	}
}

// Where musl declares them, the functions beyond ISO C of <math.h> are.
func TestMathFeatureMacros(t *testing.T) {
	bin := driverBin(t)
	for _, c := range []struct {
		before, name string
		declared     bool
		args         []string
	}{
		{"#define _GNU_SOURCE\n", "exp10l", true, []string{"-std=c11"}},
		{"#define _GNU_SOURCE\n", "pow10f", true, nil},
		{"", "exp10", false, nil},
		{"", "j0", true, nil},
		{"", "drem", true, nil},
		{"", "j0", false, []string{"-std=c11"}},
		{"#define _XOPEN_SOURCE 700\n", "y1", true, []string{"-std=c11"}},
		{"#define _XOPEN_SOURCE 700\n", "drem", false, nil},
		{"#define _POSIX_C_SOURCE 200809L\n", "j0", false, nil},
		{"#define _DEFAULT_SOURCE\n", "significand", true, []string{"-std=c11"}},
	} {
		dir := tree(t, map[string]string{"a.c": c.before + "#include <math.h>\nvoid use(void) { (void)&" + c.name + "; }\n"})
		got := runIn(t, dir, bin, append(c.args, "-c", "a.c")...)
		if (got.status == 0) != c.declared {
			t.Errorf("%q %v: %s declared %v, want %v: %s", c.before, c.args, c.name, got.status == 0, c.declared, got.stderr)
		}
	}
}

// The second test needs the headers that the archive was compiled with, which
// are not tracked: build-native.sh --keep leaves them.
//
//	sh third-party/picolibc/build-native.sh --keep build/picolibc-tree build/libgastonc.a
const (
	picolibcTreeEnv = "GASTON_PICOLIBC_TREE"
	picolibcTree    = "build/picolibc-tree"
)

// An abiProbe is what a header says that the archive was compiled to agree
// with: types (name, or "struct x.member"), and macros with integer or string
// values.
type abiProbe struct {
	header                        string
	types, fields, values, string []string
	gnu                           bool // probed with _GNU_SOURCE
}

func abiProbes() []abiProbe {
	words := strings.Fields
	var pri []string
	for _, f := range words("PRId PRIu PRIx SCNd SCNu SCNx") {
		for _, n := range words("8 16 32 64 MAX PTR") {
			pri = append(pri, f+n)
		}
	}
	return []abiProbe{
		{header: "stdio.h", types: words("size_t fpos_t"),
			values: words("BUFSIZ EOF FOPEN_MAX FILENAME_MAX L_tmpnam TMP_MAX SEEK_SET SEEK_CUR SEEK_END _IOFBF _IOLBF _IONBF")},
		{header: "stdlib.h", types: words("size_t wchar_t div_t ldiv_t lldiv_t"),
			fields: words("div_t.quot div_t.rem ldiv_t.quot ldiv_t.rem lldiv_t.quot lldiv_t.rem"),
			values: words("RAND_MAX EXIT_SUCCESS EXIT_FAILURE")},
		{header: "string.h", types: words("size_t")},
		{header: "time.h", types: words("time_t clock_t size_t"),
			fields: []string{"struct tm.tm_sec", "struct tm.tm_min", "struct tm.tm_hour", "struct tm.tm_mday", "struct tm.tm_mon",
				"struct tm.tm_year", "struct tm.tm_wday", "struct tm.tm_yday", "struct tm.tm_isdst",
				"struct timespec.tv_sec", "struct timespec.tv_nsec"},
			values: words("CLOCKS_PER_SEC")},
		{header: "unistd.h", types: words("size_t ssize_t off_t")},
		{header: "regex.h", types: words("size_t regoff_t regex_t regmatch_t"),
			fields: []string{"regex_t.re_magic", "regex_t.re_nsub", "regex_t.re_endp", "regex_t.re_g",
				"regmatch_t.rm_so", "regmatch_t.rm_eo"},
			values: words("REG_EXTENDED REG_ICASE REG_NOSUB REG_NEWLINE REG_NOTBOL REG_NOTEOL REG_STARTEND REG_NOMATCH " +
				"REG_BADPAT REG_ECOLLATE REG_ECTYPE REG_EESCAPE REG_ESUBREG REG_EBRACK REG_EPAREN REG_EBRACE REG_BADBR " +
				"REG_ERANGE REG_ESPACE REG_BADRPT")},
		{header: "search.h", gnu: true, types: words("size_t ENTRY ACTION VISIT"),
			fields: []string{"ENTRY.key", "ENTRY.data", "struct hsearch_data.htable", "struct hsearch_data.htablesize"},
			values: words("FIND ENTER")},
		{header: "getopt.h",
			fields: []string{"struct option.name", "struct option.has_arg", "struct option.flag", "struct option.val"},
			values: words("no_argument required_argument optional_argument")},
		{header: "errno.h", values: words("EPERM ENOENT ESRCH EINTR EIO ENXIO E2BIG ENOEXEC EBADF ECHILD EAGAIN ENOMEM EACCES EFAULT " +
			"EBUSY EEXIST EXDEV ENODEV ENOTDIR EISDIR EINVAL ENFILE EMFILE ENOTTY ETXTBSY EFBIG ENOSPC ESPIPE EROFS EMLINK EPIPE " +
			"EDOM ERANGE EDEADLK ENAMETOOLONG ENOLCK ENOSYS ENOTEMPTY ELOOP ENOMSG EIDRM ENOSTR ENODATA ETIME ENOSR ENOLINK " +
			"EPROTO EBADMSG EOVERFLOW EILSEQ ENOTSOCK EDESTADDRREQ EMSGSIZE EPROTOTYPE ENOPROTOOPT EPROTONOSUPPORT EOPNOTSUPP " +
			"EAFNOSUPPORT EADDRINUSE EADDRNOTAVAIL ENETDOWN ENETUNREACH ENETRESET ECONNABORTED ECONNRESET ENOBUFS EISCONN " +
			"ENOTCONN ETIMEDOUT ECONNREFUSED EHOSTUNREACH EALREADY EINPROGRESS ESTALE EDQUOT ECANCELED EOWNERDEAD " +
			"ENOTRECOVERABLE ENOTSUP EWOULDBLOCK")},
		{header: "signal.h", types: words("sig_atomic_t"),
			values: words("SIGHUP SIGINT SIGQUIT SIGILL SIGTRAP SIGABRT SIGBUS SIGFPE SIGKILL SIGUSR1 SIGSEGV SIGUSR2 SIGPIPE SIGALRM SIGTERM")},
		{header: "math.h", types: words("float_t double_t"),
			values: words("FP_NAN FP_INFINITE FP_ZERO FP_SUBNORMAL FP_NORMAL FP_ILOGB0 FP_ILOGBNAN MATH_ERRNO MATH_ERREXCEPT math_errhandling")},
		{header: "locale.h", types: words("locale_t"),
			values: words("LC_ALL LC_COLLATE LC_CTYPE LC_MONETARY LC_NUMERIC LC_TIME LC_MESSAGES " +
				"LC_ALL_MASK LC_COLLATE_MASK LC_CTYPE_MASK LC_MONETARY_MASK LC_NUMERIC_MASK LC_TIME_MASK LC_MESSAGES_MASK"),
			fields: []string{"struct lconv.decimal_point", "struct lconv.thousands_sep", "struct lconv.grouping", "struct lconv.int_curr_symbol",
				"struct lconv.currency_symbol", "struct lconv.mon_decimal_point", "struct lconv.frac_digits", "struct lconv.p_cs_precedes",
				"struct lconv.n_sign_posn", "struct lconv.int_p_sign_posn"}},
		{header: "inttypes.h", types: words("intmax_t imaxdiv_t"), fields: words("imaxdiv_t.quot imaxdiv_t.rem"), string: pri},
		{header: "stdint.h", types: words("int8_t int16_t int32_t int64_t int_least16_t int_least32_t int_fast8_t int_fast16_t " +
			"int_fast32_t int_fast64_t uint_fast16_t uint_fast32_t intptr_t intmax_t"),
			values: words("INT_FAST16_MAX INT_FAST32_MAX SIZE_MAX PTRDIFF_MAX WCHAR_MAX WINT_MAX SIG_ATOMIC_MAX")},
		{header: "wchar.h", types: words("size_t wchar_t wint_t mbstate_t"), values: words("WEOF WCHAR_MIN WCHAR_MAX")},
		{header: "wctype.h", types: words("wint_t wctype_t wctrans_t"), values: words("WEOF")},
		{header: "fenv.h", types: words("fenv_t fexcept_t"),
			values: words("FE_INVALID FE_DIVBYZERO FE_OVERFLOW FE_UNDERFLOW FE_INEXACT FE_ALL_EXCEPT FE_TONEAREST FE_UPWARD FE_DOWNWARD FE_TOWARDZERO")},
	}
}

func (p abiProbe) source() string {
	var b strings.Builder
	if p.gnu {
		b.WriteString("#define _GNU_SOURCE 1\n")
	}
	fmt.Fprintf(&b, "#include <stddef.h>\n#include <%s>\nextern int printf(const char *, ...);\n", p.header)
	b.WriteString(`#define TYPE(x) _Generic((x), signed char: "schar", unsigned char: "uchar", short: "short", unsigned short: "ushort", \
    int: "int", unsigned: "uint", long: "long", unsigned long: "ulong", long long: "llong", unsigned long long: "ullong", \
    float: "float", double: "double", default: "other")
int main(void) {
`)
	for _, t := range p.types {
		fmt.Fprintf(&b, "    printf(\"%s: size %%d align %%d\\n\", (int)sizeof(%s), (int)_Alignof(%s));\n", t, t, t)
	}
	for _, f := range p.fields {
		t, m, _ := strings.Cut(f, ".")
		fmt.Fprintf(&b, "    printf(\"%s: offset %%d size %%d of %%d\\n\", (int)offsetof(%s, %s), (int)sizeof(((%s *)0)->%s), (int)sizeof(%s));\n",
			f, t, m, t, m, t)
	}
	for _, v := range p.values {
		fmt.Fprintf(&b, "#ifdef %s\n    printf(\"%s: %%s %%lld\\n\", TYPE(%s), (long long)(%s));\n#else\n    printf(\"%s: not a macro\\n\");\n#endif\n", v, v, v, v, v)
	}
	for _, s := range p.string {
		fmt.Fprintf(&b, "#ifdef %s\n    printf(\"%s: %%s\\n\", %s);\n#else\n    printf(\"%s: not a macro\\n\");\n#endif\n", s, s, s, s)
	}
	b.WriteString("    return 0;\n}\n")
	return b.String()
}

// abiDecided are the differences that stay, and why. What the archive's
// headers do not define at all is not a difference.
var abiDecided = map[string]string{
	// raise and signal of the archive only index a table with these; kill and
	// sigaction go to the kernel, whose numbers gaston has.
	"signal.h SIGBUS":  "Linux's number",
	"signal.h SIGUSR1": "Linux's number",
	"signal.h SIGUSR2": "Linux's number",
	// The same value; C11 wants the type clock_t, as GCC's headers have it.
	"time.h CLOCKS_PER_SEC": "clock_t",
}

// MB_CUR_MAX is a call into the archive, so it is compared as text.
func mbCurMax(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "#define MB_CUR_MAX ") {
			return line
		}
	}
	return ""
}

// TestDefaultHeadersMatchTheArchive compares what libc/ says of types and
// constants with what the headers that the archive was compiled with say.
func TestDefaultHeadersMatchTheArchive(t *testing.T) {
	tree_ := os.Getenv(picolibcTreeEnv)
	if tree_ == "" {
		tree_ = picolibcTree
	}
	tree_, err := filepath.Abs(tree_)
	if err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(tree_, "libm/include/time.h")) {
		t.Skipf("no picolibc headers in %s: make them with build-native.sh --keep, or name them with $%s", tree_, picolibcTreeEnv)
	}
	requireProgRunner(t)
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	bin := driverBin(t)
	libc, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	stdlib := tree(t, map[string]string{"a.c": "#include <stdlib.h>\n"})
	ours := runIn(t, stdlib, bin, "--sysroot="+libc, "-E", "-dM", "a.c")
	theirs := runIn(t, stdlib, bin, "-nostdinc", "-I", tree_+"/libm/include", "-I", libc+"/libc", "-E", "-dM", "a.c")
	if a, b := mbCurMax(ours.stdout), mbCurMax(theirs.stdout); a != b {
		t.Errorf("<stdlib.h> %q; the archive: %q", a, b)
	}
	for _, p := range abiProbes() {
		dir := tree(t, map[string]string{"a.c": p.source()})
		says := func(args ...string) []string {
			t.Helper()
			if got := runIn(t, dir, bin, append(args, "-c", "a.c", "-o", "a.o")...); got.status != 0 {
				t.Errorf("<%s> %v: %s", p.header, args, got.stderr)
				return nil
			}
			if got := runIn(t, dir, gcc, "-static", "a.o", "-o", "a"); got.status != 0 {
				t.Errorf("<%s> %v: link: %s", p.header, args, got.stderr)
				return nil
			}
			out, err := progCmd(filepath.Join(dir, "a")).Output()
			if err != nil {
				t.Errorf("<%s> %v: %v", p.header, args, err)
				return nil
			}
			return strings.Split(strings.TrimSpace(string(out)), "\n")
		}
		// The order of the include directories with which gastonlibc compiles
		// the sources of that part.
		archive := []string{"-nostdinc", "-I", tree_ + "/libm/include", "-I", tree_ + "/picolibc/libc/include", "-I", libc + "/libc"}
		if p.header == "stdio.h" {
			archive = slices.Insert(archive, 1, "-I", tree_+"/picolibc/libc/tinystdio")
		}
		ours, theirs := says("--sysroot="+libc), says(archive...)
		if ours == nil || theirs == nil || len(ours) != len(theirs) {
			continue
		}
		for i := range ours {
			name, _, _ := strings.Cut(ours[i], ":")
			if ours[i] != theirs[i] && theirs[i] != name+": not a macro" && abiDecided[p.header+" "+name] == "" {
				t.Errorf("<%s> %s; the archive: %s", p.header, ours[i], theirs[i])
			}
		}
	}
}

// TestWideStringFeatureMacros checks that <wchar.h> declares what POSIX and
// XSI add only to those who have not asked for less.
func TestWideStringFeatureMacros(t *testing.T) {
	bin := driverBin(t)
	for _, c := range []struct {
		before, name string
		declared     bool
		args         []string
	}{
		{"", "wcsdup", true, nil},
		{"", "wcwidth", false, nil},
		{"#define _XOPEN_SOURCE 700\n", "wcwidth", true, nil},
		{"#define _GNU_SOURCE\n", "wcwidth", true, []string{"-std=c11"}},
		{"", "wcsdup", false, []string{"-std=c11"}},
		{"#define _POSIX_C_SOURCE 200809L\n", "wcsdup", true, []string{"-std=c11"}},
		{"#define _POSIX_C_SOURCE 200809L\n", "wcslcpy", false, nil},
		{"", "wmempcpy", false, nil},
	} {
		dir := tree(t, map[string]string{"a.c": c.before + "#include <wchar.h>\nvoid use(void) { (void)&" + c.name + "; }\n"})
		got := runIn(t, dir, bin, append(c.args, "-c", "a.c")...)
		if (got.status == 0) != c.declared {
			t.Errorf("%q %v: %s declared %v, want %v: %s", c.before, c.args, c.name, got.status == 0, c.declared, got.stderr)
		}
	}
}
