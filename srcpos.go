package main

import "fmt"

// srcpos.go: the source positions of semantic errors.
//
// The lexer gives every token its position, grammar.y passes it on to the
// nodes. semCheck and what it calls append plain messages to one list; enter
// and leave say which node is being checked and put its position in front of
// the messages that were added meanwhile.

// srcPos is a line of a source file, the zero value an unknown one.
type srcPos struct {
	file string
	line int
}

// enter makes pos the current position. The caller passes the result, the
// position until then, to leave. Without a position of its own, as in nodes
// that the compiler made, a node has that of the node around it.
func (st *symTable) enter(pos srcPos, errs *[]string) (outer srcPos) {
	st.locate(errs)
	outer = st.pos
	if pos.line > 0 {
		st.pos = pos
	}
	return outer
}

func (st *symTable) leave(outer srcPos, errs *[]string) {
	st.locate(errs)
	st.pos = outer
}

// locate puts the current position in front of the new messages in errs. Lists
// other than semCheck's belong to expressions checked on trial.
func (st *symTable) locate(errs *[]string) {
	if errs != st.errs {
		return
	}
	for ; st.located < len(*errs); st.located++ {
		(*errs)[st.located] = st.pos.prefix() + (*errs)[st.located]
	}
}

func (p srcPos) prefix() string {
	if p.line == 0 {
		return "gaston: "
	}
	return fmt.Sprintf("%s:%d: ", p.file, p.line)
}

// errorAt reports an error at n.
func (st *symTable) errorAt(n *Node, errs *[]string, format string, args ...any) {
	outer := st.enter(n.Pos, errs)
	*errs = append(*errs, fmt.Sprintf(format, args...))
	st.leave(outer, errs)
}

// warn reports something that does not stop the compilation.
func (st *symTable) warn(msg string) {
	st.warnings = append(st.warnings, st.pos.prefix()+"warning: "+msg)
}
