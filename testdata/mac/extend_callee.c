long sc(signed char a) { return a; } long uc(unsigned char a) { return a; } long ss(short a) { return a; }
long us(unsigned short a) { return a; } long bb(_Bool a) { return a; }
long many(long a,long b,long c,long d,long e,long f,long g,long h, signed char i, unsigned short j, short k) { return a+b+c+d+e+f+g+h+i*3+j*5+k*7; }
signed char rsc(long x) { return x; } unsigned char ruc(long x) { return x; } short rss(long x) { return x; } unsigned short rus(long x) { return x; } _Bool rb(long x) { return x; }
long v(int n, ...) { __builtin_va_list ap; long s = 0; __builtin_va_start(ap, n); while (n--) s = s * 7 + __builtin_va_arg(ap, int); __builtin_va_end(ap); return s; }
long old(a, b, c) signed char a; short b; unsigned char c; { return a * 3L + b * 5L + c; }
