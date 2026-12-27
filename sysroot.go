package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gaston/internal/muslsrc"
)

// sysroot.go: where -musl finds the library that cmd/muslbuild -install wrote,
// and what it adds to the command.

const sysrootEnv = "GASTON_SYSROOT"

// isSysroot reports whether dir holds an installed library.
func isSysroot(dir string) bool {
	return fileExists(filepath.Join(dir, muslsrc.SysrootLib, "libc.a")) &&
		fileExists(filepath.Join(dir, muslsrc.SysrootInclude, "stdio.h"))
}

// findSysroot returns the sysroot for the target: that of --sysroot, else that of
// $GASTON_SYSROOT, else one beside the executable, as build/musl-sysroot is
// beside build/gaston, or where an installed gaston keeps it. looked says where
// it was looked for, for when there is none. One that is named and is not
// there, or is for another machine, is not replaced by another.
func findSysroot(option string) (dir string, looked []string) {
	port := tgt.front.libc()
	if port == nil {
		return "", nil
	}
	for _, named := range []struct{ dir, by string }{{option, "--sysroot"}, {os.Getenv(sysrootEnv), "$" + sysrootEnv}} {
		if named.dir == "" {
			continue
		}
		own, arch := port.Owns(named.dir)
		switch {
		case !isSysroot(named.dir):
			return "", []string{fmt.Sprintf("%s (of %s)", named.dir, named.by)}
		case own:
			return named.dir, nil
		case arch == "":
			arch = "a machine that it does not name"
		}
		return "", []string{fmt.Sprintf("%s (of %s), which is for %s", named.dir, named.by, arch)}
	}
	exe, err := os.Executable()
	if err != nil {
		return "", []string{err.Error()}
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	bin := filepath.Dir(exe)
	for _, dir := range []string{
		filepath.Join(bin, port.SysrootName()),
		filepath.Join(filepath.Dir(bin), "lib", "gaston", port.SysrootName()),
	} {
		if own, _ := port.Owns(dir); own && isSysroot(dir) {
			return dir, nil
		}
		looked = append(looked, dir)
	}
	return "", looked
}

// The names under which a command gives its own start-up file or C library, as
// gaston's test harnesses do: nothing is then added for it.
var (
	crtNames  = []string{"crt1.o", "Scrt1.o", "rcrt1.o"}
	libcNames = []string{"libc.a", "libmusl.a", "libc.so"}
)

// muslAdditions is what -musl adds to a command from the sysroot.
type muslAdditions struct {
	includes []string // system directories, after the command's
	libPath  string
	crt      string // the start-up file, to be linked first
	libc     string // the C library, to be linked last
}

// linking reports whether the command makes a program.
func (o *options) linking() bool {
	return !(o.compileOnly || o.preprocStdout || o.preprocFile || o.asmMode || o.syntaxOnly ||
		o.arMode || o.deps.only || o.deps.onlyUser)
}

// useSysroot says what -musl adds to the command, and sets what it implies:
// -nostdinc and the long double of the target, of 128 bits (quad.go), which the library is built
// with; -mlong-double-64 is an option still. A command
// that names everything it needs, or needs no hosted library, does without a
// sysroot.
func (o *options) useSysroot() (muslAdditions, error) {
	var add muslAdditions
	compiles := o.preprocStdout && len(o.inputs) == 0
	given := func(names []string) bool {
		return slices.ContainsFunc(o.inputs, func(in string) bool { return slices.Contains(names, filepath.Base(in)) })
	}
	for _, in := range o.inputs {
		if ext := o.inputExt(in); ext != ".o" && ext != ".a" && !o.arMode && !o.linkMode {
			compiles = true
		}
	}
	linking := o.linking() && len(o.inputs) > 0
	wantIncludes := compiles && !noStdInc
	wantCRT := linking && !o.noStdLib && !o.noStartFiles && !given(crtNames)
	wantLibc := linking && !o.noStdLib && !o.noDefaultLibs && !given(libcNames)

	useQuad = tgt.facts.quad // with or without a sysroot
	dir, looked := findSysroot(o.sysroot)
	if dir == "" {
		// A command for a program or object that stands on its own, with
		// -nostdlib, -nostartfiles or -ffreestanding, goes on without one:
		// what it does take from a library the link will miss.
		if wantCRT || wantIncludes && !o.noStdLib && !o.noStartFiles && !o.freestanding {
			port := tgt.front.libc()
			if port == nil {
				return add, fmt.Errorf("-musl: gaston has no musl for the target %s", tgt.name)
			}
			return add, fmt.Errorf("-musl: no sysroot found; looked in %s. Make one with "+
				"'go run ./cmd/muslbuild -install build/%s', or name it with --sysroot or $%s",
				strings.Join(looked, " and "), port.SysrootName(), sysrootEnv)
		}
		return add, o.planLink(&add, false, false)
	}
	lib := filepath.Join(dir, muslsrc.SysrootLib)
	add.libPath = lib
	if wantIncludes {
		noStdInc = true
		add.includes = []string{filepath.Join(dir, muslsrc.SysrootInclude), filepath.Join(dir, muslsrc.SysrootCompilerInclude)}
	}
	if wantCRT {
		add.crt = filepath.Join(lib, "crt1.o")
	}
	if wantLibc {
		add.libc = filepath.Join(lib, "libc.a")
	}
	return add, o.planLink(&add, wantCRT, wantLibc)
}
