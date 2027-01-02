package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// probe_isa_test.go: the instructions of the probe, a machine that exists only
// in tests and is unlike AArch64 on purpose (design/multiarch-plan.md, section
// 5.1). An instruction has 1 to 6 bytes and may begin at any address. The first
// byte says what it is; a field with a distance is its last 4 bytes, or its last
// one, and counts from the end of the instruction. There are 8 registers: r0 has
// a result, r1 to r4 arguments, r5 is free for whoever needs an address, r6 is
// the frame pointer and r7 the stack pointer.

const (
	probeFP = 6
	probeSP = 7
)

// probeForm is the shape of the operands, which follow the first byte.
type probeForm int

const (
	pfNone   probeForm = iota
	pfByte             // an 8-bit number
	pfReg              // a register
	pfRegs             // two in one byte, the destination in the high half
	pfExt              // two, and how to extend: probeSize
	pfImm              // a register and a number of 32 bits
	pfImm8             // the same with 8 bits
	pfMem              // two registers and a displacement of 32 bits
	pfRel              // a distance
	pfRel8             // the same with 8 bits
	pfRegRel           // a register and a distance
	pfRegRel8
)

var probeFormSize = map[probeForm]int{pfNone: 1, pfByte: 2, pfReg: 2, pfRegs: 2, pfExt: 3, pfImm: 6, pfImm8: 3, pfMem: 6,
	pfRel: 5, pfRel8: 2, pfRegRel: 6, pfRegRel8: 3}

// Instructions, by their first byte.
const (
	opRet   = 0x01
	opSys   = 0x02
	opMov   = 0x10
	opMovi  = 0x11
	opMovi8 = 0x12
	opAddi  = 0x13
	opAdd   = 0x14
	opExt   = 0x15
	opLd    = 0x20 // + probeSize: from [register + number]
	opSt    = 0x28
	opLdp   = 0x30 // + probeSize: from the place at a distance
	opStp   = 0x38
	opLea   = 0x40
	opLdg   = 0x41 // the word at a distance, which is a slot of the GOT
	opCall  = 0x50
	opJmp   = 0x51
	opJmp8  = 0x52
	opCallr = 0x53
	opJmpr  = 0x54
	opJz    = 0x55
	opJz8   = 0x56
	opJnz   = 0x57
	opJnz8  = 0x58
	opRdtp  = 0x60 // the thread pointer
	opAddtp = 0x61 // adds the word at a distance
	opTlsgd = 0x62 // like lea
	opJmpm  = 0x63 // to the address in the word at a distance
	opPushi = 0x64
	opPushm = 0x65
	opWrtp  = 0x66
	opPush  = 0x70
	opPop   = 0x71
	opNop   = 0x91
	opNop3  = 0x93 // with two more bytes, which mean nothing
)

type probeOp struct {
	name string
	form probeForm
}

var probeOps = func() map[byte]probeOp {
	m := map[byte]probeOp{
		opRet: {"ret", pfNone}, opSys: {"sys", pfByte}, opMov: {"mov", pfRegs}, opMovi: {"movi", pfImm}, opMovi8: {"movi", pfImm8},
		opAddi: {"addi", pfImm}, opAdd: {"add", pfRegs}, opExt: {"ext", pfExt}, opLea: {"lea", pfRegRel}, opLdg: {"ldg", pfRegRel},
		opCall: {"call", pfRel}, opJmp: {"jmp", pfRel}, opJmp8: {"jmp", pfRel8}, opCallr: {"callr", pfReg}, opJmpr: {"jmpr", pfReg},
		opJz: {"jz", pfRegRel}, opJz8: {"jz", pfRegRel8}, opJnz: {"jnz", pfRegRel}, opJnz8: {"jnz", pfRegRel8},
		opRdtp: {"rdtp", pfReg}, opAddtp: {"addtp", pfRegRel}, opTlsgd: {"tlsgd", pfRegRel}, opJmpm: {"jmpm", pfRel},
		opPushi: {"pushi", pfByte}, opPushm: {"pushm", pfRel}, opWrtp: {"wrtp", pfReg}, opPush: {"push", pfReg}, opPop: {"pop", pfReg},
		opNop: {"nop", pfNone}, opNop3: {"nop3", pfExt},
	}
	for size, suffix := range []string{"1", "2", "4", "8", "1s", "2s", "4s"} {
		m[opLd+byte(size)] = probeOp{"ld" + suffix, pfMem}
		m[opLdp+byte(size)] = probeOp{"ldp" + suffix, pfRegRel}
		if size < 4 {
			m[opSt+byte(size)] = probeOp{"st" + suffix, pfMem}
			m[opStp+byte(size)] = probeOp{"stp" + suffix, pfRegRel}
		}
	}
	return m
}()

// probeSize is how an access to a scalar is encoded: the logarithm of its size,
// and 4 if it is extended with its sign.
func probeSize(kind TypeKind) (byte, error) {
	size, ok := scalarSize(kind)
	if !ok || size > 8 || isFPType(kind) {
		return 0, fmt.Errorf("the probe has no access to an object of the type %d", kind)
	}
	n := map[int]byte{1: 0, 2: 1, 4: 2, 8: 3}[size]
	if size < 8 && isSignedMem(kind) {
		n |= 4
	}
	return n, nil
}

// probeInsn is an instruction as it is in memory.
type probeInsn struct {
	op   byte
	size int
	a, b int   // registers: the destination, the source or the base
	n    int64 // the number, or the distance from the end
}

func (i probeInsn) String() string {
	return fmt.Sprintf("%s r%d r%d %d", probeOps[i.op].name, i.a, i.b, i.n)
}

var errNoInsn = errors.New("no instruction")

func probeDecode(b []byte) (probeInsn, error) {
	if len(b) == 0 {
		return probeInsn{}, errNoInsn
	}
	op, ok := probeOps[b[0]]
	i := probeInsn{op: b[0], size: probeFormSize[op.form]}
	if !ok || len(b) < i.size {
		return i, fmt.Errorf("%w: % x", errNoInsn, b[:min(6, len(b))])
	}
	regs := func() { i.a, i.b = int(b[1]>>4), int(b[1]&15) }
	number := func(at int) int64 { return int64(int32(binary.LittleEndian.Uint32(b[at:]))) }
	switch op.form {
	case pfByte:
		i.n = int64(b[1])
	case pfReg:
		i.a = int(b[1])
	case pfRegs:
		regs()
	case pfExt:
		regs()
		i.n = int64(b[2])
	case pfImm, pfRegRel:
		i.a, i.n = int(b[1]), number(2)
	case pfImm8, pfRegRel8:
		i.a, i.n = int(b[1]), int64(int8(b[2]))
	case pfMem:
		regs()
		i.n = number(2)
	case pfRel:
		i.n = number(1)
	case pfRel8:
		i.n = int64(int8(b[1]))
	}
	if op.name != "nop3" && (i.a > 7 || i.b > 7) {
		return i, fmt.Errorf("%w: % x has a register that there is not", errNoInsn, b[:i.size])
	}
	return i, nil
}

// encode is the opposite of probeDecode.
func (i probeInsn) encode() []byte {
	form := probeOps[i.op].form
	out := []byte{i.op}
	switch form {
	case pfByte, pfRel8:
		out = append(out, byte(i.n))
	case pfReg:
		out = append(out, byte(i.a))
	case pfRegs, pfMem:
		out = append(out, byte(i.a<<4|i.b))
	case pfExt:
		out = append(out, byte(i.a<<4|i.b), byte(i.n))
	case pfImm, pfRegRel:
		out = append(out, byte(i.a))
	case pfImm8, pfRegRel8:
		out = append(out, byte(i.a), byte(i.n))
	}
	if probeFormSize[form] == len(out)+4 {
		out = binary.LittleEndian.AppendUint32(out, uint32(i.n))
	}
	return out
}

// probeText is the text of code, for messages and comparisons.
func probeText(code []byte) string {
	var out []string
	for len(code) > 0 {
		i, err := probeDecode(code)
		if err != nil {
			return strings.Join(append(out, err.Error()), "; ")
		}
		out = append(out, i.String())
		code = code[i.size:]
	}
	return strings.Join(out, "; ")
}

// probeNops fills n bytes with as few instructions as there can be.
func probeNops(n int) []byte {
	var out []byte
	for ; n >= 3; n -= 3 {
		out = append(out, opNop3, 0xEE, 0xEE)
	}
	for ; n > 0; n-- {
		out = append(out, opNop)
	}
	return out
}

// ── putting code together ─────────────────────────────────────────────────

// probeCode collects the code of a section. A jump gets the short form if that
// reaches, so nothing has a place before the end.
type probeCode struct {
	items      []probeItem
	labelOrder []string
	labels     map[string]int // the item that a label is in front of
	ends       map[string]int
	used       map[string]bool
	align      uint64
}

type probeItem struct {
	code  []byte
	refs  []codeRef // with offsets from the start of the item
	short byte      // a jump: the operation of the short form, 0 if there is none
	to    string    // a jump: the label
	long  bool
	align uint64
	room  func(off uint64) int // a statement whose bytes the assembler of the file has
}

func newProbeCode() *probeCode {
	return &probeCode{labels: map[string]int{}, ends: map[string]int{}, used: map[string]bool{}, align: 1}
}

func (c *probeCode) label(name string) {
	c.labels[name] = len(c.items)
	c.labelOrder = append(c.labelOrder, name)
}

func (c *probeCode) add(i probeInsn) { c.items = append(c.items, probeItem{code: i.encode()}) }

// refer adds an instruction whose last 4 bytes are relocated.
func (c *probeCode) refer(i probeInsn, rtype uint32, addend int64, kind refKind, name string) {
	code := i.encode()
	c.items = append(c.items, probeItem{code: code, refs: []codeRef{{uint64(len(code) - 4), rtype, addend, kind, name}}})
	if kind == refVar || kind == refThread {
		c.used[name] = true
	}
}

func (c *probeCode) jump(i probeInsn, to string) {
	short := map[byte]byte{opJmp: opJmp8, opJz: opJz8, opJnz: opJnz8}[i.op]
	c.items = append(c.items, probeItem{code: i.encode(), short: short, to: to, long: short == 0})
}

// result gives everything its place.
func (c *probeCode) result() (*codeResult, error) {
	at := make([]uint64, len(c.items)+1)
	for changed := true; changed; {
		changed = false
		for i, it := range c.items {
			size := len(it.code)
			switch {
			case it.align > 0:
				size = int(alignUp64(at[i], it.align) - at[i])
			case it.room != nil:
				size = it.room(at[i])
			case it.to != "" && !it.long:
				size -= 3
			}
			changed = changed || at[i+1] != at[i]+uint64(size)
			at[i+1] = at[i] + uint64(size)
		}
		for i := range c.items {
			it := &c.items[i]
			if to, ok := c.labels[it.to]; it.to != "" && !it.long {
				if !ok {
					return nil, fmt.Errorf("the probe: no label '%s'", it.to)
				}
				if d := int64(at[to] - at[i+1]); d != int64(int8(d)) {
					it.long, changed = true, true // and never short again
				}
			}
		}
	}
	res := &codeResult{labelOrder: c.labelOrder, align: c.align, labels: map[string]uint64{}, ends: map[string]uint64{}, used: c.used}
	for i, it := range c.items {
		code := it.code
		switch {
		case it.align > 0 || it.room != nil:
			code = probeNops(int(at[i+1] - at[i]))
		case it.to != "":
			insn, err := probeDecode(code)
			if err != nil {
				return nil, err
			}
			to, ok := c.labels[it.to]
			if !ok {
				return nil, fmt.Errorf("the probe: no label '%s'", it.to)
			}
			insn.n = int64(at[to] - at[i+1])
			if !it.long {
				insn.op = it.short
			}
			code = insn.encode()
		}
		for _, r := range it.refs {
			r.off += at[i]
			res.refs = append(res.refs, r)
		}
		res.text = append(res.text, code...)
	}
	for name, i := range c.labels {
		res.labels[name] = at[i]
	}
	for name, i := range c.ends {
		res.ends[name] = at[i]
	}
	return res, nil
}
