package main

import (
	"slices"
	"strings"
	"sync"
)

// libattrs.go: the attributes that gcc 13 itself gives the functions it has
// built in, for __builtin_has_attribute (hasattr.go). Measured by asking gcc,
// with the queries that TestLibraryAttributes repeats.

// builtinAttrs are the functions, without "__builtin_", by their attributes.
// The atomic operations that are not here have "nothrow leaf". A function that
// may set errno is const only without -fmath-errno (errno-const), one that
// depends on the rounding is pure under -frounding-math (rounding-const, and
// errno-const too, but not errno-only-const). "nonnull" is for every pointer.
var builtinAttrs = []struct{ attrs, names string }{
	{"nothrow leaf", `__clear_cache feclearexcept fegetenv fegetexceptflag feholdexcept fesetenv fesetround fetestexcept free
		frexp frexpf frexpl gamma gamma_r gammaf gammaf_r gammal gammal_r lgamma lgamma_r lgammaf lgammaf_r
		lgammal lgammal_r modf modff modfl remquo remquof remquol sincos sincosf sincosl va_copy va_end va_start`},
	{"const nothrow leaf", `__atomic_always_lock_free __atomic_is_lock_free abs add_overflow_p assume_aligned bswap16 bswap32
		bswap64 ceil ceilf ceill cimag cimagf cimagl clrsb clrsbl clrsbll clz clzl clzll conj conjf conjl
		constant_p copysign copysignf copysignl cproj cprojf cprojl creal crealf creall ctz ctzl ctzll expect
		expect_with_probability fabs fabsf fabsl ffs ffsimax ffsl ffsll finite finitef finitel floor floorf
		floorl fmax fmaxf fmaxl fmin fminf fminl fpclassify huge_val huge_valf huge_valf16 huge_vall iceil
		iceilf iceill ifloor ifloorf ifloorl imaxabs inf inff inff16 infl isascii isdigit isfinite isgreater
		isgreaterequal isinf_sign isinff isinfl isless islessequal islessgreater isnan isnanf isnanl isnormal
		isunordered isxdigit labs lceil lceilf lceill lfloor lfloorf lfloorl llabs llceil llceilf llceill
		llfloor llfloorf llfloorl mul_overflow_p nearbyint nearbyintf nearbyintl object_size parity parityl
		parityll popcount popcountl popcountll round roundeven roundevenf roundevenl roundf roundl signbit
		signbitf signbitl sub_overflow_p toascii trunc truncf truncl`},
	{"errno-const nothrow leaf", `acos acosf acosh acoshf acoshl acosl asin asinf asinl atan2 atan2f atan2l atanh atanhf atanhl cosh coshf
		coshl drem dremf dreml erfc erfcf erfcl exp exp10 exp10f exp10l exp2 exp2f exp2l expf expl expm1 expm1f
		expm1l fdim fdimf fdiml fmod fmodf fmodl hypot hypotf hypotl ilogb ilogbf ilogbl irint irintf irintl j0
		j0f j0l j1 j1f j1l jn jnf jnl ldexp ldexpf ldexpl llrint llrintf llrintl log log10 log10f log10l log1p
		log1pf log1pl log2 log2f log2l logb logbf logbl logf logl lrint lrintf lrintl pow pow10 pow10f pow10l
		powf powl remainder remainderf remainderl scalb scalbf scalbl scalbln scalblnf scalblnl scalbn scalbnf
		scalbnl significand significandf significandl sinh sinhf sinhl sqrt sqrtf sqrtl tgamma tgammaf tgammal
		y0 y0f y0l y1 y1f y1l yn ynf ynl`},
	{"rounding-const nothrow leaf", `asinh asinhf asinhl atan atanf atanl cabs cabsf cabsl cacos cacosf cacosh cacoshf cacoshl cacosl carg
		cargf cargl casin casinf casinh casinhf casinhl casinl catan catanf catanh catanhf catanhl catanl cbrt
		cbrtf cbrtl ccos ccosf ccosh ccoshf ccoshl ccosl cexp cexpf cexpl clog clog10 clog10f clog10l clogf
		clogl cos cosf cosl cpow cpowf cpowl csin csinf csinh csinhf csinhl csinl csqrt csqrtf csqrtl ctan ctanf
		ctanh ctanhf ctanhl ctanl erf erff erfl fma fmaf fmal powi powif powil rint rintf rintl sin sinf sinl
		tan tanf tanh tanhf tanhl tanl`},
	{"nothrow leaf nonnull", `__memcpy_chk __memmove_chk __memset_chk __strcat_chk __strcpy_chk __strncat_chk __strncpy_chk
		add_overflow bcopy bzero clear_padding memcpy memmove memset mul_overflow posix_memalign sadd_overflow
		saddl_overflow saddll_overflow smul_overflow smull_overflow smulll_overflow ssub_overflow ssubl_overflow
		ssubll_overflow strcat strcpy strncat strncpy sub_overflow uadd_overflow uaddl_overflow uaddll_overflow
		umul_overflow umull_overflow umulll_overflow usub_overflow usubl_overflow usubll_overflow`},
	{"pure nothrow leaf", `dynamic_object_size fegetround isalnum isalpha isblank iscntrl isgraph islower isprint ispunct isspace
		isupper iswalnum iswalpha iswblank iswcntrl iswdigit iswgraph iswlower iswprint iswpunct iswspace
		iswupper iswxdigit tolower toupper towlower towupper`},
	{"pure nothrow leaf nonnull", `bcmp index memchr memcmp rindex strcasecmp strchr strcmp strcspn strlen strncasecmp strncmp strnlen
		strpbrk strrchr strspn strstr`},
	{"errno-only-const nothrow leaf", `iround iroundf iroundl llround llroundf llroundl lround lroundf lroundl nextafter nextafterf nextafterl
		nexttoward nexttowardf nexttowardl`},
	{"nonnull", `fputc fputc_unlocked fputs fputs_unlocked fwrite fwrite_unlocked putc putc_unlocked puts puts_unlocked`},
	{"const nothrow nonnull", `nan nanf nanf16 nanl nans nansf nansf16 nansf16b nansl`},
	{"", `feraiseexcept fesetexceptflag feupdateenv frame_address frob_return_addr putchar putchar_unlocked`},
	{"leaf", `classify_type extract_return_addr prefetch return_address stack_restore stack_save`},
	{"nothrow leaf returns_nonnull nonnull", `__mempcpy_chk __stpcpy_chk __stpncpy_chk mempcpy stpcpy stpncpy`},
	{"nothrow", `execv execve execvp fork`},
	{"nonnull(1) format(printf)", `printf printf_unlocked vprintf`},
	{"nonnull(1,2) format(printf)", `fprintf fprintf_unlocked vfprintf`},
	{"nonnull(1) format(scanf)", `scanf vscanf`},
	{"nonnull(1,3) format(printf)", `__fprintf_chk __vfprintf_chk`},
	{"nonnull(2) format(printf)", `__printf_chk __vprintf_chk`},
	{"nonnull(2) format(scanf)", `fscanf vfscanf`},
	{"noreturn nothrow", `exit longjmp`},
	{"noreturn nothrow leaf", `_Exit _exit`},
	{"nothrow leaf malloc warn_unused_result nonnull", `strdup strndup`},
	{"nothrow nonnull(1,2) format(printf)", `sprintf vsprintf`},
	{"nothrow nonnull(1,4) format(printf)", `__sprintf_chk __vsprintf_chk`},
	{"nothrow nonnull(2) format(scanf)", `sscanf vsscanf`},
	{"nothrow nonnull(2) format_arg(2)", `dcgettext dgettext`},
	{"nothrow nonnull(3) format(printf)", `snprintf vsnprintf`},
	{"nothrow nonnull(5) format(printf)", `__snprintf_chk __vsnprintf_chk`},
	{"nothrow sentinel", `execl execlp`},
	{"const noreturn nothrow leaf cold", `unreachable`},
	{"const nothrow", `isinf`},
	{"noreturn nothrow leaf cold", `trap`},
	{"noreturn nothrow leaf cold transaction_pure", `abort`},
	{"nothrow leaf malloc returns_nonnull warn_unused_result alloc_size(1)", `alloca`},
	{"nothrow leaf malloc warn_unused_result alloc_size(1)", `malloc`},
	{"nothrow leaf malloc warn_unused_result alloc_size(1,2)", `calloc`},
	{"nothrow leaf returns_twice", `setjmp`},
	{"nothrow leaf warn_unused_result alloc_size(2)", `realloc`},
	{"nothrow malloc warn_unused_result alloc_size(2)", `aligned_alloc`},
	{"nothrow nonnull(1) format_arg(1)", `gettext`},
	{"nothrow nonnull(3) format(strfmon)", `strfmon`},
	{"nothrow nonnull(3) format(strftime)", `strftime`},
	{"nothrow sentinel(1)", `execle`},
	{"pure leaf", `memcmp_eq`},
}

// alwaysBuiltin reports whether name is one that is a built-in function
// whatever the program declares: "__builtin_memcpy", "__atomic_load_n".
func alwaysBuiltin(name string) bool {
	return (strings.HasPrefix(name, builtinPrefix) || strings.HasPrefix(name, "__atomic_") || strings.HasPrefix(name, "__sync_")) &&
		libraryAttrs(name) != nil
}

// libraryAttrs returns the attributes of the built-in function name, which
// has its "__builtin_" if it is called by that, nil if there is none.
func libraryAttrs(name string) []declAttr {
	text, ok := builtinAttrsByName()[strings.TrimPrefix(name, builtinPrefix)]
	if !ok {
		if atomicBuiltins[name] == nil {
			return nil
		}
		text = "nothrow leaf"
	}
	flags := floatingState()
	out := []declAttr{} // not nil: some have none
	add := func(word string) {
		name, args, _ := strings.Cut(strings.TrimSuffix(word, ")"), "(")
		out = append(out, declAttr{kind: attrKinds[name], name: name, args: args})
	}
	for _, word := range strings.Fields(text) {
		switch word {
		case "errno-const", "errno-only-const", "rounding-const":
			switch {
			case word != "rounding-const" && flags.errno:
			case word != "errno-only-const" && flags.rounding:
				add("pure")
			default:
				add("const")
			}
		default:
			add(word)
		}
	}
	return out
}

var builtinAttrsByName = sync.OnceValue(func() map[string]string {
	m := make(map[string]string)
	for _, b := range builtinAttrs {
		for _, name := range strings.Fields(b.names) {
			m[name] = b.attrs
		}
	}
	return m
})

// withLibraryAttrs returns the attributes of the function name, which the
// program has given the attributes said: with those of the built-in function,
// if the program's is that one. Of two that exclude each other the built-in
// function's counts, but a format of the program's takes the place of its own.
func (l *lexer) withLibraryAttrs(name string, said []declAttr) []declAttr {
	if !alwaysBuiltin(name) {
		sig := l.sym.funcs[name]
		if l.isNestedFunction(name) || !plainBuiltin(name) || l.sym.replaced[name] || sig != nil && sig.IsStatic {
			return said
		}
	}
	own := libraryAttrs(name)
	has := func(list []declAttr, name string) bool {
		return slices.ContainsFunc(list, func(a declAttr) bool { return a.name == name })
	}
	out := slices.DeleteFunc(slices.Clone(own), func(a declAttr) bool { return a.name == "format" && has(said, "format") })
	for _, a := range said {
		if !slices.ContainsFunc(slices.Concat(apart[a.name], conflictingAttrs[a.name]), func(other string) bool { return has(own, other) }) {
			out = append(out, a)
		}
	}
	return out
}
