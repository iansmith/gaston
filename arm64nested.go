// arm64nested.go — A64 code for nested functions (nestedgen.go): the chain to
// the frames around one, its trampoline, and a goto out of it.
package main

import "strings"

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

// emitChain loads X18 for a call of the function name, if that needs it.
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
