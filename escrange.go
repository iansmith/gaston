package main

import "fmt"

// escrange.go: numeric escape sequences, and when GCC speaks of escapes.
//
//	hex escape sequence out of range      "\x100", L'\x123456789'
//	octal escape sequence out of range    '\400'
//	\x used with no following hex digits  '\x'
//
// The first two are pedwarns that are given by default, without a -W name; the
// value loses the bits that an element of the literal does not have. The third
// is an error. GCC interprets a string literal when it has read the token after
// it, for only then does it know the type that all the adjacent literals have
// together: "\x100" L"a" is in range. What it has to say of any escape sequence
// is about the place of that token. So these messages wait in oldState.escapeSays until
// the literal is complete.

const noHexDigits = "\\x used with no following hex digits"

// escapeRange returns the value of a numeric escape sequence in an element of
// type elem, and what GCC says if it does not fit: base is "hex" or "octal",
// over tells that v is what is left of more than 32 bits.
func escapeRange(v uint32, over bool, base string, bits int) (value uint32, msg string) {
	value = v & (1<<bits - 1)
	if over || value != v {
		msg = base + " escape sequence out of range"
	}
	return value, msg
}

// elemBits is the size of a character of a literal whose elements are elem.
func elemBits(elem TypeKind) int {
	switch elem {
	case TypeUnsignedShort:
		return 16
	case TypeUnsignedInt, TypeInt: // char32_t, and wchar_t with either sign
		return 32
	}
	return 8
}

// numericEscape reads the digits of an escape sequence that begins at s[i:]
// with "x" or with an octal digit.
func numericEscape(s string, i int) (v uint32, over bool, base string, end int) {
	if s[i] != 'x' {
		for end = i; end < i+3 && end < len(s) && s[end] >= '0' && s[end] <= '7'; end++ {
			v = v*8 + uint32(s[end]-'0')
		}
		return v, false, "octal", end
	}
	for end = i + 1; end < len(s) && isHexDigit(s[end]); end++ {
		over = over || v>>28 != 0
		v = v<<4 | uint32(hexVal(s[end]))
	}
	return v, over, "hex", end
}

// scanNumericEscape reads such an escape sequence of the literal that is being
// scanned.
func (l *lexer) scanNumericEscape() strChar {
	v, over, base, end := numericEscape(l.src, l.pos)
	switch {
	case base == "hex" && end == l.pos+1:
		l.later(func(TypeKind) { l.Error(noHexDigits) })
	case over || v > 0xff:
		l.later(func(elem TypeKind) {
			if _, msg := escapeRange(v, over, base, elemBits(elem)); msg != "" {
				l.pedanticWhereUsed(msg)
			}
		})
	}
	l.pos = end
	return strChar{val: int(v), escaped: true}
}

// later has say called when the literal that is being scanned is complete, with
// the type of its elements.
func (l *lexer) later(say func(elem TypeKind)) { l.old.escapeSays = append(l.old.escapeSays, say) }

// sayEscapes gives the messages that wait. A string is reported at the token
// after it, a character constant where it is.
func (l *lexer) sayEscapes(elem TypeKind, isString bool) {
	if len(l.old.escapeSays) == 0 {
		return
	}
	says := l.old.escapeSays
	l.old.escapeSays = nil
	defer l.goTo(l.here())
	if isString {
		l.skipSpace()
	}
	for _, say := range says {
		say(elem)
	}
}

// numeric reads a numeric escape sequence of a constant of #if, s[0] being "x"
// or an octal digit, and returns what follows it.
func (e *ifEval) numeric(prefix, s string) (v uint32, rest string) {
	bits := map[string]int{"": 8, "u8": 8, "u": 16, "U": 32, "L": 32}[prefix]
	v, over, base, end := numericEscape(s, 0)
	if base == "hex" && end == 1 {
		e.fail("%s", noHexDigits)
		return 0, s[end:]
	}
	v, msg := escapeRange(v, over, base, bits)
	if msg != "" {
		e.gnu = append(e.gnu, msg)
	}
	return v, s[end:]
}

// unknownEscape reports an escape sequence that is none: as in GCC, the
// character stands for itself.
func (l *lexer) unknownEscape(c byte) {
	spelled := string(rune(c))
	if c <= ' ' || c >= 0x7f {
		spelled = fmt.Sprintf("%03o", c)
	}
	l.later(func(TypeKind) { l.pedanticWhereUsed(fmt.Sprintf("unknown escape sequence: '\\%s'", spelled)) })
}
