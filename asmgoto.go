package main

import (
	"fmt"
	"strings"
)

// asmgoto.go — asm goto: a statement whose instructions may jump to labels of
// the function.
//
// The labels are the last children of the KindAsm, as goto statements, so that
// what looks at the jumps of a function sees them: a label that does not
// exist, or lies in the scope of a variable length array, is an error as for
// goto, and __label__ applies. In the template they are operands like the
// others, numbered after them: "%l2", "%l[name]".
//
// In the code the instructions do not jump to the label itself but to a stub
// behind the statement. The outputs are in registers then, and registers that
// the function has to preserve may hold operands, on this way out as on the
// other: the stub does what follows the instructions and goes on to the label.
// It is near, so that TBZ and TBNZ reach it in a function of any size.
//
//	    <instructions>          IRAsm, with the stubs as its labels
//	    <outputs, registers>
//	    jump done
//	stub:
//	    <outputs, registers>
//	    jump label
//	done:
//
// The IRAsm ends a basic block, and its successors are the quad after it and
// its labels: everything that follows the flow of the quads knows that much.
//
// In a nested function a label may be one of a function around it. gcc 13 takes
// that, and its code goes on behind the statement.
//
// A jump out of the scope of a variable length array releases it, like goto.
// A jump out of the scope of a variable with a cleanup does not call it: gcc
// does not either.

// asmGoto makes the statement n one with labels. Whatever its template is, it
// is a branch to all that looks at the code.
func asmGoto(l *lexer, n *Node, labels []*Node) *Node {
	l.checkGoto(labels)
	n.Children = append(n.Children, labels...)
	n.Asm.labels = len(labels)
	return n
}

// asmLabelNode is the label name of an asm goto.
func asmLabelNode(pos srcPos, name string) *Node {
	return &Node{Kind: KindGoto, Pos: pos, Name: name, Op: name}
}

// checkGoto checks that a statement has labels if it says goto, and only then.
func (l *lexer) checkGoto(labels []*Node) {
	msg := ""
	switch {
	case l.asmGoto && len(labels) == 0:
		msg = "asm goto without labels"
	case !l.asmGoto && len(labels) > 0:
		msg = "asm has labels and is not an 'asm goto'"
	default:
		return
	}
	here := l.srcPos
	l.srcPos = l.asmPos
	l.Error(msg)
	l.srcPos = here
}

// asmStubs returns the labels that the instructions of an IRAsm may jump to.
func (q Quad) asmStubs() []string {
	if q.Op != IRAsm || q.Src2.IVal == 0 {
		return nil // Extra is code
	}
	return strings.Fields(q.Extra)
}

// asmStubLabels returns names for the labels of the asm that is next in the
// file: in the code of the function, and in the text of the asm.
func (g *irGen) asmStubLabels(n int) (stubs []string, places []asmPlace) {
	for k := range n {
		stubs = append(stubs, g.newLabel())
		places = append(places, asmPlace{kind: asmJump, sym: fmt.Sprintf(asmLocalPrefix(targetSystem.format)+"gaston.asm.%d.%d", len(g.prog.Asms), k)})
	}
	return stubs, places
}

// asmLocalPrefix is what the name of a label begins with that only its file
// sees: ".L" for ELF and "L" for macOS.
func asmLocalPrefix(format objectFormat) string {
	if format == formatMachO {
		return "L"
	}
	return ".L"
}

// asmTarget is a place in the C code that the text of an asm names.
type asmTarget struct {
	section string
	code    *codeBuilder
	label   string
}

// asmTargets tells the assembler of the file where the stubs of the statement
// t will be. The code of a function may be generated twice; the last counts.
func (g *elfGen) asmTargets(q *Quad, t *asmText, section string) {
	stubs := q.asmStubs()
	for i, p := range t.place[len(t.place)-len(stubs):] {
		g.unit.targets[p.sym] = asmTarget{section, g.cb, g.irLabel(stubs[i])}
	}
}

// defineTargets gives the names of the stubs their places. loc returns the
// place of an offset in a section of the C code.
func (u *asmUnit) defineTargets(sections []*relSection, loc func(*relSection, uint64) asmLoc) error {
	for name, target := range u.targets {
		s := u.a.symbols[name]
		if s == nil {
			continue // the template does not use it
		}
		word, ok := target.code.labels[target.label]
		if !ok {
			return fmt.Errorf("undefined label %q", target.label)
		}
		for _, sec := range sections {
			if sec.name == target.section {
				s.kind, s.loc = asmLabelSym, loc(sec, uint64(word)*4)
			}
		}
	}
	return nil
}
