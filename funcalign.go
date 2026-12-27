// funcalign.go — __attribute__((aligned(N))) on a function.
//
// The attribute on any declaration of a function gives its first instruction
// an address that is a multiple of N, and from that declaration on _Alignof of
// the function is N (gcc.c-torture's align-3). N below an instruction's size leaves the
// alignment at 4, as in gcc. The section of the function gets the largest
// alignment of its functions, which the linker keeps.
package main

import "strings"

// alignFunc records the aligned attribute of a declaration of the function
// name.
func (l *lexer) alignFunc(name string, align int) {
	s := l.symAttrs[name]
	if s == nil {
		s = &SymbolAttrs{}
		l.symAttrs[name] = s
	}
	s.FuncAlign = max(s.FuncAlign, align)
}

// noteAligned records the declaration n of a function for alignHere.
func (st *symTable) noteAligned(n *Node) {
	if st.alignedFuncs == nil {
		st.alignedFuncs = make(map[string][]*Node)
	}
	st.alignedFuncs[n.Name] = append(st.alignedFuncs[n.Name], n)
}

// alignHead gives the definition n of a function, whose body begins, the
// alignment that the attributes in its head ask for, so that the body sees it.
// All of them are applied at the end of the body.
func (l *lexer) alignHead(n *Node) {
	f := &l.frame
	if len(l.frames) > 0 {
		f = &l.frames[len(l.frames)-1] // the "{" was read ahead
	}
	for _, a := range f.attrs {
		if a.kind == attrAligned {
			n.Align = max(n.Align, a.num)
		}
	}
}

// alignHere returns what _Alignof says of the function name: the alignment
// that the declarations so far give it. A later one may raise it.
func (st *symTable) alignHere(name string) int {
	align := funcAlign
	for _, n := range st.alignedFuncs[name] {
		align = max(align, n.Align)
	}
	return align
}

// funcAlignOf returns the alignment of the function name: where its code
// starts.
func funcAlignOf(attrs map[string]*SymbolAttrs, name string) int {
	name, _, _ = strings.Cut(name, ".") // a copy of an inline function, or a static in a block
	if a := attrs[name]; a != nil {
		return max(a.FuncAlign, funcAlign)
	}
	return funcAlign
}

// alignCode pads the code with NOPs up to a multiple of align bytes, for the
// function that follows.
func (cb *codeBuilder) alignCode(align int) {
	for len(cb.instrs)*4%align != 0 {
		cb.emit(encNOP())
	}
}

// sectionAlign returns the alignment of a section that holds the code of fns.
func sectionAlign(fns []*IRFunc) uint64 {
	align := funcAlign
	for _, fn := range fns {
		align = max(align, fn.Align)
	}
	return uint64(align)
}
