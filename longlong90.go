package main

import "strings"

// longlong90.go: "long long" is C99's.
//
// GCC has had the type in every mode since before C99, and it says so only
// when asked, by its class -Wlong-long:
//
//	ISO C90 does not support 'long long'        at "long long" in specifiers
//	use of C99 long long integer constant       at "1LL", in a #if too
//
// The class is on with -pedantic in C90 (-std=c89, -std=gnu89), where the two
// are pedwarns: errors with -pedantic-errors. -Wlong-long asks for them in
// any mode; from C99 on they are then plain warnings, whatever -pedantic-errors
// says. -Wno-long-long takes them out, __extension__ silences them, and a
// system header gets none: its "long long" is what makes <stdlib.h> usable
// with -std=c89 -pedantic-errors. A typedef of the type may be used freely.
//
// Not here: gcc's -Wc90-c99-compat, which gives the same messages as its own
// warnings in any mode, and -Wtraditional.

const (
	longLongSpecifier = "ISO C90 does not support 'long long'"
	longLongConstant  = "use of C99 long long integer constant"
)

func init() {
	offByDefault["long-long"] = []string{"pedantic"}
	// In front of the other things that ISO C90 does not support.
	warningClasses = append([]struct{ text, class string }{{longLongSpecifier, "long-long"}, {longLongConstant, "long-long"}}, warningClasses...)
}

// longLongSaid reports whether GCC speaks of long long with the options
// given, and whether what it says is a pedwarn.
func longLongSaid() (said, pedwarn bool) {
	c90 := cStd.version < "199901L" && warnOpts.enabled("pedantic")
	if on, set := warnOpts.named("long-long"); set {
		return on, on && c90
	}
	return c90, c90
}

// longLong reports msg, one of the two, at pos.
func (l *lexer) longLong(pos srcPos, msg string) {
	switch said, pedwarn := longLongSaid(); {
	case !said || l.scope.extension > 0 || inSystemHeader(pos.file, pos.line) || strings.HasPrefix(pos.file, "<"):
	case pedwarn:
		l.inlinePedwarn(pos, msg)
	default:
		defer func(at srcPos) { l.srcPos = at }(l.srcPos)
		l.srcPos = pos
		l.warn(msg)
	}
}

// longLongType is called with declaration specifiers that are complete. The
// second "long" is the last one that the lexer has read.
func (l *lexer) longLongType(ds *DeclSpec) {
	if ds.keywords[LONG] > 1 {
		l.longLong(l.old.longAt, longLongSpecifier)
	}
}

// longLongSuffix is called with an integer constant of the program, which the
// lexer has just read; longLong says that its suffix has "ll".
func (l *lexer) longLongSuffix(longLong bool) {
	if longLong {
		l.longLong(l.tokPos, longLongConstant)
	}
}

// longLongSuffix is called with the suffix of an integer constant in a #if.
func (e *ifEval) longLongSuffix(suffix string) {
	if !strings.Contains(strings.ToLower(suffix), "ll") {
		return
	}
	switch said, pedwarn := longLongSaid(); {
	case !said:
	case pedwarn:
		e.gnu = append(e.gnu, longLongConstant)
	default:
		e.warned = append(e.warned, longLongConstant)
	}
}
