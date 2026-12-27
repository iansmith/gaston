package main

import (
	"math/bits"
	"os"
	"slices"
	"strings"
)

// frameshare.go — objects of the frame that are never needed at the same time
// share their storage.
//
// Two kinds of object of the compiler's own share, and of the program's
// variables those that share under gcc -O0.
//
// The one-word temporaries (AddrTemp) are read and written by name only, so
// where each is needed follows from the quads: tempLives computes, over the
// real control flow of the function, at which quads a temporary holds a value
// that may still be read. A computed goto may go to every label the program
// wrote, and a parameter of a call is read where the call is, as both back
// ends do it.
//
// The struct and 128-bit temporaries and the compound literals are used
// through pointers as well, which the quads do not follow. For those the IR
// generator says where they end (IRLocal.Born, IRLocal.Dies), by the rule of
// the language: the value of an expression is gone when the statement around
// it ends (C11 6.2.4p8), a compound literal when its block ends (6.5.2.5p5).
// Statements inside a statement expression do not count: everything in one
// lasts as long as the statement around it. A compound literal lasts until
// the end of the block in braces around it. Both are longer than C asks. One that is in no such block, or is
// mentioned outside the quads it was given, shares nothing.
//
// A variable of the program lasts as long as its block (6.2.4p6), but a
// program with a pointer to one that is gone may work by luck, and should
// have the luck it has with gcc. So the rule is gcc's without optimization
// (defer_stack_allocation in cfgexpand.c): a variable of 32 bytes or more in
// a block inside the function's outermost one shares with variables of
// blocks that are neither inside its block nor around it, and with nothing
// else: these have a pool of their own. Smaller variables, parameters and
// everything in the outermost block keep storage of their own.
//
// Each of these lives is then widened to one unbroken range of quads, and
// two objects whose ranges have a quad in common never overlap in the frame
// (placeLives). The range of quads is a superset of where the object is
// needed, so nothing more is to prove about loops and jumps: what is needed
// around a backward jump is needed, by the data flow, at every quad of the
// loop.
//
// A function that calls setjmp, vfork or anything else that returns twice
// shares nothing: its second return continues with values from before the
// first, whatever has run since.

// ── IR generation: where the temporaries with an address end ────────────────

// slotLives are the locals whose storage may be shared, as indexes into
// fn.Locals: those of the open statements, and those of the open blocks in
// braces. held counts the open statement expressions.
type slotLives struct {
	stmt, block []int
	held        int
}

// bornNow notes that the local just added, with the address addr, ends with
// the innermost scope of stack.
func (g *irGen) bornNow(stack *[]int, addr IRAddr) IRAddr {
	*stack = append(*stack, len(g.fn.Locals)-1)
	return addr
}

// sharedVarSize is the size from which a variable of an inner block shares
// its storage, as in gcc.
const sharedVarSize = 32

// bornInBlock notes that the variable just added ends with the block in
// braces around it, if it is one of those that share.
func (g *irGen) bornInBlock() {
	if loc := &g.fn.Locals[len(g.fn.Locals)-1]; loc.Size >= sharedVarSize {
		g.lives.block = append(g.lives.block, len(g.fn.Locals)-1)
	}
}

// beginLives opens a scope of stack and endLives closes it, after which the
// locals noted in between are no longer used. Inside a statement expression
// neither does anything, so that those locals end with the scope around it:
// longer than C asks for what its inner statements leave behind.
func (g *irGen) beginLives(stack *[]int) (st *[]int, mark, start int) {
	if g.lives.held > 0 {
		return nil, 0, 0
	}
	return stack, len(*stack), len(g.fn.Quads)
}

func (g *irGen) endLives(stack *[]int, mark, start int) {
	if stack == nil {
		return
	}
	for _, i := range (*stack)[mark:] {
		g.fn.Locals[i].Born, g.fn.Locals[i].Dies = start, len(g.fn.Quads)
	}
	*stack = (*stack)[:mark]
}

// returnsTwice reports whether a call of the function name may return a
// second time: the functions gcc knows by name, and those declared with the
// attribute returns_twice.
func (g *irGen) returnsTwice(name string) bool {
	if a := g.prog.SymAttrs[name]; a != nil && a.ReturnsTwice {
		return true
	}
	switch name {
	case "savectx", "vfork", "getcontext", "__builtin_setjmp":
		return true
	}
	bare := strings.TrimPrefix(strings.TrimPrefix(name, "_"), "_") // as gcc: one or two
	return bare == "setjmp" || bare == "sigsetjmp"
}

// ── what a quad reads and writes ────────────────────────────────────────────

// refs returns the operands a quad reads, and the one it writes without
// reading it. An operand that is read and written is among those read, and
// so is every operand of an opcode that is not listed here: known is false
// for those, which TestQuadRefs does not let happen.
func (q Quad) refs() (reads [3]IRAddr, write IRAddr, known bool) {
	switch q.Op {
	case IRAdd, IRSub, IRMul, IRDiv, IRMod, IRBitAnd, IRBitOr, IRBitXor, IRBitNot, IRShl, IRShr,
		IRCopy, IRGetAddr, IRAddrOf, IRLabelAddr, IRFrameAddr, IRStrAddr, IRFuncAddr,
		IRLt, IRLe, IRGt, IRGe, IREq, IRNe, IRUDiv, IRUMod, IRUShr, IRULt, IRULe, IRUGt, IRUGe,
		IRFAdd, IRFSub, IRFMul, IRFDiv, IRFNeg, IRFCopy, IRFLt, IRFLe, IRFGt, IRFGe, IRFEq, IRFNe,
		IRIntToDouble, IRUintToDouble, IRDoubleToInt, IRFloorToInt, IRCeilToInt, IRFRound,
		IRFieldLoad, IRFFieldLoad, IRSignExtend, IRZeroExtend,
		IRAtomicLoad, IRAtomicRMW, IRCLZ, IRCTZ, IRPopcount, IRFfs, IRBswap,
		IR128Add, IR128Sub, IR128Mul, IR128And, IR128Or, IR128Xor, IR128Neg, IR128Shl, IR128LShr, IR128AShr,
		IR128Eq, IR128Ne, IR128ULt, IR128ULe, IR128UGt, IR128UGe, IR128SLt, IR128SLe, IR128SGt, IR128SGe,
		IR128Copy, IR128FromI64, IR128FromU64, IR64From128, IRI128ToFP, IRU128ToFP, IRFPTo128,
		IRAllocaAlloc, IRStackSave, IRFIsNaN, IRFBits, IRFCopySign, IRFAbs, IRFMaxNum,
		IRVAStart, IRFMA, IRRegStore:
		return [3]IRAddr{q.Src1, q.Src2}, q.Dst, true

	case IRCall, IRFuncPtrCall, IRVAArg, IRSimd:
		if q.TypeHint != TypeStruct {
			return [3]IRAddr{q.Src1, q.Src2}, q.Dst, true
		}
		// A struct result goes to Src2, and Dst is not written.
		known = true

	case IRParam, IRFParam, IRReturn, IRJumpT, IRJumpF, IRIndirectJump, IRStackRestore,
		IRSaveRegs, IRRestoreRegs, IRLongjmp, IRRegLoad, IRVecLoad, IRVecStore:
		return [3]IRAddr{q.Src1}, IRAddr{}, true

	case IRLabel, IRJump, IRNonlocalGoto, IREnter, IRTrap, IRBarrier, IRAsm:
		return reads, write, true

	case IRFieldStore, IRFFieldStore, IRStructCopy, IRTrampoline, IRAtomicStore, IRAtomicCAS:
		// Dst is an address that is read, or is read before it is written.
		known = true
	}
	return [3]IRAddr{q.Src1, q.Src2, q.Dst}, IRAddr{}, known
}

// eachRef calls f for every quad of fn with the operands it reads and the one
// it writes. The parameters of a call are read by the quad of the call, where
// the back ends load them (pendingParams), as well as by their own.
func eachRef(fn *IRFunc, f func(i int, reads []IRAddr, write IRAddr)) {
	var pending, all []IRAddr
	for i, q := range fn.Quads {
		reads, write, _ := q.refs()
		all = append(all[:0], reads[:]...)
		switch q.Op {
		case IRParam, IRFParam:
			pending = append(pending, q.Src1)
		case IRCall, IRFuncPtrCall, IRFMA, IRSimd:
			all = append(all, pending...)
			pending = pending[:0]
		}
		f(i, all, write)
	}
}

// ── where the one-word temporaries are needed ───────────────────────────────

// life says that an object of the frame is needed at the quads from..to, both
// included, and at no other.
type life struct {
	name        string
	from, to    int
	size, align int
	pool        int // lives of different pools share nothing
}

// The pools.
const (
	poolTemps = iota // what the compiler made
	poolVars         // variables of the program
	npools
)

// tempUse is what the quads say of one temporary.
type tempUse struct {
	first, last int  // the quads that mention it
	block       int  // the block of all of them, -1 if there are several
	exposed     bool // read in some block before that block writes it
	pinned      bool // its address is taken
	global      int  // its number among those the data flow follows
}

// tempLives returns the life of every temporary of fn that may share its
// storage; a temporary whose address is taken is left out.
func tempLives(fn *IRFunc) []life {
	n := len(fn.Quads)
	if n == 0 {
		return nil
	}

	// Blocks: a label begins one, and so does the quad after a jump.
	blockOf := make([]int32, n)
	var starts []int
	labels := map[string]int{} // label → its block
	for i, q := range fn.Quads {
		leader := i == 0 || q.Op == IRLabel
		if i > 0 {
			switch fn.Quads[i-1].Op {
			case IRJump, IRJumpT, IRJumpF, IRIndirectJump, IRReturn:
				leader = true
			case IRAsm:
				leader = leader || len(fn.Quads[i-1].asmStubs()) > 0
			}
		}
		if leader {
			starts = append(starts, i)
		}
		blockOf[i] = int32(len(starts) - 1)
		if q.Op == IRLabel {
			labels[q.Extra] = len(starts) - 1
		}
	}
	nblocks := len(starts)
	end := func(b int) int { // the last quad of block b
		if b+1 < nblocks {
			return starts[b+1] - 1
		}
		return n - 1
	}

	// What the quads say of each temporary. One that is written before it is
	// read, in the only block that mentions it, is needed between its first
	// and its last mention and nowhere else: whichever way that block is
	// entered again, it is written first.
	uses := map[string]*tempUse{}
	var names []string // in order of first mention
	written := map[string]int{}
	note := func(i int, a IRAddr, read bool) {
		if a.Kind != AddrTemp {
			return
		}
		b := int(blockOf[i])
		u := uses[a.Name]
		if u == nil {
			u = &tempUse{first: i, block: b, global: -1}
			uses[a.Name] = u
			names = append(names, a.Name)
		}
		u.last = i
		if u.block != b {
			u.block = -1
		}
		if at, ok := written[a.Name]; read && (!ok || int(blockOf[at]) != b) {
			u.exposed = true
		}
		if !read {
			written[a.Name] = i
		}
	}
	eachRef(fn, func(i int, reads []IRAddr, write IRAddr) {
		for _, a := range reads {
			note(i, a, true)
		}
		note(i, write, false)
		if q := fn.Quads[i]; q.Op == IRAddrOf && q.Src1.Kind == AddrTemp {
			uses[q.Src1.Name].pinned = true
		}
	})
	nglobal := 0
	for _, name := range names {
		if u := uses[name]; !u.pinned && (u.block < 0 || u.exposed) {
			u.global = nglobal
			nglobal++
		}
	}

	if nglobal > 0 {
		flowLives(fn, uses, starts, blockOf, labels, nglobal, end)
	}

	lives := make([]life, 0, len(names))
	for _, name := range names {
		if u := uses[name]; !u.pinned {
			lives = append(lives, life{name: name, from: u.first, to: u.last, size: 8, align: 8})
		}
	}
	return lives
}

// flowLives widens first..last of the temporaries with a number to every quad
// at which they hold a value that may still be read: the solution of the
// usual equations, in(b) = gen(b) ∪ (out(b) − kill(b)), out(b) = ∪ in(s) over
// the successors s of b.
func flowLives(fn *IRFunc, uses map[string]*tempUse, starts []int, blockOf []int32, labels map[string]int, nglobal int, end func(int) int) {
	nblocks, words := len(starts), (nglobal+63)/64
	gen := make([]uint64, nblocks*words)
	kill := make([]uint64, nblocks*words)
	in := make([]uint64, nblocks*words)
	set := func(sets []uint64, b, v int) { sets[b*words+v/64] |= 1 << (v % 64) }
	has := func(sets []uint64, b, v int) bool { return sets[b*words+v/64]&(1<<(v%64)) != 0 }
	number := func(a IRAddr) int {
		if a.Kind == AddrTemp {
			return uses[a.Name].global
		}
		return -1
	}
	eachRef(fn, func(i int, reads []IRAddr, write IRAddr) {
		b := int(blockOf[i])
		for _, a := range reads {
			if v := number(a); v >= 0 && !has(kill, b, v) {
				set(gen, b, v)
			}
		}
		if v := number(write); v >= 0 {
			set(kill, b, v)
		}
	})

	// A computed goto may go to every label of the program's own.
	var userBlocks []int
	isUser := make([]bool, nblocks)
	for label, b := range labels {
		if strings.HasPrefix(label, "user_") && !isUser[b] {
			isUser[b] = true
			userBlocks = append(userBlocks, b)
		}
	}
	anyUser := make([]uint64, words) // ∪ in(b) over those

	// out computes out(b) into dst.
	out := func(dst []uint64, b int) {
		clear(dst)
		join := func(s int) {
			for w := range dst {
				dst[w] |= in[s*words+w]
			}
		}
		last := fn.Quads[end(b)]
		switch last.Op {
		case IRReturn:
			return
		case IRIndirectJump:
			copy(dst, anyUser)
			return
		case IRJump, IRJumpT, IRJumpF:
			if s, ok := labels[last.Extra]; ok {
				join(s)
			}
			if last.Op == IRJump {
				return
			}
		case IRAsm:
			for _, label := range last.asmStubs() {
				if s, ok := labels[label]; ok {
					join(s)
				}
			}
		}
		if b+1 < nblocks {
			join(b + 1)
		}
	}
	live := make([]uint64, words)
	for changed := true; changed; {
		changed = false
		for b := nblocks - 1; b >= 0; b-- {
			out(live, b)
			for w := range live {
				v := gen[b*words+w] | live[w]&^kill[b*words+w]
				if v != in[b*words+w] {
					in[b*words+w] = v
					changed = true
				}
				if isUser[b] {
					anyUser[w] |= v
				}
			}
		}
	}

	// Needed on entry to a block: from its first quad. Needed on leaving it:
	// up to its last.
	byNumber := make([]*tempUse, nglobal)
	for _, u := range uses {
		if u.global >= 0 {
			byNumber[u.global] = u
		}
	}
	widen := func(set []uint64, quad int) {
		for w, word := range set {
			for ; word != 0; word &= word - 1 {
				u := byNumber[w*64+bits.TrailingZeros64(word)]
				u.first, u.last = min(u.first, quad), max(u.last, quad)
			}
		}
	}
	for b := range nblocks {
		widen(in[b*words:(b+1)*words], starts[b])
		out(live, b)
		widen(live, end(b))
	}
}

// ── the lives of a function, and their places ───────────────────────────────

// sharedLives returns the lives of the objects of fn's frame that may share
// storage, nil if none may.
func sharedLives(fn *IRFunc) []life {
	if fn.ReturnsTwice {
		return nil
	}
	lives := tempLives(fn)

	// The locals that the IR generator gave an end, unless a quad outside
	// that range mentions one: then something is not as frameshare.go
	// thinks, and it shares nothing.
	bounded := map[string]int{} // name → index in fn.Locals
	for i, loc := range fn.Locals {
		if loc.Dies > 0 && !loc.IsVLA {
			bounded[loc.Name] = i
		}
	}
	if len(bounded) > 0 {
		check := func(i int, a IRAddr) {
			if a.Kind != AddrLocal {
				return
			}
			if l, ok := bounded[a.Name]; ok && (i < fn.Locals[l].Born || i >= fn.Locals[l].Dies) {
				delete(bounded, a.Name)
			}
		}
		eachRef(fn, func(i int, reads []IRAddr, write IRAddr) {
			for _, a := range reads {
				check(i, a)
			}
			check(i, write)
		})
	}
	for _, loc := range fn.Locals {
		if _, ok := bounded[loc.Name]; ok && loc.Dies > loc.Born {
			l := life{
				name: loc.Name, from: loc.Born, to: loc.Dies - 1,
				size: alignUp(loc.Size, 8), align: max(loc.Align, 8),
			}
			if !strings.HasPrefix(loc.Name, "#") {
				l.pool = poolVars
			}
			lives = append(lives, l)
		}
	}
	return lives
}

// placeLives gives each life an offset at or after base, so that two lives
// with a quad in common do not overlap, nor two of different pools, and
// returns the offsets by name and the end of the storage used.
func placeLives(lives []life, base int) (offsets map[string]int, top int) {
	offsets = make(map[string]int, len(lives))
	for pool := range npools {
		base = placePool(lives, pool, base, offsets)
	}
	return offsets, base
}

// placePool places the lives of one pool: each goes to the lowest offset that
// is free while it lasts, in the order in which they begin.
func placePool(lives []life, pool, base int, offsets map[string]int) (top int) {
	type placed struct{ off, size, to int }
	var order []int
	for i, l := range lives {
		if l.pool == pool {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return lives[a].from - lives[b].from })

	var active []placed // by offset
	top = base
	for _, i := range order {
		l := lives[i]
		// Those that ended before this one begins are gone.
		active = slices.DeleteFunc(active, func(p placed) bool { return p.to < l.from })
		off, at := alignUp(base, l.align), 0
		for ; at < len(active) && off+l.size > active[at].off; at++ {
			off = max(off, alignUp(active[at].off+active[at].size, l.align))
		}
		active = slices.Insert(active, at, placed{off, l.size, l.to})
		offsets[l.name] = off
		top = max(top, off+l.size)
	}
	return top
}

// ── checking the result while the program runs ──────────────────────────────

// frameCheck makes the ELF back end prove the lives of the temporaries on
// every run of the compiled program: each temporary that shares storage gets
// a second slot that is its own, every write goes to both, and every read
// compares the two and stops the program (BRK #2001) if they differ, which
// they do exactly when something else was written to the shared slot while
// the temporary was needed. It is for the tests and for finding a fault:
// GASTON_FRAMECHECK=1.
var frameCheck = os.Getenv("GASTON_FRAMECHECK") != ""

// brkFrameCheck is the instruction that stops the program.
const brkFrameCheck = 0xD4200000 | 2001<<5

// addShadows gives every temporary among lives its second slot, from offset
// on, and returns the end of them.
func (f *frame) addShadows(lives []life, offset int) int {
	f.shadow = make(map[string]int, len(lives))
	for _, l := range lives {
		if strings.HasPrefix(l.name, "#t") {
			f.shadow[l.name] = offset
			offset += 8
		}
	}
	return offset
}

// shadowOf returns the offset of the second slot of addr, if it has one.
func (g *elfGen) shadowOf(addr IRAddr) (off int, ok bool) {
	if addr.Kind != AddrTemp || g.fr.shadow == nil {
		return 0, false
	}
	off, ok = g.fr.shadow[addr.Name]
	return off, ok
}

// checkShadow emits the comparison of register r, which was just loaded from
// the shared slot of addr, with the second slot. It uses X14 and X15, which
// hold nothing but the operands of asm statements in a function body; while
// those are being loaded it uses X17.
func (g *elfGen) checkShadow(addr IRAddr, r int, fp bool) {
	off, ok := g.shadowOf(addr)
	if !ok {
		return
	}
	x14, tmp := 14, 15
	if g.asmLoad {
		tmp = 17
	}
	g.loadMem(TypeLong, tmp, g.frameBase(), off)
	if fp {
		g.cb.emit(encFMOVtoGP(x14, r))
		r = x14
	}
	g.cb.emit(encEOR(tmp, tmp, r))
	g.cb.emit(0xB4000040 | uint32(tmp)) // CBZ, over the next instruction
	g.cb.emit(brkFrameCheck)
}
