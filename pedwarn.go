package main

import (
	"slices"
	"strings"
)

// pedwarn.go: what the options make of the diagnostics of old C, after gcc 13
// (TestOldCOptions has the measurements). warnopts.go decides: enabled, decide
// and pedanticError there. This file adds what these diagnostics need: the
// groups of options that stand for a class, the classes that depend on the
// standard, and the rule of C90.
//
// gcc has two kinds of them. A "pedwarn" is a warning that -pedantic-errors
// makes an error; most of what C99 removed is one in C99 and later. A plain
// warning stays one with -pedantic-errors; what C99 removed is that in C90,
// and gcc gives it only when an option asks. On both kinds the options act in
// this order:
//
//	-w                 nothing is reported
//	-Wno-name          nothing is reported, if name is the diagnostic's class
//	                   or, when no option names the class, the group it is in
//	-Werror=name       it is an error; so with the name of its group
//	-Wno-error=name    it is a warning, even with -pedantic-errors or -Werror;
//	                   the name of the group does not count here
//	-pedantic-errors   a pedwarn is an error
//	-Werror            it is an error

// warningGroups names, for a class of warnings, the options that turn it on or
// off when no option names the class itself, the nearest first: -Wall is
// -Wimplicit, which is -Wimplicit-int and -Wimplicit-function-declaration.
var warningGroups = map[string][]string{
	"implicit-function-declaration": {"implicit", "all"},
	"implicit-int":                  {"implicit", "all"},
	"return-type":                   {"all"},
	"missing-parameter-type":        {"extra"},
	"endif-labels":                  {"pedantic"},
	"trigraphs":                     {"all"},
}

// named returns what the options say about reporting class: -Wclass or
// -Wno-class, or else the same of the nearest group that an option names.
func (w *warningOptions) named(class string) (on, set bool) {
	if on, set = w.on[class]; set {
		return on, true
	}
	for _, group := range warningGroups[class] {
		if on, set = w.on[group]; set {
			return on, true
		}
	}
	return false, false
}

// asked reports that an option turns class on. gcc gives some warnings only
// then.
func (w *warningOptions) asked(class string) bool {
	on, _ := w.named(class)
	return on
}

// forced returns what the options say about class being an error:
// -Werror=class or -Wno-error=class, or else -Werror= of a group.
func (w *warningOptions) forced(class string) (isError, set bool) {
	if isError, set = w.asError[class]; set {
		return isError, true
	}
	for _, group := range warningGroups[class] {
		if w.asError[group] {
			return true, true
		}
	}
	return false, false
}

// spread applies -Werror=group to the classes of group: it undoes a
// -Wno-error=class that came before, unless an option names the class to turn
// it on or off.
func (w *warningOptions) spread(group string) {
	for class, groups := range warningGroups {
		if _, set := w.on[class]; !set && w.asError[group] && slices.Contains(groups, group) {
			delete(w.asError, class)
		}
	}
}

// strictly is -pedantic-errors among the options, once it has been read as
// -Wpedantic: for the -Wno-error= that came before it, of pedantic and of its
// classes, it is -Werror=pedantic.
func (w *warningOptions) strictly() {
	w.asError["pedantic"] = true
	w.spread("pedantic")
	delete(w.asError, "pedantic") // the option itself makes the errors
}

// classIn returns gcc's name for the warning msg, which the table calls class:
// for some the name depends on the standard and on the options.
func (w *warningOptions) classIn(msg, class string) string {
	c90 := cStd.version < "199901L"
	switch {
	case class == "return-type":
		// "return;" in a function with a value is the warning of
		// -Wreturn-type in C90. Otherwise these have the name only once an
		// option has set -Wreturn-type, or the -Wall that it is part of.
		if _, set := w.named(class); !set && !(c90 && strings.Contains(msg, "with no value")) {
			return ""
		}
	case c90 && strings.HasPrefix(msg, "return type defaults to"):
		if w.asked("return-type") {
			return "return-type"
		}
	case c90 && strings.HasPrefix(msg, "type of '"):
		return "missing-parameter-type"
	}
	return class
}

// removedInC99 says what becomes of msg, which reports something that C90
// allowed and C99 removed: 'E' for an error, 'w' for a warning that the options
// may still drop or make an error, 0 for nothing. In C99 and later it is an
// error with -pedantic-errors; in C90 it is a warning that an option must ask
// for.
func removedInC99(msg string) byte {
	switch {
	case cStd.version < "199901L":
		if !warnOpts.asked(warningClass(msg)) {
			return 0
		}
	case pedanticErrors && warnOpts.pedanticError(warningClass(msg)):
		return 'E'
	}
	return 'w'
}

// removedInC99At is removedInC99 for what stands at pos. In a system header
// nothing is an error that is one by -pedantic-errors alone: GCC reports its
// pedwarns as it reports warnings, and it reports none there.
func removedInC99At(pos srcPos, msg string) byte {
	sev := removedInC99(msg)
	if sev == 'E' && inSystemHeader(pos.file, pos.line) {
		sev = 'w'
	}
	return sev
}

// pedanticWhereUsed is l.pedantic for what GCC's preprocessor reports of the
// text of a string or character constant. One that a macro brings is reported
// where the program uses the macro, as GCC does: that the macro is a system
// header's does not excuse it there.
func (l *lexer) pedanticWhereUsed(msg string) {
	pos := l.srcPos
	if pos.call != nil {
		pos = pos.call.pos
	}
	l.inlinePedwarn(pos, msg)
}

// pedanticErrorAt reports whether what GCC warns of at pos, a pedwarn of
// class, is an error: -pedantic-errors makes it one, unless an option takes
// the class out or pos is in a system header, where GCC gives no warning and so
// no such error.
func pedanticErrorAt(pos srcPos, class string) bool {
	return pedanticErrors && warnOpts.pedanticError(class) && !inSystemHeader(pos.file, pos.line)
}
