package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// bisection links one test with any set of its gaston objects replaced.
type bisection struct {
	s      *session
	r      *runner
	dir    string
	inputs []string // the test's link manifest
	units  []string // replaceable: "test:…", "helper:…", "musl:…"
	fixed  []string // inputs only gcc could supply
	runs   int

	mapFile string // when set, ld writes its map there
}

func (s *session) refTestObject(obj string) string {
	return filepath.Join(s.l.ref, "tests", s.l.name(obj)+".o")
}

func (s *session) newBisection(r *runner, inputs []string, dir string) (*bisection, error) {
	b := &bisection{s: s, r: r, inputs: inputs, dir: filepath.Join(s.l.work, dir)}
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return nil, err
	}
	for _, in := range inputs {
		switch {
		case strings.HasSuffix(in, ".o"):
			switch {
			case !exists(in):
				if !exists(s.refTestObject(in)) {
					return nil, fmt.Errorf("neither compiler built %s", s.l.name(in))
				}
				b.fixed = append(b.fixed, "test:"+s.l.name(in))
			case exists(s.refTestObject(in)):
				b.units = append(b.units, "test:"+s.l.name(in))
			}
		case filepath.Base(in) == "libtest.a":
			helpers, err := s.l.helpers()
			if err != nil {
				return nil, err
			}
			for _, h := range helpers {
				hasRef := exists(filepath.Join(s.l.ref, "tests", h+".o"))
				switch {
				case h == "common/runtest" || !hasRef:
				case exists(s.l.object(h)):
					b.units = append(b.units, "helper:"+h)
				default:
					b.fixed = append(b.fixed, "helper:"+h)
				}
			}
		}
	}
	for _, u := range s.hy.units {
		if unit := "musl:" + u.key(); (u.gaston != "" || len(u.prims) > 0) && !slices.Contains(b.units, unit) {
			b.units = append(b.units, unit)
		}
	}
	return b, nil
}

// passes links the test with the replaced units taken from gcc and runs it. A
// test that does not link does not pass.
func (b *bisection) passes(replaced []string) (bool, error) {
	b.runs++
	s := b.s
	isRef := map[string]bool{}
	for _, u := range replaced {
		isRef[u] = true
	}
	muslRef := map[string]bool{}
	for _, u := range b.s.hy.units {
		muslRef[u.key()] = isRef["musl:"+u.key()]
	}
	link, err := s.hy.mixed(b.dir, muslRef)
	if err != nil {
		return false, err
	}
	var inputs []string
	for _, in := range b.inputs {
		switch {
		case strings.HasSuffix(in, ".o"):
			unit := "test:" + s.l.name(in)
			if isRef[unit] || slices.Contains(b.fixed, unit) {
				in = s.refTestObject(in)
			}
		case filepath.Base(in) == "libtest.a":
			if in, err = b.helperLib(isRef); err != nil {
				return false, err
			}
		}
		inputs = append(inputs, in)
	}
	if b.mapFile != "" {
		link.Start = append(link.Start, "-Wl,-Map="+b.mapFile)
	}
	exe := filepath.Join(b.dir, "test.exe")
	if err := os.Remove(exe); err != nil && !os.IsNotExist(err) {
		return false, err
	}
	ok, err := linkGNU(link, exe, inputs, io.Discard)
	if err != nil || !ok {
		return false, err
	}
	o, err := b.r.run(exe, filepath.Join(b.dir, "run.log"))
	return o.status == Pass, err
}

func (b *bisection) helperLib(isRef map[string]bool) (string, error) {
	helpers, err := b.s.l.helpers()
	if err != nil {
		return "", err
	}
	var objs []string
	for _, h := range helpers {
		obj := b.s.l.object(h)
		ref := filepath.Join(b.s.l.ref, "tests", h+".o")
		switch {
		case h == "common/runtest":
			continue
		// gcc's stands in for one gaston cannot compile.
		case isRef["helper:"+h] || !exists(obj):
			obj = ref
		}
		if exists(obj) {
			objs = append(objs, obj)
		}
	}
	lib := filepath.Join(b.dir, "libtest.a")
	if err := os.Remove(lib); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if out, err := exec.Command("ar", append([]string{"rcs", lib}, objs...)...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ar: %v: %s", err, out)
	}
	return lib, nil
}
