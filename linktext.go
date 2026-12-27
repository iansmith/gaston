// linktext.go — the code of an output, in bytes: the routines of the linker and
// the code of the objects behind each other, with room for the repairs that the
// target makes of the faults of processors.
package main

// linkText is the code of an output.
type linkText struct {
	base  uint64 // the address of the first byte
	bytes []byte
	spare uint64 // the offset of the room for repairs
}

// end is the address behind the code.
func (t *linkText) end() uint64 { return t.base + uint64(len(t.bytes)) }

// align fills the code up to an address that is a multiple of n, a power of two.
func (t *linkText) align(n uint64) {
	at := t.end()
	t.bytes = append(t.bytes, tgt.asm.nops(at, int(-at&(n-1)))...)
}

// addObjects adds the code of the objects, and the room for repairs.
func (t *linkText) addObjects(objs []*objFile, mode repairMode) {
	for _, obj := range objs {
		// Alignment is a property of the address, and the code does not
		// start on a page boundary.
		t.align(max(obj.textAlign, tgt.codeAlign))
		obj.textOff = uint64(len(t.bytes))
		t.bytes = padText(append(t.bytes, obj.textData...), tgt.codeAlign)
	}
	// No relocation makes a fault that is not there before it is applied.
	t.spare = uint64(len(t.bytes))
	t.bytes = append(t.bytes, make([]byte, tgt.link.room(t.bytes, t.base, objs, mode))...)
}

// repair goes round the faults of processors in the finished code, and returns
// its length with what that took of the room.
func (t *linkText) repair(objs []*objFile, mode repairMode) (uint64, error) {
	return tgt.link.repair(t.bytes, t.base, objs, t.spare, mode)
}

// padText extends code to a multiple of align bytes, a power of two.
func padText(text []byte, align uint64) []byte {
	n := uint64(len(text))
	return append(text, tgt.asm.nops(n, int(-n&(align-1)))...)
}
