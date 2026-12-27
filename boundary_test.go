package main

import (
	"debug/elf"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// boundary_test.go: the line between the target and the rest of the compiler
// (design/multiarch-plan.md, section 5.2). A file is neutral or arm64's.
//
// A neutral file does not
//   - use what an arm64 file declares, be it a function, a type, a method or a
//     field, nor what internal/muslsrc says of the machine: it goes through tgt;
//   - ask which target there is: only target.go compares tgt, or the machine,
//     the page or the alignment of code, with a constant;
//   - name the machine, or have A64 code or the number of a relocation in a
//     literal.
//
// An arm64 file does not set a variable of a neutral one, nor does it use the
// types of the linker's policy. And each hook of target.go, a method of its
// interfaces or a function in one of its structures, has a caller in a neutral
// file.
//
// What does not hold yet is in boundary_list_test.go with the number of times,
// for each lane that is to mend it. The numbers may only go down: one that is
// too high fails the test as well. GASTON_BOUNDARY=print prints what is true
// now, in the form of that list.
//
// The test does not see a 4 for the size of an instruction, nor the number of a
// register, nor a decision of policy that an arm64 file makes with other types.

// arm64Files are the files of the target, besides those named arm64*.go.
var arm64Files = strings.Fields(`abi.go armfeature.go asmparse.go asmreloc.go asmsysregs.go asmtable.go asmtablebase.go
	asmtablefp.go asmtablesimd.go callconv.go clearcache.go elfgen.go erratum.go ldsoprims.go linkreloc.go lseatomics.go
	muslprims.go neon.go neontable.go neontype.go quadasm.go quadrt.go simdenc.go valueenc.go`)

func isArm64File(name string) bool {
	return strings.HasPrefix(name, "arm64") || slices.Contains(arm64Files, name)
}

var (
	machineWord = regexp.MustCompile(`(?i)aarch64|arm64|armv[89]|__ARM_`)
	// a64Register matches a register as only A64 text has it.
	a64Register = regexp.MustCompile(`(?i)(^|[\s,;[{(])([xwvbhsdq]([12]?[0-9]|3[01]|%d)|[xw]zr|wsp|nzcv|fpcr|fpsr|tpidr_el0)($|[\s,;\]}!.)])`)
	insnWord    = regexp.MustCompile(`(?i)^0x[0-9a-f]{8}$`)
)

// policyTypes are those with which the linker decides.
var policyTypes = strings.Fields("dynLinker dynSym dynOptions sharedLib linkOptions")

// targetFacts are the fields of target that tell one from another.
var targetFacts = strings.Fields("name title machine emulations codeAlign maxPage")

const muslsrcPath = "gaston/internal/muslsrc"

// boundary is what crosses the line: by file, each name with its number of
// uses; and the hooks without a caller.
type boundary struct {
	uses  map[string]map[string]int
	hooks map[string]bool
}

func (b *boundary) add(file, what string) {
	if b.uses[file] == nil {
		b.uses[file] = map[string]int{}
	}
	b.uses[file][what]++
}

// isA64Text reports whether the assembler takes text as instructions.
func isA64Text(text string) bool {
	src, err := newAsmSource("", text)
	if err != nil {
		return false
	}
	a := newAssembler()
	a.run(src)
	a.finish()
	return len(a.diags) == 0 && slices.ContainsFunc(a.sections, func(s *asmSection) bool { return s.code })
}

// literal adds what the literal lit, of the type typ, has of the machine.
func (b *boundary) literal(file string, lit *ast.BasicLit, typ types.Type) {
	switch lit.Kind {
	case token.STRING:
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return
		}
		for _, word := range machineWord.FindAllString(text, -1) {
			b.add(file, strconv.Quote(word))
		}
		if a64Register.MatchString(text) || isA64Text(text) {
			b.add(file, "asm:"+strconv.Quote(strings.ReplaceAll(text[:min(len(text), 30)], " ", "_")))
		}
	case token.INT:
		n, err := strconv.ParseUint(lit.Value, 0, 32)
		if err != nil {
			return
		}
		// Not a mask, whose ones are in one run.
		run := uint32(n) >> bits.TrailingZeros32(uint32(n))
		_, named := typ.(*types.Named) // a constant of ELF
		if insnWord.MatchString(lit.Value) && run&(run+1) != 0 && !named {
			b.add(file, "insn:"+strings.ToLower(lit.Value))
		}
		basic, ok := typ.(*types.Basic)
		if ok && basic.Kind() == types.Uint32 && relocNumbers[n] {
			b.add(file, "reloc:"+lit.Value)
		}
	}
}

// relocNumbers are those of the relocations of AArch64, which are above those of
// 32 bits, and the last of the thread-local ones.
var relocNumbers = func() map[uint64]bool {
	m := map[uint64]bool{573: true}
	for n := uint64(257); n < 1100; n++ {
		name := elf.R_AARCH64(n).String()
		m[n] = m[n] || strings.HasPrefix(name, "R_AARCH64_") && !strings.Contains(name, "+")
	}
	return m
}()

func findBoundary(t *testing.T) *boundary {
	t.Helper()
	fset := token.NewFileSet()
	parse := func(dir string) (files []*ast.File) {
		pkg, err := build.Default.ImportDir(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		// By its name such a file would be left out on other machines, silently.
		if len(pkg.IgnoredGoFiles) > 0 {
			t.Errorf("files that a build constraint, perhaps by their name, leaves out: %v", pkg.IgnoredGoFiles)
		}
		for _, name := range pkg.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		return files
	}
	files, musl := parse("."), parse("internal/muslsrc")
	fileOf := func(pos token.Pos) string { return filepath.Base(fset.Position(pos).Filename) }
	for _, name := range arm64Files {
		if !slices.ContainsFunc(files, func(f *ast.File) bool { return fileOf(f.Pos()) == name }) {
			t.Errorf("arm64Files has %s, which is no file of the package", name)
		}
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	checked, err := conf.Check("gaston", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}

	b := &boundary{map[string]map[string]int{}, map[string]bool{}}

	// What internal/muslsrc declares with the name of the machine in it, or with
	// such a constant.
	ofMachine := map[string]bool{}
	named := func(spec *ast.ValueSpec) (found bool) {
		ast.Inspect(spec, func(n ast.Node) bool {
			lit, isLit := n.(*ast.BasicLit)
			id, isIdent := n.(*ast.Ident)
			found = found || isLit && machineWord.MatchString(lit.Value) || isIdent && ofMachine[id.Name]
			return true
		})
		return found
	}
	for range 3 { // a constant can come after its use
		for _, f := range musl {
			ast.Inspect(f, func(n ast.Node) bool {
				if spec, ok := n.(*ast.ValueSpec); ok && named(spec) {
					for _, id := range spec.Names {
						ofMachine[id.Name] = true
					}
				}
				return true
			})
		}
	}
	for _, f := range musl {
		file := "muslsrc/" + fileOf(f.Pos())
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok {
				b.literal(file, lit, nil)
			}
			return true
		})
	}

	// The hooks, and the names of the fields of all structures.
	hooks, fields := map[types.Object]string{}, map[types.Object]string{}
	var name func(typ types.Type, of string)
	name = func(typ types.Type, of string) {
		if s, ok := typ.(*types.Struct); ok {
			for f := range s.Fields() {
				fields[f] = of + "." + f.Name()
				name(f.Type(), fields[f])
			}
		}
	}
	for id, obj := range info.Defs {
		if tn, ok := obj.(*types.TypeName); ok && !tn.IsAlias() {
			name(tn.Type().Underlying(), id.Name)
		}
	}
	for _, id := range checked.Scope().Names() {
		obj := checked.Scope().Lookup(id)
		if _, ok := obj.(*types.TypeName); !ok || fileOf(obj.Pos()) != "target.go" {
			continue
		}
		switch u := obj.Type().Underlying().(type) {
		case *types.Interface:
			for m := range u.Methods() {
				hooks[m] = id + "." + m.Name()
			}
		case *types.Struct:
			for f := range u.Fields() {
				if _, ok := f.Type().Underlying().(*types.Signature); ok {
					hooks[f] = id + "." + f.Name()
				}
			}
		}
	}
	for _, hook := range hooks {
		b.hooks[hook] = true
	}

	for id, obj := range info.Uses {
		user := fileOf(id.Pos())
		if isArm64File(user) {
			if obj.Pkg() == checked && obj.Parent() == checked.Scope() && slices.Contains(policyTypes, obj.Name()) {
				b.add(user, "policy:"+obj.Name())
			}
			continue
		}
		delete(b.hooks, hooks[obj])
		if obj.Pkg() == nil {
			continue
		}
		switch obj.Pkg().Path() {
		case "debug/elf":
			if machineWord.MatchString(obj.Name()) {
				b.add(user, "elf."+obj.Name())
			}
		case muslsrcPath:
			if ofMachine[obj.Name()] {
				b.add(user, "muslsrc."+obj.Name())
			}
		}
		if obj.Pkg() != checked || !isArm64File(fileOf(obj.Pos())) || user == "target.go" && obj.Name() == "arm64Target" {
			continue
		}
		what := obj.Name()
		if of := fields[obj]; of != "" {
			what = of
		} else if f, ok := obj.(*types.Func); ok && f.Signature().Recv() != nil {
			typ := types.TypeString(f.Signature().Recv().Type(), func(*types.Package) string { return "" })
			what = strings.TrimPrefix(typ, "*") + "." + what
		} else if obj.Parent() != checked.Scope() {
			what = "." + what // of a structure without a name, or a local one
		}
		b.add(user, what)
	}

	isTarget := func(e ast.Expr) bool {
		p, ok := info.Types[e].Type.(*types.Pointer)
		return ok && p.Elem() == checked.Scope().Lookup("target").Type()
	}
	// isFact reports whether e is a fact of the target, converted perhaps or
	// with constants.
	var isFact func(e ast.Expr) bool
	isFact = func(e ast.Expr) bool {
		switch e := e.(type) {
		case *ast.SelectorExpr:
			return isTarget(e.X) && slices.Contains(targetFacts, e.Sel.Name)
		case *ast.ParenExpr:
			return isFact(e.X)
		case *ast.CallExpr:
			return len(e.Args) == 1 && isFact(e.Args[0])
		case *ast.BinaryExpr:
			return isFact(e.X) && info.Types[e.Y].Value != nil || isFact(e.Y) && info.Types[e.X].Value != nil
		}
		return false
	}
	// asks reports whether comparing x with y asks which target there is.
	asks := func(x, y ast.Expr) bool {
		if isTarget(x) {
			return true
		}
		if info.Types[y].Value == nil {
			return false
		}
		typ := info.Types[x].Type
		if n, ok := typ.(*types.Named); ok && n.Obj().Name() == "Machine" && n.Obj().Pkg().Path() == "debug/elf" {
			return true
		}
		return isFact(x)
	}
	for _, f := range files {
		user := fileOf(f.Pos())
		arm64 := isArm64File(user)
		sets := func(e ast.Expr) {
			for {
				switch x := e.(type) {
				case *ast.SelectorExpr:
					e = x.X
					continue
				case *ast.IndexExpr:
					e = x.X
					continue
				case *ast.StarExpr:
					e = x.X
					continue
				case *ast.ParenExpr:
					e = x.X
					continue
				case *ast.Ident:
					if v, ok := info.Uses[x].(*types.Var); arm64 && ok && v.Parent() == checked.Scope() && !isArm64File(fileOf(v.Pos())) {
						b.add(user, "sets:"+v.Name())
					}
				}
				return
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, e := range n.Lhs {
					sets(e)
				}
			case *ast.IncDecStmt:
				sets(n.X)
			case *ast.BinaryExpr:
				switch n.Op {
				case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
					if !arm64 && user != "target.go" && (asks(n.X, n.Y) || asks(n.Y, n.X)) {
						b.add(user, "asks:"+strings.ReplaceAll(types.ExprString(n.X)+n.Op.String()+types.ExprString(n.Y), " ", ""))
					}
				}
			case *ast.SwitchStmt:
				if n.Tag == nil || arm64 || user == "target.go" {
					return true
				}
				for _, c := range n.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						if asks(n.Tag, e) {
							b.add(user, "asks:"+strings.ReplaceAll(types.ExprString(n.Tag)+"=="+types.ExprString(e), " ", ""))
						}
					}
				}
			case *ast.BasicLit:
				if !arm64 {
					b.literal(user, n, info.Types[n].Type)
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
	allowed := map[string]map[string]int{}
	for _, lane := range boundaryExceptions {
		if lane.reason == "" {
			t.Errorf("the exceptions of %s have no reason", lane.lane)
		}
		for file, names := range lane.uses {
			if allowed[file] == nil {
				allowed[file] = map[string]int{}
			}
			for _, item := range strings.Fields(names) {
				name, n := item, 1
				if i := strings.LastIndexByte(item, '*'); i > 0 {
					var err error
					if n, err = strconv.Atoi(item[i+1:]); err != nil || n < 2 {
						t.Errorf("%s: %s: the number of times is wrong", file, item)
					}
					name = item[:i]
				}
				if allowed[file][name] > 0 {
					t.Errorf("%s: %s is listed twice", file, name)
				}
				allowed[file][name] = n
				if now := b.uses[file][name]; now == 0 {
					t.Errorf("%s does not have %s any more: remove the exception of %s", file, name, lane.lane)
				} else if now < n {
					t.Errorf("%s has %s only %d times: lower the %d of %s", file, name, now, n, lane.lane)
				}
			}
		}
	}
	for file, names := range b.uses {
		for name, n := range names {
			if n > allowed[file][name] {
				t.Errorf("%s has %s %d times, and %d are allowed: a neutral file goes through tgt (target.go)", file, name, n, allowed[file][name])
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
	for _, file := range slices.Sorted(maps.Keys(b.uses)) {
		var items []string
		for _, name := range slices.Sorted(maps.Keys(b.uses[file])) {
			if n := b.uses[file][name]; n > 1 {
				name = fmt.Sprintf("%s*%d", name, n)
			}
			items = append(items, name)
		}
		fmt.Printf("%s\t%s\n", file, strings.Join(items, " "))
	}
	fmt.Printf("hooks\t%s\n", strings.Join(slices.Sorted(maps.Keys(b.hooks)), " "))
}
