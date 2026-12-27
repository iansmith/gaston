package main

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// boundary_test.go: the line between the target and the rest of the compiler
// (design/multiarch-plan.md, section 5.2).
//
//   - A neutral file does not use what an arm64 file declares, be it a function,
//     a type, a method or a field. It goes through tgt.
//   - It does not name the machine in its code either.
//   - Each hook of target.go has a caller in a neutral file.
//
// What does not hold yet is in boundary_list_test.go, for each lane that is to
// mend it. That list may only shrink: an entry that is not needed any more
// fails the test as well. GASTON_BOUNDARY=print prints what is true now.

// arm64Files are the files of the target, besides those named arm64*.go.
var arm64Files = strings.Fields(`abi.go armfeature.go asmreloc.go asmsysregs.go asmtable.go asmtablebase.go asmtablefp.go
	asmtablesimd.go callconv.go clearcache.go elfgen.go erratum.go ldsoprims.go linkreloc.go lseatomics.go muslprims.go
	neon.go neontable.go neontype.go quadasm.go quadrt.go simdenc.go valueenc.go`)

func isArm64File(name string) bool {
	return strings.HasPrefix(name, "arm64") || slices.Contains(arm64Files, name)
}

var machineWord = regexp.MustCompile(`(?i)aarch64|arm64|armv[89]|__ARM_`)

// boundary is what crosses the line: by file, the names and the words; and the
// hooks without a caller.
type boundary struct {
	uses  map[string]map[string]bool
	hooks map[string]bool
}

func findBoundary(t *testing.T) *boundary {
	t.Helper()
	pkg, err := build.Default.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range arm64Files {
		if !slices.Contains(pkg.GoFiles, name) {
			t.Errorf("arm64Files has %s, which is no file of the package", name)
		}
	}
	// By its name such a file would be left out on other machines, silently.
	if len(pkg.IgnoredGoFiles) > 0 {
		t.Errorf("files that a build constraint, perhaps by their name, leaves out: %v", pkg.IgnoredGoFiles)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range pkg.GoFiles {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	checked, err := conf.Check("gaston", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	fileOf := func(pos token.Pos) string { return filepath.Base(fset.Position(pos).Filename) }

	b := &boundary{map[string]map[string]bool{}, map[string]bool{}}
	add := func(file, what string) {
		if b.uses[file] == nil {
			b.uses[file] = map[string]bool{}
		}
		b.uses[file][what] = true
	}
	hooks := map[types.Object]string{}
	for _, name := range []string{"codeArch", "asmArch", "asmInsn", "asmOperandRules", "linkArch", "frontArch", "targetBuiltins"} {
		obj := checked.Scope().Lookup(name)
		if obj == nil {
			t.Fatalf("no interface %s", name)
		}
		iface := obj.Type().Underlying().(*types.Interface)
		for m := range iface.Methods() {
			hooks[m] = name + "." + m.Name()
			b.hooks[name+"."+m.Name()] = true
		}
	}
	for id, obj := range info.Uses {
		user := fileOf(id.Pos())
		if isArm64File(user) {
			continue
		}
		if name := hooks[obj]; name != "" {
			delete(b.hooks, name)
		}
		if obj.Pkg() != nil && obj.Pkg().Path() == "debug/elf" && machineWord.MatchString(obj.Name()) {
			add(user, "elf."+obj.Name())
		}
		if obj.Pkg() != checked || !isArm64File(fileOf(obj.Pos())) || user == "target.go" && obj.Name() == "arm64Target" {
			continue
		}
		name := obj.Name()
		switch o := obj.(type) {
		case *types.Func:
			if recv := o.Signature().Recv(); recv != nil {
				typ := types.TypeString(recv.Type(), func(*types.Package) string { return "" })
				name = strings.TrimPrefix(typ, "*") + "." + name
			}
		case *types.Var:
			if o.IsField() {
				name = "." + name
			}
		}
		add(user, name)
	}
	for _, f := range files {
		user := fileOf(f.Pos())
		if isArm64File(user) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if text, err := strconv.Unquote(lit.Value); err == nil {
					for _, word := range machineWord.FindAllString(text, -1) {
						add(user, strconv.Quote(word))
					}
				}
			}
			return true
		})
	}
	return b
}

func TestTargetBoundary(t *testing.T) {
	b := findBoundary(t)
	if os.Getenv("GASTON_BOUNDARY") == "print" {
		b.print()
		return
	}
	listed := map[string]map[string]bool{}
	for _, lane := range boundaryExceptions {
		if lane.reason == "" {
			t.Errorf("the exceptions of %s have no reason", lane.lane)
		}
		for file, names := range lane.uses {
			if listed[file] == nil {
				listed[file] = map[string]bool{}
			}
			for _, name := range strings.Fields(names) {
				if listed[file][name] {
					t.Errorf("%s: %s is listed twice", file, name)
				}
				listed[file][name] = true
				if !b.uses[file][name] {
					t.Errorf("%s does not use %s any more: remove the exception of %s", file, name, lane.lane)
				}
			}
		}
	}
	for file, names := range b.uses {
		for name := range names {
			if !listed[file][name] {
				t.Errorf("%s uses %s, which is arm64's: go through tgt (target.go)", file, name)
			}
		}
	}
	for lane, names := range pendingHooks {
		for _, name := range strings.Fields(names) {
			if !b.hooks[name] {
				t.Errorf("%s has a caller now, or is gone: remove it from the hooks that %s is to call", name, lane)
			}
			delete(b.hooks, name)
		}
	}
	for name := range b.hooks {
		t.Errorf("no neutral file calls the hook %s", name)
	}
}

func (b *boundary) print() {
	sorted := func(m map[string]bool) string {
		var names []string
		for name := range m {
			names = append(names, name)
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	var files []string
	for file := range b.uses {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		fmt.Printf("%s\t%s\n", file, sorted(b.uses[file]))
	}
	fmt.Printf("hooks\t%s\n", sorted(b.hooks))
}
