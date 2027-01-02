package main

import (
	"fmt"
	"strings"
)

// pic.go: how code refers to a symbol, by what the file knows of it.
//
// A program at a fixed address knows where everything is: a symbol is
// addressed directly. In a shared library a symbol that another
// file may define, or define first, is not known until the program runs: its
// address is loaded from the global offset table, which the loader
// fills in. In a position independent executable that is so for the symbols
// that the file does not define, and one that it defines is the executable's.
// The address of an undefined weak symbol is always loaded: it may be 0, which
// no direct address needs to reach. The choice for each kind of symbol is that
// of gcc 13 -O0 (binds_local_p), but -fpic is -fPIC, whose GOT may have any
// size. The code for each case is the target's (arm64pic.go).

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
func (r *symbolRefs) isWeak(name string) bool { return r.attrs[name].weakRef() }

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

// callsByGOT reports whether a call of a function loads its address from the GOT
// instead of leaving the way to the linker, as -fno-plt asks.
func (r *symbolRefs) callsByGOT(name string) bool { return noPLT && !r.bindsHere(name, true) }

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
