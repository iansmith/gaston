package main

import (
	"cmp"
	"debug/elf"
	"fmt"
	"os"
	"slices"
	"strings"
)

// linkmap.go: the file of -Wl,-Map=file, which says where each symbol of the
// program is and which input it came from. The format is gaston's own, not GNU
// ld's: two lines that start with '#', then one line per global or weak symbol,
// in the order of the addresses (and of the names at one address):
//
//	address size symbol file
//
// The address and the size are 16 hexadecimal digits after 0x; the size is the
// symbol's in its object file. The file is an object as it was named, a member
// of an archive as archive(member), or (linker) for what the linker itself
// supplies, whose size is 0. Symbols that are local to a file are not listed.

const linkerSupplied = "(linker)"

// mapLine is one symbol of a link map.
type mapLine struct {
	addr, size uint64
	name, from string
}

// writeLinkMap writes the map of objs, whose symbols are at symVA. realDef and
// weakDef name the object that won each name, as the layout decided it.
func writeLinkMap(path string, objs []*objFile, symVA map[string]uint64, realDef, weakDef map[string]*objFile) error {
	from := func(obj *objFile) string {
		if obj.archive != "" {
			return obj.archive + "(" + obj.path + ")"
		}
		return obj.path
	}
	var lines []mapLine
	listed := map[string]bool{}
	add := func(name, file string, size uint64) {
		if va, ok := symVA[name]; ok && !listed[name] {
			listed[name] = true
			lines = append(lines, mapLine{va, size, name, file})
		}
	}
	// Definitions in a section first, then tentative ones, which lose to them.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if sym.name == "" || sym.secName == "" || sym.secName == "COMMON" {
				continue
			}
			if sym.binding == elf.STB_GLOBAL && realDef[sym.name] == obj ||
				sym.binding == elf.STB_WEAK && weakDef[sym.name] == obj {
				add(sym.name, from(obj), sym.size)
			}
		}
	}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if sym.secName == "COMMON" && sym.binding == elf.STB_GLOBAL {
				add(sym.name, from(obj), sym.size)
			}
		}
	}
	// What is referred to and no input defines is the linker's.
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isUndefRef(sym) {
				add(sym.name, linkerSupplied, 0)
			}
		}
	}
	add(muslEntry, linkerSupplied, 0)
	slices.SortFunc(lines, func(a, b mapLine) int {
		return cmp.Or(cmp.Compare(a.addr, b.addr), cmp.Compare(a.name, b.name))
	})
	var b strings.Builder
	b.WriteString("# gaston link map\n# address            size               symbol file\n")
	for _, l := range lines {
		fmt.Fprintf(&b, "0x%016x 0x%016x %s %s\n", l.addr, l.size, l.name, l.from)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o666); err != nil {
		return fmt.Errorf("linker: link map: %w", err)
	}
	return nil
}
