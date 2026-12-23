# Triage of the conformance baseline

Master `d9b4332` (after PR #59). Reference gcc 13, linux/arm64.

## Counts (`results.txt`, no shim)

| class | c-testsuite | gcc-torture | tinycc | total |
|---|---:|---:|---:|---:|
| PASS | 194 | 363 | 62 | 619 |
| SKIP-REF | 0 | 6 | 22 | 28 |
| SKIP-FEATURE | 0 | 92 | 0 | 92 |
| COMPILE-FAIL | 17 | 554 | 36 | 607 |
| LINK-FAIL | 3 | 324 | 4 | 331 |
| CRASH | 1 | 352 | 5 | 358 |
| TIMEOUT | 0 | 4 | 0 | 4 |
| WRONG-OUTPUT | 5 | 0 | 19 | 24 |
| WRONG-EXIT | 0 | 0 | 1 | 1 |

With the triage shim (`_exit` and `__builtin_*` supplied): PASS 194 / 844 / 62
(1100), LINK-FAIL 42, CRASH 26, TIMEOUT 5, WRONG-OUTPUT 25, WRONG-EXIT 144.
The groups below come from the shim run for runtime failures.

## How the counts were obtained

- Compile and link groups: from the **first** error of each test. A test with two
  gaps is counted once; fixing a group may move tests into another.
- Runtime groups: assigned by reading the test source, not by bisecting. Treat
  them as good leads, not proof.
- "int-semantics" means the test passes with the gaston built from
  `musl/m2-int-semantics` at `b7303c2` (an older master base, unmerged WIP).
- Every reproducer was run on `d9b4332`, gcc against gaston.

## Ranked groups

| # | tests | root cause | area |
|--:|--:|---|---|
| 1 | 332 | no `_exit` in the archive: `exit()` and `abort()` segfault | library (picolibc build) |
| 2 | 319 | `__builtin_abort` (273) and other `__builtin_*` names emitted as calls to undefined symbols | expressions / linker |
| 3 | 310 | implicit `int` (`main() {...}`) | declarators and types |
| 4 | 101 | pass with int-semantics: stride, `sizeof`, pointer difference, wraparound, conversions, FP compound assignment (known, owned) | value semantics / memory layout |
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
| 16 | 10 | bit-field values (no truncation or sign extension; layout) | memory layout / integer semantics |
| 17 | 10 | struct by value still failing after PR #57 | calling convention |
| 18 | 9 | a file may not `#include` itself ("include cycle detected") | preprocessor |
| 19 | 8 | `undefined variable`: GNU `args...` macros (4), `__COUNTER__` (1), others (3) | preprocessor / scoping |
| 20 | 8 | array size or stride, not fixed by int-semantics (known, owned) | memory layout |
| 21 | 7 | integer width and aliasing, not fixed by int-semantics (known, owned) | integer semantics |
| 22 | 6 | `packed`, `aligned`, `__alignof__`, zero-length arrays | memory layout |
| 23 | 5 | old designators (`a: 1`, `.x = {}`) | initializers |
| 24 | 5 | unused `extern` object still referenced (`signgam`, `x`) | linker / code generation |
| 25 | 5 | library lacks `getc`, `remove`, `tmpnam` | library |
| 26 | 3 each | `#include <stdatomic.h>` not found under `-nostdinc`; scalar array initializer; hex float `L` / `0b` literals; `asm` as a lone statement after `if`; varargs leftovers; `#pragma push_macro`; inline asm discarded; `setjmp`/`longjmp`; vector/`__int128` leftovers | mixed |
| 27 | ≤2 each | redeclaration of a tentative global, struct assignment rejected, case ranges, nested function, string literal contents, constructors, stdout not flushed at exit, `argc`/`argv` | mixed |
| – | 31 | runtime failures not attributed | – |
| – | 25 | other syntax errors (one-offs: `int f(int), a;`, `_Generic` with `const`, UTF-8 identifiers, `$`, ...) | declarators |

## New failures since `156dbef`

Both passed before PRs #58 and #59 and fail on `d9b4332`:

- `gcc-torture/20070919-1`: now `COMPILE-FAIL`, "not an integer constant
  expression" on a struct member sized at run time (reproducer 13).
- `tinycc/122_vla_reuse`: now `WRONG-OUTPUT`; a VLA re-entered by `goto` gets a
  new address. A smaller probe of the same thing also failed on `156dbef`, so
  this may be an older defect newly exposed. Not bisected to one PR.

## Reproducers

Each line: what gcc does, then what gaston does.

**1. exit** — gcc prints `hi`, exit 0. gaston prints `hi`, SIGSEGV.
The link says `unresolved symbol '_exit'` and still succeeds.

```c
int printf(const char*, ...); void exit(int);
int main(){ printf("hi\n"); exit(0); }
```

**2. builtins** — `unresolved symbol '__builtin_abs'` (gcc: exit 0).

```c
int main(){ volatile int i = -3; return __builtin_abs(i) != 3; }
```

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

Found while isolating failures. Few or no tests are attributed to them, but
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
| `int main(int argc, char **argv)` uses `argc` | 1 | garbage, SIGSEGV on `argv` | still fails (runtime) |
| `__attribute__((constructor))`, `cleanup` | run | ignored | still fails |
| `setjmp`/`longjmp` | 3 | SIGSEGV | still fails (library) |
| `fopen("x.txt","w")` | ok | NULL | passes there |
| `printf("a"); putchar('B'); puts("c");` | `aBc` | `Bc` then `a` | still fails (library) |
| `printf("abc"); return 0;` (no newline) | abc | nothing | still fails (library) |

Linker, seen only with gcc-built objects (the shim): in a non-`-musl` link an
`R_AARCH64_JUMP26` relocation is left unpatched with no error, so the branch
loops on itself (`linker.go`, the `default:` case of the `.rela.text` switch).

Also seen: `musl/m2-lp64-layout` at `7d97e66` did not build.
