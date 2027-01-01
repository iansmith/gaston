# Constructs

What the sources that gaston builds for musl say beyond plain C89, and what
gaston does with each such construct. `go run ./cmd/constructs` checks this
table against the sources (the library that `cmd/muslbuild` compiles, and
libc-test), and `-update` rewrites the three counted columns; see the
command's documentation for the rules.

The columns "musl" and "libc-test" count the translation units that contain
the construct after preprocessing, headers included. A row with two zeros is
a construct that no source uses today: it is here because the answer was
worked out, and so that the first use finds a verdict.

- **implemented**: gaston gives the construct its meaning.
- **ignored**: gaston accepts it and does nothing; the row says why no
  program that gcc accepts runs differently for it.
- **rejected**: a compile error. No source that is built may use it.
- **wrong**: accepted and compiled into something else. None may remain.

Every attribute that gcc 13 knows for AArch64 has a row; a name that is not
among them gets gcc's warning, "attribute directive ignored". A `__builtin_`
name that gaston does not know is an error, "unsupported builtin".

| construct | musl | libc-test | first use | C or GCC | gaston | verdict |
|---|---|---|---|---|---|---|
| `#pragma STDC CX_LIMITED_RANGE` | 2 | 0 | musl/src/complex/csqrt.c:37 | C11 7.3.4: ON allows the short formulas for complex multiply, divide and abs, which go wrong at infinities and on overflow; the default is OFF. GCC drops the pragma. | Dropped in the preprocessor. Harmless: ON only permits a shortcut and gaston takes none, so every program gets the OFF behaviour. | ignored |
| `#pragma STDC FENV_ACCESS` | 7 | 198 | libc-test/src/math/acos.c:15 | C11 7.6.1: ON says the program tests the floating-point flags or runs under another rounding mode, so no operation outside a static initializer may be folded, moved or dropped. GCC drops the pragma; its -frounding-math is the nearest. | Dropped. Harmless: gaston behaves as under ON always: a floating-point operation outside a static initializer is done at run time, in the current mode, also if nothing uses the result (fpconst.go). | ignored |
| `#pragma STDC FP_CONTRACT` | 0 | 0 |  | C11 7.12.2: whether a*b+c may become one fused operation. GCC drops the pragma and contracts under -ffp-contract=fast, its default outside ISO mode. | Dropped. Harmless: gaston never contracts, which is what OFF asks and ON allows; only __builtin_fma and fma() are fused. | ignored |
| `#pragma once` | 0 | 0 |  | GCC: the file is included once. | The file is not read a second time (preproc.go pragma). | implemented |
| `#pragma push_macro` | 0 | 0 |  | GCC: saves the definition of a macro. | Saved on a stack for each name; pop_macro restores it, or removes the macro if it was not defined. | implemented |
| `#pragma pop_macro` | 0 | 0 |  | GCC: restores the definition saved by push_macro. | See push_macro. | implemented |
| `#pragma pack` | 0 | 0 |  | GCC: the largest alignment of the members of the structs that follow; push, pop and a number. | gcc's layout (preproc.go pragmaPack, layout.go). | implemented |
| `#pragma weak` | 0 | 0 |  | GCC: the symbol is weak, or a weak alias of another. | That, for a declaration before the pragma or after it; the target of an alias is defined in the file (pragmasym.go). On a name that is static where the pragma stands it is an error. | implemented |
| `#pragma redefine_extname` | 0 | 0 |  | GCC: the symbol gets another assembler name. | That name, for what is declared with external linkage and not defined; on what is defined or has an asm label it is ignored with gcc's warning (pragmasym.go). | implemented |
| `#pragma scalar_storage_order` | 0 | 0 |  | GCC: the byte order of the members of the structs that follow. | An error: the members would have the target's order. | rejected |
| `#pragma GCC visibility` | 0 | 0 |  | GCC: push(v) gives the declarations of functions and objects up to the matching pop the visibility v, as the attribute would; a declaration's own attribute goes first. | The same symbols as gcc (pragmavis.go): the first declaration of a symbol that names a visibility, by attribute or pragma, decides; a function definition takes what is in force at the end of its body. | implemented |
| `#pragma GCC error` | 0 | 0 |  | GCC: an error with the given text. | An error with the text. | implemented |
| `#pragma GCC diagnostic` | 0 | 0 |  | GCC: turns warnings on, off or into errors for the lines that follow. | Dropped. Harmless for a program gcc accepts: it changes diagnostics only. One that leans on 'diagnostic error' to be rejected is accepted. | ignored |
| `#pragma GCC poison` | 0 | 0 |  | GCC: a later use of the identifier is an error. | Dropped. Harmless for a program gcc accepts: it only rejects programs. | ignored |
| `#pragma GCC system_header` | 0 | 0 |  | GCC: the rest of the file is a system header, whose warnings are not shown. | Dropped: diagnostics only. | ignored |
| `#pragma GCC optimize` | 0 | 0 |  | GCC: optimization options for the functions that follow. | Dropped. Harmless: gaston has no optimization levels, and its code follows the strictest of the options that change results (no contraction, no folding of floating-point operations, no aliasing assumptions). | ignored |
| `#pragma GCC target` | 0 | 0 |  | GCC: instruction set options for the functions that follow. | Dropped. Harmless: C code means the same with every instruction set; the intrinsics such options unlock are not declared here, so their use does not compile. | ignored |
| `[restrict]` | 3 | 3 | libc-test/src/api/aio.c:40 | C11 6.7.6.3p7: the qualifier of the pointer that the array parameter becomes. | The parameter's pointer type has the qualifier, which takes part in the compatibility checks; for what restrict then does see `restrict`. | implemented |
| `[const]` | 0 | 0 |  | C11 6.7.6.3p7: the pointer that the array parameter becomes is const. | The parameter is a const pointer: assigning to it is an error. Outside the outermost bound of a parameter it is an error, as in gcc. | implemented |
| `[volatile]` | 0 | 0 |  | C11 6.7.6.3p7: the pointer that the array parameter becomes is volatile. | The parameter is a volatile pointer, see `volatile`. | implemented |
| `[static]` | 540 | 0 | musl/src/internal/syscall.h:406 | C11 6.7.6.3p7: the caller promises an argument that points to at least so many elements; breaking the promise is undefined. GCC uses it for warnings and to assume the pointer is not null. | Checked as gcc checks it (once, with the size, in the outermost bound of a parameter), then nothing. Harmless: a promise only permits optimizations, and gaston draws no conclusion from it. | ignored |
| `[*]` | 0 | 0 |  | C11 6.7.6.2p4: an array of unspecified size, in a prototype that is not part of a definition. | A variable length array type that is compatible with any bound; an error in the parameters of a function definition and outside parameters, as in gcc. | implemented |
| `_Alignof` | 0 | 1 | libc-test/src/functional/tls_align_dso.c:25 | C11 6.5.3.4: the alignment of a type; GCC also takes an expression. | The alignment that layout.go gives the type, an integer constant. | implemented |
| `_Alignas(type)` | 0 | 0 |  | C11 6.7.5: the object or member is aligned as the type is. | The alignment of the object (static, automatic or thread-local) or member; not allowed on typedefs, parameters, register objects or to lower an alignment, as in gcc. | implemented |
| `_Alignas(constant)` | 0 | 0 |  | C11 6.7.5: the object or member has that alignment, a power of two. | As `_Alignas(type)`; a value that is no power of two is an error. | implemented |
| `_Atomic` | 0 | 0 |  | C11 6.7.3: reads, writes and compound assignments of the object are atomic. | Atomic loads and stores, and compound assignments as one atomic update (atomictype.go, atomics.go: the atomics lane's work and tests). | implemented |
| `_Atomic(type)` | 0 | 0 |  | C11 6.7.2.4: the atomic version of the type. | As `_Atomic`; a qualified, array or function type is an error. | implemented |
| `_Complex` | 68 | 3 | libc-test/src/api/complex.c:5 | C99 6.2.5: complex floating types; GCC adds complex integers. | Complex arithmetic, conversions, calls and returns after the AAPCS64 (the complex lane's work and tests). | implemented |
| `_Generic` | 0 | 0 |  | C11 6.5.1.1: selects the expression whose type matches the controlling expression's. | Selected at compile time; no match without default, and two compatible types, are errors. | implemented |
| `_Noreturn` | 510 | 0 | musl/include/assert.h:19 | C11 6.7.4: the function does not return to its caller; returning is undefined. GCC drops the code after a call. | Parsed with gcc's constraints (a function specifier: an error on a member or a type name). Harmless otherwise: it only permits leaving out code, and gaston emits the code after the call and the function's return. | ignored |
| `_Static_assert` | 0 | 0 |  | C11 6.7.10: an error if the constant expression is zero. | Evaluated; zero is an error with the message. At file scope, in a block and among members. | implemented |
| `_Thread_local at file scope` | 0 | 5 | libc-test/src/functional/tls_align_dso.c:1 | C11 6.2.4: one object for each thread. | In .tdata or .tbss, reached through tpidr_el0 with the local-exec model, which is right for a static program. | implemented |
| `_Thread_local in a block` | 0 | 0 |  | C11 6.7.1: with static or extern, one object for each thread. | As at file scope; without static or extern it is an error. | implemented |
| `__extension__` | 0 | 3 | libc-test/src/api/complex.c:7 | GCC: no pedantic diagnostics for the declaration or expression that follows. | Silences the diagnostics of the classes pedantic and pointer-arith there, also with -pedantic-errors. | implemented |
| `typeof` | 192 | 2 | libc-test/src/api/tgmath.c:7 | GCC: the type of an expression or type name, not evaluated unless variably modified. | The type, with its qualifiers; the operand is checked and not evaluated. | implemented |
| `typedef` | 1293 | 414 | libc-test/src/regression/pthread_cond-smasher.c:16 | C: a name for a type. | A name for the type, in the scope of its declaration. | implemented |
| `const` | 1283 | 411 | libc-test/src/api/aio.c:34 | C11 6.7.3: the object is not modified through this lvalue; modifying a const object is undefined. | The constraints are gcc's (assignment, increment, discarded qualifiers). The objects are placed in .data and not in .rodata: a write through a cast, which is undefined, does not trap here. | implemented |
| `volatile` | 629 | 162 | libc-test/src/api/aio.c:17 | C11 6.7.3: every access written in the program is made, in order. | A volatile scalar is loaded where it is evaluated, also if nothing uses the value, and stored where it is assigned; gaston keeps no value of any object in a register from one access to the next. A volatile struct named alone as a statement is not read. | implemented |
| `restrict` | 897 | 386 | libc-test/src/api/aio.c:40 | C11 6.7.3.1: the program promises that an object reached through the pointer is, where modified, reached only through it. GCC uses the promise to reorder and merge accesses. | Constraints as gcc (pointers to object types only). Harmless otherwise: the promise only permits optimizations, and gaston reads and writes memory at every access. | ignored |
| `extern at file scope` | 956 | 362 | libc-test/src/common/test.h:5 | C11 6.2.2: external linkage, or the linkage of an earlier declaration; no definition without an initializer. | An undefined symbol if it is used and not defined in the file, and no symbol if it is not used: as gcc. | implemented |
| `extern in a block` | 0 | 1 | libc-test/src/api/unistd.c:260 | C11 6.2.2p4: the object or function of the file, declared for the block only. | Refers to the file's object or function. Known gap, on the constraints list: the name stays visible after the block, and a conflict with a static declaration of the file is not reported; both accept what gcc rejects and change no accepted program. | implemented |
| `static at file scope` | 901 | 344 | libc-test/src/api/aio.c:5 | C11 6.2.2p3: internal linkage. | A local symbol; a definition nothing uses is still emitted. | implemented |
| `static in a block` | 251 | 7 | libc-test/src/common/mtest.c:112 | C11 6.2.4p3: static storage, initialized once before the program starts. | An object in .data or .bss with a name of its own for each function and block. | implemented |
| `static inline` | 847 | 212 | musl/arch/aarch64/fp_arch.h:2 | C11 6.7.4: a hint; the function has internal linkage. GCC emits it only if something that it emits refers to it, without optimization too. | A static function that is compiled only if a call, its address or an alias in what is compiled refers to it (ondemand.go), so one that a header defines and the file does not use needs nothing of what it calls. gaston never inlines. | implemented |
| `inline` | 0 | 0 |  | C11 6.7.4p7: an inline definition: no external definition comes from it, and a call may use it or the external one. GNU89 has the opposite rule under gnu_inline. | No symbol unless another declaration of the file is extern or lacks inline; the calls go to the external definition. The symbols are those gcc emits, for both rules. | implemented |
| `extern inline` | 0 | 0 |  | C11 6.7.4p7: the external definition of the inline function. | A global definition; with gnu_inline, none. | implemented |
| `auto in a block` | 0 | 0 |  | C: automatic storage, the default in a block. | An automatic object; at file scope it is an error. | implemented |
| `register in a block` | 0 | 0 |  | C11 6.7.1p6: a hint; the address of the object cannot be taken. | An automatic object in the frame; &, and the conversion of a register array to a pointer, are errors. | implemented |
| `register parameter` | 0 | 0 |  | C11 6.7.6.3p2: the only storage class a parameter may have. | As `register in a block`. | implemented |
| `register ... asm("reg")` | 0 | 0 |  | GCC: the variable lives in the named register. | The variable is in the register where an asm statement has it as an operand; a global one is an error. musl's syscall and thread-pointer code uses it; the overlay replaces those headers with functions that the linker provides. | implemented |
| `asm("name") on a declaration` | 0 | 0 |  | GCC: the name of the object or function in the object file. | The symbol has that name, in definitions and references. | implemented |
| `asm at file scope` | 0 | 0 |  | GCC: assembler text copied to the output. | gaston's assembler puts it before the functions, as gcc -O2 does. | implemented |
| `asm statement` | 1 | 0 | musl/src/env/__libc_start_main.c:85 | GCC: assembler text with operands; an empty template with an in-out operand is used as a barrier that hides a value from the optimizer. | An empty template emits nothing, which is its meaning: operands that are inputs or in-out keep their values. The text of another goes to gaston's assembler, with its operands in registers. | implemented |
| `asm statement volatile` | 210 | 0 | musl/arch/aarch64/fp_arch.h:4 | GCC: the statement is not removed or moved even if its outputs are unused. | As `asm statement`; musl's fp_barrier and fp_force_eval are of this form, and the operation they protect is done at run time in any case. | implemented |
| `__builtin_expect` | 14 | 0 | musl/src/math/__rem_pio2.c:127 | GCC: the value of the first argument; the second says what it usually is. | The first argument, converted to long; the second is checked and not used. | implemented |
| `__builtin_fma` | 3 | 0 | musl/src/math/log.c:91 | GCC: x*y+z rounded once. | The FMADD instruction. | implemented |
| `__builtin_inff` | 17 | 142 | libc-test/src/api/math.c:39 | GCC: positive infinity as a float constant. | The constant, also in static initializers. | implemented |
| `__builtin_nanf` | 4 | 136 | libc-test/src/api/math.c:43 | GCC: a quiet NaN whose payload the string gives. | The constant; a string that is no literal is an error. | implemented |
| `__builtin_offsetof` | 9 | 1 | libc-test/src/api/stddef.c:7 | GCC: the offset of a member, also through array elements and nested members; an integer constant expression. | Computed from layout.go; constant when the subscripts are. | implemented |
| `__builtin_va_list` | 445 | 265 | third-party/musl/overlay/generated/bits/alltypes.h:336 | GCC: the type of va_list; for AArch64 the AAPCS64 struct of five members. | That struct. | implemented |
| `__builtin_va_start` | 35 | 2 | libc-test/src/common/print.c:15 | GCC: initializes the va_list from the register save area and the stack. | After the AAPCS64; the save areas are in the frame of every variadic function. | implemented |
| `__builtin_va_arg` | 21 | 0 | musl/src/fcntl/fcntl.c:12 | GCC: the next argument of the given type. | After the AAPCS64 for integers, floating types, structs, homogeneous aggregates and 16-byte aligned types. | implemented |
| `__builtin_va_copy` | 6 | 0 | musl/src/ldso/dlerror.c:58 | GCC: copies a va_list. | Copies the struct. | implemented |
| `__builtin_va_end` | 40 | 2 | libc-test/src/common/print.c:17 | GCC: ends the use of a va_list; nothing on AArch64. | Evaluates its argument. | implemented |
| `__attribute__((alias(...)))` | 192 | 0 | musl/src/crypt/crypt_r.c:23 | GCC: the declared name is another name for the target, which the same file defines. | A second symbol with the value, size and type of the target and the binding of its own declaration. | implemented |
| `__attribute__((aligned(...)))` | 1 | 1 | libc-test/src/functional/tls_local_exec.c:7 | GCC: the least alignment of the object, member or type. | In layout.go for types and members, in the section for objects, in the frame for automatic ones. | implemented |
| `__attribute__((aligned))` | 0 | 0 |  | GCC: without argument, the largest alignment of the target, 16. | 16. | implemented |
| `__attribute__((packed))` | 0 | 0 |  | GCC: the members have alignment 1, or the one member. | gcc's layout; a misaligned member is read and written bytewise. | implemented |
| `__attribute__((section(...)))` | 0 | 0 |  | GCC: the object or function is placed in the named section. | Placed there; the linker keeps the section. | implemented |
| `__attribute__((constructor))` | 0 | 1 | libc-test/src/functional/tls_align_dso.c:23 | GCC: the function runs before main. | A pointer to it in .init_array. | implemented |
| `__attribute__((destructor))` | 0 | 0 |  | GCC: the function runs at exit. | A pointer to it in .fini_array. | implemented |
| `__attribute__((constructor(...)))` | 0 | 0 |  | GCC: with a priority: lower numbers run first, before those without one. | The pointer goes to .init_array.NNNNN, which the linker sorts as ld does. | implemented |
| `__attribute__((destructor(...)))` | 0 | 0 |  | GCC: with a priority: lower numbers run last. | The pointer goes to .fini_array.NNNNN. | implemented |
| `__attribute__((weak))` | 195 | 0 | musl/crt/crt1.c:9 | GCC: the symbol is weak: another definition wins, and an undefined one is zero. | STB_WEAK in the symbol table; the linker follows the ELF rules. | implemented |
| `__attribute__((visibility("hidden")))` | 1121 | 0 | musl/crt/../ldso/dlstart.c:21 | GCC: the symbol is not visible outside the component it is linked into. | STV_HIDDEN in st_other; a prototype's visibility goes to the definition. | implemented |
| `__attribute__((visibility("default")))` | 0 | 0 |  | GCC: the symbol is visible to other components. | STV_DEFAULT. | implemented |
| `__attribute__((visibility("protected")))` | 0 | 0 |  | GCC: visible, and references from its own component bind to it. | STV_PROTECTED. | implemented |
| `__attribute__((visibility("internal")))` | 0 | 0 |  | GCC: hidden, and never called from another component. | STV_INTERNAL. | implemented |
| `__attribute__((mode(...)))` | 0 | 0 |  | GCC: the declared type becomes the integer, floating or complex type of the machine mode's width. | That type, for the modes that C types of this target have (attrs.go machineModes); another mode is an error. | implemented |
| `__attribute__((gnu_inline))` | 0 | 0 |  | GCC: the inline rules of GNU89 for the function. | See `inline`. | implemented |
| `__attribute__((returns_twice))` | 3 | 2 | musl/include/setjmp.h:28 | GCC: a call of the function may return a second time, as setjmp does; the caller keeps nothing in registers across it. | A function that calls one shares no storage between its temporaries or variables (frameshare.go returnsTwice): the second return finds what the first left. The same holds for the names gcc knows without the attribute: setjmp, sigsetjmp with one or two leading underscores, savectx, vfork, getcontext, __builtin_setjmp. The attribute is read from every declaration of the callee (SymbolAttrs.ReturnsTwice). | implemented |
| `__attribute__((cleanup(...)))` | 0 | 0 |  | GCC: the function is called with a pointer to the variable when the variable goes out of scope. | Called at the end of the block and on every way out of it by break, continue, goto or return, the newest variable first (cleanup.go); on anything but an automatic variable it is dropped with gcc's warning. | implemented |
| `__attribute__((no_instrument_function))` | 0 | 0 |  | GCC: the function gets no calls of the profiling hooks under -finstrument-functions. | No hooks in that function (instrument.go). | implemented |
| `__attribute__((vector_size(...)))` | 0 | 0 |  | GCC: the type is a vector of so many bytes. | A vector type of GNU C, with its operators, subscripts and AAPCS64 passing (vector.go, vectorgen.go); a size or an element type that makes no vector is an error. | implemented |
| `__attribute__((scalar_storage_order(...)))` | 0 | 0 |  | GCC: the byte order of the members. | An error (attrs.go unsupportedAttrs): the members would have the target's order. | rejected |
| `__attribute__((transparent_union))` | 0 | 0 |  | GCC: an argument of the union type is passed as its first member is. | A parameter of the union type takes an argument of any member's type, passed as the first member (transparentunion.go). Errors: the attribute on a typedef name that is not the only name of the union, on the type of one parameter, and in a type name. | implemented |
| `__attribute__((weakref(...)))` | 0 | 0 |  | GCC: the static declaration stands for a weak reference to another symbol. | An error (attrs.go unsupportedAttrs): the name would be an object or function of its own. | rejected |
| `__attribute__((ifunc(...)))` | 0 | 0 |  | GCC: the symbol's address is what the resolver returns at load time. | An error (attrs.go unsupportedAttrs): the symbol would be undefined or an ordinary function. | rejected |
| `__attribute__((symver(...)))` | 0 | 0 |  | GCC: the definition gets a versioned symbol name. | An error (attrs.go unsupportedAttrs): the symbol would have the plain name. | rejected |
| `__attribute__((copy(...)))` | 0 | 0 |  | GCC: the declaration takes the attributes of another. | The attributes that gcc 13 copies, applied as if written in its place (copyattr.go). The argument is the name of a function or a variable; another expression is an error. | implemented |
| `__attribute__((aarch64_vector_pcs))` | 0 | 0 |  | GCC: the function preserves more vector registers. | An error (attrs.go unsupportedAttrs): callers and callee would disagree on the registers. | rejected |
| `__attribute__((arm_sve_vector_bits(...)))` | 0 | 0 |  | GCC: the SVE type has a fixed length. | An error (attrs.go unsupportedAttrs): gaston has no SVE types. | rejected |
| `__attribute__((signed_bool_precision(...)))` | 0 | 0 |  | GCC: the width of a boolean vector element. | An error (attrs.go unsupportedAttrs): gaston has no boolean vectors. | rejected |
| `__attribute__((vector_mask))` | 0 | 0 |  | GCC: the type is a vector mask. | An error (attrs.go unsupportedAttrs): gaston has no vector masks. | rejected |
| `__attribute__((const))` | 640 | 76 | musl/include/errno.h:13 | GCC: the result depends on the arguments only and the function has no effects, so calls may be merged or removed. | Dropped. Harmless: every call is made. | ignored |
| `__attribute__((pure))` | 0 | 0 |  | GCC: the function has no effects but may read memory, so calls may be merged or removed. | Dropped. Harmless: every call is made. | ignored |
| `__attribute__((noinline))` | 7 | 0 | musl/src/env/__libc_start_main.c:21 | GCC: the function is not inlined. | Dropped. Harmless: gaston never inlines. | ignored |
| `__attribute__((always_inline))` | 0 | 0 |  | GCC: the function is inlined also without optimization, and a static one has no copy of its own unless its address is taken. | A static function with it is compiled only if something refers to it, as with `static inline` (ondemand.go). It is not inlined, which is harmless: a call does what the inlined body does. Code that cannot make calls, as before the stack exists, is not C. | implemented |
| `__attribute__((noclone))` | 0 | 0 |  | GCC: no specialized copies of the function. | Dropped. Harmless: gaston makes none. | ignored |
| `__attribute__((noipa))` | 0 | 0 |  | GCC: no analysis across the function's boundary. | Dropped. Harmless: gaston has none. | ignored |
| `__attribute__((no_icf))` | 0 | 0 |  | GCC: the function is not merged with an identical one. | Dropped. Harmless: gaston merges none. | ignored |
| `__attribute__((flatten))` | 0 | 0 |  | GCC: everything the function calls is inlined into it. | Dropped. Harmless: the calls do the same. | ignored |
| `__attribute__((artificial))` | 0 | 0 |  | GCC: debuggers step over the inlined function. | Dropped. Harmless: a debugger goes into the function, where the program is the same. | ignored |
| `__attribute__((cold))` | 0 | 0 |  | GCC: the function is unlikely to run: optimized for size, placed apart. | Dropped. Harmless: placement and speed only. | ignored |
| `__attribute__((hot))` | 0 | 0 |  | GCC: the function runs often. | Dropped. Harmless: placement and speed only. | ignored |
| `__attribute__((leaf))` | 0 | 0 |  | GCC: the function does not call back into its caller's file. | Dropped. Harmless: a promise that permits optimizations gaston does not make. | ignored |
| `__attribute__((optimize(...)))` | 0 | 0 |  | GCC: optimization options for the function. | Dropped. Harmless: see `#pragma GCC optimize`. | ignored |
| `__attribute__((no_reorder))` | 0 | 0 |  | GCC: the definitions keep their order in the output. | Dropped. Harmless: gaston emits them in source order. | ignored |
| `__attribute__((simd))` | 0 | 0 |  | GCC: vector variants of the function are created as well. | Dropped. Harmless: the scalar function is the one the C code calls. | ignored |
| `__attribute__((target(...)))` | 0 | 0 |  | GCC: instruction set options for the function. | Dropped. Harmless: see `#pragma GCC target`. | ignored |
| `__attribute__((target_clones(...)))` | 0 | 0 |  | GCC: several versions and a resolver that picks one. | Dropped. Harmless: all versions compute the same; gaston has the one. | ignored |
| `__attribute__((malloc))` | 0 | 0 |  | GCC: the result aliases no other pointer. | Dropped. Harmless: a promise that permits optimizations; gaston assumes nothing about aliasing. | ignored |
| `__attribute__((nothrow))` | 0 | 0 |  | GCC: the function throws no exception. | Dropped. Harmless: C has none. | ignored |
| `__attribute__((noreturn))` | 0 | 159 | musl/include/assert.h:19 | GCC: the function does not return. | Dropped. Harmless: as `_Noreturn`: the code after the call is still emitted. | ignored |
| `__attribute__((returns_nonnull))` | 0 | 0 |  | GCC: the result is not null. | Dropped. Harmless: a promise; no null check is removed here. | ignored |
| `__attribute__((nonnull))` | 0 | 0 |  | GCC: the pointer arguments are not null. | Dropped. Harmless: a promise; no null check is removed here. | ignored |
| `__attribute__((alloc_size(...)))` | 0 | 0 |  | GCC: the result points to that many bytes. | Dropped. Harmless: it feeds warnings and __builtin_object_size, which here always gives the answer for 'not known'. | ignored |
| `__attribute__((alloc_align(...)))` | 0 | 0 |  | GCC: the result has that alignment. | Dropped. Harmless: a promise that permits optimizations gaston does not make. | ignored |
| `__attribute__((assume_aligned(...)))` | 0 | 0 |  | GCC: the result has that alignment. | Dropped. Harmless: a promise that permits optimizations gaston does not make. | ignored |
| `__attribute__((assume(...)))` | 0 | 0 |  | GCC: the expression is true here; undefined if not. | Dropped. Harmless: a promise; the expression is not evaluated by gcc either. | ignored |
| `__attribute__((may_alias))` | 11 | 0 | musl/src/malloc/calloc.c:12 | GCC: accesses through the type are exempt from type-based alias analysis. | Dropped. Harmless: gaston has no alias analysis: every access through a pointer reads or writes memory, so every type behaves as may_alias. | ignored |
| `__attribute__((noplt))` | 0 | 0 |  | GCC: calls go through the GOT and not the PLT. | Dropped. Harmless: a static link has neither. | ignored |
| `__attribute__((tls_model(...)))` | 0 | 0 |  | GCC: how the thread-local object is addressed. | Dropped. Harmless: every model reaches the same object; gaston uses local-exec, which a static program allows. | ignored |
| `__attribute__((externally_visible))` | 0 | 0 |  | GCC: the symbol is kept under -fwhole-program. | Dropped. Harmless: gaston removes no symbol. | ignored |
| `__attribute__((used))` | 0 | 0 |  | GCC: the definition is emitted also if nothing refers to it. | Keeps a static inline function that nothing refers to (ondemand.go). On anything else it changes nothing: gaston emits every other definition. | implemented |
| `__attribute__((retain))` | 0 | 0 |  | GCC: the linker keeps the section. | Dropped. Harmless: gaston's linker does not collect unreferenced sections. | ignored |
| `__attribute__((unused))` | 0 | 0 |  | GCC: no warning if the entity is not used. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((deprecated))` | 0 | 0 |  | GCC: a warning where the entity is used. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((unavailable))` | 0 | 0 |  | GCC: an error where the entity is used. | Dropped. Harmless: it only rejects programs: one that gcc accepts does not use the entity. gaston accepts the use. | ignored |
| `__attribute__((warn_unused_result))` | 0 | 0 |  | GCC: a warning if the result of a call is dropped. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((warn_unused))` | 0 | 0 |  | GCC: a warning for unused variables of the type. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((warn_if_not_aligned(...)))` | 0 | 0 |  | GCC: a warning if a member of the type is less aligned. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((format(printf)))` | 0 | 0 |  | GCC: the arguments are checked against the format string. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((format_arg(...)))` | 3 | 0 | musl/include/libintl.h:17 | GCC: the argument is a format string that the function returns translated. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((sentinel))` | 0 | 0 |  | GCC: a warning if a call's last argument is not a null pointer. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((nonstring))` | 0 | 0 |  | GCC: the char array need not be terminated: no warning. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((access(...)))` | 0 | 0 |  | GCC: how the function uses what a pointer argument points to. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((fd_arg(...)))` | 0 | 0 |  | GCC: the argument is an open file descriptor. | Dropped. Harmless: the analyzer's diagnostics only. | ignored |
| `__attribute__((fd_arg_read(...)))` | 0 | 0 |  | GCC: the argument is a descriptor open for reading. | Dropped. Harmless: the analyzer's diagnostics only. | ignored |
| `__attribute__((fd_arg_write(...)))` | 0 | 0 |  | GCC: the argument is a descriptor open for writing. | Dropped. Harmless: the analyzer's diagnostics only. | ignored |
| `__attribute__((tainted_args))` | 0 | 0 |  | GCC: the arguments come from an attacker. | Dropped. Harmless: the analyzer's diagnostics only. | ignored |
| `__attribute__((designated_init))` | 0 | 0 |  | GCC: a warning if the struct is initialized by position. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((strict_flex_array(...)))` | 0 | 0 |  | GCC: which trailing arrays count as flexible. | Dropped. Harmless: it feeds warnings and __builtin_object_size, which here always gives the answer for 'not known'. | ignored |
| `__attribute__((fallthrough))` | 0 | 0 |  | GCC: the fall into the next case is meant. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((error(...)))` | 0 | 0 |  | GCC: an error if a call of the function is left after optimization. | Dropped. Harmless: it only rejects programs. gaston accepts the call. | ignored |
| `__attribute__((warning(...)))` | 0 | 0 |  | GCC: a warning if a call of the function is left after optimization. | Dropped. Harmless: diagnostics only. | ignored |
| `__attribute__((no_profile_instrument_function))` | 0 | 0 |  | GCC: no profile counters. | Dropped. Harmless: gaston has no such instrumentation. | ignored |
| `__attribute__((no_sanitize(...)))` | 0 | 0 |  | GCC: the function is not instrumented by the named sanitizer. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_sanitize_address))` | 0 | 0 |  | GCC: no address sanitizer in the function. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_address_safety_analysis))` | 0 | 0 |  | GCC: the old name of no_sanitize_address. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_sanitize_coverage))` | 0 | 0 |  | GCC: no coverage instrumentation. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_sanitize_thread))` | 0 | 0 |  | GCC: no thread sanitizer in the function. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_sanitize_undefined))` | 0 | 0 |  | GCC: no undefined-behaviour sanitizer in the function. | Dropped. Harmless: gaston has no sanitizers. | ignored |
| `__attribute__((no_split_stack))` | 0 | 0 |  | GCC: no split-stack prologue. | Dropped. Harmless: gaston has no split stacks. | ignored |
| `__attribute__((no_stack_limit))` | 0 | 0 |  | GCC: no stack limit check. | Dropped. Harmless: gaston emits none. | ignored |
| `__attribute__((no_stack_protector))` | 0 | 0 |  | GCC: no stack canary in the function. | Dropped. Harmless: gaston emits none. | ignored |
| `__attribute__((stack_protect))` | 0 | 0 |  | GCC: a stack canary in the function. | Dropped. Harmless: hardening only: a correct program runs the same without it. | ignored |
| `__attribute__((nocf_check))` | 0 | 0 |  | GCC: no control-flow protection for the function. | Dropped. Harmless: gaston emits none. | ignored |
| `__attribute__((zero_call_used_regs(...)))` | 0 | 0 |  | GCC: the call-used registers are zeroed at return. | Dropped. Harmless: hardening only: the caller may not read them. | ignored |
| `__attribute__((patchable_function_entry(...)))` | 0 | 0 |  | GCC: NOPs at the entry for live patching. | Dropped. Harmless: the function does the same; a tool that patches the entry finds no room, which the kernel needs and no source built here does. | ignored |
| `__attribute__((uninitialized))` | 0 | 0 |  | GCC: the automatic variable is exempt from -ftrivial-auto-var-init. | Dropped. Harmless: gaston has no such initialization. | ignored |
| `__attribute__((common))` | 0 | 0 |  | GCC: the tentative definition is a common symbol, merged with those of other files. | Dropped. Harmless: as gcc's default -fno-common, a tentative definition is a definition; a program with the object defined in two files fails to link and does not run wrong. | ignored |
| `__attribute__((nocommon))` | 0 | 0 |  | GCC: the tentative definition is a definition. | Dropped. Harmless: that is what gaston does. | ignored |
| `__attribute__((noinit))` | 0 | 0 |  | GCC: the object is not zeroed at startup, on targets whose startup code zeroes .bss itself. | Dropped. Harmless: under Linux the object's pages are zero in any case. | ignored |
| `__attribute__((persistent))` | 0 | 0 |  | GCC: the object keeps its value over a reset, on bare-metal targets. | Dropped. Harmless: under Linux it is an ordinary initialized object. | ignored |
| `__attribute__((objc_nullability(...)))` | 0 | 0 |  | GCC: Objective-C. | Dropped. Harmless: another language. | ignored |
| `__attribute__((objc_root_class))` | 0 | 0 |  | GCC: Objective-C. | Dropped. Harmless: another language. | ignored |
| `__attribute__((transaction_callable))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option, and gaston has no transactions. | ignored |
| `__attribute__((transaction_may_cancel_outer))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
| `__attribute__((transaction_pure))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
| `__attribute__((transaction_safe))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
| `__attribute__((transaction_safe_dynamic))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
| `__attribute__((transaction_unsafe))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
| `__attribute__((transaction_wrap(...)))` | 0 | 0 |  | GCC: transactional memory, with -fgnu-tm. | Dropped. Harmless: gcc ignores it without the option. | ignored |
