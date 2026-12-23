# Gaston Musl Libc Support — Plan v3

**Goal:** gaston compiles musl 1.2.5 from source into `libmusl.a`, complete enough to
support gaston-compiled programs. Static, AArch64, Linux syscall ABI.

**Finish line:** gaston builds `libmusl.a`; gaston compiles musl's conformance suite
(libc-test) against it; the binaries run natively on a linux/arm64 host; the set of
passing tests equals the set that passes against a gcc-built musl 1.2.5 on the same
host, minus the tests covered by the deferred list below.

**Revision note:** v2 (July 2026, see git history) deferred threads, used a Docker
harness and stopped at a hello-world slice. v3 (2026-12-23 grill session) brings
threads and TLS in scope, sets libc-test as the finish line and runs tests natively.
The v3 decision log is authoritative; v2 decisions it does not mention still stand.

---

## Decision log v3 (2026-12-23)

| # | Decision |
|---|----------|
| E1 | Done = libc-test pass set matches the gcc-built reference, minus the deferred list |
| E2 | Assembly: keep v2 D4. Overlay headers replace musl's arch headers; arch primitives and the `.s` routines are functions whose bodies gaston's linker emits from Go. `musl/` is never patched. gaston gets no assembler and no general inline-asm engine |
| E3 | In scope: `__thread`/`_Thread_local` TLS codegen, and threads (`pthread_create`, `clone`, futex locks, cancellation) |
| E4 | Deferred: see the deferred list. **Only Ian adds to it.** Anything else that looks infeasible gets a written proposal with evidence under "Deferral proposals"; work continues on the rest |
| E5 | Reference oracle: gcc + make on the dev host build pristine musl and libc-test; used only to decide which tests are expected to pass |
| E6 | Each compiler or linker fix carries an isolated `testdata/` program that fails before the fix and passes after, in the same commit. No tickets. Commit subjects are prefixed with the milestone, e.g. `[musl M3]` |
| E7 | One pull request per unit of verified work, merged to `master` after the full test suite passes |
| E8 | Run tests execute natively on linux/arm64 (Docker only as a fallback on other hosts) |
| E9 | Discarded inline asm is an error in the musl build: any `__asm__` with a body that reaches the compiler fails the file, so nothing compiles to silence |
| E10 | **Compiler correctness is on the critical path.** On 2026-12-23 parallel lanes found that gaston deviated from C and the AArch64 ABI in basic ways (see "Compiler defects found"). None is deferred; each has one owner |
| E11 | `-mlong-double-64` makes `long double` exactly `double` (8 bytes). The musl build and programs linked against gaston-built musl use it, because musl requires `sizeof(long double) <= 8` when `LDBL_MANT_DIG == 53`. The default stays 16 bytes so picolibc is unaffected |
| E12 | Strict asm accepts an asm statement with an empty template (it emits nothing; musl uses it as an optimisation barrier) when it has no write-only output; everything else is still an error |
| E13 | A differential conformance corpus (c-testsuite, GCC c-torture execute) runs gaston against gcc; its result file is a regression baseline alongside the run tests |
| E14 | An existing test expectation may change only when gcc's output for the same source on linux/arm64 proves it wrong; each such change is listed in the pull request |

### v2 decisions still in force

- D2: musl owns all TLS init (`__init_tp` for the main thread, `pthread_create` for the rest).
- D3: startup is a linker-emitted `_start` shim (`mov x0, sp; bl _start_c`), then musl C.
- D4: arch primitives are extern functions with linker-emitted bodies (see E2).
- D5: configure output is committed to the tracked overlay; `musl/` is vendored and gitignored.
- D6: `STV_HIDDEN` deferred with dynamic linking.
- picolibc keeps serving mazarin; switching mazarin to musl is a separate effort.

## Deferred list

| Item | Consequence |
|------|-------------|
| True 128-bit `long double` | Overlay `bits/float.h` declares `long double` with `double`'s parameters, which musl supports. gaston's `long double` stays 16 bytes with the value in the low 64 bits. This differs from the standard AArch64 ABI; tests that need binary128 precision are excluded |
| `_Complex` arithmetic | `musl/src/complex/` is not built; complex tests are excluded |
| Dynamic linking | No `libc.so`, no `ldso`; `dlopen` and friends are musl's static stubs; dynamic tests are excluded |
| Non-aarch64 files | Only the aarch64 source selection is built |

## Deferral proposals

Waiting for the project owner; nothing here is excluded yet
(`third-party/musl/libc-test-deferred.txt` is empty). These 11 tests are the whole
distance between the measured 396 and the target 407.

| Tests | Proposal | Evidence |
|-------|----------|----------|
| `api/complex`, `api/tgmath`, `functional/tgmath` | Exclude under the existing `_Complex` deferral | All three fail to compile at the first `_Complex` declaration or `1.0fi` literal (`third-party/musl/gaston/causes.txt`, the only BUILDFAIL group); nothing else in them fails first |
| `math/acoshl`, `math/asinhl`, `math/erfcl`, `math/exp2l`, `math/lgammal`, `math/powl`, `math/tgammal`, `functional/strtod` | Exclude under the existing 128-bit `long double` deferral | With a 53-bit `long double` the `l` tests run the double tables without the tolerances the double tests have, and `strtod` rounds hex floats in `long double`. `third-party/musl/evidence/ld64.sh` shows that every deviation gaston prints (68 lines over the seven math tests) is also in the gcc-built musl's log of the double test, and that gcc compiling `floatscan.c` with `long double` replaced by `double` returns the same two wrong `strtod` values. The script exits 0 on master after #75 |

---

## Repository layout

- `musl/` — vendored musl 1.2.5, gitignored, never edited.
- `libc-test/` — vendored libc-test, gitignored, never edited.
- `third-party/musl/overlay/generated/` — committed configure output.
- `third-party/musl/overlay/arch/` — substituted arch headers; wins over `musl/` by `-I` order.
- `third-party/musl/` — fetch script, reference-oracle script and its committed results.

## Source selection

Follows musl's Makefile: every `src/*/*.c`, `src/malloc/mallocng/*.c`, and `crt/*.c`;
a file in `src/<dir>/aarch64/` replaces the generic file of the same base name.
Exceptions under this plan:

- `.s`/`.S` files are never assembled. Each is either replaced by a linker-emitted
  body (setjmp, longjmp, sigsetjmp, clone, vfork, syscall_cp, `__unmapself`,
  `__set_thread_area`, signal restorers, fenv, crti/crtn) or dropped in favour of the
  generic C file (memcpy, memset).
- `src/math/aarch64/*.c` (30 files) are one inline asm each; the linker emits these
  functions too, and the generic C files they replace are not built.
- `src/complex/` and `src/ldso/` dynamic pieces follow the deferred list.

## Milestones

| M | Content | Exit |
|---|---------|------|
| M0 | Foundation: native run tests, plan v3, reference oracle (gcc musl + libc-test results committed) | reference pass list exists |
| M1 | Build driver: aarch64 source list, overlay include order, strict-asm flag, per-file report, partial `libmusl.a`; baseline sweep uses the same list | honest in-scope failure count |
| M2 | Front-end gaps: drive in-scope compile failures to zero | every in-scope file compiles |
| M3 | Arch substitution: overlay `syscall_arch.h`, `atomic_arch.h`, `pthread_arch.h`, `crt_arch.h`, `bits/float.h`; linker-emitted bodies; musl link mode | primitives pass isolated tests |
| M4 | Vertical slice: static hello through real musl, run natively | correct output and exit code |
| M5 | libc-test harness driven by gaston; single-threaded failures driven to the reference | functional, regression and math sets match, minus threads/TLS |
| M6 | TLS: `.tdata`/`.tbss`, `PT_TLS`, local-exec codegen | TLS exerciser and libc-test TLS tests pass |
| M7 | Threads: clone, cancellation, futex paths | libc-test pthread tests match the reference |
| M8 | Finish: full comparison, artifacts, docs | finish line met |

## Compiler defects found (2026-12-23)

Measured against gcc 13 on linux/arm64. "Merged" means fixed on `master`.

| Defect | Owner branch | State |
|--------|--------------|-------|
| `&&`/`||` and the bitwise operators had wrong relative precedence | `musl/m2-front-expr` | Merged (#50) |
| Inner-block declarations shared the outer variable's storage | `musl/m2-front-expr` | Merged (#51) |
| Function pointers carried no signature; FP results of calls through them were lost | `musl/m2-int-semantics` | Merged (#52) |
| Initializers of static and automatic locals lost; file-scope initializers holding function or array addresses stored NULL | `musl/m2-front-expr` | Merged (#55) |
| Labels and `case` inside nested statements; struct tags, typedef names and enumerators not block-scoped; `va_arg` type names | `musl/m2-front-expr` | Merged (#56, #59) |
| Arguments past the eighth dropped; no `__builtin_va_*`; struct pass/return and HFA rules; `float` arguments | `musl/m2-abi` | Merged (#57) |
| Constant expressions evaluated ad hoc; no VLAs; nested designators | `musl/m2-front-expr` | Merged (#58) |
| Array element stride 8 for every non-char type; `sizeof` of arrays; pointer difference not scaled; loads and stores wider than the object; `float` stored as double; bit-field layout | `musl/m2-lp64-layout` | Merged (#62) |
| 32-bit arithmetic does not wrap; no truncation or extension on conversion; int/FP conversions store raw bits; plain `char` signed | `musl/m2-int-semantics` | Merged (#64) |
| Attribute spellings such as `__weak__` ignored; adjacent string literals decoded in three places | `musl/m3-arch-2` | Merged (#63) |
| Declarator gaps: flexible array members of struct type, multi-declarator members, abstract and array parameter declarators, `(*const x)(void)` lists, specifier multisets, negative array size accepted; pointer to a VLA; `aligned` on a typedef; `typeof` in `sizeof` | `musl/m2-decl` | Merged (#66, #69, #75) |
| Macro expansion worked on text: parameters substituted inside string literals, false include cycle, `##` expanding its operands first, `#define` with a continued empty first line, `#` over string literals | `musl/m2-preproc` | Merged (#70): expansion works on tokens and is compared with `gcc -E` |
| `INFINITY`/`NAN` computed by a run-time division; ordered comparisons used `fcmp`; constant folding of FP expressions under a rounding mode | `musl/m2-decl` | Merged (#72) |
| `__thread` storage class dropped silently; no `PT_TLS`; `constructor`/`destructor` ignored; overlay `bits/signal.h` missing (cancellation read the wrong `ucontext`) | `musl/m6-tls` | Merged (#71, #73) |
| No `_exit` in the picolibc archive (`exit`/`abort` crash); `__builtin_abort` and other library builtins emitted as undefined calls; `sscanf` length modifiers; bit-fields of 33 to 63 bits | `musl/m2-conformance-runtime`, `musl/m2-preproc` | Merged (#74) |
| The 30 `src/math/aarch64` functions were compiled from the generic C files (`fma` family inexact); `max_align_t` 8-aligned | `musl/m3-math-arch` | Merged (#75) |
| Packed structs and struct-level `aligned` ignored; `__func__` empty | several | Merged (#63, #73) |
| Undefined symbols only warned in default mode; `fclose(stdout)` crashed; `fopen` files not flushed at exit; `stderr` was `stdout`; stores into `const` objects accepted; inline asm discarded silently; wrong argument counts accepted; two objects for one declared twice; `static` then plain declaration exported the function | several | Merged (#76 to #81) |

The differential corpus (`third-party/conformance/`, E13) is the wider measure:
619 of 2064 passed on master after #59 and 1492 pass after #81; `TRIAGE.md` ranks the
remaining causes. Implicit `int`
(310 tests) and K&R parameter lists (37) are not used by musl or libc-test and are
not scheduled.

The tracked `third-party/picolibc/output/lib/libgastonc.a` must be rebuilt
(`third-party/picolibc/build-native.sh --install`) and committed whenever a merge
changes generated code: the layout merge and the value-semantics merge both do.

## Work in flight (for resuming)

State on `master` after PR #81: gaston builds all 1270 in-scope musl files (1240
compiled, 30 math functions emitted by the linker), `cmd/muslbuild` finds no
unexplained symbol difference from the gcc-built reference, and **396 of the 407
target libc-test tests pass in pure mode** (`go run ./cmd/libctest`; baseline and
ranked causes in `third-party/musl/gaston/`). The 11 that do not are the two deferral
proposals above; no other target test fails. The conformance corpus is at 1492 of
2064 with picolibc and 1498 against the gaston-built musl
(`go run ./cmd/conformance -libc musl`).

Every merge is checked by the orchestrator with: `go generate .` leaving the tree
clean; build, vet and the suite against a rebuilt archive; `muslbuild` with its
symbol comparison; `cmd/conformance` in both modes against
`third-party/conformance/results.txt` and `results-musl.txt`; `cmd/libctest`
against `third-party/musl/gaston/`. The archive and the baselines are refreshed at
merge time.

What the passing tests do not yet show, and the work that addresses it:

- libc-test's `api/` tests prove little: of 16,967 variants of them that
  `gcc -pedantic-errors` rejects (types, counts, qualifiers, members, constants
  changed, headers left out), gaston accepted 12,098 (the audit lane's measure,
  not reproduced by the orchestrator). Type compatibility (`compat.go`),
  `-pedantic-errors` and removal of the typedef names the lexer pre-registers
  (`size_t`, `ptrdiff_t`, ...) are in progress.
- Pure mode compares gaston with itself on both sides of the library boundary. Hybrid
  baselines (gcc-compiled tests against the gaston-built library and the reverse)
  are in progress.

Lanes are branches in T3 worktrees on the dev host; unmerged branches exist only
there.

| Branch | Content | State |
|--------|---------|-------|
| `musl/m8-constraints` | `compat.go`, `-pedantic-errors`, pre-registered typedefs, `-U`, scope of declarations in `if`/`for` conditions, the `api/` mutation tool | in progress |
| `musl/m2-call-checks-2` | Wrong argument count an error under `-fpermissive` too; label addresses in static initializers; `aligned(<constant expression>)`; panics that should be errors | in progress |
| `musl/m8-hybrid` | Hybrid baselines in both directions, single-object swap check, private work directories for `cmd/libctest` and `cmd/muslbuild` | in progress |
| `musl/m6-linker-strict` | Linker never continues silently on input it does not support; inventory against gcc's objects; locals aligned above 16 | in progress |
| `musl/m2-runtime-3` | Default runtime: `round` and an edge-value audit of `libc/*.c`; C99 macros missing from the built-in headers; `<fenv.h>` | in progress |

Known gaps not on the path of a failing target test: implicit `int` and K&R
definitions are syntax errors (not used by musl or libc-test); `#pragma pack` is an
error; inline asm with a non-empty template is an error by design (no assembler);
`-asm` output is generated but never assembled; `long double` is a double in 16
bytes unless `-mlong-double-64`; the default runtime lacks the functions listed in
`third-party/picolibc/README.md` (use `-musl`).

## Progress log

| Date | Milestone | State |
|------|-----------|-------|
| 2026-12-23 | M0 | Run tests execute natively: 349 pass, 0 fail (was 31 pass with the rest skipped for lack of Docker). Naive sweep: 1308/1532 musl files compile, a number that includes out-of-scope files and counts discarded inline asm as success |
| 2026-12-23 | M0 | Reference oracle committed (#53): against gcc-built musl, libc-test static gives 407 PASS, 7 FAIL, 2 BUILDFAIL, 3 FLAKY of 419. The 407 are the target set, minus deferred items. Native picolibc rebuild and per-process test temp directories (#47, #50) |
| 2026-12-23 | M1 | Source selection and driver (#48): 1270 files to build, 12 linker-emitted, 70 deferred. `go build -o build/gaston . && go run ./cmd/muslbuild` |
| 2026-12-23 | M3 | Overlay arch headers, linker-emitted syscalls/atomics/thread pointer/`_start`, `-musl`, `-strict-asm` (#49). A `write`-only program ran through real `crt1.c` and TLS setup with hand edits; not yet reproducible from the tree |
| 2026-12-23 | M2 | 1151 of 1270 in-scope files compile (without strict asm). Compiler correctness defects found and partly fixed (#50, #51, #52); see the defect table |
| 2026-12-23 | M2 | Initializers (#55), statements and scoping (#56, #59), AAPCS64 calls and varargs with gcc interop tests (#57), constant expressions and VLAs (#58), conformance harness and baseline (#60). 1187 of 1270 in-scope files compile on master; 1199 on the layout branch |
| 2026-12-23 | M2, M3 | LP64 memory layout (#62), attributes in one place, strict asm for musl, remaining `.s` routines and linker completion (#63), 32-bit value semantics (#64), `-mlong-double-64` in the musl build (#65). 1199 of 1270; conformance 703 |
| 2026-12-23 | M2, M4, M5 | Declarations rewritten around one specifier list and one declarator, grammar without conflicts (#66): 1265 of 1270, and programs link against gaston-built musl from the unedited tree. libc-test harness (#67): pure mode 315 of 407 target tests, hybrid 303 with 65 not counted for `long double`; conformance 748 |
| 2026-12-23 | M2, M5 | Pointer to a VLA (#69): 1266 files, libc-test 316. Token-based preprocessor (#70): 1270 of 1270 files, libc-test 361, conformance 772 |
| 2026-12-23 | M6, M7 | TLS with `PT_TLS` and local-exec code, constructors (#71): libc-test 363. FP constants, folding rule, `fcmpe` (#72): 391. Overlay `bits/signal.h` for cancellation, `__func__`, `-std=` (#73): 393 |
| 2026-12-23 | M2, M3 | Default runtime completed, builtin table, wide bit-fields (#74): conformance 779 to 1477. aarch64 math functions emitted by the linker, `max_align_t`, `aligned` on a typedef, `typeof` in `sizeof` (#75): libc-test 396 of 407, conformance 1479. The remaining 11 are deferral proposals |
| 2026-12-23 | M6, M8 | Undefined symbols are link errors, constant-false branches are not compiled (#76). Symbol comparison with the reference in `muslbuild`, linkage and `inline` rules, stream fixes (#77). `fma` in the default runtime, const-store errors, `-E -dM` (#78). `stderr` on fd 2, classification builtins inline, `cmd/conformance -libc musl` (#79). asm never discarded, `-strict-asm` removed (#80). Argument counts, positions on semantic errors, `_Alignas` operands (#81). libc-test 396 of 407 throughout; conformance 1492 with picolibc, 1498 with musl |

## Mazarin kernel obligations

Unchanged from v2: Linux-style entry stack with auxv (`AT_PHDR`, `AT_PHENT`,
`AT_PHNUM`, `AT_PAGESZ`, `AT_RANDOM`, `AT_ENTRY`), EL0-writable `TPIDR_EL0`, and for
threads `clone` with `CLONE_SETTLS`, `futex`, `mmap`/`munmap`, `set_tid_address`,
`rt_sigprocmask`. Not exercised by this plan, which tests on Linux.
