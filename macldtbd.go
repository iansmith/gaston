// macldtbd.go — the libraries that a program for macOS is linked with, and
// the text files that describe them (GAST-153).
//
// A program for macOS has none of the C library in it. It names the
// libraries that it needs by the path where each is installed, and for each
// symbol of theirs says which library has it; dyld, when the program starts,
// finds the libraries and the symbols. So the linker needs to know of a
// library only its path (the "install name"), what it exports, and which
// other libraries it hands on as if they were part of it ("re-exports").
//
// Since macOS 11 the system's libraries are not files that a linker could
// read: they are in one cache that dyld maps. The SDK has for each a text
// file instead, with the suffix .tbd, that says those three things.
// /usr/lib/libSystem.tbd is the C library: it exports little itself and
// re-exports about forty libraries (libsystem_c, libsystem_m,
// libsystem_pthread, ...), each of which is described in the same file,
// after it. A symbol of any of them belongs to libSystem as far as the
// program is concerned.
//
// The files are of two forms. Version 4 is a subset of YAML that a tool
// writes, always in the same way:
//
//	--- !tapi-tbd
//	tbd-version:     4
//	targets:         [ x86_64-macos, arm64-macos ]
//	install-name:    '/usr/lib/libSystem.B.dylib'
//	current-version: 1351
//	reexported-libraries:
//	  - targets:         [ x86_64-macos, arm64-macos ]
//	    libraries:       [ '/usr/lib/system/libcache.dylib', ... ]
//	exports:
//	  - targets:         [ arm64-macos ]
//	    symbols:         [ _printf, ... ]
//	    weak-symbols:    [ ... ]
//	    thread-local-symbols: [ ... ]
//	--- !tapi-tbd
//	...
//
// Version 5 says the same in JSON. gaston reads both, and of both only what
// is for arm64 macOS. The older versions are of SDKs before macOS 11.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// macLibrary is a library that a program is linked with and not made of.
type macLibrary struct {
	path        string // the file that describes it: a .tbd file or the library
	installName string // what the program names it by
	// The versions, as Mach-O has them: 16 bits, 8 and 8.
	currentVersion, compatVersion uint32
	exports                       map[string]macExport
	// reexportNames are the install names of the libraries that it hands
	// on; reexports are those libraries, once they are found
	// (macldfind.go).
	reexportNames []string
	reexports     []*macLibrary
	// inner are the libraries that the same file describes after this one.
	inner []*macLibrary
	// forMacOS is false for a library that is not for arm64 macOS; such a
	// one is an error when a link needs it, not when a file describes it.
	forMacOS bool
	// loader is set for what is no library: the program that loads the
	// plug-in which is being linked (-bundle_loader).
	loader bool
}

// macExport is what a library says of a symbol that it exports.
type macExport uint8

const (
	macExportWeak  macExport = 1 << iota // a definition that another may replace when the program runs
	macExportTLV                         // a thread-local variable
	macExportPlain macExport = 0
)

// macTBDTarget is the one target that gaston links for.
const macTBDTarget = "arm64-macos"

// loadMacTBD reads the .tbd file at path. The library that the file is for
// is returned; those that it describes after it are its inner ones.
func loadMacTBD(path string) (*macLibrary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	lib, err := parseMacTBD(path, data)
	if err != nil {
		return nil, fmt.Errorf("linker: %s: %w", path, err)
	}
	return lib, nil
}

// parseMacTBD reads a .tbd file from its text.
func parseMacTBD(path string, data []byte) (*macLibrary, error) {
	text := strings.TrimLeft(string(data), " \t\r\n")
	var libs []*macLibrary
	var err error
	if strings.HasPrefix(text, "{") {
		libs, err = parseTBDv5(data)
	} else {
		libs, err = parseTBDv4(string(data))
	}
	if err != nil {
		return nil, err
	}
	if len(libs) == 0 {
		return nil, fmt.Errorf("describes no library")
	}
	for _, l := range libs {
		l.path = path
		if l.installName == "" {
			return nil, fmt.Errorf("a library without an install name")
		}
	}
	libs[0].inner = libs[1:]
	return libs[0], nil
}

// machoVersionOf reads "1351.0.2" as the version that Mach-O writes in 32
// bits. A part that is too large for its bits is the largest that fits, as
// Apple's tools make it.
func machoVersionOf(text string) uint32 {
	var parts [3]uint64
	for i, p := range strings.SplitN(strings.TrimSpace(text), ".", 4) {
		if i == 3 {
			break
		}
		parts[i], _ = strconv.ParseUint(p, 10, 64)
	}
	return uint32(min(parts[0], 0xffff))<<16 | uint32(min(parts[1], 0xff))<<8 | uint32(min(parts[2], 0xff))
}

// addExports adds the symbols of one list of a .tbd file. The classes and
// instance variables of Objective-C are listed by their names in that
// language, and are symbols with a prefix.
func (l *macLibrary) addExports(flags macExport, prefix string, names []string) {
	for _, n := range names {
		l.exports[prefix+n] |= flags
	}
}

func (l *macLibrary) addClasses(names []string) {
	l.addExports(macExportPlain, "_OBJC_CLASS_$_", names)
	l.addExports(macExportPlain, "_OBJC_METACLASS_$_", names)
}

// ── version 4: YAML ──────────────────────────────────────────────────────────

// tbdValue is a value of the YAML that .tbd files are written in: a word, a
// list of words, or a list of groups of keys.
type tbdValue struct {
	word   string
	words  []string
	groups []map[string]tbdValue
}

// tbdScanner goes through the lines of a .tbd file.
type tbdScanner struct {
	lines []string
	n     int
}

// parseTBDv4 reads the documents of a .tbd file of version 4.
func parseTBDv4(text string) ([]*macLibrary, error) {
	s := &tbdScanner{lines: strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")}
	var libs []*macLibrary
	for {
		// The line that begins a document says what the document is.
		for s.n < len(s.lines) && (strings.TrimSpace(s.lines[s.n]) == "" || strings.HasPrefix(s.lines[s.n], "#") || s.lines[s.n] == "...") {
			s.n++
		}
		if s.n == len(s.lines) {
			return libs, nil
		}
		head := strings.TrimSpace(s.lines[s.n])
		if !strings.HasPrefix(head, "---") {
			return nil, fmt.Errorf("line %d: is no .tbd file: it does not begin with \"--- !tapi-tbd\"", s.n+1)
		}
		tag := strings.TrimSpace(strings.TrimPrefix(head, "---"))
		s.n++
		doc, err := s.mapping(0)
		if err != nil {
			return nil, err
		}
		version := doc["tbd-version"].word
		switch {
		case tag == "!tapi-tbd" && version == "4":
		case tag == "!tapi-tbd-v3" || tag == "!tapi-tbd-v2" || tag == "!tapi-tbd-v1" || tag == "":
			return nil, fmt.Errorf("is of a version of the format before 4, as the SDKs before macOS 11 have it")
		default:
			return nil, fmt.Errorf("is of version %q of the format (%s): gaston reads versions 4 and 5", version, tag)
		}
		libs = append(libs, tbdLibraryV4(doc))
	}
}

// tbdLibraryV4 makes a library of one document.
func tbdLibraryV4(doc map[string]tbdValue) *macLibrary {
	mine := func(group map[string]tbdValue) bool {
		for _, t := range group["targets"].words {
			if t == macTBDTarget {
				return true
			}
		}
		return false
	}
	l := &macLibrary{installName: doc["install-name"].word, exports: map[string]macExport{}, forMacOS: mine(doc)}
	l.currentVersion, l.compatVersion = 1<<16, 1<<16
	if v, ok := doc["current-version"]; ok {
		l.currentVersion = machoVersionOf(v.word)
	}
	if v, ok := doc["compatibility-version"]; ok {
		l.compatVersion = machoVersionOf(v.word)
	}
	for _, g := range doc["reexported-libraries"].groups {
		if mine(g) {
			l.reexportNames = append(l.reexportNames, g["libraries"].words...)
		}
	}
	// "reexports" are the symbols of other libraries that this one hands
	// on one by one: its own, to who links with it.
	for _, key := range []string{"exports", "reexports"} {
		for _, g := range doc[key].groups {
			if !mine(g) {
				continue
			}
			l.addExports(macExportPlain, "", g["symbols"].words)
			l.addExports(macExportWeak, "", g["weak-symbols"].words)
			l.addExports(macExportTLV, "", g["thread-local-symbols"].words)
			l.addClasses(g["objc-classes"].words)
			l.addExports(macExportPlain, "_OBJC_EHTYPE_$_", g["objc-eh-types"].words)
			l.addExports(macExportPlain, "_OBJC_IVAR_$_", g["objc-ivars"].words)
		}
	}
	return l
}

// indent is how far a line is indented, and the line without that.
func tbdIndent(line string) (int, string) {
	rest := strings.TrimLeft(line, " ")
	return len(line) - len(rest), rest
}

// mapping reads the keys of a group that are indented by indent, up to a
// line that is indented less or ends the document.
func (s *tbdScanner) mapping(indent int) (map[string]tbdValue, error) {
	m := map[string]tbdValue{}
	for s.n < len(s.lines) {
		line := s.lines[s.n]
		in, rest := tbdIndent(line)
		switch {
		case strings.TrimSpace(line) == "" || strings.HasPrefix(rest, "#"):
			s.n++
			continue
		case in < indent || strings.HasPrefix(line, "---") || line == "...":
			return m, nil
		case in > indent:
			return nil, fmt.Errorf("line %d: indented by %d, where %d is expected", s.n+1, in, indent)
		}
		key, value, ok := strings.Cut(rest, ":")
		if !ok || strings.ContainsAny(key, " [,'\"") {
			return nil, fmt.Errorf("line %d: no key: %q", s.n+1, rest)
		}
		value = strings.TrimSpace(value)
		switch {
		case strings.HasPrefix(value, "["):
			words, err := s.flow(strings.IndexByte(line, '['))
			if err != nil {
				return nil, err
			}
			m[key] = tbdValue{words: words}
		case value != "":
			s.n++
			m[key] = tbdValue{word: tbdWord(value)}
		default:
			// A list of groups follows, each begun by "- ".
			s.n++
			groups, err := s.groups(indent)
			if err != nil {
				return nil, err
			}
			m[key] = tbdValue{groups: groups}
		}
	}
	return m, nil
}

// groups reads the entries of a list, each a group of keys begun by "- ".
// The entries are indented more than the key that the list is of, by indent.
func (s *tbdScanner) groups(indent int) ([]map[string]tbdValue, error) {
	var groups []map[string]tbdValue
	for s.n < len(s.lines) {
		line := s.lines[s.n]
		in, rest := tbdIndent(line)
		if strings.TrimSpace(line) == "" {
			s.n++
			continue
		}
		if in < indent || !strings.HasPrefix(rest, "- ") || strings.HasPrefix(line, "---") {
			return groups, nil
		}
		// The first key stands after the "- ", and the others below it.
		keys, after := tbdIndent(rest[1:])
		s.lines[s.n] = strings.Repeat(" ", in+1+keys) + after
		g, err := s.mapping(in + 1 + keys)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, nil
}

// flow reads a list in brackets that begins at column col of the current
// line and may go on over lines: "[ _a, '_b$c', _d ]".
func (s *tbdScanner) flow(col int) ([]string, error) {
	start := s.n
	var words []string
	var word strings.Builder
	quote, quoted := byte(0), false
	flush := func() {
		if w := strings.TrimSpace(word.String()); w != "" || quoted {
			if !quoted {
				words = append(words, w)
			} else {
				words = append(words, word.String())
			}
		}
		word.Reset()
		quoted = false
	}
	line := s.lines[s.n][col+1:]
	for {
		for i := 0; i < len(line); i++ {
			c := line[i]
			switch {
			case quote != 0:
				switch {
				case c == quote && quote == '\'' && i+1 < len(line) && line[i+1] == '\'':
					word.WriteByte('\'') // '' is a quote in a word in quotes
					i++
				case c == quote:
					quote = 0
				case c == '\\' && quote == '"' && i+1 < len(line):
					i++
					word.WriteByte(line[i])
				default:
					word.WriteByte(c)
				}
			case c == '\'' || c == '"':
				quote, quoted = c, true
				word.Reset()
			case c == ',':
				flush()
			case c == ']':
				flush()
				s.n++
				return words, nil
			case quoted && (c == ' ' || c == '\t'):
			default:
				word.WriteByte(c)
			}
		}
		if quote == 0 {
			word.WriteByte(' ')
		}
		s.n++
		if s.n == len(s.lines) {
			return nil, fmt.Errorf("line %d: a list that is not closed", start+1)
		}
		line = s.lines[s.n]
	}
}

// tbdWord is a word without the quotes that it may stand in.
func tbdWord(w string) string {
	if n := len(w); n >= 2 && (w[0] == '\'' && w[n-1] == '\'' || w[0] == '"' && w[n-1] == '"') {
		if w[0] == '\'' {
			return strings.ReplaceAll(w[1:n-1], "''", "'")
		}
		return w[1 : n-1]
	}
	return w
}

// ── version 5: JSON ──────────────────────────────────────────────────────────

// tbdV5 is a .tbd file of version 5.
type tbdV5 struct {
	Version   int         `json:"tapi_tbd_version"`
	Main      *tbdV5Lib   `json:"main_library"`
	Libraries []*tbdV5Lib `json:"libraries"`
}

// tbdV5Lib is one library of it. Each part may be for some targets only; one
// that names none is for all the targets of the library.
type tbdV5Lib struct {
	Targets []struct {
		Target string `json:"target"`
	} `json:"target_info"`
	InstallNames []struct {
		Targets []string `json:"targets"`
		Name    string   `json:"name"`
	} `json:"install_names"`
	Current []struct {
		Targets []string `json:"targets"`
		Version string   `json:"version"`
	} `json:"current_versions"`
	Compat []struct {
		Targets []string `json:"targets"`
		Version string   `json:"version"`
	} `json:"compatibility_versions"`
	Reexported []struct {
		Targets []string `json:"targets"`
		Names   []string `json:"names"`
	} `json:"reexported_libraries"`
	Exported  []tbdV5Symbols `json:"exported_symbols"`
	Reexports []tbdV5Symbols `json:"reexported_symbols"`
}

type tbdV5Symbols struct {
	Targets []string   `json:"targets"`
	Data    tbdV5Names `json:"data"`
	Text    tbdV5Names `json:"text"`
}

type tbdV5Names struct {
	Global      []string `json:"global"`
	Weak        []string `json:"weak"`
	ThreadLocal []string `json:"thread_local"`
	Classes     []string `json:"objc_class"`
	EHTypes     []string `json:"objc_eh_type"`
	Ivars       []string `json:"objc_ivar"`
}

// parseTBDv5 reads a .tbd file of version 5.
func parseTBDv5(data []byte) ([]*macLibrary, error) {
	var f tbdV5
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("is no .tbd file: %v", err)
	}
	if f.Version != 5 || f.Main == nil {
		return nil, fmt.Errorf("is of version %d of the format in JSON: gaston reads version 5 of it", f.Version)
	}
	var libs []*macLibrary
	for _, v := range append([]*tbdV5Lib{f.Main}, f.Libraries...) {
		if v == nil {
			continue
		}
		l := &macLibrary{exports: map[string]macExport{}, currentVersion: 1 << 16, compatVersion: 1 << 16}
		for _, t := range v.Targets {
			l.forMacOS = l.forMacOS || t.Target == macTBDTarget
		}
		mine := func(targets []string) bool {
			if len(targets) == 0 {
				return true
			}
			for _, t := range targets {
				if t == macTBDTarget {
					return true
				}
			}
			return false
		}
		for _, n := range v.InstallNames {
			if mine(n.Targets) && l.installName == "" {
				l.installName = n.Name
			}
		}
		for _, c := range v.Current {
			if mine(c.Targets) {
				l.currentVersion = machoVersionOf(c.Version)
			}
		}
		for _, c := range v.Compat {
			if mine(c.Targets) {
				l.compatVersion = machoVersionOf(c.Version)
			}
		}
		for _, r := range v.Reexported {
			if mine(r.Targets) {
				l.reexportNames = append(l.reexportNames, r.Names...)
			}
		}
		for _, group := range append(append([]tbdV5Symbols{}, v.Exported...), v.Reexports...) {
			if !mine(group.Targets) {
				continue
			}
			for _, names := range []tbdV5Names{group.Data, group.Text} {
				l.addExports(macExportPlain, "", names.Global)
				l.addExports(macExportWeak, "", names.Weak)
				l.addExports(macExportTLV, "", names.ThreadLocal)
				l.addClasses(names.Classes)
				l.addExports(macExportPlain, "_OBJC_EHTYPE_$_", names.EHTypes)
				l.addExports(macExportPlain, "_OBJC_IVAR_$_", names.Ivars)
			}
		}
		libs = append(libs, l)
	}
	return libs, nil
}
