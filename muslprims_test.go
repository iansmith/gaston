package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

// listing renders code as one line per word, a "name:" line before the word a
// global symbol marks, and the target's name after a branch to a global symbol.
func listing(words []uint32, symbols map[string]int, targets map[int]string) string {
	at := map[int][]string{}
	for name, i := range symbols {
		at[i] = append(at[i], name)
	}
	var b strings.Builder
	for i, w := range words {
		sort.Strings(at[i])
		for _, name := range at[i] {
			fmt.Fprintf(&b, "%s:\n", name)
		}
		if target, ok := targets[i]; ok {
			if w>>26 == 0x05 || w>>26 == 0x25 {
				w &^= 0x3FFFFFF // b, bl
			} else {
				w &^= 0x7FFFF << 5 // cbz, cbnz, b.cond
			}
			fmt.Fprintf(&b, "\t%08x %s\n", w, target)
		} else {
			fmt.Fprintf(&b, "\t%08x\n", w)
		}
	}
	return b.String()
}

// primListing renders the routines that define the given symbols, in the order
// of the symbols.
func primListing(t *testing.T, symbols []string) string {
	t.Helper()
	table := slices.Concat(muslPrims, ldsoPrims)
	var prims []muslPrim
	for _, sym := range symbols {
		i := slices.IndexFunc(table, func(p muslPrim) bool { return slices.Contains(p.routine().symbols(), sym) })
		if i < 0 {
			t.Errorf("no routine defines %s", sym)
		} else if !slices.ContainsFunc(prims, func(p muslPrim) bool { return p.name == table[i].name }) {
			prims = append(prims, table[i])
		}
	}
	cb := newCodeBuilder(nil)
	for _, p := range prims {
		for _, name := range append([]string{p.name}, p.aliases...) {
			cb.defineLabel(name)
		}
		p.emit(cb)
	}
	globals := map[string]int{}
	for _, p := range prims {
		for _, name := range p.routine().symbols() {
			globals[name] = cb.labels[name]
		}
	}
	targets := map[int]string{}
	for _, fx := range cb.fixups {
		if _, local := cb.labels[fx.label]; !local {
			cb.labels[fx.label] = fx.at
		}
		if !strings.HasPrefix(fx.label, ".L") {
			targets[fx.at] = fx.label
		}
	}
	if err := cb.applyFixups(); err != nil {
		t.Fatal(err)
	}
	return listing(cb.instrs, globals, targets)
}

// asmListing compiles or assembles a file of musl with gcc and renders its text.
func asmListing(t *testing.T, gcc, src string) string {
	t.Helper()
	obj := filepath.Join(t.TempDir(), "ref.o")
	if out, err := exec.Command(gcc, "-O2", "-c", "-o", obj, src).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint32, len(text)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(text[i*4:])
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	globals := map[string]int{}
	for _, s := range syms {
		if elf.ST_BIND(s.Info) == elf.STB_GLOBAL && s.Section != elf.SHN_UNDEF {
			globals[s.Name] = int(s.Value / 4)
		}
	}
	targets := map[int]string{}
	if rela := f.Section(".rela.text"); rela != nil {
		raw, err := rela.Data()
		if err != nil {
			t.Fatal(err)
		}
		for ; len(raw) >= 24; raw = raw[24:] {
			off, info := binary.LittleEndian.Uint64(raw), binary.LittleEndian.Uint64(raw[8:])
			targets[int(off/4)] = syms[info>>32-1].Name
		}
	}
	return listing(words, globals, targets)
}

// listingSymbols returns the global symbols of a listing in order.
func listingSymbols(l string) []string {
	var out []string
	for _, line := range strings.Split(l, "\n") {
		if name, ok := strings.CutSuffix(line, ":"); ok {
			out = append(out, name)
		}
	}
	return out
}

const primsGolden = "testdata/muslprims.golden"

// TestMuslPrimsMatchSource: the routines that stand for a source file of musl
// have exactly its symbols and instructions. The reference is what gcc makes of
// the files, .s and C with inline asm; with gcc and the vendored tree present, it
// is checked too, and so is that no linker-emitted file of the selection lacks a
// routine.
// Set UPDATE_PRIMS=1 to rewrite it.
func TestMuslPrimsMatchSource(t *testing.T) {
	gcc, gccErr := exec.LookPath("gcc")
	sel, selErr := muslsrc.Select("musl")
	if gccErr == nil && selErr == nil {
		var b strings.Builder
		for _, f := range sel.Sources(muslsrc.LinkerEmitted) {
			if strings.HasPrefix(f.Path, "crt/") {
				continue // _init and _fini: fragments of a frame, see muslPrims
			}
			fmt.Fprintf(&b, "== %s\n%s", f.Path, asmListing(t, gcc, filepath.Join("musl", f.Path)))
		}
		if os.Getenv("UPDATE_PRIMS") != "" {
			if err := os.WriteFile(primsGolden, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if golden, err := os.ReadFile(primsGolden); err != nil || string(golden) != b.String() {
			t.Errorf("%s is not what gcc makes of musl's files (%v)", primsGolden, err)
		}
	}

	golden, err := os.ReadFile(primsGolden)
	if err != nil {
		t.Fatal(err)
	}
	files := strings.Split(string(golden), "== ")[1:]
	if len(files) != 42 {
		t.Errorf("%d files in %s, want 42", len(files), primsGolden)
	}
	for _, file := range files {
		name, want, _ := strings.Cut(file, "\n")
		if got := primListing(t, listingSymbols(want)); got != want {
			t.Errorf("%s: got\n%swant\n%s", name, got, want)
		}
	}
}

// TestMuslPrimSymbolsUnique: no two routines define the same symbol, and a
// routine's references do not include its own symbols.
func TestMuslPrimSymbolsUnique(t *testing.T) {
	seen := map[string]string{}
	for _, p := range muslPrims {
		for _, sym := range p.routine().symbols() {
			if other, dup := seen[sym]; dup {
				t.Errorf("%s defined by %s and %s", sym, other, p.name)
			}
			seen[sym] = p.name
			if slices.Contains(p.refs, sym) {
				t.Errorf("%s refers to its own symbol %s", p.name, sym)
			}
		}
	}
}
