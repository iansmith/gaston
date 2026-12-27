package main

import (
	"errors"
	"fmt"
	"io"
)

// probe_code_test.go: the code generator of the probe. It has the part of the IR
// that the tests need: integers up to 64 bits, addition, calls, jumps, loads and
// stores, addresses, a thread-local access in each model, and asm statements.
// Every value lives in the frame.

type probeCodeArch struct{}

var errProbeText = errors.New("the probe has no assembly text")

func (probeCodeArch) checkText(*IRProgram) error          { return errProbeText }
func (probeCodeArch) genText(*IRProgram, io.Writer) error { return errProbeText }

// vectorText: vectors of 32 bytes can be added, whatever is in them, and nothing
// else is done with vectors.
func (probeCodeArch) vectorText(op string, elem TypeKind, bytes int) (string, int) {
	if op != "+" || bytes < 32 || isFPType(elem) {
		return "", 0
	}
	size, _ := scalarSize(elem)
	return fmt.Sprintf("probe.vadd%d", size), 32
}

type probeGen struct {
	*probeCode
	in      *codeInput
	fn      *IRFunc
	globals map[string]IRGlobal
	slots   map[string]probeSlot
	frame   int
	params  []IRAddr
	errs    []error
}

type probeSlot struct {
	off  int // below the frame pointer
	kind TypeKind
}

func (probeCodeArch) genCode(in *codeInput) (*codeResult, error) {
	g := &probeGen{probeCode: newProbeCode(), in: in, globals: map[string]IRGlobal{}}
	for _, gl := range in.irp.Globals {
		g.globals[gl.Name] = gl
	}
	for _, fn := range in.funcs {
		g.function(fn)
		if len(g.errs) > 0 {
			return nil, fmt.Errorf("function '%s': %w", fn.Name, g.errs[0])
		}
	}
	return g.result()
}

func (g *probeGen) fail(format string, args ...any) {
	g.errs = append(g.errs, fmt.Errorf("the probe has no "+format, args...))
}

func (g *probeGen) function(fn *IRFunc) {
	g.fn, g.slots, g.frame, g.params = fn, map[string]probeSlot{}, 0, nil
	if fn.IsVariadic || fn.HasVLA || fn.nest != nil || len(fn.Params) > 4 {
		g.fail("function of this kind")
		return
	}
	if fn.Align > funcAlign { // an alignment that the source asks for
		g.align = max(g.align, uint64(fn.Align))
		g.items = append(g.items, probeItem{align: uint64(fn.Align)})
	}
	slot := func(name string, kind TypeKind, size, align int) {
		g.frame = alignUp(g.frame+size, max(align, 1))
		g.slots[name] = probeSlot{g.frame, kind}
	}
	for i, p := range fn.Params {
		slot(p, fn.ParamType[i], 8, 8)
	}
	for _, l := range fn.Locals {
		if l.Inline {
			g.fail("aggregate '%s' in a frame", l.Name)
			return
		}
		slot(l.Name, l.Type, l.Size, l.Align)
	}
	for _, q := range fn.Quads {
		if _, ok := g.slots[q.Dst.Name]; q.Dst.Kind == AddrTemp && !ok {
			slot(q.Dst.Name, TypeLong, 8, 8)
		}
	}
	g.frame = alignUp(g.frame, 16)

	g.label(funcLabel(fn.Name))
	g.add(probeInsn{op: opPush, a: probeFP})
	g.add(probeInsn{op: opMov, a: probeFP, b: probeSP})
	g.add(probeInsn{op: opAddi, a: probeSP, n: int64(-g.frame)})
	for i, p := range fn.Params {
		g.store(1+i, IRAddr{Kind: AddrLocal, Name: p})
	}
	for i := range fn.Quads {
		g.quad(&fn.Quads[i])
	}
	g.leave() // where control only comes if there is no return
	g.ends[funcLabel(fn.Name)] = len(g.items)
}

func (g *probeGen) leave() {
	g.add(probeInsn{op: opMov, a: probeSP, b: probeFP})
	g.add(probeInsn{op: opPop, a: probeFP})
	g.add(probeInsn{op: opRet})
}

// thread puts the address of a thread-local object into r5. The general model
// changes r0 and r1.
func (g *probeGen) thread(name string) {
	switch g.in.refs.threadModel(name) {
	case tlsLocalExec:
		g.add(probeInsn{op: opRdtp, a: 5})
		g.refer(probeInsn{op: opAddi, a: 5}, rProbeTPOff32, 0, refThread, name)
	case tlsInitialExec:
		g.add(probeInsn{op: opRdtp, a: 5})
		g.refer(probeInsn{op: opAddtp, a: 5}, rProbeGOTTPOff, -4, refThread, name)
	default:
		g.refer(probeInsn{op: opTlsgd, a: 1}, rProbeTLSGD, -4, refThread, name)
		g.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, "__tls_get_addr")
		g.add(probeInsn{op: opMov, a: 5, b: 0})
	}
}

// address puts the address of a variable into r5.
func (g *probeGen) address(a IRAddr) {
	gl, global := g.globals[a.Name]
	switch {
	case a.Kind != AddrGlobal:
		s, ok := g.slots[a.Name]
		if !ok {
			g.fail("storage for '%s'", a.Name)
		}
		g.add(probeInsn{op: opMov, a: 5, b: probeFP})
		g.add(probeInsn{op: opAddi, a: 5, n: int64(-s.off)})
	case !global:
		g.fail("variable '%s'", a.Name)
	case gl.IsThread:
		g.thread(a.Name)
	case g.in.refs.bindsHere(a.Name, false):
		g.refer(probeInsn{op: opLea, a: 5}, rProbePC32, -4, refVar, a.Name)
	default:
		g.refer(probeInsn{op: opLdg, a: 5}, rProbeGOTPC32, -4, refVar, a.Name)
	}
}

func (g *probeGen) size(kind TypeKind) byte {
	n, err := probeSize(kind)
	if err != nil {
		g.errs = append(g.errs, err)
	}
	return n
}

// access is a load, or a store, of a variable. It may use r5, and for a
// thread-local one r0 and r1, which a store saves.
func (g *probeGen) access(op byte, reg int, a IRAddr) {
	if a.Kind != AddrGlobal {
		s, ok := g.slots[a.Name]
		if !ok {
			g.fail("storage for '%s'", a.Name)
		}
		g.add(probeInsn{op: op + g.size(s.kind)&^(op>>1&4), a: reg, b: probeFP, n: int64(-s.off)})
		return
	}
	gl := g.globals[a.Name]
	size := g.size(gl.Type) &^ (op >> 1 & 4)
	if !gl.IsThread && g.in.refs.bindsHere(a.Name, false) {
		g.refer(probeInsn{op: op + 0x10 + size, a: reg}, rProbePC32, -4, refVar, a.Name)
		return
	}
	if op == opSt {
		g.add(probeInsn{op: opPush, a: reg})
	}
	g.address(a)
	if op == opSt {
		g.add(probeInsn{op: opPop, a: reg})
	}
	g.add(probeInsn{op: op + size, a: reg, b: 5})
}

func (g *probeGen) load(reg int, a IRAddr) {
	switch a.Kind {
	case AddrConst:
		op := byte(opMovi)
		if int64(a.IVal) == int64(int8(a.IVal)) {
			op = opMovi8
		} else if int64(a.IVal) != int64(int32(a.IVal)) {
			g.fail("constant of 64 bits (%d)", a.IVal)
		}
		g.add(probeInsn{op: op, a: reg, n: int64(a.IVal)})
	case AddrTemp, AddrLocal, AddrGlobal:
		g.access(opLd, reg, a)
	default:
		g.fail("operand of this kind (%v)", a)
	}
}

func (g *probeGen) store(reg int, a IRAddr) {
	if a.Kind != AddrNone {
		g.access(opSt, reg, a)
	}
}

// two loads the operands into r0 and r1.
func (g *probeGen) two(x, y IRAddr) {
	g.load(0, x)
	g.add(probeInsn{op: opPush})
	g.load(0, y)
	g.add(probeInsn{op: opMov, a: 1})
	g.add(probeInsn{op: opPop})
}

// extend extends r0 as an object of the type would be.
func (g *probeGen) extend(kind TypeKind) {
	if size, _ := scalarSize(kind); kind != TypeVoid && size < 8 {
		g.add(probeInsn{op: opExt, n: int64(g.size(kind))})
	}
}

func (g *probeGen) call(q *Quad) {
	if len(g.params) > 4 || q.TypeHint == TypeStruct || isFPType(q.TypeHint) {
		g.fail("call of this kind ('%s')", q.Extra)
		return
	}
	for _, p := range g.params {
		g.load(0, p)
		g.add(probeInsn{op: opPush})
	}
	if q.Op == IRFuncPtrCall {
		g.load(0, q.Src1)
	}
	for i := len(g.params); i > 0; i-- {
		g.add(probeInsn{op: opPop, a: i})
	}
	g.params = nil
	switch {
	case q.Op == IRFuncPtrCall:
		g.add(probeInsn{op: opCallr})
	case g.in.local[q.Extra]:
		g.jump(probeInsn{op: opCall}, funcLabel(q.Extra))
	default:
		g.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, q.Extra)
	}
	g.extend(q.TypeHint)
	g.store(0, q.Dst)
}

func (g *probeGen) quad(q *Quad) {
	label := codeLabel(g.fn.Name, q.Extra)
	switch q.Op {
	case IREnter:
	case IRLabel:
		g.label(label)
	case IRJump:
		g.jump(probeInsn{op: opJmp}, label)
	case IRJumpT, IRJumpF:
		g.load(0, q.Src1)
		op := map[IROpCode]byte{IRJumpT: opJnz, IRJumpF: opJz}[q.Op]
		g.jump(probeInsn{op: op}, label)
	case IRCopy:
		g.load(0, q.Src1)
		g.store(0, q.Dst)
	case IRAdd:
		g.two(q.Src1, q.Src2)
		g.add(probeInsn{op: opAdd, b: 1})
		g.extend(q.TypeHint)
		g.store(0, q.Dst)
	case IRSignExtend, IRZeroExtend:
		kinds := map[int][2]TypeKind{8: {TypeUnsignedChar, TypeSignedChar}, 16: {TypeUnsignedShort, TypeShort}, 32: {TypeUnsignedInt, TypeInt}}
		kind := kinds[q.Src2.IVal][0]
		if q.Op == IRSignExtend {
			kind = kinds[q.Src2.IVal][1]
		}
		g.load(0, q.Src1)
		g.extend(kind)
		g.store(0, q.Dst)
	case IRAddrOf, IRGetAddr:
		g.address(q.Src1)
		g.add(probeInsn{op: opPush, a: 5})
		g.add(probeInsn{op: opPop})
		g.store(0, q.Dst)
	case IRFuncAddr:
		if g.in.refs.bindsHere(q.Extra, true) {
			g.refer(probeInsn{op: opLea}, rProbePC32, -4, refFunc, q.Extra)
		} else {
			g.refer(probeInsn{op: opLdg}, rProbeGOTPC32, -4, refFunc, q.Extra)
		}
		g.store(0, q.Dst)
	case IRStrAddr:
		g.refer(probeInsn{op: opLea}, rProbePC32, -4, refString, q.Extra)
		g.store(0, q.Dst)
	case IRFieldLoad:
		g.load(0, q.Src1)
		g.add(probeInsn{op: opLd + g.size(q.TypeHint), n: int64(q.Src2.IVal)})
		g.store(0, q.Dst)
	case IRFieldStore:
		g.two(q.Dst, q.Src1)
		g.add(probeInsn{op: opSt + g.size(q.TypeHint)&3, a: 1, n: int64(q.Src2.IVal)})
	case IRParam:
		if q.TypeHint == TypeStruct {
			g.fail("struct as an argument")
		}
		g.params = append(g.params, q.Src1)
	case IRCall, IRFuncPtrCall:
		g.call(q)
	case IRReturn:
		if q.TypeHint == TypeStruct {
			g.fail("struct as a result")
		}
		if q.Src1.Kind != AddrNone {
			g.load(0, q.Src1)
		}
		g.leave()
	case IRRegLoad:
		g.load(q.Src2.IVal, q.Src1)
	case IRRegStore:
		g.store(q.Src2.IVal, q.Dst)
	case IRAsm:
		if q.Src2.IVal == 0 {
			g.items = append(g.items, probeItem{code: []byte(q.Extra)})
			return
		}
		section, text := g.fn.SectionName, g.in.irp.Asms[q.Src2.IVal-1]
		if section == "" {
			section = ".text"
		}
		g.items = append(g.items, probeItem{room: func(off uint64) int { return int(g.in.unit.statement(q, text, section, off)) }})
	default:
		g.fail("operation %d", q.Op)
	}
}
