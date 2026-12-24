package main

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// use is one occurrence of a construct.
type use struct {
	name string
	file string
	line int
}

// tok is a token of preprocessed C.
type tok struct {
	text string
	kind byte // 'i' identifier, 'n' number, 's' string or character constant, 'p' punctuator
	file string
	line int
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

var lineMarker = regexp.MustCompile(`^[ \t]*#(?:line)?[ \t]*([0-9]+)[ \t]*(?:"((?:[^"\\]|\\.)*)")?`)

// tokenize splits the output of the preprocessor into tokens, and returns the
// files its line markers name.
func tokenize(src []byte) (toks []tok, files []string) {
	file, line := "", 1
	seen := map[string]bool{}
	for len(src) > 0 {
		end := bytes.IndexByte(src, '\n')
		text := src
		if end >= 0 {
			text, src = src[:end], src[end+1:]
		} else {
			src = nil
		}
		if m := lineMarker.FindSubmatch(text); m != nil {
			line, _ = strconv.Atoi(string(m[1]))
			if m[2] != nil {
				if name, err := strconv.Unquote(`"` + string(m[2]) + `"`); err == nil {
					file = name
				} else {
					file = string(m[2])
				}
				if !seen[file] {
					seen[file] = true
					files = append(files, file)
				}
			}
			continue
		}
		if t := bytes.TrimLeft(text, " \t"); len(t) > 0 && t[0] == '#' {
			line++ // a directive the preprocessor left
			continue
		}
		for i := 0; i < len(text); {
			c := text[i]
			start := i
			kind := byte('p')
			switch {
			case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
				i++
				continue
			case isIdentStart(c):
				for i < len(text) && (isIdentStart(text[i]) || isDigit(text[i])) {
					i++
				}
				kind = 'i'
			case isDigit(c) || c == '.' && i+1 < len(text) && isDigit(text[i+1]):
				for i < len(text) {
					d := text[i]
					if (d == '+' || d == '-') && strings.IndexByte("eEpP", text[i-1]) >= 0 {
						i++
					} else if isIdentStart(d) || isDigit(d) || d == '.' {
						i++
					} else {
						break
					}
				}
				kind = 'n'
			case c == '"' || c == '\'':
				for i++; i < len(text) && text[i] != c; i++ {
					if text[i] == '\\' {
						i++
					}
				}
				i++
				if i > len(text) {
					i = len(text)
				}
				kind = 's'
			default:
				i++
			}
			toks = append(toks, tok{string(text[start:i]), kind, file, line})
		}
		line++
	}
	return toks, files
}

// spellings maps the alternate spellings of a keyword to the one the table uses.
var spellings = map[string]string{
	"__const": "const", "__const__": "const",
	"__volatile": "volatile", "__volatile__": "volatile",
	"__restrict": "restrict", "__restrict__": "restrict",
	"__inline": "inline", "__inline__": "inline",
	"__thread":  "_Thread_local",
	"__alignof": "_Alignof", "__alignof__": "_Alignof",
	"__typeof": "typeof", "__typeof__": "typeof",
	"__asm": "asm", "__asm__": "asm",
	"__attribute": "__attribute__",
	"__signed":    "signed", "__signed__": "signed",
	"__complex__": "_Complex", "__real": "__real__", "__imag": "__imag__",
	"__FUNCTION__": "__func__",
}

// counted are the keywords that are a construct by themselves, wherever they
// stand.
var counted = map[string]bool{
	"const": true, "volatile": true, "restrict": true,
	"typedef": true, "_Noreturn": true, "__extension__": true,
	"_Static_assert": true, "_Generic": true, "_Alignof": true, "typeof": true,
	"__auto_type": true, "__label__": true, "_Complex": true, "_Imaginary": true,
	"__real__": true, "__imag__": true, "__int128": true, "__func__": true,
	"__PRETTY_FUNCTION__": true, "_Float16": true, "_Float32": true,
	"_Float64": true, "_Float128": true, "__float128": true, "_Float32x": true,
	"_Float64x": true, "_Decimal32": true, "_Decimal64": true, "_Decimal128": true,
	"_BitInt": true, "__builtin_va_list": true,
}

// byScope are the storage-class specifiers, which the table has once for each
// place they stand in.
var byScope = map[string]bool{
	"extern": true, "static": true, "auto": true, "register": true, "_Thread_local": true,
}

var typeWords = map[string]bool{
	"void": true, "char": true, "short": true, "int": true, "long": true,
	"float": true, "double": true, "signed": true, "unsigned": true, "_Bool": true,
	"_Complex": true, "struct": true, "union": true, "enum": true, "const": true,
	"volatile": true, "typeof": true, "_Atomic": true, "__int128": true,
}

// attrWithArgument are the attributes whose first argument is part of what the
// table says about them.
var attrWithArgument = map[string]bool{"visibility": true, "mode": true, "format": true}

// scanner finds the constructs in the tokens of one translation unit.
type scanner struct {
	toks     []tok
	uses     []use
	typedefs map[string]bool
}

func (s *scanner) text(i int) string {
	if i < 0 || i >= len(s.toks) {
		return ""
	}
	t := s.toks[i].text
	if c, ok := spellings[t]; ok {
		return c
	}
	return t
}

func (s *scanner) add(i int, name string) {
	s.uses = append(s.uses, use{name, s.toks[i].file, s.toks[i].line})
}

// closing returns the index of the parenthesis that closes the one at i, or
// the number of tokens.
func (s *scanner) closing(i int) int {
	depth := 0
	for ; i < len(s.toks); i++ {
		switch s.toks[i].text {
		case "(":
			depth++
		case ")":
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return i
}

// declStart returns the index of the first token of the declaration or
// statement that token i is in.
func (s *scanner) declStart(i int) int {
	depth := 0
	for i--; i >= 0; i-- {
		switch s.toks[i].text {
		case ")":
			depth++
		case "(":
			if depth == 0 {
				return i + 1 // a parameter
			}
			depth--
		case ";", "{", "}":
			if depth == 0 {
				return i + 1
			}
		case ",":
			if depth == 0 && s.inParams(i) {
				return i + 1
			}
		}
	}
	return 0
}

// inParams reports whether the comma at i separates parameters and not
// declarators: whether an unmatched parenthesis precedes it in its statement.
func (s *scanner) inParams(i int) bool {
	depth := 0
	for i--; i >= 0; i-- {
		switch s.toks[i].text {
		case ")":
			depth++
		case "(":
			if depth == 0 {
				return true
			}
			depth--
		case ";", "{", "}":
			if depth == 0 {
				return false
			}
		}
	}
	return false
}

// specifiers returns the declaration specifiers around token i: the keywords
// from the start of its declaration to the first parenthesis, separator or
// initializer after it.
func (s *scanner) specifiers(i int) map[string]bool {
	found := map[string]bool{}
	for j := s.declStart(i); j < len(s.toks); j++ {
		t := s.text(j)
		if j > i && strings.Contains("(;,={[", t) {
			break
		}
		if t == "__attribute__" && s.text(j+1) == "(" {
			j = s.closing(j + 1)
			continue
		}
		found[t] = true
	}
	return found
}

func scan(toks []tok) []use {
	s := &scanner{toks: toks, typedefs: map[string]bool{}}
	s.run()
	return s.uses
}

func (s *scanner) run() {
	braces := 0
	// The depth at which each open function body began, and whether a
	// definition's declarator was just seen: ")" then "{" at file scope.
	inFunction := false
	for i := 0; i < len(s.toks); i++ {
		t := s.toks[i]
		switch t.kind {
		case 's', 'n':
			continue
		case 'p':
			switch t.text {
			case "{":
				if braces == 0 && i > 0 && s.endsDeclarator(i-1) {
					inFunction = true
				}
				braces++
			case "}":
				if braces--; braces <= 0 {
					braces, inFunction = 0, false
				}
			case "[":
				s.arrayDeclarator(i)
			}
			continue
		}

		text := s.text(i)
		switch {
		case text == "__attribute__":
			i = s.attributes(i)
		case text == "asm":
			i = s.asm(i, inFunction)
		case text == "inline":
			sp := s.specifiers(i)
			switch {
			case sp["static"]:
				s.add(i, "static inline")
			case sp["extern"]:
				s.add(i, "extern inline")
			default:
				s.add(i, "inline")
			}
		case text == "_Atomic":
			if s.text(i+1) == "(" {
				s.add(i, "_Atomic(type)")
			} else {
				s.add(i, "_Atomic")
			}
		case text == "_Alignas":
			if s.isTypeName(i + 2) {
				s.add(i, "_Alignas(type)")
			} else {
				s.add(i, "_Alignas(constant)")
			}
		case byScope[text]:
			prev := s.text(i - 1)
			switch {
			case prev == "[":
				// arrayDeclarator has it
			case (prev == "(" || prev == ",") && s.inParams(i):
				s.add(i, text+" parameter")
			case inFunction:
				s.add(i, text+" in a block")
			default:
				s.add(i, text+" at file scope")
			}
		case counted[text]:
			s.add(i, text)
			if text == "typedef" {
				s.noteTypedef(i)
			}
		case strings.HasPrefix(text, "__builtin_"), strings.HasPrefix(text, "__sync_"),
			strings.HasPrefix(text, "__atomic_"):
			s.add(i, text)
		}
	}
}

// endsDeclarator reports whether the token at i can end the declarator of a
// function definition: its parameter list, or an attribute after it.
func (s *scanner) endsDeclarator(i int) bool {
	if s.toks[i].text != ")" {
		return false
	}
	// Not the specifier list of "struct s __attribute__((packed)) {": find
	// the matching parenthesis and look at what is before it.
	depth := 0
	for j := i; j >= 0; j-- {
		switch s.toks[j].text {
		case ")":
			depth++
		case "(":
			if depth--; depth == 0 {
				if j > 0 && s.text(j-1) == "__attribute__" {
					return j > 1 && s.endsDeclarator(j-2)
				}
				return true
			}
		}
	}
	return false
}

// noteTypedef records the names a typedef declares, as far as isTypeName
// needs them: the last identifier of each declarator.
func (s *scanner) noteTypedef(i int) {
	depth, last := 0, ""
	for j := i + 1; j < len(s.toks); j++ {
		t := s.toks[j]
		switch {
		case t.text == "{":
			// A struct body: skip it.
			for depth := 0; j < len(s.toks); j++ {
				if s.toks[j].text == "{" {
					depth++
				} else if s.toks[j].text == "}" {
					if depth--; depth == 0 {
						break
					}
				}
			}
		case t.text == "(":
			depth++
			if depth == 1 && last != "" && s.text(j-1) != "__attribute__" && s.toks[j-1].kind == 'i' {
				// A function type's parameters: the name is before them.
				s.typedefs[last] = true
				last = ""
				j = s.closing(j)
				depth--
			}
		case t.text == ")":
			depth--
		case t.text == "[":
			for ; j < len(s.toks) && s.toks[j].text != "]"; j++ {
			}
		case t.kind == 'i' && !typeWords[s.text(j)] && s.text(j) != "__attribute__":
			last = t.text
		case t.text == "," && depth == 0, t.text == ";":
			if last != "" {
				s.typedefs[last] = true
			}
			last = ""
			if t.text == ";" {
				return
			}
		}
	}
}

// isTypeName reports whether a type name begins at token i.
func (s *scanner) isTypeName(i int) bool {
	if i >= len(s.toks) || s.toks[i].kind != 'i' {
		return false
	}
	return typeWords[s.text(i)] || s.typedefs[s.toks[i].text]
}

// arrayDeclarator records what C99 allows between the brackets of an array
// parameter.
func (s *scanner) arrayDeclarator(i int) {
	for j := i + 1; j < len(s.toks); j++ {
		switch t := s.text(j); t {
		case "static", "const", "volatile", "restrict":
			s.add(j, "["+t+"]")
		case "*":
			if s.text(j+1) == "]" && j == i+1 {
				s.add(j, "[*]")
			}
			return
		default:
			return
		}
	}
}

// attributes records the attributes of the specifier at i and returns the
// index of its last token.
func (s *scanner) attributes(i int) int {
	if s.text(i+1) != "(" || s.text(i+2) != "(" {
		return i
	}
	end := s.closing(i + 1)
	for j := i + 3; j < end-1; j++ {
		t := s.toks[j]
		if t.kind != 'i' {
			continue
		}
		name := t.text
		if len(name) > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
			name = name[2 : len(name)-2]
		}
		if s.text(j+1) != "(" {
			s.add(j, "__attribute__(("+name+"))")
			continue
		}
		last := s.closing(j + 1)
		arg := "..."
		if attrWithArgument[name] {
			arg = strings.ReplaceAll(s.toks[j+2].text, "__", "")
		}
		s.add(j, "__attribute__(("+name+"("+arg+")))")
		j = last
	}
	return end
}

// asm records what an asm keyword is: an assembler name given to a
// declaration, a register variable, a statement or a file-scope block. It
// returns the index of the last token before the parenthesis.
func (s *scanner) asm(i int, inFunction bool) int {
	prev := ""
	if i > 0 {
		prev = s.toks[i-1].text
	}
	switch {
	case i > 0 && (s.toks[i-1].kind == 'i' && !isStatementWord(prev) || prev == ")" && !s.closesCondition(i-1) || prev == "]"):
		if s.specifiers(i - 1)["register"] {
			s.add(i, "register ... asm(\"reg\")")
		} else {
			s.add(i, "asm(\"name\") on a declaration")
		}
	case inFunction:
		// The qualifiers of the statement are part of its row, and no
		// qualifiers of a type.
		name := "asm statement"
		j := i + 1
		for ; j < len(s.toks) && s.toks[j].text != "("; j++ {
			name += " " + s.text(j)
		}
		s.add(i, name)
		return j - 1
	default:
		s.add(i, "asm at file scope")
	}
	return i
}

func isStatementWord(t string) bool {
	return t == "else" || t == "do" || t == "__extension__"
}

// closesCondition reports whether the parenthesis at i closes the condition
// of a statement, which a statement follows and no asm label.
func (s *scanner) closesCondition(i int) bool {
	depth := 0
	for j := i; j >= 0; j-- {
		switch s.toks[j].text {
		case ")":
			depth++
		case "(":
			if depth--; depth == 0 {
				switch s.text(j - 1) {
				case "if", "while", "for", "switch":
					return true
				}
				return false
			}
		}
	}
	return false
}

var (
	pragmaLine = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*pragma[ \t]+(.*)$`)
	pragmaOp   = regexp.MustCompile(`\b_Pragma[ \t]*\([ \t]*"((?:[^"\\]|\\.)*)"`)
	cComment   = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
)

// pragmas finds the pragmas in a source file as written: the preprocessor
// does not pass them on. Those of a group that is not compiled are found too.
func pragmas(file string, src []byte) []use {
	// Keep the line numbers.
	src = cComment.ReplaceAllFunc(src, func(c []byte) []byte {
		return bytes.Repeat([]byte("\n"), bytes.Count(c, []byte("\n")))
	})
	var uses []use
	find := func(re *regexp.Regexp, prefix string) {
		for _, m := range re.FindAllSubmatchIndex(src, -1) {
			words := strings.FieldsFunc(string(src[m[2]:m[3]]), func(r rune) bool {
				return r == ' ' || r == '\t' || r == '(' || r == '\r'
			})
			n := 1
			if len(words) > 1 && (words[0] == "STDC" || words[0] == "GCC") {
				n = 2
			}
			if len(words) < n {
				n = len(words)
			}
			name := prefix + " " + strings.Join(words[:n], " ")
			uses = append(uses, use{name, file, 1 + bytes.Count(src[:m[0]], []byte("\n"))})
		}
	}
	find(pragmaLine, "#pragma")
	find(pragmaOp, "_Pragma")
	return uses
}
