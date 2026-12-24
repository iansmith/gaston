/* Complex values with integer parts (GNU C) across the calling convention.
   They are not homogeneous aggregates: one travels as a struct of two integers
   does, in one general register up to 8 bytes, in two up to 16, and by
   reference beyond that, which is "_Complex __int128". */
typedef _Complex char cc;
typedef _Complex signed char csc;
typedef _Complex unsigned char cuc;
typedef _Complex short cs;
typedef _Complex unsigned short cus;
typedef _Complex int ci;
typedef _Complex unsigned cu;
typedef _Complex long cl;
typedef _Complex unsigned long cul;
typedef _Complex long long cll;
typedef _Complex __int128 cw;
typedef _Complex unsigned __int128 cuw;
typedef __builtin_va_list valist;

struct l2 { long a, b; };
struct sc { char c; cs z; };          /* 6 bytes: one register */
struct si { ci z; int n; };           /* 12 bytes: two registers */
struct sl { cl z; long n; };          /* 24 bytes: by reference */
struct sm { cc a; cs b; ci c; cl d; };/* 32 bytes: by reference */
struct sa { cc a[3]; cuc b; };        /* 8 bytes */
union ui { ci z; long l; int a[2]; };
struct sw { cw z; };

extern ci gci;
extern cs gcs[3];
extern struct sm gsm;

cc addc(cc a, cc b);
csc addsc(csc a, csc b);
cuc adduc(cuc a, cuc b);
cs adds(cs a, cs b);
cus addus(cus a, cus b);
ci addi(ci a, ci b);
cu addu(cu a, cu b);
cl addl(cl a, cl b);
cul addul(cul a, cul b);
cll addll(cll a, cll b);
cw addw(cw a, cw b);
cuw adduw(cuw a, cuw b);
ci conji(ci z);
cl widen(cc a, csc b, cuc c, cs d, cus e);
long parts(cc a, csc b, cuc c, cs d, cus e, ci f, cu g, cl h);
/* a to c take x0 to x5; d needs two registers and x7 is not enough: it goes to
   the stack whole, and so does everything after it, also e, which would fit. */
cl spill(cl a, cl b, cl c, int n, cl d, ci e, cc f, long g, cs h);
/* Nine one-register values: the last is on the stack, in 8 bytes. */
ci nine(ci a, cc b, cs c, ci d, cc e, cs f, ci g, cc h, cc i, cs j, ci k);
cl mixed(int a, ci z, double x, struct l2 s, cc w, float y, cl q, long b, cw v, long c, cs u, double _Complex f);
struct sc incsc(struct sc s);
struct si incsi(struct si s);
struct sl incsl(struct sl s);
struct sm incsm(struct sm s);
struct sa revsa(struct sa s);
union ui negui(union ui u);
struct sw incsw(struct sw s);
cl sumarray(const ci *p, int n);
void fill(cs *p, int n);
/* Each letter of fmt is an argument: c s i l w complex of that part type,
   n int, r double, m struct sm, t struct si. The result is the sum. */
cl vsum(const char *fmt, ...);
cl vsumlist(const char *fmt, valist ap);
ci through(ci (*fn)(cc, ci, cl), cc a);
cs (*pick(int which))(cs, cs);
