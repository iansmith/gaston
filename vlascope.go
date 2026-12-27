package main

import (
	"fmt"
	"slices"
	"strings"
)

// vlascope.go — the storage of variable length arrays is released when their
// scope is left (C11 6.2.4p7).
//
// Each allocation is preceded by a copy of SP into a hidden local, and leaving
// the scope restores SP from it: at the end of the block, and before a break,
// continue or goto that leaves the block or goes back to before the
// declaration. A return needs nothing, the epilogue resets SP. As with gcc, a
// release also frees what alloca took after the array was allocated, and a
// computed goto releases nothing.

// userGoto is a goto whose label may not have been seen yet.
type userGoto struct {
	label string
	quad  int      // index of the IRStackRestore before the jump
	vlas  []IRAddr // live at the goto
}

// allocVLA allocates a variable length array in the current scope.
func (g *irGen) allocVLA(name string, bytes IRAddr, align int) {
	saved := g.addLocal(fmt.Sprintf("#sp.%d", g.tempN), leafCType(TypeUnsignedLong), 0)
	g.tempN++
	g.emit(Quad{Op: IRStackSave, Dst: saved})
	g.vlas = append(g.vlas, saved)
	g.addVLA(name, bytes, align)
}

// releaseVLAs emits the release of all but the oldest depth live arrays, on
// the way to a place where only those are live.
func (g *irGen) releaseVLAs(depth int) {
	if len(g.vlas) > depth {
		g.emit(Quad{Op: IRStackRestore, Src1: g.vlas[depth]})
	}
}

// scopeDepth is what is live where a scope starts: the number of variable
// length arrays, and of variables with a cleanup (cleanup.go).
type scopeDepth struct{ vlas, cleanups int }

func (g *irGen) scopeDepth() scopeDepth { return scopeDepth{len(g.vlas), len(g.cleanup.live)} }

// leaveScope ends a scope that was entered at depth: the cleanups of its
// variables are called, then its arrays released.
func (g *irGen) leaveScope(depth scopeDepth) {
	g.runCleanups(depth.cleanups)
	g.cleanup.live = g.cleanup.live[:depth.cleanups]
	g.releaseVLAs(depth.vlas)
	g.vlas = g.vlas[:depth.vlas]
}

func (g *irGen) genLabel(name string) {
	g.labelVLAs[name] = slices.Clone(g.vlas)
	g.cleanup.atLabel[name] = slices.Clone(g.cleanup.live)
	g.emitLabel("user_" + name)
}

func (g *irGen) genGoto(name string) {
	if g.genNonlocalGoto(name) {
		return
	}
	if g.gotoThroughPad(name) {
		return
	}
	g.jumpTo(name)
}

// jumpTo jumps to the user label name. No cleanup is called on the way.
func (g *irGen) jumpTo(name string) {
	g.gotos = append(g.gotos, userGoto{name, len(g.fn.Quads), slices.Clone(g.vlas)})
	if len(g.vlas) > 0 {
		g.emit(Quad{Op: IRStackRestore}) // completed by resolveGotos
	}
	g.emitJump("user_" + name)
}

// resolveGotos completes the gotos of a function, all of whose labels are
// known. checkJumps has made sure that every array live at a label is also live
// at the gotos to it.
func (g *irGen) resolveGotos() {
	for _, j := range g.gotos {
		target, ok := g.labelVLAs[j.label]
		if !ok {
			continue // reported when the jump is assembled
		}
		if len(j.vlas) > len(target) {
			g.fn.Quads[j.quad].Src1 = j.vlas[len(target)]
		}
	}
}

// ── semantic check ────────────────────────────────────────────────────────────

// jumpChecker finds labels, break and continue statements that are out of place,
// jumps to labels that do not exist, jumps into the scope of a variable with a variable length
// array in its type (C11 6.8.6.1p1, 6.8.4.2p2), whose size would not be set,
// and jumps into a statement expression, which has no value to arrive with.
type jumpChecker struct {
	scope  []*Node // such declarations in scope and open statement expressions, oldest first
	labels map[string][]*Node
	gotos  []scopedGoto // and uses of a label's address

	loops, switches int // around the statement
	st              *symTable
	errs            *[]string
}

type scopedGoto struct {
	stmt  *Node
	scope []*Node
}

// jumpsInto says what is wrong with a jump from a place with the scope from
// to one with the scope to, "" if nothing is.
func jumpsInto(from, to []*Node) string {
	for i, n := range to {
		switch {
		case i < len(from) && from[i] == n:
		case n.Kind == KindStmtExpr:
			return "jumps into a statement expression"
		default:
			return "jumps into the scope of a variable length array"
		}
	}
	return ""
}

func checkJumps(body *Node, in *nestInfo, st *symTable, errs *[]string) {
	c := &jumpChecker{labels: map[string][]*Node{}, st: st, errs: errs}
	c.walk(body, 0)
	for _, j := range c.gotos {
		to, defined := c.labels[j.stmt.Name]
		if !defined && in != nil && in.outer[j.stmt.Name] != nil {
			continue // of an enclosing function
		}
		if !defined {
			st.errorAt(j.stmt, errs, "label %s is not defined", sourceName(j.stmt.Name))
		} else if why := jumpsInto(j.scope, to); why != "" && j.stmt.Kind == KindGoto {
			st.errorAt(j.stmt, errs, "goto %s %s", sourceName(j.stmt.Name), why)
		}
	}
}

// walk visits n, which lies in a switch entered with inSwitch declarations in
// scope.
func (c *jumpChecker) walk(n *Node, inSwitch int) {
	if n == nil {
		return
	}
	depth := len(c.scope)
	switch n.Kind {
	case KindGoto, KindLabelAddr:
		c.gotos = append(c.gotos, scopedGoto{n, slices.Clone(c.scope)})
	case KindLabel:
		if _, dup := c.labels[n.Name]; dup {
			c.st.errorAt(n, c.errs, "duplicate label %s", sourceName(n.Name))
		}
		c.labels[n.Name] = slices.Clone(c.scope)
	case KindStmtExpr:
		c.scope = append(c.scope, n)
	case KindSwitch:
		inSwitch = depth
		c.switches++
		defer func() { c.switches-- }()
	case KindIteration, KindDoWhile, KindFor:
		c.loops++
		defer func() { c.loops-- }()
	case KindBreak:
		if c.loops+c.switches == 0 {
			c.st.errorAt(n, c.errs, "break statement not within loop or switch")
		}
	case KindContinue:
		if c.loops == 0 {
			c.st.errorAt(n, c.errs, "continue statement not within a loop")
		}
	case KindCase:
		if c.switches == 0 {
			c.st.errorAt(n, c.errs, "case or default label not within a switch statement")
		} else if why := jumpsInto(c.scope[:inSwitch], c.scope); why != "" {
			c.st.errorAt(n, c.errs, "switch %s", why)
		}
	}
	for i, child := range n.Children {
		if n.Kind == KindFor && i == 0 && child != nil && child.Kind == KindCompound {
			// The declarations of a for loop are in scope in all of it.
			for _, decl := range child.Children {
				c.walk(decl, inSwitch)
			}
			continue
		}
		c.walk(child, inSwitch)
	}
	switch n.Kind {
	case KindVarDecl:
		// The size of an array type that a declaration computes counts like
		// a variable of that type: a typedef declares nothing else. That of
		// a type name in an expression is set where it is used (withSizes).
		isSize := strings.HasPrefix(n.Name, sizeVarPrefix) && len(n.Children) > 0
		if variablyModified(typeOf(n), c.st.structDefs) || isSize {
			c.scope = append(c.scope, n)
		}
	case KindCompound, KindStmtExpr, KindFor:
		c.scope = c.scope[:depth]
	}
}

// variablyModified reports whether ct has a variable length array in it: is
// one or points to one, or to a function that returns such a pointer, or to a
// struct or union with such a member.
func variablyModified(ct *CType, defs map[string]*StructDef) bool {
	for ct != nil && ct.SizeVar == "" {
		switch {
		case ct.Kind == TypeStruct:
			return defs[ct.Tag] != nil && defs[ct.Tag].Variable
		case ct.Pointee == nil && ct.Fn != nil:
			ct = ct.Fn.Ret
		default:
			ct = ct.Pointee
		}
	}
	return ct != nil
}
