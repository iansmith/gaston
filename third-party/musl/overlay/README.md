# musl overlay (tracked)

Companion to the vendored, gitignored `musl/` source tree (musl 1.2.5).
Per design/musl-support-plan.md (plan v2, D5): everything gaston adds or
substitutes for the musl build lives here — never patch `musl/` in place.

- `generated/` — output of musl's `./configure --disable-shared` +
  `make obj/include/bits/{alltypes,syscall}.h`, run in an aarch64 Alpine
  container (2026-07-16, musl 1.2.5). Regenerate with the same command if
  the musl version changes.
- `arch/aarch64/` — replacements for the headers in `musl/arch/aarch64` that
  contain inline asm (syscall_arch.h, atomic_arch.h, pthread_arch.h,
  crt_arch.h) and for `bits/float.h`. `fp_arch.h` is not replaced: its asm
  templates are empty, which `-strict-asm` accepts. The primitives they declare
  are emitted by the linker under `-musl` (muslprims.go). Put this directory
  before `musl/arch/aarch64` on the include path.
