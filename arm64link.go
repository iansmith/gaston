// arm64link.go — what the linker has to know about AArch64: the place of the
// thread pointer and the procedure linkage table.
package main

import "fmt"

const tcbSize = 16 // reserved at the thread pointer (AArch64 TLS variant 1)

// tpOffset returns the distance from the thread pointer to a thread's copy of
// a segment linked at vaddr: the first one behind the TCB that leaves the copy
// as aligned as the segment. musl's static_init_tls computes the same from the
// program header (main_tls.offset).
func tpOffset(vaddr, align uint64) uint64 {
	return tcbSize + (vaddr-tcbSize)&(align-1)
}

// patchTPRel fills in an ADD with half of offset, the distance of a symbol from
// the thread pointer.
func patchTPRel(insn, rtype uint32, offset uint64) (uint32, error) {
	if offset >= 1<<24 {
		return 0, fmt.Errorf("offset %d from the thread pointer is out of range", offset)
	}
	if rtype == rAArch64TLSLEAddHi12 {
		offset >>= 12
	}
	return insn&^(0xfff<<10) | uint32(offset&0xfff)<<10, nil
}

const (
	pltHeader    = 32
	pltEntrySize = 16
	gotPltHeader = 24
	dynPageSize  = 0x10000
)

// PLT is the code of the PLT of the ABI: its header, for a loader that binds a
// function when it is called first, and an entry. The words that need an
// address are completed by writeArm64PLT.
var (
	pltHeaderCode = [pltHeader / 4]uint32{
		0xa9bf7bf0, // stp x16, x30, [sp, #-16]!
		0x90000010, // adrp x16, .got.plt+16
		0xf9400211, // ldr x17, [x16, #:lo12:.got.plt+16]
		0x91000210, // add x16, x16, #:lo12:.got.plt+16
		0xd61f0220, // br x17
		0xd503201f, 0xd503201f, 0xd503201f,
	}
	pltEntryCode = [pltEntrySize / 4]uint32{
		0x90000010, // adrp x16, slot
		0xf9400211, // ldr x17, [x16, #:lo12:slot]
		0x91000210, // add x16, x16, #:lo12:slot
		0xd61f0220, // br x17
	}
)
