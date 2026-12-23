package main

import (
	"fmt"
	"strings"
)

// callcheck.go: the number and types of the arguments of a call, against the
// prototype of the function.

// checkCall checks the call n of a function of type fn, nil if unknown, that
// what describes. sig is nil if the call goes through a pointer.
func (st *symTable) checkCall(n *Node, what string, fn *FuncType, sig *FuncSig, errs *[]string) {
	args := n.Children
	if n.Kind == KindIndirectCall {
		args = args[1:]
	}
	if fn == nil || fn.NoProto || sig != nil && sig.Predeclared && printsAnything(sig.Name) {
		return
	}
	want, got := len(fn.Params), len(args)
	atLeast := ""
	if fn.Variadic {
		atLeast = "at least "
	}
	if got < want || got > want && !fn.Variadic {
		*errs = append(*errs, fmt.Sprintf("%s expects %s%d args, got %d", what, atLeast, want, got))
	}
	if sig == nil || fn.Variadic {
		return // the types are not checked yet
	}
	for i, arg := range args[:min(want, got)] {
		why := argMismatch(arg, fn.Params[i])
		if why != "" && i == 0 && expectsCondition(sig.Name) && isPtrType(decay(typeOf(arg)).Kind) {
			// The pointer is a condition, as it was while the builtin
			// was a macro; gcc 13 warns too.
			st.warn(fmt.Sprintf("passing argument 1 of '%s' makes integer from pointer without a cast", sig.Name))
			continue
		}
		if why != "" {
			*errs = append(*errs, fmt.Sprintf("%s arg %d: %s", what, i+1, why))
		}
	}
}

// printsAnything reports whether the predeclared function name takes any
// argument, which gaston converts to what it prints.
func printsAnything(name string) bool {
	switch name {
	case "input", "output", "print_char", "print_string", "print_double":
		return true
	}
	return false
}

// argMismatch says why arg cannot be passed for a parameter of type param, ""
// if it can.
func argMismatch(arg *Node, param *CType) string {
	argCT := decay(typeOf(arg))
	argType, argPtee := normalizePtrType(argCT.Kind, argCT.Pointee)
	paramType, paramPtee := normalizePtrType(param.Kind, param.Pointee)
	argIsPtr, paramIsPtr := isPtrType(argType), isPtrType(paramType)
	switch {
	case argIsPtr && !paramIsPtr && paramType != TypeVoid:
		return "pointer passed where non-pointer expected"
	case !argIsPtr && paramIsPtr && argType != TypeVoid && !(arg.Kind == KindNum && arg.Val == 0):
		return "non-pointer passed where pointer expected"
	case argType == TypePtr && paramType == TypePtr:
		// A string literal passes for any pointer: a wide one has type char* too.
		if arg.Type != TypeCharPtr && !ctypeIsVoidPtr(argPtee) && !ctypeIsVoidPtr(paramPtee) &&
			!ctypeCharCompatible(stripArrays(argPtee), stripArrays(paramPtee)) {
			return "incompatible pointer types"
		}
	}
	return ""
}

// calleeName describes the function that a call through callee calls.
func calleeName(callee *Node) string {
	for callee.Kind == KindDeref {
		callee = callee.Children[0]
	}
	switch callee.Kind {
	case KindVar:
		return sourceName(callee.Name)
	case KindFieldAccess:
		return fmt.Sprintf("'%s'", callee.Name)
	}
	return "called function"
}

// sourceName quotes a name as the source has it: blockscope.go renames a local
// that hides another one to "name.N".
func sourceName(name string) string {
	name, _, _ = strings.Cut(name, ".")
	return fmt.Sprintf("'%s'", name)
}
