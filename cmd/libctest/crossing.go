package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// gcc's long double is binary128 and that of gaston's musl is double, so in a
// hybrid run a value of that type passed between a test and the library is
// garbage. Which tests pass one is read from the gcc objects of the reference:
// the library functions they refer to that have long double in their
// declaration, and the format strings with an L conversion.

var (
	cComment = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	cppLine  = regexp.MustCompile(`(?m)^\s*#(.*\\\n)*.*$`)
	funcName = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\(`)
	// A printf or scanf conversion of a long double.
	longDoubleFormat = regexp.MustCompile(`%[-+ #0-9.*'$]*L[aefgAEFG]`)
)

// longDoubleFuncs lists the functions declared with long double, as a result or
// a parameter, in the headers under includeDir.
func longDoubleFuncs(includeDir string) (map[string]bool, error) {
	headers, err := filepath.Glob(filepath.Join(includeDir, "*.h"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, h := range headers {
		data, err := os.ReadFile(h)
		if err != nil {
			return nil, err
		}
		declaredLongDouble(string(data), out)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no long double declaration under %s", includeDir)
	}
	return out, nil
}

func declaredLongDouble(header string, out map[string]bool) {
	text := cppLine.ReplaceAllString(cComment.ReplaceAllString(header, " "), "")
	for _, decl := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '{' || r == '}' }) {
		if !strings.Contains(decl, "long double") || strings.Contains(decl, "typedef") {
			continue
		}
		if m := funcName.FindStringSubmatch(decl); m != nil {
			out[m[1]] = true
		}
	}
}

// relObject is what the analysis needs of one relocatable object.
type relObject struct {
	syms     []elf.Symbol               // index 0 is the null symbol
	sections []*elf.Section             // of the file
	relocs   map[elf.SectionIndex][]rel // by the section they apply to
	data     map[elf.SectionIndex][]byte
}

type rel struct {
	off    uint64
	sym    int
	addend int64
}

func readRelObject(path string) (*relObject, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	o := &relObject{syms: append([]elf.Symbol{{}}, syms...), sections: f.Sections,
		relocs: map[elf.SectionIndex][]rel{}, data: map[elf.SectionIndex][]byte{}}
	for i, s := range f.Sections {
		if s.Type == elf.SHT_PROGBITS && s.Flags&elf.SHF_ALLOC != 0 {
			d, err := s.Data()
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", path, s.Name, err)
			}
			o.data[elf.SectionIndex(i)] = d
		}
		if s.Type != elf.SHT_RELA || int(s.Info) >= len(f.Sections) || f.Sections[s.Info].Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		d, err := s.Data()
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", path, s.Name, err)
		}
		relas := make([]elf.Rela64, len(d)/24)
		if err := binary.Read(bytes.NewReader(d), binary.LittleEndian, relas); err != nil {
			return nil, err
		}
		for _, r := range relas {
			o.relocs[elf.SectionIndex(s.Info)] = append(o.relocs[elf.SectionIndex(s.Info)],
				rel{off: r.Off, sym: int(elf.R_SYM64(r.Info)), addend: r.Addend})
		}
	}
	o.sizeFunctions()
	return o, nil
}

// sizeFunctions gives a function without a size, as gaston writes them, the
// extent up to the next symbol of its section.
func (o *relObject) sizeFunctions() {
	for i := range o.syms {
		s := &o.syms[i]
		if elf.ST_TYPE(s.Info) != elf.STT_FUNC || s.Size > 0 || s.Section == elf.SHN_UNDEF || int(s.Section) >= len(o.sections) {
			continue
		}
		end := o.sections[s.Section].Size
		for _, next := range o.syms {
			if next.Section == s.Section && next.Value > s.Value && next.Value < end && elf.ST_TYPE(next.Info) == elf.STT_FUNC {
				end = next.Value
			}
		}
		if end > s.Value {
			s.Size = end - s.Value
		}
	}
}

// extent is the part of a section that a definition occupies.
type extent struct {
	obj    *relObject
	sec    elf.SectionIndex
	lo, hi uint64
}

// around is the sized symbol covering an offset, or the whole section.
func (o *relObject) around(sec elf.SectionIndex, off uint64) extent {
	for _, s := range o.syms {
		if s.Section == sec && s.Size > 0 && off >= s.Value && off < s.Value+s.Size {
			return extent{o, sec, s.Value, s.Value + s.Size}
		}
	}
	return extent{o, sec, 0, ^uint64(0)}
}

func cString(b []byte, at int64) string {
	if at < 0 || at >= int64(len(b)) {
		return ""
	}
	s, _, _ := bytes.Cut(b[at:], []byte{0})
	return string(s)
}

// localBranches lists where the b and bl instructions of an extent leave it
// without a relocation: the assembler resolves calls of static functions.
func (o *relObject) localBranches(e extent) []uint64 {
	if o.sections[e.sec].Flags&elf.SHF_EXECINSTR == 0 {
		return nil
	}
	relocated := map[uint64]bool{}
	for _, r := range o.relocs[e.sec] {
		relocated[r.off] = true
	}
	code := o.data[e.sec]
	var out []uint64
	for at := e.lo; at < e.hi && at+4 <= uint64(len(code)); at += 4 {
		insn := binary.LittleEndian.Uint32(code[at:])
		if insn&0x7c000000 != 0x14000000 || relocated[at] {
			continue
		}
		// imm26, signed, in instructions.
		to := at + uint64(int64(int32(insn<<6)>>4))
		if to < e.lo || to >= e.hi {
			out = append(out, to)
		}
	}
	return out
}

// crossings says how a program made of the given objects passes a long double
// to or from the library: in what the program's own objects can reach, and in
// what that refers to of the helpers, function by function.
func crossings(program []*relObject, helpers []*relObject, library map[string]bool) []string {
	defined := map[string]extent{}
	for _, h := range helpers {
		for _, s := range h.syms {
			if elf.ST_BIND(s.Info) != elf.STB_LOCAL && s.Section != elf.SHN_UNDEF && s.Name != "" && int(s.Section) < len(h.sections) {
				defined[s.Name] = extent{h, s.Section, s.Value, s.Value + max(s.Size, 1)}
			}
		}
	}
	found := map[string]bool{}
	var work []extent
	seen := map[extent]bool{}
	visit := func(e extent) {
		if !seen[e] {
			seen[e] = true
			work = append(work, e)
		}
	}
	// gcc -O0 keeps static functions that nothing calls, such as those of
	// mtest.h, so the program too is walked from what can be reached: its
	// global definitions and whatever its data points to.
	for _, p := range program {
		for _, s := range p.syms {
			if elf.ST_BIND(s.Info) != elf.STB_LOCAL && s.Section != elf.SHN_UNDEF && int(s.Section) < len(p.sections) {
				visit(extent{p, s.Section, s.Value, s.Value + max(s.Size, 1)})
			}
		}
		for sec := range p.relocs {
			// The unwind tables point to every function, called or not.
			if p.sections[sec].Flags&elf.SHF_EXECINSTR == 0 && p.sections[sec].Name != ".eh_frame" {
				visit(extent{p, sec, 0, ^uint64(0)})
			}
		}
	}
	for len(work) > 0 {
		e := work[0]
		work = work[1:]
		for _, to := range e.obj.localBranches(e) {
			visit(e.obj.around(e.sec, to))
		}
		for _, r := range e.obj.relocs[e.sec] {
			if r.off < e.lo || r.off >= e.hi || r.sym >= len(e.obj.syms) {
				continue
			}
			s := e.obj.syms[r.sym]
			switch {
			case s.Section == elf.SHN_UNDEF:
				if h, ok := defined[s.Name]; ok {
					visit(h)
				} else if library[s.Name] {
					found[s.Name] = true
				}
			case int(s.Section) < len(e.obj.sections):
				// A definition of this object: a string, or more to follow.
				at := int64(s.Value) + r.addend
				data := e.obj.data[s.Section]
				if e.obj.sections[s.Section].Flags&elf.SHF_EXECINSTR == 0 {
					if m := longDoubleFormat.FindString(cString(data, at)); m != "" {
						found["format "+m] = true
					}
				}
				if elf.ST_TYPE(s.Info) == elf.STT_SECTION {
					visit(e.obj.around(s.Section, uint64(max(at, 0))))
				} else {
					visit(extent{e.obj, s.Section, s.Value, s.Value + max(s.Size, 1)})
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}
