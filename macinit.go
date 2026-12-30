package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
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
// destructors (lexer.arraySection): 101 for .init_array.00101, and 65535, which
// is the one of a function that names none, for .init_array.
func arrayPriority(section string) int {
	_, priority := chunkOutput(section)
	return min(priority, 65535)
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
		g.destructors = map[string][]string{}
	}
	g.destructors[a.FiniArray] = append(g.destructors[a.FiniArray], fn)
}

// genDestructors compiles the constructors that register the destructors of
// the file, one for each priority that has any.
func (g *irGen) genDestructors() {
	if len(g.destructors) == 0 {
		return
	}
	var decls, funcs strings.Builder
	fmt.Fprintf(&decls, "int %s(void (*)(void), void *, void *);\n", registerDestructor)
	decls.WriteString("extern char __dso_handle __attribute__((visibility(\"hidden\")));\n")
	standIns := map[string]string{} // the name in the source, and the function that it stands for
	lists := map[string]string{}    // the function that registers, and the section of the pointer to it
	byPriority := func(a, b string) int { return cmp.Compare(arrayPriority(a), arrayPriority(b)) }
	for _, section := range slices.SortedFunc(maps.Keys(g.destructors), byPriority) {
		name := fmt.Sprintf(destructorsFunc, arrayPriority(section))
		lists[name] = ".init_array" + strings.TrimPrefix(section, ".fini_array")
		fmt.Fprintf(&funcs, "__attribute__((section(%q))) static void %s(void) {\n", destructorsSection, name)
		for _, fn := range g.destructors[section] {
			standIn := fmt.Sprintf(destructorStandIn, len(standIns))
			standIns[standIn] = fn
			fmt.Fprintf(&decls, "void %s(void);\n", standIn)
			fmt.Fprintf(&funcs, "\t%s(%s, 0, &__dso_handle);\n", registerDestructor, standIn)
		}
		funcs.WriteString("}\n")
	}
	prog := parseOwnSource(decls.String()+funcs.String(), "<destructors>", "the functions that register the destructors")

	// That __dso_handle is of this program or library, and the section of
	// the functions: said of what this source brings, and not of a symbol
	// that the program declares itself.
	if g.prog.SymAttrs == nil {
		g.prog.SymAttrs = map[string]*SymbolAttrs{}
	}
	for sym, a := range prog.SymAttrs {
		if g.prog.SymAttrs[sym] == nil && standIns[sym] == "" && g.globals[sym] == nil && !g.funcNames[sym] {
			g.prog.SymAttrs[sym] = a
		}
	}
	for _, decl := range prog.Children {
		switch {
		case decl.Kind == KindVarDecl && g.globals[decl.Name] == nil:
			g.addGlobal(decl, decl.Name) // __dso_handle
		case decl.Kind == KindFunDecl && !decl.IsExtern:
			g.funcNames[decl.Name] = true
			g.genFunc(decl)
			// The destructors themselves, by the names that they have in
			// the object file: one inside another function has a name that
			// is none of C. The address is that of the code, as a
			// constructor's in its list.
			fn := g.prog.Funcs[len(g.prog.Funcs)-1]
			for i, q := range fn.Quads {
				if real, ok := standIns[q.Extra]; ok && q.Op == IRFuncAddr {
					fn.Quads[i].Extra, fn.Quads[i].Quiet = real, true
				}
			}
			g.addFuncPointer(lists[decl.Name], decl.Name)
		}
	}
	g.prog.FuncRefs = slices.DeleteFunc(g.prog.FuncRefs, func(ref string) bool { return standIns[ref] != "" })
}
