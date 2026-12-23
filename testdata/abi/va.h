#include "wide.h"
typedef __builtin_va_list valist;
struct c3 { char a, b, c; };
struct l2 { long a, b; };
struct l3 { long a, b, c; };
struct c17 { char a[17]; };
struct f3 { float a, b, c; };
struct d2 { double a, b; };
struct d5 { double a, b, c, d, e; };
struct e0 { int a; };

/* Each letter of fmt describes one argument; show prints them all. */
void show(const char *fmt, ...);
void showlist(const char *fmt, valist ap);
void shownamed(int a, double b, struct l2 c, float d, struct f3 e, const char *fmt, ...);
void showfull(int a, int b, int c, int d, int e, int f, int g, int h, int i,
              double j, double k, double l, double m, double n, double o, double p, double q, double r,
              const char *fmt, ...);
long twice(int n, ...);
long steps(int n, ...);
struct l3 vastruct(int n, ...);
double vadbl(double first, ...);
void viaptr(void (*fn)(const char *, ...));
