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

// absFunc is one absolute value function: the type of its argument and result,
// and whether C99 introduced it.
type absFunc struct {
	ct  func() *CType
	c99 bool
}

func plainType(kind TypeKind, alt bool) func() *CType {
	return func() *CType { return &CType{Kind: kind, Alt: alt} }
}

var absFuncs = map[string]absFunc{
	"abs":     {plainType(TypeInt, false), false},
	"labs":    {plainType(TypeLong, false), false},
	"llabs":   {plainType(TypeLong, true), true},
	"imaxabs": {plainType(TypeLong, false), true}, // intmax_t is long
	"fabs":    {plainType(TypeDouble, false), false},
	"fabsf":   {plainType(TypeFloat, false), true},
	"fabsl":   {longDoubleCType, true},
}

// registerAbsBuiltins predeclares __builtin_abs and the others.
func registerAbsBuiltins(st *symTable) {
	for name, f := range absFuncs {
		ct := f.ct()
		st.funcs[builtinPrefix+name] = &FuncSig{Name: builtinPrefix + name, IsExtern: true,
			ReturnType: ct.Kind, ReturnAlt: ct.Alt,
			Params: []TypeKind{ct.Kind}, ParamPointees: []*CType{nil}, ParamStructTags: []string{""},
			typ: &FuncType{Ret: ct, Params: []*CType{ct}}}
	}
}

// absBuiltin returns the builtin that a call of the function name, which is
// sig in this scope, stands for: nil if the call is an ordinary one.
func (st *symTable) absBuiltin(name string, sig *FuncSig) *FuncSig {
	f, ok := absFuncs[name]
	if !ok || noBuiltin || noBuiltinNames[name] || f.c99 && cStd.strict && cStd.version < "199901L" {
		return nil
	}
	builtin := st.funcs[builtinPrefix+name]
	if sig.IsStatic || sig.typ != nil && !compatibleFuncs(sig.typ, builtin.typ) {
		return nil
	}
	return builtin
}

// absName is what diagnostics call the function name: the library's function,
// also when it is written with __builtin_.
func absName(name string) string {
	if plain, ok := strings.CutPrefix(name, builtinPrefix); ok && absFuncs[plain].ct != nil {
		return plain
	}
	return name
}

// evalAbs folds the builtin name, without its prefix, of a constant: gcc
// takes "int g = abs(-5);" at file scope, and such a call as a case label.
func (st *symTable) evalAbs(name string, n *Node) (constVal, bool) {
	f, ok := absFuncs[name]
	if !ok || len(n.Children) != 1 {
		return constVal{}, false
	}
	v, ok := st.evalConst(n.Children[0])
	if !ok || v.isAddr() || v.cplx {
		return constVal{}, false
	}
	kind := f.ct().Kind
	if v, ok = v.convert(n.Children[0].Type, kind); !ok {
		return constVal{}, false
	}
	if v.isFP {
		v.fval = math.Abs(v.fval)
	} else if v.ival < 0 {
		v.ival = canonConst(-v.ival, kind)
	}
	return v, true
}

// genAbs generates the absolute value of the argument of the builtin name,
// without its prefix. It reports false if name is not one of them.
func (g *irGen) genAbs(n *Node, name string) (IRAddr, bool) {
	f, ok := absFuncs[name]
	if !ok {
		return IRAddr{}, false
	}
	x, dst := g.builtinArg(n, 0), g.newTemp()
	ct := f.ct()
	if isFPType(ct.Kind) {
		g.emit(Quad{Op: IRFAbs, Dst: dst, Src1: x})
		return dst, true
	}
	// With s the sign of x in every bit, (x ^ s) - s: x when s is 0, and
	// ~x + 1 when it is -1. The most negative value stays what it is, as with
	// gcc.
	sign, flipped := g.newTemp(), g.newTemp()
	g.emit(Quad{Op: IRShr, Dst: sign, Src1: x, Src2: constAddr(63)})
	g.emit(Quad{Op: IRBitXor, Dst: flipped, Src1: x, Src2: sign})
	g.emit(Quad{Op: IRSub, Dst: dst, Src1: flipped, Src2: sign, TypeHint: ct.Kind})
	return dst, true
}
