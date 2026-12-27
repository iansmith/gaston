package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// primsExportEnv names a directory to write the linker-emitted routines of musl
// mode into, one relocatable object per routine. cmd/libctest sets it, so that
// programs linked by GNU ld get gaston's own routines, and only those they
// refer to, as with gaston's linker.
const primsExportEnv = "GASTON_EXPORT_PRIMS"

// TestExportMuslPrims writes the objects and checks that each defines the
// symbols of its routine.
func TestExportMuslPrims(t *testing.T) {
	dir := os.Getenv(primsExportEnv)
	if dir == "" {
		dir = t.TempDir()
	}
	for _, p := range muslPrims {
		obj, err := muslPrimObject(p)
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		f, err := elf.NewFile(bytes.NewReader(obj))
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		syms, err := f.Symbols()
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		defined := map[string]bool{}
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF {
				defined[s.Name] = true
			}
		}
		for _, name := range p.routine().symbols() {
			if !defined[name] {
				t.Errorf("%s: object does not define %s", p.name, name)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, p.name+".o"), obj, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// muslPrimObject puts one routine into an ET_REL object. A branch to a label
// the routine does not define becomes a relocation.
func muslPrimObject(p muslPrim) ([]byte, error) {
	cb := newCodeBuilder(nil)
	cb.defineLabel(p.name)
	for _, alias := range p.aliases {
		cb.defineLabel(alias)
	}
	p.emit(cb)

	strtab := []byte{0}
	str := func(s string) uint32 {
		off := uint32(len(strtab))
		strtab = append(append(strtab, s...), 0)
		return off
	}
	const textSec = 1
	syms := []elf.Sym64{{}}
	global := elf.ST_INFO(elf.STB_GLOBAL, elf.STT_FUNC)
	for _, name := range p.routine().symbols() {
		at, ok := cb.labels[name]
		if !ok {
			return nil, fmt.Errorf("label %s is not defined", name)
		}
		syms = append(syms, elf.Sym64{Name: str(name), Info: global, Shndx: textSec, Value: uint64(at) * 4})
	}

	var relas []elf.Rela64
	externs := map[string]int{}
	local := cb.fixups[:0]
	for _, fx := range cb.fixups {
		if _, ok := cb.labels[fx.label]; ok {
			local = append(local, fx)
			continue
		}
		var rtype elf.R_AARCH64
		switch fx.kind {
		case fixB:
			rtype = elf.R_AARCH64_JUMP26
		case fixBL:
			rtype = elf.R_AARCH64_CALL26
		case fixBcond, fixCBZ, fixCBNZ:
			rtype = elf.R_AARCH64_CONDBR19
		default:
			return nil, fmt.Errorf("reference to %s of kind %d", fx.label, fx.kind)
		}
		i, ok := externs[fx.label]
		if !ok {
			i = len(syms)
			externs[fx.label] = i
			syms = append(syms, elf.Sym64{Name: str(fx.label), Info: elf.ST_INFO(elf.STB_GLOBAL, elf.STT_NOTYPE)})
		}
		relas = append(relas, elf.Rela64{Off: uint64(fx.at) * 4, Info: elf.R_INFO(uint32(i), uint32(rtype))})
	}
	cb.fixups = local
	if err := cb.applyFixups(); err != nil {
		return nil, err
	}

	shstrtab := []byte{0}
	var body bytes.Buffer
	body.Write(make([]byte, 64)) // header, written last
	sections := []elf.Section64{{}}
	add := func(name string, sh elf.Section64, data any) {
		for body.Len()%8 != 0 {
			body.WriteByte(0)
		}
		sh.Name = uint32(len(shstrtab))
		shstrtab = append(append(shstrtab, name...), 0)
		sh.Off = uint64(body.Len())
		if data != nil {
			binary.Write(&body, binary.LittleEndian, data)
		}
		sh.Size = uint64(body.Len()) - sh.Off
		sections = append(sections, sh)
	}
	const symtabSec, strtabSec = 3, 4
	add(".text", elf.Section64{Type: uint32(elf.SHT_PROGBITS), Flags: uint64(elf.SHF_ALLOC | elf.SHF_EXECINSTR), Addralign: 4}, cb.instrs)
	add(".rela.text", elf.Section64{Type: uint32(elf.SHT_RELA), Flags: uint64(elf.SHF_INFO_LINK), Link: symtabSec, Info: textSec, Addralign: 8, Entsize: 24}, relas)
	add(".symtab", elf.Section64{Type: uint32(elf.SHT_SYMTAB), Link: strtabSec, Info: 1, Addralign: 8, Entsize: 24}, syms)
	add(".strtab", elf.Section64{Type: uint32(elf.SHT_STRTAB), Addralign: 1}, strtab)
	add(".note.GNU-stack", elf.Section64{Type: uint32(elf.SHT_PROGBITS), Addralign: 1}, nil)
	// The names include this section's own, so add it before writing them.
	shstrndx := len(sections)
	name := uint32(len(shstrtab))
	shstrtab = append(shstrtab, ".shstrtab\x00"...)
	sections = append(sections, elf.Section64{Name: name, Type: uint32(elf.SHT_STRTAB), Off: uint64(body.Len()), Size: uint64(len(shstrtab)), Addralign: 1})
	body.Write(shstrtab)
	for body.Len()%8 != 0 {
		body.WriteByte(0)
	}
	header := elf.Header64{
		Type: uint16(elf.ET_REL), Machine: uint16(elf.EM_AARCH64), Version: uint32(elf.EV_CURRENT),
		Shoff: uint64(body.Len()), Ehsize: 64, Shentsize: 64, Shnum: uint16(len(sections)), Shstrndx: uint16(shstrndx),
	}
	copy(header.Ident[:], elf.ELFMAG)
	header.Ident[elf.EI_CLASS], header.Ident[elf.EI_DATA], header.Ident[elf.EI_VERSION] =
		byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)
	binary.Write(&body, binary.LittleEndian, sections)
	out := body.Bytes()
	var hdr bytes.Buffer
	binary.Write(&hdr, binary.LittleEndian, header)
	copy(out, hdr.Bytes())
	return out, nil
}
