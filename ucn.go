// ucn.go — universal character names (C11 6.4.3) and the characters outside
// the basic set that an identifier may have (C11 6.4.2.1, annex D).
//
// "\u00e9" and "\U000000e9" name the character U+00E9 in a string literal, a
// character constant and an identifier. In an identifier the name and the
// character itself, written in UTF-8, are the same spelling, as in gcc: the
// preprocessor and the lexer both keep the UTF-8 form, which is also the
// symbol's name in the object file.
package main

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ucnAt reads the universal character name at s[i:]. n is its length, 6 or 10,
// or 0 if there is none or it has too few digits.
func ucnAt(s string, i int) (v uint32, n int) {
	if i+1 >= len(s) || s[i] != '\\' || s[i+1] != 'u' && s[i+1] != 'U' {
		return 0, 0
	}
	digits := 4
	if s[i+1] == 'U' {
		digits = 8
	}
	if i+2+digits > len(s) {
		return 0, 0
	}
	for _, c := range []byte(s[i+2 : i+2+digits]) {
		if !isHexDigit(c) {
			return 0, 0
		}
		v = v<<4 | uint32(hexVal(c))
	}
	return v, 2 + digits
}

// ucnValid reports whether a universal character name may name v: not a
// character of the basic set other than $, @ and `, not a surrogate (C11
// 6.4.3p2), and, as in gcc, nothing from 0x80000000.
func ucnValid(v uint32) bool {
	switch {
	case v == '$' || v == '@' || v == '`':
		return true
	case v < 0xa0 || v >= 0xd800 && v <= 0xdfff || v >= 0x80000000:
		return false
	}
	return true
}

// ucnChecked reads the universal character name that s begins with, for the
// preprocessor, which evaluates the constants of #if by itself. msg is gcc's
// error if it is not one that may be written.
func ucnChecked(s string) (v uint32, name, msg string) {
	v, n := ucnAt(s, 0)
	if n == 0 {
		for n = 2; n < len(s) && isHexDigit(s[n]); n++ {
		}
		return 0, s[:n], "incomplete universal character name " + s[:n]
	}
	if !ucnValid(v) {
		return 0, s[:n], s[:n] + " is not a valid universal character"
	}
	return v, s[:n], ""
}

// charElements returns what the character v is in a character constant with
// the given prefix: without one the bytes of its UTF-8 form, with u two
// elements of 16 bits if it does not fit in one, and else itself.
func charElements(prefix string, v uint32) []uint32 {
	switch {
	case prefix == "" || prefix == "u8":
		var out []uint32
		for _, b := range appendUTF8(nil, v) {
			out = append(out, uint32(b))
		}
		return out
	case prefix == "u" && v > 0xffff && v <= utf8.MaxRune:
		hi, lo := utf16.EncodeRune(rune(v))
		return []uint32{uint32(hi), uint32(lo)}
	}
	return []uint32{v}
}

// appendUTF8 appends the UTF-8 form of v, which for a value above U+10FFFF is
// the form of the same scheme with up to six bytes, as gcc writes it.
func appendUTF8(out []byte, v uint32) []byte {
	switch {
	case v < 0x80:
		return append(out, byte(v))
	case v < 0x800:
		return append(out, 0xc0|byte(v>>6), 0x80|byte(v)&0x3f)
	case v < 0x10000:
		return append(out, 0xe0|byte(v>>12), 0x80|byte(v>>6)&0x3f, 0x80|byte(v)&0x3f)
	case v < 0x200000:
		return append(out, 0xf0|byte(v>>18), 0x80|byte(v>>12)&0x3f, 0x80|byte(v>>6)&0x3f, 0x80|byte(v)&0x3f)
	case v < 0x4000000:
		return append(out, 0xf8|byte(v>>24), 0x80|byte(v>>18)&0x3f, 0x80|byte(v>>12)&0x3f, 0x80|byte(v>>6)&0x3f, 0x80|byte(v)&0x3f)
	}
	return append(out, 0xfc|byte(v>>30), 0x80|byte(v>>24)&0x3f, 0x80|byte(v>>18)&0x3f, 0x80|byte(v>>12)&0x3f,
		0x80|byte(v>>6)&0x3f, 0x80|byte(v)&0x3f)
}

// identRanges are the characters outside the basic set that an identifier may
// have (C11 D.1); those of identNotFirst may not be its first (D.2). gcc 13
// takes U+FD3E and U+FD3F as well, which D.1 leaves out between two ranges,
// and so does this table: every character of the first 65536 was compared.
var identRanges = [][2]rune{
	{0x00a8, 0x00a8}, {0x00aa, 0x00aa}, {0x00ad, 0x00ad}, {0x00af, 0x00af}, {0x00b2, 0x00b5}, {0x00b7, 0x00ba},
	{0x00bc, 0x00be}, {0x00c0, 0x00d6}, {0x00d8, 0x00f6}, {0x00f8, 0x00ff},
	{0x0100, 0x167f}, {0x1681, 0x180d}, {0x180f, 0x1fff},
	{0x200b, 0x200d}, {0x202a, 0x202e}, {0x203f, 0x2040}, {0x2054, 0x2054}, {0x2060, 0x206f},
	{0x2070, 0x218f}, {0x2460, 0x24ff}, {0x2776, 0x2793}, {0x2c00, 0x2dff}, {0x2e80, 0x2fff},
	{0x3004, 0x3007}, {0x3021, 0x302f}, {0x3031, 0x303f},
	{0x3040, 0xd7ff},
	{0xf900, 0xfdcf}, {0xfdf0, 0xfe44}, {0xfe47, 0xfffd},
	{0x10000, 0x1fffd}, {0x20000, 0x2fffd}, {0x30000, 0x3fffd}, {0x40000, 0x4fffd}, {0x50000, 0x5fffd},
	{0x60000, 0x6fffd}, {0x70000, 0x7fffd}, {0x80000, 0x8fffd}, {0x90000, 0x9fffd}, {0xa0000, 0xafffd},
	{0xb0000, 0xbfffd}, {0xc0000, 0xcfffd}, {0xd0000, 0xdfffd}, {0xe0000, 0xefffd},
}

var identNotFirst = [][2]rune{{0x0300, 0x036f}, {0x1dc0, 0x1dff}, {0x20d0, 0x20ff}, {0xfe20, 0xfe2f}}

func inRanges(ranges [][2]rune, r rune) bool {
	for _, x := range ranges {
		if r >= x[0] && r <= x[1] {
			return true
		}
	}
	return false
}

// identCharLen is the length of what continues an identifier at s[i:], or 0: a
// letter, a digit, an underscore or a dollar sign, a byte of a character in
// UTF-8, or a universal character name, as far as the options allow them
// (identopts.go). Whether the character may be in an
// identifier is for the lexer to say (checkIdentifier).
func identCharLen(s string, i int) int {
	switch c := s[i]; {
	case isLetter(c) || isDigit(c) || c == '$' && !noDollars || c >= 0x80 && extendedIdentifiers():
		return 1
	case c == '\\' && extendedIdentifiers():
		_, n := ucnAt(s, i)
		return n
	}
	return 0
}

// identLen is the length of the identifier or number at s[i:], or 0.
func identLen(s string, i int) int {
	start := i
	for i < len(s) {
		n := identCharLen(s, i)
		if n == 0 {
			break
		}
		i += n
	}
	return i - start
}

// identifierIn returns the identifier that s is, in its one spelling. ok is
// false if s is something else.
func identifierIn(s string) (name string, ok bool) {
	if s == "" || isDigit(s[0]) || identLen(s, 0) != len(s) {
		return "", false
	}
	return identSpelling(s), true
}

// identSpelling gives an identifier its one spelling: a universal character
// name that an identifier may have becomes the character, in UTF-8. Any other
// one stays, for the lexer to refuse.
func identSpelling(word string) string {
	if strings.IndexByte(word, '\\') < 0 {
		return word
	}
	var out []byte
	for i := 0; i < len(word); {
		v, n := ucnAt(word, i)
		if n == 0 || (v != '$' || noDollars) && !inRanges(identRanges, rune(v)) {
			out = append(out, word[i])
			i++
			continue
		}
		out = utf8.AppendRune(out, rune(v))
		i += n
	}
	return string(out)
}

// ucnSpelling writes a character as a universal character name.
func ucnSpelling(r rune) string {
	if r > 0xffff {
		return fmt.Sprintf(`\U%08x`, r)
	}
	return fmt.Sprintf(`\u%04x`, r)
}

// scanIdentifier consumes the identifier at the current position and returns
// its spelling. What it may not have is an error, in gcc's words.
func (l *lexer) scanIdentifier() string {
	start := l.pos
	l.pos += identLen(l.src, l.pos)
	word := l.src[start:l.pos]
	plain := true
	for i := 0; i < len(word) && plain; i++ {
		plain = word[i] < 0x80 && word[i] != '\\'
	}
	if plain {
		return word
	}
	word = identSpelling(word)
	for i := 0; i < len(word); {
		if v, n := ucnAt(word, i); n > 0 {
			// identSpelling left it: it names nothing an identifier may have.
			if ucnValid(v) {
				l.Error(fmt.Sprintf("universal character %s is not valid in an identifier", word[i:i+n]))
			} else {
				l.Error(fmt.Sprintf("%s is not a valid universal character", word[i:i+n]))
			}
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(word[i:])
		switch {
		case r < utf8.RuneSelf:
		case r == utf8.RuneError && size == 1 || !inRanges(identRanges, r):
			l.Error(fmt.Sprintf(`stray '\%o' in program`, word[i]))
		case i == 0 && inRanges(identNotFirst, r):
			l.Error(fmt.Sprintf("universal character %s is not valid at the start of an identifier", ucnSpelling(r)))
		}
		i += size
	}
	return word
}
