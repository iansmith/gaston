# GCC Compatibility Gaps in Gaston

This document lists the GCC extensions and standard C features that gaston
needed in order to compile codebases like MicroPython and picolibc, which assume
a GCC-compatible compiler. It was the plan for that work.

**Status (2026-12-28): every item below is done**, in the default runtime and
under `-musl`, and each section says so in its first line. The "Implementation
approach" paragraphs are the plan as it was written, kept for the record; the
code went further in places, which the status lines say. What gaston does not
support today is in the [README](../README.md#what-does-not-work), and what it
does with each attribute, pragma and builtin is in
[`cmd/constructs/constructs.md`](../cmd/constructs/constructs.md).

---

## GCC Extensions

### 1. `__attribute__((...))` — GCC Attribute Syntax

**What it is:**
A GCC extension that attaches metadata to declarations. Syntax is
`__attribute__((name))` or `__attribute__((name(args)))`, appearing after a
declarator or type. Multiple attributes can be stacked:
`__attribute__((packed, aligned(4)))`.

**Why it matters:**
Used pervasively in both picolibc and MicroPython. Without at minimum parsing
it, gaston will fail on nearly every picolibc header.

**Status:** done. The syntax is read in every place gcc reads it, and no
attribute is dropped without a decision: one that gaston does not implement and
that changes what the program means is an error (`unsupportedAttrs` in
`attrs.go`), and a name gcc 13 does not know gets gcc's warning.

**The attributes this plan named, and what gaston does with each:**

| Attribute | Planned | Now | Notes |
|---|---|---|---|
| `packed` | Implement semantically | Implemented | Removes padding from struct fields; affects sizeof and field offsets. Wire-format structs in MicroPython depend on this being correct. |
| `aligned(N)` | Implement or no-op | Implemented | Affects struct/variable alignment. Important for GC heap objects. |
| `noreturn` | No-op (parse only) | Implemented (`noreturn.go`) | Marks functions that never return (e.g. `mp_raise_*`). |
| `unused` | No-op | Ignored | Suppresses unused-variable warnings. |
| `section("name")` | No-op initially | Implemented | Places symbol in named ELF section. |
| `weak` | No-op initially | Implemented | Marks symbol as weak (overridable at link time). |
| `constructor` | No-op initially | Implemented, in both runtimes | Registers function to run before `main`. |
| `format(printf, m, n)` | No-op | Ignored | Enables compile-time format-string checking. Pure hint, no codegen. |
| `visibility("default"/"hidden")` | No-op | Implemented | ELF symbol visibility; it matters since shared libraries exist under `-musl`. |
| `noinline` | No-op | Ignored | Prevents inlining. Gaston doesn't inline anyway. |
| `pure` / `const` | No-op | Ignored | Optimization hints (no side effects). |
| `malloc` | No-op | Ignored | Hints that return value is a fresh non-aliased pointer. |
| `cold` / `hot` | No-op | Ignored | Branch prediction hints. |
| `used` | No-op | Implemented (`ondemand.go`) | Keeps a static inline function that nothing refers to, the only symbols gaston leaves out. |
| `deprecated` | No-op | Ignored | Emits warning on use. |
| `alias("sym")` | No-op initially | Implemented | Makes symbol an alias for another. Used in C API wrappers. |

**Implementation approach:**
Parse `__attribute__((...))` wherever a type qualifier or declaration modifier
can appear (after declarator, after type keyword, after closing paren of a
function declaration). For most attributes, discard. For `packed`, record on
the struct/union type and apply zero-padding layout.

---

### 2. Computed Gotos — `&&label` and `goto *ptr`

**Status:** done, a label address in a static initializer included. Lua's and QuickJS's dispatch tables compile as shipped.

**What it is:**
GCC extension that allows taking the address of a label as a `void*`, then
jumping to it indirectly:

```c
void *dispatch_table[] = { &&op_load, &&op_store, &&op_add };
goto *dispatch_table[opcode];

op_load:
    ...
```

**Why it matters:**
Used in MicroPython's bytecode interpreter (`vm.c`) as the dispatch mechanism.
Gives roughly 10–15% interpreter speedup over a switch statement by avoiding
the branch table indirection. Can be disabled with
`MICROPY_OPT_COMPUTED_GOTO=0`, which falls back to a `switch` statement.

**Implementation approach:**
Two new constructs in the parser:
1. `&&identifier` as a unary expression — evaluates to `void*` (the address of
   the label in the generated code).
2. `goto *expr` as a statement — indirect branch to the address in `expr`.

In codegen, `&&label` emits an `ADR` (or `ADRP+ADD`) instruction loading the
label's address. `goto *expr` emits a `BR Xn` (indirect branch register).

**Workaround if deferred:** Define `MICROPY_OPT_COMPUTED_GOTO=0` in the port
config. Correctness is unaffected; only performance suffers.

---

### 3. `##__VA_ARGS__` — Empty Variadic Argument Suppression

**Status:** done; C23's `__VA_OPT__` too (`vaopt.go`).

**What it is:**
Standard C99 allows variadic macros with `__VA_ARGS__`, but if the macro is
called with no variadic arguments, a trailing comma is left behind:

```c
#define LOG(fmt, ...) printf(fmt, __VA_ARGS__)
LOG("hello")   // expands to: printf("hello",)  ← syntax error
```

GCC extension: prefixing with `##` suppresses the comma when `__VA_ARGS__` is
empty:

```c
#define LOG(fmt, ...) printf(fmt, ##__VA_ARGS__)
LOG("hello")        // expands to: printf("hello")    ← correct
LOG("val=%d", x)    // expands to: printf("val=%d", x) ← correct
```

C23 standardizes this differently via `__VA_OPT__`, but picolibc and MicroPython
use the GCC `##` form.

**Why it matters:**
Used in picolibc's own internal headers for debug/assert macros. Gaston already
supports `__VA_ARGS__` in variadic macros; this is an additional special case in
the token-paste (`##`) logic.

**Implementation approach:**
In the preprocessor's token-paste handler: when the right-hand operand of `##`
is the `__VA_ARGS__` token and it expands to an empty token list, delete both
the `##` and the preceding comma token (if any). This is a targeted special
case in the existing paste logic.

---

### 4. `__extension__`

**Status:** done.

**What it is:**
A GCC prefix keyword that suppresses warnings about the following expression or
declaration using a non-standard extension:

```c
__extension__ typedef long long __int64_t;
__extension__ ({ int x = 1; x + 1; });  // statement expression
```

**Why it matters:**
Appears in picolibc headers to guard declarations that use GCC-specific types
or statement expressions without triggering `-pedantic` warnings. Without
parsing it, gaston sees an unexpected token.

**Implementation approach:**
Treat as a no-op keyword — parse and discard. No semantic effect.

---

### 5. `__typeof__` as Alias for `typeof`

**Status:** done, with `__typeof` and C23's `typeof_unqual`.

**What it is:**
GCC spells the `typeof` extension with leading/trailing double-underscores:
`__typeof__(expr)`. Both spellings are equivalent.

**Why it matters:**
Picolibc and MicroPython use both spellings in headers and macro expansions.
Gaston implements `typeof(...)` already; `__typeof__(...)` is just an alias.

**Implementation approach:**
In the lexer or preprocessor, map `__typeof__` and `__typeof` to the same token
as `typeof`. One-line fix.

---

### 6. `__has_include(...)`

**Status:** done.

**What it is:**
A preprocessor operator (GCC/Clang) that tests whether a header file can be
found on the include path, for use in `#if` expressions:

```c
#if __has_include(<stdatomic.h>)
#  include <stdatomic.h>
#endif
```

**Why it matters:**
Used in MicroPython port headers to conditionally include platform-specific
headers. Without it, `#if __has_include(...)` is a preprocessor error.

**Implementation approach:**
Handle in the `#if` expression evaluator. `__has_include(<name>)` and
`__has_include("name")` should search the include path and return 1 or 0.
Similar to `defined(...)` — a special form in the expression parser.

---

### 7. `__builtin_unreachable()`

**Status:** done.

**What it is:**
Tells the compiler that a code path is never reached. The compiler can use this
to eliminate dead code and suppress "control reaches end of non-void function"
warnings. Calling it if execution actually reaches it is undefined behavior.

```c
switch (op) {
    case OP_ADD: ...; break;
    case OP_SUB: ...; break;
    default: __builtin_unreachable();
}
```

**Why it matters:**
Used in MicroPython on exhaustive switches and after `mp_raise_*` calls to
signal to the compiler that those paths terminate. Without it, the compiler may
emit spurious warnings or fail to recognize the unreachable path.

**Implementation approach:**
Implement as a built-in that is a no-op at the call site — generates no code.
Optionally emit an `BRK #0` (ARM64 breakpoint) in debug builds to catch
violations.

---

### 8. `__builtin_frame_address(N)`

**Status:** done, for `N > 0` too, and `__builtin_return_address`.

**What it is:**
Returns the frame pointer (base pointer) of the Nth calling frame. `N=0` means
the current frame's frame pointer.

```c
void *fp = __builtin_frame_address(0);
```

**Why it matters:**
Used in MicroPython's GC to find the top of the C stack so it can scan for
heap pointers that live in local variables. If this returns the wrong value (or
zero), the GC will miss stack roots and prematurely collect live objects,
causing memory corruption.

**Implementation approach:**
For `N=0` on ARM64: emit `MOV X0, FP` (move the frame pointer register into
the return register). For `N > 0`, each level requires following the saved
frame pointer chain — can restrict to `N=0` only initially, as that is the only
use in MicroPython.

---

## Standard C Gaps

### 9. `restrict` Keyword (C99)

**Status:** done, with `__restrict` and `__restrict__`.

**What it is:**
A type qualifier for pointers asserting that the pointed-to object is not
aliased by any other pointer in the current scope. It is a programmer-supplied
optimization hint; the compiler may generate better code but is not required to.
Incorrect use (lying about aliasing) is undefined behavior.

```c
void *memcpy(void *restrict dst, const void *restrict src, size_t n);
```

**Why it matters:**
Picolibc's `string.h`, `stdlib.h`, and `stdio.h` use `restrict` in function
declarations throughout. Without recognizing it, gaston will fail to parse
these headers.

**Implementation approach:**
Add `restrict` (and `__restrict`, `__restrict__` — GCC spellings) as a
recognized type qualifier in the parser. No codegen effect — treat identically
to `volatile` in terms of being parsed and discarded.

---

### 10. `_Static_assert` / `static_assert` (C11)

**Status:** done, at file scope, in a block and among members; the string may be left out as in C23.

**What it is:**
A compile-time assertion. If the constant expression is false, the compiler
emits an error with the provided message. Unlike `assert()`, it produces no
runtime code.

```c
_Static_assert(sizeof(int) == 4, "int must be 4 bytes");
static_assert(sizeof(void*) == 8, "expected 64-bit pointers");  // C11 macro alias
```

**Why it matters:**
Used in picolibc and MicroPython for compile-time layout and size checks.
Picolibc's `assert.h` maps `static_assert` → `_Static_assert`, so the compiler
keyword itself must be recognized.

**Implementation approach:**
Add `_Static_assert(expr, string)` as a statement-level construct in the
parser. Evaluate `expr` as a constant expression at compile time; if zero,
emit a compile error with the message string. No code emitted otherwise.

---

### 11. `_Thread_local` / `__thread` (C11 / GCC)

**What it is:**
A storage-class specifier that gives each thread its own instance of a variable.
`_Thread_local` is the C11 keyword; `__thread` is the older GCC spelling.

```c
_Thread_local int errno_val;
__thread struct _reent *_reent_ptr;
```

**Why it matters:**
Used in picolibc's re-entrant libc state (`struct _reent`), in MicroPython's
threading support, and by programs that run threads on musl.

**Status:** done (`tls.go`). The objects live in `.tdata` and `.tbss`, the code
of a static executable uses the local-exec model, position-independent code
the other models (`pic.go`), and the linker emits `PT_TLS`. Programs linked with
picolibc have one thread, which uses the initial image in place. The Plan 9
backend (`-asm`) rejects thread-local objects.

---

### 12. `_Alignas` / `_Alignof` (C11)

**Status:** done, in both forms of `_Alignas`.

**What it is:**
`_Alignof(type)` returns the alignment requirement of a type as a compile-time
constant (similar to `sizeof`). `_Alignas(N)` or `_Alignas(type)` specifies
the alignment of a variable or struct member.

```c
_Alignas(16) char buf[64];
size_t a = _Alignof(double);
```

C11 also defines `alignas` and `alignof` as macro aliases in `<stdalign.h>`.

**Why it matters:**
Used in picolibc for GC heap alignment and in some MicroPython object layouts.

**Implementation approach:**
`_Alignof(type)` — implement as a compile-time constant expression, like
`sizeof`. `_Alignas(N)` — record on the variable/field declaration and
enforce the alignment in the stack frame or data section layout.

---

## Summary Table

| Gap | Kind | Status |
|---|---|---|
| `__attribute__((...))` syntax | GCC ext | Done; each attribute is implemented, ignored with a reason, or an error |
| `__attribute__((packed))` semantics | GCC ext | Done |
| `restrict` / `__restrict` qualifier | C99 | Done |
| `__typeof__` alias | GCC ext | Done |
| `__extension__` | GCC ext | Done |
| `_Static_assert` | C11 | Done |
| `##__VA_ARGS__` empty suppression | GCC ext | Done |
| `__has_include(...)` | GCC/Clang | Done |
| `__builtin_unreachable()` | GCC builtin | Done |
| `__builtin_frame_address(N)` | GCC builtin | Done |
| `_Thread_local` / `__thread` | C11 / GCC ext | Done |
| `_Alignas` / `_Alignof` | C11 | Done |
| Computed gotos (`&&label`, `goto *ptr`) | GCC ext | Done |
| `stdatomic.h`, `__sync_*`, `__atomic_*` | C11 / GCC builtin | Medium | Done for 1, 2, 4 and 8 bytes, and `__sync_*` on `__int128` (atomics.go, lseatomics.go); `_Atomic` is the C11 qualifier and specifier (atomictype.go) |
