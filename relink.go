package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
)

// relink.go: -r, a relocatable link: objects in, one object out.
//
// It has nothing of the link of a program but the resolution of names. That
// link (linker.go) reads an object into four pieces of storage and what it
// needs of the rest, and loses what a later link would ask for: the names and
// flags of the sections, what is not loaded, the visibility of a symbol. So
// this one works on the ELF files themselves. Every section of every input is
// carried, the ones of one name, type and flags after each other; the symbols
// and relocations are renumbered and moved to where their pieces went. A
// relocation is never interpreted: its type and addend pass as they are, and
// only one against a section's own symbol gets the offset of the piece added.
//
// What it does as GNU ld -r does: a global name is one symbol, a strong
// definition over a common symbol over a weak definition over a reference,
// and two strong definitions are an error; common symbols stay common, the
// largest of a name at the strictest alignment; hidden and protected symbols keep their binding (the
// link of the program is what makes them local); mergeable strings are put
// after each other and not merged; an archive member is taken only for a name
// that is undefined and not weak. Archives are searched after all the objects
// and until nothing more is taken, as in the link of a program.
//
// What it refuses, by name, and never carries half: section groups (COMDAT),
// compressed sections, REL, RELR and CREL relocations, more sections than a
// 16-bit index holds, STB_GNU_UNIQUE.

// A relInput is an input of a relocatable link: a file, or the bytes of an
// object that was compiled for it.
type relInput struct {
	name string
	data []byte // nil: read the file
}

// relSection is a section of the output.
type relSection struct {
	name    string
	typ     elf.SectionType
	flags   elf.SectionFlag
	align   uint64
	entsize uint64
	data    []byte // none for SHT_NOBITS
	size    uint64
	relas   []relRela
	// For SHF_LINK_ORDER: the section this one is ordered by.
	linked *relSection

	index  int // in the section header table
	symbol int // of its STT_SECTION symbol
}

// relSym is a symbol of the output.
type relSym struct {
	name    string
	bind    elf.SymBind
	typ     elf.SymType
	other   byte
	section *relSection // the section it is defined in
	special elf.SectionIndex
	value   uint64
	size    uint64

	from  string // the input that defines it
	index int
}

func (s *relSym) defined() bool { return s.section != nil || s.special == elf.SHN_ABS }
func (s *relSym) common() bool  { return s.special == elf.SHN_COMMON }

// relRela is a relocation of the output. sym is nil for one without a symbol,
// and section is set for one against a section's own symbol.
type relRela struct {
	offset  uint64
	typ     uint32
	sym     *relSym
	section *relSection
	addend  int64
}

// relLinker is a relocatable link under way.
type relLinker struct {
	sections []*relSection
	byKey    map[relKey]*relSection
	locals   []*relSym
	globals  []*relSym
	byName   map[string]*relSym
	// .note.gnu.property is kept if every input that has one has the same.
	property     []byte
	propertyKept bool
	propertySec  *elf.SectionHeader
	groups       []*relGroup // of an object that the assembler made
}

// relGroup is a section group: its members are taken or left out together. The
// signature is a symbol of that name, one of the object if it has it.
type relGroup struct {
	name    string
	comdat  bool
	members []*relSection
	sig     *relSym
}

type relKey struct {
	name    string
	typ     elf.SectionType
	flags   elf.SectionFlag
	entsize uint64 // of a mergeable section only
}

const (
	noteGNUStack    = ".note.GNU-stack"
	noteGNUProperty = ".note.gnu.property"
)

// relocatableLink links objects and archives into the relocatable object
// outpath.
func relocatableLink(outpath string, inputs []relInput) error {
	out, err := relocatableBytes(inputs)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outpath, out, 0o644); err != nil {
		return fmt.Errorf("linker: %w", err)
	}
	return nil
}

// relocatableBytes is relocatableLink without the file.
func relocatableBytes(inputs []relInput) ([]byte, error) {
	l := &relLinker{byKey: map[relKey]*relSection{}, byName: map[string]*relSym{}, propertyKept: true}
	type archive struct {
		path    string
		members []arMember
		symMap  map[string]int
		used    []bool
	}
	var archives []*archive
	for _, in := range inputs {
		if in.data == nil && (strings.HasSuffix(in.name, ".a") || isArchiveFile(in.name)) {
			members, symMap, err := archiveRead(in.name)
			if err != nil {
				return nil, err
			}
			archives = append(archives, &archive{in.name, members, symMap, make([]bool, len(members))})
			continue
		}
		data := in.data
		if data == nil {
			var err error
			if data, err = os.ReadFile(in.name); err != nil {
				return nil, fmt.Errorf("linker: %w", err)
			}
		}
		if err := l.add(in.name, data); err != nil {
			return nil, err
		}
	}
	// A member is taken for a name that is undefined and not weak, and what
	// it leaves undefined may take another.
	for taken := true; taken; {
		taken = false
		for i := 0; i < len(l.globals); i++ {
			g := l.globals[i]
			if g.defined() || g.common() || g.bind == elf.STB_WEAK {
				continue
			}
			for _, a := range archives {
				m, ok := a.symMap[g.name]
				if !ok || a.used[m] {
					continue
				}
				a.used[m] = true
				if err := l.add(a.path+"("+a.members[m].name+")", a.members[m].data); err != nil {
					return nil, err
				}
				taken = true
				break
			}
		}
	}
	return l.write()
}

// add takes an object into the link.
func (l *relLinker) add(name string, data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("linker: %s: %w", name, err)
	}
	defer f.Close()
	if f.Type != elf.ET_REL {
		return fmt.Errorf("linker: %s is not an ET_REL object file", name)
	}
	if f.Machine != elf.EM_AARCH64 || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return fmt.Errorf("linker: %s is for another machine (%v, %v, %v)", name, f.Machine, f.Class, f.Data)
	}
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("linker: %s: -r does not carry %s", name, fmt.Sprintf(format, args...))
	}

	// ── sections ──────────────────────────────────────────────────────────
	// Where each section of the input went: its output section and the
	// offset of this piece in it.
	type piece struct {
		out *relSection
		off uint64
	}
	pieces := make([]piece, len(f.Sections))
	var symtab *elf.Section
	for i, sec := range f.Sections {
		switch sec.Type {
		case elf.SHT_NULL, elf.SHT_STRTAB, elf.SHT_RELA:
			continue
		case elf.SHT_SYMTAB:
			if symtab != nil {
				return refuse("a second symbol table (%s)", sec.Name)
			}
			symtab = sec
			continue
		case elf.SHT_GROUP:
			return refuse("section groups (%s): COMDAT", sec.Name)
		case elf.SHT_SYMTAB_SHNDX:
			return refuse("more than %d sections (%s)", int(elf.SHN_LORESERVE)-1, sec.Name)
		case elf.SHT_REL, shtRelr, shtCrel, elf.SHT_DYNAMIC, elf.SHT_DYNSYM, elf.SHT_HASH, elf.SHT_GNU_HASH:
			return refuse("section %s of type %v", sec.Name, sec.Type)
		}
		if sec.Flags&(elf.SHF_COMPRESSED|elf.SHF_GROUP) != 0 {
			return refuse("section %s with flags %v", sec.Name, sec.Flags)
		}
		if sec.Addralign&(sec.Addralign-1) != 0 || sec.Addralign > maxSectionAlign || sec.Size > maxObjectSize {
			return refuse("section %s with alignment %d and size %d", sec.Name, sec.Addralign, sec.Size)
		}
		if sec.Flags&elf.SHF_INFO_LINK != 0 || sec.Link != 0 && sec.Flags&elf.SHF_LINK_ORDER == 0 {
			return refuse("section %s of type %v with sh_link %d and sh_info %d", sec.Name, sec.Type, sec.Link, sec.Info)
		}
		var content []byte
		if sec.Type != elf.SHT_NOBITS {
			if content, err = sec.Data(); err != nil {
				return fmt.Errorf("linker: %s %s: %w", name, sec.Name, err)
			}
		}
		if sec.Name == noteGNUProperty && sec.Type == elf.SHT_NOTE {
			// GNU ld merges these: a feature holds if every input has it.
			// One that all inputs have alike is that; otherwise none is
			// kept, which claims nothing.
			switch {
			case l.propertySec == nil && l.propertyKept && len(l.sections) == 0 && len(l.locals) == 0 && len(l.globals) == 0:
				l.property, l.propertySec = content, &sec.SectionHeader
			case l.propertySec == nil || !bytes.Equal(l.property, content):
				l.propertyKept = false
			}
			continue
		}
		key := relKey{name: sec.Name, typ: sec.Type, flags: sec.Flags}
		if sec.Flags&elf.SHF_MERGE != 0 {
			key.entsize = sec.Entsize
		}
		if sec.Name == noteGNUStack {
			key.flags = 0 // one, executable if any is
		}
		out := l.byKey[key]
		if out == nil {
			out = &relSection{name: sec.Name, typ: sec.Type, flags: sec.Flags, entsize: sec.Entsize}
			l.byKey[key] = out
			l.sections = append(l.sections, out)
		}
		if sec.Name == noteGNUStack {
			out.flags |= sec.Flags
		}
		if out.entsize != sec.Entsize {
			out.entsize = 0
		}
		align := max(sec.Addralign, 1)
		out.align = max(out.align, align)
		off := alignUp64(out.size, align)
		if sec.Type != elf.SHT_NOBITS {
			out.data = append(out.data, make([]byte, off-uint64(len(out.data)))...)
			out.data = append(out.data, content...)
		}
		out.size = off + sec.Size
		if out.size > maxObjectSize {
			return refuse("a section %s of %d bytes", sec.Name, out.size)
		}
		pieces[i] = piece{out, off}
	}
	// An input that has a property note where an earlier one had none, or
	// none where an earlier one had one: nothing holds for all.
	if l.propertySec != nil && f.Section(noteGNUProperty) == nil {
		l.propertyKept = false
	}
	if l.propertySec == nil && f.Section(noteGNUProperty) != nil {
		l.propertyKept = false
	}
	for i, sec := range f.Sections {
		if p := pieces[i]; p.out != nil && sec.Flags&elf.SHF_LINK_ORDER != 0 {
			if int(sec.Link) >= len(pieces) || pieces[sec.Link].out == nil {
				return refuse("section %s, ordered by section %d", sec.Name, sec.Link)
			}
			if p.out.linked != nil && p.out.linked != pieces[sec.Link].out {
				return refuse("sections %s ordered by %s and by %s", sec.Name, p.out.linked.name, pieces[sec.Link].out.name)
			}
			p.out.linked = pieces[sec.Link].out
		}
	}

	// ── symbols ───────────────────────────────────────────────────────────
	// What each symbol of the input is in the output: a symbol, or for a
	// section's own symbol the piece.
	type target struct {
		sym   *relSym
		piece piece
	}
	var targets []target
	if symtab != nil {
		symData, err := symtab.Data()
		if err != nil {
			return fmt.Errorf("linker: %s %s: %w", name, symtab.Name, err)
		}
		if int(symtab.Link) >= len(f.Sections) || f.Sections[symtab.Link].Type != elf.SHT_STRTAB || len(symData)%24 != 0 {
			return fmt.Errorf("linker: %s: %s is damaged", name, symtab.Name)
		}
		strData, err := f.Sections[symtab.Link].Data()
		if err != nil {
			return fmt.Errorf("linker: %s %s: %w", name, f.Sections[symtab.Link].Name, err)
		}
		targets = make([]target, len(symData)/24)
		for i := 1; i < len(targets); i++ {
			raw := symData[i*24:]
			nameOff := binary.LittleEndian.Uint32(raw)
			info, other := raw[4], raw[5]
			shndx := elf.SectionIndex(binary.LittleEndian.Uint16(raw[6:]))
			s := &relSym{
				bind: elf.SymBind(info >> 4), typ: elf.SymType(info & 0xf), other: other,
				value: binary.LittleEndian.Uint64(raw[8:]), size: binary.LittleEndian.Uint64(raw[16:]),
				from: name,
			}
			if uint64(nameOff) >= uint64(len(strData)) {
				return fmt.Errorf("linker: %s: the name of symbol %d is outside its string table", name, i)
			}
			if end := bytes.IndexByte(strData[nameOff:], 0); end >= 0 {
				s.name = string(strData[nameOff : int(nameOff)+end])
			} else {
				return fmt.Errorf("linker: %s: the name of symbol %d does not end", name, i)
			}
			var in piece
			dropped := false
			switch {
			case shndx == elf.SHN_UNDEF:
			case shndx == elf.SHN_ABS, shndx == elf.SHN_COMMON:
				s.special = shndx
			case shndx >= elf.SHN_LORESERVE || int(shndx) >= len(f.Sections):
				return refuse("symbol '%s' with section index %#x", s.name, int(shndx))
			default:
				in = pieces[shndx]
				if in.out == nil {
					dropped = true
				} else {
					s.section = in.out
					s.value += in.off
				}
			}
			switch s.bind {
			case elf.STB_LOCAL:
				switch {
				case s.typ == elf.STT_SECTION:
					// The output section has one symbol for all its pieces.
					targets[i] = target{piece: in}
				case dropped:
					// Of a section that is not carried, as the note above.
				default:
					l.locals = append(l.locals, s)
					targets[i] = target{sym: s}
				}
			case elf.STB_GLOBAL, elf.STB_WEAK:
				if dropped {
					return refuse("symbol '%s' of section %s", s.name, f.Sections[shndx].Name)
				}
				g, err := l.resolve(s)
				if err != nil {
					return err
				}
				targets[i] = target{sym: g}
			default:
				return refuse("symbol '%s' of binding %v", s.name, s.bind)
			}
		}
	}

	// ── relocations ───────────────────────────────────────────────────────
	for _, sec := range f.Sections {
		if sec.Type != elf.SHT_RELA {
			continue
		}
		if int(sec.Info) >= len(pieces) {
			return fmt.Errorf("linker: %s: %s is for section %d", name, sec.Name, sec.Info)
		}
		to := pieces[sec.Info]
		if to.out == nil {
			if sec.Size > 0 && f.Sections[sec.Info].Name != noteGNUProperty {
				return refuse("relocations of section %s (%s)", f.Sections[sec.Info].Name, sec.Name)
			}
			continue
		}
		relaData, err := sec.Data()
		if err != nil {
			return fmt.Errorf("linker: %s %s: %w", name, sec.Name, err)
		}
		if len(relaData)%24 != 0 || symtab == nil || int(sec.Link) >= len(f.Sections) || f.Sections[sec.Link] != symtab {
			return fmt.Errorf("linker: %s: %s is damaged", name, sec.Name)
		}
		for ; len(relaData) >= 24; relaData = relaData[24:] {
			info := binary.LittleEndian.Uint64(relaData[8:])
			r := relRela{
				offset: to.off + binary.LittleEndian.Uint64(relaData),
				typ:    uint32(info),
				addend: int64(binary.LittleEndian.Uint64(relaData[16:])),
			}
			if idx := info >> 32; idx != 0 {
				if idx >= uint64(len(targets)) {
					return fmt.Errorf("linker: %s: %s names symbol %d of %d", name, sec.Name, idx, len(targets))
				}
				switch t := targets[idx]; {
				case t.sym != nil:
					r.sym = t.sym
				case t.piece.out != nil:
					r.section, r.addend = t.piece.out, r.addend+int64(t.piece.off)
				default:
					return refuse("a relocation in %s against a symbol of a section that is not carried", sec.Name)
				}
			}
			to.out.relas = append(to.out.relas, r)
		}
	}
	return nil
}

// resolve makes s, a global or weak symbol of an input, part of the one symbol
// that its name is in the output, and returns that.
func (l *relLinker) resolve(s *relSym) (*relSym, error) {
	g := l.byName[s.name]
	if g == nil {
		l.byName[s.name] = s
		l.globals = append(l.globals, s)
		return s, nil
	}
	visibility := mergeVisibility(g.other, s.other)
	// rank orders what a name can be: the higher one is what the name is.
	rank := func(x *relSym) int {
		switch {
		case x.defined() && x.bind == elf.STB_GLOBAL:
			return 3
		case x.common():
			return 2
		case x.defined():
			return 1
		}
		return 0
	}
	switch gr, sr := rank(g), rank(s); {
	case gr == 3 && sr == 3:
		return nil, fmt.Errorf("linker: multiple definition of '%s' (%s and %s)", s.name, g.from, s.from)
	case gr == 2 && sr == 2:
		// The larger, at the stricter alignment (which is the value).
		g.size, g.value = max(g.size, s.size), max(g.value, s.value)
	case gr == 0 && sr == 0:
		// A reference that is weak everywhere stays weak.
		if s.bind == elf.STB_GLOBAL {
			g.bind = elf.STB_GLOBAL
		}
		if g.typ == elf.STT_NOTYPE {
			g.typ = s.typ
		}
	case sr > gr:
		index := g.index
		*g = *s
		g.index = index
	}
	g.other = g.other&^3 | visibility
	return g, nil
}

// mergeVisibility is the visibility of a name that has those two: the more
// restrictive, which among the ones that are not the default is the smaller
// number (internal, hidden, protected).
func mergeVisibility(a, b byte) byte {
	a, b = a&3, b&3
	switch {
	case a == 0:
		return b
	case b == 0:
		return a
	}
	return min(a, b)
}

// write lays the output out and returns it.
func (l *relLinker) write() ([]byte, error) {
	if l.propertyKept && l.propertySec != nil {
		h := l.propertySec
		l.sections = append(l.sections, &relSection{name: noteGNUProperty, typ: h.Type, flags: h.Flags,
			align: max(h.Addralign, 1), entsize: h.Entsize, data: l.property, size: uint64(len(l.property))})
	}
	// Section headers: the null one, each section with its relocations after
	// it, then the symbols and the two tables of names.
	type header struct {
		elf.Section64
		data []byte
	}
	headers := []header{{}}
	headers = append(headers, make([]header, len(l.groups))...) // before their members
	shstr := []byte{0}
	nameOf := func(table *[]byte, name string) uint32 {
		if name == "" {
			return 0
		}
		off := uint32(len(*table))
		*table = append(append(*table, name...), 0)
		return off
	}
	for _, s := range l.sections {
		s.index = len(headers)
		headers = append(headers, header{})
		if len(s.relas) > 0 {
			headers = append(headers, header{})
		}
	}
	symtabIndex := len(headers)
	if symtabIndex+3 >= int(elf.SHN_LORESERVE) {
		return nil, fmt.Errorf("linker: -r: %d sections are more than an object holds", symtabIndex+3)
	}

	// Symbols: the null one, one for each section, the locals, the globals.
	strtab := []byte{0}
	symtab := make([]byte, 24, 24*(1+len(l.sections)+len(l.locals)+len(l.globals)))
	put := func(name string, info, other byte, shndx uint16, value, size uint64) {
		var raw [24]byte
		binary.LittleEndian.PutUint32(raw[0:], nameOf(&strtab, name))
		raw[4], raw[5] = info, other
		binary.LittleEndian.PutUint16(raw[6:], shndx)
		binary.LittleEndian.PutUint64(raw[8:], value)
		binary.LittleEndian.PutUint64(raw[16:], size)
		symtab = append(symtab, raw[:]...)
	}
	for _, s := range l.sections {
		s.symbol = len(symtab) / 24
		put("", byte(elf.STB_LOCAL)<<4|byte(elf.STT_SECTION), 0, uint16(s.index), 0, 0)
	}
	symbol := func(s *relSym) {
		s.index = len(symtab) / 24
		shndx := uint16(s.special)
		if s.section != nil {
			shndx = uint16(s.section.index)
		}
		put(s.name, byte(s.bind)<<4|byte(s.typ)&0xf, s.other, shndx, s.value, s.size)
	}
	for _, s := range l.locals {
		symbol(s)
	}
	firstGlobal := len(symtab) / 24
	for _, s := range l.globals {
		symbol(s)
	}

	for _, s := range l.sections {
		h := &headers[s.index]
		h.Section64 = elf.Section64{Name: nameOf(&shstr, s.name), Type: uint32(s.typ), Flags: uint64(s.flags),
			Size: s.size, Addralign: s.align, Entsize: s.entsize}
		h.data = s.data
		switch s.typ {
		case elf.SHT_INIT_ARRAY, elf.SHT_FINI_ARRAY, elf.SHT_PREINIT_ARRAY:
			h.Entsize = 8 // pointers, whether or not the inputs said so; as GNU ld
		}
		if s.linked != nil {
			h.Link = uint32(s.linked.index)
		}
		if len(s.relas) == 0 {
			continue
		}
		rela := make([]byte, 0, 24*len(s.relas))
		for _, r := range s.relas {
			var raw [24]byte
			sym := 0
			switch {
			case r.sym != nil:
				sym = r.sym.index
			case r.section != nil:
				sym = r.section.symbol
			}
			binary.LittleEndian.PutUint64(raw[0:], r.offset)
			binary.LittleEndian.PutUint64(raw[8:], uint64(sym)<<32|uint64(r.typ))
			binary.LittleEndian.PutUint64(raw[16:], uint64(r.addend))
			rela = append(rela, raw[:]...)
		}
		headers[s.index+1] = header{elf.Section64{Name: nameOf(&shstr, ".rela"+s.name), Type: uint32(elf.SHT_RELA),
			Flags: uint64(elf.SHF_INFO_LINK), Size: uint64(len(rela)), Link: uint32(symtabIndex), Info: uint32(s.index),
			Addralign: 8, Entsize: 24}, rela}
	}
	for i, g := range l.groups {
		flags := uint32(0)
		if g.comdat {
			flags = 1 // GRP_COMDAT
		}
		data := binary.LittleEndian.AppendUint32(nil, flags)
		for _, s := range g.members {
			data = binary.LittleEndian.AppendUint32(data, uint32(s.index))
			if len(s.relas) > 0 {
				headers[s.index+1].Flags |= uint64(elf.SHF_GROUP)
				data = binary.LittleEndian.AppendUint32(data, uint32(s.index+1))
			}
		}
		headers[i+1] = header{elf.Section64{Name: nameOf(&shstr, ".group"), Type: uint32(elf.SHT_GROUP), Size: uint64(len(data)),
			Link: uint32(symtabIndex), Info: uint32(g.sig.index), Addralign: 4, Entsize: 4}, data}
	}
	headers = append(headers,
		header{elf.Section64{Name: nameOf(&shstr, ".symtab"), Type: uint32(elf.SHT_SYMTAB), Size: uint64(len(symtab)),
			Link: uint32(symtabIndex + 1), Info: uint32(firstGlobal), Addralign: 8, Entsize: 24}, symtab},
		header{elf.Section64{Name: nameOf(&shstr, ".strtab"), Type: uint32(elf.SHT_STRTAB), Size: uint64(len(strtab)), Addralign: 1}, strtab})
	shstrName := nameOf(&shstr, ".shstrtab")
	headers = append(headers,
		header{elf.Section64{Name: shstrName, Type: uint32(elf.SHT_STRTAB), Size: uint64(len(shstr)), Addralign: 1}, shstr})

	// The file: the header, the contents of the sections, the table.
	var out bytes.Buffer
	out.Write(make([]byte, 64))
	for i := range headers[1:] {
		h := &headers[i+1]
		pad := alignUp64(uint64(out.Len()), max(h.Addralign, 1)) - uint64(out.Len())
		out.Write(make([]byte, pad))
		h.Off = uint64(out.Len())
		if elf.SectionType(h.Type) != elf.SHT_NOBITS {
			out.Write(h.data)
		}
	}
	out.Write(make([]byte, alignUp64(uint64(out.Len()), 8)-uint64(out.Len())))
	shoff := uint64(out.Len())
	for _, h := range headers {
		binary.Write(&out, binary.LittleEndian, h.Section64)
	}
	var ident [elf.EI_NIDENT]byte
	copy(ident[:], elf.ELFMAG)
	ident[elf.EI_CLASS], ident[elf.EI_DATA] = byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB)
	ident[elf.EI_VERSION], ident[elf.EI_OSABI] = byte(elf.EV_CURRENT), byte(elf.ELFOSABI_NONE)
	var head bytes.Buffer
	binary.Write(&head, binary.LittleEndian, elf.Header64{
		Ident: ident, Type: uint16(elf.ET_REL), Machine: uint16(elf.EM_AARCH64), Version: uint32(elf.EV_CURRENT),
		Shoff: shoff, Ehsize: 64, Shentsize: 64, Shnum: uint16(len(headers)), Shstrndx: uint16(len(headers) - 1),
	})
	file := out.Bytes()
	copy(file, head.Bytes())
	return file, nil
}
