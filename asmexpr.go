package main

import (
	"strconv"
	"strings"
)

// asmexpr.go — expressions of assembler text. An expression is read into a tree
// that names symbols, and has a value when they have places: a number, or a
// symbol and a number, or the same less another symbol.

// asmExpr is a node: a number if op is 0, a symbol if it is "s", else an operator
// on x and, if it has two operands, y.
type asmExpr struct {
	op    string
	n     int64
	sym   *asmSym
	apart bool // symbol has an @operator and must not cancel via distance
	x, y  *asmExpr
}

// asmValue is add - sub + n. A symbol in it has a place, or none in this file.
type asmValue struct {
	add, sub *asmSym
	n        int64
	apart    bool // add has an @operator and must not cancel with a subtracted symbol
}

func (v asmValue) isNumber() bool { return v.add == nil && v.sub == nil }

// The binary operators and their precedence, which is not that of C.
var asmPrec = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "<>": 3, "!=": 3, "<": 3, ">": 3, "<=": 3, ">=": 3,
	"+": 4, "-": 4,
	"|": 5, "&": 5, "^": 5, "!": 5,
	"*": 6, "/": 6, "%": 6, "<<": 6, ">>": 6,
}

// constant reads an expression whose value is a number now.
func (s *asmScanner) constant() (int64, *asmError) {
	s.skip()
	at := s.pos
	e, err := s.expression()
	if err != nil {
		return 0, err
	}
	v, state := e.eval()
	if state == asmEvalError {
		return 0, asmErrorf(at, "%s", e.problem())
	}
	if state != asmEvalDone || !v.isNumber() {
		return 0, asmErrorf(at, "the value of '%s' is not a constant", strings.TrimSpace(s.src[at:s.pos]))
	}
	return v.n, nil
}

// expression reads an expression.
func (s *asmScanner) expression() (*asmExpr, *asmError) {
	e, err := s.binary(1)
	if err == nil && s.forMacOS() {
		// For macOS the operator of an address may stand behind all of
		// what it is of: _table+8@PAGE.
		if s.skip(); s.pos < len(s.src) && s.src[s.pos] == '@' {
			err = s.modifier()
		}
	}
	return e, err
}

// operated reads an expression in which one symbol may have an operator behind
// it, as in f@plt + 4, and returns the operator in lower case. It is one of the
// whole value.
func (s *asmScanner) operated() (*asmExpr, string, *asmError) {
	s.skip()
	at, name := s.pos, ""
	before := s.operator
	s.operator = &name
	e, err := s.expression()
	s.operator = before
	if err == nil && name != "" && e.op == "" {
		err = asmErrorf(at, "'@%s' of a number", name)
	}
	return e, name, err
}

func (s *asmScanner) binary(prec int) (*asmExpr, *asmError) {
	v, err := s.unary()
	if err == nil && s.operator != nil && *s.operator == "" && s.peek() == '@' {
		opAt := s.pos
		s.pos++
		if *s.operator = s.word(); *s.operator == "" {
			return nil, s.unexpected()
		}
		if v.op != "s" {
			return nil, asmErrorf(opAt, "'@%s' of a number", *s.operator)
		}
		v.apart = true
	}
	for err == nil {
		s.skip()
		rest := s.src[s.pos:]
		op := rest[:min(2, len(rest))]
		if asmPrec[op] == 0 {
			op = rest[:min(1, len(rest))]
		}
		p := asmPrec[op]
		if p == 0 || p < prec {
			break
		}
		at := s.pos
		s.pos += len(op)
		var w *asmExpr
		if w, err = s.binary(p + 1); err != nil {
			break
		}
		if w.op == "" {
			if (op == "/" || op == "%") && w.n == 0 {
				return nil, asmErrorf(at, "division by zero")
			}
			if (op == "<<" || op == ">>") && (w.n < 0 || w.n > 63) {
				return nil, asmErrorf(at, "shift by %d", w.n)
			}
		}
		v = (&asmExpr{op: op, x: v, y: w}).fold()
	}
	return v, err
}

func (s *asmScanner) unary() (*asmExpr, *asmError) {
	switch c := s.peek(); {
	case c == '-' || c == '+' || c == '~' || c == '!':
		s.pos++
		v, err := s.unary()
		if err != nil || c == '+' {
			return v, err
		}
		return (&asmExpr{op: "unary" + string(c), x: v}).fold(), nil
	case c == '(':
		s.pos++
		v, err := s.binary(1)
		if err == nil && !s.accept(')') {
			err = s.unexpected()
		}
		return v, err
	case c == '\'':
		n, err := s.character()
		return &asmExpr{n: n}, err
	case c >= '0' && c <= '9':
		at := s.pos
		word := s.word()
		if n := len(word) - 1; n > 0 && (word[n] == 'b' || word[n] == 'f') && word != "0b" && strings.Trim(word[:n], "0123456789") == "" ||
			word == "0b" {
			if s.asm == nil {
				return nil, asmErrorf(at, "'%s' is not a number", word)
			}
			sym, err := s.asm.numericLabel(at, word)
			return &asmExpr{op: "s", sym: sym}, err
		}
		v, ok := asmNumber(word)
		if !ok {
			return nil, asmErrorf(at, "'%s' is not a number", word)
		}
		return &asmExpr{n: v}, nil
	case isAsmWord(c) || c == '"':
		at := s.pos
		name, err := s.symbolName()
		if err != nil {
			return nil, err
		}
		if s.asm == nil {
			return nil, asmErrorf(at, "'%s' is not a number", name)
		}
		if name == "." {
			return &asmExpr{op: "s", sym: s.asm.here()}, nil
		}
		if s.forMacOS() && s.pos < len(s.src) && s.src[s.pos] == '@' {
			if err := s.modifier(); err != nil {
				return nil, err
			}
		}
		return (&asmExpr{op: "s", sym: s.asm.symbol(name)}).fold(), nil
	}
	return nil, s.unexpected()
}

// modifier reads the operator behind a symbol that says how its address is
// taken for macOS: name@PAGE. An expression has at most one.
func (s *asmScanner) modifier() *asmError {
	at := s.pos
	s.pos++
	word := "@" + s.word()
	switch {
	case asmMacOperators[word] == nil && word != "@got":
		return asmErrorf(at, "unknown operator '%s': an address is taken with @PAGE, @PAGEOFF, @GOTPAGE, @GOTPAGEOFF, "+
			"@TLVPPAGE or @TLVPPAGEOFF, and @GOT in data", asmRelName(word))
	case s.mod != "":
		return asmErrorf(at, "'%s' after '%s': an operand has one such operator", asmRelName(word), asmRelName(s.mod))
	}
	if s.mod, s.modAt = word, at; word == "@got" && s.asm != nil {
		// The entry of the symbol is meant: what follows in the statement
		// is no distance from the symbol itself (completeMac).
		s.asm.mac.apart = true
	}
	return nil
}

// character reads a character constant, whose closing quote may be missing.
func (s *asmScanner) character() (int64, *asmError) {
	at := s.pos
	s.pos++
	if s.pos >= len(s.src) {
		return 0, asmErrorf(at, "a character is missing")
	}
	c := s.src[s.pos]
	s.pos++
	if c == '\\' && s.pos < len(s.src) {
		c = s.escape()
	}
	if s.pos < len(s.src) && s.src[s.pos] == '\'' {
		s.pos++
	}
	return int64(c), nil
}

// escape reads what follows a backslash.
func (s *asmScanner) escape() byte {
	c := s.src[s.pos]
	s.pos++
	switch c {
	case 'b':
		return '\b'
	case 'f':
		return '\f'
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case 'x', 'X':
		v := byte(0)
		for s.pos < len(s.src) {
			d := strings.IndexByte("0123456789abcdef", s.src[s.pos]|0x20)
			if d < 0 {
				break
			}
			v = v<<4 | byte(d)
			s.pos++
		}
		return v
	}
	if c >= '0' && c <= '7' {
		v := c - '0'
		for i := 0; i < 2 && s.pos < len(s.src) && s.src[s.pos] >= '0' && s.src[s.pos] <= '7'; i++ {
			v = v<<3 | (s.src[s.pos] - '0')
			s.pos++
		}
		return v
	}
	return c
}

// asmNumber returns the value of a number, modulo 2^64.
func asmNumber(word string) (int64, bool) {
	base, digits := uint64(10), word
	switch {
	case strings.HasPrefix(word, "0x"):
		base, digits = 16, word[2:]
	case strings.HasPrefix(word, "0b"):
		base, digits = 2, word[2:]
	case len(word) > 1 && word[0] == '0':
		base, digits = 8, word[1:]
	}
	var v uint64
	for _, c := range digits {
		d := uint64(strings.IndexRune("0123456789abcdef", c))
		if d >= base || v > (1<<64-1-d)/base { // -1 for no digit is large
			return 0, false
		}
		v = v*base + d
	}
	return int64(v), digits != ""
}

// fold makes a number of a tree that has the value of one already. What a
// symbol is equal to now is so what it means here, whatever it is set to later.
func (e *asmExpr) fold() *asmExpr {
	if v, state := e.eval(); state == asmEvalDone && v.isNumber() {
		return &asmExpr{n: v.n}
	}
	return e
}

type asmEvalState int

const (
	asmEvalDone  asmEvalState = iota
	asmEvalLater              // the places of symbols are not known yet
	asmEvalError              // the operands do not go together
)

// eval returns the value of the tree as far as it is known.
func (e *asmExpr) eval() (asmValue, asmEvalState) {
	switch {
	case e.op == "":
		return asmValue{n: e.n}, asmEvalDone
	case e.op == "s":
		v, state := e.sym.value()
		if e.apart {
			v.apart = true
		}
		return v, state
	}
	x, state := e.x.eval()
	if state != asmEvalDone {
		return x, state
	}
	if e.y == nil {
		if e.op == "unary-" && x.sub == nil && x.add != nil && !x.apart {
			return asmValue{sub: x.add, n: -x.n}, asmEvalDone
		}
		if x.apart {
			return x, asmEvalError
		}
		if !x.isNumber() {
			return x, x.mixed()
		}
		switch e.op {
		case "unary-":
			x.n = -x.n
		case "unary~":
			x.n = ^x.n
		case "unary!":
			x.n = asmTruth(x.n == 0) & 1
		}
		return x, asmEvalDone
	}
	y, state := e.y.eval()
	if state != asmEvalDone {
		return y, state
	}
	switch e.op {
	case "+", "-":
		if e.op == "-" {
			if y.apart {
				return y, asmEvalError
			}
			y = asmValue{add: y.sub, sub: y.add, n: -y.n}
		}
		return x.plus(y)
	case "==", "!=", "<>", "<", ">", "<=", ">=":
		if !x.isNumber() || !y.isNumber() {
			d, state := x.plus(asmValue{add: y.sub, sub: y.add, n: -y.n})
			if state != asmEvalDone || !d.isNumber() {
				return d, max(state, d.mixed())
			}
			x, y = d, asmValue{}
		}
	default:
		if !x.isNumber() || !y.isNumber() {
			return x, max(x.mixed(), y.mixed())
		}
	}
	a, b := x.n, y.n
	switch e.op {
	case "*":
		a *= b
	case "/", "%":
		if b == 0 {
			return x, asmEvalError
		}
		if e.op == "/" {
			a /= b
		} else {
			a %= b
		}
	case "<<":
		if b < 0 || b > 63 {
			return x, asmEvalError
		}
		a <<= b
	case ">>":
		if b < 0 || b > 63 {
			return x, asmEvalError
		}
		a = int64(uint64(a) >> b)
	case "|":
		a |= b
	case "&":
		a &= b
	case "^":
		a ^= b
	case "!":
		a |= ^b
	case "==":
		a = asmTruth(a == b)
	case "!=", "<>":
		a = asmTruth(a != b)
	case "<":
		a = asmTruth(a < b)
	case ">":
		a = asmTruth(a > b)
	case "<=":
		a = asmTruth(a <= b)
	case ">=":
		a = asmTruth(a >= b)
	case "&&":
		a = asmTruth(a != 0 && b != 0) & 1
	case "||":
		a = asmTruth(a != 0 || b != 0) & 1
	}
	return asmValue{n: a}, asmEvalDone
}

func asmTruth(b bool) int64 {
	if b {
		return -1
	}
	return 0
}

// mixed says whether an operand that is no number may become one.
func (v asmValue) mixed() asmEvalState {
	for _, s := range []*asmSym{v.add, v.sub} {
		if s != nil && !s.settled() {
			return asmEvalLater
		}
	}
	return asmEvalError
}

// plus adds two values, where symbols that are a known distance apart cancel.
func (v asmValue) plus(w asmValue) (asmValue, asmEvalState) {
	r := asmValue{n: v.n + w.n, apart: v.apart || w.apart}
	adds, subs := []*asmSym{v.add, w.add}, []*asmSym{v.sub, w.sub}
	aparts := [2]bool{v.apart, w.apart}
	later := false
	for i, a := range adds {
		if aparts[i] {
			continue
		}
		for j, b := range subs {
			if adds[i] == nil || b == nil || subs[j] == nil {
				continue
			}
			d, known, same := a.distance(b)
			if known {
				r.n += d
				adds[i], subs[j] = nil, nil
			} else if same {
				later = true
			}
		}
	}
	for _, a := range adds {
		switch {
		case a == nil:
		case r.add == nil:
			r.add = a
		default:
			return r, max(v.mixed(), w.mixed())
		}
	}
	for _, b := range subs {
		switch {
		case b == nil:
		case r.sub == nil:
			r.sub = b
		default:
			return r, max(v.mixed(), w.mixed())
		}
	}
	if later {
		return r, asmEvalLater
	}
	return r, asmEvalDone
}

// problem is the message for a tree that has no value.
func (e *asmExpr) problem() string {
	if e.y != nil {
		for _, sub := range []*asmExpr{e.x, e.y} {
			if _, state := sub.eval(); state == asmEvalError {
				return sub.problem()
			}
		}
		if (e.op == "/" || e.op == "%") && e.y.fold().op == "" && e.y.fold().n == 0 {
			return "division by zero"
		}
		return "the operands of '" + e.op + "' do not go together: " + e.x.String() + ", " + e.y.String()
	}
	return "the operand of '" + strings.TrimPrefix(e.op, "unary") + "' is not a constant"
}

func (e *asmExpr) String() string {
	switch {
	case e.op == "":
		return strconv.FormatInt(e.n, 10)
	case e.op == "s":
		return e.sym.String()
	case e.y == nil:
		return strings.TrimPrefix(e.op, "unary") + e.x.String()
	}
	return "(" + e.x.String() + " " + e.op + " " + e.y.String() + ")"
}
