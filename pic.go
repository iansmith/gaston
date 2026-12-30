package main

import (
	"fmt"
	"strings"
)

// pic.go: how code refers to a symbol, by what the file knows of it.
//
// A program at a fixed address knows where everything is: a symbol is
// addressed directly (ADRP, ADD). In a shared library a symbol that another
// file may define, or define first, is not known until the program runs: its
// address is loaded from the global offset table (ADRP, LDR), which the loader
// fills in. In a position independent executable that is so for the symbols
// that the file does not define, and one that it defines is the executable's.
// The address of an undefined weak symbol is always loaded: it may be 0, which
// no direct address needs to reach. The choice for each kind of symbol is that
// of gcc 13 -O0 (binds_local_p), but -fpic is -fPIC, whose GOT may have any
// size.

// picKind is what -fPIC, -fPIE and their opposites ask for.
type picKind int

const (
	picNone picKind = iota
	picPIE
	picPIC
)

var (
	picMode  picKind // -fPIC, -fPIE
	picLevel int     // the value of __PIC__: 1 for -fpic and -fpie, 2 for -fPIC and -fPIE
	noPLT    bool    // -fno-plt: a call of a function that is not the file's own loads the GOT
	// defaultVisibility is the ELF visibility of a definition that says none
	// itself (-fvisibility).
	defaultVisibility uint8
	// tlsModelOption is the least general model that -ftls-model allows: gcc
	// takes a cheaper one when it can.
	tlsModelOption tlsModel
)

// tlsModel is a model of access to thread-local storage, from the most general
// to the cheapest. gcc for AArch64 has no code for local-dynamic but that of
// global-dynamic, and so it is here.
type tlsModel int

const (
	tlsGlobalDynamic tlsModel = iota // a call through a descriptor (TLSDESC)
	tlsInitialExec                   // the offset from the thread pointer is in the GOT
	tlsLocalExec                     // the offset is a constant
)

// tlsVariable is the one model of a system whose thread-local variables have
// descriptors (macOS): a call through the descriptor (emitThreadAddrTLV). It
// is no step of the order above, and -ftls-model has nothing to choose there.
const tlsVariable tlsModel = -1

var tlsModelNames = map[string]tlsModel{
	"global-dynamic": tlsGlobalDynamic, "local-dynamic": tlsGlobalDynamic,
	"initial-exec": tlsInitialExec, "local-exec": tlsLocalExec,
}

// picOption handles the options of this file, without their dash.
func (o *options) picOption(name string) (bool, error) {
	switch name {
	case "fpic", "fPIC", "fpie", "fPIE":
		picMode, picLevel = picPIC, 2
		if strings.EqualFold(name, "fpie") {
			picMode = picPIE
		}
		if name == strings.ToLower(name) {
			picLevel = 1
		}
	case "fno-pic", "fno-PIC", "fno-pie", "fno-PIE":
		picMode, picLevel = picNone, 0
	case "fplt", "fno-plt":
		noPLT = name == "fno-plt"
	default:
		if v, ok := strings.CutPrefix(name, "fvisibility="); ok {
			vis, known := visibilities[v]
			if !known {
				return true, fmt.Errorf("unrecognized visibility value '%s'", v)
			}
			defaultVisibility = vis
			return true, nil
		}
		if v, ok := strings.CutPrefix(name, "ftls-model="); ok {
			model, known := tlsModelNames[v]
			if !known {
				return true, fmt.Errorf("unknown TLS model '%s'", v)
			}
			tlsModelOption = model
			return true, nil
		}
		return false, nil
	}
	return true, nil
}

// picMacros are the macros that say how the code is generated.
func picMacros() []string {
	if picMode == picNone {
		return nil
	}
	names := []string{"__pic__", "__PIC__"}
	if picMode == picPIE {
		names = append(names, "__pie__", "__PIE__")
	}
	var out []string
	for _, n := range names {
		out = append(out, fmt.Sprintf("%s=%d", n, picLevel))
	}
	return out
}

// symbolRefs is what one file knows of the symbols it refers to.
type symbolRefs struct {
	static  map[string]bool // local to the file
	defined map[string]bool // defined in it, by a name that others see
	attrs   map[string]*SymbolAttrs
}

// newSymbolRefs collects the symbols of a program, after giving its definitions
// the visibility of -fvisibility and its constants the section they need.
func newSymbolRefs(irp *IRProgram) *symbolRefs {
	r := &symbolRefs{static: map[string]bool{}, defined: map[string]bool{}, attrs: irp.SymAttrs}
	add := func(name string, static bool) {
		if static {
			r.static[name] = true
		} else {
			r.defined[name] = true
		}
	}
	for i := range irp.Globals {
		g := &irp.Globals[i]
		if !g.IsExtern {
			add(g.Name, g.IsStatic)
			g.relocatedConst()
		}
	}
	for _, fn := range irp.Funcs {
		add(fn.Name, fn.IsStatic)
	}
	for _, a := range irp.Aliases {
		add(a.Name, a.IsStatic)
	}
	if defaultVisibility != 0 {
		if irp.SymAttrs == nil {
			irp.SymAttrs = map[string]*SymbolAttrs{}
			r.attrs = irp.SymAttrs
		}
		for name := range r.defined {
			s := irp.SymAttrs[name]
			if s == nil {
				s = &SymbolAttrs{}
				irp.SymAttrs[name] = s
			}
			if !s.hasVis {
				s.Visibility, s.hasVis = defaultVisibility, true
			}
		}
	}
	return r
}

// relroSection holds the constants that hold addresses, which the loader writes
// before it makes them read-only.
const relroSection = ".data.rel.ro"

// relocatedConst moves a constant that holds an address out of the read-only
// data of position independent code, which nothing may write to.
func (g *IRGlobal) relocatedConst() {
	if picMode == picNone || !g.ReadOnly || g.IsThread {
		return
	}
	for _, rel := range g.InitRelocs {
		if rel.Minus == "" { // else the distance of two labels
			g.ReadOnly = false
			if g.SectionName == "" || g.SectionName == stdRodata {
				g.SectionName = relroSection
			}
			return
		}
	}
}

// isWeak reports whether a declaration of the symbol makes it weak.
func (r *symbolRefs) isWeak(name string) bool { return r.attrs[name] != nil && r.attrs[name].Weak }

// bindsHere reports whether a symbol is certainly one of the library or the
// executable that the file becomes a part of, and has an address there.
func (r *symbolRefs) bindsHere(name string, isFunc bool) bool {
	switch {
	case r == nil || r.static[name]:
		return true
	case r.isWeak(name) && !r.defined[name]:
		return false // it may have none
	case picMode == picNone:
		return true
	}
	if a := r.attrs[name]; a != nil {
		switch a.Visibility {
		case visibilities["hidden"], visibilities["internal"]:
			return true
		case visibilities["protected"]:
			// An executable may have a copy of a protected object.
			if isFunc {
				return true
			}
		}
	}
	return picMode == picPIE && r.defined[name]
}

// threadModel is the model of access to a thread-local object.
func (r *symbolRefs) threadModel(name string) tlsModel {
	if targetSystem.threadDescriptors {
		return tlsVariable
	}
	if r == nil {
		return tlsLocalExec
	}
	model := tlsGlobalDynamic
	if picMode != picPIC {
		model = tlsInitialExec
		here := r.static[name] || r.defined[name]
		if a := r.attrs[name]; a != nil && !a.Weak &&
			(a.Visibility == visibilities["hidden"] || a.Visibility == visibilities["internal"]) {
			here = true
		}
		if here {
			model = tlsLocalExec
		}
	}
	return max(model, tlsModelOption)
}

// codeReloc is a relocation of the instruction at words behind the first one of
// a sequence.
type codeReloc struct {
	at    int
	rtype uint32
}

// relocs are those of the ADRP and of the ADD, or LDR from the GOT, behind it.
func (ref addrRef) relocs() []codeReloc {
	if ref.got {
		return []codeReloc{{0, rAArch64AdrGotPage}, {1, rAArch64Ld64GotLo12NC}}
	}
	return []codeReloc{{0, rAArch64AdrPrelPgHi21}, {1, rAArch64AddAbsLo12NC}}
}

func (ref tlsRef) relocs() []codeReloc {
	switch ref.model {
	case tlsGlobalDynamic:
		return []codeReloc{{0, rAArch64TLSDescAdrPage21}, {1, rAArch64TLSDescLd64Lo12}, {2, rAArch64TLSDescAddLo12}, {3, rAArch64TLSDescCall}}
	case tlsInitialExec:
		return []codeReloc{{0, rAArch64TLSIEAdrPage21}, {1, rAArch64TLSIELd64Lo12NC}}
	case tlsVariable:
		return []codeReloc{{0, rThreadVarPage21}, {1, rThreadVarPageOff12}}
	}
	return []codeReloc{{0, rAArch64TLSLEAddHi12}, {1, rAArch64TLSLEAddLo12NC}}
}

// emitGOTAddr sets rd to the address of a symbol, from the GOT.
func (cb *codeBuilder) emitGOTAddr(rd int, kind addrKind, name string) {
	if kind == addrOfGlobal {
		cb.addrUsed[name] = true
	}
	cb.addrRefs = append(cb.addrRefs, addrRef{at: len(cb.instrs), kind: kind, name: name, got: true})
	cb.emit(encADRP(rd, 0))
	cb.emit(encLDRuoff(rd, rd, 0))
}

// emitCallNoPLT calls a function through the GOT if -fno-plt asks for it, and
// reports whether it did.
func (cb *codeBuilder) emitCallNoPLT(name string) bool {
	if !noPLT || cb.refs.bindsHere(name, true) {
		return false
	}
	cb.emitGOTAddr(regX16, addrOfFunc, name)
	cb.emit(encBLR(regX16))
	return true
}

// encSTRpre encodes STR Xt, [Xn, #imm]!.
func encSTRpre(rt, rn, imm int) uint32 {
	return 0xF8000C00 | sfield("pre-index offset", imm, 1, 9)<<12 | reg(rn)<<5 | reg(rt)
}

// emitThreadAddrGD sets X9 to the address of the thread's copy of a symbol by
// way of its descriptor: the function there is called with the address of the
// descriptor in X0 and returns the distance from the thread pointer. It
// changes nothing but X0, the link register and the flags, and X0 may hold an
// argument or an operand here. The first four instructions are in the order
// that the ABI has for them, so that a linker can replace them.
func (cb *codeBuilder) emitThreadAddrGD(name string) {
	cb.emit(encSTRpre(regX0, regSP, -16))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsGlobalDynamic})
	cb.emit(encADRP(regX0, 0))
	cb.emit(encLDRuoff(regX9, regX0, 0))
	cb.emit(encADDimm(regX0, regX0, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encMRSTPIDR(regX9))
	cb.emit(encADDreg(regX9, regX9, regX0))
	cb.emit(encLDRpost(regX0, regSP, 16))
}

// emitThreadAddrIE does it by the offset that the GOT holds. It uses X17.
func (cb *codeBuilder) emitThreadAddrIE(name string) {
	cb.emit(encMRSTPIDR(regX17))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsInitialExec})
	cb.emit(encADRP(regX9, 0))
	cb.emit(encLDRuoff(regX9, regX9, 0))
	cb.emit(encADDreg(regX9, regX9, regX17))
}

// emitThreadAddrTLV is the access of macOS, which has no distance from a
// thread pointer. A thread-local variable there has a descriptor of three
// words (macho.go writes it), and the first is the address of a function of
// the system that returns the address of the calling thread's copy when it is
// called with the address of the descriptor in X0. The descriptor is reached
// through a word that the linker makes, as an address in the GOT is.
//
// The function keeps every register but X0, X16, X17 and the link register:
// clang holds values in all the others across the call, the vector registers
// in full, so the system is bound to it. X0 may hold an argument or an operand
// here and is kept on the stack; the result is in X9 like that of the other
// models.
func (cb *codeBuilder) emitThreadAddrTLV(name string) {
	cb.emit(encSTRpre(regX0, regSP, -16))
	cb.tlsRefs = append(cb.tlsRefs, tlsRef{len(cb.instrs), name, tlsVariable})
	cb.emit(encADRP(regX0, 0))
	cb.emit(encLDRuoff(regX0, regX0, 0))
	cb.emit(encLDRuoff(regX9, regX0, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encMOVreg(regX9, regX0))
	cb.emit(encLDRpost(regX0, regSP, 16))
}
