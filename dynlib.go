package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dynlib.go: shared libraries as inputs of a link. Of one the linker needs what
// it is called, which libraries it needs itself, and its dynamic symbols with
// their versions.

// sharedLib is a shared library that a link reads.
type sharedLib struct {
	path     string
	name     string // for DT_NEEDED
	needed   []string
	runpath  []string
	defs     map[string]*libSym // by name, "name@VERSION" for one that is not the default
	undef    map[string]bool    // names it refers to and does not define; true if weakly
	order    []*libSym          // the definitions in the order of the file
	asNeeded bool               // DT_NEEDED only if something of it is used
	used     bool
	indirect bool // not of the command: another library needs it
}

// libSym is a definition in a shared library.
type libSym struct {
	lib     *sharedLib
	name    string
	version string // "" for none
	value   uint64
	size    uint64
	shndx   uint16
	typ     elf.SymType
	bind    elf.SymBind
	align   uint64 // of the object, as far as its section and its address say
}

func (s *libSym) isFunc() bool { return s.typ == elf.STT_FUNC || s.typ == elf.STT_GNU_IFUNC }

// isSharedLib reports whether a file is a shared library, by its header.
func isSharedLib(path string) bool { return elfFileType(path) == elf.ET_DYN }

func isRegular(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// elfFileType is the type in the header of an ELF file, and ET_NONE for any
// other file.
func elfFileType(path string) elf.Type {
	f, err := os.Open(path)
	if err != nil {
		return elf.ET_NONE
	}
	defer f.Close()
	var h [18]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[:4]) != elf.ELFMAG || h[elf.EI_DATA] != byte(elf.ELFDATA2LSB) {
		return elf.ET_NONE
	}
	return elf.Type(binary.LittleEndian.Uint16(h[16:]))
}

// Of the version sections: the bits of an entry of .gnu.version.
const (
	versymHidden = 0x8000
	versymLocal  = 0
	versymGlobal = 1
)

// loadSharedLib reads a shared library. name is what it is called if it does
// not say so itself.
func loadSharedLib(path, name string) (*sharedLib, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("linker: open %s: %w", path, err)
	}
	defer f.Close()
	if f.Machine != elf.EM_AARCH64 || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return nil, fmt.Errorf("linker: %s is for another machine (%v, %v, %v)", path, f.Machine, f.Class, f.Data)
	}
	lib := &sharedLib{path: path, name: name, defs: map[string]*libSym{}, undef: map[string]bool{}}
	bad := func(what string, err error) error {
		if err == nil {
			err = fmt.Errorf("malformed")
		}
		return fmt.Errorf("linker: %s: %s: %w", path, what, err)
	}
	for tag, to := range map[elf.DynTag]*[]string{elf.DT_NEEDED: &lib.needed, elf.DT_RUNPATH: &lib.runpath, elf.DT_RPATH: &lib.runpath} {
		list, err := f.DynString(tag)
		if err != nil {
			return nil, bad(".dynamic", err)
		}
		for _, s := range list {
			if tag == elf.DT_NEEDED {
				*to = append(*to, s)
			} else {
				*to = append(*to, strings.Split(s, ":")...)
			}
		}
	}
	if so, err := f.DynString(elf.DT_SONAME); err == nil && len(so) > 0 && so[0] != "" {
		lib.name = so[0]
	}

	section := func(typ elf.SectionType) (*elf.Section, []byte, error) {
		s := f.SectionByType(typ)
		if s == nil {
			return nil, nil, nil
		}
		data, err := s.Data()
		if err != nil {
			err = bad(s.Name, err)
		}
		return s, data, err
	}
	symSec, syms, err := section(elf.SHT_DYNSYM)
	if err != nil {
		return nil, err
	}
	if symSec == nil {
		return nil, bad("the section headers", fmt.Errorf("no dynamic symbols"))
	}
	if int(symSec.Link) >= len(f.Sections) || len(syms)%24 != 0 {
		return nil, bad(symSec.Name, nil)
	}
	strs, err := f.Sections[symSec.Link].Data()
	if err != nil {
		return nil, bad(".dynstr", err)
	}
	str := func(off uint32) string {
		if uint64(off) >= uint64(len(strs)) {
			return ""
		}
		s, _, _ := bytes.Cut(strs[off:], []byte{0})
		return string(s)
	}
	_, versym, err := section(elf.SHT_GNU_VERSYM)
	if err != nil {
		return nil, err
	}
	_, verdef, err := section(elf.SHT_GNU_VERDEF)
	if err != nil {
		return nil, err
	}
	versions := map[uint16]string{} // of the definitions, by index
	for at := 0; at+20 <= len(verdef); {
		rec := verdef[at:]
		flags, ndx := binary.LittleEndian.Uint16(rec[2:]), binary.LittleEndian.Uint16(rec[4:])
		aux, next := binary.LittleEndian.Uint32(rec[12:]), binary.LittleEndian.Uint32(rec[16:])
		if uint64(aux)+4 > uint64(len(rec)) {
			return nil, bad(".gnu.version_d", nil)
		}
		if flags&1 == 0 { // VER_FLG_BASE names the library itself
			versions[ndx&^versymHidden] = str(binary.LittleEndian.Uint32(rec[aux:]))
		}
		if next == 0 {
			break
		}
		at += int(next)
	}

	for i := 1; i*24 < len(syms); i++ {
		raw := syms[i*24:]
		s := &libSym{
			lib: lib, name: str(binary.LittleEndian.Uint32(raw)),
			bind: elf.SymBind(raw[4] >> 4), typ: elf.SymType(raw[4] & 15),
			shndx: binary.LittleEndian.Uint16(raw[6:]),
			value: binary.LittleEndian.Uint64(raw[8:]), size: binary.LittleEndian.Uint64(raw[16:]), align: 1,
		}
		if s.bind == elf.STB_LOCAL || s.name == "" || s.typ == elf.STT_SECTION || s.typ == elf.STT_FILE {
			continue
		}
		if s.shndx == uint16(elf.SHN_UNDEF) {
			weak, seen := lib.undef[s.name]
			lib.undef[s.name] = s.bind == elf.STB_WEAK && (weak || !seen)
			continue
		}
		if v := elf.SymVis(raw[5] & 3); v == elf.STV_HIDDEN || v == elf.STV_INTERNAL {
			continue
		}
		key := s.name
		if 2*i+2 <= len(versym) {
			v := binary.LittleEndian.Uint16(versym[2*i:])
			if v == versymLocal {
				continue
			}
			s.version = versions[v&^versymHidden]
			if v&versymHidden != 0 {
				key = s.name + "@" + s.version
			}
		}
		if int(s.shndx) < len(f.Sections) {
			// The strictest alignment that the section has and the address keeps.
			s.align = max(f.Sections[s.shndx].Addralign, 1)
			for s.align > 1 && s.value%s.align != 0 {
				s.align /= 2
			}
		}
		if lib.defs[key] == nil {
			lib.defs[key] = s
		}
		lib.order = append(lib.order, s)
	}
	for name := range lib.undef {
		if lib.defs[name] != nil {
			delete(lib.undef, name)
		}
	}
	return lib, nil
}

// aliases returns the other names of the object that s is: a program that has
// a copy of the object has it under all of them.
func (s *libSym) aliases() []*libSym {
	var out []*libSym
	for _, other := range s.lib.order {
		if other != s && other.name != s.name && other.shndx == s.shndx && other.value == s.value && other.typ == s.typ &&
			s.lib.defs[other.name] == other {
			out = append(out, other)
		}
	}
	return out
}

// needLibs loads the libraries that those of the command need themselves,
// where they are found: what is undefined in one may be defined in another.
// complete says that all were found.
func needLibs(libs []*sharedLib, dirs []string) (all []*sharedLib, complete bool) {
	have := map[string]bool{}
	for _, l := range libs {
		have[l.name] = true
	}
	all, complete = slices.Clone(libs), true
	for i := 0; i < len(all); i++ {
		l := all[i]
		origin := filepath.Dir(l.path)
		search := slices.Concat(dirs, l.runpath, []string{origin})
		for _, name := range l.needed {
			if have[name] {
				continue
			}
			have[name] = true
			found := false
			for _, dir := range search {
				dir = strings.NewReplacer("$ORIGIN", origin, "${ORIGIN}", origin).Replace(dir)
				path := filepath.Join(dir, name)
				if !isSharedLib(path) {
					continue
				}
				if dep, err := loadSharedLib(path, name); err == nil {
					dep.indirect = true
					all, found = append(all, dep), true
					break
				}
			}
			complete = complete && found
		}
	}
	return all, complete
}
