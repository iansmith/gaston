// arm64asmstmt.go — an asm statement in the code of a function (asmstmt.go,
// asmunit.go, asmgoto.go).
package main

// asmVec moves an object between memory and a SIMD&FP register.
func (g *elfGen) asmVec(q Quad) {
	size, _ := scalarSize(q.TypeHint)
	var word uint32 // LDR, unsigned offset 0
	switch size {
	case 1:
		word = 0x3D400000
	case 2:
		word = 0x7D400000
	case 4:
		word = 0xBD400000
	case 8:
		word = 0xFD400000
	case 16:
		word = 0x3DC00000
	}
	if q.Op == IRVecStore {
		word -= 0x400000
	}
	g.asmLoad = true
	g.load(q.Src1, 16)
	g.asmLoad = false
	g.cb.emit(word | 16<<5 | uint32(q.Src2.IVal))
}

// asmText leaves room for an asm statement that the assembler of the file has.
func (g *elfGen) asmText(q *Quad, t *asmText) {
	for n := g.unit.statement(g.fn, q, t, uint64(len(g.cb.instrs))*4); n >= 4; n -= 4 {
		g.cb.emit(encNOP())
	}
	g.cb.peepholeBarrier = true // it may have a label
}
