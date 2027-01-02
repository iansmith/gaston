// linktext.go — the code of an output, in bytes: the routines of the linker and
// the code of the objects behind each other, with room for the repairs that the
// target makes of the faults of processors.
package main

import "fmt"

// linkText is the code of an output.
type linkText struct {
	own   []ownRoutine
	base  uint64 // the address of the first byte
	bytes []byte
	spare uint64 // the offset of the room for repairs
	// labels are the offsets of what the routines define, and of what they call.
	labels map[string]uint64
	refs   []codeRef // of the routines
}

// newLinkText returns code that begins at the address base with size bytes of
// the PLT.
func newLinkText(base, size uint64) *linkText {
	return &linkText{base: base, bytes: make([]byte, size), labels: map[string]uint64{}}
}

// addRoutines adds routines of the linker.
func (t *linkText) addRoutines(routines []linkRoutine) error {
	for _, r := range routines {
		res, err := r.code()
		if err != nil {
			return fmt.Errorf("linker: fixups: %w", err)
		}
		t.align(res.align)
		at := uint64(len(t.bytes))
		t.bytes = append(t.bytes, res.text...)
		for name, off := range res.labels {
			t.labels[name] = at + off
		}
		for _, name := range res.labelOrder {
			t.own = append(t.own, ownRoutine{name: name, offset: t.labels[name]})
		}
		for _, ref := range res.refs {
			ref.off += at
			t.refs = append(t.refs, ref)
		}
	}
	t.own = sizeRoutines(t.own, uint64(len(t.bytes)))
	return nil
}

// resolveVars completes what the routines have of variables, whose addresses are
// addrs, and of slots of the GOT for functions, whose addresses are slots.
func (t *linkText) resolveVars(addrs, slots map[string]uint64) error {
	for _, ref := range t.refs {
		if ref.kind == refCall {
			continue
		}
		from := addrs
		if ref.kind == refSlot {
			from = slots
		}
		sym, ok := from[ref.name]
		if !ok {
			return fmt.Errorf("linker: runtime: no address for %q", ref.name)
		}
		if err := t.apply(ref, sym); err != nil {
			return fmt.Errorf("linker: runtime: %s: %w", ref.name, err)
		}
	}
	return nil
}

// resolveCalls completes the calls of the routines, by labels.
func (t *linkText) resolveCalls() error {
	for _, ref := range t.refs {
		if ref.kind != refCall {
			continue
		}
		at, ok := t.labels[ref.name]
		if !ok {
			return fmt.Errorf("linker: fixups: undefined label %q", ref.name)
		}
		// An absolute symbol may lie before the code; a routine calls none there.
		at &^= tgt.codeAlign - 1
		if err := t.apply(ref, t.base+at); err != nil || int64(at) < 0 {
			return fmt.Errorf("linker: fixups: %q is out of range of the instruction at %d that refers to it (%d bytes)", ref.name, ref.off, int64(at-ref.off))
		}
	}
	return nil
}

func (t *linkText) apply(ref codeRef, sym uint64) error {
	return tgt.link.apply(t.bytes, ref.off, relocUse{rtype: ref.rtype, addend: ref.addend}, t.base+ref.off, sym)
}

// end is the address behind the code.
func (t *linkText) end() uint64 { return t.base + uint64(len(t.bytes)) }

// align fills the code up to an address that is a multiple of n, a power of two.
func (t *linkText) align(n uint64) {
	if n <= 1 {
		return
	}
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
		t.bytes = append(t.bytes, obj.textData...)
		t.align(tgt.codeAlign)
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
