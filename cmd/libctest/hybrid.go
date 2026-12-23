package main

import (
	"debug/elf"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Hybrid mode: gaston compiles tests and library, the gcc reference supplies
// every object gaston has none for, and GNU ld links.

//go:embed shim/start.S
var startShim []byte

//go:embed shim/prims.S
var primsShim []byte

// unit is one object of libc.a or the startup code, with the two compilers'
// versions of it.
type unit struct {
	name   string // the reference's source file
	gaston string // empty when the reference's object is used
	source string // the file gaston compiled for it
	ref    string
	why    string // why gaston is empty
	group  string // units that are only ever replaced together
}

// key is what replacing a unit is asked for by.
func (u unit) key() string {
	if u.group != "" {
		return u.group
	}
	return u.name
}

// The objects of libc.a with long double in their source call one another with
// it, and the two compilers pass it differently. All of them therefore come
// from one compiler: from gcc while any of them does not compile with gaston,
// otherwise from either, together.
const longDoubleSet = "long double set"

var longDoubleType = regexp.MustCompile(`\blong\s+double\b`)

// joinLongDouble marks the units of the set and returns the files that keep it
// on gcc's side. Complex functions call into the set and nothing calls them, and
// gaston never builds them, so they do not count.
func joinLongDouble(units []unit, uses func(name string) bool) (missing []string) {
	for i := range units {
		u := &units[i]
		if isAsm(u.name) || strings.HasPrefix(u.name, "src/complex/") || !uses(u.name) {
			continue
		}
		u.group = longDoubleSet
		if u.gaston == "" {
			missing = append(missing, u.name)
		}
	}
	if len(missing) > 0 {
		for i := range units {
			if units[i].group == longDoubleSet && units[i].gaston != "" {
				units[i].gaston, units[i].why = "", longDoubleSet
			}
		}
	}
	return missing
}

// crtUnit is the startup object: gcc -static links Scrt1.o, gaston crt1.o.
const crtUnit = "crt/crt1.c"

type hybrid struct {
	l        layout
	units    []unit
	start    string // assembled start.S
	prims    string // assembled prims.S
	crti     string
	crtn     string
	crtbegin string
	crtend   string
	// ldMissing are the long double files gaston cannot compile.
	ldMissing []string
}

func gccFile(name string) (string, error) {
	out, err := exec.Command("gcc", "-print-file-name="+name).Output()
	if err != nil {
		return "", fmt.Errorf("gcc: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func newHybrid(l layout, t *muslTree) (*hybrid, error) {
	h := &hybrid{l: l}
	shimDir := filepath.Join(l.work, "shim")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		return nil, err
	}
	for _, s := range []struct {
		name string
		text []byte
		obj  *string
	}{{"start", startShim, &h.start}, {"prims", primsShim, &h.prims}} {
		src := filepath.Join(shimDir, s.name+".S")
		*s.obj = filepath.Join(shimDir, s.name+".o")
		if err := os.WriteFile(src, s.text, 0o644); err != nil {
			return nil, err
		}
		if out, err := exec.Command("gcc", "-c", "-o", *s.obj, src).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("assemble %s: %v: %s", s.name, err, out)
		}
	}
	var err error
	if h.crtbegin, err = gccFile("crtbeginS.o"); err != nil {
		return nil, err
	}
	if h.crtend, err = gccFile("crtendS.o"); err != nil {
		return nil, err
	}
	h.crti = refObject(l.ref, "crt/aarch64/crti.s")
	h.crtn = refObject(l.ref, "crt/aarch64/crtn.s")

	gastonObj := func(src string) (string, string) {
		if e := t.report[src]; e.status != "ok" {
			if e.status == "failed" {
				return "", "does not compile"
			}
			return "", "not built by gaston"
		}
		return filepath.Join(l.root, "build", "musl-obj", filepath.FromSlash(strings.TrimSuffix(src, ".c")+".o")), ""
	}
	crt := unit{name: crtUnit, ref: refObject(l.ref, "crt/Scrt1.c")}
	crt.gaston, crt.why = gastonObj(crtUnit)
	h.units = append(h.units, crt)
	for _, src := range t.sources {
		if strings.HasPrefix(src, "crt/") {
			continue
		}
		u := unit{name: src, ref: refObject(l.ref, src)}
		if isAsm(src) {
			u.why = "assembly source"
		} else if g := t.gastonSource(src); g != "" {
			u.source = g
			u.gaston, u.why = gastonObj(g)
		} else {
			u.why = "emitted by the linker"
		}
		h.units = append(h.units, u)
	}
	h.ldMissing = joinLongDouble(h.units, func(name string) bool {
		src, err := os.ReadFile(filepath.Join(l.root, "musl", filepath.FromSlash(name)))
		return err == nil && longDoubleType.Match(src)
	})
	return h, nil
}

// objects picks each unit's object, taking the reference's for those replaced.
func (h *hybrid) objects(replaced map[string]bool) (crt []string, lib []string) {
	for _, u := range h.units {
		obj := u.gaston
		if obj == "" || replaced[u.key()] {
			obj = u.ref
		}
		switch {
		case u.name != crtUnit:
			lib = append(lib, obj)
		case obj == u.ref:
			crt = []string{obj}
		default:
			crt = []string{obj, h.start}
		}
	}
	return crt, lib
}

// link prepares the library in dir and returns how to link against it.
func (h *hybrid) link(dir string, replaced map[string]bool) (*gnuLink, error) {
	crt, lib := h.objects(replaced)
	libc := filepath.Join(dir, "libc-hybrid.a")
	if err := os.Remove(libc); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	// q appends without replacing members of the same name.
	if out, err := exec.Command("ar", append([]string{"qcs", libc}, lib...)...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ar: %v: %s", err, out)
	}
	return &gnuLink{
		Start: append(crt, h.prims, h.crti, h.crtbegin),
		Group: []string{libc},
		End:   []string{h.crtend, h.crtn},
	}, nil
}

// describe names the files behind a unit, as bisection reports them.
func (h *hybrid) describe(unit string) string {
	name, isMusl := strings.CutPrefix(unit, "musl:")
	if !isMusl {
		return unit
	}
	var members []string
	for _, u := range h.units {
		if u.key() != name {
			continue
		}
		if u.source != "" && u.source != u.name {
			return fmt.Sprintf("musl:%s (stands for the reference's %s)", u.source, u.name)
		}
		members = append(members, u.name)
	}
	if name == longDoubleSet {
		return fmt.Sprintf("musl:%s, %d files that cannot be separated: %s", name, len(members), strings.Join(members, " "))
	}
	return unit
}

// wholeLink links every object of the hybrid library into one program, so that
// GNU ld applies every relocation of every gaston object, and returns what it
// complained about. mainObj supplies main.
func (h *hybrid) wholeLink(dir, mainObj string) ([]string, error) {
	g, err := h.link(dir, nil)
	if err != nil {
		return nil, err
	}
	g.Group = append(append([]string{"-Wl,--whole-archive"}, g.Group...), "-Wl,--no-whole-archive")
	var diag strings.Builder
	cfg := ccConfig{GNU: g, Timeout: linkTimeout}
	err = cfg.link(filepath.Join(dir, "whole"), []string{mainObj}, io.Discard, &diag)
	if _, isExit := err.(*exec.ExitError); err != nil && !isExit {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(diag.String(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, h.l.trimPaths(line))
		}
	}
	return out, nil
}

// The long double of gcc is binary128 and that of the gaston-built musl is
// not, so a test that passes one across the boundary means nothing here.

var (
	longDoubleDecl = regexp.MustCompile(`\b([a-z_][a-z0-9_]*)\s*\(`)
	longDoubleText = regexp.MustCompile(`\blong\s+double\b|%[-+ #0-9.*]*L[aefgAEFG]|\bLDBL_`)
)

// usesLongDouble says why a test's source or gaston object involves long
// double, or returns "".
func usesLongDouble(source []byte, object string, funcs []string) string {
	if m := longDoubleText.Find(source); m != nil {
		return "source has " + string(m)
	}
	f, err := elf.Open(object)
	if err != nil {
		return ""
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		return ""
	}
	for _, s := range syms {
		// musl's classification macros refer to __fpclassifyl and friends
		// from branches that a double argument never takes.
		if strings.HasPrefix(s.Name, "__") {
			continue
		}
		if _, ok := slices.BinarySearch(funcs, s.Name); ok && s.Section == elf.SHN_UNDEF {
			return "calls " + s.Name
		}
	}
	return ""
}

// longDoubleFromGCC lists the objects of the long double set that gaston
// compiles but that are taken from gcc with the rest of the set.
func (h *hybrid) longDoubleFromGCC() []string {
	var out []string
	for _, u := range h.units {
		if u.why == longDoubleSet {
			out = append(out, u.name)
		}
	}
	return out
}

// linkTimeout bounds one link during bisection.
const linkTimeout = time.Minute

func linkHybrid(g *gnuLink, out string, inputs []string) (bool, error) {
	cfg := ccConfig{GNU: g, Timeout: linkTimeout}
	var diag strings.Builder
	err := cfg.link(out, inputs, io.Discard, &diag)
	if _, isExit := err.(*exec.ExitError); err != nil && !isExit {
		return false, err
	}
	return err == nil, nil
}
