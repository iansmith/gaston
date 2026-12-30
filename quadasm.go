package main

import (
	"encoding/binary"
	"fmt"
)

// quadasm.go — the routines that the linker supplies in assembler text
// (quadrt.go), assembled: machine words, and the branches to other routines.

// asmRef is a branch to a symbol outside the text: at is its index in the words.
type asmRef struct {
	at   int
	name string
	link bool // bl, not b
}

// asmBlock is an assembled text.
type asmBlock struct {
	words []uint32
	refs  []asmRef
}

// emit appends the block to the code of cb.
func (b *asmBlock) emit(cb *codeBuilder) {
	next := 0
	for i, w := range b.words {
		if next < len(b.refs) && b.refs[next].at == i {
			if ref := b.refs[next]; ref.link {
				cb.emitBL(ref.name)
			} else {
				cb.emitB(ref.name)
			}
			next++
			continue
		}
		cb.emit(w)
	}
}

// assemble translates the text of a routine, which is in the dialect of ELF
// whatever the target is. Its labels begin with ".L"; a
// branch, not a conditional one, to any other name is one to a symbol. An error
// in the text, which is part of this program, is a panic.
func assemble(text string) *asmBlock {
	src, err := newAsmSource("assemble", text, formatELF)
	if err != nil {
		panic("assemble: " + err.msg)
	}
	a := newAssembler(formatELF)
	a.run(src)
	a.finish()
	if msg := a.messages(); msg != "" {
		panic(msg)
	}
	out := &asmBlock{}
	for i, sec := range a.sections {
		if i > 0 && sec.size > 0 {
			panic("assemble: a routine is instructions only, not " + sec.name)
		}
	}
	code := a.sections[0].out
	for i := 0; i+4 <= len(code.data); i += 4 {
		out.words = append(out.words, binary.LittleEndian.Uint32(code.data[i:]))
	}
	for _, r := range code.relas {
		if r.sym == nil || r.addend != 0 || r.typ != rAArch64Call26 && r.typ != rAArch64Jump26 {
			panic(fmt.Sprintf("assemble: relocation %d of a routine", r.typ))
		}
		out.refs = append(out.refs, asmRef{int(r.offset / 4), r.sym.name, r.typ == rAArch64Call26})
	}
	return out
}
