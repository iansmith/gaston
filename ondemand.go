// ondemand.go — the functions that are compiled only if something refers to
// them.
//
// gcc compiles a static function that is declared inline, in any of its
// declarations or with the attribute always_inline, only if the code and the
// data that it emits refer to it: by a call or by its address, in a function
// that is itself compiled or in an initializer. At -O0 too, and a header's
// functions depend on it: one that nothing calls may call a function that the
// program does not have. The attribute "used" keeps such a function, and so
// does being a constructor or a destructor, or the target of an alias.
//
// So these are generated after the others, each when the first reference to it
// has been generated, and a reference in a statement that is left out
// (deadcode.go) or in an operand that is not evaluated is none. The functions
// then go back into the order of the file.

package main

import (
	"slices"
)

// onDemand reports whether the definition n is compiled only if something
// refers to it. declaredInline says that a declaration of the function has
// the specifier.
func onDemand(n *Node, declaredInline bool, s *SymbolAttrs) bool {
	if !n.IsStatic || s != nil && (s.Used || s.InitArray != "" || s.FiniArray != "") {
		return false
	}
	return declaredInline || s != nil && s.AlwaysInline
}

// namesFunction reports whether the expression n is the name of a function and
// no more: as a statement, "(void)f;" is no reference to f.
func (g *irGen) namesFunction(n *Node) bool {
	for n.Kind == KindCast && n.Type == TypeVoid || n.Kind == KindAddrOf {
		n = n.Children[0]
	}
	return n.Kind == KindVar && g.isFuncName(n)
}

// A demand is the state of the on-demand functions of a translation unit.
type demand struct {
	waiting map[string]*Node // not referred to so far
	queue   []*Node          // referred to, in that order
	next    int              // of queue: the first that is not generated
	funcs   int              // the generated functions that have been searched
	globals int              // and the objects
	copies  int              // the copies of inline definitions that are generated (globals.go)
}

// need notes a reference to the symbol name.
func (d *demand) need(name string) {
	if def := d.waiting[name]; def != nil {
		delete(d.waiting, name)
		d.queue = append(d.queue, def)
	}
}

// search looks for references in what was generated since the last call.
func (d *demand) search(p *IRProgram) {
	if len(d.waiting) == 0 {
		return
	}
	for ; d.funcs < len(p.Funcs); d.funcs++ {
		for i := range p.Funcs[d.funcs].Quads {
			q := &p.Funcs[d.funcs].Quads[i]
			if q.Op == IRCall || q.Op == IRFuncAddr {
				d.need(q.Extra)
			}
			for _, a := range [...]*IRAddr{&q.Dst, &q.Src1, &q.Src2} {
				if a.Kind == AddrGlobal {
					d.need(a.Name)
				}
			}
		}
	}
	for ; d.globals < len(p.Globals); d.globals++ {
		for _, r := range p.Globals[d.globals].InitRelocs {
			d.need(r.Label)
		}
	}
}

// genOnDemand generates the on-demand functions that the program refers to,
// and those that these refer to.
func (g *irGen) genOnDemand(d *demand, asmLabels map[string]string) {
	// The target of an alias is the name of a symbol, which an asm label
	// makes another than the function's.
	for _, a := range g.prog.Aliases {
		d.need(a.Target)
		for name, symbol := range asmLabels {
			if symbol == a.Target {
				d.need(name)
			}
		}
	}
	for {
		for ; d.copies < len(g.inlineCopies); d.copies++ { // a copy may call for more
			g.genFunc(g.inlineCopies[d.copies])
		}
		d.search(g.prog)
		if d.next == len(d.queue) {
			return
		}
		g.warnUnused(d.queue[d.next])
		g.genFunc(d.queue[d.next])
		d.next++
	}
}

// inFileOrder puts the functions that the file defines into the order of
// their definitions, before any other.
func (g *irGen) inFileOrder(decls []*Node) {
	order := map[string]int{}
	for i, decl := range decls {
		if decl.Kind == KindFunDecl && !decl.IsExtern && !decl.InlineOnly {
			order[decl.Name] = i + 1
		}
	}
	place := func(f *IRFunc) int {
		if i := order[f.Name]; i > 0 {
			return i
		}
		return len(decls) + 1
	}
	slices.SortStableFunc(g.prog.Funcs, func(a, b *IRFunc) int { return place(a) - place(b) })
}
