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
	lval.sval = string(wideChars(chars, elem))
	lval.ival = int(elem)
	return STRING_LIT
}

// nextString moves to the opening quote of the next token if that is a string
// literal, and returns the literal's prefix; otherwise it consumes nothing.
// White space and line markers may separate the two.
func (l *lexer) nextString() (prefix string, found bool) {
	pos, line, file := l.pos, l.line, l.file
space:
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			l.pos++
		case c == '\n':
			l.line++
			l.pos++
		case c == '#' && l.lineMarker():
		default:
			break space
		}
	}
	j := l.pos
	for j < len(l.src) && isLetter(l.src[j]) || j > l.pos && j < len(l.src) && isDigit(l.src[j]) {
		j++
	}
	prefix = l.src[l.pos:j]
	if _, known := literalPrefixes[prefix]; j < len(l.src) && l.src[j] == '"' && (known || prefix == "") {
		l.pos = j
		return prefix, true
	}
	l.pos, l.line, l.file = pos, line, file
	return "", false
}

// strChar is a character of a string literal: a byte of the source, or the
// value of an escape sequence.
type strChar struct {
	val     int
	escaped bool
}

var simpleEscapes = map[byte]int{
	'n': '\n', 't': '\t', 'r': '\r', 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v',
	'\\': '\\', '\'': '\'', '"': '"', '?': '?',
	// GCC extensions: the escape character, and characters that stand for
	// themselves.
	'e': 0x1b, 'E': 0x1b, '(': '(', '{': '{', '[': '[', '%': '%',
}

// scanEscape reads an escape sequence after its backslash and returns its value.
func (l *lexer) scanEscape() (int, bool) {
	if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
		l.Error("unterminated escape in literal")
		return 0, false
	}
	ch := l.src[l.pos]
	l.pos++
	if val, ok := simpleEscapes[ch]; ok {
		return val, true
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
		l.Error("universal character names are not supported")
	default:
		// As in GCC, the character stands for itself.
		l.warn(fmt.Sprintf("unknown escape sequence '\\%c'", ch))
		val = int(ch)
	}
	return val, true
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
		val, ok := l.scanEscape()
		if !ok {
			return nil, false
		}
		chars = append(chars, strChar{val: val, escaped: true})
	}
	if l.pos >= len(l.src) {
		l.Error("unterminated string literal")
		return nil, false
	}
	l.pos++ // closing quote
	return chars, true
}

func narrowChars(chars []strChar) []byte {
	out := make([]byte, len(chars))
	for i, c := range chars {
		out[i] = byte(c.val)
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
	for i := 0; i < len(chars); {
		if chars[i].escaped {
			put(chars[i].val)
			i++
			continue
		}
		n := i
		for n < len(chars) && n < i+utf8.UTFMax && !chars[n].escaped {
			n++
		}
		r, size := utf8.DecodeRune(narrowChars(chars[i:n]))
		if hi, lo := utf16.EncodeRune(r); elem == TypeUnsignedShort && r > 0xffff {
			put(int(hi))
			put(int(lo))
		} else {
			put(int(r))
		}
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

// strElem returns the element type of the string literal n.
func strElem(n *Node) TypeKind {
	if n.Pointee != nil {
		return n.Pointee.Kind
	}
	return TypeChar
}
