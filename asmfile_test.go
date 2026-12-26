package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// objectText describes an object, so that two that say the same have the same
// text: the sections in their order with contents, relocations and what the
// mapping symbols say of each word, and the symbols, sorted. A section is named
// by its number too, as names repeat.
func objectText(data []byte) ([]string, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var symtab *elf.Section
	var out []string
	name := map[int]string{} // of the sections that are compared
	count := map[string]int{}
	for i, s := range f.Sections {
		switch {
		case s.Type == elf.SHT_SYMTAB:
			symtab = s
		case s.Type == elf.SHT_RELA || s.Type == elf.SHT_STRTAB || s.Type == elf.SHT_NULL:
		default:
			count[s.Name]++
			name[i] = fmt.Sprintf("%s/%d", s.Name, count[s.Name])
		}
	}
	if symtab == nil {
		return nil, fmt.Errorf("no symbol table")
	}
	raw, err := symtab.Data()
	if err != nil {
		return nil, err
	}
	strs, err := f.Sections[symtab.Link].Data()
	if err != nil {
		return nil, err
	}
	type symbol struct {
		text, name string
		shndx      int
		value      uint64
		mapping    bool
	}
	place := func(shndx int) string {
		if n, ok := name[shndx]; ok {
			return n
		}
		return elf.SectionIndex(shndx).String()
	}
	syms := make([]symbol, len(raw)/24)
	for i := range syms {
		r := raw[24*i:]
		n, _, _ := strings.Cut(string(strs[binary.LittleEndian.Uint32(r):]), "\x00")
		s := symbol{name: n, shndx: int(binary.LittleEndian.Uint16(r[6:])), value: binary.LittleEndian.Uint64(r[8:])}
		bind, typ := elf.SymBind(r[4]>>4), elf.SymType(r[4]&15)
		s.mapping = len(n) >= 2 && n[0] == '$' && (n[1] == 'x' || n[1] == 'd') && typ == elf.STT_NOTYPE && bind == elf.STB_LOCAL
		s.text = fmt.Sprintf("%s %s+%#x %v %v other %#x size %d", n, place(s.shndx), s.value, bind, typ, r[5], binary.LittleEndian.Uint64(r[16:]))
		if typ == elf.STT_SECTION {
			s.text = "section " + place(s.shndx)
		}
		syms[i] = s
	}
	for i, s := range f.Sections {
		if name[i] == "" {
			continue
		}
		link := ""
		if s.Flags&elf.SHF_LINK_ORDER != 0 {
			link = " by " + place(int(s.Link))
		}
		entsize := s.Entsize
		out = append(out, fmt.Sprintf("section %s %v %v align %d entsize %d size %d%s", name[i], s.Type, s.Flags, s.Addralign, entsize, s.Size, link))
		if s.Type == elf.SHT_NOBITS {
			continue
		}
		content, err := s.Data()
		if err != nil {
			return nil, err
		}
		if s.Type == elf.SHT_GROUP {
			line := fmt.Sprintf("  signature %s flags %d:", syms[s.Info].text, binary.LittleEndian.Uint32(content))
			for j := 4; j+4 <= len(content); j += 4 {
				if n, ok := name[int(binary.LittleEndian.Uint32(content[j:]))]; ok {
					line += " " + n
				}
			}
			out = append(out, line)
			continue
		}
		// The state of each byte: instructions or data.
		var marks []symbol
		for _, m := range syms {
			if m.mapping && m.shndx == i {
				marks = append(marks, m)
			}
		}
		slices.SortStableFunc(marks, func(a, b symbol) int { return cmp.Compare(a.value, b.value) })
		state := byte('-')
		code := s.Flags&elf.SHF_EXECINSTR != 0
		for off := 0; off < len(content); off += 4 {
			for len(marks) > 0 && marks[0].value <= uint64(off)+3 && marks[0].value < s.Size {
				state, marks = marks[0].name[1], marks[1:]
			}
			if !code {
				state = '-'
			}
			out = append(out, fmt.Sprintf("  %s %#x: %x %c", name[i], off, content[off:min(off+4, len(content))], state))
		}
	}
	for _, s := range f.Sections {
		if s.Type != elf.SHT_RELA {
			continue
		}
		content, err := s.Data()
		if err != nil {
			return nil, err
		}
		for ; len(content) >= 24; content = content[24:] {
			info := binary.LittleEndian.Uint64(content[8:])
			sym := syms[info>>32]
			out = append(out, fmt.Sprintf("reloc %s+%#x %v %s %+d", place(int(s.Info)), binary.LittleEndian.Uint64(content), elf.R_AARCH64(info&0xffffffff),
				sym.text, int64(binary.LittleEndian.Uint64(content[16:]))))
		}
	}
	var names []string
	for i, s := range syms {
		if i > 0 && !s.mapping && !strings.HasPrefix(s.text, "section ") {
			names = append(names, "symbol "+s.text)
		}
	}
	slices.Sort(names)
	return append(out, names...), nil
}

// compareObjects returns the first differences between two objects.
func compareObjects(want, got []byte) string {
	a, err := objectText(want)
	if err != nil {
		return err.Error()
	}
	b, err := objectText(got)
	if err != nil {
		return err.Error()
	}
	inA, inB := map[string]bool{}, map[string]bool{}
	for _, l := range a {
		inA[l] = true
	}
	for _, l := range b {
		inB[l] = true
	}
	var out strings.Builder
	n := 0
	for _, l := range a {
		if !inB[l] {
			if n++; n <= 8 {
				out.WriteString("\n- " + l)
			}
		}
	}
	m := 0
	for _, l := range b {
		if !inA[l] {
			if m++; m <= 8 {
				out.WriteString("\n+ " + l)
			}
		}
	}
	if n+m == 0 && !slices.Equal(a, b) {
		return "the order differs"
	}
	return out.String()
}

// assembleBoth assembles the text with the host's assembler and with gaston
// and returns how the objects differ.
func assembleBoth(t *testing.T, name string, text []byte, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	src, obj := filepath.Join(dir, "a.s"), filepath.Join(dir, "a.o")
	if err := os.WriteFile(src, text, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("as", append(args, "-o", obj, src)...).CombinedOutput(); err != nil {
		return "as: " + string(out)
	}
	want, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	s, bad := newAsmSource(name, string(text))
	if bad != nil {
		return bad.msg
	}
	got, messages := assembleObject(s)
	if got == nil {
		return messages
	}
	return compareObjects(want, got)
}

// TestAsmFiles compares the objects of the files in testdata/as. Those in
// $GASTON_ASM_FILES, a pattern, are compared as well.
func TestAsmFiles(t *testing.T) {
	requireAssembler(t)
	files, _ := filepath.Glob("testdata/as/*.s")
	more, _ := filepath.Glob(os.Getenv("GASTON_ASM_FILES"))
	files = append(files, more...)
	if len(files) == 0 {
		t.Fatal("no files")
	}
	limit := make(chan bool, 4)
	var wait sync.WaitGroup
	for _, file := range files {
		wait.Add(1)
		go func() {
			defer wait.Done()
			limit <- true
			defer func() { <-limit }()
			text, err := os.ReadFile(file)
			if err != nil {
				t.Error(err)
				return
			}
			if diff := assembleBoth(t, file, text); diff != "" {
				t.Errorf("%s: %s", file, diff)
			}
		}()
	}
	wait.Wait()
}
