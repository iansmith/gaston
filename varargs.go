package main

import "fmt"

// Variadic functions per AAPCS64: __builtin_va_list, va_start, va_arg.
//
// A variadic callee saves its unnamed argument registers in the frame. The
// general register save area is the top of the frame, directly below the
// caller's stack arguments, so integer arguments form one contiguous array
// (which __va_start, below, relies on).

const vaListTag = "__va_list"

// Offsets of the members of va_list.
const (
	vaStack  = 0  // void *__stack: next stack argument
	vaGrTop  = 8  // void *__gr_top: end of the general register save area
	vaVrTop  = 16 // void *__vr_top: end of the FP register save area
	vaGrOffs = 24 // int __gr_offs: offset from __gr_top of the next register, >= 0 if none
	vaVrOffs = 28 // int __vr_offs
)

// Sizes of the save areas.
const (
	grSaveBytes = 8 * 8
	vrSaveBytes = 8 * 16
)

// vaListDef defines the struct behind __builtin_va_list.
func vaListDef() *StructDef {
	ptr := ptrCType(leafCType(TypeVoid))
	def := &Node{Kind: KindStructDef, Name: vaListTag, Children: []*Node{
		ctNode(KindVarDecl, ptr, "__stack"),
		ctNode(KindVarDecl, ptr, "__gr_top"),
		ctNode(KindVarDecl, ptr, "__vr_top"),
		ctNode(KindVarDecl, leafCType(TypeInt), "__gr_offs"),
		ctNode(KindVarDecl, leafCType(TypeInt), "__vr_offs"),
	}}
	return buildStructDef(def, nil, nil)
}

// ── semantic checks ───────────────────────────────────────────────────────────

func isVaList(n *Node) bool { return n.Type == TypeStruct && n.StructTag == vaListTag }

// checkVABuiltin checks a call of __builtin_va_start, _end or _copy, whose
// arguments have been type-checked.
func checkVABuiltin(n *Node, st *symTable, errs *[]string) {
	lists := 1
	switch n.Name {
	case "__builtin_va_copy":
		lists = 2
	case "__builtin_va_start":
		if sig := st.funcs[st.funcName()]; sig == nil || !sig.IsVariadic {
			*errs = append(*errs, "va_start used in a function with fixed arguments")
		}
	}
	if len(n.Children) < lists {
		*errs = append(*errs, fmt.Sprintf("'%s' expects %d args, got %d", n.Name, lists, len(n.Children)))
		return
	}
	for _, arg := range n.Children[:lists] {
		if !isVaList(arg) {
			*errs = append(*errs, fmt.Sprintf("argument of '%s' is not a va_list", n.Name))
		}
	}
}

func (st *symTable) funcName() string {
	if st.currentFunc == nil {
		return ""
	}
	return st.currentFunc.Name
}

// checkVAArg checks the list operand of va_arg: a va_list, or a pointer
// variable set from __va_start.
func checkVAArg(ap *Node, errs *[]string) {
	if !isVaList(ap) && !(ap.Kind == KindVar && isPtrType(ap.Type)) {
		*errs = append(*errs, "first argument of va_arg is not a va_list")
	}
}

// ── IR ────────────────────────────────────────────────────────────────────────

// genVAArg evaluates va_arg(ap, T); the operand's type is n's.
func (g *irGen) genVAArg(n *Node) IRAddr {
	ap := n.Children[0]
	if !isVaList(ap) {
		if !isFPType(n.Type) {
			// ap points at the argument itself: *(T *)ap, ap += 8.
			p := g.addrOf(ap.Name)
			result, next := g.loadMem(p, 0, n.Type), g.newTemp()
			g.emit(Quad{Op: IRAdd, Dst: next, Src1: p, Src2: IRAddr{Kind: AddrConst, IVal: 8}})
			g.emit(Quad{Op: IRCopy, Dst: p, Src1: next})
			return result
		}
		return g.emitVAArg(n, g.aggregatePtr(g.rawVAList()))
	}
	return g.emitVAArg(n, g.aggregatePtr(g.genExpr(ap)))
}

func (g *irGen) emitVAArg(n *Node, list IRAddr) IRAddr {
	q := Quad{Op: IRVAArg, Src1: list, TypeHint: n.Type}
	if isRunTimeStruct(n, g.prog.StructDefs) {
		// The argument is a pointer to a copy, and the address is the value.
		q.TypeHint, q.Dst = TypePtr, g.newTemp()
		g.emit(q)
		return q.Dst
	}
	if n.Type == TypeStruct {
		q.StructTag = n.StructTag
		q.Src2 = g.allocStructSlot(n.StructTag)
		g.emit(q)
		return q.Src2
	}
	q.Dst = g.callResult(n.Type)
	g.emit(q)
	return q.Dst
}

// rawVAList returns the function's hidden va_list. It backs __va_start, the
// older interface in which the program walks the integer arguments with a
// plain "long *": such a pointer cannot say where the FP arguments are.
func (g *irGen) rawVAList() IRAddr {
	const name = "#va_list"
	if _, ok := g.locals[name]; !ok {
		g.addLocal(name, structCType(vaListTag), 0)
	}
	return IRAddr{Kind: AddrLocal, Name: name}
}
