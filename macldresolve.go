// macldresolve.go — the linker for macOS finds its inputs and says where each
// symbol is (GAST-153).
//
// macResolve is the first half of a link: from what a command names, to the
// object files that the program is made of, the libraries that it will name,
// and for every symbol that files share the one place that defines it. The
// second half lays the program out and writes it (macldout.go).
//
// The rules are those of the linker of a Mac, where they differ from GNU's:
//
//   - Libraries are looked for in each directory in turn, and in one
//     directory the library that is linked dynamically (libx.tbd, then
//     libx.dylib) is taken before the archive (libx.a).
//   - An undefined symbol is looked for in the archives and libraries in the
//     order of the command, and the first that has it gives it. An archive
//     gives it by a member, which then is part of the program and may need
//     more; a library gives it by being named in the program.
//   - The symbols of a library that another hands on are the other's for the
//     program, unless the library handed on is one that programs name
//     themselves (it is in /usr/lib, or is a framework of the system): then
//     the program names it too.
//   - Every symbol has to be found, also one that is referred to weakly: the
//     weak reference says that the library may lack it when the program
//     runs, not when it is linked.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// macLinkOptions is what a link for macOS is given.
type macLinkOptions struct {
	inputs        []macInput
	libDirs       []string // -L
	frameworkDirs []string // -F
	// sysroot is the SDK (-isysroot, -syslibroot): the system's libraries
	// are looked for under it. "" where there is none.
	sysroot string
	// noSystem is -nostdlib: libSystem is not linked unless it is named.
	noSystem bool
	// dynamicLookup is "-undefined dynamic_lookup": a symbol that nothing
	// defines is looked for in every library when the program runs.
	dynamicLookup bool
	// roots are symbols that the link needs though no file refers to them:
	// the entry of the program, and those of -u. A member of an archive
	// that defines one is taken for it.
	roots []string
	// allLoad is -all_load: every member of every archive that the command
	// or an object file names is taken, and not only those that define
	// what is missing.
	allLoad bool
	// runtime is that the link looks last, for what nothing else defines,
	// in the archive of the compiler's own routines, which the cc of a Mac
	// links every program with (libclang_rt.osx.a, macRuntimeArchive).
	runtime bool

	// What is written (macldout.go).
	kind        macOutputKind
	output      string    // the file; its name is the name that the signature gives the program
	entry       string    // the symbol where the program starts, "_main" if ""
	minOS, sdk  osVersion // of LC_BUILD_VERSION; sdk is minOS where none is known
	strip       bool      // -s: no symbols but those that the program finds in libraries
	stripDebug  bool      // -S: nothing for a debugger (macldwarf.go)
	discardAll  bool      // -x: no symbols that one file has for itself
	noSignature bool      // -no_adhoc_codesign
	noUnwind    bool      // -no_compact_unwind: no table for the unwinder
	stackSize   uint64    // -stack_size, 0 for the system's
	rpaths      []string  // -rpath
	headerPad   uint64    // -headerpad: room after the load commands for more of them
	// headerPadNames is -headerpad_max_install_names: room for every name
	// of a library in the load commands to become as long as a path can be.
	headerPadNames bool

	// Of a library (macldout.go). installName is the name that a
	// program which is linked with it names it by, the output if "".
	// (settled says so.)
	installName                   string
	currentVersion, compatVersion uint32
	// bundleLoader is the program that loads the plug-in (-bundle_loader):
	// what the plug-in does not define is looked for in it first.
	bundleLoader string
	// exportOnly and exportNot are the patterns of -exported_symbols_list
	// and -unexported_symbols_list. With the first, a symbol that no
	// pattern has is not exported; one that a pattern of the second has is
	// not either.
	exportOnly, exportNot []string
	// exportListed is that the command has a list of what is exported,
	// though it may name nothing: then nothing is exported.
	exportListed bool
	// warn is told what the link does not do as it was asked and goes on
	// without; nil where nobody listens.
	warn func(format string, args ...any)
}

// macOutputKind is what a link makes.
type macOutputKind int

const (
	macProgramFile macOutputKind = iota // a program (MH_EXECUTE)
	macDylibFile                        // a library that programs are linked with (MH_DYLIB)
	macBundleFile                       // a plug-in, which a program loads when it runs (MH_BUNDLE)
)

// macKinds says of each kind of file what the others have differently: what
// it is called, the type and the flags of its header, and the symbol that
// the linker defines at its start. Each has a symbol of its own there, so
// that code which is written for one is not linked into another.
var macKinds = [...]struct {
	name, header string
	typ, flags   uint32
}{
	macProgramFile: {"program", "__mh_execute_header", machoTypeExecute, machoFlagPIE},
	macDylibFile:   {"library", "__mh_dylib_header", machoTypeDylib, machoFlagNoReexports},
	macBundleFile:  {"plug-in", "__mh_bundle_header", machoTypeBundle, 0},
}

func (k macOutputKind) String() string { return macKinds[k].name }

// settled is the options with what a link takes where the command says
// nothing, and an error where they ask for what the kind of file has not.
// It is the same for a command and for a caller of the linker.
func (opts macLinkOptions) settled() (macLinkOptions, error) {
	if opts.minOS == (osVersion{}) {
		opts.minOS = macosOldest
	}
	switch {
	case opts.kind == macProgramFile && opts.entry == "":
		opts.entry = "_main"
	case opts.kind != macProgramFile && opts.entry != "":
		return opts, fmt.Errorf("linker: -e %s: a %s has no place where it starts; a program has", opts.entry, opts.kind)
	}
	if opts.stackSize != 0 && opts.kind != macProgramFile {
		return opts, fmt.Errorf("linker: -stack_size: a %s has no stack of its own; the program that it is part of has", opts.kind)
	}
	opts.exportListed = opts.exportListed || len(opts.exportOnly) > 0
	if opts.bundleLoader != "" && opts.kind != macBundleFile {
		return opts, fmt.Errorf("linker: -bundle_loader %s: it names the program that loads a plug-in, and the link makes a %s "+
			"(-bundle makes a plug-in)", opts.bundleLoader, opts.kind)
	}
	if opts.kind == macDylibFile && opts.installName == "" {
		opts.installName = opts.output // as the command names the file
	}
	return opts, nil
}

// macInput is one thing that a link names, in the order of the command.
type macInput struct {
	file      string // a path: an object file, an archive, a library or a .tbd file
	data      []byte // of file, where the command made it itself (a source file that it compiled)
	lib       string // -lx: "x"
	framework string // -framework X: "X"
	weak      bool   // -weak-lx, -weak_framework: the program runs without the library
	all       bool   // -force_load: of an archive, every member is taken
}

// macLink is what macResolve finds.
type macLink struct {
	// objects are the object files that the program is made of: those
	// that are named, and the members of archives that are taken, in the
	// order in which they came in.
	objects []*macObject
	// libraries are the libraries that the program names, in the order of
	// their numbers there, from 1.
	libraries []*macLibrary
	// globals says where each symbol is that files share.
	globals map[string]*macGlobal
	names   []string // of globals, in the order in which they were first seen
	// weakLibs are the libraries that the program is to run without: the
	// command linked them weakly.
	weakLibs map[*macLibrary]bool
}

// macGlobal is a symbol that files share, and the one place that it is at.
// Exactly one of def, lib, linker and lookup says where.
type macGlobal struct {
	name string
	// def is the definition, in an object file of the program. For a
	// tentative definition it is the largest of them.
	def *macSymbol
	// lib is the library that the program finds the symbol in when it
	// runs, and export what the library says of it.
	lib    *macLibrary
	export macExport
	// linker is set for a symbol that the linker itself defines
	// (__mh_execute_header).
	linker bool
	// lookup is set where nothing defines the symbol and the link lets
	// that be (-undefined dynamic_lookup).
	lookup bool
	// weakImport is that every reference to it is weak, or its library is
	// linked weakly: the program runs without it.
	weakImport bool
	// refs are the object files that refer to it and do not define it.
	refs []*macObject
	// allWeak is whether every reference so far is a weak one.
	allWeak bool
}

// macLinkerSymbol reports whether name is a symbol that the linker of a Mac
// defines for a file of that kind, by name or by the start of the name.
func macLinkerSymbol(name string, kind macOutputKind) bool {
	switch name {
	case macKinds[kind].header, "___dso_handle":
		return true
	}
	for _, p := range []string{"section$start$", "section$end$", "segment$start$", "segment$end$"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// macSearch is one archive or library of the command, in its order.
type macSearch struct {
	archive *macArchive
	lib     *macLibrary
	weak    bool
}

// macResolver is a link under way.
type macResolver struct {
	opts   macLinkOptions
	link   *macLink
	search []macSearch
	// loaded are the libraries that are read, by path, so that one which
	// two others hand on is one library.
	loaded map[string]*macLibrary
	// archives are the archives that are read, by the path of the file:
	// one that is named twice is one archive, whose members are taken once.
	archives map[string]*macArchive
	// named are the libraries that the program names, by install name.
	named map[string]bool
	// weakLibs are those that the command links weakly.
	weakLibs map[*macLibrary]bool
	notes    []string // what was passed over, for the message of a symbol that then is missing
}

// macResolve reads the inputs of a link and resolves its symbols.
func macResolve(opts macLinkOptions) (*macLink, error) {
	r := &macResolver{opts: opts, link: &macLink{globals: map[string]*macGlobal{}},
		loaded: map[string]*macLibrary{}, archives: map[string]*macArchive{},
		named: map[string]bool{}, weakLibs: map[*macLibrary]bool{}}
	r.link.weakLibs = r.weakLibs
	// The command refers to these as a file would.
	refer := func(by string, names []string) {
		from := &macObject{path: by}
		for _, name := range names {
			g := r.global(name)
			g.refs, g.allWeak = append(g.refs, from), false
		}
	}
	refer("the command", opts.roots)
	// So does a list of what is exported: a symbol that it names has to
	// be there, and a member of an archive that defines it is taken. A
	// pattern in it is no name.
	refer("the list of exported symbols", slices.DeleteFunc(slices.Clone(opts.exportOnly), macIsPattern))
	// The program that loads a plug-in is looked in before the libraries.
	if opts.bundleLoader != "" {
		lib, err := loadMacLoader(opts.bundleLoader)
		if err != nil {
			return nil, err
		}
		r.search = append(r.search, macSearch{lib: lib})
	}
	for _, in := range opts.inputs {
		in.all = in.all || opts.allLoad
		if err := r.addInput(in, false); err != nil {
			return nil, err
		}
	}
	// What the object files themselves ask for comes after what the
	// command names, and a library of them that is not found is passed
	// over: the file was compiled on a machine that had it.
	for _, obj := range slices.Clone(r.link.objects) {
		if err := r.addAsked(obj); err != nil {
			return nil, err
		}
	}
	if !opts.noSystem {
		if err := r.addInput(macInput{lib: "System"}, false); err != nil {
			return nil, err
		}
	}
	if err := r.resolve(); err != nil {
		return nil, err
	}
	return r.link, nil
}

// addAsked adds the libraries that an object file asks for.
func (r *macResolver) addAsked(obj *macObject) error {
	for _, words := range obj.libraries {
		var in macInput
		switch {
		case len(words) == 1 && strings.HasPrefix(words[0], "-l"):
			in.lib = words[0][2:]
		case len(words) == 2 && words[0] == "-framework":
			in.framework = words[1]
		default:
			continue
		}
		in.all = r.opts.allLoad
		if err := r.addInput(in, true); err != nil {
			return err
		}
	}
	return nil
}

// addInput takes one input of the command. optional is that it is passed
// over if it is not found.
func (r *macResolver) addInput(in macInput, optional bool) error {
	path := in.file
	switch {
	case in.lib != "":
		path = r.findLibrary(in.lib)
		if path == "" {
			if optional {
				return nil
			}
			return r.notFound("library", "-l"+in.lib, r.libraryDirs())
		}
	case in.framework != "":
		path = r.findFramework(in.framework)
		if path == "" {
			if optional {
				return nil
			}
			return r.notFound("framework", "-framework "+in.framework, r.frameworkDirs())
		}
	}
	data := in.data
	if data == nil {
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return fmt.Errorf("linker: %w", err)
		}
	}
	switch kind := macFileKind(path, data); kind {
	case "archive":
		// The file, however the command spells its path.
		file := path
		if real, err := filepath.EvalSymlinks(file); err == nil {
			file = real
		}
		if abs, err := filepath.Abs(file); err == nil {
			file = abs
		}
		ar := r.archives[file]
		if ar == nil {
			var err error
			if ar, err = parseMacArchive(path, data); err != nil {
				return err
			}
			r.archives[file] = ar
			r.search = append(r.search, macSearch{archive: ar})
		}
		if in.all {
			return r.takeAll(ar)
		}
	case "tbd", "dylib":
		lib, err := r.library(path, data, kind)
		if err != nil {
			return err
		}
		if !lib.forMacOS {
			return fmt.Errorf("linker: %s: the library is not for macOS on arm64", path)
		}
		if in.weak {
			r.weakLibs[lib] = true
		}
		// Named twice, it is one library, at its first place.
		if !slices.ContainsFunc(r.search, func(s macSearch) bool { return s.lib == lib }) {
			r.search = append(r.search, macSearch{lib: lib, weak: in.weak})
			r.name(lib)
		}
	default:
		if in.lib != "" || in.framework != "" {
			return fmt.Errorf("linker: %s: is neither a library nor an archive", path)
		}
		obj, err := parseMacObject(path, "", data)
		if err != nil {
			return err
		}
		if err := r.addObject(obj); err != nil {
			return err
		}
	}
	return nil
}

// takeAll takes every member of an archive, as -force_load and -all_load ask:
// the members of a library that another is made of, which nothing refers to
// yet. A member that is no object file of macOS is an error here, where it
// is passed over when members are taken for what they define.
func (r *macResolver) takeAll(ar *macArchive) error {
	for _, m := range ar.members {
		if m.obj == nil {
			return m.err
		}
		if m.used {
			continue
		}
		if err := r.take(m); err != nil {
			return err
		}
	}
	return nil
}

// take adds a member of an archive to the link, with the libraries that it
// asks for.
func (r *macResolver) take(m *macMember) error {
	m.used = true
	if err := r.addObject(m.obj); err != nil {
		return err
	}
	return r.addAsked(m.obj)
}

// notFound is the error of a library that no directory has. Where there is no
// SDK, that is why the system's libraries are missing.
func (r *macResolver) notFound(what, name string, dirs []string) error {
	msg := fmt.Sprintf("linker: %s not found for %s", what, name)
	if len(dirs) > 0 {
		msg += " (searched: " + strings.Join(dirs, ", ") + ")"
	}
	if r.opts.sysroot == "" {
		msg += "; the libraries of macOS are in its SDK, and none was found: " +
			"name it with -isysroot, or on a Mac install the command line tools (xcode-select --install)"
	}
	return fmt.Errorf("%s", msg)
}

// macFileKind says what a file of a link is: "archive", "tbd", "dylib", or
// "" for what is read as an object file. The contents say, not the name.
func macFileKind(path string, data []byte) string {
	text := strings.TrimLeft(string(data[:min(len(data), 64)]), " \t\r\n")
	if strings.HasPrefix(text, "---") || strings.HasPrefix(text, "{") && strings.HasSuffix(path, ".tbd") {
		return "tbd"
	}
	// A file for several machines has an archive or a library for each.
	thin, err := machoSlice(data)
	switch {
	case err != nil:
	case bytes.HasPrefix(thin, []byte(arFileMagic)):
		return "archive"
	case len(thin) >= 16 && notMachO(thin) == "" && binary.LittleEndian.Uint32(thin[12:]) != machoTypeObject:
		return "dylib"
	}
	return ""
}

// library reads the library at path, once.
func (r *macResolver) library(path string, data []byte, kind string) (*macLibrary, error) {
	if lib := r.loaded[path]; lib != nil {
		return lib, nil
	}
	var lib *macLibrary
	var err error
	if kind == "tbd" {
		lib, err = parseMacTBD(path, data)
	} else {
		lib, err = parseMacDylib(path, data)
	}
	if err != nil {
		return nil, fmt.Errorf("linker: %s: %w", path, err)
	}
	r.loaded[path] = lib
	if err := r.reexports(lib, lib, 0); err != nil {
		return nil, err
	}
	return lib, nil
}

// reexports finds the libraries that lib hands on, and theirs. top is the
// library of the file that describes lib, which may describe them too.
func (r *macResolver) reexports(lib, top *macLibrary, depth int) error {
	if depth > 32 {
		return fmt.Errorf("linker: %s: libraries that hand each other on, without end", top.path)
	}
	for _, name := range lib.reexportNames {
		var child *macLibrary
		for _, in := range top.inner {
			if in.installName == name {
				child = in
				break
			}
		}
		if child == nil {
			path := r.findInstalled(name, lib)
			if path == "" {
				return fmt.Errorf("linker: %s: the library %s, which it hands on, is not found", lib.path, name)
			}
			if child = r.loaded[path]; child == nil {
				data, err := os.ReadFile(path)
				if err != nil {
					return fmt.Errorf("linker: %w", err)
				}
				kind := macFileKind(path, data)
				if kind != "tbd" && kind != "dylib" {
					return fmt.Errorf("linker: %s: is handed on by %s and is no library", path, lib.path)
				}
				var err2 error
				if child, err2 = r.library(path, data, kind); err2 != nil {
					return err2
				}
			}
		}
		if child == lib || slices.Contains(lib.reexports, child) {
			continue
		}
		lib.reexports = append(lib.reexports, child)
		if child.path == top.path && len(child.reexports) == 0 {
			if err := r.reexports(child, top, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// findInstalled finds the file of the library with the install name name,
// which the library from hands on: under the SDK, where the name says, as a
// .tbd file or as the library; or beside the library that hands it on, for
// one that a program's own build made.
func (r *macResolver) findInstalled(name string, from *macLibrary) string {
	var tries []string
	if strings.HasPrefix(name, "/") {
		under := filepath.Join(r.opts.sysroot, name)
		if ext := filepath.Ext(under); ext == ".dylib" {
			tries = append(tries, strings.TrimSuffix(under, ext)+".tbd")
		} else {
			tries = append(tries, under+".tbd") // a framework's library has no suffix
		}
		tries = append(tries, under)
		if r.opts.sysroot != "" {
			tries = append(tries, name)
		}
	}
	base := filepath.Base(name)
	for _, dir := range append([]string{filepath.Dir(from.path)}, r.opts.libDirs...) {
		tries = append(tries, filepath.Join(dir, strings.TrimSuffix(base, filepath.Ext(base))+".tbd"), filepath.Join(dir, base))
	}
	for _, p := range tries {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// libraryDirs are the directories that -lx is looked for in: those of -L,
// then the SDK's. A directory of -L that the SDK has too is the SDK's.
func (r *macResolver) libraryDirs() []string {
	var dirs []string
	for _, d := range r.opts.libDirs {
		if r.opts.sysroot != "" && filepath.IsAbs(d) {
			if under := filepath.Join(r.opts.sysroot, d); isDir(under) {
				d = under
			}
		}
		dirs = append(dirs, d)
	}
	return append(dirs, macSystemLibDirs(r.opts.sysroot)...)
}

// macSystemLibDirs are the directories of an SDK that a library is looked
// for in without being told; none where there is no SDK.
func macSystemLibDirs(sdk string) []string {
	if sdk == "" {
		return nil
	}
	return []string{filepath.Join(sdk, "usr/lib"), filepath.Join(sdk, "usr/local/lib")}
}

func (r *macResolver) frameworkDirs() []string {
	dirs := slices.Clone(r.opts.frameworkDirs)
	if r.opts.sysroot != "" {
		dirs = append(dirs, filepath.Join(r.opts.sysroot, "Library/Frameworks"), filepath.Join(r.opts.sysroot, "System/Library/Frameworks"))
	}
	return dirs
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// findLibrary finds the file of -lname, "" if no directory has one.
func (r *macResolver) findLibrary(name string) string {
	for _, dir := range r.libraryDirs() {
		for _, suffix := range []string{".tbd", ".dylib", ".a"} {
			if p := filepath.Join(dir, "lib"+name+suffix); isFile(p) {
				return p
			}
		}
	}
	return ""
}

// findFramework finds the file of -framework name.
func (r *macResolver) findFramework(name string) string {
	for _, dir := range r.frameworkDirs() {
		for _, suffix := range []string{".tbd", ""} {
			if p := filepath.Join(dir, name+".framework", name+suffix); isFile(p) {
				return p
			}
		}
	}
	return ""
}

// name makes lib one of the libraries that the program names.
func (r *macResolver) name(lib *macLibrary) {
	if !r.named[lib.installName] {
		r.named[lib.installName] = true
		r.link.libraries = append(r.link.libraries, lib)
	}
}

// macPublicName reports whether a library with this install name is one that
// programs name themselves: one of /usr/lib itself, or a framework of the
// system (and not something inside one).
func macPublicName(name string) bool {
	if filepath.Dir(name) == "/usr/lib" {
		return true
	}
	if rest, ok := strings.CutPrefix(name, "/System/Library/Frameworks/"); ok {
		framework, _, _ := strings.Cut(rest, ".")
		return filepath.Base(rest) == framework
	}
	return false
}

// find looks for a symbol in lib and in the libraries that it hands on. It
// returns the library that the program is to name for it.
func (lib *macLibrary) find(name string, named *macLibrary, seen map[*macLibrary]bool) (*macLibrary, macExport, bool) {
	if e, ok := lib.exports[name]; ok {
		return named, e, true
	}
	seen[lib] = true
	for _, child := range lib.reexports {
		if seen[child] {
			continue
		}
		to := named
		if macPublicName(child.installName) && child.forMacOS {
			to = child
		}
		if l, e, ok := child.find(name, to, seen); ok {
			return l, e, true
		}
	}
	return nil, 0, false
}

// global is the entry for a name that files share.
func (r *macResolver) global(name string) *macGlobal {
	g := r.link.globals[name]
	if g == nil {
		g = &macGlobal{name: name, allWeak: true}
		r.link.globals[name] = g
		r.link.names = append(r.link.names, name)
	}
	return g
}

// addObject makes obj part of the program: its definitions are the ones of
// their names, and what it refers to is to be found.
func (r *macResolver) addObject(obj *macObject) error {
	if len(obj.unsupported) > 0 {
		return fmt.Errorf("linker: %s: unsupported: %s", obj.name(), strings.Join(obj.unsupported, ", "))
	}
	r.link.objects = append(r.link.objects, obj)
	for _, s := range obj.syms {
		if !s.global() || s.name == "" {
			continue
		}
		g := r.global(s.name)
		switch {
		case s.kind == macUndefined:
			g.refs = append(g.refs, obj)
			g.allWeak = g.allWeak && s.weakRef
		case g.def == nil:
			g.def = s
		case s.kind == macCommon:
			// A tentative definition gives way to a real one, and of
			// two the larger is the one.
			if g.def.kind == macCommon && (s.value > g.def.value || s.value == g.def.value && s.align > g.def.align) {
				g.def = s
			}
		case g.def.kind == macCommon:
			g.def = s
		case s.weakDef:
			// The first definition stays, weak or not.
		case g.def.weakDef:
			g.def = s
		default:
			return fmt.Errorf("linker: duplicate definition of '%s' (in %s and %s)", s.name, g.def.obj.name(), obj.name())
		}
	}
	return nil
}

// missing reports whether nothing that was read defines name: no object
// file, no library, and not the linker itself.
func (r *macResolver) missing(name string) bool {
	g := r.link.globals[name]
	return g.def == nil && g.lib == nil && !macLinkerSymbol(name, r.opts.kind)
}

// settle looks for every symbol that is referred to and not defined in
// what the link searches, taking members of archives until nothing is
// missing that an archive has.
func (r *macResolver) settle() error {
	for again := true; again; {
		again = false
		for i := 0; i < len(r.link.names); i++ {
			g := r.link.globals[r.link.names[i]]
			tentative := g.def != nil && g.def.kind == macCommon
			if g.def != nil && !tentative || g.lib != nil || g.linker {
				continue
			}
			for _, s := range r.search {
				if s.archive != nil {
					m := s.archive.defs[g.name]
					if m == nil || m.used {
						continue
					}
					// A tentative definition takes a member only for
					// a definition of data, as the linker of a Mac
					// does: one that is code is another thing of the
					// same name.
					if tentative && !macDefinesData(m.obj, g.name) {
						continue
					}
					if err := r.take(m); err != nil {
						return err
					}
					again = true
					break
				}
				if tentative {
					continue // a tentative definition is the program's own, whatever a library has
				}
				if lib, e, ok := s.lib.find(g.name, s.lib, map[*macLibrary]bool{}); ok {
					g.lib, g.export = lib, e
					if s.weak {
						r.weakLibs[lib] = true
					}
					break
				}
			}
		}
	}
	return nil
}

// resolve finds every symbol that is referred to and not defined, and says
// which have no definition at all.
func (r *macResolver) resolve() error {
	if err := r.settle(); err != nil {
		return err
	}
	// The compiler's own routines, for what is still missing: object
	// files of clang call them, and gaston's do not, so most links never
	// look for the archive.
	if r.opts.runtime && slices.ContainsFunc(r.link.names, r.missing) {
		if archive := macRuntimeArchive(r.opts.sysroot); archive != "" {
			if err := r.addInput(macInput{file: archive}, true); err != nil {
				return err
			}
			if err := r.settle(); err != nil {
				return err
			}
		}
	}

	var missing []string
	for _, name := range r.link.names {
		g := r.link.globals[name]
		// A member that was taken after a library was found for the name
		// may define it: the program's own definition is the one, also a
		// tentative one.
		if g.def != nil {
			g.lib, g.export = nil, 0
			continue
		}
		switch {
		case g.lib != nil:
			// Every reference is known now. A library that is handed
			// on and that programs name is named by this one only if
			// it has a symbol of it.
			g.weakImport = g.allWeak || r.weakLibs[g.lib]
			if !g.lib.loader {
				r.name(g.lib)
			}
		case macLinkerSymbol(name, r.opts.kind):
			g.linker = true
		case r.opts.dynamicLookup:
			g.lookup, g.weakImport = true, g.allWeak
		default:
			for _, obj := range g.refs {
				missing = append(missing, fmt.Sprintf("'%s' (referenced by %s)", name, obj.name()))
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	msg := "linker: undefined symbols:\n  " + strings.Join(slices.Compact(missing), "\n  ")
	// Members of archives that could not be read may be why.
	for _, s := range r.search {
		if s.archive == nil {
			continue
		}
		for _, m := range s.archive.members {
			if m.obj == nil {
				msg += "\n  (not read: " + strings.TrimPrefix(m.err.Error(), "linker: ") + ")"
			}
		}
	}
	return fmt.Errorf("%s", msg)
}

// macDefinesData reports whether obj defines name in a section that is not
// code.
func macDefinesData(obj *macObject, name string) bool {
	for _, s := range obj.syms {
		if s.name == name && s.global() && s.kind == macDefined {
			return s.sect.flags&machoSecCode == 0
		}
	}
	return false
}

// bindings lists, for each symbol that the program finds in a library when
// it runs, the library: "name library", sorted, with " (weak)" after one
// that the program runs without. It is what "dyld_info -fixups" shows of the
// program that the linker of a Mac makes.
func (l *macLink) bindings() []string {
	var lines []string
	for _, name := range l.names {
		g := l.globals[name]
		if g.lib == nil && !g.lookup {
			continue
		}
		line := name + " "
		switch {
		case g.lookup:
			line += "(any library)"
		case g.lib.loader:
			line += "(the program that loads it)"
		default:
			line += g.lib.installName
		}
		if g.weakImport {
			line += " (weak)"
		}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}
