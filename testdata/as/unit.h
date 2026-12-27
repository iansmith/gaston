#ifdef __ASSEMBLER__
#define ENTRY(f) .text; .p2align 4; .globl f; .type f, %function; f:
#define END(f) .size f, . - f
#define ONE 1
#endif
