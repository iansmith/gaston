package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// macinit.go: the destructors of a program for macOS (GAST-151).
//
// Linux runs the functions that .fini_array lists when a program ends
// (initfini.go). macOS has the list of what runs at the start,
// __DATA,__mod_init_func, and none for the end that a compiler still writes:
// a destructor is registered for the end when the program starts. So for each
// priority that has destructors the file gets a constructor of that priority,
// which gaston writes as clang does:
//
//	static void __GLOBAL_init_101(void) {
//		__cxa_atexit(first, 0, &__dso_handle);
//		__cxa_atexit(second, 0, &__dso_handle);
//	}
//
// It is after the program's own constructors of that priority. What is
// registered later runs earlier, so the destructors of one priority run in the
// reverse of their order in the file, and those of a priority that is started
// earlier run later: both as on Linux. __dso_handle is a symbol that the
// linker makes, and says which program or library registers; when a library
// is taken out of a running program, its destructors are run then.

const (
	registerDestructor = "__cxa_atexit"
	destructorsFunc    = "__GLOBAL_init_%d" // clang's name for it
	destructorsSection = "__TEXT,__StaticInit,regular,pure_instructions"
	destructorStandIn  = "__gaston_destructor_%d" // in the source below, for a function whose name C may not have
)

// arrayPriority is the priority in the name of a section of constructors or
// destructors (lexer.arraySection): 101 for .init_array.00101.
func arrayPriority(section string) int {
	if _, digits, ok := strings.Cut(strings.TrimPrefix(section, "."), "."); ok {
		n, _ := strconv.Atoi(digits)
		return n
	}
	return 65535
}

// runAtStartAndEnd makes the function fn a constructor, a destructor or both,
// as its attributes a say.
func (g *irGen) runAtStartAndEnd(a *SymbolAttrs, fn string) {
	g.addFuncPointer(a.InitArray, fn)
	if a.FiniArray == "" || !targetSystem.atexitDestructors {
		g.addFuncPointer(a.FiniArray, fn)
		return
	}
	if g.destructors == nil {
		g.destructors = map[int][]string{}
	}
	p := arrayPriority(a.FiniArray)
	g.destructors[p] = append(g.destructors[p], fn)
}

// genDestructors compiles the constructors that register the destructors of
// the file.
func (g *irGen) genDestructors() {
	for _, prio := range slices.Sorted(maps.Keys(g.destructors)) {
		name := fmt.Sprintf(destructorsFunc, prio)
		var src strings.Builder
		fmt.Fprintf(&src, "int %s(void (*)(void), void *, void *);\nextern char __dso_handle __attribute__((visibility(\"hidden\")));\n", registerDestructor)
		fmt.Fprintf(&src, "static void %s(void) __attribute__((section(%q)));\n", name, destructorsSection)
		standIns := map[string]string{}
		for i, fn := range g.destructors[prio] {
			standIn := fmt.Sprintf(destructorStandIn, i)
			standIns[standIn] = fn
			fmt.Fprintf(&src, "void %s(void);\n", standIn)
		}
		fmt.Fprintf(&src, "static void %s(void) {\n", name)
		for i := range g.destructors[prio] {
			fmt.Fprintf(&src, "\t%s("+destructorStandIn+", 0, &__dso_handle);\n", registerDestructor, i)
		}
		src.WriteString("}\n")

		lex := newLexer(src.String(), "<destructors>")
		yyParse(lex)
		if lex.errors > 0 || lex.result == nil {
			panic("irgen: the function that registers the destructors does not parse")
		}
		if err := semCheck(lex.result, false); err != nil {
			panic(fmt.Sprintf("irgen: the function that registers the destructors: %v", err))
		}
		// That __dso_handle is of this program or library, and the section
		// of the function.
		for sym, a := range lex.result.SymAttrs {
			if g.prog.SymAttrs[sym] == nil && standIns[sym] == "" {
				if g.prog.SymAttrs == nil {
					g.prog.SymAttrs = map[string]*SymbolAttrs{}
				}
				g.prog.SymAttrs[sym] = a
			}
		}
		for _, decl := range lex.result.Children {
			switch {
			case decl.Kind == KindVarDecl && g.globals[decl.Name] == nil:
				g.addGlobal(decl, decl.Name) // __dso_handle
			case decl.Kind == KindFunDecl && !decl.IsExtern:
				g.funcNames[decl.Name] = true
				g.genFunc(decl)
			}
		}
		// The functions themselves, by the names that they have in the object
		// file: one inside another function has a name that is none of C. The
		// address is that of the code, as a constructor's in its list.
		fn := g.prog.Funcs[len(g.prog.Funcs)-1]
		for i, q := range fn.Quads {
			if real, ok := standIns[q.Extra]; ok && q.Op == IRFuncAddr {
				fn.Quads[i].Extra, fn.Quads[i].Quiet = real, true
			}
		}
		g.prog.FuncRefs = slices.DeleteFunc(g.prog.FuncRefs, func(ref string) bool { return standIns[ref] != "" })
		g.addFuncPointer(".init_array"+strings.TrimPrefix(fmt.Sprintf(".%05d", prio), ".65535"), name)
	}
}
