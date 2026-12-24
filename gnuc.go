package main

import (
	"fmt"
	"strings"
)

// gnuc.go: the GNU C that gaston takes and ISO C does not have, as GCC 13
// reports it when it is pedantic.
//
// Every form is one row of gnuForms and one call of gnuC where the form is
// recognized: the grammar for the syntax, the lexer for the words and the
// escapes, decl.go for what depends on a value. A form that the grammar does
// not have (a nested function, a binary constant, a cast to a union) is a
// syntax error and has no row.

// gnuSyntax is a form of GNU C.
type gnuSyntax int

const (
	rangeDesignator    gnuSyntax = iota // [0 ... 3] = 1
	rangeCase                           // case 1 ... 3:
	omittedOperand                      // a ?: b
	statementExpr                       // ({ ...; })
	labelAddress                        // &&label
	computedGoto                        // goto *p;
	emptyBraces                         // = { }
	fileSemicolon                       // ";" between two declarations of a file
	labelAtEnd                          // { ...; out: }
	labelOnDeclaration                  // out: int x;
	labelDeclaration                    // __label__ out;
	emptyUnit                           // a file without a token
	functionName                        // __FUNCTION__ and __PRETTY_FUNCTION__
	functionNameC90                     // __func__
	int128Type                          // __int128
	zeroSizeArray                       // int a[0];
	zeroSizeType                        // sizeof(int[0])
	noMembers                           // struct s { };
	noNamedMembers                      // struct s { int : 3; };
	enumForward                         // enum e; with the constants further down
	wideEnumerator                      // enum { A = 0x100000000 }
	gnuEscape                           // "\e"
	mdEscape                            // "\(": written in GCC's machine descriptions
	nGnuSyntax
)

// gnuForm is what a pedantic GCC says of a form.
type gnuForm struct {
	says  string // with %s for the word, the name or the character
	until string // ISO C has the form from this __STDC_VERSION__ on; none if empty
	// cpp is set for what GCC's preprocessor reports. Such a message has no
	// -W name: it is given when -Wpedantic is in force, and of the options
	// that make errors only -Werror and -pedantic-errors act on it.
	cpp bool
}

const (
	c99 = "199901L"
	c11 = "201112L"
	c2x = "202000L"
)

var gnuForms = [nGnuSyntax]gnuForm{
	rangeDesignator:    {says: "ISO C forbids specifying range of elements to initialize"},
	rangeCase:          {says: "range expressions in switch statements are non-standard"},
	omittedOperand:     {says: "ISO C forbids omitting the middle term of a '?:' expression"},
	statementExpr:      {says: "ISO C forbids braced-groups within expressions"},
	labelAddress:       {says: "taking the address of a label is non-standard"},
	computedGoto:       {says: "ISO C forbids 'goto *expr;'"},
	emptyBraces:        {says: "ISO C forbids empty initializer braces before C2X", until: c2x},
	fileSemicolon:      {says: "ISO C does not allow extra ';' outside of a function"},
	labelAtEnd:         {says: "label at end of compound statement", until: c2x},
	labelOnDeclaration: {says: "a label can only be part of a statement and a declaration is not a statement", until: c2x},
	labelDeclaration:   {says: "ISO C forbids label declarations"},
	emptyUnit:          {says: "ISO C forbids an empty translation unit"},
	functionName:       {says: "ISO C does not support '%s' predefined identifier"},
	functionNameC90:    {says: "ISO C90 does not support '%s' predefined identifier", until: c99},
	int128Type:         {says: "ISO C does not support '%s' types"},
	zeroSizeArray:      {says: "ISO C forbids zero-size array '%s'"},
	zeroSizeType:       {says: "ISO C forbids zero-size array"},
	noMembers:          {says: "%s has no members"},
	noNamedMembers:     {says: "%s has no named members"},
	enumForward:        {says: "ISO C forbids forward references to 'enum' types"},
	wideEnumerator:     {says: "ISO C restricts enumerator values to range of 'int' before C2X", until: c2x},
	gnuEscape:          {says: "non-ISO-standard escape sequence, '\\%c'", cpp: true},
	mdEscape:           {says: "unknown escape sequence: '\\%c'", cpp: true},
}

// gnuWords are the words that are a form by themselves.
var gnuWords = map[string]gnuSyntax{
	"__int128":            int128Type,
	"__FUNCTION__":        functionName,
	"__PRETTY_FUNCTION__": functionName,
	"__func__":            functionNameC90,
}

// gnuEscapes are the characters that GNU C has an escape sequence for.
var gnuEscapes = map[byte]gnuSyntax{
	'e': gnuEscape, 'E': gnuEscape,
	'(': mdEscape, '{': mdEscape, '[': mdEscape, '%': mdEscape,
}

// The messages of the compiler proper are -Wpedantic's, by the longest part of
// each that is the same for every name.
func init() {
	for _, f := range gnuForms {
		if f.cpp {
			continue
		}
		text := ""
		for _, part := range strings.Split(f.says, "%s") {
			if len(part) > len(text) {
				text = part
			}
		}
		warningClasses = append(warningClasses, struct{ text, class string }{text, "pedantic"})
	}
}

// gnuC reports form at pos, or where the lexer is if pos is the zero value, as
// GCC does: not in a system header, not in the operand of __extension__ and not
// under a standard that has the form. It is a warning with -pedantic, an error
// with -pedantic-errors and nothing without either. To the preprocessor, what
// comes from a macro is where the macro is used: an escape sequence that a
// macro of a system header has is reported in the file that uses it.
func (l *lexer) gnuC(pos srcPos, form gnuSyntax, args ...any) {
	f := gnuForms[form]
	if pos.line == 0 {
		pos = l.srcPos
	}
	if f.cpp && pos.call != nil {
		pos = pos.call.pos
	}
	switch {
	case systemHeaders[pos.file], l.scope.extension > 0:
		return
	case f.until != "" && cStd.version >= f.until:
		return
	case f.cpp && !warnOpts.enabled("pedantic"):
		return
	}
	here := l.srcPos
	l.srcPos = pos
	l.pedantic(fmt.Sprintf(f.says, args...))
	l.srcPos = here
}

// gnuWord is called with every word of the source that is no macro.
func (l *lexer) gnuWord(word string) {
	if form, ok := gnuWords[word]; ok {
		l.gnuC(srcPos{}, form, word)
	}
}

// gnuEscapeChar is called with the character after the backslash of a simple
// escape sequence.
func (l *lexer) gnuEscapeChar(c byte) {
	if form, ok := gnuEscapes[c]; ok {
		l.gnuC(srcPos{}, form, c)
	}
}

// escape is called with the character after a backslash in a constant of #if,
// which the preprocessor evaluates by itself. A character that no escape
// sequence has stands for itself, which GCC always reports.
func (e *ifEval) escape(c byte) {
	form, gnu := gnuEscapes[c]
	switch {
	case gnu && !warnOpts.enabled("pedantic"):
	case gnu:
		e.gnu = append(e.gnu, fmt.Sprintf(gnuForms[form].says, c))
	case !strings.ContainsRune(`abtnvfr01234567xuU\'"?`, rune(c)):
		e.gnu = append(e.gnu, fmt.Sprintf(gnuForms[mdEscape].says, c))
	}
}

// afterLabel is called with the items of a block that precede a declaration or
// the closing brace. If the last one is a label, no statement follows it, which
// only C23 allows; form says what does. The grammar gives such a label an empty
// statement. GCC reports the declaration, and the label at the end of a block.
func (l *lexer) afterLabel(items []*Node, form gnuSyntax) {
	if len(items) == 0 {
		return
	}
	switch last := items[len(items)-1]; last.Kind {
	case KindLabel, KindCase:
		s := last.Children[len(last.Children)-1]
		switch {
		case s.Kind != KindExprStmt || len(s.Children) > 0:
		case form == labelAtEnd:
			l.gnuC(last.Pos, form)
		default:
			l.gnuC(srcPos{}, form)
		}
	}
}

// endOfUnit is called at the end of the file. A file is empty to GCC if it has
// no token at all: ";" alone is a fileSemicolon.
func (l *lexer) endOfUnit() {
	if l.prevTok2 == 0 {
		l.gnuC(srcPos{}, emptyUnit)
	}
}

// arrayBound is called with the constant bound n of the array that is declared
// as name, or of an array type if name is empty.
func (l *lexer) arrayBound(name string, n int) {
	switch {
	case n != 0:
	case name == "":
		l.gnuC(srcPos{}, zeroSizeType)
	default:
		l.gnuC(srcPos{}, zeroSizeArray, name)
	}
}

// namedMembers is called with the members of a struct or union that is defined.
// One of them has to have a name. Those of an anonymous struct or union count
// since C11, which has them, whatever they are.
func (l *lexer) namedMembers(isUnion bool, members []*Node) {
	for _, m := range members {
		if m.Name != "" || m.Type == TypeStruct && cStd.version >= c11 {
			return
		}
	}
	kind, form := "struct", noMembers
	if isUnion {
		kind = "union"
	}
	if len(members) > 0 {
		form = noNamedMembers
	}
	l.gnuC(srcPos{}, form, kind)
}

// enumTag is called with the type that a tag used without a list of constants
// has, nil if it is new. An enum is declared with its constants in ISO C.
func (l *lexer) enumTag(ct *CType) {
	if ct == nil || ct.Kind == TypeVoid {
		l.gnuC(srcPos{}, enumForward)
	}
}

// enumValue is called with the value of an enumeration constant, which is an
// int before C23.
func (l *lexer) enumValue(val int) {
	if val != int(int32(val)) {
		l.gnuC(srcPos{}, wideEnumerator)
	}
}
