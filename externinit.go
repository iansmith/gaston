package main

import "fmt"

// externInit is called for the declaration n of an object that has both
// extern and an initializer. At file scope it is a definition, with the
// linkage of an earlier declaration (C11 6.2.2p4, 6.9.2), and gcc warns. In a
// function it is an error: see checkStorage.
func (l *lexer) externInit(n *Node) {
	if !l.atFileScope() {
		return
	}
	l.warn(fmt.Sprintf("'%s' initialized and declared 'extern'", n.Name))
	earlier := l.sym.globals[n.Name]
	n.IsExtern, n.IsStatic = false, earlier != nil && earlier.isStatic
}
