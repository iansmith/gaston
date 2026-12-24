package main

// proto23.go: function declarators of C2X, as GCC 13 has them.
//
//   - "int f()" is "int f(void)" there: a call with arguments is an error and
//     so is "int f(int)" beside it. In the older modes it says nothing of the
//     parameters.
//   - "int f(...)" needs no named parameter. GCC takes it in every mode, with
//     a pedwarn of -pedantic before C2X. va_start then needs one argument only
//     (<stdarg.h>).
//   - A definition with an identifier list, "int f(a) int a; { }", is still
//     compiled, with "old-style function definition", a pedwarn of C2X.
//     -Wold-style-definition asks for it in the older modes, where it is a
//     warning and "int f() { }" is such a definition as well.

const oldStyleDefinition = "old-style function definition"

func init() {
	warningClasses = append([]struct{ text, class string }{{oldStyleDefinition, "old-style-definition"}}, warningClasses...)
}

// emptyIsVoid reports whether "()" declares a function without parameters.
func emptyIsVoid() bool { return cStd.version >= c2x }

// oldStyle is called with the declarator of an old-style function definition.
func (l *lexer) oldStyle(d *Declarator) {
	switch {
	case cStd.version >= c2x:
		l.inlinePedwarn(d.pos, oldStyleDefinition)
	case warnOpts.asked("old-style-definition") && !inSystemHeader(d.pos.file, d.pos.line):
		l.at(d.pos, func() { l.warn(oldStyleDefinition) })
	}
}
