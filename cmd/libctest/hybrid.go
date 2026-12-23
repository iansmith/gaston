package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Hybrid runs cross-check the pure one: gaston must not merely agree with
// itself. GNU ld links what one compiler made of the tests against what the
// other made of the library:
//
//	gcc-tests  the reference's musl-gcc compiles the tests; they link with
//	           gaston's libmusl.a, crt1.o and linker-emitted routines
//	gcc-libc   gaston compiles the tests; they link with the reference's
//	           libc.a and startup files
//
// The same units, one object of libc.a each, are what bisection and the
// single-replacement check exchange between the two libraries.

const (
	modePure     = "pure"
	modeGCCTests = "gcc-tests"
	modeGCCLibc  = "gcc-libc"
)

// unit is one object of libc.a or the startup code, with the two compilers'
// versions of it.
type unit struct {
	name   string   // the reference's source file
	source string   // the file gaston compiled for it
	gaston string   // gaston's object; empty when the linker emits it
	ref    string   // the reference's object
	prims  []string // the emitted routines that stand for ref
	group  string   // units that are only ever replaced together
}

// key is what replacing a unit is asked for by.
func (u unit) key() string {
	if u.group != "" {
		return u.group
	}
	return u.name
}

// The objects of libc.a with long double in their source call one another with
// it, and the two compilers pass it differently, so they are replaced together.
const longDoubleSet = "long double set"

var longDoubleType = regexp.MustCompile(`\blong\s+double\b`)

// joinLongDouble marks the units of the set. Complex functions call into the
// set, nothing calls them, and gaston does not build them.
func joinLongDouble(units []unit, uses func(name string) bool) {
	for i := range units {
		if u := &units[i]; !isAsm(u.name) && !strings.HasPrefix(u.name, "src/complex/") && uses(u.name) {
			u.group = longDoubleSet
		}
	}
}

// crtUnit is the startup object: gcc -static links Scrt1.o, gaston crt1.o.
const crtUnit = "crt/crt1.c"

const primLibName = "libprims.a"

type hybrid struct {
	l       layout
	units   []unit
	prims   string // directory with one object per emitted routine
	primLib string // the same as an archive
}

func gccFile(name string) (string, error) {
	out, err := exec.Command("gcc", "-print-file-name="+name).Output()
	if err != nil {
		return "", fmt.Errorf("gcc: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// archive makes a GNU archive; members of the same name are all kept.
func archive(lib string, objs []string) error {
	if err := os.Remove(lib); err != nil && !os.IsNotExist(err) {
		return err
	}
	if out, err := exec.Command("ar", append([]string{"qcs", lib}, objs...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("ar: %v: %s", err, out)
	}
	return nil
}

// exportPrims has the root package's TestExportMuslPrims write the routines
// gaston's linker emits, and archives them.
func (h *hybrid) exportPrims() error {
	h.prims = filepath.Join(h.l.work, "prims")
	h.primLib = filepath.Join(h.prims, primLibName)
	if err := os.MkdirAll(h.prims, 0o755); err != nil {
		return err
	}
	cmd := exec.Command("go", "test", "-count=1", "-run", "^TestExportMuslPrims$", ".")
	cmd.Dir = h.l.root
	cmd.Env = append(os.Environ(), "GASTON_EXPORT_PRIMS="+h.prims)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("export of the linker-emitted routines: %v\n%s", err, out)
	}
	objs, err := filepath.Glob(filepath.Join(h.prims, "*.o"))
	if err != nil {
		return err
	}
	if len(objs) == 0 {
		return fmt.Errorf("no routine was exported to %s", h.prims)
	}
	return archive(h.primLib, objs)
}

func newHybrid(l layout, t *muslTree) (*hybrid, error) {
	h := &hybrid{l: l}
	if err := h.exportPrims(); err != nil {
		return nil, err
	}
	gastonObj := func(src string) string {
		if t.report[src].status != "ok" {
			return ""
		}
		return filepath.Join(l.musl, "musl-obj", filepath.FromSlash(strings.TrimSuffix(src, ".c")+".o"))
	}
	h.units = []unit{{name: crtUnit, source: crtUnit, gaston: gastonObj(crtUnit), ref: l.refLib("Scrt1.o")}}
	for _, src := range t.sources {
		if strings.HasPrefix(src, "crt/") {
			continue
		}
		u := unit{name: src, ref: refObject(l.ref, src)}
		if g := t.gastonSource(src); g != "" {
			u.source, u.gaston = g, gastonObj(g)
		} else {
			defs, err := definitions(map[string]string{src: u.ref})
			if err != nil {
				return nil, err
			}
			for _, name := range sortedKeys(defs) {
				if exists(filepath.Join(h.prims, name+".o")) {
					u.prims = append(u.prims, name)
				}
			}
		}
		h.units = append(h.units, u)
	}
	joinLongDouble(h.units, func(name string) bool {
		src, err := os.ReadFile(filepath.Join(l.root, "musl", filepath.FromSlash(name)))
		return err == nil && longDoubleType.Match(src)
	})
	return h, nil
}

// gastonLibc links against gaston's library as muslbuild wrote it.
func (h *hybrid) gastonLibc() *gnuLink {
	return &gnuLink{
		// Nothing else refers to the entry point, which is in an archive.
		Start: []string{"-Wl,-u,_start", filepath.Join(h.l.musl, "crt1.o")},
		Group: []string{filepath.Join(h.l.musl, "libmusl.a"), h.primLib},
	}
}

// referenceLibc links as musl-gcc -static does.
func referenceLibc(l layout) (*gnuLink, error) {
	crtbegin, err := gccFile("crtbeginS.o")
	if err != nil {
		return nil, err
	}
	crtend, err := gccFile("crtendS.o")
	if err != nil {
		return nil, err
	}
	return &gnuLink{
		Start: []string{l.refLib("Scrt1.o"), l.refLib("crti.o"), crtbegin},
		Group: []string{l.refLib("libc.a")},
		End:   []string{crtend, l.refLib("crtn.o")},
	}, nil
}

// mixed prepares, in dir, gaston's library with the replaced units taken from
// the reference.
func (h *hybrid) mixed(dir string, replaced map[string]bool) (*gnuLink, error) {
	var crt string
	var lib []string
	members := filepath.Join(dir, "members")
	if err := os.MkdirAll(members, 0o755); err != nil {
		return nil, err
	}
	for _, u := range h.units {
		obj := u.gaston
		if replaced[u.key()] {
			obj = u.ref
		}
		switch {
		case u.name == crtUnit:
			crt = obj
		case obj != "":
			// Base names repeat across directories.
			member := filepath.Join(members, memberName(u.name)+".o")
			if err := os.Remove(member); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			if err := os.Symlink(obj, member); err != nil {
				return nil, err
			}
			lib = append(lib, member)
		}
	}
	libc := filepath.Join(dir, "libc-mixed.a")
	if err := archive(libc, lib); err != nil {
		return nil, err
	}
	// An emitted routine is taken only if nothing before it in the group,
	// such as a replaced unit's object, defines its name.
	return &gnuLink{Start: []string{"-Wl,-u,_start", crt}, Group: []string{libc, h.primLib}}, nil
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
		switch {
		case u.group != "":
		case len(u.prims) > 0:
			return fmt.Sprintf("linker-emitted %s (the reference's %s)", strings.Join(u.prims, " "), u.name)
		case u.source != u.name:
			return fmt.Sprintf("musl:%s (stands for the reference's %s)", u.source, u.name)
		}
		members = append(members, u.name)
	}
	if name == longDoubleSet {
		return fmt.Sprintf("musl:%s, %d files that cannot be separated: %s", name, len(members), strings.Join(members, " "))
	}
	return unit
}

// wholeLink links every object of gaston's library and every emitted routine
// into one program, so that GNU ld applies each of their relocations, and
// returns what it complained about. mainObj supplies main.
func (h *hybrid) wholeLink(dir, mainObj string) ([]string, error) {
	g := h.gastonLibc()
	g.Group = append(append([]string{"-Wl,--whole-archive"}, g.Group...), "-Wl,--no-whole-archive")
	var diag bytes.Buffer
	if _, err := linkGNU(g, filepath.Join(dir, "whole"), []string{mainObj}, &diag); err != nil {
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

// linkTimeout bounds one link made outside the libc-test build.
const linkTimeout = 2 * time.Minute

// linkGNU links a program; a link that ld refuses is not an error.
func linkGNU(g *gnuLink, out string, inputs []string, diag io.Writer) (bool, error) {
	cfg := ccConfig{GNU: g, Timeout: linkTimeout}
	err := cfg.link(out, inputs, io.Discard, diag)
	if _, isExit := err.(*exec.ExitError); err != nil && !isExit {
		return false, err
	}
	return err == nil, nil
}

// testCrossings says how a test passes a long double to or from the library,
// from the objects one compiler made of it: object names them.
func testCrossings(l layout, name string, library map[string]bool, object func(string) string) ([]string, error) {
	objs := []string{name}
	if name == "api/main" {
		return nil, nil // main() {}; the other api objects are never called
	}
	if name == "functional/tls_align" {
		objs = append(objs, "functional/tls_align_dso")
	}
	helpers, err := l.helpers()
	if err != nil {
		return nil, err
	}
	read := func(names []string) ([]*relObject, error) {
		var out []*relObject
		for _, n := range names {
			// What was not built passes nothing: the test is a failure.
			if n == "common/runtest" || !exists(object(n)) {
				continue
			}
			r, err := readRelObject(object(n))
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	}
	program, err := read(objs)
	if err != nil {
		return nil, err
	}
	libtest, err := read(helpers)
	if err != nil {
		return nil, err
	}
	return crossings(program, libtest, library), nil
}

// referenceObject is where the reference's build has a test or helper object.
func (l layout) referenceObject(name string) string {
	return filepath.Join(l.ref, "tests", name+".o")
}

var (
	ld53Table  = regexp.MustCompile(`LDBL_MANT_DIG\s*==\s*53\b`)
	ld113Table = regexp.MustCompile(`LDBL_MANT_DIG\s*==\s*113\b`)
)

// emptyUnderBinary128 reports a math test whose table of cases has no entry
// for gcc's long double: built by gcc it checks nothing.
func emptyUnderBinary128(src []byte) bool {
	return ld53Table.Match(src) && !ld113Table.Match(src)
}
