# musl overlay (tracked)

Companion to the vendored, gitignored `musl/` source tree (musl 1.2.5).
Per design/musl-support-plan.md (plan v2, D5): everything gaston adds or
substitutes for the musl build lives here — never patch `musl/` in place.

- `generated/` — output of musl's `./configure --disable-shared` +
  `make obj/include/bits/{alltypes,syscall}.h`, run in an aarch64 Alpine
  container (2026-07-16, musl 1.2.5). Regenerate with the same command if
  the musl version changes, and repeat the one edit: `max_align_t` has a
  `__uint128_t` member where upstream relies on the size of `long double`,
  which `-mlong-double-64` changes (TestMuslMaxAlign).
- `arch/aarch64/` — replacements for the headers in `musl/arch/aarch64` that
  contain inline asm (syscall_arch.h, atomic_arch.h, pthread_arch.h,
  crt_arch.h), and for `bits/signal.h`, which relies on the size of `long double`
  to match a kernel structure and so breaks under `-mlong-double-64`. `fp_arch.h` is not replaced: its asm
  templates are empty, which needs no assembler. The primitives they declare
  are emitted by the linker under `-musl` (muslprims.go). Put this directory
  before `musl/arch/aarch64` on the include path.

- `compiler/` — the headers that belong to the compiler, which musl therefore
  does not have and gcc supplies from its own directory: `stdatomic.h`, and `arm_neon.h`, `arm_acle.h`,
  `arm_fp16.h` and `arm_bf16.h`. They
  are the files gaston has built in (preproc.go embeds them); a program for
  musl is compiled with `-nostdinc`, which removes the built-in headers, so it
  reads them from here. Put this directory after `musl/include`
  (`muslsrc.UserIncludeDirs` does). The musl build itself does not see it.
  The other headers of gcc's directory that musl lacks (`unwind.h`, `omp.h`, ...) are not supplied: including one is an error that
  names what it would need (`unsupportedHeaders` in preproc.go).

The linker also emits the routines of musl's own `.s` files (setjmp, clone,
signal return, cancellable syscalls, fenv) and of `src/math/aarch64/*.c` (one
inline asm each), instruction for instruction; they need no header. Two `.s`
files have no such routine: `ldso/aarch64/dlsym.s` passes the caller's address
to `__dlsym` for `RTLD_NEXT`, which the static `__dlsym` ignores, so the
generic `dlsym.c` is equivalent; `tlsdesc.s` is used only by the dynamic
linker.
