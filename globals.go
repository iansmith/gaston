// globals.go — what all declarations of a file-scope name say together: the one
// object they declare, and the linkage of a function.
package main

import "fmt"

// mergeGlobals leaves one entry for each object, however often it is declared:
// its initialized definition, else a tentative one, else a declaration
// (C11 6.9.2). What any declaration says about linkage, alignment, section and
// the bound of an array holds for the object. The entry stays where the first
// declaration was.
func mergeGlobals(globals []IRGlobal) []IRGlobal {
	rank := func(g *IRGlobal) int {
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
		i, dup := at[g.Name]
		if !dup {
			at[g.Name] = len(out)
			out = append(out, g)
			continue
		}
		keep, other := out[i], g
		if rank(&other) > rank(&keep) {
			keep, other = other, keep
		}
		keep.Align = max(keep.Align, other.Align)
		if keep.Debug == nil || other.Debug != nil && other.Size > keep.Size && len(keep.InitData) == 0 {
			keep.Debug = other.Debug // it has the bound
		}
		if len(keep.InitData) == 0 {
			// An array without a bound has the size of at most one element.
			keep.Size = max(keep.Size, other.Size)
		}
		keep.IsStatic = keep.IsStatic || other.IsStatic
		keep.IsWeak = keep.IsWeak || other.IsWeak
		if keep.SectionName == "" {
			keep.SectionName = other.SectionName
		}
		out[i] = keep
	}
	return out
}

// linkage is what the file-scope declarations of a function say about it.
type linkage struct {
	internal bool // one is static
	external bool // one is not inline, or is extern
	inline   bool // one is inline
	gnu      gnuLinkage
}

// noteLinkage records the specifiers of a file-scope declaration of the function
// name.
func (l *lexer) noteLinkage(ds *DeclSpec, name string) {
	k := l.linkage[name]
	if k == nil {
		k = &linkage{}
		l.linkage[name] = k
	}
	if ds.IsStatic && k.external && !k.internal {
		l.Error(fmt.Sprintf("static declaration of '%s' follows non-static declaration", name))
	}
	gnu := l.gnuInlineHere(ds, name)
	l.noteGNUInline(k, ds, name, gnu)
	k.internal = k.internal || ds.IsStatic
	k.external = k.external || !ds.IsInline || ds.IsExtern != gnu // in GNU C90 "extern inline" is the one that is not
	k.inline = k.inline || ds.IsInline
}

// funcLinkage gives every declaration of a function the linkage that they have
// together, and finds the inline definitions that do not define the function
// outside this file. In C99 that is a definition whose declarations are all
// inline and not extern (C11 6.7.4p7). In GNU C90, and with the attribute
// gnu_inline, it is one that is itself "extern inline", if no declaration is
// inline without extern, or one that another definition follows (inlinegnu.go).
//
// As in GCC with optimization, the file's calls of such a function run a local
// copy of the definition (inlineCopy), and its address is that of the external
// definition, which some other file must have.
func (l *lexer) funcLinkage(decls []*Node) {
	everyFile := make(map[string]bool) // functions with a definition that is not "extern inline"
	for _, n := range decls {
		if n.Kind == KindFunDecl && !n.IsExtern && !n.InlineOnly {
			everyFile[n.Name] = true
		}
	}
	for _, n := range decls {
		k := l.linkage[n.Name]
		if n.Kind != KindFunDecl || k == nil {
			continue
		}
		n.IsStatic = n.IsStatic || k.internal
		if n.IsExtern {
			continue
		}
		s := l.symAttrs[n.Name]
		n.OnDemand = onDemand(n, k.inline, s)
		gnu := cStd.gnuInline() || s != nil && s.GNUInline
		switch {
		case n.IsStatic:
			n.InlineOnly = false
		case !gnu:
			n.InlineOnly = !k.external
		case k.gnu.external && !everyFile[n.Name]:
			n.InlineOnly = false
		}
	}
}

// inlineSuffix ends the name of a local copy.
const inlineSuffix = ".inline"

// inlineCopy returns the name to call the function name by. If this file has
// only an inline definition of it, that is a local copy, which is generated when
// the first call needs it.
func (g *irGen) inlineCopy(name string) string {
	def := g.inlineOnly[name]
	if def == nil {
		return name
	}
	copied := name + inlineSuffix
	if !g.funcNames[copied] {
		g.funcNames[copied] = true
		n := *def
		n.Name, n.IsStatic, n.IsWeak = copied, true, false
		g.inlineCopies = append(g.inlineCopies, &n)
	}
	return copied
}
