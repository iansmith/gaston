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

## Progress log

| Date | Milestone | State |
|------|-----------|-------|
| 2026-12-23 | M0 | Run tests execute natively: 349 pass, 0 fail (was 31 pass with the rest skipped for lack of Docker). Naive sweep: 1308/1532 musl files compile, a number that includes out-of-scope files and counts discarded inline asm as success |

## Mazarin kernel obligations

Unchanged from v2: Linux-style entry stack with auxv (`AT_PHDR`, `AT_PHENT`,
`AT_PHNUM`, `AT_PAGESZ`, `AT_RANDOM`, `AT_ENTRY`), EL0-writable `TPIDR_EL0`, and for
threads `clone` with `CLONE_SETTLS`, `futex`, `mmap`/`munmap`, `set_tid_address`,
`rt_sigprocmask`. Not exercised by this plan, which tests on Linux.
