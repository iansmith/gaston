package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Shared libraries and dynamic executables (dynlink.go). The programs of
// testdata/dyn include no header, so the host's C library and its loader can
// run them; musl's own library is the business of cmd/libctest.

const hostLoader = "/lib/ld-linux-aarch64.so.1"

// hostLibc is the C library that belongs to it.
func hostLibc(t *testing.T) string {
	t.Helper()
	for _, p := range []string{"/lib/aarch64-linux-gnu/libc.so.6", "/lib64/libc.so.6", "/usr/lib/libc.so.6"} {
		if fileExists(p) && fileExists(hostLoader) {
			return p
		}
	}
	t.Skip("needs an AArch64 host with glibc")
	return ""
}

// dynBench compiles the programs of a test and links them.
type dynBench struct {
	*testing.T
	dir, gaston  string
	libc, loader string
	gcc          bool
}

func newDynBench(t *testing.T) *dynBench {
	b := &dynBench{T: t, dir: t.TempDir(), gaston: driverBin(t), libc: hostLibc(t), loader: hostLoader}
	_, err := exec.LookPath("gcc")
	b.gcc = err == nil
	return b
}

// must runs a command that has to succeed.
func (b *dynBench) must(name string, args ...string) string {
	b.Helper()
	got := runIn(b.T, b.dir, name, args...)
	if got.status != 0 {
		b.Fatalf("%s %s: %s", filepath.Base(name), strings.Join(args, " "), got.stderr)
	}
	return got.stdout
}

// object compiles testdata/dyn/NAME.c, or the text of a source, and returns the
// name of the object.
func (b *dynBench) object(compiler, name, text string, flags ...string) string {
	b.Helper()
	src, _ := filepath.Abs("testdata/dyn/" + name + ".c")
	if text != "" {
		src = filepath.Join(b.dir, name+".c")
		if err := os.WriteFile(src, []byte(text), 0o666); err != nil {
			b.Fatal(err)
		}
	}
	obj := name + strings.ReplaceAll(strings.Join(flags, ""), "/", "_") + "." + filepath.Base(compiler) + ".o"
	args := []string{"-c", "-w", "-o", obj, src}
	if compiler != b.gaston && !slices.Contains(flags, "-O2") {
		args = append(args, "-O0")
	}
	b.must(compiler, append(args, flags...)...)
	return obj
}

// link runs gaston's linker without the files of a sysroot, or gcc's.
func (b *dynBench) linkArgs(linker string, args ...string) (string, []string) {
	args = append([]string{"-nostdlib"}, args...)
	if linker == b.gaston {
		return linker, append([]string{"-musl"}, args...)
	}
	return linker, args
}

func (b *dynBench) link(linker string, args ...string) {
	b.Helper()
	name, args := b.linkArgs(linker, args...)
	b.must(name, args...)
}

// linkError links with gaston and wants a message.
func (b *dynBench) linkError(want string, args ...string) {
	b.Helper()
	name, args := b.linkArgs(b.gaston, args...)
	got := runIn(b.T, b.dir, name, args...)
	if got.status == 0 || !strings.Contains(got.stderr, want) {
		b.Errorf("%v: status %d, said %q, want %q", args, got.status, got.stderr, want)
	}
}

// executable are the arguments for one: what it is linked with besides its
// objects. The start-up code has to be from gaston, whose linker has _start.
func (b *dynBench) executable(kind string, inputs ...string) []string {
	return append(append([]string{kind, "-o", "prog"}, inputs...), "-Wl,-rpath,$ORIGIN", "-Wl,-dynamic-linker,"+b.loader, b.libc)
}

// The destructor does not run: glibc's loader passes the function that calls it
// to _start in X0, which the linker's _start does not keep. musl calls the
// destructors itself.
const dynWant = `constructor 9 3 5
108 one
122
11 11
124
7 1
same function: 1
interposed: 1 1001
4 3 77
absent: 0 0
`

// TestDynamicProgram links a program and a library from gaston's and gcc's
// objects, with gaston's and with GNU ld's linker, in every way that a
// program can be linked, and runs it.
func TestDynamicProgram(t *testing.T) {
	b := newDynBench(t)
	compilers := []string{b.gaston}
	if b.gcc {
		compilers = append(compilers, "gcc")
	}
	start := b.object(b.gaston, "start", "", "-fPIE")
	entry := []string{start}
	if b.gcc {
		// GNU ld has no _start of its own.
		src := filepath.Join(b.dir, "entry.S")
		if err := os.WriteFile(src, []byte(".globl _start\n_start: mov x29, #0\nmov x30, #0\nmov x0, sp\nb _start_c\n"), 0o666); err != nil {
			t.Fatal(err)
		}
		b.must("gcc", "-c", "-o", "entry.o", src)
		entry = append(entry, "entry.o")
	}
	type object struct{ name, mode string }
	var progs []object
	var libs []string
	for _, cc := range compilers {
		levels := []string{""}
		if cc == "gcc" {
			levels = append(levels, "-O2")
		}
		for _, o := range levels {
			flags := strings.Fields(o)
			libs = append(libs, b.object(cc, "lib", "", append(flags, "-fPIC")...))
			for _, mode := range []string{"-fno-pie", "-fPIE", "-fPIC", "-fpic", "-fPIC -fno-plt"} {
				progs = append(progs, object{b.object(cc, "prog", "", append(flags, strings.Fields(mode)...)...), mode})
			}
		}
	}
	runs := 0
	for _, lib := range libs {
		for _, libLinker := range compilers {
			for _, z := range []string{"lazy", "now"} {
				b.link(libLinker, "-shared", "-o", "lib.so", lib, "-Wl,-soname,lib.so", "-Wl,-z,"+z, b.libc)
				for _, p := range progs {
					for _, linker := range compilers {
						for _, kind := range []string{"-no-pie", "-pie"} {
							if kind == "-pie" && p.mode == "-fno-pie" {
								continue
							}
							inputs := append([]string{p.name, "lib.so", "-Wl,-z," + z}, entry[:1]...)
							if linker != b.gaston {
								inputs = append(inputs, entry[1:]...)
							}
							b.link(linker, b.executable(kind, inputs...)...)
							got := runIn(t, b.dir, filepath.Join(b.dir, "prog"))
							runs++
							if got.stdout != dynWant || got.status != 1 {
								t.Errorf("%s by %s, -z %s; %s %s by %s: status %d, printed\n%s%s", lib, filepath.Base(libLinker), z,
									p.name, kind, filepath.Base(linker), got.status, got.stdout, got.stderr)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d programs", runs)
}

// ldSymbols are what GNU ld defines in every executable and exports with
// -rdynamic; gaston defines them where an object refers to them.
var ldSymbols = map[string]bool{"__bss_end__": true, "__bss_start": true, "__bss_start__": true, "__end__": true,
	"_bss_end__": true, "_edata": true, "_end": true}

// describeDynamic lists what the loader reads of a file, without addresses and
// in an order that does not depend on the linker.
func describeDynamic(t *testing.T, path string) []string {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := []string{"type " + f.Type.String()}
	for _, tag := range []elf.DynTag{elf.DT_NEEDED, elf.DT_SONAME, elf.DT_RPATH, elf.DT_RUNPATH} {
		list, _ := f.DynString(tag)
		out = append(out, fmt.Sprintf("%v %v", tag, list))
	}
	for _, tag := range []elf.DynTag{elf.DT_FLAGS, elf.DT_FLAGS_1, elf.DT_INIT_ARRAYSZ, elf.DT_FINI_ARRAYSZ, elf.DT_PREINIT_ARRAYSZ, elf.DT_VERDEFNUM, elf.DT_VERNEEDNUM, elf.DT_SYMBOLIC} {
		list, _ := f.DynValue(tag)
		out = append(out, fmt.Sprintf("%v %v", tag, list))
	}
	defined := map[string]bool{}
	syms, err := f.DynamicSymbols()
	if err != nil {
		t.Fatal(err)
	}
	name := func(i uint32) string {
		if i == 0 {
			return ""
		}
		return " " + syms[i-1].Name
	}
	for _, s := range syms {
		if elf.ST_BIND(s.Info) == elf.STB_LOCAL {
			continue
		}
		if ldSymbols[s.Name] {
			continue
		}
		where, size := "defined", s.Size
		switch {
		case s.Section == elf.SHN_UNDEF && s.Value != 0:
			where, size = "PLT", 0
		case s.Section == elf.SHN_UNDEF:
			where, size = "undefined", 0
		case s.Section == elf.SHN_ABS:
			where = "absolute"
		}
		defined[s.Name] = where == "defined"
		line := fmt.Sprintf("symbol %s %s %v %v %d", s.Name, where, elf.ST_BIND(s.Info), elf.STV_DEFAULT+elf.SymVis(s.Other&3), size)
		if where != "undefined" || elf.ST_TYPE(s.Info) == elf.STT_TLS {
			line += " " + elf.ST_TYPE(s.Info).String()
		}
		out = append(out, line+" "+s.Library+" "+s.Version)
	}
	for _, sec := range f.Sections {
		if sec.Type != elf.SHT_RELA || sec.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		data, err := sec.Data()
		if err != nil {
			t.Fatal(err)
		}
		for ; len(data) >= 24; data = data[24:] {
			info := binary.LittleEndian.Uint64(data[8:])
			// The GOT entries for what the file defines itself: gaston computes
			// the address instead (linkreloc.go), GNU ld does not always.
			if typ := uint32(info); typ == rAArch64Relative || typ == rAArch64GlobDat && defined[strings.TrimSpace(name(uint32(info>>32)))] && f.Type == elf.ET_EXEC {
				continue
			}
			line := fmt.Sprintf("relocation %s%s", relocName(uint32(info)), name(uint32(info>>32)))
			if info>>32 != 0 {
				line += fmt.Sprintf("+%d", binary.LittleEndian.Uint64(data[16:]))
			}
			out = append(out, line)
		}
	}
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_LOAD, elf.PT_NOTE, elf.PT_PHDR:
		case elf.PT_INTERP, elf.PT_TLS:
			out = append(out, fmt.Sprintf("segment %v %v %d", p.Type, p.Flags, p.Memsz))
		default:
			out = append(out, fmt.Sprintf("segment %v %v", p.Type, p.Flags))
		}
	}
	slices.Sort(out)
	return out
}

// sameAsLd links with both linkers and compares what the loader sees. allowed
// are the differences that are meant, "+" for a line that only gaston has.
func (b *dynBench) sameAsLd(what string, allowed []string, args ...string) {
	b.Helper()
	if !slices.Contains(args, "-Wl,-z,now") {
		args = append(args, "-Wl,-z,lazy") // some gccs ask for now
	}
	if !b.gcc {
		return
	}
	b.link(b.gaston, append([]string{"-o", "by-gaston"}, args...)...)
	b.link("gcc", append([]string{"-o", "by-ld"}, args...)...)
	got, want := describeDynamic(b.T, filepath.Join(b.dir, "by-gaston")), describeDynamic(b.T, filepath.Join(b.dir, "by-ld"))
	count := map[string]int{}
	for _, l := range got {
		count[l]++
	}
	for _, l := range want {
		count[l]--
	}
	var diff []string
	for l, n := range count {
		for ; n > 0; n-- {
			diff = append(diff, "+"+strings.TrimSpace(l))
		}
		for ; n < 0; n++ {
			diff = append(diff, "-"+strings.TrimSpace(l))
		}
	}
	slices.SortFunc(diff, func(a, b string) int { return cmp.Compare(a[1:], b[1:]) })
	slices.SortFunc(allowed, func(a, b string) int { return cmp.Compare(a[1:], b[1:]) })
	if !slices.Equal(diff, allowed) {
		b.Errorf("%s: gaston (+) and GNU ld (-) differ in\n  %s", what, strings.Join(diff, "\n  "))
	}
}

func TestDynamicSameAsLd(t *testing.T) {
	b := newDynBench(t)
	if !b.gcc {
		t.Skip("no gcc")
	}
	b.must("gcc", "-c", "-o", "entry.o", "-xassembler", "/dev/null")
	for _, cc := range []string{b.gaston, "gcc"} {
		lib := b.object(cc, "lib", "", "-fPIC")
		who := filepath.Base(cc) + "'s object "
		for _, opts := range []string{"", "-Wl,-Bsymbolic", "-Wl,-Bsymbolic-functions", "-Wl,-z,now", "-Wl,-z,nodelete,-z,origin,-z,initfirst",
			"-Wl,-rpath,/x:/y,-rpath,/z", "-Wl,-rpath,/x,--disable-new-dtags", "-Wl,-z,norelro"} {
			args := append([]string{"-shared", lib, "-Wl,-soname,lib.so", b.libc}, strings.Fields(opts)...)
			var allowed []string
			if opts == "-Wl,-Bsymbolic" {
				// The library's own object: with its name or without.
				allowed = []string{"+relocation R_AARCH64_TLSDESC", "-relocation R_AARCH64_TLSDESC tv+0"}
			}
			b.sameAsLd(who+opts, allowed, args...)
		}
		b.link(b.gaston, "-shared", "-o", "lib.so", lib, "-Wl,-soname,lib.so", b.libc)
		start := b.object(b.gaston, "start", "", "-fPIE")
		for _, mode := range []string{"-fno-pie", "-fPIE", "-fPIC"} {
			prog := b.object(cc, "prog", "", mode)
			for _, kind := range []string{"-no-pie", "-pie", "-no-pie -rdynamic", "-pie -Wl,-z,now", "-pie -Wl,--as-needed"} {
				if mode == "-fno-pie" && strings.HasPrefix(kind, "-pie") {
					continue
				}
				args := append(strings.Fields(kind), prog, start, "lib.so", "-Wl,-e,main", "-Wl,-dynamic-linker,"+b.loader, b.libc)
				var allowed []string
				if strings.HasPrefix(kind, "-no-pie") && mode != "-fno-pie" {
					// An address in the data that no code takes directly: GNU ld
					// has it be that of the PLT entry, for all, all the same.
					allowed = []string{"+relocation R_AARCH64_ABS64 next+0", "+symbol next undefined STB_GLOBAL STV_DEFAULT 0",
						"-symbol next PLT STB_GLOBAL STV_DEFAULT 0 STT_FUNC"}
				}
				b.sameAsLd(who+mode+" "+kind, allowed, args...)
			}
		}
	}
}
