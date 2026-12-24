package main

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

// literalPrefixes maps the encoding prefix of a string literal to the type of
// its elements. wchar_t is unsigned int in AAPCS64.
var literalPrefixes = map[string]TypeKind{
	"L":  TypeUnsignedInt,
	"U":  TypeUnsignedInt,
	"u":  TypeUnsignedShort,
	"u8": TypeChar,
}

// scanString scans a string literal and the ones adjacent to it, starting at
// the opening quote; elem is the element type its prefix gives. The token's
// value is the object's bytes without the last one, which is always 0, and its
// ival the element type.
func (l *lexer) scanString(lval *yySymType, elem TypeKind) int {
	var chars []strChar
	for {
		var ok bool
		if chars, ok = l.scanStringBody(chars); !ok {
			return 0
		}
		prefix, found := l.nextString()
		if !found {
			break
		}
		if e := literalPrefixes[prefix]; prefix != "" && e != TypeChar {
			if elem != TypeChar && elem != e {
				l.Error("concatenation of string literals of different types")
			}
			elem = e
		}
	}
	if elem == TypeChar {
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
	if _, known := literalPrefixes[prefix]; j < len(l.src) && l.src[j] == '"' && (known || prefix == "") {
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
		return strChar{val: val, escaped: true}, true
	}
	val := 0
	switch {
	case ch == 'x':
		for ; l.pos < len(l.src) && isHexDigit(l.src[l.pos]); l.pos++ {
			val = val*16 + hexVal(l.src[l.pos])
		}
	case ch >= '0' && ch <= '7':
		l.pos--
		for n := 0; n < 3 && l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '7'; n++ {
			val = val*8 + int(l.src[l.pos]-'0')
			l.pos++
		}
	case ch == 'u' || ch == 'U':
		return l.scanUCN()
	default:
		// As in GCC, the character stands for itself.
		l.pedantic(fmt.Sprintf("unknown escape sequence '\\%c'", ch))
		val = int(ch)
	}
	return strChar{val: val, escaped: true}, true
}

// scanUCN reads a universal character name whose backslash and letter have
// been consumed. The constraints and the messages are gcc's.
func (l *lexer) scanUCN() (strChar, bool) {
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
		l.pedantic(name + " is outside the UCS codespace")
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

// scanCharConst scans a character constant, starting at the opening quote;
// elem is the element type its prefix gives. As in gcc: a constant without a
// prefix is an int, of one byte or, with a warning, of up to four, the first
// in the highest place; one with a prefix has the type of the prefix and the
// value of its last element.
func (l *lexer) scanCharConst(lval *yySymType, elem TypeKind) int {
	l.pos++ // opening quote
	var chars []strChar
	for l.pos < len(l.src) && l.src[l.pos] != '\'' {
		ch := l.src[l.pos]
		l.pos++
		if ch == '\n' {
			break
		}
		if ch != '\\' {
			chars = append(chars, strChar{val: int(ch)})
			continue
		}
		c, ok := l.scanEscape()
		if !ok {
			return 0
		}
		chars = append(chars, c)
	}
	if l.pos >= len(l.src) || l.src[l.pos] != '\'' {
		l.Error("unterminated character literal")
		return 0
	}
	l.pos++ // closing quote
	if len(chars) == 0 {
		l.Error("empty character constant")
		return 0
	}
	if elem == TypeChar {
		bytes := narrowChars(chars)
		switch {
		case len(bytes) > 4:
			l.warn("character constant too long for its type")
		case len(bytes) > 1:
			l.warn("multi-character character constant")
		}
		var v uint32
		for _, b := range bytes {
			v = v<<8 | uint32(b)
		}
		lval.ival = int(int32(v))
		return CHAR_LIT
	}
	l.checkUTF16(chars, elem)
	encoded := wideChars(chars, elem)
	encoded = append(encoded, 0) // the terminator's last byte
	size := 4
	if elem == TypeUnsignedShort {
		size = 2
	}
	if len(encoded) > 2*size {
		l.warn("character constant too long for its type")
	}
	last := encoded[len(encoded)-2*size : len(encoded)-size]
	if size == 2 {
		lval.ival = int(binary.LittleEndian.Uint16(last))
	} else {
		lval.ival = int(binary.LittleEndian.Uint32(last))
	}
	lval.kind, lval.flag = elem, false
	return NUM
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

// strElem returns the element type of the string literal n.
func strElem(n *Node) TypeKind {
	if n.Pointee != nil {
		return n.Pointee.Kind
	}
	return TypeChar
}
