// macldar.go — archives of object files for macOS (GAST-153).
//
// An archive on a Mac is BSD's, not GNU's. arfmt.go describes what the two
// share: the magic and the header of 60 bytes before each member. They
// differ in three things.
//
//   - A name. GNU's ends in "/", and a long one is in a table of names. Here
//     the header says "#1/20", and the 20 bytes after the header are the
//     name, with zeros after it if it is shorter; the size in the header
//     counts them.
//
//   - The table of symbols. GNU's is the member "/", big-endian. Here it is
//     the member "__.SYMDEF" (or "__.SYMDEF SORTED"), little-endian:
//
//     4 bytes   the size of what follows, 8 for each symbol
//     for each  4 bytes: where its name is in the names;
//     4 bytes: where the header of its member is in the file
//     4 bytes   the size of the names
//     the names, each with a zero after it
//
//   - Alignment. Each member's bytes begin at a multiple of 8, so that the
//     linker can map an object file where it lies: the name is padded for
//     that, and the member, with "\n".
//
// The linker of a Mac takes no archive without the table. gaston's linker
// does not read it: it reads the members and sees what each defines, as its
// linker for Linux does, and so links an archive whose table is missing or
// old. gaston writes the table (-ar) for the linker of the Mac.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// macArchive is an archive of a link for macOS.
type macArchive struct {
	path    string
	members []*macMember
	// defs says for a symbol the first member that defines it.
	defs map[string]*macMember
}

// macMember is one member of an archive.
type macMember struct {
	name string
	obj  *macObject // nil for a member that is no object file of macOS
	err  error      // why it is none
	used bool       // the link has taken it
}

// loadMacArchive reads the archive at path and what its members define. A
// member that is no object file for macOS defines nothing; the linker says
// so if that leaves a symbol undefined (macldresolve.go).
func loadMacArchive(path string) (*macArchive, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	return parseMacArchive(path, data)
}

func parseMacArchive(path string, data []byte) (*macArchive, error) {
	data, err := machoSlice(data)
	if err != nil {
		return nil, fmt.Errorf("linker: %s: %w", path, err)
	}
	members, err := archiveMembersOf(path, data)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	ar := &macArchive{path: path, defs: map[string]*macMember{}}
	for _, m := range members {
		mem := &macMember{name: m.name}
		mem.obj, mem.err = parseMacObject(m.name, path, m.data)
		ar.members = append(ar.members, mem)
		if mem.obj == nil {
			continue
		}
		for _, s := range mem.obj.syms {
			// What a member is taken for: a definition that other
			// files see. A tentative one is not among them, as it is
			// not in the table that ranlib writes.
			if s.kind != macDefined && s.kind != macAbsolute || !s.global() || s.name == "" {
				continue
			}
			if _, ok := ar.defs[s.name]; !ok {
				ar.defs[s.name] = mem
			}
		}
	}
	return ar, nil
}

// macArchiveCreate writes the object files of macOS in members as an archive
// at outpath, with its table of symbols.
func macArchiveCreate(outpath string, members []arMember) error {
	type entry struct {
		name   string
		member int
	}
	var syms []entry
	for i, m := range members {
		if strings.ContainsAny(m.name, "\n\x00") {
			return fmt.Errorf("archive: member name %q contains a newline", m.name)
		}
		obj, err := parseMacObject(m.name, "", m.data)
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		for _, s := range obj.syms {
			if (s.kind == macDefined || s.kind == macAbsolute) && s.global() && s.name != "" {
				syms = append(syms, entry{s.name, i})
			}
		}
	}

	// A member: its header, its name, its bytes, each part to 8 bytes.
	pad8 := func(n int) int { return (n + 7) &^ 7 }
	// The name takes what Apple's ar gives it: its length to 8 bytes, and
	// the 4 that bring the header of 60 to a multiple of 8. Its ar lists
	// the table as a member if the name of the table is of another length.
	nameLen := func(name string) int { return pad8(len(name)) + 4 }
	memberLen := func(m arMember) int { return arHdrLen + nameLen(m.name) + pad8(len(m.data)) }

	var names []byte
	nameAt := make([]uint32, len(syms))
	for i, s := range syms {
		nameAt[i] = uint32(len(names))
		names = append(names, s.name...)
		names = append(names, 0)
	}
	for len(names)%8 != 0 {
		names = append(names, 0)
	}
	const tocName = "__.SYMDEF"
	toc := make([]byte, 0, 8+8*len(syms)+len(names))
	tocLen := 4 + 8*len(syms) + 4 + len(names)
	memberAt := make([]uint32, len(members))
	off := len(arFileMagic) + arHdrLen + nameLen(tocName) + pad8(tocLen)
	for i, m := range members {
		if off > 1<<32-1 {
			return fmt.Errorf("archive: %s: larger than 4 GB", outpath)
		}
		memberAt[i] = uint32(off)
		off += memberLen(m)
	}
	toc = binary.LittleEndian.AppendUint32(toc, uint32(8*len(syms)))
	for i, s := range syms {
		toc = binary.LittleEndian.AppendUint32(toc, nameAt[i])
		toc = binary.LittleEndian.AppendUint32(toc, memberAt[s.member])
	}
	toc = binary.LittleEndian.AppendUint32(toc, uint32(len(names)))
	toc = append(toc, names...)

	var f bytes.Buffer
	write := func(name string, data []byte) {
		n := nameLen(name)
		var hdr [arHdrLen]byte
		copy(hdr[0:16], arPadRight("#1/"+strconv.Itoa(n), 16))
		copy(hdr[16:28], arPadRight("0", 12))     // mtime
		copy(hdr[28:34], arPadRight("0", 6))      // uid
		copy(hdr[34:40], arPadRight("0", 6))      // gid
		copy(hdr[40:48], arPadRight("100644", 8)) // mode
		copy(hdr[48:58], arPadRight(strconv.Itoa(n+pad8(len(data))), 10))
		copy(hdr[58:60], arEndMagic)
		f.Write(hdr[:])
		f.WriteString(name)
		f.Write(make([]byte, n-len(name)))
		f.Write(data)
		f.Write(bytes.Repeat([]byte{'\n'}, pad8(len(data))-len(data)))
	}
	f.WriteString(arFileMagic)
	write(tocName, toc)
	for _, m := range members {
		write(m.name, m.data)
	}
	if err := os.WriteFile(outpath, f.Bytes(), 0o644); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	return nil
}
