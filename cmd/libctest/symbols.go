package main

import (
	"bufio"
	"debug/elf"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"gaston/internal/muslsrc"
)

// Which file defines a symbol is read from the objects of the gcc reference
// build; why gaston has no object for that file, from muslbuild's report.

// definitions maps every global or weak symbol of the objects to the label of
// its object. A strong definition wins over a weak one.
func definitions(objects map[string]string) (map[string]string, error) {
	out := map[string]string{}
	strong := map[string]bool{}
	for _, label := range sortedKeys(objects) {
		f, err := elf.Open(objects[label])
		if err != nil {
			return nil, err
		}
		syms, err := f.Symbols()
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", objects[label], err)
		}
		for _, s := range syms {
			bind := elf.ST_BIND(s.Info)
			if s.Section == elf.SHN_UNDEF || s.Name == "" || bind == elf.STB_LOCAL || strong[s.Name] {
				continue
			}
			out[s.Name] = label
			strong[s.Name] = bind == elf.STB_GLOBAL
		}
	}
	return out, nil
}

// reportEntry is one line of build/musl-report.txt.
type reportEntry struct{ status, detail string }

func readMuslReport(file string) (map[string]reportEntry, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]reportEntry{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if p := strings.SplitN(sc.Text(), "\t", 3); len(p) == 3 && !strings.HasPrefix(p[0], "#") {
			out[p[1]] = reportEntry{p[0], p[2]}
		}
	}
	return out, sc.Err()
}

// muslTree is what is known of the files of libc.a.
type muslTree struct {
	sources []string // of the gcc libc.a and crt objects, from libc-objects.txt
	sel     map[string]muslsrc.File
	report  map[string]reportEntry
	symbols map[string]string // symbol → gcc source file
}

func refObject(ref, src string) string {
	ext := ".lo" // gcc's libc.a holds the PIC objects
	if strings.HasPrefix(src, "crt/") {
		ext = ".o"
	}
	return filepath.Join(ref, "musl-build", "obj", filepath.FromSlash(strings.TrimSuffix(src, path.Ext(src))+ext))
}

func loadMuslTree(l layout) (*muslTree, error) {
	list, err := os.ReadFile(filepath.Join(l.root, "third-party", "musl", "reference", "libc-objects.txt"))
	if err != nil {
		return nil, err
	}
	t := &muslTree{sources: strings.Fields(string(list)), sel: map[string]muslsrc.File{}}
	sel, err := muslsrc.Select(filepath.Join(l.root, "musl"))
	if err != nil {
		return nil, err
	}
	for _, f := range sel.Files {
		t.sel[f.Path] = f
	}
	if t.report, err = readMuslReport(filepath.Join(l.root, "build", "musl-report.txt")); err != nil {
		return nil, err
	}
	objects := map[string]string{}
	for _, src := range t.sources {
		if obj := refObject(l.ref, src); !strings.HasPrefix(src, "crt/") {
			if !exists(obj) {
				return nil, fmt.Errorf("%s is missing: run third-party/musl/reference.sh", obj)
			}
			objects[src] = obj
		}
	}
	t.symbols, err = definitions(objects)
	return t, err
}

func isAsm(src string) bool { return path.Ext(src) != ".c" }

// gastonSource is the C file whose gaston object stands for the reference's
// object of src; empty when gaston has none because the linker emits it.
func (t *muslTree) gastonSource(src string) string {
	f, ok := t.sel[src]
	switch {
	case ok && f.Class == muslsrc.ReplacedBy:
		return f.By
	case ok && f.Class == muslsrc.LinkerEmitted:
		return ""
	case isAsm(src): // deferred assembly: the generic file is built
		dir, base := path.Split(src)
		return path.Join(path.Dir(path.Clean(dir)), strings.TrimSuffix(base, path.Ext(base))+".c")
	}
	return src
}

// whyMissing names the musl file that should have defined sym and says what
// became of it.
func (t *muslTree) whyMissing(sym string) (file, why string) {
	ref, ok := t.symbols[sym]
	if !ok {
		return "(not in the gcc libc.a)", "not a musl symbol"
	}
	file = t.gastonSource(ref)
	if file == "" {
		return ref, "the linker should emit it (muslprims.go)"
	}
	e, ok := t.report[file]
	switch {
	case !ok:
		return file, "not in build/musl-report.txt"
	case e.status == "failed":
		return file, "does not compile: " + e.detail
	case e.status == "ok":
		return file, "compiles, but its object does not define the symbol"
	}
	return file, e.status + ": " + e.detail
}

// longDoubleFuncs lists the functions of musl's public headers with long
// double in their declaration.
func longDoubleFuncs(includeDir string) ([]string, error) {
	var out []string
	headers, err := filepath.Glob(filepath.Join(includeDir, "*.h"))
	if err != nil {
		return nil, err
	}
	for _, h := range headers {
		data, err := os.ReadFile(h)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if m := longDoubleDecl.FindStringSubmatch(line); m != nil && strings.Contains(line, "long double") {
				out = append(out, m[1])
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
