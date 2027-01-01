// macldsyms.go — the linker for macOS writes what a program says of its
// symbols (GAST-154).
//
// dyld needs none of it to start a program: the words that it sets name
// their symbols themselves (macldfixup.go). It is for what looks at a
// program afterwards:
//
//   - The symbol table (LC_SYMTAB) is for nm, a debugger and a crash report:
//     the symbols that a file has for itself, then those that the program
//     defines for all, then those that it takes from libraries, each group
//     counted by LC_DYSYMTAB and the last two sorted by name. A symbol of a
//     library has the number of its library.
//   - The table of indirect symbols says, for each stub and each entry of
//     the table of addresses, the symbol that it is for.
//   - The exports (LC_DYLD_EXPORTS_TRIE) are what dlsym and a plug-in find
//     in the program: its symbols that are not hidden, as a trie of their
//     names (maclddylib.go says how one is read).
//   - The starts of the functions (LC_FUNCTION_STARTS), each as the distance
//     from the one before, tell a debugger where a function begins that has
//     no symbol left.
package main

import (
	"cmp"
	"encoding/binary"
	"slices"
	"strings"
)

const (
	machoIndirectLocal         = 0x80000000 // INDIRECT_SYMBOL_LOCAL: the entry is for no symbol of a library
	machoIndirectAbs           = 0x40000000
	machoReferencedDynamically = 0x10 // n_desc: strip keeps the symbol
	machoExportKindAbsolute    = 0x02
)

// macSymtab is the parts of __LINKEDIT that are about symbols.
type macSymtab struct {
	table, names, indirect, exports, starts []byte
	locals, defined, undefined              uint32
}

// macPrivateLabel reports whether a symbol is one that an assembler or a
// compiler made for the linker and that no program has: l_.str3, ltmp0.
func macPrivateLabel(name string) bool {
	return strings.HasPrefix(name, "l") || strings.HasPrefix(name, "L")
}

// sectionNumber is the number of the section that a symbol of o is in. A
// section that is empty is not written, and a symbol of it is at the start
// of what follows.
func (im *macImage) sectionNumber(o *macOutSection) uint8 {
	if o.index != 0 {
		return uint8(o.index)
	}
	for _, s := range im.secs {
		if s.addr >= o.addr {
			return uint8(s.index)
		}
	}
	return uint8(len(im.secs))
}

type macSymEntry struct {
	name       string
	typ, sect  uint8
	desc       uint16
	value      uint64
	exportFlag uint64
}

func (im *macImage) symbols() (*macSymtab, error) {
	// entry is the symbol table's entry of a definition.
	entry := func(s *macSymbol) (macSymEntry, bool, error) {
		e := macSymEntry{name: s.name}
		addr, abs, err := im.addrOf(macRef{sym: s})
		if err != nil {
			return e, false, err
		}
		e.value = addr
		switch {
		case abs:
			e.typ, e.exportFlag = machoNAbs, machoExportKindAbsolute
		case s.kind == macCommon:
			e.typ, e.sect = machoNSect, im.sectionNumber(im.commons)
		default:
			e.typ, e.sect = machoNSect, im.sectionNumber(s.sect.out)
			if s.sect.kind() == machoSecTLVVariables {
				e.exportFlag = machoExportKindTLV
			}
		}
		if s.weakDef {
			e.desc |= machoWeakDef
			e.exportFlag |= machoExportWeakDef
		}
		return e, true, nil
	}

	var locals, defined, undefined []macSymEntry
	starts := map[uint64]bool{}
	for _, obj := range im.link.objects {
		for _, s := range obj.syms {
			if s.name == "" || s.kind == macUndefined || s.kind == macCommon {
				continue
			}
			if s.global() {
				if g := im.link.globals[s.name]; g == nil || g.def != s {
					// Another file's definition is the one: a weak function
					// that a file defines too is in the program without a
					// name, and in no list.
					continue
				}
			}
			if s.kind == macDefined {
				if s.sect.out == nil || s.sect.debug() {
					continue
				}
				// A function, for the list of where they start.
				o := s.sect.out
				if o.seg == "__TEXT" && o.flags&machoSecCode == machoSecCode && o.kind() == machoSecRegular &&
					!s.altEntry && !macPrivateLabel(s.name) {
					starts[o.addr+s.sect.outOff+s.value] = true
				}
			}
			// A symbol that files share and that is not exported is the
			// file's own from here on: a hidden one, and one that the
			// lists of the command keep in.
			if im.opts.strip || im.opts.discardAll || macPrivateLabel(s.name) || im.exported(s) {
				continue
			}
			e, ok, err := entry(s)
			if err != nil {
				return nil, err
			}
			if ok {
				if s.global() {
					e.typ |= machoNPExt
				}
				locals = append(locals, e)
			}
		}
	}

	// The start of the program is a symbol that every program has, and
	// that strip leaves. A library and a plug-in have none.
	var exports []macSymEntry
	if im.opts.kind == macProgramFile {
		defined = append(defined, macSymEntry{name: "__mh_execute_header", typ: machoNSect | machoNExt, sect: 1,
			desc: machoReferencedDynamically, value: machoImageBase})
		exports = append(exports, defined[0])
	}
	for _, name := range im.link.names {
		g := im.link.globals[name]
		switch {
		case g.def != nil && g.def.kind == macCommon && !im.exported(g.def):
			// A tentative definition that is hidden, or that a list
			// keeps in: a symbol of the file's own. (The others of
			// those were found above, in their object files; this one
			// has its place from the link, not from a file.)
			if im.opts.strip || im.opts.discardAll {
				continue
			}
			e, _, err := entry(g.def)
			if err != nil {
				return nil, err
			}
			e.typ |= machoNPExt
			locals = append(locals, e)
		case g.def != nil && im.exported(g.def):
			if g.def.kind == macDefined && g.def.sect.out == nil {
				continue
			}
			e, _, err := entry(g.def)
			if err != nil {
				return nil, err
			}
			e.typ |= machoNExt
			exports = append(exports, e)
			if !im.opts.strip {
				defined = append(defined, e)
			}
		case g.lib != nil || g.lookup:
			e := macSymEntry{name: name, typ: machoNUndf | machoNExt, desc: uint16(im.ordinal(g)) << 8}
			if g.weakImport {
				e.desc |= machoWeakRef
			}
			undefined = append(undefined, e)
		}
	}
	byName := func(a, b macSymEntry) int { return cmp.Compare(a.name, b.name) }
	slices.SortFunc(defined, byName)
	slices.SortFunc(undefined, byName)
	slices.SortFunc(exports, byName)

	st := &macSymtab{locals: uint32(len(locals)), defined: uint32(len(defined)), undefined: uint32(len(undefined))}
	names := macBytes{' ', 0} // 0 as the place of a name says that there is none
	var table macBytes
	number := map[string]uint32{}
	for _, group := range [][]macSymEntry{locals, defined, undefined} {
		for _, e := range group {
			if e.typ == machoNUndf|machoNExt {
				number[e.name] = uint32(len(table) / machoNlistLen)
			}
			table.u32(uint32(len(names)))
			table = append(table, e.typ, e.sect)
			table = binary.LittleEndian.AppendUint16(table, e.desc)
			table.u64(e.value)
			names = append(append(names, e.name...), 0)
		}
	}
	names.pad(8)
	st.table, st.names = table, names

	// The indirect symbols: of the stubs, then of the tables of addresses.
	var indirect macBytes
	for _, t := range []*macSlots{&im.stubs, &im.got, &im.tlvPtrs} {
		if t.sec == nil {
			continue
		}
		t.sec.reserved1 = uint32(len(indirect) / 4)
		for _, ref := range t.refs {
			switch {
			case ref.imported():
				indirect.u32(number[ref.g.name])
			case ref.sym != nil && ref.sym.kind == macAbsolute:
				indirect.u32(machoIndirectLocal | machoIndirectAbs)
			default:
				indirect.u32(machoIndirectLocal)
			}
		}
	}
	st.indirect = indirect

	// Where the functions start.
	addrs := make([]uint64, 0, len(starts))
	for a := range starts {
		addrs = append(addrs, a)
	}
	slices.Sort(addrs)
	var fs macBytes
	last := im.base
	for _, a := range addrs {
		fs.uleb(a - last)
		last = a
	}
	fs = append(fs, 0)
	fs.pad(8)
	st.starts = fs

	// The exports.
	var words []string
	var says [][]byte
	for _, e := range exports {
		var info macBytes
		info.uleb(e.exportFlag)
		if e.exportFlag&machoExportKindMask == machoExportKindAbsolute {
			info.uleb(e.value)
		} else {
			info.uleb(e.value - im.base)
		}
		words, says = append(words, e.name), append(says, info)
	}
	// A file that exports nothing has no trie: one of a root alone is
	// none that tools read.
	if len(words) > 0 {
		st.exports = macTrie(words, says)
	}
	return st, nil
}

// macTrieNode is a node of the trie of exports.
type macTrieNode struct {
	says   []byte // of the symbol whose name ends here
	edges  []macTrieEdge
	offset int
}

type macTrieEdge struct {
	label string
	child *macTrieNode
}

// macTrie writes the trie of the names words, which are sorted and all
// different; says[i] is what the node of words[i] says.
func macTrie(words []string, says [][]byte) []byte {
	var nodes []*macTrieNode
	var build func(words []string, says [][]byte) *macTrieNode
	build = func(words []string, says [][]byte) *macTrieNode {
		n := &macTrieNode{}
		nodes = append(nodes, n)
		i := 0
		if len(words) > 0 && words[0] == "" {
			n.says, i = says[0], 1
		}
		for i < len(words) {
			// The names that begin with the same byte, and what they
			// all begin with: sorted, it is what the first and the
			// last have in common.
			j := i + 1
			for j < len(words) && words[j][0] == words[i][0] {
				j++
			}
			first, last := words[i], words[j-1]
			p := 0
			for p < len(first) && p < len(last) && first[p] == last[p] {
				p++
			}
			rest := make([]string, j-i)
			for k := range rest {
				rest[k] = words[i+k][p:]
			}
			n.edges = append(n.edges, macTrieEdge{label: first[:p], child: build(rest, says[i:j])})
			i = j
		}
		return n
	}
	build(words, says)

	ulebLen := func(v int) int {
		n := 1
		for v >>= 7; v != 0; v >>= 7 {
			n++
		}
		return n
	}
	// Where a node is depends on the sizes of those before it, and those
	// on where their children are: until nothing moves.
	for moved := true; moved; {
		moved = false
		at := 0
		for _, n := range nodes {
			if n.offset != at {
				n.offset, moved = at, true
			}
			at += ulebLen(len(n.says)) + len(n.says) + 1
			for _, e := range n.edges {
				at += len(e.label) + 1 + ulebLen(e.child.offset)
			}
		}
	}
	var b macBytes
	for _, n := range nodes {
		b.uleb(uint64(len(n.says)))
		b = append(b, n.says...)
		b = append(b, byte(len(n.edges)))
		for _, e := range n.edges {
			b = append(append(b, e.label...), 0)
			b.uleb(uint64(e.child.offset))
		}
	}
	b.pad(8)
	return b
}
