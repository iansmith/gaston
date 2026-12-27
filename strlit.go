package main

import (
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"
)

// literalPrefixes maps the encoding prefix of a string literal to the type of
// its elements. L is wchar_t: prefixElem.
var literalPrefixes = map[string]TypeKind{
	"U":  TypeUnsignedInt,
	"u":  TypeUnsignedShort,
	"u8": TypeChar,
}

// literalElem returns the type of the elements of a string literal with the
// prefix, "" for none. In C2X, UTF-8 characters have a type of their own.
func literalElem(prefix string) TypeKind {
	switch {
	case prefix == "":
		return TypeChar
	case prefix == "u8" && cStd.version >= c2x:
		return TypeUnsignedChar
	}
	elem, _ := prefixElem(prefix)
	return elem
}

// prefixElem returns the type of an element behind an encoding prefix, and
// whether it is one.
func prefixElem(prefix string) (elem TypeKind, known bool) {
	if prefix == "L" {
		if tgt.facts.wcharSigned {
			return TypeInt, true
		}
		return TypeUnsignedInt, true
	}
	elem, known = literalPrefixes[prefix]
	return elem, known
}

// charValue returns the value of a plain char with the bits c.
func charValue(c int) int {
	if tgt.facts.charSigned {
		return int(int8(c))
	}
	return c & 0xff
}

// scanString scans a string literal and the ones adjacent to it, starting at
// the opening quote; prefix is what is before that. The token's
// value is the object's bytes without the last one, which is always 0, and its
// ival the element type.
func (l *lexer) scanString(lval *yySymType, prefix string) int {
	var chars []strChar
	for {
		var ok bool
		if chars, ok = l.scanStringBody(chars); !ok {
			return 0
		}
		next, found := l.nextString()
		if !found {
			break
		}
		if prefix != "" && next != "" && next != prefix {
			l.Error("unsupported non-standard concatenation of string literals")
		} else if next != "" {
			prefix = next
		}
	}
	elem := literalElem(prefix)
	l.sayEscapes(elem, true)
	if size, _ := scalarSize(elem); size == 1 {
		lval.sval = string(narrowChars(chars))
		lval.ival = int(elem)
		return STRING_LIT
	}
	l.checkUTF16(chars, elem)
	lval.sval = string(wideChars(chars, elem))
	lval.ival = int(elem)
	return STRING_LIT
}

// nextString moves to the opening quote of the next token if that is a string
// literal, and returns the literal's prefix; otherwise it consumes nothing.
// White space and line markers may separate the two.
func (l *lexer) nextString() (prefix string, found bool) {
	start := l.here()
	l.skipSpace()
	j := l.pos
	for j < len(l.src) && isLetter(l.src[j]) || j > l.pos && j < len(l.src) && isDigit(l.src[j]) {
		j++
	}
	prefix = l.src[l.pos:j]
	if _, known := prefixElem(prefix); j < len(l.src) && l.src[j] == '"' && (known || prefix == "") {
		l.pos = j
		return prefix, true
	}
	l.goTo(start)
	return "", false
}

// strChar is a character of a string literal or a character constant: a byte
// of the source, the value of an escape sequence, which is one element
// whatever the type, or the character that a universal character name names,
// which is as many elements as its encoding takes.
type strChar struct {
	val     int
	escaped bool
	ucn     bool
}

var simpleEscapes = map[byte]int{
	'n': '\n', 't': '\t', 'r': '\r', 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v',
	'\\': '\\', '\'': '\'', '"': '"', '?': '?',
	// GCC extensions: the escape character, and characters that stand for
	// themselves.
	'e': 0x1b, 'E': 0x1b, '(': '(', '{': '{', '[': '[', '%': '%',
}

// scanEscape reads an escape sequence after its backslash.
func (l *lexer) scanEscape() (strChar, bool) {
	if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
		l.Error("unterminated escape in literal")
		return strChar{}, false
	}
	ch := l.src[l.pos]
	l.pos++
	if val, ok := simpleEscapes[ch]; ok {
		if _, gnu := gnuEscapes[ch]; gnu {
			l.later(func(TypeKind) { l.gnuEscapeChar(ch) })
		}
		return strChar{val: val, escaped: true}, true
	}
	switch {
	case ch == 'x' || ch >= '0' && ch <= '7':
		l.pos--
		return l.scanNumericEscape(), true
	case ch == 'u' || ch == 'U':
		return l.scanUCN()
	}
	l.unknownEscape(ch)
	return strChar{val: int(ch), escaped: true}, true
}

// scanUCN reads a universal character name whose backslash and letter have
// been consumed. The constraints and the messages are gcc's.
func (l *lexer) scanUCN() (strChar, bool) {
	l.ucnInLiteral()
	start := l.pos - 2
	v, n := ucnAt(l.src, start)
	if n == 0 {
		for l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
			l.pos++
		}
		l.Error("incomplete universal character name " + l.src[start:l.pos])
		return strChar{}, false
	}
	l.pos = start + n
	switch name := l.src[start:l.pos]; {
	case !ucnValid(v):
		l.Error(name + " is not a valid universal character")
		return strChar{}, false
	case v > utf8.MaxRune:
		l.later(func(TypeKind) { l.pedanticWhereUsed(name + " is outside the UCS codespace") })
	}
	return strChar{val: int(v), ucn: true}, true
}

// checkUTF16 refuses what a string of 16-bit elements cannot hold.
func (l *lexer) checkUTF16(chars []strChar, elem TypeKind) {
	for _, c := range chars {
		if c.ucn && c.val > utf8.MaxRune && elem == TypeUnsignedShort {
			l.Error("converting UCN to execution character set")
		}
	}
}

// scanStringBody appends the characters between two quotes to chars.
func (l *lexer) scanStringBody(chars []strChar) ([]strChar, bool) {
	l.pos++ // opening quote
	for l.pos < len(l.src) && l.src[l.pos] != '"' {
		ch := l.src[l.pos]
		l.pos++
		if ch == '\n' {
			l.Error("newline in string literal")
			return nil, false
		}
		if ch != '\\' {
			chars = append(chars, strChar{val: int(ch)})
			continue
		}
		c, ok := l.scanEscape()
		if !ok {
			return nil, false
		}
		chars = append(chars, c)
	}
	if l.pos >= len(l.src) {
		l.Error("unterminated string literal")
		return nil, false
	}
	l.pos++ // closing quote
	return chars, true
}

// narrowChars encodes chars as bytes: a universal character name in UTF-8.
func narrowChars(chars []strChar) []byte {
	out := make([]byte, 0, len(chars))
	for _, c := range chars {
		if c.ucn {
			out = appendUTF8(out, uint32(c.val))
		} else {
			out = append(out, byte(c.val))
		}
	}
	return out
}

// wideChars encodes chars, whose source bytes are UTF-8, and a terminator less
// its last byte.
func wideChars(chars []strChar, elem TypeKind) []byte {
	var out []byte
	put := func(v int) {
		if elem == TypeUnsignedShort {
			out = binary.LittleEndian.AppendUint16(out, uint16(v))
		} else {
			out = binary.LittleEndian.AppendUint32(out, uint32(v))
		}
	}
	// character is one from the source or from a universal character name: in
	// 16-bit elements, two of them if it has more than 16 bits.
	character := func(r rune) {
		if hi, lo := utf16.EncodeRune(r); elem == TypeUnsignedShort && r > 0xffff {
			put(int(hi))
			put(int(lo))
		} else {
			put(int(r))
		}
	}
	for i := 0; i < len(chars); {
		if chars[i].escaped {
			put(chars[i].val)
			i++
			continue
		}
		if chars[i].ucn {
			character(rune(chars[i].val))
			i++
			continue
		}
		n := i
		for n < len(chars) && n < i+utf8.UTFMax && !chars[n].escaped && !chars[n].ucn {
			n++
		}
		r, size := utf8.DecodeRune(narrowChars(chars[i:n]))
		character(r)
		i += size
	}
	put(0)
	return out[:len(out)-1]
}

// strLitNode builds the node of a string literal from its token.
func strLitNode(content string, elem TypeKind) *Node {
	n := &Node{Kind: KindStrLit, Name: content}
	setType(n, decay(strLitType(content, elem)))
	if elem == TypeChar {
		n.Type, n.Pointee = TypeCharPtr, nil
	}
	return n
}

// strLitType returns the array type of a string literal.
func strLitType(content string, elem TypeKind) *CType {
	size, _ := scalarSize(elem)
	return arrayCType(leafCType(elem), (len(content)+1)/size)
}

// isByteStr reports whether n is a string literal that is no wide one.
func isByteStr(n *Node) bool {
	if !isStrLit(n) {
		return false
	}
	size, _ := scalarSize(strElem(n))
	return size == 1
}

// strElem returns the element type of the string literal n.
func strElem(n *Node) TypeKind {
	if n.Pointee != nil {
		return n.Pointee.Kind
	}
	return TypeChar
}
