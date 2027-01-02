// linkchunk.go — layout of custom data sections.
//
// Code that collects pointers or tables from several files relies on the
// linker placing all input sections of one name next to each other, and on
// symbols that mark where the result starts and ends. The C library finds
// constructors and destructors this way.
package main

import (
	"debug/elf"
	"math"
	"slices"
	"strconv"
	"strings"
)

// dataChunk is one custom data section of one input object.
type dataChunk struct {
	section string
	data    []byte
	size    uint64
	align   uint64
	typ     elf.SectionType // if it is one of the machine
	tls     bool            // part of the TLS segment (tls.go), not of an output section
	zero    bool            // occupies no file space: data is empty
	relas   []lnkRela
	off     uint64 // byte offset within the merged data, set by layoutChunks

	// readOnly: the section has no write flag. inRodata: the chunk is placed
	// in the read-only data, and off is an offset there (layoutChunks).
	readOnly, inRodata bool

	// out is the output section in a dynamic link (dynlink.go), where off is
	// the offset within it. relro says that the loader writes addresses to it.
	out   *outSection
	relro bool
}

// machineSection reports whether a section type is one of the machine
// (target.sectionTypes), whose sections are like those of SHT_PROGBITS.
func machineSection(typ elf.SectionType) bool {
	for _, t := range tgt.sectionTypes {
		if t == typ {
			return true
		}
	}
	return false
}

// merged returns the bytes that hold the chunk, the read-only data or the
// data, and the address of the first of them.
func (ch *dataChunk) merged(rodata, data []byte, rodataBase, dataBase uint64) ([]byte, uint64) {
	if ch.inRodata {
		return rodata, rodataBase
	}
	return data, dataBase
}

// chunkGroup is an output section: all chunks of one name, in order.
type chunkGroup struct {
	name       string
	chunks     []*dataChunk
	start, end uint64 // byte offsets within the merged data
	readOnly   bool   // no chunk is writable: the offsets are within the read-only data
}

// chunkOutput returns the output section a section belongs to and its
// priority there. ".init_array.101" runs before ".init_array.65535", and an
// entry without a priority after all that have one.
func chunkOutput(section string) (name string, priority int) {
	for _, a := range pointerArraySections {
		suffix, ok := strings.CutPrefix(section, a.name)
		if ok && suffix == "" {
			return a.name, math.MaxInt
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(suffix, ".")); ok && suffix[0] == '.' && err == nil {
			return a.name, n
		}
	}
	return section, 0
}

// isPointerArray reports whether an output section holds pointers to
// constructors or destructors.
func isPointerArray(output string) bool {
	for _, a := range pointerArraySections {
		if a.name == output {
			return true
		}
	}
	return false
}

// layoutChunks places the chunks of all objects after the first size bytes of
// the merged data, or after the first roSize bytes of the read-only data if
// the output section has no writable input, and returns the output sections
// and the new sizes. Output sections come in order of first appearance;
// within one, chunks are ordered by priority and then by link order.
func layoutChunks(objs []*objFile, roSize, size uint64) ([]*chunkGroup, uint64, uint64) {
	var groups []*chunkGroup
	byName := make(map[string]*chunkGroup)
	for _, obj := range objs {
		for _, ch := range obj.chunks {
			if ch.tls {
				continue
			}
			name, _ := chunkOutput(ch.section)
			g := byName[name]
			if g == nil {
				g = &chunkGroup{name: name, readOnly: true}
				byName[name] = g
				groups = append(groups, g)
			}
			g.chunks = append(g.chunks, ch)
			g.readOnly = g.readOnly && ch.readOnly
		}
	}
	for _, g := range groups {
		size := &size
		if g.readOnly {
			size = &roSize
		}
		slices.SortStableFunc(g.chunks, func(a, b *dataChunk) int {
			_, pa := chunkOutput(a.section)
			_, pb := chunkOutput(b.section)
			switch {
			case pa < pb:
				return -1
			case pa > pb:
				return 1
			}
			return 0
		})
		align := uint64(16)
		for _, ch := range g.chunks {
			align = max(align, ch.align)
		}
		*size = alignUp64(*size, align)
		g.start = *size
		for _, ch := range g.chunks {
			ch.inRodata = g.readOnly
			ch.off = alignUp64(*size, ch.align)
			*size = ch.off + ch.size
		}
		g.end = *size
	}
	return groups, roSize, size
}

// boundaryOffset returns the offset of a symbol that marks the start or end of
// an output section: __init_array_start and the like, and __start_NAME and
// __stop_NAME for a section NAME. The offset is within the read-only data if
// readOnly, else within the merged data. The pointer arrays always have
// boundaries, equal ones if the program has no entries.
func boundaryOffset(sym string, groups []*chunkGroup) (off uint64, readOnly, ok bool) {
	find := func(name string) *chunkGroup {
		for _, g := range groups {
			if g.name == name {
				return g
			}
		}
		return nil
	}
	for _, a := range pointerArraySections {
		which, ok := strings.CutPrefix(sym, "__"+a.name[1:])
		if !ok || which != "_start" && which != "_end" {
			continue
		}
		g := find(a.name)
		switch {
		case g == nil:
			return 0, false, true
		case which == "_start":
			return g.start, g.readOnly, true
		}
		return g.end, g.readOnly, true
	}
	if name, ok := strings.CutPrefix(sym, "__start_"); ok {
		if g := find(name); g != nil {
			return g.start, g.readOnly, true
		}
	}
	if name, ok := strings.CutPrefix(sym, "__stop_"); ok {
		if g := find(name); g != nil {
			return g.end, g.readOnly, true
		}
	}
	return 0, false, false
}

// isCIdent reports whether name is a C identifier, for which the linker defines
// __start_ and __stop_ symbols.
func isCIdent(name string) bool {
	for i := range len(name) {
		if !isLetter(name[i]) && (i == 0 || !isDigit(name[i])) {
			return false
		}
	}
	return name != ""
}

// alignUp64 rounds v up to a multiple of align, a power of two.
func alignUp64(v, align uint64) uint64 { return (v + align - 1) &^ (align - 1) }
