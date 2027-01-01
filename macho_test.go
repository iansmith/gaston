package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// macho_test.go: the object files of macOS (GAST-149).
//
// On Linux the tests read what gaston wrote with Go's debug/macho and compare
// it with a list, and, where LLVM's linker for macOS is installed (ld64.lld),
// link it with objects of clang. On a Mac they link with the cc of the Mac,
// run the program and compare with clang's: there the convention of GAST-148
// meets the C library that it is for.

// machoObject compiles files of dir for macOS and reads the object file.
func machoObject(t *testing.T, dir string, args ...string) (*macho.File, []byte) {
	t.Helper()
	obj := filepath.Join(dir, "out.o")
	r := runIn(t, dir, driverBin(t), append([]string{macTarget, "-c", "-o", obj}, args...)...)
	if r.status != 0 || r.stderr != "" {
		t.Fatalf("gaston %s: status %d\n%s", strings.Join(args, " "), r.status, r.stderr)
	}
	data, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("debug/macho does not read the object file: %v", err)
	}
	return f, data
}

// machoKinds says of each symbol what "nm -m" says of it.
func machoKinds(f *macho.File) map[string]string {
	kinds := map[string]string{}
	for _, s := range f.Symtab.Syms {
		var kind string
		switch s.Type & 0x0e {
		case 0x0e:
			sec := f.Sections[s.Sect-1]
			kind = "(" + sec.Seg + "," + sec.Name + ") "
		case 0x00:
			kind = "(undefined) "
		default:
			kind = fmt.Sprintf("(type %#x) ", s.Type)
		}
		if s.Desc&0xc0 != 0 {
			kind += "weak "
		}
		switch {
		case s.Type&0x10 != 0:
			kind += "private external"
		case s.Type&0x01 != 0:
			kind += "external"
		default:
			kind += "non-external"
		}
		if _, twice := kinds[s.Name]; twice {
			kind = "TWICE"
		}
		kinds[s.Name] = kind
	}
	return kinds
}

var machoRelocNames = map[uint8]string{0: "UNSIGNED", 1: "SUBTRACTOR", 2: "BRANCH26", 3: "PAGE21", 4: "PAGEOFF12",
	5: "GOT_LOAD_PAGE21", 6: "GOT_LOAD_PAGEOFF12", 7: "POINTER_TO_GOT", 8: "TLVP_LOAD_PAGE21", 9: "TLVP_LOAD_PAGEOFF12", 10: "ADDEND"}

// machoRelocs lists the relocations as "section TYPE symbol", with how often
// each is there, and checks of each what its type says of it.
func machoRelocs(t *testing.T, f *macho.File) map[string]int {
	t.Helper()
	list := map[string]int{}
	for _, sec := range f.Sections {
		last := uint32(1 << 31)
		for i, r := range sec.Relocs {
			name := machoRelocNames[r.Type]
			pcrel := r.Type == 2 || r.Type == 3 || r.Type == 5 || r.Type == 8
			size := uint8(2)
			// An address is of 8 bytes, and so is the distance of two
			// symbols in what the unwinder reads.
			if r.Type == 0 || r.Type == 1 && sec.Name == "__eh_frame" {
				size = 3
			}
			switch {
			case r.Scattered || name == "":
				t.Errorf("%s: relocation %d is of no kind for arm64: %+v", sec.Name, i, r)
				continue
			case r.Pcrel != pcrel || r.Len != size:
				t.Errorf("%s: %s at %#x has pcrel %v and length %d", sec.Name, name, r.Addr, r.Pcrel, r.Len)
			case r.Addr > last:
				t.Errorf("%s: the relocation at %#x is after the one at %#x: they go from the highest address down", sec.Name, r.Addr, last)
			case uint64(r.Addr)+1<<r.Len > sec.Size:
				t.Errorf("%s: %s at %#x is outside the section", sec.Name, name, r.Addr)
			}
			last = r.Addr
			if r.Type == 10 { // the addend of the relocation behind it
				if r.Extern || i+1 == len(sec.Relocs) || sec.Relocs[i+1].Addr != r.Addr {
					t.Errorf("%s: ADDEND at %#x is not before the relocation that it belongs to", sec.Name, r.Addr)
				}
				list[fmt.Sprintf("%s ADDEND %d", sec.Name, int32(r.Value<<8)>>8)]++
				continue
			}
			// The entries for the unwinder name the section of the code
			// and not a symbol, as clang's do.
			if !r.Extern && sec.Name == "__compact_unwind" && r.Value >= 1 && int(r.Value) <= len(f.Sections) {
				list[sec.Name+" "+name+" ("+f.Sections[r.Value-1].Name+")"]++
				continue
			}
			if !r.Extern || int(r.Value) >= len(f.Symtab.Syms) {
				t.Errorf("%s: %s at %#x names no symbol", sec.Name, name, r.Addr)
				continue
			}
			list[sec.Name+" "+name+" "+f.Symtab.Syms[r.Value].Name]++
		}
	}
	return list
}

// machoBuildVersion is the platform and the oldest system of LC_BUILD_VERSION.
func machoBuildVersion(t *testing.T, f *macho.File) (platform, minos uint32) {
	t.Helper()
	for _, l := range f.Loads {
		if raw := l.Raw(); binary.LittleEndian.Uint32(raw) == 0x32 {
			return binary.LittleEndian.Uint32(raw[8:]), binary.LittleEndian.Uint32(raw[12:])
		}
	}
	t.Fatal("no LC_BUILD_VERSION")
	return
}

// machoSDKVersion is the version of the SDK in LC_BUILD_VERSION.
func machoSDKVersion(t *testing.T, f *macho.File) uint32 {
	t.Helper()
	for _, l := range f.Loads {
		if raw := l.Raw(); binary.LittleEndian.Uint32(raw) == 0x32 {
			return binary.LittleEndian.Uint32(raw[16:])
		}
	}
	t.Fatal("no LC_BUILD_VERSION")
	return 0
}

func diffMaps[V comparable](t *testing.T, what string, got, want map[string]V) {
	t.Helper()
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[k]; !ok {
			t.Errorf("%s: no %q, want %v", what, k, want[k])
		} else if g != want[k] {
			t.Errorf("%s: %q is %v, want %v", what, k, g, want[k])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %q (%v) is not expected", what, k, got[k])
		}
	}
}

// TestMacOSObjectFile: the sections, symbols and relocations of
// testdata/mac/object.c, which has one of each thing that Mach-O says
// otherwise than ELF.
func TestMacOSObjectFile(t *testing.T) {
	src, err := filepath.Abs("testdata/mac/object.c")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f, data := machoObject(t, dir, src)

	if f.Cpu != macho.CpuArm64 || f.Type != macho.TypeObj || f.Flags != 0 {
		t.Errorf("the header says %v, %v, flags %#x", f.Cpu, f.Type, f.Flags)
	}
	if platform, minos := machoBuildVersion(t, f); platform != 1 || minos != 13<<16 {
		t.Errorf("LC_BUILD_VERSION: platform %d, oldest system %#x; want macOS (1), 13.0 (0xd0000)", platform, minos)
	}

	// The sections, in their order: what the file holds no bytes of is last.
	var sections []string
	for _, s := range f.Sections {
		sections = append(sections, fmt.Sprintf("%s,%s %#x align %d", s.Seg, s.Name, s.Flags, 1<<s.Align))
		if s.Addr%(1<<s.Align) != 0 {
			t.Errorf("%s,%s is at %#x, which is not aligned to %d", s.Seg, s.Name, s.Addr, 1<<s.Align)
		}
	}
	wantSections := []string{
		"__TEXT,__text 0x80000400 align 4",
		"__TEXT,__cstring 0x2 align 1",
		"__TEXT,__const 0x0 align 8",
		"__DATA,__data 0x0 align 8",
		"__DATA,__const 0x0 align 8",
		"__LD,__compact_unwind 0x2000000 align 8",
		"__TEXT,__eh_frame 0x6800000b align 8",
		"__DATA,__bss 0x1 align 8",
	}
	if !slices.Equal(sections, wantSections) {
		t.Errorf("sections:\n%s\nwant:\n%s", strings.Join(sections, "\n"), strings.Join(wantSections, "\n"))
	}
	// __cstring has the literals that are C strings and nothing else: the
	// wide one and the one with a 0 in it are constants.
	if strs, err := f.Section("__cstring").Data(); err != nil {
		t.Error(err)
	} else if got, want := strings.TrimRight(string(strs), "\x00"), "one\x00two\x00three\x00hello, %s %d %f\n"; got != want {
		t.Errorf("__cstring holds %q, want %q", got, want)
	}

	diffMaps(t, "symbol", machoKinds(f), map[string]string{
		"_main":             "(__TEXT,__text) external",
		"_maybe":            "(__TEXT,__text) weak external",
		"_twice":            "(__TEXT,__text) non-external",
		"_jump":             "(__TEXT,__text) non-external",
		"_counter":          "(__DATA,__data) external",
		"_names":            "(__DATA,__data) external",
		"_fp":               "(__DATA,__data) external",
		"_where":            "(__DATA,__data) external",
		"_wide":             "(__DATA,__data) external",
		"_secret":           "(__DATA,__data) private external",
		"_fixed":            "(__DATA,__const) external", // holds addresses, so the loader writes it
		"___static_jump_to": "(__DATA,__const) non-external",
		"_pi":               "(__TEXT,__const) external",
		"_table":            "(__TEXT,__const) non-external",
		"_hidden_count":     "(__DATA,__bss) non-external",
		"_zeroed":           "(__DATA,__bss) external",
		"l_.eh_frame":       "(__TEXT,__eh_frame) non-external", // the entries for the unwinder count from it
		"_other":            "(undefined) external",
		"_printf":           "(undefined) external",
		"_absent":           "(undefined) weak external",
		"_plain":            "(undefined) external", // asm("_plain"): the name as it is
		"verbatim":          "(undefined) external", // asm("verbatim")
		"l_.str0":           "(__TEXT,__cstring) non-external",
		"l_.str1":           "(__TEXT,__cstring) non-external",
		"l_.str2":           "(__TEXT,__cstring) non-external",
		"l_.str3":           "(__TEXT,__cstring) non-external",
		"l_.str4":           "(__TEXT,__const) non-external",
		"l_.str5":           "(__TEXT,__const) non-external",
		"l_.at0":            "(__TEXT,__text) non-external", // the labels that jump takes the addresses of
		"l_.at1":            "(__TEXT,__text) non-external",
	})
	// The three groups of LC_DYSYMTAB: local, defined, undefined; the last
	// two in the order of their names.
	d := f.Dysymtab
	if d == nil {
		t.Fatal("no LC_DYSYMTAB")
	}
	if d.Ilocalsym != 0 || d.Iextdefsym != d.Nlocalsym || d.Iundefsym != d.Nlocalsym+d.Nextdefsym ||
		int(d.Iundefsym+d.Nundefsym) != len(f.Symtab.Syms) {
		t.Errorf("LC_DYSYMTAB does not count the symbols: %+v of %d", d.DysymtabCmd, len(f.Symtab.Syms))
	}
	for i, s := range f.Symtab.Syms {
		group := 0
		switch {
		case s.Type&0x0e == 0:
			group = 2
		case s.Type&0x01 != 0:
			group = 1
		}
		want := 0
		switch {
		case uint32(i) >= d.Iundefsym:
			want = 2
		case uint32(i) >= d.Iextdefsym:
			want = 1
		}
		if group != want {
			t.Errorf("symbol %d, %s, is in group %d of LC_DYSYMTAB and of group %d", i, s.Name, want, group)
		}
		if i > 0 && group > 0 && want == group && uint32(i) != d.Iextdefsym && uint32(i) != d.Iundefsym && f.Symtab.Syms[i-1].Name >= s.Name {
			t.Errorf("symbol %s is after %s", s.Name, f.Symtab.Syms[i-1].Name)
		}
	}

	want := map[string]int{}
	for _, r := range strings.Split(strings.TrimSpace(`
		__text BRANCH26 _printf
		__text BRANCH26 _maybe
		__text BRANCH26 _absent
		__text BRANCH26 _plain
		__text GOT_LOAD_PAGE21 _other
		__text GOT_LOAD_PAGE21 _absent
		__text GOT_LOAD_PAGE21 verbatim
		__text GOT_LOAD_PAGE21 _counter
		__text GOT_LOAD_PAGE21 _names
		__text GOT_LOAD_PAGE21 _fixed
		__text GOT_LOAD_PAGE21 _pi
		__text PAGE21 _secret
		__text PAGE21 _table
		__text PAGE21 _hidden_count 3
		__text PAGE21 ___static_jump_to 2
		__text PAGE21 l_.str3
		__text PAGE21 l_.str4
		__text PAGE21 l_.str5
		__data UNSIGNED l_.str0
		__data UNSIGNED l_.str1
		__data UNSIGNED _twice
		__data UNSIGNED _zeroed
		__const UNSIGNED l_.str2
		__const UNSIGNED l_.str0
		__const UNSIGNED l_.at0
		__const UNSIGNED l_.at1
		__compact_unwind UNSIGNED (__text) 4
		__eh_frame SUBTRACTOR l_.eh_frame 4
		__eh_frame UNSIGNED _main
		__eh_frame UNSIGNED _maybe
		__eh_frame UNSIGNED _twice
		__eh_frame UNSIGNED _jump`), "\n") {
		fields, n := strings.Fields(r), 1
		if len(fields) == 4 {
			fmt.Sscan(fields[3], &n)
		}
		key := strings.Join(fields[:3], " ")
		want[key] = n
		// The instruction behind the one that gets the page gets the rest.
		if strings.HasSuffix(fields[1], "PAGE21") {
			want[strings.Replace(key, "PAGE21", "PAGEOFF12", 1)] = n
		}
	}
	diffMaps(t, "relocation", machoRelocs(t, f), want)

	// The addend of an address in data is in the data: where = &zeroed[7].
	for _, s := range f.Symtab.Syms {
		if s.Name == "_where" {
			sec := f.Sections[s.Sect-1]
			content, _ := sec.Data()
			if got := binary.LittleEndian.Uint64(content[s.Value-sec.Addr:]); got != 28 {
				t.Errorf("where = &zeroed[7] holds %d before the address is added, want 28", got)
			}
		}
	}

	// The same file again is the same bytes, and the version of the target
	// is in it.
	if _, again := machoObject(t, dir, src); !bytes.Equal(data, again) {
		t.Error("the same source gave another object file the second time")
	}
	r := runIn(t, dir, driverBin(t), "--target=arm64-apple-macos14.2", "-c", src, "-o", "new.o")
	if r.status != 0 {
		t.Fatal(r.stderr)
	}
	newer, err := macho.Open(filepath.Join(dir, "new.o"))
	if err != nil {
		t.Fatal(err)
	}
	defer newer.Close()
	if _, minos := machoBuildVersion(t, newer); minos != 14<<16|2<<8 {
		t.Errorf("for macOS 14.2 the oldest system is %#x, want 0xe0200", minos)
	}
}

// TestMacOSObjectNotYet: what an object file for macOS cannot say is an error
// that says why, and no file.
func TestMacOSObjectNotYet(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct{ name, src, args, want string }{
		{"section of assembly", "__asm__(\".section .mine\\n.long 1\\n\");", "-c", "a section of macOS is named by its segment and its own name, as __DATA,__mine"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
			r := runIn(t, dir, bin, append(append([]string{macTarget}, strings.Fields(tt.args)...), "a.c")...)
			if r.status != 1 || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("status %d and %q, want an error with %q", r.status, r.stderr, tt.want)
			}
			for _, name := range []string{"a.o", "a.s", "a.out"} {
				if fileExists(filepath.Join(dir, name)) {
					t.Errorf("%s was written", name)
				}
			}
		})
	}
}

// machoLinker is LLVM's linker for macOS, which runs on any system; "" if it
// is not installed.
func machoLinker() string {
	for _, name := range []string{"ld64.lld", "ld64.lld-20", "ld64.lld-19", "ld64.lld-18", "ld64.lld-17", "ld64.lld-16"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

// abiGastonMachO is gaston's driver writing an object file of macOS, with the
// options opts.
func abiGastonMachO(t *testing.T, opts ...string) abiCC {
	bin := driverBin(t)
	return abiCC{"gaston", func(src, obj string) error {
		out, err := exec.Command(bin, append([]string{macTarget, "-c", "-w", "-DGASTON", "-o", obj, src}, opts...)...).CombinedOutput()
		if err != nil || len(out) > 0 {
			return fmt.Errorf("gaston: %v\n%s", err, out)
		}
		return nil
	}}
}

// abiClangMachO is clang writing one. On Linux it has no headers of macOS,
// and needs none for these files.
func abiClangMachO(opt string, defines ...string) abiCC {
	return abiCC{"clang" + opt, func(src, obj string) error {
		// -fno-common: Apple's clang has tentative definitions where
		// LLVM's and gaston define the variable.
		args := []string{macTarget, "-c", opt, "-w", "-fno-builtin", "-fno-common", "-fcx-limited-range", "-fwrapv",
			"-Wno-implicit-int", "-Wno-implicit-function-declaration", "-Wno-int-conversion"}
		for _, d := range defines {
			args = append(args, "-D"+d)
		}
		return clangRuns(append(args, "-o", obj, src)...)
	}}
}

// clangRuns runs clang, and has what it says if it fails.
func clangRuns(args ...string) error {
	if out, err := exec.Command("clang", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("clang %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

// machoObjects compiles each source with its compiler, and the output helpers
// with clang, into a new directory.
func machoObjects(t *testing.T, srcs []string, ccs []abiCC) (dir string, objs []string) {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "macho-")
	if err != nil {
		t.Fatal(err)
	}
	for i, src := range append([]string{"testdata/abi/io.c"}, srcs...) {
		cc := abiClangMachO("-O0")
		if i > 0 {
			cc = ccs[i-1]
		}
		abs, err := filepath.Abs(src)
		if err != nil {
			t.Fatal(err)
		}
		obj := filepath.Join(dir, fmt.Sprintf("%d.o", i))
		if err := cc.compile(abs, obj); err != nil {
			t.Fatalf("%s: compile %s: %v", cc.name, src, err)
		}
		objs = append(objs, obj)
	}
	return dir, objs
}

// macInteropPrograms are the programs in two files that are right for macOS:
// those of testdata/abi (see TestMacOSCallInterop for the ones left out) and
// those of testdata/mac.
func macInteropPrograms() [][]string {
	var all [][]string
	for _, name := range []string{"scalar", "wide", "struct", "hfa", "va", "layout", "complex", "pack", "knr", "edge"} {
		all = append(all, []string{"testdata/abi/" + name + "_caller.c", "testdata/abi/" + name + "_callee.c"})
	}
	for _, name := range []string{"extend", "valist", "odd"} {
		all = append(all, []string{"testdata/mac/" + name + "_caller.c", "testdata/mac/" + name + "_callee.c"})
	}
	return all
}

// TestMacOSObjectsLink: a linker for macOS takes gaston's object files
// together with clang's, in both directions, and has nothing to say of them.
// It is LLVM's, which runs on Linux; the program that it writes runs on no
// Linux, so that is all this test knows. TestMacOSRunInterop runs it.
func TestMacOSObjectsLink(t *testing.T) {
	ld := machoLinker()
	_, err := exec.LookPath("clang")
	switch {
	case ld != "" && err == nil:
	case os.Getenv("GASTON_REQUIRE_CLANG") != "":
		t.Fatal("GASTON_REQUIRE_CLANG is set, and this test needs clang and ld64.lld (the package lld)")
	default:
		t.Skip("needs clang and ld64.lld (the package lld)")
	}
	gaston, clang := abiGastonMachO(t), abiClangMachO("-O2", "GASTON")
	for _, srcs := range macInteropPrograms() {
		name := strings.TrimSuffix(filepath.Base(srcs[0]), "_caller.c")
		for _, ccs := range [][]abiCC{{gaston, clang}, {clang, gaston}, {gaston, gaston}} {
			t.Run(name+"/"+ccs[0].name+"_calls_"+ccs[1].name, func(t *testing.T) {
				dir, objs := machoObjects(t, srcs, ccs)
				// write, and what clang calls of its own library, are in
				// the C library of a Mac, which is not here.
				args := append([]string{"-arch", "arm64", "-platform_version", "macos", "13.0", "13.0", "-e", "_main",
					"-undefined", "dynamic_lookup", "-o", filepath.Join(dir, "prog")}, objs...)
				if out, err := exec.Command(ld, args...).CombinedOutput(); err != nil || len(out) > 0 {
					t.Fatalf("%s: %v\n%s", filepath.Base(ld), err, out)
				}
				prog, err := macho.Open(filepath.Join(dir, "prog"))
				if err != nil {
					t.Fatalf("the program: %v", err)
				}
				defer prog.Close()
				// Every function of both files is in the program.
				var names []string
				for _, s := range prog.Symtab.Syms {
					names = append(names, s.Name)
				}
				sort.Strings(names)
				for _, need := range []string{"_main", "_putl"} {
					if _, ok := slices.BinarySearch(names, need); !ok {
						t.Errorf("the program has no %s", need)
					}
				}
			})
		}
	}
}

// ── on a Mac ─────────────────────────────────────────────────────────────────

// runOnMac compiles each source with its compiler, links with the cc of the
// Mac, which must have nothing to say, and returns what the program prints.
func runOnMac(t *testing.T, srcs []string, ccs []abiCC) string {
	t.Helper()
	dir, objs := machoObjects(t, srcs, ccs)
	prog := filepath.Join(dir, "prog")
	if out, err := exec.Command("cc", append([]string{"-o", prog}, objs...)...).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	} else if len(out) > 0 {
		t.Errorf("cc links, and says:\n%s", out)
	}
	cmd := exec.Command(prog)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s", err, out)
	}
	return string(out)
}

// TestMacOSRunHello is M1 of GAST-144: gaston compiles a program, the cc of
// the Mac links it, and it runs. Apple's tools read the object file.
func TestMacOSRunHello(t *testing.T) {
	needMac(t)
	got := runOnMac(t, []string{"testdata/mac/hello.c"}, []abiCC{abiGastonMachO(t)})
	if want := "hello\nhello from gaston on macOS: 42 1.5 alone\n"; got != want {
		t.Errorf("the program prints %q, want %q", got, want)
	}
	dir, objs := machoObjects(t, []string{"testdata/mac/hello.c"}, []abiCC{abiGastonMachO(t)})
	for _, tool := range [][]string{{"otool", "-rv"}, {"otool", "-l"}, {"nm", "-m"}, {"size", "-m"}} {
		r := runIn(t, dir, tool[0], append(tool[1:], objs[1])...)
		if r.status != 0 || r.stderr != "" {
			t.Errorf("%s: status %d\n%s", strings.Join(tool, " "), r.status, r.stderr)
		}
		t.Logf("%s:\n%s", strings.Join(tool, " "), r.stdout)
	}
}

// TestMacOSRunInterop: the programs of TestMacOSCallInterop, and one that
// calls the C library, as programs of macOS: for every pair of gaston, clang
// -O0 and clang -O2, what clang -O0 prints with itself.
func TestMacOSRunInterop(t *testing.T) {
	needMac(t)
	ccs := []abiCC{abiClangMachO("-O0", "GASTON"), abiGastonMachO(t), abiClangMachO("-O2", "GASTON")}
	programs := append(macInteropPrograms(), []string{"testdata/mac/libc_caller.c", "testdata/mac/libc_callee.c"})
	for _, srcs := range programs {
		name := strings.TrimSuffix(filepath.Base(srcs[0]), "_caller.c")
		if name == "edge" {
			continue // it makes a system call of Linux by its number (svc 0), which the kernel of a Mac kills it for
		}
		t.Run(name, func(t *testing.T) {
			pairsAgree(t, runOnMac, ccs, srcs)
		})
	}
}

// TestMacOSRunRandom: the functions with random signatures of
// TestMacOSCallRandom, between gaston and the clang of the Mac.
func TestMacOSRunRandom(t *testing.T) {
	needMac(t)
	ccs := []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}
	checkCallPrograms(t, runOnMac, ccs, callSeeds(12), 12, true)
}

// TestMacOSRunTypes: TestMacOSTypesInCode with the clang of the Mac.
func TestMacOSRunTypes(t *testing.T) {
	needMac(t)
	srcs := []string{"testdata/mac/chars.c"}
	want := runOnMac(t, srcs, []abiCC{abiClangMachO("-O0")})
	if got := runOnMac(t, srcs, []abiCC{abiGastonMachO(t)}); got != want {
		t.Errorf("not what clang prints: %s", firstDifference(got, want))
	}
}
