package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// picModes are the ways to compile testdata/pic/symbols.c.
var picModes = []string{
	"", "-fPIC", "-fPIE", "-fPIC -fvisibility=hidden", "-fPIC -fno-plt", "-fPIC -ftls-model=initial-exec",
	"-fPIE -ftls-model=local-exec", "-fPIC -ftls-model=local-dynamic",
}

// functionRelocs lists, for each function of an object in the order of the
// file, the relocations of its code, without the prefix of their names. The
// symbol, which the function's name tells, is left out.
func functionRelocs(t *testing.T, path string) []string {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	text := slices.IndexFunc(f.Sections, func(s *elf.Section) bool { return s.Name == ".text" })
	rela := f.Section(".rela.text")
	if text < 0 || rela == nil {
		t.Fatalf("%s: no relocated code", path)
	}
	data, err := rela.Data()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	slices.SortFunc(syms, func(a, b elf.Symbol) int { return cmp.Compare(a.Value, b.Value) })
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) != elf.STT_FUNC || int(s.Section) != text ||
			!strings.HasPrefix(s.Name, "a_") && !strings.HasPrefix(s.Name, "c_") {
			continue
		}
		var list []string
		for r := data; len(r) >= 24; r = r[24:] {
			if off := binary.LittleEndian.Uint64(r); off >= s.Value && off < s.Value+s.Size {
				list = append(list, strings.TrimPrefix(relocName(uint32(binary.LittleEndian.Uint64(r[8:]))), "R_AARCH64_"))
			}
		}
		out = append(out, s.Name+": "+strings.Join(list, " "))
	}
	return out
}

// TestPICRelocations compares how the code refers to each kind of symbol with
// gcc 13 -O0. testdata/pic/gcc.txt has what gcc does; with GASTON_CHECK_GCC
// it is compared with gcc itself, and with GASTON_UPDATE_PIC written.
func TestPICRelocations(t *testing.T) {
	const want = "testdata/pic/gcc.txt"
	dir := t.TempDir()
	src, _ := filepath.Abs("testdata/pic/symbols.c")
	list := func(compiler string) string {
		var b strings.Builder
		for _, mode := range picModes {
			args := append(strings.Fields(mode), "-c", "-o", "x.o", src)
			if compiler == "gcc" {
				args = append(args, "-O0")
				if mode == "" {
					args = append(args, "-fno-pie")
				}
			}
			if got := runIn(t, dir, compiler, args...); got.status != 0 {
				t.Fatalf("%s %v: %s", compiler, args, got.stderr)
			}
			fmt.Fprintf(&b, "[%s]\n%s\n", mode, strings.Join(functionRelocs(t, filepath.Join(dir, "x.o")), "\n"))
		}
		return b.String()
	}
	if os.Getenv("GASTON_UPDATE_PIC") != "" {
		if err := os.WriteFile(want, []byte(list("gcc")), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if checkGcc() && list("gcc") != string(data) {
		t.Errorf("%s is not what gcc does", want)
	}
	gcc := strings.Split(string(data), "\n")
	gaston := strings.Split(list(driverBin(t)), "\n")
	if len(gcc) != len(gaston) {
		t.Fatalf("%d lines, want %d", len(gaston), len(gcc))
	}
	mode := ""
	for i, got := range gaston {
		if strings.HasPrefix(got, "[") {
			mode = got
		}
		name, _, _ := strings.Cut(got, ":")
		w := gcc[i]
		switch {
		case mode == "[]" && slices.Contains([]string{"a_wext", "a_whext", "a_fwext", "a_fwhext"}, name):
			// gcc loads the address of an undefined weak symbol from the GOT,
			// which a static link has none of (pic.go).
			w = name + ": ADR_PREL_PG_HI21 ADD_ABS_LO12_NC"
		case got == name+": " && w == name+": CALL26":
			// A call of a function in the same file that no other can replace
			// needs no relocation.
			mayBeReplaced := strings.HasPrefix(mode, "[-fPIC") && !strings.Contains(mode, "hidden")
			if name == "c_fwdef" || mayBeReplaced && name == "c_fdef" {
				if !strings.HasPrefix(mode, "[-fPIE") {
					break
				}
			}
			w = got
		}
		if got != w {
			t.Errorf("%s %s\nwant %s", mode, got, w)
		}
	}
}

// TestPICThreadStatic links thread-local objects that are reached by every
// model, from gaston's and from gcc's code, into a static program, where they
// all come down to a constant.
func TestPICThreadStatic(t *testing.T) {
	bin := driverBin(t)
	lib, err := filepath.Abs(buildLibgastonc(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	want, err := os.ReadFile("testdata/pic/tls.out")
	if err != nil {
		t.Fatal(err)
	}
	compilers := map[string]string{"gaston": bin}
	if _, err := os.Stat("/usr/bin/gcc"); err == nil {
		compilers["gcc"] = "gcc"
	}
	for _, mode := range []string{"-fno-pie", "-fPIE", "-fPIC", "-fPIC -ftls-model=initial-exec"} {
		var objs [2]map[string]string
		for i, name := range []string{"a", "b"} {
			objs[i] = map[string]string{}
			src, _ := filepath.Abs("testdata/pic/tls_" + name + ".c")
			for who, cc := range compilers {
				if who == "gcc" && name == "a" {
					continue // it includes a header, and glibc's is not gaston's
				}
				obj := who + "_" + name + ".o"
				if got := runIn(t, dir, cc, append(strings.Fields(mode), "-c", "-o", obj, src)...); got.status != 0 {
					t.Fatalf("%s %s: %s", who, mode, got.stderr)
				}
				objs[i][who] = obj
			}
		}
		for _, a := range objs[0] {
			for _, b := range objs[1] {
				if got := runIn(t, dir, bin, "-o", "prog", a, b, lib); got.status != 0 {
					t.Fatalf("%s: %s %s: %s", mode, a, b, got.stderr)
				}
				if got := runIn(t, dir, filepath.Join(dir, "prog")); got.stdout != string(want) || got.status != 0 {
					t.Errorf("%s: %s %s: status %d, printed\n%s", mode, a, b, got.status, got.stdout)
				}
			}
		}
	}
}
