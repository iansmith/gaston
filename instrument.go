// instrument.go — -finstrument-functions.
//
// With the option every function calls
//
//	__cyg_profile_func_enter(this_fn, call_site)
//
// when it is entered, after its parameters are in place, and
//
//	__cyg_profile_func_exit(this_fn, call_site)
//
// before it returns, after the value it returns is computed: this_fn is the
// address of the function and call_site what __builtin_return_address(0)
// gives. A function with __attribute__((no_instrument_function)) on any of
// its declarations does not, and neither does one whose name contains a name
// of -finstrument-functions-exclude-function-list= or whose file's name
// contains one of -finstrument-functions-exclude-file-list=. The program, or
// its C library, defines the two functions.
package main

import "strings"

// instrument is what the options ask for.
var instrument struct {
	on                   bool
	skipFuncs, skipFiles []string // substrings of names that are left alone
}

// instrumentOption handles the options; name is the option without its dash.
// It reports whether name is one of them.
func instrumentOption(name string) bool {
	const funcs, files = "finstrument-functions-exclude-function-list=", "finstrument-functions-exclude-file-list="
	switch {
	case name == "finstrument-functions":
		instrument.on = true
	case name == "fno-instrument-functions":
		instrument.on = false
	case strings.HasPrefix(name, funcs):
		instrument.skipFuncs = append(instrument.skipFuncs, strings.Split(name[len(funcs):], ",")...)
	case strings.HasPrefix(name, files):
		instrument.skipFiles = append(instrument.skipFiles, strings.Split(name[len(files):], ",")...)
	default:
		return false
	}
	return true
}

// instrumented reports whether the function defined by n calls the hooks.
func (g *irGen) instrumented(n *Node) bool {
	if !instrument.on {
		return false
	}
	if a := g.prog.SymAttrs[n.Name]; a != nil && a.NoInstrument {
		return false
	}
	within := func(s string, parts []string) bool {
		for _, part := range parts {
			if part != "" && strings.Contains(s, part) {
				return true
			}
		}
		return false
	}
	return !within(n.Name, instrument.skipFuncs) && !within(n.Pos.file, instrument.skipFiles)
}

// profileCall emits the call of one of the two hooks, if the function being
// generated is instrumented.
func (g *irGen) profileCall(hook string) {
	if !g.fn.Instrumented {
		return
	}
	this, fp, site := g.newTemp(), g.newTemp(), g.newTemp()
	g.emit(Quad{Op: IRFuncAddr, Dst: this, Extra: g.fn.Name})
	// The link register that the prologue saved above the frame pointer.
	g.emit(Quad{Op: IRFrameAddr, Dst: fp})
	g.emit(Quad{Op: IRFieldLoad, Dst: site, Src1: fp, Src2: constAddr(8), TypeHint: TypeLong})
	g.emit(Quad{Op: IRParam, Src1: this})
	g.emit(Quad{Op: IRParam, Src1: site})
	g.emit(Quad{Op: IRCall, Extra: hook, Src1: constAddr(2), Dst: g.newTemp(), TypeHint: TypeVoid})
}

// emitReturn emits the return q of the function, after the call of the exit
// hook if there is one. The value is the one the function had computed before
// that call.
func (g *irGen) emitReturn(q Quad) {
	if g.fn.Instrumented && q.TypeHint != TypeStruct && (q.Src1.Kind == AddrLocal || q.Src1.Kind == AddrGlobal) && !is128(g.fn.ReturnType) {
		op := IRCopy
		if isFPType(g.fn.ReturnType) {
			op = IRFCopy
		}
		held := g.newTemp()
		g.emit(Quad{Op: op, Dst: held, Src1: q.Src1})
		q.Src1 = held
	}
	g.profileCall("__cyg_profile_func_exit")
	g.emit(q)
}
