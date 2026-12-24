// absbuiltin.go — the absolute value functions, which gcc never calls.
//
// To gcc abs, labs, llabs, imaxabs, fabs, fabsf and fabsl are an operator: a
// call of one is the operation itself at every optimization level, and no
// function of that name is called, not even one that the program defines
// (gcc.c-torture's 20021127-1 defines an llabs that aborts). The same goes
// for the __builtin_ spellings, which gaston used to turn into calls of the
// library function, so that a program without a C library could not use them.
//
// A call by the plain name is the operation when, as measured with gcc 13:
//
//   - builtin functions are on: neither -fno-builtin nor -ffreestanding is
//     given, nor -fno-builtin-NAME for this name;
//   - the name is a function of the standard in use: llabs, imaxabs, fabsf and
//     fabsl are C99's, and with -std=c89 (not -std=gnu89) they are ordinary
//     functions;
//   - the function in scope is not static and has the type the library gives
//     it, or was declared without a prototype, or by the call alone.
//
// What a pointer to one of them calls is the library's function, or the
// program's.
//
// The table of gcc's library builtins (libraryDecls in builtins.go) has their
// types and standards, and its rules decide the three conditions: plainBuiltin
// the first two, declaresBuiltin the third. So a declaration that differs from
// the library's only as gcc lets one differ, "long long labs(long long)" or
// "unsigned abs(unsigned)", is the operation too, in the types of the
// declaration: the argument is converted to its parameter, and the absolute
// value is that of the type of its result, which for an unsigned type is the
// value itself.
package main

import (
	"math"
	"strings"
)

// noBuiltin is -fno-builtin, which -ffreestanding implies; noBuiltinNames
// holds the NAME of each -fno-builtin-NAME.
var (
	noBuiltin      bool
	noBuiltinNames = map[string]bool{}
)

// builtinOption handles the options that turn builtin functions on and off;
// name is the option without its dash. It reports whether name is one.
func builtinOption(name string) bool {
	switch {
	case name == "fno-builtin" || name == "ffreestanding":
		noBuiltin = true
	case name == "fbuiltin" || name == "fhosted":
		noBuiltin = false
	case strings.HasPrefix(name, "fno-builtin-"):
		noBuiltinNames[strings.TrimPrefix(name, "fno-builtin-")] = true
	default:
		return false
	}
	return true
}

// absFuncs are the absolute value functions.
var absFuncs = map[string]bool{
	"abs": true, "labs": true, "llabs": true, "imaxabs": true,
	"fabs": true, "fabsf": true, "fabsl": true,
}

// registerAbsBuiltins predeclares __builtin_abs and the others, with the
// types of the library functions.
func registerAbsBuiltins(st *symTable) {
	for name := range absFuncs {
		sig := libraryBuiltin(name)
		sig.Name, sig.Predeclared = builtinPrefix+name, false
		st.funcs[sig.Name] = sig
	}
}

// absBuiltin returns the builtin that a call of the function name, which is
// sig in this scope, stands for: nil if the call is an ordinary one.
func (st *symTable) absBuiltin(name string, sig *FuncSig) *FuncSig {
	if !absFuncs[name] || !plainBuiltin(name) {
		return nil
	}
	builtin := st.funcs[builtinPrefix+name]
	if sig.IsStatic || sig.typ != nil && !declaresBuiltin(sig.typ, builtin.typ) {
		return nil
	}
	return builtin
}

// absTypes returns the types of the parameter and the result of the call n of
// the builtin name, without its prefix: those of the declaration that the
// call is checked against (see absBuiltin).
func absTypes(name string, n *Node) (param, result TypeKind) {
	fn := n.Callee
	if fn == nil || len(fn.Params) != 1 || fn.Ret == nil {
		fn = libraryBuiltin(name).typ
	}
	return fn.Params[0].Kind, fn.Ret.Kind
}

// evalAbs folds the builtin name, without its prefix, of a constant: gcc
// takes "int g = abs(-5);" at file scope, and such a call as a case label.
func (st *symTable) evalAbs(name string, n *Node) (constVal, bool) {
	if !absFuncs[name] || len(n.Children) != 1 {
		return constVal{}, false
	}
	v, ok := st.evalConst(n.Children[0])
	if !ok || v.isAddr() || v.cplx {
		return constVal{}, false
	}
	param, kind := absTypes(name, n)
	if v, ok = v.convert(n.Children[0].Type, param); !ok {
		return constVal{}, false
	}
	if v, ok = v.convert(param, kind); !ok {
		return constVal{}, false
	}
	if v.isFP {
		v.fval = math.Abs(v.fval)
	} else if v.ival < 0 && !isUnsignedType(kind) {
		v.ival = canonConst(-v.ival, kind)
	}
	return v, true
}

// genAbs generates the absolute value of the argument of the builtin name,
// without its prefix. It reports false if name is not one of them.
func (g *irGen) genAbs(n *Node, name string) (IRAddr, bool) {
	if !absFuncs[name] {
		return IRAddr{}, false
	}
	param, kind := absTypes(name, n)
	x, dst := g.convert(g.builtinArg(n, 0), param, kind), g.newTemp()
	if isFPType(kind) {
		g.emit(Quad{Op: IRFAbs, Dst: dst, Src1: x})
		return dst, true
	}
	if isUnsignedType(kind) {
		return x, true
	}
	// With s the sign of x in every bit, (x ^ s) - s: x when s is 0, and
	// ~x + 1 when it is -1. The most negative value stays what it is, as with
	// gcc.
	sign, flipped := g.newTemp(), g.newTemp()
	g.emit(Quad{Op: IRShr, Dst: sign, Src1: x, Src2: constAddr(63)})
	g.emit(Quad{Op: IRBitXor, Dst: flipped, Src1: x, Src2: sign})
	g.emit(Quad{Op: IRSub, Dst: dst, Src1: flipped, Src2: sign, TypeHint: kind})
	return dst, true
}
