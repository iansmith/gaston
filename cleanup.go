// cleanup.go — __attribute__((cleanup(function))) on an automatic variable.
//
// When the variable goes out of scope, function is called with a pointer to
// it: at the end of its block, and on the way out of the block by break,
// continue, goto or return, the newest variable first. gcc's rules, which
// these are:
//
//   - the variable's scope, for this, starts at its declaration: a goto back
//     to a label in front of the declaration leaves it, and a goto forward
//     into it enters it without anything being called;
//   - a return computes its value, then the calls are made, then the function
//     returns that value: a cleanup that changes the variable does not change
//     what was returned. The value of a statement expression is taken the
//     same way before the cleanups of its variables run;
//   - a computed goto, longjmp and exit call nothing;
//   - on anything but an automatic variable the attribute is ignored with a
//     warning, and the argument must be the name of a declared function.
//
// The lexer puts the function's name on the declaration (Node.Cleanup),
// semcheck replaces it by the call "function(&variable)", checked as any
// call, and the IR generator emits that call at every way out.
package main

import (
	"slices"
	"strings"
)

const cleanupIgnored = "'cleanup' attribute ignored"

// cleanupArg returns the function that the argument of a cleanup attribute
// names. It reports what is wrong with another argument.
func (l *lexer) cleanupArg(arg string, hasArg bool) (string, bool) {
	isName := arg != "" && !isDigit(arg[0])
	for i := 0; i < len(arg); i++ {
		isName = isName && (isLetter(arg[i]) || isDigit(arg[i]))
	}
	switch {
	case !hasArg || arg == "" || strings.Contains(arg, ","):
		l.Error("wrong number of arguments specified for 'cleanup' attribute")
	case !isName:
		l.Error("cleanup argument not an identifier")
	default:
		return arg, true
	}
	return "", false
}

// applyCleanup puts the cleanup attribute a on the declaration n.
func (l *lexer) applyCleanup(n *Node, a declAttr) {
	inFunction := len(l.frames) > 0 && !l.frame.structBody
	switch {
	case n.Kind == KindVarDecl && n.IsExtern:
		// Not a variable of this function or defined by this file; gcc says
		// nothing.
	case !inFunction || n.Kind != KindVarDecl || n.IsStatic:
		l.warn(cleanupIgnored)
	default:
		n.Cleanup = &Node{Kind: KindVar, Name: a.str, Pos: n.Pos}
	}
}

// checkCleanup checks the cleanup attribute of the local variable decl, which
// has just been declared, and makes the call of it.
func (st *symTable) checkCleanup(decl *Node, errs *[]string) {
	if decl.Cleanup == nil || decl.Cleanup.Kind != KindVar {
		return
	}
	fn := decl.Cleanup.Name
	decl.Cleanup = nil
	if sig := st.funcs[fn]; st.lookup(fn) != nil || sig == nil || sig.Predeclared {
		st.errorAt(decl, errs, "cleanup argument not a function")
		return
	}
	at := func(kind NodeKind, name string, children ...*Node) *Node {
		return &Node{Kind: kind, Name: name, Pos: decl.Pos, Children: children}
	}
	call := at(KindCall, fn, at(KindAddrOf, "", at(KindVar, decl.Name)))
	checkExpr(call, st, errs)
	decl.Cleanup = call
}

// liveCleanup is a variable in scope whose cleanup is to be called.
type liveCleanup struct {
	id   int // unique in the function
	call *Node
}

// gotoPad is a goto out of the scope of variables with cleanups: it jumps to
// code at the end of the function that makes the calls and goes on to the
// label, where the label's scope is known.
type gotoPad struct {
	label, pad string
	cleanups   []liveCleanup
	vlas       []IRAddr
}

// cleanupState is what the IR generator knows of the cleanups of a function.
type cleanupState struct {
	live    []liveCleanup            // oldest first
	n       int                      // ids given
	atLabel map[string][]liveCleanup // user label → live there
	pads    []gotoPad
}

// declareCleanup starts the scope of the cleanup of decl, if it has one.
func (g *irGen) declareCleanup(decl *Node) {
	if decl.Cleanup != nil && decl.Cleanup.Kind == KindCall {
		g.cleanup.n++
		g.cleanup.live = append(g.cleanup.live, liveCleanup{g.cleanup.n, decl.Cleanup})
	}
}

// runCleanups emits the calls for all but the oldest depth live variables,
// on the way to a place where only those are in scope.
func (g *irGen) runCleanups(depth int) {
	for i := len(g.cleanup.live) - 1; i >= depth; i-- {
		g.genExpr(g.cleanup.live[i].call)
	}
}

// holdValue returns a copy of the value v of type ct that no cleanup can
// change, if v is not one already.
func (g *irGen) holdValue(v IRAddr, ct *CType) IRAddr {
	ours := v.Kind == AddrLocal && strings.HasPrefix(v.Name, "#") // a slot of the compiler's
	switch {
	case ct.Kind == TypeStruct:
		if ours {
			return v
		}
		dst := g.allocStructSlot(ct.Tag)
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: v, Src2: constAddr(g.sizeof(ct))})
		return dst
	case v.Kind != AddrLocal && v.Kind != AddrGlobal || ours:
		return v
	case is128(ct.Kind):
		dst := g.alloc128Slot()
		g.storeLVal(lval{ct: ct, direct: dst}, v)
		return dst
	}
	op := IRCopy
	if isFPType(ct.Kind) {
		op = IRFCopy
	}
	dst := g.newTemp()
	g.emit(Quad{Op: op, Dst: dst, Src1: v})
	return dst
}

// gotoThroughPad emits the goto to the user label name for a place with live
// cleanups. It reports false, and emits nothing, where there are none.
func (g *irGen) gotoThroughPad(name string) bool {
	if len(g.cleanup.live) == 0 {
		return false
	}
	pad := g.newLabel()
	g.cleanup.pads = append(g.cleanup.pads, gotoPad{name, pad, slices.Clone(g.cleanup.live), slices.Clone(g.vlas)})
	g.emitJump(pad)
	return true
}

// genGotoPads emits the pads of the function, all of whose labels are known.
func (g *irGen) genGotoPads() {
	for _, p := range g.cleanup.pads {
		g.emitLabel(p.pad)
		target, common := g.cleanup.atLabel[p.label], 0
		for common < len(target) && common < len(p.cleanups) && target[common].id == p.cleanups[common].id {
			common++
		}
		for i := len(p.cleanups) - 1; i >= common; i-- {
			g.genExpr(p.cleanups[i].call)
		}
		if vlas, ok := g.labelVLAs[p.label]; ok && len(p.vlas) > len(vlas) {
			g.emit(Quad{Op: IRStackRestore, Src1: p.vlas[len(vlas)]})
		}
		g.emitJump("user_" + p.label)
	}
}
