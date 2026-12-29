package main

import (
	"debug/elf"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// nestedgen.go: the code of nested functions (nested.go).
//
// Every variable of a function has a place in its frame, and its value is there
// between two statements and in every call. A nested function reaches the
// variables of the ones around it through the static chain: X18 has, when it is
// called, the frame base of the function that it is defined in, its FP, which is
// the address that the offsets of its frame count from. This is gcc's register for it on
// AArch64, but nothing depends on that: a caller that has only the address of
// the function goes through a trampoline. The prologue saves X18 in the slot
// nestChain, and from there the frames of functions further out are reached
// through their own nestChain.
//
// Which functions need a chain is known when the code of all is generated
// (linkNests). One that uses nothing of the functions around it, itself or
// through what it calls, is an ordinary local function.
//
// The address of a function that needs a chain is that of a trampoline: a few
// instructions in the frame of the enclosing function that load X18 and go on to
// the function. It is written when the enclosing function is entered, so each
// activation has its own, and lives as long as that. The program needs an
// executable stack for it, which .note.GNU-stack says and PT_GNU_STACK gives.
//
// "goto l", where l is a label that a block of an enclosing function declares
// with __label__, ends the functions in between. The enclosing function keeps the
// registers that it preserves for its caller as they were at its entry, as for
// __builtin_setjmp, since functions of another compiler may have changed them in
// between; the address of a landing pad for each such label; and the stack
// pointer for each number of live variable length arrays. The jump sets FP and
// goes to the pad, which restores the registers and the stack pointer. As with
// gcc, no cleanup of a variable is called on the way.

const (
	nestChain    = "#chain"   // the frame base of the enclosing function
	nestTramp    = "#tramp."  // + the function: its trampoline
	nestPad      = "#pad."    // + the label: the address of its landing pad
	nestSP       = "#nestsp." // + a number of live arrays: the stack pointer
	nestPadLabel = "nonlocal_"
	trampSize    = 32
)

// chainReg is the register that a nested function is called with the frame of
// the enclosing one in: X18, as gcc has it, and X15 where X18 is the system's
// and no program may change it. Only gaston's own functions call each other so:
// what has no gcc has no nested functions of another compiler.
func chainReg() int {
	if targetSystem.x18Reserved {
		return regX15
	}
	return 18
}

// ── semcheck ─────────────────────────────────────────────────────────────────

// enterNest gives the body of the definition n, whose scope st has just made,
// what the enclosing functions declare, and returns the function that keeps its
// own declarations for those in it.
func (st *symTable) enterNest(n *Node) (leave func()) {
	in := n.Nest
	st.nest = in
	if in == nil {
		return func() {}
	}
	if in.parent != nil {
		maps.Copy(st.locals, in.parent.entries)
	}
	return func() { in.entries = st.locals }
}

// outerName reports whether name is that of a variable or label of an enclosing
// function, which outlives the call of the one being checked.
func (st *symTable) outerName(name string) bool {
	return st.nest != nil && st.nest.parent != nil && !st.nest.vars[name]
}

// nestedRegister gives gcc's warning for the address of a variable declared
// register that a nested function uses, and reports whether n is one: only the
// address of any other is an error.
func (st *symTable) nestedRegister(n *Node) bool {
	for n.Kind == KindFieldAccess || n.Kind == KindIndexExpr {
		n = n.Children[0]
	}
	if st.nest == nil || n.Kind != KindVar || !st.outerName(n.Name) && !st.nest.captured[n.Name] {
		return false
	}
	st.warnValue(n, "register variable "+sourceName(n.Name)+" used in nested function")
	return true
}

// isNested reports whether name is that of a nested function: its address is
// not a constant, also where it needs no trampoline.
func (st *symTable) isNested(name string) bool {
	return strings.Contains(name, ".") && st.funcs[name] != nil
}

// ── the IR generator ─────────────────────────────────────────────────────────

// enterNest prepares the generation of the definition n.
func (g *irGen) enterNest(n *Node) {
	g.nest = n.Nest
	in := n.Nest
	if in == nil {
		return
	}
	in.fn, g.fn.nest = g.fn, in
	if in.parent != nil {
		maps.Copy(g.locals, in.parent.locals)
		maps.Copy(g.staticLocals, in.parent.statics)
	}
}

// enterNonlocal makes the function being generated a target of the gotos in
// nested functions, if there are any.
func (g *irGen) enterNonlocal() {
	if g.nest == nil || len(g.nest.labels) == 0 {
		return
	}
	g.fn.ReturnsTwice, g.fn.HasVLA = true, true
	g.addLocal(setjmpRegs, arrayCType(leafCType(TypeLong), setjmpRegCount), 0)
	g.emit(Quad{Op: IRSaveRegs, Src1: IRAddr{Kind: AddrLocal, Name: setjmpRegs}})
	for _, label := range g.nest.targets() {
		slot := g.addLocal(nestPad+label, leafCType(TypeUnsignedLong), 0)
		g.emit(Quad{Op: IRLabelAddr, Dst: slot, Extra: nestPadLabel + label})
	}
	g.noteStack()
}

// targets returns the labels that functions in this one go to.
func (in *nestInfo) targets() []string {
	return slices.Sorted(maps.Keys(in.labels))
}

func (g *irGen) nestTargets() []string {
	if g.nest == nil {
		return nil
	}
	return g.nest.targets()
}

// noteStack keeps the stack pointer, which has changed, for the landing pads.
func (g *irGen) noteStack() {
	if g.nest != nil && len(g.nest.labels) > 0 {
		g.emit(Quad{Op: IRStackSave, Dst: g.stackSlot(len(g.vlas))})
	}
}

func (g *irGen) stackSlot(depth int) IRAddr {
	name := fmt.Sprintf("%s%d", nestSP, depth)
	if _, ok := g.locals[name]; !ok {
		g.addLocal(name, leafCType(TypeUnsignedLong), 0)
	}
	return IRAddr{Kind: AddrLocal, Name: name}
}

// leaveNest completes the function: it generates the landing pads, and keeps
// what the functions in it need to know.
func (g *irGen) leaveNest() {
	in := g.nest
	if in == nil {
		return
	}
	for _, label := range in.targets() {
		g.emitLabel(nestPadLabel + label)
		g.emit(Quad{Op: IRRestoreRegs, Src1: IRAddr{Kind: AddrLocal, Name: setjmpRegs}})
		g.emit(Quad{Op: IRStackRestore, Src1: g.stackSlot(len(g.labelVLAs[label]))})
		g.emitJump("user_" + label)
	}
	in.locals, in.statics = make(map[string]localInfo), g.staticLocals
	if in.parent != nil {
		maps.Copy(in.locals, in.parent.locals)
	}
	for name := range in.vars { // and not the compiler's own, which each function has
		if li, ok := g.locals[name]; ok {
			in.locals[name] = li
		}
	}
	for _, c := range in.children {
		// One that is called at the start or the end of the program, or used
		// in a way that the compiler does not see.
		if a := c.attrs; a != nil && (a.Used || a.InitArray != "" || a.FiniArray != "") {
			g.nestUsed = append(g.nestUsed, c)
			g.addFuncPointer(a.InitArray, c.name)
			g.addFuncPointer(a.FiniArray, c.name)
		}
	}
}

// genNonlocalGoto generates the goto to name if that is a label of an enclosing
// function, and reports whether it is.
func (g *irGen) genNonlocalGoto(name string) bool {
	if g.nest == nil || g.nest.outer[name] == nil {
		return false
	}
	g.emit(Quad{Op: IRNonlocalGoto, Extra: name})
	return true
}

// labelFunc returns the function that has the label name: the current one or one
// around it.
func (g *irGen) labelFunc(name string) string {
	if g.nest != nil && g.nest.outer[name] != nil {
		return g.nest.outer[name].name
	}
	return g.currentFuncName
}

// labelsFunc returns the function that has both labels, whose distance is
// wanted.
func (g *irGen) labelsFunc(a, b string) string {
	fn := g.labelFunc(a)
	if fn != g.labelFunc(b) {
		panic(layoutError{err: fmt.Errorf("the distance of the labels %s and %s of two functions is not supported", sourceName(a), sourceName(b))})
	}
	return fn
}

// ── chains and trampolines ───────────────────────────────────────────────────

func (in *nestInfo) depth() int {
	n := 0
	for ; in.parent != nil; in = in.parent {
		n++
	}
	return n
}

// ownerOf returns the innermost function from in outwards with a slot for the
// variable name.
func (in *nestInfo) ownerOf(name string) *nestInfo {
	for ; in != nil; in = in.parent {
		if in.fn != nil && in.fn.has(name) {
			return in
		}
	}
	return nil
}

func (fn *IRFunc) has(name string) bool {
	return slices.Contains(fn.Params, name) || slices.ContainsFunc(fn.Locals, func(l IRLocal) bool { return l.Name == name })
}

// linkNests finds the nested functions of p that need a chain, gives them the
// slot for it, and the functions around them the trampolines that are used.
func linkNests(p *IRProgram) {
	var fns []*IRFunc
	byName := make(map[string]*nestInfo)
	for _, fn := range p.Funcs {
		if fn.nest != nil {
			fns = append(fns, fn)
			byName[fn.Name] = fn.nest
		}
	}
	if len(fns) == 0 {
		return
	}
	const none = 1 << 30
	need := make(map[*nestInfo]int)          // the depth of the outermost frame that the function uses
	calls := make(map[*nestInfo][]*nestInfo) // the nested functions that it calls or takes the address of
	addressed := make(map[*nestInfo]bool)
	for _, fn := range fns {
		in := fn.nest
		need[in] = none
		uses := func(o *nestInfo) {
			if o != nil && o != in {
				need[in] = min(need[in], o.depth())
			}
		}
		own := make(map[string]bool)
		for _, name := range fn.Params {
			own[name] = true
		}
		for _, l := range fn.Locals {
			own[l.Name] = true
		}
		for _, q := range fn.Quads {
			for _, a := range [...]IRAddr{q.Dst, q.Src1, q.Src2} {
				if a.Kind == AddrLocal && !own[a.Name] {
					uses(in.ownerOf(a.Name))
				}
			}
			switch q.Op {
			case IRNonlocalGoto:
				uses(in.outer[q.Extra])
			case IRCall, IRFuncAddr:
				if to := byName[q.Extra]; to != nil && to.parent != nil && !q.Quiet {
					calls[in] = append(calls[in], to)
					addressed[to] = addressed[to] || q.Op == IRFuncAddr
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		lower := func(in *nestInfo, depth int) {
			if depth < in.depth() && depth < need[in] {
				need[in], changed = depth, true
			}
		}
		for _, fn := range fns {
			in := fn.nest
			for _, to := range calls[in] {
				if need[to] != none {
					lower(in, to.parent.depth())
				}
			}
			if in.parent != nil && need[in] < in.parent.depth() {
				lower(in.parent, need[in])
			}
		}
	}
	for _, fn := range fns {
		in := fn.nest
		if need[in] == none {
			continue
		}
		in.chained = true
		fn.Locals = append(fn.Locals, IRLocal{Name: nestChain, Type: TypeUnsignedLong, Size: 8, Align: 8})
		if addressed[in] {
			if targetSystem.noTrampolines {
				// A trampoline is code on the stack, and the stack of a program
				// for macOS is never executable.
				panic(layoutError{err: fmt.Errorf("the address of the nested function %s is taken, which is not supported for macOS: "+
					"it uses a variable of the function around it, and is reached through code on the stack, which macOS does not run", sourceName(fn.Name))})
			}
			in.parent.fn.addTrampoline(in)
			p.ExecStack = true
		}
	}
}

// addTrampoline makes fn write the trampoline of the function in when it is
// entered.
func (fn *IRFunc) addTrampoline(in *nestInfo) {
	slot := IRAddr{Kind: AddrLocal, Name: nestTramp + in.fn.Name}
	temp := func(what string) IRAddr { return IRAddr{Kind: AddrTemp, Name: "#t" + what + "." + in.fn.Name} }
	begin, end := temp("begin"), temp("end")
	fn.Locals = append(fn.Locals, IRLocal{Name: slot.Name, Type: TypeIntArray, Size: trampSize, Align: 8, Inline: true})
	code := []Quad{
		{Op: IRTrampoline, Dst: slot, Extra: in.fn.Name},
		{Op: IRGetAddr, Dst: begin, Src1: slot},
		{Op: IRAdd, Dst: end, Src1: begin, Src2: constAddr(trampSize)},
		{Op: IRParam, Src1: begin},
		{Op: IRParam, Src1: end},
		{Op: IRCall, Extra: cacheNames[0], Src1: constAddr(2), Dst: temp("done"), TypeHint: TypeVoid},
	}
	fn.Quads = slices.Insert(fn.Quads, 1, code...) // behind IREnter
	for i := range fn.Locals {
		if l := &fn.Locals[i]; l.Dies > 0 {
			l.Born, l.Dies = l.Born+len(code), l.Dies+len(code)
		}
	}
}

// noteStackFlags returns the flags of the section .note.GNU-stack for p.
func noteStackFlags(p *IRProgram) uint64 {
	if p.ExecStack {
		return uint64(elf.SHF_EXECINSTR)
	}
	return 0
}

// ── the back end ─────────────────────────────────────────────────────────────

// frameOf returns the frame of the function in, laid out.
func (g *elfGen) frameOf(in *nestInfo) *frame {
	if in.fn == g.fn {
		return g.fr
	}
	f := g.outerFrames[in.fn]
	if f == nil {
		f = buildFrame(in.fn)
		if g.outerFrames == nil {
			g.outerFrames = make(map[*IRFunc]*frame)
		}
		g.outerFrames[in.fn] = f
	}
	return f
}

// frameOfNest loads the frame base of the function to, the current one or one
// around it, into rd. It may use X17.
func (g *elfGen) frameOfNest(to *nestInfo, rd int) {
	in := g.fn.nest
	if in == to {
		g.cb.emit(encADDimm(rd, regFP, 0))
		return
	}
	g.loadMem(TypeLong, rd, g.frameBase(), g.fr.offsets[nestChain])
	for in = in.parent; in != to; in = in.parent {
		g.loadMem(TypeLong, rd, rd, g.frameOf(in).offsets[nestChain])
	}
}

// outerFrame returns the enclosing function that has the variable name, and its
// frame.
func (g *elfGen) outerFrame(name string) (*nestInfo, *frame) {
	if g.fn.nest != nil {
		for in := g.fn.nest.parent; in != nil; in = in.parent {
			if f := g.frameOf(in); f.has(name) {
				return in, f
			}
		}
	}
	return nil, nil
}

func (f *frame) has(name string) bool { _, ok := f.offsets[name]; return ok }

// nestOf returns the nestInfo of the nested function name if it needs a chain.
func (g *elfGen) nestOf(name string) *nestInfo {
	for in := g.fn.nest; in != nil; in = in.parent {
		for _, c := range in.children {
			if c.chained && c.fn.Name == name {
				return c
			}
		}
	}
	return nil
}

// emitChain loads the chain register for a call of the function name, if that needs it.
func (g *elfGen) emitChain(name string) {
	if to := g.nestOf(name); to != nil {
		g.frameOfNest(to.parent, chainReg())
	}
}

// nestAddr loads the address of the trampoline of the function name into rd, and
// reports whether it has one.
func (g *elfGen) nestAddr(name string, rd int) bool {
	to := g.nestOf(name)
	if to == nil {
		return false
	}
	g.frameOfNest(to.parent, rd)
	g.addImm(rd, rd, g.frameOf(to.parent).offsets[nestTramp+name])
	return true
}

// emitTrampoline writes the trampoline of the nested function q.Extra:
//
//	bti c
//	ldr x17, 16
//	ldr x18, 24
//	br x17
//	.quad function, frame base
func (g *elfGen) emitTrampoline(q Quad) {
	ldrLiteral := func(rt, words int) uint32 { return 0x58000000 | uint32(words)<<5 | reg(rt) }
	code := [4]uint32{0xD503245F, ldrLiteral(regX17, 3), ldrLiteral(chainReg(), 4), encBR(regX17)}
	g.aggregateBase(q.Dst, regX9)
	for i := 0; i < 4; i += 2 {
		g.cb.emitMOVimm(regX0, int64(uint64(code[i])|uint64(code[i+1])<<32))
		g.cb.emit(encSTRuoff(regX0, regX9, 4*i))
	}
	g.cb.emitAddr(regX0, addrOfFunc, funcLabel(q.Extra))
	g.cb.emit(encSTRuoff(regX0, regX9, 16))
	g.cb.emit(encSTRuoff(regFP, regX9, 24))
}

// emitNonlocalGoto jumps to the landing pad of the label q.Extra.
func (g *elfGen) emitNonlocalGoto(q Quad) {
	to := g.fn.nest.outer[q.Extra]
	g.frameOfNest(to, regX9)
	g.loadMem(TypeLong, regX16, regX9, g.frameOf(to).offsets[nestPad+q.Extra])
	g.cb.emit(encADDimm(regFP, regX9, 0))
	g.cb.emit(encBR(regX16))
}

// labelOf returns the code label of the user label whose IR label is extra: one
// of this function or of one around it.
func (g *elfGen) labelOf(extra string) string {
	if in := g.fn.nest; in != nil {
		if to := in.outer[strings.TrimPrefix(extra, "user_")]; to != nil {
			if to.fn.SectionName != g.fn.SectionName {
				panic(encError("the address of a label of the enclosing function, which is in another section"))
			}
			return codeLabel(to.fn.Name, extra)
		}
	}
	return g.irLabel(extra)
}
