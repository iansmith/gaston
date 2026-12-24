# Triage of the conformance baseline

`results.txt` was measured on the merge of `musl/m2-conformance-runtime` and the
wide bit-field fix onto master after PR #73, and last refreshed after the type-compatibility checks (1503 pass). Reference gcc 13, linux/arm64. No
shim: it is gone. The sections below the counts were written when the total was
1471; the six later passes come from the fixes merged in PRs #71 to #73.

## Counts (`results.txt`)

| class | c-testsuite | gcc-torture | tinycc | total | master after #73 |
|---|---:|---:|---:|---:|---:|
| PASS | 218 | 1606 | 112 | 1936 | 779 |
| SKIP-REF | 0 | 6 | 22 | 28 | 28 |
| SKIP-FEATURE | 0 | 69 | 0 | 69 | 91 |
| COMPILE-FAIL | 2 | 11 | 14 | 27 | 444 |
| LINK-FAIL | 0 | 0 | 0 | 0 | 381 |
| CRASH | 0 | 2 | 0 | 2 | 331 |
| TIMEOUT | 0 | 0 | 0 | 0 | 0 |
| WRONG-OUTPUT | 0 | 1 | 0 | 1 | 9 |
| WRONG-EXIT | 0 | 0 | 1 | 1 | 1 |

K&R definitions and implicit `int` compile since PR #100, and a call of an
undeclared function is accepted with a warning under the harness's
`-fpermissive`: 371 tests went from COMPILE-FAIL to PASS (373 against musl). The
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

Three run-time results are explained and are not defects of the compiler:

- `tinycc/137_funcall_struct_args` (WRONG-EXIT, 0 where gcc's binary exits 26):
  the program is `void main`, whose exit status is unspecified (C11 5.1.2.2.3).
  gcc's 26 is `printf`'s return value left in `w0`; gaston returns 0, and the
  repository's own tests rely on that.
- `gcc-torture/return-addr` (WRONG-OUTPUT): it prints stack addresses with
  `%p`, and two runs of gcc's own binary differ. `__builtin_return_address`
  works.
- `gcc-torture/ieee/pr36332` (CRASH with the default runtime, PASS with musl):
  `__LDBL_MAX__` has binary128's value while `long double` in the default
  runtime holds a double, so the constant is infinity. It waits for the
  owner's decision on `long double`; making the macros say "double" needs the
  picolibc port reconfigured as long-double-equals-double (tried: `acosl` is
  then defined twice and `isnanl_inline` is missing).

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

## Open groups now that tests reach them

The 36 tests that link wrongly or fail at run time, by what was checked:

| tests | root cause | area |
|--:|---|---|
| 2 | `link_error`, which needs optimisation gcc does at `-O0` | builtins |
| 2 | `101_cleanup`, `108_constructor`: the attributes are ignored | attributes |
| 2 | `bitfld-3`, `bitfld-5` | bit-fields |
| 3 | `122_vla_reuse`, `79_vla_continue`, `vla-dealloc-1`: VLA storage not released on `goto` or `continue` | statements |
| 1 | `return-addr` prints stack addresses, which differ run to run | harness (nondeterministic test) |
| 24 | not attributed | – |

Compile failures are counted by first error; most are syntax errors.

## Builtins not implemented

Each is now a compile error that names the builtin (those spelled with type
arguments are syntax errors).

| builtin | tests blocked | why not |
|---|--:|---|
| `setjmp`, `longjmp` | 4 | GCC's buffer is 5 words, the library's `jmp_buf` is not |
| `types_compatible_p` | 2 | takes type names: needs the grammar |
| `mul_overflow_p` | 1 | with the overflow work |
| `apply`, `apply_args` | 1 | needs a call-forwarding ABI |
| `va_arg_pack` | 1 | needs inlining |

musl uses `complex` once, in the `CMPLX` macros of `complex.h`; no file of the
musl build fails on it. `conjf`, `complex` and `shuffle` need complex and vector
types. `fabsl` and `fmaxl` are mapped to the library names, which the archive
lacks.

## Ranked compile-time groups from the first triage

Counts are those of master `d9b4332`; the lanes that own them will move them.
Groups that PRs #62 to #64 fixed (4, 16, 17, 20, 21) are left out. PR #66
fixed most of the declarator groups (3, 5 to 10, 12, 14); they are kept for
the record.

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

Each line: what gcc does, then what gaston does.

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

Linker, seen only with gcc-built objects: in a non-`-musl` link an
`R_AARCH64_JUMP26` relocation is left unpatched with no error, so the branch
loops on itself (`linker.go`, the `default:` case of the `.rela.text` switch).

`fclose` of a standard stream flushes it and leaves its descriptor (0 to 2)
open.

## The compile-only suite (`results-compile.txt`)

1,927 files of `gcc.c-torture/compile`, measured on master after PR #113 plus the
batch 39 branch, reference gcc 13.3:

| PASS | SKIP-REF | SKIP-FEATURE | COMPILE-FAIL |
|---:|---:|---:|---:|
| 1769 | 29 | 72 | 57 |

SKIP-FEATURE: 45 use `vector_size`, 22 nested functions (listed in
`skip-feature.txt`), 3 inline asm with a template, 2 `scalar_storage_order`.
A `PASS` may have left out an optimization or dump option gaston does not have;
`details-compile.tsv` names it.

The failures, by cause:

| # | files | cause | example |
|--:|--:|---|---|
| 1 | 11 | a member of a struct has a variably modified type (GNU): `struct { int a[n]; }`; gaston says "not an integer constant expression" | `920428-4` |
| 2 | 11 | `asm goto` | `asmgoto-1` |
| 3 | 10 | an asm with an empty template leaves an output operand undefined: rejected on purpose | `20000827-1` |
| 4 | 5 | unsupported builtins, one file each: `__builtin_apply`, `__builtin_clear_padding`, `__builtin_extract_return_addr`, `__builtin_stack_save`, `__builtin_va_arg_pack` | `930623-1` |
| 5 | 5 | `transparent_union` | `960201-1` |
| 6 | 2 | the last member of a struct without `;` (gcc warns): "syntax error" | `pr87110` |
| 7 | 2 | under `-fgnu89-inline`, a `static inline` function after an `extern inline` one of its name: "redeclaration of function" | `20021120-1` |
| 8 | 2 | a static initializer gcc folds and gaston does not: a difference of two addresses in one string, the value of a `const` object | `20001116-1`, `pr83222` |
| 9 | 1 | `__attribute__((mode))` on an enumerated type | `20040901-1` |
| 10 | 1 | `__attribute__((copy))` | `20190827-1` |
| | 1 | a `__uint128_t` bit-field of 124 bits: "has invalid type" | `bitfield-1` |
| | 1 | `sizeof` of a variably modified typedef inside a compound literal's type | `pr54552-1` |
| | 1 | a pointer to an unsized array of variable arrays, `int (*)[][n]` | `pr94621` |
| | 1 | a definition without a return type after a `static void` declaration: "conflicting types" | `20060109-1` |
| | 1 | `__builtin_object_size(0, 0)`: "the first argument is not a pointer" | `pr59362` |
| | 1 | an asm label on a local variable | `mangle-1` |
| | 1 | `-fpack-struct`, which the driver refuses | `pr67106` |
