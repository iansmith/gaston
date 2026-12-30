// builtins.go — the __builtin_* names that gcc gives a meaning and that no
// other part of the compiler handles: the library builtins, which are the C
// library function of the same name, and a few with semantics of their own.
//
// semcheck.go calls checkBuiltin for every call of a __builtin_ name and
// irgen.go calls genBuiltin. A name that neither this file nor the compiler's
// own predeclarations know is a compile error.
package main

import (
	"fmt"
	"math/big"
	"math/bits"
	"regexp"
	"strings"
	"sync"
)

const builtinPrefix = "__builtin_"

// libraryDecls declares the library functions that gcc 13 has as built-in
// functions, with the types gcc gives them: FILE *, struct tm * and the
// floating-point environment are void *. The program may call each as
// __builtin_NAME, which is the library function NAME with this prototype,
// whatever the program declares; and a call of NAME that no declaration is in
// scope for has this type where gcc gives it (implicitfn.go).
//
// They are in the order of the standards that have them: std is the first of
// the options -std=c89, iso9899:199409, c99, c11 and c2x with which gcc knows
// the functions under their own names, "gnu" for those that it knows so only
// when the standard is not a strict one (-std=gnu17, the default).
//
// math declares the functions that are three functions each: "T f(T)" is
// "double f(double)", "float ff(float)" and "long double fl(long double)".
//
// A parameter that has a name is a pointer to a type that gcc does not know
// when it declares the function: FILE, struct tm, fenv_t and fexcept_t. It is
// "void *" here as it is there, and a program's declaration of the function
// may have a pointer to any object type in its place (declaresBuiltin).
//
// The list is gcc's, measured on this host: testdata/gcc13_library_builtins.txt
// has it as gcc prints it and says how it was made, and TestLibraryBuiltinList
// holds this table to it. The versions of the functions of <math.h> for the
// _FloatN and _DecimalN types are not here: gaston has no such types.
var libraryDecls = []struct{ std, decls, math string }{
	{"c89", `
void abort(void), exit(int), free(void *);
void *calloc(unsigned long, unsigned long), *malloc(unsigned long);
void *memchr(const void *, int, unsigned long), *memcpy(void *, const void *, unsigned long);
void *memmove(void *, const void *, unsigned long), *memset(void *, int, unsigned long);
void *realloc(void *, unsigned long);
char *strcat(char *, const char *), *strchr(const char *, int), *strcpy(char *, const char *);
char *strncat(char *, const char *, unsigned long), *strncpy(char *, const char *, unsigned long);
char *strpbrk(const char *, const char *), *strrchr(const char *, int), *strstr(const char *, const char *);
double acos(double), asin(double), atan(double), atan2(double, double), ceil(double), cos(double);
double cosh(double), exp(double), fabs(double), floor(double), fmod(double, double), frexp(double, int *);
double ldexp(double, int), log(double), log10(double), modf(double, double *), pow(double, double);
double sin(double), sinh(double), sqrt(double), tan(double), tanh(double);
int abs(int), fprintf(void *file, const char *, ...), fputc(int, void *file), fputs(const char *, void *file);
int fscanf(void *file, const char *, ...), isalnum(int), isalpha(int), iscntrl(int), isdigit(int), isgraph(int);
int islower(int), isprint(int), ispunct(int), isspace(int), isupper(int), isxdigit(int);
int memcmp(const void *, const void *, unsigned long), printf(const char *, ...), putc(int, void *file);
int putchar(int), puts(const char *), scanf(const char *, ...), sprintf(char *, const char *, ...);
int sscanf(const char *, const char *, ...), strcmp(const char *, const char *);
int strncmp(const char *, const char *, unsigned long), tolower(int), toupper(int);
int vfprintf(void *file, const char *, __builtin_va_list), vprintf(const char *, __builtin_va_list);
int vsprintf(char *, const char *, __builtin_va_list);
long labs(long);
unsigned long fwrite(const void *, unsigned long, unsigned long, void *file);
unsigned long strcspn(const char *, const char *);
unsigned long strftime(char *, unsigned long, const char *, const void *tm), strlen(const char *);
unsigned long strspn(const char *, const char *);
`, `
`},
	{"iso9899:199409", `
int iswalnum(unsigned), iswalpha(unsigned), iswcntrl(unsigned), iswdigit(unsigned), iswgraph(unsigned);
int iswlower(unsigned), iswprint(unsigned), iswpunct(unsigned), iswspace(unsigned), iswupper(unsigned);
int iswxdigit(unsigned);
unsigned towlower(unsigned), towupper(unsigned);
`, `
`},
	{"c99", `
void _Exit(int);
double nexttoward(double, long double);
float acosf(float), asinf(float), atan2f(float, float), atanf(float), ceilf(float), cosf(float);
float coshf(float), expf(float), fabsf(float), floorf(float), fmodf(float, float), frexpf(float, int *);
float ldexpf(float, int), log10f(float), logf(float), modff(float, float *), nexttowardf(float, long double);
float powf(float, float), sinf(float), sinhf(float), sqrtf(float), tanf(float), tanhf(float);
int feclearexcept(int), fegetenv(void *fenv), fegetexceptflag(void *fexcept, int), fegetround(void);
int feholdexcept(void *fenv), feraiseexcept(int), fesetenv(const void *fenv);
int fesetexceptflag(const void *fexcept, int);
int fesetround(int), fetestexcept(int), feupdateenv(const void *fenv), isblank(int), isinf(), isnan();
int iswblank(unsigned), snprintf(char *, unsigned long, const char *, ...);
int vfscanf(void *file, const char *, __builtin_va_list), vscanf(const char *, __builtin_va_list);
int vsnprintf(char *, unsigned long, const char *, __builtin_va_list);
int vsscanf(const char *, const char *, __builtin_va_list);
long imaxabs(long);
long double acosl(long double), asinl(long double), atan2l(long double, long double), atanl(long double);
long double ceill(long double), coshl(long double), cosl(long double), expl(long double), fabsl(long double);
long double floorl(long double), fmodl(long double, long double), frexpl(long double, int *);
long double ldexpl(long double, int), log10l(long double), logl(long double);
long double modfl(long double, long double *), nexttowardl(long double, long double);
long double powl(long double, long double), sinhl(long double), sinl(long double), sqrtl(long double);
long double tanhl(long double), tanl(long double);
long long llabs(long long);
`, `
T acosh(T), asinh(T), atanh(T), cabs(_Complex T), carg(_Complex T), cbrt(T), cimag(_Complex T);
T copysign(T, T), creal(_Complex T), erf(T), erfc(T), exp2(T), expm1(T), fdim(T, T), fma(T, T, T);
T fmax(T, T), fmin(T, T), hypot(T, T), lgamma(T), log1p(T), log2(T), logb(T), nan(const char *);
T nearbyint(T), nextafter(T, T), remainder(T, T), remquo(T, T, int *), rint(T), round(T), scalbln(T, long);
T scalbn(T, int), tgamma(T), trunc(T);
int ilogb(T);
long lrint(T), lround(T);
long long llrint(T), llround(T);
_Complex T cacos(_Complex T), cacosh(_Complex T), casin(_Complex T), casinh(_Complex T), catan(_Complex T);
_Complex T catanh(_Complex T), ccos(_Complex T), ccosh(_Complex T), cexp(_Complex T), clog(_Complex T);
_Complex T conj(_Complex T), cpow(_Complex T, _Complex T), cproj(_Complex T), csin(_Complex T);
_Complex T csinh(_Complex T), csqrt(_Complex T), ctan(_Complex T), ctanh(_Complex T);
`},
	{"c11", `
void *aligned_alloc(unsigned long, unsigned long);
`, `
`},
	{"c2x", `
char *strdup(const char *), *strndup(const char *, unsigned long);
`, `
T exp10(T), roundeven(T);
`},
	{"gnu", `
void __clear_cache(void *, void *), _exit(int), bcopy(const void *, void *, unsigned long);
void bzero(void *, unsigned long);
void *__memcpy_chk(void *, const void *, unsigned long, unsigned long);
void *__memmove_chk(void *, const void *, unsigned long, unsigned long);
void *__mempcpy_chk(void *, const void *, unsigned long, unsigned long);
void *__memset_chk(void *, int, unsigned long, unsigned long), *alloca(unsigned long);
void *mempcpy(void *, const void *, unsigned long);
char *__stpcpy_chk(char *, const char *, unsigned long);
char *__stpncpy_chk(char *, const char *, unsigned long, unsigned long);
char *__strcat_chk(char *, const char *, unsigned long), *__strcpy_chk(char *, const char *, unsigned long);
char *__strncat_chk(char *, const char *, unsigned long, unsigned long);
char *__strncpy_chk(char *, const char *, unsigned long, unsigned long);
char *dcgettext(const char *, const char *, int), *dgettext(const char *, const char *);
char *gettext(const char *), *index(const char *, int), *rindex(const char *, int);
char *stpcpy(char *, const char *), *stpncpy(char *, const char *, unsigned long);
double gamma_r(double, int *), lgamma_r(double, int *);
float gammaf_r(float, int *), lgammaf_r(float, int *);
int __fprintf_chk(void *file, int, const char *, ...), __printf_chk(int, const char *, ...);
int __snprintf_chk(char *, unsigned long, int, unsigned long, const char *, ...);
int __sprintf_chk(char *, int, unsigned long, const char *, ...);
int __vfprintf_chk(void *file, int, const char *, __builtin_va_list);
int __vprintf_chk(int, const char *, __builtin_va_list);
int __vsnprintf_chk(char *, unsigned long, int, unsigned long, const char *, __builtin_va_list);
int __vsprintf_chk(char *, int, unsigned long, const char *, __builtin_va_list);
int bcmp(const void *, const void *, unsigned long), execl(const char *, const char *, ...);
int execle(const char *, const char *, ...), execlp(const char *, const char *, ...);
int execv(const char *, char *const *), execve(const char *, char *const *, char *const *);
int execvp(const char *, char *const *), ffs(int), ffsimax(long), ffsl(long), ffsll(long long), fork(void);
int fprintf_unlocked(void *file, const char *, ...), fputc_unlocked(int, void *file);
int fputs_unlocked(const char *, void *file), isascii(int), isinff(float), isinfl(long double), isnanf(float);
int isnanl(long double), posix_memalign(void **, unsigned long, unsigned long);
int printf_unlocked(const char *, ...), putc_unlocked(int, void *file), putchar_unlocked(int);
int puts_unlocked(const char *), signbit(), signbitf(float), signbitl(long double);
int strcasecmp(const char *, const char *), strncasecmp(const char *, const char *, unsigned long);
int toascii(int);
long strfmon(char *, unsigned long, const char *, ...);
long double gammal_r(long double, int *), lgammal_r(long double, int *);
unsigned long fwrite_unlocked(const void *, unsigned long, unsigned long, void *file);
unsigned long strnlen(const char *, unsigned long);
`, `
void sincos(T, T *, T *);
T drem(T, T), gamma(T), j0(T), j1(T), jn(int, T), pow10(T), scalb(T, T), significand(T), y0(T), y1(T);
T yn(int, T);
int finite(T);
_Complex T clog10(_Complex T);
`},
}

var (
	mathVersions  = []struct{ typ, suffix string }{{"double", ""}, {"float", "f"}, {"long double", "l"}}
	declaredName  = regexp.MustCompile(`(\w+)\(`)
	typeParameter = regexp.MustCompile(`\bT\b`)
)

// libraryBuiltinSource is the C source of the declarations of libraryDecls
// for the standard std, of all of them if std is "".
func libraryBuiltinSource(std string) string {
	src := ""
	for _, d := range libraryDecls {
		if std != "" && d.std != std {
			continue
		}
		src += d.decls
		for _, v := range mathVersions {
			decls := declaredName.ReplaceAllString(d.math, "${1}"+v.suffix+"(")
			src += typeParameter.ReplaceAllString(decls, v.typ)
		}
	}
	return src
}

// libraryTable is libraryDecls parsed: the function declaration of each name,
// and the standard that has the function.
type libraryTable struct {
	once  sync.Once
	decls map[string]*Node
	std   map[string]string
}

// libraryTables are the tables for each representation of long double.
var libraryTables [3]libraryTable

func theLibraryTable() *libraryTable {
	table := &libraryTables[0]
	switch longDoubleCType().Kind {
	case TypeDouble:
		table = &libraryTables[1]
	case TypeQuad:
		table = &libraryTables[2]
	}
	table.once.Do(func() {
		table.decls, table.std = make(map[string]*Node), make(map[string]string)
		for _, d := range libraryDecls {
			decls, err := parseFuncDecls(libraryBuiltinSource(d.std))
			if err != nil {
				panic("builtins.go: the declarations of the library functions: " + err.Error())
			}
			for name, decl := range decls {
				table.decls[name], table.std[name] = decl, d.std
			}
		}
	})
	return table
}

// libraryBuiltins returns the function declaration of each library function
// of libraryDecls.
func libraryBuiltins() map[string]*Node { return theLibraryTable().decls }

// librarySymbol returns the library function that the built-in function
// name, a __builtin_ name, is: its symbol. __builtin_memcmp_eq is memcmp for a
// caller that only compares the result with 0. gcc makes calls of it from those
// of memcmp, has its prototype for a program that writes one, and never folds
// it in a constant expression.
func librarySymbol(name string) (symbol string, ok bool) {
	if name == builtinPrefix+"memcmp_eq" {
		return "memcmp", true
	}
	symbol, ok = strings.CutPrefix(name, builtinPrefix)
	return symbol, ok && libraryBuiltins()[symbol] != nil
}

// knownBuiltin reports whether name, a __builtin_ name, is a function in
// st.funcs: one that is predeclared there, which genBuiltin or irgen.go
// expands, or a library function, which it declares now. Such a function has
// gcc's prototype and a declaration of its own, whatever the program declares
// under the name of the library function; the code generator calls it by that
// name (nameLibraryBuiltins).
func (st *symTable) knownBuiltin(name string) bool {
	if st.funcs[name] != nil {
		return true
	}
	symbol, ok := librarySymbol(name)
	if !ok {
		return false
	}
	sig := libraryBuiltin(symbol)
	sig.Name = name
	st.funcs[name] = sig
	st.usesLibrary(name, symbol)
	return true
}

// usesLibrary records that the program uses the library function symbol by
// its __builtin_ name.
func (st *symTable) usesLibrary(name, symbol string) {
	if st.library == nil {
		st.library = make(map[string]string)
	}
	st.library[name] = symbol
}

// functionNamed returns the type of the function that the name n designates
// where it is not called, nil if it names no function. The __builtin_ name of
// a library function is that function there too, with gcc's type for it: its
// address is the address of the function, also when a call of it is expanded
// in line. The other built-in functions have no address, and gcc says so
// where one would become a pointer: everywhere but in the operand of sizeof,
// _Alignof and typeof, and where the value is not used (checkDiscarded).
func (st *symTable) functionNamed(n *Node, errs *[]string) *FuncType {
	if symbol, ok := librarySymbol(n.Name); ok {
		st.knownBuiltin(n.Name)
		st.usesLibrary(n.Name, symbol)
		return libraryBuiltin(symbol).typ
	}
	sig := st.funcs[n.Name]
	if sig == nil {
		return nil
	}
	if st.onlyCalled(n.Name) && st.unconverted != n {
		*errs = append(*errs, fmt.Sprintf("built-in function '%s' must be directly called", n.Name))
	}
	return sig.funcType()
}

// onlyCalled reports whether name is a built-in function that has no address.
func (st *symTable) onlyCalled(name string) bool {
	if _, ok := librarySymbol(name); ok {
		return false
	}
	sig := st.funcs[name]
	return sig != nil && sig.Predeclared && strings.HasPrefix(name, builtinPrefix)
}

// checkDiscarded checks the expression n.Children[i], whose value is not
// used: an expression statement, the operand of a cast to void, the left
// operand of a comma, and through those the right operand of a comma and the
// value of a statement expression. A function that is named there is not
// converted to a pointer, so gcc accepts there the name of a built-in
// function that has no address, also as the operand of "*":
// "(void)__builtin_trap;". There is nothing to evaluate for it.
func (st *symTable) checkDiscarded(n *Node, i int, errs *[]string) TypeKind {
	name := n.Children[i]
	for name.Kind == KindDeref {
		name = name.Children[0]
	}
	if name.Kind == KindVar && st.lookup(name.Name) == nil && st.onlyCalled(name.Name) {
		n.Children[i] = &Node{Kind: KindNum, Pos: n.Children[i].Pos}
	}
	st.discarded = n.Children[i]
	return checkExpr(n.Children[i], st, errs)
}

// nameLibraryBuiltins gives the library functions that the program prog uses
// under their __builtin_ names their symbols, as an asm label would: the name
// of the library function, or the asm label of the program's declaration of
// that function if it declares gcc's (declaresBuiltin). The first is a name
// of C, which a system may write otherwise in an object file (memcpy is
// _memcpy on macOS), and the second the symbol as it is: prog.CNames says
// which names have the first.
func (st *symTable) nameLibraryBuiltins(prog *Node) {
	for name, symbol := range st.library {
		ofC := true
		if decl := st.funcs[symbol]; decl != nil && decl.typ != nil && declaresBuiltin(symbol, decl.typ) {
			if label := prog.AsmLabels[symbol]; label != "" {
				symbol, ofC = label, false
			}
		}
		if prog.AsmLabels == nil {
			prog.AsmLabels = make(map[string]string)
		}
		if prog.CNames == nil {
			prog.CNames = make(map[string]bool)
		}
		prog.AsmLabels[name], prog.CNames[name] = symbol, ofC
	}
}

// declaresBuiltin reports whether a declaration of the type decl, of the name
// of the library function name that gcc has built in, declares that function
// to gcc, rather than another one in its place. The types are compatible, or
// they differ as gcc's match_builtin_function_types lets them: the result and
// each parameter have the representation of the built-in function's ("long"
// for "unsigned long", a pointer for a pointer), and a parameter that is a
// pointer points to the same type but for its qualifiers, or to any object
// type where the built-in function has a FILE * or the like (the parameters
// that libraryDecls names).
func declaresBuiltin(name string, decl *FuncType) bool {
	d := libraryBuiltins()[name]
	if d == nil {
		return false
	}
	builtin := d.Fn
	if compatibleFuncs(decl, builtin) {
		return true
	}
	if decl.NoProto || decl.Variadic != builtin.Variadic || len(decl.Params) != len(builtin.Params) ||
		!sameRepresentation(orVoid(decl.Ret), orVoid(builtin.Ret)) {
		return false
	}
	for i, want := range builtin.Params {
		have := decl.Params[i]
		switch {
		case compatible(inFuncType(have), inFuncType(want)):
		case !sameRepresentation(have, want):
			return false
		case isPtrType(want.Kind):
			to, wantTo := pointeeOf(have), pointeeOf(want)
			if to == nil || wantTo == nil || have.Kind == TypeFuncPtr {
				return false
			}
			if d.Children[i].Name == "" && !compatible(unqualified(to), unqualified(wantTo)) {
				return false
			}
		}
	}
	return true
}

// sameRepresentation reports whether a and b are both pointers, or both
// integers or both floating types of one size, or the same type otherwise.
func sameRepresentation(a, b *CType) bool {
	if a == nil || b == nil {
		return a == b
	}
	if isPtrType(a.Kind) != isPtrType(b.Kind) || isFPType(a.Kind) != isFPType(b.Kind) {
		return false
	}
	sa, oka := scalarSize(a.Kind)
	sb, okb := scalarSize(b.Kind)
	if oka && okb {
		return sa == sb
	}
	return a.Kind == b.Kind && a.Tag == b.Tag
}

// plainBuiltin reports whether gcc knows the library function name as a
// built-in function under its own name with the standard in use: all of
// libraryDecls, but with a strict standard (-std=c99) those of that standard
// only, and none with -fno-builtin or -ffreestanding, nor name with
// -fno-builtin-NAME. Under its __builtin_ name it knows each in any case.
func plainBuiltin(name string) bool {
	if noBuiltin || noBuiltinNames[name] {
		return false
	}
	std, ok := theLibraryTable().std[name]
	if !ok || !cStd.strict {
		return ok
	}
	first, err := parseCStandard(std)
	return err == nil && first.version <= cStd.version
}

// parseFuncDecls parses src, which declares functions and nothing else, and
// returns the declaration of each name.
func parseFuncDecls(src string) (map[string]*Node, error) {
	// The declarations are what they are in every mode of the compiler.
	defer func(std cStandard, strict bool) { cStd, pedanticErrors = std, strict }(cStd, pedanticErrors)
	cStd, pedanticErrors = gnu17, false
	// Nothing is declared before them: what newSymTable declares has its
	// types from these declarations (registerAbsBuiltins).
	sym := emptySymTable()
	sym.isLibrary = true
	lex := newLexerWith(src, "<built-in>", sym)
	yyParse(lex)
	if lex.errors > 0 || lex.result == nil {
		return nil, fmt.Errorf("they do not parse: %s", lex.firstError)
	}
	decls := make(map[string]*Node)
	for _, d := range lex.result.Children {
		if d.Kind != KindFunDecl {
			return nil, fmt.Errorf("not a function declaration: %s", d.Name)
		}
		for _, p := range d.Children {
			if p.Name != "..." {
				setDeclType(p, decay(typeOf(p)))
			}
		}
		decls[d.Name] = d
	}
	return decls, nil
}

// libraryBuiltin returns the signature that gcc gives the library function
// name, or nil if it is not one of gcc's built-in functions.
func libraryBuiltin(name string) *FuncSig {
	d := libraryBuiltins()[name]
	if d == nil {
		return nil
	}
	sig := &FuncSig{Name: name, ReturnType: d.Type, ReturnPointee: d.Pointee, ReturnStructTag: d.StructTag,
		IsExtern: true, Predeclared: true, NoProto: d.NoProto, typ: d.Fn}
	for _, p := range d.Children {
		if p.Name == "..." {
			sig.IsVariadic = true
			continue
		}
		sig.Params = append(sig.Params, p.Type)
		sig.ParamPointees = append(sig.ParamPointees, p.Pointee)
		sig.ParamStructTags = append(sig.ParamStructTags, p.StructTag)
	}
	return sig
}

// builtinSig is the FuncSig that proto spells for the builtins that are
// predeclared here: the result, then the parameters. v void, p void *, s
// char *, P and S the same to const, i int, l long, L long long, z size_t, f float, d
// double, e long double, F D E the complex types of these three, . the
// variable arguments.
func builtinSig(name, proto string) *FuncSig {
	// The type of a letter: its kind, with what it points to or its tag.
	kind := func(c byte) (TypeKind, *CType, string) {
		switch c {
		case 'p':
			return TypePtr, leafCType(TypeVoid), ""
		case 's':
			return TypePtr, leafCType(TypeChar), ""
		case 'P':
			return TypePtr, qualified(leafCType(TypeVoid), qualConst), ""
		case 'S':
			return TypePtr, qualified(leafCType(TypeChar), qualConst), ""
		case 'i':
			return TypeInt, nil, ""
		case 'l', 'L':
			return TypeLong, nil, ""
		case 'z':
			return TypeUnsignedLong, nil, ""
		case 'f':
			return TypeFloat, nil, ""
		case 'd':
			return TypeDouble, nil, ""
		case 'e':
			return longDoubleCType().Kind, nil, ""
		case 'F':
			return TypeStruct, nil, complexFloatTag
		case 'D':
			return TypeStruct, nil, complexDoubleTag
		case 'E':
			return TypeStruct, nil, complexCType(longDoubleCType()).Tag
		}
		return TypeVoid, nil, ""
	}
	sig := &FuncSig{Name: name, IsExtern: true}
	sig.ReturnType, sig.ReturnPointee, sig.ReturnStructTag = kind(proto[0])
	sig.ReturnAlt = proto[0] == 'L' || proto[0] == 'e' && longDoubleCType().Alt // long long, not long; long double, not double
	for i := 1; i < len(proto); i++ {
		if proto[i] == '.' {
			sig.IsVariadic = true
			break
		}
		t, pointee, tag := kind(proto[i])
		sig.Params = append(sig.Params, t)
		sig.ParamPointees = append(sig.ParamPointees, pointee)
		sig.ParamStructTags = append(sig.ParamStructTags, tag)
	}
	return sig
}

// registerBuiltins predeclares the builtins that genBuiltin expands, and the
// one irgen.go implements that semcheck.go does not predeclare.
func registerBuiltins(st *symTable) {
	for name, proto := range map[string]string{
		"trap": "v", "prefetch": "vP.", "return_address": "pi",
		"expect_with_probability": "llld",
		"assume_aligned":          "pPz.",
		"parity": "ii", "parityl": "il", "parityll": "il",
		"clrsb": "ii", "clrsbl": "il", "clrsbll": "il",
		"alloca": "pz",
		"setjmp": "ip", "longjmp": "vpi", // setjmpbuiltin.go
		// The stack pointer, and a return address as the function got it:
		// without pointer authentication it is the address to return to.
		"stack_save": "p", "stack_restore": "vp",
		"extract_return_addr": "pp", "frob_return_addr": "pp",
		// Checked and generated in clearpadding.go.
		"clear_padding": "vp",
		// gcc expands these inline; not every C library has all of them. The
		// absolute values are in absbuiltin.go.
		"fmax": "ddd", "fmaxf": "fff", "fmaxl": "eee",
		"carg": "dD", "cargf": "fF", "cargl": "eE", // atan2 of the parts: complexbuiltin.go
	} {
		st.funcs[builtinPrefix+name] = builtinSig(builtinPrefix+name, proto)
	}
	registerAbsBuiltins(st)
	registerRoundBuiltins(st)
	for name, o := range overflowBuiltins {
		sig := &FuncSig{Name: builtinPrefix + name, ReturnType: TypeBool, IsExtern: true}
		switch {
		case o.pred:
			sig.Params, sig.ParamPointees = []TypeKind{TypeLong, TypeLong, TypeLong}, []*CType{nil, nil, nil}
		case o.argType == TypeVoid:
			sig.Params, sig.ParamPointees = []TypeKind{TypeLong, TypeLong, TypePtr}, []*CType{nil, nil, leafCType(TypeVoid)}
		default:
			sig.Params = []TypeKind{o.argType, o.argType, TypePtr}
			sig.ParamPointees = []*CType{nil, nil, {Kind: o.argType, Alt: o.longLong}}
		}
		st.funcs[sig.Name] = sig
	}
}

// overflowOp describes an overflow builtin: the operator, the type that the
// operands are converted to (TypeVoid: none, the result is computed exactly
// from operands of any integer types) and whether it is a predicate, which
// takes a value for the type of the result instead of a pointer to store it.
// longLong tells the type of the ll forms from the one of the l forms.
type overflowOp struct {
	op       string
	argType  TypeKind
	longLong bool
	pred     bool
}

// overflowBuiltins are, by name after __builtin_: {add,sub,mul}_overflow,
// their predicates {add,sub,mul}_overflow_p, and the typed forms
// {s,u}{add,sub,mul}{,l,ll}_overflow.
var overflowBuiltins = func() map[string]overflowOp {
	m := map[string]overflowOp{}
	for name, op := range map[string]string{"add": "+", "sub": "-", "mul": "*"} {
		m[name+"_overflow"] = overflowOp{op: op}
		m[name+"_overflow_p"] = overflowOp{op: op, pred: true}
		for width, types := range map[string][2]TypeKind{
			"": {TypeInt, TypeUnsignedInt}, "l": {TypeLong, TypeUnsignedLong}, "ll": {TypeLong, TypeUnsignedLong},
		} {
			m["s"+name+width+"_overflow"] = overflowOp{op: op, argType: types[0], longLong: width == "ll"}
			m["u"+name+width+"_overflow"] = overflowOp{op: op, argType: types[1], longLong: width == "ll"}
		}
	}
	return m
}()

// intRange returns the least and the greatest value of an integer type of
// kind t, or of a bit-field of that type when bitWidth is not 0. The greatest
// value of a 64-bit unsigned type is returned as -1. ok is false for a 128-bit
// type.
func intRange(t TypeKind, bitWidth int) (lo, hi int64, ok bool) {
	bits, unsigned := intBits(t), isUnsignedType(t)
	if bitWidth > 0 {
		bits = bitWidth
	}
	switch {
	case bits > 64:
		return 0, 0, false
	case t == TypeBool:
		return 0, 1, true
	case unsigned && bits == 64:
		return 0, -1, true
	case unsigned:
		return 0, 1<<bits - 1, true
	}
	return -1 << (bits - 1), 1<<(bits-1) - 1, true
}

// genOverflowOp emits an overflow builtin (see overflowBuiltins): whether the
// exact result of "a op b" is outside the range of the result type. The typed
// forms first convert a and b to their type. The predicates take the type
// from their third argument, which may be a bit-field; the others store the
// result, converted, where the third argument points.
func (g *irGen) genOverflowOp(n *Node, o overflowOp) IRAddr {
	arg := func(i int) IRAddr {
		if o.argType != TypeVoid {
			return g.convert(g.genExprAs(n.Children[i], o.argType), o.argType, TypeInt128)
		}
		return g.genExprAs(n.Children[i], TypeInt128)
	}
	a := arg(0)
	b := arg(1)
	third := n.Children[2]
	var dst lval
	to, bitWidth := third.Type, third.BitWidth
	if o.pred {
		g.genExpr(third) // for its side effects
	} else {
		dst = lval{ct: decay(typeOf(third)).Pointee, base: g.genExpr(third)}
		to, bitWidth = dst.ct.Kind, 0
	}
	lo, hi, narrow := intRange(to, bitWidth)
	or := func(x, y IRAddr) IRAddr {
		t := g.newTemp()
		g.emit(Quad{Op: IRBitOr, Dst: t, Src1: x, Src2: y})
		return t
	}
	// outside reports whether v, a signed 128-bit value, is outside lo..hi.
	outside := func(v IRAddr) IRAddr {
		hiType := TypeLong
		if hi < 0 {
			hiType = TypeUnsignedLong // the upper half of the unsigned range
		}
		below := g.genArith("<", TypeInt128, v, g.widen128(constAddr(int(lo)), TypeLong))
		above := g.genArith(">", TypeInt128, v, g.widen128(constAddr(int(hi)), hiType))
		return or(below, above)
	}

	wide := func(i int) bool { return o.argType == TypeVoid && is128(n.Children[i].Type) }
	if narrow && !wide(0) && !wide(1) {
		// 128 bits hold the exact result, except for the largest unsigned
		// products: those wrap to values below every 64-bit one.
		exact := g.genArith(o.op, TypeInt128, a, b)
		if !o.pred {
			g.storeLVal(dst, g.convert(exact, TypeInt128, to))
		}
		return outside(exact)
	}

	// With a 128-bit type, the exact result is high·2^128 + low, where low is
	// the result modulo 2^128 and high a small number.
	const s, u = TypeInt128, TypeUint128
	zero := g.widen128(constAddr(0), TypeInt)
	flag := func(op string, x, y IRAddr) IRAddr { return g.genArith(op, TypeLong, x, y) }
	negative := func(i int, v IRAddr) IRAddr {
		if n.Children[i].Type == TypeUint128 {
			return constAddr(0)
		}
		return g.genArith("<", s, v, zero)
	}
	negA, negB := negative(0, a), negative(1, b)
	var low, high IRAddr
	lost := constAddr(0) // the product does not even fit 128 bits
	switch o.op {
	case "+":
		low = g.genArith("+", s, a, b)
		carry := g.genArith("<", u, low, a)
		high = flag("-", flag("-", carry, negA), negB)
	case "-":
		low = g.genArith("-", s, a, b)
		borrow := g.genArith("<", u, a, b)
		high = flag("-", flag("-", negB, negA), borrow)
	default:
		// Multiply the magnitudes: negated(v, 1) is -v, negated(v, 0) is v.
		negated := func(v, neg IRAddr) IRAddr {
			mask := g.genArith("-", s, zero, g.widen128(neg, TypeInt))
			return g.genArith("-", s, g.genArith("^", s, v, mask), mask)
		}
		ma, mb := negated(a, negA), negated(b, negB)
		product := g.genArith("*", u, ma, mb)
		// It wrapped if dividing it by ma, when that is not 0, does not
		// give mb.
		maZero := g.genArith("==", s, ma, zero)
		quotient := g.genArith("/", u, product, g.genArith("+", s, ma, g.widen128(maZero, TypeInt)))
		lost = flag("&", g.genArith("!=", s, quotient, mb), flag("^", maZero, constAddr(1)))
		negP := flag("&", flag("^", negA, negB), g.genArith("!=", s, product, zero))
		low = negated(product, negP)
		high = flag("-", constAddr(0), negP)
	}
	if !o.pred {
		g.storeLVal(dst, g.convert(low, s, to))
	}
	var bad IRAddr
	if to == TypeUint128 && bitWidth == 0 {
		bad = flag("!=", high, constAddr(0))
	} else {
		// The exact result must be low as a signed number.
		bad = flag("!=", flag("+", high, g.genArith("<", s, low, zero)), constAddr(0))
		if narrow {
			bad = or(bad, outside(low))
		}
	}
	return or(bad, lost)
}

// checkBuiltin resolves a call of a __builtin_ name. When it reports done, t
// is the call's type and nothing more is to be checked. Otherwise the call is
// checked as any other, under the library function's name if it has one.
func (st *symTable) checkBuiltin(n *Node, errs *[]string) (t TypeKind, done bool) {
	fail := func(format string, args ...any) (TypeKind, bool) {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		n.Type = TypeInt
		return TypeInt, true
	}
	if t, done := st.checkComplexBuiltin(n, errs); done {
		return t, true
	}
	if t, done := st.checkVectorBuiltin(n, errs); done {
		return t, true
	}
	switch n.Name {
	case builtinPrefix + "constant_p":
		if len(n.Children) != 1 {
			return fail("'%s' expects 1 arg", n.Name)
		}
		// The argument is not evaluated: only whether it is a constant counts.
		// Of the addresses, gcc counts that of a string literal, not a place
		// inside one or any other object.
		checkExpr(n.Children[0], st, errs)
		st.checkUnevaluated(n.Children[0], errs)
		v, ok := st.evalConst(n.Children[0])
		answer := 0
		if ok && (!v.isAddr() || v.lit != nil && v.lit.Kind == KindStrLit && v.ival == 0) {
			answer = 1
		}
		*n = Node{Kind: KindNum, Val: answer, Type: TypeInt, Pos: n.Pos}
		return TypeInt, true

	case builtinPrefix + "classify_type":
		if len(n.Children) != 1 {
			return fail("'%s' expects 1 arg", n.Name)
		}
		// GCC's type classes, as its C front end gives them. The argument is
		// not evaluated.
		checkExpr(n.Children[0], st, errs)
		st.checkUnevaluated(n.Children[0], errs)
		ct := typeOf(n.Children[0])
		class := 1 // every integer type, char, _Bool and enums included
		switch {
		case isFPType(ct.Kind):
			class = 8
		case isPtrType(ct.Kind) || ct.Kind == TypeIntArray || ct.Kind == TypeFuncPtr:
			class = 5
		case isComplexCT(ct):
			class = 9
		case ct.Kind == TypeStruct:
			class = 12
			if sd := st.structDefs[ct.Tag]; sd != nil && sd.IsUnion {
				class = 13
			}
		case ct.Kind == TypeVoid:
			class = 0
		}
		*n = Node{Kind: KindNum, Val: class, Type: TypeInt, Pos: n.Pos}
		return TypeInt, true

	case builtinPrefix + "complex":
		return st.checkBuiltinComplex(n, errs), true

	case builtinPrefix + "object_size", builtinPrefix + "dynamic_object_size":
		if len(n.Children) != 2 {
			return fail("'%s' expects 2 args", n.Name)
		}
		// The size is known for the address of a declared object, once the
		// translation unit is complete (see objsize.go); else it is
		// (size_t)-1 for the maximum (types 0 and 1) and 0 for the minimum
		// (2 and 3). The pointer is not evaluated.
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		switch t := decay(typeOf(n.Children[0])); {
		case isPtrType(t.Kind) || st.isNullPointerConst(n.Children[0]):
		case isIntegerType(t.Kind) && t.Kind != TypeBool:
			st.checkConversion(ptrCType(leafCType(TypeVoid)), n.Children[0], fmt.Sprintf("'%s' arg 1: passing", n.Name), errs)
		default:
			return fail("'%s': the first argument is not a pointer", n.Name)
		}
		v, ok := st.evalConst(n.Children[1])
		if ok && !v.isAddr() {
			v, ok = v.convert(n.Children[1].Type, TypeInt)
		}
		if !ok || v.isAddr() || v.ival < 0 || v.ival > 3 {
			return fail("'%s': the last argument is not an integer constant between 0 and 3", n.Name)
		}
		st.deferObjectSize(n, int(v.ival))
		return setType(n, leafCType(TypeUnsignedLong)), true // size_t

	case builtinPrefix + "choose_expr":
		if len(n.Children) != 3 {
			return fail("'%s' expects 3 args", n.Name)
		}
		checkExpr(n.Children[0], st, errs)
		v, ok := st.evalConst(n.Children[0])
		if !ok || v.weak {
			return fail("'%s': the first argument is not a constant", n.Name)
		}
		chosen, other := n.Children[2], n.Children[1]
		if v.isTrue() {
			chosen, other = other, chosen
		}
		checkExpr(other, st, errs) // not evaluated, but it must be valid
		*n = *chosen
		return checkExpr(n, st, errs), true
	}

	if b, ok := classifyBuiltins()[n.Name]; ok {
		for _, a := range n.Children {
			checkExpr(a, st, errs)
		}
		b.check(n, errs)
		n.Type = TypeInt
		return TypeInt, true
	}

	if n.Name == builtinPrefix+"assume_aligned" && len(n.Children) > 3 {
		return fail("'%s' expects 2 or 3 args, got %d", n.Name, len(n.Children))
	}

	// The level of a return address is any constant expression.
	if n.Name == builtinPrefix+"return_address" && len(n.Children) == 1 {
		checkExpr(n.Children[0], st, errs)
		v, ok := st.evalConst(n.Children[0])
		if !ok || v.isAddr() || v.ival < 0 {
			return fail("'%s': the level is not a constant", n.Name)
		}
		n.Children[0] = &Node{Kind: KindNum, Val: int(v.ival), Type: TypeInt, Pos: n.Pos}
	}

	if n.Name == builtinPrefix+"longjmp" && len(n.Children) == 2 {
		checkExpr(n.Children[1], st, errs)
		st.checkLongjmp(n, errs)
	}

	if n.Name == builtinPrefix+"clear_padding" {
		return st.checkClearPadding(n, errs)
	}

	if st.foldPowi(n, errs) {
		return n.Type, true
	}

	if !st.knownBuiltin(n.Name) {
		return fail("unsupported builtin '%s'", n.Name)
	}
	return TypeVoid, false
}

// genBuiltin generates a call that registerBuiltins predeclared. It reports
// false for every other call.
func (g *irGen) genBuiltin(n *Node) (IRAddr, bool) {
	name, ok := strings.CutPrefix(n.Name, builtinPrefix)
	if !ok {
		return IRAddr{}, false
	}
	binary := func(op IROpCode, a, b IRAddr) IRAddr {
		dst := g.newTemp()
		g.emit(Quad{Op: op, Dst: dst, Src1: a, Src2: b})
		return dst
	}
	if b, ok := classifyBuiltins()[n.Name]; ok {
		return g.genClassify(b, n), true
	}
	if o, ok := overflowBuiltins[name]; ok {
		return g.genOverflowOp(n, o), true
	}
	if dst, ok := g.genAbs(n, name); ok {
		return dst, true
	}
	if dst, ok := g.genVectorBuiltin(n, name); ok {
		return dst, true
	}
	if dst, ok := g.genRoundBuiltin(n, name); ok {
		return dst, true
	}
	switch name {
	case "complex":
		return g.genBuiltinComplex(n), true

	case "carg", "cargf", "cargl":
		return g.genCarg(n, name), true

	case "fmax", "fmaxf", "fmaxl":
		x, y := g.builtinArg(n, 0), g.builtinArg(n, 1)
		if n.Type == TypeQuad {
			return g.quadCall("fmaxl", TypeQuad, TypeQuad, x, y), true
		}
		return binary(IRFMaxNum, x, y), true

	case "trap":
		g.emit(Quad{Op: IRTrap})
		return IRAddr{}, true

	case "setjmp":
		return g.genBuiltinSetjmp(n), true

	case "longjmp":
		g.genBuiltinLongjmp(n)
		return IRAddr{}, true

	case "extract_return_addr", "frob_return_addr":
		return g.builtinArg(n, 0), true

	case "stack_save":
		dst := g.newTemp()
		g.emit(Quad{Op: IRStackSave, Dst: dst})
		return dst, true

	case "stack_restore":
		// What was allocated since the pointer was saved is released, so the
		// locals are addressed from the frame pointer, as with alloca.
		g.fn.HasVLA = true
		g.emit(Quad{Op: IRStackRestore, Src1: g.builtinArg(n, 0)})
		return IRAddr{}, true

	case "clear_padding":
		g.genClearPadding(n)
		return IRAddr{}, true

	case "assume_aligned":
		// The pointer, of which nothing is assumed; the alignment and the
		// offset are evaluated for their side effects.
		p := g.builtinArg(n, 0)
		for _, arg := range n.Children[1:] {
			g.genExpr(arg)
		}
		return p, true

	case "prefetch":
		// A hint: the arguments are evaluated for their side effects.
		for _, arg := range n.Children {
			g.genExpr(arg)
		}
		return IRAddr{}, true

	case "return_address":
		// Every frame starts with its caller's frame pointer and, above it,
		// the link register: follow the chain, then read the latter.
		load := func(base IRAddr, offset int) IRAddr {
			dst := g.newTemp()
			g.emit(Quad{Op: IRFieldLoad, Dst: dst, Src1: base, Src2: constAddr(offset), TypeHint: TypeLong})
			return dst
		}
		fp := g.newTemp()
		g.emit(Quad{Op: IRFrameAddr, Dst: fp})
		for range n.Children[0].Val { // checkBuiltin folded it
			fp = load(fp, 0)
		}
		dst := load(fp, 8)
		return dst, true

	case "parity", "parityl", "parityll":
		hint := TypeUnsignedLong
		if name == "parity" {
			hint = TypeUnsignedInt
		}
		count := g.newTemp()
		g.emit(Quad{Op: IRPopcount, Dst: count, Src1: g.builtinArg(n, 0), TypeHint: hint})
		return binary(IRBitAnd, count, constAddr(1)), true

	case "clrsb", "clrsbl", "clrsbll":
		// The redundant sign bits are the leading zeros, less one, of
		// x with its sign folded away.
		x, width, hint := g.builtinArg(n, 0), 64, TypeUnsignedLong
		if name == "clrsb" {
			width, hint = 32, TypeUnsignedInt
			ext := g.newTemp()
			g.emit(Quad{Op: IRSignExtend, Dst: ext, Src1: x, Src2: constAddr(32)})
			x = ext
		}
		folded := binary(IRBitXor, x, binary(IRShr, x, constAddr(width-1)))
		zeros := g.newTemp()
		g.emit(Quad{Op: IRCLZ, Dst: zeros, Src1: folded, TypeHint: hint})
		return binary(IRSub, zeros, constAddr(1)), true
	}
	return IRAddr{}, false
}

// operandType returns the type that a KindTypeName names.
func (st *symTable) operandType(n *Node, errs *[]string) *CType {
	expr := n.TypeofExpr
	if expr == nil && n.CT != nil {
		return n.CT
	}
	whole := n.Type == TypeTypeof
	resolveTypeof(n, st, errs)
	if whole && expr != nil && expr.Kind == KindStrLit {
		return strLitType(expr.Name, strElem(expr)) // an array, as for sizeof
	}
	if whole && expr != nil && isFuncName(expr, st) && expr.Pointee != nil {
		return expr.Pointee // typeof(f) is the function type, not a pointer to it
	}
	return typeOf(n)
}

// evalBuiltin evaluates a call of a builtin that is a constant expression
// when its arguments are.
func (st *symTable) evalBuiltin(n *Node) (constVal, bool) {
	name, ok := strings.CutPrefix(n.Name, builtinPrefix)
	if !ok || len(n.Children) == 0 {
		return constVal{}, false
	}
	switch name {
	case "expect", "expect_with_probability":
		// Whatever the hints are.
		if v, ok := st.evalConst(n.Children[0]); ok && !v.isAddr() {
			return v.convert(n.Children[0].Type, TypeLong)
		}
	}
	if v, ok := st.evalBitBuiltin(name, n); ok {
		return v, true
	}
	if v, ok := st.evalAbs(name, n); ok {
		return v, true
	}
	if v, ok := st.evalRoundBuiltin(name, n); ok {
		return v, true
	}
	if o, ok := overflowBuiltins[name]; ok && o.pred && len(n.Children) == 3 {
		// The exact result, against the range of the third argument's type.
		operand := func(e *Node) *big.Int {
			v, ok := st.evalConst(e)
			if !ok || v.isAddr() || v.isFP || !isIntegerType(e.Type) {
				return nil
			}
			if isUnsignedType(e.Type) && !is128(e.Type) {
				return new(big.Int).SetUint64(uint64(v.ival))
			}
			return intValue(v, e.Type)
		}
		a, b := operand(n.Children[0]), operand(n.Children[1])
		third := n.Children[2]
		lo, hi, ok := intRange(third.Type, third.BitWidth)
		if a == nil || b == nil || !isIntegerType(third.Type) {
			return constVal{}, false
		}
		exact := new(big.Int)
		switch o.op {
		case "+":
			exact.Add(a, b)
		case "-":
			exact.Sub(a, b)
		default:
			exact.Mul(a, b)
		}
		least, greatest := big.NewInt(lo), big.NewInt(hi)
		switch {
		case !ok && third.Type == TypeUint128:
			greatest.Lsh(big.NewInt(1), 128).Sub(greatest, big.NewInt(1))
		case !ok:
			greatest.Lsh(big.NewInt(1), 127).Sub(greatest, big.NewInt(1))
			least.Lsh(big.NewInt(-1), 127)
		case hi < 0:
			greatest.SetUint64(uint64(hi))
		}
		return boolConst(exact.Cmp(least) < 0 || exact.Cmp(greatest) > 0)
	}
	return constVal{}, false
}

// evalBitBuiltin evaluates a call of clz, ctz, popcount, parity, ffs or clrsb,
// of their l and ll forms, or of bswap16, bswap32 or bswap64 with a constant
// argument. clz and ctz of 0 have no value in C; they give the width of the
// type, which is what the AArch64 instructions give at run time and what gcc
// folds them to for this target.
func (st *symTable) evalBitBuiltin(name string, n *Node) (constVal, bool) {
	width, base := 32, name
	if b, ok := strings.CutPrefix(name, "bswap"); ok {
		base = "bswap"
		switch b {
		case "16":
			width = 16
		case "32":
		case "64":
			width = 64
		default:
			return constVal{}, false
		}
	} else if b, ok := strings.CutSuffix(name, "ll"); ok {
		width, base = 64, b
	} else if b, ok := strings.CutSuffix(name, "l"); ok {
		width, base = 64, b
	}
	switch base {
	case "bswap", "clz", "ctz", "popcount", "parity", "ffs", "clrsb":
	default:
		return constVal{}, false
	}
	if len(n.Children) != 1 {
		return constVal{}, false
	}
	v, ok := st.evalConst(n.Children[0])
	if ok && !v.isAddr() {
		v, ok = v.convert(n.Children[0].Type, TypeLong)
	}
	if !ok || v.isAddr() {
		return constVal{}, false
	}
	x := uint64(v.ival) << (64 - width) >> (64 - width) // the argument as the unsigned parameter
	var result int
	switch base {
	case "bswap":
		return intConst(int64(bits.ReverseBytes64(x) >> (64 - width)))
	case "clz":
		result = bits.LeadingZeros64(x) - (64 - width)
	case "ctz":
		result = min(bits.TrailingZeros64(x), width)
	case "popcount":
		result = bits.OnesCount64(x)
	case "parity":
		result = bits.OnesCount64(x) & 1
	case "ffs":
		if x != 0 {
			result = bits.TrailingZeros64(x) + 1
		}
		return intConst(int64(result))
	case "clrsb":
		signed := int64(x<<(64-width)) >> (64 - width)
		if signed < 0 {
			signed = ^signed
		}
		return intConst(int64(bits.LeadingZeros64(uint64(signed)) - (64 - width) - 1))
	}
	return intConst(int64(result))
}
