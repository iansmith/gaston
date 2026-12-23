// globals.go — what all declarations of a file-scope name say together.
package main

// mergeGlobals leaves one entry for each object, however often it is declared:
// its initialized definition, else a tentative one, else a declaration
// (C11 6.9.2). What any declaration says about linkage, alignment, section and
// the bound of an array holds for the object. The entry stays where the first
// declaration was.
func mergeGlobals(globals []IRGlobal) []IRGlobal {
	rank := func(g *IRGlobal) int {
		switch {
		case g.IsExtern:
			return 0
		case len(g.InitData) == 0:
			return 1
		}
		return 2
	}
	at := make(map[string]int)
	var out []IRGlobal
	for _, g := range globals {
		i, dup := at[g.Name]
		if !dup {
			at[g.Name] = len(out)
			out = append(out, g)
			continue
		}
		keep, other := out[i], g
		if rank(&other) > rank(&keep) {
			keep, other = other, keep
		}
		keep.Align = max(keep.Align, other.Align)
		if len(keep.InitData) == 0 {
			// An array without a bound has the size of at most one element.
			keep.Size = max(keep.Size, other.Size)
		}
		keep.IsStatic = keep.IsStatic || other.IsStatic
		keep.IsWeak = keep.IsWeak || other.IsWeak
		if keep.SectionName == "" {
			keep.SectionName = other.SectionName
		}
		out[i] = keep
	}
	return out
}
