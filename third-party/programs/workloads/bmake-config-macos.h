/* config.h for bmake 20230723 on macOS: what its configure script finds on a
   Mac with the SDK of macOS 15 otherwise than on Linux with musl. The
   harness puts the file for Linux, bmake-config.h, beside this one as
   config-linux.h. Used by both builds. */
#include "config-linux.h"

#undef HAVE_DECL_SYS_SIGLIST
#define HAVE_DECL_SYS_SIGLIST 1
#define HAVE_GETWD 1
#define HAVE_RANLIB_H 1
#define HAVE_SIGSETMASK 1
#define HAVE_SIGVEC 1
#define HAVE_SYSCTL 1
#define HAVE_SYS_SYSCTL_H 1
