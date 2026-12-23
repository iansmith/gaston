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

None.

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
- `src/math/aarch64/*.c` use inline asm; the generic C math files are built instead.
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
| Array element stride 8 for every non-char type; `sizeof` of arrays; pointer difference not scaled; loads and stores wider than the object; `float` stored as double; bit-field layout | `musl/m2-lp64-layout` | Branch complete in substance, squashed onto master; merges next |
| 32-bit arithmetic does not wrap; no truncation or extension on conversion; int/FP conversions store raw bits; plain `char` signed | `musl/m2-int-semantics` | Complete on its branch (`009db30`); rebases after layout |
| Attribute spellings such as `__weak__` ignored; adjacent string literals decoded in three places | `musl/m3-arch-2` | Verified as `pr/m3-arch-2`; merges after layout |
| Declarator gaps: flexible array members of struct type, multi-declarator members, abstract and array parameter declarators, `(*const x)(void)` lists, specifier multisets, negative array size accepted | `musl/m2-decl` | In progress |
| Macro parameters substituted inside string literals; false include cycle; `##` expands its operands first | `musl/m2-preproc` | In progress |
| `__thread` storage class (suspected dropped silently) | `musl/m6-tls` | In progress |
| No `_exit` in the picolibc archive (`exit`/`abort` crash); `__builtin_abort` and other library builtins emitted as undefined calls | `musl/m2-conformance-runtime` | In progress |
| Packed structs and struct-level `aligned` ignored; wide string literals stored as bytes; `__func__` empty; string literals with embedded NUL or `\x` escapes wrong; `argc`/`argv` garbage in default mode; 10 struct-by-value cases after #57 | unassigned | Not started; see `third-party/conformance/TRIAGE.md` |

The differential corpus (`third-party/conformance/`, E13) is the wider measure:
619 of 2064 pass on master after #59; `TRIAGE.md` ranks the causes. Implicit `int`
(310 tests) and K&R parameter lists (37) are not used by musl or libc-test and are
not scheduled.

The tracked `third-party/picolibc/output/lib/libgastonc.a` must be rebuilt
(`third-party/picolibc/build-native.sh --install`) and committed whenever a merge
changes generated code: the layout merge and the value-semantics merge both do.

## Work in flight (for resuming)

Each lane is a branch in a T3 worktree on the dev host; unmerged branches exist only
there. Merge order: layout, then `pr/m3-arch-2` (conflicts with layout only in
`arm64enc.go`, `lexer.go`, `objgen.go` and the generated parser), then value
semantics (about 45 conflict hunks expected against layout; it changes 8 existing
test expectations, each to be re-checked against gcc), then declarators,
preprocessor and the rest in the order they finish. Nothing else merges into
`irgen.go`, `semcheck.go` or `grammar.y` before layout.

| Branch | Content | State and next |
|--------|---------|----------------|
| `musl/m2-lp64-layout` | LP64 memory layout in `layout.go`, exact-width loads and stores, `-mlong-double-64`, 1-byte `_Bool`, `signed char` | 1199 of 1270 musl files on its branch; changes 16 old expectations that gcc disproves, evidence for each required before merge |
| `pr/m3-arch-2` (from `musl/m3-arch-2`) | E12, attributes in one place, musl built with `-strict-asm`, the remaining `.s` routines checked word for word against GNU as, linker completion for musl | verified, waiting for layout |
| `musl/m2-int-semantics` | central conversion, 32-bit wraparound, promotions, literal suffixes, unsigned plain `char` | complete, waits to rebase; then `musl/m2-front-sem` (semcheck rejections, audit of silently dropped keywords and attributes) |
| `musl/m2-decl` | the declarators list | in progress |
| `musl/m2-preproc` | preprocessor defects; token-level comparison of `gaston -E` with `gcc -E` over musl and libc-test | in progress |
| `musl/m5-libctest` | `cmd/libctest`: pure mode, hybrid mode (GNU ld, reference objects for what gaston cannot compile), bisect to the miscompiled musl file | in progress |
| `musl/m6-tls` | `__thread`, `.tdata`/`.tbss`, `PT_TLS`, local-exec code | in progress |
| `musl/m2-conformance-runtime` | `_exit`, library builtins, `cmd/conformance -diff` | in progress |

Hello through real musl (M4): both a `write` hello and a `printf` hello ran with
three musl files edited in scratch copies. From the unedited tree the blockers are
declarator forms in `__libc_start_main.c` and `exit.c`, pointer difference typing in
`vfprintf.c`, and `struct T x[];` as a last member (malloc, calloc, atexit); all are
owned by the declarators and layout lanes.

Not started: threads (M7); the unassigned row of the defect table.

## Progress log

| Date | Milestone | State |
|------|-----------|-------|
| 2026-12-23 | M0 | Run tests execute natively: 349 pass, 0 fail (was 31 pass with the rest skipped for lack of Docker). Naive sweep: 1308/1532 musl files compile, a number that includes out-of-scope files and counts discarded inline asm as success |
| 2026-12-23 | M0 | Reference oracle committed (#53): against gcc-built musl, libc-test static gives 407 PASS, 7 FAIL, 2 BUILDFAIL, 3 FLAKY of 419. The 407 are the target set, minus deferred items. Native picolibc rebuild and per-process test temp directories (#47, #50) |
| 2026-12-23 | M1 | Source selection and driver (#48): 1270 files to build, 12 linker-emitted, 70 deferred. `go build -o build/gaston . && go run ./cmd/muslbuild` |
| 2026-12-23 | M3 | Overlay arch headers, linker-emitted syscalls/atomics/thread pointer/`_start`, `-musl`, `-strict-asm` (#49). A `write`-only program ran through real `crt1.c` and TLS setup with hand edits; not yet reproducible from the tree |
| 2026-12-23 | M2 | 1151 of 1270 in-scope files compile (without strict asm). Compiler correctness defects found and partly fixed (#50, #51, #52); see the defect table |
| 2026-12-23 | M2 | Initializers (#55), statements and scoping (#56, #59), AAPCS64 calls and varargs with gcc interop tests (#57), constant expressions and VLAs (#58), conformance harness and baseline (#60). 1187 of 1270 in-scope files compile on master; 1199 on the layout branch |

## Mazarin kernel obligations

Unchanged from v2: Linux-style entry stack with auxv (`AT_PHDR`, `AT_PHENT`,
`AT_PHNUM`, `AT_PAGESZ`, `AT_RANDOM`, `AT_ENTRY`), EL0-writable `TPIDR_EL0`, and for
threads `clone` with `CLONE_SETTLS`, `futex`, `mmap`/`munmap`, `set_tid_address`,
`rt_sigprocmask`. Not exercised by this plan, which tests on Linux.
