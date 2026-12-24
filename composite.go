package main

// compositeType returns the composite of the compatible types a and b (C11
// 6.2.7p3): what either of them knows of the bound of an array and of the
// parameters of a function, at any depth.
func compositeType(a, b *CType) *CType {
	if a == nil || b == nil || a == b || a.Kind != b.Kind {
		return a
	}
	to := func(pointee *CType) *CType {
		if pointee == a.Pointee {
			return a
		}
		c := *a
		c.Pointee = pointee
		return c.copied()
	}
	switch {
	case a.IsFuncType:
		if fn := compositeFunc(a.Fn, b.Fn); fn != a.Fn {
			c := *a
			c.Fn = fn
			return c.copied()
		}
	case a.Kind == TypeIntArray:
		// A bound that is a constant, else one that is not, else none.
		known := func(ct *CType) bool { return ct.SizeVar == "" && ct.Len >= 0 }
		if !known(a) && (known(b) || a.SizeVar == "" || a.SizeVar == "*" && b.SizeVar != "") {
			a, b = b, a
		}
		return to(compositeType(a.Pointee, b.Pointee))
	case isPtrType(a.Kind) && a.Pointee != nil && b.Pointee != nil:
		return to(compositeType(a.Pointee, b.Pointee))
	}
	return a
}

func compositeFunc(f, g *FuncType) *FuncType {
	switch {
	case f == nil || g == nil || f == g || g.NoProto:
		return f
	case f.NoProto:
		out := *g
		out.Ret = compositeType(f.Ret, g.Ret)
		return &out
	}
	out, changed := *f, false
	out.Ret, out.Params = compositeType(f.Ret, g.Ret), make([]*CType, len(f.Params))
	changed = out.Ret != f.Ret
	for i, p := range f.Params {
		out.Params[i] = p
		if i < len(g.Params) {
			out.Params[i] = compositeType(p, g.Params[i])
		}
		changed = changed || out.Params[i] != p
	}
	if !changed {
		return f
	}
	return &out
}
