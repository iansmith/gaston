// Code that is longer than an ADR reaches, with -DBIG, and has addresses of labels
// in both directions.
#define S x = x * 3 + *p; x ^= *p;
#define T S S S S S S S S S S S S S S S S
#define U T T T T T T T T T T T T T T T T
#define V U U U U U U U U U U U U U U U U
void use(void *, void *);
long f(long x, volatile long *p) { top: use(&&top, &&end); if (x > 9) goto *(x & 1 ? &&top : &&end);
#ifdef BIG
 V V V V V V V V
#endif
 use(&&top, &&end); if (x & 4) goto top; end: use(&&top, &&end); return x; }
