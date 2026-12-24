package main

// keywords.go — the words that are keywords in only some standards, as in GCC
// 13. Every other entry of the keyword table is one in all of them.

// reserves reports whether word, which may be a keyword, is one in s. Where it
// is not, it is an identifier like any other.
func (s cStandard) reserves(word string) bool {
	c99, c23 := s.version >= "199901L", s.version >= "202000L"
	switch word {
	case "static_assert", "alignas", "alignof", "thread_local",
		"bool", "true", "false", "nullptr", "constexpr", "typeof_unqual":
		return c23
	case "typeof":
		return c23 || !s.strict
	case "asm":
		return !s.strict
	case "inline":
		return c99 || !s.strict
	case "restrict":
		return c99
	}
	return true
}

// missingKeywords are the keywords of C23 that gaston does not implement. A
// program gets bool, true and false from <stdbool.h>.
var missingKeywords = map[string]bool{
	"bool": true, "true": true, "false": true, "nullptr": true, "constexpr": true, "typeof_unqual": true,
}
