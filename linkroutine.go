// linkroutine.go — which routines the linker adds to a program (linkRoutine of
// target.go), and how they get into its code. What they do is the target's.
package main

import (
	"cmp"
	"debug/elf"
	"maps"
	"slices"
)

// muslEntry is the program entry point; it is always needed in musl mode.
const muslEntry = "_start"

// muslStartC is what the _start shim calls; musl's crt1.o defines it.
const muslStartC = "_start_c"

// ldsoEntry is the entry point of musl's loader, which is its libc.so. The
// library with this entry gets musl's routines from the linker; every other
// output that uses musl's shared library has them from there.
const ldsoEntry = "_dlstart"

// isUndefRef reports whether sym is a named reference to a symbol that its
// object does not define. Weak references count: they bind to a definition
// that is present, they just do not require one.
func isUndefRef(sym lnkSym) bool {
	return (sym.binding == elf.STB_GLOBAL || sym.binding == elf.STB_WEAK) &&
		sym.secName == "" && sym.name != ""
}

// linkNames returns the names objs define and those they refer to without
// defining them.
func linkNames(objs []*objFile) (defined, referenced map[string]bool) {
	defined, referenced = map[string]bool{}, map[string]bool{}
	for _, obj := range objs {
		for _, sym := range obj.syms {
			if isLinkableDef(sym) {
				defined[sym.name] = true
			} else if isUndefRef(sym) {
				referenced[sym.name] = true
			}
		}
	}
	return defined, referenced
}

// symbols returns every global symbol the routine defines.
func (r linkRoutine) symbols() []string {
	return slices.Concat([]string{r.name}, r.aliases, r.inner)
}

// selectRoutines returns, in table order, the routines that objs (or another
// selected routine) reference and that no object defines. The entry point is
// always referenced if startFiles is set.
func selectRoutines(table []linkRoutine, objs []*objFile, startFiles bool) []linkRoutine {
	defined, referenced := linkNames(objs)
	return selectRoutinesFrom(table, defined, referenced, startFiles)
}

func selectRoutinesFrom(table []linkRoutine, defined, referenced map[string]bool, startFiles bool) []linkRoutine {
	work := slices.Collect(maps.Keys(referenced))
	// The shim is wanted unless there are to be no start files, and then still
	// for a crt1.o that was named.
	if startFiles || defined[muslStartC] {
		work = append(work, muslEntry)
	}
	byName := make(map[string]int, len(table)) // symbol → index
	for i, r := range table {
		for _, name := range r.symbols() {
			byName[name] = i
		}
	}
	needed := make([]bool, len(table))
	for len(work) > 0 {
		name := work[0]
		work = work[1:]
		i, ok := byName[name]
		if !ok || defined[name] || needed[i] {
			continue
		}
		needed[i] = true
		work = append(work, table[i].refs...)
	}
	var out []linkRoutine
	for i, r := range table {
		if needed[i] {
			out = append(out, r)
		}
	}
	return out
}

// selectDefault returns the routines of a program of the default runtime: the
// first one of the set, which every such program has, whoever refers to it, and
// of the others those that objs need.
func selectDefault(objs []*objFile, needs routineNeeds) []linkRoutine {
	table := runtimeRoutines(routinesDefault, needs)
	return append(table[:1:1], selectRoutines(table[1:], objs, false)...)
}

// helperRoutines are the routines that a compiler calls, chosen for a link.
type helperRoutines struct {
	routines []linkRoutine
	init     []linkRoutine // the constructor for the flag, if the target has one
	flag     string        // the name of their flag, "" if they have none
	// supply: the linker supplies the flag, since a routine of its own or an object
	// refers to it, and no object defines it. calls: such a routine is there.
	supply, calls bool
}

func selectHelpers(objs []*objFile) helperRoutines {
	var h helperRoutines
	var table []linkRoutine
	for _, r := range runtimeRoutines(routinesHelpers, routineNeeds{}) {
		h.flag = cmp.Or(h.flag, r.flag)
		if r.init {
			h.init = append(h.init, r)
		} else {
			table = append(table, r)
		}
	}
	defined, referenced := linkNames(objs)
	h.routines = selectRoutinesFrom(table, defined, referenced, false)
	h.calls = slices.ContainsFunc(h.routines, func(r linkRoutine) bool { return r.flag != "" })
	h.supply = h.flag != "" && !defined[h.flag] && (h.calls || referenced[h.flag])
	return h
}

// runtimeRoutines binds the entry point and its fallback symbols for this
// link. A target may reuse its table for links with different options.
func runtimeRoutines(set routineSet, needs routineNeeds) []linkRoutine {
	table := tgt.link.routines(set)
	if set != routinesDefault && set != routinesMusl {
		return table
	}
	for i, r := range table {
		if r.name != muslEntry {
			continue
		}
		table = slices.Clone(table)
		if r.start != nil {
			start := r.start
			r.code = func() (*codeResult, error) { return start(needs) }
		}
		if !needs.flag {
			r.flag = ""
		}
		if needs.noStart && r.noMain != "" {
			r.fallback = maps.Clone(r.fallback)
			if r.fallback == nil {
				r.fallback = map[string]string{}
			}
			r.fallback["main"] = r.noMain
		}
		table[i] = r
		break
	}
	return table
}
