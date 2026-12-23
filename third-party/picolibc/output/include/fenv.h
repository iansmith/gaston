/* fenv.h — the floating-point environment of AArch64: the exception flags are
 * FPSR bits 0-4 and the rounding mode is FPCR bits 22-23. The values and the
 * layout of fenv_t are glibc's. The linker supplies the functions that touch
 * the registers (muslprims.go); libc/fenv.c has the rest. */
#ifndef _FENV_H
#define _FENV_H

typedef struct {
    unsigned int __fpcr;
    unsigned int __fpsr;
} fenv_t;

typedef unsigned int fexcept_t;

#define FE_INVALID    1
#define FE_DIVBYZERO  2
#define FE_OVERFLOW   4
#define FE_UNDERFLOW  8
#define FE_INEXACT    16
#define FE_ALL_EXCEPT (FE_DIVBYZERO | FE_INEXACT | FE_INVALID | FE_OVERFLOW | FE_UNDERFLOW)

#define FE_TONEAREST  0
#define FE_UPWARD     0x400000
#define FE_DOWNWARD   0x800000
#define FE_TOWARDZERO 0xc00000

#define FE_DFL_ENV    ((const fenv_t *)-1)

int feclearexcept(int excepts);
int fegetexceptflag(fexcept_t *flagp, int excepts);
int feraiseexcept(int excepts);
int fesetexceptflag(const fexcept_t *flagp, int excepts);
int fetestexcept(int excepts);

int fegetround(void);
int fesetround(int round);

int fegetenv(fenv_t *envp);
int feholdexcept(fenv_t *envp);
int fesetenv(const fenv_t *envp);
int feupdateenv(const fenv_t *envp);

/* GNU. No trap is ever enabled, so there is none to disable; picolibc's
 * nearbyint calls it. */
int fedisableexcept(int excepts);

#endif /* _FENV_H */
