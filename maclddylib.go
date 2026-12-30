// maclddylib.go — the linker for macOS reads a library that is a file
// (GAST-153).
//
// The system's libraries are described by .tbd files (macldtbd.go). A
// library that a program's own build made is a Mach-O file, and says the
// same three things itself: its install name (LC_ID_DYLIB), the libraries
// that it hands on (LC_REEXPORT_DYLIB), and what it exports.
//
// The exports are a trie, in the part of the file that only the linker and
// dyld read: from the root, each edge adds some bytes to a name, and a node
// where a name ends says what the symbol is.
//
//	node:   uleb128  the size of what the node says of a symbol, 0 for none
//	        if not 0: uleb128 flags; then, by the flags,
//	                  the address, or the library and name that it is handed on from
//	        1 byte   how many edges
//	        for each: the bytes of the edge, a zero, uleb128 where its node is
//
// A file that has no trie (one that an old linker wrote) has the same in its
// symbol table.
package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
)

const (
	machoTypeDylib     = 6
	machoTypeBundle    = 8
	machoTypeDylibStub = 9

	machoLCIDDylib          = 0xd
	machoLCReexportDylib    = 0x8000001f
	machoLCDyldInfo         = 0x22
	machoLCDyldInfoOnly     = 0x80000022
	machoLCDyldExportsTrie  = 0x80000033
	machoExportKindMask     = 0x03
	machoExportKindTLV      = 0x01
	machoExportWeakDef      = 0x04
	machoExportReexport     = 0x08
	machoExportStubResolver = 0x10

	machoFatMagic   = 0xcafebabe // big-endian
	machoFatMagic64 = 0xcafebabf
)

// machoSlice is the part for arm64 of a file that has one part for each of
// several machines ("fat", "universal"), and the file itself if it is of
// one machine.
func machoSlice(data []byte) ([]byte, error) {
	if len(data) < 8 {
		return data, nil
	}
	magic := binary.BigEndian.Uint32(data)
	if magic != machoFatMagic && magic != machoFatMagic64 {
		return data, nil
	}
	n, entry := uint64(binary.BigEndian.Uint32(data[4:])), uint64(20)
	if magic == machoFatMagic64 {
		entry = 32
	}
	if n > 64 || 8+n*entry > uint64(len(data)) {
		return nil, fmt.Errorf("is not a file for several machines, though it begins as one")
	}
	for i := uint64(0); i < n; i++ {
		e := data[8+i*entry:]
		cpu, sub := binary.BigEndian.Uint32(e), binary.BigEndian.Uint32(e[4:])&machoCPUSubtypeMask
		off, size := uint64(binary.BigEndian.Uint32(e[8:])), uint64(binary.BigEndian.Uint32(e[12:]))
		if magic == machoFatMagic64 {
			off, size = binary.BigEndian.Uint64(e[8:]), binary.BigEndian.Uint64(e[16:])
		}
		if cpu != machoCPUArm64 || sub == machoCPUSubtypeArm64e {
			continue
		}
		if off > uint64(len(data)) || size > uint64(len(data))-off {
			return nil, fmt.Errorf("its part for arm64 ends after the file does")
		}
		return data[off : off+size], nil
	}
	return nil, fmt.Errorf("has no part for arm64")
}

// loadMacDylib reads the library at path.
func loadMacDylib(path string) (*macLibrary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	lib, err := parseMacDylib(path, data)
	if err != nil {
		return nil, fmt.Errorf("linker: %s: %w", path, err)
	}
	return lib, nil
}

// loadMacLoader reads the program at path, which loads the plug-in that is
// being linked: what the program exports is what the plug-in finds in it.
func loadMacLoader(path string) (*macLibrary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	lib, err := parseMacImage(path, data, true)
	if err != nil {
		return nil, fmt.Errorf("linker: -bundle_loader %s: %w", path, err)
	}
	return lib, nil
}

// parseMacDylib reads a library from its bytes.
func parseMacDylib(path string, data []byte) (*macLibrary, error) {
	return parseMacImage(path, data, false)
}

// parseMacImage reads what a library says of itself, or with loader what a
// program does that loads a plug-in.
func parseMacImage(path string, data []byte, loader bool) (*macLibrary, error) {
	data, err := machoSlice(data)
	if err != nil {
		return nil, err
	}
	if why := notMachO(data); why != "" {
		return nil, fmt.Errorf("%s", why)
	}
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	switch {
	case uint32(f.Cpu) != machoCPUArm64:
		return nil, fmt.Errorf("is for %v, not for arm64", f.Cpu)
	case loader && f.Type != machoTypeExecute:
		return nil, fmt.Errorf("is not a program (its type is %v), and a plug-in is loaded by one", f.Type)
	case loader:
	case f.Type == machoTypeBundle:
		return nil, fmt.Errorf("is a bundle, which a program loads when it runs and is not linked with")
	case f.Type != machoTypeDylib && f.Type != machoTypeDylibStub:
		return nil, fmt.Errorf("is not a library (its type is %v)", f.Type)
	}
	// One for other systems only is described, and an error when a link
	// needs it.
	forMacOS, another := machoSystems(f)
	lib := &macLibrary{path: path, exports: map[string]macExport{}, forMacOS: forMacOS || another == "", loader: loader}
	var trie []byte
	hasTrie := false
	part := func(off, size uint32) ([]byte, error) {
		if uint64(off)+uint64(size) > uint64(len(data)) {
			return nil, fmt.Errorf("the list of exports ends after the file does")
		}
		return data[off : off+size], nil
	}
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) < 8 {
			continue
		}
		u32 := func(at int) uint32 {
			if at+4 > len(raw) {
				return 0
			}
			return binary.LittleEndian.Uint32(raw[at:])
		}
		name := func() string {
			// The name is in the command, at the offset that its first
			// field says.
			at := u32(8)
			if at == 0 || uint64(at) >= uint64(len(raw)) {
				return ""
			}
			s := raw[at:]
			if i := bytes.IndexByte(s, 0); i >= 0 {
				s = s[:i]
			}
			return string(s)
		}
		switch u32(0) {
		case machoLCIDDylib:
			lib.installName, lib.currentVersion, lib.compatVersion = name(), u32(16), u32(20)
		case machoLCReexportDylib:
			lib.reexportNames = append(lib.reexportNames, name())
		case machoLCDyldInfo, machoLCDyldInfoOnly:
			if u32(44) != 0 {
				if trie, err = part(u32(40), u32(44)); err != nil {
					return nil, err
				}
				hasTrie = true
			}
		case machoLCDyldExportsTrie:
			if u32(12) != 0 {
				if trie, err = part(u32(8), u32(12)); err != nil {
					return nil, err
				}
				hasTrie = true
			}
		}
	}
	if loader {
		// A program has no install name. The plug-in names it by a number
		// of its own, and this is for messages.
		lib.installName, lib.reexportNames = path, nil
		if !lib.forMacOS {
			return nil, fmt.Errorf("the program is not for macOS on arm64")
		}
	}
	if lib.installName == "" {
		return nil, fmt.Errorf("is a library without an install name")
	}
	if hasTrie {
		if err := lib.readExportTrie(trie); err != nil {
			return nil, err
		}
		return lib, nil
	}
	// Without a trie: the symbols that other files see.
	syms, err := machoSymtab(f, data)
	if err != nil {
		return nil, err
	}
	for _, s := range syms {
		if s.Type&machoNStab != 0 || s.Type&machoNExt == 0 || s.Type&machoNPExt != 0 || s.Type&machoNTypeMask == machoNUndf {
			continue
		}
		var flags macExport
		if s.Desc&machoWeakDef != 0 {
			flags |= macExportWeak
		}
		if n := int(s.Sect); n >= 1 && n <= len(f.Sections) && f.Sections[n-1].Flags&machoSecTypeMask == machoSecTLVVariables {
			flags |= macExportTLV
		}
		lib.exports[s.Name] |= flags
	}
	return lib, nil
}

// readExportTrie adds the symbols of the trie of exports to the library.
func (lib *macLibrary) readExportTrie(trie []byte) error {
	bad := fmt.Errorf("the list of exports is damaged")
	uleb := func(at int) (uint64, int, bool) {
		var v uint64
		for shift := uint(0); at < len(trie) && shift < 64; shift += 7 {
			b := trie[at]
			at++
			v |= uint64(b&0x7f) << shift
			if b&0x80 == 0 {
				return v, at, true
			}
		}
		return 0, at, false
	}
	// Each node is reached once in a trie that is one. A file that says
	// otherwise would be walked without end.
	seen := make([]bool, len(trie))
	type todo struct {
		at   int
		name []byte
	}
	work := []todo{{0, nil}}
	for len(work) > 0 {
		n := work[len(work)-1]
		work = work[:len(work)-1]
		if n.at >= len(trie) || seen[n.at] || len(n.name) > 1<<16 {
			return bad
		}
		seen[n.at] = true
		size, at, ok := uleb(n.at)
		if !ok || size > uint64(len(trie)-at) {
			return bad
		}
		children := at + int(size)
		if size != 0 {
			flags, _, ok := uleb(at)
			if !ok {
				return bad
			}
			var e macExport
			if flags&machoExportWeakDef != 0 {
				e |= macExportWeak
			}
			if flags&machoExportKindMask == machoExportKindTLV {
				e |= macExportTLV
			}
			lib.exports[string(n.name)] |= e
		}
		if children >= len(trie) {
			return bad
		}
		count := int(trie[children])
		at = children + 1
		for i := 0; i < count; i++ {
			end := bytes.IndexByte(trie[min(at, len(trie)):], 0)
			if end < 0 {
				return bad
			}
			edge := trie[at : at+end]
			child, next, ok := uleb(at + end + 1)
			if !ok || child >= uint64(len(trie)) {
				return bad
			}
			work = append(work, todo{int(child), append(append([]byte{}, n.name...), edge...)})
			at = next
		}
	}
	return nil
}
