// arm64asmstmt.go — an asm statement in the code of a function (asmstmt.go,
// asmunit.go, asmgoto.go).
package main

// asmVec moves an object between memory and a SIMD&FP register.
func (g *elfGen) asmVec(q Quad) {
	size, _ := scalarSize(q.TypeHint)
	word := map[int]uint32{1: 0x3D400000, 2: 0x7D400000, 4: 0xBD400000, 8: 0xFD400000, 16: 0x3DC00000}[size] // LDR, unsigned offset 0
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
	section := g.fn.SectionName
	if section == "" {
		section = ".text"
	}
	g.asmTargets(q, t, section)
	for n := g.unit.statement(q, t, section, uint64(len(g.cb.instrs))*4); n >= 4; n -= 4 {
		g.cb.emit(encNOP())
	}
	g.cb.peepholeBarrier = true // it may have a label
}

// asmTargets tells the assembler of the file where the stubs of the statement
// t will be. The code of a function may be generated twice; the last counts.
func (g *elfGen) asmTargets(q *Quad, t *asmText, section string) {
	stubs := q.asmStubs()
	for i, p := range t.place[len(t.place)-len(stubs):] {
		g.unit.targets[p.sym] = asmTarget{section, g.cb, g.irLabel(stubs[i])}
	}
}
