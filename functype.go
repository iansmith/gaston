package main

// functype.go — function signatures in the type system.
//
// A function type is a CType with Kind == TypeFuncPtr, IsFuncType == true and
// Fn describing the signature. A pointer to a function is held in the usual
// (TypeKind, Pointee) pair of a Node, StructField, symEntry or CType:
//
//	int (*fp)(long)              Type = TypeFuncPtr, Pointee = function CType
//	typedef int f_t(long);
//	f_t *fp;                     Type = TypePtr,     Pointee = function CType
//	int (**fpp)(long)            Type = TypePtr,     Pointee = {TypeFuncPtr, Pointee = function CType}
//
// signatureOf reads the signature back from the first two forms.

// FuncType is the signature of a function: what a call through a pointer to it
// needs in order to convert the arguments and interpret the result.
type FuncType struct {
	Ret      *CType
	Params   []*CType // fixed parameters; array parameters appear as pointers
	Variadic bool     // declared with a trailing "..."
	NoProto  bool     // declared as f(): parameter types unknown
}

// newFuncType builds a FuncType from a return type and the parameter nodes the
// grammar collected (a trailing node named "..." marks a variadic function; a
// single unnamed void parameter is the (void) prototype).
func newFuncType(ret *CType, params []*Node) *FuncType {
	ft := &FuncType{Ret: ret}
	if len(params) == 0 {
		ft.NoProto = true
		return ft
	}
	for _, p := range params {
		if p.Name == "..." {
			ft.Variadic = true
			break
		}
		if p.Type == TypeVoid && len(params) == 1 {
			break
		}
		ft.Params = append(ft.Params, paramCType(p))
	}
	return ft
}

// paramCType returns the adjusted type of a parameter node.
func paramCType(p *Node) *CType {
	kind, ptee := arrayParamToPtr(p)
	ct := &CType{Kind: kind, Pointee: ptee}
	if kind == TypeStruct {
		ct.Tag = p.StructTag
	}
	return ct
}

// funcTypeCType builds the CType of a function type (typedef int f(params)).
func funcTypeCType(ret *CType, params []*Node) *CType {
	return &CType{Kind: TypeFuncPtr, IsFuncType: true, Fn: newFuncType(ret, params)}
}

// funcPtrCType builds the CType of a pointer to a function.
func funcPtrCType(ret *CType, params []*Node) *CType {
	return &CType{Kind: TypeFuncPtr, Pointee: funcTypeCType(ret, params)}
}

// funcPtrNode builds a node of the given kind whose type is a pointer to a
// function returning ret.
func funcPtrNode(kind NodeKind, name string, ret *CType, params []*Node) *Node {
	return &Node{Kind: kind, Type: TypeFuncPtr, Name: name, Pointee: funcTypeCType(ret, params)}
}

// funcPtrArrayNode builds a node for an array of n pointers to functions of
// type fn; n is -1 for an unknown bound.
func funcPtrArrayNode(kind NodeKind, name string, n int, fn *CType) *Node {
	return &Node{Kind: kind, Type: TypeIntArray, Name: name, Val: n, ElemType: TypeFuncPtr, ElemPointee: fn}
}

// signatureOf returns the signature of the function a value of type
// (kind, pointee) designates or points to, or nil when it is unknown.
func signatureOf(kind TypeKind, pointee *CType) *FuncType {
	if (kind == TypeFuncPtr || kind == TypePtr) && pointee != nil && pointee.IsFuncType {
		return pointee.Fn
	}
	return nil
}

// funcType converts a symbol-table signature to a FuncType.
func (sig *FuncSig) funcType() *FuncType {
	ft := &FuncType{
		Ret:      &CType{Kind: sig.ReturnType, Tag: sig.ReturnStructTag, Pointee: sig.ReturnPointee},
		Variadic: sig.IsVariadic,
		NoProto:  sig.NoProto,
	}
	for i, k := range sig.Params {
		ct := &CType{Kind: k}
		if i < len(sig.ParamPointees) {
			ct.Pointee = sig.ParamPointees[i]
		}
		if i < len(sig.ParamStructTags) {
			ct.Tag = sig.ParamStructTags[i]
		}
		ft.Params = append(ft.Params, ct)
	}
	return ft
}

// valuePointee returns the Pointee to record on a declaration whose type is ct.
// A declaration of function type (a parameter "cmp_f cmp") is adjusted to a
// pointer to that function.
func (ct *CType) valuePointee() *CType {
	if ct.IsFuncType {
		return ct
	}
	if isPtrType(ct.Kind) {
		return ct.Pointee
	}
	return nil
}

// paramNodes returns parameter nodes equivalent to ft's parameters, for
// declaring a function through a function typedef.
func (ft *FuncType) paramNodes() []*Node {
	var out []*Node
	for _, p := range ft.Params {
		out = append(out, &Node{Kind: KindParam, Type: p.Kind, StructTag: p.Tag, Pointee: p.Pointee})
	}
	if ft.Variadic {
		out = append(out, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."})
	}
	return out
}
