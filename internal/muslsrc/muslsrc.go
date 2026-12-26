// Package muslsrc decides which files of a vendored musl tree gaston builds for
// static AArch64, and why each remaining file is not built.
//
// The selection is musl's own Makefile rule (ARCH=aarch64, libc.a and the crt
// objects) followed by the exceptions of design/musl-support-plan.md. Every
// file under src/ and crt/ gets exactly one Class.
package muslsrc

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Arch is the only target architecture of the musl build.
const Arch = "aarch64"

// mallocDir is the Makefile's MALLOC_DIR.
const mallocDir = "mallocng"

// Class is the disposition of one file of the musl tree.
type Class string

const (
	// Build: a C file gaston compiles.
	Build Class = "build"
	// LinkerEmitted: a file whose functions, written in assembly or as inline
	// asm, gaston's linker emits.
	LinkerEmitted Class = "linker-emitted"
	// ReplacedBy: another file (File.By) is used in its place.
	ReplacedBy Class = "replaced-by"
	// OutOfScopeArch: belongs to another architecture.
	OutOfScopeArch Class = "out-of-scope-arch"
	// Deferred: covered by the plan's deferred list.
	Deferred Class = "deferred"
	// Header: not a translation unit; reached through #include.
	Header Class = "header"
	// NotMusl: a file that is not part of the musl sources.
	NotMusl Class = "not-musl-source"
)

// Classes lists every class in reporting order.
var Classes = []Class{Build, LinkerEmitted, ReplacedBy, OutOfScopeArch, Deferred, Header, NotMusl}

// File is one classified file.
type File struct {
	Path   string // slash-separated, relative to the musl root
	Class  Class
	By     string // ReplacedBy only: the file used instead
	Reason string // empty only for plain Build files
}

// Selection is the classification of a musl tree, sorted by path.
type Selection struct {
	Files []File
}

// Sources returns the files of one class.
func (s *Selection) Sources(c Class) []File {
	var out []File
	for _, f := range s.Files {
		if f.Class == c {
			out = append(out, f)
		}
	}
	return out
}

// asmException says how the plan treats one file the Makefile selects that is
// written in assembly: a .s or .S file, or a C file with inline asm.
type asmException struct {
	class        Class
	buildGeneric bool // the generic C file it would replace is built instead
	reason       string
}

const (
	reasonPrimitive = "arch primitive: gaston's linker emits the body (plan E2/D4)"
	reasonMemops    = "dropped, generic C file built instead (plan, source selection)"
	reasonDynamic   = "of the shared library, where gaston's linker emits it (SharedSources); the generic static C file is built"
)

// asmExceptions is the complete list of aarch64 assembly files and of aarch64 C
// files with inline asm. A selected file of either kind that is missing here is
// an error, so none is dropped silently.
var asmExceptions = withMath(map[string]asmException{
	"crt/aarch64/crti.s":                     {LinkerEmitted, false, reasonPrimitive},
	"crt/aarch64/crtn.s":                     {LinkerEmitted, false, reasonPrimitive},
	"src/fenv/aarch64/fenv.s":                {LinkerEmitted, false, reasonPrimitive},
	"src/process/aarch64/vfork.s":            {LinkerEmitted, false, reasonPrimitive},
	"src/setjmp/aarch64/longjmp.s":           {LinkerEmitted, false, reasonPrimitive},
	"src/setjmp/aarch64/setjmp.s":            {LinkerEmitted, false, reasonPrimitive},
	"src/signal/aarch64/restore.s":           {LinkerEmitted, false, reasonPrimitive},
	"src/signal/aarch64/sigsetjmp.s":         {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/__set_thread_area.s": {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/__unmapself.s":       {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/clone.s":             {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/syscall_cp.s":        {LinkerEmitted, false, reasonPrimitive},
	"src/string/aarch64/memcpy.S":            {ReplacedBy, true, reasonMemops},
	"src/string/aarch64/memset.S":            {ReplacedBy, true, reasonMemops},
	"src/ldso/aarch64/dlsym.s":               {LinkerEmitted, true, reasonDynamic},
	"src/ldso/aarch64/tlsdesc.s":             {LinkerEmitted, true, reasonDynamic},
})

// withMath adds src/math/aarch64, one inline asm per function, to m.
func withMath(m map[string]asmException) map[string]asmException {
	for _, fn := range []string{
		"ceil", "fabs", "floor", "fma", "fmax", "fmin", "llrint", "llround", "lrint", "lround",
		"nearbyint", "rint", "round", "sqrt", "trunc",
	} {
		for _, suffix := range []string{"", "f"} {
			m["src/math/aarch64/"+fn+suffix+".c"] = asmException{LinkerEmitted, false, reasonPrimitive}
		}
	}
	return m
}

// Select classifies every file under muslDir/src and muslDir/crt.
func Select(muslDir string) (*Selection, error) {
	arches, err := archNames(muslDir)
	if err != nil {
		return nil, err
	}

	all := map[string]*File{} // every file seen, by path
	for _, top := range []string{"src", "crt"} {
		err := filepath.WalkDir(filepath.Join(muslDir, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(muslDir, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			all[rel] = &File{Path: rel}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	// Files that are not musl sources must not take part in the Makefile rule.
	for rel, f := range all {
		switch {
		case strings.HasSuffix(rel, ".pre.c"):
			f.Class, f.Reason = NotMusl, "output of gaston -preprocess left in the tree"
		case strings.HasPrefix(path.Base(rel), "."):
			f.Class, f.Reason = NotMusl, "hidden file (make's wildcard skips it)"
		case strings.HasSuffix(rel, ".h"):
			f.Class, f.Reason = Header, "header"
		case !isSource(rel):
			return nil, fmt.Errorf("muslsrc: %s: unknown kind of file", rel)
		}
	}

	// The Makefile rule: BASE_SRCS are dir/*.c, ARCH_SRCS are dir/aarch64/*.[csS]
	// over SRC_DIRS, and an arch source replaces the base source with the same
	// name minus extension.
	var base, arch []string
	for rel, f := range all {
		if f.Class != "" {
			continue
		}
		dir := path.Dir(rel)
		switch {
		case isSrcDir(dir) && path.Ext(rel) == ".c":
			base = append(base, rel)
		case path.Base(dir) == Arch && isSrcDir(path.Dir(dir)):
			arch = append(arch, rel)
		}
	}
	sort.Strings(base)
	sort.Strings(arch)

	generic := map[string]string{} // object stem → base source
	for _, rel := range base {
		generic[stem(rel)] = rel
		all[rel].Class = Build
	}
	for _, rel := range arch {
		f := all[rel]
		dir := path.Dir(path.Dir(rel))
		gen := generic[path.Join(dir, path.Base(stem(rel)))]
		f.Class = Build
		if gen != "" {
			g := all[gen]
			g.Class, g.By, g.Reason = ReplacedBy, rel, "Makefile: the "+Arch+" file replaces the generic one"
		}

		asm := path.Ext(rel) != ".c"
		if !asm {
			var err error
			if asm, err = hasInlineAsm(filepath.Join(muslDir, filepath.FromSlash(rel))); err != nil {
				return nil, err
			}
		}
		if asm {
			ex, ok := asmExceptions[rel]
			if !ok {
				return nil, fmt.Errorf("muslsrc: %s: file written in assembly with no entry in asmExceptions", rel)
			}
			f.Class, f.Reason = ex.class, ex.reason
			if ex.buildGeneric {
				if gen == "" {
					return nil, fmt.Errorf("muslsrc: %s: no generic C file to build instead", rel)
				}
				if ex.class == ReplacedBy {
					f.By = gen
				}
				*all[gen] = File{Path: gen, Class: Build, Reason: "built instead of " + rel}
			}
		}
	}

	// Everything the Makefile rule did not reach.
	for rel, f := range all {
		if f.Class == NotMusl || f.Class == Header {
			continue
		}
		parts := strings.Split(rel, "/")
		switch {
		case f.Class != "":
		case otherArch(parts, arches):
			f.Class, f.Reason = OutOfScopeArch, "not an "+Arch+" file"
		case strings.HasPrefix(rel, "src/malloc/"):
			by := "src/malloc/" + mallocDir + "/" + path.Base(rel)
			if all[by] == nil {
				return nil, fmt.Errorf("muslsrc: %s: unused malloc file with no %s counterpart", rel, mallocDir)
			}
			f.Class, f.By, f.Reason = ReplacedBy, by, "Makefile: MALLOC_DIR="+mallocDir
		default:
			return nil, fmt.Errorf("muslsrc: %s: not covered by the selection rule", rel)
		}
	}

	sel := &Selection{}
	for _, f := range all {
		sel.Files = append(sel.Files, *f)
	}
	sort.Slice(sel.Files, func(i, j int) bool { return sel.Files[i].Path < sel.Files[j].Path })
	return sel, nil
}

// archNames returns the architectures musl supports, from muslDir/arch.
func archNames(muslDir string) (map[string]bool, error) {
	entries, err := os.ReadDir(filepath.Join(muslDir, "arch"))
	if err != nil {
		return nil, fmt.Errorf("muslsrc: %w", err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "generic" {
			names[e.Name()] = true
		}
	}
	return names, nil
}

// otherArch reports whether a path lies in another architecture's directory.
func otherArch(parts []string, arches map[string]bool) bool {
	for _, p := range parts[1 : len(parts)-1] {
		if p != Arch && arches[p] {
			return true
		}
	}
	return false
}

// isSrcDir reports whether dir is one of the Makefile's SRC_DIRS under src/ and
// crt/: src/*, src/malloc/$(MALLOC_DIR) and crt.
func isSrcDir(dir string) bool {
	return dir == "crt" || dir == "src/malloc/"+mallocDir || path.Dir(dir) == "src"
}

func isSource(p string) bool {
	switch path.Ext(p) {
	case ".c", ".s", ".S":
		return true
	}
	return false
}

func stem(p string) string { return strings.TrimSuffix(p, path.Ext(p)) }

var (
	cComment  = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	inlineAsm = regexp.MustCompile(`\b(__asm__|__asm|asm)\b\s*(volatile\b|__volatile__\b)?\s*\(`)
)

func hasInlineAsm(file string) (bool, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return false, fmt.Errorf("muslsrc: %w", err)
	}
	return inlineAsm.Match(cComment.ReplaceAll(src, []byte(" "))), nil
}

// TargetFlags are the gaston options that musl and every program linked against
// it are compiled with: only the -I headers, and the types of the target, whose
// long double is binary128.
var TargetFlags = []string{"-nostdinc", "-musl"}

// UserFlags compiles a user's source file against musl as installed for gaston.
func UserFlags(muslDir, overlayDir string) []string {
	args := append([]string(nil), TargetFlags...)
	for _, dir := range UserIncludeDirs(muslDir, overlayDir) {
		args = append(args, "-I", dir)
	}
	return args
}

// UserIncludeDirs is musl as installed for a program compiled by gaston: the
// header search order of a user of the library, to be used with -nostdinc. It
// is the layout of musl's "make install" read in place: the overlay's arch
// headers, musl's arch and generic bits/, the generated bits/ and include/.
// overlayDir wins over musl's own arch headers; a directory that does not exist
// is harmless.
//
// Last come the compiler's own headers (CompilerIncludeDir), as gcc's follow
// those of the C library.
func UserIncludeDirs(muslDir, overlayDir string) []string {
	return append(libraryIncludeDirs(muslDir, overlayDir), CompilerIncludeDir(overlayDir))
}

// CompilerIncludeDir holds the headers that belong to the compiler and that
// musl therefore does not have: <stdatomic.h>. They are the files gaston has
// built in; -nostdinc removes the built-in ones, so a program for musl reads
// them from here.
func CompilerIncludeDir(overlayDir string) string {
	return filepath.Join(overlayDir, "compiler")
}

// libraryIncludeDirs are the headers of musl itself; include/ is the last.
func libraryIncludeDirs(muslDir, overlayDir string) []string {
	return []string{
		filepath.Join(overlayDir, "arch", Arch),
		filepath.Join(muslDir, "arch", Arch),
		filepath.Join(muslDir, "arch", "generic"),
		filepath.Join(overlayDir, "generated"),
		filepath.Join(muslDir, "include"),
	}
}

// IncludeDirs is the header search order of the musl build itself: the
// library's headers as a user sees them, with musl's internal headers ahead of
// include/. musl is built without the compiler's headers.
func IncludeDirs(muslDir, overlayDir string) []string {
	lib := libraryIncludeDirs(muslDir, overlayDir)
	dirs := append([]string(nil), lib[:len(lib)-1]...)
	return append(dirs,
		filepath.Join(muslDir, "src", "include"),
		filepath.Join(muslDir, "src", "internal"),
		lib[len(lib)-1])
}

// Defines returns the macros musl's Makefile defines for one source file,
// given relative to the musl root.
func Defines(rel string) []string {
	d := []string{"_XOPEN_SOURCE=700"}
	if strings.HasPrefix(rel, "crt/") {
		d = append(d, "CRT") // $(CRT_OBJS): CFLAGS_ALL += -DCRT
	}
	return d
}

// SharedSources returns the C files of libc.so: those of libc.a but for the two
// that only a static program can use, and the loader. The linker has the
// assembly sources in the place of the two.
func (s *Selection) SharedSources() []File {
	var out []File
	for _, f := range s.Sources(Build) {
		if strings.HasPrefix(f.Path, "src/") && f.Path != "src/ldso/dlsym.c" && f.Path != "src/ldso/tlsdesc.c" {
			out = append(out, f)
		}
	}
	for _, p := range []string{"ldso/dlstart.c", "ldso/dynlink.c"} {
		out = append(out, File{Path: p, Class: Build})
	}
	return out
}

// SharedExports are the functions of libc.so that the linker supplies and that
// programs can use: those that musl has in assembly and does not hide.
var SharedExports = append(strings.Fields(`setjmp _setjmp __setjmp longjmp _longjmp sigsetjmp __sigsetjmp
	vfork dlsym fegetround fetestexcept feclearexcept feraiseexcept fegetenv fesetenv _dlstart`), mathFunctions()...)

// mathFunctions names the functions of src/math/aarch64.
func mathFunctions() []string {
	var out []string
	for p := range withMath(map[string]asmException{}) {
		out = append(out, stem(path.Base(p)))
	}
	sort.Strings(out)
	return out
}

// SharedLinkFlags are the options that make libc.so of the objects, those of
// musl's Makefile and the routines that the linker supplies.
func SharedLinkFlags(muslDir string) []string {
	args := []string{"-musl", "-shared", "-nostdlib", "-Wl,-e,_dlstart", "-Wl,--dynamic-list=" + filepath.Join(muslDir, "dynamic.list")}
	for _, name := range SharedExports {
		args = append(args, "-Wl,-u,"+name, "-Wl,--export-dynamic-symbol="+name)
	}
	return args
}
