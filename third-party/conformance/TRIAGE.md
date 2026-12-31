# Triage of the conformance baseline

Reference gcc 13.3, linux/arm64. The counts are those of the tracked results at
master `931c9855` (PR #142), and a run of 2026-12-28 gave them again.

## Counts

`results.txt`, with the default runtime:

| class | c-testsuite | gcc-torture | tinycc | total | master after #73 |
|---|---:|---:|---:|---:|---:|
| PASS | 220 | 1679 | 119 | 2018 | 779 |
| SKIP-REF | 0 | 6 | 22 | 28 | 28 |
| SKIP-FEATURE | 0 | 6 | 0 | 6 | 91 |
| COMPILE-FAIL | 0 | 2 | 7 | 9 | 444 |
| LINK-FAIL | 0 | 0 | 0 | 0 | 381 |
| CRASH | 0 | 1 | 0 | 1 | 331 |
| TIMEOUT | 0 | 0 | 0 | 0 | 0 |
| WRONG-OUTPUT | 0 | 1 | 0 | 1 | 9 |
| WRONG-EXIT | 0 | 0 | 1 | 1 | 1 |

`results-musl.txt`, against the gaston-built musl: 2025 pass. The seven tests
of tinycc that do not compile above pass here, and the rest is the same.

## What does not pass

| test | class | cause |
|---|---|---|
| `gcc-torture/pr47237` | COMPILE-FAIL | `__builtin_apply`, which stays refused |
| `gcc-torture/va-arg-pack-1` | COMPILE-FAIL | `__builtin_va_arg_pack`, which stays refused |
| `gcc-torture/eeprof-1` | CRASH | it needs `-finstrument-functions`, which the harness does not pass; it passes with it |
| `gcc-torture/return-addr` | WRONG-OUTPUT | no defect: see below |
| `tinycc/137_funcall_struct_args` | WRONG-EXIT | no defect: see below |
| `tinycc/106_versym`, `116_bound_setjmp2`, `144_tls` | COMPILE-FAIL, default runtime only | threads: the default runtime has no `pthread_t` |
| `tinycc/114_bound_signal` | COMPILE-FAIL, default runtime only | the default runtime has no `<semaphore.h>` |
| `tinycc/124_atomic_counter`, `136_atomic_gcc_style` | COMPILE-FAIL, default runtime only | `<stdatomic.h>` is a header of the compiler, which the harness's `-nostdinc` takes away; for musl the overlay supplies it |
| `tinycc/119_random_stuff` | COMPILE-FAIL, default runtime only | `MAP_FIXED`: the default runtime has no `mmap` |

SKIP-FEATURE: five tests of `scalar_storage_order` and one of `_Decimal64`
(`skip-feature.txt`). SKIP-REF: 28 that the reference does not build or run.

## On a Mac

`results-macos.txt`: the target for macOS against Apple clang 17 on macOS 15
(`-macos`, #159), the same bytes with gaston's linker and with Apple's on
gaston's object files, in the workflow runs of 2026-12-30.

| class | c-testsuite | gcc-torture | tinycc | total |
|---|---:|---:|---:|---:|
| PASS | 220 | 1608 | 120 | 1948 |
| SKIP-REF | 0 | 81 | 26 | 107 |
| SKIP-FEATURE | 0 | 4 | 2 | 6 |
| CRASH | 0 | 1 | 0 | 1 |
| WRONG-OUTPUT | 0 | 1 | 0 | 1 |
| WRONG-EXIT | 0 | 0 | 1 | 1 |

What does not pass, each with its cause:

| test | class | cause |
|---|---|---|
| `gcc-torture/eeprof-1` | CRASH | as for Linux: it needs `-finstrument-functions`, which the harness passes to the reference only |
| `gcc-torture/return-addr` | WRONG-OUTPUT | as for Linux, no defect: it prints addresses of the stack |
| `tinycc/137_funcall_struct_args` | WRONG-EXIT | as for Linux, no defect: `void main`, and clang's program too leaves the result of `printf` as the exit status |
| `gcc-torture/pr86659-1`, `pr86659-2`, `pr87623` | SKIP-FEATURE | `scalar_storage_order`, refused by decision as for Linux; clang ignores the attribute, and its programs of these three end well all the same |
| `gcc-torture/string-opt-18` | SKIP-FEATURE | not for this target: it calls `mempcpy`, which the C library of macOS does not have. clang compiles the call into the program; gaston leaves it to the linker, which does not find it |
| `tinycc/95_bitfields_ms` | SKIP-FEATURE | the `ms_struct` layout, which clang has for arm64 and gcc and gaston have not: #181 |
| `tinycc/102_alignas` | SKIP-FEATURE | clang's answer, not the target's: an `aligned` attribute in the type name of `_Alignas`, which gcc and gaston apply and clang does not, on Linux either, as the test's own comment says |

SKIP-REF, 107: clang does not build the test or its program stops, so there
is no expectation; 26 of them are SKIP-REF for Linux too. Nested functions
(30); a program that clang's linker does not link, for a
symbol that gcc removes without optimization, a builtin of gcc or the format
of the object file (22); a program of clang that aborts or runs too long,
which says that clang fails the test (13: bit-fields wider than `int`, which
clang promotes otherwise, `scalar_storage_order`, the checks of complex
division, and others); arrays of variable length in structures (8); an option
of gcc that clang does not know (7); an include file of gcc's or of Windows
(4); aliases, which Mach-O does not have (4); `__builtin_longjmp` (4); and 15
single constructs that clang refuses.

The run found three places where gaston laid a structure with bit-fields out
as gcc does and clang does not, all fixed for this target (`layout.go`; tests
`nameless`, `overalign` and `packalign` in `maccall_test.go`): a bit-field
without a name does not align its structure on macOS; a bit-field of a type
that is aligned beyond its size stays where it fits; and `#pragma pack` takes
a bit-field's own alignment beyond its limit away. `tinycc/95_bitfields` has
the first and the third.

The reference needs flags that gcc does not, or 640 more tests would be
SKIP-REF: clang refuses implicit `int` and calls of undeclared functions
unless told (`macRefFlags`).

## History

K&R definitions and implicit `int` compile since PR #100, and a call of an
undeclared function is accepted with a warning under the
`-fpermissive` that the harness passed then (it passes no such option since
these are warnings by default, as with gcc 13): 371 tests went from COMPILE-FAIL to PASS (373 against musl). The
sections below that rank implicit `int` and K&R parameter lists describe the
state before that. `gcc-torture/970217-1` (the bound `i++` of an array parameter was not
evaluated) passes since PR #101. Newly visible: `loop-2f` and `loop-2g` need
`mmap`, which the default runtime lacks (they pass against musl).

`_Complex` is implemented (PR #97) and its 24 tests left the skip list. 23 pass:
the 7 that use `_Complex` integer types, a GNU extension, since PR #102
(`20041124-1`, `20041201-1`, `20050121-1`, `complex-6`, `pr104604`, `pr38151`,
`pr56837`), and the 5 that stopped on implicit `int` since PR #100.
`20020411-1` (`__builtin_conjf`) passes since PR #104: all 24 pass.

PR #104 also made the attributes that change what a declaration means and that
gaston does not implement an error instead of ignoring them (`vector_size`,
`mode`, `scalar_storage_order`, `transparent_union`, `cleanup`).
Ten tests had passed with the attribute ignored and do not now: six use `mode`
(`20020108-1`, `20050107-1`, `20050119-1`, `20050119-2`, `cbrt`, `zerolen-2`;
COMPILE-FAIL until `mode` was implemented in PR #108), four are on the skip list for vectors
or `scalar_storage_order` (`20060420-1`, `pr86659-1`, `pr86659-2`, `pr87623`).
`tinycc/101_cleanup` goes from WRONG-OUTPUT to COMPILE-FAIL. Nine tests pass
that did not: old designators, `return;` forms, the complex builtin.

`#pragma pack` is implemented with gcc's layout (PR #107) and `ms_struct` is
ignored, as gcc ignores it on AArch64: `20131127-1`, `pr58570`, `pr79737-1`,
`pr79737-2`, `95_bitfields` and `95_bitfields_ms` pass (`119_random_stuff` too
against musl).

The `mode` attribute is implemented (PR #108) for the integer and floating
modes; a vector mode stays an error. The six tests that waited for it pass
again, and two more: `960416-1` (a cast to a union type) and `pr70460` (the
distance between two labels is a constant).

PR #110: `20021127-1` (`abs` and the `fabs` functions are operations, as in
gcc), `align-3` (`aligned` on a function), `35_sizeof` (an array with an empty
initializer), `101_cleanup` (the `cleanup` attribute) and `wchar_t-1` pass.
`loop-2f` and `loop-2g` pass with the default runtime too: their `mmap` call
follows an `exit(0)` that is always reached, and what nothing reaches is not
compiled, as with gcc -O0. `eeprof-1` passes with `-finstrument-functions`,
which the harness does not pass.

PR #111 (const objects in `.rodata`, keywords per `-std` mode): no result
changes in either mode (1922 and 1931).

PR #112: `76_dollars_in_identifiers`, `83_utf8_in_identifiers` and
`97_utf8_string_literal` pass (universal character names, UTF-8 and `$` in
identifiers).

PR #113: `built-in-setjmp`, `pr60003`, `pr64242`, `pr84521`
(`__builtin_setjmp` and `__builtin_longjmp`), `930406-1`, `980526-1`, `pr34154`
and `118_switch` (case ranges, `__label__`), `medce-1` (a block that only a
`case` label leads into is compiled from the label on) pass in both modes, and
`108_constructor` with the default runtime, which now runs constructors and
destructors.

PR #114: `pr86714` passes (a string literal too long for its array is cut
with gcc's warning, where it was an error).

PR #115: no change in either mode.

PR #116: `tinycc/13_integer_literals` passes in both modes (binary constants).

PR #117: `c-testsuite/00129` passes in both modes (a label with the name of a
typedef).

PR #118 to #122: no change in either mode.

Two run-time results are explained and are not defects of the compiler, and a third was one of the macros:

- `tinycc/137_funcall_struct_args` (WRONG-EXIT, 0 where gcc's binary exits 26):
  the program is `void main`, whose exit status is unspecified (C11 5.1.2.2.3).
  gcc's 26 is `printf`'s return value left in `w0`; gaston returns 0, and the
  repository's own tests rely on that.
- `gcc-torture/return-addr` (WRONG-OUTPUT): it prints stack addresses with
  `%p`, and two runs of gcc's own binary differ. `__builtin_return_address`
  works.
- `gcc-torture/ieee/pr36332` was a CRASH with the default runtime while
  `__LDBL_MAX__` had binary128's value and `long double` there held a double,
  so that the constant was infinity. The predefined macros of the default
  runtime now say what its `long double` holds (`__LDBL_MANT_DIG__` is 53), and
  the test passes in both modes.

`_start` now passes `main`'s result to `exit`; before, it always exited 0, so
a wrong result from `main` was not visible.

## Gone since the first triage

| group | tests then | now |
|---|---:|---|
| no `_exit` in the archive | 332 | fixed: the runtime supplies it |
| `__builtin_*` emitted as undefined symbols | 319 | fixed: `builtins.go`; an unknown name is a compile error |
| value semantics (stride, `sizeof`, wraparound, conversions) | 101 | fixed on master (PRs #62, #64) |
| declarators and types | ~450 | largely fixed on master (PR #66) |
| unused `extern` object still referenced (`signgam`, `x`) | 5 | fixed: no symbol, as under gcc |
| library lacks `getc`, `remove`, `tmpnam` | 5 | built |
| stdout not flushed at exit; `argc`/`argv`; output order of `putchar`/`puts` | ≤2 | fixed |

## Open groups at the first triage

All are closed: of the tests that link and run, only the three of "What does
not pass" above do not give gcc's result. The 36 tests that linked wrongly or
failed at run time then, by what was checked:

| tests | root cause | area |
|--:|---|---|
| 2 | `link_error`, which needs optimisation gcc does at `-O0` | builtins |
| 2 | `101_cleanup`, `108_constructor`: the attributes are ignored | attributes |
| 2 | `bitfld-3`, `bitfld-5` | bit-fields |
| 3 | `122_vla_reuse`, `79_vla_continue`, `vla-dealloc-1`: VLA storage not released on `goto` or `continue` | statements |
| 1 | `return-addr` prints stack addresses, which differ run to run | harness (nondeterministic test) |
| 24 | not attributed | – |

Compile failures were counted by first error; most were syntax errors.

## Builtins not implemented

Each is a compile error that names the builtin.

| builtin | tests blocked | why not |
|---|--:|---|
| `apply`, `apply_args`, `return` | 2 (`pr47237`, and `930623-1` of the compile-only suite) | needs a call-forwarding ABI |
| `va_arg_pack`, `va_arg_pack_len` | 2 (`va-arg-pack-1`, and `pr37669` of the compile-only suite) | needs inlining |

Those that the first triage listed besides are implemented: `setjmp` and
`longjmp` (PR #113), `types_compatible_p`, `mul_overflow_p`, `complex`,
`conjf`, `shuffle`, `fabsl` and `fmaxl`.

## Ranked compile-time groups from the first triage

Counts are those of master `d9b4332`. Groups that PRs #62 to #64 fixed (4, 16,
17, 20, 21) are left out. **Every group is fixed since**: each reproducer below
compiles and gives gcc's result at master `931c9855`. The table and the
reproducers are kept for the record.

| # | tests then | root cause | area |
|--:|--:|---|---|
| 3 | 310 | implicit `int` (`main() {...}`) | declarators and types |
| 5 | 37 | K&R parameter lists | declarators |
| 6 | 37 | type specifier spellings: `unsigned short` parameter, `long unsigned int` | declarators and types |
| 7 | 26 | `__attribute__` after a declarator, member or typedef | declarators |
| 8 | 25 | comma-separated bit-fields and aggregate members | declarators |
| 9 | 22 | array dimensions: `a[2][3][4]`, `int a[][2]`, `(*p)[3]`, `int y[9]` after a comma | declarators |
| 10 | 20 | `const` after the type or after `static` | declarators |
| 11 | 13 | incompatible pointer arguments rejected (gcc only warns); `__builtin_*_overflow` | semantic check |
| 12 | 12 | declarator after an aggregate body: `typedef struct {..} *P;` | declarators |
| 13 | 12 | VLA: struct member or typedef with a run-time size rejected (9); stack not released on `goto` (3) | types / statements |
| 14 | 11 | empty struct | declarators and types |
| 15 | 10 | global initializer not constant, mostly `&&label` in a static initializer | initializers |
| 18 | 9 | a file may not `#include` itself ("include cycle detected") | preprocessor |
| 19 | 8 | `undefined variable`: GNU `args...` macros (4), `__COUNTER__` (1), others (3) | preprocessor / scoping |
| 22 | 6 | `packed`, `aligned`, `__alignof__`, zero-length arrays | memory layout |
| 23 | 5 | old designators (`a: 1`, `.x = {}`) | initializers |
| 26 | 3 each | `#include <stdatomic.h>` not found under `-nostdinc`; scalar array initializer; hex float `L` / `0b` literals; `asm` as a lone statement after `if`; varargs leftovers; `#pragma push_macro`; inline asm discarded; `setjmp`/`longjmp`; vector/`__int128` leftovers | mixed |

## Reproducers

Each line: what gcc does, then what gaston did then.

**3. implicit int** — `syntax error`.

```c
main(){ return 0; }
```

**5-10, 12, 14. declarators** — each is a `syntax error` in gaston, accepted by gcc:

```c
int f(a) int a; { return a; }
int f(unsigned short a);
extern void *memset(void *, int, long unsigned int);
int a[2][3][4];
int f(int a[][2]);
int x __attribute__((aligned(8)));
struct { short i __attribute__((packed)); } t;
struct s { unsigned a:1, b:2; };
struct u { int a, *b; };
int const c;
typedef struct { int a; } *P;
union v { int a; } w;
struct g {};
```

**11. pointer compatibility** — `'f' arg 1: incompatible pointer types`.

```c
void f(unsigned *p){} int main(){ int e = 0; f(&e); return 0; }
```

**13. VLA** — gcc `5`, gaston "not an integer constant expression". Stack
reuse: gcc `1`, gaston `0`.

```c
int f(int n){ struct s { char b[n]; }; return sizeof(struct s); }      /* f(5) */
int i = 0; void *first = 0; next: ; int a[n];      /* n = 10 */
if (!first) first = a; else printf("%d\n", first == (void*)a);
if (++i < 2) goto next;
```

**15. label addresses** — `global 't': initializer must be a constant`.

```c
int main(){ static void *t[] = { &&a }; goto *t[0]; a: return 0; }
```

**18. self include** — `include cycle detected`.

```c
/* self.c */
#ifndef N
#define N 1
#include "self.c"
#else
int main(){ return 0; }
#endif
```

**19. variadic macro, counter** — `undefined variable 'args'` / `'__COUNTER__'`.

```c
#define P(f, args...) printf(f, args)
int a = __COUNTER__;
```

**22. layout attributes** — gcc `5`, gaston `8`; gcc `256`, gaston `8`.

```c
#pragma pack(1)
struct s { char a; int b; };     /* sizeof */
void f(void) __attribute__((aligned(256)));   /* __alignof__(f) */
```

**23. designators** — `syntax error`.

```c
struct s { int a; } v = { a: 0 };
```

## Other defects seen

Fixed: in a non-`-musl` link of objects that gcc built, an `R_AARCH64_JUMP26`
relocation was left unpatched with no error, so the branch looped on itself.

Open, in the default runtime only: `fclose` of a standard stream flushes it and
leaves its descriptor (0 to 2) open. With `-musl` it is closed.

## The compile-only suite (`results-compile.txt`)

1,927 files of `gcc.c-torture/compile`, at master `931c9855`, reference gcc
13.3:

| PASS | SKIP-REF | SKIP-FEATURE | COMPILE-FAIL |
|---:|---:|---:|---:|
| 1892 | 29 | 2 | 4 |

SKIP-FEATURE: `bitfield-endian-1` and `bitfield-endian-2`, which use
`scalar_storage_order`. The other 102 that were skipped after PR #122 pass:
vector types, nested functions, `asm goto` and asm with outputs of an empty
template, and variable length arrays as members of a structure are implemented.

The failures, by cause:

| files | cause | names |
|--:|---|---|
| 2 | unsupported builtins that stay refused: `__builtin_apply`, `__builtin_va_arg_pack` | `930623-1`, `pr37669` |
| 1 | a `__uint128_t` bit-field of 124 bits (stays refused) | `bitfield-1` |
| 1 | `-fpack-struct`, which the driver refuses: "the ABI cannot be changed" | `pr67106` |

The five files of `transparent_union` that failed after PR #122 pass.
