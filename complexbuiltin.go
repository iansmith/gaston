package main

import (
	"fmt"
	"strings"
)

// complexbuiltin.go: the builtins of <complex.h> that gcc has without the
// header, as gcc 13 compiles them at -O0:
//
//   - __builtin_conj, __builtin_creal and __builtin_cimag, with their f and l
//     forms, are no calls: ~z, __real__ z and __imag__ z of the argument
//     converted to the complex type of the form.
//   - __builtin_carg is atan2 of the imaginary and the real part. It becomes a
//     call of a routine of complexrt.go that calls atan2.
//   - Every other one is the library function of its name: the rows of
//     libraryBuiltins with F, D and E in them.
//
// gcc computes a call with constant arguments itself (with MPC) where it can;
// here such a call is a call, and no constant.

// complexBuiltin tells the function and the part type of a builtin that this
// file expands: name is the name after __builtin_.
func complexBuiltin(name string) (fn string, part *CType) {
	for _, fn := range []string{"conj", "creal", "cimag", "carg"} {
		switch name {
		case fn:
			return fn, leafCType(TypeDouble)
		case fn + "f":
			return fn, leafCType(TypeFloat)
		case fn + "l":
			return fn, longDoubleCType()
		}
	}
	return "", nil
}

// checkComplexBuiltin checks a call n of __builtin_conj, __builtin_creal or
// __builtin_cimag, in any of their forms, and replaces it by the operation it
// stands for. done reports that n was one of them.
func (st *symTable) checkComplexBuiltin(n *Node, errs *[]string) (t TypeKind, done bool) {
	fn, part := complexBuiltin(strings.TrimPrefix(n.Name, builtinPrefix))
	if fn == "" || fn == "carg" {
		return 0, false
	}
	if len(n.Children) != 1 {
		*errs = append(*errs, fmt.Sprintf("'%s' expects 1 arg, got %d", n.Name, len(n.Children)))
		n.Type = TypeInt
		return TypeInt, true
	}
	arg := n.Children[0]
	checkExpr(arg, st, errs)
	ct := complexCType(part)
	if from := decay(typeOf(arg)); isComplexCT(from) && from.Tag == ct.Tag {
		// The value of the argument, not the object: the result is no lvalue.
		arg = &Node{Kind: KindUnary, Op: "+", Pos: arg.Pos, Children: []*Node{arg}}
		setType(arg, ct)
	} else {
		st.convertComplex(&arg, ct, fmt.Sprintf("'%s' arg 1", n.Name), errs)
		if !isComplex(arg) {
			n.Type = TypeInt // an error was reported
			return TypeInt, true
		}
	}
	op := map[string]string{"conj": "~", "creal": realMember, "cimag": imagMember}[fn]
	*n = Node{Kind: KindUnary, Op: op, Pos: n.Pos, Children: []*Node{arg}}
	return st.complexUnary(n, errs)
}

// genCarg generates a call n of __builtin_carg, of the form name: a call of
// the routine of that name in complexrt.go.
func (g *irGen) genCarg(n *Node, name string) IRAddr {
	call := *n
	call.Name = "__gaston_" + name
	if g.complexHelpers == nil {
		g.complexHelpers = make(map[string]bool)
	}
	g.complexHelpers[call.Name] = true
	return g.genCall(&call)
}
