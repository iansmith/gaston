package main

import "testing"

// TestVLAEmptyInitializer: gcc 13 takes "{}", from C23, for a variable length
// array and clears it. Where the type came from typeof gaston took any
// initializer and ignored it.
func TestVLAEmptyInitializer(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ifPedantic, "int xa[i] = {};", false},
		{ifPedantic, "int xa[2][i] = {}, xb[i][2] = {};", false},
		{ifPedantic, "typedef int xt[i]; const xt xa = {};", false},
		{ifPedantic, "int xb[i]; __typeof__(xb) xa = {};", false},
		{ifPedantic, "for (int xa[i] = {};;) (void)xa;", false},
		{always, "int xa[i] = {0};", false},
		{always, "int xa[2][i] = {{}, {}};", false},
		{always, "char xa[i] = \"ab\";", false},
		{always, "int xb[i]; __typeof__(xb) xa = {0};", false},
		{always, "int xb[i]; __typeof__(xb) xa = xb;", false},
		{always, "static int xa[i] = {};", false},
		{always, "(void)(int[i]){};", false},
	})
	checkGccProgram(t, "testdata/vla_empty_init.want", "testdata/vla_empty_init.c")
}

// TestSizesInParameterLists: the bound of an array type in a parameter list
// may have the size of a variable length array in it, as in
// "int (*a)[sizeof(char[n])]". gaston refused that at file scope.
func TestSizesInParameterLists(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int xf(int n, int a[sizeof(int[n])]);", true},
		{ok, "int xf(int n, int (*a)[sizeof(int (*)[n])]);", true},
		{ok, "int xf(int n, int (*a)[(*(int (*)[n])0)[0]]);", true},
		{ok, "int xg; int xf(int (*a)[sizeof(char[xg])]) { return sizeof *a; }", true},
		{ok, "int (*xf)(int n, int a[sizeof(int[n])]);", true},
		{ok, "typedef int xf(int n, int a[sizeof(int[n])]);", true},
		{always, "int xf(int n, int a[sizeof(int[unknown])]);", true},
		{always, "int xf(int a[sizeof(int[later])], int later);", true},
		{always, "int xf(int n, int a[sizeof(int[n * 1.5])]) { return 0; }", true},
		{always, "int xf(int n, int a[sizeof(int[-1])]);", true},
		{always, "int xg; int xa[sizeof(int[xg])];", true},
		{always, "int xg; enum { XE = sizeof(int[xg]) };", true},
	})
	checkGccProgram(t, "testdata/vla_param_sizes.want", "testdata/vla_param_sizes.c")
}

// TestFunctionVariablyModified: a function has linkage, and so no variably
// modified type (C11 6.7.6.2p2), not even where it is declared in a block.
// gaston took such declarations.
func TestFunctionVariablyModified(t *testing.T) {
	checkSeverities(t, []sevTest{
		{always, "int (*xf(void))[i];", false},
		{always, "extern int (*xf(void))[i];", false},
		{always, "typedef int xt[i]; xt *xf(void);", false},
		{always, "typedef int xt[i]; typedef xt *xg(void); xg xf;", false},
		{ok, "int (*(*xf)(void))[i]; (void)xf;", false},
		{ok, "typedef int xt[i]; typedef xt *xf(void); xf *xg; (void)xg;", false},
		{ok, "int xa[i]; __typeof__(&xa) xf(void);", false},
		{ok, "int xf(int (*a)[i]);", false},
	})
}

// TestTypeofVariableArray: typeof takes a type name with a variable length
// array in it, whose size is computed once, where the declaration is. gaston
// refused it.
func TestTypeofVariableArray(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "__typeof__(int[i]) xa, xb, *xp = &xa; (void)xb; (void)xp;", false},
		{ok, "typedef __typeof__(int (*)[i]) xt; xt xa; (void)xa;", false},
		{ok, "static __typeof__(int (*)[i]) xa; (void)xa;", false},
		{ok, "i = __builtin_types_compatible_p(__typeof__(int[i]), int[3]);", false},
		{ok, "i = sizeof(__typeof__(__typeof__(int[i]) *));", false},
		{ok, "int xf(int n, __typeof__(int[n]) *a);", true},
		{ok, "int xf(int n, __typeof__(int[n]) *a) { return sizeof *a; }", true},
		{ifPedantic, "__typeof__(int[i]) xa = {};", false},
		{always, "__typeof__(int[i]) xa = {0};", false},
		{always, "static __typeof__(int[i]) xa;", false},
		{always, "extern __typeof__(int (*)[i]) xa;", false},
		{always, "(void)(__typeof__(int[i])){};", false},
		{always, "__typeof__(int (*)[i]) xf(void);", false},
		{always, "__typeof__(int[unknown]) xa;", false},
		{always, "__typeof__(int[1.5]) xa;", false},
		{always, "goto xl; __typeof__(int[i]) xa; (void)xa; xl:;", false},
		{always, "int xg; __typeof__(int[xg]) xa;", true},
		{always, "int xg; __typeof__(int (*)[xg]) xa;", true},
		{always, "int xg; struct xs { __typeof__(int (*)[xg]) xa; };", true},
	})
	checkGccProgram(t, "testdata/vla_typeof.want", "testdata/vla_typeof.c")
}

// TestSizeofPointerToVariableArray: sizeof(int (*)[n]) does not depend on n:
// it is a constant expression, and as in gcc the bound is only checked, not
// evaluated (C11 6.5.3.4p2, 6.7.6.2p5). gaston evaluated it.
func TestSizeofPointerToVariableArray(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "enum { XE = sizeof(int (*)[i]) }; int xa[XE]; (void)xa;", false},
		{ok, "static int xa = sizeof(int (*[2])[i]); (void)xa;", false},
		{ok, "_Static_assert(sizeof(__typeof__(int (*)[i])) == 8, \"\");", false},
		{ok, "switch (i) { case sizeof(int (*(*)[i])[i]): ; }", false},
		{always, "enum { XE = sizeof(int[i]) };", false},
		{always, "enum { XE = sizeof(int (*[i])[2]) };", false},
		{always, "i = sizeof(int (*)[unknown]);", false},
		{always, "i = sizeof(int (*)[i * 1.5]);", false},
		{always, "i = sizeof(int (*)[-1]);", false},
	})
	checkGccProgram(t, "testdata/vla_sizeof.want", "testdata/vla_sizeof.c")
}

// TestVariablyModifiedMember: a member may point to a variable length array,
// also where typeof says so, which gaston refused; -pedantic reports it (C11
// 6.7.2.1p9). A struct with such a member is variably modified itself.
func TestVariablyModifiedMember(t *testing.T) {
	const member = "struct xs { int (*p)[i]; };"
	checkSeverities(t, []sevTest{
		{ifPedantic, "struct { int (*p)[i]; } xa; (void)xa;", false},
		{ifPedantic, "int (*xp)[i]; struct { __typeof__(xp) p; } xa; (void)xa;", false},
		{ifPedantic, "int xa[i]; union { __typeof__(xa) *p; int k; } xb; (void)xb;", false},
		{ifPedantic, "struct { int (*(*p)(void))[i]; } xa; (void)xa;", false},
		{ok, "int xa[i]; struct { __typeof__(&xa) p; } xb; (void)xb;", false},
		{ok, "int xa[i]; struct { __typeof__(xa[0]) p; } xb; (void)xb;", false},
		{ok, "struct { int (*p)(int (*)[i]); } xa; (void)xa;", false},
		{always, member + " struct xs xf(void);", false},
		{always, member + " extern struct xs *xa;", false},
		{always, member + " goto xl; struct xs xa; (void)xa; xl:;", false},
		{always, member + " goto xl; struct xs *xa; (void)xa; xl:;", false},
		{always, "goto xl; int (*(*xa)(void))[i]; (void)xa; xl:;", false},
	})
	checkGccProgram(t, "testdata/vla_member.want", "testdata/vla_member.c")
}

// TestTypeofExpressionEvaluated: the operand of typeof is evaluated if its
// type is variably modified. gaston never evaluated it.
func TestTypeofExpressionEvaluated(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int (*xp)[i]; static int xa = sizeof(__typeof__(xp + i++)); (void)xa;", false},
		{ifPedantic, "int (*xp)[i]; __typeof__(xp[({ static int k; k++; })]) xa; (void)xa;", false},
		{always, "int (*xp)[i]; __typeof__(xp[unknown + i++]) xa; (void)xa;", false},
		{always, "int (*xp)[i]; enum { XE = sizeof(__typeof__(xp[i++])) };", false},
		{always, "int (*xp)[i]; goto xl; __typeof__(xp[i++]) xa; (void)xa; xl:;", false},
	})
	checkGccProgram(t, "testdata/vla_typeof_expr.want", "testdata/vla_typeof_expr.c")
}

// TestArrayOfTypeofVariableArray: "__typeof__(a) b[2];" for a variable length
// array a is one too. gaston gave it no size and refused it.
func TestArrayOfTypeofVariableArray(t *testing.T) {
	checkSeverities(t, []sevTest{
		{ok, "int xa[i]; __typeof__(xa) xb[2], xc[i]; (void)xb; (void)xc;", false},
		{ok, "int (*xp)[i]; i = sizeof(__typeof__(xp[i++])[2]);", false},
		{always, "int xa[i]; __typeof__(xa) xb[2] = {0};", false},
		{always, "int xa[i]; __typeof__(xa) xb[];", false},
		{always, "int xa[i]; static __typeof__(xa) xb[2];", false},
	})
	checkGccProgram(t, "testdata/vla_typeof_array.want", "testdata/vla_typeof_array.c")
}

// TestVAArgPointerToVariableArray: va_arg takes a type name that points to a
// variable length array, as sizeof and casts do.
func TestVAArgPointerToVariableArray(t *testing.T) {
	const ap = "__builtin_va_list xp; "
	checkSeverities(t, []sevTest{
		{ok, ap + "i = (*__builtin_va_arg(xp, int (*)[i]))[0];", false},
		{ok, ap + "i = sizeof *__builtin_va_arg(xp, __typeof__(int (*)[i]));", false},
		{always, ap + "__builtin_va_arg(xp, int (*)[unknown]);", false},
		{always, ap + "__builtin_va_arg(xp, int (*)[i]) = 0;", false},
	})
	// gcc -fsyntax-only takes such an array itself; compiling it, gcc 13 has
	// an internal error.
	if got := compileError(t, "int f(int n, __builtin_va_list ap) { return __builtin_va_arg(ap, int[n])[0]; }"); got == "" {
		t.Error("va_arg of a variable length array accepted")
	}
	checkGccProgram(t, "testdata/vla_va_arg.want", "testdata/vla_va_arg.c")
}
