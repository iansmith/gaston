package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// dynlink.go: the link of shared libraries and of executables that use them or
// that may be loaded at any address. linker.go makes static executables at a
// fixed address; this link has the same inputs and the same rules for their
// symbols, and leaves work for the loader.
//
// The steps:
//
//  1. load: read the inputs, take from the archives what is missing;
//  2. bind: for each symbol find what defines it, an object, the linker or a
//     shared library, and whether another file sees it or may replace it;
//  3. scan: go through all relocations and note what they need: entries of the
//     global offset table (GOT) and of the procedure linkage table (PLT),
//     copies of objects of a library, and relocations for the loader;
//  4. layout: give everything its address (dynout.go);
//  5. apply: go through the relocations again and complete code and data;
//  6. write (dynout.go).
//
// The steps 3 and 5 are the same code (codeReloc, dataReloc), so that they
// cannot disagree.

// outputKind is what a dynamic link makes.
type outputKind int

const (
	kindExec      outputKind = iota // an executable at a fixed address
	kindPIE                         // one that is loaded anywhere (-pie)
	kindStaticPIE                   // the same without libraries and loader (-static-pie)
	kindShared                      // a shared library (-shared)
)

// dynOptions are the settings of a dynamic link.
type dynOptions struct {
	kind          outputKind
	soname        string   // -soname
	rpath         []string // -rpath
	oldTags       bool     // --disable-new-dtags: DT_RPATH, not DT_RUNPATH
	interp        string   // -dynamic-linker
	entry         string   // -e
	undefined     []string // -u
	exportAll     bool     // -E, -rdynamic
	exportSyms    []string // --export-dynamic-symbol, patterns
	exportList    *versionScript
	versions      *versionScript
	symbolic      bool // -Bsymbolic
	symbolicFuncs bool // -Bsymbolic-functions
	excludeLibs   []string
	now, noRelro  bool   // -z now, -z norelro
	defs          bool   // -z defs
	noCopies      bool   // -z nocopyreloc
	flags1        uint64 // DF_1_ bits of other -z keywords
	origin        bool   // -z origin
	allowLibUndef bool   // --allow-shlib-undefined
	noHash, noGNU bool   // --hash-style
	noEhFrameHdr  bool
	searchDirs    []string // -rpath-link and the library directories
	pageSize      uint64   // -z max-page-size, if it is above the default
}

func (d *dynOptions) pic() bool        { return d.kind != kindExec }
func (d *dynOptions) executable() bool { return d.kind != kindShared }

// linkInput is one input of a link, in the order of the command.
type linkInput struct {
	path     string
	obj      *objFile // already loaded
	libName  string   // for a shared library that does not say its name
	asNeeded bool     // --as-needed
	whole    bool     // --whole-archive
}

// Relocations of the loader, and those of code that only this link knows.
const (
	rAArch64Copy          = 1024
	rAArch64GlobDat       = 1025
	rAArch64JumpSlot      = 1026
	rAArch64Relative      = 1027
	rAArch64TLSTPRel64    = 1030
	rAArch64TLSDesc       = 1031
	rAArch64Ld64GotPage15 = 313 // R_AARCH64_LD64_GOTPAGE_LO15, of gcc -fpic
)

// dynSym is a symbol of a dynamic link: a global one, or a local one of one
// object.
type dynSym struct {
	name    string
	version string // of a definition here, or that a reference asks for
	hidden  bool   // the version is not the default one ("name@VERSION")
	local   bool
	typ     elf.SymType
	size    uint64
	weak    bool // the definition is weak, or no reference is strong
	vis     elf.SymVis
	refObj  *objFile // the first object that refers to it
	refs    bool     // an object refers to it

	// The definition: at most one of obj, label, value and lib counts, in this
	// order. chunk goes with obj, and stands alone for storage of the linker.
	obj    *objFile
	off    uint64 // in the object's code or in chunk
	chunk  *dataChunk
	common bool // tentative: chunk is the storage
	abs    bool
	label  bool // code of the linker, the label name
	value  func() uint64
	lib    *libSym

	thread   bool
	dropped  string // the section it is in is not linked
	pltAddr  bool   // the address of the function is its PLT entry
	plt      int    // index + 1
	got      uint64 // offset in .got; no slot is at 0
	gotTP    uint64
	gotDesc  uint64
	export   bool
	dynamic  bool // in the dynamic symbol table
	dynIndex uint32
	verIndex uint16
}

// here reports whether the output defines the symbol.
func (s *dynSym) here() bool {
	return s.obj != nil || s.chunk != nil || s.label || s.value != nil || s.abs || s.pltAddr
}

func (s *dynSym) isFunc() bool {
	return s.typ == elf.STT_FUNC || s.typ == elf.STT_GNU_IFUNC || s.lib != nil && s.lib.isFunc()
}

// dynRel is a relocation for the loader.
type dynRel struct {
	typ    uint32
	sym    *dynSym // nil for none
	at     func() uint64
	addend func() uint64
}

type archiveInput struct {
	path    string
	members []arMember
	symMap  map[string]int
	used    []bool
}

// dynLinker is the state of a dynamic link.
type dynLinker struct {
	linkOptions
	d         *dynOptions
	out       string
	objs      []*objFile
	providers []any // *archiveInput and *sharedLib, in order
	allLibs   []*sharedLib
	complete  bool // no library that another one needs is missing
	forced    *objFile
	syms      map[string]*dynSym
	order     []*dynSym // of syms
	bySym     map[*objFile][]*dynSym

	cb        *codeBuilder
	own       []ownRoutine // the routines of the linker in cb
	prims     []muslPrim
	lseFlag   *dataChunk
	veneers   int
	codeBase  uint64
	scanning  bool
	direct    bool // the scan is the first one, of direct references
	pltSyms   []*dynSym
	gotSize   uint64
	gotFill   []gotSlot
	rels      []dynRel
	copies    []*dynSym
	staticTLS bool
	undefs    map[string]bool

	secs                       []*outSection
	byName                     map[string]*outSection
	gotSec, gotPlt, dynamicSec *outSection
	tlsStart, tlsFile, tlsMem  uint64
	tlsAlign                   uint64
	layoutState
}

// gotSlot is an entry of the GOT with its contents.
type gotSlot struct {
	off   uint64
	value func() uint64
}

// linkInputs links the inputs as opts says.
func linkInputs(outpath string, inputs []linkInput, opts linkOptions) error {
	if opts.dyn != nil {
		return linkDynamic(outpath, inputs, opts)
	}
	var objs []*objFile
	var paths []string
	for _, in := range inputs {
		switch {
		case in.obj != nil:
			objs = append(objs, in.obj)
		case in.whole && isArchiveFile(in.path):
			members, _, err := archiveRead(in.path)
			if err != nil {
				return err
			}
			for _, m := range members {
				obj, err := loadObjFromBytes(m.name, m.data)
				if err != nil {
					return fmt.Errorf("link: archive member %s: %w", m.name, err)
				}
				obj.fromArchive, obj.archive = true, in.path
				objs = append(objs, obj)
			}
		default:
			paths = append(paths, in.path)
		}
	}
	return linkWithOptions(outpath, objs, paths, opts)
}

func linkDynamic(outpath string, inputs []linkInput, opts linkOptions) error {
	l := &dynLinker{
		linkOptions: opts, d: opts.dyn, out: outpath, syms: map[string]*dynSym{},
		bySym: map[*objFile][]*dynSym{}, undefs: map[string]bool{}, byName: map[string]*outSection{},
	}
	for _, step := range []func() error{
		func() error { return l.load(inputs) }, l.bind, l.scan, l.layout, l.apply, l.write,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// ── load ──────────────────────────────────────────────────────────────────

// splitVersion splits the name of a symbol in an object, "name@VERSION" or,
// for the default version, "name@@VERSION".
func splitVersion(name string) (base, version string, isDefault bool) {
	base, version, ok := strings.Cut(name, "@")
	if !ok || base == "" {
		return name, "", false
	}
	if v, ok := strings.CutPrefix(version, "@"); ok {
		return base, v, true
	}
	return base, version, false
}

// symKey is the name under which a symbol is looked up: without the version if
// that is the default one.
func symKey(name string) string {
	if base, _, isDefault := splitVersion(name); isDefault {
		return base
	}
	return name
}

// find returns the library's definition for a key.
func (lib *sharedLib) find(key string) *libSym {
	if s := lib.defs[key]; s != nil {
		return s
	}
	if base, version, _ := splitVersion(key); version != "" {
		if s := lib.defs[base]; s != nil && s.version == version {
			return s
		}
	}
	return nil
}

// active reports whether the library is one of the output's.
func (lib *sharedLib) active() bool { return !lib.asNeeded || lib.used }

func (l *dynLinker) load(inputs []linkInput) error {
	defined := map[string]bool{}
	add := func(obj *objFile) {
		l.objs = append(l.objs, obj)
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[symKey(sym.name)] = true
			}
		}
	}
	member := func(ar *archiveInput, i int) error {
		m := ar.members[i]
		ar.used[i] = true
		obj, err := loadObjFromBytes(m.name, m.data)
		if err != nil {
			return fmt.Errorf("link: archive member %s: %w", m.name, err)
		}
		obj.fromArchive, obj.archive = true, ar.path
		add(obj)
		return nil
	}
	var libs []*sharedLib
	if len(l.d.undefined) > 0 {
		l.forced = &objFile{path: "the command line"}
		for _, name := range l.d.undefined {
			l.forced.syms = append(l.forced.syms, lnkSym{name: name, binding: elf.STB_GLOBAL})
		}
		add(l.forced)
	}
	for _, in := range inputs {
		switch {
		case in.obj != nil:
			add(in.obj)
		case isArchiveFile(in.path):
			members, symMap, err := archiveRead(in.path)
			if err != nil {
				return err
			}
			ar := &archiveInput{in.path, members, symMap, make([]bool, len(members))}
			if in.whole {
				for i := range members {
					if err := member(ar, i); err != nil {
						return err
					}
				}
				continue
			}
			l.providers = append(l.providers, ar)
		case isSharedLib(in.path):
			if l.d.kind == kindStaticPIE {
				return fmt.Errorf("linker: %s: a shared library in a static link", in.path)
			}
			lib, err := loadSharedLib(in.path, cmp.Or(in.libName, in.path))
			if err != nil {
				return err
			}
			if i := slices.IndexFunc(libs, func(o *sharedLib) bool { return o.name == lib.name }); i >= 0 {
				libs[i].asNeeded = libs[i].asNeeded && in.asNeeded
				continue
			}
			lib.asNeeded = in.asNeeded
			libs = append(libs, lib)
			l.providers = append(l.providers, lib)
		default:
			obj, err := loadObjFile(in.path)
			if err != nil {
				return err
			}
			add(obj)
		}
	}

	// Go through the undefined symbols until nothing is added. The first input
	// that defines one counts, be it an archive or a library. Per the gABI a
	// weak reference takes nothing from an archive, and as with GNU ld it makes
	// no library needed.
	changed := true
	inLib := map[string]bool{}
	require := func(name string, weak bool) error {
		key := symKey(name)
		if defined[key] || inLib[key] {
			return nil
		}
		for _, p := range l.providers {
			switch p := p.(type) {
			case *archiveInput:
				i, ok := p.symMap[key]
				if !ok || p.used[i] {
					continue
				}
				if weak {
					return nil
				}
				if l.verbose {
					fmt.Fprintf(os.Stderr, "linker: pulled %s for %s\n", p.members[i].name, name)
				}
				changed = true
				return member(p, i)
			case *sharedLib:
				if p.find(key) == nil {
					continue
				}
				if !weak {
					inLib[key] = true
					changed = changed || !p.active()
					p.used = true
				}
				return nil
			}
		}
		return nil
	}
	for changed {
		changed = false
		for i := 0; i < len(l.objs); i++ {
			for _, sym := range l.objs[i].syms {
				if isUndefRef(sym) {
					if err := require(sym.name, sym.binding == elf.STB_WEAK); err != nil {
						return err
					}
				}
			}
		}
		if l.d.executable() && !defined[muslEntry] && (!l.noStartFiles || defined[muslStartC]) {
			if err := require(muslEntry, false); err != nil {
				return err
			}
		}
		l.selectPrims(libs)
		for _, p := range l.prims {
			for _, ref := range p.refs {
				if err := require(ref, false); err != nil {
					return err
				}
			}
		}
		for _, lib := range libs {
			if !lib.active() {
				continue
			}
			names := make([]string, 0, len(lib.undef))
			for name, weak := range lib.undef {
				if !weak {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			for _, name := range names {
				if err := require(name, false); err != nil {
					return err
				}
			}
		}
	}
	for _, obj := range l.objs {
		if len(obj.unsupported) > 0 {
			return fmt.Errorf("linker: %s: unsupported: %s", obj.path, strings.Join(obj.unsupported, ", "))
		}
	}
	libs = slices.DeleteFunc(libs, func(lib *sharedLib) bool { return !lib.active() })
	l.allLibs, l.complete = needLibs(libs, l.d.searchDirs)
	return nil
}

// ldsoEntry is the entry point of musl's loader, which is its libc.so. The
// library with this entry gets musl's routines from the linker; every other
// output that uses musl's shared library has them from there.
const ldsoEntry = "_dlstart"

// lseInit is the constructor that sets the flag of lseatomics.go in a shared
// library, whose _start is that of another file.
const lseInit = "__gaston_init_lse_atomics"

// selectPrims sets the routines that the linker supplies. Those of the
// compiler's own (atomic operations, long double) are in every output that
// uses them, and no other output sees them.
func (l *dynLinker) selectPrims(libs []*sharedLib) {
	l.prims = nil
	table := muslPrims
	if l.d.entry == ldsoEntry {
		table = slices.Concat(table, ldsoPrims)
	}
	for _, p := range selectPrimsOf(table, l.objs, l.d.executable() && !l.noStartFiles) {
		switch {
		case p.name == muslEntry || p.name == "_init" || p.name == "_fini":
			if l.d.kind == kindShared && l.d.entry != ldsoEntry {
				continue
			}
		case l.d.entry == ldsoEntry:
		case l.d.kind == kindShared || slices.ContainsFunc(libs, func(lib *sharedLib) bool { return lib.active() && lib.defs[p.name] != nil }):
			continue
		}
		if p.name == muslEntry {
			p.emit = l.emitStart
		}
		l.prims = append(l.prims, p)
	}
	helpers := selectLSEPrims(l.objs)
	if lseFlagWanted(l.objs, helpers) {
		if l.lseFlag == nil {
			l.lseFlag = &dataChunk{section: ".bss", size: 1, align: 1, zero: true}
		}
		if l.d.kind == kindShared && l.d.entry != ldsoEntry && len(helpers) > 0 {
			l.prims = append(l.prims, muslPrim{name: lseInit, emit: emitLSELibInit})
		}
	}
	l.prims = slices.Concat(l.prims, helpers, selectCachePrims(l.objs), selectQuadPrims(l.objs))
}

// emitStart is the entry point of an executable: that of muslprims.go, and in
// X1 the address of the dynamic section, which that of a static executable that
// is loaded anywhere passes on to the code that relocates it.
func (l *dynLinker) emitStart(cb *codeBuilder) {
	if l.lseFlag != nil {
		emitLSEInit(cb)
	}
	cb.emit(encMOVZ(regFP, 0, 0))
	cb.emit(encMOVZ(regLR, 0, 0))
	cb.emit(encADDimm(regX0, regSP, 0))
	cb.emitAddr(regX1, addrOfGlobal, "_DYNAMIC")
	cb.emit(encANDimmAlign16(regSP, regX0))
	cb.emitB(muslStartC)
}

// emitLSELibInit sets the flag by way of getauxval, if the program has it.
// getauxval's address is in the GOT.
func emitLSELibInit(cb *codeBuilder) {
	done := primLabel(lseInit, "done")
	cb.emitAddr(regX9, addrOfGlobal, "GOT:getauxval")
	cb.emit(encLDRuoff(regX9, regX9, 0))
	cb.emitCBZ(regX9, done)
	cb.emit(encSTPpre(regFP, regLR, regSP, -16))
	cb.emit(encMOVZ(regX0, auxHWCAP, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encUBFM(regX0, regX0, hwcapAtomicsBit, hwcapAtomicsBit))
	cb.emitAddr(regX9, addrOfGlobal, lseFlagName)
	cb.emit(encSTRBuoff(regX0, regX9, 0))
	cb.emit(encLDPpost(regFP, regLR, regSP, 16))
	cb.defineLabel(done)
	cb.emit(encRET())
}

// ── bind ──────────────────────────────────────────────────────────────────

// symbol returns the global symbol of a key.
func (l *dynLinker) symbol(key string) *dynSym {
	s := l.syms[key]
	if s == nil {
		name, version, _ := splitVersion(key)
		s = &dynSym{name: name, version: version, hidden: version != "", weak: true}
		l.syms[key] = s
		l.order = append(l.order, s)
	}
	return s
}

// strictest is the visibility that two mentions of a symbol give it together.
func strictest(a, b elf.SymVis) elf.SymVis {
	rank := [4]int{elf.STV_DEFAULT: 0, elf.STV_PROTECTED: 1, elf.STV_HIDDEN: 2, elf.STV_INTERNAL: 3}
	if rank[a] >= rank[b] {
		return a
	}
	return b
}

func (l *dynLinker) bind() error {
	for _, obj := range l.objs {
		stdChunks(obj)
	}
	// The definitions, by precedence: strong, tentative, weak; of the weak ones
	// the first.
	const (
		none = iota
		weak
		common
		strong
	)
	rank := map[*dynSym]int{}
	for _, obj := range l.objs {
		// ".symver f, f@@V" leaves two names for one place; the versioned one
		// is what others see.
		versioned := map[string]bool{}
		for _, sym := range obj.syms {
			if base, _, isDefault := splitVersion(sym.name); isDefault && isLinkableDef(sym) {
				versioned[base] = true
			}
		}
		list := make([]*dynSym, len(obj.syms))
		l.bySym[obj] = list
		for i, sym := range obj.syms {
			if i == 0 && obj != l.forced {
				continue
			}
			if sym.binding == elf.STB_LOCAL || sym.name == "" {
				s := &dynSym{name: sym.name, local: true, typ: sym.typ, dropped: sym.dropped}
				if sym.secName != "" {
					s.define(obj, sym)
				}
				list[i] = s
				continue
			}
			s := l.symbol(symKey(sym.name))
			list[i] = s
			s.vis = strictest(s.vis, sym.vis)
			if sym.secName == "" {
				s.refs = true
				if s.refObj == nil || s.weak && sym.binding == elf.STB_GLOBAL {
					s.refObj = obj
				}
				if rank[s] == none {
					s.weak = s.weak && sym.binding == elf.STB_WEAK
					s.thread = sym.typ == elf.STT_TLS
				}
				if s.dropped == "" {
					s.dropped = sym.dropped
				}
				continue
			}
			r := strong
			switch {
			case sym.binding == elf.STB_WEAK:
				r = weak
			case sym.secName == "COMMON":
				r = common
			}
			_, version, isDefault := splitVersion(sym.name)
			switch {
			case r == strong && rank[s] == strong:
				if s.obj == obj && versioned[s.name] {
					if !isDefault {
						continue
					}
					break // the versioned name counts
				}
				return fmt.Errorf("linker: duplicate definition of '%s' (in %s and %s)", sym.name, s.obj.path, obj.path)
			case r == common && rank[s] == common:
				s.chunk.size, s.chunk.align = max(s.chunk.size, sym.size), max(s.chunk.align, sym.value, 1)
				s.size = s.chunk.size
				continue
			case r <= rank[s]:
				continue
			}
			rank[s] = r
			s.weak = r == weak
			if version != "" {
				s.version = version
			}
			if r == common {
				s.obj, s.common, s.typ, s.size = obj, true, elf.STT_OBJECT, sym.size
				s.chunk, s.off = &dataChunk{section: ".bss", size: sym.size, align: max(sym.value, 1), zero: true}, 0
				continue
			}
			s.common = false
			s.define(obj, sym)
		}
	}
	// What the linker supplies.
	labels := map[string]bool{}
	for _, p := range l.prims {
		for _, name := range p.symbols() {
			labels[name] = true
		}
	}
	for name := range labels {
		if s := l.syms[name]; s != nil && s.obj == nil {
			s.label, s.typ, s.weak = true, elf.STT_FUNC, false
		}
	}
	if s := l.syms[lseFlagName]; l.lseFlag != nil && s != nil {
		s.chunk, s.off, s.typ = l.lseFlag, 0, elf.STT_OBJECT
	}
	if labels[lseInit] {
		// The entry of the array for the constructor, and the function it calls.
		s := l.symbol(lseInit)
		s.label, s.typ, s.vis = true, elf.STT_FUNC, elf.STV_HIDDEN
		l.symbol("getauxval").refs = true
		ch := &dataChunk{section: ".init_array.0", data: make([]byte, 8), size: 8, align: 8,
			relas: []lnkRela{{0, 1, rAArch64Abs64, 0}}}
		obj := &objFile{path: linkerSupplied, chunks: []*dataChunk{ch}, syms: []lnkSym{{}, {name: lseInit, binding: elf.STB_GLOBAL}}}
		l.objs = append(l.objs, obj)
		l.bySym[obj] = []*dynSym{nil, s}
	}
	l.defineSpecial()
	// And the libraries.
	for key, s := range l.syms {
		if s.here() {
			continue
		}
		for _, lib := range l.allLibs {
			def := lib.find(key)
			if def == nil {
				continue
			}
			if lib.indirect {
				if s.refs && !s.weak && !s.hiddenHere() {
					return fmt.Errorf("linker: undefined symbol '%s' (referenced by %s); %s defines it, which another library needs: name it on the command line",
						key, s.refName(), lib.path)
				}
				continue
			}
			if !s.hiddenHere() {
				s.lib, s.typ, s.size, s.thread = def, def.typ, def.size, def.typ == elf.STT_TLS
			}
			break
		}
	}
	return l.exports()
}

func (s *dynSym) hiddenHere() bool { return s.vis == elf.STV_HIDDEN || s.vis == elf.STV_INTERNAL }

func (s *dynSym) refName() string {
	if s.refObj == nil {
		return linkerSupplied
	}
	return s.refObj.path
}

// define binds the symbol to a definition in an object.
func (s *dynSym) define(obj *objFile, sym lnkSym) {
	s.obj, s.off, s.chunk, s.typ, s.size = obj, sym.value, sym.chunk, sym.typ, sym.size
	s.abs = sym.secName == absSection
	s.thread = sym.chunk != nil && sym.chunk.tls
	if s.typ == elf.STT_NOTYPE && s.thread {
		s.typ = elf.STT_TLS
	}
}

// stdChunks turns the data sections of the standard names into chunks like all
// others.
func stdChunks(obj *objFile) {
	std := map[string]*dataChunk{
		".rodata": {section: ".rodata", data: obj.rodataData, align: obj.rodataAlign, relas: obj.rodataRelas, readOnly: true},
		".data":   {section: ".data", data: obj.dataData, align: obj.dataAlign, relas: obj.dataRelas},
		".bss":    {section: ".bss", size: obj.bssSize, align: obj.bssAlign, zero: true},
	}
	used := map[*dataChunk]bool{}
	for i := range obj.syms {
		if sym := &obj.syms[i]; sym.chunk == nil && std[sym.secName] != nil {
			sym.chunk, sym.secName = std[sym.secName], ".data"
			used[sym.chunk] = true
		}
	}
	for _, name := range []string{".bss", ".data", ".rodata"} {
		ch := std[name]
		ch.size, ch.align = max(ch.size, uint64(len(ch.data))), max(ch.align, 1)
		if ch.size > 0 || used[ch] {
			obj.chunks = slices.Insert(obj.chunks, 0, ch)
		}
	}
}

// defineSpecial defines the symbols that stand for places of the layout, for
// objects that refer to them.
func (l *dynLinker) defineSpecial() {
	for key, s := range l.syms {
		if s.here() || !s.refs {
			continue
		}
		if f := l.special(key); f != nil {
			s.value, s.weak, s.typ = f, false, elf.STT_NOTYPE
			s.vis = elf.STV_HIDDEN
		}
	}
}

// exports decides which symbols other files see.
func (l *dynLinker) exports() error {
	d := l.d
	wanted := map[string]bool{} // of an executable: what a library knows by this name
	if d.kind == kindExec || d.kind == kindPIE {
		for _, lib := range l.allLibs {
			for name := range lib.undef {
				wanted[name] = true
			}
			for name := range lib.defs {
				wanted[name] = true
			}
		}
	}
	matches := func(patterns []string, name string) bool {
		return slices.ContainsFunc(patterns, func(p string) bool { return globMatch(p, name) })
	}
	for _, s := range l.order {
		if !s.here() || s.hiddenHere() || s.value != nil || d.kind == kindStaticPIE {
			continue
		}
		listed := d.exportList != nil && d.exportList.matches(s.name) || matches(d.exportSyms, s.name)
		if s.label || s.chunk == l.lseFlag && s.chunk != nil {
			s.export = matches(d.exportSyms, s.name)
			continue
		}
		s.export = d.kind == kindShared || d.exportAll || listed || wanted[s.name]
		if s.obj.fromArchive && matches(d.excludeLibs, "ALL") ||
			s.obj.fromArchive && slices.Contains(d.excludeLibs, filepath.Base(s.obj.archive)) {
			s.export = false
		}
		if d.versions == nil {
			continue
		}
		if s.version != "" {
			i := slices.IndexFunc(d.versions.nodes, func(n *versionNode) bool { return n.name == s.version })
			if i < 0 {
				return fmt.Errorf("linker: %s: the version script has no version %s for '%s'", s.obj.path, s.version, s.name)
			}
			s.export = s.export && !d.versions.nodes[i].hides(s.name)
			continue
		}
		if node, local, found := d.versions.lookup(s.name); found && local {
			s.export = false
		} else if found {
			s.version = node.name
		}
	}
	for _, s := range l.order {
		s.dynamic = s.export
	}
	// As with GNU ld each version is a symbol too.
	if d.versions != nil && d.kind == kindShared {
		for _, n := range d.versions.nodes {
			if n.name != "" && l.syms[n.name] == nil {
				s := l.symbol(n.name)
				s.version, s.abs, s.typ, s.weak, s.export, s.dynamic = n.name, true, elf.STT_OBJECT, false, true, true
			}
		}
	}
	return nil
}

// preempted reports whether the loader decides what the symbol is.
func (l *dynLinker) preempted(s *dynSym) bool {
	if s.local {
		return false
	}
	if !s.here() {
		return s.lib != nil || l.d.kind != kindStaticPIE && !s.hiddenHere() && (s.weak || l.d.kind == kindShared)
	}
	if l.d.kind != kindShared || !s.export || s.vis != elf.STV_DEFAULT {
		return false
	}
	if l.d.exportList != nil {
		return l.d.exportList.matches(s.name)
	}
	return !(l.d.symbolic || l.d.symbolicFuncs && s.isFunc())
}

// ── scan and apply ────────────────────────────────────────────────────────

// target returns the symbol of a relocation in an object, nil for none.
func (l *dynLinker) target(obj *objFile, rela lnkRela, section string) (*dynSym, error) {
	if rela.symIdx >= uint32(len(obj.syms)) {
		return nil, fmt.Errorf("linker: %s: relocation in .rela%s against symbol %d of %d", obj.path, section, rela.symIdx, len(obj.syms))
	}
	s := l.bySym[obj][rela.symIdx]
	if s == nil {
		return nil, nil
	}
	if !s.here() && s.lib == nil {
		if s.dropped != "" {
			return nil, fmt.Errorf("linker: %s: relocation in .rela%s against '%s' in section %s, which is not linked", obj.path, section, s.name, s.dropped)
		}
		if !s.weak && (l.d.executable() || l.d.defs || s.hiddenHere()) {
			l.undefs[fmt.Sprintf("'%s' (referenced by %s)", s.name, obj.path)] = true
		}
	}
	if (s.here() || s.lib != nil) && isTPRel(rela.rtype) != s.thread {
		return nil, fmt.Errorf("linker: %s: '%s' is thread-local in one file and not in another", obj.path, s.name)
	}
	return s, nil
}

// addr returns the address of a symbol that the output defines, or 0.
func (l *dynLinker) addr(s *dynSym) uint64 {
	switch {
	case s == nil || l.scanning:
		return 0
	case s.abs:
		return s.off
	case s.chunk != nil:
		return s.chunk.out.addr + s.chunk.off + s.off
	case s.obj != nil:
		return l.codeBase + uint64(s.obj.textBaseWord)*4 + s.off
	case s.label:
		return l.codeBase + uint64(l.cb.labels[s.name])*4
	case s.value != nil:
		return s.value()
	case s.pltAddr:
		return l.pltEntry(s)
	}
	return 0
}

// relative reports whether the address of a symbol moves with the output.
func (l *dynLinker) relative(s *dynSym) bool { return l.d.pic() && s != nil && s.here() && !s.abs }

// tpRel is the distance of a thread-local object of the executable from the
// thread pointer.
func (l *dynLinker) tpRel(addr uint64) uint64 {
	return addr - l.tlsStart + tpOffset(l.tlsStart, l.tlsAlign)
}

func (l *dynLinker) slot(size uint64) uint64 {
	if l.gotSize == 0 {
		l.gotSize = 8 // the first holds the address of the dynamic section
	}
	off := l.gotSize
	l.gotSize += size
	return off
}

func (l *dynLinker) relocate(typ uint32, s *dynSym, at, addend func() uint64) {
	if s != nil {
		s.dynamic = true
	}
	if addend == nil {
		addend = func() uint64 { return 0 }
	}
	l.rels = append(l.rels, dynRel{typ, s, at, addend})
}

func (l *dynLinker) gotAt(off uint64) func() uint64 {
	return func() uint64 { return l.gotSec.addr + off }
}

// gotEntry returns the address of the GOT entry that holds the symbol's
// address.
func (l *dynLinker) gotEntry(s *dynSym) uint64 {
	if s.got == 0 {
		s.got = l.slot(8)
		value := func() uint64 { return l.addr(s) }
		switch {
		case l.preempted(s):
			l.relocate(rAArch64GlobDat, s, l.gotAt(s.got), nil)
		case l.relative(s):
			l.relocate(rAArch64Relative, nil, l.gotAt(s.got), value)
			fallthrough
		default:
			l.gotFill = append(l.gotFill, gotSlot{s.got, value})
		}
	}
	if l.scanning {
		return 0
	}
	return l.gotSec.addr + s.got
}

// threadEntry is the same for a thread-local object: its offset from the thread
// pointer, or with desc the descriptor of its model, two words.
func (l *dynLinker) threadEntry(s *dynSym, desc bool) uint64 {
	slot, typ, size := &s.gotTP, uint32(rAArch64TLSTPRel64), uint64(8)
	if desc {
		slot, typ, size = &s.gotDesc, rAArch64TLSDesc, 16
	}
	if *slot == 0 {
		*slot = l.slot(size)
		if !desc && l.d.kind == kindShared {
			l.staticTLS = true
		}
		if l.preempted(s) {
			l.relocate(typ, s, l.gotAt(*slot), nil)
		} else {
			l.relocate(typ, nil, l.gotAt(*slot), func() uint64 { return l.addr(s) - l.tlsStart })
		}
	}
	if l.scanning {
		return 0
	}
	return l.gotSec.addr + *slot
}

// pltEntry returns the address of the PLT entry of a function.
func (l *dynLinker) pltEntry(s *dynSym) uint64 {
	if s.plt == 0 {
		l.pltSyms = append(l.pltSyms, s)
		s.plt = len(l.pltSyms)
		s.dynamic = true
	}
	if l.scanning {
		return 0
	}
	return l.codeBase + pltHeader + uint64(s.plt-1)*pltEntrySize
}

// needAddress makes a symbol of a library have an address in an executable
// whose code does not take it from the GOT: an object gets a copy there, and
// the address of a function is its PLT entry.
func (l *dynLinker) needAddress(s *dynSym) error {
	if s.isFunc() {
		s.pltAddr = true
		l.pltEntry(s)
		return nil
	}
	if l.d.noCopies || s.size == 0 {
		return fmt.Errorf("the address of '%s', which %s defines, is not known here, and there can be no copy of it; recompile with -fPIE", s.name, s.lib.lib.path)
	}
	ch := &dataChunk{section: ".bss", size: s.size, align: max(s.lib.align, 1), zero: true}
	def := s.lib
	// All names of the object have to mean the copy.
	for _, sym := range append(def.aliases(), def) {
		a := s
		if sym != def {
			if a = l.symbol(sym.name); a.here() {
				continue
			}
			a.lib, a.typ, a.size = sym, sym.typ, sym.size
		}
		a.chunk, a.export, a.dynamic = ch, true, true
		a.weak = sym.bind == elf.STB_WEAK
	}
	l.copies = append(l.copies, s)
	l.relocate(rAArch64Copy, s, func() uint64 { return l.addr(s) }, nil)
	return nil
}

// isDirect reports whether a relocation of code puts the address of the symbol
// itself into the instructions, or its distance from them.
func isDirect(rtype uint32) bool {
	switch rtype {
	case rAArch64Call26, rAArch64Jump26, rAArch64CondBr19, rAArch64TstBr14, rAArch64AdrGotPage, rAArch64Ld64GotLo12NC, rAArch64Ld64GotPage15:
		return false
	}
	return !isTPRel(rtype)
}

// notPIC is the error for code that cannot be part of what is linked.
func (l *dynLinker) notPIC(rtype uint32, s *dynSym) error {
	what, flag := "a shared object", "-fPIC"
	if l.d.kind != kindShared {
		what, flag = "a PIE object", "-fPIE"
	}
	external := ""
	if l.preempted(s) {
		external = " which may bind externally"
	}
	return fmt.Errorf("relocation %s against symbol '%s'%s can not be used when making %s; recompile with %s", relocName(rtype), s.name, external, what, flag)
}

// codeReloc applies a relocation of the instruction insn at place. In the scan
// it only notes what the relocation needs.
func (l *dynLinker) codeReloc(insn uint32, rela lnkRela, s *dynSym, place uint64) (uint32, error) {
	rtype := rela.rtype
	addend := uint64(rela.addend)
	patch := func(rtype uint32, target uint64) (uint32, error) {
		if l.scanning {
			return insn, nil
		}
		return relocInsn(insn, rtype, place, target)
	}
	if rtype == rAArch64Call26 || rtype == rAArch64Jump26 || rtype == rAArch64CondBr19 || rtype == rAArch64TstBr14 {
		switch {
		case s != nil && l.preempted(s):
			return patch(rtype, l.pltEntry(s)+addend)
		case s != nil && !s.here(): // weak, and nothing will define it
			if rtype == rAArch64Call26 || rtype == rAArch64Jump26 {
				return encNOP(), nil
			}
			return patch(rtype, place+4)
		}
		return patch(rtype, l.addr(s)+addend)
	}
	if isDirect(rtype) {
		if s != nil && l.preempted(s) {
			if l.d.kind == kindShared {
				return 0, l.notPIC(rtype, s)
			}
			if s.lib != nil {
				if err := l.needAddress(s); err != nil {
					return 0, err
				}
			}
		}
		if s != nil && isMovwUabs(rtype) && (l.relative(s) || l.d.kind == kindShared && !s.abs) {
			return 0, l.notPIC(rtype, s)
		}
		if s != nil && !s.here() && l.d.pic() && (rtype == rAArch64AdrPrelPgHi21 || rtype == rAArch64AdrPrelPgHi21NC) {
			// The address of an undefined weak symbol is 0, however far that is.
			return encMOVZ(int(insn&31), 0, 0), nil
		}
		return patch(rtype, l.addr(s)+addend)
	}
	if s == nil {
		return 0, fmt.Errorf("%s without a symbol", relocName(rtype))
	}
	// An address that is known is computed instead of loaded (linkreloc.go).
	// An assembler gives a local label as its section and an addend.
	computed := (rtype == rAArch64AdrGotPage || rtype == rAArch64Ld64GotLo12NC) && s.here() && !l.preempted(s) && !s.abs
	if addend != 0 && !computed && !isTPRel(rtype) {
		return 0, fmt.Errorf("%s against '%s' with an addend", relocName(rtype), s.name)
	}
	switch rtype {
	case rAArch64AdrGotPage, rAArch64Ld64GotLo12NC:
		if computed {
			return patch(rtype, l.addr(s)+addend)
		}
		slot := l.gotEntry(s)
		if rtype == rAArch64AdrGotPage {
			return patch(rtype, slot)
		}
		return patch(rAArch64Ldst64AbsLo12NC, slot)
	case rAArch64Ld64GotPage15:
		slot := l.gotEntry(s)
		if l.scanning {
			return insn, nil
		}
		d := slot - l.gotSec.addr&^0xfff
		if d >= 1<<15 {
			return 0, fmt.Errorf("the global offset table is too large for -fpic; recompile with -fPIC")
		}
		return insn&^(0xfff<<10) | uint32(d>>3)<<10, nil
	}

	// Thread-local storage. The offset of an object of the executable is a
	// constant, whatever the model of the code.
	if l.d.executable() && !l.preempted(s) {
		target := uint64(0)
		if s.here() {
			target = l.tpRel(l.addr(s)) + addend
		}
		return patch(rtype, target)
	}
	switch {
	case rtype == rAArch64TLSLEAddHi12 || rtype == rAArch64TLSLEAddLo12NC:
		return 0, l.notPIC(rtype, s)
	case addend != 0:
		return 0, fmt.Errorf("%s against '%s' with an addend", relocName(rtype), s.name)
	case rtype == rAArch64TLSIEAdrPage21:
		return patch(rAArch64AdrPrelPgHi21, l.threadEntry(s, false))
	case rtype == rAArch64TLSIELd64Lo12NC:
		return patch(rAArch64Ldst64AbsLo12NC, l.threadEntry(s, false))
	}
	// The call through a descriptor. An executable does not need it: its
	// libraries are there from the start, so the offset is a constant that the
	// loader puts into the GOT. The offset is then loaded into X0.
	initial := l.d.executable()
	slot := l.threadEntry(s, !initial)
	switch rtype {
	case rAArch64TLSDescAdrPage21:
		return patch(rAArch64AdrPrelPgHi21, slot)
	case rAArch64TLSDescLd64Lo12:
		if initial {
			insn = insn&^31 | insn>>5&31
		}
		return patch(rAArch64Ldst64AbsLo12NC, slot)
	case rAArch64TLSDescAddLo12:
		if initial {
			return encNOP(), nil
		}
		return patch(rAArch64AddAbsLo12NC, slot)
	}
	if initial {
		return encNOP(), nil
	}
	return insn, nil
}

// abs64 returns the contents of a word of data that holds an address, and in
// the scan notes the relocation it needs.
func (l *dynLinker) abs64(ch *dataChunk, s *dynSym, addend uint64, at func() uint64) (uint64, error) {
	switch {
	case s != nil && s.thread && (s.here() || s.lib != nil):
		return 0, fmt.Errorf("the address of '%s', which is thread-local", s.name)
	case s != nil && l.preempted(s):
		if l.scanning {
			ch.relro = true
			l.relocate(rAArch64Abs64, s, at, func() uint64 { return addend })
		}
		return 0, nil
	case l.relative(s):
		if l.scanning {
			ch.relro = true
			l.relocate(rAArch64Relative, nil, at, func() uint64 { return l.addr(s) + addend })
		}
	}
	return l.addr(s) + addend, nil
}

// walk goes through all relocations of the objects.
func (l *dynLinker) walk() error {
	for _, obj := range l.objs {
		for _, rela := range obj.relas {
			width := uint64(4)
			if rela.rtype == rAArch64Abs64 {
				width = 8
			} else if !isInsnReloc(rela.rtype) && rela.rtype != rAArch64Ld64GotPage15 {
				return l.unknown(obj, rela, ".text")
			}
			if l.direct && !isDirect(rela.rtype) {
				continue
			}
			if n := uint64(len(obj.textData)); rela.offset%4 != 0 || rela.offset > n || n-rela.offset < width {
				return fmt.Errorf("linker: %s: relocation at offset %d of .text, which has %d bytes", obj.path, rela.offset, n)
			}
			s, err := l.target(obj, rela, ".text")
			if err != nil {
				return err
			}
			var insn *uint32
			place := uint64(0)
			if l.scanning {
				word := binary.LittleEndian.Uint32(obj.textData[rela.offset:])
				insn = &word
			} else {
				at := obj.textBaseWord + int(rela.offset/4)
				insn, place = &l.cb.instrs[at], l.codeBase+uint64(at)*4
			}
			if width == 8 {
				// An address among the code, which the loader does not write to.
				if s != nil && l.preempted(s) && l.d.kind == kindExec && s.lib != nil {
					err = l.needAddress(s)
				} else if s != nil && (l.preempted(s) || l.relative(s)) && l.d.pic() {
					err = l.notPIC(rela.rtype, s)
				} else if !l.scanning {
					value := l.addr(s) + uint64(rela.addend)
					at := obj.textBaseWord + int(rela.offset/4)
					l.cb.instrs[at], l.cb.instrs[at+1] = uint32(value), uint32(value>>32)
				}
			} else {
				*insn, err = l.codeReloc(*insn, rela, s, place)
			}
			if err != nil {
				return fmt.Errorf("linker: %s: offset %d of .text: %w", obj.path, rela.offset, err)
			}
		}
		for _, ch := range obj.chunks {
			for _, rela := range ch.relas {
				if err := l.dataReloc(obj, ch, rela); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (l *dynLinker) unknown(obj *objFile, rela lnkRela, section string) error {
	name := "?"
	if rela.symIdx < uint32(len(obj.syms)) {
		name = obj.syms[rela.symIdx].describe()
	}
	return fmt.Errorf("linker: %s: unsupported relocation type %s against %s in .rela%s", obj.path, relocName(rela.rtype), name, section)
}

func (l *dynLinker) dataReloc(obj *objFile, ch *dataChunk, rela lnkRela) error {
	width := uint64(8)
	switch rela.rtype {
	case rAArch64Abs64:
		if l.direct {
			return nil
		}
	case rAArch64Prel32:
		width = 4
	default:
		return l.unknown(obj, rela, ch.section)
	}
	if n := uint64(len(ch.data)); rela.offset > n || n-rela.offset < width {
		return fmt.Errorf("linker: %s: relocation at offset %d of %s, which has %d bytes", obj.path, rela.offset, ch.section, n)
	}
	s, err := l.target(obj, rela, ch.section)
	if err != nil {
		return err
	}
	place := func() uint64 { return ch.out.addr + ch.off + rela.offset }
	if rela.rtype == rAArch64Abs64 {
		value, err := l.abs64(ch, s, uint64(rela.addend), place)
		if err != nil {
			return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, err)
		}
		if !l.scanning {
			binary.LittleEndian.PutUint64(ch.out.data[ch.off+rela.offset:], value)
		}
		return nil
	}
	if s != nil && l.preempted(s) {
		if l.d.kind == kindShared {
			return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, l.notPIC(rela.rtype, s))
		}
		if s.lib != nil {
			if err := l.needAddress(s); err != nil {
				return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, err)
			}
		}
	}
	if l.scanning {
		return nil
	}
	d := int64(l.addr(s) + uint64(rela.addend) - place())
	if d < math.MinInt32 || d > math.MaxUint32 {
		return fmt.Errorf("linker: %s: %s in %s is out of range (%d bytes)", obj.path, obj.syms[rela.symIdx].describe(), ch.section, d)
	}
	binary.LittleEndian.PutUint32(ch.out.data[ch.off+rela.offset:], uint32(d))
	return nil
}

func (l *dynLinker) scan() error {
	l.scanning = true
	defer func() { l.scanning = false }()
	// First what gives symbols of libraries an address here, which settles all
	// other references to them.
	l.direct = true
	if l.d.executable() {
		if err := l.walk(); err != nil {
			return err
		}
	}
	l.direct = false
	if err := l.walk(); err != nil {
		return err
	}
	for _, p := range l.prims {
		if p.name == lseInit {
			l.gotEntry(l.syms["getauxval"])
		}
		for _, ref := range p.refs {
			if s := l.syms[ref]; s == nil || !s.here() && s.lib == nil {
				if slices.ContainsFunc(l.prims, func(o muslPrim) bool { return slices.Contains(o.symbols(), ref) }) {
					continue
				}
				return fmt.Errorf("linker: undefined symbol '%s' (referenced by linker-emitted '%s')", ref, p.name)
			} else if !s.here() {
				l.pltEntry(s)
			}
		}
	}
	if l.d.executable() && l.complete && !l.d.allowLibUndef {
		l.checkLibs()
	}
	if len(l.undefs) > 0 {
		list := make([]string, 0, len(l.undefs))
		for ref := range l.undefs {
			list = append(list, ref)
		}
		sort.Strings(list)
		return fmt.Errorf("linker: undefined symbols:\n  %s", strings.Join(list, "\n  "))
	}
	return nil
}

// checkLibs notes what the libraries of an executable refer to and nothing
// defines.
func (l *dynLinker) checkLibs() {
	for _, lib := range l.allLibs {
		for name, weak := range lib.undef {
			if s := l.syms[name]; weak || s != nil && s.here() {
				continue
			}
			if !slices.ContainsFunc(l.allLibs, func(o *sharedLib) bool { return o.find(name) != nil }) {
				l.undefs[fmt.Sprintf("'%s' (referenced by %s)", name, lib.path)] = true
			}
		}
	}
}
