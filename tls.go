// tls.go — thread-local storage: __thread and _Thread_local.
//
// A thread-local object is a template in .tdata or .tbss from which every
// thread gets its copy. For an object of the executable itself the linker knows
// at what distance from the thread pointer a copy lies, so the address is the
// thread pointer plus a constant: the local-exec model, which is all that a
// static executable needs. The others are in pic.go.
package main

import (
	"debug/elf"
	"fmt"
)

// Relocations of the local-exec model. Both take the offset of the symbol from
// the thread pointer (AAELF64).
const (
	rAArch64TLSLEAddHi12   = 549 // R_AARCH64_TLSLE_ADD_TPREL_HI12: bits 12 to 23
	rAArch64TLSLEAddLo12NC = 551 // R_AARCH64_TLSLE_ADD_TPREL_LO12_NC: bits 0 to 11
)

// ── front end ─────────────────────────────────────────────────────────────

// threadSpecifier records a __thread or _Thread_local in the specifiers of the
// current declaration, like an attribute (see attrs.go).
func (l *lexer) threadSpecifier(word string) {
	switch f := &l.frame; {
	case f.structBody:
		l.Error("'" + word + "' on a struct or union member")
	case f.commas > 0 || l.inDeclarator():
		l.Error("'" + word + "' after the declared name")
	default:
		f.attrs = append(f.attrs, declAttr{kind: attrThread, name: word, decl: allDeclarators})
	}
}

// applyThread makes the object declared by n thread-local.
func (l *lexer) applyThread(n *Node, word string) {
	switch {
	case n.Constexpr:
		l.Error("'" + word + "' used with 'constexpr'")
	case n.Kind == KindFunDecl:
		l.Error(fmt.Sprintf("'%s' on function '%s'", word, n.Name))
	case len(l.frames) > 0 && !n.IsExtern && !n.IsStatic:
		l.Error(fmt.Sprintf("'%s' on automatic variable '%s', which must be static or extern", word, n.Name))
	default:
		n.IsThread = true
	}
}

// checkThread requires all declarations of an object with linkage to agree on
// whether it is thread-local.
func (l *lexer) checkThread(nodes []*Node) {
	for _, n := range nodes {
		if n.Kind != KindVarDecl || len(l.frames) > 0 && !n.IsExtern {
			continue
		}
		if was, ok := l.threadLocal[n.Name]; ok && was != n.IsThread {
			l.Error(fmt.Sprintf("'%s' is declared both thread-local and not", n.Name))
		}
		l.threadLocal[n.Name] = n.IsThread
	}
}

// ── objects and code ──────────────────────────────────────────────────────

// threadSection returns the section for the template of a thread-local object.
func threadSection(g IRGlobal) (string, error) {
	switch {
	case g.SectionName != "":
		return "", fmt.Errorf("thread-local '%s' cannot be placed in section %q", g.Name, g.SectionName)
	case len(g.InitData) > 0:
		return ".tdata", nil
	}
	return ".tbss", nil
}

// tlsRef is a use of a thread-local object: the words at and at+1 are ADDs to
// be filled in with its offset from the thread pointer.
type tlsRef struct {
	at    int
	sym   string
	model tlsModel // of another model than local-exec: see pic.go
}

// emitThreadAddr sets X9 to the address of the calling thread's copy of name.
func (cb *codeBuilder) emitThreadAddr(name string) {
	cb.addrUsed[name] = true
	if targetSystem.format == formatMachO {
		cb.emitThreadAddrTLV(name)
		return
	}
	switch cb.refs.threadModel(name) {
	case tlsGlobalDynamic:
		cb.emitThreadAddrGD(name)
		return
	case tlsInitialExec:
		cb.emitThreadAddrIE(name)
		return
	}
	cb.emit(encMRSTPIDR(regX9))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsLocalExec})
	cb.emit(encADDimmLSL12(regX9, regX9, 0))
	cb.emit(encADDimm(regX9, regX9, 0))
}

// symbolType is the ELF type of a variable's symbol.
func (g IRGlobal) symbolType() uint8 {
	if g.IsThread {
		return uint8(elf.STT_TLS)
	}
	return uint8(elf.STT_OBJECT)
}

// ── linker ────────────────────────────────────────────────────────────────

// tpGlobalName names the thread pointer of a picolibc program in the code of
// the linker's runtime.
const tpGlobalName = "tls_tp"

const tcbSize = 16 // reserved at the thread pointer (AArch64 TLS variant 1)

// tlsSegment is the thread-local storage segment: the .tdata of all objects,
// then their .tbss. start is relative to the merged data.
type tlsSegment struct {
	start, fileSize, memSize, align uint64
}

func hasThreadLocals(objs []*objFile) bool {
	for _, obj := range objs {
		for _, ch := range obj.chunks {
			if ch.tls {
				return true
			}
		}
	}
	return false
}

// layoutTLS places the thread-local chunks after the first size bytes of the
// merged data. The segment starts where its first section does, so its address
// need not be a multiple of its alignment.
func layoutTLS(objs []*objFile, size uint64) tlsSegment {
	seg := tlsSegment{align: 1}
	end := size
	first := true
	for _, zero := range []bool{false, true} {
		align := uint64(1)
		var section []*dataChunk
		for _, obj := range objs {
			for _, ch := range obj.chunks {
				if ch.tls && ch.zero == zero {
					section = append(section, ch)
					align = max(align, ch.align)
				}
			}
		}
		if len(section) == 0 {
			continue
		}
		seg.align = max(seg.align, align)
		end = alignUp64(end, align)
		if first {
			seg.start, first = end, false
		}
		for _, ch := range section {
			ch.off = alignUp64(end, ch.align)
			end = ch.off + ch.size
		}
		if !zero {
			seg.fileSize = end - seg.start
		}
	}
	seg.memSize = end - seg.start
	return seg
}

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
