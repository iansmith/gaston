package main

import "fmt"

// Variadic functions: __builtin_va_list, va_start, va_arg. The target says what a
// va_list is (frontArch.vaList), and its code generator what is in one (IRVAStart,
// IRVAArg). Here only the form of the type counts: a structure is an object
// that the operand names, an array of one is a pointer to it wherever it is
// used, as each array is, and a pointer has to be a variable, since va_start
// and va_arg change it.

const vaListTag = "__va_list"

// addVAList defines the structure of a va_list, if it has one.
func addVAList(defs map[string]*StructDef) {
	if _, def := tgt.front.vaList(); def != nil {
		defs[vaListTag] = def
	}
}

// ── semantic checks ───────────────────────────────────────────────────────────

// isVaList reports whether n has the type of a va_list. For an array that is
// also the pointer that a parameter of the type is.
func isVaList(n *Node) bool {
	list, _ := tgt.front.vaList()
	switch {
	case list.Kind == TypeStruct:
		return n.Type == TypeStruct && n.StructTag == list.Tag
	case list.Kind == TypeIntArray:
		return (n.Type == TypeIntArray || isPtrType(n.Type)) && ctypeStructTag(typeOf(n).Pointee) == list.Pointee.Tag
	}
	return isPtrType(n.Type) && compatible(unqualified(typeOf(n)), list)
}

// vaListIsPointer reports whether a va_list is a pointer, an object that has to
// be there to be changed.
func vaListIsPointer() bool {
	list, _ := tgt.front.vaList()
	return isPtrType(list.Kind)
}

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
	if to := n.Children[0]; n.Name != "__builtin_va_end" && isVaList(to) && vaListIsPointer() && !isLvalueForm(to) {
		*errs = append(*errs, fmt.Sprintf("argument of '%s' is not a variable", n.Name))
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
	switch {
	case isVaList(ap):
		if vaListIsPointer() && !isLvalueForm(ap) {
			*errs = append(*errs, "first argument of va_arg is not a variable")
		}
	case !(tgt.facts.argWords && ap.Kind == KindVar && isPtrType(ap.Type)):
		*errs = append(*errs, "first argument of va_arg is not a va_list")
	}
}

// ── IR ────────────────────────────────────────────────────────────────────────

// vaListAddr returns the address of the va_list n.
func (g *irGen) vaListAddr(n *Node) IRAddr {
	if vaListIsPointer() {
		return g.lvalAddr(g.genLVal(n))
	}
	return g.aggregatePtr(g.genExpr(n))
}

// genVACopy generates __builtin_va_copy(to, from).
func (g *irGen) genVACopy(to, from *Node) {
	if vaListIsPointer() {
		lv := g.genLVal(to)
		g.storeLVal(lv, g.genExpr(from))
		return
	}
	dst := g.genExpr(to)
	list, _ := tgt.front.vaList()
	g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: g.genExpr(from), Src2: constAddr(sizeofCT(list, g.prog.StructDefs))})
}

// genVAArg evaluates va_arg(ap, T); the operand's type is n's.
func (g *irGen) genVAArg(n *Node) IRAddr {
	ap := n.Children[0]
	if !isVaList(ap) { // from __va_start: typeFacts.argWords
		if !isFPType(n.Type) {
			// ap points at the argument itself: *(T *)ap, ap += 8.
			p := g.addrOf(ap.Name)
			result, next := g.loadMem(p, 0, n.Type), g.newTemp()
			g.emit(Quad{Op: IRAdd, Dst: next, Src1: p, Src2: IRAddr{Kind: AddrConst, IVal: 8}})
			g.emit(Quad{Op: IRCopy, Dst: p, Src1: next})
			return result
		}
		return g.emitVAArg(n, g.rawVAListAddr())
	}
	return g.emitVAArg(n, g.vaListAddr(ap))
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

// rawVAList returns the function's hidden va_list, which is a structure where
// there is __va_start (typeFacts.argWords). It backs __va_start, the
// older interface in which the program walks the integer arguments with a
// plain "long *": such a pointer cannot say where the FP arguments are.
func (g *irGen) rawVAList() IRAddr {
	const name = "#va_list"
	if _, ok := g.locals[name]; !ok {
		list, _ := tgt.front.vaList()
		g.addLocal(name, list, 0)
	}
	return IRAddr{Kind: AddrLocal, Name: name}
}

// rawVAListAddr returns the address of the hidden va_list slot.
func (g *irGen) rawVAListAddr() IRAddr {
	raw := g.rawVAList()
	if vaListIsPointer() {
		dst := g.newTemp()
		g.emit(Quad{Op: IRAddrOf, Dst: dst, Src1: raw})
		return dst
	}
	return g.aggregatePtr(raw)
}
