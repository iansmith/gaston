// arfmt.go — GNU ar archive reader and writer for gaston.
//
// Supports the standard Unix ar format used by GNU binutils:
//
//	"!<arch>\n"                    — 8-byte magic
//	ar_hdr (60 bytes per member):
//	  ar_name[16]   space-padded name; "/" = symbol index; "//" = long name table;
//	                "name/" = a member with a name of up to 15 bytes;
//	                "/offset" = a longer one, at that offset of the table
//	  ar_date[12]   mtime as decimal ASCII
//	  ar_uid[6]     owner UID
//	  ar_gid[6]     owner GID
//	  ar_mode[8]    octal file mode
//	  ar_size[10]   member size in decimal ASCII
//	  ar_fmag[2]    "`\n"
//	member data     padded to even byte boundary
//
// The first member (name "/") is the symbol index.  Its data is:
//
//	4-byte big-endian symbol count N
//	N × 4-byte big-endian file offsets (to the ar_hdr of the defining member)
//	N null-terminated symbol names (concatenated)
//
// The long name table follows it, present if any name is longer than 15 bytes.
// Each entry ends in "/\n". This is GNU ar's format.
//
// Usage:
//
//	gaston -ar -o libfoo.a a.o b.o …   — build archive
//	gaston -link -o prog main.o libfoo.a — link with lazy extraction
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const arFileMagic = "!<arch>\n"
const arHdrLen = 60
const arEndMagic = "`\n"

// arMember is one member extracted from an ar archive.
type arMember struct {
	name string // original filename (without trailing "/")
	data []byte // raw content (the .o file bytes)
}

// arPadRight returns a space-padded []byte slice of length n.
func arPadRight(s string, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	copy(b, s)
	return b
}

// archiveCreate builds a GNU ar archive at outpath from the given .o files.
// A symbol index member ("/") is written first so the linker can lazy-link.
func archiveCreate(outpath string, objpaths []string) error {
	// Load all members.
	members := make([]arMember, len(objpaths))
	machO := 0
	for i, p := range objpaths {
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("archive: read %s: %w", p, err)
		}
		members[i] = arMember{name: filepath.Base(p), data: data}
		if notMachO(data) == "" {
			machO++
		}
	}
	// Object files of macOS make an archive as the ar of a Mac writes one
	// (macldar.go): its linker reads no other.
	switch {
	case machO == len(members) && machO > 0:
		return macArchiveCreate(outpath, members)
	case machO > 0:
		return fmt.Errorf("archive: %s: object files of macOS and others in one archive", outpath)
	}

	// A name that does not fit the header, with its "/", goes into the long
	// name table, and the header holds its offset there.
	var longNames []byte
	nameFields := make([]string, len(members))
	for i, m := range members {
		switch {
		case strings.Contains(m.name, "\n"):
			return fmt.Errorf("archive: member name %q contains a newline", m.name)
		case len(m.name) < 16:
			nameFields[i] = m.name + "/"
		default:
			nameFields[i] = "/" + strconv.Itoa(len(longNames))
			longNames = append(longNames, m.name+"/\n"...)
		}
	}
	if len(longNames)%2 != 0 {
		longNames = append(longNames, '\n') // counted in the size, as GNU ar does
	}

	// Extract global defined symbols from each member for the index.
	type symEntry struct {
		sym       string
		memberIdx int
	}
	var allSyms []symEntry
	for i, m := range members {
		obj, err := loadObjFromBytes(m.name, m.data)
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		for _, sym := range obj.syms {
			// Weak symbols are indexed too, so members exporting only weak
			// definitions are pullable (see isLinkableDef).
			if isLinkableDef(sym) {
				allSyms = append(allSyms, symEntry{sym.name, i})
			}
		}
	}

	// Build the symbol index payload:
	//   4 bytes BE count, N×4 bytes BE member offsets, null-terminated names.
	var namesBlob []byte
	for _, s := range allSyms {
		namesBlob = append(namesBlob, []byte(s.sym)...)
		namesBlob = append(namesBlob, 0)
	}
	symIdxSize := 4 + len(allSyms)*4 + len(namesBlob)
	symIdxPadded := symIdxSize
	if symIdxPadded%2 != 0 {
		symIdxPadded++
	}

	// Compute byte offset of each regular member's ar_hdr within the archive:
	//   8 (magic) + arHdrLen (symidx hdr) + symIdxPadded
	//   + the long name table, if any + sum of previous members.
	memberFileOff := make([]uint32, len(members))
	off := uint32(8 + arHdrLen + symIdxPadded)
	if len(longNames) > 0 {
		off += uint32(arHdrLen + len(longNames))
	}
	for i, m := range members {
		memberFileOff[i] = off
		dataPadded := uint32(len(m.data))
		if dataPadded%2 != 0 {
			dataPadded++
		}
		off += uint32(arHdrLen) + dataPadded
	}

	// Build symbol index data.
	symIdxData := make([]byte, symIdxSize)
	binary.BigEndian.PutUint32(symIdxData[0:4], uint32(len(allSyms)))
	for i, s := range allSyms {
		binary.BigEndian.PutUint32(symIdxData[4+i*4:], memberFileOff[s.memberIdx])
	}
	copy(symIdxData[4+len(allSyms)*4:], namesBlob)

	var f bytes.Buffer
	writeHdr := func(name string, size int) {
		var hdr [arHdrLen]byte
		copy(hdr[0:16], arPadRight(name, 16))
		copy(hdr[16:28], arPadRight("0", 12))  // mtime
		copy(hdr[28:34], arPadRight("0", 6))   // uid
		copy(hdr[34:40], arPadRight("0", 6))   // gid
		copy(hdr[40:48], arPadRight("644", 8)) // mode
		copy(hdr[48:58], arPadRight(strconv.Itoa(size), 10))
		copy(hdr[58:60], arEndMagic)
		f.Write(hdr[:])
	}

	// Magic header.
	f.Write([]byte(arFileMagic))

	// Symbol index member.
	writeHdr("/", symIdxSize)
	f.Write(symIdxData)
	if symIdxSize%2 != 0 {
		f.Write([]byte{0})
	}

	// The long name table's header has only a name and a size.
	if len(longNames) > 0 {
		f.Write(arPadRight("//", 48))
		f.Write(arPadRight(strconv.Itoa(len(longNames)), 10))
		f.WriteString(arEndMagic)
		f.Write(longNames)
	}

	// Regular members.
	for i, m := range members {
		writeHdr(nameFields[i], len(m.data))
		f.Write(m.data)
		if len(m.data)%2 != 0 {
			f.WriteByte('\n')
		}
	}

	if err := os.WriteFile(outpath, f.Bytes(), 0644); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	return nil
}

// isArchiveFile reports whether the file at path begins as an ar archive does.
// The name does not say: Kbuild's built-in.o of a directory that has no objects
// is an archive without members, and GNU ld takes an archive under any name.
func isArchiveFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	magic := make([]byte, len(arFileMagic))
	_, err = io.ReadFull(f, magic)
	return err == nil && string(magic) == arFileMagic
}

// archiveMembers reads the members of the archive at path. It takes the two
// ways of writing a member's name: GNU's, and the one of BSD and macOS, where
// a name that does not fit the header is "#1/" and its length there, and
// stands before the member's bytes. The tables of symbols of both are left
// out: who links builds the table from the members.
func archiveMembers(path string) ([]arMember, error) {
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, fmt.Errorf("archive: read %s: %w", path, readErr)
	}
	return archiveMembersOf(path, data)
}

// archiveMembersOf is archiveMembers for an archive that is read.
func archiveMembersOf(path string, data []byte) (members []arMember, err error) {
	if len(data) < 8 || string(data[:8]) != arFileMagic {
		return nil, fmt.Errorf("archive: %s: not an ar archive", path)
	}

	off := 8
	var longNames string

	for off < len(data) {
		if off+arHdrLen > len(data) {
			return nil, fmt.Errorf("archive: %s: truncated member at offset %d", path, off)
		}
		// Parse ar_hdr.
		nameField := strings.TrimRight(string(data[off:off+16]), " ")
		sizeStr := strings.TrimRight(string(data[off+48:off+58]), " ")
		size, sizeErr := strconv.Atoi(sizeStr)
		if sizeErr != nil || string(data[off+58:off+60]) != arEndMagic {
			return nil, fmt.Errorf("archive: %s: bad member header at offset %d", path, off)
		}
		if size < 0 || off+arHdrLen+size > len(data) {
			return nil, fmt.Errorf("archive: %s: truncated member at offset %d", path, off)
		}

		memberData := data[off+arHdrLen : off+arHdrLen+size]
		off += arHdrLen + size
		if size%2 != 0 {
			off++ // padding byte
		}

		switch nameField {
		case "/", "/SYM64/":
			// Symbol index — skip (we rebuild from member scans below).
			continue
		case "//":
			longNames = string(memberData)
			continue
		}

		// Strip trailing "/" from GNU-style member names.
		cleanName := strings.TrimSuffix(nameField, "/")
		if n, err := strconv.Atoi(strings.TrimPrefix(nameField, "/")); err == nil && nameField[0] == '/' {
			// "/123": the name is at this offset of the long name table.
			if n < 0 || n >= len(longNames) {
				return nil, fmt.Errorf("archive: %s: bad member name %s", path, nameField)
			}
			cleanName, _, _ = strings.Cut(longNames[n:], "/\n")
		}
		if rest, ok := strings.CutPrefix(nameField, "#1/"); ok {
			// The name is the first bytes of the member, with zeros
			// after it up to the length that the header says.
			n, err := strconv.Atoi(rest)
			if err != nil || n < 0 || n > len(memberData) {
				return nil, fmt.Errorf("archive: %s: bad member name %s", path, nameField)
			}
			cleanName, _, _ = strings.Cut(string(memberData[:n]), "\x00")
			memberData = memberData[n:]
		}
		// The table of symbols of an archive of macOS, by its names.
		if strings.HasPrefix(cleanName, "__.SYMDEF") {
			continue
		}
		members = append(members, arMember{name: cleanName, data: memberData})
	}
	return members, nil
}

// archiveRead parses a GNU ar archive and returns its members together with
// a symbol-name → member-index map (built by scanning each member's symbol
// table) for use by the lazy linker.
func archiveRead(path string) (members []arMember, symMap map[string]int, err error) {
	members, err = archiveMembers(path)
	if err != nil {
		return nil, nil, err
	}
	symMap = make(map[string]int)

	// Build symMap by scanning each member's symbol table.
	for i, m := range members {
		obj, parseErr := loadObjFromBytes(m.name, m.data)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("archive: %s: %w", path, parseErr)
		}
		for _, sym := range obj.syms {
			// Weak symbols are indexed too, so members exporting only weak
			// definitions are pullable (see isLinkableDef).
			if isLinkableDef(sym) {
				if _, already := symMap[sym.name]; !already {
					symMap[sym.name] = i
				}
			}
		}
	}

	return members, symMap, nil
}
