# Triage of the conformance baseline

`results.txt` comes from `musl/m2-conformance-runtime` on master `5832bf1`
(after PRs #62 and #63). Reference gcc 13, linux/arm64. No shim: it is gone.

## Counts (`results.txt`)

| class | c-testsuite | gcc-torture | tinycc | total | master `5832bf1` |
|---|---:|---:|---:|---:|---:|
| PASS | 196 | 981 | 71 | 1248 | 668 |
| SKIP-REF | 0 | 6 | 22 | 28 | 28 |
| SKIP-FEATURE | 0 | 86 | 0 | 86 | 91 |
| COMPILE-FAIL | 16 | 548 | 35 | 599 | 595 |
| LINK-FAIL | 2 | 6 | 2 | 10 | 337 |
| CRASH | 2 | 65 | 4 | 71 | 325 |
| TIMEOUT | 0 | 1 | 0 | 1 | 0 |
| WRONG-OUTPUT | 2 | 1 | 11 | 14 | 19 |
| WRONG-EXIT | 2 | 1 | 4 | 7 | 1 |

`_start` now passes `main`'s result to `exit`; before, it always exited 0. So
`WRONG-EXIT` is higher because it is now visible, and one test that used to
pass no longer does: `c-testsuite/00104`, a conversion bug.

With `musl/m2-int-semantics` at `dc9df94` merged on top (not yet on master, one
conflict-free merge): PASS 200 / 1055 / 78 (1333), CRASH 23, WRONG-OUTPUT 11,
WRONG-EXIT 2, LINK-FAIL 10.

## Gone since the first triage

| group | tests then | now |
|---|---:|---|
| no `_exit` in the archive | 332 | fixed: the runtime supplies it |
| `__builtin_*` emitted as undefined symbols | 319 | fixed: `builtins.go`; an unknown name is a compile error |
| library lacks `getc`, `remove`, `tmpnam` | 5 | built |
| stdout not flushed at exit; `argc`/`argv`; output order of `putchar`/`puts` | ≤2 | fixed |

## Open groups now that tests reach them

Runtime failures (93 tests), by what was checked:

| tests | root cause | area |
|--:|---|---|
| 57 | pass with int-semantics merged (conversions, integer and FP values) | value semantics (owned) |
| 2 | `printf-2`, `user-printf`: `fclose(stdout)` crashes; picolibc's `__bufio_close` ends in `free(f)` and the standard streams are static | library (picolibc) |
| 1 | `return-addr` prints stack addresses, which differ run to run | harness (nondeterministic test) |
| rest | still fail with int-semantics; not attributed (`bitfld-3`/`-5` are bit-fields, `101_cleanup` and `108_constructor` ignored attributes, `122_vla_reuse` and `vla-dealloc-1` VLA release) | mixed |

`calloc` returns NULL on this baseline, so `fopen` does too: `calloc.c` calls
picolibc's `mul_overflow`, and gaston divides `18446744073709551615UL` as a
signed value. Int-semantics fixes it; checked by building the archive from the
merged tree and running a `fopen`/`putc`/`getc` program.

Compile failures are still counted by first error: 530 of 599 are syntax errors
(declarators, implicit `int`, K&R: owned), 15 other parse aborts, 13
preprocessor, 13 incompatible pointer arguments.

## Builtins not implemented

Each is now a compile error that names the builtin (those spelled with type
arguments are syntax errors).

| builtin | tests blocked | why not |
|---|--:|---|
| `add_overflow`, `mul_overflow` with a non-`long` result | 9 | implemented for `long` only, and signed; a type-generic version is not a few lines |
| `setjmp`, `longjmp` | 4 | GCC's buffer is 5 words, the library's `jmp_buf` is not |
| `types_compatible_p` | 2 | takes type names: needs the grammar |
| `mul_overflow_p` | 1 | with the overflow work |
| `apply`, `apply_args` | 1 | needs a call-forwarding ABI |
| `va_arg_pack` | 1 | needs inlining |
| `classify_type`, `conjf`, `complex`, `shuffle` | 0 on their own | no complex or vector types |
| `return_address` above level 0 | 0 | only level 0 is generated |

`classify_type`'s tests also stop at a syntax error. musl uses `complex` once,
in the `CMPLX` macros of `complex.h`; no file of the musl build fails on it.
`fabsl` and `fmaxl` are mapped to the library names, which the archive lacks.

## Ranked compile-time groups from the first triage

Counts are those of master `d9b4332`; the lanes that own them will move them.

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
| 24 | 5 | unused `extern` object still referenced (`signgam`, `x`) | linker / code generation |
| 26 | 3 each | `#include <stdatomic.h>` not found under `-nostdinc`; scalar array initializer; hex float `L` / `0b` literals; `asm` as a lone statement after `if`; varargs leftovers; `#pragma push_macro`; inline asm discarded; `setjmp`/`longjmp`; vector/`__int128` leftovers | mixed |

## Reproducers

Each line: what gcc does, then what gaston does.

**3. implicit int** — `syntax error`.

```c
main(){ return 0; }
```

**4. int-semantics group** — gcc `3.000000`, gaston `1.000000`; gcc `1`, gaston `8`.

```c
double d = 1; d += 2.0;            /* printf("%f", d) */
int a[3]; int *p = a; p = p + 1;   /* printf("%ld", p - &a[0]) */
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

**16. bit-fields** — gcc `-1`, gaston `7`; gcc `101`, gaston `100`.

```c
struct { int a:3; } x; x.a = 7;                      /* printf("%d", x.a) */
struct { unsigned long long b:40; } y;
y.b = 0x0100000001ULL; (y.b << 8) + (y.b >> 32);     /* printf("%llx") */
```

**17. struct by value** — gcc `11`, gaston SIGSEGV. A 768-`int` struct passed by
value also arrives wrong (gcc `5`, gaston `0`), possibly because of `int` stride.

```c
struct s { int f[4]; };
int foo(struct s s,int a,int b,int c,int d,int e,int f,int g){ return s.f[3]+g; }
int main(){ struct s s = {{1,2,3,4}}; printf("%d\n", foo(s,1,2,3,4,5,6,7)); }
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

**24. unused extern** — `unresolved symbol 'x'` (gcc: exit 0).

```c
extern int x; int main(){ return 0; }
```

## Defects found by hand-written probes

Found on `d9b4332` while isolating failures; only the library rows have been
re-checked since. Few or no tests are attributed to them, but
several matter for musl.

| probe | gcc | gaston | int-semantics |
|---|---|---|---|
| `char c = -1; c > 0` (AArch64 `char` is unsigned) | 1 | 0 | fixes |
| `_Bool b = 256;` then print `b` | 1 | 256 | still fails |
| `static const unsigned char f[] = "\0\377"; sizeof f, f[1]` | 3 255 | 8 0 | still fails |
| `char s[] = "\x41\102\t\0z";` print `s`, `sizeof s` | `AB<tab> 6` | wrong | still fails |
| `strlen((char*)L"abc"), sizeof(L"abc")` | 1 16 | 3 8 | still fails |
| `printf("%s", __func__)` | main | empty | still fails |
| `'\101'` | 65 | syntax error | still fails |
| `1[a]` | 2 | SIGSEGV | not checked |
| `#define F(x) (x)` with `F` newline `(17)` | 17 | unresolved `F` | still fails |
| `1.23e11f` printed with `%f` | 122999996416 | 123000000000 | fixes |
| `__attribute__((constructor))`, `cleanup` | run | ignored | still fails |

Linker, seen only with gcc-built objects: in a non-`-musl` link an
`R_AARCH64_JUMP26` relocation is left unpatched with no error, so the branch
loops on itself (`linker.go`, the `default:` case of the `.rela.text` switch).

`fclose(stdout)` segfaults (see above). Files opened with `fopen` are flushed
only by `fclose` or `fflush`: tinystdio keeps no list for `exit` to walk.
