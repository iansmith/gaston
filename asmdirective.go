package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// asmdirective.go — statements that are no instructions, and the loop that reads
// all of them.

// run reads a source to its end.
func (a *assembler) run(src *asmSource) {
	depth := len(a.sources)
	a.sources = append(a.sources, src)
	for len(a.sources) > depth && !a.ended {
		src := a.sources[len(a.sources)-1]
		stmt, at, ok := src.next()
		if !ok {
			a.sources = a.sources[:len(a.sources)-1]
			if src.macro != nil && len(a.conds) > src.conds {
				a.report(a.conds[len(a.conds)-1].pos, false, "this .if has no .endif")
				a.conds = a.conds[:src.conds]
			}
			continue
		}
		a.at = asmPos{src, at}
		if err := a.statement(stmt); err != nil {
			a.report(asmPos{a.at.src, a.at.off + err.pos}, false, "%s", err.msg)
			if len(a.diags) >= 100 {
				a.report(a.at, false, "too many errors")
				break
			}
		}
	}
	a.sources = a.sources[:depth]
}

// statement does one statement.
func (a *assembler) statement(stmt string) *asmError {
	s := &asmScanner{src: stmt, asm: a}
	err := a.statementOf(s)
	if a.mac != nil {
		a.mac.apart = false // what an operator '@GOT' of the statement asked for
	}
	if err == nil && s.mod != "" {
		// An operator of an address for macOS that nothing took.
		err = asmErrorf(s.modAt, "'%s' cannot stand here", asmRelName(s.mod))
	}
	return err
}

func (a *assembler) statementOf(s *asmScanner) *asmError {
	for {
		s.skip()
		at := s.pos
		skipping := len(a.conds) > 0 && !a.conds[len(a.conds)-1].active
		if s.peek() == 0 {
			return nil
		}
		if s.src[s.pos] == '"' {
			if skipping {
				return nil
			}
			name, err := s.quoted()
			if err != nil {
				return err
			}
			if !s.accept(':') {
				return s.unexpected()
			}
			if err := a.label(at, name); err != nil {
				return err
			}
			continue
		}
		raw := s.rawWord()
		if raw == "" {
			if skipping {
				return nil
			}
			return s.unexpected()
		}
		name := strings.ToLower(raw)
		if skipping {
			if cond := asmConditionals[name]; cond != nil {
				return cond(a, s, name)
			}
			if s.accept(':') {
				continue
			}
			return nil
		}
		if s.peek() == ':' {
			s.pos++
			if err := a.label(at, raw); err != nil {
				return err
			}
			continue
		}
		if s.peek() == '=' && raw[0] != '.' || s.peek() == '=' && !strings.HasPrefix(s.src[s.pos:], "==") {
			s.pos++
			once := s.pos < len(s.src) && s.src[s.pos] == '='
			if once {
				s.pos++
			}
			return a.assign(s, at, raw, once)
		}
		if cond := asmConditionals[name]; cond != nil {
			return cond(a, s, name)
		}
		if m := a.macros[name]; m != nil {
			return a.call(m, s)
		}
		if name[0] == '.' {
			d := a.directives[name]
			if d == nil {
				return a.unknownDirective(at, name)
			}
			return d(a, s)
		}
		if s.pos < len(s.src) && !isAsmBlank(s.src[at+len(raw)]) {
			s.pos = at + len(raw)
			return s.unexpected()
		}
		// alias .req register
		if after := s.pos; strings.HasPrefix(strings.ToLower(s.src[after:]), ".req") {
			s.rawWord()
			return a.req(s, raw)
		}
		if a.mac != nil {
			if done, err := a.vectorsUnsaid(s, at, name); done {
				return err
			}
		}
		inst, err := s.instruction(at, name)
		if err != nil {
			if asmTable()[name] == nil {
				return asmErrorf(at, "unknown instruction '%s'", name)
			}
			return err
		}
		if err := a.poolOperand(&inst); err != nil {
			return err
		}
		return a.instruction(inst)
	}
}

func (a *assembler) assign(s *asmScanner, at int, name string, once bool) *asmError {
	e, err := s.expression()
	if err != nil {
		return err
	}
	if err := s.end(); err != nil {
		return err
	}
	if name == "." {
		a.org(e, nil)
		return nil
	}
	return a.set(at, name, e, once)
}

func (a *assembler) req(s *asmScanner, name string) *asmError {
	at := s.pos
	s.skip()
	word := s.rawWord()
	vector := len(word) > 1 && word[0]|0x20 == 'v' && !strings.Contains(word, ".")
	if _, ok := s.register(word); !ok && vector {
		_, ok = s.register(word + ".4s")
		vector = ok
	}
	if _, ok := s.register(word); !ok && !vector || strings.Contains(word, ".") {
		a.report(asmPos{a.at.src, a.at.off + at}, true, "'%s' is not a register; .req ignored", word)
		return nil
	}
	if to := a.aliases[word]; to != "" {
		word = to
	}
	// The name, and the same in upper and lower case.
	for _, n := range []string{name, strings.ToUpper(name), strings.ToLower(name)} {
		if a.aliases[n] == "" {
			a.aliases[n] = word
		}
	}
	return s.end()
}

type asmDirective func(a *assembler, s *asmScanner) *asmError

var asmDirectives map[string]asmDirective

func init() {
	asmDirectives = map[string]asmDirective{
		".text": toSection(".text"), ".data": toSection(".data"), ".bss": toSection(".bss"),
		".section": (*assembler).directiveSection, ".pushsection": (*assembler).directivePush,
		".popsection": (*assembler).directivePop, ".previous": (*assembler).directivePrevious,
		".subsection": func(a *assembler, s *asmScanner) *asmError {
			n, err := s.constant()
			if err != nil {
				return err
			}
			a.enter(a.sec, int(n))
			return s.end()
		},

		".globl": binding(elf.STB_GLOBAL), ".global": binding(elf.STB_GLOBAL), ".extern": (*assembler).ignoreRest,
		".local": binding(elf.STB_LOCAL), ".weak": binding(elf.STB_WEAK),
		".hidden": visibility(elf.STV_HIDDEN), ".internal": visibility(elf.STV_INTERNAL), ".protected": visibility(elf.STV_PROTECTED),
		".type": (*assembler).directiveType, ".size": (*assembler).directiveSize, ".weakref": (*assembler).directiveWeakref,
		".variant_pcs": func(a *assembler, s *asmScanner) *asmError {
			name, err := s.symbolName()
			if err != nil {
				return err
			}
			a.symbol(name).other |= 0x80
			return s.end()
		},
		".set": setter(false), ".equ": setter(false), ".equiv": setter(true),
		".comm": (*assembler).directiveComm, ".common": (*assembler).directiveComm, ".lcomm": (*assembler).directiveLcomm,

		".align": aligner(true, 0), ".p2align": aligner(true, 1), ".p2alignw": aligner(true, 2), ".p2alignl": aligner(true, 4),
		".balign": aligner(false, 1), ".balignw": aligner(false, 2), ".balignl": aligner(false, 4),
		".org": func(a *assembler, s *asmScanner) *asmError {
			e, err := s.expression()
			if err != nil {
				return err
			}
			var fill []byte
			if s.accept(',') {
				n, err := s.constant()
				if err != nil {
					return err
				}
				fill = []byte{byte(n)}
			}
			a.org(e, fill)
			return s.end()
		},

		".byte": integers(1), ".hword": integers(2), ".short": integers(2), ".2byte": integers(2), ".word": integers(4),
		".long": integers(4), ".int": integers(4), ".4byte": integers(4), ".xword": integers(8), ".dword": integers(8),
		".quad": integers(8), ".8byte": integers(8), ".octa": (*assembler).directiveOcta,
		".float": floats(4), ".single": floats(4), ".double": floats(8), ".float16": floats(2),
		".uleb128": lebs(asmTailULEB), ".sleb128": lebs(asmTailSLEB),
		".ascii": texts(1, false), ".asciz": texts(1, true), ".string": texts(1, true), ".string8": texts(1, true),
		".string16": texts(2, true), ".string32": texts(4, true), ".string64": texts(8, true),
		".zero": (*assembler).directiveSkip, ".skip": (*assembler).directiveSkip, ".space": (*assembler).directiveSkip,
		".fill":  (*assembler).directiveFill,
		".inst":  (*assembler).directiveInst,
		".ltorg": (*assembler).directivePool, ".pool": (*assembler).directivePool,
		".tlsdesccall": relocating(elfR(elf.R_AARCH64_TLSDESC_CALL)), ".tlsdescldr": relocating(elfR(elf.R_AARCH64_TLSDESC_LDR)),
		".tlsdescadd": relocating(elfR(elf.R_AARCH64_TLSDESC_ADD)),
		".unreq": func(a *assembler, s *asmScanner) *asmError {
			s.skip()
			name := s.rawWord()
			if a.aliases[name] == "" {
				return asmErrorf(s.pos, "'%s' is no name of a register", name)
			}
			for _, n := range []string{name, strings.ToUpper(name), strings.ToLower(name)} {
				delete(a.aliases, n)
			}
			return s.end()
		},
		".reloc": (*assembler).directiveReloc,

		".arch": archDirective("architecture", asmArchitectures), ".cpu": archDirective("cpu", asmCPUs), ".arch_extension": extensionDirective,
		".file": (*assembler).directiveFile, ".loc": (*assembler).directiveLoc, ".ident": (*assembler).directiveIdent,
		".line": func(a *assembler, s *asmScanner) *asmError {
			n, err := s.constant()
			if err != nil {
				return err
			}
			file, _ := a.at.shown().line()
			a.at.src.setLine(file, int(n))
			return s.end()
		},
		".macro": (*assembler).directiveMacro, ".purgem": (*assembler).directivePurgem, ".exitm": (*assembler).directiveExitm,
		".endm": stray(".macro"), ".endr": stray(".rept"),
		".rept": (*assembler).directiveRept, ".irp": repeater(false), ".irpc": repeater(true),
		".altmacro": (*assembler).unsupported, ".noaltmacro": (*assembler).ignoreRest,
		".include": (*assembler).directiveInclude, ".incbin": (*assembler).directiveIncbin,
		".err": func(a *assembler, s *asmScanner) *asmError { return asmErrorf(0, ".err encountered") },
		".error": func(a *assembler, s *asmScanner) *asmError {
			msg := ".error directive invoked in source file"
			if s.peek() != 0 {
				var err *asmError
				if msg, err = s.quoted(); err != nil {
					return err
				}
			}
			return asmErrorf(0, "%s", msg)
		},
		".warning": func(a *assembler, s *asmScanner) *asmError {
			msg := ".warning directive invoked in source file"
			if s.peek() != 0 {
				var err *asmError
				if msg, err = s.quoted(); err != nil {
					return err
				}
			}
			a.warn("%s", msg)
			return s.end()
		},
		".print": func(a *assembler, s *asmScanner) *asmError {
			msg, err := s.quoted()
			if err != nil {
				return err
			}
			fmt.Println(msg)
			return s.end()
		},
		".end":    func(a *assembler, s *asmScanner) *asmError { a.ended = true; return nil },
		".symver": (*assembler).unsupported, ".vtable_entry": (*assembler).unsupported,
		".abort": func(a *assembler, s *asmScanner) *asmError {
			a.ended = true
			return asmErrorf(0, ".abort detected")
		},
		// About the listing, or another object format.
		".title": (*assembler).ignoreRest, ".sbttl": (*assembler).ignoreRest, ".list": (*assembler).ignoreRest,
		".nolist": (*assembler).ignoreRest, ".eject": (*assembler).ignoreRest, ".psize": (*assembler).ignoreRest,
		".even": func(a *assembler, s *asmScanner) *asmError { a.align(2, 0, nil); return s.end() },
	}
	for name, d := range asmCFIDirectives {
		asmDirectives[name] = d
	}
}

func (a *assembler) ignoreRest(s *asmScanner) *asmError { return nil }

func (a *assembler) unsupported(s *asmScanner) *asmError {
	at := s.pos
	s.pos = 0
	return asmErrorf(at, "directive '%s' is not supported", s.word())
}

func stray(what string) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		a.warn("'%s' without '%s'", s.src[:s.pos], what)
		return s.end()
	}
}

// ── sections ────────────────────────────────────────────────────────────────

func toSection(name string) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		n := int64(0)
		if s.peek() != 0 {
			var err *asmError
			if n, err = s.constant(); err != nil {
				return err
			}
		}
		i := slices.IndexFunc(a.sections, func(sec *asmSection) bool { return sec.name == name })
		a.enter(a.sections[i], int(n))
		return s.end()
	}
}

// asmSectionKind is the type and the flags of a section whose directive gives
// none: those that the name has by convention.
func asmSectionKind(name string) (elf.SectionType, elf.SectionFlag) {
	const (
		data = elf.SHF_ALLOC | elf.SHF_WRITE
		code = elf.SHF_ALLOC | elf.SHF_EXECINSTR
	)
	for _, k := range []struct {
		name  string
		typ   elf.SectionType
		flags elf.SectionFlag
	}{
		{".text", elf.SHT_PROGBITS, code}, {".init", elf.SHT_PROGBITS, code}, {".fini", elf.SHT_PROGBITS, code},
		{".data", elf.SHT_PROGBITS, data}, {".data1", elf.SHT_PROGBITS, data}, {".bss", elf.SHT_NOBITS, data},
		{".rodata", elf.SHT_PROGBITS, elf.SHF_ALLOC}, {".rodata1", elf.SHT_PROGBITS, elf.SHF_ALLOC},
		{".tdata", elf.SHT_PROGBITS, data | elf.SHF_TLS}, {".tbss", elf.SHT_NOBITS, data | elf.SHF_TLS},
		{".init_array", elf.SHT_INIT_ARRAY, data}, {".fini_array", elf.SHT_FINI_ARRAY, data},
		{".preinit_array", elf.SHT_PREINIT_ARRAY, data}, {".note", elf.SHT_NOTE, 0},
		{".gnu.linkonce.b", elf.SHT_NOBITS, data}, {".eh_frame", elf.SHT_PROGBITS, elf.SHF_ALLOC},
	} {
		if name == noteGNUStack {
			break
		}
		if name == k.name || strings.HasPrefix(name, k.name+".") {
			return k.typ, k.flags
		}
	}
	return elf.SHT_PROGBITS, 0
}

var asmSectionTypes = map[string]elf.SectionType{
	"progbits": elf.SHT_PROGBITS, "nobits": elf.SHT_NOBITS, "note": elf.SHT_NOTE,
	"init_array": elf.SHT_INIT_ARRAY, "fini_array": elf.SHT_FINI_ARRAY, "preinit_array": elf.SHT_PREINIT_ARRAY,
}

// sectionOperands reads what follows .section and returns the section.
func (a *assembler) sectionOperands(s *asmScanner, sub *int64) (*asmSection, *asmError) {
	if a.mac != nil {
		return a.macSectionOperands(s)
	}
	at := s.pos
	name := ""
	if s.peek() == '"' {
		var err *asmError
		if name, err = s.quoted(); err != nil {
			return nil, err
		}
	} else {
		start := s.pos
		for s.pos < len(s.src) && s.src[s.pos] != ',' && !isAsmBlank(s.src[s.pos]) {
			s.pos++
		}
		name = s.src[start:s.pos]
	}
	if name == "" {
		return nil, asmErrorf(at, "the name of a section is missing")
	}
	want := asmSection{name: name, unique: -1}
	want.typ, want.flags = asmSectionKind(name)
	given, typed := false, false
	groupOfCurrent := false
	if s.accept(',') && sub != nil && s.peek() != '"' {
		n, err := s.constant()
		if err != nil {
			return nil, err
		}
		*sub = n
		s.accept(',')
	}
	if s.peek() == '"' {
		at := s.pos
		flags, err := s.quoted()
		if err != nil {
			return nil, err
		}
		if want.typ != elf.SHT_NOBITS && want.typ != elf.SHT_NOTE || flags != "" {
			given = true
		}
		merge, group, ordered := false, false, false
		want.flags = 0
		for i, c := range flags {
			switch c {
			case 'a':
				want.flags |= elf.SHF_ALLOC
			case 'w':
				want.flags |= elf.SHF_WRITE
			case 'x':
				want.flags |= elf.SHF_EXECINSTR
			case 'M':
				want.flags, merge = want.flags|elf.SHF_MERGE, true
			case 'S':
				want.flags |= elf.SHF_STRINGS
			case 'G':
				group = true
			case 'T':
				want.flags |= elf.SHF_TLS
			case 'e':
				want.flags |= 0x80000000 // SHF_EXCLUDE
			case 'R':
				want.flags |= 0x200000 // SHF_GNU_RETAIN
			case 'o':
				ordered = true
			case '?':
				groupOfCurrent = true
			default:
				n, err := strconv.ParseUint(flags[i:], 0, 32)
				if err != nil {
					return nil, asmErrorf(at, "unknown section flag '%c'", c)
				}
				want.flags |= elf.SectionFlag(n)
			}
			if c >= '0' && c <= '9' {
				break
			}
		}
		if flags == "" {
			want.flags = 0
		}
		if s.accept(',') {
			if c := s.peek(); c == '@' || c == '%' || c == '"' {
				at := s.pos
				var typ string
				if c == '"' {
					if typ, err = s.quoted(); err != nil {
						return nil, err
					}
				} else {
					s.pos++
					typ = s.word()
				}
				typed = true
				t, ok := asmSectionTypes[typ]
				if !ok {
					n, err := strconv.ParseUint(typ, 0, 32)
					if err != nil {
						return nil, asmErrorf(at, "unknown section type '%s'", typ)
					}
					t = elf.SectionType(n)
				}
				if t == elf.SHT_PROGBITS && (want.typ == elf.SHT_INIT_ARRAY || want.typ == elf.SHT_FINI_ARRAY || want.typ == elf.SHT_PREINIT_ARRAY) {
					t = want.typ // as as does
				}
				want.typ = t
			} else {
				s.pos--
			}
			if merge {
				if !s.accept(',') {
					a.warn("the size of an entity is missing for a mergeable section")
					want.flags &^= elf.SHF_MERGE
				} else {
					n, err := s.constant()
					if err != nil {
						return nil, err
					}
					want.entsize = uint64(n)
				}
			}
			if ordered {
				if !s.accept(',') {
					return nil, s.unexpected()
				}
				if want.linked, err = s.symbolName(); err != nil {
					if n, err2 := s.constant(); err2 != nil || n != 0 {
						return nil, err
					}
					want.linked = "0"
				}
			}
			if group {
				if !s.accept(',') {
					return nil, s.unexpected()
				}
				name, err := s.symbolName()
				if err != nil {
					return nil, err
				}
				want.group = a.groupNamed(name)
				if s.accept(',') {
					at := s.pos
					switch word := s.word(); word {
					case "comdat":
						want.group.comdat = true
					case "unique":
						s.pos = at - 1
					default:
						return nil, asmErrorf(at, "'comdat' is expected")
					}
				}
			}
			if s.accept(',') {
				at := s.pos
				if s.word() != "unique" || !s.accept(',') {
					return nil, asmErrorf(at, "unexpected operand of .section")
				}
				n, err := s.constant()
				if err != nil {
					return nil, err
				}
				want.unique = n
			}
		} else if merge || group || ordered {
			if merge {
				a.warn("the size of an entity is missing for a mergeable section")
				want.flags &^= elf.SHF_MERGE
			}
			if group || ordered {
				return nil, asmErrorf(s.pos, "the operands of the section flags are missing")
			}
		}
	}
	if err := s.end(); err != nil {
		return nil, err
	}
	if groupOfCurrent {
		want.group = a.sec.group
	}
	for _, sec := range a.sections {
		if sec.name != name || sec.group != want.group || sec.linked != want.linked || sec.unique != want.unique {
			continue
		}
		if given && (sec.flags != want.flags || sec.entsize != want.entsize && want.flags&elf.SHF_MERGE != 0) {
			if name == ".text" || name == ".data" || name == ".bss" {
				a.warn("ignoring changed section attributes for %s", name)
			} else {
				return sec, asmErrorf(0, "changed section attributes for %s", name)
			}
		}
		if typed && sec.typ != want.typ {
			a.warn("ignoring changed section type for %s", name)
		}
		return sec, nil
	}
	sec := a.newSection(name)
	sec.typ, sec.flags, sec.entsize = want.typ, want.flags, want.entsize
	sec.group, sec.linked, sec.unique = want.group, want.linked, want.unique
	return sec, nil
}

func (a *assembler) groupNamed(name string) *asmGroup {
	for _, g := range a.groups {
		if g.name == name {
			return g
		}
	}
	g := &asmGroup{name: name}
	a.groups = append(a.groups, g)
	return g
}

func (a *assembler) directiveSection(s *asmScanner) *asmError {
	sec, err := a.sectionOperands(s, nil)
	if sec != nil {
		a.enter(sec, 0)
	}
	return err
}

func (a *assembler) directivePush(s *asmScanner) *asmError {
	was := [2]asmSectionAt{{a.sec, a.sec.sub.n}, a.previous}
	sub := int64(0)
	sec, err := a.sectionOperands(s, &sub)
	if sec != nil {
		a.pushed = append(a.pushed, was)
		a.enter(sec, int(sub))
	}
	return err
}

func (a *assembler) directivePop(s *asmScanner) *asmError {
	if len(a.pushed) == 0 {
		a.warn(".popsection without corresponding .pushsection; ignored")
		return s.end()
	}
	was := a.pushed[len(a.pushed)-1]
	a.pushed = a.pushed[:len(a.pushed)-1]
	a.enter(was[0].sec, was[0].sub)
	a.previous = was[1]
	return s.end()
}

func (a *assembler) directivePrevious(s *asmScanner) *asmError {
	if a.previous.sec == nil {
		a.warn(".previous without corresponding .section; ignored")
		return s.end()
	}
	a.enter(a.previous.sec, a.previous.sub)
	return s.end()
}

// ── symbols ─────────────────────────────────────────────────────────────────

// eachSymbol does f for a list of names.
func (a *assembler) eachSymbol(s *asmScanner, f func(sym *asmSym)) *asmError {
	for {
		s.skip()
		name, err := s.symbolName()
		if err != nil {
			return err
		}
		f(a.symbol(name))
		if !s.accept(',') {
			return s.end()
		}
	}
}

func binding(bind elf.SymBind) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		return a.eachSymbol(s, func(sym *asmSym) {
			if sym.bound && sym.bind == elf.STB_WEAK && bind == elf.STB_GLOBAL {
				return // weak wins, in either order
			}
			sym.bind, sym.bound = bind, true
			if sym.kind == asmCommon && bind == elf.STB_LOCAL {
				a.lcomm(sym, sym.common[0], sym.common[1])
			}
		})
	}
}

func visibility(v elf.SymVis) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		return a.eachSymbol(s, func(sym *asmSym) { sym.other = sym.other&^3 | byte(v) })
	}
}

func (a *assembler) directiveType(s *asmScanner) *asmError {
	s.skip()
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	s.accept(',')
	at := s.pos
	var word string
	switch c := s.peek(); c {
	case '"':
		if word, err = s.quoted(); err != nil {
			return err
		}
	case '%', '@', '#':
		s.pos++
		word = s.rawWord()
	default:
		word = s.rawWord()
	}
	sym := a.symbol(name)
	switch strings.ToLower(strings.TrimPrefix(word, "STT_")) {
	case "function", "func":
		sym.typ = elf.STT_FUNC
	case "object", "common":
		sym.typ = elf.STT_OBJECT
	case "tls_object", "tls":
		sym.typ = elf.STT_TLS
	case "notype":
		sym.typ = elf.STT_NOTYPE
	case "gnu_indirect_function", "gnu_ifunc":
		sym.typ = elf.STT_GNU_IFUNC
	case "gnu_unique_object":
		return asmErrorf(at, "symbol type '%s' is not supported", word)
	default:
		return asmErrorf(at, "unknown symbol type '%s'", word)
	}
	return s.end()
}

func (a *assembler) directiveSize(s *asmScanner) *asmError {
	s.skip()
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	if !s.accept(',') {
		return s.unexpected()
	}
	e, err := s.expression()
	if err != nil {
		return err
	}
	a.symbol(name).size = e
	return s.end()
}

func setter(once bool) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		s.skip()
		at := s.pos
		name, err := s.symbolName()
		if err != nil {
			return err
		}
		if !s.accept(',') {
			return s.unexpected()
		}
		return a.assign(s, at, name, once)
	}
}

func (a *assembler) directiveWeakref(s *asmScanner) *asmError {
	s.skip()
	at := s.pos
	name, err := s.symbolName()
	if err != nil {
		return err
	}
	if !s.accept(',') {
		return s.unexpected()
	}
	s.skip()
	target, err := s.symbolName()
	if err != nil {
		return err
	}
	sym := a.symbol(name)
	if sym.kind != asmUndefined {
		return asmErrorf(at, "symbol '%s' is already defined", name)
	}
	sym.weakref = a.symbol(target)
	sym.weakref.weakUse = true
	return s.end()
}

// commOperands reads the name, size and alignment of .comm and .lcomm.
func (a *assembler) commOperands(s *asmScanner) (sym *asmSym, size, align uint64, err *asmError) {
	s.skip()
	at := s.pos
	name, err := s.symbolName()
	if err != nil {
		return nil, 0, 0, err
	}
	s.accept(',')
	if s.peek() == 0 {
		return nil, 0, 0, asmErrorf(s.pos, "missing size expression")
	}
	n, err := s.constant()
	if err != nil {
		return nil, 0, 0, err
	}
	if n < 0 || n > maxObjectSize {
		return nil, 0, 0, asmErrorf(at, "size %d", n)
	}
	if s.accept(',') {
		m, err := s.constant()
		if err != nil {
			return nil, 0, 0, err
		}
		if m < 0 || m > maxSectionAlign || m&(m-1) != 0 {
			return nil, 0, 0, asmErrorf(at, "the alignment %d is not a power of 2", m) // as puts it into the object
		}
		align = uint64(m)
	}
	sym = a.symbol(name)
	if sym.kind != asmUndefined && sym.kind != asmCommon {
		return nil, 0, 0, asmErrorf(at, "symbol '%s' is already defined", name)
	}
	return sym, uint64(n), align, s.end()
}

func (a *assembler) directiveComm(s *asmScanner) *asmError {
	sym, size, align, err := a.commOperands(s)
	if err != nil {
		return err
	}
	if sym.kind == asmCommon {
		if sym.common[0] != size {
			a.warn("size of '%s' is already %d; not changing to %d", sym.name, sym.common[0], size)
		}
		return nil
	}
	if align == 0 { // the largest that the size can need
		align = min(16, uint64(1)<<bits.Len64(max(size, 1)-1))
	}
	if sym.bound && sym.bind == elf.STB_LOCAL {
		a.lcomm(sym, size, align)
		return nil
	}
	sym.kind, sym.common = asmCommon, [2]uint64{size, align}
	return nil
}

func (a *assembler) directiveLcomm(s *asmScanner) *asmError {
	sym, size, align, err := a.commOperands(s)
	if err != nil {
		return err
	}
	if align == 0 {
		align = 1
		if size > 1 {
			align = min(8, uint64(1)<<(bits.Len64(size)-1))
		}
	}
	a.lcomm(sym, size, align)
	return nil
}

// lcomm gives a symbol a place in .bss, as with as behind all the rest.
func (a *assembler) lcomm(sym *asmSym, size, align uint64) {
	was, sub, previous := a.sec, a.sec.sub, a.previous
	bss := a.sections[2]
	bssSub := bss.sub
	a.enter(bss, 1)
	a.align(align, 0, nil)
	sym.kind, sym.loc = asmLabelSym, a.loc()
	if sym.typ == elf.STT_NOTYPE {
		sym.typ = elf.STT_OBJECT
	}
	sym.size = &asmExpr{n: int64(size)}
	a.fill(size, nil)
	bss.sub = bssSub
	a.sec, a.sec.sub, a.previous = was, sub, previous
}

// ── places and data ─────────────────────────────────────────────────────────

func (a *assembler) org(e *asmExpr, fill []byte) {
	if a.sec.sub.n != 0 {
		a.report(a.at, false, ".org in a subsection is not supported")
		return
	}
	t := &asmTail{kind: asmTailOrg, expr: e, fill: fill}
	if v, state := e.eval(); state == asmEvalDone && a.sec.frag().known {
		if _, err := t.measure(a.sec.frag()); err != nil && (v.isNumber() || v.add.kind == asmLabelSym) {
			a.report(a.at, false, "%s", err.msg)
			return
		}
	}
	a.addTail(t)
}

// aligner is .align and its relatives: the alignment is a power of 2 or its
// logarithm, width is of the fill value.
func aligner(power bool, width int) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		n := int64(0)
		if !power {
			n = 1
		}
		var err *asmError
		at := s.pos
		if c := s.peek(); c != 0 && c != ',' {
			if n, err = s.constant(); err != nil {
				return err
			}
		}
		if power {
			if n < 0 || n > 31 {
				return asmErrorf(at, "alignment too large: %d", n)
			}
			n = 1 << n
		} else if n == 0 {
			n = 1
		}
		if n < 0 || n&(n-1) != 0 || n > maxSectionAlign {
			return asmErrorf(at, "alignment not a power of 2, or too large: %d", n)
		}
		var fill []byte
		limit := int64(0)
		if s.accept(',') {
			if c := s.peek(); c != ',' && c != 0 {
				v, err := s.constant()
				if err != nil {
					return err
				}
				fill = binary.LittleEndian.AppendUint64(nil, uint64(v))[:max(width, 1)]
			}
			if s.accept(',') {
				if limit, err = s.constant(); err != nil {
					return err
				}
			}
		}
		if err := s.end(); err != nil {
			return err
		}
		if len(fill) > 1 {
			// The pattern begins at a multiple of its size.
			if loc := a.loc(); loc.frag.known {
				if pad := -loc.address() & uint64(len(fill)-1); pad != 0 && loc.address()%uint64(n) != 0 {
					a.fill(pad, nil)
				}
			}
		}
		a.align(uint64(n), uint64(max(limit, 0)), fill)
		return nil
	}
}

func integers(size int) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		a.mark('d')
		if s.peek() == 0 {
			return nil
		}
		for {
			at := s.pos
			if c := s.peek(); c == 0 || c == ',' {
				a.warn("zero assumed for a missing value")
				a.data(at, &asmExpr{}, size)
				if s.accept(',') {
					continue
				}
				return nil
			}
			e, err := s.wideExpression()
			if err != nil {
				return err
			}
			if s.mod == "@got" {
				// For macOS: the entry of the symbol in the table of addresses.
				s.mod = ""
				a.mark('d')
				a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: asmPos{a.at.src, a.at.off + at}, expr: e, size: size, got: true})
				a.emit(make([]byte, size))
			} else {
				a.data(at, e, size)
			}
			if !s.accept(',') {
				return s.end()
			}
		}
	}
}

// wideExpression reads an expression.
func (s *asmScanner) wideExpression() (*asmExpr, *asmError) { return s.expression() }

func (a *assembler) directiveOcta(s *asmScanner) *asmError {
	a.mark('d')
	for {
		v, err := s.wideNumber(128)
		if err != nil {
			return err
		}
		a.emit(v)
		if !s.accept(',') {
			return s.end()
		}
	}
}

// wideNumber reads an integer of n bits, into bytes.
func (s *asmScanner) wideNumber(n uint) ([]byte, *asmError) {
	s.skip()
	at := s.pos
	negative := s.accept('-')
	word := s.word()
	v, ok := new(big.Int).SetString(word, 0)
	if !ok {
		return nil, asmErrorf(at, "'%s' is not a number", word)
	}
	if negative {
		v.Neg(v)
	}
	v.And(v, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), n), big.NewInt(1)))
	out := v.FillBytes(make([]byte, n/8))
	slices.Reverse(out)
	return out, nil
}

func floats(size int) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		a.mark('d')
		if s.peek() == 0 {
			return nil
		}
		for {
			b, err := s.floatBytes(size)
			if err != nil {
				return err
			}
			a.emit(b)
			if !s.accept(',') {
				return s.end()
			}
		}
	}
}

// floatBytes reads a floating-point number into size bytes.
func (s *asmScanner) floatBytes(size int) ([]byte, *asmError) {
	s.skip()
	at := s.pos
	s.accept('#')
	for s.pos < len(s.src) && (isAsmWord(s.src[s.pos]) || s.src[s.pos] == '+' || s.src[s.pos] == '-') {
		s.pos++
	}
	word := strings.ToLower(s.src[at:s.pos])
	if len(word) > 2 && word[0] == '0' && strings.IndexByte("fdr", word[1]) >= 0 {
		word = word[2:]
	}
	if strings.HasPrefix(word, "0x") {
		n, err := strconv.ParseUint(word, 0, 64)
		if err != nil {
			return nil, asmErrorf(at, "'%s' is not a number", word)
		}
		return binary.LittleEndian.AppendUint64(nil, n)[:size], nil
	}
	word = strings.Replace(word, "infinity", "inf", 1)
	f, isBig := new(big.Float).SetPrec(200), true
	if _, _, err := f.Parse(word, 10); err != nil || word == "" {
		isBig = false
	}
	v, err := strconv.ParseFloat(word, 64)
	if err != nil && !math.IsInf(v, 0) {
		return nil, asmErrorf(at, "'%s' is not a number", word)
	}
	switch size {
	case 8:
		b := math.Float64bits(v)
		if v != v {
			b = 0x7FFFFFFFFFFFFFFF
			if strings.HasPrefix(word, "-") {
				b = 1<<64 - 1
			}
		}
		return binary.LittleEndian.AppendUint64(nil, b), nil
	case 4:
		f32, _ := strconv.ParseFloat(word, 32) // one rounding
		b := math.Float32bits(float32(f32))
		if v != v {
			b = 0x7FFFFFFF
			if strings.HasPrefix(word, "-") {
				b = 1<<32 - 1
			}
		}
		return binary.LittleEndian.AppendUint32(nil, b), nil
	}
	_ = isBig
	return binary.LittleEndian.AppendUint16(nil, float16bits(v)), nil
}

// float16bits rounds v to a half.
func float16bits(v float64) uint16 {
	b := math.Float64bits(v)
	sign := uint16(b >> 48 & 0x8000)
	switch a := math.Abs(v); {
	case v != v:
		return sign | 0x7FFF
	case a >= 65520:
		return sign | 0x7C00
	case a < 0x1p-14:
		return sign | uint16(math.RoundToEven(a*0x1p24))
	default:
		_, e := math.Frexp(a) // a = f * 2^e, f from 0.5
		m := uint16(math.RoundToEven(math.Ldexp(a, 11-e)))
		return sign | uint16(e+13)<<10 + m
	}
}

func lebs(kind asmTailKind) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		a.mark('d')
		for {
			e, err := s.expression()
			if err != nil {
				return err
			}
			a.addTail(&asmTail{kind: kind, expr: e})
			if !s.accept(',') {
				return s.end()
			}
		}
	}
}

func texts(width int, zero bool) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		a.mark('d')
		if s.peek() == 0 {
			return nil
		}
		for {
			var text string
			for more := true; more; more = s.peek() == '"' { // "a" "b" is one string
				part, err := s.quoted()
				if err != nil {
					return err
				}
				text += part
			}
			if zero {
				text += "\x00"
			}
			out := make([]byte, 0, len(text)*width)
			for i := range len(text) {
				out = append(append(out, text[i]), make([]byte, width-1)...)
			}
			a.emit(out)
			if !s.accept(',') {
				return s.end()
			}
		}
	}
}

func (a *assembler) directiveSkip(s *asmScanner) *asmError {
	a.mark('d')
	e, err := s.expression()
	if err != nil {
		return err
	}
	var fill []byte
	if s.accept(',') {
		n, err := s.constant()
		if err != nil {
			return err
		}
		if n != 0 && a.sec.typ == elf.SHT_NOBITS {
			a.warn("ignoring fill value in section '%s'", a.sec.name)
		} else {
			fill = []byte{byte(n)}
		}
	}
	if e.op == "" && e.n < 0 {
		a.warn(".space, .zero or .skip with a negative size, ignored")
		return s.end()
	}
	a.addTail(&asmTail{kind: asmTailSkip, expr: e, fill: fill})
	return s.end()
}

func (a *assembler) directiveFill(s *asmScanner) *asmError {
	a.mark('d')
	count, err := s.expression()
	if err != nil {
		return err
	}
	size, value := int64(1), int64(0)
	if s.accept(',') {
		if size, err = s.constant(); err != nil {
			return err
		}
		if s.accept(',') {
			if value, err = s.constant(); err != nil {
				return err
			}
		}
	}
	if size < 0 {
		a.warn("size negative; .fill ignored")
		return s.end()
	}
	size = min(size, 8)
	if count.op == "" && count.n < 0 {
		a.warn("repeat < 0; .fill ignored")
		return s.end()
	}
	if size > 0 {
		pattern := append(binary.LittleEndian.AppendUint32(nil, uint32(value)), 0, 0, 0, 0)[:size]
		total := (&asmExpr{op: "*", x: count, y: &asmExpr{n: size}}).fold()
		a.addTail(&asmTail{kind: asmTailSkip, expr: total, fill: pattern})
	}
	return s.end()
}

func (a *assembler) directiveInst(s *asmScanner) *asmError {
	for {
		n, err := s.constant()
		if err != nil {
			return err
		}
		a.alignCode(a.loc().frag.known)
		a.mark('x')
		a.sec.code = true
		a.noteLine()
		a.emit(binary.LittleEndian.AppendUint32(nil, uint32(n)))
		if !s.accept(',') {
			return s.end()
		}
	}
}

// relocating is a directive that puts a relocation on the next instruction.
func relocating(typ uint32) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		e, err := s.expression()
		if err != nil {
			return err
		}
		a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, expr: e, rtype: typ})
		return s.end()
	}
}

// directiveReloc is .reloc offset, type, value.
func (a *assembler) directiveReloc(s *asmScanner) *asmError {
	at, err := s.expression()
	if err != nil {
		return err
	}
	if !s.accept(',') {
		return s.unexpected()
	}
	s.skip()
	where := s.pos
	name := s.rawWord()
	typ := uint32(0)
	for t := elf.R_AARCH64(1); t < 1100; t++ {
		if t.String() == name {
			typ = uint32(t)
		}
	}
	if typ == 0 && name != "R_AARCH64_NONE" {
		return asmErrorf(where, "unknown relocation type '%s'", name)
	}
	value := &asmExpr{}
	if s.accept(',') {
		if value, err = s.expression(); err != nil {
			return err
		}
	}
	v, state := at.eval()
	loc := a.loc()
	switch {
	case state != asmEvalDone || v.sub != nil:
		return asmErrorf(0, "the place of the relocation is not known here")
	case v.add != nil:
		l, n, ok := v.add.place()
		if !ok || l.frag.sec != a.sec {
			return asmErrorf(0, "the place of the relocation is not in this section")
		}
		loc = asmLoc{l.frag, l.off + uint64(v.n+n)}
	default:
		loc = asmLoc{a.sec.sub.frags[0], uint64(v.n)}
	}
	a.fixups = append(a.fixups, &asmFixup{loc: loc, pos: a.at, expr: value, rtype: typ})
	return s.end()
}

// ── literal pools ───────────────────────────────────────────────────────────

// asmPoolEntry is a value that "ldr x0, =value" loads.
type asmPoolEntry struct {
	expr  *asmExpr
	bytes string // of a number
	label *asmSym
	size  int // for macOS, where the entries of all sizes are one pool
}

// poolOperand puts the operand =value of a load into the pool of the section,
// and makes the operand its place there.
func (a *assembler) poolOperand(inst *asmInst) *asmError {
	if len(inst.ops) != 2 || inst.ops[1].kind != opndLiteral {
		return nil
	}
	reg, lit := inst.ops[0], &inst.ops[1]
	class := 0
	switch {
	case inst.name != "ldr" && inst.name != "ldrsw", inst.name == "ldrsw" && (reg.kind != opndReg || !reg.wide):
		return asmErrorf(lit.pos, "'=' is an operand of ldr")
	case inst.name == "ldrsw":
	case reg.kind == opndReg && reg.wide, reg.kind == opndFP && reg.name == "d":
		class = 1
	case reg.kind == opndFP && reg.name == "q":
		class = 2
	case reg.kind == opndReg, reg.kind == opndFP && reg.name == "s":
	default:
		return asmErrorf(reg.pos, "a register of 4, 8 or 16 bytes is expected")
	}
	e := asmPoolEntry{expr: lit.expr, bytes: lit.name}
	size := 4 << class
	if a.mac != nil && a.moveForLoad(inst) {
		return nil
	}
	if e.expr != nil && e.expr.op == "" {
		n := e.expr.n
		if class == 0 && (n < -1<<31 || n >= 1<<32) {
			a.warn("value %#x truncated to %#x", uint64(n), uint32(n))
			n = int64(uint32(n))
		}
		b := binary.LittleEndian.AppendUint64(nil, uint64(n))
		high := uint64(0)
		if class == 2 && n < 0 && !lit.hasImm {
			high = 1<<64 - 1
		}
		e.bytes, e.expr = string(binary.LittleEndian.AppendUint64(b, high)[:size]), nil
	}
	pool := &a.sec.sub.pools[class]
	if a.mac != nil {
		// One pool in the order of the loads, as LLVM has it.
		pool, e.size = &a.sec.sub.pools[0], size
	}
	for _, entries := range [2][]asmPoolEntry{a.sec.sub.pooled, *pool} {
		for _, old := range entries {
			if old.size != e.size {
				continue
			}
			alike := e.expr != nil && old.expr != nil && old.expr.same(e.expr)
			if a.mac != nil {
				// LLVM has one entry for a number and for a symbol however
				// often it is loaded, also after the pool is written, and an
				// entry for each load of anything else. It has one entry too
				// where a value is loaded in 4 bytes and in 8, of the size
				// of the first load, and so loads 8 bytes of an entry of 4:
				// that is not followed, and each size has its entry.
				alike = alike && e.expr.op == "s"
			}
			if e.expr == nil && old.expr == nil && old.bytes == e.bytes || alike {
				e.label = old.label
			}
		}
	}
	if e.label == nil {
		e.label = &asmSym{asm: a, called: "the literal pool", anon: true}
		*pool = append(*pool, e)
	}
	*lit = asmOpnd{pos: lit.pos, kind: opndImm, expr: &asmExpr{op: "s", sym: e.label}}
	return nil
}

// same reports whether two expressions are written alike.
func (e *asmExpr) same(f *asmExpr) bool {
	if e == nil || f == nil {
		return e == f
	}
	return e.op == f.op && e.n == f.n && (e.sym == f.sym || e.sym != nil && f.sym != nil && e.sym.anon && f.sym.anon && e.sym.loc == f.sym.loc && e.sym.kind == f.sym.kind && e.sym.kind == asmLabelSym) &&
		e.x.same(f.x) && e.y.same(f.y)
}

func (a *assembler) directivePool(s *asmScanner) *asmError {
	a.dumpPools()
	return s.end()
}

// dumpPools puts the pools of the section here, the smallest entries first.
func (a *assembler) dumpPools() {
	if a.mac != nil {
		a.dumpPoolMac()
		return
	}
	for class := range a.sec.sub.pools {
		entries := a.sec.sub.pools[class]
		if len(entries) == 0 {
			continue
		}
		a.sec.sub.pools[class] = nil
		size := 4 << class
		a.align(uint64(size), 0, []byte{0})
		a.mark('d')
		for _, e := range entries {
			a.poolEntry(e, size)
		}
	}
}

// poolEntry puts an entry of a pool here, with its label: size bytes.
func (a *assembler) poolEntry(e asmPoolEntry, size int) {
	e.label.kind, e.label.loc = asmLabelSym, a.loc()
	a.placed(e.label)
	if e.expr == nil {
		a.emit([]byte(e.bytes))
		return
	}
	a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, expr: e.expr, size: min(size, 8)})
	a.emit(make([]byte, size))
}

// ── the rest ────────────────────────────────────────────────────────────────

const asmExtensions = " fp simd crypto crc lse rdma rdm fp16 fp16fml sve sve2 sve2-aes sve2-sm4 sve2-sha3 sve2-bitperm sve2p1 " +
	"dotprod rcpc rcpc2 rcpc3 ras compnum sha2 sha3 aes sm4 i8mm bf16 f32mm f64mm tme memtag sb predres predres2 ssbs profile pan lor " +
	"ls64 flagm flagm2 pauth pauth-lr mops hbc cssc sme sme-f64 sme-i64 sme-f64f64 sme-i16i64 sme2 sme2p1 gcs d128 the lse128 chk jscvt fcma ite rasv2 xs wfxt "

const asmArchitectures = " armv8-a armv8.1-a armv8.2-a armv8.3-a armv8.4-a armv8.5-a armv8.6-a armv8.7-a armv8.8-a armv8.9-a armv8-r " +
	"armv9-a armv9.1-a armv9.2-a armv9.3-a armv9.4-a armv9.5-a all "

const asmCPUs = " cortex-a34 cortex-a35 cortex-a53 cortex-a55 cortex-a57 cortex-a65 cortex-a65ae cortex-a72 cortex-a73 cortex-a75 cortex-a76 " +
	"cortex-a76ae cortex-a77 cortex-a78 cortex-a78ae cortex-a78c cortex-a510 cortex-a520 cortex-a710 cortex-a715 cortex-a720 cortex-a725 cortex-r82 " +
	"cortex-x1 cortex-x1c cortex-x2 cortex-x3 cortex-x4 cortex-x925 ares exynos-m1 falkor neoverse-n1 neoverse-n2 neoverse-n3 neoverse-e1 " +
	"neoverse-v1 neoverse-v2 neoverse-v3 neoverse-512tvb qdf24xx saphira thunderx vulcan xgene1 xgene2 ampere1 ampere1a ampere1b a64fx all generic "

// archDirective is .arch or .cpu: a name of the list, and extensions.
func archDirective(what, names string) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		rest := strings.ToLower(strings.TrimSpace(s.src[s.pos:]))
		name, extensions, _ := strings.Cut(rest, "+")
		if name == "" || !strings.Contains(names, " "+name+" ") {
			return asmErrorf(s.pos, "unknown %s '%s'", what, name)
		}
		if extensions == "" {
			return nil
		}
		for _, e := range strings.Split(extensions, "+") {
			if err := checkExtension(s.pos, e); err != nil {
				return err
			}
		}
		return nil
	}
}

func extensionDirective(a *assembler, s *asmScanner) *asmError {
	return checkExtension(s.pos, strings.ToLower(strings.TrimSpace(s.src[s.pos:])))
}

func checkExtension(at int, name string) *asmError {
	if name == "" || !strings.Contains(asmExtensions, " "+name+" ") && !strings.Contains(asmExtensions, " "+strings.TrimPrefix(name, "no")+" ") {
		return asmErrorf(at, "unknown architectural extension '%s'", name)
	}
	return nil
}

// directiveFile is the name of the source. One with a number is of the table
// of lines, which there is with -g only.
func (a *assembler) directiveFile(s *asmScanner) *asmError {
	if s.peek() != '"' {
		n, err := s.constant()
		if err != nil {
			return err
		}
		dir, name := "", ""
		if name, err = s.quoted(); err != nil {
			return err
		}
		if s.peek() == '"' { // that was the directory
			dir = name
			if name, err = s.quoted(); err != nil {
				return err
			}
		}
		if s.word() == "md5" {
			s.word()
		}
		if err := s.end(); err != nil || a.debug == nil {
			return err
		}
		return a.debug.number(n, dir, name)
	}
	name, err := s.quoted()
	if err != nil {
		return err
	}
	a.files = append(a.files, name)
	return s.end()
}

func (a *assembler) directiveLoc(s *asmScanner) *asmError {
	var n [3]int64 // the file, the line and the column
	for i := range n {
		if c := s.peek(); i == 2 && (c < '0' || c > '9') {
			break
		}
		var err *asmError
		if n[i], err = s.constant(); err != nil {
			return err
		}
	}
	now := false
	row := lineRow{file: uint64(n[0]), line: int(n[1]), column: int(n[2])}
	if a.debug != nil {
		row.noStatement = a.debug.loc.noStatement
	}
	for s.peek() != 0 {
		at := s.pos
		switch word := s.word(); word {
		case "basic_block":
		case "prologue_end":
			row.prologueEnd = true
		case "epilogue_begin":
			row.epilogue = true
		case "is_stmt", "isa", "discriminator":
			n, err := s.constant()
			if err != nil {
				return err
			}
			if word == "is_stmt" {
				row.noStatement = n == 0
			}
		case "view":
			now = true
			if c := s.peek(); c >= '0' && c <= '9' || c == '-' {
				if _, err := s.constant(); err != nil {
					return err
				}
				continue
			}
			name, err := s.symbolName()
			if err != nil {
				return err
			}
			if err := a.set(at, name, &asmExpr{}, false); err != nil {
				return err
			}
		default:
			return asmErrorf(at, "unknown operand '%s' of .loc", word)
		}
	}
	if a.debug == nil {
		return nil
	}
	return a.lineIs(row, now)
}

func (a *assembler) directiveIdent(s *asmScanner) *asmError {
	text, err := s.quoted()
	if err != nil {
		return err
	}
	was, sub, previous := a.sec, a.sec.sub, a.previous
	i := slices.IndexFunc(a.sections, func(sec *asmSection) bool { return sec.name == ".comment" })
	if i < 0 {
		i = len(a.sections)
		sec := a.newSection(".comment")
		sec.typ, sec.flags, sec.entsize = elf.SHT_PROGBITS, elf.SHF_MERGE|elf.SHF_STRINGS, 1
		a.sec = sec
		a.emit([]byte{0})
	}
	a.enter(a.sections[i], 0)
	a.emit(append([]byte(text), 0))
	a.sec, a.sec.sub, a.previous = was, sub, previous
	return s.end()
}

// open finds a file of .include or .incbin: here, or in the directory of the source.
func (a *assembler) open(at int, name string) ([]byte, *asmError) {
	data, err := os.ReadFile(name)
	for _, dir := range asmOpts.includeDirs {
		if err == nil || filepath.IsAbs(name) {
			break
		}
		data, err = os.ReadFile(filepath.Join(dir, name))
	}
	if err != nil {
		return nil, asmErrorf(at, "cannot open %s", strings.TrimPrefix(err.Error(), "open "))
	}
	return data, nil
}

func (a *assembler) directiveInclude(s *asmScanner) *asmError {
	at := s.pos
	name, err := s.quoted()
	if err != nil {
		return err
	}
	if err := s.end(); err != nil {
		return err
	}
	if len(a.sources) > maxIncludeDepth {
		return asmErrorf(at, "files are included too deeply")
	}
	data, err := a.open(at, name)
	if err != nil {
		return err
	}
	src, err := newAsmSource(name, string(data), a.format())
	if err != nil {
		return asmErrorf(at, "%s: %s", name, err.msg)
	}
	a.sources = append(a.sources, src)
	return nil
}

func (a *assembler) directiveIncbin(s *asmScanner) *asmError {
	at := s.pos
	name, err := s.quoted()
	if err != nil {
		return err
	}
	skip, count := int64(0), int64(-1)
	if s.accept(',') {
		if s.peek() != ',' {
			if skip, err = s.constant(); err != nil {
				return err
			}
		}
		if s.accept(',') {
			if count, err = s.constant(); err != nil {
				return err
			}
		}
	}
	data, err := a.open(at, name)
	if err != nil {
		return err
	}
	if skip < 0 || skip > int64(len(data)) || count > int64(len(data))-skip {
		return asmErrorf(at, "seek to %d of %s, which has %d bytes", skip+max(count, 0), name, len(data))
	}
	data = data[skip:]
	if count >= 0 {
		data = data[:count]
	}
	a.mark('d')
	a.emit(data)
	return s.end()
}
