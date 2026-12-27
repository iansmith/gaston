package main

import (
	"fmt"
	"strings"
	"sync"
)

// gnuc.go: the GNU C that gaston takes and ISO C does not have, as GCC 13
// reports it when it is pedantic.
//
// Every form is one row of gnuForms and one call of gnuC where the form is
// recognized: the grammar for the syntax, the lexer for the words and the
// escapes, decl.go for what depends on a value. A form that the grammar does
// not have (a cast to a union) is a syntax error and has no row.

// gnuSyntax is a form of GNU C.
type gnuSyntax int

const (
	rangeDesignator    gnuSyntax = iota // [0 ... 3] = 1
	rangeCase                           // case 1 ... 3:
	omittedOperand                      // a ?: b
	statementExpr                       // ({ ...; })
	nestedFunction                      // int f(void) { int g(void) { ... } }
	nestedStorage                       // the declaration of g, auto int g(void);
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
	alignofExpr                         // _Alignof(x), which ISO C has for a type only
	assertString                        // _Static_assert(1);
	flexibleUse                         // a struct with a flexible array member as a member or an element
	c11Word                             // _Generic and the other keywords of C11, before C11
	c11Qualifier                        // _Atomic, before C11
	binaryConstant                      // 0b101, see binconst.go
	imaginaryConstant                   // 1.0i
	omittedName                         // int f(int) { return 0; }
	stdAttributes                       // [[a]]: stdattr.go
	boolC90                             // _Bool, before C99
	complexC90                          // _Complex, before C99
	complexInteger                      // _Complex int
	plainComplex                        // _Complex for _Complex double
	flexibleC90                         // int a[]; as the last member
	arrayWordsC90                       // int a[static const 2] in a parameter
	starC90                             // int a[*] in a parameter
	enumComma                           // a comma behind the last enumerator
	unnamedMember                       // struct { ... }; as a member
	typedefAgain                        // a typedef name declared twice for one type
	duplicateWord                       // const const
	duplicateQual                       // const T, with T const
	designatorC90                       // .a = and [1] = in an initializer
	fixedBase                           // enum e : short, before C2X
	onlyEllipsis                        // int f(...), before C2X
	forwardParams                       // int f(int n; int a[n], int n)
	literalStorage                      // (static int){1}, before C2X
	compoundLiteral                     // (int){1}, before C99
	nGnuSyntax
)

// gnuForm is what a pedantic GCC says of a form.
type gnuForm struct {
	says string // with %s for the word, the name or the character
	// ISO C lacks the form in the versions (__STDC_VERSION__) from "from" on
	// and before "until"; an empty one is no limit.
	from, until string
	// cpp is set for what GCC's preprocessor reports. Such a message has no
	// -W name: it is given when -Wpedantic is in force, and of the options
	// that make errors only -Werror and -pedantic-errors act on it.
	cpp bool
	// token is set for what the preprocessor reports of a token by itself:
	// where the token is written and not where its macro is used.
	token bool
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
	nestedFunction:     {says: "ISO C forbids nested functions"},
	nestedStorage:      {says: "invalid storage class for function '%s'"},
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
	alignofExpr:        {says: "ISO C does not allow '%s (expression)'"},
	assertString:       {says: "ISO C11 does not support omitting the string in '_Static_assert'", from: c11, until: c2x},
	flexibleUse:        {says: "invalid use of structure with flexible array member"},
	c11Word:            {says: "ISO C%s does not support '%s'", until: c11},
	c11Qualifier:       {says: "ISO C%s does not support the '%s' qualifier", until: c11},
	binaryConstant:     {says: "binary constants are a C2X feature or GCC extension", until: c2x, cpp: true, token: true},
	imaginaryConstant:  {says: "imaginary constants are a GCC extension", cpp: true, token: true},
	omittedName:        {says: "ISO C does not support omitting parameter names in function definitions before C2X", until: c2x},
	stdAttributes:      {says: "ISO C does not support '[[]]' attributes before C2X", until: c2x},
	boolC90:            {says: "ISO C90 does not support boolean types", until: c99},
	fixedBase:          {says: "ISO C does not support specifying 'enum' underlying types before C2X", until: c2x},
	forwardParams:      {says: "ISO C forbids forward parameter declarations"},
	onlyEllipsis:       {says: "ISO C requires a named argument before '...' before C2X", until: c2x},
	literalStorage:     {says: "ISO C forbids storage class specifiers in compound literals before C2X", from: c99, until: c2x},
	compoundLiteral:    {says: "ISO C90 forbids compound literals", until: c99},
	complexC90:         {says: "ISO C90 does not support complex types", until: c99},
	complexInteger:     {says: "ISO C does not support complex integer types"},
	plainComplex:       {says: "ISO C does not support plain 'complex' meaning 'double complex'"},
	flexibleC90:        {says: "ISO C90 does not support flexible array members", until: c99},
	arrayWordsC90:      {says: "ISO C90 does not support 'static' or type qualifiers in parameter array declarators", until: c99},
	starC90:            {says: "ISO C90 does not support '[*]' array declarators", until: c99},
	enumComma:          {says: "comma at end of enumerator list", until: c99},
	unnamedMember:      {says: "ISO C%s doesn't support unnamed structs/unions", until: c11},
	typedefAgain:       {says: "redefinition of typedef '%s'", until: c11},
	duplicateWord:      {says: "duplicate '%s' declaration specifier", until: c99},
	duplicateQual:      {says: "duplicate '%s'", until: c99},
	designatorC90:      {says: "ISO C90 forbids specifying subobject to initialize", until: c99},
}

// gnuWords are the words that are a form by themselves.
var gnuWords = map[string]gnuSyntax{
	"__int128":            int128Type,
	"__FUNCTION__":        functionName,
	"__PRETTY_FUNCTION__": functionName,
	"__func__":            functionNameC90,
	"_Generic":            c11Word,
	"_Static_assert":      c11Word,
	"_Alignas":            c11Word,
	"_Alignof":            c11Word,
	"_Thread_local":       c11Word,
	"_Atomic":             c11Qualifier,
	"_Bool":               boolC90,
	"_Complex":            complexC90,
	"__complex__":         complexC90,
	"__complex":           complexC90,
}

// isoAlignof are the spellings of the alignment operator that are ISO C's,
// the second from C23 on: __alignof__ takes an expression in GNU C without a
// word from GCC.
var isoAlignof = map[string]bool{"_Alignof": true, "alignof": true}

// pragmaUnits are the files in which the preprocessor met a pragma that GCC
// leaves to its compiler. Such a pragma is a token there: a file that has one
// and nothing else is not empty.
var pragmaUnits sync.Map

// compilerPragmas are those pragmas, and those of them that begin with GCC.
var compilerPragmas = map[string]bool{
	"pack": true, "weak": true, "redefine_extname": true, "scalar_storage_order": true, "message": true,
}

var compilerGCCPragmas = map[string]bool{
	"visibility": true, "diagnostic": true, "optimize": true, "target": true,
	"push_options": true, "pop_options": true, "reset_options": true,
	"ivdep": true, "unroll": true,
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
	if form == fileSemicolon && l.old.noDecl > 0 && pos == l.old.noDeclAt {
		l.old.noDecl = 0
		return // reported by attributeOnly
	}
	if pos.line == 0 {
		pos = l.srcPos
	}
	if f.cpp && !f.token && pos.call != nil {
		pos = pos.call.pos
	}
	switch {
	case inSystemHeader(pos.file, pos.line), l.scope.extension > 0:
		return
	case strings.HasPrefix(pos.file, "<"):
		return // the compiler's own text
	case f.until != "" && cStd.version >= f.until, cStd.version < f.from:
		return
	case f.cpp && !warnOpts.enabled("pedantic"):
		return
	}
	here := l.srcPos
	l.srcPos = pos
	l.pedantic(fmt.Sprintf(f.says, args...))
	l.srcPos = here
}

// gnuWord is called with every word of the source that is no macro, before
// the lexer knows what the word is. It notes in lval the spelling of an
// alignment operator that is ISO C's, for alignofExpr, and of a qualifier.
func (l *lexer) gnuWord(word string, lval *yySymType) {
	lval.sval = ""
	if isoAlignof[word] || qualifierWords[word] != 0 {
		lval.sval = word
	}
	switch form, ok := gnuWords[word]; {
	case !ok:
	case form == c11Word || form == c11Qualifier:
		l.gnuC(srcPos{}, form, cStd.year(), word)
	case form == complexC90:
		l.complexAt = l.srcPos
		l.gnuC(srcPos{}, form)
	case form == boolC90:
		l.gnuC(srcPos{}, form)
	default:
		l.gnuC(srcPos{}, form, word)
	}
}

// complexSpecifier is called with the type that the specifiers of a declaration
// or type name spell in keywords. GCC has its word where _Complex is.
func (l *lexer) complexSpecifier(ds *DeclSpec, ct *CType) {
	switch {
	case ds.keywords[COMPLEX] == 0 || !isComplexCT(ct):
	case len(ds.keywords) == 1:
		l.gnuC(l.complexAt, plainComplex)
	case !isFPType(complexPart(ct.Tag).Kind):
		l.gnuC(l.complexAt, complexInteger)
	}
}

// typedefDeclaredAt is called with every typedef name; again: this scope has it
// for the same type already. GCC says nothing if either declaration is a
// system header's.
func (l *lexer) typedefDeclaredAt(name string, pos srcPos, again bool) {
	if was := l.typedefAt[name]; again && !inSystemHeader(was.file, was.line) {
		l.gnuC(pos, typedefAgain, name)
	}
	if l.typedefAt == nil {
		l.typedefAt = make(map[string]srcPos)
	}
	l.typedefAt[name] = pos
}

// qualifier is the specifier that the qualifier word at pos, which means q, is.
func (l *lexer) qualifier(pos srcPos, word string, q qualifiers) specifier {
	return func(ds *DeclSpec) { ds.quals = l.addQualifier(pos, word, ds.quals, q) }
}

// addQualifier returns the qualifiers list, of a declaration, a pointer or an
// array parameter, with the word at pos added.
func (l *lexer) addQualifier(pos srcPos, word string, list, q qualifiers) qualifiers {
	if list&q != 0 {
		l.gnuC(pos, duplicateWord, word)
	}
	return list | q
}

// duplicateQuals is called with every declarator: the qualifiers that its
// specifiers name and the type among them has as well.
func (l *lexer) duplicateQuals(ds *DeclSpec, d *Declarator) {
	for i, name := range qualifierNames {
		if ds.named != nil && ds.quals&elemQuals(ds.named)&(1<<i) != 0 {
			l.gnuC(d.pos, duplicateQual, name)
		}
	}
}

// noreturnFunction is called with every declaration that is not of a
// parameter or a member. GCC has its word on _Noreturn for the function that
// is declared so and not for the keyword: a system header's macro for it does
// not hide it.
func (l *lexer) noreturnFunction(ds *DeclSpec, d *Declarator, ct *CType) {
	switch {
	case !ds.noreturn || ds.IsTypedef || ct == nil || !ct.IsFuncType:
	case d.Name == "main" && !freestanding:
		l.mainNoreturn(d)
	default:
		l.gnuC(d.pos, c11Word, cStd.year(), "_Noreturn")
	}
}

// year returns the name that GCC's messages have for the standard, of those
// before C11: 90 or 99.
func (s cStandard) year() string {
	if s.version < c99 {
		return "90"
	}
	return "99"
}

// alignofOperand is called with the alignment operator at pos whose operand is
// an expression; iso is what gnuWord noted of its spelling and mark what
// operandMark noted.
func (l *lexer) alignofOperand(pos srcPos, iso string, mark int) {
	l.notEvaluated(mark)
	if iso != "" {
		l.gnuC(pos, alignofExpr, iso)
	}
}

// compilerPragma is called with the tokens of a pragma that is executed.
func (p *preprocessor) compilerPragma(toks []ppTok) {
	if compilerPragmas[toks[0].text] || toks[0].text == "GCC" && len(toks) > 1 && compilerGCCPragmas[toks[1].text] {
		pragmaUnits.Store(p.files[0].name, true)
	}
}

// flexible reports whether the struct or union with this tag is a struct that
// ends in a flexible array member or a union that has such a struct as a member
// (GCC's flexible_array_type_p).
func (l *lexer) flexible(tag string) bool {
	sd := l.sym.structDefs[tag]
	switch {
	case sd == nil || len(sd.Fields) == 0:
		return false
	case !sd.IsUnion:
		return sd.Fields[len(sd.Fields)-1].IsFlexArray
	}
	for _, f := range sd.Fields {
		if f.Type == TypeStruct && l.flexible(f.StructTag) {
			return true
		}
	}
	return false
}

// arrayElement is called with the element type of an array that is declared.
func (l *lexer) arrayElement(ct *CType) {
	if ct != nil && ct.Kind == TypeStruct && l.flexible(ct.Tag) {
		l.gnuC(srcPos{}, flexibleUse)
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

// endOfUnit is called at the end of the file, where what depends on the whole
// of it is known (inlinefn.go), with its declarations; it returns those that
// the pragmas add (pragmasym.go). A file is empty to GCC if it has no token
// at all: ";" alone is a fileSemicolon.
func (l *lexer) endOfUnit(decls []*Node) (added []*Node) {
	added = l.pragmaUnit(decls)
	l.inlineUnit(decls)
	if _, pragma := pragmaUnits.Load(l.file); l.prevTok2 == 0 && !pragma {
		l.gnuC(srcPos{}, emptyUnit)
	}
	return added
}

// unnamedParams is called with the declarator of a function definition. A
// parameter that the function does not use may go without a name in C2X, and
// in GNU C before.
func (l *lexer) unnamedParams(d *Declarator) {
	params := d.derivs[0].params
	if len(params) == 1 && params[0].Type == TypeVoid && params[0].CT == nil {
		return // "(void)": no parameter
	}
	for _, p := range params {
		if p.Name == "" {
			l.gnuC(p.Pos, omittedName)
		}
	}
}

// arrayBound is called with the constant bound n of the array that d declares,
// or of an array type if d has no name. The array is where its name is: one
// that a system header's macro declares is that header's.
func (l *lexer) arrayBound(d *Declarator, n int) {
	switch {
	case n != 0:
	case d.Name == "":
		l.gnuC(srcPos{}, zeroSizeType)
	default:
		l.gnuC(d.pos, zeroSizeArray, d.Name)
	}
}

// namedMembers is called with the members of a struct or union that is defined.
// One of them has to have a name. Those of an anonymous struct or union count
// since C11, which has them, whatever they are. A struct that ends in a
// flexible array member is no member of a struct in ISO C.
func (l *lexer) namedMembers(isUnion bool, members []*Node) {
	for _, m := range members {
		if !isUnion && m.Type == TypeStruct && l.flexible(m.StructTag) {
			l.gnuC(m.Pos, flexibleUse)
		}
	}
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
