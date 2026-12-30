/* What a program has at run time without having written it (GAST-152):
   arithmetic that no single instruction does, operations that another thread
   cannot come between, a jump out of several calls, and the copies and
   checks that a compiler asks the C library for. runtime_main.c with
   runtime_other.c prints runtime.want, on macOS and on Linux alike. No
   header of a system is included, so that clang compiles the files on Linux
   too. */
int printf(const char *, ...);
int pthread_create(void **, const void *, void *(*)(void *), void *);
int pthread_join(void *, void **);
int sched_yield(void);

/* More than the jmp_buf of any system that runs this. */
typedef long jmp_buf[64];
int setjmp(jmp_buf);
void longjmp(jmp_buf, int) __attribute__((noreturn));

typedef __int128 wide;
typedef unsigned __int128 uwide;

enum { THREADS = 4, ROUNDS = 20000 };

/* ── of runtime_other.c ──────────────────────────────────────────────────── */

wide wide_div(wide, wide);
wide wide_mod(wide, wide);
uwide uwide_div(uwide, uwide);
uwide uwide_mod(uwide, uwide);
wide wide_mul(wide, wide);
wide wide_shift(wide, int);
double wide_to_double(wide);
float uwide_to_float(uwide);
long double wide_to_long_double(wide);
wide double_to_wide(double);
uwide float_to_uwide(float);
wide long_double_to_wide(long double);

long double ld_mix(long double, long double);
int ld_order(long double, long double);
long double ld_from(int, unsigned long, double, float);
long ld_to_long(long double);
unsigned ld_to_unsigned(long double);
double ld_to_double(long double);

double _Complex c_mul(double _Complex, double _Complex);
double _Complex c_div(double _Complex, double _Complex);
float _Complex cf_mul(float _Complex, float _Complex);
float _Complex cf_div(float _Complex, float _Complex);
long double _Complex cl_mul(long double _Complex, long double _Complex);
long double _Complex cl_div(long double _Complex, long double _Complex);

void jump_back(jmp_buf, int depth, int with); /* longjmp from depth calls further in */

/* What the threads share: every thread runs main_round and other_round
   ROUNDS times. */
extern long shared_sum;            /* added to and subtracted from */
extern unsigned shared_bits;       /* bits flipped an even number of times */
extern unsigned short shared_count; /* counted up with compare-and-swap */
extern uwide shared_wide;          /* counted up with the 16-byte one */
extern unsigned char shared_lock;  /* 1 while a thread is inside */
extern long guarded;               /* written inside only */
void other_round(int round);
