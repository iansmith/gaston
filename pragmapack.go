// pragmapack.go — #pragma pack, which limits the alignment of the members of
// the structs and unions defined under it.
//
// The forms are GCC's (c-pragma.cc, handle_pragma_pack): pack(n) sets the
// limit to n bytes, one of 1, 2, 4, 8 and 16; pack() and pack(0) remove it;
// pack(push), with an alignment and an identifier in either order, sets it and
// puts it on a stack; pack(pop) goes back to the alignment under the top of
// the stack, pack(pop, id) to the one under the entry pushed with id; that is
// the alignment which was in force when the entry above it was pushed. The
// macros in it are not expanded, as on GCC's Linux targets. Whatever GCC
// ignores with a warning is ignored with that warning here.
//
// The preprocessor keeps the stack and hands the parser only the limit that
// results: "#pragma pack(n)" in its output, at the place of the pragma, with 0
// for none. The lexer takes that for a change of its state and returns no
// token. A struct is laid out with the limit in force at its closing brace,
// as in GCC, where it changes these (layout.go, buildStructDef): no member is
// aligned more strictly than the limit, whatever its type and its own aligned
// attribute say, a bit-field's type counts with the limit as its alignment,
// and the alignment of the struct is what follows from its members so limited
// and from its own aligned attribute, which the limit does not touch.
package main

import (
	"strconv"
	"strings"
)

// packPrefix begins the pragma as the preprocessor writes it for the lexer.
const packPrefix = "#pragma pack("

// packState is what the pack pragmas so far have set.
type packState struct {
	align   int // the limit in bytes, 0 for none
	initial int // the limit under the whole stack
	stack   []packEntry
}

// packEntry is the alignment that a push set, or a pack(n) after it, and the
// identifier the push gave.
type packEntry struct {
	align int
	id    string
}

// pragmaPack executes #pragma pack; toks are the tokens after "pack", which
// is at. It returns the token that stands for the pragma in the output, if
// one does.
func (p *preprocessor) pragmaPack(at ppTok, toks []ppTok, line int) []ppTok {
	at.kind, at.noExpand = ppPragma, true
	if p.cpp {
		// -E leaves the pragma to the compiler, on a line of its own.
		at.text = "#pragma " + spell(append([]ppTok{at}, toks...))
		return []ppTok{at}
	}
	if !p.pack.parse(toks, func(format string, args ...any) { p.warnAt(line, format, args...) }) {
		return nil
	}
	at.text = packPrefix + strconv.Itoa(p.pack.align) + ")"
	return []ppTok{at}
}

// parse reads what follows "#pragma pack" and changes s by it. It reports
// false if the pragma is ignored; warn takes what GCC says then.
func (s *packState) parse(toks []ppTok, warn func(format string, args ...any)) bool {
	const (
		set = iota
		push
		pop
	)
	bad := func(format string, args ...any) bool {
		warn(format, args...)
		return false
	}
	next := func() ppTok {
		if len(toks) == 0 {
			return ppTok{}
		}
		t := toks[0]
		toks = toks[1:]
		return t
	}
	// number returns the value of an integer constant.
	number := func(t ppTok) (int, bool) {
		text := strings.TrimRight(strings.ToLower(t.text), "ul")
		if strings.ContainsAny(text, "_o") {
			return 0, false
		}
		v, err := strconv.ParseUint(text, 0, 64)
		return int(int32(v)), err == nil
	}

	if !next().is("(") {
		return bad("missing '(' after '#pragma pack' - ignored")
	}
	action, align, id := set, -1, ""
	switch t := next(); {
	case t.is(")"):
		align = 0
	case t.kind == ppNumber:
		var ok bool
		if align, ok = number(t); !ok {
			return bad("invalid constant in '#pragma pack' - ignored")
		}
		if !next().is(")") {
			return bad("malformed '#pragma pack' - ignored")
		}
	case t.kind == ppIdent:
		malformed := "malformed '#pragma pack(push[, id][, <n>])' - ignored"
		switch t.text {
		case "push":
			action = push
		case "pop":
			action, malformed = pop, "malformed '#pragma pack(pop[, id])' - ignored"
		default:
			return bad("unknown action '%s' for '#pragma pack' - ignored", t.text)
		}
		t = next()
		for ; t.is(","); t = next() {
			switch t = next(); {
			case t.kind == ppIdent && id == "":
				id = t.text
			case t.kind == ppNumber && action == push && align == -1:
				var ok bool
				if align, ok = number(t); !ok {
					return bad("invalid constant in '#pragma pack' - ignored")
				}
			default:
				return bad(malformed)
			}
		}
		if !t.is(")") {
			return bad(malformed)
		}
	default:
		return bad("malformed '#pragma pack' - ignored")
	}
	if len(toks) > 0 {
		warn("junk at end of '#pragma pack'")
	}

	if action != pop {
		switch {
		case align == -1 && action == push:
			align = s.align
		case align != 0 && align != 1 && align != 2 && align != 4 && align != 8 && align != 16:
			return bad("alignment must be a small power of two, not %d", align)
		}
	}
	switch action {
	case set:
		// The top of the stack takes it too: a later pop of an entry above
		// comes back to this alignment.
		if n := len(s.stack); n > 0 {
			s.stack[n-1].align = align
		} else {
			s.initial = align
		}
		s.align = align
	case push:
		s.stack = append(s.stack, packEntry{align, id})
		s.align = align
	case pop:
		if len(s.stack) == 0 {
			return bad("'#pragma pack (pop)' encountered without matching '#pragma pack (push)'")
		}
		if id != "" {
			// Everything above the entry with the identifier goes too.
			i := len(s.stack) - 1
			for i >= 0 && s.stack[i].id != id {
				i--
			}
			if i >= 0 {
				s.stack = s.stack[:i+1]
			} else {
				warn("'#pragma pack(pop, %s)' encountered without matching '#pragma pack(push, %s)'", id, id)
			}
		}
		s.stack = s.stack[:len(s.stack)-1]
		s.align = s.initial
		if n := len(s.stack); n > 0 {
			s.align = s.stack[n-1].align
		}
	}
	return true
}

// packPragma consumes the preprocessor's "#pragma pack(n)" at the current
// position and takes n for the limit. It reports false if there is none.
func (l *lexer) packPragma() bool {
	rest, ok := strings.CutPrefix(l.src[l.pos:], packPrefix)
	if !ok {
		return false
	}
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return false
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil {
		return false
	}
	l.pack = n
	l.pos += len(packPrefix) + end + 1
	return true
}

// limitAlign returns the alignment of a member whose own is align, in a struct
// laid out under the limit pack.
func limitAlign(align, pack int) int {
	if pack > 0 && align > pack {
		return pack
	}
	return align
}
