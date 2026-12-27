import json,os,sys
S=os.path.dirname(os.path.abspath(__file__));W=os.getcwd()
M=[
("va-never-pointer","varargs.go",[("	return isPtrType(list.Kind)\n","	return false && isPtrType(list.Kind)\n")]),
("va-array-no-param","varargs.go",[("(n.Type == TypeIntArray || isPtrType(n.Type)) &&","n.Type == TypeIntArray &&")]),
("va-array-any-pointer","varargs.go",[("&& ctypeStructTag(typeOf(n).Pointee) == list.Pointee.Tag","&& (isPtrType(n.Type) || ctypeStructTag(typeOf(n).Pointee) == list.Pointee.Tag)")]),
("va-pointer-any","varargs.go",[("return isPtrType(n.Type) && compatible(unqualified(typeOf(n)), list)","return isPtrType(n.Type)")]),
("va-copy32","varargs.go",[("constAddr(sizeofCT(list, g.prog.StructDefs))","constAddr(32+0*sizeofCT(list, g.prog.StructDefs))")]),
("va-raw-tag","varargs.go",[("g.addLocal(name, list, 0)","_ = list\n		g.addLocal(name, structCType(vaListTag), 0)")]),
("va-argwords-always","varargs.go",[("case !(tgt.facts.argWords && ap.Kind","case !(ap.Kind")]),
("va-start-always","semcheck.go",[("	if tgt.facts.argWords {","	if true {")]),
("argref-16","irstruct.go",[("!tgt.front.argByRef(arg.StructTag, g.prog.StructDefs)","g.sizeof(typeOf(arg)) <= 16")]),
("resref-16","irgen.go",[("tgt.front.resultByRef(n.StructTag, g.prog.StructDefs)","g.sizeof(structCType(n.StructTag)) > 16")]),
("frame-instrument8","instrument.go",[("_, ret := tgt.front.frameRecord()","ret := 8")]),
("frame-ret8","builtins.go",[("caller, ret := tgt.front.frameRecord()","caller, _ := tgt.front.frameRecord()\n		ret := 8")]),
("frame-caller0","builtins.go",[("fp = load(fp, caller)","_ = caller\n			fp = load(fp, 0)")]),
("unnamed-always","layout.go",[('child.Name != "" || tgt.facts.unnamedBits','true')]),
("wchar-literal-unsigned","strlit.go",[("		if tgt.facts.wcharSigned {","		if false {")]),
("wchar-if-unsigned","preproc.go",[('case prefix == "L" && tgt.facts.wcharSigned:','case false:')]),
("char-value-unsigned","strlit.go",[("	if tgt.facts.charSigned {","	if false {")]),
("char-if-unsigned","preproc.go",[("!tgt.facts.charSigned}","true}")]),
("char-type-unsigned","ast.go",[("return !tgt.facts.charSigned","return true")]),
("char-load-unsigned","layout.go",[("return tgt.facts.charSigned","return false")]),
("char-complex-unsigned","complex.go",[("t == TypeChar && !tgt.facts.charSigned","t == TypeChar")]),
("half-suffix","half.go",[('src == "f16" && slices.Contains(tgt.facts.halfTypes, TypeFloat16)','src == "f16"')]),
("half-bsuffix","half.go",[('src == "bf16" && slices.Contains(tgt.facts.halfTypes, TypeBF16)','src == "bf16"')]),
("half-macros","half.go",[("	if slices.Contains(tgt.facts.halfTypes, TypeBF16) {","	if true {")]),
("half-names","lexer.go",[("range tgt.facts.halfTypes","range []TypeKind{TypeFP16, TypeFloat16, TypeBF16}")]),
("vector-modes","vector.go",[("slices.Contains(tgt.facts.vectorModes, size)","(size == 8 || size == 16) && !slices.Contains([]int{0}, size)")]),
("pragma-aarch64","pragmacpp.go",[("slices.Contains(tgt.front.pragmas(), second)",'second == "aarch64"')]),
("attr-limits","attrs.go",[("limits, own := tgt.front.attributes()[name]; own",'limits, own := tgt.front.attributes()[name]; own && strings.HasPrefix(name, "a")')]),
("macros-aarch64","preproc.go",[("factMacros()+tgt.front.macros()",'factMacros()+tgt.front.macros()+"#define __aarch64__ 1\\n"')]),
("macros-cas16","preproc.go",[("factMacros()+tgt.front.macros()",'factMacros()+tgt.front.macros()+"#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16 1\\n"')]),
("limits-char","preproc.go",[("	if tgt.facts.charSigned {\n		src =","	if false {\n		src =")]),
("limits-wchar","preproc.go",[('		src = wcharTypedef.ReplaceAllString(src, "typedef int${1}wchar_t;")\n',"")]),
("no-headers-of-target","preproc.go",[("content, ok = texts[filename]",'content, ok = texts[filename]\n		ok = ok && strings.HasPrefix(filename, "arm")')]),
("missing-headers","preproc.go",[("_, missing := tgt.front.headers()","var missing map[string]string")]),
("quad-always","sysroot.go",[("useQuad = tgt.facts.quad","useQuad = true")]),
("char-fixed","flags.go",[("case changes && tgt.facts.charFixed:","case changes && false:")]),
("setjmp-regs","setjmpbuiltin.go",[("arrayCType(leafCType(TypeLong), preservedRegs())","arrayCType(leafCType(TypeLong), min(preservedRegs(), 20))")]),
]
names=[]
for n,f,rs in M:
    if not rs: continue
    s=open(f).read()
    for a,b in rs:
        c=s.count(a)
        if c!=1: print("COUNT",n,c,a[:50]); break
        s=s.replace(a,b)
    else:
        d=f"{S}/mutf/{n}"; os.makedirs(d,exist_ok=True)
        open(f"{d}/{f}","w").write(s)
        json.dump({"Replace":{f"{W}/{f}":f"{d}/{f}"}},open(f"{d}/o.json","w")); names.append(n)
open(S+"/mutf/names","w").write("\n".join(names)+"\n"); print(len(names))
