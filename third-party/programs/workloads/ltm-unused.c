/* The four functions that LibTomMath's s_mp_rand_platform calls for random
   bytes on other systems than macOS. Each call is behind a condition that is
   constant and false; clang without optimization keeps the call, so the
   linker asks for the function. Both builds for macOS link this file, and
   nothing ever calls what is in it. */
#include <stddef.h>
#include "tommath.h"

mp_err s_read_arc4random(void *p, size_t n);
mp_err s_read_wincsp(void *p, size_t n);
mp_err s_read_getrandom(void *p, size_t n);
mp_err s_read_ltm_rng(void *p, size_t n);

mp_err s_read_arc4random(void *p, size_t n) { (void)p, (void)n; return MP_ERR; }
mp_err s_read_wincsp(void *p, size_t n) { (void)p, (void)n; return MP_ERR; }
mp_err s_read_getrandom(void *p, size_t n) { (void)p, (void)n; return MP_ERR; }
mp_err s_read_ltm_rng(void *p, size_t n) { (void)p, (void)n; return MP_ERR; }
