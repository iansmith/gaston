package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// pragmasym.go: the pragmas of GCC that speak of a symbol or to the reader,
// as GCC 13 has them.
//
//	#pragma weak name              the symbol name is weak
//	#pragma weak name = target     name is a weak alias of target
//	#pragma redefine_extname old new
//	                               the symbol of the object or function old is new
//	#pragma message("text")        note: '#pragma message: text'
//
// The first two are for a declaration that comes before the pragma or after
// it, in a block too, and no macro is expanded in them. An alias needs no
// declaration of the name; its target is defined in the file. A name that
// is static where the pragma stands is an error; one that is declared static
// later is left alone.
//
// The third expands macros. It renames what the file has declared with
// external linkage and not defined (a tentative definition is none), and
// otherwise the next declaration that is not the definition of a function.
// Of what is defined already GCC says that the pragma is ignored, as it says
// of a name with an asm label; an asm label on the later declaration goes
// before the pragma too. A static name is not renamed.
//
// The fourth expands macros too and joins its strings; its note is given
// whatever the options are, in a system header too.
//
// The preprocessor checks the first three and hands them to the lexer as
// "#pragma weak(name)", "#pragma weak(name=target)" and
// "#pragma redefine_extname(old,new)".

const (
	weakPrefix   = "#pragma weak("
	renamePrefix = "#pragma redefine_extname("
)

func init() {
	for _, name := range []string{"weak", "redefine_extname", "message"} {
		warningClasses = append(warningClasses, struct{ text, class string }{"'#pragma " + name + "'", "pragmas"})
	}
}

// pragmaSymbol executes "#pragma weak" and "#pragma redefine_extname": at is
// the name of the pragma and toks what follows it.
func (p *preprocessor) pragmaSymbol(at ppTok, toks []ppTok, line int) []ppTok {
	name := at.text
	if name == "redefine_extname" {
		toks = p.expandList(toks)
	}
	if p.cpp {
		return p.pragmaKept(at, toks)
	}
	at.kind, at.noExpand = ppPragma, true
	malformed := func() []ppTok {
		p.warnAt(line, "malformed '#pragma %s', ignored", name)
		return nil
	}
	junk := func(rest []ppTok) {
		if len(rest) > 0 {
			p.warnAt(line, "junk at end of '#pragma %s'", name)
		}
	}
	if name == "redefine_extname" {
		if len(toks) < 2 || toks[0].kind != ppIdent || toks[1].kind != ppIdent {
			return malformed()
		}
		junk(toks[2:])
		at.text = renamePrefix + toks[0].text + "," + toks[1].text + ")"
		return []ppTok{at}
	}
	switch {
	case len(toks) == 0 || toks[0].kind != ppIdent:
		return malformed()
	case len(toks) == 1 || !toks[1].is("="):
		junk(toks[1:])
		at.text = weakPrefix + toks[0].text + ")"
	case len(toks) == 2 || toks[2].kind != ppIdent:
		return malformed()
	default:
		junk(toks[3:])
		at.text = weakPrefix + toks[0].text + "=" + toks[2].text + ")"
	}
	return []ppTok{at}
}

// pragmaKept returns the pragma named by at, with toks behind the name, as -E
// leaves it to the compiler: on a line of its own.
func (p *preprocessor) pragmaKept(at ppTok, toks []ppTok) []ppTok {
	at.kind, at.noExpand = ppPragma, true
	at.text = "#pragma " + spell(append([]ppTok{at}, toks...))
	return []ppTok{at}
}

// pragmaMessage executes "#pragma message"; at is the name and toks what
// follows it.
func (p *preprocessor) pragmaMessage(at ppTok, toks []ppTok, line int) []ppTok {
	toks = p.expandList(toks)
	if p.cpp {
		return p.pragmaKept(at, toks)
	}
	p.message(toks, line)
	return nil
}

func (p *preprocessor) message(toks []ppTok, line int) {
	paren := len(toks) > 0 && toks[0].is("(")
	if paren {
		toks = toks[1:]
	}
	var text strings.Builder
	n := 0
	for ; n < len(toks) && toks[n].kind == ppString; n++ {
		if toks[n].text[0] != '"' {
			if n > 0 {
				p.errorAt(line, "a wide string is invalid in this context")
				return
			}
			break
		}
		s, err := strconv.Unquote(toks[n].text) // the escapes that C and Go share
		if err != nil {
			s = unescapeString(toks[n].text[1 : len(toks[n].text)-1])
		}
		text.WriteString(s)
	}
	rest := toks[n:]
	switch {
	case n == 0:
		p.warnAt(line, "expected a string after '#pragma message'")
		return
	case paren && (len(rest) == 0 || !rest[0].is(")")):
		p.warnAt(line, "malformed '#pragma message', ignored")
		return
	case paren:
		rest = rest[1:]
	}
	if len(rest) > 0 {
		p.warnAt(line, "junk at end of '#pragma message'")
	}
	fmt.Fprintf(os.Stderr, "%s:%d: note: '#pragma message: %s'\n", p.files[len(p.files)-1].name, line, text.String())
}

// symbolPragmas is what the pragmas of the file ask for.
type symbolPragmas struct {
	weak     []weakPragma
	renames  map[string]string // old to new, for a declaration to come
	defined  map[string]bool   // the objects that the file has defined with an initializer
	typedefs map[string]srcPos // the typedef names of the file, each where it is first declared
}

// weakPragma is a "#pragma weak"; target is empty if it has none.
type weakPragma struct {
	name, target string
	pos          srcPos
	static       bool // the name had internal linkage where the pragma is
}

// symbolPragma reads a pragma that pragmaSymbol wrote, if the lexer is at one.
func (l *lexer) symbolPragma() bool {
	src := l.src[l.pos:]
	for _, prefix := range []string{weakPrefix, renamePrefix} {
		rest, ok := strings.CutPrefix(src, prefix)
		end := strings.IndexByte(rest, ')')
		if !ok || end < 0 {
			continue
		}
		l.pos += len(prefix) + end + 1
		if prefix == weakPrefix {
			name, target, _ := strings.Cut(rest[:end], "=")
			l.pragmaWeak(name, target)
		} else {
			old, name, _ := strings.Cut(rest[:end], ",")
			l.pragmaRename(old, name)
		}
		return true
	}
	return false
}

// linked reports whether the file has declared name so far as an object or a
// function, and whether with internal linkage.
func (l *lexer) linked(name string) (declared, internal bool) {
	if k := l.linkage[name]; k != nil {
		return true, k.internal
	}
	e := l.sym.globals[name]
	return e != nil && e.isGlobal, e != nil && e.isGlobal && e.isStatic
}

func (l *lexer) pragmaWeak(name, target string) {
	_, internal := l.linked(name)
	l.pragmas.weak = append(l.pragmas.weak, weakPragma{name, target, l.srcPos, internal})
}

// external reports whether the file has declared name so far as an object or
// a function with external linkage.
func (l *lexer) external(name string) bool {
	declared, internal := l.linked(name)
	return declared && !internal
}

func (l *lexer) pragmaRename(old, name string) {
	pending, isPending := l.pragmas.renames[old]
	switch label := l.asmLabels[old]; {
	case isPending && pending != name:
		l.warn("'#pragma redefine_extname' ignored due to conflict with previous '#pragma redefine_extname'")
	case isPending:
	case label != "" && label != name, label == "" && (l.inline.defined[old] || l.pragmas.defined[old]):
		// GCC has given the symbol of a definition its name by now.
		l.warn("'#pragma redefine_extname' ignored due to conflict with previous rename")
	case label != "":
	case l.external(old):
		l.asmLabels[old] = name
	default:
		if l.pragmas.renames == nil {
			l.pragmas.renames = map[string]string{}
		}
		l.pragmas.renames[old] = name
	}
}

// renameDeclared is called with every declaration that is not the definition
// of a function, before its asm label is looked at. It gives the symbol the
// name that a "#pragma redefine_extname" before the declaration has for it,
// and notes the typedef names for pragmaUnit.
func (l *lexer) renameDeclared(ds *DeclSpec, d *Declarator, ct *CType) {
	if _, seen := l.pragmas.typedefs[d.Name]; ds.IsTypedef && !seen && l.atFileScope() {
		if l.pragmas.typedefs == nil {
			l.pragmas.typedefs = map[string]srcPos{}
		}
		l.pragmas.typedefs[d.Name] = d.pos
	}
	if d.Init != nil && l.atFileScope() {
		if l.pragmas.defined == nil {
			l.pragmas.defined = map[string]bool{}
		}
		l.pragmas.defined[d.Name] = true
	}
	name, pending := l.pragmas.renames[d.Name]
	if !pending || ds.IsTypedef || ds.IsStatic || ct == nil || !(l.atFileScope() || ds.IsExtern || ct.IsFuncType) {
		return
	}
	delete(l.pragmas.renames, d.Name)
	switch {
	case d.label != nil && d.label.name != name:
		l.warn("'#pragma redefine_extname' ignored due to conflict with 'asm' declaration")
	case l.asmLabels[d.Name] == "":
		l.asmLabels[d.Name] = name
	}
}

// pragmaUnit is called at the end of the translation unit with its
// declarations. It makes the symbols weak and declares the aliases that have
// no declaration; the result is what there is to add to the declarations.
func (l *lexer) pragmaUnit(decls []*Node) (added []*Node) {
	if len(l.pragmas.weak) == 0 {
		return nil
	}
	first, defined := map[string]*Node{}, map[string]*Node{}
	for _, n := range decls {
		if n.Kind != KindVarDecl && n.Kind != KindFunDecl {
			continue
		}
		if first[n.Name] == nil {
			first[n.Name] = n
		}
		if !n.IsExtern {
			defined[n.Name] = n
		}
	}
	defer func(at srcPos) { l.srcPos = at }(l.srcPos)
	for _, w := range l.pragmas.weak {
		n := first[w.name]
		l.srcPos = w.pos
		// The parser may have a declaration still to reduce when the lexer
		// reads the pragma behind it, so what the name was then is told here,
		// by the lines.
		if t, isType := l.pragmas.typedefs[w.name]; isType && n == nil && t.file == w.pos.file && t.line < w.pos.line {
			l.srcPos = t
			l.warn(fmt.Sprintf("'#pragma weak' declaration of '%s' not allowed, ignored", w.name))
			continue
		}
		switch {
		case w.static && n != nil:
			l.srcPos = n.Pos
			l.Error(fmt.Sprintf("weak declaration of '%s' must be public", w.name))
			continue
		case n != nil && (n.IsStatic || l.linkage[w.name] != nil && l.linkage[w.name].internal):
			continue // declared static after the pragma, which is not for it
		case w.target == "":
		case defined[w.name] != nil:
			l.srcPos = defined[w.name].Pos
			l.Error(fmt.Sprintf("'%s' defined both normally and as 'alias' attribute", w.name))
			continue
		case defined[w.target] == nil:
			l.Error(fmt.Sprintf("'%s' aliased to undefined symbol '%s'", w.name, w.target))
			continue
		case n != nil:
			n.AliasTarget = w.target
		default:
			n = aliasOf(defined[w.target], w.name, w.pos)
			first[w.name] = n
			added = append(added, n)
		}
		s := l.symAttrs[w.name]
		if s == nil {
			s = &SymbolAttrs{}
			l.symAttrs[w.name] = s
		}
		s.Weak = true
	}
	return added
}

// aliasOf returns a declaration of name as an alias of what target defines,
// with its type.
func aliasOf(target *Node, name string, pos srcPos) *Node {
	n := *target
	n.Name, n.Pos, n.AliasTarget = name, pos, target.Name
	n.IsExtern, n.IsStatic, n.InlineOnly = true, false, false
	n.Children, n.Init, n.Cleanup = nil, nil, nil
	if n.Kind == KindFunDecl && n.Fn != nil {
		n.Children = n.Fn.paramNodes()
	}
	return &n
}
