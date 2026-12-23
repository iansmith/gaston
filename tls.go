// tls.go — thread-local storage: __thread and _Thread_local.
//
// A thread-local object is a template in .tdata or .tbss from which every
// thread gets its copy. gaston uses the local-exec model: the linker knows at
// what distance from the thread pointer a copy lies, so the address is the
// thread pointer plus a constant. That is all a static executable needs.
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
	case f.parens > 0:
		l.Error("'" + word + "' on a parameter or inside parentheses")
	case f.commas > 0 || l.inDeclarator():
		l.Error("'" + word + "' after the declared name")
	default:
		f.attrs = append(f.attrs, declAttr{kind: attrThread, name: word, decl: allDeclarators})
	}
}

// applyThread makes the object declared by n thread-local.
func (l *lexer) applyThread(n *Node, word string) {
	switch {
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

// mergeThreadLocals leaves one entry for each thread-local object: the
// initialized definition, else a tentative one, else a declaration. Other
// objects with several tentative definitions rely on COMMON symbols, which do
// not exist for thread-local ones.
func mergeThreadLocals(globals []IRGlobal) []IRGlobal {
	rank := func(g IRGlobal) int {
		switch {
		case g.IsExtern:
			return 0
		case len(g.InitData) == 0:
			return 1
		}
		return 2
	}
	at := make(map[string]int)
	var out []IRGlobal
	for _, g := range globals {
		if !g.IsThread {
			out = append(out, g)
			continue
		}
		i, dup := at[g.Name]
		if !dup {
			at[g.Name] = len(out)
			out = append(out, g)
			continue
		}
		align := max(out[i].Align, g.Align)
		if rank(g) > rank(out[i]) {
			out[i] = g
		}
		out[i].Align = align
	}
	return out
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
	at  int
	sym string
}

// emitThreadAddr sets X9 to the address of the calling thread's copy of name.
func (cb *codeBuilder) emitThreadAddr(name string) {
	cb.poolUsed[name] = true
	cb.emit(encMRSTPIDR(regX9))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name})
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
