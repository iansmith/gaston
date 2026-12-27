// builtindecl.go — a program's own declarations of gcc's library builtins.
//
// gcc knows the library functions of libraryDecls (builtins.go) before the
// program declares anything. A declaration of one of their names either is
// that function (declaresBuiltin) or puts another function in its place, and
// then gcc says so:
//
//	int malloc(int);
//	warning: conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'
//
// A declaration without a prototype that is the built-in function, written
// "int abs();" or made by a call, leaves the arguments of a call unchecked,
// but for their number:
//
//	abs(1, 2, 3);
//	warning: too many arguments to built-in function 'abs' expecting 1
//
// Both are gcc's -Wbuiltin-declaration-mismatch, on by default. Neither is
// given with -fno-builtin or -ffreestanding, nor for a name that the standard
// in use does not have (plainBuiltin).
package main

import (
	"fmt"
	"strings"
)

// gccTypeName spells the type ct as gcc's diagnostics do, for the types that
// the library builtins have. It returns "" for any other.
func gccTypeName(ct *CType) string {
	if ct == nil {
		return "void"
	}
	name := ""
	switch {
	case vectorCT(ct) != nil:
		name = vectorName(ct.Tag)
	case isComplexCT(ct):
		name = "_Complex " + gccTypeName(complexPart(ct.Tag))
	case ct.Kind == TypeStruct && ct.Tag == vaListTag:
		name = "__va_list"
	case ct.Kind == TypeCharPtr || ct.Kind == TypePtr:
		// "char *", "void **" and "char * const*": gcc's printer.
		to := pointeeOf(ct)
		name = gccTypeName(to)
		if name == "" {
			return ""
		}
		if to == nil || !isPtrType(to.Kind) {
			name += " "
		}
		name += "*"
		if ct.Const {
			name += " const"
		}
		return name
	case ct.Alt && ct.Kind == TypeLong:
		name = "long long int"
	case ct.Alt && ct.Kind == TypeUnsignedLong:
		name = "long long unsigned int"
	case ct.Kind == TypeLongDouble || ct.Kind == TypeQuad || ct.Alt && ct.Kind == TypeDouble:
		name = "long double"
	default:
		name = map[TypeKind]string{
			TypeVoid: "void", TypeChar: "char", TypeInt: "int", TypeUnsignedInt: "unsigned int",
			TypeLong: "long int", TypeUnsignedLong: "long unsigned int",
			TypeFloat: "float", TypeDouble: "double", TypeFP16: "__fp16", TypeFloat16: "_Float16", TypeBF16: "__bf16",
		}[ct.Kind]
	}
	if name == "" {
		return ""
	}
	if ct.Const {
		name = "const " + name
	}
	return name
}

// gccFuncTypeName spells the type of a function as gcc does: "int(const char
// *, ...)". After a parameter that does not end in "*" gcc's printer leaves
// two spaces.
func gccFuncTypeName(fn *FuncType) string {
	var b strings.Builder
	b.WriteString(gccTypeName(fn.Ret))
	b.WriteByte('(')
	params := make([]string, 0, len(fn.Params)+1)
	for _, p := range fn.Params {
		params = append(params, gccTypeName(p))
	}
	switch {
	case fn.Variadic:
		params = append(params, "...")
	case len(params) == 0 && !fn.NoProto:
		params = append(params, "void")
	}
	for i, p := range params {
		if i > 0 {
			b.WriteString(", ")
			if !strings.HasSuffix(params[i-1], "*") {
				b.WriteByte(' ')
			}
		}
		b.WriteString(p)
	}
	b.WriteByte(')')
	return b.String()
}

// declareLibraryName is called for every declaration of a function, before it
// is entered: the first one of the name of a library builtin that does not
// declare that function gets gcc's warning. If that first one is a definition
// in the old style, gcc discards the built-in function without a word (but
// with -Wshadow): the program's function is what the name means from there.
func (st *symTable) declareLibraryName(sig *FuncSig) {
	if st.isLibrary || sig.typ == nil || !plainBuiltin(sig.Name) {
		return
	}
	if old := st.funcs[sig.Name]; old != nil && !old.Predeclared {
		return // the built-in function is gone, or this is it again
	}
	switch {
	case !declaresBuiltin(sig.Name, sig.typ):
		if st.replaces(sig.Name) {
			st.warn(fmt.Sprintf("conflicting types for built-in function '%s'; expected '%s'",
				sig.Name, gccFuncTypeName(libraryBuiltins()[sig.Name].Fn)))
		}
	case !sig.IsExtern && sig.typ.NoProto:
		st.replaces(sig.Name)
	}
}

// declareLibraryObject is called for every declaration of an object with
// external linkage: one of the name of a library builtin gets gcc's warning.
func (st *symTable) declareLibraryObject(n *Node) {
	if !st.isLibrary && plainBuiltin(n.Name) && st.replaces(n.Name) {
		st.warn(fmt.Sprintf("built-in function '%s' declared as non-function", n.Name))
	}
}

// replaces notes that a declaration replaces the library builtin name, and
// reports whether it is the first that does: gcc says it once.
func (st *symTable) replaces(name string) bool {
	if st.replaced[name] {
		return false
	}
	if st.replaced == nil {
		st.replaced = make(map[string]bool)
	}
	st.replaced[name] = true
	return true
}

// miscountsBuiltin reports whether the call n of the function sig, which has
// no prototype and is a library builtin to gcc, has another number of
// arguments than that function takes, and gives gcc's warning if so. Such a
// call is an ordinary call of the function.
func (st *symTable) miscountsBuiltin(n *Node, sig *FuncSig) bool {
	if sig.typ == nil || !sig.typ.NoProto || sig.IsStatic || !plainBuiltin(n.Name) || st.replaced[n.Name] || !declaresBuiltin(n.Name, sig.typ) {
		return false
	}
	builtin := libraryBuiltins()[n.Name].Fn
	want, got, which := len(builtin.Params), len(n.Children), ""
	switch {
	case got < want:
		which = "few"
	case got > want && !builtin.Variadic:
		which = "many"
	default:
		return false
	}
	st.warn(fmt.Sprintf("too %s arguments to built-in function %s expecting %d", which, sourceName(n.Name), want))
	return true
}

// inlineBuiltin returns the builtin that a call of the library function name,
// which is sig in this scope, stands for, if it is one that gaston expands
// where it is used: the absolute values (absbuiltin.go) and alloca. It is nil
// if the call is an ordinary one: gcc does not know the name as a built-in
// function (plainBuiltin), the program has replaced it (declareLibraryName),
// or the function in scope is static or is not the built-in function by its
// type (declaresBuiltin).
func (st *symTable) inlineBuiltin(name string, sig *FuncSig) *FuncSig {
	if !absFuncs[name] && name != "alloca" || !plainBuiltin(name) || st.replaced[name] {
		return nil
	}
	if sig.IsStatic || sig.typ != nil && !declaresBuiltin(name, sig.typ) {
		return nil
	}
	return st.funcs[builtinPrefix+name]
}
