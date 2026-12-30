/* pconfig.h for oksh 7.5 on macOS: what its configure script finds on a Mac
   with the SDK of macOS 15, written out because the harness runs no
   configure. Used by both builds, with -DEMACS -DVI as configure sets them.
   It finds curses too; NO_CURSES is here as for Linux, so that nothing is
   linked but the C library. */

#define HAVE_ASPRINTF
#define HAVE_CONFSTR
#define NO_CURSES
#define HAVE_ISSETUGID
/* #define HAVE_GETAUXVAL */
/* #define HAVE_PLEDGE */
/* #define HAVE_REALLOCARRAY */
/* #define HAVE_SETRESGID */
/* #define HAVE_SETRESUID */
#define HAVE_SIG_T
/* #define HAVE_SRAND_DETERMINISTIC */
/* #define HAVE_ST_MTIM */
#define HAVE_ST_MTIMESPEC
#define HAVE_STRAVIS
#define HAVE_STRLCAT
#define HAVE_STRLCPY
#define HAVE_STRTONUM
#define HAVE_STRUNVIS
#define HAVE_SIGLIST
#define HAVE_SIGNAME
#define HAVE_TIMERADD
#define HAVE_TIMERCLEAR
#define HAVE_TIMERSUB
