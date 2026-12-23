package main

import (
	"fmt"
	"strconv"
	"strings"
)

// GCC __attribute__((...)) handling.
//
// An attribute may stand almost anywhere in a declaration, alone or in a list,
// so the grammar does not see most of them. The lexer collects the attributes
// of the current declaration, with the declarator each belongs to, and
// applyAttrs puts them on the nodes when the parser has reduced the
// declaration. What nothing consumes by the end of the declaration is an error.
//
// The exceptions are packed and aligned next to a struct or union body. They
// belong to the type and reach the grammar as ATTR_PACKED and ATTR_ALIGNED.

type attrKind int

const (
	attrPacked attrKind = iota + 1
	attrAligned
	attrWeak
	attrAlias
	attrSection
	attrVisibility
	attrConstructor
	attrDestructor
	attrGNUInline
	attrThread // not an attribute but a storage class: __thread, _Thread_local
)

// attrKinds lists the attributes gaston acts on. Each is also accepted as
// __name__. Any other attribute is ignored.
var attrKinds = map[string]attrKind{
	"packed":     attrPacked,
	"aligned":    attrAligned,
	"weak":       attrWeak,
	"alias":      attrAlias,
	"section":    attrSection,
	"visibility": attrVisibility,

	"constructor": attrConstructor,
	"destructor":  attrDestructor,

	"gnu_inline": attrGNUInline,
}

// ELF st_other visibility values by attribute argument.
var visibilities = map[string]uint8{"default": 0, "internal": 1, "hidden": 2, "protected": 3}

// declAttr is one attribute of a declaration.
type declAttr struct {
	kind attrKind
	name string // the spelling without underscores
	str  string // alias, visibility; section also for constructor and destructor
	num  int    // aligned
	decl int    // index of the declarator it follows, or allDeclarators
}

const allDeclarators = -1

// SymbolAttrs are the attributes that belong to a symbol rather than to one
// declaration of it: a prototype's apply to the definition as well.
type SymbolAttrs struct {
	Weak       bool
	Visibility uint8  // ELF st_other
	hasVis     bool   // Visibility was given explicitly
	Section    string // custom section, "" for the default one

	// Sections for a pointer to the function, "" if it is no constructor or
	// destructor.
	InitArray, FiniArray string

	GNUInline bool // see funcLinkage
}

// declFrame is the position in the declaration being lexed. A '{' starts a new
// frame and the matching '}' returns to the enclosing one.
type declFrame struct {
	attrs      []declAttr
	commas     int      // commas so far that separate declarators
	parens     int      // open parentheses
	typeof     []int    // values of parens at each open typeof
	typeofEnd  bool     // the last token closed a typeof
	structBody bool     // this is the body of a struct or union
	typedefs   []string // the names this declaration defines, if it is a typedef
}

// trackDecl updates the declaration position for tok. prev2 and prev are the
// two tokens before it.
func (l *lexer) trackDecl(prev2, prev, tok int) {
	f := &l.frame
	f.typeofEnd = false
	switch tok {
	case int('{'):
		l.frames = append(l.frames, l.frame)
		l.frame = declFrame{structBody: isStructHead(prev) || prev == ID && isStructHead(prev2)}
	case int('}'):
		l.endDecl()
		l.closedStruct = f.structBody
		if n := len(l.frames); n > 0 {
			l.frame, l.frames = l.frames[n-1], l.frames[:n-1]
		}
	case TYPEOF:
		f.typeof = append(f.typeof, f.parens)
	case int('('):
		f.parens++
	case int(')'):
		f.parens--
		if n := len(f.typeof); n > 0 && f.typeof[n-1] == f.parens {
			f.typeof = f.typeof[:n-1]
			f.typeofEnd = true
		}
	case int(','):
		if f.parens == 0 {
			f.commas++
		}
	case int(';'):
		// The parser still has to reduce the declaration.
		l.declEnded = f.parens == 0
	}
}

func isStructHead(tok int) bool {
	switch tok {
	case STRUCT, UNION, ATTR_PACKED, ATTR_ALIGNED:
		return true
	}
	return false
}

// endDecl forgets the current declaration. An attribute that is still pending
// was not applied to anything.
func (l *lexer) endDecl() {
	for _, a := range l.frame.attrs {
		l.misplaced(a)
	}
	l.frame.attrs = nil
	l.frame.typedefs = nil
	l.frame.commas = 0
	l.declEnded = false
}

// misplaced reports an attribute that applies to nothing.
func (l *lexer) misplaced(a declAttr) {
	switch a.kind {
	case attrVisibility: // meaningful on types too, and harmless
	case attrThread:
		l.Error("'" + a.name + "' on something other than a variable")
	default:
		l.Error("attribute '" + a.name + "' is not supported here")
	}
}

// scanAttribute consumes the ((...)) after __attribute__ and records its
// attributes. Those of a struct or union type are returned as tokens.
func (l *lexer) scanAttribute() (toks, vals []int) {
	body, ok := l.scanParens()
	if !ok || !strings.HasPrefix(body, "(") {
		l.Error("malformed __attribute__")
		return nil, nil
	}
	onType := isStructHead(l.prevTok) && l.prevTok != ATTR_PACKED && l.prevTok != ATTR_ALIGNED ||
		l.prevTok == int('}') && l.closedStruct ||
		(l.prevTok == ID || l.prevTok == ATTR_PACKED || l.prevTok == ATTR_ALIGNED) && isStructHead(l.prevTok2) && l.structBodyFollows()
	for _, item := range splitAttrs(body[1 : len(body)-1]) {
		name, arg, hasArg := strings.Cut(item, "(")
		name = strings.TrimSpace(name)
		if n := len(name); n > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
			name = name[2 : n-2]
		}
		a := declAttr{kind: attrKinds[name], name: name, decl: l.frame.commas}
		arg = strings.TrimSpace(strings.TrimSuffix(arg, ")"))
		switch a.kind {
		case 0:
			continue
		case attrAligned:
			if a.num, ok = 16, true; hasArg {
				a.num, ok = attrInt(arg)
			}
		case attrAlias, attrSection:
			a.str = attrString(arg)
			ok = a.str != ""
		case attrVisibility:
			a.str = attrString(arg)
			_, ok = visibilities[a.str]
		case attrConstructor:
			a.str, ok = arraySection(".init_array", arg, hasArg)
		case attrDestructor:
			a.str, ok = arraySection(".fini_array", arg, hasArg)
		default:
			ok = !hasArg
		}
		if !ok && a.kind == attrAligned {
			l.Error("argument of attribute 'aligned' is not an integer that is a power of two")
			continue
		}
		if !ok {
			l.Error("bad argument of attribute '" + name + "'")
			continue
		}
		switch {
		case a.kind == attrPacked:
			toks, vals = append(toks, ATTR_PACKED), append(vals, 0)
		case a.kind == attrAligned && onType:
			toks, vals = append(toks, ATTR_ALIGNED), append(vals, a.num)
		case l.frame.parens > 0:
			if a.kind != attrVisibility {
				l.Error("attribute '" + name + "' is not supported here")
			}
		default:
			if l.frame.commas == 0 && !l.inDeclarator() {
				a.decl = allDeclarators
			}
			l.frame.attrs = append(l.frame.attrs, a)
		}
	}
	return toks, vals
}

// inDeclarator reports whether the last token belongs to a declarator, not to
// the specifiers before the first one.
func (l *lexer) inDeclarator() bool {
	switch l.prevTok {
	case ID:
		return l.prevTok2 != ENUM && !isStructHead(l.prevTok2)
	case int(')'):
		return !l.frame.typeofEnd
	case int(']'), int('*'):
		return true
	}
	return false
}

// structBodyFollows reports whether the next token, past any further
// attributes, opens a struct or union body.
func (l *lexer) structBodyFollows() bool {
	defer func(pos, line int, file string) { l.pos, l.line, l.file = pos, line, file }(l.pos, l.line, l.file)
	for {
		l.skipSpace()
		if !strings.HasPrefix(l.src[l.pos:], "__attribute") {
			return l.pos < len(l.src) && l.src[l.pos] == '{'
		}
		for l.pos < len(l.src) && isLetter(l.src[l.pos]) {
			l.pos++
		}
		if _, ok := l.scanParens(); !ok {
			return false
		}
	}
}

// skipSpace moves to the next token, past white space and line markers.
func (l *lexer) skipSpace() {
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			if c == '\n' {
				l.line++
			}
			l.pos++
		case c == '#' && l.lineMarker():
		default:
			return
		}
	}
}

// scanParens consumes a parenthesised group and returns the text inside it.
func (l *lexer) scanParens() (string, bool) {
	l.skipSpace()
	start := l.pos
	depth := 0
	for ; l.pos < len(l.src); l.pos++ {
		switch l.src[l.pos] {
		case '\n':
			l.line++
		case '"':
			l.pos = stringEnd(l.src, l.pos)
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	if l.pos >= len(l.src) || l.pos == start {
		return "", false
	}
	l.pos++
	return strings.TrimSpace(l.src[start+1 : l.pos-1]), true
}

// stringEnd returns the index of the quote that closes the literal at s[i].
func stringEnd(s string, i int) int {
	for i++; i < len(s) && s[i] != '"'; i++ {
		if s[i] == '\\' {
			i++
		}
	}
	return i
}

// splitAttrs splits an attribute list at its top-level commas.
func splitAttrs(s string) []string {
	var items []string
	start, depth := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			i = stringEnd(s, i)
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				items = append(items, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(items, strings.TrimSpace(s[start:]))
}

// attrString decodes a string argument, "" if it is not one.
func attrString(arg string) string {
	l := newLexer(arg, "")
	if arg == "" || arg[0] != '"' {
		return ""
	}
	var v yySymType
	l.lex(&v)
	if l.skipSpace(); l.pos != len(arg) {
		return ""
	}
	return v.sval
}

// arraySection returns the section for the pointer to a constructor or
// destructor. The linker orders the sections by the priority in the name.
func arraySection(base, arg string, hasArg bool) (string, bool) {
	if !hasArg {
		return base, true
	}
	n, err := strconv.ParseUint(arg, 0, 16)
	if n == 65535 { // the default
		return base, err == nil
	}
	return fmt.Sprintf("%s.%05d", base, n), err == nil
}

// attrInt decodes an integer literal argument.
func attrInt(arg string) (int, bool) {
	n, err := strconv.ParseInt(strings.TrimRight(arg, "uUlL"), 0, 32)
	return int(n), err == nil && n > 0 && n&(n-1) == 0
}

// applyAttrs puts the attributes of the declaration just reduced on its nodes.
func (l *lexer) applyAttrs(nodes []*Node) []*Node {
	attrs, typedefs := l.frame.attrs, l.frame.typedefs
	l.frame.attrs, l.frame.typedefs = nil, nil
	l.frame.commas = 0
	defer l.checkThread(nodes)
	if len(typedefs) > 0 {
		l.alignTypedefs(typedefs, attrs)
		return nodes
	}
	if len(attrs) == 0 {
		return nodes
	}
	var decls []*Node
	for _, n := range nodes {
		isSize := strings.HasPrefix(n.Name, sizeVarPrefix) // not a declarator of the program's
		if (n.Kind == KindVarDecl || n.Kind == KindFunDecl) && !isSize {
			decls = append(decls, n)
		}
	}
	for _, a := range attrs {
		targets := decls
		if a.decl != allDeclarators && a.decl < len(decls) {
			targets = decls[a.decl : a.decl+1]
		}
		if len(targets) == 0 {
			l.misplaced(a)
		}
		for _, n := range targets {
			l.applyAttr(n, a)
		}
	}
	return nodes
}

// alignTypedefs applies the attributes of a typedef declaration that defines
// names. Only "aligned" says something about a type.
func (l *lexer) alignTypedefs(names []string, attrs []declAttr) {
	aligns := make([]int, len(names))
	for _, a := range attrs {
		if a.kind != attrAligned {
			l.misplaced(a)
			continue
		}
		for i := range aligns {
			if a.decl == allDeclarators || a.decl == i {
				aligns[i] = max(aligns[i], a.num)
			}
		}
	}
	for i, name := range names {
		if aligns[i] == 0 {
			continue
		}
		ct := *l.typedefs[name]
		ct.Align = aligns[i]
		l.typedefs[name] = &ct
		if l.atFileScope() {
			l.fileTypedefs[name] = &ct
		}
	}
}

func (l *lexer) applyAttr(n *Node, a declAttr) {
	switch a.kind {
	case attrAligned:
		n.Align = max(n.Align, a.num)
		return
	case attrThread:
		l.applyThread(n, a.name)
		return
	}
	// The rest describe a symbol, which a member or an automatic variable
	// does not have.
	if len(l.frames) > 0 && !n.IsExtern {
		if a.kind != attrVisibility {
			l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a global symbol", a.name, n.Name))
		}
		return
	}
	if a.kind == attrAlias {
		n.AliasTarget = a.str
		return
	}
	onFunction := a.kind == attrConstructor || a.kind == attrDestructor || a.kind == attrGNUInline
	if onFunction && n.Kind != KindFunDecl {
		l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a function", a.name, n.Name))
		return
	}
	s := l.symAttrs[n.Name]
	if s == nil {
		s = &SymbolAttrs{}
		l.symAttrs[n.Name] = s
	}
	switch a.kind {
	case attrWeak:
		s.Weak = true
	case attrSection:
		s.Section = a.str
	case attrConstructor:
		s.InitArray = a.str
	case attrDestructor:
		s.FiniArray = a.str
	case attrGNUInline:
		s.GNUInline = true
	case attrVisibility:
		if !s.hasVis {
			s.Visibility, s.hasVis = visibilities[a.str], true
		}
	}
}

// finishProgram builds the program node. Every declaration of a symbol gets the
// attributes given on any of them.
func (l *lexer) finishProgram(decls []*Node) *Node {
	for _, n := range decls {
		if s := l.symAttrs[n.Name]; s != nil && (n.Kind == KindVarDecl || n.Kind == KindFunDecl) {
			n.IsWeak = s.Weak
			n.SectionName = s.Section
		}
	}
	l.funcLinkage(decls)
	return &Node{Kind: KindProgram, Children: decls, SymAttrs: l.symAttrs, AsmLabels: l.asmLabels}
}
