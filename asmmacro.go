package main

import (
	"slices"
	"strconv"
	"strings"
)

// asmmacro.go — .macro, .rept, .irp and .irpc, and the .if family. A body is
// kept as text; a call makes a source of it, with the arguments put in.

type asmMacro struct {
	name   string
	params []asmParam
	body   string
}

type asmParam struct {
	name     string
	value    string // the default
	required bool
	rest     bool // takes all that is left
}

// asmExpansion marks the text of a macro, which .exitm leaves.
type asmExpansion struct{}

// body collects the text up to the end of a macro or a repetition: the
// statements between, in which others of the kind may be nested.
func (a *assembler) body(begin []string, end string) (string, *asmError) {
	src := a.sources[len(a.sources)-1]
	start, depth := src.pos, 1
	for {
		stmt, at, ok := src.next()
		if !ok {
			return "", asmErrorf(0, "this has no '%s'", end)
		}
		s := &asmScanner{src: stmt}
		word := s.word()
		for s.pos < len(stmt) && s.accept(':') { // after labels
			s.skip()
			word = s.word()
		}
		switch {
		case slices.Contains(begin, word):
			depth++
		case word == end || end == ".endm" && word == ".endmacro":
			if depth--; depth == 0 {
				return src.text[min(start, at):at], nil
			}
		}
	}
}

func (a *assembler) directiveMacro(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	name := strings.ToLower(s.macroWord())
	if name == "" {
		return asmErrorf(at, "the name of the macro is missing")
	}
	m := &asmMacro{name: name}
	s.accept(',')
	for s.peek() != 0 {
		p := asmParam{name: s.macroWord()}
		if p.name == "" {
			return s.unexpected()
		}
		if slices.ContainsFunc(m.params, func(q asmParam) bool { return q.name == p.name }) {
			return asmErrorf(s.pos, "macro '%s' has two parameters '%s'", name, p.name)
		}
		if s.accept(':') {
			switch at := s.pos; s.word() {
			case "req":
				p.required = true
			case "vararg":
				p.rest = true
			default:
				return asmErrorf(at, "'req' or 'vararg' is expected")
			}
		}
		if s.accept('=') {
			var err *asmError
			if p.value, err = s.argument(); err != nil {
				return err
			}
		}
		m.params = append(m.params, p)
		s.accept(',')
	}
	var err *asmError
	if m.body, err = a.body([]string{".macro"}, ".endm"); err != nil {
		return err
	}
	if a.macros[name] != nil {
		return asmErrorf(at, "macro '%s' is already defined", name)
	}
	a.macros[name] = m
	return nil
}

// macroWord reads the name of a macro or a parameter.
func (s *asmScanner) macroWord() string { return s.rawWord() }

// argument reads an argument of a macro. Blanks end it, but not the ones beside
// an operator or in parentheses, and quotes hold it together. For macOS it is
// read as LLVM reads it there (macArgument).
func (s *asmScanner) argument() (string, *asmError) {
	if s.forMacOS() {
		return s.macArgument(false), nil
	}
	var out strings.Builder
	if s.peek() == '"' {
		end := skipAsmQuoted(s.src, s.pos)
		text := s.src[s.pos+1 : max(end-1, s.pos+1)]
		s.pos = end
		return text, nil
	}
	depth := 0
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == ',':
			return out.String(), nil
		case c == '\'' || c == '"':
			end := skipAsmQuoted(s.src, s.pos)
			out.WriteString(s.src[s.pos:end])
			s.pos = end
			continue
		case c == '(':
			depth++
		case c == ')':
			depth--
		case isAsmBlank(c):
			before := byte(0)
			if text := out.String(); text != "" {
				before = text[len(text)-1]
			}
			next := s.peek()
			if next == 0 {
				return out.String(), nil
			}
			if asmJoins(before) || asmJoins(next) && next != '#' && next != '"' {
				continue // the blanks beside an operator mean nothing
			}
			if depth <= 0 {
				return out.String(), nil
			}
			out.WriteByte(' ')
			continue
		}
		out.WriteByte(c)
		s.pos++
	}
	return out.String(), nil
}

// macArgument reads an argument of a macro as LLVM reads one for macOS. Only
// a comma parts two arguments, and not one in parentheses. The blanks of an
// argument mean nothing and are not part of it: what stands on both sides of
// one is joined, so that "1 2" is 12. quoted says that a string keeps its
// quotes, which it does where the body has the argument by its number.
func (s *asmScanner) macArgument(quoted bool) string {
	var out strings.Builder
	depth := 0
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == ',' && depth == 0:
			return out.String()
		case isAsmBlank(c):
			s.pos++
			continue
		case c == '\'' || c == '"':
			end := skipAsmQuoted(s.src, s.pos)
			if text := s.src[s.pos:end]; c == '"' && !quoted {
				out.WriteString(text[1:max(len(text)-1, 1)])
			} else {
				out.WriteString(text)
			}
			s.pos = end
			continue
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		}
		out.WriteByte(c)
		s.pos++
	}
	return out.String()
}

// asmJoins reports whether blanks beside c do not separate.
func asmJoins(c byte) bool { return !isAsmWord(c) && c != '"' && c != '\'' && c != '\\' && c != '#' }

// call expands a macro.
func (a *assembler) call(m *asmMacro, s *asmScanner) *asmError {
	if a.mac != nil && len(m.params) == 0 {
		return a.callNumbered(m, s)
	}
	values := map[string]string{}
	given := map[string]bool{}
	next, keyword := 0, false
	for s.peek() != 0 {
		// name=value
		at := s.pos
		if word := s.macroWord(); word != "" && s.peek() == '=' && !strings.HasPrefix(s.src[s.pos:], "==") {
			i := slices.IndexFunc(m.params, func(p asmParam) bool { return p.name == word })
			if i < 0 {
				return asmErrorf(at, "macro '%s' has no parameter '%s'", m.name, word)
			}
			s.pos++
			value, err := s.argument()
			if err != nil {
				return err
			}
			values[word], given[word], keyword = value, value != "", true
			s.accept(',')
			continue
		}
		s.pos = at
		if keyword {
			return asmErrorf(at, "can't mix positional and keyword arguments")
		}
		if next == len(m.params) {
			return asmErrorf(at, "too many positional arguments for macro '%s'", m.name)
		}
		p := m.params[next]
		next++
		if p.rest {
			values[p.name] = strings.TrimSpace(s.src[s.pos:])
			given[p.name] = true
			break
		}
		value, err := s.argument()
		if err != nil {
			return err
		}
		values[p.name], given[p.name] = value, value != ""
		s.accept(',')
	}
	for _, p := range m.params {
		if !given[p.name] {
			if p.required {
				return asmErrorf(0, "missing value for required parameter '%s' of macro '%s'", p.name, m.name)
			}
			values[p.name] = p.value
		}
	}
	text := a.substitute(m.body, values)
	return a.expand("macro "+m.name, text, true)
}

// callNumbered expands a macro that declares no parameters, for macOS: its
// arguments are $0, $1 and so on in the body, $n is how many there are, and $$
// is a dollar.
func (a *assembler) callNumbered(m *asmMacro, s *asmScanner) *asmError {
	var args []string
	for s.peek() != 0 {
		args = append(args, s.macArgument(true))
		if !s.accept(',') && s.peek() != 0 {
			return s.unexpected()
		}
	}
	var out strings.Builder
	body := m.body
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '$' || i+1 == len(body) {
			out.WriteByte(c)
			continue
		}
		switch next := body[i+1]; {
		case next == '$':
			out.WriteByte('$')
		case next == 'n':
			out.WriteString(strconv.Itoa(len(args)))
		case next >= '0' && next <= '9':
			if n := int(next - '0'); n < len(args) {
				out.WriteString(args[n])
			}
		default:
			out.WriteByte(c)
			continue
		}
		i++
	}
	return a.expand("macro "+m.name, out.String(), true)
}

// expand reads a text next, in place of the statement.
func (a *assembler) expand(what, text string, macro bool) *asmError {
	if len(a.sources) > 1000 {
		return asmErrorf(0, "macros are nested too deeply")
	}
	if a.expands++; a.expands > 10_000_000 {
		a.ended = true
		return asmErrorf(0, "too many macro calls")
	}
	src := &asmSource{name: a.at.src.name, text: text, parent: a.at, what: what, conds: len(a.conds)}
	if macro {
		src.macro = &asmExpansion{}
	}
	a.sources = append(a.sources, src)
	return nil
}

// substitute puts the values into a body: \name, \@ for the number of the call,
// and \() for nothing.
func (a *assembler) substitute(body string, values map[string]string) string {
	var out strings.Builder
	for i := 0; i < len(body); {
		c := body[i]
		if c != '\\' || i+1 == len(body) {
			out.WriteByte(c)
			i++
			continue
		}
		switch rest := body[i+1:]; {
		case rest[0] == '@':
			out.WriteString(strconv.Itoa(a.expands))
			i += 2
		case strings.HasPrefix(rest, "()"):
			i += 3
		case rest[0] == '\\':
			out.WriteString(`\\`)
			i += 2
		default:
			n := 0
			for n < len(rest) && isAsmWord(rest[n]) {
				n++
			}
			name := rest[:n]
			value, ok := values[name]
			if !ok && strings.Contains(name, ".") { // \x.4s
				name, _, _ = strings.Cut(name, ".")
				value, ok = values[name]
			}
			if !ok || name == "" {
				out.WriteByte(c)
				i++
				continue
			}
			out.WriteString(value)
			i += 1 + len(name)
		}
	}
	return out.String()
}

func (a *assembler) directivePurgem(s *asmScanner) *asmError {
	for {
		s.skip()
		at := s.pos
		name := strings.ToLower(s.macroWord())
		if a.macros[name] == nil {
			return asmErrorf(at, "there is no macro '%s'", name)
		}
		delete(a.macros, name)
		if !s.accept(',') {
			return s.end()
		}
	}
}

func (a *assembler) directiveExitm(s *asmScanner) *asmError {
	for i := len(a.sources) - 1; i >= 0; i-- {
		if src := a.sources[i]; src.macro != nil {
			a.conds = a.conds[:src.conds]
			a.sources = a.sources[:i]
			return nil
		}
	}
	return asmErrorf(0, "'.exitm' outside of a macro")
}

var asmRepeats = []string{".rept", ".irp", ".irpc"}

func (a *assembler) directiveRept(s *asmScanner) *asmError {
	n, err := s.constant()
	if err != nil {
		return err
	}
	if err := s.end(); err != nil {
		return err
	}
	at := a.at.src.pos
	body, err := a.body(asmRepeats, ".endr")
	if err != nil {
		return err
	}
	switch {
	case n < 0:
		return asmErrorf(0, "negative count %d", n)
	case n*int64(len(body)) > maxObjectSize:
		return asmErrorf(0, "%d repetitions are too many", n)
	}
	return a.repeat(at, body, strings.Repeat(body+"\n", int(n)))
}

// repeat reads text next, which is the body at the place at of the source over
// and over.
func (a *assembler) repeat(at int, body, text string) *asmError {
	if err := a.expand("", text, false); err != nil {
		return err
	}
	src := a.sources[len(a.sources)-1]
	src.body, src.lines = at, strings.Count(body, "\n")+1
	return nil
}

// repeater is .irp, once for each argument, and .irpc, once for each character.
func repeater(chars bool) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		s.skip()
		at := s.pos
		name := s.macroWord()
		if name == "" {
			return asmErrorf(at, "the name of the parameter is missing")
		}
		s.accept(',')
		var values []string
		if chars {
			text := strings.TrimSpace(s.src[s.pos:])
			if strings.HasPrefix(text, `"`) {
				text = strings.Trim(text, `"`)
			}
			for _, c := range []byte(text) {
				if !isAsmBlank(c) {
					values = append(values, string(c))
				}
			}
		} else {
			for s.peek() != 0 {
				v, err := s.argument()
				if err != nil {
					return err
				}
				values = append(values, v)
				s.accept(',')
			}
		}
		start := a.at.src.pos
		body, err := a.body(asmRepeats, ".endr")
		if err != nil {
			return err
		}
		if len(values) == 0 {
			values = []string{""}
		}
		var text strings.Builder
		for _, v := range values {
			text.WriteString(a.substitute(body, map[string]string{name: v}))
			text.WriteByte('\n')
		}
		return a.repeat(start, body, text.String())
	}
}

// ── conditions ──────────────────────────────────────────────────────────────

// asmCond is an .if that is open.
type asmCond struct {
	pos    asmPos
	active bool // the statements count
	done   bool // a branch was taken, or none may be
	last   bool // after .else
}

// asmConditionals are the directives that count also where statements do not.
var asmConditionals map[string]func(a *assembler, s *asmScanner, name string) *asmError

func init() {
	asmConditionals = map[string]func(a *assembler, s *asmScanner, name string) *asmError{
		".else": (*assembler).directiveElse, ".elseif": (*assembler).directiveElseif, ".endif": (*assembler).directiveEndif, ".endc": (*assembler).directiveEndif,
	}
	for name := range asmConditions {
		asmConditionals[name] = (*assembler).directiveIf
	}
}

func compared(f func(n int64) bool) func(a *assembler, s *asmScanner) (bool, *asmError) {
	return func(a *assembler, s *asmScanner) (bool, *asmError) {
		n, err := s.constant()
		if err != nil {
			return false, err
		}
		return f(n), s.end()
	}
}

func defined(want bool) func(a *assembler, s *asmScanner) (bool, *asmError) {
	return func(a *assembler, s *asmScanner) (bool, *asmError) {
		s.skip()
		name, err := s.symbolName()
		if err != nil {
			return false, err
		}
		sym := a.symbols[name]
		_, isReg := tgt.asm.cfi().register(s, name)
		return (isReg || sym != nil && (sym.kind != asmUndefined || sym.weakref != nil)) == want, s.end()
	}
}

func sameText(want, quoted bool) func(a *assembler, s *asmScanner) (bool, *asmError) {
	return func(a *assembler, s *asmScanner) (bool, *asmError) {
		var texts [2]string
		for i := range texts {
			s.skip()
			var err *asmError
			if quoted {
				if texts[i], err = s.quoted(); err != nil {
					return false, err
				}
			} else {
				end := len(s.src)
				if n := strings.IndexByte(s.src[s.pos:], ','); i == 0 && n >= 0 {
					end = s.pos + n
				}
				texts[i] = strings.TrimSpace(s.src[s.pos:end])
				s.pos = end
			}
			if i == 0 && !s.accept(',') {
				return false, s.unexpected()
			}
		}
		return (texts[0] == texts[1]) == want, s.end()
	}
}

func blank(want bool) func(a *assembler, s *asmScanner) (bool, *asmError) {
	return func(a *assembler, s *asmScanner) (bool, *asmError) { return (s.peek() == 0) == want, nil }
}

var asmConditions = map[string]func(a *assembler, s *asmScanner) (bool, *asmError){
	".if": compared(func(n int64) bool { return n != 0 }), ".ifne": compared(func(n int64) bool { return n != 0 }),
	".ifeq": compared(func(n int64) bool { return n == 0 }), ".iflt": compared(func(n int64) bool { return n < 0 }),
	".ifle": compared(func(n int64) bool { return n <= 0 }), ".ifgt": compared(func(n int64) bool { return n > 0 }),
	".ifge": compared(func(n int64) bool { return n >= 0 }), ".ifdef": defined(true), ".ifndef": defined(false), ".ifnotdef": defined(false),
	".ifc": sameText(true, false), ".ifnc": sameText(false, false), ".ifeqs": sameText(true, true), ".ifnes": sameText(false, true),
	".ifb": blank(true), ".ifnb": blank(false),
}

func (a *assembler) directiveIf(s *asmScanner, name string) *asmError {
	c := asmCond{pos: a.at, done: true}
	if len(a.conds) == 0 || a.conds[len(a.conds)-1].active {
		ok, err := asmConditions[name](a, s)
		c.active, c.done = ok, ok
		if err != nil {
			c.done = true
		}
		a.conds = append(a.conds, c)
		return err
	}
	a.conds = append(a.conds, c)
	return nil
}

func (a *assembler) openCond(name string) (*asmCond, *asmError) {
	if len(a.conds) == 0 {
		return nil, asmErrorf(0, "'%s' without '.if'", name)
	}
	return &a.conds[len(a.conds)-1], nil
}

func (a *assembler) directiveElseif(s *asmScanner, name string) *asmError {
	c, err := a.openCond(name)
	if err != nil {
		return err
	}
	if c.last {
		return asmErrorf(0, "'%s' after '.else'", name)
	}
	c.active = false
	if c.done {
		return nil
	}
	n, err := s.constant()
	c.active, c.done = err == nil && n != 0, err != nil || n != 0
	return err
}

func (a *assembler) directiveElse(s *asmScanner, name string) *asmError {
	c, err := a.openCond(name)
	if err != nil {
		return err
	}
	if c.last {
		return asmErrorf(0, "'%s' after '.else'", name)
	}
	c.active, c.done, c.last = !c.done, true, true
	return s.end()
}

func (a *assembler) directiveEndif(s *asmScanner, name string) *asmError {
	if _, err := a.openCond(name); err != nil {
		return err
	}
	a.conds = a.conds[:len(a.conds)-1]
	return s.end()
}
