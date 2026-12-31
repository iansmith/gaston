/* config.h for dash 0.5.12 on macOS: what its configure script finds on a
   Mac with the SDK of macOS 15 otherwise than on Linux with musl. The
   harness puts the file for Linux, dash-config.h, beside this one as
   config-linux.h. Used by both builds. */
#include "config-linux.h"

#undef HAVE_ALIAS_ATTRIBUTE
#undef HAVE_MEMPCPY
#undef HAVE_ST_MTIM
#define HAVE_SIGSETMASK 1
/* configure finds strchrnul, which macOS has since 15.4. The builds are for
   macOS 13, so dash has its own, as it does where there is none. */
#undef HAVE_STRCHRNUL
