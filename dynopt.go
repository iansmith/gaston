package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gaston/internal/muslsrc"
)

// dynopt.go: the options of dynamic linking, and what a command makes.
//
// With -musl a command makes a static executable at a fixed address unless it
// asks for something else: -shared, -pie and -static-pie do, and so does a
// shared library among the inputs, by its name or found for a -l, and
// -Wl,-dynamic-linker, and -Wl,-Bdynamic in front of an input. -static keeps shared libraries out. Without -musl there
// is only the static executable.

// linkItem is one thing that the command tells the linker, in its order.
type linkItem struct {
	input string // a file
	lib   string // of -l
	arg   string // of -Wl,
}

// linkRequest is what the options say about the output of a link.
type linkRequest struct {
	items                          []linkItem
	shared, pie, staticPIE, static bool
	dyn                            dynOptions
	interpGiven                    bool
	noInterp                       bool
	// dynamicOnly are the errors for options that a static link does not know.
	dynamicOnly []string
	muslOnly    []string // options that need -musl
}

func (r *linkRequest) add(item linkItem) { r.items = append(r.items, item) }

func (o *options) passToLinker(args ...string) {
	o.linkerArgs = append(o.linkerArgs, args...)
	for _, a := range args {
		o.link.add(linkItem{arg: a})
	}
}

// option handles an option of the compiler. As with gcc the last of -pie,
// -no-pie and -static-pie counts.
func (r *linkRequest) option(name string) {
	switch name {
	case "static":
		r.static = true
	case "shared":
		r.shared = true
	case "pie", "static-pie", "no-pie":
		r.pie, r.staticPIE = name == "pie", name == "static-pie"
	case "rdynamic":
		r.dyn.exportAll = true
	}
}

// dynamicOption handles the linker's options about dynamic linking.
func (o *options) dynamicOption(arg, name string, take func() (string, error)) (bool, error) {
	r, d := &o.link, &o.link.dyn
	musl := func() { r.muslOnly = append(r.muslOnly, arg) }
	var err error
	value := func() string {
		var v string
		if err == nil {
			v, err = take()
		}
		return v
	}
	switch name {
	case "shared", "Bshareable":
		r.option("shared")
	case "pie", "pic-executable", "no-pie":
		if name != "no-pie" {
			name = "pie"
		}
		r.option(name)
	case "soname", "h":
		d.soname = value()
	case "rpath", "R":
		for _, dir := range strings.Split(value(), ":") {
			if dir != "" && !slices.Contains(d.rpath, dir) {
				d.rpath = append(d.rpath, dir)
			}
		}
	case "rpath-link":
		d.searchDirs = append(d.searchDirs, strings.Split(value(), ":")...)
	case "enable-new-dtags", "disable-new-dtags":
		d.oldTags = name == "disable-new-dtags"
	case "dynamic-linker", "I":
		d.interp, r.interpGiven = value(), true
		musl()
	case "no-dynamic-linker":
		r.noInterp = true
		musl()
	case "export-dynamic", "E":
		d.exportAll = true
	case "no-export-dynamic":
		d.exportAll = false
	case "export-dynamic-symbol":
		d.exportSyms = append(d.exportSyms, value())
		musl()
	case "undefined", "u":
		v := value()
		d.undefined = append(d.undefined, v)
		r.dynamicOnly = append(r.dynamicOnly, fmt.Sprintf("%s %s: not supported in a static link", arg, v))
	case "version-script", "dynamic-list":
		musl()
		file := value()
		if err != nil {
			break
		}
		var s *versionScript
		if s, err = readVersionScript(file); err != nil {
			break
		}
		to := &d.versions
		if name == "dynamic-list" {
			to = &d.exportList
		}
		if *to != nil {
			s.nodes = append((*to).nodes, s.nodes...)
		}
		*to = s
	case "Bsymbolic":
		d.symbolic = true
	case "Bsymbolic-functions":
		d.symbolicFuncs = true
	case "Bno-symbolic":
		d.symbolic, d.symbolicFuncs = false, false
	case "exclude-libs":
		d.excludeLibs = append(d.excludeLibs, strings.FieldsFunc(value(), func(c rune) bool { return c == ',' || c == ':' })...)
	case "no-undefined":
		d.defs = true
	case "allow-shlib-undefined", "no-allow-shlib-undefined":
		d.allowLibUndef = name == "allow-shlib-undefined"
	case "hash-style":
		switch v := value(); v {
		case "both", "sysv", "gnu":
			d.noHash, d.noGNU = v == "gnu", v == "sysv"
		default:
			if err == nil {
				err = fmt.Errorf("%s: unknown hash style '%s'", arg, v)
			}
		}
	case "eh-frame-hdr", "no-eh-frame-hdr":
		d.noEhFrameHdr = name == "no-eh-frame-hdr"
	case "whole-archive":
		musl() // see planLink
	case "push-state", "pop-state", "dy", "call_shared", "non_shared", "copy-dt-needed-entries", "no-copy-dt-needed-entries":
		// The first ones are about the inputs behind them (planLink). A library that only another one needs has to be named, always.
	default:
		return false, nil
	}
	return true, err
}

// zKeyword handles the keywords of -z that a dynamic link knows.
func (d *dynOptions) zKeyword(keyword string) error {
	name, value, _ := strings.Cut(keyword, "=")
	switch name {
	case "now":
		d.now = true
	case "lazy":
		d.now = false
	case "relro":
		d.noRelro = false
	case "norelro":
		d.noRelro = true
	case "defs":
		d.defs = true
	case "undefs":
		d.defs = false
	case "nocopyreloc":
		d.noCopies = true
	case "origin":
		d.origin = true
	case "nodelete":
		d.flags1 |= df1NoDelete
	case "nodlopen":
		d.flags1 |= df1NoOpen
	case "initfirst":
		d.flags1 |= df1InitFirst
	case "global":
		d.flags1 |= df1Global
	case "nodefaultlib":
		d.flags1 |= df1NoDefLib
	case "max-page-size":
		n, err := strconv.ParseUint(value, 0, 64)
		if err != nil || n == 0 || n&(n-1) != 0 || n > maxSectionAlign {
			return fmt.Errorf("-z %s: the size is not a power of two", keyword)
		}
		d.pageSize = n
	}
	return nil
}

// linkKind checks the options that ask for an output that is not a static
// executable.
func (o *options) linkKind() error {
	r := &o.link
	if targetSystem.format != formatELF {
		return nil // these are the kinds of ELF's linkers
	}
	if o.musl {
		if o.relocatable && (r.shared || r.pie || r.staticPIE) {
			return errors.New("-r: not with -shared or -pie")
		}
		return nil
	}
	switch {
	case r.shared:
		return errors.New("-shared: not supported: there are no shared libraries without -musl")
	case r.staticPIE:
		return errors.New("-static-pie: not supported without -musl: the executable is static and not position independent")
	case len(r.muslOnly) > 0:
		return fmt.Errorf("the linker does not implement '%s' without -musl", r.muslOnly[0])
	case len(r.dynamicOnly) > 0:
		return errors.New(r.dynamicOnly[0])
	case r.pie:
		o.ignored("-pie", "the executable is static and not position independent")
	}
	return nil
}

// linkPlan is the link of a command in the order of its inputs; those that are
// compiled first are named by their source. dyn is nil for a static executable
// at a fixed address.
type linkPlan struct {
	inputs []linkInput
	dyn    *dynOptions
}

// planLink decides what the link makes. If that is not a static executable at a
// fixed address, or the order of the inputs has a meaning, it sets o.plan, and
// adds to it the start-up file and the C library that the output needs. If it
// is, everything is left as it is.
func (o *options) planLink(add *muslAdditions, wantCRT, wantLibc bool) error {
	r := &o.link
	if !o.linking() || o.relocatable || len(o.inputs) == 0 {
		return nil
	}
	type state struct{ asNeeded, whole, archives, asked bool } // asked: by -Bdynamic
	var stack []state
	st := state{archives: r.static || r.staticPIE}
	dynamic := r.shared || r.staticPIE || !r.static && (r.pie || r.interpGiven || r.noInterp)
	ordered := false
	dirs := slices.Clone([]string(o.libPaths))
	if add.libPath != "" {
		dirs = append(dirs, add.libPath)
	}
	var inputs []linkInput
	input := func(path string) linkInput {
		return linkInput{path: path, asNeeded: st.asNeeded, whole: st.whole}
	}
	var file func(path string, depth int) error
	library := func(name string, needed bool, depth int) error {
		path := findLib(name, dirs, st.archives)
		if path == "" {
			if muslEmptyLib(name) {
				return nil
			}
			return fmt.Errorf("cannot find -l%s (searched: %v)", name, dirs)
		}
		if name == "c" && add.libPath != "" && filepath.Dir(path) == add.libPath {
			// The library that every command gets says nothing about the
			// output: which file it is depends on what is made.
			inputs = append(inputs, input(libcOfSysroot))
			return nil
		}
		return file(path, depth)
	}
	file = func(path string, depth int) error {
		if isSharedLib(path) {
			if st.archives && r.static {
				return fmt.Errorf("%s: a shared library in a static link", path)
			}
			dynamic = true
			in := input(path)
			if in.libName = path; slices.Contains(dirs, filepath.Dir(path)) {
				in.libName = filepath.Base(path)
			}
			inputs = append(inputs, in)
			return nil
		}
		if strings.Contains(filepath.Base(path), ".so") && depth < 10 {
			// In the place of a library, a script that names it.
			if names, ok := linkerScriptInputs(path); ok {
				for _, n := range names {
					saved := st
					st.asNeeded = st.asNeeded || n.asNeeded
					var err error
					if lib, ok := strings.CutPrefix(n.name, "-l"); ok {
						err = library(lib, true, depth+1)
					} else {
						name := n.name
						if !fileExists(name) && !filepath.IsAbs(name) {
							name = filepath.Join(filepath.Dir(path), name)
						}
						err = file(name, depth+1)
					}
					if st = saved; err != nil {
						return err
					}
				}
				return nil
			}
		}
		inputs = append(inputs, input(path))
		return nil
	}
	for _, item := range r.items {
		var err error
		switch strings.TrimLeft(item.arg, "-") {
		case "":
			dynamic = dynamic || st.asked
			if item.lib != "" {
				err = library(item.lib, true, 0)
			} else {
				err = file(item.input, 0)
			}
		case "as-needed":
			st.asNeeded = true
		case "no-as-needed":
			st.asNeeded = false
		case "whole-archive":
			st.whole, ordered = true, true
		case "no-whole-archive":
			st.whole = false
		case "Bstatic", "static", "dn", "non_shared":
			st.archives, st.asked = true, false
		case "Bdynamic", "dy", "call_shared":
			st.archives = r.static || r.staticPIE
			st.asked = !st.archives
		case "push-state":
			stack = append(stack, st)
		case "pop-state":
			if len(stack) == 0 {
				return fmt.Errorf("-Wl,--pop-state without --push-state")
			}
			st, stack = stack[len(stack)-1], stack[:len(stack)-1]
		}
		if err != nil {
			return err
		}
	}
	if !dynamic && !ordered {
		if len(r.dynamicOnly) > 0 {
			return errors.New(r.dynamicOnly[0])
		}
		return nil
	}

	plan := &linkPlan{}
	libc := ""
	if add.libPath != "" {
		libc = filepath.Join(add.libPath, "libc.a")
	}
	if dynamic {
		d := &r.dyn
		plan.dyn = d
		crt := "crt1.o"
		switch {
		case r.shared:
			d.kind, wantCRT, add.crt = kindShared, false, ""
		case r.staticPIE || r.pie && r.noInterp:
			d.kind, crt = kindStaticPIE, "rcrt1.o"
		case r.pie:
			d.kind, crt = kindPIE, "Scrt1.o"
		default:
			d.kind = kindExec
		}
		if d.kind != kindStaticPIE && add.libPath != "" {
			libc = filepath.Join(add.libPath, "libc.so")
			usesLibc := slices.ContainsFunc(inputs, func(in linkInput) bool { return in.path == libcOfSysroot })
			if (wantLibc || usesLibc) && !fileExists(libc) {
				return fmt.Errorf("-musl: the sysroot has no shared C library (%s); make it again with "+
					"'go run ./cmd/muslbuild -install <dir>'", libc)
			}
		}
		if wantCRT {
			add.crt = filepath.Join(add.libPath, crt)
		}
		d.searchDirs = slices.Concat(d.searchDirs, d.rpath, dirs)
		if d.interp == "" {
			d.interp = muslsrc.DefaultLoader
			if data, err := os.ReadFile(filepath.Join(add.libPath, muslsrc.SysrootLoader)); err == nil && add.libPath != "" {
				d.interp = strings.TrimSpace(string(data))
			}
		}
	}
	if add.crt != "" {
		plan.inputs = append(plan.inputs, linkInput{path: add.crt})
	}
	for _, in := range inputs {
		if in.path == libcOfSysroot {
			in.path, in.whole, in.libName = libc, false, filepath.Base(libc)
		}
		plan.inputs = append(plan.inputs, in)
	}
	if wantLibc {
		plan.inputs = append(plan.inputs, linkInput{path: libc, libName: filepath.Base(libc)})
	}
	o.plan = plan
	return nil
}

// libcOfSysroot stands for the C library until it is known which one it is.
const libcOfSysroot = "\x00libc"

// findLib looks for the library that -l names, in each directory the shared one
// first, unless only archives count. "" means that there is none.
func findLib(name string, dirs []string, archives bool) string {
	files := []string{"lib" + name + ".so", "lib" + name + ".a"}
	if file, ok := strings.CutPrefix(name, ":"); ok {
		files = []string{file}
	} else if archives {
		files = files[1:]
	}
	for _, dir := range dirs {
		for _, f := range files {
			if path := filepath.Join(dir, f); fileExists(path) {
				return path
			}
		}
	}
	return ""
}

// link makes the output. objs are the objects that the command has loaded or
// compiled, whose path is the input's name.
func (p *linkPlan) link(outpath string, objs []*objFile, opts linkOptions) error {
	opts.dyn = p.dyn
	inputs := slices.Clone(p.inputs)
	for _, obj := range objs {
		for i := range inputs {
			in := &inputs[i]
			if in.obj == nil && (in.path == obj.path || in.path == "-" && obj.path == stdinName) {
				in.obj = obj
				break
			}
		}
	}
	return linkInputs(outpath, inputs, opts)
}
