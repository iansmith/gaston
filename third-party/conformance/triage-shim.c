/* Triage only, built with gcc: supplies _exit (absent from the archive) and
 * the __builtin_ names gaston leaves as plain calls, so that the failures they
 * cause do not hide others. Forwarding uses bl, not b: in a non-musl link
 * gaston's linker leaves an R_AARCH64_JUMP26 unpatched, without an error. Never used for results.txt. See README.md. */
asm(".text\n.globl _exit\n.globl __shim_abort\n_exit: mov x8,#94\n svc #0\n.globl abort\nabort: mov x0,#134\n mov x8,#94\n svc #0\n.globl __builtin_abort\n__builtin_abort: mov x0,#134\n mov x8,#94\n svc #0\n");
#define FORWARD(f)                                      \
    asm(".globl __builtin_" #f "\n__builtin_" #f ":\n"    \
        " stp x29, x30, [sp, #-16]!\n bl " #f "\n"       \
        " ldp x29, x30, [sp], #16\n ret\n");

FORWARD(memset)
FORWARD(memcpy)
FORWARD(memcmp)
FORWARD(memmove)
FORWARD(strlen)
FORWARD(strcmp)
FORWARD(strncmp)
FORWARD(strcpy)
FORWARD(strncpy)
FORWARD(strcat)
FORWARD(strncat)
FORWARD(strchr)
FORWARD(strrchr)
FORWARD(strdup)
FORWARD(printf)
FORWARD(sprintf)
FORWARD(snprintf)
FORWARD(malloc)
FORWARD(free)
FORWARD(realloc)
