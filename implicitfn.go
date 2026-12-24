// implicitfn.go — calls of functions that no declaration in scope names.
//
// In C90 such a call declares the function, as if "extern int f();" stood in
// the innermost block (C90 6.3.2.2). C99 removed that, and gcc 13 still
// compiles it in every mode: with a warning from C99 on, which
// -pedantic-errors makes an error, and without a word in C90. gaston follows
// gcc 13:
//
//   - nothing is known beforehand. The name is declared by the call, for the
//     rest of the block: after it "f" alone is still an undeclared identifier;
//   - a second call in another block declares it again, without a second
//     warning;
//   - a declaration of the program that follows must be compatible with
//     "int f()", or it is gcc's "conflicting types" error; "void f(...)" is
//     the one exception gcc makes, a warning (an error with -pedantic-errors);
//   - a library function that gcc declares itself, with a type that "int f()"
//     is not compatible with, gets that type and gcc's second warning,
//     "incompatible implicit declaration of built-in function". The program
//     may declare such a name as it likes afterwards.
package main

import (
	"fmt"
	"strings"
	"sync"
)

// implicitFuncs is what the symbol table knows about the functions that are
// declared, but not by a declaration in scope.
type implicitFuncs struct {
	decls map[string]*outOfScope // by name, until a declaration at file scope replaces them
	open  []blockFunc            // the declarations whose scope is an open block, innermost last
	lex   *lexer                 // the table is that of the parser (parseconst.go)
}

// outOfScope is a function that a call declared, or a declaration in a block
// that has ended.
type outOfScope struct {
	sig      *FuncSig
	implicit bool     // a call has declared it: gcc warns about the first one
	declared bool     // sig is the type that a declaration in a block gave it
	bound    *FuncSig // what the last call that declared it entered in st.funcs
}

// blockFunc is a function whose declaration ends with a block: st.funcs[name]
// is sig until then.
type blockFunc struct {
	name string
	sig  *FuncSig
}

// removedInC99 reports what C90 allowed and C99 removed, as gcc does: nothing
// in C90 unless an option asks, a warning later, an error with
// -pedantic-errors.
func (st *symTable) removedInC99(errs *[]string, format string, args ...any) {
	switch msg := fmt.Sprintf(format, args...); removedInC99At(st.pos, msg) {
	case 'E':
		*errs = append(*errs, msg)
	case 'w':
		st.warn(msg)
	}
}

// intFunc is the signature of "extern int name();".
func intFunc(name string) *FuncSig {
	return &FuncSig{Name: name, ReturnType: TypeInt, IsExtern: true, NoProto: true,
		typ: &FuncType{Ret: leafCType(TypeInt), NoProto: true}}
}

// outOfScope returns what is known of the function name, which is not in
// scope: at least that gcc declares it itself, or that it is "int name()".
func (st *symTable) outOfScope(name string) *outOfScope {
	im := &st.implicit
	if im.decls == nil {
		im.decls = make(map[string]*outOfScope)
	}
	old := im.decls[name]
	if old == nil {
		old = &outOfScope{sig: implicitBuiltin(name)}
		if old.sig == nil {
			old.sig = intFunc(name)
		}
		im.decls[name] = old
	}
	return old
}

// implicitFunc declares the function that the call n calls by its name, and
// that no declaration in scope names.
func (st *symTable) implicitFunc(n *Node, errs *[]string) *FuncSig {
	name, im := n.Name, &st.implicit
	fail := func(format string, args ...any) *FuncSig {
		*errs = append(*errs, fmt.Sprintf(format, args...))
		return intFunc(name)
	}
	switch {
	case st.lookup(name) != nil:
		return fail("called object %s is not a function or function pointer", sourceName(name))
	case n.Parens:
		return fail("'%s' undeclared", name) // only "name(" declares
	case untypedBuiltin(name):
		return fail("implicit declaration of built-in function '%s', whose type is not supported: declare it", name)
	}
	const first = "implicit declaration of function '%s'"
	severity := removedInC99(fmt.Sprintf(first, name))
	old := st.outOfScope(name)
	builtin := old.sig.Predeclared
	known := builtin && isReserved(name) // gcc declares its built-in functions with a reserved name visibly
	if im.lex != nil && severity == 'E' && !known {
		// The parser declares nothing in this mode: semcheck reports the call,
		// if the parser does not report the expression.
		return fail(first, name)
	}
	warn := st.warn
	if im.lex != nil {
		warn = im.lex.warn
	}
	if !old.implicit && !known {
		if im.lex == nil {
			st.removedInC99(errs, first, name)
		} else if severity == 'w' {
			warn(fmt.Sprintf(first, name))
		}
	}
	if builtin && !known {
		warn(fmt.Sprintf("incompatible implicit declaration of built-in function '%s'", name))
	}
	if old.declared && !compatibleFuncs(intFunc(name).typ, old.sig.typ) {
		*errs = append(*errs, fmt.Sprintf("incompatible implicit declaration of function '%s'", name))
	}
	if im.lex != nil {
		// The expression may be gone when semcheck comes: it finds this instead.
		im.lex.pending = append(im.lex.pending, &Node{Kind: KindFunDecl, Name: name, Op: declaredByCall,
			Type: TypeInt, IsExtern: true, NoProto: true, Fn: intFunc(name).typ})
	}
	return st.declareByCall(name)
}

// declaredByCall marks the function declaration that stands for a call of an
// undeclared function in an expression that the parser has evaluated, and has
// reported.
const declaredByCall = "implicit"

// standsForCall reports whether the declaration n stands for such a call, which
// it then declares.
func (st *symTable) standsForCall(n *Node) bool {
	if n.Op != declaredByCall {
		return false
	}
	if st.funcs[n.Name] == nil && st.lookup(n.Name) == nil {
		st.declareByCall(n.Name)
	}
	return true
}

// declareByCall enters the function name, which a call declares, in st.funcs
// for the rest of the block.
func (st *symTable) declareByCall(name string) *FuncSig {
	old := st.outOfScope(name)
	old.implicit = true
	sig := old.sig
	if old.declared {
		sig = intFunc(name) // whatever the declaration said, as gcc
	}
	st.funcs[name], old.bound = sig, sig
	st.implicit.open = append(st.implicit.open, blockFunc{name, sig})
	return sig
}

// endBlock ends the scope of the functions declared since the block began,
// when there were mark of them.
func (st *symTable) endBlock(mark int) {
	im := &st.implicit
	for _, f := range im.open[mark:] {
		if st.funcs[f.name] != f.sig {
			continue // a later declaration in the block has replaced it
		}
		delete(st.funcs, f.name)
		if im.decls[f.name] == nil {
			im.decls[f.name] = &outOfScope{sig: f.sig, declared: true}
		}
	}
	im.open = im.open[:mark]
}

// declaring checks the declaration sig of the program, which is about to be
// entered in st.funcs, against what is known of the function out of scope,
// which it replaces.
func (st *symTable) declaring(sig *FuncSig, errs *[]string) error {
	im := &st.implicit
	if errs == nil {
		errs = new([]string) // the parser leaves the errors to semcheck
	}
	if old := im.decls[sig.Name]; old != nil {
		delete(im.decls, sig.Name)
		if cur := st.funcs[sig.Name]; cur != nil && cur == old.bound {
			delete(st.funcs, sig.Name) // what a call in this block declared
		}
		switch {
		case old.sig.Predeclared, old.implicit && !old.declared && plainBuiltin(sig.Name):
			// What the call declared was gcc's built-in function: gcc warns
			// if the type is not the one it knows (declareLibraryName), and
			// takes the program's.
		case sig.IsStatic && !old.sig.IsStatic:
			return fmt.Errorf("static declaration of '%s' follows non-static declaration", sig.Name)
		case old.declared && !compatibleFuncs(old.sig.typ, sig.typ):
			return fmt.Errorf("conflicting types for '%s'", sig.Name)
		case !old.implicit || compatibleFuncs(intFunc("").typ, sig.typ):
		case sig.ReturnType == TypeVoid && !old.declared:
			st.report(errs, ifPedantic, "conflicting types for '%s': it was called without a declaration, as a function returning int", sig.Name)
		default:
			return fmt.Errorf("conflicting types for '%s': it was called without a declaration, as 'int %s()'", sig.Name, sig.Name)
		}
	}
	if st.locals != nil && sig.IsExtern && st.funcs[sig.Name] == nil {
		if im.decls == nil {
			im.decls = make(map[string]*outOfScope)
		}
		im.open = append(im.open, blockFunc{sig.Name, sig}) // a declaration in a block, and the first in scope
	}
	return nil
}

// implicitlyDeclared reports whether a call declared the function name, which
// has had no declaration at file scope since. A built-in function does not
// count: the program may declare an object of that name.
func (st *symTable) implicitlyDeclared(name string) bool {
	old := st.implicit.decls[name]
	return old != nil && !old.sig.Predeclared
}

// isReserved reports whether name is reserved for the implementation in every
// context (C11 7.1.3).
func isReserved(name string) bool {
	return len(name) > 1 && name[0] == '_' && (name[1] == '_' || name[1] >= 'A' && name[1] <= 'Z')
}

// gccFloatNBuiltins are the library functions that gcc has as built-in
// functions in versions whose type gaston cannot write, and that "int f()" is
// not compatible with: for _Float16, _Float32, _Float64, _Float128, _Float32x
// and _Float64x, and two for _Decimal32, _Decimal64 and _Decimal128. With
// libraryDecls, and 18 versions for these types of ilogb, finite, isinf,
// isnan and signbit, which are "int f()" when a call declares them, they are
// all of testdata/gcc13_library_builtins.txt.
const (
	gccFloatNBuiltins = `acos acosh asin asinh atan atan2 atanh cabs cacos cacosh carg casin casinh catan
	catanh cbrt ccos ccosh ceil cexp clog copysign cos cosh cpow cproj csin csinh csqrt ctan ctanh erf
	erfc exp exp2 expm1 fabs fdim floor fma fmax fmin fmod frexp hypot ldexp lgamma llrint llround log
	log10 log1p log2 logb lrint lround modf nan nearbyint nextafter pow remainder remquo rint round
	roundeven scalbln scalbn sin sinh sqrt tan tanh tgamma trunc`
	gccDecimalBuiltins = "fabs nan"
)

// The suffixes of those versions.
var (
	floatNSuffixes  = []string{"f16", "f32", "f64", "f128", "f32x", "f64x"}
	decimalSuffixes = []string{"d32", "d64", "d128"}
)

// implicitBuiltin returns the signature that gcc gives the library function
// name when the program calls it without a declaration, or nil if that is
// "int name()": gcc takes the type of its built-in function, if it has one of
// that name with the standard in use and "int name()" is not compatible with
// its type. It declares the built-in functions that have a reserved name
// visibly, so those have their type in any case.
func implicitBuiltin(name string) *FuncSig {
	if !plainBuiltin(name) {
		return nil
	}
	sig := libraryBuiltin(name)
	if !isReserved(name) && compatibleFuncs(intFunc(name).typ, sig.typ) {
		return nil
	}
	return sig
}

// untypedBuiltins are the names of the built-in functions of gcc of which
// gaston does not have the type.
var untypedBuiltins = sync.OnceValue(func() map[string]bool {
	names := make(map[string]bool)
	for _, base := range strings.Fields(gccFloatNBuiltins) {
		for _, suffix := range floatNSuffixes {
			names[base+suffix] = true
		}
	}
	for _, base := range strings.Fields(gccDecimalBuiltins) {
		for _, suffix := range decimalSuffixes {
			names[base+suffix] = true
		}
	}
	return names
})

func untypedBuiltin(name string) bool { return untypedBuiltins()[name] }
