package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loaders are the C libraries at hand, each with its loader: the host's, and,
// if they are built, musl's of gcc and of gaston. The latter are copied to the
// test's directory, where one file is both.
func (b *dynBench) loaders() []string {
	names := []string{"host"}
	for name, from := range map[string]string{
		"musl by gcc":    "build/musl-shared-ref/sysroot/lib/libc.so",
		"musl by gaston": "build/libmusl.so",
	} {
		if data, err := os.ReadFile(from); err == nil {
			dir := filepath.Join(b.dir, strings.ReplaceAll(name, " ", "-"))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "libc.so"), data, 0o755); err != nil {
				b.Fatal(err)
			}
			names = append(names, name)
		}
	}
	return names
}

func (b *dynBench) use(loader string) {
	b.libc, b.loader = hostLibc(b.T), hostLoader
	if loader != "host" {
		// The name of the library in the program is that of the command line.
		dir := filepath.Join(b.dir, strings.ReplaceAll(loader, " ", "-"))
		b.must("cp", filepath.Join(dir, "libc.so"), "libc.so")
		b.libc, b.loader = "libc.so", filepath.Join(dir, "libc.so")
	}
}

const loadWant = `plug 1 up
plug 2 up
thread 0: 2405
thread 1: 2571
thread 2: 2737
thread 3: 2903
main: 103 203 5
value1: 101
next: 1003
plug1.so: code 1 tls 1 dynamic 1 frames 1
found: 1
dladdr: 1 plug1.so bump1 1
dladdr: 1 need 1
self: 1, global: 1, local: 0
none: 0 0
`

// TestDynamicLoad: libraries that a program loads while it runs, with
// variables of threads that were there before, errno, RTLD_NEXT, dladdr and
// dl_iterate_phdr.
func TestDynamicLoad(t *testing.T) {
	b := newDynBench(t)
	compilers := []string{b.gaston}
	if b.gcc {
		compilers = append(compilers, "gcc")
	}
	var progs, plugs [][]string
	for _, cc := range compilers {
		flags := []string{"-fno-builtin"}
		if cc != b.gaston {
			flags = append(flags, "-fno-stack-protector", "-mno-outline-atomics") // no names of libgcc or of glibc's loader
		}
		progs = append(progs, []string{b.object(cc, "load", "", append(flags, "-fPIE")...)})
		// gcc's objects have the frames that dl_iterate_phdr leads to.
		plugs = append(plugs, []string{b.object(cc, "plug", "", append(flags, "-fPIC", "-DN=1")...), b.object(cc, "plug", "", append(flags, "-fPIC", "-DN=2")...)})
	}
	start := b.object(b.gaston, "start", "", "-fPIE")
	for _, loader := range b.loaders() {
		b.use(loader)
		for i, plug := range plugs {
			for _, linker := range compilers {
				b.link(linker, "-shared", "-o", "plug1.so", plug[0], b.libc)
				b.link(linker, "-shared", "-o", "plug2.so", plug[1], b.libc)
				for _, prog := range progs {
					for _, kind := range []string{"-pie", "-no-pie"} {
						b.link(b.gaston, b.executable(kind, prog[0], start, "-rdynamic")...)
						want := loadWant
						if loader != "host" {
							// See dynWant for the host's.
							want += "plug 2 down\nplug 1 down\n"
						}
						if compilers[i] == b.gaston {
							want = strings.Replace(want, "frames 1", "frames 0", 1)
						}
						b.run(strings.Join([]string{loader, plug[0], filepath.Base(linker), prog[0], kind}, ", "), want)
					}
				}
			}
		}
	}
}
