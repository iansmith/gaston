package main

import "fmt"

// lexScope is one pair of braces, or a selection or iteration statement or one
// of its substatements (C11 6.8.4p3, 6.8.5p5), as seen by the lexer. Whether an identifier
// is a typedef name decides how C is parsed, so the scopes of typedef names,
// and with them those of struct tags and enumeration constants, are kept here
// while the tokens go by rather than in a later pass.
type lexScope struct {
	aggregate bool              // braces of a struct, union or enum: members, not a scope
	enum      bool              // those of an enum
	stmt      int               // IF, SWITCH, WHILE or FOR: that statement; DO: a substatement. See endStmt
	header    bool              // of that statement, still between its parentheses
	clause    int               // of the header of a for statement: semicolons read
	hasElse   bool              // of an if statement: its else has been read
	inDecl    bool              // the current statement is a declaration
	initializer bool            // and the current declarator has an initializer
	body      bool              // the braces of the body of a function
	parens    int               // open parentheses
	depth     int               // of a parameter list: the scopes around it. See prototype.go
	pending   int               // of a parameter list: the number of definitions that wait in front of it
	star      bool              // of a parameter list: an array in it has the bound "[*]"
	tags      map[string]string // struct and union tags declared here -> unique tag
	tagKinds  map[string]*tag   // all tags declared here: see tagkind.go
	names     map[string]named  // ordinary identifiers declared here: see names.go
	types     map[string]*CType // the typedef names among them, in a block, with their types
	undo      []func()          // restores what declarations in this scope replaced
	newTags   []paramTag        // the types with and without tags declared here: see paramtag.go
}

// scopeTracker is the lexer's view of the declaration context.
type scopeTracker struct {
	scopes     []*lexScope // scopes[0] is the file
	afterType  bool        // a type specifier just ended: an identifier here is being declared
	tagKeyword int         // STRUCT, UNION or ENUM whose tag may follow
	tagFirst   bool        // that keyword begins the statement
	tagAt      srcPos      // where that keyword is
	membersMay bool        // the braces of a struct, union or enum may follow
	enumNext   bool        // those of an enum, if any
	enumBase   *lexScope   // where the underlying type of an enum is being read, with
	baseParens int         // as many open parentheses: see enum23.go
	labels     bool        // in "__label__ a, b;"
	params     []string    // typedef names redeclared as parameters of the function being declared
	declarator bool        // inside the parentheses of "T (*name)"
	protos     []*lexScope // open parameter lists, which are not in scopes
	fnProto    *lexScope   // the parameter list of the function being declared, once read
	attrAfter  bool        // an attribute follows a closing parenthesis: see beginBody
	substatement bool      // a substatement begins with the next token
	caseColons   int       // the ":" to come until that of the "case" or "default" which a substatement began with
	extension  int         // __extension__ read whose operand or declaration is not complete
	used       map[string]*CType
	alignas    []openAlignas
	endedStmts int // statement scopes that ended before the parser reduced the statement
	tagN       int
}

// openAlignas is an _Alignas whose argument is being read. What follows it is
// read as if it were not there.
type openAlignas struct {
	scope     *lexScope
	parens    int // open parentheses outside of it
	afterType bool
}

func newScopeTracker() scopeTracker {
	return scopeTracker{
		scopes: []*lexScope{{tags: make(map[string]string)}},
		used:   make(map[string]*CType),
	}
}

// Lex returns the next token for the parser.
func (l *lexer) Lex(lval *yySymType) int {
	prev := l.prevTok
	tok := l.scanTok(lval)
	lval.pos = l.tokPos
	if transparent(tok) {
		return tok
	}
	l.operands.token(tok)
	return l.track(prev, tok, lval)
}

func (l *lexer) top() *lexScope { return l.scope.scopes[len(l.scope.scopes)-1] }

// block returns the innermost scope that declarations belong to.
func (l *lexer) block() *lexScope {
	s := l.scope.scopes
	for i := len(s) - 1; ; i-- {
		if !s[i].aggregate {
			return s[i]
		}
	}
}

func (l *lexer) atFileScope() bool { return l.block() == l.scope.scopes[0] }

// restoreLater arranges for m[name] to get its present value back at the end
// of the current block or parameter list. Undoing it twice makes the
// declaration again.
func restoreLater[V any](l *lexer, m map[string]V, name string) {
	b := l.inner()
	if b == l.scope.scopes[0] {
		return
	}
	old, ok := m[name]
	b.undo = append(b.undo, func() {
		now, declared := m[name]
		if ok {
			m[name] = old
		} else {
			delete(m, name)
		}
		old, ok = now, declared
	})
}

// shadowTypedef makes name an ordinary identifier in the current block.
func (l *lexer) shadowTypedef(name string) {
	restoreLater(l, l.typedefs, name)
	delete(l.typedefs, name)
}

// endScope drops scope i, which is the innermost but for ones just opened.
func (l *lexer) endScope(i int) {
	s := l.scope.scopes[i]
	for j := len(s.undo) - 1; j >= 0; j-- {
		s.undo[j]()
	}
	l.scope.scopes = append(l.scope.scopes[:i], l.scope.scopes[i+1:]...)
}

// The scope of a selection or iteration statement opens at its parenthesis,
// that of a substatement after the header, "else" or "do". The parser ends
// them where it reduces the statement (endStmt), but it may have read one
// token more by then. If that token cannot belong to the statements whose
// scopes are innermost, the lexer has ended them already and counted them.

// endStmts drops the innermost statement scopes: the token just read shows
// that these statements are over.
func (l *lexer) endStmts() {
	for l.top().stmt != 0 && !l.top().header {
		l.endScope(len(l.scope.scopes) - 1)
		l.scope.endedStmts++
	}
}

// beginElse opens the scope of the substatement after "else": the statements
// inside the if statement that it belongs to are over.
func (l *lexer) beginElse() {
	for top := l.top(); top.stmt != 0 && !top.header; top = l.top() {
		if top.stmt == IF && !top.hasElse {
			top.hasElse = true
			break
		}
		l.endScope(len(l.scope.scopes) - 1)
		l.scope.endedStmts++
	}
	l.beginSubstatement()
}

func (l *lexer) beginSubstatement() {
	l.scope.scopes = append(l.scope.scopes, &lexScope{stmt: DO, tags: make(map[string]string)})
	l.scope.substatement = true
}

// endStmt is called by the parser at the end of a selection or iteration
// statement and at the end of each substatement of one. The token read ahead
// may have opened the next block on top of its scope.
func (l *lexer) endStmt() {
	if l.scope.endedStmts > 0 {
		l.scope.endedStmts--
		return
	}
	for i := len(l.scope.scopes) - 1; i > 0; i-- {
		if l.scope.scopes[i].stmt != 0 {
			l.endScope(i)
			return
		}
	}
}

// track follows the token stream and returns the token to give the parser:
// tok, or for an identifier TYPENAME or ID as its scope has it.
func (l *lexer) track(prev, tok int, lval *yySymType) int {
	t := &l.scope
	if (tok == ID || tok == DO) && (prev == ';' || prev == '}') {
		l.endStmts() // no else follows
	}
	top := l.top()

	atStart := prev == 0 || prev == ';' || prev == '{' || prev == '}' || prev == ':' ||
		prev == '(' && top.header && top.stmt == FOR && top.parens == 0
	afterType, tagKeyword, membersMay := t.afterType, t.tagKeyword, t.membersMay
	attrAfter := t.attrAfter
	switch {
	case tok == CASE || tok == DEFAULT:
		t.caseColons = 0
		if t.substatement {
			t.caseColons = 1
		}
	case tok == QUESTION && t.caseColons > 0:
		t.caseColons++
	}
	t.substatement = false
	if tok == ':' && t.caseColons > 0 {
		t.caseColons--
		t.substatement = t.caseColons == 0 // it goes on behind the label
	}
	t.attrAfter = attrAfter && isAttrToken(tok)
	declarator := t.declarator
	t.afterType, t.tagKeyword, t.membersMay, t.declarator = false, 0, false, false

	switch tok {
	case STRUCT, UNION, ENUM:
		t.tagKeyword, t.tagFirst, t.membersMay, t.enumNext = tok, atStart, true, tok == ENUM
		t.tagAt = l.tokPos
	case ALIGNAS:
		top.inDecl = top.inDecl || atStart
		t.alignas = append(t.alignas, openAlignas{top, top.parens, afterType})
		return tok
	case ATTR_PACKED, ATTR_ALIGNED, ATTR_MODE, ATTR_TRANSPARENT, ATTR_TYPE, ATTR_OTHER:
		top.inDecl = top.inDecl || atStart
		t.afterType, t.tagKeyword, t.membersMay = afterType, tagKeyword, membersMay
		return tok
	case INT, VOID, CHAR, SHORT, LONG, FLOAT, DOUBLE, UNSIGNED, SIGNED, INT128, COMPLEX, BOOL, AUTO_TYPE:
		t.afterType = true
	case CONST, STATIC, EXTERN, INLINE_KW, TYPEDEF, REGISTER, AUTO, CONSTEXPR, THREAD:
		t.afterType = afterType
	case TYPEOF:
		// Its operand follows; with it, it is a type specifier, after which a
		// typedef name is the name that is declared.
		t.alignas = append(t.alignas, openAlignas{top, top.parens, true})
	case '*':
		t.afterType, t.declarator = afterType, declarator
		return tok

	case ID:
		if tagKeyword != 0 {
			l.noteTag(lval.sval, tagKeyword)
			if tagKeyword != ENUM {
				lval.sval = l.resolveTag(lval.sval, atTagDeclaration(l))
			}
			t.afterType, t.membersMay, t.enumNext = true, true, tagKeyword == ENUM
			top.inDecl = top.inDecl || atStart
			l.prevTok = ID
			return ID
		}
		tok = l.identifier(lval.sval, prev, afterType, declarator)
		l.prevTok = tok
		if tok == ID {
			return ID
		}
		t.afterType = true

	case '(':
		if prev == FOR || prev == IF || prev == SWITCH || prev == WHILE {
			t.scopes = append(t.scopes, &lexScope{stmt: prev, header: true, tags: make(map[string]string)})
			return tok
		}
		// "T (*name)", "T (name)": still in front of the declared name. Inside
		// parentheses the latter may be a parameter list "T (type)".
		outside := top.inDecl && top.parens == 0
		t.afterType = afterType && (outside || l.peek() == '*')
		t.declarator = t.afterType && outside
		top.parens++
		return tok
	case ')':
		if top.parens > 0 {
			top.parens--
		} else if top.header {
			top.header = false
			l.beginSubstatement()
			return tok
		}
		if n := len(t.alignas); n > 0 && t.alignas[n-1].scope == top && t.alignas[n-1].parens == top.parens {
			t.afterType = t.alignas[n-1].afterType
			t.alignas = t.alignas[:n-1]
			l.prevTok = ALIGNAS
		}
		return tok
	case ELSE:
		l.beginElse()
		return tok
	case DO:
		l.beginSubstatement()
		return tok
	case ':':
		if membersMay && t.enumNext {
			if tok = l.enumColon(); tok == ENUM_COLON && tagKeyword != 0 {
				l.declaresTag(ENUM, "", t.tagAt)
			}
		}
		return tok
	case ',':
		t.afterType = top.inDecl && top.parens == 0
		top.initializer = top.initializer && top.parens > 0
		return tok
	case LOCAL_LABEL:
		t.labels = true
		return tok
	case ';':
		t.enumBase = nil
		top.inDecl, top.initializer, t.labels = false, false, false
		if top.header && top.parens == 0 {
			top.clause++
		}
		if len(t.scopes) == 1 || !top.aggregate {
			t.params, t.fnProto = nil, nil
		}
		return tok
	case '=':
		if len(t.scopes) == 1 && len(t.protos) == 0 {
			t.fnProto = nil // a declaration with an initializer, not a function definition
		}
		top.initializer = top.initializer || top.inDecl && top.parens == 0
		return tok

	case '{':
		if tagKeyword != 0 {
			l.declaresTag(tagKeyword, "", t.tagAt)
		}
		if t.enumBase == top && t.baseParens == top.parens {
			membersMay, t.enumNext, t.enumBase = true, true, nil
		}
		nested := !membersMay && l.bodyFollows(top, prev)
		s := &lexScope{aggregate: membersMay, enum: membersMay && t.enumNext, tags: make(map[string]string)}
		t.scopes = append(t.scopes, s)
		if !s.aggregate && len(t.scopes) == 2 || nested {
			s.body = nested
			l.beginBody(s, attrAfter)
			for _, name := range t.params {
				l.shadowTypedef(name)
			}
			t.params = nil
		}
		return tok
	case '}':
		l.endStmts()
		top = l.top()
		if len(t.scopes) > 1 {
			l.endScope(len(t.scopes) - 1)
			t.afterType = top.aggregate
			if top.body {
				l.top().inDecl = false
			}
		}
		return tok
	default:
		return tok
	}

	// Specifiers: a declaration if they begin the statement.
	top.inDecl = top.inDecl || atStart
	return tok
}

// identifier classifies a name that is not a tag. afterType and declarator say
// whether it is in the place of a declared name, and that inside "(*name)".
func (l *lexer) identifier(name string, prev int, afterType, declarator bool) int {
	ct, isTypedef := l.typedefs[name]
	if !isTypedef {
		l.useFuncName(name)
		return ID
	}
	l.usesNeonType(name, ct)
	top := l.top()
	switch {
	case prev == GOTO || prev == ANDAND || l.scope.labels:
		return ID // a label, which is in a name space of its own
	case !afterType && !top.aggregate && !top.header && top.parens == 0 && len(l.scope.scopes) > 1 && l.peek() == ':':
		return ID // a label too: no declaration and no expression has "T :"
	case top.enum && top.parens == 0 && (prev == '{' || prev == ','):
		// An enumeration constant. Its scope begins after its enumerator
		// (C11 6.2.1p7), where the parser hides the typedef name: in
		// "enum { T = sizeof(T) }" the second T is the type.
		return ID
	}
	if afterType && prev != '.' && prev != ARROW {
		switch {
		case top.aggregate:
			return ID // a member: no conflict with the typedef name
		case len(l.scope.scopes) > 1:
			if top.parens == 0 || declarator {
				l.shadowTypedef(name)
			} else if top.inDecl && !top.initializer && len(l.scope.protos) > 0 {
				l.scope.params = append(l.scope.params, name) // perhaps of a nested function
			}
			return ID
		case top.parens > 0:
			l.scope.params = append(l.scope.params, name)
			return ID
		}
		return ID // redeclared at file scope
	}
	// The parser may ask for the type after a redeclaration was read ahead.
	l.scope.used[name] = ct
	return TYPENAME
}

// peek returns the first character of the next token.
func (l *lexer) peek() byte {
	defer l.goTo(l.here())
	l.skipSpace()
	if l.pos >= len(l.src) {
		return 0
	}
	return l.src[l.pos]
}

// atTagDeclaration reports whether the tag just read is being defined, or
// declared by "struct tag;", rather than referred to.
func atTagDeclaration(l *lexer) bool {
	c := l.peek()
	return l.structBodyFollows() || c == ';' && l.scope.tagFirst && !l.top().aggregate
}

// resolveTag returns the program-wide name of a struct or union tag. Tags at
// file scope keep their name; one declared in a block becomes "tag.N".
func (l *lexer) resolveTag(tag string, declares bool) string {
	if !declares {
		for _, s := range l.tagScopes() {
			if name, ok := s.tags[tag]; ok {
				return name
			}
		}
	}
	b := l.inner()
	name, ok := b.tags[tag]
	if !ok {
		name = tag
		if b != l.scope.scopes[0] {
			l.scope.tagN++
			name = fmt.Sprintf("%s.%d", tag, l.scope.tagN)
		}
		b.tags[tag] = name
	}
	return name
}
