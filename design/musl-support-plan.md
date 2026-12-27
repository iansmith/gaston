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
| E2 | Assembly: keep v2 D4. Overlay headers replace musl's arch headers; arch primitives and the `.s` routines are functions whose bodies gaston's linker emits from Go. `musl/` is never patched. gaston gets no assembler and no general inline-asm engine. **Since 2026-12-26 it has both** ("Design: the assembler"); the routines are still the linker's, but for `memcpy.S` and `memset.S`, which are assembled |
| E3 | In scope: `__thread`/`_Thread_local` TLS codegen, and threads (`pthread_create`, `clone`, futex locks, cancellation) |
| E4 | Deferred: see the deferred list. **Only Ian adds to it.** Anything else that looks infeasible gets a written proposal with evidence under "Deferral proposals"; work continues on the rest |
| E5 | Reference oracle: gcc + make on the dev host build pristine musl and libc-test; used only to decide which tests are expected to pass |
| E6 | Each compiler or linker fix carries an isolated `testdata/` program that fails before the fix and passes after, in the same commit. No tickets. Commit subjects are prefixed with the milestone, e.g. `[musl M3]` |
| E7 | One pull request per unit of verified work, merged to `master` after the full test suite passes |
| E8 | Run tests execute natively on linux/arm64 (Docker only as a fallback on other hosts) |
| E9 | Discarded inline asm is an error in the musl build: any `__asm__` with a body that reaches the compiler fails the file, so nothing compiles to silence |
| E10 | **Compiler correctness is on the critical path.** On 2026-12-23 parallel lanes found that gaston deviated from C and the AArch64 ABI in basic ways (see "Compiler defects found"). None is deferred; each has one owner |
| E11 | `-mlong-double-64` makes `long double` exactly `double` (8 bytes). The musl build and programs linked against gaston-built musl use it, because musl requires `sizeof(long double) <= 8` when `LDBL_MANT_DIG == 53`. The default stays 16 bytes so picolibc is unaffected. **Reversed on 2026-12-24 for `-musl`: see "Design: 128-bit `long double`"** |
| E12 | Strict asm accepts an asm statement with an empty template (it emits nothing; musl uses it as an optimisation barrier) when it has no write-only output; everything else is still an error |
| E13 | A differential conformance corpus (c-testsuite, GCC c-torture execute) runs gaston against gcc; its result file is a regression baseline alongside the run tests |
| E14 | An existing test expectation may change only when gcc's output for the same source on linux/arm64 proves it wrong; each such change is listed in the pull request |

### v2 decisions still in force

- D2: musl owns all TLS init (`__init_tp` for the main thread, `pthread_create` for the rest).
- D3: startup is a linker-emitted `_start` shim (`mov x0, sp; bl _start_c`), then musl C.
- D4: arch primitives are extern functions with linker-emitted bodies (see E2).
- D5: configure output is committed to the tracked overlay; `musl/` is vendored and gitignored.
- D6: `STV_HIDDEN` was deferred with dynamic linking, and came with it.
- picolibc keeps serving mazarin; switching mazarin to musl is a separate effort.

## Deferred list

| Item | Consequence |
|------|-------------|
| Dynamic linking | Lifted on 2026-12-26: see the design of shared libraries below. Without `-musl` there is still none |
| Non-aarch64 files | Only the aarch64 source selection is built |

## Owner's decisions on the deferral proposals (2026-12-23)

| Proposal | Decision |
|----------|----------|
| Exclude `api/complex`, `api/tgmath`, `functional/tgmath` under a `_Complex` deferral | **Declined.** `_Complex` is in scope: complex types, their AAPCS64 passing rules, arithmetic, imaginary constants, `musl/src/complex/` built, and these three tests passing |
| Exclude the seven `l` math tests and `functional/strtod` under the 128-bit `long double` deferral | **Approved**; undone on 2026-12-26, when `long double` became binary128 and the eight passed |

The target was therefore the 399 tests the gcc reference passes less those eight.
**All 399 pass since PR #97 (2026-12-23): the finish line of this plan is met.**
Since `long double` is binary128 (2026-12-26) the target is all 407, and all pass.

## Owner's decisions of 2026-12-24

| Question | Decision |
|----------|----------|
| Speed of the generated code | Deferred. Measured since, roughly, with `openssl speed` against gcc -O0: ciphers and hashes 4 to 8 times slower, public key 1.5 to 1.6; `sha256_block_data_order` has 11,321 instructions against 3,472, most of the difference stores and loads of temporaries, and no `ror` |
| A fixed table of single inline-asm instructions | **Approved.** No assembler; a template may hold several instructions if all are in the table, and anything else stays an error. The fixed set is for now, not a limit to preserve: it is built to grow into an assembler. Done: 2026-12-26 |
| `<regex.h>`, `<search.h>`, `<getopt.h>`, `<strings.h>` as default headers | **Approved** |
| What `gaston -c foo.S` does | An assembler of gaston's own, grown from the table of inline-asm instructions: **approved** later the same day. Done: 2026-12-26 |
| A workaround for Cortex-A53 erratum 843419 in the linker | **Approved.** Done: `erratum.go` |
| stb as test input, with its `.NO_AI` note | **Kept.** The note is read as about contributions to stb: nothing from this work goes to that project |
| 128-bit `long double` | **Approved** for `-musl` later the same day, reversing the deferral above and E11: gcc's binary128. The default runtime stays at double precision for now; the predefined macros and headers are to say so consistently |
| How the test programs are built (2026-12-26) | As gcc builds them, with no option that is there for gaston's sake. In the way still, after `long double`, the assembler and SIMD: shared libraries |
| Which gcc gaston says it is (2026-12-26) | 13.3.0, the reference's version; it was 4.2.1. With `__ARM_NEON` defined, libpng (4.6) and Mbed TLS (6.0) refuse an older one |
| musl's `memcpy.S` and `memset.S` (2026-12-26) | **Done**: assembled in place of the generic C files, 6 to 11 times as fast; the other `.s` files gain nothing |
| Shared libraries (2026-12-26) | **Done**: position-independent code, `-shared`, dynamic executables, musl's `libc.so` and loader. The linker of github.com/iansmith/mazarin (`mazlink-patches`) is there to learn from |
| A variable length array as a member of a structure | **Done** (`musl/m2-vla-member`); the few forms that are not supported are refused by name |
| `_Decimal64` and decimal floating point; `<threads.h>` and `<uchar.h>` in the default runtime; enumeration constants wider than 64 bits; the exact width that gcc's `auto` takes from a bit-field | **Left out** |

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

- `memcpy.S` and `memset.S` are assembled. Every other `.s` file is replaced by a linker-emitted
  body (setjmp, longjmp, sigsetjmp, clone, vfork, syscall_cp, `__unmapself`,
  `__set_thread_area`, signal restorers, fenv, crti/crtn).
- `src/math/aarch64/*.c` (30 files) are one inline asm each; the linker emits these
  functions too, and the generic C files they replace are not built.
- `src/ldso/` dynamic pieces follow the deferred list. `src/complex/` (68 files) is built
  since PR #97, by the owner's decision of 2026-12-23.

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
619 of 2064 passed on master after #59 and 1503 pass after #87; `TRIAGE.md` ranks the
remaining causes. Implicit `int`
(310 tests) and K&R parameter lists (37) are not used by musl or libc-test; they
compile since PR #100, and the corpus stands at 1901 after #102.

The tracked `third-party/picolibc/output/lib/libgastonc.a` must be rebuilt
(`third-party/picolibc/build-native.sh --install`) and committed whenever a merge
changes generated code: the layout merge and the value-semantics merge both do.

## Work in flight (for resuming)

State on `master` after PR #122 (2026-12-24), with binary128 `long double` since: gaston builds all 1338 in-scope musl files
(1308 compiled, 30 math functions emitted by the linker), `cmd/muslbuild` finds no
unexplained symbol difference from the gcc-built reference (1882 symbols the same,
55 different as intended), and **all 407 target libc-test tests pass in pure
mode** (`go run ./cmd/libctest`; baseline in `third-party/musl/gaston/`). Other
measures on the same commit:

| Measure | Command | Result |
|---------|---------|--------|
| Conformance corpus, default runtime | `go run ./cmd/conformance` | 1979 of 2064 |
| Conformance corpus, gaston-built musl | `go run ./cmd/conformance -libc musl` | 1995 of 2064 |
| gcc 13's compile-only torture tests | `go run ./cmd/conformance -compile` | 1,846 of 1,927 compile; 4 do not, 48 are skipped for a feature decided against (nested functions, some forms of inline asm), 29 because the reference fails |
| gcc-compiled tests, gaston-built musl | `go run ./cmd/libctest -mode hybrid` | 407 of 407 pass |
| gaston-compiled tests, gcc-built musl | same run | 407 of 407 pass |
| Real programs | `go run ./cmd/progtest` | all 47 entries pass (SQLite, Lua, zstd, libpng, PCRE2, BearSSL, GNU bc, TinyCC compiling itself and 82 of its test programs, QuickJS, lz4, miniz, IJG JPEG, sbase's 96 utilities, LibTomMath, oksh, pdpmake, byacc, Oniguruma, dash, bmake with its 384 unit tests, jq on its own test files, LibTomCrypt's tests, Mbed TLS's self-tests and TLS connections among them) |
| Packages with their own build systems | `go run ./cmd/buildsys` | zlib, zstd, libpng, PCRE2, bc, GNU sed, grep, make, diffutils, gzip, tar, xz, ncurses, expat and SQLite configure, build and pass their tests with `CC="gaston -musl"` exactly as with musl-gcc (7,236 passing steps and tests in all, with CPython 3.12.7 and the whole suite of Perl 5.38.4; PCRE2's `RunGrepTest` 150 fails with both). BusyBox 1.36.1 builds with its Kbuild by gaston alone, its relocatable link included, and its testsuite gives the musl-gcc build's results line for line (13 tests fail with both). git 2.45.2 builds with its Makefile, and a slice of 298 of its 1,007 test scripts, chosen by number, gives the reference's results script for script (286 pass, 2 fail with both, the rest are skipped by both). OpenSSL 3.0.15 builds with its Configure and its assembly, and a slice of 107 of its 256 test recipes gives the reference's results. coreutils 9.5 runs its whole `make check` as with musl-gcc. Seven packages are built a second time with shared libraries, as `zlib-shared` and so on. Each package's configure answers are compared with the reference's against a second baseline (21 differences, each with its cause). curl 8.24.0 passes its 79 unit tests. Their `config.h` differ from musl-gcc's in three explained ways |
| What musl and libc-test use beyond plain C | `go run ./cmd/constructs` | 174 constructs, 42 in use: 71 implemented, 89 ignored with the reason it is harmless, 14 rejected (none in use), 0 wrong |
| Random programs (csmith 2.3.0) | `go run ./cmd/randprog -seeds A-B` | 5,814 programs give gcc's output, none differs (programs whose gcc build runs over 10 seconds are not counted); packed structs and floating point are generated since `#pragma pack` exists |

The hybrid results are those of pure mode, test for test. gaston's linker links gcc's objects and gives the same
hybrid results as GNU ld (`-ld gaston`).

Every merge is checked by the orchestrator with the stages of
`go run ./cmd/checkall -install -buildsys` (through PR #115 by a script of the same stages),
which anybody can run (the README says how; `-refresh` then takes the results as
the baselines). Its stages: `go generate .` leaving the tree
clean; build, vet and the suite against a rebuilt archive; `muslbuild` with its
symbol comparison; `cmd/conformance` in both modes against
`third-party/conformance/results.txt` and `results-musl.txt`, and its
compile-only suite against `results-compile.txt`; `cmd/libctest` pure
and hybrid against `third-party/musl/gaston/`; `cmd/progtest` against
`third-party/programs/results.txt`; `cmd/constructs`. `cmd/buildsys` and
`cmd/randprog` run when asked for (`-buildsys`, `-randprog A-B`). The archive and
the baselines are refreshed at merge time.

Open defects with an owner:

- **Stack frames**: temporaries that are not needed at the same time share
  storage since PR #107 (`JS_CallInternal` 43,552 bytes to 3,344, gcc -O0 1,696;
  PCRE2's `compile_branch` 16,016 to 1,328, gcc 864). Variables of 32 bytes or
  more in disjoint inner blocks share by gcc -O0's rule; a function that calls
  `setjmp` or `vfork` shares nothing.
  `GASTON_FRAMECHECK=1` compiles in a run-time check of the sharing.
- Library builtins are one table of gcc 13's 450 with their standards since
  PR #112: a plain name is a builtin only where the `-std` has it and builtins
  are on, a `__builtin_` name has the library's prototype and its address is the
  library function's.
- Attributes (attrs.go): 12 names are implemented, 11 are errors because the
  program means something else without them (`vector_size`, a vector `mode`,
  `scalar_storage_order`, `transparent_union`, `weakref`, `ifunc`, `symver`
  and others), 80 are accepted and dropped, each with the reason in
  `cmd/constructs/constructs.md`; any other name gets gcc's warning.
- Keywords follow gcc 13 per `-std` mode since PR #111 (`static_assert`,
  `alignas`, `typeof`, `asm`, `inline`, `restrict` are names where gcc has them
  so; a test holds gcc's verdict for 67 words in ten modes). Under `-std=c2x`
  and `gnu2x` the C23 words `bool`, `true`, `false`, `nullptr`, `constexpr` and
  `typeof_unqual` are an error that says gaston does not support them (gcc 13
  accepts them); on the old-C lane's list. gcc's default is `gnu17`, where the
  two agree.
- Objects defined `const` are in `.rodata`, in a read-only segment, since
  PR #111: a write through a cast faults as it does with gcc (nine kinds of
  object probed against gcc on both runtimes). A named section is read-only when
  none of its inputs is writable; mixing the two in one section is gcc's
  "section type conflict" error.
- Universal character names are implemented since PR #112 (literals of every
  element type, identifiers in both spellings with the UTF-8 symbol name, `#if`);
  `L`, `u` and `U` character constants have their prefix's type. Left for the
  old-C lane: gcc's C90 pedwarn for them, the codespace pedwarn in system
  headers, `$` in identifiers as a pedantic diagnostic and option, escapes out
  of range, `u8'a'` before C2x. `-E` prints the UTF-8 where gcc prints `\U...`.
- A `static inline` function is compiled only when something refers to it, as
  gcc -O0 does, since PR #112: gaston-built `libmusl.a` has 1.11 MB of code where
  it had 2.83 MB (the gcc-built reference, optimized, has 0.33 MB), the default
  archive 1.41 MB where it had 1.63 MB.
- Code that nothing reaches is not compiled since PR #115, as with gcc -O0: what
  follows a call of a `noreturn` function, the step of a loop whose body never
  ends, the jump past an `else` arm that returns, the return at the end of a
  function that cannot get there. The default archive has 1.38 MB of code and
  read-only data where it had 1.46 MB.
- `__has_builtin`, `__has_attribute`, `__has_c_attribute` and
  `__has_cpp_attribute` answer what gaston has since PR #116 (1,173 of gcc 13's
  2,298 builtins; they answered 0 for everything). picolibc's `sys/cdefs.h`
  then takes its real paths: the default archive has 1.05 MB of code and
  read-only data where it had 1.38 MB, its math helpers being inline. `[[...]]`
  attributes mean what they mean in `__attribute__` since PR #120.
- A weak function is called through its symbol in the file that defines it
  since PR #116; before, a strong definition in another file was ignored by
  such a call (found by the programs lane while testing `-r` against GNU ld).
- The linker has the relocatable link (`-r`) since PR #116, compared with
  `ld -r` in both directions; section groups, compressed sections and
  `--whole-archive` with `-r` are refused by name.
- Options: the `-f` names of gcc 13's own optimizer and dump lists are taken
  silently and any other unknown name is refused; the math options change the
  predefined macros as in gcc. Refused because gaston would mean something
  else: `+nofp`, `-mgeneral-regs-only`, `-fpack-struct`, `-fshort-enums`,
  `-fsigned-char`, `-ftrapv`, `-shared`, `-static-pie`. Differences that stay,
  listed in `third-party/programs/README.md`: no `__OPTIMIZE__` at any `-O`
  level, `-Werror=name` cannot fire for a warning gaston does not give.
- The linker works around erratum 843419 of the Cortex-A53 (`erratum.go`), on
  by default as in the host's gcc: every sequence that GNU ld or lld repairs, by
  GNU ld's repairs, in the final layout. `-r` leaves the code alone.
- Refused by decision of this run, each with an error that says what it is: a
  bit-field of a 128-bit type.
- Speed of the code: libpng's own tests take about 3 times as long as built by
  gcc -O0 (driver lane's measurement, approximate). Every temporary is stored
  to the frame even when its one use is the next instruction, constants go
  through a register, and a comparison is made a value before it is branched
  on. Measured by the residue lane on zlib 1.3.1 against gcc -O0: 1.75 to 2.98
  times the instructions in five hot functions (`inflate_fast` 1,261 against
  719, `longest_match` 619 against 208), and 1.9 times the run time
  compressing, 1.8 inflating. Three changes in the ELF back end would bring the
  five to about 1.3 times (2.1 for `longest_match`, where gcc honours
  `register`): (A) no store for a temporary whose one use is the next quad,
  about 200 lines, 25 to 52 % of the gap, touches the operand loading of every
  quad kind; (B) immediate forms of add, subtract, shift and compare, about 100
  lines, 6 to 14 %; (C) compare and branch without making the value, about 70
  lines, 8 to 10 %. Frames: what is left against gcc is that every scalar gets
  8 bytes. Nothing of this is written: speed is not part of the goal of this
  run and is the owner's decision.
- The default runtime's headers are two sets that must agree with the archive:
  `libc/` and the compiler's built-in ones. Since PR #109 tests compare both
  with what the archive defines (names, and layouts and constants against the
  headers the archive was compiled with). The driver lane recommends installing
  picolibc's own headers as the default set instead; that changes what the
  Docker/mazarin flow ships, so it is the owner's decision. The headers gaston
  has declare what musl's same headers do, `<regex.h>`, `<search.h>`,
  `<getopt.h>` and `<strings.h>` included since PR #121; the archive functions
  that no default header declares are listed in
  `third-party/picolibc/undeclared.txt`.
- gaston predefines 364 macros against gcc 13's 410: a test lists the 166 it
  does not define (`_FloatN`, decimal, PIC) and the values that differ, each with its reason.
- Accepted where gcc rejects: a call of something that is not a function (`g()(2)`); `_Bool b = 2i;`
  at file scope.
- `-Wno-pointer-sign -pedantic-errors` still reports the signedness complaint;
  `-w` does not silence the errors that gcc 14 made errors.

Known differences from gcc with no owner yet:

- `long double` in the default runtime has double's precision in 16 bytes
  (owner's decision, 2026-12-24): `<float.h>`, the `__LDBL_*__` macros,
  `printf`, `scanf`, `strtold` and the `l` functions all say so, where gcc has
  binary128. An object that gcc built with binary128 disagrees wherever a
  `long double` passes between them.
- `-mlong-double-64` fits neither library, both of which have a `long double` of
  16 bytes: one passed on the stack to `printf` is read at the wrong place, and
  one stored through a pointer by a library function (`modfl`) overruns the
  object. It is for code that is linked without them, or passes none.
- A call, in the same file, of a function that has only an inline definition
  there (C99 plain `inline`, GNU C90 `extern inline`) runs a local copy, as gcc
  does with optimization; gcc -O0 leaves the reference to the external
  definition. A program without that definition links with gaston and not with
  gcc -O0. C11 6.7.4p7 leaves the choice open; kept by decision of this run.
  The symbols each compiler emits are otherwise the same (25 forms in four
  modes compared by the old-C lane).

- A `_Complex` integer operation with a bit-field operand of 33 to 63 bits is
  rejected (gcc accepts it).
- An access to an atomic object of a size other than 1, 2, 4 or 8 bytes is an error that says so (gcc
  calls libatomic).
- The default runtime has no `mmap`.

Lanes are branches in T3 worktrees on the dev host; unmerged branches exist only
there. Implementors run Fable 5.2 at high effort for compiler work and Sonnet 5.6
for small tasks; lanes do not run the corpus, libc-test or the archive rebuild
themselves (the host is shared), the orchestrator does at merge.

| Branch | Content | State |
|--------|---------|-------|
| `musl/m8-driver-7` | The macros and headers of `long double` are merged. Left: `nftw` with the right `struct stat`; then `fork`, `exec`, `wait` and the rest of `<unistd.h>` | stopped |
| `musl/m8-programs-4` | CPython is merged. Left: Perl 5.38 | stopped |
| `musl/m2-vla-struct` | Variable length arrays as members of structures: study of gcc, design, code, three reviews | replaced by `musl/m2-vla-member`, finished |

Not started: TLS descriptor relocations in the linker.

Default-runtime gaps that need new archive sources, each held by a test in
`headers_gaps_test.go`: no threads (so no `<threads.h>`, and
`__STDC_NO_THREADS__` is defined); no `mbrtoc16`, `c16rtomb`, `mbrtoc32` or
`c32rtomb` (so no `<uchar.h>`; `u""` and `U""` literals do compile); `printf` has
no wide characters (`%ls` prints the first character, `%S` and `%C` are not
known); `setlocale` has no `C.UTF-8`. `<tgmath.h>`, `<wchar.h>` and `<wctype.h>`
are there. musl has all of these: use `-musl`.

Known gaps not on the path of a failing target test: global register variables are errors;
`-asm` output is generated but never assembled; `long double` is a double in 16
bytes without `-musl`; the default runtime lacks the functions listed in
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
| 2026-12-23 | M8 | Hybrid libc-test modes and baselines, linker strictness, over-aligned locals (#83). The linker links gcc's objects (#84). `cmd/progtest` with Lua and SQLite, default-runtime audit, label tables (#85). Owner's decisions: eight `long double` tests deferred, `_Complex` in scope; target 399 (#86). Type compatibility, `-pedantic-errors`, nothing known without a declaration, `cmd/apimutate`: gaston accepted 12,098 of 16,967 mutated `api/` files that gcc rejects before and 0 of 18,508 after, by the lane's measure (#87). libc-test 396 of 399; conformance 1503 and 1509 |
| 2026-12-23 | M1, M6 | `libgastonc.a` defines each name once, duplicate definitions across archive members fail the link (#89). No literal pool: code of any size, far branches, encoders that refuse (#90). Full archive member names (#91). `__sync_*`/`__atomic_*` inline, SQLite passes (#92). Compiler-owned headers reach musl programs (#93). libc-test 396 of 399; conformance 1503 and 1511; progtest 10 of 10 |
| 2026-12-23 | M8, M9 | Ten more real programs with reductions (#94). Incompatible pointer types are errors, statement and prototype scopes, `-U`, `_Generic` by compatible type, `long long` (#95, #96). `_Complex`: types, AAPCS64 passing checked against gcc both ways, arithmetic with Annex G multiply and divide, `src/complex/` built, `<tgmath.h>` (#97). **libc-test 399 of 399: finish line met.** Conformance 1516 and 1524; progtest 19 of 23 |
| 2026-12-24 | M6, M8, M9 | Atomic operations call the `__aarch64_*` helpers, which the linker emits (#98). GNU extensions and the gcc-style driver: option parser, `-ffreestanding`, `-isystem`, `-M*`, `-Werror*`, `-E` markers, `-nostdlib`, `-print-*`, `-include`, link map (#99, #100). K&R definitions and implicit `int` (#100): conformance 1521 to 1892, GNU bc passes. Constraint checks on unevaluated operands, parameter bounds, redeclarations (#101). `_Atomic` as qualifier and specifier, `_Complex` integer types, `__clear_cache`, gcc 13's warning defaults, function symbol sizes (#102): TinyCC passes. libc-test 399 of 399 throughout; conformance 1901 and 1911; progtest 21 of 23 |
| 2026-12-24 | M8 | GNU range designators; comparing distinct pointer types is gcc's warning; what is called must be a function; flexible array members initialized in static objects only; no jump into a variably modified typedef's scope or a statement expression; `-pedantic-errors` obeys `-w` and `-Wno-name` (#103). csmith (random programs) added as a check by the orchestrator: 171 programs equal to gcc, none wrong. QuickJS compiles and fails on stack use. Conformance 1902 and 1912 |
| 2026-12-24 | M2, M8, M9 | Implicit function declarations by gcc 13's rule with its options, `return` forms, pre-C99 designators, `#endif` labels; complex builtins, `<complex.h>` functions and `<tgmath.h>` in the default runtime; `PT_GNU_STACK` and `.note.GNU-stack`, standard input as a source, dependency rules for `.S`; unimplemented attributes that change meaning are errors (#104). Conformance 1901 and 1911: nine new passes, ten that had passed with an attribute ignored do not |
| 2026-12-24 | M8 | Second round of real programs: lz4, brotli, miniz, IJG JPEG (#105); `typeof` in a compound literal's type name, found by it; `_Noreturn` and `__extension__` are parsed and `noreturn` is an ordinary name (the default runtime's `sys/cdefs.h` now defines `__BEGIN_DECLS`); a volatile variable is read where it is named. progtest 25 of 28 |
| 2026-12-24 | M8 | `gaston -musl hello.c` works from any directory: `cmd/muslbuild -install` writes a sysroot (headers, `crt1.o`, `libc.a`) that the driver finds from `--sysroot`, `$GASTON_SYSROOT` or its own location; the default runtime is found the same way (#106). zlib and GNU bc build with their own `configure` and `make` and `CC="gaston -musl"`. csmith: 263 more programs equal to gcc |
| 2026-12-24 | M8 | Temporaries share stack storage by liveness, with a run-time self-check (`GASTON_FRAMECHECK=1`); `#pragma pack` with gcc's layout; `ms_struct` ignored as gcc ignores it (#107). QuickJS passes: progtest 26 of 28. Conformance 1907 and 1918. csmith: 358 more programs equal to gcc, 179 of them compiled with the self-check, which never fired |
| 2026-12-24 | M2, M8 | The `mode` attribute; library builtins with the library's prototypes; `__int128` in constant expressions and `switch`; `typeof` in member, parameter and return types; a cast to a union; the distance between two labels as a constant; static bit-field initializers (`_Bool`, addresses); default headers on disk and built in agree; `cmd/buildsys` builds zlib, zstd, libpng, PCRE2 and bc with their own build systems (#108). Conformance 1915 and 1926. `cmd/buildsys`: every step and test passes except PCRE2's `RunGrepTest` (musl's `setlocale` accepts any locale name); PCRE2's `RunTest` passes since the frame change. libpng's own tests run about 3 times slower than built by gcc -O0 (the driver lane's measurement) |
| 2026-12-24 | M8 | Seven more real programs in progtest (Oniguruma, sbase, LibTomMath, oksh, pdpmake, byacc, TinyCC compiling its own tests): 36 of 40 entries. Code behind a condition of known value (`x && 0`) is not compiled, as with gcc -O0; the linker applies `R_AARCH64_MOVW_UABS_*`; `__builtin_object_size` answers what gcc -O0 answers; `&*p` and `typeof(*p)` on incomplete types; attributes in a `for` declaration; the default headers are tested against the archive, `<wchar.h>` and `<wctype.h>` added; gcc 13's predefined macros with a test (#109). Conformance 1915 and 1926; csmith: 529 more programs equal to gcc, 349 of them generated with packed structs and floats |
| 2026-12-24 | M2, M8 | Old-C unit 5: preprocessor diagnostics (tokens after directives, macro redefinition, `#ident`, `#assert`, trigraphs), multi-character constants, one table of pedantic diagnostics for GNU syntax. Attribute names: unknown ones warn as gcc, 81 are dropped with a reason, 12 are errors; `#pragma GCC visibility`; `register` arrays, `[static]`, `[*]`, excess scalar initializers; `cmd/constructs`. `cleanup`, `aligned` on a function, `-finstrument-functions`, `abs`/`fabs` inline, empty-initializer arrays, `extern` with an initializer. Statements that nothing reaches are not compiled. GNU sed, grep, make, diffutils in `cmd/buildsys` (#110). Conformance 1922 and 1931; progtest 34 of 38; csmith: 268 more programs equal to gcc |
| 2026-12-24 | M8 | Objects defined `const` go to `.rodata` in a read-only segment (the default archive's `.rodata` grows from 7,540 to 51,369 bytes). The keywords of each `-std` mode are gcc 13's. `__ARM_FEATURE_UNALIGNED` predefined. `-ffreestanding` is silent again (since #110 it printed two warnings, which `-Werror` made errors). GNU gzip 1.13, tar 1.35 and xz 5.4.7 in `cmd/buildsys` (#111). The generated code measured against gcc -O0 on zlib: 1.75 to 2.98 times the instructions, 1.9 times the run time. Conformance 1922 and 1931, libc-test 399, progtest 34 of 38 unchanged; csmith: 171 more programs equal to gcc |
| 2026-12-24 | M2, M8 | Universal character names in literals, identifiers and `#if`, with typed `L`/`u`/`U` character constants; a `static inline` function is compiled only when referred to (gaston-built musl's code goes from 2.83 MB to 1.11 MB); gcc 13's 450 library builtins in one table with the standard each belongs to; dash and bmake in progtest; ncurses, expat, SQLite and curl in `cmd/buildsys`; `gaston --help` (#112). Conformance 1925 and 1934 (three TinyCC tests), libc-test 399, progtest 38 of 41; csmith: 165 more programs equal to gcc |
| 2026-12-24 | M2, M8 | GNU case ranges (a `switch` on a known value chose the wrong label with them) and `__label__`; function attributes and asm labels that gcc ignores with a warning; a block that only a label leads into is compiled from the label on; the default runtime runs constructors and destructors; `__builtin_setjmp`/`__builtin_longjmp` with gcc's buffer layout; C99's rules for inline functions and five more pedantic diagnostics; tags printed as written; coreutils 9.5, configure answers as a baseline, a test that holds each reduction to its first line, `--param` (#113). Conformance 1935 and 1943, libc-test 399, progtest 38 of 41; csmith: 175 more programs equal to gcc |
| 2026-12-24 | M2, M8 | Initializers as gcc 13 has them: excess elements and too-long strings are warnings, strings of another character type and void values errors; forward and incomplete enums (`sizeof` of an object of a forward enum was 1); objects of incomplete type; weak addresses and address identities in constant expressions; misplaced attributes. gcc's three warnings for a library builtin the program declares, with three wrong results fixed (a `static abs` declared before its definition was replaced by the builtin). `cmd/randprog`; runners' children do not dump core (crashes waited for the host's crash reporter); the default runtime's lacks against musl as a generated list (860 of 1,499 functions), a warning for `%ls` there, `__STDC_NO_THREADS__` (#114). The mutation tool: gaston accepts 0 of the 18,918 changes to `api/` files that gcc rejects (the lane's full run). Conformance 1936 and 1944, libc-test 399, progtest 38 of 41; csmith: 174 more programs equal to gcc |
| 2026-12-24 | M8 | Code that nothing reaches is not compiled: after a call of a `noreturn` function, in loops, and the jumps and returns that only such code needed (the default archive shrinks by 5 %). The linker tells an archive by how it begins, writes section headers into executables (so `strip` takes them) and has `-Wl,--verbose`; `-S -o /dev/null` compiles and writes nothing, which is what Kbuild's option probes need. jq, LibTomCrypt and Mbed TLS in progtest; BusyBox 1.36.1 in `cmd/buildsys`, its testsuite equal to the reference's; `cmd/checkall`; a user's page in the README that a test runs (#115). Conformance 1936 and 1944, libc-test 399, progtest 41 of 45; csmith: 182 more programs equal to gcc |
| 2026-12-24 | M2, M8 | The largest batch of the run, 47 lane commits. A weak function is called through its symbol (a strong definition elsewhere was ignored); the relocatable link, so that BusyBox is built by gaston alone; git 2.45.2 in `cmd/buildsys`. `__has_builtin` and the attribute operators answer what gaston has, and the default archive shrinks by a quarter; packed enums; `__builtin_stack_save`, `__builtin_clear_padding` and three more. Block-scope `extern` visible only in its block; enums incomplete in front of their definition; typedef names against objects and other types. Binary constants, `#pragma weak`/`redefine_extname`/`message`/`GCC poison`/`system_header`, constants as whole preprocessing numbers, `-Wmain`, no `-pedantic-errors` error in a system header. gcc's compile-only torture tests as a third corpus (1,779 of 1,927); csmith option profiles; gcc's `-f`, `-m` and `-W` options audited. Found at the merge: two lanes' changes that together refused every packed enum, a default-runtime function that no longer linked, and a race in the program harness (#116). Conformance 1937 and 1945, libc-test 399, progtest 41 of 45; csmith: 176 more programs equal to gcc |
| 2026-12-24 | M2, M8 | 25 lane commits. `sizeof` evaluates an operand of variable length array type (it did not: wrong code). Integer constants beyond 64 bits; labels and enumerators named like a typedef; compound literals refused where gcc refuses them; the value of a `const` object and identical string literals in static initializers; attribute argument counts checked; the XSI, BSD and GNU functions of `<math.h>` declared by default. OpenSSL 3.0.15 in `cmd/buildsys` (#117). Conformance 1938 and 1946, compile-only 1,783, libc-test 399; csmith: 180 more programs equal to gcc |
| 2026-12-24 | M2, M8 | 31 lane commits. A function in a section whose name does not begin with `.text` was left out of the object without a word. `__VA_OPT__`, `__FILE_NAME__`, `__TIMESTAMP__`, `-A`, gcc's C90 and variadic-macro messages; `mode` on an enum, `copy`; the default headers declare the archive's functions that musl's same headers declare; one start for the programs of every harness; no `__noinline` predefine (#118). Conformance unchanged, compile-only 1,785, libc-test 399; csmith: 183 more programs equal to gcc |
| 2026-12-24 | M8 | The default runtime against musl's behaviour: `fgets` and `gets` lost a last line without a newline; `getopt` and `getopt_long` (ten faults), `fmemopen`, `uselocale`, `ftell` and `fseek` after `ungetc`, all in picolibc's own source; `fgetpos`, `fsetpos`, `getline`, `getdelim` and `fgetws` are new. `testdata/runtime` holds programs whose output is musl-gcc's (#119). The merge's checks run in parallel over copies of the tree (`cmd/buildsys` by package). No measure changes; csmith: 166 more programs equal to gcc |
| 2026-12-24 | M8 | The default runtime: failed system calls return -1 and set `errno` (they returned `-errno`), a failed read or write marks the stream, the program has its environment (`getenv` found nothing), `printf` and `scanf` read a `long double` as one, `struct stat` has the kernel's layout; `<fcntl.h>`, `<unistd.h>` and `<sys/stat.h>` as musl's with the plain calls. `[[...]]` attributes, compared with gcc 13 over 3,500 places and attributes. stb as test input. The owner's seven decisions (#120). No measure changes but the two stb entries; csmith: 180 more programs equal to gcc |
| 2026-12-24 | M2, M8 | The linker repairs the sequences of Cortex-A53 erratum 843419, as the host's gcc does by default (`erratum.go`). `<regex.h>`, `<search.h>`, `<getopt.h>` and `<strings.h>` in the default headers; `regexec` was missing from the archive. C23: `bool`, `nullptr`, digit separators, `typeof_unqual`, `f(...)`, `{}` for a variable length array. `typeof("abc")` is an array; a pointer is no integer constant expression; the characters of identifiers by `-std`; `-Wunused-result`; a symbol has one section. `cmd/checkall` runs its stages side by side and `cmd/buildsys -shards` its packages: 19 minutes with the package builds (#121). No measure changes; csmith: 178 more programs equal to gcc |
| 2026-12-24 | M2 | `_Pragma` under `-std=c89` or `gnu89` made the compiler panic; it does not now. C23: enums with a fixed underlying type, `auto`, `constexpr`, storage classes in compound literals, what the standard headers define. `__builtin_offsetof` is a builtin, `typeof(int[n])`, string builtins of constants are constant expressions, builtins refuse a `nullptr_t`, `-Wstrict-prototypes`, null characters in literals (#122). No measure changes; csmith: 179 more programs equal to gcc |
| 2026-12-24 | M8 | CPython 3.12.7 in `cmd/buildsys`: 270 of 275 test modules pass, the other five as with musl-gcc. An alias is one symbol; composite types and qualifiers of pointers to arrays; the noreturn warnings. Default warnings for constants, as gcc 13's: division by zero, shift counts, overflow, narrow bit-fields of enums, returned addresses of locals. Enumeration constants keep their type, above LONG_MAX and with `__int128`. Conformance 1942 and 1950; csmith: 172 more programs equal to gcc |
| 2026-12-26 | M2, M8 | Inline asm of the instructions in a table: brotli, xxHash, Mbed TLS, curl and coreutils build as shipped. `transparent_union`, attribute conflicts, `section` on a block's static object. Old C: C90's pedantic diagnostics, bounds of array parameters, a test that no source makes the compiler panic. The default runtime's `long double` is a double in the headers, the macros and the library, with `frexpl` and `nexttoward`. Mirrors for the GNU downloads, whose site had stopped the AMD64 workflow |
| 2026-12-26 | M2 | `long double` under `-musl` is gcc's IEEE binary128 (design below): constants, code, calls, the 34 functions of libgcc behind it, which the linker supplies, and the library, now with `LDBL_MANT_DIG` 113. libc-test: 407 of 407, pure and in both hybrid directions, none left out. TinyCC compiles itself to gcc's bytes. No measure of the default runtime changes |
| 2026-12-26 | M8 | Perl 5.38.4 with its whole test suite, gawk, findutils and patch in `cmd/buildsys`, all as with musl-gcc. `gaston -v` lists the directories of the headers |
| 2026-12-26 | M2 | gaston's own assembler (design below): `.s` and `.S` files, file-scope asm, asm statements with labels, directives, macros and operands in SIMD&FP registers, one table of instructions checked against GNU as. OpenSSL builds with its assembly. The host's gcc is not run any more |
| 2026-12-26 | M2, M8 | Vectors (design below): `vector_size`, `<arm_neon.h>` with its 3,942 intrinsics compared with gcc's, `<arm_acle.h>`, `__fp16`, `_Float16`, `__bf16`, `-march` and target attributes, vectors as operands of asm. gaston says that it is gcc 13.3.0, so libpng, stb and Mbed TLS build with the code that gcc takes |
| 2026-12-27 | M2, M8 | Shared libraries (design below): position-independent code, `-shared`, `-pie`, `-static-pie`, dynamic executables, musl's `libc.so` with its loader. libc-test's dynamic tests: 333 of 333, also across with gcc and GNU ld. Seven packages with shared libraries, as with musl-gcc; coreutils has its `stdbuf`. musl's `memcpy.S` and `memset.S` are assembled |
| 2026-12-27 | M8 | Perl and gawk with extensions that they load, CPython with its C modules as libraries, OpenSSL with shared libraries: as with musl-gcc, test for test. `-Wl,-Bdynamic` in front of an input makes the program dynamic |
| 2026-12-27 | M2 | `__builtin_has_attribute`, with gcc 13's answer for 2,550 pairs of an attribute and a place; statement expressions in `typeof` where the parser needs the type (members, parameters, function types, constant expressions) |
| 2026-12-27 | M2 | The attributes that gcc gives the library functions and its own built-in functions, for `__builtin_has_attribute` (`libattrs.go`) |
| 2026-12-27 | M2 | Nested functions, with trampolines and nonlocal `goto`; `asm goto`, outputs of an empty asm template, small structures in registers of an asm |
| 2026-12-27 | M2 | Forward declarations of parameters, `(int n; int a[n], int n)`; a parameter with the name of a typedef hides it in the rest of its list; the list in an attribute is checked everywhere |

## Design: 128-bit `long double` under `-musl` (2026-12-26)

Reverses E11. `long double` has three representations, chosen by the mode, in
`longDoubleCType` (layout.go) and nowhere else:

| Mode | Kind | Size | Value |
|------|------|------|-------|
| `-musl` | `TypeQuad` | 16 | IEEE binary128, as gcc |
| default runtime | `TypeLongDouble` | 16 | a double in the low half, zero above |
| `-mlong-double-64`, with either | `TypeDouble` with `Alt` | 8 | a double |

The default runtime's kind keeps its name and its code paths, so its objects do
not change by a byte; everything new asks for `TypeQuad`.

**IR.** A quad lives in memory: a slot of 16 bytes, aligned to 16, exactly as a
`__int128` does (`Inline` locals, `alloc128Slot`, `IR128Copy`; `isWide` says it of both).
No value of it is in a register between two quads of the IR. There is no new
arithmetic opcode: an operation is an `IRCall` of libgcc's function with
`IRFParam`s, so the calling convention is that of any call. Sign operations and the
classification builtins are `IR128And`, `IR128Or`, `IR128Xor` and 128-bit comparisons of the bits.
A constant operand is an `AddrFConst`; `load128` and the load of a Q register
build its two words with `MOVZ`/`MOVK`. The Plan 9 back end refuses the type.

**Constants.** The value of every floating constant (`Node.FVal`, `constVal`,
`IRAddr.FVal`) becomes a `quad` (quad.go): the bits of a binary128. Each double and
float is one exactly, NaN payloads included, so there is one representation and not
two in step. Arithmetic in float and double stays Go's own on
`float64`; in binary128 it is `math/big` with 113 bits and one rounding,
subnormals included. The folding rule stays that of fpconst.go: what raises
a flag runs.

**Run time.** The helpers have libgcc's names and are emitted by the linker
where an object needs one and no input defines it, like `__aarch64_cas4_acq_rel`
(lseatomics.go) and the primitives of musl: a program of gcc's objects links too,
and an object of gaston's linked by gcc gets libgcc's. They are written by us,
in assembler text (quadrt.go) that a small assembler in Go turns into words
(quadasm.go); a test compares its words with GNU as's. They read the rounding
mode from FPCR and raise the flags in FPSR.

| File | Holds |
|------|-------|
| layout.go, sysroot.go | the mode |
| quad.go | binary128 at translation time |
| quadgen.go | conversions, arithmetic, comparisons, classification in IR |
| quadrt.go, quadasm.go | the helpers of the linker |
| abi.go, callconv.go, varargs.go | nothing new but Q registers loaded and stored whole |

**Library.** The overlay loses its `bits/float.h`; musl's own applies, and with
`LDBL_MANT_DIG` 113 musl's C code for the `l` functions. The harnesses compile with
`-musl` in place of `-mlong-double-64` (`muslsrc.TargetFlags`).

## Design: the assembler (2026-12-26)

`gaston -c foo.s` and `foo.S`, file-scope asm and inline asm go through one
assembler of gaston's own, in process. The host's gcc and as are not run.

**One text, one table.** `asmparse.go` reads statements, expressions and operands;
`asmtable*.go` holds the instructions. Inline asm, the linker's routines
(`quadrt.go`) and files share both; what was `quadasm.go`'s own parser goes away. A
row of the table is a mnemonic, the form of its operands and an encoder. SIMD
rows are expanded for each arrangement (`4s`, `16b`), so matching stays a comparison.
A row says nothing about the architecture version: gaston takes any instruction it
knows whatever `.arch` says, where as refuses those that were not enabled.

**Statements.** Comments out (`//`, `/* */`, `#` at the start of a line), then
separation at newline and `;`. A statement is any number of labels, then a
directive, a macro call, an assignment or an instruction. `.macro`, `.rept`, `.irp`
and `.irpc` collect the text up to their end and read its expansion as input;
errors name the file and line of the call.

**Expressions** are trees; their value is `symbol - symbol + number`, any part of
which may be missing. A relocation operator (`:lo12:`) belongs to the operand.

**Symbols** are undefined, a place in a section, an expression (`.set`) or common.
Binding, type, visibility and size are attributes that directives set in any
order. `.L` names stay out of the symbol table. `1:` makes a new symbol each time;
`1b` is the last one and `1f` the next.

**Sections and the two passes.** An instruction has 4 bytes, always: there is no
relaxation, a branch out of range is an error as with as. So the first pass places
everything: a section is a list of fragments, and a new one begins only after what
has an unknown size (`.uleb128`, `.org`, `.skip` and `.align` that depend on a later
symbol). The second pass, at the end of the input, settles those sizes, dumps the
literal pools and encodes the instructions whose operands had a symbol.

**Fixups and relocations.** The encoder of an instruction with a symbol gets the
operand's value and either fills the field, when the target is a local symbol of
the same section and the field is relative to the place, or returns a relocation
type, taken from the operator and the instruction. Data directives do the same with
`ABS` and `PREL` types. A relocation against a local symbol becomes one against its
section, as in as, except into a mergeable section with an addend.

**The object** is written by the writer of the relocatable link (`relink.go`), whose
sections, symbols and relocations the assembler fills in.

**C files.** The object of a C file is made as before. An asm statement that is
instructions and nothing else becomes their words. If the file has asm at file
scope, or a statement with a label, a relocation, a directive or a macro, one
assembler has all of that text. The text at file scope comes first, as with gcc
-O2; a statement is assembled when the code of its function reaches it, and the
code gets as many words as it has bytes. At the end the object of the C code is
taken apart into the assembler's sections, with the statements in their places, and
its symbols and relocations go with it, so that each side sees the local names of
the other. A file without such text never gets there: its object is what it was.
What is wrong with a template or with the place of an operand is an error only if
something reaches the statement. A statement must end in the section it begins in,
and its size must be known where it stands; as finds neither. `.cfi_*` in a
statement is ignored, since gaston writes no unwind tables for C.

**Operands** of a statement are in general registers, in SIMD&FP registers (`w`,
`x`, `y`: numbers of any type), in memory, or in the text (`i`, `S` and the like);
`X` takes any. A value for a SIMD&FP register goes through a slot in memory in its
own type. A local variable bound to a register is a variable in memory that has
that register as an operand of an asm statement, all that gcc promises. Refused:
global register variables, structures of 16 bytes in general registers, a variable bound to
x9 to x11, x16 or x17, which the code that loads the operands uses, or to sp.

**`.S`** is preprocessed in assembler mode: `__ASSEMBLER__`, unknown `#` lines and
lone quotes left alone, `#` in a macro body no operator before other names. The
line markers give errors their lines.

**Emitted and not.** Mapping symbols `$x` and `$d` in sections with code; `.eh_frame`
from `.cfi_*`, `.debug_frame` where `.cfi_sections` asks for it; the `.file` name as
a symbol of type FILE. `.loc` and numbered `.file` are checked and make no line table:
gaston writes no debug information. `.arch`, `.cpu` and `.arch_extension` are
checked against the known names and change nothing.

**Verified** against GNU as: every row over generated operands; random words that
objdump prints, assembled again; directives by small files; and whole files (musl,
OpenSSL, `gcc -S` of large programs) by sections, relocations and symbols.

**Results (2026-12-26).** OpenSSL 3.0.15 builds with its assembly (13 of its .S files
in the build) and its test slice gives what the reference build with musl-gcc gives:
104 recipes pass, 5 are skipped and one fails with both. All 16 of musl's aarch64
`.s` and `.S` files give the objects of as. With the ten static `.s` files, `memcpy.S`
and `memset.S` in libc.a in place of the linker's routines and the generic C,
libc-test's results stay the same; `memcpy` of 64 bytes takes 6 ns where the C file
takes 39, of 64 KB 2.9 us where it takes 31, `memset` 6 and 59 ns, 0.8 and 8.3 us.
Whether the musl build takes them (E2) is open; nothing was switched.

| File | Holds |
|------|-------|
| asmparse.go, asmexpr.go | text to statements, operands and expressions |
| asmtable.go, asmtablefp.go, asmtablesimd.go, asmsysregs.go | the instructions |
| asmfile.go, asmdirective.go, asmmacro.go, asmcfi.go | sections, symbols, directives, passes |
| asmunit.go | C files: file-scope and inline asm |

## Mazarin kernel obligations

Unchanged from v2: Linux-style entry stack with auxv (`AT_PHDR`, `AT_PHENT`,
`AT_PHNUM`, `AT_PAGESZ`, `AT_RANDOM`, `AT_ENTRY`), EL0-writable `TPIDR_EL0`, and for
threads `clone` with `CLONE_SETTLS`, `futex`, `mmap`/`munmap`, `set_tid_address`,
`rt_sigprocmask`. Not exercised by this plan, which tests on Linux.

## M8: Perl, gawk, findutils and patch with their own build systems

`cmd/buildsys` builds them as musl-gcc does and runs all of their tests. Each has a
file of its own (`perl.go`, `gawk.go`, `findutils.go`, `patch.go`) and, where its
makefile does not say what became of each test, a script in `workloads/` that does.

**The normal way (2026-12-27).** Perl and gawk load their extensions, CPython its C
modules, and OpenSSL's libraries are shared. Only `CC` says that the programs are
dynamic (`-fPIE -pie`; `-Wl,-Bdynamic` for gawk, which adds `-no-pie`). Every step
and test has the result of musl-gcc.

**What they found.** `gaston -v` did not list the directories of the headers, so
Perl's Configure read the host's instead of musl's
(`reductions/include-directories.sh`, fixed). Nothing else differs from the reference in
kind; gaston's code is slower.

## Design: vector types and `<arm_neon.h>` (2026-12-26)

**A vector type is a predeclared structure**, as a complex type is: tag
`__vector(4) int` (gcc's spelling; no program can write it), one member, the array of
the elements. Layout, copies, members, arrays, initializer lists, parameters and
results then need nothing new; a vector value in the IR is the address of its storage.
The size is the attribute's, any power of two; the alignment is the size, at most 16. An
Advanced SIMD type (`int32x4_t`) is the same with a tag of its own, hence another type:
`_Generic` tells it from the GNU type with the same elements, and the two convert into
each other. `int32x4x2_t` is an ordinary structure of the header. What a tag means is
computed from the tag (`vectorOf`), so there is no table of the types in use.

**ABI** (`abi.go`). A vector of 8 or 16 bytes travels in a SIMD register, one to four of
the same size in a structure in as many; whatever the elements are. Smaller ones
travel as integers, larger ones as other large structures.

**Expressions** (`vector.go`, `vectorgen.go`). semcheck types operators, subscripts,
casts and conversions; a scalar operand becomes a vector of copies by an explicit node.
`v[i]` is a subscript of the member, so it is an lvalue as any other.

**Instructions.** One new IR operation, `IRSimd`, holds a piece of assembler text and its
operands. The back end loads the operands in order, vectors into v0, v1, ... and
integers and addresses into x0, x1, ..., encodes the text and stores v0 (or x0, or v0
to v3) to the result. The text goes through one function, `simdWord`, which is the
assembler's table. Operators use it for each 16 bytes of a vector; what has no
instruction (integer division, products of 64 bits, `__int128`) is done element by element
with the scalar IR.

**Half precision** (`half.go`, `excess.go`). `__fp16`, `_Float16` and `__bf16` are scalar
types of 2 bytes, held as a double in the frame as `float` is. `_Float16` is a predeclared
type name. `__fp16` promotes to `float`. Arithmetic of `__bf16`, and of `_Float16` in a
function whose target lacks `+fp16`, is done in `float` and rounded only by a cast, an
assignment or a conversion, as gcc's excess precision does.

**Intrinsics** (`neon.go`, `neontable.go`). `<arm_neon.h>` is a short header of our own:
the typedefs, the structures and a marker, the typedef `__gaston_arm_neon`, which survives
`-E`. Where the marker is declared, the name of an intrinsic that the program does not
declare itself is a function known to the compiler. The table has a row for a
family: the names, the element types, a prototype in terms of the element type, the
assembler text, and the architecture feature it needs. It expands to one entry for each
intrinsic when the first one is used. Immediate and lane arguments are integer
constant expressions, checked against the range that the row gives. `<arm_acle.h>`
is a header over the same table.

**Features** (`armfeature.go`). `-march`, `-mcpu`, `__attribute__((target))` and
`#pragma GCC target` give a set of features to a file, a function or a part of the file;
the predefined macros follow from the set, and a call of an intrinsic whose feature the
function has not is an error where code is generated for it, as with gcc. The operators
and gaston's own code use the base architecture only.

**Verified against gcc**: the names and prototypes of all intrinsics (listed once with
`gcc -aux-info`); each intrinsic over edge and random values, bit for bit; operators for
all element types and sizes; calls in both directions; layout, `_Generic` and the
diagnostics; the predefined macros per `-march`; the programs of `cmd/progtest`.

## Design: position-independent code and shared libraries under `-musl` (2026-12-26)

Lifts the deferral of dynamic linking. `gaston -musl` alone still makes a static
executable at a fixed address.

**What a link makes.**

| Command | Output | Start-up file | Library |
|---------|--------|---------------|---------|
| nothing of the below, or `-static` | static, fixed address (the code path of before, byte for byte) | `crt1.o` | `libc.a` |
| an input is a shared library, or `-Wl,-dynamic-linker` or `-Wl,-Bdynamic` in front of an input | dynamic, fixed address | `crt1.o` | `libc.so` |
| `-pie` | dynamic, position independent | `Scrt1.o` | `libc.so` |
| `-static-pie` | position independent, no loader | `rcrt1.o` | `libc.a` |
| `-shared` | shared library | none | `libc.so` |

`-lfoo` takes `libfoo.so` before `libfoo.a` in each directory, unless `-static` or
`-Bstatic` is in force. The library's own `libc.so` is never what makes a link dynamic.
The loader is `/lib/ld-musl-aarch64.so.1`, as musl-gcc's. Without `-musl` there is no
loader and `-shared` stays an error.

**Addresses in code** (`pic.go`). What gcc -O0 does, for a symbol as the file sees it:

| Symbol | no option | `-fPIE` | `-fPIC` |
|--------|-----------|---------|---------|
| static, hidden, internal | direct | direct | direct |
| weak and not defined here | GOT | GOT | GOT |
| defined here, default or weak | direct | direct | GOT |
| protected function | direct | direct | direct |
| protected object | direct | direct if defined here | GOT |
| not defined here | direct | GOT | GOT |
| thread-local, defined here or hidden | local-exec | local-exec | TLSDESC |
| thread-local, elsewhere | initial-exec | initial-exec | TLSDESC |

Direct is `ADRP`, `ADD`; GOT is `ADRP`, `LDR` with the same registers. A call is `BL` of the symbol unless the
function cannot be replaced, and the linker makes the PLT; `-fno-plt` loads the GOT.
`-ftls-model` and the attribute move a thread-local object to a cheaper model.
A `const` object that holds addresses goes to `.data.rel.ro` in both modes.
`-fpic` is `-fPIC`; `-fsemantic-interposition` changes nothing, as with gcc -O0.
Without an option two things change: an `extern` thread-local object is initial-exec, and
an undefined weak symbol goes through the GOT. In a static program the linker undoes both,
so that its bytes are those of before.

**Linker** (`dynlink.go` and `dyn*.go`). One link, with the static path as the case
that has no dynamic part. After the archives are searched every name is resolved, the
relocations are scanned for what they need (GOT slot, PLT entry, copy, dynamic
relocation), and the results are pieces of a synthetic input object that the ordinary
layout places. Dynamic tables lie in the read-only segment, the PLT in front of the code of the
objects, `.dynamic`, `.got`, `.data.rel.ro`, pointer arrays and constants with
addresses in the RELRO part that begins the data segment. So no text relocations are made;
what would need one is GNU ld's error "recompile with -fPIC". A symbol that is not
preemptible is relaxed: GOT to `ADD`, TLSDESC and initial-exec to local-exec in an
executable, TLSDESC to initial-exec for a symbol of a library.

Symbols: visibility is the strictest of all inputs; `-Bsymbolic`, `--dynamic-list`,
version scripts and `--exclude-libs` bind names locally. An executable exports what
a library refers to or defines, everything with `-rdynamic`. Versions: `.gnu.version`,
`_d` from the script and `name@VER` symbols, `_r` from the libraries' own.
Both hash tables are written unless `--hash-style` says one.
Options taken otherwise: `-soname`, `-rpath`, `--as-needed`, `--whole-archive`,
`--push-state`, `-z now|lazy|relro|defs|nodelete|...`, `--no-undefined`,
`-E`; all that depend on their place hold for the inputs behind them. `-init` and `-fini` are errors: musl does
not run `DT_INIT` on AArch64.

**Routines of the linker.** Atomics and binary128 are local to each output, as libgcc's
hidden ones are. musl's own routines come from `libc.so` in a dynamic link; when `libc.so` itself
is linked the linker supplies all of them, exported as musl exports them.
The flag of the atomics is set by an executable's entry point, and in a library by a
constructor that asks `getauxval`; in one without a C library it stays 0, which selects the
exclusive sequences.

**musl.** `cmd/muslbuild` compiles `src/` a second time with `-fPIC`, and `ldso/`, and links
`libc.so` with `_dlstart` as its entry, as musl's Makefile does. `_dlstart`, `dlsym`, the
two TLSDESC resolvers and the jump into the program (`CRTJMP`) are linker-emitted.
`libc.a` keeps its position-dependent objects; `-static-pie` works with them since nothing
in them is an absolute address outside of data.

## Design: `asm goto` and outputs of an empty template (2026-12-27)

**Empty template.** Where every output has a value (read-write, in memory, or tied to an input) nothing
is emitted but the assignments, as before (`emptyAsmNode`). An output in a register that nothing is tied
to makes it a statement like those with a template: the output gets what its register holds. An output
that is tied to an input of an unrelated type gets its bits, with zeros above them (`genBitsTie`).

**Aggregates.** A structure, union or array is in a register under gcc's rule for the machine mode of
the type: 1, 2, 4, 8 or 16 bytes, with no member that is not (`registerSize`). 16 bytes go in a SIMD&FP
register only; pairs of general registers are an error.

**asm goto** (`asmgoto.go`). The labels are `KindGoto` children behind the operands, so the checks of
jumps and `__label__` apply. The `IRAsm` names stubs behind the statement (`Quad.asmStubs`). Each stub
stores the outputs, restores the preserved registers, releases variable length arrays and jumps to the
label. The quad ends a block, and `frameshare.go` and `noreturnwarn.go` follow its edges. In the text a
stub is a local symbol that `asmUnit.merge` defines when the C code is complete. As with gcc, such a
jump calls no cleanup. Unlike gcc at `-O0` it releases arrays, so that a loop of such jumps does not
use up the stack.

## Nested functions

What gcc's manual calls nested functions: definitions in a block, `auto`
declarations of them, their addresses, and `goto` to a `__label__` of an enclosing
function (`nested.go`, `nestedgen.go`, `nestedlink.go`, `vmreturn.go`).

**Lifting.** The parser leaves a nested definition in its block. The pass that gives the
variables of blocks unique names (`blockscope.go`) gives one series of numbers to a function
with all that it contains, leaves a prototype in the block and puts the definition behind
the enclosing function. All later passes see functions of the file, called `g.N` as gcc's
are. A name that is not in a function's own tables is one of a function around it. A
function that nothing refers to is not generated.

**Static chain.** Each variable has its place in the frame of its function at all times,
so nothing is copied. X18, gcc's register for it, has the frame base of the directly
enclosing function at a call; the prologue saves it, and frames further out are reached
from one saved chain to the next. Which functions need a chain is computed when the
code of all is there: those that touch an outer frame, and those that call or take the
address of one that does. The others are ordinary local functions.

**Trampolines.** The address of a function with a chain is that of 32 bytes in the frame of
the enclosing one, written at its entry and followed by `__clear_cache`: they load X17
and X18 and jump. Each activation has its own. The object then marks
`.note.GNU-stack` executable, and the linker makes `PT_GNU_STACK` RWE if one of its inputs
is so marked, with GNU ld's warning; `-z execstack`, `-z noexecstack` and
`--no-warn-execstack` are taken. gcc -O0 has a trampoline for functions without a chain too,
gcc -O1 and gaston do not.

**Nonlocal goto.** The function with the label keeps the callee-saved registers of its
entry, the address of a landing pad for each such label and the stack pointer for each
number of live arrays. The jump loads FP and goes to the pad, which restores the rest.
So it passes frames of gcc's code as well. The function shares no frame slots, as one that
calls `setjmp`. As with gcc, no cleanup is run on the way.

**Structures of run-time size.** A nested function can return one. The result is always in
memory, at X8; the caller allocates it before the arguments and releases it after the use.

**musl.** The kernel gives the main thread the stack that `PT_GNU_STACK` asks for. musl
maps the stacks of other threads without execution, whatever the program says, so a
trampoline that is called on one ends the program with SIGSEGV, in code of gcc and of
gaston alike; glibc makes them executable. Direct calls, nonlocal gotos and functions
without a chain work there, and so do trampolines on a stack that the program maps
itself, with `pthread_attr_setstack`. Nor does musl look at the `PT_GNU_STACK` of a shared
library: a program that uses one with trampolines has to be linked with `-z execstack`.

**Not supported**, with an error that says so: nested functions under `-asm`, and a call that
returns a structure of run-time size as an operand of `?:`.
