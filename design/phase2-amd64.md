# Phase 2: code for AMD64

Status: a design of January 2, 2027, against master `38f5dba1`; the open questions are decided (last section). Nothing is built. Phase 1 put the processor behind
`target.go` (`multiarch-plan.md`, `arch-integration/phase1.md`); this is the first real processor after arm64.

**Goal.** `gaston --target=x86_64-linux-musl hello.c -o hello` makes an AMD64 Linux program with gaston's own code generator,
assembler, linker and build of musl, static and dynamic. No output for arm64 Linux or macOS changes.

**Not in this phase:** AMD64 macOS, the small default C library (`libgastonc.a`), AVX and the `<immintrin.h>` family,
`-masm=intel`, an optimizer, x32 and 32-bit code.

## What the code says today

- The driver is ready for a second processor: `selectedTarget` finds it before any other option is read, wherever `--target=` stands.
  Two messages in `parseSystemName` still name one processor only, and the tests run only arm64 programs (`requireProgRunner`).
- The code generator keeps every value in a slot of the frame and loads operands into fixed registers. `genFuncBody` is about
  550 lines for over 100 operations. `buildFrame`, `functionLayout` and `codeInput.generate` are shared already.
- `abi.go`, `callconv.go`, `valueenc.go` and `elfgen.go` are arm64's, whatever their names say. `abiType` has one class for a whole
  structure; the AMD64 ABI has one for each 8 bytes.
- Arithmetic on `long double` is a call of a libgcc function for binary128 (`quadgen.go`: `__addtf3`). AMD64 has the 80 bits of the
  x87, which the front end does not know.
- musl's `printf` and `strtod` compute in `long double`, so **musl cannot be built before the x87 works**. This sets the order below.
- musl has the files for `x86_64`; `muslsrc.Port` has none. Its `.s` files use about 90 different instructions.
- The boundary test knows two kinds of files, neutral and arm64's.

## Decisions

| # | Question | Proposal | Why |
|---|---|---|---|
| 1 | How is code generated? | As for arm64: values in slots, fixed scratch registers, one switch over the IR in `amd64gen.go`. No register allocator. | It works, the frame code is shared, and a wrong program is easy to trace. Speed can come later for both processors. |
| 2 | Share the switch over the IR? | No. Only what Phase 1 shared. | `multiarch-plan.md` section 10: a method for each operation would be the same code with more calls. |
| 3 | Encoders | One table, used by the code generator and the assembler. | arm64 has two, which had to be held against each other. AMD64's prefixes, ModRM and SIB are easy to get wrong twice. |
| 4 | Least processor | x86-64-v1: SSE2, `cmpxchg` up to 8 bytes. 16-byte atomics are calls. | gcc's default. |
| 5 | `long double` | A format in `typeFacts` instead of the flag `quad`: double in 16 bytes, binary128 or x87. For x87 the front end emits IR operations with the type, and the code generator writes x87 instructions. | libgcc has no `__addxf3`. Private helpers would make gaston's objects unusable for gcc's linker. |
| 6 | Constants of that type | Rounded once from the source text to 64 bits. | Through binary128 they would be rounded twice. |
| 7 | Structures as arguments | A classifier of its own in `amd64abi.go`. `argByRef` is never true, `resultByRef` for class MEMORY. | The rules have nothing in common with `abi.go`. |
| 8 | Save area of a variadic function | `generalSave: 176, vectorSave: 0`, with the 6 general registers first and the 8 vector registers behind them. | `va_list` has one pointer to both, and `buildFrame` puts the vectors first. This needs no change there. |
| 9 | Red zone | Never used. | An asm statement may push. |
| 10 | Vector operators | `vectorText` returns "" at first, so they are done by elements. Vectors of 16 bytes are still passed in XMM registers. | Correct without SSE code. |
| 11 | `__SSE2__` and the like | Not defined, until the headers that go with them are there. | A program that sees them includes `<emmintrin.h>`. This differs from gcc and goes into the README. |
| 12 | Code model | Small, all references relative to RIP. Out of range is an error. | gcc's default. |
| 13 | File names | `amd64*.go`. Never `*_amd64.go`. | Go reads the suffix as a build constraint. |
| 14 | Branches | One pull request to master for each milestone. Until M4 `--help` calls the target unfinished. | arm64's output is checked on each, so no long branch is needed. |

## Milestones

Each ends with its check passing, and with arm64's output unchanged (next section).

**M0. Room for two.** No AMD64 code.
- Messages name all targets. The tests can run a program of either processor, natively or in QEMU.
- The boundary test takes a list of backends. Neither may use the other's names.
- The format of `long double` is a fact (decision 5), with arm64's two formats going through it.
- The probe tries what changed in the contract.

**M1. 42.** `int main(void) { return 42; }`, compiled, linked statically and run in QEMU.
- The core of the encoder; constants, calls, returns; `.text`, PC32 and PLT32; a `_start` that the linker supplies.
- This goes through every layer once, so that what the contract lacks shows early.

**M2. The C of a program without a library.** Three lanes that meet only in `target.go`:
- *Code:* integers, `__int128`, pointers, `switch`, SSE floating point, structures, variadic and nested functions, atomics, `alloca`.
- *Assembler:* AT&T syntax, short and long jumps, CFI; what musl's `.s` files, its inline asm and our tests use; asm statements with
  the letters `a b c d S D q x` and the modifiers.
- *Linker:* static links with objects of gcc's: `GOTPCRELX`, TLS in the static form, `IRELATIVE`.

**M3. x87.** `long double` in the front end, the code generator, the assembler and the ABI: class X87 is returned in `st(0)` and passed
in memory. `fctrl` and MXCSR are kept apart.

**M4. musl, static.** A `Port` for x86_64, a sysroot with its name, `cmd/muslbuild`. Then libc-test, the conformance corpora and the
programs of `cmd/progtest`, each with a tracked list of its own. From here on the target is usable.

**M5. Position-independent code.** `-fPIC`, PIE, shared libraries, the PLT, copy relocations, TLS in all four models with the changes
from one to another, `libc.so`. It can begin after M2, beside M3.

**M6. What a release needs.** `-g` (lines, variables, `.debug_frame`), `.eh_frame`, packages in `cmd/buildsys`, random programs,
the README and a release archive.

## How we know that it is right

- **Encodings:** every row of the table against GNU as, as `asmtable_test.go` does for arm64, with registers 8 to 15, RSP, RBP, R12 and R13
  as bases, and displacements of 0, 8 and 32 bits.
- **Calling convention:** gaston's callers with gcc's functions and the other way round, over generated signatures with structures of
  mixed classes, `long double` and `__int128`, as `TestABIInterop` has it.
- **Programs:** the expected output is that of gcc for AMD64. Local runs use QEMU; the `AMD64` workflow runs them on a real processor,
  which has the last word on memory order and x87 flags.
- **arm64 does not change:** for every pull request `cmd/hostcheck`, `cmd/progtest -objects` and `cmd/abicheck` against the master it
  starts from, and the macOS jobs. Allowed are the messages and `--help` text that name the targets.
- **The tests can fail:** for each hook of `target.go` at least one planted fault in the AMD64 code that they catch.

The development host has `qemu-x86_64` 8.2.2, `x86_64-linux-gnu-gcc` 13.3.0 and its binutils 2.42, the versions of its gcc for
arm64. A static program of that gcc, with a `long double`, runs there.

## Where the contract may not hold

`multiarch-plan.md` has the table of what each hook means for x86-64. None of it has run. The likeliest to change:

1. **Structures in mixed registers.** `paramArg` has one `isFP` for an argument. AMD64 needs the tag of the structure at the call, which is there,
   and its classifier in the code generator; irgen must not decide more than memory or not.
2. **Operations on `long double`** (decision 5): new uses of the type in the IR, which `frameshare.go` must know; and `isWide`, which takes every
   floating type of 16 bytes for binary128.
3. **Variadic calls** pass the number of vector registers in AL, also for a function without a prototype. It is simplest to set AL for every call.
4. **`-r` and objects** whose jumps have two lengths: `sizes` takes the longest where a relocation stays.
5. **The linker without a GOT** in a static link: a `GOTPCRELX` that cannot be changed into an address needs one.

A change of the contract is a commit of its own, with arm64 and the probe in it.

## Decided by Ian on January 2, 2027

1. **Scope:** `-musl` only. The small default C library is left out.
2. **Default on an AMD64 host:** AMD64 programs, from the release that has M6 on, with `GASTON_TARGET` to go back. Until then arm64, as today.
3. **Decision 11:** the first release does not define `__SSE2__`. The README says so.
4. **The older bugs of #197:** #198, #199 and #200 are mended before M2, since they give wrong output; the others any time.
5. **The reference tools** are installed on the host (see above).
