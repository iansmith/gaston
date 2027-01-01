package main

import "fmt"

// complexrt.go: the product and the quotient of two complex numbers.
//
// gcc computes them with libgcc's __mulsc3, __muldc3, __divsc3 and __divdc3,
// which recover the infinities and zeros of C11 Annex G from a result that
// came out as NaN + iNaN. A program linked by gaston has no libgcc, and the
// two C libraries do not have these routines, so an object that needs one gets
// its own copy, a static function compiled from the source below.
//
// The source says what the routines of libgcc 13 for aarch64 do, instruction
// for instruction: libgcc is compiled with -ffp-contract=fast, so where its C
// source has a*b + c*d the routine computes fma(a, b, c*d), and the results
// differ in the last bit, or between a NaN and an infinity, from the unfused
// expression. __builtin_fma marks exactly those places. The comparisons are
// libgcc's, too: its isnan, isinf and isfinite raise no exception for a quiet
// NaN, its < and >= do.
//
// long double has the precision of double, so its routines are the double
// ones. With -musl it has not, and the program calls libgcc's __multc3 and
// __divtc3, which the linker supplies (quadrt.go).

const complexHelperSource = `
double atan2(double, double);
float atan2f(float, float);
long double atan2l(long double, long double);

/* __builtin_carg, as gcc expands it. */
static double __gaston_carg(double _Complex z) { return atan2(__imag__ z, __real__ z); }
static float __gaston_cargf(float _Complex z) { return atan2f(__imag__ z, __real__ z); }
static long double __gaston_cargl(long double _Complex z) { return atan2l(__imag__ z, __real__ z); }

static double _Complex __gaston_muldc3(double a, double b, double c, double d)
{
	double ac = a * c, bd = b * d, ad = a * d, bc = c * b;
	double x = ac - bd, y = ad + bc;
	if (__builtin_isnan(x) && __builtin_isnan(y)) {
		/* Recover infinities that computed as NaN + iNaN. */
		int recalc = 0;
		if (__builtin_isinf(a) || __builtin_isinf(b)) {
			/* z is infinite. "Box" the infinity and change NaNs in the other factor to 0. */
			a = __builtin_copysign(__builtin_isinf(a) ? 1.0 : 0.0, a);
			b = __builtin_copysign(__builtin_isinf(b) ? 1.0 : 0.0, b);
			if (__builtin_isnan(c)) c = __builtin_copysign(0.0, c);
			if (__builtin_isnan(d)) d = __builtin_copysign(0.0, d);
			recalc = 1;
		}
		if (__builtin_isinf(c) || __builtin_isinf(d)) {
			/* w is infinite. */
			c = __builtin_copysign(__builtin_isinf(c) ? 1.0 : 0.0, c);
			d = __builtin_copysign(__builtin_isinf(d) ? 1.0 : 0.0, d);
			if (__builtin_isnan(a)) a = __builtin_copysign(0.0, a);
			if (__builtin_isnan(b)) b = __builtin_copysign(0.0, b);
			recalc = 1;
		}
		if (!recalc && (__builtin_isinf(ac) || __builtin_isinf(bd) || __builtin_isinf(ad) || __builtin_isinf(bc))) {
			/* Recover infinities from overflow by changing NaNs to 0. */
			if (__builtin_isnan(a)) a = __builtin_copysign(0.0, a);
			if (__builtin_isnan(b)) b = __builtin_copysign(0.0, b);
			if (__builtin_isnan(c)) c = __builtin_copysign(0.0, c);
			if (__builtin_isnan(d)) d = __builtin_copysign(0.0, d);
			recalc = 1;
		}
		if (recalc) {
			double bd2 = b * d, bc2 = b * c;
			x = __builtin_inf() * __builtin_fma(a, c, -bd2);
			y = __builtin_inf() * __builtin_fma(a, d, bc2);
		}
	}
	return __builtin_complex(x, y);
}

static float _Complex __gaston_mulsc3(float a, float b, float c, float d)
{
	float ac = a * c, bd = b * d, ad = a * d, bc = c * b;
	float x = ac - bd, y = ad + bc;
	if (__builtin_isnan(x) && __builtin_isnan(y)) {
		int recalc = 0;
		if (__builtin_isinf(a) || __builtin_isinf(b)) {
			a = __builtin_copysign(__builtin_isinf(a) ? 1.0 : 0.0, a);
			b = __builtin_copysign(__builtin_isinf(b) ? 1.0 : 0.0, b);
			if (__builtin_isnan(c)) c = __builtin_copysign(0.0, c);
			if (__builtin_isnan(d)) d = __builtin_copysign(0.0, d);
			recalc = 1;
		}
		if (__builtin_isinf(c) || __builtin_isinf(d)) {
			c = __builtin_copysign(__builtin_isinf(c) ? 1.0 : 0.0, c);
			d = __builtin_copysign(__builtin_isinf(d) ? 1.0 : 0.0, d);
			if (__builtin_isnan(a)) a = __builtin_copysign(0.0, a);
			if (__builtin_isnan(b)) b = __builtin_copysign(0.0, b);
			recalc = 1;
		}
		if (!recalc && (__builtin_isinf(ac) || __builtin_isinf(bd) || __builtin_isinf(ad) || __builtin_isinf(bc))) {
			if (__builtin_isnan(a)) a = __builtin_copysign(0.0, a);
			if (__builtin_isnan(b)) b = __builtin_copysign(0.0, b);
			if (__builtin_isnan(c)) c = __builtin_copysign(0.0, c);
			if (__builtin_isnan(d)) d = __builtin_copysign(0.0, d);
			recalc = 1;
		}
		if (recalc) {
			float bd2 = b * d, bc2 = b * c;
			x = __builtin_inff() * __builtin_fmaf(a, c, -bd2);
			y = __builtin_inff() * __builtin_fmaf(a, d, bc2);
		}
	}
	return __builtin_complex(x, y);
}

/* Baudin and Smith's algorithm, as in libgcc2.c. RBIG is DBL_MAX/2, RMIN is
   DBL_MIN, RMIN2 is DBL_EPSILON, RMINSCAL is 1/DBL_EPSILON and RMAX2 is
   RBIG*RMIN2. */
static double _Complex __gaston_divdc3(double a, double b, double c, double d)
{
	double denom, ratio, x, y;
	/* Scale by max(c,d) to reduce chances of denominator overflowing. */
	if (__builtin_fabs(c) < __builtin_fabs(d)) {
		/* Prevent underflow when denominator is near max representable. */
		if (__builtin_fabs(d) >= 0x1.fffffffffffffp+1022) {
			a = a * 0.5; b = b * 0.5; c = c * 0.5; d = d * 0.5;
		}
		/* Avoid overflow/underflow issues when c and d are both very small. */
		if (__builtin_fabs(d) < 0x1p-52) {
			a = a * 0x1p+52; b = b * 0x1p+52; c = c * 0x1p+52; d = d * 0x1p+52;
		} else if ((__builtin_fabs(a) < 0x1p-1022 && __builtin_fabs(b) < 0x1.fffffffffffffp+970 && __builtin_fabs(d) < 0x1.fffffffffffffp+970)
			|| (__builtin_fabs(b) < 0x1p-1022 && __builtin_fabs(a) < 0x1.fffffffffffffp+970 && __builtin_fabs(d) < 0x1.fffffffffffffp+970)) {
			a = a * 0x1p+52; b = b * 0x1p+52; c = c * 0x1p+52; d = d * 0x1p+52;
		}
		ratio = c / d;
		denom = __builtin_fma(c, ratio, d);
		/* Choose alternate order of computation if ratio is subnormal. */
		if (__builtin_fabs(ratio) > 0x1p-1022) {
			x = __builtin_fma(a, ratio, b) / denom;
			y = __builtin_fma(b, ratio, -a) / denom;
		} else {
			double ad = a / d, bd = b / d;
			x = __builtin_fma(ad, c, b) / denom;
			y = __builtin_fma(bd, c, -a) / denom;
		}
	} else {
		if (__builtin_fabs(c) >= 0x1.fffffffffffffp+1022) {
			a = a * 0.5; b = b * 0.5; c = c * 0.5; d = d * 0.5;
		}
		if (__builtin_fabs(c) < 0x1p-52) {
			a = a * 0x1p+52; b = b * 0x1p+52; c = c * 0x1p+52; d = d * 0x1p+52;
		} else if ((__builtin_fabs(a) < 0x1p-1022 && __builtin_fabs(b) < 0x1.fffffffffffffp+970 && __builtin_fabs(c) < 0x1.fffffffffffffp+970)
			|| (__builtin_fabs(b) < 0x1p-1022 && __builtin_fabs(a) < 0x1.fffffffffffffp+970 && __builtin_fabs(c) < 0x1.fffffffffffffp+970)) {
			a = a * 0x1p+52; b = b * 0x1p+52; c = c * 0x1p+52; d = d * 0x1p+52;
		}
		ratio = d / c;
		denom = __builtin_fma(d, ratio, c);
		if (__builtin_fabs(ratio) > 0x1p-1022) {
			x = __builtin_fma(b, ratio, a) / denom;
			y = __builtin_fma(-a, ratio, b) / denom;
		} else {
			double bc = b / c, ac = a / c;
			x = __builtin_fma(bc, d, a) / denom;
			y = __builtin_fma(-ac, d, b) / denom;
		}
	}
	/* Recover infinities and zeros that computed as NaN+iNaN; the only cases
	   are nonzero/zero, infinite/finite, and finite/infinite. */
	if (__builtin_isnan(x) && __builtin_isnan(y)) {
		if (c == 0.0 && d == 0.0 && (!__builtin_isnan(a) || !__builtin_isnan(b))) {
			x = __builtin_copysign(__builtin_inf(), c) * a;
			y = __builtin_copysign(__builtin_inf(), c) * b;
		} else if ((__builtin_isinf(a) || __builtin_isinf(b)) && __builtin_isfinite(c) && __builtin_isfinite(d)) {
			double da, db;
			a = __builtin_copysign(__builtin_isinf(a) ? 1.0 : 0.0, a);
			b = __builtin_copysign(__builtin_isinf(b) ? 1.0 : 0.0, b);
			da = d * a; db = d * b;
			x = __builtin_inf() * __builtin_fma(c, a, db);
			y = __builtin_inf() * __builtin_fma(c, b, -da);
		} else if ((__builtin_isinf(c) || __builtin_isinf(d)) && __builtin_isfinite(a) && __builtin_isfinite(b)) {
			double bd, ad;
			c = __builtin_copysign(__builtin_isinf(c) ? 1.0 : 0.0, c);
			d = __builtin_copysign(__builtin_isinf(d) ? 1.0 : 0.0, d);
			bd = b * d; ad = a * d;
			x = 0.0 * __builtin_fma(a, c, bd);
			y = 0.0 * __builtin_fma(b, c, -ad);
		}
	}
	return __builtin_complex(x, y);
}

/* float is handled with double precision, and only the result is converted. */
static float _Complex __gaston_divsc3(float a, float b, float c, float d)
{
	double aa = a, bb = b, cc = c, dd = d;
	double bbdd = bb * dd, dddd = dd * dd, aadd = aa * dd;
	double denom = __builtin_fma(cc, cc, dddd);
	float x = __builtin_fma(aa, cc, bbdd) / denom;
	float y = __builtin_fma(bb, cc, -aadd) / denom;
	if (__builtin_isnan(x) && __builtin_isnan(y)) {
		if (c == 0.0f && d == 0.0f && (!__builtin_isnan(a) || !__builtin_isnan(b))) {
			float inf = __builtin_copysign(__builtin_inf(), c);
			x = inf * a;
			y = inf * b;
		} else if ((__builtin_isinf(a) || __builtin_isinf(b)) && __builtin_isfinite(c) && __builtin_isfinite(d)) {
			float da, db;
			a = __builtin_copysign(__builtin_isinf(a) ? 1.0 : 0.0, a);
			b = __builtin_copysign(__builtin_isinf(b) ? 1.0 : 0.0, b);
			da = d * a; db = d * b;
			x = __builtin_inff() * __builtin_fmaf(c, a, db);
			y = __builtin_inff() * __builtin_fmaf(c, b, -da);
		} else if ((__builtin_isinf(c) || __builtin_isinf(d)) && __builtin_isfinite(a) && __builtin_isfinite(b)) {
			float bd, ad;
			c = __builtin_copysign(__builtin_isinf(c) ? 1.0 : 0.0, c);
			d = __builtin_copysign(__builtin_isinf(d) ? 1.0 : 0.0, d);
			bd = b * d; ad = a * d;
			x = 0.0f * __builtin_fmaf(a, c, bd);
			y = 0.0f * __builtin_fmaf(b, c, -ad);
		}
	}
	return __builtin_complex(x, y);
}
`

// complexLibCall generates the product or quotient of two complex operands
// with parts of the type of the complex type tag.
func (g *irGen) complexLibCall(op, tag string, a, b complexOperand) IRAddr {
	if complexPart(tag).Kind == TypeQuad {
		name := "__multc3"
		if op == "/" {
			name = "__divtc3"
		}
		for _, v := range []IRAddr{a.re, a.im, b.re, b.im} {
			g.emit(Quad{Op: IRFParam, Src1: v, TypeHint: TypeQuad})
		}
		slot := g.allocStructSlot(tag)
		g.emit(Quad{Op: IRCall, Extra: name, Src1: constAddr(4), Src2: slot, TypeHint: TypeStruct, StructTag: tag})
		return slot
	}
	name, kind, result := "__gaston_mul", TypeDouble, complexDoubleTag
	if op == "/" {
		name = "__gaston_div"
	}
	if tag == complexFloatTag {
		name, kind, result = name+"sc3", TypeFloat, tag
	} else {
		name += "dc3"
	}
	if g.complexHelpers == nil {
		g.complexHelpers = make(map[string]bool)
	}
	g.complexHelpers[name] = true
	for _, v := range []IRAddr{a.re, a.im, b.re, b.im} {
		g.emit(Quad{Op: IRFParam, Src1: v, TypeHint: kind})
	}
	slot := g.allocStructSlot(result)
	g.emit(Quad{Op: IRCall, Extra: name, Src1: constAddr(4), Src2: slot, TypeHint: TypeStruct, StructTag: result})
	if result == tag {
		return slot
	}
	re, im := g.complexParts(slot, result)
	return g.newComplex(tag, re, im)
}

// callHelper generates the call n of the builtin name as a call of the routine
// of that name, "__gaston_" before it.
func (g *irGen) callHelper(n *Node, name string) IRAddr {
	call := *n
	call.Name = "__gaston_" + name
	g.needHelper(call.Name)
	return g.genCall(&call)
}

// needHelper has the routine name compiled into the object.
func (g *irGen) needHelper(name string) {
	if g.complexHelpers == nil {
		g.complexHelpers = make(map[string]bool)
	}
	g.complexHelpers[name] = true
}

// parseOwnSource parses and checks C source that the compiler wrote itself,
// under the name file. An error in it is one of the compiler; what says
// which source it is.
func parseOwnSource(src, file, what string) *Node {
	lex := newLexer(src, file)
	yyParse(lex)
	if lex.errors > 0 || lex.result == nil {
		panic("irgen: " + what + " do not parse")
	}
	if err := semCheck(lex.result, false); err != nil {
		panic(fmt.Sprintf("irgen: %s: %v", what, err))
	}
	return lex.result
}

// genOwnFunc generates a function of such source. It has no debug information:
// there is no file to show, and a debugger steps over it.
func (g *irGen) genOwnFunc(n *Node) {
	g.funcNames[n.Name] = true
	g.ownSource = true
	g.genFunc(n)
	g.ownSource = false
}

// genComplexHelpers compiles the routines that the program calls, those of
// roundbuiltin.go too.
func (g *irGen) genComplexHelpers() {
	if len(g.complexHelpers) == 0 {
		return
	}
	src := complexHelperSource + roundHelperSource + complexIntDivSource(g.complexHelpers)
	for _, decl := range parseOwnSource(src, "<complex arithmetic>", "the complex arithmetic routines").Children {
		if decl.Kind == KindFunDecl && g.complexHelpers[decl.Name] {
			g.genOwnFunc(decl)
		}
	}
}
