#!/usr/bin/env python3
# make.py TREE: writes a patch for each mutant below, against the clean TREE,
# and list.txt: name, hook, the checks of abicheck to try first, what it does.
import difflib, sys, os
tree = sys.argv[1]
here = os.path.dirname(os.path.abspath(__file__))
M = []
def m(name, hook, only, file, old, new, what): M.append((name, hook, only, file, old, new, what))
R='symbols|copies|dynamic|static|foreign|relocs'
# link: apply, classify, relax, tpOffset
m('lo12-mask','link.apply',R,'linkreloc.go','uint32(target&0xfff)>>scale<<10','uint32(target&0x7ff)>>scale<<10','LO12 fields lose bit 11')
m('ldst128-scale','link.apply','relocs|foreign','linkreloc.go','		return lo12(4)','		return lo12(3)','the offset of a 16-byte access scaled by 8')
m('adr-field','link.apply','relocs|foreign','linkreloc.go','uint32(d)&3<<29 | uint32(d>>2)&0x7ffff<<5','uint32(d)&3<<29 | uint32(d>>2)&0x3ffff<<5','ADR loses the sign bit')
m('adrp-range','link.apply','absolute','linkreloc.go','pages >= 1<<20) && rtype','pages >= 1<<21) && rtype','ADRP out of range upwards goes unnoticed')
m('movw-check','link.apply','absolute','linkreloc.go','%2 == 0 && group < 3','%2 == 0 && group < 2','no overflow check of MOVW_UABS_G2')
m('adr-classify','link.classify','relocs|foreign','linkreloc.go','rAArch64LdPrelLo19, rAArch64AdrPrelLo21,\n','rAArch64LdPrelLo19,\n','ADR_PREL_LO21 is no relocation of an instruction')
m('tlsdesc-relax-reg','link.relax',R,'linkreloc.go','uint32(target&0xffff)<<5 | insn>>5&31, nil','uint32(target&0xffff)<<5 | insn&31, nil','TLSDESC relaxed into the register of the function, not X0')
m('tlsdesc-not-relaxed','link.relax',R,'dynlink.go','	initial := l.d.executable()\n','	initial := false\n','an executable keeps the call through a TLS descriptor')
m('weak-condbr','link.relax','relocs|symbols','dynlink.go','return patch(rtype, place+4)','return patch(rtype, place+8)','a conditional branch to an undefined weak symbol skips one more')
m('got-abs','link.relax','absolute','dynlink.go','s.here() && !l.preempted(s) && !s.abs','s.here() && !l.preempted(s)','the GOT load of an absolute symbol is computed instead')
m('tpoffset-align','link.tpOffset','static|symbols|foreign','tls.go','return tcbSize + (vaddr-tcbSize)&(align-1)','return tcbSize + 0*(vaddr+align)','the offset from the thread pointer ignores the alignment')
# link: dyn
m('globdat','link.dyn',R,'dynlink.go','l.relocate(rAArch64GlobDat, s','l.relocate(rAArch64JumpSlot, s','JUMP_SLOT where GLOB_DAT belongs')
m('jumpslot','link.dyn',R,'dynout.go','<<32|rAArch64JumpSlot)','<<32|rAArch64GlobDat)','GLOB_DAT where JUMP_SLOT belongs')
m('copy-number','link.dyn',R,'dynlink.go','rAArch64Copy          = 1024','rAArch64Copy          = 1029','the number of COPY')
m('relative-number','link.dyn',R,'dynlink.go','rAArch64Relative      = 1027','rAArch64Relative      = 1032','IRELATIVE for RELATIVE')
m('tprel-number','link.dyn',R,'dynlink.go','rAArch64TLSTPRel64    = 1030','rAArch64TLSTPRel64    = 1029','DTPREL64 for TPREL64')
m('tlsdesc-number','link.dyn',R,'dynlink.go','rAArch64TLSDesc       = 1031','rAArch64TLSDesc       = 1028','DTPMOD64 for TLSDESC')
m('rela-order','link.dyn',R,'dynout.go','cmp.Or(cmp.Compare(a.info>>32, b.info>>32), cmp.Compare(a.at, b.at))','cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.info>>32, b.info>>32))','.rela.dyn sorted by address and not by symbol')
m('static-tls-flag','link.dyn',R,'dynlink.go','if !desc && l.d.kind == kindShared {','if desc && l.d.kind == kindShared {','DF_STATIC_TLS for descriptors, not for initial-exec')
m('protected-preempted','link.dyn',R,'dynlink.go','|| s.vis != elf.STV_DEFAULT {','|| s.vis == elf.STV_HIDDEN {','a protected symbol of a library can be preempted')
m('copy-align','link.dyn','copies|symbols','dynlink.go','align: max(s.lib.align, 1)','align: min(max(s.lib.align, 1), 8)','a copied object aligned to 8 at most')
m('copy-alias-weak','link.dyn','copies','dynlink.go','a.weak = sym.bind == elf.STB_WEAK','a.weak = sym.bind == elf.STB_GLOBAL','weak names of a copied object exported as global')
m('gotpage15','link.dyn','relocs|foreign','dynlink.go','d := slot - l.gotSec.addr&^0xfff','d := slot - l.gotSec.addr','LD64_GOTPAGE_LO15 from the start of the GOT and not of its page')
# link: plt, fixups, loader, routines, relink
m('plt-entry-4','link.plt',R,'dynlink.go','uint64(s.plt-1)*pltEntrySize\n','uint64(s.plt-1)*pltEntrySize + 4\n','calls enter the PLT entry one instruction late')
m('plt-header-slot','link.plt',R,'dynout.go','set(1, l.gotPlt.addr+16)','set(1, l.gotPlt.addr+8)','the PLT header loads the wrong slot')
m('plt-lazy','link.plt',R,'dynout.go','le.PutUint64(l.gotPlt.data[off:], l.codeBase)','le.PutUint64(l.gotPlt.data[off:], l.codeBase+pltHeader)','unbound slots point to the first entry, not the header')
m('erratum-page','link.fixups','erratum|foreign','erratum.go','if place&0xfff < 0xff8 ||','if place&0xfff < 0xffc ||','erratum 843419 is looked for at 0xffc only')
m('erratum-data','link.fixups','erratum','erratum.go','return strings.HasPrefix(last.name, "$d")','return last.name == "$d"','$d.1 is no mapping symbol')
m('adr-far','link.fixups','far','elfgen.go','encMOVK(regX17, int(d>>16), 16)','encMOVK(regX17, int(d>>16&0x7fff), 16)','a far backward ADR loses its sign')
m('CONTROL-moved','none','text','arm64.go','package main\n','package main\n\n// A comment\n// moves the code,\n// and nothing else.\n','code moved: has to SURVIVE')
m('loader-name','link.loader','dynamic|symbols','dynopt.go','d.interp = muslsrc.DefaultLoader','d.interp = "/lib/ld-musl-aarch64_be.so.1"','the loader of another machine')
m('loader-file','link.loader','dynamic|symbols','dynopt.go','d.interp = strings.TrimSpace(string(data))','d.interp = string(data)','the loader that the sysroot names, with its newline')
m('lse-barrier','link.routines','routines','lseatomics.go','cb.emit(encDMBISH())\n				}\n				cb.emit(encRET())','cb.emit(encNOP())\n				}\n				cb.emit(encRET())','the _sync atomics without their barrier')
m('quad-rt','link.routines','routines','quadrt.go','mrs x7, fpcr','mrs x7, fpsr','binary128 arithmetic reads the wrong register')
m('relink-visibility','link.classify','relocatable','relink.go','return min(a, b)','return max(a, b)','-r merges visibilities the wrong way')
# code: genCode, genText
m('pic-protected','code.genCode','corpus-pic|modes|symbols','pic.go','			if isFunc {\n				return true\n			}','			if !isFunc {\n				return true\n			}','protected objects and functions change places in PIC')
m('pie-defined','code.genCode','symbols|modes|corpus-pie','pic.go','return picMode == picPIE && r.defined[name]','return picMode == picPIE && r.defined[name] && !isFunc','a PIE takes its own functions from the GOT')
m('tls-model-option','code.genCode','modes|symbols','pic.go','return max(model, tlsModelOption)','return model','-ftls-model= does nothing')
m('noplt-register','code.genCode','corpus-noplt|symbols','pic.go','	cb.emitGOTAddr(regX16, addrOfFunc, name)\n	cb.emit(encBLR(regX16))','	cb.emitGOTAddr(regX17, addrOfFunc, name)\n	cb.emit(encBLR(regX17))','-fno-plt calls through X17')
m('tls-gd-call','code.genCode','symbols|modes','pic.go',', {3, rAArch64TLSDescCall}}','}','no TLSDESC_CALL')
m('tls-ie-add','code.genCode','symbols|modes','pic.go','encADDreg(regX9, regX9, regX17)','encADDreg(regX9, regX17, regX9)','operands of the ADD of initial-exec swapped')
m('relro-section','code.genCode','corpus-pic|modes','pic.go','if g.SectionName == "" || g.SectionName == stdRodata {','if g.SectionName == stdRodata {','constants with addresses not in .data.rel.ro')
m('text-frame','code.genText','text','arm64.go','g.insn("MOVD R30, 8(RSP)")   // save LR','g.insn("MOVD R30, 16(RSP)")   // save LR','-asm saves LR elsewhere')
m('text-fcvt','code.genText','text','arm64.go','g.insn("FCVTZUD F0, R0")','g.insn("FCVTZSD F0, R0")','-asm converts double to unsigned as signed')
m('text-new-panic','code.genText','text','arm64.go','		case IRMod:\n','		case IRMod:\n			if fn.Name == "main" {\n				panic("no remainder")\n			}\n','-asm panics for a remainder in main')
m('text-panic-says','code.genText','text','arm64.go','opcode %v not supported (in %s)','opcode %v not supported (%s)','the panic of -asm says something else')
# asm
m('smulh','asm.instruction','asm-rows','asmtable.go','return encSMULH(a.r(0)','return encUMULH(a.r(0)','smulh encoded as umulh')
m('uzp-trn','asm.encode','asm-rows','asmtablesimd.go','"zip1", "", "uzp2", "trn2", "zip2"','"zip1", "", "trn2", "uzp2", "zip2"','uzp2 and trn2 swapped')
m('stlxrb','asm.instruction','asm-rows','asmtablebase.go','"w,w,mem", memPlain(0x0800FC00 | w)','"w,w,mem", memPlain(0x08007C00 | w)','stlxrb without release')
m('sysreg','asm.operands','asm-rows','asmsysregs.go','tpidr2_el0 5e85','tpidr2_el0 5e84','the number of tpidr2_el0')
m('constraint-j','asm.operands','asm-stmts','asmstmt.go','return v <= 0 && add(-v)','return v < 0 && add(-v)','constraint J without 0')
m('modifier-a','asm.operands','asm-stmts','asmstmt.go','"lxwca", modifier','"lxwc", modifier','no %a of a label')
m('cfi-column','asm.cfi','asm-text|asm-files','asmcfi.go','a.emit([]byte{byte(fr.column)})','a.emit([]byte{byte(fr.column) &^ 1})','an even return column in the CIE')
m('cfi-cfa','asm.cfi','asm-text|asm-files','asmcfi.go','a.emit(uleb(cfaDefCFA, 31, 0))','a.emit(uleb(cfaDefCFA, 29, 0))','the first CFA is X29')
m('nop-fill','asm.nops','asm-text|asm-files','asmfile.go','for i := int(-from & 3); i+4 <= n','for i := int(from & 3); i+4 <= n','NOPs from the wrong byte on')
m('tprel-lo12-128','asm.dataReloc','relocs|asm-text','asmreloc.go','552, 554, 556, 558, 570','552, 554, 556, 558, 571','the 16-byte :tprel_lo12: is the _nc one')
m('reloc-name','asm.relocNamed','asm-text|relocnames','asmdirective.go','if typ == 0 && name != "R_AARCH64_NONE" {','if typ == 0 {','.reloc does not take R_AARCH64_NONE')
m('xword','asm.directives','asm-text','asmdirective.go','".xword": integers(8)','".xword": integers(4)','.xword of 4 bytes')
# front
m('macro-sha3','front.macros','target','armfeature.go','{"__ARM_FEATURE_SHA3", "1", "sha3"}','{"__ARM_FEATURE_SHA3", "1", "sha2"}','__ARM_FEATURE_SHA3 with sha2')
m('profile','front.options','target','armfeature.go','profile = "82"','profile = "65"','-march=armv8-r has the profile A')
m('machine','front.typeFacts','target|static','identity.go','return "aarch64-linux-gnu"','return "aarch64-unknown-linux-gnu"','-dumpmachine')
m('va-list','front.vaList','target','varargs.go','"__vr_offs"','"__vr_off"','a member of va_list has another name')
m('c10-pair','front.classify','testdata|modes','abi.go','a.ngrn = (a.ngrn + 1) &^ 1','a.ngrn = (a.ngrn + 0) &^ 1','a 16-byte argument begins at an even register, below')
m('neon-sqdmulh','front.builtins','neon','neontable.go','vqdmulh_laneq | DQS | s16 s32 | T T Q lQ | sqdmulh','vqdmulh_laneq | DQS | s16 s32 | T T Q lQ | sqrdmulh','vqdmulh_laneq rounds')
m('headers','front.headers','target','preproc.go','	"arm_fp16.h": armFP16Header,','	"arm_fp16.h": armACLEHeader,','<arm_fp16.h> has the text of another header')
m('char-sign','front.typeFacts','testdata|modes','layout.go','const plainCharSigned = false','const plainCharSigned = true','plain char is signed')
out=[]
for n,h,o,f,a,b,w in M:
    s=open(f'{tree}/{f}').read()
    if s.count(a)<1: print('NOT FOUND',n); continue
    if s.count(a)>1: print('note:',n,'has',s.count(a),'places; the first is changed')
    t=s.replace(a,b,1)
    d=difflib.unified_diff(s.splitlines(1),t.splitlines(1),f'a/{f}',f'b/{f}')
    open(f'{here}/{n}.patch','w').write(''.join(d))
    out.append('\t'.join((n,h,o,w)))
open(f'{here}/list.txt','w').write('\n'.join(out)+'\n'); print(len(out))

# edits.txt: what each does and where, to make it again when the code has moved.
import re
with open(f'{here}/edits.txt','w') as e:
    e.write('Each mutant: file, the function or declaration it is in, the text to find (first place) and the text to put there.\n')
    for n,h,o,f,a,b,w in M:
        s=open(f'{tree}/{f}').read(); at=s.index(a)
        d=[x for x in re.finditer(r'^(func|var|const|type|package)\b[^\n]*',s[:at+len(a)],re.M) if x.start()<=at]
        line=s.count('\n',0,at)+1
        e.write(f'\n== {n}  [{h}]  {w}\n{f}:{line}  in: {d[-1].group(0) if d else "-"}\n--- find\n{a.strip(chr(10))}\n--- put\n{b.strip(chr(10))}\n')
