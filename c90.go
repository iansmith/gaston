package main

import (
	"fmt"
	"os"
	"strings"
)

// c90.go: what C99 added to C90, as GCC 13 takes it in the C90 modes
// (-std=c89, -std=gnu89, -std=iso9899:199409).
//
// GCC has most of C99 in every mode and says so only under -pedantic, with
// "ISO C90 forbids ..." or "ISO C90 does not support ...". Some of these
// messages have a class of their own, which asks for them in any mode; c90Said
// is GCC's rule for those (pedwarn_c90), as longlong90.go has it for
// "long long".
//
// Statements:
//
//	ISO C90 forbids mixed declarations and code     [-Wdeclaration-after-statement]
//
// at a declaration that follows a statement of its block. A label is not a
// statement here: the declaration after one has a message of its own
// (labelOnDeclaration). Under -pedantic an __extension__ around the block
// silences it; one in front of the declaration itself does not. A declaration
// that the macro of a system header begins is reported where the macro is
// used.
//
//	'for' loop initial declarations are only allowed in C99 or C11 mode
//
// is an error of the C90 modes, with or without -pedantic, and -w does not
// take it out. A note follows the first one of a file.

const (
	mixedDeclarations  = "ISO C90 forbids mixed declarations and code"
	forDeclarationC90  = "'for' loop initial declarations are only allowed in C99 or C11 mode"
	forDeclarationNote = "use option '-std=c99', '-std=gnu99', '-std=c11' or '-std=gnu11' to compile your code"
)

func init() {
	offByDefault["declaration-after-statement"] = []string{"pedantic"}
	warningClasses = append([]struct{ text, class string }{{mixedDeclarations, "declaration-after-statement"}}, warningClasses...)
}

// c90Said reports whether GCC speaks of a C99 feature whose message has the
// class given, with the options given, and whether what it says is a pedwarn.
// -W<class> asks for the message in any mode; without it, C90 and -pedantic
// do. It is a pedwarn in C90 with -pedantic only.
func c90Said(class string) (said, pedwarn bool) {
	c90 := cStd.version < c99 && warnOpts.enabled("pedantic")
	if on, set := warnOpts.named(class); set {
		return on, on && c90
	}
	return c90, c90
}

// c90Feature reports msg, which has the class given, at pos. Inside an
// __extension__ GCC is not pedantic: -W<class> alone gives the message there,
// as a warning.
func (l *lexer) c90Feature(pos srcPos, class, msg string) {
	said, pedwarn := c90Said(class)
	if l.scope.extension > 0 {
		said, _ = warnOpts.named(class)
		pedwarn = false
	}
	if pos.file == "" {
		pos = l.srcPos
	}
	switch {
	case !said || inSystemHeader(pos.file, pos.line) || strings.HasPrefix(pos.file, "<"):
	case pedwarn:
		l.inlinePedwarn(pos, msg)
	default:
		defer func(at srcPos) { l.srcPos = at }(l.srcPos)
		l.srcPos = pos
		l.warn(msg)
	}
}

// The items of a block, as the grammar tells blockItem of them.
const (
	blockBegins = iota
	itemStatement
	itemLabel
	itemDeclaration
)

// blockItem is called when a block begins, and after each of its items; pos is
// where a declaration begins. A declaration is mixed with the code if the item
// before it in its own block is a statement.
func (l *lexer) blockItem(kind int, pos srcPos) {
	depth := len(l.localLabels)
	for len(l.old.code) <= depth {
		l.old.code = append(l.old.code, false)
	}
	if kind == itemDeclaration && l.old.code[depth] {
		if inSystemHeader(pos.file, pos.line) && pos.call != nil {
			pos = pos.call.pos // where the program uses the macro of a system header
		}
		l.c90Feature(pos, "declaration-after-statement", mixedDeclarations)
	}
	l.old.code[depth] = kind == itemStatement
}

// forDeclaration is called with the place of the declaration in the first
// clause of a for statement, which C90 does not have.
func (l *lexer) forDeclaration(pos srcPos) {
	if cStd.version >= c99 {
		return
	}
	defer func(at srcPos) { l.srcPos = at }(l.srcPos)
	if pos.file != "" {
		l.srcPos = pos
	}
	l.Error(forDeclarationC90)
	if !l.old.forNoted {
		l.old.forNoted = true
		fmt.Fprintf(os.Stderr, "%snote: %s\n", l.prefix(), forDeclarationNote)
	}
}
