package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// ── data types ───────────────────────────────────────────────────────────────

// macroDef stores a preprocessor macro definition.
type macroDef struct {
	params   []string // nil = object-like; non-nil (possibly empty) = function-like
	variadic bool     // the last parameter takes all remaining arguments
	body     []bodyTok
	dynamic  func(p *preprocessor, at ppTok) ppTok // set for __LINE__ and the like
	disabled bool                                  // its expansion is being rescanned
}

// condFrame tracks one level of #ifdef / #ifndef nesting.
type condFrame struct {
	active bool // current branch is being compiled
	done   bool // a true branch has been seen (so #else becomes inactive)
}

// ppKind classifies preprocessing tokens (C11 6.4).
type ppKind uint8

const (
	ppEOF ppKind = iota
	ppIdent
	ppNumber
	ppString
	ppChar
	ppPunct
	ppHeader      // <name> or "name" after #include
	ppOther       // any other character, or a quote that the line does not close
	ppPlacemarker // empty operand of ##
)

// ppTok is a preprocessing token.
type ppTok struct {
	kind     ppKind
	text     string // as spelled in the source
	ws       string // white space in front of it; comments and line ends count as one space
	line     int    // the value __LINE__ has here
	outLine  int    // the line of the output it belongs on
	noExpand bool   // names a macro but was found while expanding that macro (C11 6.10.3.4p2)
}

func (t ppTok) is(punct string) bool { return t.kind == ppPunct && t.text == punct }

// bodyTok is a token of a macro's replacement list.
type bodyTok struct {
	ppTok
	param     int  // index of the parameter it names, or -1
	stringify bool // the parameter is the operand of #
	paste     bool // ## stands between this token and the next
}

// ppContext is a list of tokens that is read before the rest of the source.
type ppContext struct {
	toks  []ppTok
	pos   int
	macro *macroDef // the macro whose expansion this is, disabled until its end
	stop  bool      // reading stops at the end instead of going on with what follows
}

// ppFile is a source file being read. Files that include each other are stacked.
type ppFile struct {
	name     string // for diagnostics and __FILE__
	src      string // text with line splices removed
	splices  []int  // offsets in src where a backslash-newline was removed
	pos      int    // offset of the next line in src
	line     int    // its line number
	conds    []condFrame
	lookedAt []ppTok // a directive line read too early, see baseToken
}

// includeFlags is a flag.Value that accumulates -I paths.
type includeFlags []string

func (f *includeFlags) String() string     { return strings.Join(*f, ":") }
func (f *includeFlags) Set(v string) error { *f = append(*f, v); return nil }

// defineFlags is a flag.Value that accumulates -D NAME[=value] defines.
type defineFlags []string

func (f *defineFlags) String() string     { return strings.Join(*f, " ") }
func (f *defineFlags) Set(v string) error { *f = append(*f, v); return nil }

// libPathFlags is a flag.Value that accumulates -L <dir> library search paths.
type libPathFlags []string

func (f *libPathFlags) String() string     { return strings.Join(*f, ":") }
func (f *libPathFlags) Set(v string) error { *f = append(*f, v); return nil }

// libFlags is a flag.Value that accumulates -l <name> library names.
type libFlags []string

func (f *libFlags) String() string     { return strings.Join(*f, " ") }
func (f *libFlags) Set(v string) error { *f = append(*f, v); return nil }

// builtinHeaders provides virtual content for standard headers that gaston
// implements internally rather than relying on a host system libc.
var builtinHeaders = map[string]string{
	"stdarg.h": `
/* gaston built-in <stdarg.h> */
typedef __builtin_va_list va_list;
#define va_start(ap, last)  __builtin_va_start(ap, last)
#define va_end(ap)          __builtin_va_end(ap)
#define va_copy(dst, src)   __builtin_va_copy(dst, src)
`,
	"stddef.h": `
/* gaston built-in <stddef.h> */
typedef unsigned long size_t;
typedef long ptrdiff_t;
typedef long intptr_t;
#define NULL 0
#define offsetof(type, member) __builtin_offsetof(type, member)
`,
	"stdint.h": `
/* gaston built-in <stdint.h> */
typedef long          int64_t;
typedef unsigned long uint64_t;
typedef int           int32_t;
typedef unsigned int  uint32_t;
typedef long          intmax_t;
typedef unsigned long uintmax_t;
typedef long          intptr_t;
typedef unsigned long uintptr_t;
typedef long          ssize_t;
typedef unsigned long size_t;
typedef long          ptrdiff_t;
typedef unsigned int  uint;
typedef short         int16_t;
typedef unsigned short uint16_t;
typedef signed char   int8_t;
typedef unsigned char uint8_t;
#define INT8_MIN   (-128)
#define INT8_MAX   127
#define UINT8_MAX  255
#define INT16_MIN  (-32768)
#define INT16_MAX  32767
#define UINT16_MAX 65535
#define INT32_MIN  (-2147483647-1)
#define INT32_MAX  2147483647
#define UINT32_MAX 4294967295U
#define INT64_MAX  9223372036854775807L
#define INT64_MIN  (-9223372036854775807L-1)
#define UINT64_MAX 18446744073709551615UL
#define SIZE_MAX   18446744073709551615UL
#define INTPTR_MAX  9223372036854775807L
#define UINTPTR_MAX 18446744073709551615UL
`,
	"limits.h": `
/* gaston built-in <limits.h> */
#define CHAR_BIT   8
#define SCHAR_MAX  127
#define SCHAR_MIN  (-128)
#define CHAR_MAX   255
#define CHAR_MIN   0
#define UCHAR_MAX  255
#define SHRT_MAX   32767
#define SHRT_MIN   (-32768)
#define USHRT_MAX  65535
#define INT_MAX    2147483647
#define INT_MIN    (-2147483647-1)
#define UINT_MAX   4294967295U
#define LONG_MAX   9223372036854775807L
#define LONG_MIN   (-9223372036854775807L-1)
#define ULONG_MAX  18446744073709551615UL
#define LLONG_MAX  9223372036854775807LL
#define LLONG_MIN  (-9223372036854775807LL-1)
#define ULLONG_MAX 18446744073709551615ULL
#define PATH_MAX   4096
`,
	"float.h": `
/* gaston built-in <float.h> */
#ifndef _FLOAT_H
#define _FLOAT_H
/* double */
#define DBL_MANT_DIG    53
#define DBL_DIG         15
#define DBL_MIN_EXP     (-1021)
#define DBL_MAX_EXP     1024
#define DBL_MIN_10_EXP  (-307)
#define DBL_MAX_10_EXP  308
#define DBL_MAX         1.7976931348623157e+308
#define DBL_MIN         2.2250738585072014e-308
#define DBL_EPSILON     2.2204460492503131e-16
#define DBL_DECIMAL_DIG 17
/* float */
#define FLT_MANT_DIG    24
#define FLT_DIG         6
#define FLT_MIN_EXP     (-125)
#define FLT_MAX_EXP     128
#define FLT_MIN_10_EXP  (-37)
#define FLT_MAX_10_EXP  38
#define FLT_MAX         3.4028235e+38
#define FLT_MIN         1.1754944e-38
#define FLT_EPSILON     1.1920929e-07
#define FLT_DECIMAL_DIG 9
/* long double is 128-bit quad (AArch64 binary128); arithmetic uses low 64 bits */
#define LDBL_MANT_DIG    113
#define LDBL_DIG         33
#define LDBL_MIN_EXP     (-16381)
#define LDBL_MAX_EXP     16384
#define LDBL_MIN_10_EXP  (-4931)
#define LDBL_MAX_10_EXP  4932
#define LDBL_MAX         1.18973149535723176508575932662800702e+4932L
#define LDBL_MIN         3.36210314311209350626267781732175260e-4932L
#define LDBL_EPSILON     1.92592994438723585305597794258492732e-34L
#define LDBL_DECIMAL_DIG 36
/* radix and rounding */
#define FLT_RADIX        2
#define FLT_ROUNDS       1
#define FLT_EVAL_METHOD  0
#define DECIMAL_DIG      17
#endif /* _FLOAT_H */
`,
	"complex.h": `
/* gaston stub <complex.h> — _Complex is not supported.
   Defining __STDC_NO_COMPLEX__ causes conforming code to skip complex
   declarations; the empty guard here prevents parse errors if this header
   is included anyway. "complex" is the standard macro alias for
   "_Complex" (C99 7.3.1p1) — define it here too, so code spelling it
   either way gets the same no-panic qualifier treatment (GAST-25). */
#ifndef _COMPLEX_H
#define _COMPLEX_H
#define complex _Complex
#endif /* _COMPLEX_H */
`,
	"stdalign.h": `
/* gaston built-in <stdalign.h> */
#ifndef _STDALIGN_H
#define _STDALIGN_H
/* alignof/alignas: delegate to gaston's native _Alignof/_Alignas keywords */
#define alignof(x)     _Alignof(x)
#define __alignof__(x) _Alignof(x)
#define alignas(n)     _Alignas(n)
#endif
`,
	"stdbool.h": `
/* gaston built-in <stdbool.h> */
#ifndef _STDBOOL_H
#define _STDBOOL_H
#define bool  _Bool
#define true  1
#define false 0
#endif
`,
	"stdatomic.h": `
/* gaston built-in <stdatomic.h> — bare-metal single-core stub.
   On a single-core bare-metal target there is no preemption and no
   cache-coherency concern, so all atomic operations reduce to plain
   loads and stores.  This is correct for picolibc / MicroPython
   targets that never enable the MMU or run a second hart/CPU.        */
#ifndef _STDATOMIC_H
#define _STDATOMIC_H

/* _Atomic qualifier: treated as a no-op storage qualifier. */
#define _Atomic volatile

/* Atomic integer types */
typedef volatile int               atomic_int;
typedef volatile unsigned int      atomic_uint;
typedef volatile long              atomic_long;
typedef volatile unsigned long     atomic_ulong;
typedef volatile long              atomic_llong;
typedef volatile unsigned long     atomic_ullong;
typedef volatile char              atomic_char;
typedef volatile signed char       atomic_schar;
typedef volatile unsigned char     atomic_uchar;
typedef volatile short             atomic_short;
typedef volatile unsigned short    atomic_ushort;
typedef volatile int               atomic_bool;
typedef volatile long              atomic_intptr_t;
typedef volatile unsigned long     atomic_uintptr_t;
typedef volatile unsigned long     atomic_size_t;
typedef volatile long              atomic_ptrdiff_t;
typedef volatile long              atomic_intmax_t;
typedef volatile unsigned long     atomic_uintmax_t;

/* Memory order constants (ignored on single-core) */
#define memory_order_relaxed 0
#define memory_order_consume 1
#define memory_order_acquire 2
#define memory_order_release 3
#define memory_order_acq_rel 4
#define memory_order_seq_cst 5
typedef int memory_order;

/* Atomic operations — all reduce to plain read/write on single-core */
#define atomic_init(obj, val)          (*(obj) = (val))
#define atomic_load(obj)               (*(obj))
#define atomic_load_explicit(obj, mo)  (*(obj))
#define atomic_store(obj, val)         (*(obj) = (val))
#define atomic_store_explicit(obj, val, mo) (*(obj) = (val))

#define atomic_exchange(obj, val)             ({ __typeof__(*(obj)) _old = *(obj); *(obj) = (val); _old; })
#define atomic_exchange_explicit(obj, val, mo) atomic_exchange(obj, val)

#define atomic_compare_exchange_strong(obj, exp, des) \
    ({ int _r = (*(obj) == *(exp)); if (_r) *(obj) = (des); else *(exp) = *(obj); _r; })
#define atomic_compare_exchange_weak(obj, exp, des) \
    atomic_compare_exchange_strong(obj, exp, des)
#define atomic_compare_exchange_strong_explicit(obj, exp, des, smo, fmo) \
    atomic_compare_exchange_strong(obj, exp, des)
#define atomic_compare_exchange_weak_explicit(obj, exp, des, smo, fmo) \
    atomic_compare_exchange_strong(obj, exp, des)

#define atomic_fetch_add(obj, val)  ({ __typeof__(*(obj)) _old = *(obj); *(obj) += (val); _old; })
#define atomic_fetch_sub(obj, val)  ({ __typeof__(*(obj)) _old = *(obj); *(obj) -= (val); _old; })
#define atomic_fetch_and(obj, val)  ({ __typeof__(*(obj)) _old = *(obj); *(obj) &= (val); _old; })
#define atomic_fetch_or(obj, val)   ({ __typeof__(*(obj)) _old = *(obj); *(obj) |= (val); _old; })
#define atomic_fetch_xor(obj, val)  ({ __typeof__(*(obj)) _old = *(obj); *(obj) ^= (val); _old; })
#define atomic_fetch_add_explicit(obj, val, mo) atomic_fetch_add(obj, val)
#define atomic_fetch_sub_explicit(obj, val, mo) atomic_fetch_sub(obj, val)
#define atomic_fetch_and_explicit(obj, val, mo) atomic_fetch_and(obj, val)
#define atomic_fetch_or_explicit(obj, val, mo)  atomic_fetch_or(obj, val)
#define atomic_fetch_xor_explicit(obj, val, mo) atomic_fetch_xor(obj, val)

/* Fences: no-ops on single-core */
#define atomic_thread_fence(mo)  ((void)(mo))
#define atomic_signal_fence(mo)  ((void)(mo))

/* Flag type */
typedef volatile int atomic_flag;
#define ATOMIC_FLAG_INIT 0
#define atomic_flag_test_and_set(obj) \
    ({ int _old = *(obj); *(obj) = 1; _old; })
#define atomic_flag_test_and_set_explicit(obj, mo) atomic_flag_test_and_set(obj)
#define atomic_flag_clear(obj)              (*(obj) = 0)
#define atomic_flag_clear_explicit(obj, mo) (*(obj) = 0)

/* ATOMIC_VAR_INIT (deprecated in C17 but still used) */
#define ATOMIC_VAR_INIT(val) (val)

/* Lock-free query macros */
#define ATOMIC_BOOL_LOCK_FREE     2
#define ATOMIC_CHAR_LOCK_FREE     2
#define ATOMIC_SHORT_LOCK_FREE    2
#define ATOMIC_INT_LOCK_FREE      2
#define ATOMIC_LONG_LOCK_FREE     2
#define ATOMIC_LLONG_LOCK_FREE    2
#define ATOMIC_POINTER_LOCK_FREE  2

#endif /* _STDATOMIC_H */
`,
	"assert.h": `
/* gaston built-in <assert.h> */
#ifndef _ASSERT_H
#define _ASSERT_H
#ifdef NDEBUG
# define assert(expr) ((void)0)
#else
# define assert(expr) ((expr) ? (void)0 : __builtin_trap())
#endif
#define static_assert _Static_assert
#endif
`,
	"string.h": `
/* gaston built-in <string.h> */
#ifndef _STRING_H
#define _STRING_H
typedef unsigned long size_t;
void *memcpy(void *dst, const void *src, size_t n);
void *memmove(void *dst, const void *src, size_t n);
void *memset(void *s, int c, size_t n);
int   memcmp(const void *s1, const void *s2, size_t n);
void *memchr(const void *s, int c, size_t n);
size_t strlen(const char *s);
char  *strcpy(char *dst, const char *src);
char  *strncpy(char *dst, const char *src, size_t n);
char  *strcat(char *dst, const char *src);
char  *strncat(char *dst, const char *src, size_t n);
int    strcmp(const char *s1, const char *s2);
int    strncmp(const char *s1, const char *s2, size_t n);
char  *strchr(const char *s, int c);
char  *strrchr(const char *s, int c);
char  *strstr(const char *haystack, const char *needle);
char  *strtok(char *str, const char *delim);
char  *strtok_r(char *str, const char *delim, char **saveptr);
size_t strspn(const char *s, const char *accept);
size_t strcspn(const char *s, const char *reject);
char  *strerror(int errnum);
size_t strnlen(const char *s, size_t maxlen);
#endif
`,
	"stdio.h": `
/* gaston built-in <stdio.h> */
#ifndef _STDIO_H
#define _STDIO_H
typedef unsigned long size_t;
typedef struct _IO_FILE FILE;
extern FILE *stdin;
extern FILE *stdout;
extern FILE *stderr;
#define EOF (-1)
int printf(const char *fmt, ...);
int fprintf(FILE *stream, const char *fmt, ...);
int sprintf(char *buf, const char *fmt, ...);
int snprintf(char *buf, size_t n, const char *fmt, ...);
int vprintf(const char *fmt, void *ap);
int vfprintf(FILE *stream, const char *fmt, void *ap);
int vsnprintf(char *buf, size_t n, const char *fmt, void *ap);
int puts(const char *s);
int fputs(const char *s, FILE *stream);
int fputc(int c, FILE *stream);
int putchar(int c);
int fflush(FILE *stream);
FILE *fopen(const char *path, const char *mode);
int fclose(FILE *f);
size_t fread(void *buf, size_t size, size_t n, FILE *f);
size_t fwrite(const void *buf, size_t size, size_t n, FILE *f);
#endif
`,
	"stdlib.h": `
/* gaston built-in <stdlib.h> */
#ifndef _STDLIB_H
#define _STDLIB_H
typedef unsigned long size_t;
void *malloc(size_t size);
void *calloc(size_t nmemb, size_t size);
void *realloc(void *ptr, size_t size);
void  free(void *ptr);
void  exit(int status);
void  abort(void);
int   abs(int x);
long  labs(long x);
long  strtol(const char *s, char **end, int base);
unsigned long strtoul(const char *s, char **end, int base);
double strtod(const char *s, char **end);
int   atoi(const char *s);
long  atol(const char *s);
double atof(const char *s);
int   rand(void);
void  srand(unsigned int seed);
void *bsearch(const void *key, const void *base, size_t nmemb, size_t size,
              int (*cmp)(const void *, const void *));
void  qsort(void *base, size_t nmemb, size_t size,
            int (*cmp)(const void *, const void *));
#define alloca(n) __builtin_alloca(n)
#define RAND_MAX 2147483647
#define EXIT_SUCCESS 0
#define EXIT_FAILURE 1
#endif
`,
	"alloca.h": `
/* gaston built-in <alloca.h> */
#ifndef _ALLOCA_H
#define _ALLOCA_H
#define alloca(n) __builtin_alloca(n)
#endif
`,
	"unistd.h": `
/* gaston built-in <unistd.h> */
#ifndef _UNISTD_H
#define _UNISTD_H
typedef long ssize_t;
typedef unsigned long size_t;
typedef int  pid_t;
typedef unsigned int uid_t;
typedef unsigned int gid_t;
ssize_t read(int fd, void *buf, size_t count);
ssize_t write(int fd, const void *buf, size_t count);
int     close(int fd);
int     open(const char *path, int flags, ...);
int     chdir(const char *path);
char   *getcwd(char *buf, size_t size);
int     unlink(const char *path);
int     rmdir(const char *path);
int     rename(const char *oldpath, const char *newpath);
int     access(int fd);
int     dup(int oldfd);
int     dup2(int oldfd, int newfd);
int     pipe(int pipefd[2]);
void    _exit(int status);
pid_t   getpid(void);
uid_t   getuid(void);
gid_t   getgid(void);
int     isatty(int fd);
int     usleep(unsigned int usec);
unsigned int sleep(unsigned int seconds);
long    sysconf(int name);
int     ftruncate(int fd, off_t length);
int     truncate(const char *path, off_t length);
ssize_t readlink(const char *path, char *buf, size_t bufsiz);
int     symlink(const char *target, const char *linkpath);
#define STDIN_FILENO  0
#define STDOUT_FILENO 1
#define STDERR_FILENO 2
#define SEEK_SET 0
#define SEEK_CUR 1
#define SEEK_END 2
#define _SC_PAGESIZE 30
off_t lseek(int fd, off_t offset, int whence);
typedef long off_t;
#endif
`,
	"sched.h": `
/* gaston built-in <sched.h> */
#ifndef _SCHED_H
#define _SCHED_H
int sched_yield(void);
#endif
`,
	"errno.h": `
/* gaston built-in <errno.h> */
#ifndef _ERRNO_H
#define _ERRNO_H
extern int errno;
#define EPERM   1
#define ENOENT  2
#define ESRCH   3
#define EINTR   4
#define EIO     5
#define ENXIO   6
#define ENOMEM  12
#define EACCES  13
#define EFAULT  14
#define EBUSY   16
#define EEXIST  17
#define ENODEV  19
#define ENOTDIR 20
#define EISDIR  21
#define EINVAL  22
#define ENFILE  23
#define EMFILE  24
#define ENOSPC  28
#define ESPIPE  29
#define EROFS   30
#define ERANGE  34
#define ENOSYS  38
#define ENOTEMPTY 39
#define ELOOP   40
#define ENODATA 61
#define ENOTSOCK 88
#define ECONNRESET 104
#define ETIMEDOUT 110
#define ECONNREFUSED 111
#define EALREADY 114
#define EINPROGRESS 115
#endif
`,
	"setjmp.h": `
/* gaston built-in <setjmp.h> */
#ifndef _SETJMP_H
#define _SETJMP_H
typedef long jmp_buf[22];
int  setjmp(jmp_buf env);
void longjmp(jmp_buf env, int val);
#endif
`,
	"sys/stat.h": `
/* gaston built-in <sys/stat.h> */
#ifndef _SYS_STAT_H
#define _SYS_STAT_H
typedef unsigned int mode_t;
typedef long off_t;
typedef unsigned long dev_t;
typedef unsigned long ino_t;
typedef unsigned long nlink_t;
typedef long time_t;
struct stat {
    dev_t   st_dev;
    ino_t   st_ino;
    mode_t  st_mode;
    nlink_t st_nlink;
    unsigned int st_uid;
    unsigned int st_gid;
    dev_t   st_rdev;
    off_t   st_size;
    long    st_blksize;
    long    st_blocks;
    time_t  st_atime;
    time_t  st_mtime;
    time_t  st_ctime;
};
#define S_ISREG(m)  (((m) & 0170000) == 0100000)
#define S_ISDIR(m)  (((m) & 0170000) == 0040000)
#define S_ISLNK(m)  (((m) & 0170000) == 0120000)
#define S_IFMT   0170000
#define S_IFREG  0100000
#define S_IFDIR  0040000
#define S_IFLNK  0120000
int stat(const char *path, struct stat *buf);
int lstat(const char *path, struct stat *buf);
int fstat(int fd, struct stat *buf);
int mkdir(const char *path, mode_t mode);
int chmod(const char *path, mode_t mode);
#endif
`,
	"fcntl.h": `
/* gaston built-in <fcntl.h> */
#ifndef _FCNTL_H
#define _FCNTL_H
#define O_RDONLY 0
#define O_WRONLY 1
#define O_RDWR   2
#define O_CREAT  0100
#define O_TRUNC  01000
#define O_APPEND 02000
int open(const char *path, int flags, ...);
#endif
`,
	"math.h": `
/* gaston built-in <math.h> */
#ifndef _MATH_H
#define _MATH_H
double sqrt(double x);
double fabs(double x);
double floor(double x);
double ceil(double x);
double round(double x);
double fmod(double x, double y);
double pow(double x, double y);
double exp(double x);
double log(double x);
double log2(double x);
double log10(double x);
double sin(double x);
double cos(double x);
double tan(double x);
double asin(double x);
double acos(double x);
double atan(double x);
double atan2(double y, double x);
double sinh(double x);
double cosh(double x);
double tanh(double x);
double copysign(double x, double y);
double frexp(double x, int *exp);
double ldexp(double x, int exp);
double modf(double x, double *iptr);
float sqrtf(float x);
float fabsf(float x);
float floorf(float x);
float ceilf(float x);
float roundf(float x);
float fmodf(float x, float y);
float powf(float x, float y);
float sinf(float x);
float cosf(float x);
float tanf(float x);
float copysignf(float x, float y);
#define HUGE_VAL  __builtin_huge_val()
#define HUGE_VALF __builtin_huge_valf()
#define NAN       __builtin_nanf("")
#define INFINITY  __builtin_inff()
#define M_PI      3.14159265358979323846
#define M_E       2.71828182845904523536
#endif
`,
	"time.h": `
/* gaston built-in <time.h> */
#ifndef _TIME_H
#define _TIME_H
typedef long time_t;
typedef long clock_t;
typedef long suseconds_t;
struct timespec { time_t tv_sec; long tv_nsec; };
struct timeval { time_t tv_sec; suseconds_t tv_usec; };
struct tm {
    int tm_sec; int tm_min; int tm_hour;
    int tm_mday; int tm_mon; int tm_year;
    int tm_wday; int tm_yday; int tm_isdst;
};
time_t time(time_t *t);
clock_t clock(void);
double difftime(time_t t1, time_t t0);
struct tm *localtime(const time_t *t);
struct tm *gmtime(const time_t *t);
time_t mktime(struct tm *tm);
int gettimeofday(struct timeval *tv, void *tz);
int clock_gettime(int clk_id, struct timespec *tp);
int nanosleep(const struct timespec *req, struct timespec *rem);
size_t strftime(char *s, size_t max, const char *fmt, const struct tm *tm);
#define CLOCK_REALTIME  0
#define CLOCK_MONOTONIC 1
#endif
`,
	"sys/mman.h": `
/* gaston built-in <sys/mman.h> */
#ifndef _SYS_MMAN_H
#define _SYS_MMAN_H
typedef unsigned long size_t;
typedef long off_t;
#define PROT_NONE  0x0
#define PROT_READ  0x1
#define PROT_WRITE 0x2
#define PROT_EXEC  0x4
#define MAP_SHARED    0x01
#define MAP_PRIVATE   0x02
#define MAP_ANONYMOUS 0x20
#define MAP_FIXED     0x10
#define MAP_FAILED    ((void *)-1)
void *mmap(void *addr, size_t len, int prot, int flags, int fd, off_t offset);
int munmap(void *addr, size_t len);
#endif
`,
	"ctype.h": `
/* gaston built-in <ctype.h> */
#ifndef _CTYPE_H
#define _CTYPE_H
int isalpha(int c);
int isdigit(int c);
int isalnum(int c);
int isspace(int c);
int isupper(int c);
int islower(int c);
int isprint(int c);
int ispunct(int c);
int iscntrl(int c);
int isxdigit(int c);
int toupper(int c);
int tolower(int c);
#endif
`,
	"stdnoreturn.h": `
/* gaston built-in <stdnoreturn.h> */
#ifndef _STDNORETURN_H
#define _STDNORETURN_H
#define noreturn __attribute__((noreturn))
#endif
`,
	"fenv.h": `
/* gaston built-in <fenv.h> — bare-metal stub.
   On bare-metal AArch64, floating-point exception control is rarely used.
   All functions are declared so that picolibc headers parse cleanly;
   actual rounding-mode and exception state changes are no-ops.          */
#ifndef _FENV_H
#define _FENV_H
typedef int fenv_t;
typedef int fexcept_t;
#define FE_DIVBYZERO  0x08
#define FE_INEXACT    0x10
#define FE_INVALID    0x01
#define FE_OVERFLOW   0x04
#define FE_UNDERFLOW  0x02
#define FE_ALL_EXCEPT (FE_DIVBYZERO|FE_INEXACT|FE_INVALID|FE_OVERFLOW|FE_UNDERFLOW)
#define FE_DOWNWARD   0x400
#define FE_TONEAREST  0
#define FE_TOWARDZERO 0xC00
#define FE_UPWARD     0x800
#define FE_DFL_ENV    ((const fenv_t *)0)
int feclearexcept(int excepts);
int feraiseexcept(int excepts);
int fetestexcept(int excepts);
int fegetround(void);
int fesetround(int round);
int fegetenv(fenv_t *envp);
int fesetenv(const fenv_t *envp);
int feholdexcept(fenv_t *envp);
int feupdateenv(const fenv_t *envp);
int fegetexceptflag(fexcept_t *flagp, int excepts);
int fesetexceptflag(const fexcept_t *flagp, int excepts);
#endif
`,
	"signal.h": `
/* gaston built-in <signal.h> */
#ifndef _SIGNAL_H
#define _SIGNAL_H
typedef int sig_atomic_t;
typedef void (*sighandler_t)(int);
typedef unsigned long sigset_t;
struct sigaction {
    void (*sa_handler)(int);
    void (*sa_sigaction)(int, void *, void *);
    sigset_t sa_mask;
    int sa_flags;
    void (*sa_restorer)(void);
};
#define SIG_DFL ((sighandler_t)0)
#define SIG_IGN ((sighandler_t)1)
#define SIG_ERR ((sighandler_t)-1)
#define SIGINT    2
#define SIGTERM  15
#define SIGPIPE  13
#define SA_SIGINFO 4
int sigaction(int signum, const struct sigaction *act, struct sigaction *oldact);
int sigemptyset(sigset_t *set);
int sigfillset(sigset_t *set);
int sigaddset(sigset_t *set, int signum);
sighandler_t signal(int signum, sighandler_t handler);
int raise(int sig);
#endif
`,
	"poll.h": `
/* gaston built-in <poll.h> */
#ifndef _POLL_H
#define _POLL_H
#define POLLIN   0x001
#define POLLOUT  0x004
#define POLLERR  0x008
#define POLLHUP  0x010
#define POLLNVAL 0x020
struct pollfd { int fd; short events; short revents; };
int poll(struct pollfd *fds, unsigned long nfds, int timeout);
#endif
`,
	"dirent.h": `
/* gaston built-in <dirent.h> */
#ifndef _DIRENT_H
#define _DIRENT_H
struct dirent {
    unsigned long d_ino;
    unsigned char d_type;
    char d_name[256];
};
typedef struct _DIR DIR;
DIR *opendir(const char *name);
struct dirent *readdir(DIR *dirp);
int closedir(DIR *dirp);
#define DT_UNKNOWN 0
#define DT_DIR     4
#define DT_REG     8
#endif
`,
	"sys/statvfs.h": `
/* gaston built-in <sys/statvfs.h> */
#ifndef _SYS_STATVFS_H
#define _SYS_STATVFS_H
typedef unsigned long fsblkcnt_t;
typedef unsigned long fsfilcnt_t;
struct statvfs {
    unsigned long f_bsize;
    unsigned long f_frsize;
    fsblkcnt_t f_blocks;
    fsblkcnt_t f_bfree;
    fsblkcnt_t f_bavail;
    fsfilcnt_t f_files;
    fsfilcnt_t f_ffree;
    fsfilcnt_t f_favail;
    unsigned long f_fsid;
    unsigned long f_flag;
    unsigned long f_namemax;
};
int statvfs(const char *path, struct statvfs *buf);
#endif
`,
	"sys/time.h": `
/* gaston built-in <sys/time.h> */
#ifndef _SYS_TIME_H
#define _SYS_TIME_H
#include "time.h"
#endif
`,
	"sys/types.h": `
/* gaston built-in <sys/types.h> */
#ifndef _SYS_TYPES_H
#define _SYS_TYPES_H
typedef long ssize_t;
typedef unsigned long size_t;
typedef long off_t;
typedef int  pid_t;
typedef unsigned int uid_t;
typedef unsigned int gid_t;
typedef unsigned int mode_t;
#endif
`,
}

// ── preprocessor ─────────────────────────────────────────────────────────────

// preprocessor is a C preprocessor. Tokens are read one by one through next:
// from the macro expansions in progress first, then from the innermost file.
type preprocessor struct {
	defines      map[string]*macroDef
	includePaths []string
	noStdInc     bool // -nostdinc: only caller-supplied include paths
	errors       int
	aborted      bool // an error that ends preprocessing was reported
	lineMarkers  bool // emit # LINE "FILE" markers (see enableStrictAsm)

	files      []*ppFile   // the files being read, innermost last
	base       []ppTok     // rest of the current line of the innermost file
	contexts   []ppContext // token lists to read before base, innermost last
	emptyWS    string      // white space left by expansions without tokens
	collecting bool        // reading a macro call: names are not expanded
	seekParen  bool        // looking for the '(' of a macro call
	lines      int         // number of source lines read so far
	marks      []lineMark
}

// defaultLibcDir is the gaston standard library header directory, always
// searched last (after any caller-supplied paths) before the virtual fallback.
const defaultLibcDir = "libc"

// maxIncludeDepth is the deepest nesting of #include, the same as GCC's.
const maxIncludeDepth = 200

// newPreprocessor creates a preprocessor with the given include search paths
// and extra command-line -D defines (each element is "NAME" or "NAME=value").
// The gaston libc directory ("libc") is always appended as the final search
// directory so that #include <stdarg.h>, <stddef.h>, etc. resolve to the
// real header files when running from the cmd/gaston working directory.
func newPreprocessor(includePaths []string, extraDefines []string) *preprocessor {
	return newPreprocessorStdInc(includePaths, extraDefines, false)
}

// newPreprocessorStdInc is newPreprocessor with the -nostdinc switch: when
// noStdInc is set, headers come only from includePaths. Neither the libc
// directory nor the built-in virtual headers are available, so a header the
// caller's tree lacks is an error instead of a gaston stub.
func newPreprocessorStdInc(includePaths []string, extraDefines []string, noStdInc bool) *preprocessor {
	paths := make([]string, len(includePaths), len(includePaths)+1)
	copy(paths, includePaths)
	// Append libc/ only if not already present.
	hasLibc := false
	for _, p := range paths {
		if p == defaultLibcDir {
			hasLibc = true
			break
		}
	}
	if !hasLibc && !noStdInc {
		paths = append(paths, defaultLibcDir)
	}
	pp := &preprocessor{
		defines:      make(map[string]*macroDef),
		includePaths: paths,
		noStdInc:     noStdInc,
	}

	// Install predefined macros matching clang -target aarch64-linux-gnu built-ins.
	// Sections marked [gaston] differ intentionally from clang.
	builtinSrc := `
/* ── compiler identity ──────────────────────────────────────────────── */
#define __GASTON__              1
#define __GNUC__                4
#define __GNUC_MINOR__          2
#define __GNUC_PATCHLEVEL__     1
#define __GNUC_STDC_INLINE__    1
#define __GXX_ABI_VERSION       1002

/* ── standard C ─────────────────────────────────────────────────────── */
#define __STDC__                1
#define __STDC_VERSION__        201710L
#define __STDC_HOSTED__         1
#define __STDC_UTF_16__         1
#define __STDC_UTF_32__         1
#define __NO_INLINE__           1

/* ── target: AArch64 / Linux ─────────────────────────────────────────── */
#define __aarch64__             1
#define __AARCH64EL__           1
#define __ARM_64BIT_STATE       1
#define __ARM_ARCH              8
#define __ARM_ARCH_ISA_A64      1
#define __ARM_ARCH_PROFILE      'A'
#define __ARM_PCS_AAPCS64       1
#define __ARM_SIZEOF_WCHAR_T    4
#define __linux__               1
#define __linux                 1
#define linux                   1
#define __unix__                1
#define __unix                  1
#define unix                    1
#define __gnu_linux__           1
#define __ELF__                 1

/* ── ABI / data model (LP64) ─────────────────────────────────────────── */
#define __LP64__                1
#define _LP64                   1
#define __POINTER_WIDTH__       64
#define __BIGGEST_ALIGNMENT__   16
#define __CHAR_BIT__            8
#define __CHAR_UNSIGNED__       1

/* ── sizeof constants ────────────────────────────────────────────────── */
#define __SIZEOF_POINTER__      8
#define __SIZEOF_PTRDIFF_T__    8
#define __SIZEOF_SIZE_T__       8
#define __SIZEOF_LONG__         8
#define __SIZEOF_INT__          4
#define __SIZEOF_SHORT__        2
#define __SIZEOF_LONG_LONG__    8
#define __SIZEOF_FLOAT__        4
#define __SIZEOF_DOUBLE__       8
#define __SIZEOF_LONG_DOUBLE__  16
#define __SIZEOF_WCHAR_T__      4
#define __SIZEOF_WINT_T__       4
#define __SIZEOF_INT128__       16
#define __INT128_TYPE__         __int128
#define __UINT128_TYPE__        unsigned __int128

/* ── integer type names ──────────────────────────────────────────────── */
#define __INT8_TYPE__           signed char
#define __INT16_TYPE__          short
#define __INT32_TYPE__          int
#define __INT64_TYPE__          long int
#define __UINT8_TYPE__          unsigned char
#define __UINT16_TYPE__         unsigned short
#define __UINT32_TYPE__         unsigned int
#define __UINT64_TYPE__         long unsigned int
#define __INT_FAST8_TYPE__      signed char
#define __INT_FAST16_TYPE__     short
#define __INT_FAST32_TYPE__     int
#define __INT_FAST64_TYPE__     long int
#define __INT_LEAST8_TYPE__     signed char
#define __INT_LEAST16_TYPE__    short
#define __INT_LEAST32_TYPE__    int
#define __INT_LEAST64_TYPE__    long int
#define __UINT_FAST8_TYPE__     unsigned char
#define __UINT_FAST16_TYPE__    unsigned short
#define __UINT_FAST32_TYPE__    unsigned int
#define __UINT_FAST64_TYPE__    long unsigned int
#define __UINT_LEAST8_TYPE__    unsigned char
#define __UINT_LEAST16_TYPE__   unsigned short
#define __UINT_LEAST32_TYPE__   unsigned int
#define __UINT_LEAST64_TYPE__   long unsigned int
#define __INTMAX_TYPE__         long int
#define __UINTMAX_TYPE__        long unsigned int
#define __INTPTR_TYPE__         long int
#define __UINTPTR_TYPE__        long unsigned int
#define __PTRDIFF_TYPE__        long int
#define __SIZE_TYPE__           long unsigned int
#define __WCHAR_TYPE__          unsigned int
#define __WINT_TYPE__           unsigned int
#define __SIG_ATOMIC_TYPE__     int
#define __CHAR16_TYPE__         unsigned short
#define __CHAR32_TYPE__         unsigned int

/* ── integer limits ──────────────────────────────────────────────────── */
#define __SCHAR_MAX__           127
#define __SHRT_MAX__            32767
#define __INT_MAX__             2147483647
#define __LONG_MAX__            9223372036854775807L
#define __LONG_LONG_MAX__       9223372036854775807LL
#define __WCHAR_MAX__           4294967295U
#define __WINT_MAX__            4294967295U
#define __SIZE_MAX__            18446744073709551615UL
#define __PTRDIFF_MAX__         9223372036854775807L
#define __INTMAX_MAX__          9223372036854775807L
#define __UINTMAX_MAX__         18446744073709551615UL
#define __INTPTR_MAX__          9223372036854775807L
#define __UINTPTR_MAX__         18446744073709551615UL
#define __INT8_MAX__            127
#define __INT16_MAX__           32767
#define __INT32_MAX__           2147483647
#define __INT64_MAX__           9223372036854775807L
#define __UINT8_MAX__           255
#define __UINT16_MAX__          65535
#define __UINT32_MAX__          4294967295U
#define __UINT64_MAX__          18446744073709551615UL
#define __INT_FAST8_MAX__       127
#define __INT_FAST16_MAX__      32767
#define __INT_FAST32_MAX__      2147483647
#define __INT_FAST64_MAX__      9223372036854775807L
#define __INT_LEAST8_MAX__      127
#define __INT_LEAST16_MAX__     32767
#define __INT_LEAST32_MAX__     2147483647
#define __INT_LEAST64_MAX__     9223372036854775807L
#define __UINT_FAST8_MAX__      255
#define __UINT_FAST16_MAX__     65535
#define __UINT_FAST32_MAX__     4294967295U
#define __UINT_FAST64_MAX__     18446744073709551615UL
#define __UINT_LEAST8_MAX__     255
#define __UINT_LEAST16_MAX__    65535
#define __UINT_LEAST32_MAX__    4294967295U
#define __UINT_LEAST64_MAX__    18446744073709551615UL
#define __SIG_ATOMIC_MAX__      2147483647
#define __INT_WIDTH__           32
#define __LONG_WIDTH__          64
#define __LLONG_WIDTH__         64
#define __SHRT_WIDTH__          16
#define __BOOL_WIDTH__          1
#define __WCHAR_WIDTH__         32
#define __WINT_WIDTH__          32
#define __SIZE_WIDTH__          64
#define __PTRDIFF_WIDTH__       64
#define __INTMAX_WIDTH__        64
#define __UINTMAX_WIDTH__       64
#define __INTPTR_WIDTH__        64
#define __UINTPTR_WIDTH__       64
#define __INT_FAST8_WIDTH__     8
#define __INT_FAST16_WIDTH__    16
#define __INT_FAST32_WIDTH__    32
#define __INT_FAST64_WIDTH__    64
#define __INT_LEAST8_WIDTH__    8
#define __INT_LEAST16_WIDTH__   16
#define __INT_LEAST32_WIDTH__   32
#define __INT_LEAST64_WIDTH__   64
#define __SIG_ATOMIC_WIDTH__    32

/* ── integer format strings (inttypes.h) ─────────────────────────────── */
#define __INT8_FMTd__           "hhd"
#define __INT8_FMTi__           "hhi"
#define __INT16_FMTd__          "hd"
#define __INT16_FMTi__          "hi"
#define __INT32_FMTd__          "d"
#define __INT32_FMTi__          "i"
#define __INT64_FMTd__          "ld"
#define __INT64_FMTi__          "li"
#define __UINT8_FMTo__          "hho"
#define __UINT8_FMTu__          "hhu"
#define __UINT8_FMTx__          "hhx"
#define __UINT8_FMTX__          "hhX"
#define __UINT16_FMTo__         "ho"
#define __UINT16_FMTu__         "hu"
#define __UINT16_FMTx__         "hx"
#define __UINT16_FMTX__         "hX"
#define __UINT32_FMTo__         "o"
#define __UINT32_FMTu__         "u"
#define __UINT32_FMTx__         "x"
#define __UINT32_FMTX__         "X"
#define __UINT64_FMTo__         "lo"
#define __UINT64_FMTu__         "lu"
#define __UINT64_FMTx__         "lx"
#define __UINT64_FMTX__         "lX"
#define __INT_FAST8_FMTd__      "hhd"
#define __INT_FAST8_FMTi__      "hhi"
#define __INT_FAST16_FMTd__     "hd"
#define __INT_FAST16_FMTi__     "hi"
#define __INT_FAST32_FMTd__     "d"
#define __INT_FAST32_FMTi__     "i"
#define __INT_FAST64_FMTd__     "ld"
#define __INT_FAST64_FMTi__     "li"
#define __INT_LEAST8_FMTd__     "hhd"
#define __INT_LEAST8_FMTi__     "hhi"
#define __INT_LEAST16_FMTd__    "hd"
#define __INT_LEAST16_FMTi__    "hi"
#define __INT_LEAST32_FMTd__    "d"
#define __INT_LEAST32_FMTi__    "i"
#define __INT_LEAST64_FMTd__    "ld"
#define __INT_LEAST64_FMTi__    "li"
#define __UINT_FAST8_FMTo__     "hho"
#define __UINT_FAST8_FMTu__     "hhu"
#define __UINT_FAST8_FMTx__     "hhx"
#define __UINT_FAST8_FMTX__     "hhX"
#define __UINT_FAST16_FMTo__    "ho"
#define __UINT_FAST16_FMTu__    "hu"
#define __UINT_FAST16_FMTx__    "hx"
#define __UINT_FAST16_FMTX__    "hX"
#define __UINT_FAST32_FMTo__    "o"
#define __UINT_FAST32_FMTu__    "u"
#define __UINT_FAST32_FMTx__    "x"
#define __UINT_FAST32_FMTX__    "X"
#define __UINT_FAST64_FMTo__    "lo"
#define __UINT_FAST64_FMTu__    "lu"
#define __UINT_FAST64_FMTx__    "lx"
#define __UINT_FAST64_FMTX__    "lX"
#define __UINT_LEAST8_FMTo__    "hho"
#define __UINT_LEAST8_FMTu__    "hhu"
#define __UINT_LEAST8_FMTx__    "hhx"
#define __UINT_LEAST8_FMTX__    "hhX"
#define __UINT_LEAST16_FMTo__   "ho"
#define __UINT_LEAST16_FMTu__   "hu"
#define __UINT_LEAST16_FMTx__   "hx"
#define __UINT_LEAST16_FMTX__   "hX"
#define __UINT_LEAST32_FMTo__   "o"
#define __UINT_LEAST32_FMTu__   "u"
#define __UINT_LEAST32_FMTx__   "x"
#define __UINT_LEAST32_FMTX__   "X"
#define __UINT_LEAST64_FMTo__   "lo"
#define __UINT_LEAST64_FMTu__   "lu"
#define __UINT_LEAST64_FMTx__   "lx"
#define __UINT_LEAST64_FMTX__   "lX"
#define __INTMAX_FMTd__         "ld"
#define __INTMAX_FMTi__         "li"
#define __UINTMAX_FMTo__        "lo"
#define __UINTMAX_FMTu__        "lu"
#define __UINTMAX_FMTx__        "lx"
#define __UINTMAX_FMTX__        "lX"
#define __INTPTR_FMTd__         "ld"
#define __INTPTR_FMTi__         "li"
#define __UINTPTR_FMTo__        "lo"
#define __UINTPTR_FMTu__        "lu"
#define __UINTPTR_FMTx__        "lx"
#define __UINTPTR_FMTX__        "lX"
#define __PTRDIFF_FMTd__        "ld"
#define __PTRDIFF_FMTi__        "li"
#define __SIZE_FMTo__           "lo"
#define __SIZE_FMTu__           "lu"
#define __SIZE_FMTx__           "lx"
#define __SIZE_FMTX__           "lX"
#define __INTMAX_C_SUFFIX__     L
#define __UINTMAX_C_SUFFIX__    UL
#define __INT64_C_SUFFIX__      L
#define __UINT32_C_SUFFIX__     U
#define __UINT64_C_SUFFIX__     UL

/* ── integer literal constructor macros ──────────────────────────────── */
#define __INT8_C(c)     c
#define __INT16_C(c)    c
#define __INT32_C(c)    c
#define __INT64_C(c)    c##L
#define __UINT8_C(c)    c
#define __UINT16_C(c)   c
#define __UINT32_C(c)   c##U
#define __UINT64_C(c)   c##UL
#define __INTMAX_C(c)   c##L
#define __UINTMAX_C(c)  c##UL

/* ── float constants ─────────────────────────────────────────────────── */
#define __FLT_RADIX__           2
#define __FLT_MANT_DIG__        24
#define __FLT_DIG__             6
#define __FLT_MIN_EXP__         (-125)
#define __FLT_MAX_EXP__         128
#define __FLT_MIN_10_EXP__      (-37)
#define __FLT_MAX_10_EXP__      38
#define __FLT_MAX__             3.40282347e+38F
#define __FLT_MIN__             1.17549435e-38F
#define __FLT_EPSILON__         1.19209290e-7F
#define __FLT_DENORM_MIN__      1.40129846e-45F
#define __FLT_HAS_DENORM__      1
#define __FLT_HAS_INFINITY__    1
#define __FLT_HAS_QUIET_NAN__   1
#define __FLT_DECIMAL_DIG__     9
#define __DBL_MANT_DIG__        53
#define __DBL_DIG__             15
#define __DBL_MIN_EXP__         (-1021)
#define __DBL_MAX_EXP__         1024
#define __DBL_MIN_10_EXP__      (-307)
#define __DBL_MAX_10_EXP__      308
#define __DBL_MAX__             1.7976931348623157e+308
#define __DBL_MIN__             2.2250738585072014e-308
#define __DBL_EPSILON__         2.2204460492503131e-16
#define __DBL_DENORM_MIN__      4.9406564584124654e-324
#define __DBL_HAS_DENORM__      1
#define __DBL_HAS_INFINITY__    1
#define __DBL_HAS_QUIET_NAN__   1
#define __DBL_DECIMAL_DIG__     17
/* long double is 128-bit quad (AArch64 binary128); arithmetic uses low 64 bits as double */
#define __LDBL_MANT_DIG__       113
#define __LDBL_DIG__            33
#define __LDBL_MIN_EXP__        (-16381)
#define __LDBL_MAX_EXP__        16384
#define __LDBL_MIN_10_EXP__     (-4931)
#define __LDBL_MAX_10_EXP__     4932
#define __LDBL_MAX__            1.18973149535723176508575932662800702e+4932L
#define __LDBL_MIN__            3.36210314311209350626267781732175260e-4932L
#define __LDBL_EPSILON__        1.92592994438723585305597794258492732e-34L
#define __LDBL_DENORM_MIN__     6.47517511943802511092443895822764655e-4966L
#define __LDBL_HAS_DENORM__     1
#define __LDBL_HAS_INFINITY__   1
#define __LDBL_HAS_QUIET_NAN__  1
#define __LDBL_DECIMAL_DIG__    36
#define __DECIMAL_DIG__         17
#define __FP_FAST_FMA           1
#define __FP_FAST_FMAF          1
#define __FINITE_MATH_ONLY__    0

/* ── endianness ──────────────────────────────────────────────────────── */
#define __ORDER_LITTLE_ENDIAN__ 1234
#define __ORDER_BIG_ENDIAN__    4321
#define __ORDER_PDP_ENDIAN__    3412
#define __BYTE_ORDER__          __ORDER_LITTLE_ENDIAN__
#define __LITTLE_ENDIAN__       1

/* ── GCC atomic lock-free guarantees ────────────────────────────────── */
#define __GCC_ATOMIC_BOOL_LOCK_FREE      2
#define __GCC_ATOMIC_CHAR_LOCK_FREE      2
#define __GCC_ATOMIC_CHAR16_T_LOCK_FREE  2
#define __GCC_ATOMIC_CHAR32_T_LOCK_FREE  2
#define __GCC_ATOMIC_SHORT_LOCK_FREE     2
#define __GCC_ATOMIC_INT_LOCK_FREE       2
#define __GCC_ATOMIC_LONG_LOCK_FREE      2
#define __GCC_ATOMIC_LLONG_LOCK_FREE     2
#define __GCC_ATOMIC_POINTER_LOCK_FREE   2
#define __GCC_ATOMIC_WCHAR_T_LOCK_FREE   2
#define __GCC_ATOMIC_TEST_AND_SET_TRUEVAL 1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_1  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_2  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_4  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_8  1
#define __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16 1
#define __ATOMIC_RELAXED        0
#define __ATOMIC_CONSUME        1
#define __ATOMIC_ACQUIRE        2
#define __ATOMIC_RELEASE        3
#define __ATOMIC_ACQ_REL        4
#define __ATOMIC_SEQ_CST        5

/* ── NULL / misc ─────────────────────────────────────────────────────── */
#define NULL                    0
#define __USER_LABEL_PREFIX__

/* ── Neutralise GCC-specific declaration attributes / extensions ─────── */
/* __attribute__((...)) is parsed directly by the lexer; only the         */
/* lesser-known single-underscore variant needs a macro fallback.         */
#define _ATTRIBUTE(x)
#define __asm__(...)
#define __asm(...)
#define __volatile__(...)
#define __noinline

/* ── Complex / imaginary types not supported ─────────────────────────── */
/* C11 §6.10.8.3: define these to signal no complex/imaginary support.   */
/* picolibc's build system probes for _Complex; a missing probe causes it */
/* to skip libm/complex/ entirely. We also provide a stub complex.h.     */
#define __STDC_NO_COMPLEX__   1
#define __STDC_NO_IMAGINARY__ 1

/* ── GCC branch-prediction hint ─────────────────────────────────────── */
/* Expand to the condition itself; the hint is discarded.                 */
#define __builtin_expect(x, hint) (x)

/* ── GCC NaN / Inf constructors ─────────────────────────────────────── */
/* 0.0/0.0 produces a quiet NaN at runtime on IEEE 754 hardware.         */
/* 1.0/0.0 produces +Inf.                                                */
#define __builtin_nanf(s)     (0.0f/0.0f)
#define __builtin_nan(s)      (0.0/0.0)
#define __builtin_nanl(s)     (0.0/0.0)
#define __builtin_nansf(s)    (0.0f/0.0f)
#define __builtin_inff()      (1.0f/0.0f)
#define __builtin_inf()       (1.0/0.0)
#define __builtin_huge_valf() (1.0f/0.0f)
#define __builtin_huge_val()  (1.0/0.0)
#define __builtin_huge_vall() (1.0/0.0)

/* ── long double builtins: arithmetic uses double path (low 64 bits) ── */
#define __builtin_copysignl(x,y)  __builtin_copysign((double)(x),(double)(y))
#define __builtin_isnanl(x)       __builtin_isnan((double)(x))
#define __builtin_isinfl(x)       __builtin_isinf((double)(x))
#define __builtin_finitel(x)      (!__builtin_isnan((double)(x)) && !__builtin_isinf((double)(x)))
#define __builtin_issignalingl(x) 0

/* ── GCC signbit ─────────────────────────────────────────────────────── */
/* copysign(1.0, x) < 0 iff sign bit is set (handles -0.0 correctly).   */
#define __builtin_signbit(x)  (__builtin_copysign(1.0,(double)(x)) < 0.0)
#define __builtin_signbitf(x) (__builtin_copysign(1.0,(double)(x)) < 0.0)
#define __builtin_signbitl(x) (__builtin_copysign(1.0,(double)(x)) < 0.0)

/* ── GCC floating-point classification predicates ───────────────────── */
/* DBL_MIN = 2.2250738585072014e-308 is the smallest normal double.      */
#define __builtin_isfinite(x) (!__builtin_isnan(x) && !__builtin_isinf(x))
#define __builtin_iszero(x)   ((x) == 0.0)
#define __builtin_issubnormal(x) \
    (!__builtin_iszero(x) && __builtin_isfinite(x) && \
     __builtin_copysign((double)(x),1.0) < 2.2250738585072014e-308)
#define __builtin_isnormal(x) \
    (__builtin_isfinite(x) && !__builtin_iszero(x) && \
     __builtin_copysign((double)(x),1.0) >= 2.2250738585072014e-308)
#define __builtin_isinf_sign(x) \
    (__builtin_isinf(x) ? (__builtin_signbit(x) ? -1 : 1) : 0)
#define __builtin_fpclassify(nan_,inf_,norm_,sub_,zero_,x) \
    (__builtin_isnan(x) ? (nan_) : \
     __builtin_isinf(x) ? (inf_) : \
     __builtin_iszero(x) ? (zero_) : \
     __builtin_isnormal(x) ? (norm_) : (sub_))

/* ── GCC floating-point comparison predicates ────────────────────────── */
#define __builtin_isless(x,y)         ((x) < (y))
#define __builtin_isgreater(x,y)      ((x) > (y))
#define __builtin_islessequal(x,y)    ((x) <= (y))
#define __builtin_isgreaterequal(x,y) ((x) >= (y))
#define __builtin_islessgreater(x,y)  ((x) < (y) || (x) > (y))
#define __builtin_isunordered(x,y)    ((x) != (x) || (y) != (y))
#define __builtin_offsetof(type,member) ((size_t)(&((type*)0)->member))

/* ── GCC object/bounds-checking builtins — always return unknown ─────── */
#define __builtin_object_size(p,t)         ((long)-1)
#define __builtin_dynamic_object_size(p,t) ((long)-1)

/* ── Suppress picolibc's #include_next <limits.h> ─────────────────────── */
/* picolibc/limits.h ends with:
     #if defined __GNUC__ && !defined _GCC_LIMITS_H_
     # include_next <limits.h>
     #endif
   gaston does not support include_next. Predefine _GCC_LIMITS_H_ so that
   block is skipped. picolibc's own _LIBC_LIMITS_H_ guard is left alone so
   the file processes normally (defining MB_LEN_MAX, NL_ARGMAX, etc.).
   We also predefine the GCC built-in limit macros that the include_next
   normally supplies (from GCC's compiler-specific limits.h): */
#define _GCC_LIMITS_H_  1
/* char limits (AArch64 Linux: plain char is unsigned) */
#define CHAR_BIT    8
#define SCHAR_MIN   (-128)
#define SCHAR_MAX   127
#define UCHAR_MAX   255
#define CHAR_MIN    0
#define CHAR_MAX    255
/* short limits */
#define SHRT_MIN    (-32767-1)
#define SHRT_MAX    32767
#define USHRT_MAX   65535
/* int limits */
#define INT_MIN     (-2147483647-1)
#define INT_MAX     2147483647
#define UINT_MAX    4294967295U
/* long limits (AArch64 LP64: long = 64-bit) */
#define LONG_MIN    (-9223372036854775807L-1)
#define LONG_MAX    9223372036854775807L
#define ULONG_MAX   18446744073709551615UL
/* long long limits */
#define LLONG_MIN   (-9223372036854775807LL-1)
#define LLONG_MAX   9223372036854775807LL
#define ULLONG_MAX  18446744073709551615ULL
/* MB_LEN_MAX — max bytes in a multibyte char; 1 for single-byte embedded */
#define MB_LEN_MAX  1

/* GCC/C99 predefined identifiers — approximate as empty string literals */
#define __FUNCTION__ ""
#define __PRETTY_FUNCTION__ ""
#define __func__ ""

/* ── picolibc legacy naming compatibility ────────────────────────────── */
/* Both _HAVE_* (original picolibc) and __HAVE_* (patched rename) forms   */
#define _HAVE_LONG_DOUBLE_MATH          1
#define __HAVE_LONG_DOUBLE_MATH         1
#define _HAVE_BUILTIN_COPYSIGNL         1
#define __HAVE_BUILTIN_COPYSIGNL        1
#define _HAVE_FAST_FMA                  1
#define __HAVE_FAST_FMA                 1
#define _HAVE_ATTRIBUTE_NOINLINE        1
#define __HAVE_ATTRIBUTE_NOINLINE       1
#define _HAVE_BUILTIN_EXPECT            1
#define __HAVE_BUILTIN_EXPECT           1
#define NOINLINE                        __noinline
#define PICOLIBC_FLOAT64_NOEXCEPT       1
#define PICOLIBC_FLOAT_NOEXCEPT         1
#define PICOLIBC_LONG_DOUBLE_NOEXCEPT   1
#define __PICOLIBC_FALLTHROUGH          /* fallthrough */
#define FALLTHROUGH                     /* fallthrough */
#define __GNUCLIKE_PRAGMA_DIAGNOSTIC    1
`
	pp.defines["__LINE__"] = &macroDef{dynamic: func(_ *preprocessor, at ppTok) ppTok {
		return ppTok{kind: ppNumber, text: strconv.Itoa(at.line)}
	}}
	pp.defines["__FILE__"] = &macroDef{dynamic: func(p *preprocessor, _ ppTok) ppTok {
		return ppTok{kind: ppString, text: `"` + escapeString(p.files[len(p.files)-1].name) + `"`}
	}}
	pp.process(longDoubleMacros(builtinSrc), "<builtin>")

	// Apply -D NAME or -D NAME=value defines from the command line.
	for _, d := range extraDefines {
		var defSrc string
		if idx := strings.IndexByte(d, '='); idx >= 0 {
			defSrc = "#define " + d[:idx] + " " + d[idx+1:] + "\n"
		} else {
			defSrc = "#define " + d + " 1\n"
		}
		pp.process(defSrc, "<cmdline>")
	}

	return pp
}

// enableStrictAsm makes inline asm survive to the lexer, which rejects it when
// lexer.strictAsm is set. By default the builtin __asm__, __asm and __volatile__
// macros erase it here, before the lexer can see it. The output also gets GCC
// style line markers so that the error names the header the asm came from. Both
// halves are needed: a strict lexer alone never sees the erased asm.
func (p *preprocessor) enableStrictAsm() {
	for _, name := range []string{"__asm__", "__asm", "__volatile__"} {
		delete(p.defines, name)
	}
	p.lineMarkers = true
}

// Preprocess runs the preprocessor on src (source file name file) and returns
// the expanded text, ready for lexing.
func (p *preprocessor) Preprocess(src, file string) (string, error) {
	out := p.process(src, file)
	if p.errors > 0 {
		return "", fmt.Errorf("preprocessor: %d error(s)", p.errors)
	}
	return out, nil
}

func (p *preprocessor) errorf(file string, line int, format string, args ...any) {
	if line > 0 {
		fmt.Fprintf(os.Stderr, "%s:%d: %s\n", file, line, fmt.Sprintf(format, args...))
	} else {
		fmt.Fprintf(os.Stderr, "%s: %s\n", file, fmt.Sprintf(format, args...))
	}
	p.errors++
}

// errorAt reports an error at a line of the file being read.
func (p *preprocessor) errorAt(line int, format string, args ...any) {
	p.errorf(p.files[len(p.files)-1].name, line, format, args...)
}

// ── output ───────────────────────────────────────────────────────────────────

// lineMark is a line marker waiting for its place in the output.
type lineMark struct {
	outLine int
	text    string
}

// process expands one source text and everything it includes. Tokens keep the
// line they had in the source, as the lexer counts newlines to number lines.
func (p *preprocessor) process(src, file string) string {
	p.lines, p.marks = 0, nil
	p.pushFile(src, file)
	var out strings.Builder
	written := 0
	var prev ppTok
	advance := func(line int) {
		for {
			for len(p.marks) > 0 && p.marks[0].outLine <= min(written, line) {
				out.WriteString(p.marks[0].text)
				p.marks = p.marks[1:]
				prev = ppTok{}
			}
			if written >= line {
				return
			}
			out.WriteByte('\n')
			prev = ppTok{}
			written++
		}
	}
	for {
		t := p.next()
		if t.kind == ppEOF {
			break
		}
		advance(t.outLine)
		out.WriteString(t.ws)
		if t.ws == "" && needSpace(prev, t) {
			out.WriteByte(' ')
		}
		if plain, ok := digraphs[t.text]; ok {
			t.text = plain
		}
		out.WriteString(t.text)
		prev = t
	}
	advance(p.lines)
	return out.String()
}

// digraphs maps the alternative punctuators (C11 6.4.6p3) to the usual ones,
// the only spelling the lexer knows.
var digraphs = map[string]string{
	"<:": "[", ":>": "]", "<%": "{", "%>": "}", "%:": "#", "%:%:": "##",
}

// needSpace reports whether two tokens written next to each other would be read
// back as something else.
func needSpace(a, b ppTok) bool {
	if a.kind == ppEOF {
		return false
	}
	if a.is("/") && (b.text[0] == '/' || b.text[0] == '*') || a.is(".") && b.text[0] == '.' {
		return true // a comment, or part of "..."
	}
	_, end := scanPPToken(a.text+b.text, 0)
	return end != len(a.text)
}

// ── files and lines (translation phases 1 to 3) ──────────────────────────────

// pushFile starts reading a file. The current one goes on at its end.
func (p *preprocessor) pushFile(src, name string) {
	f := &ppFile{name: name, line: 1, conds: []condFrame{{active: true}}}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if len(src) > 0 && src[len(src)-1] != '\n' {
		src += "\n"
	}
	// Remove line splices. GCC allows white space after the backslash.
	var text strings.Builder
	for {
		nl := strings.IndexByte(src, '\n')
		if nl < 0 {
			break
		}
		line := strings.TrimRight(src[:nl], " \t\f\v")
		if strings.HasSuffix(line, "\\") {
			text.WriteString(line[:len(line)-1])
			f.splices = append(f.splices, text.Len())
		} else {
			text.WriteString(src[:nl+1])
		}
		src = src[nl+1:]
	}
	f.src = text.String()
	p.files = append(p.files, f)
	p.mark(f)
}

// mark notes that the next line of the output is the next line of f.
func (p *preprocessor) mark(f *ppFile) {
	if p.lineMarkers {
		p.marks = append(p.marks, lineMark{p.lines, fmt.Sprintf("\n# %d %q\n", f.line, f.name)})
	}
}

// popFile leaves a file at its end.
func (p *preprocessor) popFile() {
	f := p.files[len(p.files)-1]
	if len(f.conds) > 1 && !p.aborted {
		p.errorf(f.name, 0, "unterminated #ifdef/#ifndef (missing #endif)")
	}
	p.files = p.files[:len(p.files)-1]
	if len(p.files) > 0 {
		p.mark(p.files[len(p.files)-1])
	}
}

// readLine returns the tokens of the next logical line of f: line splices are
// gone and a comment is white space, even if it spans lines.
func (p *preprocessor) readLine(f *ppFile) []ppTok {
	var toks []ppTok
	src, i := f.src, f.pos
	first := f.line
	ws := i // start of the white space before the next token
	comment := false
	countSplices := func() {
		for len(f.splices) > 0 && f.splices[0] <= i {
			f.splices = f.splices[1:]
			f.line++
		}
	}
	for i < len(src) && src[i] != '\n' {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\f' || c == '\v' || c == '\r':
			i++
			continue
		case strings.HasPrefix(src[i:], "//"):
			i += strings.IndexByte(src[i:], '\n')
			continue
		case strings.HasPrefix(src[i:], "/*"):
			comment = true
			countSplices()
			start := f.line
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				p.errorf(f.name, start, "unterminated comment")
				end = len(src) - i - 3 // keep the last newline
				f.line += strings.Count(src[i:i+2+end], "\n")
				i += 2 + end
				continue
			}
			end += i + 4
			f.line += strings.Count(src[i:end], "\n")
			i = end
			continue
		}
		countSplices()
		kind, end := ppOther, 0
		if headerNameNext(toks) {
			end = scanHeaderName(src, i)
		}
		if end > 0 {
			kind = ppHeader
		} else {
			kind, end = scanPPToken(src, i)
		}
		t := ppTok{kind: kind, text: src[i:end], ws: src[ws:i], line: f.line, outLine: p.lines + f.line - first}
		if comment {
			t.ws = " "
		}
		toks = append(toks, t)
		i, ws, comment = end, end, false
	}
	countSplices()
	if i < len(src) {
		i++
	}
	f.line++
	f.pos = i
	p.lines += f.line - first
	return toks
}

// headerNameNext reports whether a header name (C11 6.4.7) can follow toks at
// the start of a line.
func headerNameNext(toks []ppTok) bool {
	return len(toks) == 2 && isHash(toks[0]) && (toks[1].text == "include" || toks[1].text == "include_next")
}

func isHash(t ppTok) bool { return t.is("#") || t.is("%:") }

// scanHeaderName returns the end of the header name at s[i:], or 0 if none is
// there. A backslash has no special meaning in it.
func scanHeaderName(s string, i int) int {
	closer := byte('"')
	if s[i] == '<' {
		closer = '>'
	} else if s[i] != '"' {
		return 0
	}
	for j := i + 1; j < len(s) && s[j] != '\n'; j++ {
		if s[j] == closer {
			return j + 1
		}
	}
	return 0
}

// punctuators lists the punctuators of more than one character, longest first.
var punctuators = []string{
	"%:%:", "...", "<<=", ">>=",
	"->", "++", "--", "<<", ">>", "<=", ">=", "==", "!=", "&&", "||",
	"*=", "/=", "%=", "+=", "-=", "&=", "^=", "|=", "##",
	"<:", ":>", "<%", "%>", "%:",
}

// scanPPToken returns the kind and end of the preprocessing token at s[i:],
// which must not start with white space or a comment.
func scanPPToken(s string, i int) (ppKind, int) {
	c := s[i]
	next := func(j int) byte {
		if j < len(s) {
			return s[j]
		}
		return 0
	}
	// A string literal or character constant, with its encoding prefix.
	q := i
	switch {
	case strings.HasPrefix(s[i:], `u8"`):
		q = i + 2
	case (c == 'L' || c == 'u' || c == 'U') && (next(i+1) == '"' || next(i+1) == '\''):
		q = i + 1
	}
	if quote := s[q]; quote == '"' || quote == '\'' {
		for j := q + 1; j < len(s) && s[j] != '\n'; j++ {
			if s[j] == '\\' {
				j++
			} else if s[j] == quote {
				if quote == '"' {
					return ppString, j + 1
				}
				return ppChar, j + 1
			}
		}
		// Not closed: like GCC, leave the rest of the line alone.
		if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
			return ppOther, i + nl
		}
		return ppOther, len(s)
	}

	identChar := func(b byte) bool { return isLetter(b) || isDigit(b) || b == '$' || b >= 0x80 }
	j := i + 1
	switch {
	case isDigit(c) || c == '.' && isDigit(next(i+1)):
		for j < len(s) {
			if (s[j] == '+' || s[j] == '-') && strings.IndexByte("eEpP", s[j-1]) >= 0 || s[j] == '.' || identChar(s[j]) {
				j++
				continue
			}
			break
		}
		return ppNumber, j
	case identChar(c):
		for j < len(s) && identChar(s[j]) {
			j++
		}
		return ppIdent, j
	}
	for _, op := range punctuators {
		if strings.HasPrefix(s[i:], op) {
			return ppPunct, i + len(op)
		}
	}
	if strings.IndexByte("[](){}.&*+-~!/%<>^|?:;=,#", c) >= 0 {
		return ppPunct, j
	}
	return ppOther, j
}

// ── token stream (translation phase 4) ───────────────────────────────────────

// next returns the next token after macro expansion.
func (p *preprocessor) next() ppTok {
	for {
		t := p.nextRaw()
		if t.kind == ppEOF {
			return t
		}
		t.ws = p.emptyWS + t.ws
		p.emptyWS = ""
		if t.kind != ppIdent || t.noExpand {
			return t
		}
		def := p.defines[t.text]
		if def == nil {
			return t
		}
		if def.disabled {
			t.noExpand = true
			return t
		}
		if p.collecting || !p.expand(def, t) {
			return t
		}
	}
}

// nextRaw returns the next token without expanding it.
func (p *preprocessor) nextRaw() ppTok {
	for len(p.contexts) > 0 {
		c := &p.contexts[len(p.contexts)-1]
		if c.pos < len(c.toks) {
			c.pos++
			return c.toks[c.pos-1]
		}
		if c.stop {
			return ppTok{kind: ppEOF}
		}
		if c.macro != nil {
			c.macro.disabled = false
		}
		p.contexts = p.contexts[:len(p.contexts)-1]
	}
	return p.baseToken()
}

// baseToken returns the next token of the source files, and executes the
// directives in between.
func (p *preprocessor) baseToken() ppTok {
	for {
		if len(p.base) > 0 {
			t := p.base[0]
			p.base = p.base[1:]
			return t
		}
		if p.aborted {
			p.files = nil
		}
		if len(p.files) == 0 {
			return ppTok{kind: ppEOF}
		}
		f := p.files[len(p.files)-1]
		toks := f.lookedAt
		f.lookedAt = nil
		if toks == nil {
			if f.pos >= len(f.src) {
				if p.collecting {
					return ppTok{kind: ppEOF} // no macro call goes past the end of a file
				}
				p.popFile()
				continue
			}
			toks = p.readLine(f)
		}
		if len(toks) == 0 {
			continue
		}
		if isHash(toks[0]) {
			// A directive after a macro name shows that no argument list
			// follows. It must take effect after the name.
			if p.seekParen {
				f.lookedAt = toks
				return ppTok{kind: ppEOF}
			}
			p.directive(f, toks[1:], toks[0].line)
			continue
		}
		if !f.conds[len(f.conds)-1].active {
			continue
		}
		if toks[0].ws == "" && p.collecting {
			toks[0].ws = " " // the line end
		}
		p.base = toks
	}
}

// pushTokens makes toks the next tokens to be read.
func (p *preprocessor) pushTokens(toks []ppTok, macro *macroDef) {
	if macro != nil {
		macro.disabled = true
	}
	p.contexts = append(p.contexts, ppContext{toks: toks, macro: macro})
}

// expandList returns the complete macro expansion of a list of tokens on its own.
func (p *preprocessor) expandList(toks []ppTok) []ppTok {
	saved := p.emptyWS
	collecting, seekParen := p.collecting, p.seekParen
	p.emptyWS, p.collecting, p.seekParen = "", false, false
	p.contexts = append(p.contexts, ppContext{toks: toks, stop: true})
	var out []ppTok
	for {
		t := p.next()
		if t.kind == ppEOF {
			break
		}
		out = append(out, t)
	}
	p.contexts = p.contexts[:len(p.contexts)-1]
	p.emptyWS, p.collecting, p.seekParen = saved, collecting, seekParen
	return out
}

// expand replaces the macro call that starts with name. It returns false if
// name is not a call: a function-like macro that no '(' follows.
func (p *preprocessor) expand(def *macroDef, name ppTok) bool {
	if def.dynamic != nil {
		t := def.dynamic(p, name)
		t.ws, t.line, t.outLine = name.ws, name.line, name.outLine
		p.pushTokens([]ppTok{t}, nil)
		return true
	}
	var args [][]ppTok
	if def.params != nil {
		p.collecting, p.seekParen = true, true
		t := p.next()
		p.seekParen = false
		if !t.is("(") {
			p.collecting = false
			if t.kind != ppEOF {
				p.pushTokens([]ppTok{t}, nil)
			}
			return false
		}
		var ok bool
		args, ok = p.collectArgs(def, name)
		p.collecting = false
		if !ok {
			return false
		}
	}
	toks := p.substitute(def, name, args)
	if len(toks) == 0 {
		p.emptyWS += name.ws
		return true
	}
	toks[0].ws = name.ws
	p.pushTokens(toks, def)
	return true
}

// collectArgs reads the arguments of a call of def up to the closing ')'.
// Missing variable arguments are a nil element.
func (p *preprocessor) collectArgs(def *macroDef, name ppTok) ([][]ppTok, bool) {
	args := [][]ppTok{{}}
	for depth := 0; ; {
		t := p.next()
		last := len(args) - 1
		switch {
		case t.kind == ppEOF:
			if !p.aborted {
				p.errorAt(name.line, "unterminated argument list invoking macro %q", name.text)
			}
			return nil, false
		case t.is("("):
			depth++
		case t.is(")"):
			if depth == 0 {
				return p.checkArgs(def, name, args)
			}
			depth--
		case t.is(",") && depth == 0 && !(def.variadic && len(args) == len(def.params)):
			args = append(args, []ppTok{})
			continue
		}
		args[last] = append(args[last], t)
	}
}

// checkArgs compares the number of arguments with the number of parameters.
func (p *preprocessor) checkArgs(def *macroDef, name ppTok, args [][]ppTok) ([][]ppTok, bool) {
	want := len(def.params)
	noTokens := len(args) == 1 && len(args[0]) == 0
	switch {
	case len(args) == want:
		// GCC extension: in M() the only parameter, "...", counts as missing.
		if def.variadic && noTokens {
			args[0] = nil
		}
		return args, true
	case want == 0 && noTokens:
		return nil, true
	case len(args) == want-1 && def.variadic:
		return append(args, nil), true
	case len(args) < want:
		p.errorAt(name.line, "macro %q requires %d arguments, but only %d given", name.text, want, len(args))
	default:
		p.errorAt(name.line, "macro %q passed %d arguments, but takes just %d", name.text, len(args), want)
	}
	return nil, false
}

// substitute returns the replacement list of def with the arguments put in and
// the # and ## operators executed.
func (p *preprocessor) substitute(def *macroDef, name ppTok, args [][]ppTok) []ppTok {
	var out []ppTok
	expanded := make([][]ppTok, len(args)) // filled when first needed
	pasting := false                       // the next token is the right operand of ##
	for _, b := range def.body {
		var seg []ppTok
		switch {
		case b.param < 0:
			t := b.ppTok
			t.line, t.outLine = name.line, name.outLine
			seg = []ppTok{t}
		case b.stringify:
			t := ppTok{kind: ppString, text: stringify(args[b.param]), line: name.line, outLine: name.outLine}
			seg = []ppTok{t}
		case b.paste || pasting: // operands of ## are not expanded
			arg := args[b.param]
			if pasting && out[len(out)-1].is(",") && def.variadic && b.param == len(def.params)-1 {
				// GCC extension: in ", ## __VA_ARGS__" the ## drops the comma
				// if the arguments are missing and otherwise does nothing.
				if arg == nil {
					out[len(out)-1] = ppTok{kind: ppPlacemarker, ws: out[len(out)-1].ws}
				}
				pasting = false
			}
			seg = append(seg, arg...)
		default:
			if expanded[b.param] == nil {
				expanded[b.param] = p.expandList(args[b.param])
			}
			seg = append(seg, expanded[b.param]...)
		}
		if len(seg) == 0 {
			seg = []ppTok{{kind: ppPlacemarker}}
		}
		seg[0].ws = b.ws
		if pasting {
			last := len(out) - 1
			joined := p.paste(out[last], seg[0], name)
			out = append(out[:last], joined...)
			seg = seg[1:]
		}
		out = append(out, seg...)
		pasting = b.paste
	}

	// Drop the placemarkers; the space before one stays.
	n, ws := 0, ""
	for _, t := range out {
		if t.kind == ppPlacemarker {
			ws += t.ws
			continue
		}
		t.ws = ws + t.ws
		ws = ""
		out[n] = t
		n++
	}
	return out[:n]
}

// paste joins the operands of a ## operator (C11 6.10.3.3).
func (p *preprocessor) paste(a, b, name ppTok) []ppTok {
	if a.kind == ppPlacemarker {
		b.ws = a.ws
		return []ppTok{b}
	}
	if b.kind == ppPlacemarker {
		return []ppTok{a}
	}
	kind, end := scanPPToken(a.text+b.text, 0)
	if end != len(a.text)+len(b.text) {
		p.errorAt(name.line, "pasting %q and %q does not give a valid preprocessing token", a.text, b.text)
		return []ppTok{a, b}
	}
	a.kind, a.text, a.noExpand = kind, a.text+b.text, false
	return []ppTok{a}
}

// stringify returns the string literal that # makes of an argument (C11 6.10.3.2).
func stringify(arg []ppTok) string {
	var out strings.Builder
	out.WriteByte('"')
	for i, t := range arg {
		if i > 0 && t.ws != "" {
			out.WriteByte(' ')
		}
		if t.kind == ppString || t.kind == ppChar {
			out.WriteString(escapeString(t.text))
		} else {
			out.WriteString(t.text)
		}
	}
	out.WriteByte('"')
	return out.String()
}

// escapeString puts a backslash before each backslash and double quote.
func escapeString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// spell returns the source text of a list of tokens.
func spell(toks []ppTok) string {
	var out strings.Builder
	for i, t := range toks {
		if i > 0 && t.ws == "" && needSpace(toks[i-1], t) {
			out.WriteByte(' ')
		}
		if i > 0 {
			out.WriteString(t.ws)
		}
		out.WriteString(t.text)
	}
	return out.String()
}

// expandLine expands the macros in one line of text.
func (p *preprocessor) expandLine(line string) string {
	f := &ppFile{src: line + "\n", line: 1}
	lines := p.lines
	toks := p.readLine(f)
	p.lines = lines
	return spell(p.expandList(toks))
}

// ── directives ───────────────────────────────────────────────────────────────

// directive executes the directive whose tokens after the # are toks.
func (p *preprocessor) directive(f *ppFile, toks []ppTok, line int) {
	if len(toks) == 0 {
		return // null directive
	}
	active := f.conds[len(f.conds)-1].active
	dir, rest := toks[0].text, toks[1:]
	switch dir {
	case "ifdef", "ifndef":
		if len(rest) == 0 {
			p.errorAt(line, "#%s: missing identifier", dir)
		} else {
			defined := p.defines[rest[0].text] != nil
			entering := active && ((dir == "ifdef") == defined)
			f.conds = append(f.conds, condFrame{active: entering, done: entering})
		}

	case "else":
		if len(f.conds) <= 1 {
			p.errorAt(line, "#else without #ifdef/#ifndef")
		} else {
			top := &f.conds[len(f.conds)-1]
			parentActive := f.conds[len(f.conds)-2].active
			top.active = parentActive && !top.done
		}

	case "endif":
		if len(f.conds) <= 1 {
			p.errorAt(line, "#endif without #ifdef/#ifndef")
		} else {
			f.conds = f.conds[:len(f.conds)-1]
		}

	case "define":
		if active {
			p.define(rest, line)
		}

	case "undef":
		if active && len(rest) > 0 {
			delete(p.defines, rest[0].text)
		}

	case "if":
		entering := active && p.evalIfExpr(spell(rest), f.name, line) != 0
		f.conds = append(f.conds, condFrame{active: entering, done: entering})

	case "elif":
		if len(f.conds) <= 1 {
			p.errorAt(line, "#elif without #if")
		} else {
			top := &f.conds[len(f.conds)-1]
			parentActive := f.conds[len(f.conds)-2].active
			if parentActive && !top.done {
				top.active = p.evalIfExpr(spell(rest), f.name, line) != 0
				top.done = top.active
			} else {
				top.active = false
			}
		}

	case "include":
		if active {
			p.include(rest, line)
		}

	case "error":
		if active {
			p.errorAt(line, "#error %s", spell(rest))
		}

	case "pragma", "warning":
		// silently ignore

	default:
		// Unknown directives are silently ignored (picolibc compatibility).
	}
}

// define executes #define; toks is the rest of its line.
func (p *preprocessor) define(toks []ppTok, line int) {
	if len(toks) == 0 || toks[0].kind != ppIdent {
		p.errorAt(line, "#define: missing or invalid macro name")
		return
	}
	name := toks[0].text
	toks = toks[1:]
	def := &macroDef{}

	// It is function-like only if no white space stands before the '('.
	if len(toks) > 0 && toks[0].is("(") && toks[0].ws == "" {
		var ok bool
		if toks, ok = p.defineParams(def, name, toks[1:], line); !ok {
			return
		}
	}

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.is("##") || t.is("%:%:") {
			if len(def.body) == 0 || i == len(toks)-1 {
				p.errorAt(line, "#define %s: '##' cannot appear at either end of a macro expansion", name)
				return
			}
			def.body[len(def.body)-1].paste = true
			continue
		}
		b := bodyTok{ppTok: t, param: -1}
		if def.params != nil && isHash(t) {
			if i+1 < len(toks) {
				b.param = def.paramIndex(toks[i+1])
			}
			if b.param < 0 {
				p.errorAt(line, "#define %s: '#' is not followed by a macro parameter", name)
				return
			}
			b.stringify = true
			i++
		} else {
			b.param = def.paramIndex(t)
		}
		def.body = append(def.body, b)
	}
	p.defines[name] = def
}

// defineParams parses a parameter list after its '(' and returns the tokens
// that follow it.
func (p *preprocessor) defineParams(def *macroDef, name string, toks []ppTok, line int) ([]ppTok, bool) {
	bad := func(format string, args ...any) ([]ppTok, bool) {
		p.errorAt(line, "#define %s: %s", name, fmt.Sprintf(format, args...))
		return nil, false
	}
	def.params = []string{} // non-nil marks this as function-like
	if len(toks) > 0 && toks[0].is(")") {
		return toks[1:], true
	}
	for i := 0; i < len(toks); i++ {
		param := toks[i].text
		switch {
		case toks[i].is("..."):
			param = "__VA_ARGS__"
			def.variadic = true
		case toks[i].kind != ppIdent:
			return bad("expected parameter name, found %q", param)
		case i+1 < len(toks) && toks[i+1].is("..."): // GCC extension: named variable arguments
			def.variadic = true
			i++
		}
		if def.paramIndex(ppTok{kind: ppIdent, text: param}) >= 0 {
			return bad("duplicate macro parameter %q", param)
		}
		def.params = append(def.params, param)
		i++
		switch {
		case i == len(toks):
			return bad("missing ')' in parameter list")
		case toks[i].is(")"):
			return toks[i+1:], true
		case def.variadic:
			return bad("expected ')' after \"...\"")
		case !toks[i].is(","):
			return bad("expected ',' or ')', found %q", toks[i].text)
		}
	}
	return bad("missing ')' in parameter list")
}

// paramIndex returns the index of the parameter t names, or -1.
func (def *macroDef) paramIndex(t ppTok) int {
	if t.kind == ppIdent {
		for i, param := range def.params {
			if t.text == param {
				return i
			}
		}
	}
	return -1
}

// include executes #include; toks is the rest of its line.
func (p *preprocessor) include(toks []ppTok, line int) {
	// A file may include itself, directly or through others, as long as its
	// guards end the recursion. Without this limit's abort, a file that includes
	// itself twice would report 2^200 errors.
	if len(p.files) >= maxIncludeDepth {
		p.errorAt(line, "#include nested depth %d exceeds maximum of %d", len(p.files), maxIncludeDepth)
		p.aborted = true
		return
	}
	arg := spell(toks)
	if len(toks) == 0 || toks[0].kind != ppHeader {
		arg = spell(p.expandList(toks))
	}

	var filename string
	var systemSearch bool
	switch {
	case strings.HasPrefix(arg, `"`):
		end := strings.IndexByte(arg[1:], '"')
		if end < 0 {
			p.errorAt(line, `#include: missing closing '"'`)
			return
		}
		filename = arg[1 : end+1]

	case strings.HasPrefix(arg, "<"):
		end := strings.IndexByte(arg, '>')
		if end < 0 {
			p.errorAt(line, "#include: missing '>'")
			return
		}
		filename = arg[1:end]
		systemSearch = true

	default:
		p.errorAt(line, "#include: invalid argument %q", arg)
		return
	}

	// Locate the file on disk first (real files take priority over virtual headers).
	var fullPath string
	if filepath.IsAbs(filename) {
		// Absolute path — use it directly without searching.
		if fileExists(filename) {
			fullPath = filename
		}
	} else if !systemSearch {
		rel := filepath.Join(filepath.Dir(p.files[len(p.files)-1].name), filename)
		if fileExists(rel) {
			fullPath = rel
		}
	}
	if fullPath == "" {
		for _, dir := range p.includePaths {
			candidate := filepath.Join(dir, filename)
			if fileExists(candidate) {
				fullPath = candidate
				break
			}
		}
	}

	if fullPath == "" {
		// Fall back to virtual built-in header (e.g. when libc/ is not on the path).
		if content, ok := p.builtinHeader(filename); ok {
			p.pushFile(content, "<"+filename+">")
		} else {
			p.errorAt(line, "#include %q: file not found", filename)
		}
		return
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		p.errorAt(line, "#include: %v", err)
		return
	}
	p.pushFile(string(data), fullPath)
}

// ── #if / #elif expression evaluator ─────────────────────────────────────────

// evalIfExpr evaluates a preprocessor constant expression (from #if or #elif).
func (p *preprocessor) evalIfExpr(expr, file string, line int) int64 {
	expanded := p.expandForIf(expr, file)
	toks := scanPPTokens(expanded)
	pos := 0
	val := evalPPExpr(toks, &pos)
	return val
}

// builtinHeader returns the virtual content of a standard header, unless
// -nostdinc removed the built-in headers.
func (p *preprocessor) builtinHeader(filename string) (string, bool) {
	if p.noStdInc {
		return "", false
	}
	content, ok := builtinHeaders[filename]
	return longDoubleMacros(content), ok
}

// longDoubleMacros adapts the macros that describe long double in a built-in
// header to -mlong-double-64: they get the values of those for double.
func longDoubleMacros(src string) string {
	if !useLongDouble64 {
		return src
	}
	double := make(map[string]string)
	lines := strings.Split(src, "\n")
	for _, line := range lines {
		if f := strings.Fields(line); len(f) > 2 && f[0] == "#define" {
			double[f[1]] = f[2]
		}
	}
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] != "#define" {
			continue
		}
		name := strings.Replace(f[1], "LDBL_", "DBL_", 1)
		if f[1] == "__SIZEOF_LONG_DOUBLE__" {
			name = "__SIZEOF_DOUBLE__"
		}
		if v, ok := double[name]; ok && name != f[1] {
			lines[i] = "#define " + f[1] + " " + v
		}
	}
	return strings.Join(lines, "\n")
}

// hasIncludeSearch returns 1 if the given include argument (e.g. "<stdio.h>"
// or '"foo.h"') can be found on the include path, 0 otherwise.
func (p *preprocessor) hasIncludeSearch(arg, currentFile string) string {
	arg = strings.TrimSpace(arg)
	var filename string
	var systemSearch bool
	switch {
	case strings.HasPrefix(arg, `"`):
		end := strings.IndexByte(arg[1:], '"')
		if end < 0 {
			return "0"
		}
		filename = arg[1 : end+1]
	case strings.HasPrefix(arg, "<"):
		end := strings.IndexByte(arg, '>')
		if end < 0 {
			return "0"
		}
		filename = arg[1:end]
		systemSearch = true
	default:
		return "0"
	}
	// Check built-in virtual headers first.
	if _, ok := p.builtinHeader(filename); ok {
		return "1"
	}
	// Search disk: current-dir relative (for "..." includes), then include paths.
	if !systemSearch && currentFile != "" {
		rel := filepath.Join(filepath.Dir(currentFile), filename)
		if fileExists(rel) {
			return "1"
		}
	}
	for _, dir := range p.includePaths {
		if fileExists(filepath.Join(dir, filename)) {
			return "1"
		}
	}
	return "0"
}

// expandForIf expands macros in a #if expression, handles defined(), and
// replaces unknown identifiers with 0 (C standard rule).
func (p *preprocessor) expandForIf(expr, currentFile string) string {
	// First, handle __has_attribute, __has_builtin, __has_feature,
	// __has_include, __has_c_attribute — replace with 0 (or 1 for __has_include)
	// before macro expansion.
	hasBuiltins := []string{
		"__has_attribute", "__has_builtin", "__has_feature",
		"__has_include", "__has_c_attribute", "__has_extension",
		"__has_include_next",
	}
	for _, hb := range hasBuiltins {
		for {
			idx := strings.Index(expr, hb)
			if idx < 0 {
				break
			}
			after := idx + len(hb)
			// Skip spaces.
			j := after
			for j < len(expr) && (expr[j] == ' ' || expr[j] == '\t') {
				j++
			}
			if j >= len(expr) || expr[j] != '(' {
				// Not a call — replace just the name with 0.
				expr = expr[:idx] + "0" + expr[after:]
				continue
			}
			// Find matching ')'.
			depth := 1
			k := j + 1
			for k < len(expr) && depth > 0 {
				if expr[k] == '(' {
					depth++
				} else if expr[k] == ')' {
					depth--
				}
				k++
			}
			// For __has_include, actually search the include path.
			replacement := "0"
			if hb == "__has_include" || hb == "__has_include_next" {
				replacement = p.hasIncludeSearch(expr[j+1:k-1], currentFile)
			}
			expr = expr[:idx] + replacement + expr[k:]
		}
	}

	// Handle defined(X) and defined X.
	// Use an offset so identifiers that merely contain "defined" as a substring
	// (e.g. "___int16_t_defined", "defined_something") are left alone for
	// expandLine to expand them as macros.
	{
		offset := 0
		for {
			rel := strings.Index(expr[offset:], "defined")
			if rel < 0 {
				break
			}
			idx := offset + rel
			after := idx + len("defined")
			// Make sure "defined" is a complete token (not part of a longer identifier).
			if idx > 0 && (isLetter(expr[idx-1]) || isDigit(expr[idx-1])) {
				// "defined" is a suffix (e.g. "___int16_t_defined") — skip past it.
				offset = after
				continue
			}
			if after < len(expr) && (isLetter(expr[after]) || isDigit(expr[after])) {
				// "defined" is a prefix (e.g. "defined_something") — skip past it.
				offset = after
				for offset < len(expr) && (isLetter(expr[offset]) || isDigit(expr[offset])) {
					offset++
				}
				continue
			}
			// Skip spaces.
			j := after
			for j < len(expr) && (expr[j] == ' ' || expr[j] == '\t') {
				j++
			}
			if j >= len(expr) {
				expr = expr[:idx] + "0"
				break
			}
			var macroName string
			var end int
			if expr[j] == '(' {
				// defined(X) form.
				k := j + 1
				for k < len(expr) && (expr[k] == ' ' || expr[k] == '\t') {
					k++
				}
				nameStart := k
				for k < len(expr) && (isLetter(expr[k]) || isDigit(expr[k])) {
					k++
				}
				macroName = expr[nameStart:k]
				for k < len(expr) && (expr[k] == ' ' || expr[k] == '\t') {
					k++
				}
				if k < len(expr) && expr[k] == ')' {
					k++
				}
				end = k
			} else if isLetter(expr[j]) {
				// defined X form.
				k := j
				for k < len(expr) && (isLetter(expr[k]) || isDigit(expr[k])) {
					k++
				}
				macroName = expr[j:k]
				end = k
			} else {
				// Malformed defined — replace with 0.
				expr = expr[:idx] + "0" + expr[j:]
				offset = idx + 1
				continue
			}
			var replacement string
			if p.defines[macroName] != nil {
				replacement = "1"
			} else {
				replacement = "0"
			}
			expr = expr[:idx] + replacement + expr[end:]
			offset = idx + len(replacement)
		}
	}

	// Expand remaining macros using the normal macro expander.
	expr = p.expandLine(expr)

	// Replace any remaining identifiers (undefined macros) with 0.
	// We must skip numeric literals (including hex 0x...) and character literals.
	var out strings.Builder
	i := 0
	for i < len(expr) {
		c := expr[i]

		// Skip character literals.
		if c == '\'' {
			out.WriteByte(c)
			i++
			for i < len(expr) {
				if expr[i] == '\\' {
					out.WriteByte(expr[i])
					i++
					if i < len(expr) {
						out.WriteByte(expr[i])
						i++
					}
					continue
				}
				out.WriteByte(expr[i])
				if expr[i] == '\'' {
					i++
					break
				}
				i++
			}
			continue
		}

		// Skip string literals.
		if c == '"' {
			out.WriteByte(c)
			i++
			for i < len(expr) {
				if expr[i] == '\\' {
					out.WriteByte(expr[i])
					i++
					if i < len(expr) {
						out.WriteByte(expr[i])
						i++
					}
					continue
				}
				out.WriteByte(expr[i])
				if expr[i] == '"' {
					i++
					break
				}
				i++
			}
			continue
		}

		// Skip numeric literals (decimal and hex).
		if isDigit(c) {
			j := i
			if c == '0' && j+1 < len(expr) && (expr[j+1] == 'x' || expr[j+1] == 'X') {
				j += 2
				for j < len(expr) && isHexDigit(expr[j]) {
					j++
				}
			} else {
				for j < len(expr) && isDigit(expr[j]) {
					j++
				}
			}
			// Consume integer suffixes attached to the number (e.g., 1UL, 0xFFULL).
			for j < len(expr) && (expr[j] == 'u' || expr[j] == 'U' || expr[j] == 'l' || expr[j] == 'L') {
				j++
			}
			out.WriteString(expr[i:j])
			i = j
			continue
		}

		// Replace identifiers (undefined macros) with 0.
		if isLetter(c) {
			j := i + 1
			for j < len(expr) && (isLetter(expr[j]) || isDigit(expr[j])) {
				j++
			}
			out.WriteString("0")
			i = j
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

// ppToken is a token in a preprocessor constant expression.
type ppToken struct {
	kind       string // "num", "op"
	num        int64
	op         string
	isUnsigned bool // true if the literal had a U/UL/ULL suffix
}

// scanPPTokens tokenizes a preprocessor constant expression.
func scanPPTokens(s string) []ppToken {
	var toks []ppToken
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}

		// Character literal: 'x' or '\n'.
		if c == '\'' {
			i++ // skip opening quote
			var val int64
			if i < len(s) && s[i] == '\\' {
				i++
				if i < len(s) {
					switch s[i] {
					case 'n':
						val = '\n'
					case 't':
						val = '\t'
					case 'r':
						val = '\r'
					case '0':
						val = 0
					case '\\':
						val = '\\'
					case '\'':
						val = '\''
					default:
						val = int64(s[i])
					}
					i++
				}
			} else if i < len(s) {
				val = int64(s[i])
				i++
			}
			if i < len(s) && s[i] == '\'' {
				i++ // skip closing quote
			}
			toks = append(toks, ppToken{kind: "num", num: val})
			continue
		}

		// Number.
		if isDigit(c) {
			j := i
			if c == '0' && j+1 < len(s) && (s[j+1] == 'x' || s[j+1] == 'X') {
				j += 2
				for j < len(s) && isHexDigit(s[j]) {
					j++
				}
			} else {
				for j < len(s) && isDigit(s[j]) {
					j++
				}
			}
			numStr := s[i:j]
			// Skip integer suffixes and note if unsigned.
			isUnsigned := false
			for j < len(s) && (s[j] == 'u' || s[j] == 'U' || s[j] == 'l' || s[j] == 'L') {
				if s[j] == 'u' || s[j] == 'U' {
					isUnsigned = true
				}
				j++
			}
			// Parse number.
			base := 0
			v, err := strconv.ParseInt(numStr, base, 64)
			if err != nil {
				// Try unsigned (handles values > INT64_MAX like ULONG_MAX).
				uv, uerr := strconv.ParseUint(numStr, base, 64)
				if uerr == nil {
					v = int64(uv)
					isUnsigned = true
				}
			}
			toks = append(toks, ppToken{kind: "num", num: v, isUnsigned: isUnsigned})
			i = j
			continue
		}

		// Two-character operators.
		if i+1 < len(s) {
			two := s[i : i+2]
			switch two {
			case "&&", "||", "==", "!=", "<=", ">=", "<<", ">>":
				toks = append(toks, ppToken{kind: "op", op: two})
				i += 2
				continue
			}
		}

		// Single-character operators.
		switch c {
		case '?', ':', '(', ')', '!', '~', '+', '-', '*', '/', '%', '&', '|', '^', '<', '>':
			toks = append(toks, ppToken{kind: "op", op: string(c)})
		default:
			// Skip unknown characters (e.g., identifiers already replaced with 0).
			if !unicode.IsSpace(rune(c)) {
				// Unknown — skip.
			}
		}
		i++
	}
	return toks
}

// evalPPExpr evaluates a preprocessor constant expression using recursive descent.
func evalPPExpr(toks []ppToken, pos *int) int64 {
	return evalTernary(toks, pos)
}

func peekOp(toks []ppToken, pos *int, op string) bool {
	if *pos < len(toks) && toks[*pos].kind == "op" && toks[*pos].op == op {
		return true
	}
	return false
}

func consumeOp(toks []ppToken, pos *int, op string) bool {
	if peekOp(toks, pos, op) {
		*pos++
		return true
	}
	return false
}

func evalTernary(toks []ppToken, pos *int) int64 {
	cond := evalOr(toks, pos)
	if consumeOp(toks, pos, "?") {
		then := evalTernary(toks, pos)
		consumeOp(toks, pos, ":")
		els := evalTernary(toks, pos)
		if cond != 0 {
			return then
		}
		return els
	}
	return cond
}

func evalOr(toks []ppToken, pos *int) int64 {
	lhs := evalAnd(toks, pos)
	for consumeOp(toks, pos, "||") {
		rhs := evalAnd(toks, pos)
		if lhs != 0 || rhs != 0 {
			lhs = 1
		} else {
			lhs = 0
		}
	}
	return lhs
}

func evalAnd(toks []ppToken, pos *int) int64 {
	lhs := evalBitOr(toks, pos)
	for consumeOp(toks, pos, "&&") {
		rhs := evalBitOr(toks, pos)
		if lhs != 0 && rhs != 0 {
			lhs = 1
		} else {
			lhs = 0
		}
	}
	return lhs
}

func evalBitOr(toks []ppToken, pos *int) int64 {
	lhs := evalBitXor(toks, pos)
	for peekOp(toks, pos, "|") {
		*pos++
		rhs := evalBitXor(toks, pos)
		lhs = lhs | rhs
	}
	return lhs
}

func evalBitXor(toks []ppToken, pos *int) int64 {
	lhs := evalBitAnd(toks, pos)
	for consumeOp(toks, pos, "^") {
		rhs := evalBitAnd(toks, pos)
		lhs = lhs ^ rhs
	}
	return lhs
}

func evalBitAnd(toks []ppToken, pos *int) int64 {
	lhs := evalEquality(toks, pos)
	for peekOp(toks, pos, "&") {
		*pos++
		rhs := evalEquality(toks, pos)
		lhs = lhs & rhs
	}
	return lhs
}

func evalEquality(toks []ppToken, pos *int) int64 {
	lhs, lhsU := evalRelationalU(toks, pos)
	for {
		if consumeOp(toks, pos, "==") {
			rhs, rhsU := evalRelationalU(toks, pos)
			var eq bool
			if lhsU || rhsU {
				eq = uint64(lhs) == uint64(rhs)
			} else {
				eq = lhs == rhs
			}
			if eq {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else if consumeOp(toks, pos, "!=") {
			rhs, rhsU := evalRelationalU(toks, pos)
			var ne bool
			if lhsU || rhsU {
				ne = uint64(lhs) != uint64(rhs)
			} else {
				ne = lhs != rhs
			}
			if ne {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else {
			break
		}
	}
	_ = lhsU
	return lhs
}

// evalRelationalU returns (value, isUnsigned) for use by evalEquality.
func evalRelationalU(toks []ppToken, pos *int) (int64, bool) {
	lhs, lhsU := evalShiftU(toks, pos)
	for {
		if consumeOp(toks, pos, "<=") {
			rhs, rhsU := evalShiftU(toks, pos)
			u := lhsU || rhsU
			var ok bool
			if u {
				ok = uint64(lhs) <= uint64(rhs)
			} else {
				ok = lhs <= rhs
			}
			if ok {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else if consumeOp(toks, pos, ">=") {
			rhs, rhsU := evalShiftU(toks, pos)
			u := lhsU || rhsU
			var ok bool
			if u {
				ok = uint64(lhs) >= uint64(rhs)
			} else {
				ok = lhs >= rhs
			}
			if ok {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else if peekOp(toks, pos, "<") {
			*pos++
			rhs, rhsU := evalShiftU(toks, pos)
			u := lhsU || rhsU
			var ok bool
			if u {
				ok = uint64(lhs) < uint64(rhs)
			} else {
				ok = lhs < rhs
			}
			if ok {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else if peekOp(toks, pos, ">") {
			*pos++
			rhs, rhsU := evalShiftU(toks, pos)
			u := lhsU || rhsU
			var ok bool
			if u {
				ok = uint64(lhs) > uint64(rhs)
			} else {
				ok = lhs > rhs
			}
			if ok {
				lhs = 1
			} else {
				lhs = 0
			}
			lhsU = false
		} else {
			break
		}
	}
	return lhs, lhsU
}

func evalRelational(toks []ppToken, pos *int) int64 {
	v, _ := evalRelationalU(toks, pos)
	return v
}

func evalShiftU(toks []ppToken, pos *int) (int64, bool) {
	lhs, lhsU := evalAddSubU(toks, pos)
	for {
		if consumeOp(toks, pos, "<<") {
			rhs, _ := evalAddSubU(toks, pos)
			lhs = lhs << uint(rhs)
		} else if consumeOp(toks, pos, ">>") {
			rhs, _ := evalAddSubU(toks, pos)
			if lhsU {
				lhs = int64(uint64(lhs) >> uint(rhs))
			} else {
				lhs = lhs >> uint(rhs)
			}
		} else {
			break
		}
	}
	return lhs, lhsU
}

func evalShift(toks []ppToken, pos *int) int64 {
	v, _ := evalShiftU(toks, pos)
	return v
}

func evalAddSubU(toks []ppToken, pos *int) (int64, bool) {
	lhs, lhsU := evalMulDivU(toks, pos)
	for {
		if peekOp(toks, pos, "+") {
			*pos++
			rhs, rhsU := evalMulDivU(toks, pos)
			lhs = lhs + rhs
			lhsU = lhsU || rhsU
		} else if peekOp(toks, pos, "-") {
			*pos++
			rhs, rhsU := evalMulDivU(toks, pos)
			lhs = lhs - rhs
			lhsU = lhsU || rhsU
		} else {
			break
		}
	}
	return lhs, lhsU
}

func evalAddSub(toks []ppToken, pos *int) int64 {
	v, _ := evalAddSubU(toks, pos)
	return v
}

func evalMulDivU(toks []ppToken, pos *int) (int64, bool) {
	lhs, lhsU := evalUnaryU(toks, pos)
	for {
		if peekOp(toks, pos, "*") {
			*pos++
			rhs, rhsU := evalUnaryU(toks, pos)
			lhs = lhs * rhs
			lhsU = lhsU || rhsU
		} else if peekOp(toks, pos, "/") {
			*pos++
			rhs, rhsU := evalUnaryU(toks, pos)
			if rhs == 0 {
				lhs = 0 // division by zero: return 0
			} else if lhsU || rhsU {
				lhs = int64(uint64(lhs) / uint64(rhs))
			} else {
				lhs = lhs / rhs
			}
			lhsU = lhsU || rhsU
		} else if peekOp(toks, pos, "%") {
			*pos++
			rhs, rhsU := evalUnaryU(toks, pos)
			if rhs == 0 {
				lhs = 0 // modulo by zero: return 0
			} else if lhsU || rhsU {
				lhs = int64(uint64(lhs) % uint64(rhs))
			} else {
				lhs = lhs % rhs
			}
			lhsU = lhsU || rhsU
		} else {
			break
		}
	}
	return lhs, lhsU
}

func evalMulDiv(toks []ppToken, pos *int) int64 {
	v, _ := evalMulDivU(toks, pos)
	return v
}

func evalUnaryU(toks []ppToken, pos *int) (int64, bool) {
	if consumeOp(toks, pos, "!") {
		v, _ := evalUnaryU(toks, pos)
		if v == 0 {
			return 1, false
		}
		return 0, false
	}
	if consumeOp(toks, pos, "~") {
		v, u := evalUnaryU(toks, pos)
		return ^v, u
	}
	if peekOp(toks, pos, "-") {
		*pos++
		v, u := evalUnaryU(toks, pos)
		return -v, u
	}
	if peekOp(toks, pos, "+") {
		*pos++
		return evalUnaryU(toks, pos)
	}
	return evalPrimaryU(toks, pos)
}

func evalUnary(toks []ppToken, pos *int) int64 {
	v, _ := evalUnaryU(toks, pos)
	return v
}

func evalPrimaryU(toks []ppToken, pos *int) (int64, bool) {
	if *pos >= len(toks) {
		return 0, false
	}
	tok := toks[*pos]
	if tok.kind == "num" {
		*pos++
		return tok.num, tok.isUnsigned
	}
	if tok.kind == "op" && tok.op == "(" {
		*pos++ // consume '('
		val := evalTernary(toks, pos)
		consumeOp(toks, pos, ")")
		return val, false
	}
	return 0, false
}

func evalPrimary(toks []ppToken, pos *int) int64 {
	v, _ := evalPrimaryU(toks, pos)
	return v
}

// ── utility functions ────────────────────────────────────────────────────────

// fileExists reports whether the named path exists.
func fileExists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}
