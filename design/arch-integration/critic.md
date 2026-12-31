# Verdict: GO WITH CHANGES

The seams are in the right places. Five signatures are wrong for x86-64, and several arm64 facts that the lanes must remove have no hook at all. Fix section A before the lanes start.

Paths are relative to the contract worktree at e766fa79, which I left unchanged. **[V]** means I ran it or read it in the code or the psABI. **[B]** means I only believe it. The target and boundary tests pass on the tip.

## A. Must change before the lanes start

**A1. `apply` and `canApply` do not get the addend [V].**
- x86 GOT relocations are `G + GOT + A - P`, so A belongs to the field. On arm64, A selects the symbol address.
- gas gives `mov foo@GOTPCREL(%rip)` A = -4, and `cmpl $imm, foo@GOTPCREL(%rip)` A = -8.
- dynlink.go:1024 and 1061 refuse any addend that is not computed away, so every unrelaxed x86 GOT load is an error.
- The IE→LE and TLSDESC→LE rewrites need S - TP without the -4. A `target` that already includes A hides it.
- asmfile.go:907 turns a local label into section + offset. For a GOT field that loses the symbol.

**A2. One relocation cannot absorb the next [V for the gas output].**
- x86 GD is `TLSGD x-4` followed by `PLT32 __tls_get_addr-4`. GD→LE and LD→LE rewrite both.
- Otherwise the scan makes a PLT entry, or an undefined symbol, for `__tls_get_addr`. The scan must know this, so `canApply` has to say it.
- The plan's claim that "no signature above would change" is therefore false.
- The plan also omits LD: `TLSLD` has one slot pair per module, and `DTPOFF32` is a further class.

**A3. `relocInfo` loses facts that arm64 needs [V].**
- **Thread:** `classify` returns `relocUnknown` for types the assembler accepts but the linker does not apply, such as 513, 514, 539 and 560. asmfile.go:883 and 907 need to know they are TLS: `.reloc 0, R_AARCH64_TLSGD_ADR_PAGE21, tv` makes `tv` STT_TLS today. The neutral `asmTLSReloc` (512 to 573, asmfile.go:919) has no replacement.
- **Code or data:** PREL32 in .text is refused today ("unsupported relocation type R_AARCH64_PREL32 … in .rela.text"). x86 PC32 has to be allowed there. `plain` cannot tell these apart.

Proposed for A1 to A3:

```go
type relocInfo struct {
    class       relocClass
    size, align uint64
    plain, near bool
    thread      bool // for every known type, also of class relocUnknown
    code        bool // the linker takes it in code
    fieldAddend bool // the addend belongs to the field, not to the symbol
}
type relocUse struct { rtype uint32; form linkForm; addend int64 }

// covers: how many of the relocations that follow are done with this one
canApply(text []byte, off uint64, r relocUse) (ok bool, covers int)
apply(text []byte, off uint64, r relocUse, place, sym uint64) error
```

- arm64 computes `sym + addend`.
- For an undefined weak TLS symbol, neutral code passes 0 and 0, as dynlink.go:1052 and linker.go:1138 do now.
- State in the contract that forms are decided in the scan and remembered. A second `canApply` on rewritten bytes can answer differently.
- Add classes `relocTLSGD`, `relocTLSLD` and `relocDTPOff`, and `dtpMod` and `dtpOff` in `dynRelocs`.

**A4. `vaList() *StructDef` cannot say "array" or "pointer" [V].**
- For `void *` it must return nil, and irgen.go:1147 then calls `mustSize` on it.
- lexer.go:138 hard-codes a structure type.

```go
vaList() (typ *CType, def *StructDef) // struct, array of one, or pointer; def may be nil
```

- Also state that Src1 of `IRVAArg` and `IRVAStart` is the address of the list object.

**A5. Vector lowering has no hook [V].**
- Plan section 6 gives `simdOperators` to CODE, but no interface has a method for it.
- The choice between an instruction and element-by-element code is made in irgen (vectorgen.go:182 and 213).

```go
// in codeArch; "" means element by element
vectorText(op string, elem TypeKind, bytes int) string // op includes "splat", "unary -"
```

- The widths 8 and 16 are target facts too.

**A6. `linkRoutine` cannot express the default runtime [V].**
- `main`, `exit` and `__posix_stdio_init` fall back to `_exit`, `__no_exit` and `__no_stdio_init` (linker.go:1010-1030). `refs` means "must exist".
- Routines refer to pseudo-variables that the linker must recognise: `GOT:getauxval`, `sbrk_cur_brk`, `tls_tp`, `_DYNAMIC`, `environ` and the array bounds.

```go
fallback map[string]string // of refs: the inner label used if nothing defines it
```

- Add `refSlot` to `refKind` for `GOT:getauxval`, and list the names the linker supplies in the contract.

**A7. Listed exceptions that no hook can remove [V].**

| Exception | Missing hook |
|---|---|
| `a53Fix`, `a53FixNames`, `linkA53Fix` (driver.go:58, linkflags.go:102, main.go:165) | `linkArch.repairOption(name, value string) (mode repairMode, known bool, err error)`, and a place for `noA53Fix` |
| `regFP`, `platformReg` (asmstmt.go:222, 228, 252) | `asmOperandRules.special() (frame, chain int)` |
| `armTarget`, `targetState`, `pragmaTarget`, `declaredTarget` (ast.go:372, attrs.go:1133, irgen.go:27, lexer.go:65, preproc.go:2486) | an opaque `targetFeatures` type, with hooks for the attribute, the pragma, the macros and "has feature". Needed only before FRONT starts. |

**A8. GOT layout is a fixed arm64 fact [V].**
- dynout.go:852 puts `_GLOBAL_OFFSET_TABLE_` at `.got`, and :939 puts `_DYNAMIC` in `.got[0]`.
- GNU ld for x86 puts both at `.got.plt`.
- Add `gotBaseInPLT bool` to `pltShape`.

**A9. Mapping symbols [V].** asmfile.go:972 always writes `$x` and `$d`. x86 objects have none. Add `mapping bool` to `target`.

**A10. Ownership [V].**
- The plan says va_list needs semcheck.go, attrtype.go and builtindecl.go, but its own table lists them as "nobody edits". Give them to FRONT.
- asm.go:214 tests register 31 and is also "nobody edits". Give it to CODE.
- The operand rules are split: asmstmt.go is CODE's, arm64operands.go and the adapter are ASM's. Give both operand parts to CODE.
- `asmAlt` has only "any general register", so x86 `a` or `D` cannot be expressed. That change crosses the same split.

**A11. A bad `--target=` leaves `tgt` nil [V].** driver.go:130 assigns before it checks the error. Assign only on success. driver.go is frozen, so the orchestrator has to do it.

## B. Can be done inside one lane

**ASM**
- **Nil `tgt` in init [V]:** calling `tgt.asm.directives()` in the `init` at asmdirective.go:185 panics, because that init runs before target.go's. Look the directives up at use, and cache them: the adapter builds a new map per call.
- **Message order [V]:** `.bss` then `foo lbl` says "an instruction in section '.bss'"; in `.text` it says "unknown instruction 'foo'". If `instruction()` reports the unknown name, the first message changes. Make it `pending() (bool, *asmError)`.
- **Relaxation:** define `sizes` for a relocation that stays in the object: take the longest. In an asm statement of C, a relaxable `jmp 1f` would hit "the size of the statement depends on…" (asmunit.go:195).
- **Remaining 4s [V]:** asmfile.go:389, 394, 634, 640; asmunit.go:197; asmdirective.go:1204.
- **Literal pools:** `poolOperand` takes an `asmInst`, so it has to move behind `instruction`. The scanner already carries the assembler.

**CODE**
- `genCode` returns one error. The prefixes "genObjectFile:" and "genObjectFile custom section %q:" (objgen.go:413, 478) apply to fixup errors only, so arm64's `genCode` must add them.
- Relocation and symbol order can be reproduced from `codeResult` [V, read against objgen.go:870-1089].
- asmgoto.go:97 holds a `*codeBuilder`. It needs label offsets instead.
- asmstmt.go:208 (alignment 4, size%4) and the modifier list "lxwcabhsdq" are A64 facts.

**LINK**
- **fenv [V]:** `routinesDefault` returns only `_start`. The seven fenv routines that linker.go:711 adds are missing.
- **Order [V]:** `routinesHelpers` has `__gaston_init_lse_atomics` last; dynlink.go:481 puts it before the helpers. Using the set's order changes bytes.
- **Static GOT [V]:** linker.go has no GOT. `cmpl $imm, foo@GOTPCREL(%rip)` cannot be relaxed, so such an object needs one, or the dynamic path.
- **Messages:** a routine's branch out of range now says `"main" is out of range of the instruction at…`. Through `apply` it becomes "a branch is out of range". Only programs over 128 MB show it.
- **Alignment:** `classify` gives ABS64 align 1, but .text refuses offset 10 today [V]. Use `max(align, codeAlign)` in code.
- **Range of plain fields:** neutral code cannot know signedness (x86 `32` against `32S`). Let `apply` return a typed range error.
- **`.eh_frame`:** the x86 psABI type is 0x70000001, which linker.go:304 refuses. gas here wrote PROGBITS.
- `isUndefRef`, `selectPrimsOf` and `lseFlagWanted` are policy inside arm64 files. Move them to neutral ones.
- Erratum 843419 is expressible in both paths. The dynamic path must keep its NOP padding (dynout.go:930).

**FRONT**
- wchar_t is `unsigned int` in strlit.go:10 and preproc.go:2694. The format of long double, `__fp16` and `__bf16` (lexer.go:135) are also unconditional. `typeFacts` has only `charSigned`.
- transparentunion.go:203 returns `abiType` from a neutral file. Move it to abi.go.
- `__va_start` walks arguments as one array (varargs.go:61), which is AAPCS64 layout.

**PROBE**
- `driverBin` builds the binary without test files, so the probe cannot use "the ordinary driver path" [V]. Run it in-process, without `t.Parallel`.
- `TestMain` caches the library declarations, which contain `__builtin_va_list`, for arm64 (main_test.go:21, builtins.go:66). A probe with another form of va_list gets stale types.

## C. What boundary_test.go misses

I added these to a scratch copy and the test still passed [V]:
- `tgt == targets[0]`, `tgt.machine == 183`, `tgt.codeAlign == 4`
- the literals `0xd503201f`, `283` and `512..573`, and A64 text in a string
- `asmRegister`, `asmOpnd` and `opndVec`: asmparse.go counts as neutral, so all its A64 types are invisible
- one more use of `relocInsn` in linker.go, because exceptions are per name and not counted
- an arm64 `init` that fills a neutral function variable
- policy placed in a file named `arm64*.go`

From reading the test:
- Fields are listed without their type (`.name`, `.at`), so one exception covers others.
- `internal/muslsrc` is not looked at.
- Struct members that are functions (`pltShape.write`, `lazy`, `cfiFacts.register`) are not checked as hooks.

Cheap fixes: count uses, qualify fields by type, list asmparse.go as arm64 until it is split, and compare `tgt` only in target.go.

## D. Walkthroughs that work

- `call foo@PLT` works, and so does `jne ext`, which gas also gives PLT32, not a branch type.
- Lazy PLT works: `write` has the index and `lazy` can be entry + 6. With IBT, ld points the slot at the entry itself.
- Copy relocations and static-pie work through `needAddress` and `needs.dynamic`.
- GOTPCRELX to `lea` works once A1 is in. The bytes before `off` are reachable.
- `tpOffset` is enough for variant II. The in-place TLS of the default runtime is not: x86 needs a self-pointer at `%fs:0`, and `layoutTLS` reserves nothing.
- riscv: a low half needs the `auipc`'s place and target, which `apply` can take as arguments. `ADD`/`SUB` pairs need `dataReloc` to return two types. `ALIGN` is only required where the section has `RELAX`, so gaston's own assembler can avoid it; foreign objects cannot be linked with `repair` as it stands.

**The plan's table:** these match the psABI: x86 PLT 16/16, riscv PLT 32/16 with a 16-byte `.got.plt` header, riscv `tp` just past the TCB, and TLSDESC. x86 CFI (1, 16, rsp+8) matches gas. I did not confirm either va_list row or the riscv CFI row in a document [B].

## E. Hooks without a caller

- `genCode`, `instruction`, `encode`, `resolve`, `sizes`, `directives`, `headers`: right shape, apart from the points above.
- `apply`, `canApply`, `routines`: need A1, A2 and A6.
- `room` and `repair`: acceptable, but they are arm64's erratum under a neutral name. They will not serve riscv relaxation, so do not present them as if they could.
- `relocGOTBase`: reuses `place` for the GOT address. Harmless, but the only class that does.
