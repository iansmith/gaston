package main

import (
	"fmt"
	"slices"
)

// locallabel.go: "__label__ a, b;" at the start of a block (GNU). The labels
// it declares belong to the block: a goto or &&a in the block, or in a block
// inside it, means the label a that is defined there, and the same name
// outside is another label. A macro that expands to a statement expression
// with a label in it can so be used twice in a function.
//
// The rest of the compiler knows the labels of a function only. When a block
// that declares labels is complete, its labels, gotos and label addresses
// with those names get a name of their own, "a.N", which no label of the
// source has. Blocks inside it that declare the same name were complete
// before it and have theirs already.

// localLabel declares the label name in the block that is being parsed.
func (l *lexer) localLabel(name string) {
	top := len(l.localLabels) - 1
	if slices.Contains(l.localLabels[top], name) {
		l.Error(fmt.Sprintf("duplicate label declaration '%s'", name))
		return
	}
	l.localLabels[top] = append(l.localLabels[top], name)
}

// localLabelsEnd is called when the declarations of labels at the start of a
// block have been read, with the token after them. A block that has some is
// an extension, which gcc reports once, at the last of them.
func (l *lexer) localLabelsEnd() {
	if len(l.localLabels[len(l.localLabels)-1]) == 0 {
		return
	}
	defer l.goTo(l.here())
	l.goTo(l.localLabelsAt)
	l.pedantic("ISO C forbids label declarations")
}

// bindLocalLabels renames the labels that the innermost open block declares,
// in items, the block's own, and forgets the block's declarations.
func (l *lexer) bindLocalLabels(items []*Node) {
	top := len(l.localLabels) - 1
	names := l.localLabels[top]
	l.localLabels = l.localLabels[:top]
	if len(names) == 0 {
		return
	}
	l.labelBlocks++
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case KindLabel, KindGoto, KindLabelAddr:
			if slices.Contains(names, n.Name) {
				n.Name = fmt.Sprintf("%s.%d", n.Name, l.labelBlocks)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
		walk(n.TypeofExpr)
	}
	for _, n := range items {
		walk(n)
	}
}
