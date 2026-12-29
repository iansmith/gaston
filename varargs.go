package main

import "fmt"

// Variadic functions per AAPCS64: __builtin_va_list, va_start, va_arg.
//
// A variadic callee saves its unnamed argument registers in the frame. The
// general register save area is the top of the frame, directly below the
// caller's stack arguments, so integer arguments form one contiguous array
// (which __va_start, below, relies on).
//
// On macOS the unnamed arguments are all on the stack and va_list is a pointer
// to the next one: there is no save area, and of AAPCS64's va_arg only the part
// that takes an argument from the stack. Apple's va_list is a char *. gaston's
// is a structure of one pointer, __stack, which is the same 8 bytes in a
// register, on the stack and in an object, so that it passes to and from
// functions of the system as theirs does. A program sees the difference if it
// treats a va_list as a pointer: sets it to 0, compares it, adds to it.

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
	}}
	if !targetSystem.vaListPointer {
		def.Children = append(def.Children,
			ctNode(KindVarDecl, ptr, "__gr_top"),
			ctNode(KindVarDecl, ptr, "__vr_top"),
			ctNode(KindVarDecl, leafCType(TypeInt), "__gr_offs"),
			ctNode(KindVarDecl, leafCType(TypeInt), "__vr_offs"))
	}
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

// ── ELF backend ───────────────────────────────────────────────────────────────

// saveVarargs stores the argument registers that named parameters did not use.
func (g *elfGen) saveVarargs() {
	for i := g.fr.named.ngrn; i < 8; i++ {
		g.storeMem(TypeLong, i, g.frameBase(), g.fr.grSave+8*i)
	}
	for i := g.fr.named.nsrn; i < 8; i++ {
		g.fpMove(false, 16, i, g.frameBase(), g.fr.vrSave+16*i)
	}
}

// emitVAStart emits IRVAStart: *Src1 = the state after the named parameters,
// Dst (optional) = address of the first unnamed integer argument.
func (g *elfGen) emitVAStart(q Quad) {
	const tmp = regX10
	named := g.fr.named
	g.load(q.Src1, regX9)
	if targetSystem.variadicOnStack {
		// All of them are on the stack, behind the named ones.
		g.incomingAddr(tmp, named.unnamedStart())
		g.cb.emit(encSTRuoff(tmp, regX9, vaStack))
		if q.Dst.Kind != AddrNone {
			g.store(tmp, q.Dst)
		}
		return
	}
	g.incomingAddr(tmp, named.nsaa)
	g.cb.emit(encSTRuoff(tmp, regX9, vaStack))
	for _, p := range []struct{ field, off int }{
		{vaGrTop, g.fr.grSave + grSaveBytes},
		{vaVrTop, g.fr.vrSave + vrSaveBytes},
	} {
		g.addImm(tmp, g.frameBase(), p.off)
		g.cb.emit(encSTRuoff(tmp, regX9, p.field))
	}
	g.cb.emitMOVimm(tmp, int64(-8*(8-named.ngrn)))
	g.cb.emit(encSTRWuoff(tmp, regX9, vaGrOffs))
	g.cb.emitMOVimm(tmp, int64(-16*(8-named.nsrn)))
	g.cb.emit(encSTRWuoff(tmp, regX9, vaVrOffs))
	if q.Dst.Kind != AddrNone {
		if named.ngrn == 8 {
			g.incomingAddr(tmp, named.nsaa)
		} else {
			g.addImm(tmp, g.frameBase(), g.fr.grSave+8*named.ngrn)
		}
		g.store(tmp, q.Dst)
	}
}

// emitVAArg emits IRVAArg: Dst (for a struct, the frame slot Src2) = the next
// argument of type TypeHint in the va_list that Src1 points to. This is the
// algorithm of "The va_arg() macro" in the AAPCS64.
func (g *elfGen) emitVAArg(q Quad) {
	const (
		ap   = regX9
		offs = regX10
		addr = regX11
		next = regX12
		v    = argScratchV
	)
	t := abiTypeOf(q.TypeHint, q.StructTag, g.structDefs)
	if t.n == 0 {
		return // empty struct
	}
	offField, topField, regBytes := vaGrOffs, vaGrTop, 8
	if t.fp {
		offField, topField, regBytes = vaVrOffs, vaVrTop, 16
	}
	// Members of an HFA lie 16 bytes apart in the save area but are packed on
	// the stack, so each path gathers them itself.
	hfa := t.fp && q.TypeHint == TypeStruct
	id := len(g.cb.instrs)
	stack, done := fmt.Sprintf("va_stack_%d", id), fmt.Sprintf("va_done_%d", id)

	g.load(q.Src1, ap)
	if !targetSystem.variadicOnStack { // else none is in a register
		g.cb.emit(encLDRSWuoff(offs, ap, offField))
		g.cb.emit(encCMPimm0(offs))
		g.cb.emitBcond(condGE, stack)
		if t.align == 16 && !t.fp {
			g.cb.emit(encADDimm(offs, offs, 15))
			g.cb.emit(encANDimmAlign16(offs, offs))
		}
		g.cb.emit(encADDimm(next, offs, t.n*regBytes))
		g.cb.emit(encSTRWuoff(next, ap, offField))
		g.cb.emit(encCMPimm0(next))
		g.cb.emitBcond(condGT, stack)
		g.cb.emit(encLDRuoff(addr, ap, topField))
		g.cb.emit(encADDreg(addr, addr, offs))
		if hfa {
			for i := 0; i < t.n; i++ {
				g.fpMove(true, t.elem, v+i, addr, 16*i)
			}
		}
		g.cb.emitB(done)
	}

	g.cb.defineLabel(stack)
	g.cb.emit(encLDRuoff(addr, ap, vaStack))
	if t.align == 16 {
		g.cb.emit(encADDimm(addr, addr, 15))
		g.cb.emit(encANDimmAlign16(addr, addr))
	}
	g.cb.emit(encADDimm(next, addr, (t.size+7)&^7))
	g.cb.emit(encSTRuoff(next, ap, vaStack))
	if hfa {
		g.structRegs(true, t, v, addr)
	}
	g.cb.defineLabel(done)

	switch {
	case hfa:
		g.aggregateBase(q.Src2, regX10)
		g.structRegs(false, t, v, regX10)
	case q.TypeHint == TypeStruct:
		if t.byRef {
			g.cb.emit(encLDRuoff(addr, addr, 0))
		}
		g.aggregateBase(q.Src2, regX10)
		g.copyBlock(regX10, addr, structSize(q.StructTag, g.structDefs))
	case t.fp:
		g.fpMove(true, t.elem, v, addr, 0)
		g.storeFPArg(v, q.Dst, q.TypeHint)
	case t.n == 2:
		g.cb.emit(encLDRuoff(regX10, addr, 0))
		g.cb.emit(encLDRuoff(regX12, addr, 8))
		g.store128(regX10, regX12, q.Dst)
	default:
		g.cb.emit(encLDRuoff(regX10, addr, 0))
		g.extend(regX10, q.TypeHint)
		g.store(regX10, q.Dst)
	}
}
