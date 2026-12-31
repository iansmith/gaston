package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"go/ast"
	"go/build"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// boundary_test.go: the line between the target and the rest of the compiler
// (design/multiarch-plan.md, section 5.2). A file is neutral or arm64's.
//
// A neutral file does not
//   - use what an arm64 file declares, be it a function, a type, a method or a
//     field, nor what internal/muslsrc says of the machine: it goes through tgt;
//   - ask which target there is: only target.go compares with a constant what
//     tells one from another, which is tgt, its parts, its facts such as the
//     name and the alignment of code, and the numbers of its PLT and its CFI. A
//     local variable, or a function of one line, that has a fact is one too;
//   - name the machine or an extension of it, or have A64 code or the number of a
//     relocation in a constant, however that is written: "aarch" + "64" and
//     3573751839 are the same as "aarch64" and 0xd503201f.
//
// TestBoundaryFinds plants such things and wants each to be found.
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
// register, nor a decision of policy that an arm64 file makes with other types,
// nor a fact that has gone through a structure, a parameter or a longer function.

// arm64Files are the files of the target, besides those named arm64*.go.
var arm64Files = strings.Fields(`abi.go armfeature.go asmparse.go asmreloc.go asmsysregs.go asmtable.go asmtablebase.go
	asmtablefp.go asmtablesimd.go callconv.go clearcache.go elfgen.go erratum.go ldsoprims.go linkreloc.go lseatomics.go
	muslprims.go neon.go neontable.go neontype.go quadasm.go quadrt.go simdenc.go valueenc.go`)

// The Apple object writer, assembler and linker are a second backend
// for the same processor. They consume A64 definitions (including ELF
// relocations) but their format-level entry points are called from the
// shared driver. Keep this list explicit so new files are checked by default.
func appleBackend(name string) bool {
	switch name {
	case "asmmacho.go", "macho.go", "machounwind.go", "maclddylib.go", "macldfixup.go", "macldobj.go", "macldout.go", "macldresolve.go", "macldrive.go", "macldsign.go", "macldtbd.go":
		return true
	}
	return false
}
func isArm64File(name string) bool {
	return strings.HasPrefix(name, "arm64") || slices.Contains(arm64Files, name)
}

var (
	machineWord = regexp.MustCompile(`(?i)aarch64|arm64|armv[89]|__ARM_|__gaston_init_lse_atomics|cortex|neon|crypto|\barm_|\bsve|u?int\d+x\d+|\b__[xwv]\d+_|(?:^|[^a-z])lse(?:$|[^a-z])`)
	// a64Register matches a register as only A64 text has it.
	a64Register = regexp.MustCompile(`(?i)(^|[\s,;[{(])([xwvbhsdq]([12]?[0-9]|3[01]|%d)|[xw]zr|wsp|nzcv|fpcr|fpsr|tpidr_el0)($|[\s,;\]}!.)])`)
)

// policyTypes are those with which the linker decides.
var policyTypes = strings.Fields("dynLinker dynSym dynOptions sharedLib linkOptions")

// targetFacts are the fields of target that tell one from another.
var targetFacts = strings.Fields("name title machine emulations codeAlign maxPage")

// targetParts are the interfaces of a target, and targetShapes the structures
// with numbers of one. A 0 there can mean that there is none, so that neutral
// code may ask for it.
var (
	targetParts  = strings.Fields("codeArch asmArch linkArch frontArch")
	targetShapes = strings.Fields("pltShape cfiFacts dynRelocs")
)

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
	src, err := newAsmSource("", text, formatELF)
	if err != nil {
		return false
	}
	a := newAssembler(formatELF)
	a.run(src)
	a.finish()
	return len(a.diags) == 0 && slices.ContainsFunc(a.sections, func(s *asmSection) bool { return s.code })
}

// text adds what a constant string has of the machine, and reports whether
// there is anything.
func (b *boundary) text(file, text string) bool {
	words := machineWord.FindAllString(text, -1)
	for _, word := range words {
		b.add(file, strconv.Quote(strings.ToLower(strings.TrimFunc(word, func(r rune) bool { return strings.ContainsRune(" -+:,.()", r) }))))
	}
	if a64Register.MatchString(text) || isA64Text(text) || isA64Code([]byte(text)) && !isPrintable(text) {
		b.add(file, "asm:"+strconv.Quote(strings.ReplaceAll(text[:min(len(text), 30)], " ", "_")))
		return true
	}
	return len(words) > 0
}

func isPrintable(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool {
		return r == utf8.RuneError || !strconv.IsPrint(r) && !strings.ContainsRune("\n\t\r\f\v", r)
	})
}

// number is the same for a constant integer of the type typ, nil if that is not
// known. A named one has its own finding where it is declared, but for the number
// of a relocation, which only its type tells from another one.
func (b *boundary) number(file string, v constant.Value, typ types.Type, named bool) bool {
	n, ok := constant.Uint64Val(constant.ToInt(v))
	if !ok || n > math.MaxUint32 {
		return false
	}
	if t, ok := typ.(*types.Named); ok && t.Obj().Pkg() != nil && t.Obj().Pkg().Name() != "main" {
		return false // a constant of ELF
	}
	if !named && isA64Word(uint32(n)) {
		b.add(file, fmt.Sprintf("insn:%#08x", n))
		return true
	}
	if typ == nil {
		return false
	}
	basic, ok := typ.Underlying().(*types.Basic)
	if ok && basic.Kind() == types.Uint32 && relocNumbers[n] {
		b.add(file, fmt.Sprintf("reloc:%d", n))
		return true
	}
	return false
}

// isA64Word reports whether a number is likely to be an instruction: it is one
// in the main table of the encoding, with something in the high bits that is not
// a mask, whose ones are in one run.
func isA64Word(n uint32) bool {
	run := n >> bits.TrailingZeros32(n)
	if n>>28 == 0 && n>>24 != 0x0a && n>>24 != 0x0b && n>>24 != 0x0e && n>>24 != 0x0f || run&(run+1) == 0 {
		return false
	}
	switch n >> 25 & 15 {
	case 0, 1, 2, 3: // nothing, or SVE, which gaston does not have
		return false
	}
	return n>>24&31 != 0x1b || n>>29&3 == 0 // multiplications have a 0 there
}

// isA64Code reports whether bytes are one instruction or more.
func isA64Code(code []byte) bool {
	if len(code) == 0 || len(code)%4 != 0 {
		return false
	}
	for ; len(code) > 0; code = code[4:] {
		if !isA64Word(binary.LittleEndian.Uint32(code)) {
			return false
		}
	}
	return true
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

// boundarySource has what the runs of the test share: the standard library, as
// the type checker reads it.
var boundarySource = sync.OnceValues(func() (*token.FileSet, types.Importer) {
	fset := token.NewFileSet()
	return fset, importer.ForCompiler(fset, "source", nil)
})

// findBoundary looks at the package, with one file more if planted is not "".
func findBoundary(t *testing.T, planted string) *boundary {
	t.Helper()
	fset, from := boundarySource()
	parse := func(dir string) (files []*ast.File) {
		pkg, err := build.Default.ImportDir(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		// By its name such a file would be left out on other machines, silently.
		// The test PTY and opt-in timing instrumentation are host-only.
		pkg.IgnoredGoFiles = slices.DeleteFunc(pkg.IgnoredGoFiles, func(n string) bool { return n == "pty_other_test.go" || n == "pty_linux_test.go" || n == "ztimelog.go" })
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
	if planted != "" {
		f, err := parser.ParseFile(fset, "planted.go", planted, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	fileOf := func(pos token.Pos) string { return filepath.Base(fset.Position(pos).Filename) }
	for _, name := range arm64Files {
		if !slices.ContainsFunc(files, func(f *ast.File) bool { return fileOf(f.Pos()) == name }) {
			t.Errorf("arm64Files has %s, which is no file of the package", name)
		}
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: from}
	checked, err := conf.Check("gaston", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := conf.Check(muslsrcPath, fset, musl, &types.Info{Types: info.Types}); err != nil {
		t.Fatal(err)
	}

	b := &boundary{map[string]map[string]int{}, map[string]bool{}}
	// constants adds what the constant expression e has, as a whole or, if that
	// is nothing, in its parts: it reports whether to look at those.
	constants := func(file string, e ast.Expr) bool {
		tv := info.Types[e]
		if list, ok := e.(*ast.CompositeLit); ok {
			var code []byte
			for _, elem := range list.Elts {
				tv := info.Types[elem]
				if basic, ok := tv.Type.(*types.Basic); !ok || basic.Kind() != types.Uint8 || tv.Value == nil {
					return true
				}
				n, _ := constant.Uint64Val(tv.Value)
				code = append(code, byte(n))
			}
			if isA64Code(code) {
				b.add(file, fmt.Sprintf("insn:%x", code))
			}
			return len(code) == 0
		}
		if tv.Value == nil {
			return true
		}
		_, named := e.(*ast.Ident)
		if _, ok := e.(*ast.SelectorExpr); ok {
			return true // of a package: by its name
		}
		switch tv.Value.Kind() {
		case constant.String:
			return named || !b.text(file, constant.StringVal(tv.Value))
		case constant.Int:
			return !b.number(file, tv.Value, tv.Type, named)
		}
		return true
	}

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
			e, ok := n.(ast.Expr)
			return !ok || constants(file, e)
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
		if isArm64File(user) || appleBackend(user) {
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

	// ofType reports whether e is of one of the types of target.go, or a pointer to it.
	ofType := func(e ast.Expr, names ...string) bool {
		typ := info.Types[e].Type
		if p, ok := typ.(*types.Pointer); ok {
			typ = p.Elem()
		}
		n, ok := typ.(*types.Named)
		return ok && n.Obj().Pkg() == checked && slices.Contains(names, n.Obj().Name())
	}
	isTarget := func(e ast.Expr) bool { return ofType(e, "target") || ofType(e, targetParts...) }
	isMachine := func(e ast.Expr) bool {
		n, ok := info.Types[e].Type.(*types.Named)
		return ok && info.Types[e].Value == nil && n.Obj().Name() == "Machine" && n.Obj().Pkg().Path() == "debug/elf"
	}
	object := func(e ast.Expr) types.Object {
		switch e := e.(type) {
		case *ast.Ident:
			return cmp.Or(info.Uses[e], info.Defs[e])
		case *ast.SelectorExpr:
			return info.Uses[e.Sel]
		}
		return nil
	}
	// isFact reports whether e is a fact of the target, converted perhaps, a part
	// of one or with constants; shape says that it is a number of one of the
	// shapes. facts are the variables and functions that have one.
	facts := map[types.Object]bool{checked.Scope().Lookup("targets"): true}
	var isFact func(e ast.Expr) (fact, shape bool)
	isFact = func(e ast.Expr) (fact, shape bool) {
		if e == nil {
			return false, false
		}
		if isMachine(e) {
			return true, false
		}
		switch e := e.(type) {
		case *ast.Ident:
			shape, fact := facts[object(e)]
			return fact, fact && !shape
		case *ast.SelectorExpr:
			if ofType(e.X, targetShapes...) {
				basic, ok := info.Types[e].Type.Underlying().(*types.Basic)
				return ok && basic.Info()&types.IsInteger != 0, true
			}
			return ofType(e.X, "target") && slices.Contains(targetFacts, e.Sel.Name), false
		case *ast.ParenExpr:
			return isFact(e.X)
		case *ast.IndexExpr:
			return isFact(e.X)
		case *ast.SliceExpr:
			return isFact(e.X)
		case *ast.CallExpr:
			if len(e.Args) == 0 {
				return isFact(e.Fun) // one of ours, see below
			} else if len(e.Args) == 1 {
				return isFact(e.Args[0])
			}
		case *ast.BinaryExpr:
			if info.Types[e.Y].Value != nil {
				return isFact(e.X)
			} else if info.Types[e.X].Value != nil {
				return isFact(e.Y)
			}
		}
		return false, false
	}
	// remember notes that a variable has the value of e.
	remember := func(to types.Object, e ast.Expr) {
		if fact, shape := isFact(e); fact && to != nil && fileOf(to.Pos()) != "target.go" && !isArm64File(fileOf(to.Pos())) {
			facts[to] = !shape
		}
	}
	for range 3 { // one can come from another
		for _, f := range files {
			if isArm64File(fileOf(f.Pos())) || fileOf(f.Pos()) == "target.go" {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for i, e := range n.Lhs {
						if id, ok := e.(*ast.Ident); ok && len(n.Lhs) == len(n.Rhs) && (n.Tok == token.ASSIGN || n.Tok == token.DEFINE) {
							remember(object(id), n.Rhs[i])
						}
					}
				case *ast.ValueSpec:
					for i, id := range n.Names {
						if len(n.Values) == len(n.Names) {
							remember(object(id), n.Values[i])
						}
					}
				case *ast.RangeStmt:
					if id, ok := n.Value.(*ast.Ident); ok && !isTarget(id) {
						remember(object(id), n.X)
					}
				case *ast.FuncDecl:
					if n.Body != nil && len(n.Body.List) == 1 && n.Type.Params.NumFields() == 0 {
						if ret, ok := n.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
							remember(object(n.Name), ret.Results[0])
						}
					}
				}
				return true
			})
		}
	}
	// asks reports whether comparing x with y asks which target there is.
	asks := func(x, y ast.Expr) bool {
		if isTarget(x) {
			return true
		}
		v := info.Types[y].Value
		fact, shape := isFact(x)
		return v != nil && fact && !(shape && v.Kind() == constant.Int && constant.Sign(v) == 0)
	}
	// asksCall is the same of a call, such as strings.HasPrefix(tgt.name, "aa"),
	// and of anything that package reflect is to say about the target.
	asksCall := func(call *ast.CallExpr) bool {
		fn, ok := object(call.Fun).(*types.Func)
		if !ok || fn.Pkg() == nil {
			return false
		}
		of := fn.Pkg().Path()
		if of == "reflect" {
			return slices.ContainsFunc(call.Args, isTarget)
		}
		if !slices.Contains([]string{"strings", "bytes", "slices", "regexp", "path", "cmp"}, of) || len(call.Args) < 2 {
			return false
		}
		fixed := func(e ast.Expr) bool {
			_, list := e.(*ast.CompositeLit)
			return list || info.Types[e].Value != nil
		}
		return slices.ContainsFunc(call.Args, fixed) && slices.ContainsFunc(call.Args, func(e ast.Expr) bool { fact, _ := isFact(e); return fact })
	}
	policy := func(user string) bool { return !isArm64File(user) && user != "target.go" }
	spelled := func(e ast.Expr) string { return strings.ReplaceAll(types.ExprString(e), " ", "") }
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
					if policy(user) && (asks(n.X, n.Y) || asks(n.Y, n.X)) {
						b.add(user, "asks:"+spelled(n))
					}
				}
			case *ast.SwitchStmt:
				if n.Tag == nil || !policy(user) {
					return true
				}
				for _, c := range n.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						if asks(n.Tag, e) {
							b.add(user, "asks:"+spelled(&ast.BinaryExpr{X: n.Tag, Op: token.EQL, Y: e}))
						}
					}
				}
			case *ast.CallExpr:
				if policy(user) && asksCall(n) {
					b.add(user, "asks:"+spelled(n))
				}
			case *ast.IndexExpr: // of a table by a fact
				if _, table := info.Types[n.X].Type.Underlying().(*types.Map); table && policy(user) {
					if fact, _ := isFact(n.Index); fact {
						b.add(user, "asks:"+spelled(n))
					}
				}
			case *ast.TypeAssertExpr:
				if policy(user) && isTarget(n.X) {
					b.add(user, "asks:"+spelled(n.X)+".(type)")
				}
			}
			if e, ok := n.(ast.Expr); ok && !arm64 && !appleBackend(user) && user != "system.go" {
				return constants(user, e)
			}
			return true
		})
	}
	return b
}

func TestTargetBoundary(t *testing.T) {
	b := findBoundary(t, "")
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

// boundaryPlants are lines that a neutral file must not have, each with what the
// test finds. The first two are right.
var boundaryPlants = []struct{ code, want string }{
	{`func plant0() bool { return tgt.front.features().half() && tgt.facts.charSigned }`, ""},
	{`func plant1(at uint64) bool { return at%tgt.codeAlign == 0 && tgt.link.dyn().tlsDesc == 0 && isElse("false pulse", 0xffff0000) }
func isElse(string, uint32) bool { return true }`, ""},

	{`func plant2() bool { return tgt.link.plt().header == 32 }`, "asks:tgt.link.plt().header==32"},
	{`func plant3() bool { return strings.HasSuffix(tgt.link.loader(), "musl-aarch"+"64.so.1") }`, `"aarch64"`},
	{`func plant4() bool { n := tgt.name; return n[0] == 'a' }`, "asks:n[0]=='a'"},
	{`func plant5() bool { align := tgt.codeAlign; return align == 4 }`, "asks:align==4"},
	{`func plant6() bool { return strings.HasPrefix(tgt.name, "aa") }`, `asks:strings.HasPrefix(tgt.name,"aa")`},
	{`func plant7() bool { return tgt.asm == asmArch(nil) }`, "asks:tgt.asm==asmArch(nil)"},
	{`func plant8() bool { return reflect.TypeOf(tgt.link).Name()[0] == 'a' }`, "asks:reflect.TypeOf(tgt.link)"},
	{`func plant9() bool { return runtime.GOARCH == "arm"+"64" }`, `"arm64"`},
	{`type plantReloc uint32
func plant10(rtype uint32) bool { return plantReloc(rtype) == 283 }`, "reloc:283"},
	{`func plant11(rtype uint32) bool { const call = 282; return rtype == call }`, "reloc:282"},
	{`func plant12(text []byte) { binary.LittleEndian.PutUint32(text, 3573751839) }`, "insn:0xd503201f"},
	{`func plant13(text []byte) { copy(text, "\xc0\x03\x5f\xd6") }`, `asm:"\xc0\x03_\xd6"`},
	{`func plant14(text []byte) { copy(text, []byte{0x1f, 0x20, 0x03, 0xd5}) }`, "insn:1f2003d5"},
	{`func plant15() string { return "__gaston_init_lse_atomics" }`, `"__gaston_init_lse_atomics"`},
	{`func plant16() string { return "fix-cortex-a53" }`, `"cortex"`},
	{`func plant17(insn uint32) bool { return insn&(0x3f<<26) == 0x25<<26 }`, "insn:0x94000000"},
	{`func plant18(r elf.R_AARCH64) bool { return false }`, "elf.R_AARCH64"},
	{`func plant19() bool { return tgt.link.classify(275).code }`, "reloc:275"},
	{`func plant20() bool { return len(targets) == 1 }`, "asks:len(targets)==1"},
	{`func plant21() bool { switch tgt { case targets[0]: return true }; return false }`, "asks:tgt==targets[0]"},
	{`func plant22() bool { return tgt.link.classify(1<<8+21).size == 4 }`, "reloc:277"},
	{`func plant23() bool { return map[string]bool{"x": true}[tgt.name] }`, `asks:map[string]bool{…}[tgt.name]`},
	{`func plant24() string { return "x" + "30" }`, `asm:"x30"`},
	{`func plant25(m elf.Machine) bool { return uint16(m) == 183 }`, "asks:uint16(m)==183"},
	{`func plant26() int { return 0xd65f03c0 >> 0 }`, "insn:0xd65f03c0"},
	{`func plant27() uint32 { return 0xD503_3BBF }`, "insn:0xd5033bbf"},
	{`func plant28() bool { _, ok := tgt.asm.relocNamed("R_" + "AARCH" + "64_CALL26"); return ok }`, `"aarch64"`},

	{`func plant29() bool { _, ok := tgt.link.(interface{ erratum() }); return ok }`, "asks:tgt.link.(type)"},
	{`func plantAlign() int { return int(tgt.codeAlign) }
func plant30() bool { return plantAlign() > 1 }`, "asks:plantAlign()>1"},
	{`func plant31() bool { for _, e := range tgt.emulations { if e == "elf" { return true } }; return false }`, `asks:e=="elf"`},
	{`func plant32() string { return "+LSE, simd" }`, `"lse"`},
	{`func plant34() string { return "int32" + "x4_t" }`, `"int32x4"`},
	{`func plant33() string { return "x86 int8 x 16 charm_ harm" }`, ""},
}

func TestBoundaryFinds(t *testing.T) {
	src := "package main\nimport (\"debug/elf\"; \"encoding/binary\"; \"reflect\"; \"runtime\"; \"strings\")\n"
	want := map[string]int{}
	for _, p := range boundaryPlants {
		if src += p.code + "\n"; p.want != "" {
			want[p.want]++
		}
	}
	// Each of these is found by itself, whatever else is in the string.
	for i, text := range strings.Split("arm_neon.h|arm_sve_vector_bits|__builtin_neon_|neon |int32x4_t|cortex-a53|+crypto|__x8_save|uint8x16_t|+sve2", "|") {
		if b := (&boundary{uses: map[string]map[string]int{}}); !b.text("x", text) {
			t.Errorf("%d: nothing is found in %q", i, text)
		}
	}
	got := findBoundary(t, src).uses["planted.go"]
	for what, n := range want {
		if got[what] != n {
			t.Errorf("%s is found %d times, want %d", what, got[what], n)
		}
	}
	for what, n := range got {
		if want[what] == 0 {
			t.Errorf("%s is found %d times, which nothing is planted for", what, n)
		}
	}
}
