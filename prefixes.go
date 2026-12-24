package main

import "strings"

// prefixes.go: the spellings that depend on -std, as in gcc 13.
//
//	u'a' U'a' u"s" U"s" u8"s"   from C11, and in GNU C99
//	u8'a'                       from C2X
//	<: :> <% %> %: %:%:         not with -std=c89; they came with the amendment of 1994
//
// Where a prefix is none, the letters are an identifier and the literal that
// follows is another token, so that a macro of that name is expanded, and
// "<:" is a "<" and a ":". L is a prefix in every mode.

// encodingPrefix reports whether word is an encoding prefix before a literal
// whose opening quote is quote.
func encodingPrefix(word string, quote byte) bool {
	switch word {
	case "L":
		return true
	case "u", "U":
		return cStd.version >= "201112L" || !cStd.strict && cStd.version >= "199901L"
	case "u8":
		if quote == '\'' {
			return cStd.version >= "202000L"
		}
		return encodingPrefix("u", quote)
	}
	return false
}

// prefixLen returns the length of the encoding prefix of the literal at
// s[i:], and 0 if a literal without prefix or something else is there.
func prefixLen(s string, i int) int {
	for _, prefix := range []string{"u8", "L", "u", "U"} {
		if q := i + len(prefix); strings.HasPrefix(s[i:], prefix) && q < len(s) && (s[q] == '"' || s[q] == '\'') {
			if encodingPrefix(prefix, s[q]) {
				return len(prefix)
			}
			return 0
		}
	}
	return 0
}

// noDigraph reports whether the punctuator op is a digraph that the standard in use
// does not have.
func noDigraph(op string) bool {
	_, alternative := digraphs[op]
	return alternative && cStd.strict && cStd.version == ""
}
