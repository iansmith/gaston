/* fenv.c — the <fenv.h> functions written in terms of those that touch FPCR and
 * FPSR, which the linker supplies (muslprims.go). */

#include "fenv.h"

extern int __fesetround(int round);

int fesetround(int round) {
    if (round & ~FE_TOWARDZERO) return 1;
    return __fesetround(round);
}

int fedisableexcept(int excepts) {
    (void)excepts;
    return 0;
}

int fegetexceptflag(fexcept_t *flagp, int excepts) {
    *flagp = fetestexcept(excepts);
    return 0;
}

int fesetexceptflag(const fexcept_t *flagp, int excepts) {
    feclearexcept(excepts & ~*flagp);
    feraiseexcept(excepts & *flagp);
    return 0;
}

int feholdexcept(fenv_t *envp) {
    fegetenv(envp);
    feclearexcept(FE_ALL_EXCEPT);
    return 0;
}

int feupdateenv(const fenv_t *envp) {
    int raised = fetestexcept(FE_ALL_EXCEPT);
    fesetenv(envp);
    feraiseexcept(raised);
    return 0;
}
