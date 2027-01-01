package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// lexer implements the yyLexer interface required by the goyacc-generated parser.
type lexer struct {
	src               string
	pos               int
	srcPos                              // of the text at pos
	tokPos            srcPos // where the last token starts
	errors            int
	firstError        string            // first parse-error message (for error-bucket reporting)
	result            *Node             // set by the top-level grammar action
	fileTypedefs      map[string]*CType // typedefs the program declares at file scope
	constVal          int               // value of a CONST_ARG, see constArg
	loose             bool                // an integer constant has been read that is no integer constant expression: see looseConst
	inConstArg        bool              // constArg is running
	enumNext          enumValue         // of the next enumeration constant without "="
	enumBits          map[string]int    // by CType.Enum, the bits that the values of the enum need
	folded            TypeKind          // the type of the expression that foldInt folded last
	sym               *symTable         // declarations seen so far, see parseconst.go
	operands          unevaluated       // the operands of sizeof, _Alignof and typeof being read, see parseconst.go
	lax               string            // why the constant folded last is one only as GCC folds it, or "": see parseconst.go
	again             bool              // foldAgain is running
	overflowed        bool              // the constant folded last is the result of an operation that overflowed
	params            []*Node           // parameters of the function declared last
	function          string            // the function being defined
	inline            inlineState       // the functions declared inline, see inlinefn.go
	pragmas           symbolPragmas     // #pragma weak and redefine_extname, see pragmasym.go
	usedFuncNames     []string          // the funcNames it uses
	typedefAt         map[string]srcPos // where each typedef name was declared last
	complexAt         srcPos            // the last _Complex, for complexSpecifier
	fileFuncs         map[string]*Node  // the funcNames used outside of functions, see fileFuncName
	enums             map[string]*CType // enum tag -> type
	anonCount         int               // counter for anonymous struct/union synthetic names
	sizeVars          int               // number of variables made for the sizes of variable length arrays
	typedefs          map[string]*CType // typedef name → full CType (leaf or pointer)
	scope             scopeTracker      // block structure and declarations, see lexscope.go
	prevTok           int               // previous token returned (for struct/union tag disambiguation)
	prevTok2          int               // the token before prevTok
	pendingToks       []int             // tokens queued for the next calls of Lex
	pendingTokIvals   []int             // parallel ivals for pendingToks (0 for tokens without integer values)
	frame             declFrame         // position in the current declaration (attrs.go)
	frames            []declFrame       // enclosing declarations, one per open '{'
	declEnded         bool              // the last token ended a declaration
	std               []*stdSpec        // the values of the STD_ATTR tokens: stdattr.go
	tagAligns         map[string]int    // see stdTagOnly
	tagTransparent    map[string]bool   // see stdTagOnly
	nodiscard         map[string]*nodiscardType // see unusedresult.go
	funcEnds          map[*Node]funcEnd         // see noreturnwarn.go
	mainFile          string                    // the source, as the command names it
	closed            srcPos                    // the last closing brace of a block
	attrEnd           int               // where the last __attribute__((...)) ends in src
	closedStruct      bool              // the last '}' closed a struct or union body
	tagKeyword        int               // the last of STRUCT, UNION and ENUM seen, see trackDecl
	pack, packClosed  int               // the limit of #pragma pack now and at the last '}' (pragmapack.go)
	ms, msClosed      bool              // #pragma ms_struct now and at the last '}' (pragmamss.go)

	vis, visBefore    int               // #pragma GCC visibility now and before the token read last (pragmavis.go)
	target, targetBefore *armTarget     // #pragma GCC target, likewise (armfeature.go)
	closedEnum        bool              // the last '}' closed the list of an enum
	attrOnEnum        bool              // the last __attribute__ stood where it is that of an enumerated type
	attrInDeclarator  bool              // inDeclarator before the attributes that the last tokens are
	attrForType       bool              // and whether those attributes are next to the body of a struct, union or enum
	afterStar         bool              // the last token was the "*" of a declarator, or a qualifier behind it
	marks             int               // the "*" and "(" read so far, which attributes behind them count by (attrplace.go)
	inBrackets        bool              // the last token was a "[", or a qualifier or "static" behind it
	bracketsSaid      bool              // an attribute there has been reported
	labelBegins       bool              // the last token was a name that can be a label
	labelColon        bool              // the last token was the ":" behind a label
	lastName          string            // the last ID
	closedTagged      bool              // the struct, union or enum that the last '}' closed has a tag
	closedInit        bool              // or it closed a list of initializers
	attrTagged        bool              // and the one that the last attributes are next to, see attrForType
	symAttrs          map[string]*SymbolAttrs
	copied            map[string][]declAttr // the attributes that a copy attribute takes, by name: copyattr.go
	said              map[string][]declAttr // the attributes of each declared name, for __builtin_has_attribute: hasattr.go,
	tagSaid           map[string][]declAttr // of each struct, union and enum,
	memberSaid        map[string]map[string][]declAttr // of the members of each struct,
	memberAttrs       map[*Node][]declAttr // of those of the struct that is being read, and
	typeAttrs         []declAttr // those that the parser has got as an ATTR_TYPE
	asked             attrAsked
	lastEnum          string // the name of the last enum that was defined
	sectionIn         map[*Node]string      // the section that a declaration names, see applyAttr
	linkage           map[string]*linkage // functions declared at file scope (globals.go)
	asmPos            srcPos            // of the last asm keyword
	asmGoto           bool              // the asm being read is an asm goto
	fileAsms          []*asmText        // asm at file scope (asmunit.go)
	asmLabels         map[string]string // symbol name of each declaration with an asm label
	threadLocal       map[string]bool // objects with linkage declared so far -> thread-local (tls.go)
	pending           []*Node   // types and constants defined in the declaration or statement being parsed: see addPending
	kept              map[string]bool // the structures that keepStructs has defined
	outerPending      [][]*Node // the same for the statements around each open block
	nest              nestState // functions in functions (nested.go)
	localLabels       [][]string // the labels that each open block declares with __label__ (locallabel.go)
	labelBlocks       int        // the number of blocks that declared some
	localLabelsAt     srcPos     // where the last such declaration ends
	tentative         []*Node   // file-scope variables whose struct type was incomplete when declared
	fixed             fixedEnums
	under             underspecified
	inTypeName        bool // the declarator of a type name is being looked at: see strictproto.go
	unproto           int  // how often it had "()"
	sourceTypes       sourceTypes // debugtypes.go
	forwardEnums      []*CType  // the enums that were referred to before their definition (enumforward.go)
	old               oldState  // old-style function definitions, see oldc.go
}

func newLexer(src, file string) *lexer { return newLexerWith(src, file, newSymTable()) }

// newLexerWith returns a lexer of src whose symbol table is sym.
func newLexerWith(src, file string, sym *symTable) *lexer {
	l := &lexer{
		src:      src,
		pos:      0,
		srcPos:   srcPos{file: file, line: 1},
		mainFile: file,
		typedefs: make(map[string]*CType),
		scope:    newScopeTracker(),
		sym:      sym,

		enums:         make(map[string]*CType),
		threadLocal:   make(map[string]bool),
		fileTypedefs:  make(map[string]*CType),
		symAttrs:      make(map[string]*SymbolAttrs),
		linkage:       make(map[string]*linkage),
		asmLabels:     make(map[string]string),
	}
	l.sym.implicit.lex, l.sym.parsedAttrs = l, l.symAttrs
	// The names that GCC too knows without a declaration.
	l.typedefs["__uint128_t"] = leafCType(TypeUint128)
	l.typedefs["__int128_t"] = leafCType(TypeInt128)
	l.typedefs["__fp16"] = leafCType(TypeFP16)
	l.typedefs["_Float16"] = leafCType(TypeFloat16)
	l.typedefs["__bf16"] = leafCType(TypeBF16)
	l.typedefs["__builtin_va_list"] = structCType("__va_list")
	l.typedefs["nullptr_t"] = nullptrType().byName("nullptr_t", false)
	l.declareNeonTypes()
	return l
}

// nextAnon returns the next synthetic anonymous struct/union tag name.
func (l *lexer) nextAnon() string {
	name := fmt.Sprintf("%s%d", anonTag, l.anonCount)
	l.anonCount++
	if l.inner() != l.scope.scopes[0] {
		l.sourceTypes.noteLocal(name)
	}
	return name
}

// lineMarker consumes a preprocessor line marker (# LINE "FILE") at the start
// of a line and adopts its position. It returns false if there is none.
func (l *lexer) lineMarker() bool {
	if l.pos > 0 && l.src[l.pos-1] != '\n' {
		return false
	}
	end := strings.IndexByte(l.src[l.pos:], '\n')
	if end < 0 {
		return false
	}
	at, ok := parseMarker(l.src[l.pos : l.pos+end])
	if !ok {
		return false
	}
	l.pos += end + 1
	l.srcPos = at
	return true
}

// registerTypedef registers a typedef name with its full CType.
func (l *lexer) registerTypedef(name string, ct *CType) {
	restoreLater(l, l.typedefs, name)
	l.typedefs[name] = ct
	l.nameNodiscard(name, ct)
}

// lookupTypedefCType returns the full *CType registered for a typedef name.
// Returns a leaf TypeInt CType if the name is not registered.
func (l *lexer) lookupTypedefCType(name string) *CType {
	if ct, ok := l.scope.used[name]; ok {
		return ct // as it was when the token was read
	}
	if ct, ok := l.typedefs[name]; ok {
		return ct
	}
	return leafCType(TypeInt)
}

// enumSpec ends the definition of an enum with the given constants and records
// its type under its tag, if it has one.
func (l *lexer) enumSpec(head *structSpec, constants []*Node) *structSpec {
	if l.closeEnum(head, constants) {
		l.noteEnum(head.typ, constants)
		return &structSpec{typ: head.typ, enum: constants, fixed: true}
	}
	tag, packed := head.typ.Enum, head.attrs.packed
	name := tag
	if name == "" {
		name = l.nextAnon()
	}
	ct := l.enums[tag]
	if block := l.inner(); ct == nil || ct.Kind != TypeVoid || block.tagKinds[tag] != nil && block.tagKinds[tag].fresh {
		// Not the forward reference of this scope, which the definition
		// completes: a new type, also when an enclosing scope has the tag. It
		// is then compatible with no other enum, which is told by the name.
		if tag != "" && block != l.scope.scopes[0] {
			l.scope.tagN++
			name = fmt.Sprintf("%s.%d", tag, l.scope.tagN)
		}
		ct = &CType{Enum: name}
	}
	ct.Kind = enumKind(constants, packed)
	l.noteEnumBits(ct, constants)
	l.noteEnum(ct, constants)
	if ct.variants != nil {
		l.completeForward(ct)
	}
	// The constants are int if all of them fit, else they have the type that
	// the enum has if it is not packed.
	kind := enumKind(constants, false)
	if kind == TypeUnsignedInt && enumKind(append([]*Node{{Val: -1}}, constants...), false) == TypeInt {
		kind = TypeInt
	}
	for _, c := range constants {
		if e := l.sym.lookup(c.Name); e != nil {
			e.typ, e.ct, e.constKind = kind, leafCType(kind), c.Type
		}
		if kind != TypeInt128 {
			c.Type = kind // else the type of 64 bits that tells the sign of the value
		}
	}
	if tag != "" && l.enums[tag] != ct {
		restoreLater(l, l.enums, tag)
		l.enums[tag] = ct
	}
	l.nodiscardTag("enum", "enum "+name, head.attrs)
	l.lastEnum = name
	l.sayTag("enum "+name, head.attrs)
	return &structSpec{typ: ct, enum: constants, attrs: declAttrs{enumMode: head.attrs.enumMode}}
}

// enumRef is a reference to the enum tag. If the tag is not defined yet (a GNU
// extension), the type is incomplete, which is represented as void.
func (l *lexer) enumRef(tag string) *structSpec {
	ct := l.enums[tag]
	l.enumTag(ct)
	if ct == nil {
		ct = &CType{Kind: TypeVoid, Enum: tag, variants: new([]*CType)}
		restoreLater(l, l.enums, tag)
		l.enums[tag] = ct
	}
	return &structSpec{typ: ct}
}

// enumKind returns the type of an enum: as in GCC, the first of unsigned int,
// int, unsigned long and long that holds all constants, and if it is packed the
// smallest type that does. If none does it is __int128, which GCC takes then.
func enumKind(constants []*Node, packed bool) TypeKind {
	kinds := []TypeKind{TypeUnsignedInt, TypeInt, TypeUnsignedLong, TypeLong}
	if packed {
		kinds = append([]TypeKind{TypeUnsignedChar, TypeSignedChar, TypeUnsignedShort, TypeShort}, kinds...)
	}
	for _, k := range kinds {
		fits := true
		for _, c := range constants {
			v := enumValue{c.Val, c.Type}
			fits = fits && v.fits(k)
		}
		if fits {
			return k
		}
	}
	return TypeInt128
}

// keywords maps reserved words to their goyacc token constants.
var keywords = map[string]int{
	"int":              INT,
	"void":             VOID,
	"if":               IF,
	"else":             ELSE,
	"while":            WHILE,
	"return":           RETURN,
	"for":              FOR,
	"do":               DO,
	"break":            BREAK,
	"continue":         CONTINUE,
	"const":            CONST, // any qualifier: see qualifierWords
	"__const":          CONST,
	"__const__":        CONST,
	"volatile":         CONST,
	"__volatile":       CONST,
	"__volatile__":     CONST,
	"restrict":         CONST,
	"_Atomic":          CONST, // ATOMIC_SPEC before a parenthesis
	"__restrict":       CONST,
	"__restrict__":     CONST,
	"char":             CHAR,
	"extern":           EXTERN,
	"register":         REGISTER,
	"constexpr":        CONSTEXPR,
	"auto":             AUTO,
	"long":             LONG,
	"unsigned":         UNSIGNED,
	"short":            SHORT,
	"float":            FLOAT,
	"double":           DOUBLE,
	"struct":           STRUCT,
	"goto":             GOTO,
	"sizeof":           SIZEOF,
	"enum":             ENUM,
	"union":            UNION,
	"typedef":          TYPEDEF,
	"static":           STATIC,
	"switch":           SWITCH,
	"case":             CASE,
	"default":          DEFAULT,
	"va_arg":           VA_ARG,
	"__builtin_va_arg": VA_ARG,
	"__builtin_types_compatible_p": TYPES_COMPATIBLE,
	"__builtin_offsetof": OFFSETOF,
	"__builtin_convertvector": CONVERTVECTOR,
	"__builtin_has_attribute": HAS_ATTRIBUTE,
	"_Alignas":         ALIGNAS,
	"alignas":          ALIGNAS,
	"typeof":           TYPEOF,
	"typeof_unqual":    TYPEOF, // C2X
	"__typeof":         TYPEOF,
	"__typeof__":       TYPEOF,
	"__auto_type":      AUTO_TYPE,
	"__label__":        LOCAL_LABEL,
	"_Bool":            BOOL,
	"bool":             BOOL, // C2X
	"__int128":         INT128,
	"__int128_t":       INT128,
	"signed":           SIGNED,
	"__signed":         SIGNED,
	"__signed__":       SIGNED,
	"_Static_assert":   STATIC_ASSERT,
	"static_assert":    STATIC_ASSERT,
	"_Alignof":         ALIGNOF,
	"alignof":          ALIGNOF,
	"__alignof__":      ALIGNOF,
	"__alignof":        ALIGNOF,
	"_Generic":         GENERIC,
	"asm":              ASM_KW,
	"__asm":            ASM_KW,
	"__asm__":          ASM_KW,
	"inline":           INLINE_KW,
	"__inline":         INLINE_KW,
	"__inline__":       INLINE_KW,
	"_Noreturn":        NORETURN,
}

// qualifierWords gives the value of a CONST token.
var qualifierWords = map[string]qualifiers{
	"const": qualConst, "__const": qualConst, "__const__": qualConst,
	"volatile": qualVolatile, "__volatile": qualVolatile, "__volatile__": qualVolatile,
	"restrict": qualRestrict, "__restrict": qualRestrict, "__restrict__": qualRestrict,
	"_Atomic": qualAtomic,
}

// scanTok scans the next token, filling lval with the token's value. Every
// identifier that is not a keyword is an ID; Lex tells typedef names apart.
// Returns 0 on EOF.
func (l *lexer) scanTok(lval *yySymType) int {
	if l.declEnded {
		l.endDecl()
	}
	// Drain any pending tokens.
	if len(l.pendingToks) > 0 {
		tok := l.pendingToks[0]
		l.pendingToks = l.pendingToks[1:]
		if len(l.pendingTokIvals) > 0 {
			lval.ival = l.pendingTokIvals[0]
			lval.kind, lval.flag = TypeInt, false
			l.pendingTokIvals = l.pendingTokIvals[1:]
		}
		l.prevTok2, l.prevTok = l.prevTok, tok
		return tok
	}
	l.visBefore, l.targetBefore = l.vis, l.target
	tok := l.lexMember(lval)
	if transparent(tok) {
		return tok
	}
	if tok == int(';') && l.inParamList() {
		tok = FORWARD_SEMI
	}
	l.trackDecl(l.prevTok2, l.prevTok, tok)
	switch tok {
	case int('*'), int('('):
		lval.ival = l.marks // which one it is, for the attributes behind it: attrplace.go
	case ID:
		l.lastName = lval.sval
	}
	l.prevTok2, l.prevTok = l.prevTok, tok
	if tok == ASM_KW {
		l.asmPos = l.tokPos
	}
	if tok == int('}') {
		l.packClosed = l.pack // for the struct that ends here, if one does
		l.msClosed = l.ms
	}
	return tok
}

// floatLiteral finishes a floating literal whose digits are src[start:end]: it
// consumes the suffix, which selects the type, and rounds the value to it.
// Out-of-range values become infinity or zero.
func (l *lexer) floatLiteral(lval *yySymType, start, end int) int {
	bits := 64
	lval.kind = TypeDouble
	imag := l.imaginarySuffix()
	if l.pos < len(l.src) {
		switch l.src[l.pos] {
		case 'f', 'F':
			lval.kind = TypeFloat
			bits = 32
			l.pos++
		case 'l', 'L':
			lval.kind = TypeLongDouble
			l.pos++
		}
	}
	if kind, n := halfSuffix(l.src[end:]); n > 0 && l.pos <= end+1 {
		l.pos = end + n
		v, _, _ := parseQuad(l.src[start:end])
		lval.kind, lval.flag, lval.fval = kind, false, roundFP(v, kind)
		if v.isZero() {
			lval.fval = v
		}
		if tok := l.wrongNumber(lval, start, end, "floating"); tok != 0 {
			return tok
		}
		l.floatRange(l.src[start:end], lval.fval, kind)
		return FNUM
	}
	imag = l.imaginarySuffixAgain(imag, end, "floating")
	if tok := l.wrongNumber(lval, start, end, "floating"); tok != 0 {
		return tok
	}
	if lval.kind == TypeLongDouble && useQuad && !useLongDouble64 {
		v, _, err := parseQuad(l.src[start:end])
		if err != nil {
			l.Error(fmt.Sprintf("invalid float literal: %s", l.src[start:l.pos]))
			return 0
		}
		lval.fval, lval.flag = v, false
		l.floatRange(l.src[start:end], v, TypeQuad)
		if imag {
			return IMAGNUM
		}
		return FNUM
	}
	v, err := strconv.ParseFloat(l.src[start:end], bits)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		l.Error(fmt.Sprintf("invalid float literal: %s", l.src[start:l.pos]))
		return 0
	}
	lval.fval, lval.flag = quadOf(v), lval.kind == TypeLongDouble && roundsLongDouble(l.src[start:end], v)
	l.floatRange(l.src[start:end], lval.fval, lval.kind)
	if imag {
		return IMAGNUM
	}
	return FNUM
}

// intLiteral finishes an integer literal whose digits are src[start:end]: it
// consumes the suffix and determines the type (C11 §6.4.4.1p5).
func (l *lexer) intLiteral(lval *yySymType, start, end int) int {
	imag := l.imaginarySuffix()
	unsigned, long, longLong := l.intSuffix()
	imag = l.imaginarySuffixAgain(imag, end, "integer")
	if tok := l.wrongNumber(lval, start, end, "integer"); tok != 0 {
		return tok
	}
	v, ok := l.intValue(l.src[start:end])
	if !ok {
		return 0
	}
	decimal := l.src[start] != '0'
	switch {
	case !long && !unsigned && v <= math.MaxInt32:
		lval.kind = TypeInt
	case !long && (unsigned || !decimal) && v <= math.MaxUint32:
		lval.kind = TypeUnsignedInt
	case !unsigned && v <= math.MaxInt64:
		lval.kind = TypeLong
	default:
		lval.kind = TypeUnsignedLong
		if decimal && !unsigned {
			lval.kind = l.unsignedConstant(l.src[start:end], imag)
		}
	}
	lval.ival = int(v)
	lval.flag = longLong && (lval.kind == TypeLong || lval.kind == TypeUnsignedLong)
	l.longLongSuffix(longLong)
	if imag {
		return IMAGNUM
	}
	return NUM
}

func (l *lexer) lex(lval *yySymType) int {
	// Skip whitespace and block comments.
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			l.pos++
		case c == '\n':
			l.line++
			l.pos++
		case c == '/' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '*':
			if !l.skipComment() {
				return 0
			}
		case c == '#' && (l.lineMarker() || l.packPragma() || l.msPragma() || l.visibilityPragma() || l.targetPragma() || l.symbolPragma()):
		default:
			goto scan
		}
	}
	return 0 // EOF

scan:
	l.tokPos = l.srcPos
	c := l.src[l.pos]

	if tok, ok := l.separatedNumber(lval); ok {
		return tok
	}

	// Float literal starting with '.': e.g. .5, .25e-3
	if c == '.' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1]) {
		start := l.pos
		l.pos++ // consume '.'
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
		end := l.pos
		if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
			l.pos++
			if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
				l.pos++
			}
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
			end = l.pos
		}
		return l.floatLiteral(lval, start, end)
	}

	// Integer literals: decimal, hex (0x/0X), octal (0…).
	if isDigit(c) {
		if tok, ok := l.binaryConstant(lval); ok {
			return tok
		}
		start := l.pos
		if hexPrefix(l.src[l.pos:]) {
			l.pos += 2 // skip 0x
			for l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
				l.pos++
			}
			numEnd := l.pos
			// Check for hex-float: 0x<hex>.<hex>p<sign><dec> (C99 §6.4.4.2)
			if l.pos < len(l.src) && (l.src[l.pos] == '.' || l.src[l.pos] == 'p' || l.src[l.pos] == 'P') {
				// optional fractional part
				if l.src[l.pos] == '.' {
					l.pos++
					for l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
						l.pos++
					}
				}
				// required binary exponent: p or P, optional sign, decimal digits
				if l.pos < len(l.src) && (l.src[l.pos] == 'p' || l.src[l.pos] == 'P') {
					l.pos++
					if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
						l.pos++
					}
					for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
						l.pos++
					}
				}
				end := l.pos
				return l.floatLiteral(lval, start, end)
			}
			return l.intLiteral(lval, start, numEnd)
		}
		// Decimal: scan digits first.
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
		// Check for float indicators: decimal point or exponent.
		isFloat := false
		end := l.pos
		if l.pos < len(l.src) && l.src[l.pos] == '.' {
			isFloat = true
			l.pos++ // consume '.'
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
			end = l.pos
		}
		if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
			isFloat = true
			l.pos++
			if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
				l.pos++
			}
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
			end = l.pos
		}
		if isFloat || l.pos < len(l.src) && (l.src[l.pos] == 'f' || l.src[l.pos] == 'F') {
			return l.floatLiteral(lval, start, end)
		}
		return l.intLiteral(lval, start, l.pos)
	}

	// Character literals: 'x' or '\n' etc.
	if c == '\'' {
		return l.charConstant(lval)
	}

	if c == '"' {
		return l.scanString(lval, "")
	}

	// Identifiers and keywords.
	if identCharLen(l.src, l.pos) > 0 {
		word := l.scanIdentifier() // with universal character names (ucn.go)
		if _, ok := literalPrefixes[word]; ok && l.pos < len(l.src) && encodingPrefix(word, l.src[l.pos]) {
			switch l.src[l.pos] {
			case '"':
				return l.scanString(lval, word)
			case '\'':
				return l.scanTok(lval) // charConstant, which looks at the prefix
			}
		}
		if !cStd.reserves(word) {
			lval.sval = word
			return ID
		}
		l.gnuWord(word, lval)
		if word == "__extension__" {
			l.scope.extension++ // until the parser has what it applies to, see extended
			return EXTENSION
		}
		if tok := l.complexWord(word, lval); tok != 0 {
			return tok
		}
		if word == "nullptr" {
			return NULLPTR
		}
		if word == "true" || word == "false" {
			return boolConstant(word, lval)
		}
		if word == "__thread" || word == "_Thread_local" || word == "thread_local" {
			if l.frame.parens > 0 && !l.frame.structBody {
				lval.sval = word
				return THREAD
			}
			l.threadSpecifier(word)
			return l.lex(lval)
		}
		// GCC __attribute__((...)) — scan and consume the ((...)) block.
		// Only the attributes of a struct type become tokens (see attrs.go).
		if word == "__attribute__" || word == "__attribute" {
			misplaced, reported, waiting := l.misplacedAttribute(), l.errors, len(l.frame.attrs)
			l.scope.attrAfter = l.scope.attrAfter || l.prevTok == ')'
			toks, vals := l.scanAttribute()
			if misplaced && l.errors == reported {
				l.Error("syntax error before '" + word + "': no attribute follows an expression")
			}
			if misplaced { // reported, once
				l.frame.attrs = l.frame.attrs[:min(waiting, len(l.frame.attrs))]
			}
			if len(toks) == 0 || misplaced && toks[0] == ATTR_OTHER {
				return l.lex(lval)
			}
			l.pendingToks = append(l.pendingToks, toks[1:]...)
			l.pendingTokIvals = append(l.pendingTokIvals, vals[1:]...)
			lval.ival = vals[0]
			return toks[0]
		}
		if word == "_Atomic" && l.atomicSpecifierAhead() {
			return ATOMIC_SPEC
		}
		if tok, ok := keywords[word]; ok {
			lval.ival = int(qualifierWords[word])
			l.operandMark(tok, lval)
			lval.flag = word == "typeof_unqual"
			return tok
		}
		lval.sval = word
		return ID
	}

	// Single- and two-character operators.
	l.pos++
	switch c {
	case '+':
		if l.pos < len(l.src) && l.src[l.pos] == '+' {
			l.pos++
			return INC
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return PLUSEQ
		}
		return int('+')
	case '.':
		if l.pos+1 < len(l.src) && l.src[l.pos] == '.' && l.src[l.pos+1] == '.' {
			l.pos += 2
			return ELLIPSIS
		}
		return int('.')
	case '-':
		if l.pos < len(l.src) && l.src[l.pos] == '>' {
			l.pos++
			return ARROW
		}
		if l.pos < len(l.src) && l.src[l.pos] == '-' {
			l.pos++
			return DEC
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return MINUSEQ
		}
		return int('-')
	case '*':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return STAREQ
		}
		return int('*')
	case '/':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return DIVEQ
		}
		return int('/')
	case '%':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return MODEQ
		}
		return int('%')
	case '<':
		if l.pos < len(l.src) && l.src[l.pos] == '<' {
			l.pos++
			if l.pos < len(l.src) && l.src[l.pos] == '=' {
				l.pos++
				return SHLEQ
			}
			return LSHIFT
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return LE
		}
		return int('<')
	case '>':
		if l.pos < len(l.src) && l.src[l.pos] == '>' {
			l.pos++
			if l.pos < len(l.src) && l.src[l.pos] == '=' {
				l.pos++
				return SHREQ
			}
			return RSHIFT
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return GE
		}
		return int('>')
	case '=':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return EQ
		}
		return int('=')
	case '&':
		if l.pos < len(l.src) && l.src[l.pos] == '&' {
			l.pos++
			return ANDAND
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return ANDEQ
		}
		return int('&')
	case '|':
		if l.pos < len(l.src) && l.src[l.pos] == '|' {
			l.pos++
			return OROR
		}
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return OREQ
		}
		return int('|')
	case '^':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return XOREQ
		}
		return int('^')
	case '!':
		if l.pos < len(l.src) && l.src[l.pos] == '=' {
			l.pos++
			return NE
		}
		return int('!')
	case '?':
		return QUESTION
	case '[':
		// "[[": attributes in the syntax of C23, one token (stdattr.go).
		if l.stdSecond() {
			return l.stdAttrs(lval)
		}
		return int(c)
	default:
		if l.stray(c) {
			return l.lex(lval)
		}
		return int(c)
	}
}

// skipComment advances past a /* ... */ block comment.
// Returns false if the comment is unterminated.
func (l *lexer) skipComment() bool {
	l.pos += 2 // consume /*
	for l.pos+1 < len(l.src) {
		if l.src[l.pos] == '\n' {
			l.line++
		}
		if l.src[l.pos] == '*' && l.src[l.pos+1] == '/' {
			l.pos += 2
			return true
		}
		l.pos++
	}
	l.Error("unterminated block comment")
	return false
}

// warn reports something that does not stop the compilation.
func (l *lexer) warn(s string) {
	line, isError := warnOpts.diagnostic(warningClass(s), l.file, l.prefix(), s, l.usedIn())
	if line != "" {
		fmt.Fprintln(os.Stderr, line)
	}
	if isError {
		l.errors++
	}
}

// around returns the source text before and after the current position, without
// line markers.
func (l *lexer) around() (before, after string) {
	const far = 2000 // enough to find some text between the markers
	clean := func(s string) string { return strings.ReplaceAll(withoutMarkers(s), "\n", " ") }
	start := strings.LastIndexByte(l.src[:max(0, l.pos-far)], '\n') + 1
	end := len(l.src)
	if l.pos+far < end {
		end = l.pos + far + strings.IndexByte(l.src[l.pos+far:]+"\n", '\n')
	}
	before, after = clean(l.src[start:l.pos]), clean(l.src[l.pos:end])
	return before[max(0, len(before)-60):], after[:min(40, len(after))]
}

// Error satisfies yyLexer; it is called by the parser on syntax errors.
func (l *lexer) Error(s string) {
	ctx := ""
	if l.pos < len(l.src) {
		before, after := l.around()
		ctx = fmt.Sprintf(" [before: %q after: %q]", before, after)
	}
	fmt.Fprintf(os.Stderr, "%s%s%s%s\n", l.prefix(), s, ctx, l.usedIn())
	if l.firstError == "" {
		l.firstError = s + ctx
	}
	l.errors++
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}
